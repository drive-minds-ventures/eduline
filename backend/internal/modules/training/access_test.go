package training_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/training"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
)

func (e *testEnv) seedTeamStaff(t *testing.T, appRole, dashRole string, teams []string) (string, string) {
	t.Helper()
	ctx := context.Background()
	id, email := e.seedAccount(t, "staff")
	if _, err := e.pool.Exec(ctx, `
		insert into app.staff_members (account_id, role, dashboard_role, teams, active)
		values ($1, $2, $3, $4, true)`, id, appRole, dashRole, teams); err != nil {
		t.Fatalf("seedTeamStaff(%s,%s,%v): %v", appRole, dashRole, teams, err)
	}
	return id, email
}

func TestAdminTrainingRBACProgressAndCatalogEndpoints(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	adminID, adminEmail := e.seedTeamStaff(t, "admin", "admin", []string{})
	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	teacherID, teacherAccID := e.seedTeacher(t, "Surgalt Teacher")
	viewerID, viewerEmail := e.seedTeamStaff(t, "viewer", "manager", []string{"surgalt"})
	d2ID, d2Email := e.seedTeamStaff(t, "consultant", "manager", []string{"d2mn"})
	stuID, stuEmail := e.seedStudent(t, "Progress", "Student")

	tokAdmin := e.token(t, adminID, adminEmail)
	tokMgr := e.token(t, mgrID, mgrEmail)
	tokTeacher := e.token(t, teacherAccID, "teacher@test.local")
	tokViewer := e.token(t, viewerID, viewerEmail)
	tokD2 := e.token(t, d2ID, d2Email)
	tokStu := e.token(t, stuID, stuEmail)

	// 1. Non-surgalt staff (even manager in d2mn) gets 403 on training reads AND mutations.
	for _, path := range []string{"/admin/v1/training/courses", "/admin/v1/training/schedule-types", "/admin/v1/training/teachers", "/admin/v1/training/assessments"} {
		if rec := e.do(t, http.MethodGet, path, tokD2, nil); rec.Code != http.StatusForbidden {
			t.Fatalf("d2 manager GET %s: want 403, got %d", path, rec.Code)
		}
	}
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/courses", tokD2, map[string]any{"title": "Blocked D2"}); rec.Code != http.StatusForbidden {
		t.Fatalf("d2 manager POST courses: want 403, got %d", rec.Code)
	}
	// Surgalt viewer with dashboard_role=manager is still blocked from all writes (appRole=viewer wins).
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/courses", tokViewer, map[string]any{"title": "Blocked Viewer"}); rec.Code != http.StatusForbidden {
		t.Fatalf("surgalt viewer(manager) POST courses: want 403, got %d", rec.Code)
	}

	// 2. Surgalt teacher gets 403 on catalog management (courses, schedule-types, classes), while surgalt manager succeeds.
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/schedule-types", tokTeacher, map[string]any{
		"code": "blocked-" + uuid.NewString()[:6], "label": "Blocked",
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("teacher POST schedule-types: want 403, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/courses", tokTeacher, map[string]any{
		"levelCode": "BLK-" + uuid.NewString()[:6], "title": "Blocked",
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("teacher POST courses: want 403, got %d", rec.Code)
	}

	// Manager creates course with 2 steps (including final exam step) + another unrelated course for cross-course check.
	rec := e.do(t, http.MethodPost, "/admin/v1/training/courses", tokMgr, map[string]any{
		"levelCode": "RB1-" + uuid.NewString()[:6], "title": "RBAC Course 1", "sortOrder": 10,
		"steps": []map[string]string{{"title": "Ch 1"}, {"title": "Final Exam"}},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("manager POST courses: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	c1 := mustDecodeJSON[training.TrainingCourse](t, rec.Body.Bytes())

	otherCourseID, otherSteps := e.seedCourseWithSteps(t, "OTH-"+uuid.NewString()[:6], "Other Course", []string{"Other Step"})
	_ = otherCourseID

	// Manager creates class linked to teacherID; teacher cannot create/patch class (403).
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/courses/"+c1.ID+"/classes", tokTeacher, map[string]any{
		"name": "Teacher Blocked",
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("teacher POST classes: want 403, got %d", rec.Code)
	}
	rec = e.do(t, http.MethodPost, "/admin/v1/training/courses/"+c1.ID+"/classes", tokMgr, map[string]any{
		"name": "Cohort RB1", "teacherId": teacherID, "seats": 10, "status": "open",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("manager POST class: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	cls := mustDecodeJSON[training.TrainingClass](t, rec.Body.Bytes())
	if cls.TeacherID == nil || *cls.TeacherID != teacherID {
		t.Fatalf("expected TrainingClass.teacherId=%s, got %v", teacherID, cls.TeacherID)
	}
	// Teacher cannot patch course or class metadata (403).
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/courses/"+c1.ID, tokTeacher, map[string]any{"title": "Nope"}); rec.Code != http.StatusForbidden {
		t.Fatalf("teacher PATCH course: want 403, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls.ID, tokTeacher, map[string]any{"seats": 99}); rec.Code != http.StatusForbidden {
		t.Fatalf("teacher PATCH class: want 403, got %d", rec.Code)
	}

	// 3. GET /admin/v1/training/teachers lists active teachers; surgalt viewer can read it.
	rec = e.do(t, http.MethodGet, "/admin/v1/training/teachers", tokViewer, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("viewer GET teachers: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	teachersRes := mustDecodeJSON[struct {
		Items []training.TrainingTeacher `json:"items"`
	}](t, rec.Body.Bytes())
	var foundTeacher bool
	for _, tr := range teachersRes.Items {
		if tr.ID == teacherID && tr.FullName == "Surgalt Teacher" {
			foundTeacher = true
		}
	}
	if !foundTeacher {
		t.Fatalf("expected teacher %s in GET /teachers, got %+v", teacherID, teachersRes.Items)
	}

	// 4. GET /admin/v1/training/courses/{id} exposes inactive course AND cancelled classes, while public /v1 hides them.
	rec = e.do(t, http.MethodPost, "/admin/v1/training/courses/"+c1.ID+"/classes", tokMgr, map[string]any{
		"name": "Cancelled Cohort", "status": "cancelled",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create cancelled class: want 201, got %d", rec.Code)
	}
	cancelledCls := mustDecodeJSON[training.TrainingClass](t, rec.Body.Bytes())

	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/courses/"+c1.ID, tokAdmin, map[string]any{"active": false}); rec.Code != http.StatusOK {
		t.Fatalf("deactivate course: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodGet, "/v1/training/courses/"+c1.ID, tokStu, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("student GET inactive course: want 404, got %d", rec.Code)
	}
	rec = e.do(t, http.MethodGet, "/admin/v1/training/courses/"+c1.ID, tokTeacher, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin GET inactive course: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	detail := mustDecodeJSON[training.TrainingCourseDetail](t, rec.Body.Bytes())
	if len(detail.Steps) != 2 || len(detail.Classes) != 2 {
		t.Fatalf("admin course detail should include 2 steps and both open+cancelled classes, got steps=%d classes=%d", len(detail.Steps), len(detail.Classes))
	}
	var sawCancelled bool
	for _, cl := range detail.Classes {
		if cl.ID == cancelledCls.ID {
			sawCancelled = true
		}
	}
	if !sawCancelled {
		t.Fatalf("cancelled class missing from admin course detail")
	}
	// Reactivate course for enrollment test.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/courses/"+c1.ID, tokAdmin, map[string]any{"active": true}); rec.Code != http.StatusOK {
		t.Fatalf("reactivate course: want 200, got %d", rec.Code)
	}

	// 5. Assessment status=open filter + teacher operations.
	rec = e.do(t, http.MethodPost, "/v1/training/assessments", tokStu, map[string]string{"format": "online"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("request assessment: want 201, got %d", rec.Code)
	}
	assess := mustDecodeJSON[training.PlacementAssessment](t, rec.Body.Bytes())

	rec = e.do(t, http.MethodGet, "/admin/v1/training/assessments?status=open", tokTeacher, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET assessments?status=open: want 200, got %d", rec.Code)
	}
	openBefore := mustDecodeJSON[struct {
		Items []training.PlacementAssessment `json:"items"`
	}](t, rec.Body.Bytes())
	var sawOpen bool
	for _, a := range openBefore.Items {
		if a.ID == assess.ID {
			sawOpen = true
		}
	}
	if !sawOpen {
		t.Fatalf("expected requested assessment %s in status=open", assess.ID)
	}

	// Non-surgalt manager cannot mutate assessments (403).
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/assessments/"+assess.ID, tokD2, map[string]any{"status": "cancelled"}); rec.Code != http.StatusForbidden {
		t.Fatalf("d2 manager PATCH assessment: want 403, got %d", rec.Code)
	}
	// Teacher completes assessment (allowed!).
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/assessments/"+assess.ID, tokTeacher, map[string]any{
		"status": "completed", "placedCourseId": c1.ID,
	}); rec.Code != http.StatusOK {
		t.Fatalf("teacher complete assessment: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	rec = e.do(t, http.MethodGet, "/admin/v1/training/assessments?status=open", tokTeacher, nil)
	openAfter := mustDecodeJSON[struct {
		Items []training.PlacementAssessment `json:"items"`
	}](t, rec.Body.Bytes())
	for _, a := range openAfter.Items {
		if a.ID == assess.ID {
			t.Fatalf("completed assessment %s must not appear in status=open", assess.ID)
		}
	}

	// 6. Step progress mutation: enroll (pending -> 409), activate, validate invariants, paused -> 200, check audit log.
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+cls.ID+"/enroll", tokStu, nil); rec.Code != http.StatusCreated {
		t.Fatalf("enroll: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	progPath := "/admin/v1/training/classes/" + cls.ID + "/students/" + stuID + "/progress"
	if rec := e.do(t, http.MethodPatch, progPath, tokTeacher, map[string]any{"lastCompletedStepId": detail.Steps[0].ID}); rec.Code != http.StatusConflict {
		t.Fatalf("PATCH progress on pending enrollment: want 409, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls.ID+"/enrollments/"+stuID, tokTeacher, map[string]any{"status": "active"}); rec.Code != http.StatusForbidden {
		t.Fatalf("teacher activate: want 403, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls.ID+"/enrollments/"+stuID, tokMgr, map[string]any{"status": "active"}); rec.Code != http.StatusOK {
		t.Fatalf("manager activate: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Viewer and non-surgalt manager cannot update progress (403).
	if rec := e.do(t, http.MethodPatch, progPath, tokViewer, map[string]any{"lastCompletedStepId": detail.Steps[0].ID}); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer PATCH progress: want 403, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, progPath, tokD2, map[string]any{"lastCompletedStepId": detail.Steps[0].ID}); rec.Code != http.StatusForbidden {
		t.Fatalf("d2 manager PATCH progress: want 403, got %d", rec.Code)
	}
	// Empty {} body and empty string "" rejected (400) so progress is never silently wiped.
	if rec := e.do(t, http.MethodPatch, progPath, tokTeacher, map[string]any{}); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty PATCH progress: want 400, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, progPath, tokTeacher, map[string]any{"lastCompletedStepId": ""}); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty string PATCH progress: want 400, got %d", rec.Code)
	}
	// Cross-course step rejected (400).
	if rec := e.do(t, http.MethodPatch, progPath, tokTeacher, map[string]any{"lastCompletedStepId": otherSteps[0]}); rec.Code != http.StatusBadRequest {
		t.Fatalf("cross-course step PATCH progress: want 400, got %d", rec.Code)
	}

	// Setting even the LAST step keeps status = 'in_progress' (never marks course 'completed' without exam pass).
	lastStepID := detail.Steps[1].ID
	rec = e.do(t, http.MethodPatch, progPath, tokTeacher, map[string]any{"lastCompletedStepId": lastStepID})
	if rec.Code != http.StatusOK {
		t.Fatalf("teacher PATCH progress last step: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	progRes := mustDecodeJSON[map[string]any](t, rec.Body.Bytes())
	if progRes["status"] != "in_progress" || progRes["lastCompletedStepId"] != lastStepID {
		t.Fatalf("unexpected progress response: %+v", progRes)
	}

	// Roster endpoint reflects lastCompletedStepId.
	rec = e.do(t, http.MethodGet, "/admin/v1/training/classes/"+cls.ID+"/enrollments", tokTeacher, nil)
	roster := mustDecodeJSON[struct {
		Items []training.TrainingEnrollmentItem `json:"items"`
	}](t, rec.Body.Bytes())
	if len(roster.Items) != 1 || roster.Items[0].LastCompletedStepID == nil || *roster.Items[0].LastCompletedStepID != lastStepID {
		t.Fatalf("expected roster lastCompletedStepId=%s, got %+v", lastStepID, roster.Items)
	}

	// Paused enrollment CAN still update progress (200), then reactivate (manager/admin only for status).
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls.ID+"/enrollments/"+stuID, tokTeacher, map[string]any{"status": "paused"}); rec.Code != http.StatusForbidden {
		t.Fatalf("teacher pause enrollment: want 403, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls.ID+"/enrollments/"+stuID, tokMgr, map[string]any{"status": "paused"}); rec.Code != http.StatusOK {
		t.Fatalf("pause enrollment: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, progPath, tokTeacher, map[string]any{"lastCompletedStepId": detail.Steps[0].ID}); rec.Code != http.StatusOK {
		t.Fatalf("PATCH progress on paused enrollment: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls.ID+"/enrollments/"+stuID, tokMgr, map[string]any{"status": "active"}); rec.Code != http.StatusOK {
		t.Fatalf("reactivate enrollment: want 200, got %d", rec.Code)
	}

	// Clearing with explicit null resets to not_started.
	rec = e.do(t, http.MethodPatch, progPath, tokTeacher, map[string]any{"lastCompletedStepId": nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("clear progress: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	cleared := mustDecodeJSON[map[string]any](t, rec.Body.Bytes())
	if cleared["status"] != "not_started" || cleared["lastCompletedStepId"] != nil {
		t.Fatalf("expected not_started + nil step, got %+v", cleared)
	}

	// Audit entries recorded for teacher progress updates (set last, set while paused, clear).
	audits, err := audit.List(ctx, e.pool, audit.Filter{ActionPrefix: "training.progress.", Target: "training:progress:" + cls.ID + ":" + stuID})
	if err != nil {
		t.Fatalf("audit.List progress: %v", err)
	}
	if len(audits) != 3 {
		t.Fatalf("expected 3 training.progress.update audit rows, got %d", len(audits))
	}

	// After passing exam (enrollment completed), PATCH progress returns 409 so old cohorts cannot clobber retake progress.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls.ID+"/enrollments/"+stuID, tokTeacher, map[string]any{"examResult": "passed"}); rec.Code != http.StatusOK {
		t.Fatalf("grade passed: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, progPath, tokTeacher, map[string]any{"lastCompletedStepId": detail.Steps[0].ID}); rec.Code != http.StatusConflict {
		t.Fatalf("PATCH progress on completed enrollment: want 409, got %d", rec.Code)
	}
}

func TestGuardianTrainingReadOnlyAndIDOR(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	teacherID, teacherAccID := e.seedTeacher(t, "Guardian Test Teacher")
	stuID, stuEmail := e.seedStudent(t, "Linked", "Child")
	otherStuID, _ := e.seedStudent(t, "Other", "Child")
	guardID, guardEmail := e.seedAccount(t, "guardian")
	otherGuardID, otherGuardEmail := e.seedAccount(t, "guardian")

	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	tokMgr := e.token(t, mgrID, mgrEmail)
	tokTeacher := e.token(t, teacherAccID, "teacher@test.local")
	tokStu := e.token(t, stuID, stuEmail)
	tokGuard := e.token(t, guardID, guardEmail)
	tokOtherGuard := e.token(t, otherGuardID, otherGuardEmail)

	// Seed active guardian link for stuID.
	var linkID string
	if err := e.pool.QueryRow(ctx, `
		insert into app.guardian_links (student_id, guardian_id, relation, full_name, phone, status, accepted_at)
		values ($1, $2, 'mother', 'Test Mother', '+97699001122', 'active', now())
		returning id::text`, stuID, guardID).Scan(&linkID); err != nil {
		t.Fatalf("insert guardian link: %v", err)
	}

	// Seed course, class, enrollment, and attendance for stuID.
	courseID, _ := e.seedCourseWithSteps(t, "GD-"+uuid.NewString()[:6], "Guardian Level", []string{"Unit 1"})
	classID := uuid.NewString()
	if _, err := e.pool.Exec(ctx, `
		insert into app.course_classes (id, course_id, teacher_id, name, seats, status)
		values ($1, $2, $3, 'Guardian Cohort', 10, 'open')`, classID, courseID, teacherID); err != nil {
		t.Fatalf("insert class: %v", err)
	}
	e.placeStudent(t, stuID, courseID)
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+classID+"/enroll", tokStu, nil); rec.Code != http.StatusCreated {
		t.Fatalf("enroll child: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+classID+"/enrollments/"+stuID, tokMgr, map[string]any{"status": "active"}); rec.Code != http.StatusOK {
		t.Fatalf("activate child: want 200, got %d", rec.Code)
	}
	sessStart := time.Now().UTC().Truncate(time.Minute)
	sessRec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+classID+"/sessions", tokTeacher, map[string]any{
		"title": "Guardian Session", "startsAt": sessStart, "endsAt": sessStart.Add(2 * time.Hour),
	})
	if sessRec.Code != http.StatusCreated {
		t.Fatalf("create session: want 201, got %d (%s)", sessRec.Code, sessRec.Body.String())
	}
	sess := mustDecodeJSON[training.ClassSessionItem](t, sessRec.Body.Bytes())
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+sess.ID+"/attendance", tokTeacher, map[string]any{
		"marks": []map[string]any{{"accountId": stuID, "mark": "absent", "reason": "Sick"}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("put attendance: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 1. Linked guardian reads child's training overview & attendance.
	rec := e.do(t, http.MethodGet, "/v1/guardian/children/"+stuID+"/training", tokGuard, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("guardian GET training: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	me := mustDecodeJSON[training.TrainingMe](t, rec.Body.Bytes())
	if len(me.Enrollments) != 1 || me.Enrollments[0].ClassID != classID || me.AttendanceSummary.Absent != 1 {
		t.Fatalf("guardian training payload mismatch: %+v", me)
	}

	rec = e.do(t, http.MethodGet, "/v1/guardian/children/"+stuID+"/training/attendance?status=absent", tokGuard, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("guardian GET attendance: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	att := mustDecodeJSON[training.TrainingAttendanceHistory](t, rec.Body.Bytes())
	if len(att.Items) != 1 || att.Items[0].Status != "absent" || att.Items[0].Note != "Sick" {
		t.Fatalf("guardian attendance payload mismatch: %+v", att)
	}

	// 2. IDOR & boundary checks: unlinked guardian, other child, bad UUID -> 404; student -> 403.
	for _, tc := range []struct {
		name, path, tok string
		want            int
	}{
		{"other guardian training", "/v1/guardian/children/" + stuID + "/training", tokOtherGuard, http.StatusNotFound},
		{"other guardian attendance", "/v1/guardian/children/" + stuID + "/training/attendance", tokOtherGuard, http.StatusNotFound},
		{"guardian unlinked child", "/v1/guardian/children/" + otherStuID + "/training", tokGuard, http.StatusNotFound},
		{"guardian bad uuid", "/v1/guardian/children/not-a-uuid/training", tokGuard, http.StatusNotFound},
		{"student calling guardian route", "/v1/guardian/children/" + stuID + "/training", tokStu, http.StatusForbidden},
	} {
		if rec := e.do(t, http.MethodGet, tc.path, tc.tok, nil); rec.Code != tc.want {
			t.Fatalf("%s: want %d, got %d (%s)", tc.name, tc.want, rec.Code, rec.Body.String())
		}
	}

	// 3. Soft-deleted student account (app.accounts.deleted_at) returns 404 on BOTH /training and /training/attendance.
	if _, err := e.pool.Exec(ctx, `update app.accounts set deleted_at = now() where id = $1`, stuID); err != nil {
		t.Fatalf("soft-delete student account: %v", err)
	}
	if rec := e.do(t, http.MethodGet, "/v1/guardian/children/"+stuID+"/training", tokGuard, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("soft-deleted child GET training: want 404, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodGet, "/v1/guardian/children/"+stuID+"/training/attendance", tokGuard, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("soft-deleted child GET attendance: want 404, got %d", rec.Code)
	}
	if _, err := e.pool.Exec(ctx, `update app.accounts set deleted_at = null where id = $1`, stuID); err != nil {
		t.Fatalf("restore student account: %v", err)
	}

	// 4. Revoking guardian link immediately cuts off training & attendance access (404).
	if rec := e.do(t, http.MethodDelete, "/v1/me/guardians/"+linkID, tokStu, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke guardian: want 204, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodGet, "/v1/guardian/children/"+stuID+"/training", tokGuard, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("revoked guardian GET training: want 404, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodGet, "/v1/guardian/children/"+stuID+"/training/attendance", tokGuard, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("revoked guardian GET attendance: want 404, got %d", rec.Code)
	}
}

func TestAdminTrainingStudentEndpointsAndClassFlags(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	adminID, adminEmail := e.seedTeamStaff(t, "admin", "admin", []string{})
	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	t1ID, t1AccID := e.seedTeacher(t, "Teacher One")
	t2ID, t2AccID := e.seedTeacher(t, "Teacher Two")
	viewerID, viewerEmail := e.seedTeamStaff(t, "viewer", "manager", []string{"surgalt"})
	d2ID, d2Email := e.seedTeamStaff(t, "consultant", "manager", []string{"d2mn"})

	tokAdmin := e.token(t, adminID, adminEmail)
	tokMgr := e.token(t, mgrID, mgrEmail)
	tokT1 := e.token(t, t1AccID, "teacher1@test.local")
	tokT2 := e.token(t, t2AccID, "teacher2@test.local")
	tokViewer := e.token(t, viewerID, viewerEmail)
	tokD2 := e.token(t, d2ID, d2Email)

	// Study-abroad-only student (must return 404 from /admin/v1/training/students/{id}*)
	abroadStuID, _ := e.seedStudent(t, "Abroad", "Only")
	if _, err := e.pool.Exec(ctx, `
		update app.students set group_id = 'higher', bitrix_deal_id = 9001 where account_id = $1`, abroadStuID); err != nil {
		t.Fatalf("update abroad student: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `delete from app.student_programs where student_id = $1`, abroadStuID); err != nil {
		t.Fatalf("clear abroad programs: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `
		insert into app.student_programs (student_id, group_id, bitrix_deal_id, status)
		values ($1, 'higher', 9001, 'active')`, abroadStuID); err != nil {
		t.Fatalf("insert abroad program: %v", err)
	}

	// Dual-program student (D4 primary deal 7777, academy C3 deal 3333)
	dualStuID, _ := e.seedStudent(t, "Dual", "Student")
	contactID := time.Now().UnixNano() % 1_000_000_000
	if _, err := e.pool.Exec(ctx, `
		update app.students set group_id = 'language', bitrix_deal_id = 7777, bitrix_contact_id = $2 where account_id = $1`, dualStuID, contactID); err != nil {
		t.Fatalf("update dual student: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `
		insert into app.student_programs (student_id, group_id, bitrix_deal_id, status)
		values ($1, 'language', 7777, 'active'), ($1, 'academy', 3333, 'active')
		on conflict (student_id, group_id) do update set bitrix_deal_id = excluded.bitrix_deal_id, status = excluded.status`, dualStuID); err != nil {
		t.Fatalf("insert dual programs: %v", err)
	}

	courseID, _ := e.seedCourseWithSteps(t, "TST-"+uuid.NewString()[:6], "Test Course", []string{"Unit 1"})
	if _, err := e.pool.Exec(ctx, `update app.students set eligible_course_id = $2 where account_id = $1`, dualStuID, courseID); err != nil {
		t.Fatalf("set eligible course: %v", err)
	}

	cls1ID := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+courseID+"/classes", tokAdmin, map[string]any{
		"name": "T1 Class", "teacherId": t1ID, "status": "in_progress", "seats": 10,
	}).Body.Bytes()).ID
	cls2ID := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+courseID+"/classes", tokAdmin, map[string]any{
		"name": "T2 Class", "teacherId": t2ID, "status": "open", "seats": 10,
	}).Body.Bytes()).ID

	// Enroll dualStu in cls1 (active) and cls2 (withdrawn history)
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1ID+"/enrollments", tokMgr, map[string]any{
		"studentId": dualStuID, "status": "active",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("enroll cls1: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	if _, err := e.pool.Exec(ctx, `
		insert into app.enrollments (class_id, student_id, status, note)
		values ($1, $2, 'withdrawn', 'Moved schedule')`, cls2ID, dualStuID); err != nil {
		t.Fatalf("seed withdrawn enrollment: %v", err)
	}

	// Add a pending student in cls1 to check pendingCount
	pendStuID, _ := e.seedStudent(t, "Pending", "Student")
	if _, err := e.pool.Exec(ctx, `update app.students set eligible_course_id = $2 where account_id = $1`, pendStuID, courseID); err != nil {
		t.Fatalf("set pending eligible: %v", err)
	}
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1ID+"/enrollments", tokMgr, map[string]any{
		"studentId": pendStuID, "status": "pending",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("enroll pending: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Create 2 sessions in cls1 (1 present, 1 absent => 0.5 rate) and 1 session in cls2 (1 present)
	base := time.Now().UTC().Add(-48 * time.Hour).Truncate(time.Hour)
	s1 := mustDecodeJSON[training.ClassSessionItem](t, e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1ID+"/sessions", tokT1, map[string]any{
		"title": "S1", "startsAt": base, "endsAt": base.Add(time.Hour),
	}).Body.Bytes())
	s2 := mustDecodeJSON[training.ClassSessionItem](t, e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1ID+"/sessions", tokT1, map[string]any{
		"title": "S2", "startsAt": base.Add(2 * time.Hour), "endsAt": base.Add(3 * time.Hour),
	}).Body.Bytes())
	s3 := mustDecodeJSON[training.ClassSessionItem](t, e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls2ID+"/sessions", tokT2, map[string]any{
		"title": "S3", "startsAt": base.Add(4 * time.Hour), "endsAt": base.Add(5 * time.Hour),
	}).Body.Bytes())
	for _, tc := range []struct {
		sessID, tok, mark string
	}{
		{s1.ID, tokT1, "present"},
		{s2.ID, tokT1, "absent"},
	} {
		if rec := e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+tc.sessID+"/attendance", tc.tok, map[string]any{
			"marks": []map[string]any{{"accountId": dualStuID, "mark": tc.mark}},
		}); rec.Code != http.StatusOK {
			t.Fatalf("mark attendance %s: %d %s", tc.sessID, rec.Code, rec.Body.String())
		}
	}
	// Historical attendance in cls2 recorded before the student withdrew.
	if _, err := e.pool.Exec(ctx, `
		insert into app.attendance_records (session_id, student_id, status, note, recorded_by)
		values ($1, $2, 'present', '', $3)`, s3.ID, dualStuID, t2AccID); err != nil {
		t.Fatalf("seed historical cls2 attendance: %v", err)
	}

	// 1. AdminTrainingClass flags: pendingCount, isMine, canOperate for T1
	listRec := e.do(t, http.MethodGet, "/admin/v1/training/classes", tokT1, nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("T1 list classes: %d %s", listRec.Code, listRec.Body.String())
	}
	clsList := mustDecodeJSON[struct {
		Items []training.AdminTrainingClass `json:"items"`
	}](t, listRec.Body.Bytes())
	var saw1, saw2 bool
	for _, cl := range clsList.Items {
		if cl.ID == cls1ID {
			saw1 = true
			if cl.PendingCount != 1 || !cl.IsMine || !cl.CanOperate {
				t.Fatalf("cls1 flags for T1 mismatch: %+v", cl)
			}
		}
		if cl.ID == cls2ID {
			saw2 = true
			if cl.IsMine || cl.CanOperate {
				t.Fatalf("cls2 flags for T1 should be false: %+v", cl)
			}
		}
	}
	if !saw1 || !saw2 {
		t.Fatalf("expected both cls1 and cls2 in list")
	}

	// 2. Enrollment attendanceRate on BOTH list AND patch responses
	roster := mustDecodeJSON[struct {
		Items []training.TrainingEnrollmentItem `json:"items"`
	}](t, e.do(t, http.MethodGet, "/admin/v1/training/classes/"+cls1ID+"/enrollments", tokT1, nil).Body.Bytes())
	var foundDual bool
	for _, it := range roster.Items {
		if it.AccountID == dualStuID {
			foundDual = true
			if it.AttendanceRate == nil || *it.AttendanceRate != 0.5 {
				t.Fatalf("roster attendanceRate want 0.5, got %v", it.AttendanceRate)
			}
		}
	}
	if !foundDual {
		t.Fatalf("dual student missing from cls1 roster")
	}
	patchRec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls1ID+"/enrollments/"+dualStuID, tokT1, map[string]any{"note": "Checked"})
	if patchRec.Code != http.StatusOK {
		t.Fatalf("patch enrollment: %d %s", patchRec.Code, patchRec.Body.String())
	}
	patched := mustDecodeJSON[training.TrainingEnrollmentItem](t, patchRec.Body.Bytes())
	if patched.AttendanceRate == nil || *patched.AttendanceRate != 0.5 {
		t.Fatalf("patched enrollment attendanceRate want 0.5, got %v", patched.AttendanceRate)
	}

	// 3. RBAC & scope checks on new student endpoints
	for _, path := range []string{
		"/admin/v1/training/students/" + dualStuID,
		"/admin/v1/training/students/" + dualStuID + "/attendance",
	} {
		if rec := e.do(t, http.MethodGet, path, tokD2, nil); rec.Code != http.StatusForbidden {
			t.Fatalf("d2 manager GET %s: want 403, got %d", path, rec.Code)
		}
	}
	for _, badID := range []string{abroadStuID, uuid.NewString()} {
		for _, suffix := range []string{"", "/attendance"} {
			if rec := e.do(t, http.MethodGet, "/admin/v1/training/students/"+badID+suffix, tokAdmin, nil); rec.Code != http.StatusNotFound {
				t.Fatalf("GET non-training/missing %s%s: want 404, got %d", badID, suffix, rec.Code)
			}
		}
	}

	// Soft-deleted training student -> 404
	if _, err := e.pool.Exec(ctx, `update app.accounts set deleted_at = now() where id = $1`, dualStuID); err != nil {
		t.Fatalf("soft delete dual student: %v", err)
	}
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/students/"+dualStuID, tokAdmin, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("soft-deleted student detail: want 404, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/students/"+dualStuID+"/attendance", tokAdmin, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("soft-deleted student attendance: want 404, got %d", rec.Code)
	}
	if _, err := e.pool.Exec(ctx, `update app.accounts set deleted_at = null where id = $1`, dualStuID); err != nil {
		t.Fatalf("restore dual student: %v", err)
	}

	// 4. Dual-program student detail returns academy deal 3333 (NOT 7777), includes withdrawn cls2, per-class canOperate
	detRec := e.do(t, http.MethodGet, "/admin/v1/training/students/"+dualStuID, tokT1, nil)
	if detRec.Code != http.StatusOK {
		t.Fatalf("T1 GET student detail: %d %s", detRec.Code, detRec.Body.String())
	}
	det := mustDecodeJSON[training.AdminTrainingStudentDetail](t, detRec.Body.Bytes())
	if det.AcademyBitrixDealID == nil || *det.AcademyBitrixDealID != 3333 {
		t.Fatalf("want academyBitrixDealId=3333, got %v", det.AcademyBitrixDealID)
	}
	if len(det.Enrollments) != 2 {
		t.Fatalf("want 2 enrollments (active + withdrawn), got %d", len(det.Enrollments))
	}
	for _, en := range det.Enrollments {
		if en.ClassID == cls1ID && (!en.CanOperate || en.AttendanceRate == nil || *en.AttendanceRate != 0.5) {
			t.Fatalf("cls1 enrollment mismatch for T1: %+v", en)
		}
		if en.ClassID == cls2ID && (en.EnrollmentStatus != "withdrawn" || en.CanOperate) {
			t.Fatalf("cls2 enrollment mismatch for T1: %+v", en)
		}
	}
	// Viewer sees canOperate=false on both
	viewerDet := mustDecodeJSON[training.AdminTrainingStudentDetail](t, e.do(t, http.MethodGet, "/admin/v1/training/students/"+dualStuID, tokViewer, nil).Body.Bytes())
	for _, en := range viewerDet.Enrollments {
		if en.CanOperate {
			t.Fatalf("viewer should have canOperate=false, got true on %s", en.ClassID)
		}
	}

	// 5. Attendance classId filter scopes summary and items
	allAtt := mustDecodeJSON[training.TrainingAttendanceHistory](t, e.do(t, http.MethodGet, "/admin/v1/training/students/"+dualStuID+"/attendance", tokT1, nil).Body.Bytes())
	if allAtt.Summary.Total != 3 || len(allAtt.Items) != 3 {
		t.Fatalf("all attendance want 3, got summary=%+v items=%d", allAtt.Summary, len(allAtt.Items))
	}
	cls1Att := mustDecodeJSON[training.TrainingAttendanceHistory](t, e.do(t, http.MethodGet, "/admin/v1/training/students/"+dualStuID+"/attendance?classId="+cls1ID, tokT1, nil).Body.Bytes())
	if cls1Att.Summary.Total != 2 || len(cls1Att.Items) != 2 {
		t.Fatalf("cls1 attendance want 2, got summary=%+v items=%d", cls1Att.Summary, len(cls1Att.Items))
	}
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/students/"+dualStuID+"/attendance?classId=bad", tokT1, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid classId: want 400, got %d", rec.Code)
	}
}

func TestAdminSetStudentEligibility(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	_, t1AccID := e.seedTeacher(t, "Teacher Elig")
	viewerID, viewerEmail := e.seedTeamStaff(t, "viewer", "manager", []string{"surgalt"})
	d2ID, d2Email := e.seedTeamStaff(t, "consultant", "manager", []string{"d2mn"})

	tokMgr := e.token(t, mgrID, mgrEmail)
	tokT1 := e.token(t, t1AccID, "teacher-elig@test.local")
	tokViewer := e.token(t, viewerID, viewerEmail)
	tokD2 := e.token(t, d2ID, d2Email)

	c1ID, _ := e.seedCourseWithSteps(t, "EL1-"+uuid.NewString()[:6], "Level 1", []string{"Step 1"})
	c2ID, _ := e.seedCourseWithSteps(t, "EL2-"+uuid.NewString()[:6], "Level 2", []string{"Step 1"})

	// Non-training student returns 404
	abroadStuID, _ := e.seedStudent(t, "Abroad", "Elig")
	if _, err := e.pool.Exec(ctx, `delete from app.student_programs where student_id = $1`, abroadStuID); err != nil {
		t.Fatalf("clear abroad programs: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `
		insert into app.student_programs (student_id, group_id, bitrix_deal_id, status)
		values ($1, 'higher', 9002, 'active')`, abroadStuID); err != nil {
		t.Fatalf("insert abroad program: %v", err)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/students/"+abroadStuID+"/eligibility", tokMgr, map[string]any{"courseId": c1ID}); rec.Code != http.StatusNotFound {
		t.Fatalf("non-training student eligibility: want 404, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Seed training student with exam_passed source AND an open requested assessment
	stuID, _ := e.seedStudent(t, "Move", "Level")
	if _, err := e.pool.Exec(ctx, `
		update app.students set eligible_course_id = $2, eligibility_source = 'exam_passed' where account_id = $1`, stuID, c1ID); err != nil {
		t.Fatalf("set initial eligibility: %v", err)
	}
	var assessID string
	if err := e.pool.QueryRow(ctx, `
		insert into app.placement_assessments (student_id, format, status, note)
		values ($1, 'online', 'requested', 'Waiting') returning id`, stuID).Scan(&assessID); err != nil {
		t.Fatalf("seed open assessment: %v", err)
	}

	// Teachers cannot move an already-placed student or clear eligibility (403); viewers and non-surgalt managers are always blocked (403).
	for _, tc := range []struct {
		name, tok string
		body      map[string]any
	}{
		{"teacher move placed", tokT1, map[string]any{"courseId": c2ID}},
		{"teacher clear level", tokT1, map[string]any{"courseId": nil}},
		{"viewer", tokViewer, map[string]any{"courseId": c2ID}},
		{"d2 manager", tokD2, map[string]any{"courseId": c2ID}},
	} {
		if rec := e.do(t, http.MethodPatch, "/admin/v1/training/students/"+stuID+"/eligibility", tc.tok, tc.body); rec.Code != http.StatusForbidden {
			t.Fatalf("%s PATCH eligibility: want 403, got %d (%s)", tc.name, rec.Code, rec.Body.String())
		}
	}

	// Teacher CAN set the initial level of an unplaced student (with open assessment -> source 'assessment').
	unplacedID, _ := e.seedStudent(t, "Unplaced", "One")
	var unplacedAssessID string
	if err := e.pool.QueryRow(ctx, `
		insert into app.placement_assessments (student_id, format, status, note)
		values ($1, 'in_person', 'requested', 'First visit') returning id`, unplacedID).Scan(&unplacedAssessID); err != nil {
		t.Fatalf("seed unplaced assessment: %v", err)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/students/"+unplacedID+"/eligibility", tokT1, map[string]any{"courseId": c1ID}); rec.Code != http.StatusOK {
		t.Fatalf("teacher initial placement: want 200, got %d (%s)", rec.Code, rec.Body.String())
	} else {
		got := mustDecodeJSON[training.TrainingEligibility](t, rec.Body.Bytes())
		if got.EligibleCourseID == nil || *got.EligibleCourseID != c1ID || got.Source == nil || *got.Source != "assessment" {
			t.Fatalf("unexpected teacher initial placement: %+v", got)
		}
	}
	// Once placed, the teacher can no longer move that student (403).
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/students/"+unplacedID+"/eligibility", tokT1, map[string]any{"courseId": c2ID}); rec.Code != http.StatusForbidden {
		t.Fatalf("teacher moving newly placed student: want 403, got %d", rec.Code)
	}

	// Viewer can read GET /admin/v1/training/students.
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/students?limit=200", tokViewer, nil); rec.Code != http.StatusOK {
		t.Fatalf("viewer GET students: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Manager sees placed + unplaced, teacher (without enrollment in c1/c2) only sees unplaced on levels list.
	brandNewID, _ := e.seedStudent(t, "Fresh", "Unplaced")
	tList := mustDecodeJSON[struct {
		Items []training.TrainingStudentOption `json:"items"`
	}](t, e.do(t, http.MethodGet, "/admin/v1/training/students?limit=200", tokT1, nil).Body.Bytes())
	var sawBrandNew, sawAlreadyPlaced bool
	for _, it := range tList.Items {
		if it.AccountID == brandNewID {
			sawBrandNew = true
		}
		if it.AccountID == stuID {
			sawAlreadyPlaced = true
		}
	}
	if !sawBrandNew || sawAlreadyPlaced {
		t.Fatalf("teacher levels list mismatch: sawBrandNew=%v sawAlreadyPlaced=%v", sawBrandNew, sawAlreadyPlaced)
	}

	// Missing courseId key returns 400
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/students/"+stuID+"/eligibility", tokMgr, map[string]any{"note": "missing"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing courseId: want 400, got %d", rec.Code)
	}

	// Manager moves freely from c1 (exam_passed) to c2 -> staff_override + auto-completes open assessment
	rec := e.do(t, http.MethodPatch, "/admin/v1/training/students/"+stuID+"/eligibility", tokMgr, map[string]any{
		"courseId": c2ID,
		"note":     "Placed directly",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("manager PATCH eligibility: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	elig := mustDecodeJSON[training.TrainingEligibility](t, rec.Body.Bytes())
	if elig.EligibleCourseID == nil || *elig.EligibleCourseID != c2ID || elig.Source == nil || *elig.Source != "staff_override" {
		t.Fatalf("unexpected eligibility after move: %+v", elig)
	}

	var assessStatus string
	var placedCourse *string
	if err := e.pool.QueryRow(ctx, `select status, placed_course_id from app.placement_assessments where id = $1`, assessID).Scan(&assessStatus, &placedCourse); err != nil {
		t.Fatalf("query assessment: %v", err)
	}
	if assessStatus != "completed" || placedCourse == nil || *placedCourse != c2ID {
		t.Fatalf("expected open assessment auto-completed to %s, got status=%s placed=%v", c2ID, assessStatus, placedCourse)
	}

	// Empty string and unknown JSON fields must return 400 (never silently clear eligibility)
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/students/"+stuID+"/eligibility", tokMgr, map[string]any{"courseId": ""}); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty string courseId: want 400, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/students/"+stuID+"/eligibility", tokMgr, map[string]any{"courseId": nil, "extra": 1}); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field: want 400, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Clearing eligibility with null succeeds
	clearRec := e.do(t, http.MethodPatch, "/admin/v1/training/students/"+stuID+"/eligibility", tokMgr, map[string]any{"courseId": nil})
	if clearRec.Code != http.StatusOK {
		t.Fatalf("clear eligibility: want 200, got %d (%s)", clearRec.Code, clearRec.Body.String())
	}
	cleared := mustDecodeJSON[training.TrainingEligibility](t, clearRec.Body.Bytes())
	if cleared.EligibleCourseID != nil || cleared.Source != nil {
		t.Fatalf("expected cleared eligibility, got %+v", cleared)
	}
}

func TestAdminEnrollStudentOverrideEligibility(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	t1ID, t1AccID := e.seedTeacher(t, "Teacher Override")
	tokMgr := e.token(t, mgrID, mgrEmail)
	tokT1 := e.token(t, t1AccID, "teacher-override@test.local")

	c1ID, _ := e.seedCourseWithSteps(t, "OV1-"+uuid.NewString()[:6], "Level 1", []string{"Step 1"})
	c2ID, _ := e.seedCourseWithSteps(t, "OV2-"+uuid.NewString()[:6], "Level 2", []string{"Step 1"})

	cls1 := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+c1ID+"/classes", tokMgr, map[string]any{
		"name": "OV Class 1", "teacherId": t1ID, "seats": 10, "status": "open",
	}).Body.Bytes())
	cls2 := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+c2ID+"/classes", tokMgr, map[string]any{
		"name": "OV Class 2", "teacherId": t1ID, "seats": 10, "status": "open",
	}).Body.Bytes())

	// 1. Default (overrideEligibility omitted) on unplaced student by manager -> 403 assessment_required.
	unplacedMgrID, _ := e.seedStudent(t, "Unplaced", "Mgr")
	rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1.ID+"/enrollments", tokMgr, map[string]any{
		"studentId": unplacedMgrID,
	})
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "assessment_required") {
		t.Fatalf("default unplaced enroll: want 403 assessment_required, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 2. Teacher cannot enroll directly (403); manager override on unplaced student -> 201 and auto-completes assessment.
	unplacedTeacherID, _ := e.seedStudent(t, "Unplaced", "Teacher")
	var openAssessID string
	if err := e.pool.QueryRow(ctx, `
		insert into app.placement_assessments (student_id, format, status, note)
		values ($1, 'online', 'requested', 'Open') returning id`, unplacedTeacherID).Scan(&openAssessID); err != nil {
		t.Fatalf("seed open assessment: %v", err)
	}
	rec = e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1.ID+"/enrollments", tokT1, map[string]any{
		"studentId":           unplacedTeacherID,
		"status":              "active",
		"overrideEligibility": true,
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("teacher enroll unplaced: want 403, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 3. Teacher cannot enroll student placed at a DIFFERENT level (403).
	otherLevelID, _ := e.seedStudent(t, "Other", "Level")
	e.placeStudent(t, otherLevelID, c1ID)
	rec = e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls2.ID+"/enrollments", tokT1, map[string]any{
		"studentId":           otherLevelID,
		"status":              "active",
		"overrideEligibility": true,
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("teacher override other level: want 403, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 4. Manager with overrideEligibility: true on student placed at a DIFFERENT level -> 201, staff_override.
	var gotCourse, gotSource *string
	rec = e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls2.ID+"/enrollments", tokMgr, map[string]any{
		"studentId":           otherLevelID,
		"status":              "active",
		"overrideEligibility": true,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("manager override other level: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	if err := e.pool.QueryRow(ctx, `select eligible_course_id, eligibility_source from app.students where account_id = $1`, otherLevelID).Scan(&gotCourse, &gotSource); err != nil {
		t.Fatalf("query otherLevel eligibility: %v", err)
	}
	if gotCourse == nil || *gotCourse != c2ID || gotSource == nil || *gotSource != "staff_override" {
		t.Fatalf("manager override other level eligibility: want (%s, staff_override), got (%v, %v)", c2ID, gotCourse, gotSource)
	}

	// 5. Manager with overrideEligibility: true on unplaced student -> 201, staff_override.
	rec = e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1.ID+"/enrollments", tokMgr, map[string]any{
		"studentId":           unplacedMgrID,
		"status":              "active",
		"overrideEligibility": true,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("manager override unplaced: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	if err := e.pool.QueryRow(ctx, `select eligible_course_id, eligibility_source from app.students where account_id = $1`, unplacedMgrID).Scan(&gotCourse, &gotSource); err != nil {
		t.Fatalf("query unplacedMgr eligibility: %v", err)
	}
	if gotCourse == nil || *gotCourse != c1ID || gotSource == nil || *gotSource != "staff_override" {
		t.Fatalf("manager override unplaced eligibility: want (%s, staff_override), got (%v, %v)", c1ID, gotCourse, gotSource)
	}

	// 6. Manager with overrideEligibility: true on student already enrolled in another class -> 409 active_enrollment_exists
	//    and does NOT mutate the student's eligible_course_id.
	rec = e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls2.ID+"/enrollments", tokMgr, map[string]any{
		"studentId":           unplacedMgrID,
		"status":              "active",
		"overrideEligibility": true,
	})
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "active_enrollment_exists") {
		t.Fatalf("manager override already enrolled: want 409 active_enrollment_exists, got %d (%s)", rec.Code, rec.Body.String())
	}
	if err := e.pool.QueryRow(ctx, `select eligible_course_id, eligibility_source from app.students where account_id = $1`, unplacedMgrID).Scan(&gotCourse, &gotSource); err != nil {
		t.Fatalf("query unplacedMgr eligibility after conflict: %v", err)
	}
	if gotCourse == nil || *gotCourse != c1ID {
		t.Fatalf("expected eligible_course_id unchanged (%s) after 409, got %v", c1ID, gotCourse)
	}

	// 7. Study-abroad-only (D2/D4) student with overrideEligibility: true must return 404 (no PII leak or academy program creation).
	abroadID := uuid.NewString()
	abroadEmail := "abroad-" + abroadID[:8] + "@test.local"
	if _, err := e.pool.Exec(ctx, `insert into app.accounts (id, kind, email) values ($1, 'student', $2)`, abroadID, abroadEmail); err != nil {
		t.Fatalf("insert abroad account: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `insert into app.students (account_id, first_name, last_name, group_id) values ($1, 'Abroad', 'Only', 'language')`, abroadID); err != nil {
		t.Fatalf("insert abroad student: %v", err)
	}
	rec = e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1.ID+"/enrollments", tokMgr, map[string]any{
		"studentId":           abroadID,
		"status":              "active",
		"overrideEligibility": true,
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("overrideEligibility on D2/D4 student: want 404, got %d (%s)", rec.Code, rec.Body.String())
	}
	var abroadPrograms int
	if err := e.pool.QueryRow(ctx, `select count(*) from app.student_programs where student_id = $1 and group_id = 'academy'`, abroadID).Scan(&abroadPrograms); err != nil {
		t.Fatalf("count abroad academy programs: %v", err)
	}
	if abroadPrograms != 0 {
		t.Fatalf("expected 0 academy programs for abroad student, got %d", abroadPrograms)
	}
}

func TestAdminListSessionsAndEnrichedStudents(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	t1ID, t1AccID := e.seedTeacher(t, "Teacher One")
	t2ID, t2AccID := e.seedTeacher(t, "Teacher Two")
	viewerID, viewerEmail := e.seedTeamStaff(t, "viewer", "manager", []string{"surgalt"})
	acctID, acctEmail := e.seedTeamStaff(t, "consultant", "accountant", []string{"surgalt"})
	d2ID, d2Email := e.seedTeamStaff(t, "consultant", "staff", []string{"d2"})

	tokMgr := e.token(t, mgrID, mgrEmail)
	tokT1 := e.token(t, t1AccID, "teacher-one@test.local")
	tokT2 := e.token(t, t2AccID, "teacher-two@test.local")
	tokViewer := e.token(t, viewerID, viewerEmail)
	tokAcct := e.token(t, acctID, acctEmail)
	tokD2 := e.token(t, d2ID, d2Email)

	c1ID, stepIDs := e.seedCourseWithSteps(t, "SESS1-"+uuid.NewString()[:6], "Level 1", []string{"Ch 1", "Ch 2"})
	cls1 := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+c1ID+"/classes", tokMgr, map[string]any{
		"name": "Morning T1", "teacherId": t1ID, "seats": 10, "status": "in_progress",
	}).Body.Bytes())
	cls2 := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+c1ID+"/classes", tokMgr, map[string]any{
		"name": "Evening T2", "teacherId": t2ID, "seats": 10, "status": "open",
	}).Body.Bytes())

	// Enroll a student into cls1 and mark step 1 done.
	stuID, _ := e.seedStudent(t, "Enriched", "Student")
	e.placeStudent(t, stuID, c1ID)
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1.ID+"/enrollments", tokMgr, map[string]any{"studentId": stuID, "status": "active"}); rec.Code != http.StatusCreated {
		t.Fatalf("enroll stu: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls1.ID+"/students/"+stuID+"/progress", tokMgr, map[string]any{"lastCompletedStepId": stepIDs[0]}); rec.Code != http.StatusOK {
		t.Fatalf("patch progress: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Past unmarked session in cls1, past marked session in cls1, future session in cls2.
	pastStart := time.Now().UTC().Add(-48 * time.Hour).Truncate(time.Minute)
	pastEnd := pastStart.Add(2 * time.Hour)
	pastMarkedStart := time.Now().UTC().Add(-24 * time.Hour).Truncate(time.Minute)
	pastMarkedEnd := pastMarkedStart.Add(2 * time.Hour)
	futureStart := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Minute)
	futureEnd := futureStart.Add(2 * time.Hour)

	sUnmarked := mustDecodeJSON[training.ClassSessionItem](t, e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1.ID+"/sessions", tokMgr, map[string]any{
		"title": "Past Unmarked", "startsAt": pastStart, "endsAt": pastEnd,
	}).Body.Bytes())
	sMarked := mustDecodeJSON[training.ClassSessionItem](t, e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1.ID+"/sessions", tokMgr, map[string]any{
		"title": "Past Marked", "startsAt": pastMarkedStart, "endsAt": pastMarkedEnd,
	}).Body.Bytes())
	_ = mustDecodeJSON[training.ClassSessionItem](t, e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls2.ID+"/sessions", tokMgr, map[string]any{
		"title": "Future T2", "startsAt": futureStart, "endsAt": futureEnd,
	}).Body.Bytes())

	// Mark stu present on sMarked.
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+sMarked.ID+"/attendance", tokT1, map[string]any{
		"marks": []map[string]any{{"accountId": stuID, "mark": "present"}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("mark attendance: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Invalid UUID returns 400.
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/sessions?courseId=not-a-uuid", tokMgr, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid courseId: want 400, got %d", rec.Code)
	}

	// Unmarked filter returns only sUnmarked.
	unmarked := mustDecodeJSON[struct {
		Items []training.AdminTrainingSession `json:"items"`
	}](t, e.do(t, http.MethodGet, "/admin/v1/training/sessions?unmarked=1", tokMgr, nil).Body.Bytes())
	var sawUnmarked bool
	for _, s := range unmarked.Items {
		if s.ID == sUnmarked.ID {
			sawUnmarked = true
			if s.ActiveStudentsCount != 1 || s.AttendanceCount != 0 {
				t.Fatalf("unexpected counts on unmarked session: %+v", s)
			}
		}
		if s.ID == sMarked.ID {
			t.Fatalf("marked session should not appear in unmarked=1")
		}
	}
	if !sawUnmarked {
		t.Fatalf("expected sUnmarked in unmarked=1 response")
	}

	// Teacher mine=1 sees cls1 sessions with isMine=true, canOperate=true, and not cls2.
	t1Mine := mustDecodeJSON[struct {
		Items []training.AdminTrainingSession `json:"items"`
	}](t, e.do(t, http.MethodGet, "/admin/v1/training/sessions?mine=1", tokT1, nil).Body.Bytes())
	if len(t1Mine.Items) != 2 {
		t.Fatalf("t1 mine=1 want 2 sessions, got %d", len(t1Mine.Items))
	}
	for _, s := range t1Mine.Items {
		if !s.IsMine || !s.CanOperate || s.ClassID != cls1.ID {
			t.Fatalf("unexpected t1 session: %+v", s)
		}
	}

	// Viewer gets 200 with canOperate=false.
	vList := mustDecodeJSON[struct {
		Items []training.AdminTrainingSession `json:"items"`
	}](t, e.do(t, http.MethodGet, "/admin/v1/training/sessions?classId="+cls1.ID, tokViewer, nil).Body.Bytes())
	if len(vList.Items) != 2 || vList.Items[0].CanOperate {
		t.Fatalf("viewer sessions want 2 with canOperate=false, got %+v", vList.Items)
	}

	// Classes endpoint exposes unmarkedSessionCount=1 on cls1 and 0 on cls2.
	classes := mustDecodeJSON[struct {
		Items []training.AdminTrainingClass `json:"items"`
	}](t, e.do(t, http.MethodGet, "/admin/v1/training/classes", tokMgr, nil).Body.Bytes())
	var sawCls1 bool
	for _, cl := range classes.Items {
		if cl.ID == cls1.ID {
			sawCls1 = true
			if cl.UnmarkedSessionCount != 1 {
				t.Fatalf("cls1 unmarkedSessionCount want 1, got %d", cl.UnmarkedSessionCount)
			}
		}
		if cl.ID == cls2.ID && cl.UnmarkedSessionCount != 0 {
			t.Fatalf("cls2 unmarkedSessionCount want 0, got %d", cl.UnmarkedSessionCount)
		}
	}
	if !sawCls1 {
		t.Fatalf("cls1 missing from classes list")
	}

	// Date bound filter (from/to ULAT YYYY-MM-DD) returns future session.
	futureDay := futureStart.In(time.FixedZone("ULAT", 8*3600)).Format("2006-01-02")
	byDate := mustDecodeJSON[struct {
		Items []training.AdminTrainingSession `json:"items"`
	}](t, e.do(t, http.MethodGet, "/admin/v1/training/sessions?courseId="+c1ID+"&from="+futureDay+"&to="+futureDay, tokMgr, nil).Body.Bytes())
	if len(byDate.Items) != 1 || byDate.Items[0].ClassID != cls2.ID {
		t.Fatalf("date filter want only cls2 future session, got %+v", byDate.Items)
	}

	// Enriched students list returns enrollment, rate, contract, teacher, progress.
	students := mustDecodeJSON[struct {
		Items []training.TrainingStudentOption `json:"items"`
	}](t, e.do(t, http.MethodGet, "/admin/v1/training/students?limit=200", tokMgr, nil).Body.Bytes())
	var found *training.TrainingStudentOption
	for i := range students.Items {
		if students.Items[i].AccountID == stuID {
			found = &students.Items[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("expected stuID in enriched students list")
	}
	if found.EnrollmentStatus == nil || *found.EnrollmentStatus != "active" {
		t.Fatalf("want enrollmentStatus=active, got %v", found.EnrollmentStatus)
	}
	if found.AttendanceRate == nil || *found.AttendanceRate != 1 {
		t.Fatalf("want attendanceRate=1, got %v", found.AttendanceRate)
	}
	if found.ContractStatus == nil || *found.ContractStatus != "unsigned" {
		t.Fatalf("want contractStatus=unsigned, got %v", found.ContractStatus)
	}
	if found.TeacherName == nil || *found.TeacherName != "Teacher One" {
		t.Fatalf("want teacherName='Teacher One', got %v", found.TeacherName)
	}
	if found.CompletedSteps != 1 || found.TotalSteps != 2 {
		t.Fatalf("want completedSteps=1 totalSteps=2, got %d/%d", found.CompletedSteps, found.TotalSteps)
	}

	// Non-surgalt staff gets 403 on GET /sessions.
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/sessions", tokD2, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("d2 GET /sessions: want 403, got %d", rec.Code)
	}

	// Viewer and accountant see placed students in GET /students (no forced mineOnly).
	for _, tc := range []struct {
		name string
		tok  string
	}{{"viewer", tokViewer}, {"accountant", tokAcct}} {
		list := mustDecodeJSON[struct {
			Items []training.TrainingStudentOption `json:"items"`
		}](t, e.do(t, http.MethodGet, "/admin/v1/training/students?limit=200", tc.tok, nil).Body.Bytes())
		var saw bool
		for _, it := range list.Items {
			if it.AccountID == stuID {
				saw = true
				break
			}
		}
		if !saw {
			t.Fatalf("%s did not see placed student %s in GET /students", tc.name, stuID)
		}
	}

	// Substitute teacher assigned to a session on cls1 sees canOperate=true and can save attendance.
	subStart := time.Now().UTC().Add(-72 * time.Hour).Truncate(time.Minute)
	subSess := mustDecodeJSON[training.ClassSessionItem](t, e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1.ID+"/sessions", tokMgr, map[string]any{
		"title": "Sub Session", "teacherId": t2ID, "startsAt": subStart, "endsAt": subStart.Add(time.Hour),
	}).Body.Bytes())
	t2Mine := mustDecodeJSON[struct {
		Items []training.AdminTrainingSession `json:"items"`
	}](t, e.do(t, http.MethodGet, "/admin/v1/training/sessions?mine=1", tokT2, nil).Body.Bytes())
	var sawSub bool
	for _, s := range t2Mine.Items {
		if s.ID == subSess.ID {
			sawSub = true
			if !s.IsMine || !s.CanOperate {
				t.Fatalf("substitute session should have isMine=true, canOperate=true: %+v", s)
			}
		}
	}
	if !sawSub {
		t.Fatalf("substitute teacher did not see sub session in mine=1")
	}
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+subSess.ID+"/attendance", tokT2, map[string]any{
		"marks": []map[string]any{{"accountId": stuID, "mark": "present"}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("substitute teacher PUT attendance: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Empty class and cancelled class with past sessions do NOT appear in unmarked=1 or unmarkedSessionCount.
	emptyCls := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+c1ID+"/classes", tokMgr, map[string]any{
		"name": "Empty Cohort", "teacherId": t1ID, "seats": 10, "status": "open",
	}).Body.Bytes())
	emptySess := mustDecodeJSON[training.ClassSessionItem](t, e.do(t, http.MethodPost, "/admin/v1/training/classes/"+emptyCls.ID+"/sessions", tokMgr, map[string]any{
		"title": "Empty Past", "startsAt": pastStart, "endsAt": pastEnd,
	}).Body.Bytes())
	unmarkedAfter := mustDecodeJSON[struct {
		Items []training.AdminTrainingSession `json:"items"`
	}](t, e.do(t, http.MethodGet, "/admin/v1/training/sessions?unmarked=1", tokMgr, nil).Body.Bytes())
	for _, s := range unmarkedAfter.Items {
		if s.ID == emptySess.ID {
			t.Fatalf("empty class session should not appear in unmarked=1")
		}
	}
	cancelledCls := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+c1ID+"/classes", tokMgr, map[string]any{
		"name": "Cancelled Cohort", "teacherId": t1ID, "seats": 10, "status": "open",
	}).Body.Bytes())
	cancelStuID, _ := e.seedStudent(t, "Cancel", "Stu")
	e.placeStudent(t, cancelStuID, c1ID)
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cancelledCls.ID+"/enrollments", tokMgr, map[string]any{"studentId": cancelStuID, "status": "active"}); rec.Code != http.StatusCreated {
		t.Fatalf("enroll cancelStu: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	cancelSess := mustDecodeJSON[training.ClassSessionItem](t, e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cancelledCls.ID+"/sessions", tokMgr, map[string]any{
		"title": "Cancelled Past", "startsAt": pastStart, "endsAt": pastEnd,
	}).Body.Bytes())
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cancelledCls.ID, tokMgr, map[string]any{"status": "cancelled"}); rec.Code != http.StatusOK {
		t.Fatalf("cancel class: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	unmarkedAfterCancel := mustDecodeJSON[struct {
		Items []training.AdminTrainingSession `json:"items"`
	}](t, e.do(t, http.MethodGet, "/admin/v1/training/sessions?unmarked=1", tokMgr, nil).Body.Bytes())
	for _, s := range unmarkedAfterCancel.Items {
		if s.ID == cancelSess.ID {
			t.Fatalf("cancelled class session should not appear in unmarked=1")
		}
	}
	// Open (not yet started) class with an active student and past session must NOT appear in unmarked=1 or unmarkedSessionCount.
	openCls := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+c1ID+"/classes", tokMgr, map[string]any{
		"name": "Pre-Start Cohort", "teacherId": t1ID, "seats": 10, "status": "open",
	}).Body.Bytes())
	openStuID, _ := e.seedStudent(t, "Open", "Stu")
	e.placeStudent(t, openStuID, c1ID)
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+openCls.ID+"/enrollments", tokMgr, map[string]any{"studentId": openStuID, "status": "active"}); rec.Code != http.StatusCreated {
		t.Fatalf("enroll openStu: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	openSess := mustDecodeJSON[training.ClassSessionItem](t, e.do(t, http.MethodPost, "/admin/v1/training/classes/"+openCls.ID+"/sessions", tokMgr, map[string]any{
		"title": "Pre-Start Past", "startsAt": pastStart, "endsAt": pastEnd,
	}).Body.Bytes())
	unmarkedAfterOpen := mustDecodeJSON[struct {
		Items []training.AdminTrainingSession `json:"items"`
	}](t, e.do(t, http.MethodGet, "/admin/v1/training/sessions?unmarked=1", tokMgr, nil).Body.Bytes())
	for _, s := range unmarkedAfterOpen.Items {
		if s.ID == openSess.ID {
			t.Fatalf("open (not started) class session should not appear in unmarked=1")
		}
	}
	classesAfter := mustDecodeJSON[struct {
		Items []training.AdminTrainingClass `json:"items"`
	}](t, e.do(t, http.MethodGet, "/admin/v1/training/classes", tokMgr, nil).Body.Bytes())
	for _, cl := range classesAfter.Items {
		if (cl.ID == emptyCls.ID || cl.ID == cancelledCls.ID || cl.ID == openCls.ID) && cl.UnmarkedSessionCount != 0 {
			t.Fatalf("expected 0 unmarkedSessionCount on %s, got %d", cl.Name, cl.UnmarkedSessionCount)
		}
	}
	_ = ctx
}

func TestAdminClassAttendanceMatrix(t *testing.T) {
	e := openTestEnv(t)

	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	t1ID, _ := e.seedTeacher(t, "Teacher Matrix")
	viewerID, viewerEmail := e.seedTeamStaff(t, "viewer", "manager", []string{"surgalt"})
	d2ID, d2Email := e.seedTeamStaff(t, "consultant", "staff", []string{"d2"})
	tokMgr := e.token(t, mgrID, mgrEmail)
	tokViewer := e.token(t, viewerID, viewerEmail)
	tokD2 := e.token(t, d2ID, d2Email)

	cID, _ := e.seedCourseWithSteps(t, "MX-"+uuid.NewString()[:6], "Matrix Level", []string{"S1"})
	cls := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+cID+"/classes", tokMgr, map[string]any{
		"name": "Matrix Cohort", "teacherId": t1ID, "seats": 10, "status": "in_progress",
	}).Body.Bytes())

	sA, _ := e.seedStudent(t, "Alice", "Streak")
	sB, _ := e.seedStudent(t, "Bob", "Present")
	e.placeStudent(t, sA, cID)
	e.placeStudent(t, sB, cID)
	for _, sid := range []string{sA, sB} {
		if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls.ID+"/enrollments", tokMgr, map[string]any{"studentId": sid, "status": "active"}); rec.Code != http.StatusCreated {
			t.Fatalf("enroll %s: want 201, got %d (%s)", sid, rec.Code, rec.Body.String())
		}
	}

	base := time.Now().UTC().Add(-72 * time.Hour).Truncate(time.Minute)
	var sessIDs []string
	for i := 0; i < 3; i++ {
		st := base.Add(time.Duration(i*24) * time.Hour)
		s := mustDecodeJSON[training.ClassSessionItem](t, e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls.ID+"/sessions", tokMgr, map[string]any{
			"title": "Day " + string(rune('1'+i)), "startsAt": st, "endsAt": st.Add(time.Hour),
		}).Body.Bytes())
		sessIDs = append(sessIDs, s.ID)
	}

	// Day 1: Alice present, Bob absent. Day 2: Alice absent, Bob present. Day 3: Alice absent, Bob absent.
	// Wait -> test interrupted streak: Day 1 absent, Day 2 present, Day 3 absent for Bob => streak 1; Alice => 2.
	for i, marks := range [][]map[string]any{
		{{"accountId": sA, "mark": "present"}, {"accountId": sB, "mark": "absent"}},
		{{"accountId": sA, "mark": "absent"}, {"accountId": sB, "mark": "present"}},
		{{"accountId": sA, "mark": "absent"}, {"accountId": sB, "mark": "absent"}},
	} {
		if rec := e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+sessIDs[i]+"/attendance", tokMgr, map[string]any{"marks": marks}); rec.Code != http.StatusOK {
			t.Fatalf("mark day %d: want 200, got %d (%s)", i+1, rec.Code, rec.Body.String())
		}
	}

	// Missing class -> 404.
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/classes/"+uuid.NewString()+"/attendance-matrix", tokMgr, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("missing class matrix: want 404, got %d", rec.Code)
	}

	// Non-surgalt staff gets 403 on attendance matrix.
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/classes/"+cls.ID+"/attendance-matrix", tokD2, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("d2 matrix: want 403, got %d", rec.Code)
	}

	// Add 15 future sessions — matrix must still keep the 3 past sessions (and marks/streaks) plus earliest 9 future sessions.
	for i := 1; i <= 15; i++ {
		st := time.Now().UTC().Add(time.Duration(i*48) * time.Hour).Truncate(time.Minute)
		if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls.ID+"/sessions", tokMgr, map[string]any{
			"title": "Future " + string(rune('A'+i-1)), "startsAt": st, "endsAt": st.Add(time.Hour),
		}); rec.Code != http.StatusCreated {
			t.Fatalf("create future %d: want 201, got %d", i, rec.Code)
		}
	}

	// Viewer reads matrix -> 200, chronological sessions, accurate streaks.
	rec := e.do(t, http.MethodGet, "/admin/v1/training/classes/"+cls.ID+"/attendance-matrix", tokViewer, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("viewer matrix: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	mx := mustDecodeJSON[training.ClassAttendanceMatrix](t, rec.Body.Bytes())
	if len(mx.Sessions) != 12 || mx.Sessions[0].ID != sessIDs[0] || mx.Sessions[1].ID != sessIDs[1] || mx.Sessions[2].ID != sessIDs[2] {
		t.Fatalf("expected 3 past + 9 earliest future sessions (12 total), got %d sessions starting with %+v", len(mx.Sessions), mx.Sessions[:min(3, len(mx.Sessions))])
	}
	if len(mx.Students) != 2 {
		t.Fatalf("expected 2 students, got %d", len(mx.Students))
	}
	for _, st := range mx.Students {
		if st.AccountID == sA && st.ConsecutiveAbsences != 2 {
			t.Fatalf("Alice consecutiveAbsences want 2, got %d", st.ConsecutiveAbsences)
		}
		if st.AccountID == sB && st.ConsecutiveAbsences != 1 {
			t.Fatalf("Bob consecutiveAbsences want 1, got %d", st.ConsecutiveAbsences)
		}
	}
}

func TestTrainingCrmStudentFieldsAndBillingRBAC(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	tID, tAccID := e.seedTeacher(t, "CRM Teacher")
	var tEmail string
	if err := e.pool.QueryRow(ctx, `select email from app.accounts where id = $1`, tAccID).Scan(&tEmail); err != nil {
		t.Fatalf("teacher email: %v", err)
	}
	tokMgr := e.token(t, mgrID, mgrEmail)
	tokTeacher := e.token(t, tAccID, tEmail)

	cID, _ := e.seedCourseWithSteps(t, "CRM-"+uuid.NewString()[:6], "CRM Level", []string{"S1"})
	cls1ID := e.seedClass(t, cID, tID, "CRM Class 1", "in_progress", 10)
	cls2ID := e.seedClass(t, cID, tID, "CRM Class 2", "open", 10)
	cls3ID := e.seedClass(t, cID, tID, "CRM Class 3", "open", 10)

	// 1. Retake isolation: student fails cls1 (live signed contract with payment_reported_at),
	// then enrolls pending in cls2. cls2 must NOT leak cls1's payment_reported_at, and completedCycles == 1.
	retakeStu, _ := e.seedStudent(t, "Retake", "Student")
	e.placeStudent(t, retakeStu, cID)
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1ID+"/enrollments", tokMgr, map[string]any{
		"studentId": retakeStu, "status": "active",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("enroll cls1: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	if _, err := e.pool.Exec(ctx, `
		insert into app.student_contracts (student_id, training_class_id, template_version, title, body, body_sha256, signer_name, signature_svg, signed_at, payment_reported_at)
		values ($1, $2, 'draft-2026-12-training', 'Contract 1', '[]'::jsonb, repeat('b', 64), 'Retake Student', '<svg/>', now() - interval '10 days', now() - interval '9 days')`,
		retakeStu, cls1ID); err != nil {
		t.Fatalf("seed cls1 contract: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `update app.enrollments set contract_signed_at = now() - interval '10 days', paid_at = now() - interval '9 days' where class_id = $1 and student_id = $2`,
		cls1ID, retakeStu); err != nil {
		t.Fatalf("stamp cls1 signed/paid: %v", err)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls1ID+"/enrollments/"+retakeStu, tokMgr, map[string]any{
		"examResult": "failed",
	}); rec.Code != http.StatusOK {
		t.Fatalf("fail cls1: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls2ID+"/enrollments", tokMgr, map[string]any{
		"studentId": retakeStu, "status": "pending",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("enroll cls2 pending: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Teacher cannot call markPaid or markContracted -> 403.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls2ID+"/enrollments/"+retakeStu, tokTeacher, map[string]any{
		"markPaid": true,
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("teacher markPaid: want 403, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls2ID+"/enrollments/"+retakeStu, tokTeacher, map[string]any{
		"markContracted": true,
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("teacher markContracted: want 403, got %d (%s)", rec.Code, rec.Body.String())
	}

	// List students checks completedCycles=1 and paymentReportedAt=nil for pending retake cls2.
	rec := e.do(t, http.MethodGet, "/admin/v1/training/students?limit=200", tokMgr, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list students: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	list := mustDecodeJSON[struct {
		Items []training.TrainingStudentOption `json:"items"`
	}](t, rec.Body.Bytes())
	var gotRetake *training.TrainingStudentOption
	for i := range list.Items {
		if list.Items[i].AccountID == retakeStu {
			gotRetake = &list.Items[i]
		}
	}
	if gotRetake == nil {
		t.Fatalf("retake student missing from list")
	}
	if gotRetake.CompletedCycles != 1 {
		t.Fatalf("retake completedCycles: want 1, got %d", gotRetake.CompletedCycles)
	}
	if gotRetake.PaymentReportedAt != nil {
		t.Fatalf("retake pending cls2 leaked paymentReportedAt: %v", *gotRetake.PaymentReportedAt)
	}
	if gotRetake.EnrolledAt == nil || gotRetake.StageSince == nil {
		t.Fatalf("expected enrolledAt and stageSince on student option: %+v", gotRetake)
	}

	// Retake student activated with markContracted (no cls2 contract row) must NOT inherit failed cls1 paymentReportedAt.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls2ID+"/enrollments/"+retakeStu, tokMgr, map[string]any{
		"status": "active", "markContracted": true,
	}); rec.Code != http.StatusOK {
		t.Fatalf("activate retake cls2 with markContracted: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	retakeDet := mustDecodeJSON[training.AdminTrainingStudentDetail](t, e.do(t, http.MethodGet, "/admin/v1/training/students/"+retakeStu, tokMgr, nil).Body.Bytes())
	for _, en := range retakeDet.Enrollments {
		if en.ClassID == cls2ID && en.PaymentReportedAt != nil {
			t.Fatalf("active retake cls2 inherited failed cls1 paymentReportedAt: %v", *en.PaymentReportedAt)
		}
	}

	// 2. Transfer fallback: active signed student transferred to cls3 inherits paymentReportedAt on active cls3.
	txStu, _ := e.seedStudent(t, "Transfer", "Pay")
	e.placeStudent(t, txStu, cID)
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1ID+"/enrollments", tokMgr, map[string]any{
		"studentId": txStu, "status": "active",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("enroll txStu cls1: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	if _, err := e.pool.Exec(ctx, `
		insert into app.student_contracts (student_id, training_class_id, template_version, title, body, body_sha256, signer_name, signature_svg, signed_at, payment_reported_at)
		values ($1, $2, 'draft-2026-12-training', 'Contract TX', '[]'::jsonb, repeat('c', 64), 'Transfer Pay', '<svg/>', now() - interval '3 days', now() - interval '2 hours')`,
		txStu, cls1ID); err != nil {
		t.Fatalf("seed txStu contract: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `update app.enrollments set contract_signed_at = now() - interval '3 days' where class_id = $1 and student_id = $2`,
		cls1ID, txStu); err != nil {
		t.Fatalf("stamp txStu signed: %v", err)
	}
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1ID+"/enrollments/"+txStu+"/transfer", tokMgr, map[string]any{
		"targetClassId": cls3ID,
	}); rec.Code != http.StatusOK {
		t.Fatalf("transfer txStu: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	detRec := e.do(t, http.MethodGet, "/admin/v1/training/students/"+txStu, tokMgr, nil)
	if detRec.Code != http.StatusOK {
		t.Fatalf("detail txStu: want 200, got %d (%s)", detRec.Code, detRec.Body.String())
	}
	det := mustDecodeJSON[training.AdminTrainingStudentDetail](t, detRec.Body.Bytes())
	var activeCls3 *training.AdminStudentEnrollment
	for i := range det.Enrollments {
		if det.Enrollments[i].ClassID == cls3ID {
			activeCls3 = &det.Enrollments[i]
		}
	}
	if activeCls3 == nil || activeCls3.PaymentReportedAt == nil {
		t.Fatalf("transferred active enrollment cls3 should inherit paymentReportedAt, got %+v", det.Enrollments)
	}

	// Manager CAN call markPaid -> 200.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls3ID+"/enrollments/"+txStu, tokMgr, map[string]any{
		"markPaid": true,
	}); rec.Code != http.StatusOK {
		t.Fatalf("manager markPaid: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 3. Future scheduled_at on open assessment must NOT produce a future stageSince.
	assessStu, _ := e.seedStudent(t, "Assess", "Future")
	if _, err := e.pool.Exec(ctx, `insert into app.student_programs (student_id, group_id, status) values ($1, 'academy', 'active') on conflict do nothing`, assessStu); err != nil {
		t.Fatalf("add academy program: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `
		insert into app.placement_assessments (student_id, format, status, scheduled_at, created_at)
		values ($1, 'online', 'scheduled', now() + interval '5 days', now() - interval '2 days')`, assessStu); err != nil {
		t.Fatalf("seed future assessment: %v", err)
	}
	rec = e.do(t, http.MethodGet, "/admin/v1/training/students?limit=200", tokMgr, nil)
	list = mustDecodeJSON[struct {
		Items []training.TrainingStudentOption `json:"items"`
	}](t, rec.Body.Bytes())
	for _, it := range list.Items {
		if it.AccountID == assessStu {
			if it.StageSince == nil || it.StageSince.After(time.Now()) {
				t.Fatalf("future scheduled assessment produced invalid stageSince: %v", it.StageSince)
			}
		}
	}
}

func TestGraduatedFlagDistinguishesInactiveNextCourse(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	tokMgr := e.token(t, mgrID, mgrEmail)

	// Next course is inactive; passing cWithInactiveNext must NOT mark the student graduated.
	cInactiveNext := mustDecodeJSON[training.TrainingCourse](t, e.do(t, http.MethodPost, "/admin/v1/training/courses", tokMgr, map[string]any{
		"levelCode": "INACT-" + uuid.NewString()[:6],
		"title":     "Inactive Next Course",
		"active":    false,
	}).Body.Bytes())
	cWithInactiveNext := mustDecodeJSON[training.TrainingCourse](t, e.do(t, http.MethodPost, "/admin/v1/training/courses", tokMgr, map[string]any{
		"levelCode":    "PRE-" + uuid.NewString()[:6],
		"title":        "Course Before Inactive",
		"nextCourseId": cInactiveNext.ID,
	}).Body.Bytes())
	cTerminal := mustDecodeJSON[training.TrainingCourse](t, e.do(t, http.MethodPost, "/admin/v1/training/courses", tokMgr, map[string]any{
		"levelCode": "TERM-" + uuid.NewString()[:6],
		"title":     "Terminal Course",
	}).Body.Bytes())

	clsPre := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+cWithInactiveNext.ID+"/classes", tokMgr, map[string]any{
		"name": "Pre Cohort", "seats": 10, "status": "in_progress",
	}).Body.Bytes())
	clsTerm := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+cTerminal.ID+"/classes", tokMgr, map[string]any{
		"name": "Term Cohort", "seats": 10, "status": "in_progress",
	}).Body.Bytes())

	tag := "Grad" + uuid.NewString()[:6]
	stuPre, _ := e.seedStudent(t, tag+"Pre", "Next")
	stuTerm, _ := e.seedStudent(t, tag+"Term", "End")
	for _, tc := range []struct {
		stuID, courseID, classID string
	}{
		{stuPre, cWithInactiveNext.ID, clsPre.ID},
		{stuTerm, cTerminal.ID, clsTerm.ID},
	} {
		e.placeStudent(t, tc.stuID, tc.courseID)
		if _, err := e.pool.Exec(ctx, `insert into app.student_programs (student_id, group_id, status) values ($1, 'academy', 'active') on conflict do nothing`, tc.stuID); err != nil {
			t.Fatalf("add academy program: %v", err)
		}
		if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+tc.classID+"/enrollments", tokMgr, map[string]any{
			"studentId": tc.stuID, "status": "active",
		}); rec.Code != http.StatusCreated {
			t.Fatalf("enroll %s: want 201, got %d (%s)", tc.stuID, rec.Code, rec.Body.String())
		}
		if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+tc.classID+"/enrollments/"+tc.stuID, tokMgr, map[string]any{
			"examResult": "passed",
		}); rec.Code != http.StatusOK {
			t.Fatalf("pass %s: want 200, got %d (%s)", tc.stuID, rec.Code, rec.Body.String())
		}
	}

	// Verify list endpoint (scoped by unique tag so reused test DB rows never push them past page 1).
	listRec := e.do(t, http.MethodGet, "/admin/v1/training/students?limit=200&q="+tag, tokMgr, nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list students: want 200, got %d (%s)", listRec.Code, listRec.Body.String())
	}
	list := mustDecodeJSON[struct {
		Items []training.TrainingStudentOption `json:"items"`
	}](t, listRec.Body.Bytes())
	byID := map[string]training.TrainingStudentOption{}
	for _, it := range list.Items {
		byID[it.AccountID] = it
	}
	if byID[stuPre].Graduated {
		t.Fatalf("student whose next course is inactive must have graduated=false on list, got %+v", byID[stuPre])
	}
	if !byID[stuTerm].Graduated {
		t.Fatalf("student who passed terminal course must have graduated=true on list, got %+v", byID[stuTerm])
	}

	// Verify detail endpoint.
	preDet := mustDecodeJSON[training.AdminTrainingStudentDetail](t, e.do(t, http.MethodGet, "/admin/v1/training/students/"+stuPre, tokMgr, nil).Body.Bytes())
	termDet := mustDecodeJSON[training.AdminTrainingStudentDetail](t, e.do(t, http.MethodGet, "/admin/v1/training/students/"+stuTerm, tokMgr, nil).Body.Bytes())
	if preDet.Graduated {
		t.Fatalf("student whose next course is inactive must have graduated=false on detail")
	}
	if !termDet.Graduated {
		t.Fatalf("student who passed terminal course must have graduated=true on detail")
	}
}
