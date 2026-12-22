package authn_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/mail"
	"github.com/drive-minds-ventures/eduline/backend/internal/server"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// Staff on the staff list sign in with a code sent to their e-mail; nobody else gets one, and the page doesn't say who
// is staff.
func TestStaffSignInWithEmailCode(t *testing.T) {
	env := testutil.Open(t, func(c *config.Config) { c.StaffEmailCodes = true })
	staff, email := env.SeedStaff(t, auth.RoleConsultant)
	student, studentEmail := env.SeedStudent(t, "test", "Codes")
	env.Exec(t, `delete from app.auth_codes where purpose = 'staff_signin' and account_id in ($1, $2)`, staff, student)

	post := func(path string, body map[string]string, csrf bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", path, strings.NewReader(toJSON(t, body)))
		req.Header.Set("Content-Type", "application/json")
		if csrf {
			req.Header.Set("X-Requested-With", "eduline-admin")
		}
		w := httptest.NewRecorder()
		env.Router.ServeHTTP(w, req)
		return w
	}
	if w := post("/v1/auth/staff/code", map[string]string{"email": email}, false); w.Code != http.StatusForbidden {
		t.Fatalf("without the header: %d", w.Code)
	}
	for _, e := range []string{"  " + strings.ToUpper(email) + " ", studentEmail, "nobody@example.com"} {
		if w := post("/v1/auth/staff/code", map[string]string{"email": e}, true); w.Code != http.StatusAccepted {
			t.Fatalf("code for %s: %d %s", e, w.Code, w.Body)
		}
	}
	var n int
	n = count(t, env, `select count(*) from app.auth_codes where purpose = 'staff_signin' and account_id in ($1, $2)`, staff, student)
	if n != 1 {
		t.Fatalf("%d codes; want one, for the staff member only", n)
	}
	// Asking again at once sends no second code.
	post("/v1/auth/staff/code", map[string]string{"email": email}, true)
	n = count(t, env, `select count(*) from app.auth_codes where purpose = 'staff_signin' and account_id = $1`, staff)
	if n != 1 {
		t.Fatalf("%d codes after asking twice", n)
	}

	// The mail goes to the log; put a code we know in its place.
	env.Exec(t, `update app.auth_codes set code_hash = $2 where account_id = $1 and purpose = 'staff_signin'`, staff, hash("123456"))
	if w := post("/v1/auth/staff/code/verify", map[string]string{"email": studentEmail, "code": "123456"}, true); w.Code != http.StatusBadRequest {
		t.Fatalf("a student with a staff member's code: %d", w.Code)
	}
	if w := post("/v1/auth/staff/code/verify", map[string]string{"email": email, "code": "000000"}, true); w.Code != http.StatusBadRequest {
		t.Fatalf("wrong code: %d", w.Code)
	}
	w := post("/v1/auth/staff/code/verify", map[string]string{"email": email, "code": "123456"}, true)
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Values("Set-Cookie")[0], "eduline_staff=") {
		t.Fatalf("right code: %d %s %v", w.Code, w.Body, w.Header().Values("Set-Cookie"))
	}
	if w := post("/v1/auth/staff/code/verify", map[string]string{"email": email, "code": "123456"}, true); w.Code != http.StatusBadRequest {
		t.Fatalf("the code used twice: %d", w.Code)
	}
	n = count(t, env, `select count(*) from app.audit_log where actor_id = $1 and action = 'staff.signin' and data->>'via' = 'email_code'`, staff)
	if n != 1 {
		t.Fatalf("%d sign-in log rows", n)
	}

	// A deactivated staff member gets no code and can't use one.
	env.Exec(t, `update app.staff_members set active = false where account_id = $1`, staff)
	env.Exec(t, `insert into app.auth_codes (account_id, purpose, code_hash, expires_at) values ($1, 'staff_signin', $2, now() + interval '5 minutes')`, staff, hash("654321"))
	if w := post("/v1/auth/staff/code/verify", map[string]string{"email": email, "code": "654321"}, true); w.Code != http.StatusBadRequest {
		t.Fatalf("deactivated: %d", w.Code)
	}
}

func count(t *testing.T, env *testutil.Env, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := env.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func toJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Without STAFF_EMAIL_CODES the routes don't exist and the page shows no code button.
func TestStaffEmailCodesOff(t *testing.T) {
	env := testutil.Open(t)
	if w := env.Do(t, "POST", "/v1/auth/staff/code", "", map[string]string{"email": "x@example.com"}); w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("route exists: %d", w.Code)
	}
	if b := env.Do(t, "GET", "/v1/auth/staff/methods", "", nil).Body.String(); !strings.Contains(b, `"emailCode":false`) {
		t.Fatalf("methods: %s", b)
	}
}

type brokenMail struct{ tried chan struct{} }

func (b brokenMail) Send(context.Context, mail.Message) error {
	b.tried <- struct{}{}
	return errors.New("mail service down")
}

// When the mail service fails, staff get the same answer as anyone else, and can ask for a code again at once.
func TestStaffCodeMailFailureTellsNothing(t *testing.T) {
	env := testutil.Open(t, func(c *config.Config) { c.StaffEmailCodes = true })
	broken := brokenMail{make(chan struct{}, 1)}
	env.Deps.Mail = broken
	env.App = server.New(env.Deps, env.Verifier)
	staff, email := env.SeedStaff(t, auth.RoleConsultant)
	ask := func(e string) (int, string) {
		req := httptest.NewRequest("POST", "/v1/auth/staff/code", strings.NewReader(toJSON(t, map[string]string{"email": e})))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Requested-With", "eduline-admin")
		w := httptest.NewRecorder()
		env.App.Router.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	code, body := ask(email)
	otherCode, otherBody := ask("nobody@example.com")
	if code != http.StatusAccepted || code != otherCode || body != otherBody {
		t.Fatalf("staff: %d %s; anyone else: %d %s", code, body, otherCode, otherBody)
	}
	<-broken.tried
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if count(t, env, `select count(*) from app.auth_codes where account_id = $1 and purpose = 'staff_signin'`, staff) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the code nobody got still blocks a new one")
		}
	}
}
