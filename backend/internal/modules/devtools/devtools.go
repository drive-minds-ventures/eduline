// Package devtools — a tiny page for moving TEST deals between Bitrix24 stages, so we can see the app
// react without access to Bitrix's own screens. Page: GET /dev/bitrix. API: /admin/v1/dev/bitrix/...
//
// Guardrails (live CRM, robots fire on stage moves):
//   - only when DEV_TOOLS_ENABLED=true, and never with APP_ENV=prod
//   - admin staff only; every write goes to app.audit_log
//   - only deals whose contact's first name starts with "test" (server-side check on every write)
//
// A stage move then runs the same path as a real consultant's move arriving through the Bitrix webhook:
// a bitrix.event job → cache invalidated → the linked student is notified (modules/journey).
package devtools

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

//go:embed page.html
var page []byte

type Module struct{ d *deps.Deps }

func New(d *deps.Deps) *Module { return &Module{d: d} }

func (m *Module) Enabled() bool { return m.d.Config.DevToolsEnabled && !m.d.Config.IsProd() }

// Page is served without a token (it has its own login form); every call it makes needs an admin token.
func (m *Module) Page(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(page) //nolint:errcheck
}

func (m *Module) Routes(chi.Router) {}

func (m *Module) AdminRoutes(r chi.Router) {
	if !m.Enabled() {
		return
	}
	r.Route("/dev/bitrix", func(r chi.Router) {
		r.Use(auth.RequireStaff(auth.RoleAdmin))
		r.Get("/students", httpx.H(m.students))
		r.Get("/deals", httpx.H(m.searchDeals))
		r.Get("/deals/{id}", httpx.H(m.deal))
		r.Post("/deals/{id}/stage", httpx.H(m.moveStage))
		r.Post("/link", httpx.H(m.link))
	})
}

/* ───────────── Reads ───────────── */

type linkedStudent struct {
	AccountID string  `json:"accountId"`
	Email     *string `json:"email"`
	Name      string  `json:"name"`
	Group     *string `json:"group"`
	ContactID *int64  `json:"contactId"`
	DealID    *int64  `json:"dealId"`
}

// GET /students — app student accounts and their Bitrix link (for "which deal is my phone showing?").
func (m *Module) students(w http.ResponseWriter, r *http.Request) error {
	rows, err := m.d.DB.Query(r.Context(), `
		select a.id, a.email, trim(s.first_name || ' ' || s.last_name), s.group_id, s.bitrix_contact_id, s.bitrix_deal_id
		from app.students s join app.accounts a on a.id = s.account_id
		where a.deleted_at is null and a.kind = 'student' order by a.email`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []linkedStudent{}
	for rows.Next() {
		var s linkedStudent
		if err := rows.Scan(&s.AccountID, &s.Email, &s.Name, &s.Group, &s.ContactID, &s.DealID); err != nil {
			return err
		}
		out = append(out, s)
	}
	return httpx.OK(w, out)
}

type dealRow struct {
	ID         string `json:"ID"`
	Title      string `json:"TITLE"`
	CategoryID string `json:"CATEGORY_ID"`
	StageID    string `json:"STAGE_ID"`
	ContactID  string `json:"CONTACT_ID"`
	DateModify string `json:"DATE_MODIFY"`
}

// GET /deals?q=test — deals whose title contains q (default "test"), newest first.
func (m *Module) searchDeals(w http.ResponseWriter, r *http.Request) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		q = "test"
	}
	var deals []dealRow
	if err := m.d.Bitrix.Call(r.Context(), "crm.deal.list", map[string]any{
		"filter": map[string]any{"%TITLE": q},
		"select": []string{"ID", "TITLE", "CATEGORY_ID", "STAGE_ID", "CONTACT_ID", "DATE_MODIFY"},
		"order":  map[string]string{"ID": "DESC"},
	}, &deals); err != nil {
		return bitrixErr(err)
	}
	if len(deals) > 50 {
		deals = deals[:50]
	}
	out := make([]map[string]any, 0, len(deals))
	for _, d := range deals {
		cat, _ := strconv.Atoi(d.CategoryID)
		out = append(out, map[string]any{
			"id": d.ID, "title": d.Title, "pipeline": pipelineName(cat), "categoryId": cat,
			"stageId": d.StageID, "contactId": d.ContactID, "updatedAt": d.DateModify,
		})
	}
	return httpx.OK(w, out)
}

// GET /deals/{id} — the deal, its contact, the pipeline's stages and the app account linked to it.
func (m *Module) deal(w http.ResponseWriter, r *http.Request) error {
	id := chi.URLParam(r, "id")
	d, contact, err := m.load(r.Context(), id)
	if err != nil {
		return err
	}
	cat, _ := strconv.Atoi(d.CategoryID)
	stages, err := m.d.Bitrix.DealStages(r.Context(), cat)
	if err != nil {
		return bitrixErr(err)
	}
	road, index := bitrix.Road(stages, d.StageID)

	var linked []string
	rows, err := m.d.DB.Query(r.Context(), `
		select coalesce(a.email, a.id::text) from app.students s join app.accounts a on a.id = s.account_id
		where s.bitrix_deal_id = $1`, d.ID)
	if err == nil {
		for rows.Next() {
			var e string
			if rows.Scan(&e) == nil {
				linked = append(linked, e)
			}
		}
		rows.Close()
	}

	return httpx.OK(w, map[string]any{
		"id": d.ID, "title": d.Title, "pipeline": pipelineName(cat), "categoryId": cat,
		"stageId": d.StageID, "updatedAt": d.DateModify,
		"contact":    map[string]any{"id": d.ContactID, "name": contact.name(), "isTest": contact.isTest()},
		"stages":     stages, // every stage, incl. failure ones
		"road":       road,   // what the student app shows as steps
		"roadIndex":  index,
		"linkedApps": linked,
	})
}

/* ───────────── Writes ───────────── */

// POST /deals/{id}/stage {"stageId": "C7:PREPARATION"}
func (m *Module) moveStage(w http.ResponseWriter, r *http.Request) error {
	id := chi.URLParam(r, "id")
	var in struct {
		StageID string `json:"stageId"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	d, contact, err := m.load(r.Context(), id)
	if err != nil {
		return err
	}
	if !contact.isTest() {
		return httpx.NewError(http.StatusForbidden, "not_a_test_record",
			fmt.Sprintf("contact %q doesn't start with \"test\"; this tool only moves test deals", contact.name()))
	}
	cat, _ := strconv.Atoi(d.CategoryID)
	stages, err := m.d.Bitrix.DealStages(r.Context(), cat)
	if err != nil {
		return bitrixErr(err)
	}
	valid := false
	for _, s := range stages {
		valid = valid || s.ID == in.StageID
	}
	if !valid {
		return httpx.BadRequest("stageId isn't a stage of this deal's pipeline")
	}
	if in.StageID == d.StageID {
		return httpx.OK(w, map[string]any{"ok": true, "unchanged": true})
	}

	var ok bool
	if err := m.d.Bitrix.Call(r.Context(), "crm.deal.update", map[string]any{
		"id": d.ID, "fields": map[string]any{"STAGE_ID": in.StageID},
	}, &ok); err != nil {
		return bitrixErr(err)
	}
	m.audit(r.Context(), "dev.bitrix.deal_stage", "deal:"+d.ID, map[string]any{"from": d.StageID, "to": in.StageID})

	// Same path as a consultant's move arriving through the Bitrix outbound webhook.
	dealID, _ := strconv.ParseInt(d.ID, 10, 64)
	m.d.Bitrix.Invalidate(d.ID)
	if err := m.d.Jobs.Enqueue(r.Context(), jobs.KindBitrixEvent, bitrix.Event{Event: "ONCRMDEALUPDATE", ID: dealID}); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"ok": true, "from": d.StageID, "to": in.StageID})
}

// POST /link {"email": "test.academy@example.com", "dealId": "33241"} — point an app account at a test deal,
// so the phone signed in as that account shows this deal's status.
func (m *Module) link(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email  string `json:"email"`
		DealID string `json:"dealId"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	d, contact, err := m.load(r.Context(), strings.TrimSpace(in.DealID))
	if err != nil {
		return err
	}
	if !contact.isTest() {
		return httpx.NewError(http.StatusForbidden, "not_a_test_record", "only test contacts can be linked here")
	}
	contactID, _ := strconv.ParseInt(d.ContactID, 10, 64)
	dealID, _ := strconv.ParseInt(d.ID, 10, 64)

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	var accountID string
	err = tx.QueryRow(r.Context(), `
		select s.account_id from app.students s join app.accounts a on a.id = s.account_id
		where lower(a.email) = lower($1) and a.deleted_at is null and a.kind = 'student'`, strings.TrimSpace(in.Email)).Scan(&accountID)
	if db.IsNoRows(err) {
		return httpx.NewError(http.StatusNotFound, "no_student", "no student account with that e-mail (staff accounts can't be linked)")
	}
	if err != nil {
		return err
	}
	// A contact belongs to one app account: unlink it from anyone else first.
	if _, err := tx.Exec(r.Context(), `update app.students set bitrix_contact_id = null, bitrix_deal_id = null
		where bitrix_contact_id = $1 and account_id <> $2`, contactID, accountID); err != nil {
		return err
	}
	if _, err := tx.Exec(r.Context(), `update app.student_programs set bitrix_deal_id = null
		where student_id in (select account_id from app.students where bitrix_contact_id is null and bitrix_deal_id is null)
		  and bitrix_deal_id = $1`, dealID); err != nil {
		return err
	}
	if _, err := tx.Exec(r.Context(), `update app.students set bitrix_contact_id = $2, bitrix_deal_id = $3,
		bitrix_status = 'matched', bitrix_error = null, bitrix_linked_at = now() where account_id = $1`,
		accountID, contactID, dealID); err != nil {
		return err
	}
	if _, err := tx.Exec(r.Context(), `update app.student_programs set bitrix_deal_id = $2, updated_at = now()
		where student_id = $1 and group_id = (select group_id from app.students where account_id = $1)`,
		accountID, dealID); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	m.audit(r.Context(), "dev.bitrix.link", "deal:"+d.ID, map[string]any{"account": accountID, "contact": contactID})
	return httpx.OK(w, map[string]any{"ok": true, "accountId": accountID, "contactId": contactID, "dealId": dealID})
}

/* ───────────── Helpers ───────────── */

type contactInfo struct{ first, last string }

func (c contactInfo) name() string { return strings.TrimSpace(c.first + " " + c.last) }

// isTest: the naming rule for test records in the live CRM ("test <your name>").
func (c contactInfo) isTest() bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(c.first)), "test")
}

func (m *Module) load(ctx context.Context, id string) (dealRow, contactInfo, error) {
	if _, err := strconv.ParseInt(id, 10, 64); err != nil {
		return dealRow{}, contactInfo{}, httpx.BadRequest("deal id must be a number")
	}
	var d dealRow
	if err := m.d.Bitrix.Call(ctx, "crm.deal.get", map[string]any{"id": id}, &d); err != nil {
		return d, contactInfo{}, bitrixErr(err)
	}
	if d.ContactID == "" || d.ContactID == "0" {
		return d, contactInfo{}, nil
	}
	var c struct {
		Name     string `json:"NAME"`
		LastName string `json:"LAST_NAME"`
	}
	if err := m.d.Bitrix.Call(ctx, "crm.contact.get", map[string]any{"id": d.ContactID}, &c); err != nil {
		return d, contactInfo{}, bitrixErr(err)
	}
	return d, contactInfo{first: c.Name, last: c.LastName}, nil
}

func (m *Module) audit(ctx context.Context, action, target string, data map[string]any) {
	p := auth.MustFrom(ctx)
	_, _ = m.d.DB.Exec(ctx, `insert into app.audit_log (actor_id, action, target, data) values ($1, $2, $3, $4)`,
		p.AccountID, action, target, data)
}

func pipelineName(cat int) string {
	if n := bitrix.PipelineNames[cat]; n != "" {
		return n
	}
	return fmt.Sprintf("Pipeline %d", cat)
}

// bitrixErr shows the Bitrix error to the (admin-only) page instead of a bare 500.
func bitrixErr(err error) error {
	if errors.Is(err, bitrix.ErrNotConfigured) {
		return httpx.NewError(http.StatusServiceUnavailable, "bitrix_not_configured", "set BITRIX_WEBHOOK_URL in backend/.env")
	}
	return httpx.NewError(http.StatusBadGateway, "bitrix_error", err.Error())
}
