package authn

// The staff dashboard is a web page. Staff sign in with their Bitrix24 account, and the session lives
// in httpOnly cookies, not in JavaScript:
//
//	GET  /v1/auth/staff/methods                 → {bitrix, password}: which sign-in buttons to show
//	GET  /v1/auth/staff/bitrix/start?next=/x    → redirect to Bitrix24's sign-in page
//	GET  /v1/auth/staff/bitrix/callback         → Bitrix24 sends the person back here; sets both cookies,
//	                                              stores their Bitrix24 tokens (sealed), redirects to next
//	POST /v1/auth/staff/login {email, password} → dev and demo only (STAFF_PASSWORD_LOGIN, never in prod)
//	POST /v1/auth/staff/refresh                 → rotates both cookies; the page calls it after a 401
//	POST /v1/auth/staff/logout                  → ends the sign-in, clears both cookies
//
// A Bitrix24 user gets in when app.staff_members has their Bitrix24 user id, or, the first time, their
// Bitrix24 e-mail (the id is then saved). Admins add people under Тохиргоо → Ажилтнууд.
// The access cookie (auth.StaffCookie) is read by auth.Middleware and expires with the token (15 min).
// The refresh cookie is only sent to /v1/auth/staff. Refresh and logout must carry
// X-Requested-With: eduline-admin, like every cookie-signed write.

import (
	"crypto/subtle"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const (
	staffRefreshPath = "/v1/auth/staff"
	bitrixStatePath  = "/v1/auth/staff/bitrix"
	bitrixStateName  = "eduline_staff_state"
)

var (
	errNotStaff  = httpx.NewError(http.StatusForbidden, "not_staff", "This account is not on the staff list. Ask an admin to add you.")
	errBadOrigin = httpx.NewError(http.StatusForbidden, "bad_origin", "")
	errNoRefresh = httpx.NewError(http.StatusUnauthorized, "not_signed_in", "")
)

func (m *Module) staffRoutes(r chi.Router) {
	r.Get("/staff/methods", httpx.H(m.staffMethods))
	r.Get("/staff/bitrix/start", m.bitrixStart)
	r.Get("/staff/bitrix/callback", m.bitrixCallback)
	if m.d.Config.StaffPasswordLogin {
		r.Post("/staff/login", httpx.H(m.staffLogin))
	}
	r.Post("/staff/refresh", httpx.H(m.staffRefresh))
	r.Post("/staff/logout", httpx.H(m.staffLogout))
}

type staffSession struct {
	AccountID       string    `json:"accountId"`
	AccessExpiresAt time.Time `json:"accessExpiresAt"`
}

func (m *Module) staffMethods(w http.ResponseWriter, _ *http.Request) error {
	return httpx.OK(w, map[string]bool{"bitrix": m.d.BitrixOAuth != nil, "password": m.d.Config.StaffPasswordLogin})
}

/* ───────────── Bitrix24 sign-in ───────────── */

func (m *Module) bitrixStart(w http.ResponseWriter, r *http.Request) {
	if m.d.BitrixOAuth == nil {
		m.backToAdmin(w, r, "", "not_set_up")
		return
	}
	state := randomToken()
	// The state cookie must survive the trip to Bitrix24 and back (a cross-site top-level GET): Lax.
	http.SetCookie(w, &http.Cookie{
		Name: bitrixStateName, Value: state + "|" + safeNext(r.URL.Query().Get("next")), Path: bitrixStatePath,
		MaxAge: 600, HttpOnly: true, Secure: m.secureCookies(), SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, m.d.BitrixOAuth.AuthorizeURL(state, m.d.Config.PublicURL+bitrixStatePath+"/callback"), http.StatusFound)
}

func (m *Module) bitrixCallback(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: bitrixStateName, Value: "", Path: bitrixStatePath, MaxAge: -1,
		HttpOnly: true, Secure: m.secureCookies(), SameSite: http.SameSiteLaxMode})
	c, err := r.Cookie(bitrixStateName)
	if err != nil || m.d.BitrixOAuth == nil {
		m.backToAdmin(w, r, "", "expired")
		return
	}
	want, next, _ := strings.Cut(c.Value, "|")
	next = safeNext(next)
	got := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")
	if want == "" || code == "" || subtle.ConstantTimeCompare([]byte(want), []byte(got)) != 1 {
		m.backToAdmin(w, r, next, "expired")
		return
	}
	ctx := r.Context()
	o := m.d.BitrixOAuth
	tok, err := o.Exchange(ctx, code)
	if err != nil {
		slog.Warn("bitrix sign-in: token exchange", "err", err)
		m.backToAdmin(w, r, next, "failed")
		return
	}
	user, err := o.CurrentUser(ctx, tok.Access)
	if err != nil || (tok.UserID != 0 && tok.UserID != user.ID) {
		slog.Warn("bitrix sign-in: user.current", "err", err, "tokenUser", tok.UserID, "user", user.ID)
		m.backToAdmin(w, r, next, "failed")
		return
	}
	tok.UserID = user.ID
	accountID, email, err := m.staffForBitrixUser(r, user)
	if err == errNotStaff {
		slog.Info("bitrix sign-in: not on the staff list", "bitrixUser", user.ID)
		m.backToAdmin(w, r, next, "not_staff")
		return
	}
	if err == nil {
		err = m.saveBitrixToken(r, accountID, tok, o)
	}
	var toks Tokens
	if err == nil {
		toks, err = m.issue(ctx, m.d.DB, accountID, email, uuid.New(), r.UserAgent())
	}
	if err == nil {
		err = audit.Log(ctx, m.d.DB, accountID, "staff.signin", "staff:"+accountID, map[string]any{"via": "bitrix", "bitrixUserId": user.ID})
	}
	if err != nil {
		slog.Error("bitrix sign-in", "err", err)
		m.backToAdmin(w, r, next, "failed")
		return
	}
	m.setStaffCookies(w, toks)
	http.Redirect(w, r, m.d.Config.AdminPath+next, http.StatusFound)
}

// staffForBitrixUser finds the active staff member for a Bitrix24 user: by saved Bitrix24 id, or the first
// time by e-mail (then saves the id). A Bitrix24 id already saved on someone else never matches by e-mail.
func (m *Module) staffForBitrixUser(r *http.Request, u bitrix.User) (accountID, email string, err error) {
	ctx := r.Context()
	var active bool
	err = m.d.DB.QueryRow(ctx, `
		select a.id::text, coalesce(a.email, ''), s.active from app.staff_members s join app.accounts a on a.id = s.account_id
		where s.bitrix_user_id = $1 and a.deleted_at is null`, u.ID).Scan(&accountID, &email, &active)
	if db.IsNoRows(err) && u.Email != "" {
		err = m.d.DB.QueryRow(ctx, `
			update app.staff_members s set bitrix_user_id = $1 from app.accounts a
			where a.id = s.account_id and lower(a.email) = $2 and a.deleted_at is null and s.bitrix_user_id is null
			returning a.id::text, coalesce(a.email, ''), s.active`, u.ID, u.Email).Scan(&accountID, &email, &active)
	}
	if db.IsNoRows(err) || (err == nil && !active) {
		return "", "", errNotStaff
	}
	return accountID, email, err
}

func (m *Module) saveBitrixToken(r *http.Request, accountID string, t bitrix.Token, o *bitrix.OAuth) error {
	access, err := o.Seal(t.Access)
	if err != nil {
		return err
	}
	refresh, err := o.Seal(t.Refresh)
	if err != nil {
		return err
	}
	_, err = m.d.DB.Exec(r.Context(), `
		insert into app.crm_bitrix_tokens (account_id, bitrix_user_id, access_sealed, refresh_sealed, expires_at)
		values ($1, $2, $3, $4, $5)
		on conflict (account_id) do update set bitrix_user_id = excluded.bitrix_user_id, access_sealed = excluded.access_sealed,
			refresh_sealed = excluded.refresh_sealed, expires_at = excluded.expires_at, refreshed_at = now()`,
		accountID, t.UserID, access, refresh, t.ExpiresAt)
	return err
}

// backToAdmin sends the browser to the dashboard's sign-in page with ?signin=<why>.
func (m *Module) backToAdmin(w http.ResponseWriter, r *http.Request, next, why string) {
	q := url.Values{"signin": {why}}
	if next != "" && next != "/" {
		q.Set("next", next)
	}
	http.Redirect(w, r, m.d.Config.AdminPath+"/?"+q.Encode(), http.StatusFound)
}

// safeNext keeps only a path inside the dashboard ("/students?x=1"), never another site.
func safeNext(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.ContainsAny(next, "\\\r\n") {
		return "/"
	}
	return next
}

/* ───────────── Password sign-in (dev and demo only) ───────────── */

func (m *Module) staffLogin(w http.ResponseWriter, r *http.Request) error {
	var in credentialsIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	id, email, err := m.checkCredentials(r.Context(), in)
	if err != nil {
		return err
	}
	var active bool
	if err := m.d.DB.QueryRow(r.Context(),
		`select exists(select 1 from app.staff_members where account_id = $1 and active)`, id).Scan(&active); err != nil {
		return err
	}
	if !active {
		return errNotStaff
	}
	toks, err := m.issue(r.Context(), m.d.DB, id, email, uuid.New(), r.UserAgent())
	if err != nil {
		return err
	}
	m.setStaffCookies(w, toks)
	return httpx.OK(w, staffSession{AccountID: toks.AccountID, AccessExpiresAt: toks.AccessExpiresAt})
}

/* ───────────── Session ───────────── */

func (m *Module) staffRefresh(w http.ResponseWriter, r *http.Request) error {
	if r.Header.Get("X-Requested-With") != auth.CSRFHeader {
		return errBadOrigin
	}
	c, err := r.Cookie(auth.StaffRefreshCookie)
	if err != nil || c.Value == "" {
		return errNoRefresh
	}
	toks, err := m.rotate(r.Context(), c.Value, r.UserAgent())
	if err != nil {
		m.clearStaffCookies(w)
		return err
	}
	m.setStaffCookies(w, toks)
	return httpx.OK(w, staffSession{AccountID: toks.AccountID, AccessExpiresAt: toks.AccessExpiresAt})
}

func (m *Module) staffLogout(w http.ResponseWriter, r *http.Request) error {
	if r.Header.Get("X-Requested-With") != auth.CSRFHeader {
		return errBadOrigin
	}
	if c, err := r.Cookie(auth.StaffRefreshCookie); err == nil && c.Value != "" {
		if err := m.endSignIn(r.Context(), c.Value); err != nil {
			return err
		}
	}
	m.clearStaffCookies(w)
	return httpx.JSON(w, http.StatusNoContent, nil)
}

// secureCookies: always, except on a developer's machine (Safari drops Secure cookies on http://localhost).
func (m *Module) secureCookies() bool { return m.d.Config.Env != "dev" && m.d.Config.Env != "test" }

// Session cookies are Lax, not Strict: the first page after Bitrix24's redirect must already be signed in.
// Cross-site writes are still refused by the X-Requested-With check.
func (m *Module) setStaffCookies(w http.ResponseWriter, t Tokens) {
	http.SetCookie(w, &http.Cookie{
		Name: auth.StaffCookie, Value: t.AccessToken, Path: "/", Expires: t.AccessExpiresAt,
		HttpOnly: true, Secure: m.secureCookies(), SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name: auth.StaffRefreshCookie, Value: t.RefreshToken, Path: staffRefreshPath, Expires: t.RefreshExpiresAt,
		HttpOnly: true, Secure: m.secureCookies(), SameSite: http.SameSiteLaxMode,
	})
}

func (m *Module) clearStaffCookies(w http.ResponseWriter) {
	for _, c := range []struct{ name, path string }{{auth.StaffCookie, "/"}, {auth.StaffRefreshCookie, staffRefreshPath}} {
		http.SetCookie(w, &http.Cookie{
			Name: c.name, Value: "", Path: c.path, MaxAge: -1,
			HttpOnly: true, Secure: m.secureCookies(), SameSite: http.SameSiteLaxMode,
		})
	}
}
