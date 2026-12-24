package crm

// The registration forms, in place of eduline-forms (CyberioDev/eduline-forms, a Cloudflare Worker): Үндсэн анги
// (/v1/forms/undsen), Сөүл салбар (/v1/forms/seoul) and Хэлний бэлтгэл (/v1/forms/d4). Same questions, checks, pages
// and browser code (data/forms/form.js and form.css are eduline-forms' own, built from its src/client.js, engine.js
// and assets.js); what changed is where a submission goes: the contact and deal are saved in our database first,
// with our own numbers, and Bitrix24 gets them after (crmsync Create), so a form works while Bitrix24 is down.
//
//   GET  /v1/forms                     the list of forms (for staff)
//   GET  /v1/forms/{slug}              the form; ?t=<token> is a deal's personal link (pre-filled, saved onto that deal)
//   GET  /v1/forms/{slug}/{code.tag}   a consultant's link: a new deal is theirs (forms_consultants.go)
//   POST /v1/forms/{slug}/submit       the answers (JSON)
//   GET|POST /v1/forms/issue           Bitrix24's robot asks for a deal's personal link (FORMS_ISSUE_KEY)
//   GET  /v1/forms/assets/form.js|form.css
//
// Matching, as eduline-forms did (src/crm.js):
//  1. a personal link → the contact and deal it was made for;
//  2. else a contact with the same phone (then e-mail), in our copy or in Bitrix24 → that contact is updated;
//  3. the deal: the link's deal if it is open and in the form's pipeline, else the contact's newest open deal in that
//     pipeline, else a new one;
//  4. a link from another pipeline (the Customer Center, C1) → the new deal keeps its consultant and source, and the
//     old deal is closed (C1 → C1:WON) with a note;
//  5. a consultant's link → they get a new deal; an existing one only while it is still at the pipeline's first stage
//     (otherwise a note says so).
// The parent's phone (Үндсэн анги) goes on a company, as Bitrix24's form did. Every submission leaves a summary of the
// answers on the deal's timeline.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"golang.org/x/time/rate"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const (
	formsPath    = "/v1/forms/"
	formLinkTTL  = 14 * 24 * time.Hour
	fFormLink    = "UF_CRM_1795011715" // the deal's personal form link (every form)
	formMaxBody  = 50_000
	matchLookup  = 4 * time.Second // how long a lookup by phone or e-mail waits for Bitrix24
	formBadInput = "Түр алдаа гарлаа. Хэдэн минутын дараа дахин оролдоно уу."
)

// formCloseOrigin: a personal link's deal in another pipeline is closed here once the student has sent the form.
var formCloseOrigin = map[int]string{1: "C1:WON"}

var (
	//go:embed data/forms/form.js
	formJS []byte
	//go:embed data/forms/form.css
	formCSS []byte
	//go:embed data/forms/logo.svg
	formLogo string // a copy of apps/student/assets/brand/logo-lime.svg

	formAssetVersion = func() string {
		h := sha256.Sum256(append(append([]byte{}, formJS...), formCSS...))
		return hex.EncodeToString(h[:5])
	}()
)

func (m *Module) formRoutes(r chi.Router) {
	limit := newFormLimiter(rate.Every(6*time.Second), 10)
	r = r.With(m.formsOn)
	r.Get("/forms", m.formsIndex)
	r.Get("/forms/assets/{file}", formAsset)
	r.Get("/forms/issue", httpx.H(m.formIssue))
	r.Post("/forms/issue", httpx.H(m.formIssue))
	r.Get("/forms/{slug}", m.formPage)
	r.Get("/forms/{slug}/{ref}", m.formPage)
	r.With(limit.middleware).Post("/forms/{slug}/submit", m.formSubmit)
}

// formsOn answers 404 to every form route until FORMS_ENABLED=1, so a deploy alone opens nothing to the public.
func (m *Module) formsOn(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !m.d.Config.FormsEnabled {
			formMessage(w, "notFound", http.StatusNotFound)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func formAsset(w http.ResponseWriter, r *http.Request) {
	var body []byte
	switch chi.URLParam(r, "file") {
	case "form.js":
		body = formJS
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	case "form.css":
		body = formCSS
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	default:
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(body)
}

// formSchemaFor draws a form's schema now (the Сөүл form suggests the language schools from our copy of list 55).
func (m *Module) formSchemaFor(ctx context.Context, def *formDef) formSchema {
	env := formEnv{PrivacyURL: m.d.Config.FormsPrivacyURL}
	if def.suggestLangSchools {
		env.LangSchools = []string{}
		if opts, err := m.listOptions(ctx, langSchoolIblock); err != nil {
			logWarn(ctx, "crm: forms: language schools not read (the field stays free text)", err)
		} else {
			for _, o := range opts {
				if o.Value != "" {
					env.LangSchools = append(env.LangSchools, o.Value)
				}
			}
		}
	}
	return def.schema(env, time.Now())
}

// ---- pages ----

func (m *Module) formsIndex(w http.ResponseWriter, r *http.Request) {
	var items strings.Builder
	for _, slug := range formSlugs {
		s := regForms[slug].schema(formEnv{}, time.Now())
		fmt.Fprintf(&items, `<li><a class="btn btn-primary" href="%s%s">%s</a></li>`, formsPath, slug, html.EscapeString(s.Title))
	}
	writeFormHTML(w, http.StatusOK, formHead("Эдүлайн | бүртгэлийн формууд")+`<body>`+formTopbar()+
		`<main class="wrap"><section class="intro"><h1>Бүртгэлийн формууд</h1></section><div class="card pad"><ul class="index">`+
		items.String()+`</ul></div>`+formFooter()+`</main></body></html>`)
}

type formBoot struct {
	Slug             string         `json:"slug"`
	SubmitURL        string         `json:"submitUrl"`
	TurnstileSiteKey string         `json:"turnstileSiteKey"`
	Consultant       string         `json:"consultant,omitempty"`
	Token            string         `json:"token,omitempty"`
	DraftKey         string         `json:"draftKey,omitempty"`
	Prefill          map[string]any `json:"prefill,omitempty"`
}

// GET /v1/forms/{slug}[/{ref}][?t=token]. A consultant link that is wrong, retired or for another form still shows
// the form, without the assignment, so a student is never stuck.
func (m *Module) formPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	def := regForms[chi.URLParam(r, "slug")]
	if def == nil {
		formMessage(w, "notFound", http.StatusNotFound)
		return
	}
	ref := chi.URLParam(r, "ref")
	var consultant *formConsultant
	if ref != "" {
		if !reConsultantRef.MatchString(ref) {
			formMessage(w, "notFound", http.StatusNotFound)
			return
		}
		c, reason, err := m.consultantFor(ctx, def.Slug, ref)
		switch {
		case err != nil:
			logWarn(ctx, "crm: forms: consultant link not checked", err)
		case reason != "":
			slog.WarnContext(ctx, "crm: forms: consultant link not used for assignment", "reason", reason)
		default:
			consultant = c
		}
	}
	schema := m.formSchemaFor(ctx, def)
	boot := formBoot{Slug: def.Slug, SubmitURL: formsPath + def.Slug + "/submit", Consultant: ref}
	banner := ""
	if t := r.URL.Query().Get("t"); t != "" {
		link, state, err := m.formLink(ctx, t)
		switch {
		case err != nil:
			logWarn(ctx, "crm: forms: personal link not read", err)
		case state == "ok" && link.Form == def.Slug:
			boot.Token, boot.DraftKey = t, t[len(t)-12:]
			if link.ContactID != 0 {
				boot.Prefill = m.formPrefill(ctx, link.ContactID, schema)
			}
		case state == "expired":
			banner = "Холбоосын хугацаа дууссан байна. Формыг бөглөж болно: мэдээлэл тань мөн адил хүрнэ."
		}
	}
	name := ""
	if consultant != nil {
		name = consultant.Name
	}
	writeFormHTML(w, http.StatusOK, renderFormPage(schema, boot, banner, name))
}

func formHead(title string) string {
	return `<!DOCTYPE html>
<html lang="mn">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<meta name="robots" content="noindex, nofollow">
<meta name="theme-color" content="#15803d">
<title>` + html.EscapeString(title) + `</title>
<link rel="stylesheet" href="` + formsPath + `assets/form.css?v=` + formAssetVersion + `">
</head>`
}

func formTopbar() string {
	return `<header class="topbar"><div class="topbar-in">` + formLogo + `</div></header>`
}

func formFooter() string {
	return `<footer class="foot">Эдүлайн ХХК · Монгол-Солонгос боловсролын зуучлал</footer>`
}

// safeJSON: JSON inside <script type="application/json"> that can't close the tag.
func safeJSON(v any) string {
	b, _ := json.Marshal(v) // json.Marshal escapes <, > and & already
	return strings.NewReplacer("\u2028", "", "\u2029", "").Replace(string(b))
}

func renderFormPage(s formSchema, boot formBoot, banner, consultantName string) string {
	var b strings.Builder
	b.WriteString(formHead(s.Title))
	b.WriteString("\n<body>\n" + formTopbar() + "\n<main class=\"wrap\">\n  <section class=\"intro\">\n")
	b.WriteString("    <h1>" + html.EscapeString(s.Title) + "</h1>\n    <p>" + html.EscapeString(s.Subtitle) + "</p>\n")
	if consultantName != "" {
		b.WriteString(`    <p class="consultant">Таны зөвлөх: <strong>` + html.EscapeString(consultantName) + "</strong></p>\n")
	}
	if banner != "" {
		b.WriteString(`    <p class="banner">` + html.EscapeString(banner) + "</p>\n")
	}
	b.WriteString(`  </section>
  <div id="app" class="card">
    <noscript><p class="pad">Энэ формыг бөглөхийн тулд хөтчийн JavaScript-ийг асаана уу.</p></noscript>
    <div class="loading pad" aria-hidden="true">Ачаалж байна…</div>
  </div>
  ` + formFooter() + `
</main>
<script type="application/json" id="schema">` + safeJSON(s) + `</script>
<script type="application/json" id="boot">` + safeJSON(boot) + `</script>
<script src="` + formsPath + `assets/form.js?v=` + formAssetVersion + `" defer></script>
</body>
</html>`)
	return b.String()
}

var formMessages = map[string][2]string{
	"notFound": {"Хуудас олдсонгүй", "Холбоосоо шалгаад дахин оролдоно уу."},
	"error":    {"Түр алдаа гарлаа", "Хэдэн минутын дараа дахин оролдоно уу. Асуудал үргэлжилбэл зөвлөхтэйгөө холбогдоорой."},
}

func formMessage(w http.ResponseWriter, kind string, status int) {
	t, ok := formMessages[kind]
	if !ok {
		t = formMessages["error"]
	}
	writeFormHTML(w, status, formHead(t[0])+"<body>"+formTopbar()+`<main class="wrap"><div class="card pad center">
<h1>`+html.EscapeString(t[0])+`</h1><p>`+html.EscapeString(t[1])+`</p></div>`+formFooter()+`</main></body></html>`)
}

func writeFormHTML(w http.ResponseWriter, status int, body string) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer") // personal links carry a token
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; frame-src 'none'; style-src 'self'; "+
		"img-src 'self' data: https:; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

// formPrefill: what the contact already has, for a personal link.
func (m *Module) formPrefill(ctx context.Context, contactID int64, s formSchema) map[string]any {
	var c map[string]any
	if err := m.copy.Call(ctx, "crm.contact.get", map[string]any{"id": contactID}, &c); err != nil || c == nil {
		return nil
	}
	out := map[string]any{}
	if v := str(c["LAST_NAME"]); v != "" {
		out["lastName"] = v
	}
	if v := str(c["NAME"]); v != "" {
		out["firstName"] = v
	}
	if v := str(c["BIRTHDATE"]); len(v) >= 10 {
		out["birthdate"] = v[:10]
	}
	if g := jsString(c[fFormGender]); g != "" {
		for _, o := range questionsByID(s)["gender"].Options {
			if o.B24 == g {
				out["gender"] = o.Value
			}
		}
	}
	if p := splitFormPhone(firstMulti(c["PHONE"])); p != nil {
		out["phone"] = p
	}
	if e := firstMulti(c["EMAIL"]); e != "" {
		out["email"] = e
	}
	return out
}

func firstMulti(v any) string {
	list, _ := v.([]any)
	for _, x := range list {
		if e, ok := x.(map[string]any); ok && str(e["VALUE"]) != "" {
			return str(e["VALUE"])
		}
	}
	return ""
}

func splitFormPhone(value string) map[string]any {
	v := strings.TrimSpace(value)
	d := reNonDigit.ReplaceAllString(v, "")
	switch {
	case strings.HasPrefix(v, "+976") || (strings.HasPrefix(d, "976") && len(d) == 11):
		return map[string]any{"cc": "976", "number": d[3:]}
	case strings.HasPrefix(v, "+82") || (strings.HasPrefix(d, "82") && len(d) >= 11):
		return map[string]any{"cc": "82", "number": "0" + d[2:]}
	case regexp.MustCompile(`^01\d{8,9}$`).MatchString(d):
		return map[string]any{"cc": "82", "number": d}
	case reMnMobile.MatchString(d):
		return map[string]any{"cc": "976", "number": d}
	case d != "":
		return map[string]any{"cc": "other", "number": "+" + d}
	}
	return nil
}

// ---- personal links ----

type formLinkRow struct {
	Form      string
	DealID    int64
	ContactID int64
}

// formLink: a personal link's deal and its state: ok, expired or invalid.
func (m *Module) formLink(ctx context.Context, token string) (*formLinkRow, string, error) {
	if len(token) < 30 || len(token) > 64 {
		return nil, "invalid", nil
	}
	var l formLinkRow
	var contact *int64
	var expires time.Time
	err := m.d.DB.QueryRow(ctx, `select form, deal_id, contact_id, expires_at from app.form_links where token = $1`, token).
		Scan(&l.Form, &l.DealID, &contact, &expires)
	if db.IsNoRows(err) {
		return nil, "invalid", nil
	}
	if err != nil {
		return nil, "", err
	}
	if contact != nil {
		l.ContactID = *contact
	}
	if time.Now().After(expires) {
		return &l, "expired", nil
	}
	return &l, "ok", nil
}

// issueFormLink makes a deal's personal link for a form and returns it.
func (m *Module) issueFormLink(ctx context.Context, slug string, dealID, contactID int64) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	if _, err := m.d.DB.Exec(ctx, `insert into app.form_links (token, form, deal_id, contact_id, expires_at) values ($1, $2, $3, nullif($4, 0), $5)`,
		token, slug, dealID, contactID, time.Now().Add(formLinkTTL)); err != nil {
		return "", err
	}
	return m.d.Config.PublicURL + formsPath + slug + "?t=" + token, nil
}

// GET|POST /v1/forms/issue?deal=<ID>&form=<slug>&key=<FORMS_ISSUE_KEY>: Bitrix24's robot (237 at C1 ИЛГЭЭХ, as it
// called eduline-forms' /issue) asks for a deal's personal link; it is saved on the deal (UF_CRM_1795011715).
func (m *Module) formIssue(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	q := r.URL.Query()
	dealID, slug, key := q.Get("deal"), q.Get("form"), q.Get("key")
	if key == "" {
		key = r.Header.Get("X-Issue-Key")
	}
	if r.Method == http.MethodPost && (dealID == "" || slug == "" || key == "") {
		if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); strings.Contains(ct, "form") {
			r.Body = http.MaxBytesReader(w, r.Body, 10_000)
			if err := r.ParseForm(); err == nil {
				dealID, slug, key = firstOf(dealID, r.PostForm.Get("deal")), firstOf(slug, r.PostForm.Get("form")), firstOf(key, r.PostForm.Get("key"))
			}
		}
	}
	if !keyMatches(key, m.d.Config.FormsIssueKey) {
		return formJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "forbidden"})
	}
	def := regForms[slug]
	if def == nil {
		return formJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "unknown_form"})
	}
	id, err := strconv.ParseInt(dealID, 10, 64)
	if err != nil || id <= 0 || len(dealID) > 12 {
		return formJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid_deal"})
	}
	_, err = m.formLinkForDeal(ctx, def, id)
	if errors.Is(err, httpx.ErrNotFound) {
		return formJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "deal_not_found"})
	}
	if err != nil {
		logWarn(ctx, "crm: forms: personal link not made", err)
		return formJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "server_error", "message": formBadInput})
	}
	return formJSON(w, http.StatusOK, map[string]any{"ok": true, "deal": id, "form": def.Slug, "saved": true})
}

// formLinkForDeal makes the deal's personal link and saves it on the deal (ours first where our copy has the deal).
func (m *Module) formLinkForDeal(ctx context.Context, def *formDef, id int64) (string, error) {
	deal, _, err := m.pageItem(ctx, 2, id)
	if err != nil {
		return "", err
	}
	link, err := m.issueFormLink(ctx, def.Slug, num(deal["id"]), num(deal["contactId"]))
	if err != nil {
		return "", err
	}
	return link, m.tellBitrix(ctx, deal, map[string]any{fFormLink: link}, "", "form.link")
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func keyMatches(got, want string) bool {
	if want == "" || got == "" {
		return false
	}
	g, w := sha256.Sum256([]byte(got)), sha256.Sum256([]byte(want))
	return g == w
}

func formJSON(w http.ResponseWriter, status int, v any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(v)
}

// ---- submission ----

type formBody struct {
	Answers    json.RawMessage `json:"answers"`
	Token      any             `json:"token"`
	Consultant any             `json:"consultant"`
	HP         any             `json:"hp"`
	Elapsed    any             `json:"elapsed"`
}

// POST /v1/forms/{slug}/submit {answers, token, consultant, hp, elapsed}: {ok, action} or {ok: false, error, errors}.
func (m *Module) formSubmit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	fail := func(status int, code, msg string) {
		body := map[string]any{"ok": false, "error": code}
		if msg != "" {
			body["message"] = msg
		}
		_ = formJSON(w, status, body)
	}
	def := regForms[chi.URLParam(r, "slug")]
	if def == nil {
		fail(http.StatusNotFound, "unknown_form", "")
		return
	}
	if o := r.Header.Get("Origin"); o != "" {
		if u, err := url.Parse(m.d.Config.PublicURL); err != nil || !strings.EqualFold(o, u.Scheme+"://"+u.Host) {
			fail(http.StatusForbidden, "forbidden", "")
			return
		}
	}
	if !strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		fail(http.StatusUnsupportedMediaType, "bad_request", "")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, formMaxBody+1))
	if err != nil {
		fail(http.StatusBadRequest, "bad_request", "")
		return
	}
	if len(raw) > formMaxBody {
		fail(http.StatusRequestEntityTooLarge, "too_large", "")
		return
	}
	var body formBody
	if err := json.Unmarshal(raw, &body); err != nil {
		fail(http.StatusBadRequest, "bad_request", "")
		return
	}
	// Spam: the hidden field, and a form filled faster than a person can.
	if jsTruthy(body.HP) != "" {
		_ = formJSON(w, http.StatusOK, map[string]any{"ok": true}) // a bot is told it worked
		return
	}
	if elapsed, _ := body.Elapsed.(float64); elapsed < m.d.Config.FormsMinFillSeconds*1000 {
		fail(http.StatusTooManyRequests, "too_fast", "Хэтэрхий хурдан илгээлээ. Дахин оролдоно уу.")
		return
	}
	schema := m.formSchemaFor(ctx, def)
	answers, errs := evaluateForm(schema, decodeAnswers(body.Answers), time.Now())
	if len(errs) > 0 {
		_ = formJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "invalid", "errors": errs})
		return
	}
	var link *formLinkRow
	if t, _ := body.Token.(string); t != "" {
		l, state, err := m.formLink(ctx, t)
		if err != nil {
			logWarn(ctx, "crm: forms: personal link not read", err)
			fail(http.StatusInternalServerError, "server_error", formBadInput)
			return
		}
		if state == "ok" && l.Form == def.Slug {
			link = l // expired or another form's: taken as a form sent without one
		}
	}
	var consultant *formConsultant
	note := ""
	if ref, _ := body.Consultant.(string); ref != "" {
		c, reason, err := m.consultantFor(ctx, def.Slug, ref)
		switch {
		case err != nil:
			logWarn(ctx, "crm: forms: consultant link not checked", err)
		case reason == "":
			consultant = c
		case reason == "inactive":
			note = fmt.Sprintf("Идэвхгүй зөвлөхийн холбоосоор бөглөсөн (%s). Хариуцагчийг автоматаар оноогоогүй.", c.Name)
		}
	}
	res, err := m.processForm(ctx, def, schema, answers, link, consultant, note)
	if err != nil {
		logWarn(ctx, "crm: forms: submission not saved", err)
		fail(http.StatusServiceUnavailable, "server_error", formBadInput)
		return
	}
	_ = formJSON(w, http.StatusOK, map[string]any{"ok": true, "action": res.Action})
}

type formResult struct {
	DealID, ContactID int64
	Action            string // created | updated
	ContactCreated    bool
	OriginClosed      bool
}

var errFormsNeedCopy = errors.New("crm: forms need our copy of deals and contacts (CRM_MIRROR)")

// processForm turns checked answers into our contact and deal (see the top of this file).
func (m *Module) processForm(ctx context.Context, def *formDef, schema formSchema, answers formAnswers, link *formLinkRow,
	consultant *formConsultant, consultantNote string) (formResult, error) {
	var res formResult
	if m.copy == nil || !m.copy.Holds(ctx, 2) || !m.copy.Holds(ctx, contactType) {
		return res, errFormsNeedCopy
	}
	out := def.build(answers, schema)
	var notes []string
	if consultantNote != "" {
		notes = append(notes, consultantNote)
	}
	notes = append(notes, m.formLookups(ctx, out)...)

	// 1. A personal link's deal and contact.
	var origin item
	var contactID int64
	if link != nil {
		if it, _, err := m.pageItem(ctx, 2, link.DealID); err == nil {
			origin = it
		} else if !errors.Is(err, httpx.ErrNotFound) {
			// Most links are for a Customer Center deal, which only Bitrix24 has. The form must not wait for it.
			logWarn(ctx, "crm: forms: the link's deal not read", err)
			notes = append(notes, fmt.Sprintf("Хувийн холбоосын хэлэлцээрийг (#%d) Bitrix24-өөс уншиж чадсангүй. Гараар шалгаж хаана уу.", link.DealID))
		}
		if link.ContactID != 0 {
			c, _, err := m.formContact(ctx, link.ContactID)
			if err != nil {
				logWarn(ctx, "crm: forms: the link's contact not read", err)
			}
			if c != nil || err != nil { // it was there when the link was made: only a clear "not found" drops it
				contactID = link.ContactID
			}
		}
	}

	// 2. The contact.
	matches, asked, err := m.formMatches(ctx, out.Phone, out.Email)
	if err != nil {
		return res, err
	}
	if !asked && contactID == 0 && len(matches) == 0 {
		notes = append(notes, "Bitrix24 хариу өгөөгүй тул ижил утас/и-мэйлтэй харилцагч байгаа эсэхийг бүрэн шалгаж чадсангүй. Давхардсан эсэхийг шалгана уу.")
	}
	if contactID == 0 && len(matches) > 0 {
		contactID = matches[0]
	}
	var others []string
	for _, id := range matches {
		if id != contactID {
			others = append(others, "#"+strconv.FormatInt(id, 10))
		}
	}
	if len(others) > 0 {
		notes = append(notes, fmt.Sprintf("Ижил утас/и-мэйлтэй өөр харилцагч байна: %s. Нэгтгэх эсэхийг шалгана уу.", strings.Join(others, ", ")))
	}
	contactFields := cleanFormFields(out.Contact)
	who := Unsent{Via: "webhook", Action: "form." + def.Slug}
	if contactID != 0 {
		existing, held, err := m.formContact(ctx, contactID)
		if err != nil {
			logWarn(ctx, "crm: forms: the contact not read", err)
		}
		if phones, add := withMulti(existing["PHONE"], out.Phone.E164, "MOBILE", phoneMatches(out.Phone)); add {
			contactFields["PHONE"] = phones
		}
		if emails, add := withMulti(existing["EMAIL"], out.Email, "HOME", func(v string) bool { return strings.EqualFold(strings.TrimSpace(v), out.Email) }); add {
			contactFields["EMAIL"] = emails
		}
		d := LogData{Title: formPersonName(out), Changes: formChanges(existing, contactFields), Via: "webhook"}
		c := who
		c.EntityTypeID, c.ItemID, c.ContactID, c.Fields, c.Log = contactType, contactID, contactID, contactFields, d
		if held {
			if held, err = m.copy.Save(ctx, []Unsent{c}, func(tx pgx.Tx) error { return m.logTx(ctx, tx, c.Action, contactType, contactID, d) }); err != nil {
				return res, err
			}
		}
		if !held { // only Bitrix24 has them (a Customer Center lead): written there
			if err == nil {
				err = m.copy.CallAs(ctx, "", "crm.contact.update", map[string]any{"id": contactID, "fields": contactFields}, nil)
			}
			if err != nil {
				logWarn(ctx, "crm: forms: contact not updated", err)
				notes = append(notes, "Харилцагчийн мэдээллийг Bitrix24 дээр шинэчилж чадсангүй. Доорх хариултаас гараар оруулна уу.")
			} else {
				m.logAction(ctx, c.Action, contactType, contactID, d)
			}
		}
	} else {
		contactFields["PHONE"] = []any{map[string]any{"VALUE": out.Phone.E164, "VALUE_TYPE": "MOBILE"}}
		contactFields["EMAIL"] = []any{map[string]any{"VALUE": out.Email, "VALUE_TYPE": "HOME"}}
		contactFields["SOURCE_ID"], contactFields["SOURCE_DESCRIPTION"] = "WEBFORM", schema.Title
		if consultant != nil {
			contactFields["ASSIGNED_BY_ID"] = consultant.UserID
		}
		d := LogData{Title: formPersonName(out), Via: "webhook"}
		find := map[string]any{"NAME": out.Contact["NAME"], "LAST_NAME": out.Contact["LAST_NAME"]}
		c := who
		c.Log = d
		id, err := m.copy.Create(ctx, contactType, contactFields, find, c, func(tx pgx.Tx, id int64) error {
			return m.logTx(ctx, tx, c.Action, contactType, id, d)
		})
		if err != nil {
			return res, err
		}
		contactID, res.ContactCreated = id, true
	}
	res.ContactID = contactID

	// 3. The deal to fill.
	p := m.portalNow(ctx, false).Portal
	originOpen := origin != nil && formStageOpen(p, str(origin["stageId"]))
	var deal item
	if originOpen && num(origin["categoryId"]) == int64(out.CategoryID) {
		deal = origin
	}
	if deal == nil {
		if deal, err = m.formOpenDeal(ctx, p, contactID, out.CategoryID); err != nil {
			return res, err
		}
	}

	// The parent's phone, on a company as Bitrix24's form did.
	var companyID int64
	if deal != nil {
		companyID = num(deal["companyId"])
	}
	if out.ParentPhone != nil {
		if companyID > 0 {
			if n := m.formCompanyPhone(ctx, companyID, *out.ParentPhone); n != "" {
				notes = append(notes, n)
			}
		} else {
			fields := map[string]any{"TITLE": formPersonName(out) + " — эцэг/эх",
				"PHONE": []any{map[string]any{"VALUE": out.ParentPhone.E164, "VALUE_TYPE": "MOBILE"}}}
			d := LogData{Title: str(fields["TITLE"]), Via: "webhook"}
			c := who
			c.ContactID, c.Log = contactID, d
			if companyID, err = m.copy.Create(ctx, companyType, fields, map[string]any{"TITLE": fields["TITLE"]}, c,
				func(tx pgx.Tx, id int64) error { return m.logTx(ctx, tx, c.Action, companyType, id, d) }); err != nil {
				return res, err
			}
		}
	}

	dealFields := cleanFormFields(out.Deal)
	if companyID > 0 {
		dealFields["companyId"] = companyID
	}
	if deal != nil {
		res.DealID, res.Action = num(deal["id"]), "updated"
		if num(deal["contactId"]) != contactID {
			dealFields["contactId"] = contactID
		}
		if consultant != nil && num(deal["assignedById"]) != consultant.UserID {
			if str(deal["stageId"]) == out.StageID {
				dealFields["assignedById"] = consultant.UserID
			} else {
				notes = append(notes, consultant.Name+" зөвлөхийн холбоосоор бөглөсөн, гэхдээ хэлэлцээр аль хэдийн ажиллагдаж байгаа тул хариуцагчийг өөрчлөөгүй. Шаардлагатай бол гараар шилжүүлнэ үү.")
			}
		}
	} else {
		title := formPersonName(out) + " - " + out.TitleSuffix
		dealFields["title"], dealFields["categoryId"], dealFields["stageId"], dealFields["contactId"] = title, out.CategoryID, out.StageID, contactID
		dealFields["sourceId"], dealFields["sourceDescription"] = "WEBFORM", schema.Title
		if originOpen && str(origin["sourceId"]) != "" {
			dealFields["sourceId"] = str(origin["sourceId"])
		}
		switch {
		case consultant != nil:
			dealFields["assignedById"] = consultant.UserID
		case originOpen && num(origin["assignedById"]) > 0:
			dealFields["assignedById"] = num(origin["assignedById"])
		case def.defaultResponsible > 0:
			dealFields["assignedById"] = def.defaultResponsible
		}
		d := LogData{Title: title, Via: "webhook"}
		c := who
		c.ContactID, c.Log = contactID, d
		find := map[string]any{"categoryId": out.CategoryID, "contactId": contactID, "title": title}
		id, err := m.copy.Create(ctx, 2, dealFields, find, c, func(tx pgx.Tx, id int64) error { return m.logTx(ctx, tx, c.Action, 2, id, d) })
		if err != nil {
			return res, err
		}
		res.DealID, res.Action = id, "created"
		dealFields = nil
	}

	// 4. A personal link's deal in another pipeline: a note, and closed where that pipeline says so.
	if originOpen && num(origin["id"]) != res.DealID {
		note := fmt.Sprintf("📝 Оюутан \"%s\" формыг бөглөсөн. Шинэ хэлэлцээр: #%d.", schema.Title, res.DealID)
		fields := map[string]any{}
		if stage := formCloseOrigin[int(num(origin["categoryId"]))]; stage != "" {
			fields["stageId"] = stage
			res.OriginClosed = true
		}
		if err := m.tellBitrix(ctx, origin, fields, note, "form.origin"); err != nil {
			logWarn(ctx, "crm: forms: the link's deal not closed", err) // the new deal is saved; staff close it
			res.OriginClosed = false
		}
	}

	// 5. The answers on the deal's timeline (and the changes to an existing deal).
	var via []string
	if link != nil {
		s := "Хувийн холбоосоор"
		if origin != nil {
			s += fmt.Sprintf(" (хэлэлцээр #%d-аас)", num(origin["id"]))
		}
		via = append(via, s)
	}
	if consultant != nil {
		via = append(via, "Зөвлөхийн холбоосоор: "+consultant.Name)
	}
	if len(via) == 0 {
		via = []string{"Ерөнхий холбоосоор"}
	}
	summary := formSummary(schema, answers, strings.Join(via, " · "), notes)
	target := deal
	if target == nil {
		target = item{"id": res.DealID, "contactId": contactID, "title": dealFields["title"]}
	}
	if err := m.tellBitrix(ctx, target, dealFields, summary, "form."+def.Slug); err != nil {
		return res, err
	}
	var consultantCode *string
	if consultant != nil {
		consultantCode = &consultant.Code
	}
	if _, err := m.d.DB.Exec(ctx, `insert into app.form_submissions (form, deal_id, contact_id, action, via, consultant) values ($1, $2, $3, $4, $5, $6)`,
		def.Slug, res.DealID, contactID, res.Action, strings.Join(via, " · "), consultantCode); err != nil {
		logWarn(ctx, "crm: forms: submission not noted", err)
	}
	// The parent's phone is a column of the consultants' table too.
	if out.ParentPhone != nil {
		if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
			return setOwn(ctx, tx, res.DealID, ownParentPhone, out.ParentPhone.E164, "")
		}); err != nil {
			logWarn(ctx, "crm: forms: parent's phone not kept for the table", err)
		}
	}
	m.Bump(2)
	m.Bump(contactType)
	return res, nil
}

const (
	contactType = 3
	companyType = 4
)

func formPersonName(out formOutcome) string {
	return strings.TrimSpace(str(out.Contact["LAST_NAME"]) + " " + str(out.Contact["NAME"]))
}

func cleanFormFields(in map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range in {
		if v == nil || v == "" {
			continue
		}
		out[k] = v
	}
	return out
}

func formChanges(before item, after map[string]any) []Change {
	var out []Change
	for _, k := range sortedKeys(after) {
		out = append(out, Change{Code: k, Label: k, Before: before[k], After: after[k]})
	}
	return out
}

// formStageOpen: the stage is still being worked (not won or lost).
func formStageOpen(p *Portal, stageID string) bool {
	if st := p.StageOf(stageID); st != nil {
		return st.Semantics == "process" || st.Semantics == ""
	}
	return stageID != "" && !strings.HasSuffix(stageID, ":WON") && !strings.HasSuffix(stageID, ":LOSE") && stageID != "WON" && stageID != "LOSE"
}

// formContact: a contact from our copy (held), else from Bitrix24: people who only called or wrote have no copy here
// (crmsync leaves the Customer Center out). nil when it is gone; an error when Bitrix24 can't say.
func (m *Module) formContact(ctx context.Context, id int64) (c item, held bool, err error) {
	var raw []byte
	err = m.d.DB.QueryRow(ctx, `select fields from app.crm_records where entity_type_id = 3 and id = $1 and deleted_at is null`, id).Scan(&raw)
	if err == nil {
		return c, true, json.Unmarshal(raw, &c)
	}
	if !db.IsNoRows(err) {
		return nil, false, err
	}
	err = m.live().Call(ctx, "crm.contact.get", map[string]any{"id": id}, &c)
	if err != nil && (errors.Is(bitrixErr(err), httpx.ErrNotFound) || strings.Contains(strings.ToLower(err.Error()), "not found")) {
		return nil, false, nil
	}
	return c, false, err
}

// formMatches: contacts with the phone, then the e-mail: each in our copy, then in Bitrix24 when the copy has none, as
// sign-up linking does. asked is false when Bitrix24 couldn't answer: the form is saved all the same.
func (m *Module) formMatches(ctx context.Context, phone formPhone, email string) (ids []int64, asked bool, err error) {
	asked = true
	emails := []string{}
	if email != "" {
		emails = append(emails, email)
	}
	for _, by := range []struct {
		kind   string
		values []string
	}{{"PHONE", formPhoneVariants(phone)}, {"EMAIL", emails}} {
		if len(by.values) == 0 {
			continue
		}
		found, err := findByComm(ctx, m.copy, by.kind, by.values)
		if err != nil {
			return nil, asked, err
		}
		if len(found) == 0 && asked {
			// A person waits for the answer: a Bitrix24 that hangs counts as not asked.
			liveCtx, cancel := context.WithTimeout(ctx, matchLookup)
			found, err = findByComm(liveCtx, m.live(), by.kind, by.values)
			cancel()
			if err != nil {
				logWarn(ctx, "crm: forms: Bitrix24 not asked for the contact", err)
				asked = false
			}
		}
		for _, id := range found {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	return ids, asked, nil
}

func findByComm(ctx context.Context, bx Reader, kind string, values []string) ([]int64, error) {
	var raw json.RawMessage
	if err := bx.Call(ctx, "crm.duplicate.findbycomm", map[string]any{"entity_type": "CONTACT", "type": kind, "values": values}, &raw); err != nil {
		return nil, err
	}
	var got struct {
		CONTACT []flexInt `json:"CONTACT"`
	}
	if strings.HasPrefix(strings.TrimSpace(string(raw)), "{") { // [] when there is none
		if err := json.Unmarshal(raw, &got); err != nil {
			return nil, err
		}
	}
	ids := make([]int64, len(got.CONTACT))
	for i, id := range got.CONTACT {
		ids[i] = int64(id)
	}
	return ids, nil
}

// formPhoneVariants: the ways staff may have typed the number.
func formPhoneVariants(p formPhone) []string {
	if p.E164 == "" {
		return nil
	}
	v := []string{p.E164, reNonDigit.ReplaceAllString(p.E164, ""), p.National}
	switch {
	case strings.HasPrefix(p.E164, "+82") && len(p.National) == 11:
		n := p.National
		v = append(v, n[:3]+"-"+n[3:7]+"-"+n[7:])
	case strings.HasPrefix(p.E164, "+976") && len(p.National) == 8:
		v = append(v, p.National[:4]+" "+p.National[4:])
	}
	var out []string
	for _, x := range v {
		if x != "" && !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

func phoneMatches(p formPhone) func(string) bool {
	tail := strings.TrimPrefix(p.National, "0")
	return func(v string) bool { return tail != "" && strings.HasSuffix(reNonDigit.ReplaceAllString(v, ""), tail) }
}

// withMulti: a contact's phones or e-mails with value added, unless one already matches (add false then).
func withMulti(existing any, value, valueType string, same func(string) bool) ([]any, bool) {
	list, _ := existing.([]any)
	for _, x := range list {
		if e, ok := x.(map[string]any); ok && same(str(e["VALUE"])) {
			return nil, false
		}
	}
	out := slices.Clone(list)
	return append(out, map[string]any{"VALUE": value, "VALUE_TYPE": valueType}), true
}

// formOpenDeal: the contact's newest open deal in the pipeline, from our copy.
func (m *Module) formOpenDeal(ctx context.Context, p *Portal, contactID int64, category int) (item, error) {
	deals, err := m.contactDeals(ctx, contactID)
	if err != nil {
		return nil, err
	}
	for _, it := range deals {
		if num(it["categoryId"]) == int64(category) && formStageOpen(p, str(it["stageId"])) {
			return it, nil
		}
	}
	return nil, nil
}

// contactDeals: the contact's deals in our copy, newest first.
func (m *Module) contactDeals(ctx context.Context, contactID int64) ([]item, error) {
	rows, err := m.d.DB.Query(ctx, `select fields from app.crm_records where entity_type_id = 2 and deleted_at is null
		and fields->>'contactId' = $1 order by id desc`, strconv.FormatInt(contactID, 10))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (it item, err error) {
		var raw []byte
		if err := r.Scan(&raw); err != nil {
			return nil, err
		}
		return it, json.Unmarshal(raw, &it)
	})
}

// formCompanyPhone adds the parent's phone to the deal's company (Bitrix24 itself: companies aren't copied). A
// failure is a note on the deal, never a lost form.
func (m *Module) formCompanyPhone(ctx context.Context, companyID int64, phone formPhone) string {
	var c map[string]any
	err := m.live().Call(ctx, "crm.company.get", map[string]any{"id": companyID}, &c)
	if err == nil {
		if phones, add := withMulti(c["PHONE"], phone.E164, "MOBILE", phoneMatches(phone)); add {
			err = m.live().Call(ctx, "crm.company.update", map[string]any{"id": companyID, "fields": map[string]any{"PHONE": phones[len(phones)-1:]}}, nil)
		}
	}
	if err != nil {
		logWarn(ctx, "crm: forms: parent's phone not added to the company", err)
		return "Эцэг/эхийн утас (" + phone.E164 + ") компанид нэмэгдсэнгүй. Гараар нэмнэ үү."
	}
	return ""
}

// formLookups sets the list fields chosen by name; what can't be found is a note, never a lost form.
func (m *Module) formLookups(ctx context.Context, out formOutcome) []string {
	var notes []string
	p := m.portalNow(ctx, false).Portal
	for _, l := range out.Lookups {
		if l.Iblock != 0 {
			want := strings.ToLower(strings.Join(l.Names, ""))
			opts, err := m.listOptions(ctx, l.Iblock)
			if err != nil {
				logWarn(ctx, "crm: forms: list not read", err)
				notes = append(notes, fmt.Sprintf("\"%s\" жагсаалтаас тохируулж чадсангүй. Талбарыг гараар сонгоно уу.", strings.Join(l.Names, "")))
				continue
			}
			i := slices.IndexFunc(opts, func(o Option) bool { return strings.ToLower(o.Value) == want })
			if i < 0 {
				i = slices.IndexFunc(opts, func(o Option) bool { return strings.HasPrefix(strings.ToLower(o.Value), want) })
			}
			if i < 0 {
				notes = append(notes, fmt.Sprintf("\"%s\" жагсаалтаас олдсонгүй. Талбарыг гараар сонгоно уу.", strings.Join(l.Names, "")))
				continue
			}
			out.Deal[l.Field] = opts[i].ID
			continue
		}
		opts := m.fieldOptions(ctx, p, l.Field)
		if len(opts) == 0 {
			notes = append(notes, fmt.Sprintf("\"%s\" талбарыг тохируулж чадсангүй. Гараар сонгоно уу.", l.Label))
			continue
		}
		byName := func(n string) *Option {
			if n == "" {
				return nil
			}
			for i := range opts {
				if strings.EqualFold(opts[i].Value, n) {
					return &opts[i]
				}
			}
			return nil
		}
		var ids []any
		var missing []string
		fallback := byName(l.Fallback)
		for _, n := range l.Names {
			hit := byName(n)
			if hit == nil {
				missing = append(missing, n)
				hit = fallback
			}
			if hit != nil && !slices.Contains(ids, any(hit.ID)) {
				ids = append(ids, hit.ID)
			}
		}
		if len(ids) > 0 {
			if l.Single {
				out.Deal[l.Field] = ids[0]
			} else {
				out.Deal[l.Field] = ids
			}
		}
		if len(missing) > 0 && !(l.Quiet && fallback != nil) {
			saved := "бөглөөгүй,"
			if fallback != nil {
				saved = "\"" + l.Fallback + "\" гэж"
			}
			n := fmt.Sprintf("\"%s\" талбарт %s сонголт байхгүй тул %s хадгаллаа.", l.Label, strings.Join(missing, ", "), saved)
			if l.Hint != "" {
				n += " " + l.Hint
			}
			notes = append(notes, n)
		}
	}
	return notes
}

// formSummary: the answers as a timeline comment.
func formSummary(s formSchema, answers formAnswers, via string, notes []string) string {
	lines := []string{"[b]📝 Бүртгэлийн форм: " + s.Title + "[/b]", via, ""}
	for _, st := range s.Steps {
		var rows []string
		for _, q := range st.Questions {
			if q.Type == "note" || q.Type == "consent" || !answers.has(q.ID) {
				continue
			}
			rows = append(rows, strings.TrimSuffix(q.Label, "?")+": "+displayValue(q, answers[q.ID]))
		}
		if len(rows) > 0 {
			lines = append(lines, "[b]"+st.Title+"[/b]")
			lines = append(lines, rows...)
			lines = append(lines, "")
		}
	}
	if len(notes) > 0 {
		lines = append(lines, "[b]Анхаарах[/b]")
		for _, n := range notes {
			lines = append(lines, "• "+n)
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// ---- a small limit on submissions per address ----

type formLimiter struct {
	every rate.Limit
	burst int
	mu    sync.Mutex
	ips   map[string]*rate.Limiter
}

func newFormLimiter(every rate.Limit, burst int) *formLimiter {
	return &formLimiter{every: every, burst: burst, ips: map[string]*rate.Limiter{}}
}

func (l *formLimiter) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := httpx.IP(r)
		l.mu.Lock()
		if len(l.ips) > 10_000 {
			l.ips = map[string]*rate.Limiter{}
		}
		lim, ok := l.ips[ip]
		if !ok {
			lim = rate.NewLimiter(l.every, l.burst)
			l.ips[ip] = lim
		}
		l.mu.Unlock()
		if !lim.Allow() {
			_ = formJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "error": "too_many", "message": "Хэт олон удаа илгээлээ. Түр хүлээгээд дахин оролдоно уу."})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// formLink is the robots' FormLink: a new personal link, saved on the record like any robot change.
func (r *bpRun) formLink(n bpNode) error {
	note := "personal link to the " + n.Key + " form"
	if regForms[n.Key] == nil {
		return r.mark(r.m.d.DB, n, "failed", nil, "no form "+n.Key)
	}
	if r.e.Preview {
		return r.mark(r.m.d.DB, n, "would", nil, note)
	}
	if !r.m.d.Config.FormsEnabled {
		return r.mark(r.m.d.DB, n, "failed", nil, "the forms are off (FORMS_ENABLED)")
	}
	link, err := r.m.issueFormLink(r.ctx, n.Key, r.e.ID, num(r.e.Item["contactId"]))
	if err != nil {
		return err
	}
	return r.save(n, map[string]any{fFormLink: link}, note)
}
