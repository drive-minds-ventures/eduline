package server_test

// Access rules for the whole API, checked on every route the router has, so a route added later is covered
// without anyone writing a new test:
//
//   - every route needs a valid token, except the ones listed in publicRoutes
//   - /admin/v1 is for active staff only
//   - a viewer can only read; staff management, the audit log and dev tools are admin-only
//   - a deleted account's token stops working
//   - one student (or a guardian) can't reach another student's data
//
// If one of these fails after you add a route: guard the route (auth.RequireStaff / auth.RequireKind),
// don't widen the lists here. Change a list only when the rule itself changes, and say so in the PR.

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// publicRoutes answer without a token. Keep this list short: each entry is a door anyone can open.
var publicRoutes = map[string]bool{
	"GET /healthz":                  true,
	"GET /readyz":                   true,
	"GET /openapi.yaml":             true,
	"GET /docs":                     true,
	"GET /dev/bitrix":               true, // the page only; its API calls are under /admin/v1 (admin)
	"POST /webhooks/qpay/{key}":     true, // Single-invoice capability, verified against Merchant V2.
	"POST /webhooks/bitrix":         true, // checks Bitrix24's application_token itself
	"GET /webhooks/meta":            true, // Meta's check of the address: answers only to our verify token
	"POST /webhooks/meta":           true, // Facebook and Instagram messages: every body is signed with our app secret
	"POST /v1/auth/signup/invite":   true, // Parents check a code before entering account details.
	"POST /v1/auth/signup/code":     true, // Public before the account exists, like signup.
	"POST /v1/auth/signup/confirm":  true, // Exchange a student email OTP before collecting profile data.
	"POST /v1/auth/signup/complete": true, // Requires the one-time verification token.
	"POST /v1/auth/signup/verify":   true,
	"POST /v1/auth/signup":          true,
	"POST /v1/auth/login":           true,
	"POST /v1/auth/refresh":         true,
	"POST /v1/auth/logout":          true,
	"POST /v1/auth/password/forgot": true,
	"POST /v1/auth/password/reset":  true,
	"GET /v1/groups":                true, // shown on the sign-up screen
	"GET /v1/app/version":           true, // "is my build still supported": version numbers and the store link, no data
	// The contract PDF opens in the in-app browser, which can't send a token: the link itself is signed, names one
	// student and one PDF, and expires in an hour (contracts/doclink.go).
	"GET /v1/contract/document/{token}": true,
	// A contract our app made: the robots' e-mails and eduline-forms link to it, as they did to Bitrix24's public
	// document link. The token is 24 random bytes and names one PDF (contracts/doclink.go serveAppFile).
	"GET /v1/contract/file/{token}": true,
	// The Seoul contract's confirmation link from the contract e-mail (crm/confirm.go, replacing eduline-forms' /c/<token>):
	// the random token in the address is the key.
	"GET /v1/contract/confirm/{token}":  true,
	"POST /v1/contract/confirm/{token}": true,
	// A student's encrypted file, opened by the phone's browser, which can't send a token: the address is a sealed link the
	// server made after checking who asks. It names one file and lasts minutes, like the bucket's own presigned links
	// that it replaces (storage/sealed.go).
	"GET /v1/file/{token}": true,
	// The registration forms (crm/forms.go, replacing eduline-forms): public pages a student fills without an
	// account. A personal link's token and a consultant link's tag are random keys; issue needs FORMS_ISSUE_KEY.
	"GET /v1/forms":                true,
	"GET /v1/forms/assets/{file}":  true,
	"GET /v1/forms/issue":          true,
	"POST /v1/forms/issue":         true,
	"GET /v1/forms/{slug}":         true,
	"GET /v1/forms/{slug}/{ref}":   true,
	"POST /v1/forms/{slug}/submit": true,
	// Staff dashboard sign-in (authn/staffweb.go): the way in, so no token yet. refresh and logout use the
	// httpOnly refresh cookie plus the X-Requested-With CSRF header instead of a bearer token.
	"GET /v1/auth/staff/methods":         true, // which sign-in buttons to show; two booleans, no data
	"GET /v1/auth/staff/bitrix/start":    true, // redirect to Bitrix24's sign-in page
	"GET /v1/auth/staff/bitrix/callback": true, // Bitrix24 returns here; checked against the state cookie
	"POST /v1/auth/staff/refresh":        true,
	"POST /v1/auth/staff/logout":         true,
	// POST /v1/auth/staff/login exists only with STAFF_PASSWORD_LOGIN (never in prod), and POST /v1/auth/staff/code and
	// …/code/verify only with STAFF_EMAIL_CODES (staff sign-in with an e-mailed code), so they're not listed.
}

// adminOnlyPrefixes are /admin/v1 areas that only the admin role may use.
var adminOnlyPrefixes = []string{
	"/admin/v1/staff",
	"/admin/v1/audit",
	"/admin/v1/dev/",
	"/admin/v1/crm/admin/", // the dashboard's admin tools (view as, refresh, health)
	"/admin/v1/crm/test/",  // Admin → Test students
}

type route struct{ method, pattern string }

func (r route) key() string { return r.method + " " + r.pattern }

var param = regexp.MustCompile(`\{[^}]+\}`)

// path fills every {param} with a UUID that matches nothing in the database.
func (r route) path() string {
	return param.ReplaceAllString(r.pattern, "00000000-0000-4000-8000-000000000000")
}

// allRoutes lists every route of the API, built with dev tools on so their routes are checked too.
func allRoutes(t *testing.T, env *testutil.Env) []route {
	t.Helper()
	mux, ok := env.Router.(chi.Routes)
	if !ok {
		t.Fatalf("router is %T, want a chi router", env.Router)
	}
	var out []route
	err := chi.Walk(mux, func(method, pattern string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if method == http.MethodOptions || method == http.MethodHead {
			return nil
		}
		out = append(out, route{method, strings.TrimSuffix(pattern, "/*")})
		return nil
	})
	if err != nil {
		t.Fatalf("walk routes: %v", err)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].key() < out[j].key() })

	// Guard against a test that silently checks nothing, and against a stale public list.
	if len(out) < 50 {
		t.Fatalf("found only %d routes; the walk is broken", len(out))
	}
	seen := map[string]bool{}
	for _, r := range out {
		seen[r.key()] = true
	}
	for k := range publicRoutes {
		if !seen[k] {
			t.Errorf("publicRoutes lists %q, but the router has no such route: remove it from the list", k)
		}
	}
	return out
}

func adminRoutes(rs []route) []route {
	var out []route
	for _, r := range rs {
		if strings.HasPrefix(r.pattern, "/admin/v1/") {
			out = append(out, r)
		}
	}
	return out
}

func expectStatus(t *testing.T, env *testutil.Env, r route, tok string, want int, who string) {
	t.Helper()
	rec := env.Do(t, r.method, r.path(), tok, nil)
	if rec.Code != want {
		t.Errorf("%s as %s: got %d, want %d (body: %.200s)", r.key(), who, rec.Code, want, rec.Body.String())
	}
}

func TestEveryRouteNeedsSignIn(t *testing.T) {
	env := testutil.Open(t, testutil.WithDevTools())
	routes := allRoutes(t, env)

	// A real account, so the only thing wrong with each token is the token itself.
	id, email := env.SeedStudent(t, "Token", "Holder")
	expired, _, err := env.Verifier.Issue(id, email, -time.Minute)
	if err != nil {
		t.Fatalf("issue expired token: %v", err)
	}
	badTokens := map[string]string{
		"no token":      "",
		"garbage token": "not-a-jwt",
		"expired token": expired,
		"forged token":  env.Token(t, id)[:20] + "x" + env.Token(t, id)[21:], // one character changed
	}

	for _, r := range routes {
		if publicRoutes[r.key()] {
			continue
		}
		for who, tok := range badTokens {
			expectStatus(t, env, r, tok, http.StatusUnauthorized, who)
		}
	}
}

func TestAdminAPIIsStaffOnly(t *testing.T) {
	env := testutil.Open(t, testutil.WithDevTools())
	routes := adminRoutes(allRoutes(t, env))

	student, _ := env.SeedStudent(t, "Not", "Staff")
	guardian, _ := env.SeedGuardian(t)
	staffNoRole, _ := env.SeedAccount(t, "staff") // a staff account nobody granted a role
	formerStaff, _ := env.SeedStaff(t, auth.RoleAdmin)
	env.Exec(t, `update app.staff_members set active = false where account_id = $1`, formerStaff)

	callers := map[string]string{
		"student":                  env.Token(t, student),
		"guardian":                 env.Token(t, guardian),
		"staff account, no role":   env.Token(t, staffNoRole),
		"deactivated staff member": env.Token(t, formerStaff),
	}
	for _, r := range routes {
		for who, tok := range callers {
			expectStatus(t, env, r, tok, http.StatusForbidden, who)
		}
	}
}

func TestViewerCanOnlyRead(t *testing.T) {
	env := testutil.Open(t, testutil.WithDevTools())
	viewer, _ := env.SeedStaff(t, auth.RoleViewer)
	tok := env.Token(t, viewer)

	for _, r := range adminRoutes(allRoutes(t, env)) {
		if r.method == http.MethodGet {
			continue
		}
		expectStatus(t, env, r, tok, http.StatusForbidden, "viewer")
	}
}

// Team managers publish the app's news (decided Dec 2026), on top of the editors. Every other staff member stays out,
// and a manager whose app role is viewer only reads.
func TestWhoMayPublishPosts(t *testing.T) {
	env := testutil.Open(t)
	person := func(role auth.StaffRole, dash string) string {
		id, _ := env.SeedStaff(t, role)
		env.SetDashboard(t, id, dash, "d2mn")
		return env.Token(t, id)
	}
	for _, c := range []struct {
		who, tok    string
		read, write bool
	}{
		{"team manager", person(auth.RoleConsultant, "manager"), true, true},
		{"editor", person(auth.RoleEditor, "staff"), true, true},
		{"admin", person(auth.RoleAdmin, "admin"), true, true},
		{"manager who is a viewer", person(auth.RoleViewer, "manager"), true, false},
		{"consultant", person(auth.RoleConsultant, "staff"), false, false},
		{"accountant", person(auth.RoleConsultant, "accountant"), false, false},
		{"viewer", person(auth.RoleViewer, "staff"), false, false},
	} {
		status := func(ok bool, want int) int {
			if ok {
				return want
			}
			return http.StatusForbidden
		}
		id := "00000000-0000-4000-8000-000000000000"
		if rec := env.Do(t, "GET", "/admin/v1/posts", c.tok, nil); rec.Code != status(c.read, 200) {
			t.Errorf("%s lists posts: %d %s", c.who, rec.Code, rec.Body)
		}
		rec := env.Do(t, "POST", "/admin/v1/posts", c.tok, map[string]any{"kind": "news", "title": "Мэдээ", "body": "b"})
		if rec.Code != status(c.write, 201) {
			t.Errorf("%s writes a post: %d %s", c.who, rec.Code, rec.Body)
		}
		if rec.Code == 201 {
			var post struct{ ID string }
			if err := json.Unmarshal(rec.Body.Bytes(), &post); err != nil {
				t.Fatal(err)
			}
			id = post.ID
		}
		for _, r := range []struct {
			method, path string
			body         any
			want         int
		}{
			{"PATCH", "/admin/v1/posts/" + id, map[string]any{"title": "Шинэ"}, 200},
			{"POST", "/admin/v1/posts/" + id + "/publish", nil, 200},
			{"DELETE", "/admin/v1/posts/" + id, nil, 204},
		} {
			if rec := env.Do(t, r.method, r.path, c.tok, r.body); rec.Code != status(c.write, r.want) {
				t.Errorf("%s: %s %s: %d %s", c.who, r.method, r.path, rec.Code, rec.Body)
			}
		}
	}
	// Only posts: the other editor routes stay the editors'.
	if rec := env.Do(t, "POST", "/admin/v1/schools", person(auth.RoleConsultant, "manager"), map[string]any{}); rec.Code != http.StatusForbidden {
		t.Errorf("a manager adds a school: %d", rec.Code)
	}
}

func TestAdminOnlyAreas(t *testing.T) {
	env := testutil.Open(t, testutil.WithDevTools())
	routes := adminRoutes(allRoutes(t, env))

	callers := map[string]string{}
	for _, role := range []auth.StaffRole{auth.RoleConsultant, auth.RoleEditor, auth.RoleViewer} {
		id, _ := env.SeedStaff(t, role)
		callers[string(role)] = env.Token(t, id)
	}
	checked := 0
	for _, r := range routes {
		for _, prefix := range adminOnlyPrefixes {
			if !strings.HasPrefix(r.pattern, prefix) {
				continue
			}
			checked++
			for who, tok := range callers {
				expectStatus(t, env, r, tok, http.StatusForbidden, who)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no admin-only route found; adminOnlyPrefixes is stale")
	}
}

// ktMayOpen are the /admin/v1 routes KT's own person reaches (crm/outsider.go); each still checks what they may read.
// Everything else is Eduline's: a route added later stays closed to them unless it is added here and there.
var ktMayOpen = regexp.MustCompile(`^/admin/v1/(me$|kt/|students(/\{id\})?$|settings$|change-requests$|search$|chat/alerts$|tasks|team-chat/` +
	`|files($|/recipients$|/upload$|/folders$|/nodes/)` +
	`|crm/(me|portal|users|list-options/\{iblockID\}|records|search|mywork|activity|activity/seen|bitrix/disconnect)$` +
	`|crm/(views|unsent|todos)` +
	`|crm/record/\{et\}/\{id\}($|/pull$|/contact$|/stage$|/note$|/file/)|crm/app/access$|crm/app/record/\{et\}/\{id\}$)`)

func TestKTReachesOnlyItsOwnPart(t *testing.T) {
	env := testutil.Open(t, testutil.WithDevTools())
	var callers []string
	for _, role := range []string{"staff", "manager"} {
		id, _ := env.SeedStaff(t, auth.RoleConsultant)
		env.SetDashboard(t, id, role, "kt")
		callers = append(callers, env.Token(t, id))
	}
	both, _ := env.SeedStaff(t, auth.RoleConsultant) // Eduline's own person who also works KT is not an outsider
	env.SetDashboard(t, both, "staff", "kt", "d2mn")
	if rec := env.Do(t, "GET", "/admin/v1/schools", env.Token(t, both), nil); rec.Code != http.StatusOK {
		t.Errorf("an Eduline person who works KT too: %d %s", rec.Code, rec.Body)
	}
	closed := 0
	for _, r := range adminRoutes(allRoutes(t, env)) {
		if ktMayOpen.MatchString(r.pattern) {
			continue
		}
		closed++
		for _, tok := range callers {
			expectStatus(t, env, r, tok, http.StatusForbidden, "KT's agent")
		}
	}
	if closed < 150 {
		t.Errorf("only %d routes are closed to KT", closed)
	}
	for _, p := range []string{"/me", "/kt/me", "/kt/queue", "/students", "/settings", "/tasks", "/team-chat/chats", "/files", "/crm/me", "/crm/todos", "/chat/alerts"} {
		if rec := env.Do(t, "GET", "/admin/v1"+p, callers[0], nil); rec.Code != http.StatusOK {
			t.Errorf("KT's agent opens %s: %d %s", p, rec.Code, rec.Body)
		}
	}
}

func TestDeletedAccountTokenStopsWorking(t *testing.T) {
	env := testutil.Open(t)

	student, _ := env.SeedStudent(t, "Gone", "Student")
	admin, _ := env.SeedStaff(t, auth.RoleAdmin)
	studentTok, adminTok := env.Token(t, student), env.Token(t, admin)

	// Tokens work before the accounts are deleted …
	if rec := env.Do(t, "GET", "/v1/notifications", studentTok, nil); rec.Code != http.StatusOK {
		t.Fatalf("before delete: GET /v1/notifications got %d, want 200", rec.Code)
	}
	if rec := env.Do(t, "GET", "/admin/v1/me", adminTok, nil); rec.Code != http.StatusOK {
		t.Fatalf("before delete: GET /admin/v1/me got %d, want 200", rec.Code)
	}

	env.Exec(t, `update app.accounts set deleted_at = now() where id = any($1)`, []string{student, admin})

	// … and not after, even though the tokens themselves haven't expired.
	for _, c := range []struct{ path, tok, who string }{
		{"/v1/notifications", studentTok, "deleted student"},
		{"/v1/me", studentTok, "deleted student"},
		{"/admin/v1/me", adminTok, "deleted admin"},
	} {
		if rec := env.Do(t, "GET", c.path, c.tok, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s as %s: got %d, want 401", c.path, c.who, rec.Code)
		}
	}
}

func TestStudentsCannotReachEachOther(t *testing.T) {
	env := testutil.Open(t)
	ctx := context.Background()

	alice, _ := env.SeedStudent(t, "Alice", "Owner")
	bob, _ := env.SeedStudent(t, "Bob", "Other")
	aliceTok, bobTok := env.Token(t, alice), env.Token(t, bob)

	t.Run("push device", func(t *testing.T) {
		device := "device-" + alice[:8]
		if rec := env.Do(t, "PUT", "/v1/devices", aliceTok, map[string]string{"token": device, "platform": "ios"}); rec.Code != http.StatusNoContent {
			t.Fatalf("alice registers device: got %d, want 204", rec.Code)
		}
		env.Do(t, "DELETE", "/v1/devices/"+device, bobTok, nil)
		var owner string
		if err := env.Pool.QueryRow(ctx, `select account_id::text from app.devices where token = $1`, device).Scan(&owner); err != nil {
			t.Fatalf("bob's DELETE removed alice's device: %v", err)
		}
		if owner != alice {
			t.Fatalf("device now belongs to %s, want alice", owner)
		}
	})

	t.Run("notifications", func(t *testing.T) {
		var nid int64
		if err := env.Pool.QueryRow(ctx, `insert into app.notifications (account_id, source, title) values ($1, 'app', 'for alice only') returning id`, alice).Scan(&nid); err != nil {
			t.Fatalf("seed notification: %v", err)
		}
		rec := env.Do(t, "GET", "/v1/notifications", bobTok, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("bob's inbox: got %d, want 200", rec.Code)
		}
		if strings.Contains(rec.Body.String(), "for alice only") {
			t.Error("bob's inbox shows alice's notification")
		}
		env.Do(t, "POST", "/v1/notifications/"+strconv.FormatInt(nid, 10)+"/read", bobTok, nil)
		var read bool
		if err := env.Pool.QueryRow(ctx, `select read_at is not null from app.notifications where id = $1`, nid).Scan(&read); err != nil {
			t.Fatalf("read notification: %v", err)
		}
		if read {
			t.Error("bob marked alice's notification as read")
		}
	})

	t.Run("chat", func(t *testing.T) {
		if rec := env.Do(t, "POST", "/v1/chat/messages", aliceTok, map[string]string{"body": "alice's secret question"}); rec.Code >= 300 {
			t.Fatalf("alice sends a message: got %d (body: %.200s)", rec.Code, rec.Body.String())
		}
		for _, path := range []string{"/v1/chat", "/v1/chat/messages"} {
			rec := env.Do(t, "GET", path, bobTok, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s as bob: got %d, want 200", path, rec.Code)
			}
			if strings.Contains(rec.Body.String(), "alice's secret question") {
				t.Errorf("GET %s as bob shows alice's message", path)
			}
		}
	})

	t.Run("guardian of another student", func(t *testing.T) {
		bobsMum, _ := env.SeedGuardian(t)
		env.LinkGuardian(t, bobsMum, bob)
		for _, path := range []string{
			"/v1/guardian/children/" + alice + "/status",
			"/v1/guardian/children/" + alice + "/applications",
			"/v1/guardian/children/" + alice + "/key-dates",
			"/v1/guardian/children/" + alice + "/training",
			"/v1/guardian/children/" + alice + "/training/attendance",
		} {
			rec := env.Do(t, "GET", path, env.Token(t, bobsMum), nil)
			if rec.Code != http.StatusNotFound {
				t.Errorf("bob's guardian reads %s: got %d, want 404", path, rec.Code)
			}
		}
	})
}
