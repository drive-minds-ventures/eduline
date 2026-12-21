package guardians

// Staff edit a guardian: PATCH /admin/v1/guardians/{id} (a guardian link's id). Our link is the record; Bitrix24 is told
// afterwards by a job. Contracts print the deal's company as the parent or guardian (docs/BITRIX24_FIELDS.md, dictionary
// §9), so the job writes the guardian's name, relation (COMPANY_TYPE), phone and e-mail to that company.
//
// Which company: the one already linked to this guardian (bitrix_company_id), else the student's deal's company when no
// other guardian of the student holds it. Without one nothing is written: staff link a company in Bitrix24 first. The
// job never creates a company or changes a deal (deal changes start robots).

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

// KindCompanySync writes a guardian link to its Bitrix24 company. payload: companyJob.
const KindCompanySync = "guardians.company.sync"

type companyJob struct {
	LinkID string `json:"linkId"`
}

func (m *Module) RegisterJobs(q *jobs.Queue) { q.Handle(KindCompanySync, m.companySync) }

// companyTypes: our relation → the company's COMPANY_TYPE (dictionary §6: SUPPLIER Ээж, UC_VFSHM0 Аав, CUSTOMER Бусад).
var companyTypes = map[string]string{"mother": "SUPPLIER", "father": "UC_VFSHM0", "other": "CUSTOMER"}

// companyTypeFor: the COMPANY_TYPE to write, "" to leave it. Our "other" is coarser than Bitrix24's (Ах, Эгч, Өвөө,
// Эмээ, Найз, Төрөл садан …), so a company already marked as one of those keeps it.
func companyTypeFor(relation, current string) string {
	if relation == "other" && current != "" && current != companyTypes["mother"] && current != companyTypes["father"] {
		return ""
	}
	return companyTypes[relation]
}

// AdminLink is a link as staff see it: with the Bitrix24 company it is written to.
type AdminLink struct {
	Link
	BitrixCompanyID *int64 `json:"bitrixCompanyId"`
	// Bitrix: what happens in Bitrix24 after a change. queued: the job will write the company; off: changes to
	// Bitrix24 are switched off here.
	Bitrix string `json:"bitrix,omitempty"`
}

// PATCH /admin/v1/guardians/{id} {relation?, fullName?, phone?, email?}: absent fields stay; email "" removes it.
func (m *Module) adminPatchGuardian(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Relation *string `json:"relation"`
		FullName *string `json:"fullName"`
		Phone    *string `json:"phone"`
		Email    *string `json:"email"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var studentID string
	var companyID *int64
	before, err := scanLink(tx.QueryRow(ctx, `select `+linkCols+` from app.guardian_links l where l.id = $1 for update`, id))
	if db.IsNoRows(err) || isBadUUID(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if before.Status == "revoked" {
		// The student removed this guardian: their company in Bitrix24 is no longer ours to write.
		return httpx.NewError(http.StatusConflict, "link_revoked", "This guardian was removed by the student; it can't be edited.")
	}
	if err := tx.QueryRow(ctx, `select student_id::text, bitrix_company_id from app.guardian_links where id = $1`, id).
		Scan(&studentID, &companyID); err != nil {
		return err
	}
	// Check the result as a whole with the same rules as the student's invite.
	next := linkIn{Relation: before.Relation, FullName: before.FullName, Phone: before.Phone, Email: before.Email}
	if in.Relation != nil {
		next.Relation = *in.Relation
	}
	if in.FullName != nil {
		next.FullName = *in.FullName
	}
	if in.Phone != nil {
		next.Phone = *in.Phone
	}
	if in.Email != nil {
		next.Email = in.Email
	}
	if err := next.validate(); err != nil {
		return err
	}
	if next.Phone != before.Phone {
		var taken bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from app.guardian_links where student_id = $1 and phone = $2 and id <> $3)`,
			studentID, next.Phone, id).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return httpx.NewError(http.StatusConflict, "phone_taken", "Another guardian of this student has this phone number.")
		}
	}
	after, err := scanLink(tx.QueryRow(ctx, `update app.guardian_links l set relation = $2, full_name = $3, phone = $4, email = $5
		where l.id = $1 returning `+linkCols, id, next.Relation, next.FullName, next.Phone, next.Email))
	if err != nil {
		return err
	}
	if err := audit.Log(ctx, tx, auth.MustFrom(ctx).AccountID, "guardian.update", "guardian_link:"+id,
		map[string]any{"before": before, "after": after, "student": studentID}); err != nil {
		return err
	}
	out := AdminLink{Link: after, BitrixCompanyID: companyID, Bitrix: "off"}
	if m.d.Bitrix.WriteEnabled() {
		if err := jobs.EnqueueTx(ctx, tx, KindCompanySync, companyJob{LinkID: id}); err != nil {
			return err
		}
		out.Bitrix = "queued"
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return httpx.OK(w, out)
}

// isBadUUID: Postgres refused the id as a uuid (only when a query compares it as one).
func isBadUUID(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "22P02"
}

// companySync writes the link to its Bitrix24 company (see the top of this file).
func (m *Module) companySync(ctx context.Context, payload json.RawMessage) error {
	var j companyJob
	if err := json.Unmarshal(payload, &j); err != nil {
		return err
	}
	if !m.d.Bitrix.WriteEnabled() {
		return nil
	}
	var l struct {
		studentID, relation, name, phone, status string
		email                                    *string
		companyID, dealID                        *int64
	}
	err := m.d.DB.QueryRow(ctx, `select g.student_id::text, g.relation, g.full_name, g.phone, g.status, g.email, g.bitrix_company_id, s.bitrix_deal_id
		from app.guardian_links g join app.students s on s.account_id = g.student_id where g.id = $1`, j.LinkID).
		Scan(&l.studentID, &l.relation, &l.name, &l.phone, &l.status, &l.email, &l.companyID, &l.dealID)
	if db.IsNoRows(err) || (err == nil && l.status == "revoked") {
		return nil
	}
	if err != nil {
		return err
	}
	companyID, err := m.companyFor(ctx, j.LinkID, l.studentID, l.companyID, l.dealID)
	if err != nil || companyID == 0 {
		return err
	}
	// Multi-fields (PHONE, EMAIL) add a value unless it carries the ID of the one it replaces.
	var cur struct {
		Type  string       `json:"COMPANY_TYPE"`
		Phone []multiField `json:"PHONE"`
		Email []multiField `json:"EMAIL"`
	}
	if err := m.d.Bitrix.Call(ctx, "crm.company.get", map[string]any{"id": companyID}, &cur); err != nil {
		return err
	}
	fields := map[string]any{
		"TITLE": l.name,
		"PHONE": []map[string]any{replace(cur.Phone, l.phone, "MOBILE")},
	}
	if t := companyTypeFor(l.relation, cur.Type); t != "" {
		fields["COMPANY_TYPE"] = t
	}
	switch {
	case l.email != nil:
		fields["EMAIL"] = []map[string]any{replace(cur.Email, *l.email, "HOME")}
	case len(cur.Email) > 0 && cur.Email[0].ID != "":
		// Staff removed the e-mail: an empty VALUE with its ID deletes it from the company.
		fields["EMAIL"] = []map[string]any{{"ID": cur.Email[0].ID.String(), "VALUE": ""}}
	}
	if err := m.d.Bitrix.Call(ctx, "crm.company.update", map[string]any{"id": companyID, "fields": fields}, nil); err != nil {
		return err
	}
	slog.InfoContext(ctx, "guardian: company written", "link", j.LinkID, "company", companyID)
	return nil
}

type multiField struct {
	ID    json.Number `json:"ID"`
	Value string      `json:"VALUE"`
}

// replace: the first existing value takes the new one; with none, a new value is added.
func replace(cur []multiField, value, valueType string) map[string]any {
	f := map[string]any{"VALUE": value, "VALUE_TYPE": valueType}
	if len(cur) > 0 && cur[0].ID != "" {
		f["ID"] = cur[0].ID.String()
	}
	return f
}

// companyFor: the link's company, or the deal's when no other guardian of the student holds it (then it is kept on
// the link). 0 when there is none.
func (m *Module) companyFor(ctx context.Context, linkID, studentID string, linked, dealID *int64) (int64, error) {
	if linked != nil && *linked > 0 {
		return *linked, nil
	}
	if dealID == nil {
		slog.InfoContext(ctx, "guardian: no deal, company not written", "link", linkID)
		return 0, nil
	}
	var deal struct {
		CompanyID string `json:"COMPANY_ID"`
	}
	if err := m.d.Bitrix.Call(ctx, "crm.deal.get", map[string]any{"id": *dealID}, &deal); err != nil {
		return 0, err
	}
	id, _ := strconv.ParseInt(deal.CompanyID, 10, 64)
	if id <= 0 {
		slog.InfoContext(ctx, "guardian: the deal has no company, not written", "link", linkID, "deal", *dealID)
		return 0, nil
	}
	tag, err := m.d.DB.Exec(ctx, `update app.guardian_links g set bitrix_company_id = $2 where g.id = $1 and not exists (
		select 1 from app.guardian_links o where o.student_id = $3 and o.bitrix_company_id = $2 and o.id <> g.id)`, linkID, id, studentID)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() == 0 {
		slog.InfoContext(ctx, "guardian: the deal's company belongs to another guardian, not written", "link", linkID, "company", id)
		return 0, nil
	}
	return id, nil
}
