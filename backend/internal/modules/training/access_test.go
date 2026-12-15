package training_test

import (
	"context"
	"net/http"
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
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls.ID+"/enrollments/"+stuID, tokTeacher, map[string]any{"status": "active"}); rec.Code != http.StatusOK {
		t.Fatalf("teacher activate: want 200, got %d (%s)", rec.Code, rec.Body.String())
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

	// Paused enrollment CAN still update progress (200), then reactivate.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls.ID+"/enrollments/"+stuID, tokTeacher, map[string]any{"status": "paused"}); rec.Code != http.StatusOK {
		t.Fatalf("pause enrollment: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, progPath, tokTeacher, map[string]any{"lastCompletedStepId": detail.Steps[0].ID}); rec.Code != http.StatusOK {
		t.Fatalf("PATCH progress on paused enrollment: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls.ID+"/enrollments/"+stuID, tokTeacher, map[string]any{"status": "active"}); rec.Code != http.StatusOK {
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
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+classID+"/enrollments/"+stuID, tokTeacher, map[string]any{"status": "active"}); rec.Code != http.StatusOK {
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
