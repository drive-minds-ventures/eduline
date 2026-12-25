package crm

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// The Seoul (C9) contract's confirmation, in place of eduline-forms (/contract/issue, /c/<token>) and the workflow it
// started, 727. Until now robot 413 at 4.1 made the contract, called eduline-forms, which wrote a signed confirmation
// link on the deal and started 727 to e-mail the contract and the link; the student's button set "Гэрээ баталгаажсан
// эсэх" = Тийм (trigger 149 then moves the deal to 4.2) or Цуцалсан (the deal goes to 3. БҮРТГЭХ БОЛОМЖТОЙ).
//
// Where our app makes the C9 contract and sends 4.1's e-mails (CRM_CONTRACTS and CRM_EMAILS cover the student), the
// move to 4.1 now issues the link here (app.contract_confirmations), writes it and the contract link on the deal with
// the move, and sends 727's e-mails itself (data/emails deal-727-0/1). The page below takes the answer: kept here
// first, then sent to Bitrix24 through app.crm_unsent like any change. Robot 413's webhook step must skip such a deal
// ("UF_CRM_EMAIL_BY_APP is not C9:EXECUTING"), which Cyberio adds (handoff in project files, bitrix-sync).
// A signature in the app counts as the same answer (confirm_signed.go).
// The pages and their texts are eduline-forms' own (src/contract.js, 6 Dec).

const (
	fConfirmStatus  = "UF_CRM_1795160621745" // Гэрээ баталгаажсан эсэх: 2757 Тийм, 2759 Цуцалсан
	fConfirmLink    = "UF_CRM_1795160647816" // Гэрээ баталгаажуулах холбоос
	fConfirmedAt    = "UF_CRM_1795160668496" // Гэрээ баталгаажуулсан огноо
	fContractLinkKR = "UF_CRM_1795160679776" // Гэрээний холбоос (727's e-mail prints it)

	confirmYes   = 2757
	confirmNo    = 2759
	confirmStage = "C9:EXECUTING"
	declineStage = "C9:UC_2V8BP4" // 3. БҮРТГЭХ БОЛОМЖТОЙ: a robot there gives the consultant a follow-up task
	confirmTTL   = 14 * 24 * time.Hour
	confirmPath  = "/v1/contract/confirm/"
)

// confirmZone: the page prints times in Seoul, as eduline-forms did.
var confirmZone = feeZone

// issuesConfirmation: this move makes the C9 contract here and sends its e-mails, so the confirmation link is ours.
func issuesConfirmation(stageID string, madeContract, sendsEmails bool) bool {
	return stageID == confirmStage && madeContract && sendsEmails
}

// issueConfirmation makes a new confirmation link for the deal and puts it on the move's fields, with the contract's
// link and the answer cleared (a new round after a decline starts unanswered, as eduline-forms did).
func (m *Module) issueConfirmation(ctx context.Context, dealID int64, fields map[string]any) error {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	if _, err := m.d.DB.Exec(ctx, `insert into app.contract_confirmations (token, deal_id, expires_at) values ($1, $2, $3)`,
		token, dealID, time.Now().Add(confirmTTL)); err != nil {
		return err
	}
	fields[fConfirmLink] = m.d.Config.PublicURL + confirmPath + token
	fields[fContractLinkKR] = fields[fContractURL]
	fields[fConfirmStatus], fields[fConfirmedAt] = "", ""
	return nil
}

// PublicRoutes need no token (mounted under /v1): the link's secret is the key, as it was with eduline-forms.
func (m *Module) PublicRoutes(r chi.Router) {
	r.Get("/contract/confirm/{token}", httpx.H(m.confirmPage))
	r.Post("/contract/confirm/{token}", httpx.H(m.confirmAnswer))
	m.formRoutes(r) // the registration forms (forms.go)
}

type confirmation struct {
	DealID    int64
	ExpiresAt time.Time
	Answer    *string
	newest    bool
}

func (m *Module) confirmation(ctx context.Context, token string) (*confirmation, error) {
	if len(token) < 30 || len(token) > 64 {
		return nil, nil
	}
	var c confirmation
	err := m.d.DB.QueryRow(ctx, `select c.deal_id, c.expires_at, c.answer,
			not exists (select 1 from app.contract_confirmations n where n.deal_id = c.deal_id and n.issued_at > c.issued_at)
		from app.contract_confirmations c where c.token = $1`, token).Scan(&c.DealID, &c.ExpiresAt, &c.Answer, &c.newest)
	if db.IsNoRows(err) {
		return nil, nil
	}
	return &c, err
}

// confirmState: what the page shows. "open" lets the student answer.
func confirmState(c *confirmation, deal item, now time.Time) string {
	switch {
	case c == nil || deal == nil:
		return "invalid"
	case jsString(deal[fConfirmStatus]) == strconv.Itoa(confirmYes) || (c.Answer != nil && *c.Answer == "confirmed"):
		return "already_confirmed"
	case jsString(deal[fConfirmStatus]) == strconv.Itoa(confirmNo) || c.Answer != nil:
		return "already_declined"
	case !c.newest || str(deal["stageId"]) != confirmStage:
		return "inactive"
	case now.After(c.ExpiresAt):
		return "expired"
	}
	return "open"
}

// confirmDeal: the deal as our copy has it (with every change saved here), else Bitrix24. A deal that is gone is nil;
// Bitrix24 not answering is an error, so the student is asked to try later rather than told the link is wrong.
func (m *Module) confirmDeal(ctx context.Context, id int64) (item, error) {
	it, _, err := m.ownItem(ctx, 2, id)
	if errors.Is(err, httpx.ErrNotFound) {
		return nil, nil
	}
	return it, err
}

// GET /v1/contract/confirm/{token}: the student's page. Opening it never answers: mail scanners open links.
func (m *Module) confirmPage(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	token := chi.URLParam(r, "token")
	c, err := m.confirmation(ctx, token)
	if err != nil {
		return err
	}
	var deal item
	if c != nil {
		if deal, err = m.confirmDeal(ctx, c.DealID); err != nil {
			logWarn(ctx, "crm: contract confirmation: deal not read", err)
			return confirmMessage(w, "unavailable", http.StatusServiceUnavailable, "")
		}
	}
	st := confirmState(c, deal, time.Now())
	if st != "open" {
		return confirmMessage(w, st, statusOf(st), "")
	}
	year, err := m.contractYear(ctx, deal)
	if err != nil {
		return err
	}
	number := year + " / " + jsString(deal["id"])
	if r.URL.Query().Get("decline") == "1" {
		return renderConfirm(w, http.StatusOK, "decline", confirmView{Token: token, Number: number})
	}
	amount := floatOf(deal["opportunity"])
	return renderConfirm(w, http.StatusOK, "confirm", confirmView{
		Token: token, Number: number,
		Fee: money(amount, str(deal["currencyId"])), Paid: amount > 0,
		ContractURL: safeLink(jsString(deal[fContractLinkKR]), m.d.Config.PublicURL, m.d.Bitrix.PortalURL()),
		Expires:     c.ExpiresAt.In(confirmZone).Format("2006-01-02 15:04") + " (Asia/Seoul)",
	})
}

// POST /v1/contract/confirm/{token} {action: confirm|decline, agree, reason}: the button. The answer is kept here,
// then goes to Bitrix24 with the deal's other changes: Тийм and the time (trigger 149 moves the deal to 4.2), or
// Цуцалсан, the time and the move to 3. БҮРТГЭХ БОЛОМЖТОЙ; a timeline note either way.
func (m *Module) confirmAnswer(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	token := chi.URLParam(r, "token")
	if err := r.ParseForm(); err != nil {
		return confirmMessage(w, "invalid", http.StatusBadRequest, "")
	}
	c, err := m.confirmation(ctx, token)
	if err != nil {
		return err
	}
	var deal item
	if c != nil {
		if deal, err = m.confirmDeal(ctx, c.DealID); err != nil {
			logWarn(ctx, "crm: contract confirmation: deal not read", err)
			return confirmMessage(w, "unavailable", http.StatusServiceUnavailable, "")
		}
	}
	now := time.Now()
	st := confirmState(c, deal, now)
	if st != "open" {
		return confirmMessage(w, st, statusOf(st), "") // a double click lands here harmlessly
	}
	answer, reason := "", ""
	switch r.PostForm.Get("action") {
	case "confirm":
		if r.PostForm.Get("agree") != "yes" {
			return confirmMessage(w, "need_agree", http.StatusBadRequest, confirmPath+token)
		}
		answer = "confirmed"
	case "decline":
		answer = "declined"
		reason = cleanReason(r.PostForm.Get("reason"))
	default:
		return confirmMessage(w, "invalid", http.StatusBadRequest, "")
	}
	at := now.In(confirmZone).Format("2006-01-02 15:04") + " (Asia/Seoul)"
	fields := map[string]any{fConfirmStatus: confirmYes, fConfirmedAt: now.UTC().Format(time.RFC3339)}
	note := fmt.Sprintf("✅ Оюутан гэрээг имэйлийн товчоор баталгаажууллаа: %s. \"Танилцаж, зөвшөөрч байна\" гэж тэмдэглэсэн.", at)
	if answer == "declined" {
		fields[fConfirmStatus], fields["stageId"] = confirmNo, declineStage
		why := reason
		if why == "" {
			why = "(бичээгүй)"
		}
		note = fmt.Sprintf("❌ Оюутан гэрээнээс имэйлийн холбоосоор татгалзлаа: %s.\nШалтгаан: %s\nХолбогдож шалтгааныг тодруулна уу.", at, why)
	}
	// Ours first: one answer per link (the update only takes an unanswered one), then Bitrix24 is told.
	var took bool
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update app.contract_confirmations set answer = $2, reason = nullif($3, ''), answered_at = now(), ip = $4, user_agent = $5
			where token = $1 and answer is null`, token, answer, reason, httpx.IP(r), r.UserAgent())
		took = tag.RowsAffected() == 1
		return err
	})
	if err != nil {
		return err
	}
	if !took {
		return confirmMessage(w, "already_declined", http.StatusOK, "")
	}
	if err := m.tellBitrix(ctx, deal, fields, note, "contract."+answer); err != nil {
		// Neither queued nor sent (our copy doesn't hold the deal and Bitrix24 didn't take it): the answer is taken
		// back, so the link stays open and the student tries again, rather than one Bitrix24 never hears of.
		logWarn(ctx, "crm: contract answer not sent to Bitrix24", err)
		if _, uerr := m.d.DB.Exec(context.WithoutCancel(ctx), `update app.contract_confirmations
			set answer = null, reason = null, answered_at = null, ip = null, user_agent = null where token = $1`, token); uerr != nil {
			return uerr
		}
		return confirmMessage(w, "unavailable", http.StatusServiceUnavailable, confirmPath+token)
	}
	switch {
	case answer == "declined":
		return confirmMessage(w, "declined", http.StatusOK, "")
	case floatOf(deal["opportunity"]) > 0:
		return confirmMessage(w, "confirmed_paid", http.StatusOK, "")
	}
	return confirmMessage(w, "confirmed_free", http.StatusOK, "")
}

// tellBitrix sends a change the app makes on its own (no person) and its timeline note: saved in our copy first where
// it holds the deal, else straight to Bitrix24 after whatever of the student's still waits.
func (m *Module) tellBitrix(ctx context.Context, deal item, fields map[string]any, note, action string) error {
	id := num(deal["id"])
	changes := []Change{}
	for _, k := range sortedKeys(fields) {
		changes = append(changes, Change{Code: k, Label: k, Before: deal[k], After: fields[k]})
	}
	d := LogData{Title: str(deal["title"]), Changes: changes, Via: "webhook"}
	if len(fields) == 0 && note == "" {
		return nil
	}
	if m.copy.Holds(ctx, 2) {
		change := Unsent{EntityTypeID: 2, ItemID: id, ContactID: num(deal["contactId"]), Fields: fields, Via: "webhook", Action: action, Log: d}
		comment := change
		comment.Fields, comment.Comment, comment.Action = nil, note, "note"
		var save []Unsent
		if len(fields) > 0 {
			save = append(save, change)
		}
		if note != "" {
			save = append(save, comment)
		}
		saved, err := m.copy.Save(ctx, save, func(tx pgx.Tx) error { return m.logTx(ctx, tx, action, 2, id, d) })
		if err != nil || saved {
			if saved {
				m.Bump(2)
			}
			return err
		}
	}
	err := m.copy.Settle(ctx, 2, id)
	if err == nil && len(fields) > 0 {
		err = m.copy.CallAs(ctx, "", "crm.item.update", map[string]any{"entityTypeId": 2, "id": id, "fields": fields, "useOriginalUfNames": "Y"}, nil)
	}
	if err != nil {
		e := err.Error()
		d.OK, d.Error = falsePtr(), e
		m.logAction(ctx, action, 2, id, d)
		return err
	}
	m.logAction(ctx, action, 2, id, d)
	m.Bump(2)
	if note != "" {
		m.timelineComment(ctx, 2, id, note, "")
	}
	return nil
}

func cleanReason(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > 500 {
		s = string(r[:500])
	}
	return s
}

// safeLink: the contract link is shown only when it is ours or on our Bitrix24 portal.
func safeLink(link, publicURL, portalURL string) string {
	u, err := url.Parse(link)
	if err != nil || u.User != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	for _, own := range []string{publicURL, portalURL} {
		if o, err := url.Parse(own); err == nil && o.Host != "" && strings.EqualFold(o.Host, u.Host) && o.Scheme == u.Scheme {
			return link
		}
	}
	return ""
}

func money(amount float64, currency string) string {
	sym := map[string]string{"KRW": "₩", "MNT": "₮", "USD": "$"}[currency]
	n := strconv.FormatInt(int64(amount+0.5), 10)
	var b strings.Builder
	for i, c := range n {
		if i > 0 && (len(n)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if sym == "" {
		return strings.TrimSpace(b.String() + " " + currency)
	}
	return b.String() + " " + sym
}

func statusOf(state string) int {
	switch state {
	case "expired":
		return http.StatusGone
	case "invalid":
		return http.StatusNotFound
	}
	return http.StatusOK
}

/* ───────────── pages ───────────── */

var confirmMessages = map[string][3]string{
	"confirmed_paid":    {"✅", "Гэрээ баталгаажлаа", "Баярлалаа! Одоо гэрээнд заасан дансанд төлбөрөө шилжүүлнэ үү. Төлбөр баталгаажмагц бид имэйлээр мэдэгдэнэ."},
	"confirmed_free":    {"✅", "Гэрээ баталгаажлаа", "Баярлалаа! Таны бүртгэлийн төлбөр 0 тул шилжүүлэх зүйлгүй. Бүртгэл баталгаажсан тухай имэйл удахгүй очно."},
	"declined":          {"", "Гэрээнээс татгалзлаа", "Таны хариуг хүлээн авлаа. Хариуцсан зөвлөх тань удахгүй тантай холбогдож, цааш яах талаар ярилцана."},
	"already_confirmed": {"✅", "Аль хэдийн баталгаажсан", "Энэ гэрээг өмнө нь баталгаажуулсан байна. Өөр зүйл хийх шаардлагагүй."},
	"already_declined":  {"", "Хариу өгсөн байна", "Та энэ гэрээнд өмнө нь хариу өгсөн байна. Асуух зүйл байвал зөвлөхтэйгөө холбогдоорой."},
	"inactive":          {"", "Холбоос хүчингүй", "Энэ гэрээ одоо баталгаажуулах шатанд байхгүй байна. Зөвлөхтэйгөө холбогдоорой."},
	"expired":           {"", "Холбоосын хугацаа дууссан", "Зөвлөхтэйгөө холбогдож шинэ холбоос аваарай."},
	"invalid":           {"", "Холбоос буруу байна", "Имэйл дэх холбоосыг бүтнээр нь нээгээрэй. Асуудал гарвал зөвлөхтэйгөө холбогдоорой."},
	"unavailable":       {"", "Түр саатал гарлаа", "Одоогоор хариуг хүлээн авах боломжгүй байна. Хэдэн минутын дараа дахин оролдоно уу."},
	"need_agree":        {"", "Нөхцөлийг зөвшөөрнө үү", "Баталгаажуулахын өмнө \"Танилцаж, зөвшөөрч байна\" хэсгийг сонгоно уу."},
}

type confirmView struct {
	Token, Number, Fee, ContractURL, Expires string
	Paid                                     bool
	Icon, Title, Text, Back                  string
}

func confirmMessage(w http.ResponseWriter, kind string, status int, back string) error {
	msg, ok := confirmMessages[kind]
	if !ok {
		return errors.New("contract confirmation: unknown message " + kind)
	}
	return renderConfirm(w, status, "message", confirmView{Icon: msg[0], Title: msg[1], Text: msg[2], Back: back})
}

func renderConfirm(w http.ResponseWriter, status int, page string, v confirmView) error {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'")
	w.WriteHeader(status)
	return confirmPages.ExecuteTemplate(w, page, v)
}

var confirmPages = template.Must(template.New("").Parse(`
{{define "head"}}<!doctype html><html lang="mn"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex"><title>{{.}}</title><style>
body{margin:0;font:16px/1.5 system-ui,-apple-system,"Segoe UI",sans-serif;background:#f4f7f2;color:#1f2a1f}
.top{background:#2f6b3a;color:#fff;padding:14px 20px;font-weight:600}
main{max-width:560px;margin:24px auto;padding:0 16px}.card{background:#fff;border-radius:12px;padding:24px;box-shadow:0 1px 3px rgba(0,0,0,.08)}
h1{font-size:22px;margin:0 0 12px}.muted{color:#5d6b5d;font-size:14px}.icon{font-size:40px}
.btn{display:inline-block;border:0;border-radius:8px;padding:12px 20px;font:inherit;font-weight:600;cursor:pointer;text-decoration:none}
.primary{background:#2f6b3a;color:#fff;width:100%;margin-top:12px}.light{background:#e6efe3;color:#1f2a1f}
.danger{background:none;color:#a23b2a;padding:8px 0;font-weight:500}label.agree{display:flex;gap:10px;align-items:flex-start;margin-top:16px}
textarea{width:100%;box-sizing:border-box;border:1px solid #c9d3c6;border-radius:8px;padding:8px;font:inherit}
</style></head><body><div class="top">Эдүлайн Сөүл салбар</div><main><div class="card">{{end}}
{{define "foot"}}</div></main></body></html>{{end}}
{{define "message"}}{{template "head" .Title}}{{if .Icon}}<div class="icon">{{.Icon}}</div>{{end}}<h1>{{.Title}}</h1><p>{{.Text}}</p>{{if .Back}}<p><a href="{{.Back}}">Буцах</a></p>{{end}}{{template "foot"}}{{end}}
{{define "confirm"}}{{template "head" "Гэрээ баталгаажуулах"}}<h1>Гэрээ баталгаажуулах</h1>
<p>Гэрээний дугаар: <strong>{{.Number}}</strong></p>
<p>Бүртгэлийн гэрээний төлбөр: <strong>{{.Fee}}</strong></p>
{{if .Paid}}<p class="muted">Баталгаажуулсны дараа гэрээнд заасан дансанд төлбөрөө шилжүүлнэ.</p>{{else}}<p class="muted">Төлбөр шилжүүлэх шаардлагагүй.</p>{{end}}
{{if .ContractURL}}<p><a class="btn light" href="{{.ContractURL}}" target="_blank" rel="noopener">Гэрээг үзэх</a></p>{{else}}<p class="muted">Гэрээ таны имэйлд хавсаргагдсан.</p>{{end}}
<form method="post"><input type="hidden" name="action" value="confirm">
<label class="agree"><input type="checkbox" name="agree" value="yes" required> <span>Би гэрээний бүх заалттай танилцаж, зөвшөөрч байна.</span></label>
<button class="btn primary" type="submit">Гэрээг баталгаажуулах</button></form>
<p><a class="danger" href="?decline=1">Гэрээнээс татгалзах</a></p>
<p class="muted">Холбоос {{.Expires}} хүртэл хүчинтэй.</p>{{template "foot"}}{{end}}
{{define "decline"}}{{template "head" "Гэрээнээс татгалзах"}}<h1>Гэрээнээс татгалзах уу?</h1>
<p>Гэрээний дугаар: <strong>{{.Number}}</strong></p>
<p>Татгалзвал таны бүртгэл түр зогсч, хариуцсан зөвлөх тань тантай холбогдоно. Дараа нь дахин бүртгүүлэх боломжтой.</p>
<form method="post"><input type="hidden" name="action" value="decline">
<label for="reason">Шалтгаан (заавал биш)</label>
<textarea id="reason" name="reason" rows="3" maxlength="500" placeholder="Жишээ: төлбөрийн нөхцөл, сургуулиа өөрчлөх гэх мэт"></textarea>
<button class="btn danger" type="submit">Тийм, гэрээнээс татгалзах</button></form>
<p><a href="?">Буцах: гэрээг баталгаажуулах</a></p>{{template "foot"}}{{end}}
`))
