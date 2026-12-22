package authn_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/guardians"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/mail"
	"github.com/drive-minds-ventures/eduline/backend/internal/server"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func TestSignupEmailVerification(t *testing.T) {
	e := testutil.Open(t)
	email := uuid.NewString() + "@test.local"
	password := "correct horse 1"
	received := make(chan string, 1)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var message struct {
			From string
			To   []string
			Text string
		}
		if r.URL.Path != "/emails" || r.Header.Get("Authorization") != "Bearer dummy" || json.NewDecoder(r.Body).Decode(&message) != nil || message.From != "Eduline <noreply@contact.eduline.mn>" || len(message.To) != 1 || message.To[0] != email {
			w.WriteHeader(400)
			return
		}
		received <- regexp.MustCompile(`[0-9]{6}`).FindString(message.Text)
		w.WriteHeader(200)
	}))
	defer fake.Close()
	sender, err := mail.New(mail.Options{Driver: "resend", ResendURL: fake.URL, ResendAPIKey: "dummy", From: "test@eduline.mn"})
	if err != nil {
		t.Fatal(err)
	}
	e.Deps.Config.MailAuthFrom = "Eduline <noreply@contact.eduline.mn>"
	e.Deps.Config.MailDriver = "resend"
	e.Deps.Mail = sender
	e.Router = server.New(e.Deps, e.Verifier).Router
	const send = "/v1/auth/signup/code"
	const verify = "/v1/auth/signup/verify"
	ask := map[string]string{"email": " " + strings.ToUpper(email) + " "}
	wantStatus(t, e.Do(t, "POST", send, "", ask), 202)
	code := <-received
	if code == "" {
		t.Fatal("missing code")
	}
	wantStatus(t, e.Do(t, "POST", send, "", ask), 429)
	creds := map[string]string{"email": email, "password": password}
	wantStatus(t, e.Do(t, "POST", verify, "", creds), 400)
	wantStatus(t, e.Do(t, "POST", "/v1/auth/login", "", creds), 401)
	creds["code"] = code
	creds["email"] = "other-" + email
	wantStatus(t, e.Do(t, "POST", verify, "", creds), 400)
	creds["email"] = email
	result := e.Do(t, "POST", verify, "", creds)
	wantStatus(t, result, 201)
	wantStatus(t, e.Do(t, "GET", "/v1/me", decode[tokens](t, result).AccessToken, nil), 200)
	wantStatus(t, e.Do(t, "POST", verify, "", creds), 400)
	// A successful signup must immediately take precedence over the resend cooldown.
	wantStatus(t, e.Do(t, "POST", send, "", ask), 409)
	select {
	case <-received:
		t.Fatal("sent a second signup code to an existing account")
	default:
	}
	const forgot = "/v1/auth/password/forgot"
	detailed := map[string]any{"email": "unknown-" + email, "reportStatus": true}
	missing := e.Do(t, "POST", forgot, "", detailed)
	wantStatus(t, missing, 404)
	if !strings.Contains(missing.Body.String(), "email_not_registered") || len(received) != 0 {
		t.Fatal("unknown email must not receive a code")
	}
	detailed["email"] = ask["email"]
	wantStatus(t, e.Do(t, "POST", forgot, "", detailed), 202)
	wantStatus(t, e.Do(t, "POST", forgot, "", detailed), 429)
	resetCode := <-received
	if len(resetCode) != 6 {
		t.Fatal("missing reset code")
	}
	wantStatus(t, e.Do(t, "POST", "/v1/auth/password/forgot", "", ask), 202)
	if len(received) != 0 {
		t.Fatal("duplicate reset email during cooldown")
	}
	wantStatus(t, e.Do(t, "POST", "/v1/auth/password/forgot", "", map[string]string{"email": "unknown-" + email}), 202)
	if len(received) != 0 {
		t.Fatal("sent reset to unknown email")
	}
	creds["code"] = resetCode
	creds["password"] = "new password 2"
	wantStatus(t, e.Do(t, "POST", "/v1/auth/password/reset", "", creds), 200)
	wantStatus(t, e.Do(t, "POST", "/v1/auth/password/reset", "", creds), 400)
	delete(creds, "code")
	wantStatus(t, e.Do(t, "POST", "/v1/auth/login", "", creds), 200)
}

func TestSignupExistingAccountAndMailFailure(t *testing.T) {
	e := testutil.Open(t)
	email, password, _ := signup(t, e)
	const send = "/v1/auth/signup/code"
	for _, address := range []string{email, "  " + strings.ToUpper(email) + "  "} {
		res := e.Do(t, "POST", send, "", map[string]string{"email": address})
		wantStatus(t, res, http.StatusConflict)
		if !strings.Contains(res.Body.String(), "email_exists") {
			t.Fatal("expected email_exists")
		}
	}
	wantStatus(t, e.Do(t, "POST", "/v1/auth/login", "", map[string]string{"email": email, "password": password}), 200)
	e.Deps.Config.Env = "prod"
	e.Router = server.New(e.Deps, e.Verifier).Router
	wantStatus(t, e.Do(t, "POST", send, "", map[string]string{"email": "test@test.local"}), 503)
}

// A legacy client can finish signup while a new client is waiting for email.
// Neither the submitted code nor another registration may replace that account.
func TestSignupCodeAfterLegacySignup(t *testing.T) {
	e := testutil.Open(t)
	email := uuid.NewString() + "@test.local"
	delivered := make(chan string, 1)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var msg struct{ Text string }
		if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
			w.WriteHeader(400)
			return
		}
		delivered <- regexp.MustCompile(`[0-9]{6}`).FindString(msg.Text)
		w.WriteHeader(200)
	}))
	defer fake.Close()
	sender, err := mail.New(mail.Options{Driver: "resend", ResendURL: fake.URL, ResendAPIKey: "dummy", From: "test@eduline.mn"})
	if err != nil {
		t.Fatal(err)
	}
	e.Deps.Mail = sender
	e.Router = server.New(e.Deps, e.Verifier).Router
	wantStatus(t, e.Do(t, "POST", "/v1/auth/signup/code", "", map[string]string{"email": email}), 202)
	creds := map[string]string{"email": email, "password": "original 123"}
	original := e.Do(t, "POST", "/v1/auth/signup", "", creds)
	wantStatus(t, original, 201)
	other := map[string]string{"email": " " + strings.ToUpper(email) + " ", "password": "different 123", "code": <-delivered}
	wantStatus(t, e.Do(t, "POST", "/v1/auth/signup/verify", "", other), 409)
	delete(other, "code")
	wantStatus(t, e.Do(t, "POST", "/v1/auth/login", "", other), 401)
	login := e.Do(t, "POST", "/v1/auth/login", "", creds)
	wantStatus(t, login, 200)
	if decode[tokens](t, login).AccountID != decode[tokens](t, original).AccountID {
		t.Fatal("account changed")
	}
}

type signupMailbox map[string]string

func (box signupMailbox) Send(_ context.Context, m mail.Message) error {
	box[m.To] = regexp.MustCompile(`[0-9]{6}`).FindString(m.Text)
	return nil
}

func TestGuardianSignupInvite(t *testing.T) {
	e := testutil.Open(t)
	box := signupMailbox{}
	e.Deps.Mail = box
	e.Router = server.New(e.Deps, e.Verifier).Router
	const send = "/v1/auth/signup/code"
	const verify = "/v1/auth/signup/verify"
	email := func() string { return uuid.NewString() + "@test.local" }
	invite := func() guardians.Invite {
		id, _ := e.SeedStudent(t, "Test", "Child")
		rec := e.Do(t, "POST", "/v1/me/guardians", e.Token(t, id), map[string]string{"relation": "mother", "fullName": "Test Parent", "phone": "99001101"})
		wantStatus(t, rec, 201)
		return decode[guardians.Invite](t, rec)
	}
	request := func(address, code string, want int) {
		res := e.Do(t, "POST", send, "", map[string]string{"email": address, "guardianInvite": code})
		wantStatus(t, res, want)
		if want == 400 && (!strings.Contains(res.Body.String(), "invalid_invite") || box[address] != "") {
			t.Fatal("bad invite should be rejected before delivery")
		}
	}
	payload := func(address, code string) map[string]string {
		return map[string]string{"email": address, "guardianInvite": code, "password": "correct horse 1", "code": box[address]}
	}
	absent := func(address string) {
		var exists bool
		if err := e.Pool.QueryRow(t.Context(), "select exists(select 1 from app.accounts where email=$1)", address).Scan(&exists); err != nil || exists {
			t.Fatalf("unexpected account or query failure: %v", err)
		}
	}
	check := func(code string, want int) {
		t.Helper()
		res := e.Do(t, "POST", "/v1/auth/signup/invite", "", map[string]string{"guardianInvite": code})
		wantStatus(t, res, want)
		if want == 200 && strings.TrimSpace(res.Body.String()) != `{"status":"valid"}` {
			t.Fatal("unexpected preflight data")
		}
	}
	check("ABCD-EFGH", 400)
	request(email(), "", 400)
	request(email(), "ABCD-EFGH", 400)
	for _, change := range []string{"invite_expires_at=now()-interval '1 minute'", "status='revoked',invite_code_hash=null,invite_expires_at=null"} {
		link := invite()
		address := email()
		request(address, link.InviteCode, 202)
		if _, err := e.Pool.Exec(t.Context(), "update app.guardian_links set "+change+" where id=$1", link.ID); err != nil {
			t.Fatal(err)
		}
		check(link.InviteCode, 400)
		request(email(), link.InviteCode, 400)
		wantStatus(t, e.Do(t, "POST", verify, "", payload(address, link.InviteCode)), 400)
		absent(address)
	}
	// Isolate the two-parent scenario from the previous requests’ per-IP budget.
	e.Router = server.New(e.Deps, e.Verifier).Router
	link := invite()
	check(link.InviteCode, 200)
	check(strings.ToLower(link.InviteCode), 200)
	first, second := email(), email()
	request(first, link.InviteCode, 202)
	request(second, link.InviteCode, 202)
	bad := payload(first, invite().InviteCode)
	wantStatus(t, e.Do(t, "POST", verify, "", bad), 400)
	delete(bad, "guardianInvite")
	wantStatus(t, e.Do(t, "POST", verify, "", bad), 400)
	absent(first)
	type result struct {
		address string
		rec     *httptest.ResponseRecorder
	}
	results := make(chan result, 2)
	for _, address := range []string{first, second} {
		go func() {
			results <- result{address, e.Do(t, "POST", verify, "", payload(address, strings.ToLower(link.InviteCode)))}
		}()
	}
	a, b := <-results, <-results
	if b.rec.Code == 201 {
		a, b = b, a
	}
	wantStatus(t, a.rec, 201)
	wantStatus(t, b.rec, 400)
	absent(b.address)
	request(email(), link.InviteCode, 400)
	check(link.InviteCode, 400)
	token := decode[tokens](t, a.rec).AccessToken
	children := e.Do(t, "GET", "/v1/guardian/children", token, nil)
	wantStatus(t, children, 200)
	if len(decode[struct{ Items []guardians.Child }](t, children).Items) != 1 {
		t.Fatal("expected one active child")
	}
}

func TestEmailFirstSignup(t *testing.T) {
	e := testutil.Open(t)
	email := uuid.NewString() + "@test.local"
	received := make(chan string, 1)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var msg struct{ Text string }
		if json.NewDecoder(r.Body).Decode(&msg) != nil {
			w.WriteHeader(400)
			return
		}
		received <- regexp.MustCompile("[0-9]{6}").FindString(msg.Text)
		w.WriteHeader(200)
	}))
	defer fake.Close()
	sender, err := mail.New(mail.Options{Driver: "resend", ResendURL: fake.URL, ResendAPIKey: "dummy", From: "test@eduline.mn"})
	if err != nil {
		t.Fatal(err)
	}
	e.Deps.Mail = sender
	e.Router = server.New(e.Deps, e.Verifier).Router
	wantStatus(t, e.Do(t, "POST", "/v1/auth/signup/code", "", map[string]string{"email": email}), 202)
	const confirm = "/v1/auth/signup/confirm"
	const complete = "/v1/auth/signup/complete"
	in := map[string]string{"email": email, "code": "bad"}
	wantStatus(t, e.Do(t, "POST", confirm, "", in), 400)
	code := <-received
	in["code"] = "000000"
	if code == in["code"] {
		in["code"] = "111111"
	}
	wantStatus(t, e.Do(t, "POST", confirm, "", in), 400)
	in["code"] = code
	res := e.Do(t, "POST", confirm, "", in)
	wantStatus(t, res, 200)
	proof := decode[struct{ SignupToken string }](t, res).SignupToken
	wantStatus(t, e.Do(t, "POST", confirm, "", in), 400)
	creds := map[string]string{"email": email, "password": "example1234"}
	wantStatus(t, e.Do(t, "POST", "/v1/auth/login", "", creds), 401)
	creds["signupToken"] = proof
	creds["email"] = "wrong-" + email
	wantStatus(t, e.Do(t, "POST", complete, "", creds), 400)
	creds["email"] = strings.ToUpper(email)
	created := e.Do(t, "POST", complete, "", creds)
	wantStatus(t, created, http.StatusCreated)
	wantStatus(t, e.Do(t, "POST", complete, "", creds), http.StatusBadRequest)

	account := decode[tokens](t, created)
	body := map[string]string{
		"firstName": "Test", "lastName": "Student", "birthDate": "2005-03-12",
		"group": "higher", "applyFrom": "kr", "degree": "ma",
	}
	wantStatus(t, e.Do(t, http.MethodPut, "/v1/me/profile", account.AccessToken, body), http.StatusOK)
	login := e.Do(t, "POST", "/v1/auth/login", "", map[string]string{"email": email, "password": creds["password"]})
	wantStatus(t, login, http.StatusOK)
	me := e.Do(t, "GET", "/v1/me", decode[tokens](t, login).AccessToken, nil)
	wantStatus(t, me, http.StatusOK)
	profile := decode[struct {
		ID, Email, Group, ApplyFrom, Degree string
		HasProfile                          bool
	}](t, me)
	if !profile.HasProfile || profile.ID != account.AccountID || profile.Email != email ||
		profile.Group != "higher" || profile.ApplyFrom != "kr" || profile.Degree != "ma" {
		t.Fatal("login did not restore the verified student's profile")
	}
}
