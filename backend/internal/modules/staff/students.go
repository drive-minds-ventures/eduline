package staff

// The app's students, for the dashboard's Апп → Хэрэглэгчид tab and the student card: who signed up in the app
// and whether they are linked to their Bitrix24 contact. Student information itself stays in Bitrix24 (the
// dashboard reads it there); this is only the app account and its link.

import (
	"cmp"
	"context"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

// AppStudent is the AppStudent schema in api/openapi.yaml.
type AppStudent struct {
	ID              string     `json:"id"`
	Email           *string    `json:"email"`
	Phone           *string    `json:"phone"`
	FirstName       string     `json:"firstName"`
	LastName        string     `json:"lastName"`
	BirthDate       *string    `json:"birthDate"`
	Group           *string    `json:"group"`
	Programs        []string   `json:"programs"`
	PackageID       *string    `json:"packageId"`
	ApplyFrom       string     `json:"applyFrom"`
	Degree          string     `json:"degree"`
	BitrixStatus    string     `json:"bitrixStatus"`
	BitrixContactID *int64     `json:"bitrixContactId"`
	BitrixDealID    *int64     `json:"bitrixDealId"`
	BitrixError     *string    `json:"bitrixError"`
	BitrixLinkedAt  *time.Time `json:"bitrixLinkedAt"`
	// MatchContactID: the CRM contact with the same phone or an e-mail nobody proved, waiting for staff to say whether
	// it is this person (relinkStudent); MatchDealID is its newest deal, to open and compare.
	MatchContactID   *int64     `json:"matchContactId"`
	MatchDealID      *int64     `json:"matchDealId"`
	ContractSignedAt *time.Time `json:"contractSignedAt"`
	// AppContract: the contract signed in the app (modules/contracts), null until then · pending_guardian: signed
	// by a student under 18, waiting for a parent's co-signature · signed.
	AppContract *string    `json:"appContract"`
	CreatedAt   time.Time  `json:"createdAt"`
	IsMinor     bool       `json:"isMinor"`
	LastSeenAt  *time.Time `json:"lastSeenAt"`
	Devices     int        `json:"devices"`
}

const studentCols = `
	s.account_id::text, a.email, a.phone, s.first_name, s.last_name, to_char(s.birth_date, 'YYYY-MM-DD'),
	s.group_id,
	coalesce((select array_agg(sp.group_id order by case when sp.group_id in ('language', 'higher') then 0 else 1 end, sp.enrolled_at asc)
	          from app.student_programs sp where sp.student_id = s.account_id and sp.status = 'active'), '{}'),
	s.package_id::text, s.apply_from, s.degree, s.bitrix_status, s.bitrix_contact_id, s.bitrix_deal_id,
	s.bitrix_error, s.bitrix_linked_at, s.match_contact_id,
	(select max(r.id) from app.crm_records r where s.match_contact_id is not null and r.entity_type_id = 2 and r.deleted_at is null
	 and r.fields->>'contactId' = s.match_contact_id::text),
	s.contract_signed_at,
	(select case when g.id is null and s.birth_date + interval '18 years' > (c.signed_at at time zone 'UTC')
		then 'pending_guardian' else 'signed' end
	 from app.student_contracts c left join app.guardian_contract_signatures g on g.contract_id = c.id
	 where c.student_id = s.account_id and c.voided_at is null
	 order by (c.training_class_id is not null) asc, c.signed_at desc limit 1),
	s.created_at,
	coalesce(s.birth_date > current_date - interval '18 years', false),
	(select max(d.updated_at) from app.devices d where d.account_id = s.account_id),
	(select count(*) from app.devices d where d.account_id = s.account_id)::int
	from app.students s join app.accounts a on a.id = s.account_id`

type scanner interface{ Scan(dest ...any) error }

func scanStudent(row scanner) (AppStudent, error) {
	var s AppStudent
	err := row.Scan(&s.ID, &s.Email, &s.Phone, &s.FirstName, &s.LastName, &s.BirthDate, &s.Group, &s.Programs, &s.PackageID,
		&s.ApplyFrom, &s.Degree, &s.BitrixStatus, &s.BitrixContactID, &s.BitrixDealID, &s.BitrixError,
		&s.BitrixLinkedAt, &s.MatchContactID, &s.MatchDealID, &s.ContractSignedAt, &s.AppContract, &s.CreatedAt, &s.IsMinor, &s.LastSeenAt, &s.Devices)
	if s.Programs == nil {
		s.Programs = []string{}
	}
	if len(s.Programs) == 0 && s.Group != nil && *s.Group != "" {
		s.Programs = []string{*s.Group}
	}
	return s, err
}

var bitrixStatuses = map[string]bool{"pending": true, "matched": true, "created": true, "skipped": true, "error": true}

// GET /admin/v1/students?q=&group=&bitrixStatus=&bitrixContactId=&limit=&cursor= → {items, nextCursor}
// Newest sign-ups first. q matches the name, e-mail or phone.
func (m *Module) listStudents(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	where := []string{"a.deleted_at is null"}
	args := []any{}
	arg := func(v any) string { args = append(args, v); return "$" + strconv.Itoa(len(args)) }
	ktOnly, err := crm.OnlyKTStudents(r, m.d.DB)
	if err != nil {
		return err
	}
	if ktOnly {
		where = append(where, crm.KTStudents)
	}

	if v := strings.TrimSpace(q.Get("q")); v != "" {
		like := arg("%" + strings.ToLower(v) + "%")
		digits := strings.Map(func(c rune) rune {
			if c >= '0' && c <= '9' {
				return c
			}
			return -1
		}, v)
		cond := "(lower(s.last_name || ' ' || s.first_name) like " + like + " or lower(s.first_name || ' ' || s.last_name) like " + like +
			" or lower(coalesce(a.email, '')) like " + like
		if len(digits) >= 3 {
			cond += " or coalesce(a.phone, '') like " + arg("%"+digits+"%")
		}
		where = append(where, cond+")")
	}
	if v := q.Get("group"); v != "" {
		where = append(where, "exists (select 1 from app.student_programs sp where sp.student_id = s.account_id and sp.status = 'active' and sp.group_id = "+arg(v)+")")
	}
	if v := q.Get("bitrixStatus"); v != "" {
		if !bitrixStatuses[v] {
			return httpx.BadRequest("bitrixStatus must be pending, matched, created, skipped or error")
		}
		where = append(where, "s.bitrix_status = "+arg(v))
	}
	if v := q.Get("bitrixContactId"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return httpx.BadRequest("bitrixContactId must be a number")
		}
		where = append(where, "s.bitrix_contact_id = "+arg(id))
	}
	if c := q.Get("cursor"); c != "" {
		at, id, ok := decodeCursor(c)
		if !ok {
			return httpx.BadRequest("bad cursor")
		}
		where = append(where, "(s.created_at, s.account_id) < ("+arg(at)+", "+arg(id)+"::uuid)")
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	sql := "select " + studentCols + " where " + strings.Join(where, " and ") +
		" order by s.created_at desc, s.account_id desc limit " + arg(limit+1)

	rows, err := m.d.DB.Query(r.Context(), sql, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []AppStudent{}
	for rows.Next() {
		s, err := scanStudent(rows)
		if err != nil {
			return err
		}
		if ktOnly {
			s = s.forKT()
		}
		items = append(items, s)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var next *string
	if len(items) > limit {
		items = items[:limit]
		c := encodeCursor(items[limit-1].CreatedAt, items[limit-1].ID)
		next = &c
	}
	return httpx.OK(w, map[string]any{"items": items, "nextCursor": next})
}

func encodeCursor(at time.Time, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(at.UTC().Format(time.RFC3339Nano) + "|" + id))
}

func decodeCursor(c string) (time.Time, string, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return time.Time{}, "", false
	}
	ts, id, ok := strings.Cut(string(raw), "|")
	at, err := time.Parse(time.RFC3339Nano, ts)
	if !ok || err != nil || uuid.Validate(id) != nil {
		return time.Time{}, "", false
	}
	return at, id, true
}

// forKT leaves what a KT agent needs to reach a student: the name, phone and e-mail.
func (s AppStudent) forKT() AppStudent {
	return AppStudent{ID: s.ID, Email: s.Email, Phone: s.Phone, FirstName: s.FirstName, LastName: s.LastName, Programs: []string{},
		ApplyFrom: s.ApplyFrom, BitrixStatus: s.BitrixStatus, CreatedAt: s.CreatedAt}
}

func (m *Module) loadStudent(ctx context.Context, id string) (AppStudent, error) {
	if uuid.Validate(id) != nil {
		return AppStudent{}, httpx.ErrNotFound
	}
	s, err := scanStudent(m.d.DB.QueryRow(ctx, "select "+studentCols+" where s.account_id = $1 and a.deleted_at is null", id))
	if db.IsNoRows(err) {
		return AppStudent{}, httpx.ErrNotFound
	}
	return s, err
}

// GET /admin/v1/students/{id} → AppStudent
func (m *Module) getStudent(w http.ResponseWriter, r *http.Request) error {
	s, err := m.loadStudent(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if ktOnly, err := crm.OnlyKTPerson(r, m.d.DB); err != nil {
		return err
	} else if ktOnly {
		s = s.forKT()
	}
	return httpx.OK(w, s)
}

// POST /admin/v1/students/{id}/relink {match?} → AppStudent: match the student to Bitrix24 again (the same job that runs
// when they save their profile). It finds the contact by their proven e-mail or creates one; it never moves a stage. One
// with the same phone waits for staff (matchContactId): match "same" links the account to that contact, "new" says it is
// someone else, and a contact is made for the student.
// The answer shows status "pending" until the job has run.
func (m *Module) relinkStudent(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	var in struct {
		Match string `json:"match"`
	}
	if r.ContentLength != 0 {
		if err := httpx.Decode(r, &in); err != nil {
			return err
		}
	}
	if in.Match != "" && in.Match != "same" && in.Match != "new" {
		return httpx.BadRequest("match: same or new")
	}
	before, err := m.loadStudent(ctx, id)
	if err != nil {
		return err
	}
	if in.Match != "" {
		if before.MatchContactID == nil || before.BitrixContactID != nil {
			return httpx.NewError(http.StatusConflict, "no_match", "")
		}
		if ok, err := m.access.ReadsContact(r, *before.MatchContactID); err != nil || !ok {
			return cmp.Or(err, error(httpx.ErrForbidden))
		}
	} else if ok, err := m.access.ReadsAppStudent(r, id); err != nil || !ok {
		return cmp.Or(err, error(httpx.ErrForbidden))
	}
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if in.Match != "" {
		if err := answerMatch(ctx, tx, id, *before.MatchContactID, in.Match == "same"); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `update app.students set bitrix_status = 'pending', bitrix_error = null where account_id = $1`, id); err != nil {
		return err
	}
	if err := jobs.EnqueueTx(ctx, tx, jobs.KindBitrixLink, map[string]string{"accountId": id}); err != nil {
		return err
	}
	if err := audit.Log(ctx, tx, auth.MustFrom(ctx).AccountID, "student.relink", "student:"+id,
		map[string]any{"before": map[string]any{"bitrixStatus": before.BitrixStatus, "bitrixContactId": before.BitrixContactID,
			"matchContactId": before.MatchContactID}, "match": in.Match}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s, err := m.loadStudent(ctx, id)
	if err != nil {
		return err
	}
	return httpx.OK(w, s)
}

// answerMatch saves what staff said about the contact an account was matched with, and ticks off their to-do.
func answerMatch(ctx context.Context, tx pgx.Tx, id string, contact int64, same bool) error {
	by := auth.MustFrom(ctx).AccountID
	if !same {
		if _, err := tx.Exec(ctx, `update app.students set match_contact_id = null, match_refused_at = now() where account_id = $1`, id); err != nil {
			return err
		}
		return crm.PhoneMatchSettled(ctx, tx, id, by)
	}
	// Two answers for one contact at once must not both see it free.
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('contact-match'), hashtext($1::text))`, strconv.FormatInt(contact, 10)); err != nil {
		return err
	}
	var taken bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from app.students where bitrix_contact_id = $1 and account_id <> $2)`, contact, id).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return httpx.NewError(http.StatusConflict, "contact_taken", "another app account is linked to this person")
	}
	tag, err := tx.Exec(ctx, `update app.students set bitrix_contact_id = $2, bitrix_linked_at = now(), match_contact_id = null
		where account_id = $1 and bitrix_contact_id is null and match_contact_id = $2`, id, contact)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NewError(http.StatusConflict, "no_match", "")
	}
	return crm.PhoneMatchSettled(ctx, tx, id, by)
}

func validProgramGroup(g string) bool {
	return g == "academy" || g == "language" || g == "higher"
}

func (m *Module) requireProgramManager(ctx context.Context, p auth.Principal) error {
	if p.StaffRole == auth.RoleAdmin {
		return nil
	}
	var dashRole string
	var kt bool // KT's own people aren't Eduline's managers (crm.KTOutsider)
	err := m.d.DB.QueryRow(ctx, `select dashboard_role, teams = array['kt'] from app.staff_members where account_id = $1 and active`,
		p.AccountID).Scan(&dashRole, &kt)
	if db.IsNoRows(err) {
		return httpx.ErrForbidden
	}
	if err != nil {
		return err
	}
	if dashRole != "admin" && (dashRole != "manager" || kt) {
		return httpx.ErrForbidden
	}
	return nil
}

// syncPrimaryProgram updates app.students.group_id and bitrix_deal_id from the single top active
// app.student_programs row (study-abroad preferred), never borrowing another program's deal.
// Caller must hold FOR UPDATE on app.students.
func syncPrimaryProgram(ctx context.Context, tx pgx.Tx, studentID string) error {
	var primaryGroup string
	var primaryDeal *int64
	err := tx.QueryRow(ctx, `
		select group_id, bitrix_deal_id from app.student_programs
		where student_id = $1 and status = 'active'
		order by case when group_id in ('language', 'higher') then 0 else 1 end, enrolled_at asc
		limit 1`, studentID).Scan(&primaryGroup, &primaryDeal)
	if db.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `update app.students set group_id = $2, bitrix_deal_id = $3 where account_id = $1`,
		studentID, primaryGroup, primaryDeal)
	return err
}

// POST /admin/v1/students/{id}/programs {group, applyFrom?, degree?} → AppStudent
func (m *Module) addStudentProgram(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := auth.MustFrom(ctx)
	if err := m.requireProgramManager(ctx, p); err != nil {
		return err
	}
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		return httpx.ErrNotFound
	}
	var in struct {
		Group     string `json:"group"`
		ApplyFrom string `json:"applyFrom"`
		Degree    string `json:"degree"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Group = strings.TrimSpace(in.Group)
	if !validProgramGroup(in.Group) {
		return httpx.BadRequest("group must be academy, language or higher")
	}
	isAbroad := in.Group == "language" || in.Group == "higher"
	if isAbroad {
		in.ApplyFrom = strings.TrimSpace(in.ApplyFrom)
		in.Degree = strings.TrimSpace(in.Degree)
		if in.ApplyFrom != "" && in.ApplyFrom != "mn" && in.ApplyFrom != "kr" {
			return httpx.BadRequest("applyFrom must be mn or kr")
		}
		if in.Degree != "" && in.Degree != "ba" && in.Degree != "ma" && in.Degree != "phd" {
			return httpx.BadRequest("degree must be ba, ma or phd")
		}
	}

	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var curApplyFrom string
	err = tx.QueryRow(ctx, `
		select s.apply_from from app.students s
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		where s.account_id = $1 for update of s`, id).Scan(&curApplyFrom)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}

	if isAbroad {
		var conflict bool
		if err := tx.QueryRow(ctx, `
			select exists (
				select 1 from app.student_programs
				where student_id = $1 and group_id in ('language', 'higher') and group_id <> $2 and status = 'active'
			)`, id, in.Group).Scan(&conflict); err != nil {
			return err
		}
		if conflict {
			return httpx.NewError(http.StatusConflict, "study_abroad_conflict", "student already has another active study-abroad program")
		}
	}

	resetHigherDeal := in.Group == "higher" && in.ApplyFrom != "" && in.ApplyFrom != curApplyFrom
	var dealID *int64
	if err := tx.QueryRow(ctx, `
		insert into app.student_programs (student_id, group_id, status) values ($1, $2, 'active')
		on conflict (student_id, group_id) do update
		  set status = 'active',
		      bitrix_deal_id = case when app.student_programs.status <> 'active' or $3 then null else app.student_programs.bitrix_deal_id end,
		      updated_at = now()
		returning bitrix_deal_id`, id, in.Group, resetHigherDeal).Scan(&dealID); err != nil {
		return err
	}
	if isAbroad && (in.ApplyFrom != "" || in.Degree != "") {
		if _, err := tx.Exec(ctx, `
			update app.students set
			  apply_from = coalesce(nullif($2, ''), apply_from),
			  degree     = coalesce(nullif($3, ''), degree)
			where account_id = $1`, id, in.ApplyFrom, in.Degree); err != nil {
			return err
		}
	}
	if err := syncPrimaryProgram(ctx, tx, id); err != nil {
		return err
	}
	if dealID == nil {
		if _, err := tx.Exec(ctx, `update app.students set bitrix_status = 'pending', bitrix_error = null where account_id = $1`, id); err != nil {
			return err
		}
		if err := jobs.EnqueueTx(ctx, tx, jobs.KindBitrixLink, map[string]string{"accountId": id, "group": in.Group}); err != nil {
			return err
		}
	}
	if err := audit.Log(ctx, tx, p.AccountID, "student.program.add", "student:"+id, map[string]any{"group": in.Group}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s, err := m.loadStudent(ctx, id)
	if err != nil {
		return err
	}
	return httpx.OK(w, s)
}

// DELETE /admin/v1/students/{id}/programs/{group} → AppStudent
func (m *Module) removeStudentProgram(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := auth.MustFrom(ctx)
	if err := m.requireProgramManager(ctx, p); err != nil {
		return err
	}
	id := chi.URLParam(r, "id")
	group := strings.TrimSpace(chi.URLParam(r, "group"))
	if uuid.Validate(id) != nil {
		return httpx.ErrNotFound
	}
	if !validProgramGroup(group) {
		return httpx.BadRequest("group must be academy, language or higher")
	}

	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var dummy int
	err = tx.QueryRow(ctx, `
		select 1 from app.students s
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		where s.account_id = $1 for update of s`, id).Scan(&dummy)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}

	var curStatus string
	err = tx.QueryRow(ctx, `select status from app.student_programs where student_id = $1 and group_id = $2`, id, group).Scan(&curStatus)
	if db.IsNoRows(err) || (err == nil && curStatus != "active") {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}

	var activeCount int
	if err := tx.QueryRow(ctx, `select count(*) from app.student_programs where student_id = $1 and status = 'active'`, id).Scan(&activeCount); err != nil {
		return err
	}
	if activeCount <= 1 {
		return httpx.NewError(http.StatusConflict, "last_active_program", "cannot remove the student's only active program")
	}

	if group == "academy" {
		var hasOpen bool
		if err := tx.QueryRow(ctx, `
			select exists (select 1 from app.enrollments where student_id = $1 and status in ('pending', 'active', 'paused'))`,
			id).Scan(&hasOpen); err != nil {
			return err
		}
		if hasOpen {
			return httpx.NewError(http.StatusConflict, "active_training_enrollment", "cannot remove training program while student has an open class enrollment")
		}
	}

	var withdrawnDeal *int64
	if err := tx.QueryRow(ctx, `
		update app.student_programs set status = 'withdrawn', updated_at = now()
		where student_id = $1 and group_id = $2 returning bitrix_deal_id`, id, group).Scan(&withdrawnDeal); err != nil {
		return err
	}
	if withdrawnDeal != nil {
		if _, err := tx.Exec(ctx, `update app.conversations set routing_deal_id = null where student_id = $1 and routing_deal_id = $2`,
			id, *withdrawnDeal); err != nil {
			return err
		}
	}
	if err := syncPrimaryProgram(ctx, tx, id); err != nil {
		return err
	}
	if err := audit.Log(ctx, tx, p.AccountID, "student.program.remove", "student:"+id, map[string]any{"group": group}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s, err := m.loadStudent(ctx, id)
	if err != nil {
		return err
	}
	return httpx.OK(w, s)
}
