package staff_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/mail"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/push"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/server"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type env struct {
	pool   *pgxpool.Pool
	router http.Handler
}

func open(t *testing.T, opts ...func(*deps.Deps)) *env {
	t.Helper()
	dsn := testutil.DSN(t) // this package's own database, migrated
	ctx := context.Background()
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(pool.Close)
	v, err := auth.NewVerifier(auth.Options{Secret: "test-only-jwt-secret-0123456789abcdef", Issuer: "eduline", Audience: "eduline-app"})
	if err != nil {
		t.Fatal(err)
	}
	store, _ := storage.New(storage.Options{})
	d := &deps.Deps{
		Config: config.Config{Env: "test", CORSOrigins: []string{"*"}, StaffPasswordLogin: true,
			PublicURL: "https://api.test", AdminPath: "/admin"},
		DB: pool, Bitrix: bitrix.New(bitrix.Options{}), Jobs: jobs.New(pool), Storage: store,
		Push: push.New("log", ""), Mail: mail.Log("test@eduline.mn"),
	}
	for _, o := range opts {
		o(d)
	}
	return &env{pool: pool, router: server.New(d, v).Router}
}

// account makes an account with password "secret123"; staffRole "" = not staff.
func (e *env) account(t *testing.T, kind, staffRole string) (id, email string) {
	t.Helper()
	ctx := context.Background()
	id = uuid.NewString()
	email = kind + "-" + id[:8] + "@test.local"
	hash, _ := bcrypt.GenerateFromPassword([]byte("secret123"), bcrypt.MinCost)
	if _, err := e.pool.Exec(ctx, `insert into app.accounts (id, kind, email) values ($1, $2, $3)`, id, kind, email); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `insert into app.credentials (account_id, password_hash) values ($1, $2)`, id, string(hash)); err != nil {
		t.Fatal(err)
	}
	if staffRole != "" {
		if _, err := e.pool.Exec(ctx, `insert into app.staff_members (account_id, role, display_name, teams, dashboard_role)
			values ($1, $2, 'Test Admin', '{d2kr}', 'admin')`, id, staffRole); err != nil {
			t.Fatal(err)
		}
	}
	return id, email
}

type browser struct {
	e       *env
	cookies map[string]*http.Cookie
}

func (b *browser) do(t *testing.T, method, path string, body any, csrf bool) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if csrf {
		req.Header.Set("X-Requested-With", auth.CSRFHeader)
	}
	for _, c := range b.cookies {
		if strings.HasPrefix(path, c.Path) {
			req.AddCookie(c)
		}
	}
	rec := httptest.NewRecorder()
	b.e.router.ServeHTTP(rec, req)
	for _, c := range rec.Result().Cookies() {
		if c.MaxAge < 0 {
			delete(b.cookies, c.Name)
		} else {
			b.cookies[c.Name] = c
		}
	}
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

func TestStaffCookieSignIn(t *testing.T) {
	e := open(t)
	_, email := e.account(t, "staff", "admin")
	b := &browser{e: e, cookies: map[string]*http.Cookie{}}

	if rec := b.do(t, "GET", "/admin/v1/me", nil, false); rec.Code != 401 {
		t.Fatalf("me before sign-in: %d", rec.Code)
	}
	if rec := b.do(t, "POST", "/v1/auth/staff/login", map[string]string{"email": email, "password": "nope12345"}, true); rec.Code != 401 {
		t.Fatalf("wrong password: %d", rec.Code)
	}
	rec := b.do(t, "POST", "/v1/auth/staff/login", map[string]string{"email": email, "password": "secret123"}, true)
	if rec.Code != 200 {
		t.Fatalf("login: %d %s", rec.Code, rec.Body)
	}
	if c := b.cookies[auth.StaffCookie]; c == nil || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("access cookie: %+v", c)
	}
	if c := b.cookies[auth.StaffRefreshCookie]; c == nil || c.Path != "/v1/auth/staff" {
		t.Fatalf("refresh cookie: %+v", c)
	}

	me := decode[map[string]any](t, b.do(t, "GET", "/admin/v1/me", nil, false))
	if me["email"] != email || me["dashboardRole"] != "admin" || me["name"] != "Test Admin" {
		t.Fatalf("me: %v", me)
	}
	if teams, _ := me["teams"].([]any); len(teams) != 1 || teams[0] != "d2kr" {
		t.Fatalf("teams: %v", me["teams"])
	}

	// A cookie-signed write without the header is refused (CSRF).
	if rec := b.do(t, "POST", "/admin/v1/staff", map[string]any{"email": "x@test.local"}, false); rec.Code != 403 {
		t.Fatalf("write without header: %d", rec.Code)
	}

	// Refresh rotates; the old refresh token then ends the sign-in.
	old := *b.cookies[auth.StaffRefreshCookie]
	if rec := b.do(t, "POST", "/v1/auth/staff/refresh", nil, true); rec.Code != 200 {
		t.Fatalf("refresh: %d %s", rec.Code, rec.Body)
	}
	if b.cookies[auth.StaffRefreshCookie].Value == old.Value {
		t.Fatal("refresh token not rotated")
	}
	if rec := b.do(t, "POST", "/v1/auth/staff/refresh", nil, false); rec.Code != 403 {
		t.Fatalf("refresh without header: %d", rec.Code)
	}

	if rec := b.do(t, "POST", "/v1/auth/staff/logout", nil, true); rec.Code != 204 {
		t.Fatalf("logout: %d", rec.Code)
	}
	if _, ok := b.cookies[auth.StaffCookie]; ok {
		t.Fatal("access cookie not cleared")
	}
	b.cookies[auth.StaffRefreshCookie] = &old
	if rec := b.do(t, "POST", "/v1/auth/staff/refresh", nil, true); rec.Code != 401 {
		t.Fatalf("refresh after logout: %d", rec.Code)
	}
}

func TestStaffLoginRefusesNonStaff(t *testing.T) {
	e := open(t)
	_, email := e.account(t, "student", "")
	b := &browser{e: e, cookies: map[string]*http.Cookie{}}
	rec := b.do(t, "POST", "/v1/auth/staff/login", map[string]string{"email": email, "password": "secret123"}, true)
	if rec.Code != 403 || !strings.Contains(rec.Body.String(), "not_staff") {
		t.Fatalf("student staff login: %d %s", rec.Code, rec.Body)
	}
	if len(b.cookies) != 0 {
		t.Fatalf("cookies set for non-staff: %v", b.cookies)
	}
}

func TestStaffAdminCRUDAndAudit(t *testing.T) {
	e := open(t)
	adminID, adminEmail := e.account(t, "staff", "admin")
	_, studentEmail := e.account(t, "student", "")
	b := &browser{e: e, cookies: map[string]*http.Cookie{}}
	if rec := b.do(t, "POST", "/v1/auth/staff/login", map[string]string{"email": adminEmail, "password": "secret123"}, true); rec.Code != 200 {
		t.Fatalf("login: %d", rec.Code)
	}

	newEmail := "consultant-" + uuid.NewString()[:8] + "@test.local"
	rec := b.do(t, "POST", "/admin/v1/staff", map[string]any{
		"email": newEmail, "name": "Болд", "teams": []string{"d2mn"}, "dashboardRole": "manager", "role": "consultant", "lang": "mn",
	}, true)
	if rec.Code != 201 {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	added := decode[map[string]any](t, rec)
	if added["dashboardRole"] != "manager" || added["active"] != true || added["bitrixSignIn"] != false {
		t.Fatalf("added: %v", added)
	}
	id := added["id"].(string)

	if rec := b.do(t, "POST", "/admin/v1/staff", map[string]any{"email": newEmail, "teams": []string{"nope"}}, true); rec.Code != 400 {
		t.Fatalf("bad team: %d", rec.Code)
	}
	if rec := b.do(t, "POST", "/admin/v1/staff", map[string]any{"email": studentEmail}, true); rec.Code != 409 {
		t.Fatalf("student e-mail: %d", rec.Code)
	}

	rec = b.do(t, "PATCH", "/admin/v1/staff/"+id, map[string]any{"active": false, "teams": []string{"d2mn", "d4mn"}}, true)
	if rec.Code != 200 {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body)
	}
	if p := decode[map[string]any](t, rec); p["active"] != false || p["name"] != "Болд" {
		t.Fatalf("patched: %v", p)
	}
	if rec := b.do(t, "PATCH", "/admin/v1/staff/"+adminID, map[string]any{"active": false}, true); rec.Code != 409 {
		t.Fatalf("self lockout: %d", rec.Code)
	}

	list := decode[struct{ Staff []map[string]any }](t, b.do(t, "GET", "/admin/v1/staff", nil, false))
	found := false
	for _, s := range list.Staff {
		found = found || s["id"] == id
	}
	if !found {
		t.Fatal("new member not listed")
	}

	log := decode[struct{ Items []map[string]any }](t, b.do(t, "GET", "/admin/v1/audit?target=staff:"+id, nil, false))
	if len(log.Items) != 2 || log.Items[0]["action"] != "staff.update" || log.Items[1]["action"] != "staff.add" || log.Items[0]["actorEmail"] != adminEmail {
		t.Fatalf("audit: %v", log.Items)
	}
}

// An admin can clear the Bitrix24 user a person was linked to by mistake: null clears it, leaving it out keeps it.
func TestClearLinkedBitrixUser(t *testing.T) {
	e := open(t)
	_, email := e.account(t, "staff", "admin")
	b := &browser{e: e, cookies: map[string]*http.Cookie{}}
	if rec := b.do(t, "POST", "/v1/auth/staff/login", map[string]string{"email": email, "password": "secret123"}, true); rec.Code != 200 {
		t.Fatalf("login: %d", rec.Code)
	}
	id, _ := e.account(t, "staff", "consultant")
	link := func() {
		t.Helper()
		if _, err := e.pool.Exec(t.Context(), `update app.staff_members set bitrix_user_id = 4321 where account_id = $1`, id); err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(t.Context(), `insert into app.crm_bitrix_tokens (account_id, bitrix_user_id, access_sealed, refresh_sealed, expires_at)
			values ($1, 4321, 'x', 'x', now()) on conflict (account_id) do nothing`, id); err != nil {
			t.Fatal(err)
		}
	}
	patch := func(body map[string]any) map[string]any {
		t.Helper()
		rec := b.do(t, "PATCH", "/admin/v1/staff/"+id, body, true)
		if rec.Code != 200 {
			t.Fatalf("patch %v: %d %s", body, rec.Code, rec.Body)
		}
		return decode[map[string]any](t, rec)
	}
	link()
	if m := patch(map[string]any{"name": "Шинэ нэр"}); m["bitrixUserId"] != float64(4321) || m["bitrixSignIn"] != true {
		t.Fatalf("left out, but not kept: %v", m)
	}
	for _, empty := range []any{nil, 0} {
		link()
		if m := patch(map[string]any{"bitrixUserId": empty}); m["bitrixUserId"] != nil || m["bitrixSignIn"] != false {
			t.Fatalf("%v didn't clear it: %v", empty, m)
		}
	}
	if m := patch(map[string]any{"bitrixUserId": 55}); m["bitrixUserId"] != float64(55) {
		t.Fatalf("set: %v", m)
	}
	if rec := b.do(t, "PATCH", "/admin/v1/staff/"+id, map[string]any{"bitrixUserId": "x"}, true); rec.Code != 400 {
		t.Fatalf("not a number: %d", rec.Code)
	}
}
