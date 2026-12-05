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
			_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{
				"ID": strconv.Itoa(fp.userID), "EMAIL": strings.ToUpper(fp.email), "NAME": "Сараа", "LAST_NAME": "Б",
			}})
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
