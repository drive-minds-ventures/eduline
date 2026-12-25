// Package accounts — Module 1: profile, consent, account deletion, Bitrix contact matching.
// Owner: Myangaa. Sign-up/login/password reset live in modules/authn; this module owns the student
// profile behind an account and links it to Bitrix24.
//
// Access rule: every query here is keyed by the caller's own account id. There is no route that takes
// another student's id; staff read students through modules/staff.
package accounts

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

type Module struct {
	d                  *deps.Deps
	crm                CRM
	countClientFailure func(operation, platform string)
	staff              StaffNotice
}

// StaffNotice tells staff that an account needs them to say who it is (crm.Activity).
type StaffNotice interface {
	PhoneMatch(ctx context.Context, student, name string, contact int64) func(tx pgx.Tx) error
}

// CRM is Bitrix24 as sign-up linking reads and writes it: our copy of the CRM (crmsync) where it has the answer,
// Bitrix24 itself where it doesn't. *bitrix.Client is one too (no copy).
type CRM interface {
	Call(ctx context.Context, method string, params, out any) error
}

// New: a nil staff (tests, tools) tells nobody.
func New(d *deps.Deps, c CRM, staff StaffNotice) *Module {
	if c == nil {
		c = d.Bitrix
	}
	return &Module{d: d, crm: c, staff: staff}
}

func (m *Module) ObserveClientFailures(count func(operation, platform string)) {
	m.countClientFailure = count
}

// Routes are mounted under /v1 for any verified token (also mid sign-up, before a profile exists).
func (m *Module) Routes(r chi.Router) {
	r.Get("/me", httpx.H(m.getMe))
	r.Put("/me/profile", httpx.H(m.putProfile))
	r.Post("/me/bitrix-link", httpx.H(m.postBitrixLink))
	r.Get("/me/consents", httpx.H(m.getConsents))
	r.Post("/me/consents", httpx.H(m.postConsent))
	r.Post("/me/diagnostics", httpx.H(m.postDiagnostics))
	r.Delete("/me", httpx.H(m.deleteMe))
}

func (m *Module) RegisterJobs(q *jobs.Queue) {
	q.Handle(jobs.KindBitrixLink, func(ctx context.Context, p json.RawMessage) error {
		var in struct {
			AccountID string
			Group     string
		}
		if err := json.Unmarshal(p, &in); err != nil {
			return err
		}
		_, err := m.LinkBitrixGroup(ctx, in.AccountID, in.Group)
		return err
	})
	q.Handle(jobs.KindAccountDeletion, func(ctx context.Context, p json.RawMessage) error {
		var in struct{ AccountID string }
		if err := json.Unmarshal(p, &in); err != nil {
			return err
		}
		return m.Purge(ctx, in.AccountID)
	})
}

// Purge erases a deleted account's personal data once its 30-day grace period is over; before that it does nothing.
// Safe to run twice. Kept: signed contracts (a legal record), training attendance and grades, consents, payments,
// the KT phone contract and its bills, and the audit log; these keep the account id but lose the name, e-mail and
// phone behind it. Bitrix24 and the staff's own files are the company's records and are not touched here.
func (m *Module) Purge(ctx context.Context, accountID string) error {
	var due bool
	if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.accounts where id = $1 and deleted_at <= now() - interval '30 days')`,
		accountID).Scan(&due); err != nil || !due {
		return err
	}
	// Files first: if a delete fails the rows are still there, so the retry finds the keys again.
	rows, err := m.d.DB.Query(ctx, `select object_key from app.student_documents where student_id = $1 union select file_key from app.transfer_proofs where student_id=$1`, accountID)
	if err != nil {
		return err
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, k := range keys {
		if err := m.d.Storage.Delete(ctx, k); err != nil {
			return err
		}
	}
	return pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		for _, q := range []string{
			// The conversation cascades to its messages and queues their attachment cleanup.
			`delete from app.conversations where student_id = $1`,
			`delete from app.transfer_proofs where student_id=$1`,
			`delete from app.student_documents where student_id = $1`,
			`delete from app.document_requests where student_id = $1`,
			`delete from app.student_forms where student_id = $1`,
			`delete from app.student_school_choices where student_id = $1`,
			`delete from app.advisor_forms where student_id = $1`,
			`delete from app.student_activity where student_id = $1`,
			`delete from app.calendar_events where student_id = $1`, // meetings the student booked
			`delete from app.guardian_links where student_id = $1 or guardian_id = $1`,
			`delete from app.devices where account_id = $1`,
			`delete from app.notifications where account_id = $1`,
			`delete from app.credentials where account_id = $1`,
			`delete from app.refresh_tokens where account_id = $1`,
			`delete from app.auth_codes where account_id = $1`,
			`delete from app.app_installs where account_id = $1`,
			`delete from app.post_reads where account_id = $1`,
			`delete from app.conversation_reads where account_id = $1`,
			`delete from app.kt_sent where account_id = $1`,
			`delete from app.kt_offer_mutes where student_id = $1`,
			// Changes the person made that never reached Bitrix24 (they carry the person's own answers).
			`delete from app.crm_unsent where account_id = $1`,
			// bitrix_contact_id is unique: cleared, so the person can sign up and link again.
			`update app.students set first_name = '', last_name = '', birth_date = null,
				bitrix_contact_id = null, bitrix_deal_id = null, bitrix_error = null where account_id = $1`,
			`update app.student_programs set bitrix_deal_id = null, status = 'withdrawn' where student_id = $1`,
			`update app.accounts set email = null, phone = null, phone_verified_at = null, email_verified_at = null where id = $1`,
		} {
			if _, err := tx.Exec(ctx, q, accountID); err != nil {
				return err
			}
		}
		return audit.Log(ctx, tx, "", "account.purge", accountID, map[string]int{"files": len(keys)})
	})
}

/* ───────────── /me ───────────── */

type Profile struct {
	ID              string     `json:"id"`
	Kind            string     `json:"kind"` // "" = no profile yet → app shows sign-up step
	Email           *string    `json:"email"`
	Phone           *string    `json:"phone"`
	FirstName       string     `json:"firstName"`
	LastName        string     `json:"lastName"`
	BirthDate       *time.Time `json:"birthDate"`
	Group           *string    `json:"group"`
	Programs        []string   `json:"programs"`
	PackageID       *string    `json:"packageId"`
	ApplyFrom       string     `json:"applyFrom"`
	Degree          string     `json:"degree"`
	BitrixStatus    string     `json:"bitrixStatus"`
	BitrixContactID *int64     `json:"bitrixContactId"`
	BitrixDealID    *int64     `json:"bitrixDealId"`
	HasProfile      bool       `json:"hasProfile"` // false until PUT /me/profile (group chosen)
	CreatedAt       time.Time  `json:"createdAt"`
	StaffRole       string     `json:"staffRole,omitempty"`
	IsMinor         bool       `json:"isMinor"`
	// Test accounts made by seed-demo start at this journey step (2–5); null for real students.
	DemoJourneyStep *int `json:"demoJourneyStep"`
	// The step 3 form (modules/forms): started = the student is on step 3, submitted = step 3 is done.
	FormStartedAt   *time.Time `json:"formStartedAt"`
	FormSubmittedAt *time.Time `json:"formSubmittedAt"`
}

func (m *Module) getMe(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	prof, err := m.load(r.Context(), p.AccountID)
	if db.IsNoRows(err) {
		return httpx.OK(w, Profile{ID: p.AccountID, Email: &p.Email, Programs: []string{}})
	}
	if err != nil {
		return err
	}
	prof.StaffRole = string(p.StaffRole)
	return httpx.OK(w, prof)
}

func (m *Module) load(ctx context.Context, id string) (Profile, error) {
	var p Profile
	err := m.d.DB.QueryRow(ctx, `
		select a.id, a.kind, a.email, a.phone,
		       coalesce(s.first_name, ''), coalesce(s.last_name, ''), s.birth_date, s.group_id,
		       coalesce((select array_agg(sp.group_id order by case when sp.group_id in ('language', 'higher') then 0 else 1 end, sp.enrolled_at asc)
		                 from app.student_programs sp where sp.student_id = a.id and sp.status = 'active'), '{}'),
		       s.package_id::text,
		       coalesce(s.apply_from, 'mn'), coalesce(s.degree, 'ba'), coalesce(s.bitrix_status, ''),
		       s.bitrix_contact_id, s.bitrix_deal_id, s.account_id is not null, a.created_at, s.demo_journey_step,
		       f.created_at, f.submitted_at
		from app.accounts a left join app.students s on s.account_id = a.id
		left join app.student_forms f on f.student_id = a.id
		where a.id = $1 and a.deleted_at is null`, id).
		Scan(&p.ID, &p.Kind, &p.Email, &p.Phone, &p.FirstName, &p.LastName, &p.BirthDate, &p.Group, &p.Programs, &p.PackageID,
			&p.ApplyFrom, &p.Degree, &p.BitrixStatus, &p.BitrixContactID, &p.BitrixDealID, &p.HasProfile, &p.CreatedAt, &p.DemoJourneyStep,
			&p.FormStartedAt, &p.FormSubmittedAt)
	if p.Programs == nil {
		p.Programs = []string{}
	}
	if len(p.Programs) == 0 && p.Group != nil && *p.Group != "" {
		p.Programs = []string{*p.Group}
	}
	if p.BirthDate != nil {
		p.IsMinor = p.BirthDate.AddDate(18, 0, 0).After(time.Now())
	}
	return p, err
}

/* ───────────── PUT /me/profile ───────────── */

type profileInput struct {
	FirstName string  `json:"firstName"`
	LastName  string  `json:"lastName"`
	Phone     *string `json:"phone"`
	BirthDate *string `json:"birthDate"` // YYYY-MM-DD
	Group     string  `json:"group"`
	PackageID *string `json:"packageId"`
	ApplyFrom string  `json:"applyFrom"`
	Degree    string  `json:"degree"`
}

var phoneRe = regexp.MustCompile(`^\+\d{8,15}$`)

func (m *Module) putProfile(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	if p.Kind != auth.KindNone && p.Kind != auth.KindStudent {
		return httpx.ErrForbidden
	}
	var in profileInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.FirstName, in.LastName = clip(in.FirstName, 100), clip(in.LastName, 100)
	if in.Group != "academy" && in.Group != "language" && in.Group != "higher" {
		return httpx.BadRequest("group must be academy, language or higher")
	}
	if in.ApplyFrom != "kr" {
		in.ApplyFrom = "mn"
	}
	if in.Degree != "ma" && in.Degree != "phd" {
		in.Degree = "ba"
	}
	if in.Phone != nil && !phoneRe.MatchString(*in.Phone) {
		return httpx.BadRequest("phone must look like +97699112233")
	}
	var birth *time.Time
	if in.BirthDate != nil {
		t, err := time.Parse(time.DateOnly, *in.BirthDate)
		if err != nil {
			return httpx.BadRequest("birthDate must be YYYY-MM-DD")
		}
		birth = &t
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	_, err = tx.Exec(r.Context(), `
		insert into app.accounts (id, kind, email, phone) values ($1, 'student', nullif($2, ''), $3)
		on conflict (id) do update set phone = case
		  when app.accounts.phone_verified_at is not null then app.accounts.phone
		  else coalesce(excluded.phone, app.accounts.phone) end`,
		p.AccountID, p.Email, in.Phone)
	if err != nil {
		return err
	}
	var exists int
	err = tx.QueryRow(r.Context(), `select 1 from app.students where account_id = $1 for update`, p.AccountID).Scan(&exists)
	isNew := db.IsNoRows(err)
	if err != nil && !isNew {
		return err
	}
	if isNew {
		_, err = tx.Exec(r.Context(), `
			insert into app.students (account_id, first_name, last_name, birth_date, group_id, package_id, apply_from, degree)
			values ($1, $2, $3, $4, $5, $6, $7, $8)`,
			p.AccountID, in.FirstName, in.LastName, birth, in.Group, in.PackageID, in.ApplyFrom, in.Degree)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `
			insert into app.student_programs (student_id, group_id, status) values ($1, $2, 'active')
			on conflict (student_id, group_id) do update set status = 'active', updated_at = now()`,
			p.AccountID, in.Group); err != nil {
			return err
		}
		// Link to Bitrix in the background (retried). The app can also call POST /me/bitrix-link to wait for it.
		if err := jobs.EnqueueTx(r.Context(), tx, jobs.KindBitrixLink, map[string]string{"accountId": p.AccountID, "group": in.Group}); err != nil {
			return err
		}
	} else {
		var enrolled bool
		if err := tx.QueryRow(r.Context(), `
			select exists (select 1 from app.student_programs where student_id = $1 and group_id = $2 and status = 'active')`,
			p.AccountID, in.Group).Scan(&enrolled); err != nil {
			return err
		}
		if !enrolled {
			return httpx.NewError(http.StatusConflict, "group_change_not_allowed", "program changes must be made by staff")
		}
		if _, err := tx.Exec(r.Context(), `
			update app.students set
			  first_name = coalesce(nullif($2, ''), first_name),
			  last_name  = coalesce(nullif($3, ''), last_name),
			  -- Whether a parent must co-sign depends on it, so someone under 18 can't make themselves 18 here: that change
			  -- is ignored (an installed build sends its old answers again). Staff make it (staff/birthdate.go).
			  birth_date = case when birth_date > current_date - interval '18 years' and $4::date <= current_date - interval '18 years'
			                    then birth_date else coalesce($4, birth_date) end,
			  package_id = coalesce($5, package_id)
			where account_id = $1`,
			p.AccountID, in.FirstName, in.LastName, birth, in.PackageID); err != nil {
			return err
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	prof, err := m.load(r.Context(), p.AccountID)
	if err != nil {
		return err
	}
	return httpx.OK(w, prof)
}

func (m *Module) postBitrixLink(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	if p.Kind != auth.KindStudent {
		return httpx.ErrForbidden
	}
	res, err := m.LinkBitrix(r.Context(), p.AccountID)
	if err != nil {
		return httpx.JSON(w, http.StatusBadGateway, map[string]string{"status": "error"})
	}
	return httpx.OK(w, res)
}

/* ───────────── Consent ───────────── */

const diagnosticsConsent = "diagnostics"

func (m *Module) permitsDiagnostics(ctx context.Context, p auth.Principal) (bool, error) {
	if p.Kind == auth.KindGuardian {
		return true, nil
	}
	if p.Kind != auth.KindStudent {
		return false, nil
	}
	profile, err := m.load(ctx, p.AccountID)
	return err == nil && profile.BirthDate != nil && !profile.IsMinor, err
}

func (m *Module) getConsents(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	rows, err := m.d.DB.Query(r.Context(), `
		select distinct on (kind) kind, version, granted, created_at
		from app.consents where account_id = $1 order by kind, created_at desc`, p.AccountID)
	if err != nil {
		return err
	}
	defer rows.Close()
	type consent struct {
		Kind    string    `json:"kind"`
		Version string    `json:"version"`
		Granted bool      `json:"granted"`
		At      time.Time `json:"at"`
	}
	out := []consent{}
	for rows.Next() {
		var c consent
		if err := rows.Scan(&c.Kind, &c.Version, &c.Granted, &c.At); err != nil {
			return err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range out {
		if out[i].Kind == diagnosticsConsent && out[i].Granted {
			allowed, err := m.permitsDiagnostics(r.Context(), p)
			if err != nil {
				return err
			}
			out[i].Granted = allowed
		}
	}
	return httpx.OK(w, out)
}

func (m *Module) postConsent(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	if p.Kind == auth.KindNone {
		return httpx.BadRequest("create the profile first")
	}
	var in struct {
		Kind    string `json:"kind"`
		Version string `json:"version"`
		Granted bool   `json:"granted"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Kind == "" || in.Version == "" {
		return httpx.BadRequest("kind and version are required")
	}
	if in.Kind == diagnosticsConsent && in.Granted {
		allowed, err := m.permitsDiagnostics(r.Context(), p)
		if err != nil {
			return err
		}
		if !allowed {
			return httpx.ErrForbidden
		}
	}
	// Append-only: the history is the record.
	_, err := m.d.DB.Exec(r.Context(), `insert into app.consents (account_id, kind, version, granted) values ($1, $2, $3, $4)`,
		p.AccountID, in.Kind, in.Version, in.Granted)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, nil)
}

/* ───────────── Deletion (store requirement) ───────────── */

func (m *Module) deleteMe(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	ctx := r.Context()
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx, `update app.accounts set deleted_at = now() where id = $1 and deleted_at is null`, p.AccountID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		if _, err := tx.Exec(ctx, `update app.refresh_tokens set revoked_at = now() where account_id = $1 and revoked_at is null`, p.AccountID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into app.jobs (kind, payload, run_at)
			values ($1, jsonb_build_object('accountId', $2::text), now() + interval '30 days')`, jobs.KindAccountDeletion, p.AccountID); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusAccepted, map[string]string{"status": "deletion_scheduled"})
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > n {
		return string([]rune(s)[:n])
	}
	return s
}
