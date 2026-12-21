package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// The requests below are the ones app build 1.2.5 (the launch build) sends, body for body, and the checks are the
// fields that build reads from each answer. Phones keep this build for months after the server has moved on
// ("Old app versions" in AGENTS.md), so:
//
//   - Don't edit a request or drop a check to make this test pass. If it fails, the server change breaks a build
//     that is already on phones: add a new field or route instead.
//   - When a new build goes to the stores, add its requests beside these; remove a build's requests only when it
//     is no longer supported.

const launchBuild = "1.2.5"

// missing reports the first of the fields missing from a JSON object ("" when all are there). A dot walks into an object.
func missing(body []byte, fields ...string) string {
	var doc any
	if err := json.Unmarshal(body, &doc); err != nil {
		return "not JSON: " + err.Error()
	}
	for _, f := range fields {
		cur := doc
		for _, part := range strings.Split(f, ".") {
			obj, ok := cur.(map[string]any)
			if !ok {
				return f
			}
			if cur, ok = obj[part]; !ok {
				return f
			}
		}
	}
	return ""
}

// expect fails the test unless the answer has the status and the fields the build reads.
func expect(t *testing.T, what string, res *httptest.ResponseRecorder, status int, fields ...string) {
	t.Helper()
	if res.Code != status {
		t.Fatalf("%s: status %d, want %d: %s", what, res.Code, status, res.Body)
	}
	if len(fields) == 0 {
		return
	}
	if f := missing(res.Body.Bytes(), fields...); f != "" {
		t.Fatalf("%s: build %s reads %q, which is gone: %s", what, launchBuild, f, res.Body)
	}
}

func field[T any](t *testing.T, res *httptest.ResponseRecorder, name string) T {
	t.Helper()
	var doc map[string]json.RawMessage
	var v T
	if err := json.Unmarshal(res.Body.Bytes(), &doc); err != nil {
		t.Fatalf("%s: %v in %s", name, err, res.Body)
	}
	if err := json.Unmarshal(doc[name], &v); err != nil {
		t.Fatalf("%s: %v in %s", name, err, res.Body)
	}
	return v
}

// A student on the launch build signs in, sees their journey and sends a document.
func TestLaunchBuildStillWorks(t *testing.T) {
	env := testutil.Open(t, testutil.WithBitrixDemo())
	files := storage.NewMemory()
	env.Deps.Storage = files
	ctx := context.Background()

	app := func(method, path, token string, body any) *httptest.ResponseRecorder {
		return call(t, env, method, path, token, launchBuild, "ios", body)
	}

	// Sign up, as the build does. The profile and its Bitrix24 deal are set up here: PUT /v1/me/profile would
	// queue work in Bitrix24, which isn't what this test is about.
	email := fmt.Sprintf("launch-%s@example.com", uuid.NewString()[:8])
	creds := map[string]string{"email": email, "password": "correct horse 1"}
	res := app("POST", "/v1/auth/signup", "", creds)
	expect(t, "sign up", res, http.StatusCreated, "accessToken", "accessExpiresAt", "refreshToken", "refreshExpiresAt", "accountId")
	account := field[string](t, res, "accountId")

	var page struct {
		Items []struct {
			ID        int64  `json:"id"`
			ContactID *int64 `json:"contactId"`
			StageID   string `json:"stageId"`
		} `json:"items"`
	}
	// An open deal of the demo portal's D2 Mongolia pipeline (7).
	if err := env.Deps.Bitrix.Call(ctx, "crm.item.list", map[string]any{"entityTypeId": 2,
		"filter": map[string]any{"categoryId": 7}, "order": map[string]any{"id": "asc"}}, &page); err != nil {
		t.Fatal(err)
	}
	var deal, contact int64
	for _, it := range page.Items {
		if it.ContactID != nil && !strings.HasSuffix(it.StageID, ":WON") && !strings.HasSuffix(it.StageID, ":LOSE") {
			deal, contact = it.ID, *it.ContactID
			break
		}
	}
	if deal == 0 {
		t.Fatal("the demo portal has no open deal in pipeline 7")
	}
	// The test database outlives a run: free the contact an earlier run linked.
	env.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where bitrix_contact_id = $1 or bitrix_deal_id = $2`, contact, deal)
	env.Exec(t, `update app.accounts set kind = 'student' where id = $1`, account)
	env.Exec(t, `insert into app.students (account_id, first_name, last_name, group_id, apply_from, bitrix_contact_id, bitrix_deal_id, bitrix_status)
		values ($1, 'test', 'launch build', 'higher', 'mn', $2, $3, 'matched')`, account, contact, deal)

	// Sign in.
	res = app("POST", "/v1/auth/login", "", creds)
	expect(t, "sign in", res, http.StatusOK, "accessToken", "accessExpiresAt", "refreshToken", "refreshExpiresAt", "accountId")
	access, refresh := field[string](t, res, "accessToken"), field[string](t, res, "refreshToken")

	// A wrong password is told apart from a server fault by status and code.
	res = app("POST", "/v1/auth/login", "", map[string]string{"email": email, "password": "wrong password 1"})
	expect(t, "wrong password", res, http.StatusUnauthorized, "error.code")

	// Who am I: the build picks its screens from kind, group and hasProfile.
	res = app("GET", "/v1/me", access, nil)
	expect(t, "profile", res, http.StatusOK, "id", "kind", "email", "firstName", "lastName", "group", "applyFrom", "hasProfile", "isMinor", "bitrixStatus")
	if kind, group := field[string](t, res, "kind"), field[string](t, res, "group"); kind != "student" || group != "higher" {
		t.Fatalf("profile: kind %q group %q", kind, group)
	}

	// The journey: the stage names and their order come from the server.
	res = app("GET", "/v1/application-status", access, nil)
	expect(t, "journey", res, http.StatusOK, "linked", "deal.id", "deal.pipeline.name", "deal.stage.id", "deal.stage.name",
		"deal.stage.semantics", "deal.stage.index", "deal.stage.total", "deal.stages", "deal.updatedAt", "deal.contractOpen")
	if !field[bool](t, res, "linked") {
		t.Fatalf("journey: not linked: %s", res.Body)
	}

	// The document box, then one upload in the build's three steps.
	res = app("PUT", "/v1/me/form", access, map[string]any{"answers": map[string]any{}, "sections": []any{}, "done": []int{}})
	expect(t, "open the form", res, http.StatusOK)
	res = app("GET", "/v1/documents", access, nil)
	expect(t, "document box", res, http.StatusOK, "linked", "outstanding", "groups")
	type group struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Items []struct {
			ID       string `json:"id"`
			Label    string `json:"label"`
			Received bool   `json:"received"`
			Files    []struct {
				ID       string `json:"id"`
				Filename string `json:"filename"`
			} `json:"files"`
		} `json:"items"`
	}
	groups := field[[]group](t, res, "groups")
	if len(groups) == 0 || len(groups[0].Items) == 0 || groups[0].Items[0].ID == "" || groups[0].Items[0].Label == "" {
		t.Fatalf("document box: no line to upload to: %s", res.Body)
	}
	line := groups[0].Items[0].ID

	res = app("POST", "/v1/documents/uploads", access, map[string]any{"requirement": line, "filename": "passport.pdf", "contentType": "application/pdf", "sizeBytes": 4})
	expect(t, "start upload", res, http.StatusOK, "id", "url")
	doc, url := field[string](t, res, "id"), field[string](t, res, "url")
	// The build PUTs the file to the URL it was given.
	if err := files.Put(ctx, strings.TrimPrefix(url, "memory://"), bytes.NewReader([]byte("%PDF")), 4, "application/pdf"); err != nil {
		t.Fatal(err)
	}
	res = app("POST", "/v1/documents/"+doc+"/complete", access, nil)
	expect(t, "finish upload", res, http.StatusOK)

	res = app("GET", "/v1/documents", access, nil)
	expect(t, "document box after upload", res, http.StatusOK, "groups")
	found := false
	for _, g := range field[[]group](t, res, "groups") {
		for _, it := range g.Items {
			for _, f := range it.Files {
				found = found || (it.ID == line && f.ID == doc)
			}
		}
	}
	if !found {
		t.Fatalf("the uploaded file isn't on its line: %s", res.Body)
	}

	// The access token runs out after minutes: the build trades its refresh token for a new pair.
	res = app("POST", "/v1/auth/refresh", "", map[string]string{"refreshToken": refresh})
	expect(t, "refresh", res, http.StatusOK, "accessToken", "accessExpiresAt", "refreshToken", "refreshExpiresAt", "accountId")
	expect(t, "profile with the new token", app("GET", "/v1/me", field[string](t, res, "accessToken"), nil), http.StatusOK, "id")

	// Sign out.
	expect(t, "sign out", app("POST", "/v1/auth/logout", "", map[string]string{"refreshToken": field[string](t, res, "refreshToken")}), http.StatusNoContent)
}

// A build newer than the server (after a rollback) sends a field the server doesn't know: the app's routes ignore
// it, the dashboard's routes refuse it, and a body that isn't JSON is refused everywhere.
func TestAppRoutesIgnoreFieldsTheyDontKnow(t *testing.T) {
	env := testutil.Open(t)
	email := fmt.Sprintf("newer-%s@example.com", uuid.NewString()[:8])

	res := env.Do(t, "POST", "/v1/auth/signup", "", map[string]any{"email": email, "password": "correct horse 1", "locale": "mn", "device": map[string]string{"model": "x"}})
	expect(t, "sign up with extra fields", res, http.StatusCreated, "accessToken")
	tok := field[string](t, res, "accessToken")

	res = env.Do(t, "POST", "/v1/me/consents", tok, map[string]any{"kind": "terms", "version": "1", "granted": true, "shownAt": "2027-01-01"})
	expect(t, "consent with an extra field", res, http.StatusCreated)

	// The dashboard is deployed with the server, so a field it doesn't know is a mistake.
	staff, _ := env.SeedStaff(t, auth.RoleAdmin)
	res = env.Do(t, "PATCH", "/admin/v1/schools/"+uuid.NewString(), env.Token(t, staff), map[string]any{"published": true, "nope": 1})
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "nope") {
		t.Errorf("dashboard route with a field it doesn't know: %d %s", res.Code, res.Body)
	}

	// A wrong type is still refused.
	if res := env.Do(t, "POST", "/v1/auth/login", "", map[string]any{"email": 5, "password": "correct horse 1"}); res.Code != http.StatusBadRequest {
		t.Errorf("wrong type: %d %s", res.Code, res.Body)
	}
	// So is a body that isn't JSON.
	req := httptest.NewRequest("POST", "/v1/auth/login", strings.NewReader("{email"))
	rec := httptest.NewRecorder()
	env.Router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("broken JSON: %d %s", rec.Code, rec.Body)
	}
}
