package guardians_test

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/guardians"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func decode[T any](t *testing.T, body []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return v
}

// newcomer is an account as POST /v1/auth/signup leaves it: kind student, no profile yet.
func newcomer(t *testing.T, env *testutil.Env) (id, tok string) {
	t.Helper()
	id, _ = env.SeedAccount(t, "student")
	return id, env.Token(t, id)
}

func invite(t *testing.T, env *testutil.Env, tok, relation, phone string) guardians.Invite {
	t.Helper()
	rec := env.Do(t, "POST", "/v1/me/guardians", tok, map[string]any{"relation": relation, "fullName": " Дулмаа ", "phone": phone})
	if rec.Code != http.StatusCreated {
		t.Fatalf("invite %s: %d %s", phone, rec.Code, rec.Body)
	}
	return decode[guardians.Invite](t, rec.Body.Bytes())
}

var codeRE = regexp.MustCompile(`^[A-HJ-NP-Z2-9]{4}-[A-HJ-NP-Z2-9]{4}$`)

func TestGuardianInviteAndAccept(t *testing.T) {
	env := testutil.Open(t)
	ctx := context.Background()
	studentID, _ := env.SeedStudent(t, "Saraa", "Bold")
	student := env.Token(t, studentID)

	inv := invite(t, env, student, "mother", "9911 2233")
	if !codeRE.MatchString(inv.InviteCode) || inv.Phone != "+97699112233" || inv.FullName != "Дулмаа" ||
		inv.Status != "invited" || inv.HasAccount || inv.InviteExpiresAt == nil {
		t.Fatalf("invite: %+v", inv)
	}

	// Inviting the same phone again replaces the code.
	again := invite(t, env, student, "mother", "+976 9911-2233")
	if again.ID != inv.ID || again.InviteCode == inv.InviteCode {
		t.Fatalf("re-invite: %+v (first %+v)", again, inv)
	}
	list := decode[struct{ Items []json.RawMessage }](t, env.Do(t, "GET", "/v1/me/guardians", student, nil).Body.Bytes())
	if len(list.Items) != 1 || strings.Contains(string(list.Items[0]), again.InviteCode) {
		t.Fatalf("list: %s", list.Items)
	}

	parentID, parent := newcomer(t, env)
	if rec := env.Do(t, "POST", "/v1/guardian/accept", parent, map[string]any{"code": inv.InviteCode}); rec.Code != http.StatusBadRequest {
		t.Fatalf("old code: got %d, want 400", rec.Code)
	}
	// Lower case and no dash are fine.
	rec := env.Do(t, "POST", "/v1/guardian/accept", parent, map[string]any{"code": strings.ToLower(strings.ReplaceAll(again.InviteCode, "-", " "))})
	if rec.Code != http.StatusOK {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body)
	}
	if c := decode[guardians.Child](t, rec.Body.Bytes()); c.StudentID != studentID || c.FirstName != "Saraa" || c.Relation != "mother" || c.AcceptedAt == nil {
		t.Fatalf("accepted child: %+v", c)
	}
	var kind string
	if err := env.Pool.QueryRow(ctx, `select kind from app.accounts where id = $1`, parentID).Scan(&kind); err != nil || kind != "guardian" {
		t.Fatalf("account kind after accept: %q %v", kind, err)
	}

	// The code is spent.
	_, other := newcomer(t, env)
	if rec := env.Do(t, "POST", "/v1/guardian/accept", other, map[string]any{"code": again.InviteCode}); rec.Code != http.StatusBadRequest {
		t.Fatalf("reused code: got %d, want 400", rec.Code)
	}

	children := decode[struct{ Items []guardians.Child }](t, env.Do(t, "GET", "/v1/guardian/children", parent, nil).Body.Bytes())
	if len(children.Items) != 1 || children.Items[0].StudentID != studentID {
		t.Fatalf("children: %+v", children.Items)
	}
	if c := children.Items[0]; c.FormStartedAt != nil || c.FormSubmittedAt != nil {
		t.Fatalf("no form yet: %+v", c)
	}
	// The child's step 3 form moves the parent's view along with the child's (MU-5).
	env.Exec(t, `insert into app.student_forms (student_id, submitted_at) values ($1, now())`, studentID)
	children = decode[struct{ Items []guardians.Child }](t, env.Do(t, "GET", "/v1/guardian/children", parent, nil).Body.Bytes())
	if c := children.Items[0]; c.FormStartedAt == nil || c.FormSubmittedAt == nil {
		t.Fatalf("form sent: %+v", c)
	}
	got := decode[struct{ Items []guardians.Link }](t, env.Do(t, "GET", "/v1/me/guardians", student, nil).Body.Bytes())
	if len(got.Items) != 1 || got.Items[0].Status != "active" || !got.Items[0].HasAccount || got.Items[0].InviteExpiresAt != nil {
		t.Fatalf("student's list after accept: %+v", got.Items)
	}
	// Inviting an active guardian's phone again is refused.
	if rec := env.Do(t, "POST", "/v1/me/guardians", student, map[string]any{"relation": "mother", "fullName": "x", "phone": "99112233"}); rec.Code != http.StatusConflict {
		t.Fatalf("invite active phone: got %d, want 409", rec.Code)
	}

	// Removing ends the guardian's access; another student can't remove it.
	intruderID, _ := env.SeedStudent(t, "Other", "Kid")
	if rec := env.Do(t, "DELETE", "/v1/me/guardians/"+inv.ID, env.Token(t, intruderID), nil); rec.Code != http.StatusNotFound {
		t.Fatalf("someone else's delete: got %d, want 404", rec.Code)
	}
	if rec := env.Do(t, "DELETE", "/v1/me/guardians/"+inv.ID, student, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: got %d, want 204", rec.Code)
	}
	children = decode[struct{ Items []guardians.Child }](t, env.Do(t, "GET", "/v1/guardian/children", parent, nil).Body.Bytes())
	if len(children.Items) != 0 {
		t.Fatalf("children after removal: %+v", children.Items)
	}
	if got := decode[struct{ Items []guardians.Link }](t, env.Do(t, "GET", "/v1/me/guardians", student, nil).Body.Bytes()); len(got.Items) != 0 {
		t.Fatalf("removed link still listed: %+v", got.Items)
	}

	// Staff see every link, removed ones too.
	consultantID, _ := env.SeedStaff(t, auth.RoleConsultant)
	if rec := env.Do(t, "GET", "/admin/v1/students/"+studentID+"/guardians", env.Token(t, consultantID), nil); rec.Code != http.StatusForbidden {
		t.Fatalf("someone else's consultant: %d, want 403", rec.Code)
	}
	env.SetDashboard(t, consultantID, "manager")
	rec = env.Do(t, "GET", "/admin/v1/students/"+studentID+"/guardians", env.Token(t, consultantID), nil)
	if all := decode[struct{ Items []guardians.Link }](t, rec.Body.Bytes()); rec.Code != http.StatusOK || len(all.Items) != 1 || all.Items[0].Status != "revoked" {
		t.Fatalf("staff list: %d %s", rec.Code, rec.Body)
	}
}

func TestGuardianAcceptRefusals(t *testing.T) {
	env := testutil.Open(t)
	studentID, _ := env.SeedStudent(t, "Temuulen", "Bat")
	student := env.Token(t, studentID)

	// A student with a profile can't become a guardian, nor can staff.
	code := invite(t, env, student, "father", "88001122").InviteCode
	otherStudentID, _ := env.SeedStudent(t, "Ankhaa", "Dorj")
	if rec := env.Do(t, "POST", "/v1/guardian/accept", env.Token(t, otherStudentID), map[string]any{"code": code}); rec.Code != http.StatusConflict {
		t.Errorf("student accepts: got %d, want 409", rec.Code)
	}
	staffID, _ := env.SeedStaff(t, auth.RoleViewer)
	if rec := env.Do(t, "POST", "/v1/guardian/accept", env.Token(t, staffID), map[string]any{"code": code}); rec.Code != http.StatusConflict {
		t.Errorf("staff accepts: got %d, want 409", rec.Code)
	}

	// Expired codes don't work.
	env.Exec(t, `update app.guardian_links set invite_expires_at = now() - interval '1 minute' where student_id = $1`, studentID)
	_, parent := newcomer(t, env)
	if rec := env.Do(t, "POST", "/v1/guardian/accept", parent, map[string]any{"code": code}); rec.Code != http.StatusBadRequest {
		t.Errorf("expired code: got %d, want 400", rec.Code)
	}
	if rec := env.Do(t, "POST", "/v1/guardian/accept", parent, map[string]any{"code": ""}); rec.Code != http.StatusBadRequest {
		t.Errorf("empty code: got %d, want 400", rec.Code)
	}
}

func TestGuardianInviteRules(t *testing.T) {
	env := testutil.Open(t)
	studentID, _ := env.SeedStudent(t, "Nomin", "Gan")
	student := env.Token(t, studentID)

	for name, body := range map[string]map[string]any{
		"relation":  {"relation": "uncle", "fullName": "x", "phone": "99112233"},
		"no name":   {"relation": "mother", "fullName": "  ", "phone": "99112233"},
		"bad phone": {"relation": "mother", "fullName": "x", "phone": "12345"},
		"bad email": {"relation": "mother", "fullName": "x", "phone": "99112233", "email": "not-an-email"},
	} {
		if rec := env.Do(t, "POST", "/v1/me/guardians", student, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", name, rec.Code)
		}
	}

	// Up to three; re-inviting one of them is still fine.
	for _, phone := range []string{"99000001", "99000002", "99000003"} {
		invite(t, env, student, "other", phone)
	}
	if rec := env.Do(t, "POST", "/v1/me/guardians", student, map[string]any{"relation": "other", "fullName": "x", "phone": "99000004"}); rec.Code != http.StatusConflict {
		t.Errorf("fourth guardian: got %d, want 409", rec.Code)
	}
	invite(t, env, student, "other", "99000003")

	// No profile, no invites.
	_, bare := newcomer(t, env)
	if rec := env.Do(t, "POST", "/v1/me/guardians", bare, map[string]any{"relation": "mother", "fullName": "x", "phone": "99112233"}); rec.Code != http.StatusConflict {
		t.Errorf("no profile: got %d, want 409", rec.Code)
	}
}
