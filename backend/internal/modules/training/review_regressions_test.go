package training_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/training"
)

func TestReviewRegressionsStateMachineValidationAndArchive(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	teacherID, teacherAccID := e.seedTeacher(t, "State Teacher")
	stuID, stuEmail := e.seedStudent(t, "State", "Student")
	otherStuID, otherStuEmail := e.seedStudent(t, "Other", "Student")

	tokMgr := e.token(t, mgrID, mgrEmail)
	tokTeacher := e.token(t, teacherAccID, "teacher@test.local")
	tokStu := e.token(t, stuID, stuEmail)
	tokOther := e.token(t, otherStuID, otherStuEmail)

	c2 := mustDecodeJSON[training.TrainingCourse](t, e.do(t, http.MethodPost, "/admin/v1/training/courses", tokMgr, map[string]any{
		"levelCode": "R2-" + uuid.NewString()[:6], "title": "Level 2",
		"steps": []map[string]string{{"title": "L2 Unit 1"}},
	}).Body.Bytes())
	c1 := mustDecodeJSON[training.TrainingCourse](t, e.do(t, http.MethodPost, "/admin/v1/training/courses", tokMgr, map[string]any{
		"levelCode": "R1-" + uuid.NewString()[:6], "title": "Level 1", "nextCourseId": c2.ID,
		"steps": []map[string]string{{"title": "L1 Unit 1"}, {"title": "L1 Final"}},
	}).Body.Bytes())

	// Uppercase self-link nextCourseId must return 400 (not 500).
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/courses/"+c1.ID, tokMgr, map[string]any{
		"nextCourseId": strings.ToUpper(c1.ID),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("uppercase self-link nextCourseId: want 400, got %d (%s)", rec.Code, rec.Body.String())
	}

	// GET /admin/v1/training/courses happy path includes c1 and c2.
	rec := e.do(t, http.MethodGet, "/admin/v1/training/courses", tokTeacher, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /admin/v1/training/courses: want 200, got %d", rec.Code)
	}
	listedCourses := mustDecodeJSON[struct {
		Items []training.TrainingCourse `json:"items"`
	}](t, rec.Body.Bytes())
	var sawC1 bool
	for _, c := range listedCourses.Items {
		if c.ID == c1.ID {
			sawC1 = true
		}
	}
	if !sawC1 {
		t.Fatalf("GET /admin/v1/training/courses missing created course %s", c1.ID)
	}

	// 2. Archiving a course with a 'full' class must fail with 409 course_in_use.
	fullCls := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+c2.ID+"/classes", tokMgr, map[string]any{
		"name": "Full L2 Cohort", "teacherId": teacherID, "seats": 5, "status": "full",
	}).Body.Bytes())
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/courses/"+c2.ID, tokMgr, map[string]any{"archived": true}); rec.Code != http.StatusConflict {
		t.Fatalf("archive course with full class: want 409, got %d (%s)", rec.Code, rec.Body.String())
	}
	// Once fullCls is completed, archiving c2 succeeds, clears c1.next_course_id, and hides fullCls from admin class endpoints.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+fullCls.ID, tokMgr, map[string]any{"status": "completed"}); rec.Code != http.StatusOK {
		t.Fatalf("complete fullCls: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/courses/"+c2.ID, tokMgr, map[string]any{"archived": true}); rec.Code != http.StatusNoContent {
		t.Fatalf("archive c2: want 204, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+fullCls.ID, tokMgr, map[string]any{"status": "open"}); rec.Code != http.StatusNotFound {
		t.Fatalf("PATCH class of archived course: want 404, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/classes/"+fullCls.ID+"/enrollments", tokMgr, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("GET enrollments of archived course: want 404, got %d", rec.Code)
	}

	// 3. Cross-student DELETE /v1/training/assessments/{id} returns 404.
	assess := mustDecodeJSON[training.PlacementAssessment](t, e.do(t, http.MethodPost, "/v1/training/assessments", tokStu, map[string]string{
		"format": "online",
	}).Body.Bytes())
	if rec := e.do(t, http.MethodDelete, "/v1/training/assessments/"+assess.ID, tokOther, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-student cancel assessment: want 404, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/assessments/"+assess.ID, tokTeacher, map[string]any{
		"status": "completed", "placedCourseId": c1.ID,
	}); rec.Code != http.StatusOK {
		t.Fatalf("complete assessment: want 200, got %d", rec.Code)
	}

	// 4. Enrollment state machine: completed -> paused blocked (409); paused -> active blocked when pending elsewhere (409).
	clsA := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+c1.ID+"/classes", tokMgr, map[string]any{
		"name": "Cohort A", "teacherId": teacherID, "seats": 5, "status": "open",
	}).Body.Bytes())
	clsB := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+c1.ID+"/classes", tokMgr, map[string]any{
		"name": "Cohort B", "teacherId": teacherID, "seats": 5, "status": "open",
	}).Body.Bytes())

	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+clsA.ID+"/enroll", tokStu, nil); rec.Code != http.StatusCreated {
		t.Fatalf("enroll clsA: want 201, got %d", rec.Code)
	}
	// Pending -> paused must be rejected (409 for manager, 403 for teacher).
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+clsA.ID+"/enrollments/"+stuID, tokTeacher, map[string]any{"status": "paused"}); rec.Code != http.StatusForbidden {
		t.Fatalf("teacher pending -> paused: want 403, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+clsA.ID+"/enrollments/"+stuID, tokMgr, map[string]any{"status": "paused"}); rec.Code != http.StatusConflict {
		t.Fatalf("pending -> paused: want 409, got %d", rec.Code)
	}
	// Activate -> pause -> self-enroll in clsA or clsB blocked while paused; resume clsA -> pass exam -> verify completed -> paused is blocked (409).
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+clsA.ID+"/enrollments/"+stuID, tokMgr, map[string]any{"status": "active"}); rec.Code != http.StatusOK {
		t.Fatalf("activate clsA: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+clsA.ID+"/enrollments/"+stuID, tokMgr, map[string]any{"status": "paused"}); rec.Code != http.StatusOK {
		t.Fatalf("pause clsA: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+clsA.ID+"/enroll", tokStu, nil); rec.Code != http.StatusConflict {
		t.Fatalf("self-enroll paused clsA: want 409, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+clsB.ID+"/enroll", tokStu, nil); rec.Code != http.StatusConflict {
		t.Fatalf("self-enroll clsB while paused in clsA: want 409, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+clsA.ID+"/enrollments/"+stuID, tokMgr, map[string]any{"status": "active"}); rec.Code != http.StatusOK {
		t.Fatalf("reactivate clsA: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+clsA.ID+"/enrollments/"+stuID, tokTeacher, map[string]any{"examResult": "passed"}); rec.Code != http.StatusOK {
		t.Fatalf("pass clsA: want 200, got %d", rec.Code)
	}
	// Separate paused student: withdraw unlocks enrolling in clsB.
	stu2ID, stu2Email := e.seedStudent(t, "Paused", "Withdraw")
	tokStu2 := e.token(t, stu2ID, stu2Email)
	e.placeStudent(t, stu2ID, c1.ID)
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+clsA.ID+"/enroll", tokStu2, nil); rec.Code != http.StatusCreated {
		t.Fatalf("enroll stu2 clsA: want 201, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+clsA.ID+"/enrollments/"+stu2ID, tokMgr, map[string]any{"status": "active"}); rec.Code != http.StatusOK {
		t.Fatalf("activate stu2 clsA: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+clsA.ID+"/enrollments/"+stu2ID, tokMgr, map[string]any{"status": "paused"}); rec.Code != http.StatusOK {
		t.Fatalf("pause stu2 clsA: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+clsA.ID+"/enrollments/"+stu2ID, tokMgr, map[string]any{"status": "withdrawn"}); rec.Code != http.StatusOK {
		t.Fatalf("withdraw paused stu2 clsA: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+clsB.ID+"/enroll", tokStu2, nil); rec.Code != http.StatusCreated {
		t.Fatalf("enroll stu2 clsB after withdraw: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+clsA.ID+"/enrollments/"+stuID, tokMgr, map[string]any{"status": "paused"}); rec.Code != http.StatusConflict {
		t.Fatalf("completed -> paused bypass must return 409, got %d", rec.Code)
	}
	// Re-grading completed -> failed must revert student_progress out of 'completed'.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+clsA.ID+"/enrollments/"+stuID, tokTeacher, map[string]any{"examResult": "failed"}); rec.Code != http.StatusOK {
		t.Fatalf("re-grade completed -> failed: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var progStatus string
	if err := e.pool.QueryRow(ctx, `select status from app.student_progress where student_id = $1 and course_id = $2`, stuID, c1.ID).Scan(&progStatus); err != nil {
		t.Fatalf("query student_progress: %v", err)
	}
	if progStatus == "completed" {
		t.Fatalf("student_progress must not remain completed after re-grading to failed")
	}
	// Failed -> paused also blocked (409).
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+clsA.ID+"/enrollments/"+stuID, tokMgr, map[string]any{"status": "paused"}); rec.Code != http.StatusConflict {
		t.Fatalf("failed -> paused must return 409, got %d", rec.Code)
	}
}

func TestReviewRegressionsRBACSessionAttendanceAndConcurrency(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	teacherAID, teacherAAccID := e.seedTeacher(t, "Teacher A")
	_, teacherBAccID := e.seedTeacher(t, "Teacher B")
	acctID, acctEmail := e.seedTeamStaff(t, "consultant", "accountant", []string{"surgalt"})
	viewerID, viewerEmail := e.seedTeamStaff(t, "viewer", "manager", []string{"surgalt"})
	d2ID, d2Email := e.seedTeamStaff(t, "consultant", "manager", []string{"d2mn"})

	tokMgr := e.token(t, mgrID, mgrEmail)
	tokTeacherA := e.token(t, teacherAAccID, "teachera@test.local")
	tokTeacherB := e.token(t, teacherBAccID, "teacherb@test.local")
	tokAcct := e.token(t, acctID, acctEmail)
	tokViewer := e.token(t, viewerID, viewerEmail)
	tokD2 := e.token(t, d2ID, d2Email)

	courseID, _ := e.seedCourseWithSteps(t, "ATT-"+uuid.NewString()[:6], "Attendance Course", []string{"Unit 1"})
	cls := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+courseID+"/classes", tokMgr, map[string]any{
		"name": "Teacher A Class", "teacherId": teacherAID, "seats": 10, "status": "open",
	}).Body.Bytes())

	// Seed an academy student and a non-academy (higher) student with zero training records.
	acadStuID, acadStuEmail := e.seedStudent(t, "Academy", "Learner")
	higherStuID, _ := e.seedStudent(t, "Higher", "Outsider")
	if _, err := e.pool.Exec(ctx, `update app.students set group_id = 'higher' where account_id = $1`, higherStuID); err != nil {
		t.Fatalf("set higher group: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `delete from app.student_programs where student_id = $1`, higherStuID); err != nil {
		t.Fatalf("clear higher student programs: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `insert into app.student_programs (student_id, group_id, status) values ($1, 'higher', 'active')`, higherStuID); err != nil {
		t.Fatalf("set higher student program: %v", err)
	}
	tokAcad := e.token(t, acadStuID, acadStuEmail)
	e.placeStudent(t, acadStuID, courseID)

	// 1. GET /admin/v1/training/students is under canView so surgalt viewers/accountants can inspect the Students & Levels tab;
	// teacher sees academy/unplaced students but NOT higher outsider.
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/students", tokViewer, nil); rec.Code != http.StatusOK {
		t.Fatalf("viewer GET /students: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/students", tokAcct, nil); rec.Code != http.StatusOK {
		t.Fatalf("surgalt accountant GET /students: want 200, got %d", rec.Code)
	}
	rec := e.do(t, http.MethodGet, "/admin/v1/training/students?q=Higher", tokTeacherA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("teacher GET /students: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	picker := mustDecodeJSON[struct {
		Items []training.TrainingStudentOption `json:"items"`
	}](t, rec.Body.Bytes())
	for _, item := range picker.Items {
		if item.AccountID == higherStuID {
			t.Fatalf("non-academy student %s leaked into /admin/v1/training/students", higherStuID)
		}
	}

	// 2. Neither Teacher B nor Teacher A can enroll (manager/admin only); Manager succeeds.
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls.ID+"/enrollments", tokTeacherB, map[string]any{
		"studentId": acadStuID,
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("Teacher B enroll on Teacher A class: want 403, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls.ID+"/enrollments", tokTeacherA, map[string]any{
		"studentId": acadStuID,
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("Teacher A enroll on own class: want 403, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls.ID+"/enrollments", tokMgr, map[string]any{
		"studentId": acadStuID,
	}); rec.Code != http.StatusCreated {
		t.Fatalf("Manager enroll on class: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}

	now := time.Now().UTC().Truncate(time.Minute)
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls.ID+"/sessions", tokTeacherB, map[string]any{
		"title": "Hijack Session", "startsAt": now, "endsAt": now.Add(time.Hour),
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("Teacher B create session on Teacher A class: want 403, got %d", rec.Code)
	}
	sess1 := mustDecodeJSON[training.ClassSessionItem](t, e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls.ID+"/sessions", tokTeacherA, map[string]any{
		"title": "Session 1", "startsAt": now.Add(-3 * time.Hour), "endsAt": now.Add(-2 * time.Hour),
	}).Body.Bytes())
	sess2 := mustDecodeJSON[training.ClassSessionItem](t, e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls.ID+"/sessions", tokTeacherA, map[string]any{
		"title": "Session 2", "startsAt": now.Add(-1 * time.Hour), "endsAt": now,
	}).Body.Bytes())

	// GET /classes/{id}/sessions happy path returns both sessions; non-surgalt gets 403 on session endpoints.
	rec = e.do(t, http.MethodGet, "/admin/v1/training/classes/"+cls.ID+"/sessions", tokViewer, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /classes/{id}/sessions: want 200, got %d", rec.Code)
	}
	sessList := mustDecodeJSON[struct {
		Items []training.ClassSessionItem `json:"items"`
	}](t, rec.Body.Bytes())
	if len(sessList.Items) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(sessList.Items))
	}
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/admin/v1/training/sessions/" + sess1.ID + "/attendance"},
		{http.MethodPut, "/admin/v1/training/sessions/" + sess1.ID + "/attendance"},
		{http.MethodPatch, "/admin/v1/training/sessions/" + sess1.ID},
		{http.MethodDelete, "/admin/v1/training/sessions/" + sess1.ID},
	} {
		if rec := e.do(t, tc.method, tc.path, tokD2, map[string]any{}); rec.Code != http.StatusForbidden {
			t.Fatalf("d2 %s %s: want 403, got %d", tc.method, tc.path, rec.Code)
		}
	}
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+sess1.ID+"/attendance", tokTeacherB, map[string]any{
		"marks": []map[string]any{{"accountId": acadStuID, "mark": "present"}},
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("Teacher B PUT attendance on Teacher A session: want 403, got %d", rec.Code)
	}

	// 3. Session attendance edge cases: duplicate accountId (400), non-enrolled student (400), clearing reason on present, cancelled session excluded from stats.
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+sess1.ID+"/attendance", tokTeacherA, map[string]any{
		"marks": []map[string]any{
			{"accountId": acadStuID, "mark": "present"},
			{"accountId": strings.ToUpper(acadStuID), "mark": "absent"},
		},
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("duplicate accountId in marks: want 400, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+sess1.ID+"/attendance", tokTeacherA, map[string]any{
		"marks": []map[string]any{{"accountId": higherStuID, "mark": "present"}},
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("non-enrolled student in marks: want 400, got %d", rec.Code)
	}
	// Mark absent with reason, then update to present -> reason cleared; mark absent on sess2 then cancel sess2 -> excluded from rate & summary!
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+sess1.ID+"/attendance", tokTeacherA, map[string]any{
		"marks": []map[string]any{{"accountId": acadStuID, "mark": "absent", "reason": "Late bus"}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("mark absent: want 200, got %d", rec.Code)
	}
	att1 := mustDecodeJSON[training.SessionAttendance](t, e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+sess1.ID+"/attendance", tokTeacherA, map[string]any{
		"marks": []map[string]any{{"accountId": acadStuID, "mark": "present", "reason": "Should clear"}},
	}).Body.Bytes())
	if len(att1.Items) != 1 || att1.Items[0].Reason != nil {
		t.Fatalf("expected reason cleared on present, got %+v", att1.Items)
	}
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+sess2.ID+"/attendance", tokTeacherA, map[string]any{
		"marks": []map[string]any{{"accountId": acadStuID, "mark": "absent", "reason": "Wrong session"}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("mark absent sess2: want 200, got %d", rec.Code)
	}
	// Cancel sess2 -> PUT returns 409 session_cancelled, and student rate/summary excludes sess2 (1/1 = 100%, total=1).
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/sessions/"+sess2.ID, tokTeacherA, map[string]any{"status": "cancelled"}); rec.Code != http.StatusOK {
		t.Fatalf("cancel sess2: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+sess2.ID+"/attendance", tokTeacherA, map[string]any{
		"marks": []map[string]any{{"accountId": acadStuID, "mark": "present"}},
	}); rec.Code != http.StatusConflict {
		t.Fatalf("PUT attendance on cancelled session: want 409, got %d", rec.Code)
	}
	attCheck := mustDecodeJSON[training.SessionAttendance](t, e.do(t, http.MethodGet, "/admin/v1/training/sessions/"+sess1.ID+"/attendance", tokTeacherA, nil).Body.Bytes())
	if len(attCheck.Items) != 1 || attCheck.Items[0].Rate == nil || *attCheck.Items[0].Rate != 1.0 {
		t.Fatalf("cancelled session must not pollute attendance rate: got %+v", attCheck.Items)
	}
	stuHist := mustDecodeJSON[training.TrainingAttendanceHistory](t, e.do(t, http.MethodGet, "/v1/training/me/attendance", tokAcad, nil).Body.Bytes())
	if stuHist.Summary.Total != 1 || stuHist.Summary.Present != 1 || stuHist.Summary.Absent != 0 || len(stuHist.Items) != 1 {
		t.Fatalf("cancelled session must not appear in student attendance history/summary: %+v", stuHist)
	}

	// 4. Concurrent seat capacity test: 5 students race for 1 seat -> exactly 1 succeeds (201), 4 get 409 class_full.
	oneSeatCls := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+courseID+"/classes", tokMgr, map[string]any{
		"name": "One Seat Race", "teacherId": teacherAID, "seats": 1, "status": "open",
	}).Body.Bytes())
	const racers = 5
	tokens := make([]string, racers)
	for i := 0; i < racers; i++ {
		sid, email := e.seedStudent(t, "Racer", uuid.NewString()[:4])
		e.placeStudent(t, sid, courseID)
		tokens[i] = e.token(t, sid, email)
	}
	var wg sync.WaitGroup
	codes := make([]int, racers)
	start := make(chan struct{})
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			codes[idx] = e.do(t, http.MethodPost, "/v1/training/classes/"+oneSeatCls.ID+"/enroll", tokens[idx], nil).Code
		}(i)
	}
	close(start)
	wg.Wait()

	var created, conflicted int
	for _, c := range codes {
		switch c {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			conflicted++
		default:
			t.Fatalf("unexpected concurrent enroll status %d (all=%v)", c, codes)
		}
	}
	if created != 1 || conflicted != racers-1 {
		t.Fatalf("concurrent 1-seat race: want 1 created + %d conflict, got %v", racers-1, codes)
	}
}
