package staff_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func TestStudentProgramsRBACAndInvariants(t *testing.T) {
	e := testutil.Open(t)
	ctx := context.Background()

	viewer, _ := e.SeedStaff(t, auth.RoleViewer)
	editor, _ := e.SeedStaff(t, auth.RoleEditor)
	staffCons, _ := e.SeedStaff(t, auth.RoleConsultant)
	mgrCons, _ := e.SeedStaff(t, auth.RoleConsultant)
	admin, _ := e.SeedStaff(t, auth.RoleAdmin)
	e.Exec(t, `update app.staff_members set dashboard_role = 'staff', teams = '{surgalt}' where account_id = $1`, staffCons)
	e.Exec(t, `update app.staff_members set dashboard_role = 'manager' where account_id = $1`, mgrCons)

	tag := uuid.NewString()[:8]
	stu, _ := e.SeedStudent(t, "Dual"+tag, "Test")
	stuTok := e.Token(t, stu)
	e.Exec(t, `update app.students set birth_date = $2 where account_id = $1`, stu, time.Now().AddDate(-20, 0, 0))

	// 1. RBAC: viewer, editor, and non-manager consultant cannot mutate student programs.
	for name, tok := range map[string]string{
		"viewer":     e.Token(t, viewer),
		"editor":     e.Token(t, editor),
		"consultant": e.Token(t, staffCons),
	} {
		if rec := e.Do(t, http.MethodPost, "/admin/v1/students/"+stu+"/programs", tok, map[string]any{"group": "language"}); rec.Code != http.StatusForbidden {
			t.Fatalf("%s POST program: want 403, got %d %s", name, rec.Code, rec.Body)
		}
		if rec := e.Do(t, http.MethodDelete, "/admin/v1/students/"+stu+"/programs/academy", tok, nil); rec.Code != http.StatusForbidden {
			t.Fatalf("%s DELETE program: want 403, got %d %s", name, rec.Code, rec.Body)
		}
	}

	// 2. Last active program cannot be removed; invalid group rejected.
	mgrTok := e.Token(t, mgrCons)
	if rec := e.Do(t, http.MethodPost, "/admin/v1/students/"+stu+"/programs", mgrTok, map[string]any{"group": "bogus"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("bogus group: want 400, got %d", rec.Code)
	}
	if rec := e.Do(t, http.MethodDelete, "/admin/v1/students/"+stu+"/programs/academy", mgrTok, nil); rec.Code != http.StatusConflict {
		t.Fatalf("remove last program: want 409, got %d %s", rec.Code, rec.Body)
	}

	// 3. Manager adds 'language' -> primary becomes 'language', programs = ['language', 'academy'].
	rec := e.Do(t, http.MethodPost, "/admin/v1/students/"+stu+"/programs", mgrTok, map[string]any{"group": "language"})
	if rec.Code != http.StatusOK {
		t.Fatalf("manager add language: %d %s", rec.Code, rec.Body)
	}
	var out struct {
		Group    string   `json:"group"`
		Programs []string `json:"programs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Group != "language" || len(out.Programs) != 2 || out.Programs[0] != "language" || out.Programs[1] != "academy" {
		t.Fatalf("unexpected student after adding language: %+v", out)
	}

	// 4. Adding 'higher' while 'language' is active is rejected with 409; DB unique index enforces it too.
	if rec := e.Do(t, http.MethodPost, "/admin/v1/students/"+stu+"/programs", e.Token(t, admin), map[string]any{"group": "higher"}); rec.Code != http.StatusConflict {
		t.Fatalf("add conflicting higher: want 409, got %d %s", rec.Code, rec.Body)
	}
	if _, err := e.Pool.Exec(ctx, `insert into app.student_programs (student_id, group_id, status) values ($1, 'higher', 'active')`, stu); err == nil {
		t.Fatalf("DB allowed concurrent active language and higher programs")
	}

	// 5. Dual-enrolled student appears under both ?group=academy and ?group=language.
	for _, g := range []string{"academy", "language"} {
		res := e.Do(t, http.MethodGet, "/admin/v1/students?q="+tag+"&group="+g, mgrTok, nil)
		if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), stu) {
			t.Fatalf("GET /admin/v1/students?group=%s missing dual-enrolled student: %d %s", g, res.Code, res.Body)
		}
	}

	// 6. GET /v1/me exposes both programs; student cannot switch/add via PUT /v1/me/profile.
	meRes := e.Do(t, http.MethodGet, "/v1/me", stuTok, nil)
	if meRes.Code != http.StatusOK {
		t.Fatalf("GET /v1/me: %d %s", meRes.Code, meRes.Body)
	}
	var me struct {
		Group    string   `json:"group"`
		Programs []string `json:"programs"`
	}
	_ = json.Unmarshal(meRes.Body.Bytes(), &me)
	if me.Group != "language" || len(me.Programs) != 2 {
		t.Fatalf("GET /v1/me programs: %+v", me)
	}
	if rec := e.Do(t, http.MethodPut, "/v1/me/profile", stuTok, map[string]any{"firstName": "Dual", "group": "higher"}); rec.Code != http.StatusConflict {
		t.Fatalf("PUT /v1/me/profile changing group: want 409, got %d %s", rec.Code, rec.Body)
	}

	// 7. Single-group announcement includes data.group and reaches dual-enrolled student.
	annRes := e.Do(t, http.MethodPost, "/admin/v1/announcements", mgrTok, map[string]any{
		"title": "Academy news " + tag, "body": "Class update", "groupIds": []string{"academy"}, "route": "/journey",
	})
	if annRes.Code != http.StatusCreated {
		t.Fatalf("send academy announcement: %d %s", annRes.Code, annRes.Body)
	}
	inboxRes := e.Do(t, http.MethodGet, "/v1/notifications", stuTok, nil)
	if !strings.Contains(inboxRes.Body.String(), `"group":"academy"`) {
		t.Fatalf("dual-enrolled student missing academy announcement with data.group: %s", inboxRes.Body)
	}

	// 8. Cannot remove 'academy' while student holds an active/pending enrollment; can once closed.
	var courseID, classID string
	if err := e.Pool.QueryRow(ctx, `insert into app.courses (level_code, title, sort_order, active) values ($1, 'Test Course', 999, true) returning id`, "T"+tag[:4]).Scan(&courseID); err != nil {
		t.Fatal(err)
	}
	if err := e.Pool.QueryRow(ctx, `insert into app.course_classes (course_id, name, status) values ($1, 'Test Class', 'open') returning id`, courseID).Scan(&classID); err != nil {
		t.Fatal(err)
	}
	e.Exec(t, `insert into app.enrollments (class_id, student_id, status) values ($1, $2, 'pending')`, classID, stu)
	if rec := e.Do(t, http.MethodDelete, "/admin/v1/students/"+stu+"/programs/academy", mgrTok, nil); rec.Code != http.StatusConflict {
		t.Fatalf("remove academy with open enrollment: want 409, got %d %s", rec.Code, rec.Body)
	}
	e.Exec(t, `update app.enrollments set status = 'cancelled' where class_id = $1 and student_id = $2`, classID, stu)
	if rec := e.Do(t, http.MethodDelete, "/admin/v1/students/"+stu+"/programs/academy", mgrTok, nil); rec.Code != http.StatusOK {
		t.Fatalf("remove idle academy: %d %s", rec.Code, rec.Body)
	}

	// 9. Without active 'academy', student cannot self-enroll into training assessments or classes.
	if rec := e.Do(t, http.MethodPost, "/v1/training/assessments", stuTok, map[string]any{"format": "online"}); rec.Code != http.StatusForbidden {
		t.Fatalf("non-academy POST /v1/training/assessments: want 403, got %d %s", rec.Code, rec.Body)
	}
	if rec := e.Do(t, http.MethodPost, "/v1/training/classes/"+classID+"/enroll", stuTok, map[string]any{}); rec.Code != http.StatusForbidden {
		t.Fatalf("non-academy POST /v1/training/classes/enroll: want 403, got %d %s", rec.Code, rec.Body)
	}

	// 10. Audit rows recorded for add & remove.
	var auditCount int
	if err := e.Pool.QueryRow(ctx, `select count(*) from app.audit_log where target = $1 and action in ('student.program.add', 'student.program.remove')`, "student:"+stu).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 2 {
		t.Fatalf("audit rows for program add/remove: want 2, got %d", auditCount)
	}
}

func TestAcademyOnlyCannotAccessDealContract(t *testing.T) {
	e := testutil.Open(t)
	stu, _ := e.SeedStudent(t, "Only", "Academy")
	tok := e.Token(t, stu)
	e.Exec(t, `update app.students set birth_date = $2 where account_id = $1`, stu, time.Now().AddDate(-20, 0, 0))

	res := e.Do(t, http.MethodGet, "/v1/contract?scope=deal", tok, nil)
	if res.Code != http.StatusOK {
		t.Fatalf("GET /v1/contract?scope=deal: %d %s", res.Code, res.Body)
	}
	var st struct {
		Status string `json:"status"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &st)
	if st.Status != "not_ready" {
		t.Fatalf("academy-only student deal contract status = %q, want not_ready", st.Status)
	}
	if bad := e.Do(t, http.MethodGet, "/v1/contract?scope=bogus", tok, nil); bad.Code != http.StatusBadRequest {
		t.Fatalf("invalid scope: want 400, got %d", bad.Code)
	}
	signRes := e.Do(t, http.MethodPost, "/v1/contract/sign?scope=deal", tok, map[string]any{
		"version": "draft-1", "hash": strings.Repeat("a", 64), "signerName": "Only Academy", "agreed": true,
		"signature": map[string]any{"path": "M10 10 L40 40", "width": 200, "height": 100},
	})
	if signRes.Code != http.StatusUnprocessableEntity {
		t.Fatalf("academy-only POST /v1/contract/sign?scope=deal: want 422, got %d %s", signRes.Code, signRes.Body)
	}
}

func TestGuardianDealScopeDoesNotFallbackToTraining(t *testing.T) {
	e := testutil.Open(t)
	ctx := context.Background()
	tag := uuid.NewString()[:8]

	stu, _ := e.SeedStudent(t, "Minor", "Dual")
	e.Exec(t, `update app.students set group_id = 'higher', birth_date = $2 where account_id = $1`, stu, time.Now().AddDate(-16, 0, 0))
	e.AddStudentProgram(t, stu, "higher")
	guardian, _ := e.SeedGuardian(t)
	e.LinkGuardian(t, guardian, stu)
	gTok := e.Token(t, guardian)

	var courseID, classID string
	if err := e.Pool.QueryRow(ctx, `insert into app.courses (level_code, title, sort_order, active) values ($1, 'G Course', 998, true) returning id`, "G"+tag[:4]).Scan(&courseID); err != nil {
		t.Fatal(err)
	}
	if err := e.Pool.QueryRow(ctx, `insert into app.course_classes (course_id, name, status) values ($1, 'G Class', 'open') returning id`, courseID).Scan(&classID); err != nil {
		t.Fatal(err)
	}
	e.Exec(t, `insert into app.enrollments (class_id, student_id, status) values ($1, $2, 'pending')`, classID, stu)
	e.Exec(t, `insert into app.student_contracts
		(student_id, template_version, title, body, body_sha256, signer_name, signature_svg, training_class_id)
		values ($1, 'training-draft-1', 'T', '[]'::jsonb, $2, 'Minor Dual', '<svg/>', $3)`,
		stu, strings.Repeat("b", 64), classID)

	// Without scope: legacy fallback surfaces training contract.
	legacy := e.Do(t, http.MethodGet, "/v1/guardian/children/"+stu+"/contract", gTok, nil)
	if !strings.Contains(legacy.Body.String(), classID) {
		t.Fatalf("legacy guardian contract should surface training fallback: %s", legacy.Body)
	}
	// With scope=deal: MUST NOT fall back to training contract.
	deal := e.Do(t, http.MethodGet, "/v1/guardian/children/"+stu+"/contract?scope=deal", gTok, nil)
	var out struct {
		Status  string  `json:"status"`
		ClassID *string `json:"classId"`
	}
	_ = json.Unmarshal(deal.Body.Bytes(), &out)
	if out.Status != "waiting_child" || out.ClassID != nil {
		t.Fatalf("guardian scope=deal leaked training contract: %+v", out)
	}
}
