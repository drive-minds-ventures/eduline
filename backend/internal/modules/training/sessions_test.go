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

func TestCurriculumVersionIsolationAcrossClasses(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	teacherID, teacherAccID := e.seedTeacher(t, "Version Teacher")
	viewerID, viewerEmail := e.seedTeamStaff(t, "viewer", "manager", []string{"surgalt"})
	stuAID, stuAEmail := e.seedStudent(t, "Cohort", "Alpha")
	stuBID, stuBEmail := e.seedStudent(t, "Cohort", "Beta")
	guardID, guardEmail := e.seedAccount(t, "guardian")

	tokMgr := e.token(t, mgrID, mgrEmail)
	tokTeacher := e.token(t, teacherAccID, "teacher@test.local")
	tokViewer := e.token(t, viewerID, viewerEmail)
	tokStuA := e.token(t, stuAID, stuAEmail)
	tokStuB := e.token(t, stuBID, stuBEmail)
	tokGuard := e.token(t, guardID, guardEmail)

	// Link guardian to stuA to verify guardian view also respects class curriculum version.
	if _, err := e.pool.Exec(ctx, `
		insert into app.guardian_links (student_id, guardian_id, relation, full_name, phone, status, accepted_at)
		values ($1, $2, 'mother', 'Alpha Mom', '+97699112233', 'active', now())`, stuAID, guardID); err != nil {
		t.Fatalf("insert guardian link: %v", err)
	}

	// 1. Manager creates Course at v1 with 2 chapters.
	rec := e.do(t, http.MethodPost, "/admin/v1/training/courses", tokMgr, map[string]any{
		"levelCode": "VER-" + uuid.NewString()[:6],
		"title":     "Versioned Level",
		"steps": []map[string]string{
			{"title": "Old Ch 1", "description": "v1 desc 1"},
			{"title": "Old Ch 2", "description": "v1 desc 2"},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create course: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	course := mustDecodeJSON[training.TrainingCourse](t, rec.Body.Bytes())
	if course.CurriculumVersion != 1 || course.StepCount != 2 {
		t.Fatalf("want v1 & 2 steps, got v%d steps=%d", course.CurriculumVersion, course.StepCount)
	}

	// 2. Instantiate Class A while template is at v1.
	rec = e.do(t, http.MethodPost, "/admin/v1/training/courses/"+course.ID+"/classes", tokMgr, map[string]any{
		"name": "Cohort A (v1)", "teacherId": teacherID, "seats": 10, "status": "open",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create class A: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	classA := mustDecodeJSON[training.TrainingClass](t, rec.Body.Bytes())
	if classA.CurriculumVersion != 1 {
		t.Fatalf("classA curriculumVersion: want 1, got %d", classA.CurriculumVersion)
	}

	// 3. RBAC check: teacher and viewer cannot edit course template curriculum (403).
	stepsPayload := map[string]any{
		"steps": []map[string]string{
			{"title": "New Ch 1", "description": "v2 desc 1"},
			{"title": "New Ch 2", "description": "v2 desc 2"},
			{"title": "New Ch 3", "description": "v2 desc 3"},
		},
	}
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/courses/"+course.ID+"/steps", tokTeacher, stepsPayload); rec.Code != http.StatusForbidden {
		t.Fatalf("teacher PUT steps: want 403, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/courses/"+course.ID+"/steps", tokViewer, stepsPayload); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer PUT steps: want 403, got %d", rec.Code)
	}

	// Manager updates course template -> bumps to v2.
	rec = e.do(t, http.MethodPut, "/admin/v1/training/courses/"+course.ID+"/steps", tokMgr, stepsPayload)
	if rec.Code != http.StatusOK {
		t.Fatalf("manager PUT steps: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	v2Res := mustDecodeJSON[training.CourseStepsResult](t, rec.Body.Bytes())
	if v2Res.CurriculumVersion != 2 || len(v2Res.Steps) != 3 {
		t.Fatalf("expected v2 with 3 steps, got %+v", v2Res)
	}
	// Identical re-save must be a no-op (stays v2, does not bump to v3).
	rec = e.do(t, http.MethodPut, "/admin/v1/training/courses/"+course.ID+"/steps", tokMgr, stepsPayload)
	if rec.Code != http.StatusOK {
		t.Fatalf("idempotent PUT steps: want 200, got %d", rec.Code)
	}
	if noop := mustDecodeJSON[training.CourseStepsResult](t, rec.Body.Bytes()); noop.CurriculumVersion != 2 {
		t.Fatalf("expected identical save to stay v2, got v%d", noop.CurriculumVersion)
	}

	// 4. Instantiate Class B while template is at v2.
	rec = e.do(t, http.MethodPost, "/admin/v1/training/courses/"+course.ID+"/classes", tokMgr, map[string]any{
		"name": "Cohort B (v2)", "teacherId": teacherID, "seats": 10, "status": "open",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create class B: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	classB := mustDecodeJSON[training.TrainingClass](t, rec.Body.Bytes())
	if classB.CurriculumVersion != 2 {
		t.Fatalf("classB curriculumVersion: want 2, got %d", classB.CurriculumVersion)
	}

	// 5. Verify GET /admin/v1/training/classes/{id} returns frozen steps per class.
	rec = e.do(t, http.MethodGet, "/admin/v1/training/classes/"+classA.ID, tokTeacher, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET classA: want 200, got %d", rec.Code)
	}
	detailA := mustDecodeJSON[training.AdminTrainingClassDetail](t, rec.Body.Bytes())
	if detailA.CurriculumVersion != 1 || len(detailA.Steps) != 2 || detailA.Steps[0].Title != "Old Ch 1" {
		t.Fatalf("classA must stay pinned to v1 (Old Ch 1..2), got %+v", detailA)
	}

	rec = e.do(t, http.MethodGet, "/admin/v1/training/classes/"+classB.ID, tokTeacher, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET classB: want 200, got %d", rec.Code)
	}
	detailB := mustDecodeJSON[training.AdminTrainingClassDetail](t, rec.Body.Bytes())
	if detailB.CurriculumVersion != 2 || len(detailB.Steps) != 3 || detailB.Steps[0].Title != "New Ch 1" {
		t.Fatalf("classB must be pinned to v2 (New Ch 1..3), got %+v", detailB)
	}

	// 6. Enroll stuA into Class A (v1) and stuB into Class B (v2).
	e.placeStudent(t, stuAID, course.ID)
	e.placeStudent(t, stuBID, course.ID)
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+classA.ID+"/enrollments", tokMgr, map[string]any{"studentId": stuAID}); rec.Code != http.StatusCreated {
		t.Fatalf("enroll stuA: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+classB.ID+"/enrollments", tokMgr, map[string]any{"studentId": stuBID}); rec.Code != http.StatusCreated {
		t.Fatalf("enroll stuB: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Cross-version step update must be rejected (400): cannot assign a v2 step to a v1 class!
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+classA.ID+"/students/"+stuAID+"/progress", tokTeacher, map[string]any{
		"lastCompletedStepId": detailB.Steps[0].ID,
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("assigning v2 step on v1 class: want 400, got %d", rec.Code)
	}
	// Assigning v1 step 1 on Class A succeeds.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+classA.ID+"/students/"+stuAID+"/progress", tokTeacher, map[string]any{
		"lastCompletedStepId": detailA.Steps[0].ID,
	}); rec.Code != http.StatusOK {
		t.Fatalf("assigning v1 step on v1 class: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	// Assigning v2 step 2 on Class B succeeds.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+classB.ID+"/students/"+stuBID+"/progress", tokTeacher, map[string]any{
		"lastCompletedStepId": detailB.Steps[1].ID,
	}); rec.Code != http.StatusOK {
		t.Fatalf("assigning v2 step on v2 class: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Student A and their guardian must see v1 (2 steps, "Old Ch 1"), Student B must see v2 (3 steps, "New Ch 1").
	meA := mustDecodeJSON[training.TrainingMe](t, e.do(t, http.MethodGet, "/v1/training/me", tokStuA, nil).Body.Bytes())
	if len(meA.Progress) != 1 || meA.Progress[0].TotalSteps != 2 || meA.Progress[0].CompletedSteps != 1 || meA.Progress[0].Steps[0].Title != "Old Ch 1" {
		t.Fatalf("stuA must see v1 progress, got %+v", meA.Progress)
	}
	guardA := mustDecodeJSON[training.TrainingMe](t, e.do(t, http.MethodGet, "/v1/guardian/children/"+stuAID+"/training", tokGuard, nil).Body.Bytes())
	if len(guardA.Progress) != 1 || guardA.Progress[0].TotalSteps != 2 || guardA.Progress[0].Steps[0].Title != "Old Ch 1" {
		t.Fatalf("guardian of stuA must see v1 progress, got %+v", guardA.Progress)
	}
	meB := mustDecodeJSON[training.TrainingMe](t, e.do(t, http.MethodGet, "/v1/training/me", tokStuB, nil).Body.Bytes())
	if len(meB.Progress) != 1 || meB.Progress[0].TotalSteps != 3 || meB.Progress[0].CompletedSteps != 2 || meB.Progress[0].Steps[0].Title != "New Ch 1" {
		t.Fatalf("stuB must see v2 progress, got %+v", meB.Progress)
	}

	// Passing exam in Class A completes with v1's last step (NOT v2's!).
	rec = e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+classA.ID+"/enrollments/"+stuAID, tokTeacher, map[string]any{"examResult": "passed"})
	if rec.Code != http.StatusOK {
		t.Fatalf("pass stuA: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	passedEnroll := mustDecodeJSON[training.TrainingEnrollmentItem](t, rec.Body.Bytes())
	if passedEnroll.LastCompletedStepID == nil || *passedEnroll.LastCompletedStepID != detailA.Steps[1].ID {
		t.Fatalf("expected stuA pass to set v1 final step %s, got %v", detailA.Steps[1].ID, passedEnroll.LastCompletedStepID)
	}

	// Audit entry exists for course steps update.
	audits, err := audit.List(ctx, e.pool, audit.Filter{ActionPrefix: "training.course.steps.", Target: "training:course:" + course.ID})
	if err != nil || len(audits) != 1 {
		t.Fatalf("expected 1 training.course.steps.update audit log, got %d (err=%v)", len(audits), err)
	}
}

func TestClassSessionsCRUDAndRecurringGenerator(t *testing.T) {
	e := openTestEnv(t)

	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	_, teacherAccID := e.seedTeacher(t, "Session Teacher")
	viewerID, viewerEmail := e.seedTeamStaff(t, "viewer", "manager", []string{"surgalt"})
	stuID, _ := e.seedStudent(t, "Session", "Student")

	tokMgr := e.token(t, mgrID, mgrEmail)
	tokTeacher := e.token(t, teacherAccID, "teacher@test.local")
	tokViewer := e.token(t, viewerID, viewerEmail)

	courseID, _ := e.seedCourseWithSteps(t, "SES-"+uuid.NewString()[:6], "Session Level", []string{"Unit 1"})
	// Create a class WITHOUT a teacherId to test resolveTeacherForSession fallback!
	rec := e.do(t, http.MethodPost, "/admin/v1/training/courses/"+courseID+"/classes", tokMgr, map[string]any{
		"name": "No-Teacher Class", "seats": 10, "status": "open",
		"schedule": map[string]string{"location": "Room 404"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create class: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	cls := mustDecodeJSON[training.TrainingClass](t, rec.Body.Bytes())

	// 1. Generate 4 sessions on Mon/Wed/Sun (ISO 1,3,7) starting Monday 2027-01-04 at 18:30-20:30 ULAT (10:30-12:30 UTC).
	genBody := map[string]any{
		"startDate": "2027-01-04",
		"weekdays":  []int{1, 3, 7},
		"startTime": "18:30",
		"endTime":   "20:30",
		"count":     4,
	}
	// Viewer blocked (403).
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls.ID+"/sessions/generate", tokViewer, genBody); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer generate sessions: want 403, got %d", rec.Code)
	}
	rec = e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls.ID+"/sessions/generate", tokTeacher, genBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("teacher generate sessions: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	genRes := mustDecodeJSON[struct {
		Items   []training.ClassSessionItem `json:"items"`
		Created int                         `json:"created"`
		Skipped int                         `json:"skipped"`
	}](t, rec.Body.Bytes())
	if genRes.Created != 4 || genRes.Skipped != 0 || len(genRes.Items) != 4 {
		t.Fatalf("expected 4 created, 0 skipped, got %+v", genRes)
	}
	// Verify UTC conversion (18:30 ULAT = 10:30 UTC) and default location inherited from class schedule.
	first := genRes.Items[0]
	if first.StartsAt.UTC().Format("2006-01-02 15:04") != "2027-01-04 10:30" || first.LocationOrLink != "Room 404" {
		t.Fatalf("unexpected first generated session: %+v", first)
	}
	// Verify Sunday (ISO 7) generated 2027-01-10.
	if genRes.Items[2].StartsAt.UTC().Format("2006-01-02") != "2027-01-10" {
		t.Fatalf("expected 3rd session on Sunday 2027-01-10, got %s", genRes.Items[2].StartsAt.UTC().Format("2006-01-02"))
	}

	// Re-running identical generate must be idempotent (0 created, 4 skipped).
	rec = e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls.ID+"/sessions/generate", tokTeacher, genBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("idempotent generate: want 201, got %d", rec.Code)
	}
	genAgain := mustDecodeJSON[struct {
		Created int `json:"created"`
		Skipped int `json:"skipped"`
	}](t, rec.Body.Bytes())
	if genAgain.Created != 0 || genAgain.Skipped != 4 {
		t.Fatalf("expected 0 created & 4 skipped on re-run, got %+v", genAgain)
	}

	// 2. Single create + patch + delete guard when attendance exists.
	now := time.Now().UTC().Truncate(time.Minute)
	rec = e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls.ID+"/sessions", tokTeacher, map[string]any{
		"title": "Extra Workshop", "startsAt": now.Add(time.Hour), "endsAt": now.Add(3 * time.Hour), "locationOrLink": "https://zoom.us/j/123",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create single session: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	single := mustDecodeJSON[training.ClassSessionItem](t, rec.Body.Bytes())

	// Patch with endsAt <= startsAt rejected (400).
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/sessions/"+single.ID, tokTeacher, map[string]any{
		"endsAt": single.StartsAt,
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("patch invalid endsAt: want 400, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/sessions/"+single.ID, tokTeacher, map[string]any{
		"title": "Updated Workshop", "status": "completed",
	}); rec.Code != http.StatusOK {
		t.Fatalf("patch session: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Delete session without attendance succeeds (204).
	if rec := e.do(t, http.MethodDelete, "/admin/v1/training/sessions/"+single.ID, tokTeacher, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete empty session: want 204, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Record attendance directly on first generated session via session-scoped endpoint;
	// viewer gets 403, teacher succeeds, and delete then returns 409 session_has_attendance.
	e.placeStudent(t, stuID, courseID)
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls.ID+"/enrollments", tokMgr, map[string]any{"studentId": stuID}); rec.Code != http.StatusCreated {
		t.Fatalf("enroll student: want 201, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+first.ID+"/attendance", tokViewer, map[string]any{
		"marks": []map[string]any{{"accountId": stuID, "mark": "present"}},
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer PUT session attendance: want 403, got %d", rec.Code)
	}
	rec = e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+first.ID+"/attendance", tokTeacher, map[string]any{
		"marks": []map[string]any{{"accountId": stuID, "mark": "late", "reason": "Traffic"}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT session attendance: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	sessAtt := mustDecodeJSON[training.SessionAttendance](t, rec.Body.Bytes())
	if sessAtt.SessionID != first.ID || len(sessAtt.Items) != 1 || sessAtt.Items[0].Mark == nil || *sessAtt.Items[0].Mark != "late" {
		t.Fatalf("unexpected session attendance payload: %+v", sessAtt)
	}
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/sessions/"+first.ID+"/attendance", tokViewer, nil); rec.Code != http.StatusOK {
		t.Fatalf("viewer GET session attendance: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodDelete, "/admin/v1/training/sessions/"+first.ID, tokTeacher, nil); rec.Code != http.StatusConflict {
		t.Fatalf("delete session with attendance: want 409, got %d (%s)", rec.Code, rec.Body.String())
	}

	// GET /admin/v1/training/classes lists the class with sessionCount = 4.
	rec = e.do(t, http.MethodGet, "/admin/v1/training/classes?courseId="+courseID, tokViewer, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET classes: want 200, got %d", rec.Code)
	}
	listed := mustDecodeJSON[struct {
		Items []training.AdminTrainingClass `json:"items"`
	}](t, rec.Body.Bytes())
	if len(listed.Items) != 1 || listed.Items[0].SessionCount != 4 {
		t.Fatalf("expected 1 class with sessionCount=4, got %+v", listed.Items)
	}
}

func TestDirectEnrollTransferAndBulkPacing(t *testing.T) {
	e := openTestEnv(t)

	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	teacherID, teacherAccID := e.seedTeacher(t, "Ops Teacher")
	stu1ID, _ := e.seedStudent(t, "Eligible", "One")
	stu2ID, _ := e.seedStudent(t, "Eligible", "Two")
	stuUnplacedID, _ := e.seedStudent(t, "Unplaced", "Student")

	tokMgr := e.token(t, mgrID, mgrEmail)
	tokTeacher := e.token(t, teacherAccID, "teacher@test.local")

	// Course 1 with 3 steps at v1 -> Class 1 (v1), then update template to 2 steps at v2 -> Class 2 (v2).
	rec := e.do(t, http.MethodPost, "/admin/v1/training/courses", tokMgr, map[string]any{
		"levelCode": "TRF-" + uuid.NewString()[:6], "title": "Transfer Course",
		"steps": []map[string]string{{"title": "v1-1"}, {"title": "v1-2"}, {"title": "v1-3"}},
	})
	c1 := mustDecodeJSON[training.TrainingCourse](t, rec.Body.Bytes())
	cOtherID, _ := e.seedCourseWithSteps(t, "OTH-"+uuid.NewString()[:6], "Other Level", []string{"O1"})

	cls1 := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+c1.ID+"/classes", tokMgr, map[string]any{
		"name": "Morning v1", "teacherId": teacherID, "seats": 10, "status": "open",
	}).Body.Bytes())

	// Bump c1 template to v2 with ONLY 2 steps to test clamped step_order transfer (step 3 of 3 -> step 2 of 2)!
	v2 := mustDecodeJSON[training.CourseStepsResult](t, e.do(t, http.MethodPut, "/admin/v1/training/courses/"+c1.ID+"/steps", tokMgr, map[string]any{
		"steps": []map[string]string{{"title": "v2-1"}, {"title": "v2-2"}},
	}).Body.Bytes())

	cls2 := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+c1.ID+"/classes", tokMgr, map[string]any{
		"name": "Evening v2", "teacherId": teacherID, "seats": 1, "status": "open",
	}).Body.Bytes())
	clsOther := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+cOtherID+"/classes", tokMgr, map[string]any{
		"name": "Other Course Class", "teacherId": teacherID, "seats": 5, "status": "open",
	}).Body.Bytes())

	detail1 := mustDecodeJSON[training.AdminTrainingClassDetail](t, e.do(t, http.MethodGet, "/admin/v1/training/classes/"+cls1.ID, tokTeacher, nil).Body.Bytes())

	// 1. Direct enroll blocks teacher (403) and blocks unplaced student for manager (403).
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1.ID+"/enrollments", tokTeacher, map[string]any{"studentId": stuUnplacedID}); rec.Code != http.StatusForbidden {
		t.Fatalf("teacher direct enroll: want 403, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1.ID+"/enrollments", tokMgr, map[string]any{"studentId": stuUnplacedID}); rec.Code != http.StatusForbidden {
		t.Fatalf("direct enroll unplaced: want 403, got %d", rec.Code)
	}

	// Place stu1 & stu2 into c1; verify student picker WITHOUT q handles unplaced students (no NULL->bool 500)
	// and ranks eligible students ahead of unplaced ones.
	e.placeStudent(t, stu1ID, c1.ID)
	e.placeStudent(t, stu2ID, c1.ID)
	rec = e.do(t, http.MethodGet, "/admin/v1/training/students?courseId="+c1.ID, tokTeacher, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET training students (no q, with unplaced): want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	allPicker := mustDecodeJSON[struct {
		Items []training.TrainingStudentOption `json:"items"`
	}](t, rec.Body.Bytes())
	if len(allPicker.Items) < 3 || !allPicker.Items[0].EligibleForCourse || !allPicker.Items[1].EligibleForCourse {
		t.Fatalf("expected eligible students sorted first ahead of unplaced, got %+v", allPicker.Items)
	}
	rec = e.do(t, http.MethodGet, "/admin/v1/training/students?courseId="+c1.ID+"&q=Eligible", tokTeacher, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET training students: want 200, got %d", rec.Code)
	}
	picker := mustDecodeJSON[struct {
		Items []training.TrainingStudentOption `json:"items"`
	}](t, rec.Body.Bytes())
	if len(picker.Items) < 2 || !picker.Items[0].EligibleForCourse {
		t.Fatalf("expected eligible students in picker, got %+v", picker.Items)
	}

	// Direct enroll stu1 & stu2 into cls1; pause stu2 (manager only).
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1.ID+"/enrollments", tokMgr, map[string]any{"studentId": stu1ID}); rec.Code != http.StatusCreated {
		t.Fatalf("direct enroll stu1: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1.ID+"/enrollments", tokMgr, map[string]any{"studentId": stu2ID}); rec.Code != http.StatusCreated {
		t.Fatalf("direct enroll stu2: want 201, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls1.ID+"/enrollments/"+stu2ID, tokMgr, map[string]any{"status": "paused"}); rec.Code != http.StatusOK {
		t.Fatalf("pause stu2: want 200, got %d", rec.Code)
	}

	// 2. Bulk class pacing to v1 step 3 updates ONLY active stu1 (updatedCount=1), skips paused stu2, rejects v2 step.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls1.ID+"/progress", tokTeacher, map[string]any{
		"lastCompletedStepId": v2.Steps[0].ID,
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("bulk progress with wrong version step: want 400, got %d", rec.Code)
	}
	rec = e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls1.ID+"/progress", tokTeacher, map[string]any{
		"lastCompletedStepId": detail1.Steps[2].ID,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk progress: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	bulkRes := mustDecodeJSON[training.BulkProgressResult](t, rec.Body.Bytes())
	if bulkRes.UpdatedCount != 1 {
		t.Fatalf("expected updatedCount=1 (only active stu1), got %+v", bulkRes)
	}

	// 3. Transfer guards: teacher gets 403; cross-course blocked (400).
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1.ID+"/enrollments/"+stu1ID+"/transfer", tokTeacher, map[string]any{
		"targetClassId": cls2.ID,
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("teacher transfer: want 403, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1.ID+"/enrollments/"+stu1ID+"/transfer", tokMgr, map[string]any{
		"targetClassId": clsOther.ID,
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("cross-course transfer: want 400, got %d", rec.Code)
	}

	// Transfer stu1 (at v1 step 3 of 3) from cls1 (v1) -> cls2 (v2, 2 steps, seats=1):
	// must clamp mappedStepId to v2 step 2 (v2.Steps[1].ID)!
	rec = e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1.ID+"/enrollments/"+stu1ID+"/transfer", tokMgr, map[string]any{
		"targetClassId": cls2.ID,
		"note":          "Switched to evening cohort",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("transfer stu1: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	transferred := mustDecodeJSON[training.TrainingEnrollmentItem](t, rec.Body.Bytes())
	if transferred.Status != "active" || transferred.LastCompletedStepID == nil || *transferred.LastCompletedStepID != v2.Steps[1].ID {
		t.Fatalf("expected clamped v2 step %s on transfer, got %+v", v2.Steps[1].ID, transferred)
	}

	// cls2 now has seatsTaken == seats (1/1): resuming & transferring stu2 to cls2 must return 409 class_full.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls1.ID+"/enrollments/"+stu2ID, tokMgr, map[string]any{"status": "active"}); rec.Code != http.StatusOK {
		t.Fatalf("resume stu2: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls1.ID+"/enrollments/"+stu2ID+"/transfer", tokMgr, map[string]any{
		"targetClassId": cls2.ID,
	}); rec.Code != http.StatusConflict {
		t.Fatalf("transfer into full class: want 409, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestPR3EdgeCasesRBACAndAudit(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	teacherID, teacherAccID := e.seedTeacher(t, "Edge Teacher")
	d2ID, d2Email := e.seedTeamStaff(t, "consultant", "manager", []string{"d2mn"})
	stuID, stuEmail := e.seedStudent(t, "Paused", "Transfer")
	stuWithdrawnID, _ := e.seedStudent(t, "Withdrawn", "Student")

	tokMgr := e.token(t, mgrID, mgrEmail)
	tokTeacher := e.token(t, teacherAccID, "teacher@test.local")
	tokD2 := e.token(t, d2ID, d2Email)
	tokStu := e.token(t, stuID, stuEmail)

	// Mark stuWithdrawn as withdrawn.
	if _, err := e.pool.Exec(ctx, `update app.students set training_status = 'withdrawn' where account_id = $1`, stuWithdrawnID); err != nil {
		t.Fatalf("mark withdrawn: %v", err)
	}

	// Create course at v1 (2 steps), Class A (v1), Class C (v1), then clear template to 0 steps (v2) -> Class B (v2, 0 steps).
	c1 := mustDecodeJSON[training.TrainingCourse](t, e.do(t, http.MethodPost, "/admin/v1/training/courses", tokMgr, map[string]any{
		"levelCode": "EDG-" + uuid.NewString()[:6], "title": "Edge Course",
		"steps": []map[string]string{{"title": "Step 1"}, {"title": "Step 2"}},
	}).Body.Bytes())
	clsA := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+c1.ID+"/classes", tokMgr, map[string]any{
		"name": "Class A (v1)", "teacherId": teacherID, "seats": 5, "status": "open",
	}).Body.Bytes())
	clsC := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+c1.ID+"/classes", tokMgr, map[string]any{
		"name": "Class C (v1)", "teacherId": teacherID, "seats": 5, "status": "open",
	}).Body.Bytes())
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/courses/"+c1.ID+"/steps", tokMgr, map[string]any{"steps": []any{}}); rec.Code != http.StatusOK {
		t.Fatalf("clear template to 0 steps: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	clsB := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+c1.ID+"/classes", tokMgr, map[string]any{
		"name": "Class B (v2 empty)", "teacherId": teacherID, "seats": 5, "status": "open",
	}).Body.Bytes())

	// 1. Non-surgalt manager gets 403 on all new read & write endpoints.
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/admin/v1/training/classes"},
		{http.MethodGet, "/admin/v1/training/classes/" + clsA.ID},
		{http.MethodGet, "/admin/v1/training/classes/" + clsA.ID + "/sessions"},
		{http.MethodGet, "/admin/v1/training/students"},
		{http.MethodPut, "/admin/v1/training/courses/" + c1.ID + "/steps"},
		{http.MethodPost, "/admin/v1/training/classes/" + clsA.ID + "/sessions"},
		{http.MethodPost, "/admin/v1/training/classes/" + clsA.ID + "/sessions/generate"},
		{http.MethodPost, "/admin/v1/training/classes/" + clsA.ID + "/enrollments"},
		{http.MethodPatch, "/admin/v1/training/classes/" + clsA.ID + "/progress"},
	} {
		if rec := e.do(t, tc.method, tc.path, tokD2, map[string]any{}); rec.Code != http.StatusForbidden {
			t.Fatalf("d2 %s %s: want 403, got %d", tc.method, tc.path, rec.Code)
		}
	}

	// 2. Recurring generator: 1-day/week (Saturday = 6) with count=60 must create all 60 sessions (not truncate at 52).
	rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+clsA.ID+"/sessions/generate", tokTeacher, map[string]any{
		"startDate": "2027-01-02", "weekdays": []int{6}, "startTime": "10:00", "endTime": "12:00", "count": 60,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("generate 60 weekly sessions: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	gen60 := mustDecodeJSON[struct {
		Created int `json:"created"`
		Skipped int `json:"skipped"`
	}](t, rec.Body.Bytes())
	if gen60.Created != 60 || gen60.Skipped != 0 {
		t.Fatalf("want 60 created, got %+v", gen60)
	}

	// 3. Direct enroll rejects withdrawn student (409).
	e.placeStudent(t, stuWithdrawnID, c1.ID)
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+clsA.ID+"/enrollments", tokMgr, map[string]any{"studentId": stuWithdrawnID}); rec.Code != http.StatusConflict {
		t.Fatalf("enroll withdrawn student: want 409, got %d", rec.Code)
	}

	// 4. Paused enrollment blocks opening another class, allows paused transfer clsA -> clsB, and after withdrawing unlocks clsC.
	e.placeStudent(t, stuID, c1.ID)
	detailA := mustDecodeJSON[training.AdminTrainingClassDetail](t, e.do(t, http.MethodGet, "/admin/v1/training/classes/"+clsA.ID, tokTeacher, nil).Body.Bytes())
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+clsA.ID+"/enrollments", tokMgr, map[string]any{"studentId": stuID}); rec.Code != http.StatusCreated {
		t.Fatalf("enroll stu in clsA: want 201, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+clsA.ID+"/enrollments/"+stuID, tokMgr, map[string]any{"status": "paused"}); rec.Code != http.StatusOK {
		t.Fatalf("pause stu in clsA: want 200, got %d", rec.Code)
	}
	// Enrolling in clsC while paused in clsA is rejected (409 active_enrollment_exists).
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+clsC.ID+"/enrollments", tokMgr, map[string]any{"studentId": stuID}); rec.Code != http.StatusConflict {
		t.Fatalf("enroll stu in clsC while paused: want 409, got %d (%s)", rec.Code, rec.Body.String())
	}
	// Transfer PAUSED clsA -> clsB (0 steps): clsB gets status=paused and mappedStepId=nil.
	rec = e.do(t, http.MethodPost, "/admin/v1/training/classes/"+clsA.ID+"/enrollments/"+stuID+"/transfer", tokMgr, map[string]any{
		"targetClassId": clsB.ID,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("transfer paused clsA->clsB: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	moved := mustDecodeJSON[training.TrainingEnrollmentItem](t, rec.Body.Bytes())
	if moved.Status != "paused" || moved.LastCompletedStepID != nil {
		t.Fatalf("expected paused with nil step in 0-step clsB, got %+v", moved)
	}
	// Withdraw paused clsB -> enroll active in clsC and advance to Step 2.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+clsB.ID+"/enrollments/"+stuID, tokMgr, map[string]any{"status": "withdrawn"}); rec.Code != http.StatusOK {
		t.Fatalf("withdraw paused clsB: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+clsC.ID+"/enrollments", tokMgr, map[string]any{"studentId": stuID}); rec.Code != http.StatusCreated {
		t.Fatalf("enroll stu in clsC: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+clsC.ID+"/students/"+stuID+"/progress", tokTeacher, map[string]any{
		"lastCompletedStepId": detailA.Steps[1].ID,
	}); rec.Code != http.StatusOK {
		t.Fatalf("advance clsC progress: want 200, got %d", rec.Code)
	}
	me := mustDecodeJSON[training.TrainingMe](t, e.do(t, http.MethodGet, "/v1/training/me", tokStu, nil).Body.Bytes())
	if len(me.Progress) != 1 || me.Progress[0].Status != "in_progress" || me.Progress[0].CompletedSteps != 2 {
		t.Fatalf("active clsC progress must stay in_progress with 2 completed steps, got %+v", me.Progress)
	}

	// 5. Bulk class progress explicit null reset + audit log proof.
	rec = e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+clsC.ID+"/progress", tokTeacher, map[string]any{"lastCompletedStepId": nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk reset progress to null: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if br := mustDecodeJSON[training.BulkProgressResult](t, rec.Body.Bytes()); br.UpdatedCount != 1 || br.LastCompletedStepID != nil {
		t.Fatalf("unexpected bulk reset result: %+v", br)
	}

	// Verify audit rows exist for generate, enroll, transfer, bulk_update.
	for _, pref := range []string{"training.session.generate", "training.enrollment.create", "training.enrollment.transfer", "training.class.progress.bulk_update"} {
		rows, err := audit.List(ctx, e.pool, audit.Filter{ActionPrefix: pref})
		if err != nil || len(rows) == 0 {
			t.Fatalf("expected audit log for %s, got %d (err=%v)", pref, len(rows), err)
		}
	}

	// 6. Soft-deleted class returns 404 on GET /classes/{id} and GET /classes/{id}/sessions.
	if _, err := e.pool.Exec(ctx, `update app.course_classes set deleted_at = now() where id = $1`, clsA.ID); err != nil {
		t.Fatalf("soft delete clsA: %v", err)
	}
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/classes/"+clsA.ID, tokTeacher, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("GET deleted class: want 404, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/classes/"+clsA.ID+"/sessions", tokTeacher, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("GET sessions of deleted class: want 404, got %d", rec.Code)
	}
}
