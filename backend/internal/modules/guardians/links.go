package guardians

// Guardian links: a student invites a parent, the parent accepts with the code, both can see the link.
//
// There is no SMS sender yet, so inviting returns a one-time code (XXXX-XXXX, 7 days) that the student
// passes on. OTP signup redeems it atomically. Existing accounts accept after login:
// their account becomes a guardian and the link 'active'. Only a hash of the code is stored.

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/consent"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const (
	inviteTTL    = 7 * 24 * time.Hour
	maxGuardians = 3 // invited or active, per student
)

// Link is one guardian of a student, as the student and staff see it.
type Link struct {
	ID              string     `json:"id"`
	Relation        string     `json:"relation"`
	FullName        string     `json:"fullName"`
	Phone           string     `json:"phone"`
	Email           *string    `json:"email"`
	Status          string     `json:"status"` // invited | active | revoked
	HasAccount      bool       `json:"hasAccount"`
	InviteExpiresAt *time.Time `json:"inviteExpiresAt"`
	AcceptedAt      *time.Time `json:"acceptedAt"`
	CreatedAt       time.Time  `json:"createdAt"`
}

const linkCols = `l.id::text, l.relation, l.full_name, l.phone, l.email, l.status, l.guardian_id is not null,
	l.invite_expires_at, l.accepted_at, l.created_at`

func scanLink(row pgx.Row) (Link, error) {
	var l Link
	err := row.Scan(&l.ID, &l.Relation, &l.FullName, &l.Phone, &l.Email, &l.Status, &l.HasAccount,
		&l.InviteExpiresAt, &l.AcceptedAt, &l.CreatedAt)
	return l, err
}

func (m *Module) listLinks(r *http.Request, where string, arg any) ([]Link, error) {
	rows, err := m.d.DB.Query(r.Context(), `select `+linkCols+` from app.guardian_links l where `+where+`
		order by l.created_at`, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Link{}
	for rows.Next() {
		l, err := scanLink(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

/* ───────────── Student ───────────── */

// GET /v1/me/guardians: the caller's invited and active guardians.
func (m *Module) myGuardians(w http.ResponseWriter, r *http.Request) error {
	items, err := m.listLinks(r, `l.student_id = $1 and l.status <> 'revoked'`, auth.MustFrom(r.Context()).AccountID)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items})
}

type linkIn struct {
	Relation string  `json:"relation"`
	FullName string  `json:"fullName"`
	Phone    string  `json:"phone"`
	Email    *string `json:"email"`
}

var relations = map[string]bool{"mother": true, "father": true, "other": true}

func (in *linkIn) validate() error {
	if !relations[in.Relation] {
		return httpx.BadRequest("relation must be mother, father or other")
	}
	in.FullName = strings.TrimSpace(in.FullName)
	if in.FullName == "" || len([]rune(in.FullName)) > 80 {
		return httpx.BadRequest("enter the guardian's name (up to 80 characters)")
	}
	phone, ok := normalizePhone(in.Phone)
	if !ok {
		return httpx.NewError(http.StatusBadRequest, "invalid_phone", "a phone number like +97699112233 or 99112233")
	}
	in.Phone = phone
	if in.Email != nil {
		e := strings.ToLower(strings.TrimSpace(*in.Email))
		if e == "" {
			in.Email = nil
		} else if a, err := mail.ParseAddress(e); err != nil || a.Address != e {
			return httpx.NewError(http.StatusBadRequest, "invalid_email", "")
		} else {
			in.Email = &e
		}
	}
	return nil
}

var phoneRE = regexp.MustCompile(`^\+[0-9]{8,15}$`)

// normalizePhone drops spaces, dashes and brackets; 8 digits without a country code are Mongolian.
// The result fits app.accounts.phone: +<8–15 digits>.
func normalizePhone(s string) (string, bool) {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(" -()./", r) {
			return -1
		}
		return r
	}, s)
	if len(s) == 8 && !strings.HasPrefix(s, "+") {
		s = "+976" + s
	}
	return s, phoneRE.MatchString(s)
}

// Invite is a link with its one-time code. The code is only ever shown here.
type Invite struct {
	Link
	InviteCode string `json:"inviteCode"`
}

var (
	errProfileRequired = httpx.NewError(http.StatusConflict, "profile_required", "Fill in your profile first.")
	errTooMany         = httpx.NewError(http.StatusConflict, "too_many_guardians", "Up to 3 guardians.")
	errAlreadyLinked   = httpx.NewError(http.StatusConflict, "already_linked", "This guardian is already linked.")
)

// POST /v1/me/guardians {relation, fullName, phone, email?} → Invite (201). Inviting the same phone again
// (still invited, or removed before) gives a new code and replaces the old one.
func (m *Module) inviteGuardian(w http.ResponseWriter, r *http.Request) error {
	var in linkIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	ctx := r.Context()
	studentID := auth.MustFrom(ctx).AccountID
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// Lock the student's row so two invites at once can't pass the limit together.
	if err := tx.QueryRow(ctx, `select account_id from app.students where account_id = $1 for update`, studentID).Scan(new(string)); db.IsNoRows(err) {
		return errProfileRequired
	} else if err != nil {
		return err
	}
	var existingStatus string
	err = tx.QueryRow(ctx, `select status from app.guardian_links where student_id = $1 and phone = $2`, studentID, in.Phone).Scan(&existingStatus)
	switch {
	case db.IsNoRows(err):
		existingStatus = ""
	case err != nil:
		return err
	case existingStatus == "active":
		return errAlreadyLinked
	}
	var others int
	if err := tx.QueryRow(ctx, `select count(*) from app.guardian_links where student_id = $1 and phone <> $2 and status <> 'revoked'`,
		studentID, in.Phone).Scan(&others); err != nil {
		return err
	}
	if others >= maxGuardians {
		return errTooMany
	}

	code := newInviteCode()
	link, err := scanLink(tx.QueryRow(ctx, `
		insert into app.guardian_links as l (student_id, relation, full_name, phone, email, status, invite_code_hash, invite_expires_at)
		values ($1, $2, $3, $4, $5, 'invited', $6, $7)
		on conflict (student_id, phone) do update set
		  relation = excluded.relation, full_name = excluded.full_name, email = excluded.email, status = 'invited',
		  guardian_id = null, accepted_at = null,
		  invite_code_hash = excluded.invite_code_hash, invite_expires_at = excluded.invite_expires_at
		returning `+linkCols,
		studentID, in.Relation, in.FullName, in.Phone, in.Email, hashCode(code), time.Now().Add(inviteTTL)))
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, Invite{Link: link, InviteCode: code})
}

// DELETE /v1/me/guardians/{id}: remove a guardian (or cancel the invite). 204. The guardian loses access.
func (m *Module) removeGuardian(w http.ResponseWriter, r *http.Request) error {
	tag, err := m.d.DB.Exec(r.Context(), `
		update app.guardian_links set status = 'revoked', invite_code_hash = null, invite_expires_at = null
		where id::text = $1 and student_id = $2`, chi.URLParam(r, "id"), auth.MustFrom(r.Context()).AccountID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.ErrNotFound
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

/* ───────────── Guardian ───────────── */

var (
	errInvalidInvite  = httpx.NewError(http.StatusBadRequest, "invalid_code", "The code is wrong, used or expired. Ask for a new one.")
	errStudentAccount = httpx.NewError(http.StatusConflict, "student_account",
		"This account is a student's. Sign up with another e-mail to be a guardian.")
	errStaffAccount = httpx.NewError(http.StatusConflict, "staff_account", "Staff accounts can't be guardians.")
)

// Child is a student linked to the guardian.
// Child is a student as their guardian sees them: enough to draw the child's journey (the same steps the
// student sees), nothing more.
type Child struct {
	StudentID       string   `json:"studentId"`
	FirstName       string   `json:"firstName"`
	LastName        string   `json:"lastName"`
	Group           string   `json:"group"`
	Programs        []string `json:"programs"`
	ApplyFrom       string   `json:"applyFrom"`
	Degree          string   `json:"degree"`
	IsMinor         bool     `json:"isMinor"`
	DemoJourneyStep *int     `json:"demoJourneyStep"`
	// FormStartedAt, FormSubmittedAt: the child's step 3 form, as on their Profile, so the parent sees the same step
	// the child does (MU-5).
	FormStartedAt   *time.Time `json:"formStartedAt"`
	FormSubmittedAt *time.Time `json:"formSubmittedAt"`
	CreatedAt       time.Time  `json:"createdAt"`
	Relation        string     `json:"relation"`
	AcceptedAt      *time.Time `json:"acceptedAt"`
}

const childCols = `s.account_id::text, s.first_name, s.last_name, coalesce(s.group_id, ''),
	coalesce((select array_agg(sp.group_id order by case when sp.group_id in ('language', 'higher') then 0 else 1 end, sp.enrolled_at asc)
	          from app.student_programs sp where sp.student_id = s.account_id and sp.status = 'active'), '{}'),
	s.apply_from, s.degree,
	coalesce(s.birth_date > current_date - interval '18 years', false), s.demo_journey_step,
	(select f.created_at from app.student_forms f where f.student_id = s.account_id),
	(select f.submitted_at from app.student_forms f where f.student_id = s.account_id),
	s.created_at, l.relation, l.accepted_at`

func scanChild(row pgx.Row) (Child, error) {
	var c Child
	err := row.Scan(&c.StudentID, &c.FirstName, &c.LastName, &c.Group, &c.Programs, &c.ApplyFrom, &c.Degree, &c.IsMinor,
		&c.DemoJourneyStep, &c.FormStartedAt, &c.FormSubmittedAt, &c.CreatedAt, &c.Relation, &c.AcceptedAt)
	if c.Programs == nil {
		c.Programs = []string{}
	}
	if len(c.Programs) == 0 && c.Group != "" {
		c.Programs = []string{c.Group}
	}
	return c, err
}

// POST /v1/guardian/accept {code} → Child. The caller signed up first. An account with no student
// profile becomes a guardian; a student's or staff account can't.
func (m *Module) acceptInvite(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Code string `json:"code"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	me := auth.MustFrom(ctx).AccountID
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var kind string
	var hasProfile bool
	if err := tx.QueryRow(ctx, `select a.kind, exists (select 1 from app.students s where s.account_id = a.id)
		from app.accounts a where a.id = $1 for update`, me).Scan(&kind, &hasProfile); err != nil {
		return err
	}
	switch {
	case kind == "staff":
		return errStaffAccount
	case kind == "student" && hasProfile:
		return errStudentAccount
	}

	linkID, studentID, err := LockInvite(ctx, tx, in.Code)
	if errors.Is(err, ErrInvalidSignupInvite) {
		return errInvalidInvite
	}
	if err != nil {
		return err
	}
	var linked bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from app.guardian_links
		where student_id = $1 and guardian_id = $2 and status = 'active')`, studentID, me).Scan(&linked); err != nil {
		return err
	}
	if linked {
		return errAlreadyLinked
	}
	if kind != "guardian" {
		if _, err := tx.Exec(ctx, `update app.accounts set kind = 'guardian' where id = $1`, me); err != nil {
			return err
		}
	}
	if err := ActivateInvite(ctx, tx, linkID, me); err != nil {
		return err
	}
	child, err := scanChild(tx.QueryRow(ctx, `select `+childCols+`
		from app.guardian_links l join app.students s on s.account_id = l.student_id where l.id = $1`, linkID))
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return httpx.OK(w, child)
}

// GET /v1/guardian/children: the students the guardian is actively linked to.
func (m *Module) myChildren(w http.ResponseWriter, r *http.Request) error {
	rows, err := m.d.DB.Query(r.Context(), `select `+childCols+`
		from app.guardian_links l join app.students s on s.account_id = l.student_id
		where l.guardian_id = $1 and l.status = 'active' order by l.accepted_at`, auth.MustFrom(r.Context()).AccountID)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []Child{}
	for rows.Next() {
		c, err := scanChild(rows)
		if err != nil {
			return err
		}
		items = append(items, c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items})
}

/* ───────────── Staff ───────────── */

// GET /admin/v1/students/{id}/guardians: every link of the student, removed ones too.
func (m *Module) studentGuardians(w http.ResponseWriter, r *http.Request) error {
	if ok, err := m.apps.ReadsAppStudent(r, chi.URLParam(r, "id")); err != nil || !ok {
		return cmp.Or(err, error(httpx.ErrForbidden))
	}
	items, err := m.listLinks(r, `l.student_id::text = $1`, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items})
}

/* ───────────── Codes ───────────── */

// codeAlphabet has no 0/O or 1/I, so a code read out over the phone is typed right. 32 symbols: a random
// byte mod 32 is unbiased. 8 symbols = 40 bits.
const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func newInviteCode() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = codeAlphabet[b[i]%32]
	}
	return string(b[:4]) + "-" + string(b[4:])
}

// NormalizeCode accepts "abcd efgh", "ABCD-EFGH" and the like.
func NormalizeCode(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		case r == '-' || r == ' ':
			return -1
		}
		return r
	}, strings.TrimSpace(s))
}

func hashCode(code string) []byte {
	h := sha256.Sum256([]byte(NormalizeCode(code)))
	return h[:]
}

var ErrInvalidSignupInvite = httpx.NewError(400, "invalid_invite", "The invitation is invalid, used or expired.")

const pendingInvite = ` from app.guardian_links where invite_code_hash = $1 and status = 'invited' and invite_expires_at > clock_timestamp()`

// CheckInvite is a preflight only. Redemption always locks and rechecks the row.
func CheckInvite(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, code string) error {
	var valid bool
	if err := q.QueryRow(ctx, "select exists(select 1"+pendingInvite+")", hashCode(code)).Scan(&valid); err != nil {
		return err
	}
	if !valid {
		return ErrInvalidSignupInvite
	}
	return nil
}

// LockInvite reserves an unexpired invitation until the caller commits or rolls back.
func LockInvite(ctx context.Context, tx pgx.Tx, code string) (string, string, error) {
	var id, student string
	err := tx.QueryRow(ctx, "select id::text, student_id::text"+pendingInvite+" for update", hashCode(code)).Scan(&id, &student)
	if db.IsNoRows(err) {
		return "", "", ErrInvalidSignupInvite
	}
	return id, student, err
}

// ActivateInvite consumes the link locked by LockInvite in this transaction.
func ActivateInvite(ctx context.Context, tx pgx.Tx, id, account string) error {
	tag, err := tx.Exec(ctx, `update app.guardian_links set guardian_id = $2, status = 'active', accepted_at = now(),
 invite_code_hash = null, invite_expires_at = null where id = $1 and status='invited' and invite_expires_at > clock_timestamp()`, id, account)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrInvalidSignupInvite
	}
	return consent.Settle(ctx, tx, `(select student_id from app.guardian_links where id = $1)`, id, account)
}
