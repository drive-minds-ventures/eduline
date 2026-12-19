package crm

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/contractdoc"
)

// The contract our app makes at 4.1 (CRM_CONTRACTS): the text of the pipeline's Bitrix24 template, filled in and set
// as a PDF (contractdoc), kept in storage, with a public link on the deal for the robots' e-mails and eduline-forms.

// contractTemplate: the Bitrix24 template each pipeline's robot generates (349: 61, 413: 53).
var contractTemplate = map[int]string{7: "61", 9: "53"}

// Deal fields Cyberio adds for this (plan doc, "Bitrix24 handoff"). The robots skip their fee and document steps
// while the first is set, and their e-mails and eduline-forms link to the second.
const (
	fContractByApp = "UF_CRM_CONTRACT_BY_APP"
	fContractURL   = "UF_CRM_CONTRACT_PDF_URL"
)

// contractFilePath is the public path of an app-made contract (contracts module, PublicRoutes).
const contractFilePath = "/v1/contract/file/"

type tplCache struct {
	mu   sync.Mutex
	byID map[string]tplEntry
}

type tplEntry struct {
	at    time.Time
	paras []contractdoc.Para
}

var templates = &tplCache{byID: map[string]tplEntry{}}

// templateText is the template's paragraphs, read from Bitrix24 at most every 10 minutes.
func (m *Module) templateText(ctx context.Context, id string) ([]contractdoc.Para, error) {
	templates.mu.Lock()
	e, ok := templates.byID[id]
	templates.mu.Unlock()
	if ok && time.Since(e.at) < 10*time.Minute {
		return e.paras, nil
	}
	var got struct {
		Template struct {
			DownloadMachine string `json:"downloadMachine"`
		} `json:"template"`
	}
	if err := m.d.Bitrix.Call(ctx, "crm.documentgenerator.template.get", map[string]any{"id": id}, &got); err != nil {
		return nil, err
	}
	docx, err := m.portalDownload(ctx, got.Template.DownloadMachine)
	if err != nil {
		return nil, err
	}
	paras, err := contractdoc.Parse(docx)
	if err != nil {
		return nil, err
	}
	templates.mu.Lock()
	templates.byID[id] = tplEntry{at: time.Now(), paras: paras}
	templates.mu.Unlock()
	return paras, nil
}

var errOffPortal = errors.New("contract template: link off the portal")

// portalDownload fetches a file from the portal itself. The URL holds the webhook's secret: it never leaves the
// server, not even in an error.
func (m *Module) portalDownload(ctx context.Context, link string) ([]byte, error) {
	portal, err := url.Parse(m.d.Bitrix.PortalURL())
	if err != nil || portal.Host == "" {
		return nil, errOffPortal
	}
	u, err := url.Parse(link)
	if err != nil || u.Host != portal.Host || u.Scheme != portal.Scheme {
		return nil, errOffPortal
	}
	client := &http.Client{Timeout: 20 * time.Second, Transport: m.d.Bitrix.Transport(),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 || req.URL.Host != portal.Host {
				return errOffPortal
			}
			return nil
		}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errOffPortal
	}
	res, err := client.Do(req)
	if err != nil {
		if errors.Is(err, errOffPortal) {
			return nil, err
		}
		return nil, errors.New("contract template: network error")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("contract template: status %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, 20<<20))
}

// contractValues fills the templates' placeholders the way Bitrix24's document generator does: the deal's fields
// ({UfCrm123} = UF_CRM_123, list fields by name), its contact's ({Contact…}) and company's ({Company…}), the total
// and the responsible person.
func (m *Module) contractValues(ctx context.Context, p *Portal, deal item, fee contractFee, number int64, at time.Time) map[string]string {
	v := map[string]string{
		"Id":           strconv.FormatInt(number, 10),
		"DateCreate":   at.In(ulaanbaatar).Format("2006.01.02"),
		"DateCreate~Y": at.In(ulaanbaatar).Format("2006"),
		"AssignedName": m.userName(ctx, num(deal["assignedById"])),
		"TotalRaw":     fmtMoney(fee.total()),
		"Title":        str(deal["title"]),
	}
	for code, val := range deal {
		if strings.HasPrefix(code, "UF_CRM_") {
			key := "UfCrm" + strings.TrimPrefix(code, "UF_CRM_")
			if _, set := v[key]; !set {
				v[key] = m.printable(ctx, p, code, val)
			}
		}
	}
	if id := num(deal["contactId"]); id > 0 {
		var c map[string]any
		if m.d.Bitrix.Call(ctx, "crm.contact.get", map[string]any{"id": id}, &c) == nil {
			addParty(v, "Contact", c)
		}
	}
	if id := num(deal["companyId"]); id > 0 {
		var c map[string]any
		if m.d.Bitrix.Call(ctx, "crm.company.get", map[string]any{"id": id}, &c) == nil {
			addParty(v, "Company", c)
		}
	}
	return v
}

// addParty adds a contact's or company's placeholders: {ContactName}, {ContactPhone} (the first number),
// {ContactPhoneAnother} (the second), {ContactEmail}, {ContactAddress}, {Contactlmol} (the first messenger) and
// {ContactUfCrm123}.
func addParty(v map[string]string, prefix string, c map[string]any) {
	multi := func(field string, n int) string {
		list, _ := c[field].([]any)
		if n >= len(list) {
			return ""
		}
		e, _ := list[n].(map[string]any)
		return strings.TrimSpace(str(e["VALUE"]))
	}
	v[prefix+"Name"] = str(c["NAME"])
	if prefix == "Company" {
		v[prefix+"Name"] = str(c["TITLE"])
	}
	v[prefix+"LastName"] = str(c["LAST_NAME"])
	v[prefix+"Phone"] = multi("PHONE", 0)
	v[prefix+"PhoneAnother"] = multi("PHONE", 1)
	v[prefix+"Email"] = multi("EMAIL", 0)
	v[prefix+"lmol"] = multi("IM", 0)
	v[prefix+"Address"] = str(c["ADDRESS"])
	for code, val := range c {
		if strings.HasPrefix(code, "UF_CRM_") {
			v[prefix+"UfCrm"+strings.TrimPrefix(code, "UF_CRM_")] = jsString(first(val))
		}
	}
}

func (m *Module) userName(ctx context.Context, id int64) string {
	if id <= 0 {
		return ""
	}
	var users []struct {
		Name     string `json:"NAME"`
		LastName string `json:"LAST_NAME"`
	}
	if err := m.copy.Call(ctx, "user.get", map[string]any{"ID": id}, &users); err != nil || len(users) == 0 {
		return ""
	}
	return strings.TrimSpace(users[0].LastName + " " + users[0].Name)
}

var ulaanbaatar = time.FixedZone("UTC+8", 8*3600)

func (f contractFee) total() float64 {
	t := 0.0
	for _, r := range f.Rows {
		t += r.amount()
	}
	return t
}

// fmtMoney writes an amount as Bitrix24's {TotalRaw} does: digits only, no thousands separator.
func fmtMoney(x float64) string { return strconv.FormatFloat(x, 'f', -1, 64) }

// makeContractPDF makes and keeps the deal's contract, and returns its public link.
func (m *Module) makeContractPDF(ctx context.Context, p *Portal, deal item, fee contractFee, by string) (string, error) {
	cat := int(num(deal["categoryId"]))
	tpl := contractTemplate[cat]
	paras, err := m.templateText(ctx, tpl)
	if err != nil {
		return "", err
	}
	dealID := num(deal["id"])
	tok := make([]byte, 24)
	if _, err := rand.Read(tok); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(tok)
	var number int64
	if err := m.d.DB.QueryRow(ctx, `select nextval(pg_get_serial_sequence('app.contract_app_documents', 'id'))`).Scan(&number); err != nil {
		return "", err
	}
	at := time.Now()
	title := fmt.Sprintf("Гэрээ %s/%d", at.In(ulaanbaatar).Format("2006"), number)
	pdf, err := contractdoc.Render(title, contractdoc.Fill(paras, m.contractValues(ctx, p, deal, fee, number, at)), at)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(pdf)
	hash := hex.EncodeToString(sum[:])
	key := fmt.Sprintf("contracts/app/%d/%d-%s.pdf", dealID, number, hash[:16])
	if err := m.d.Storage.Put(ctx, key, bytes.NewReader(pdf), int64(len(pdf)), "application/pdf"); err != nil {
		return "", fmt.Errorf("contract: keep the PDF: %w", err)
	}
	if _, err := m.d.DB.Exec(ctx, `insert into app.contract_app_documents (id, deal_id, template_id, title, pdf_key, pdf_sha256, token, made_by)
		values ($1, $2, $3, $4, $5, $6, $7, nullif($8, ''))`, number, dealID, tpl, title, key, hash, token, by); err != nil {
		return "", err
	}
	return m.d.Config.PublicURL + contractFilePath + token, nil
}
