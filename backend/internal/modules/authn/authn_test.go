package authn_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type tokens struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	AccountID    string `json:"accountId"`
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return v
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, code int) {
	t.Helper()
	if rec.Code != code {
		t.Fatalf("status %d, want %d: %s", rec.Code, code, rec.Body.String())
	}
}

func signup(t *testing.T, env *testutil.Env) (email, password string, toks tokens) {
	t.Helper()
	email = fmt.Sprintf("authn-%s@example.com", uuid.NewString()[:8])
	password = "correct horse 1"
	rec := env.Do(t, "POST", "/v1/auth/signup", "", map[string]string{"email": email, "password": password})
	wantStatus(t, rec, http.StatusCreated)
	return email, password, decode[tokens](t, rec)
}

func refresh(t *testing.T, env *testutil.Env, rt string) *httptest.ResponseRecorder {
	t.Helper()
	return env.Do(t, "POST", "/v1/auth/refresh", "", map[string]string{"refreshToken": rt})
}

func TestSignupLoginAndMe(t *testing.T) {
	env := testutil.Open(t)
	email, password, toks := signup(t, env)

	wantStatus(t, env.Do(t, "GET", "/v1/me", toks.AccessToken, nil), http.StatusOK)

	// The same e-mail, in another case, is taken.
	rec := env.Do(t, "POST", "/v1/auth/signup", "", map[string]string{"email": " " + bytesUpper(email) + " ", "password": password})
	wantStatus(t, rec, http.StatusConflict)

	wantStatus(t, env.Do(t, "POST", "/v1/auth/login", "", map[string]string{"email": email, "password": password}), http.StatusOK)
	wantStatus(t, env.Do(t, "POST", "/v1/auth/login", "", map[string]string{"email": email, "password": "wrong password 1"}), http.StatusUnauthorized)
	wantStatus(t, env.Do(t, "POST", "/v1/auth/login", "", map[string]string{"email": "nobody-" + email, "password": password}), http.StatusUnauthorized)
}

// Follow registerStudent: the signup token must save a profile and then read it back.
func TestStudentRegistration(t *testing.T) {
	env := testutil.Open(t)
	email, _, toks := signup(t, env)
	body := map[string]string{
		"firstName": "Test", "lastName": "Student", "phone": "+97699112233",
		"group": "academy", "applyFrom": "mn", "degree": "ba",
	}
	wantStatus(t, env.Do(t, http.MethodPut, "/v1/me/profile", toks.AccessToken, body), http.StatusOK)
	rec := env.Do(t, http.MethodGet, "/v1/me", toks.AccessToken, nil)
	wantStatus(t, rec, http.StatusOK)
	profile := decode[struct {
		ID, Kind, Email, FirstName, LastName, Phone, Group, ApplyFrom, Degree string
		HasProfile                                                            bool
	}](t, rec)
	if !profile.HasProfile || profile.ID != toks.AccountID || profile.Email != email || profile.Kind != "student" ||
		profile.FirstName != body["firstName"] || profile.LastName != body["lastName"] || profile.Phone != body["phone"] ||
		profile.Group != body["group"] || profile.ApplyFrom != body["applyFrom"] || profile.Degree != body["degree"] {
		t.Fatalf("registration returned an incomplete or incorrect profile: %+v", profile)
	}
}

func TestSignupRejectsBadInput(t *testing.T) {
	env := testutil.Open(t)
	for _, body := range []map[string]string{
		{"email": "not-an-email", "password": "correct horse 1"},
		{"email": "short@example.com", "password": "short"},
	} {
		rec := env.Do(t, "POST", "/v1/auth/signup", "", body)
		if rec.Code < 400 || rec.Code >= 500 {
			t.Fatalf("signup %v: status %d, want 4xx", body, rec.Code)
		}
	}
	// Unknown fields and broken JSON are the client's fault, never a 500.
	req := httptest.NewRequest("POST", "/v1/auth/signup", bytes.NewBufferString("{not json"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	env.Router.ServeHTTP(rec, req)
	wantStatus(t, rec, http.StatusBadRequest)
}

func TestRefreshRotates(t *testing.T) {
	env := testutil.Open(t)
	_, _, first := signup(t, env)

	rec := refresh(t, env, first.RefreshToken)
	wantStatus(t, rec, http.StatusOK)
	second := decode[tokens](t, rec)
	if second.RefreshToken == first.RefreshToken {
		t.Fatal("refresh returned the same refresh token")
	}
	wantStatus(t, refresh(t, env, second.RefreshToken), http.StatusOK)
	wantStatus(t, refresh(t, env, "not-a-token"), http.StatusUnauthorized)
}

// The client sends its old token again when the response with the new one was lost: within the grace period that
// is a retry, not a theft, and the sign-in goes on.
func TestRefreshRetryWithinGrace(t *testing.T) {
	env := testutil.Open(t)
	_, _, first := signup(t, env)

	wantStatus(t, refresh(t, env, first.RefreshToken), http.StatusOK) // response "lost"
	rec := refresh(t, env, first.RefreshToken)
	wantStatus(t, rec, http.StatusOK)
	retried := decode[tokens](t, rec)
	wantStatus(t, refresh(t, env, retried.RefreshToken), http.StatusOK)
}

// A spent token that comes back after the grace period was stolen: the whole sign-in ends, the newer tokens too.
func TestRefreshReuseAfterGraceEndsSignIn(t *testing.T) {
	env := testutil.Open(t)
	_, _, first := signup(t, env)

	rec := refresh(t, env, first.RefreshToken)
	wantStatus(t, rec, http.StatusOK)
	second := decode[tokens](t, rec)

	env.Exec(t, `update app.refresh_tokens set rotated_at = now() - interval '10 minutes' where token_hash = $1`, hash(first.RefreshToken))
	wantStatus(t, refresh(t, env, first.RefreshToken), http.StatusUnauthorized)
	wantStatus(t, refresh(t, env, second.RefreshToken), http.StatusUnauthorized)
}

// After logout (or a password reset) nothing in the sign-in comes back, grace period or not.
func TestLogoutEndsSignInEvenWithinGrace(t *testing.T) {
	env := testutil.Open(t)
	_, _, first := signup(t, env)

	rec := refresh(t, env, first.RefreshToken)
	wantStatus(t, rec, http.StatusOK)
	second := decode[tokens](t, rec)

	wantStatus(t, env.Do(t, "POST", "/v1/auth/logout", "", map[string]string{"refreshToken": second.RefreshToken}), http.StatusNoContent)
	wantStatus(t, refresh(t, env, second.RefreshToken), http.StatusUnauthorized)
	wantStatus(t, refresh(t, env, first.RefreshToken), http.StatusUnauthorized)
}

func TestPasswordReset(t *testing.T) {
	env := testutil.Open(t)
	email, password, toks := signup(t, env)

	wantStatus(t, env.Do(t, "POST", "/v1/auth/password/forgot", "", map[string]string{"email": email}), http.StatusAccepted)
	// The mail goes to the log; put a code we know in its place.
	env.Exec(t, `update app.auth_codes set code_hash = $2 where account_id = $1 and purpose = 'password_reset'`, toks.AccountID, hash("123456"))

	env.Exec(t, `insert into app.auth_codes (account_id,purpose,code_hash,expires_at) values ($1,'password_reset',$2,now()+interval '15 minutes')`, toks.AccountID, hash("654321"))
	reset := func(code, pw string) *httptest.ResponseRecorder {
		return env.Do(t, "POST", "/v1/auth/password/reset", "", map[string]string{"email": email, "code": code, "password": pw})
	}
	wantStatus(t, reset("000000", "a new password 1"), http.StatusBadRequest)
	wantStatus(t, reset("123456", "a new password 1"), http.StatusBadRequest)
	rec := reset("654321", "a new password 1")
	wantStatus(t, rec, http.StatusOK)

	// The code is spent, every old sign-in has ended, and only the new password works.
	wantStatus(t, reset("654321", "another password 1"), http.StatusBadRequest)
	wantStatus(t, reset("123456", "another password 1"), http.StatusBadRequest)
	wantStatus(t, refresh(t, env, toks.RefreshToken), http.StatusUnauthorized)
	wantStatus(t, env.Do(t, "POST", "/v1/auth/login", "", map[string]string{"email": email, "password": password}), http.StatusUnauthorized)
	wantStatus(t, env.Do(t, "POST", "/v1/auth/login", "", map[string]string{"email": email, "password": "a new password 1"}), http.StatusOK)
}

// Six digits are guessable without a cap: after maxCodeTry wrong codes even the right one is refused.
func TestPasswordResetLocksAfterWrongCodes(t *testing.T) {
	env := testutil.Open(t)
	email, _, toks := signup(t, env)
	wantStatus(t, env.Do(t, "POST", "/v1/auth/password/forgot", "", map[string]string{"email": email}), http.StatusAccepted)
	env.Exec(t, `update app.auth_codes set code_hash = $2 where account_id = $1 and purpose = 'password_reset'`, toks.AccountID, hash("123456"))

	for i := 0; i < 5; i++ {
		wantStatus(t, env.Do(t, "POST", "/v1/auth/password/reset", "", map[string]string{"email": email, "code": fmt.Sprintf("00000%d", i), "password": "a new password 1"}), http.StatusBadRequest)
	}
	wantStatus(t, env.Do(t, "POST", "/v1/auth/password/reset", "", map[string]string{"email": email, "code": "123456", "password": "a new password 1"}), http.StatusBadRequest)
}

// The per-IP limit on /v1/auth can't be dodged by naming another address in a header.
func TestAuthRateLimitIgnoresSpoofedHeaders(t *testing.T) {
	env := testutil.Open(t)
	limited := false
	for i := 0; i < 40 && !limited; i++ {
		body, _ := json.Marshal(map[string]string{"email": "nobody@example.com", "password": "wrong password 1"})
		req := httptest.NewRequest("POST", "/v1/auth/login", bytes.NewReader(body))
		req.RemoteAddr = "203.0.113.9:4000"
		req.Header.Set("Content-Type", "application/json")
		spoof := fmt.Sprintf("198.51.100.%d", i+1)
		req.Header.Set("X-Real-IP", spoof)
		req.Header.Set("True-Client-IP", spoof)
		req.Header.Set("X-Forwarded-For", spoof)
		rec := httptest.NewRecorder()
		env.Router.ServeHTTP(rec, req)
		limited = rec.Code == http.StatusTooManyRequests
	}
	if !limited {
		t.Fatal("40 logins from one address with spoofed headers were never rate limited")
	}
}

func hash(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

func bytesUpper(s string) string { return string(bytes.ToUpper([]byte(s))) }

// Signing out with the phone's push token stops this account's pushes there, but never those of someone who has
// signed in on the phone since.
func TestLogoutReleasesThePhone(t *testing.T) {
	env := testutil.Open(t)
	_, _, a := signup(t, env)
	_, _, b := signup(t, env)
	mine, taken := "phone-"+uuid.NewString(), "phone-"+uuid.NewString()
	env.Exec(t, `insert into app.devices (token, account_id, platform) values ($1, $2, 'ios'), ($3, $4, 'ios')`, mine, a.AccountID, taken, b.AccountID)
	for _, tok := range []string{mine, taken} {
		wantStatus(t, env.Do(t, "POST", "/v1/auth/logout", "", map[string]string{"refreshToken": a.RefreshToken, "pushToken": tok}), http.StatusNoContent)
	}
	var left string
	if err := env.Pool.QueryRow(t.Context(), `select string_agg(token, ',') from app.devices where token in ($1, $2)`, mine, taken).Scan(&left); err != nil || left != taken {
		t.Fatalf("phones left %q (%v), want only the other person's %q", left, err, taken)
	}
}

// Everyone on a school's Wi-Fi has one address: a class signing in together fits, and an open app's token refresh never
// waits for them. One e-mail's password still can't be tried many times.
func TestAuthRateLimitFitsAClass(t *testing.T) {
	env := testutil.Open(t)
	post := func(path string, body map[string]string) int {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", path, bytes.NewReader(b))
		req.RemoteAddr = "203.0.113.77:4000"
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		env.Router.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := range 40 {
		if code := post("/v1/auth/login", map[string]string{"email": fmt.Sprintf("class%d@example.com", i), "password": "wrong password 1"}); code != http.StatusUnauthorized {
			t.Fatalf("student %d: %d, want 401", i, code)
		}
	}
	for i := range 150 {
		if code := post("/v1/auth/refresh", map[string]string{"refreshToken": "nope"}); code != http.StatusUnauthorized {
			t.Fatalf("refresh %d: %d, want 401", i, code)
		}
	}
	for i := range 11 {
		code := post("/v1/auth/login", map[string]string{"email": "victim@example.com", "password": "wrong password 1"})
		if want := map[bool]int{true: http.StatusUnauthorized, false: http.StatusTooManyRequests}[i < 10]; code != want {
			t.Fatalf("try %d of one password: %d, want %d", i+1, code, want)
		}
	}
}
