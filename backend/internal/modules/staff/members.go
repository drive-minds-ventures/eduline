package staff

import (
	"context"
	"encoding/json"
	"net/http"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// Teams and DashboardRoles mirror apps/admin/shared/teams.ts (TEAMS ids, ROLES).
var (
	Teams          = []string{"cc", "d2mn", "d2kr", "d4mn", "surgalt", "acc_mn", "acc_kr", "docs", "fr", "deposit", "mgmt", "kt"}
	DashboardRoles = []string{"staff", "accountant", "manager", "admin"}
	AppRoles       = []string{string(auth.RoleAdmin), string(auth.RoleConsultant), string(auth.RoleEditor), string(auth.RoleViewer)}
	Langs          = []string{"mn", "en", "ko"}
)

// Member is a staff member as the dashboard sees them (GET /admin/v1/me, /admin/v1/staff).
type Member struct {
	ID            string   `json:"id"`
	Email         string   `json:"email"`
	Name          string   `json:"name"`
	Role          string   `json:"role"`
	DashboardRole string   `json:"dashboardRole"`
	Teams         []string `json:"teams"`
	BitrixUserID  *int64   `json:"bitrixUserId"`
	Lang          *string  `json:"lang"`
	Active        bool     `json:"active"`
	BitrixSignIn  bool     `json:"bitrixSignIn"` // has signed in with Bitrix24 (changes are made as them)
	// CCSide: which customer centre list they work: mn, kr, both, or "" for the one that goes with their teams.
	CCSide string `json:"ccSide"`
	// DirectorAccess: for a director, approvals (only what waits for their yes) or overview (every team's lists too).
	DirectorAccess string    `json:"directorAccess"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

const memberCols = `a.id::text, coalesce(a.email, ''), coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1)),
	s.role, s.dashboard_role, s.teams, s.bitrix_user_id, s.lang, s.active,
	exists(select 1 from app.crm_bitrix_tokens t where t.account_id = a.id), s.cc_side, s.director_access, s.updated_at`

func scanMember(row pgx.Row) (Member, error) {
	var mb Member
	err := row.Scan(&mb.ID, &mb.Email, &mb.Name, &mb.Role, &mb.DashboardRole, &mb.Teams, &mb.BitrixUserID, &mb.Lang,
		&mb.Active, &mb.BitrixSignIn, &mb.CCSide, &mb.DirectorAccess, &mb.UpdatedAt)
	if mb.Teams == nil {
		mb.Teams = []string{}
	}
	return mb, err
}

func (m *Module) load(ctx context.Context, accountID string) (Member, error) {
	mb, err := scanMember(m.d.DB.QueryRow(ctx, `select `+memberCols+`
		from app.staff_members s join app.accounts a on a.id = s.account_id where s.account_id = $1`, accountID))
	if db.IsNoRows(err) {
		return mb, httpx.ErrNotFound
	}
	return mb, err
}

// GET /admin/v1/staff (admin): everyone on the staff list, active first.
func (m *Module) listStaff(w http.ResponseWriter, r *http.Request) error {
	rows, err := m.d.DB.Query(r.Context(), `select `+memberCols+`
		from app.staff_members s join app.accounts a on a.id = s.account_id
		where a.deleted_at is null order by s.active desc, 3`)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Member, error) { return scanMember(row) })
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"staff": list})
}

type memberIn struct {
	Email         string    `json:"email"`
	Name          *string   `json:"name"`
	Role          *string   `json:"role"`
	DashboardRole *string   `json:"dashboardRole"`
	Teams         *[]string `json:"teams"`
	BitrixUserID  userIDIn  `json:"bitrixUserId"`
	Lang          *string   `json:"lang"`
	Active        *bool     `json:"active"`

	CCSide         *string `json:"ccSide"`
	DirectorAccess *string `json:"directorAccess"`
}

// userIDIn tells a Bitrix24 user left out of the request (kept) from one sent empty: null or 0 (cleared).
type userIDIn struct {
	sent bool
	id   *int64
}

func (u *userIDIn) UnmarshalJSON(b []byte) error {
	var id *int64
	if err := json.Unmarshal(b, &id); err != nil {
		return err
	}
	if id != nil && *id == 0 {
		id = nil
	}
	u.sent, u.id = true, id
	return nil
}

func (in *memberIn) validate() error {
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if len([]rune(n)) > 80 {
			n = string([]rune(n)[:80])
		}
		in.Name = &n
	}
	if in.Role != nil && !slices.Contains(AppRoles, *in.Role) {
		return httpx.BadRequest("role must be admin, consultant, editor or viewer")
	}
	if in.DashboardRole != nil && !slices.Contains(DashboardRoles, *in.DashboardRole) {
		return httpx.BadRequest("dashboardRole must be staff, accountant, manager or admin")
	}
	if in.Teams != nil {
		for _, t := range *in.Teams {
			if !slices.Contains(Teams, t) {
				return httpx.BadRequest("unknown team " + t)
			}
		}
	}
	if in.Lang != nil && *in.Lang != "" && !slices.Contains(Langs, *in.Lang) {
		return httpx.BadRequest("lang must be mn, en or ko")
	}
	if in.CCSide != nil && !slices.Contains([]string{"", "mn", "kr", "both"}, *in.CCSide) {
		return httpx.BadRequest("ccSide must be mn, kr, both or empty")
	}
	if in.DirectorAccess != nil && !slices.Contains([]string{"approvals", "overview"}, *in.DirectorAccess) {
		return httpx.BadRequest("directorAccess must be approvals or overview")
	}
	return nil
}

var errStudentAccount = httpx.NewError(http.StatusConflict, "student_account",
	"This e-mail belongs to a student or guardian account. Use a work e-mail for staff.")

// POST /admin/v1/staff (admin): add someone, or update them by e-mail. Creates the account when it doesn't
// exist yet. They sign in with Bitrix24: the first time, their Bitrix24 e-mail must be this e-mail
// (or set bitrixUserId here), and their Bitrix24 user id is saved.
func (m *Module) saveStaff(w http.ResponseWriter, r *http.Request) error {
	var in memberIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	addr, err := mail.ParseAddress(strings.TrimSpace(in.Email))
	if err != nil || addr.Address != strings.TrimSpace(in.Email) {
		return httpx.BadRequest("enter a valid e-mail")
	}
	email := strings.ToLower(addr.Address)
	if err := in.validate(); err != nil {
		return err
	}
	ctx := r.Context()
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var id, kind string
	err = tx.QueryRow(ctx, `select id::text, kind from app.accounts where lower(email) = $1 and deleted_at is null`, email).Scan(&id, &kind)
	switch {
	case db.IsNoRows(err):
		id = uuid.NewString()
		if _, err := tx.Exec(ctx, `insert into app.accounts (id, kind, email) values ($1, 'staff', $2)`, id, email); err != nil {
			return err
		}
	case err != nil:
		return err
	case kind == "student" || kind == "guardian":
		return errStudentAccount
	case kind != "staff":
		if _, err := tx.Exec(ctx, `update app.accounts set kind = 'staff' where id = $1`, id); err != nil {
			return err
		}
	}
	var before *Member
	if b, err := scanMember(tx.QueryRow(ctx, `select `+memberCols+`
		from app.staff_members s join app.accounts a on a.id = s.account_id where s.account_id = $1`, id)); err == nil {
		before = &b
	} else if !db.IsNoRows(err) {
		return err
	}
	if before == nil {
		if _, err := tx.Exec(ctx, `insert into app.staff_members (account_id, role) values ($1, 'viewer')`, id); err != nil {
			return err
		}
	}
	if in.Active == nil {
		t := true
		in.Active = &t
	}
	after, err := m.apply(ctx, tx, id, in)
	if err != nil {
		return err
	}
	action := "staff.update"
	if before == nil {
		action = "staff.add"
	}
	if err := audit.Log(ctx, tx, auth.MustFrom(ctx).AccountID, action, "staff:"+id, map[string]any{"before": before, "after": after}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	status := http.StatusOK
	if before == nil {
		status = http.StatusCreated
	}
	return httpx.JSON(w, status, after)
}

// PATCH /admin/v1/staff/{accountID} (admin): change some fields.
func (m *Module) patchStaff(w http.ResponseWriter, r *http.Request) error {
	var in memberIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	id := chi.URLParam(r, "accountID")
	ctx := r.Context()
	p := auth.MustFrom(ctx)
	if id == p.AccountID && ((in.Active != nil && !*in.Active) || (in.Role != nil && *in.Role != string(auth.RoleAdmin))) {
		return httpx.NewError(http.StatusConflict, "self_lockout", "You can't remove your own admin access.")
	}
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	before, err := scanMember(tx.QueryRow(ctx, `select `+memberCols+`
		from app.staff_members s join app.accounts a on a.id = s.account_id where s.account_id::text = $1 for update of s`, id))
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	after, err := m.apply(ctx, tx, id, in)
	if err != nil {
		return err
	}
	if err := audit.Log(ctx, tx, p.AccountID, "staff.update", "staff:"+id, map[string]any{"before": before, "after": after}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return httpx.OK(w, after)
}

func (m *Module) apply(ctx context.Context, tx pgx.Tx, id string, in memberIn) (Member, error) {
	var lang *string
	if in.Lang != nil && *in.Lang != "" {
		lang = in.Lang
	}
	if in.BitrixUserID.sent && in.BitrixUserID.id == nil {
		// Their saved Bitrix24 sign-in names the same user and stands in for an empty bitrix_user_id
		// (crm.LoadPersona), so clearing only the column would change nothing.
		if _, err := tx.Exec(ctx, `delete from app.crm_bitrix_tokens t using app.staff_members s
			where s.account_id = t.account_id and t.account_id = $1 and s.bitrix_user_id is not null`, id); err != nil {
			return Member{}, err
		}
	}
	_, err := tx.Exec(ctx, `update app.staff_members set
		display_name   = coalesce($2, display_name),
		role           = coalesce($3, role),
		dashboard_role = coalesce($4, dashboard_role),
		teams          = coalesce($5, teams),
		bitrix_user_id = case when $10 then $6 else bitrix_user_id end,
		lang           = case when $7 then $8 else lang end,
		active         = coalesce($9, active),
		cc_side        = coalesce($11, cc_side),
		director_access = coalesce($12, director_access)
		where account_id = $1`,
		id, in.Name, in.Role, in.DashboardRole, in.Teams, in.BitrixUserID.id, in.Lang != nil, lang, in.Active, in.BitrixUserID.sent, in.CCSide, in.DirectorAccess)
	if err != nil {
		return Member{}, err
	}
	return scanMember(tx.QueryRow(ctx, `select `+memberCols+`
		from app.staff_members s join app.accounts a on a.id = s.account_id where s.account_id = $1`, id))
}

// GET /admin/v1/audit?actor=<accountId>&target=<target or prefix:>&action=<prefix>&before=<id>&limit=<n> (admin)
func (m *Module) listAudit(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	items, err := audit.List(r.Context(), m.d.DB, audit.Filter{
		ActorID: q.Get("actor"), Target: q.Get("target"), ActionPrefix: q.Get("action"), Before: before, Limit: limit,
	})
	if err != nil {
		return err
	}
	if items == nil {
		items = []audit.Entry{}
	}
	return httpx.OK(w, map[string]any{"items": items})
}
