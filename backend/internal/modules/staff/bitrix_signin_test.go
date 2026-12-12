package staff_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
)

// fakePortal answers Bitrix24's token exchange and user.current for one user.
type fakePortal struct {
	srv          *httptest.Server
	userID       int
	email        string
	domainOnLine string
	userType     string // USER_TYPE; "" sends none (like the strangers below)
	portalAdmin  bool
}

func newFakePortal(t *testing.T, userID int, email string) *fakePortal {
	fp := &fakePortal{userID: userID, email: email}
	fp.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/token/":
			if r.URL.Query().Get("code") != "good-code" || r.URL.Query().Get("client_secret") != "secret" {
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "acc-" + email, "refresh_token": "ref-" + email, "expires_in": 3600,
				"user_id": fp.userID, "domain": fp.domainOnLine,
			})
		case "/rest/user.current.json":
			_ = r.ParseForm()
			if r.PostForm.Get("auth") != "acc-"+email {
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_token"})
				return
			}
			u := map[string]any{"ID": strconv.Itoa(fp.userID), "EMAIL": strings.ToUpper(fp.email), "NAME": "Сараа", "LAST_NAME": "Б"}
			if fp.userType != "" {
				u["USER_TYPE"] = fp.userType
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"result": u})
		case "/rest/user.admin.json":
			_ = json.NewEncoder(w).Encode(map[string]any{"result": fp.portalAdmin})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(fp.srv.Close)
	fp.domainOnLine = strings.TrimPrefix(fp.srv.URL, "http://")
	return fp
}

const sealKey = "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY" // 32 bytes, base64url

func withOAuth(t *testing.T, fp *fakePortal) func(*deps.Deps) {
	return func(d *deps.Deps) {
		o, err := bitrix.NewOAuth(bitrix.OAuthOptions{PortalURL: fp.srv.URL, ClientID: "app", ClientSecret: "secret",
			TokenURL: fp.srv.URL + "/oauth/token/", SealKey: sealKey})
		if err != nil || o == nil {
			t.Fatalf("oauth: %v", err)
		}
		d.BitrixOAuth = o
	}
}

// signIn walks start → (Bitrix24) → callback and returns the callback's redirect.
func signIn(t *testing.T, b *browser, next, code string, tamperState bool) string {
	t.Helper()
	rec := b.do(t, "GET", "/v1/auth/staff/bitrix/start?next="+url.QueryEscape(next), nil, false)
	if rec.Code != 302 {
		t.Fatalf("start: %d", rec.Code)
	}
	to, _ := url.Parse(rec.Header().Get("Location"))
	if to.Path != "/oauth/authorize/" || to.Query().Get("redirect_uri") != "https://api.test/v1/auth/staff/bitrix/callback" {
		t.Fatalf("authorize url: %s", to)
	}
	state := to.Query().Get("state")
	if tamperState {
		state = "x" + state
	}
	rec = b.do(t, "GET", "/v1/auth/staff/bitrix/callback?code="+code+"&state="+url.QueryEscape(state), nil, false)
	if rec.Code != 302 {
		t.Fatalf("callback: %d %s", rec.Code, rec.Body)
	}
	return rec.Header().Get("Location")
}

func TestBitrixSignIn(t *testing.T) {
	bitrixID := int(uuid.New().ID()%1_000_000) + 1000
	email := "bx-" + uuid.NewString()[:8] + "@test.local"
	fp := newFakePortal(t, bitrixID, email)
	e := open(t, withOAuth(t, fp))
	ctx := context.Background()
	id := uuid.NewString()
	if _, err := e.pool.Exec(ctx, `insert into app.accounts (id, kind, email) values ($1, 'staff', $2)`, id, email); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `insert into app.staff_members (account_id, role, dashboard_role, teams) values ($1, 'consultant', 'staff', '{d2mn}')`, id); err != nil {
		t.Fatal(err)
	}

	b := &browser{e: e, cookies: map[string]*http.Cookie{}}
	methods := decode[map[string]bool](t, b.do(t, "GET", "/v1/auth/staff/methods", nil, false))
	if !methods["bitrix"] || !methods["password"] {
		t.Fatalf("methods: %v", methods)
	}

	// Wrong state: back to the sign-in page, no session.
	if to := signIn(t, b, "/students", "good-code", true); !strings.HasPrefix(to, "/admin/?") || !strings.Contains(to, "signin=expired") {
		t.Fatalf("tampered state: %s", to)
	}
	if _, ok := b.cookies[auth.StaffCookie]; ok {
		t.Fatal("signed in with a bad state")
	}

	// First sign-in matches by e-mail (Bitrix24 sends it upper-case) and lands on next.
	if to := signIn(t, b, "/students?team=d2mn", "good-code", false); to != "/admin/students?team=d2mn" {
		t.Fatalf("redirect: %s", to)
	}
	me := decode[map[string]any](t, b.do(t, "GET", "/admin/v1/me", nil, false))
	if me["id"] != id || me["bitrixUserId"] != float64(bitrixID) || me["bitrixSignIn"] != true {
		t.Fatalf("me: %v", me)
	}
	var sealed string
	if err := e.pool.QueryRow(ctx, `select access_sealed from app.crm_bitrix_tokens where account_id = $1`, id).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sealed, "acc-") {
		t.Fatal("token stored in the clear")
	}
	o, _ := bitrix.NewOAuth(bitrix.OAuthOptions{PortalURL: fp.srv.URL, ClientID: "app", ClientSecret: "secret", SealKey: sealKey})
	if plain, err := o.Open(sealed); err != nil || plain != "acc-"+email {
		t.Fatalf("open sealed: %q %v", plain, err)
	}

	// Another site as next: ignored.
	b2 := &browser{e: e, cookies: map[string]*http.Cookie{}}
	if to := signIn(t, b2, "//evil.example/x", "good-code", false); to != "/admin/" {
		t.Fatalf("open redirect: %s", to)
	}

	// Deactivated: refused.
	if _, err := e.pool.Exec(ctx, `update app.staff_members set active = false where account_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	b3 := &browser{e: e, cookies: map[string]*http.Cookie{}}
	if to := signIn(t, b3, "/", "good-code", false); !strings.Contains(to, "signin=not_staff") {
		t.Fatalf("inactive: %s", to)
	}
}

func TestBitrixSignInRefusesStrangersAndOtherPortals(t *testing.T) {
	fp := newFakePortal(t, 424242, "stranger-"+uuid.NewString()[:8]+"@test.local")
	e := open(t, withOAuth(t, fp))
	b := &browser{e: e, cookies: map[string]*http.Cookie{}}
	if to := signIn(t, b, "/", "good-code", false); !strings.Contains(to, "signin=not_staff") {
		t.Fatalf("stranger: %s", to)
	}
	fp.domainOnLine = "other.bitrix24.com"
	if to := signIn(t, b, "/", "good-code", false); !strings.Contains(to, "signin=failed") {
		t.Fatalf("other portal: %s", to)
	}
	if to := signIn(t, b, "/", "bad-code", false); !strings.Contains(to, "signin=failed") {
		t.Fatalf("bad code: %s", to)
	}
	if len(b.cookies) != 0 {
		t.Fatalf("cookies: %v", b.cookies)
	}
}

// Bitrix24 decides who works here: a portal employee with no staff row is added on first sign-in (viewer, or
// admin when they administer the portal); extranet users, students' e-mails and deactivated staff stay out.
func TestBitrixSignInAddsPortalEmployees(t *testing.T) {
	ctx := context.Background()
	newID := func() int { return int(uuid.New().ID()%1_000_000) + 2_000_000 }
	newEmail := func(p string) string { return p + "-" + uuid.NewString()[:8] + "@test.local" }
	row := func(e *env, bitrixID int) (role, dash, name string, teams []string, active bool) {
		t.Helper()
		if err := e.pool.QueryRow(ctx, `select role, dashboard_role, display_name, teams, active from app.staff_members
			where bitrix_user_id = $1`, bitrixID).Scan(&role, &dash, &name, &teams, &active); err != nil {
			t.Fatalf("staff row for %d: %v", bitrixID, err)
		}
		return
	}

	// An employee: in, as viewer with no teams; the second sign-in reuses the same row.
	fp := newFakePortal(t, newID(), newEmail("emp"))
	fp.userType = "employee"
	e := open(t, withOAuth(t, fp))
	b := &browser{e: e, cookies: map[string]*http.Cookie{}}
	if to := signIn(t, b, "/students", "good-code", false); to != "/admin/students" {
		t.Fatalf("employee: %s", to)
	}
	if role, dash, name, teams, active := row(e, fp.userID); role != "viewer" || dash != "staff" || name != "Сараа Б" || len(teams) != 0 || !active {
		t.Fatalf("employee row: %s %s %q %v %v", role, dash, name, teams, active)
	}
	me := decode[map[string]any](t, b.do(t, "GET", "/admin/v1/me", nil, false))
	if me["bitrixUserId"] != float64(fp.userID) {
		t.Fatalf("me: %v", me)
	}
	if to := signIn(t, &browser{e: e, cookies: map[string]*http.Cookie{}}, "/", "good-code", false); to != "/admin/" {
		t.Fatalf("second sign-in: %s", to)
	}
	var n int
	if err := e.pool.QueryRow(ctx, `select count(*) from app.staff_members where bitrix_user_id = $1`, fp.userID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("rows: %d %v", n, err)
	}

	// Deactivated by an admin: stays out, not re-added.
	if _, err := e.pool.Exec(ctx, `update app.staff_members set active = false where bitrix_user_id = $1`, fp.userID); err != nil {
		t.Fatal(err)
	}
	if to := signIn(t, &browser{e: e, cookies: map[string]*http.Cookie{}}, "/", "good-code", false); !strings.Contains(to, "signin=not_staff") {
		t.Fatalf("deactivated: %s", to)
	}

	// A portal administrator: admin.
	fa := newFakePortal(t, newID(), newEmail("adm"))
	fa.userType, fa.portalAdmin = "employee", true
	ea := open(t, withOAuth(t, fa))
	if to := signIn(t, &browser{e: ea, cookies: map[string]*http.Cookie{}}, "/", "good-code", false); to != "/admin/" {
		t.Fatalf("portal admin: %s", to)
	}
	if role, dash, _, _, _ := row(ea, fa.userID); role != "admin" || dash != "admin" {
		t.Fatalf("portal admin row: %s %s", role, dash)
	}

	// An extranet collaborator: out.
	fx := newFakePortal(t, newID(), newEmail("ext"))
	fx.userType, fx.portalAdmin = "extranet", true
	ex := open(t, withOAuth(t, fx))
	if to := signIn(t, &browser{e: ex, cookies: map[string]*http.Cookie{}}, "/", "good-code", false); !strings.Contains(to, "signin=not_staff") {
		t.Fatalf("extranet: %s", to)
	}

	// An employee whose e-mail is a student's account: out, and the student stays a student.
	fs := newFakePortal(t, newID(), newEmail("stu"))
	fs.userType = "employee"
	es := open(t, withOAuth(t, fs))
	sid := uuid.NewString()
	if _, err := es.pool.Exec(ctx, `insert into app.accounts (id, kind, email) values ($1, 'student', $2)`, sid, fs.email); err != nil {
		t.Fatal(err)
	}
	if to := signIn(t, &browser{e: es, cookies: map[string]*http.Cookie{}}, "/", "good-code", false); !strings.Contains(to, "signin=not_staff") {
		t.Fatalf("student e-mail: %s", to)
	}
	var kind string
	if err := es.pool.QueryRow(ctx, `select kind from app.accounts where id = $1`, sid).Scan(&kind); err != nil || kind != "student" {
		t.Fatalf("student account: %s %v", kind, err)
	}
}
