package crm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/approvers"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// ViewAsCookie holds who an admin is looking at the dashboard as (8 hours). Only an admin's cookie counts,
// so nobody else gains anything by setting it.
const ViewAsCookie = "eduline_view_as"

// Actual is the signed-in staff member, whoever they are viewing as.
type Actual struct {
	AccountID    string
	Email        string
	Name         string
	AppRole      auth.StaffRole
	Role         Role // dashboard role; an app admin is a dashboard admin too
	Teams        []string
	BitrixUserID *int64
	Lang         *string
	Sensitive    []string // their own groups of sensitive fields, whoever they are viewing as
}

func (a Actual) IsAdmin() bool { return a.Role == RoleAdmin }

type ctxKey struct{}

type who struct {
	actual  Actual
	persona Persona
}

func actualFrom(ctx context.Context) Actual {
	w, _ := ctx.Value(ctxKey{}).(who)
	return w.actual
}

func personaFrom(ctx context.Context) Persona {
	w, _ := ctx.Value(ctxKey{}).(who)
	return w.persona
}

// LoadPersona loads the authenticated staff member and applies an admin's eduline_view_as cookie.
func LoadPersona(ctx context.Context, pool *pgxpool.Pool, r *http.Request) (Actual, Persona, error) {
	p := auth.MustFrom(r.Context())
	a := Actual{AccountID: p.AccountID, AppRole: p.StaffRole}
	var role, director, side string
	err := pool.QueryRow(ctx, `
		select coalesce(a.email, ''), coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1)),
		       s.dashboard_role, s.teams,
		       coalesce(s.bitrix_user_id, (select t.bitrix_user_id from app.crm_bitrix_tokens t where t.account_id = a.id)),
		       s.lang, s.director_access, s.cc_side
		from app.staff_members s join app.accounts a on a.id = s.account_id
		where s.account_id = $1 and s.active`, p.AccountID).Scan(&a.Email, &a.Name, &role, &a.Teams, &a.BitrixUserID, &a.Lang, &director, &side)
	if db.IsNoRows(err) {
		return Actual{}, Persona{}, httpx.ErrForbidden
	}
	if err != nil {
		return Actual{}, Persona{}, err
	}
	a.Role = Role(role)
	if p.StaffRole == auth.RoleAdmin {
		a.Role = RoleAdmin
	}
	if a.Teams == nil {
		a.Teams = []string{}
	}
	persona := Persona{Email: a.Email, Name: a.Name, Teams: a.Teams, Role: a.Role, BitrixUserID: a.BitrixUserID,
		Overview: director == "overview" && slices.Contains(a.Teams, "mgmt"), CCSide: side}
	if a.IsAdmin() {
		if c, err := r.Cookie(ViewAsCookie); err == nil {
			if v := parseViewAs(c.Value); v != nil {
				persona.Teams, persona.Role, persona.BitrixUserID, persona.Overview, persona.CCSide = v.Teams, v.Role, v.BitrixUserID, false, ""
				persona.ViewAs = &struct {
					Label string `json:"label"`
				}{v.Label}
			}
		}
	}
	if persona.HideRefunds, err = hiddenRefunds(ctx, pool, persona); err != nil {
		return Actual{}, Persona{}, err
	}
	matrix, err := sensitiveSetting.Get(ctx, pool)
	if err != nil {
		return Actual{}, Persona{}, err
	}
	if persona.Pages, err = pagesSetting.Get(ctx, pool); err != nil {
		return Actual{}, Persona{}, err
	}
	a.Sensitive = groupsOf(matrix, Persona{Teams: a.Teams, Role: a.Role})
	persona.Sensitive = groupsOf(matrix, persona)
	return a, persona, nil
}

func hiddenRefunds(ctx context.Context, pool *pgxpool.Pool, p Persona) (string, error) {
	if p.BitrixUserID == nil {
		return "", nil
	}
	who, err := approvers.Load(ctx, pool)
	return who.HidesRefunds(p.BitrixUserID), err
}

// withPersona loads the caller's dashboard role and teams, and applies an admin's view-as cookie.
func (m *Module) withPersona(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, persona, err := LoadPersona(r.Context(), m.d.DB, r)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, who{actual: a, persona: persona})))
	})
}

type viewAs struct {
	Teams        []string `json:"teams"`
	Role         Role     `json:"role"`
	BitrixUserID *int64   `json:"bitrixUserId"`
	Label        string   `json:"label"`
}

func validRole(r Role) bool { return slices.Contains(rules.Roles, r) }

// cleanTeams keeps known team ids, once each.
func cleanTeams(in []string, except string) []string {
	out := []string{}
	for _, id := range in {
		if id != except && TeamByID(id) != nil && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func parseViewAs(raw string) *viewAs {
	s, err := url.QueryUnescape(raw)
	if err != nil {
		return nil
	}
	var v viewAs
	if json.Unmarshal([]byte(s), &v) != nil || !validRole(v.Role) {
		return nil
	}
	v.Teams = cleanTeams(v.Teams, "")
	if v.BitrixUserID != nil && *v.BitrixUserID == 0 {
		v.BitrixUserID = nil
	}
	v.Label = cut(v.Label, 80)
	return &v
}

// POST /admin/v1/crm/admin/view-as {teams, role, bitrixUserId, label}
func (m *Module) setViewAs(w http.ResponseWriter, r *http.Request) error {
	var in viewAs
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if !validRole(in.Role) {
		return httpx.NewError(http.StatusBadRequest, "bad_role", "")
	}
	in.Teams = cleanTeams(in.Teams, "")
	in.Label = cut(in.Label, 80)
	raw, _ := json.Marshal(in)
	http.SetCookie(w, &http.Cookie{Name: ViewAsCookie, Value: url.QueryEscape(string(raw)), Path: "/", HttpOnly: true,
		Secure: m.secureCookies(), SameSite: http.SameSiteLaxMode, MaxAge: 8 * 3600})
	return httpx.OK(w, map[string]bool{"ok": true})
}

// DELETE /admin/v1/crm/admin/view-as
func (m *Module) clearViewAs(w http.ResponseWriter, _ *http.Request) error {
	http.SetCookie(w, &http.Cookie{Name: ViewAsCookie, Value: "", Path: "/", HttpOnly: true,
		Secure: m.secureCookies(), SameSite: http.SameSiteLaxMode, MaxAge: -1})
	return httpx.OK(w, map[string]bool{"ok": true})
}

// Same rule as the sign-in cookies (authn/staffweb.go).
func (m *Module) secureCookies() bool { return m.d.Config.Env != "dev" && m.d.Config.Env != "test" }
