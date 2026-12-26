package crm

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/contractdoc"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// The contract our app makes at 4.1 (CRM_CONTRACTS): the pipeline's Bitrix24 template (a Word file), filled in and made
// into a PDF (contractdoc), kept in storage, with a public link on the deal for the robots' e-mails and eduline-forms.

// contractTemplate: the Bitrix24 template each pipeline's robot generates (555: 63, 261: 55, 349: 61, 413: 53). Their
// files are in contractdoc/templates, so a contract never needs Bitrix24.
var contractTemplate = map[int]string{3: "63", 5: "55", 7: "61", 9: "53"}

// Deal fields Cyberio adds for this (plan doc, "Bitrix24 handoff"). The robots skip their fee and document steps
// while the first is set, and their e-mails and eduline-forms link to the second.
const (
	fContractByApp = "UF_CRM_CONTRACT_BY_APP"
	fContractURL   = "UF_CRM_CONTRACT_PDF_URL"
)

// contractFilePath is the public path of an app-made contract (contracts module, PublicRoutes).
const contractFilePath = "/v1/contract/file/"

// KindContractTemplates copies the templates we have no file for from Bitrix24 into app.contract_templates, once.
// Payload: {}.
const KindContractTemplates = "crm.contract.templates"

// templateText is the template's paragraphs: from our own file (contractdoc/templates), else from our database. Only a
// template we have in neither is read from Bitrix24, once (the job below does it at start, so a move doesn't have to).
func (m *Module) templateText(ctx context.Context, id string) ([]contractdoc.Para, error) {
	paras, ours, err := contractdoc.Template(id)
	if ours || err != nil {
		return paras, err
	}
	err = m.d.DB.QueryRow(ctx, `select paras from app.contract_templates where template_id = $1`, id).Scan(&paras)
	if err == nil {
		return paras, nil
	}
	if !db.IsNoRows(err) {
		return nil, err
	}
	if paras, err = m.bitrixTemplate(ctx, id); err != nil {
		return nil, fmt.Errorf("contract template %s isn't in our database yet and Bitrix24 didn't give it: %w", id, err)
	}
	if _, err := m.d.DB.Exec(ctx, `insert into app.contract_templates (template_id, paras) values ($1, $2) on conflict do nothing`, id, paras); err != nil {
		return nil, err
	}
	return paras, nil
}

// errNoPDF: the move isn't saved and no contract is made; staff try again.
var errNoPDF = httpx.NewError(http.StatusServiceUnavailable, "contract_pdf_unavailable",
	"Гэрээний PDF үүсгэж чадсангүй. Хэдэн минутын дараа дахин оролдоно уу.")

// templatePDF is a template filled in with the values, as a PDF: our Word file in its own layout (deps.ToPDF), or the
// text in our simple one for a template we have no file for (33) or without the converter.
func (m *Module) templatePDF(ctx context.Context, id, title string, values map[string]string, at time.Time) ([]byte, error) {
	if m.d.ToPDF != nil {
		pdf, ours, err := contractdoc.PDF(ctx, m.d.ToPDF, id, title, values)
		if errors.Is(err, contractdoc.ErrConvert) {
			slog.ErrorContext(ctx, "contract: Word file not converted", "template", id, "err", err)
			return nil, errNoPDF
		}
		if ours || err != nil {
			return pdf, err
		}
	}
	paras, err := m.templateText(ctx, id)
	if err != nil {
		return nil, err
	}
	return contractdoc.Render(title, contractdoc.Fill(paras, values), at)
}

// loadTemplates is the KindContractTemplates job: every pipeline's template we don't have yet.
func (m *Module) loadTemplates(ctx context.Context, _ json.RawMessage) error {
	for _, id := range contractTemplate {
		if _, err := m.templateText(ctx, id); err != nil {
			return err
		}
	}
	for _, id := range robotDocuments {
		if _, err := m.templateText(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// bitrixTemplate reads a document-generator template from Bitrix24 and parses it.
func (m *Module) bitrixTemplate(ctx context.Context, id string) ([]contractdoc.Para, error) {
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
	return contractdoc.Parse(docx)
}

var errOffPortal = errors.New("portal download: link off the portal")

// portalDownload fetches a file from the portal itself. The URL holds the webhook's secret: it never leaves the
// server, not even in an error.
func (m *Module) portalDownload(ctx context.Context, link string) ([]byte, error) {
	b, _, err := m.portalFile(ctx, link)
	return b, err
}

// portalFile is portalDownload with the file's name, from the portal's Content-Disposition ("" when it gives none).
// Files over 25 MB are refused: an e-mail takes 40 MB in all, after Base64.
func (m *Module) portalFile(ctx context.Context, link string) ([]byte, string, error) {
	portal, err := url.Parse(m.d.Bitrix.PortalURL())
	if err != nil || portal.Host == "" {
		return nil, "", errOffPortal
	}
	u, err := url.Parse(link)
	if err != nil || u.Host != portal.Host || u.Scheme != portal.Scheme {
		return nil, "", errOffPortal
	}
	client := &http.Client{Timeout: 60 * time.Second, Transport: m.d.Bitrix.Transport(),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 || req.URL.Host != portal.Host {
				return errOffPortal
			}
			return nil
		}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", errOffPortal
	}
	res, err := client.Do(req)
	if err != nil {
		if errors.Is(err, errOffPortal) {
			return nil, "", err
		}
		return nil, "", errors.New("portal download: network error")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("portal download: status %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); strings.HasPrefix(ct, "text/html") || strings.HasPrefix(ct, "application/json") {
		// A sign-in page or a REST error instead of the file.
		return nil, "", fmt.Errorf("portal download: got %s, not a file", strings.SplitN(ct, ";", 2)[0])
	}
	const most = 25 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, most+1))
	if err != nil {
		return nil, "", errors.New("portal download: network error")
	}
	if len(b) > most {
		return nil, "", errTooBig
	}
	var name string
	if _, p, err := mime.ParseMediaType(res.Header.Get("Content-Disposition")); err == nil {
		name = p["filename"]
	}
	return b, name, nil
}

var errTooBig = errors.New("portal download: file over 25 MB")

// contractValues fills the templates' placeholders the way Bitrix24's document generator does: the deal's fields
// ({UfCrm123} = UF_CRM_123, list fields by name), its contact's ({Contact…}) and company's ({Company…}), the total
// and the responsible person.
func (m *Module) contractValues(ctx context.Context, p *Portal, deal item, fee contractFee, code string, at time.Time) map[string]string {
	v := map[string]string{
		"Id":           code,
		"DateCreate":   at.In(ulaanbaatar).Format("2006.01.02"),
		"DateCreate~Y": at.In(ulaanbaatar).Format("2006"),
		"AssignedName": m.userName(ctx, num(deal["assignedById"])),
		"TotalRaw":     fmtMoney(fee.total()),
		// The academy's contract (63) prints the deal's amount, which is the fee we put on it.
		"OpportunityAccount": fmtAmount(fee.total()),
		"Title":              str(deal["title"]),
	}
	for code, val := range deal {
		if strings.HasPrefix(code, "UF_CRM_") {
			key := "UfCrm" + strings.TrimPrefix(code, "UF_CRM_")
			if _, set := v[key]; set {
				continue
			}
			switch d := p.Fields["2"][code]; {
			case d != nil && d.Type == "date":
				v[key] = printDocDate(listString(val))
			case d != nil && d.Type == "employee":
				// {UfCrm123} is the person's id and {UfCrm123Name} their name (template 63's teacher).
				v[key] = jsString(first(val))
				v[key+"Name"] = m.userName(ctx, num(first(val)))
			default:
				v[key] = m.printable(ctx, p, code, val)
				if len(fee.Rows) == 1 {
					v[key] = feeAsPaid(int(num(deal["categoryId"])), code, v[key], fee.total())
				}
			}
		}
	}
	if id := num(deal["contactId"]); id > 0 {
		var c map[string]any
		if m.copy.Call(ctx, "crm.contact.get", map[string]any{"id": id}, &c) == nil {
			m.withNever(ctx, id, c)
			addParty(v, "Contact", c)
		}
	}
	if id := num(deal["companyId"]); id > 0 {
		if c, _, err := m.companyOf(ctx, id); err == nil && c != nil {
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
	v[prefix+"lmol"] = facebookOf(c["IM"])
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

// fmtAmount writes an amount with thousands separators: 330,000.
func fmtAmount(x float64) string {
	s := strconv.FormatFloat(math.Round(x), 'f', 0, 64)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// printDocDate prints a date field as the contract's own date is printed: 2026.12.20.
func printDocDate(v string) string {
	if len(v) >= 10 {
		if t, err := time.Parse("2006-01-02", v[:10]); err == nil {
			return t.Format("2006.01.02")
		}
	}
	return v
}

// fmtMoney writes an amount as Bitrix24's {TotalRaw} does: digits only, no thousands separator.
// feeAsPaid is a fee type's name with what this student pays for it: with a discount that is less than the price in its
// name, and the contract and its e-mail say the amount beside it.
func feeAsPaid(cat int, code, label string, pays float64) string {
	if (cat != 5 && cat != 7) || code != feeTypeField[cat] || !priceEnding.MatchString(label) {
		return label
	}
	return priceEnding.ReplaceAllString(label, "") + " - " + fmtAmount(pays) + "₮"
}

func fmtMoney(x float64) string { return strconv.FormatFloat(x, 'f', -1, 64) }

// contractPrograms: the code's program and branch per deal pipeline (C9 Seoul D2, C7 Mongolia D2, C5 D4, C3 the
// academy).
var contractPrograms = map[int]string{9: "D2KR", 7: "D2MN", 5: "D4MN", 3: "ACMN"}

// Deal fields: Элсэлтийн он (list 47: 2026, 2027…) and Элсэлтийн улирал (list 49: Хавар, Намар).
const (
	fIntakeYear   = "UF_CRM_1785654583"
	fIntakeSeason = "UF_CRM_1785654620"
)

// contractPrefix: the contract code's series, program + intake year and month (D2KR2709: Seoul D2, September 2027
// intake). Spring intakes start in March, autumn ones in September. The academy (no intake), and a deal whose intake
// isn't filled in, count by the month the contract is made.
func (m *Module) contractPrefix(ctx context.Context, p *Portal, deal item, at time.Time) string {
	yymm := at.In(ulaanbaatar).Format("0601")
	year := strings.TrimSpace(m.printableIn(ctx, p, 2, fIntakeYear, deal[fIntakeYear]))
	month := map[string]string{"Хавар": "03", "Намар": "09"}[strings.TrimSpace(m.printableIn(ctx, p, 2, fIntakeSeason, deal[fIntakeSeason]))]
	if len(year) == 4 && month != "" {
		yymm = year[2:] + month
	}
	program := contractPrograms[int(num(deal["categoryId"]))]
	if program == "" {
		program = "CTR"
	}
	return program + yymm
}

// makeContractPDF makes and keeps the deal's contract, and returns its public link.
func (m *Module) makeContractPDF(ctx context.Context, p *Portal, deal item, fee contractFee, by string) (string, error) {
	cat := int(num(deal["categoryId"]))
	tpl := contractTemplate[cat]
	dealID := num(deal["id"])
	tok := make([]byte, 24)
	if _, err := rand.Read(tok); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(tok)
	at := time.Now()
	prefix := m.contractPrefix(ctx, p, deal, at)
	// The code is taken in the same transaction that keeps the contract: a contract that fails to be made leaves no
	// gap in its series, and two made at once wait for each other.
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var number, seq int64
		if err := tx.QueryRow(ctx, `select nextval(pg_get_serial_sequence('app.contract_app_documents', 'id'))`).Scan(&number); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `insert into app.contract_code_counters (prefix, last) values ($1, 1)
			on conflict (prefix) do update set last = app.contract_code_counters.last + 1 returning last`, prefix).Scan(&seq); err != nil {
			return err
		}
		code := fmt.Sprintf("%s-%06d", prefix, seq)
		title := "Гэрээ " + code
		pdf, err := m.templatePDF(ctx, tpl, title, m.contractValues(ctx, p, deal, fee, code, at), at)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(pdf)
		hash := hex.EncodeToString(sum[:])
		key := fmt.Sprintf("contracts/app/%d/%d-%s.pdf", dealID, number, hash[:16])
		if err := m.d.Storage.Put(ctx, key, bytes.NewReader(pdf), int64(len(pdf)), "application/pdf"); err != nil {
			return fmt.Errorf("contract: keep the PDF: %w", err)
		}
		_, err = tx.Exec(ctx, `insert into app.contract_app_documents (id, deal_id, template_id, title, pdf_key, pdf_sha256, token, made_by, code)
			values ($1, $2, $3, $4, $5, $6, $7, nullif($8, ''), $9)`, number, dealID, tpl, title, key, hash, token, by, code)
		return err
	})
	if err != nil {
		return "", err
	}
	return m.d.Config.PublicURL + contractFilePath + token, nil
}
