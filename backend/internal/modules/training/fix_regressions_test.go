package training_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

type patchResult struct {
	code int
	body string
}

// TestPlacementAndEnrollmentGuards covers the review fixes on PR 76: placement can't undo a class's decision,
// re-grading an old exam can't undo a later one, re-sending "active" doesn't re-stamp payment, a pending request
// can't be activated after the student's level changed, seats can't drop below the students in the class, and
// cancelling a class frees its students.
func TestPlacementAndEnrollmentGuards(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	adminID, adminEmail := e.seedStaff(t, "admin")
	tokAdmin := e.token(t, adminID, adminEmail)
	teacherID, _ := e.seedTeacher(t, "Guard Teacher")

	l2, _ := e.seedCourseWithSteps(t, "G2-"+time.Now().Format("150405.000"), "Guard L2", []string{"Ch 1", "Exam"})
	l1, _ := e.seedCourseWithSteps(t, "G1-"+time.Now().Format("150405.000"), "Guard L1", []string{"Ch 1", "Exam"})
	if _, err := e.pool.Exec(ctx, `update app.courses set next_course_id = $2 where id = $1`, l1, l2); err != nil {
		t.Fatalf("chain L1 -> L2: %v", err)
	}
	classA := e.seedClass(t, l1, teacherID, "Guard L1 A", "open", 10)
	classB := e.seedClass(t, l1, teacherID, "Guard L1 B", "open", 10)
	classL2 := e.seedClass(t, l2, teacherID, "Guard L2 A", "open", 10)

	patchEnrollment := func(t *testing.T, classID, studentID string, body map[string]any) patchResult {
		t.Helper()
		rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+classID+"/enrollments/"+studentID, tokAdmin, body)
		return patchResult{rec.Code, rec.Body.String()}
	}
	mustPatch := func(t *testing.T, classID, studentID string, body map[string]any) {
		t.Helper()
		if r := patchEnrollment(t, classID, studentID, body); r.code != http.StatusOK {
			t.Fatalf("PATCH enrollment %v: want 200, got %d (%s)", body, r.code, r.body)
		}
	}
	mustEnroll := func(t *testing.T, classID, tok string) {
		t.Helper()
		if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+classID+"/enroll", tok, nil); rec.Code != http.StatusCreated {
			t.Fatalf("enroll %s: want 201, got %d (%s)", classID, rec.Code, rec.Body.String())
		}
	}
	eligibility := func(t *testing.T, studentID string) (course *string, source *string) {
		t.Helper()
		if err := e.pool.QueryRow(ctx, `select eligible_course_id, eligibility_source from app.students where account_id = $1`, studentID).
			Scan(&course, &source); err != nil {
			t.Fatalf("read eligibility: %v", err)
		}
		return course, source
	}

	t.Run("placement can't redo a level a class decided", func(t *testing.T) {
		stuID, stuEmail := e.seedStudent(t, "Place", "Guard")
		tok := e.token(t, stuID, stuEmail)
		// An open assessment from before the student was placed and enrolled.
		rec := e.do(t, http.MethodPost, "/v1/training/assessments", tok, map[string]string{"format": "online"})
		if rec.Code != http.StatusCreated {
			t.Fatalf("request assessment: want 201, got %d (%s)", rec.Code, rec.Body.String())
		}
		assess := mustDecodeJSON[struct {
			ID string `json:"id"`
		}](t, rec.Body.Bytes())

		e.placeStudent(t, stuID, l1)
		mustEnroll(t, classA, tok)

		rec = e.do(t, http.MethodPatch, "/admin/v1/training/assessments/"+assess.ID, tokAdmin, map[string]any{
			"status": "completed", "placedCourseId": l2,
		})
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "assessment_closed") {
			t.Fatalf("completing a placement while enrolled: want 409 assessment_closed, got %d (%s)", rec.Code, rec.Body.String())
		}
		if _, err := e.pool.Exec(ctx, `update app.placement_assessments set status = 'cancelled' where id = $1`, assess.ID); err != nil {
			t.Fatalf("cancel assessment: %v", err)
		}
		rec = e.do(t, http.MethodPost, "/v1/training/assessments", tok, map[string]string{"format": "online"})
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "already_placed") {
			t.Fatalf("requesting placement while enrolled: want 409 already_placed, got %d (%s)", rec.Code, rec.Body.String())
		}

		// After a failed exam the student repeats the level; a placement can't skip that either.
		mustPatch(t, classA, stuID, map[string]any{"status": "active"})
		mustPatch(t, classA, stuID, map[string]any{"examResult": "failed"})
		rec = e.do(t, http.MethodPost, "/v1/training/assessments", tok, map[string]string{"format": "online"})
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "already_placed") {
			t.Fatalf("requesting placement after a failed exam: want 409 already_placed, got %d (%s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("re-grading an older exam keeps the newer result", func(t *testing.T) {
		stuID, stuEmail := e.seedStudent(t, "Regrade", "Guard")
		tok := e.token(t, stuID, stuEmail)
		e.placeStudent(t, stuID, l1)

		// Class A first (request cancelled), then class B failed, then class A again and passed.
		mustEnroll(t, classA, tok)
		if rec := e.do(t, http.MethodDelete, "/v1/training/classes/"+classA+"/enroll", tok, nil); rec.Code != http.StatusNoContent {
			t.Fatalf("cancel request: want 204, got %d (%s)", rec.Code, rec.Body.String())
		}
		mustEnroll(t, classB, tok)
		mustPatch(t, classB, stuID, map[string]any{"status": "active"})
		mustPatch(t, classB, stuID, map[string]any{"examResult": "failed"})
		mustEnroll(t, classA, tok)
		mustPatch(t, classA, stuID, map[string]any{"status": "active"})
		mustPatch(t, classA, stuID, map[string]any{"examResult": "passed"})
		if c, s := eligibility(t, stuID); c == nil || *c != l2 || s == nil || *s != "exam_passed" {
			t.Fatalf("after passing class A: want L2 exam_passed, got %v %v", c, s)
		}

		// Correcting the older class B result must not send the student back to L1.
		mustPatch(t, classB, stuID, map[string]any{"examResult": "failed", "note": "corrected"})
		if c, s := eligibility(t, stuID); c == nil || *c != l2 || s == nil || *s != "exam_passed" {
			t.Fatalf("re-grading older class B: want L2 exam_passed kept, got %v %v", c, s)
		}
	})

	t.Run("re-sending active doesn't stamp payment", func(t *testing.T) {
		stuID, stuEmail := e.seedStudent(t, "Paid", "Guard")
		tok := e.token(t, stuID, stuEmail)
		e.placeStudent(t, stuID, l1)
		mustEnroll(t, classA, tok)
		mustPatch(t, classA, stuID, map[string]any{"status": "active", "markPaid": false, "markContracted": false})
		mustPatch(t, classA, stuID, map[string]any{"status": "active"})
		var paid, signed *time.Time
		if err := e.pool.QueryRow(ctx, `select paid_at, contract_signed_at from app.enrollments where class_id = $1 and student_id = $2`, classA, stuID).
			Scan(&paid, &signed); err != nil {
			t.Fatalf("read stamps: %v", err)
		}
		if paid != nil || signed != nil {
			t.Fatalf("re-sending active stamped paid=%v signed=%v", paid, signed)
		}
	})

	t.Run("a pending request can't start after the level changed", func(t *testing.T) {
		stuID, stuEmail := e.seedStudent(t, "Level", "Guard")
		tok := e.token(t, stuID, stuEmail)
		e.placeStudent(t, stuID, l1)
		mustEnroll(t, classA, tok)
		e.placeStudent(t, stuID, l2) // staff moved the student up a level after the request
		r := patchEnrollment(t, classA, stuID, map[string]any{"status": "active"})
		if r.code != http.StatusConflict || !strings.Contains(r.body, "level_not_eligible") {
			t.Fatalf("activating a request for the old level: want 409 level_not_eligible, got %d (%s)", r.code, r.body)
		}
	})

	t.Run("seats can't drop below the students in the class", func(t *testing.T) {
		cls := e.seedClass(t, l2, teacherID, "Guard L2 seats", "open", 5)
		for _, name := range []string{"Seat1", "Seat2"} {
			stuID, stuEmail := e.seedStudent(t, name, "Guard")
			e.placeStudent(t, stuID, l2)
			mustEnroll(t, cls, e.token(t, stuID, stuEmail))
		}
		rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls, tokAdmin, map[string]any{"seats": 1})
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "seats_below_taken") {
			t.Fatalf("seats below taken: want 409 seats_below_taken, got %d (%s)", rec.Code, rec.Body.String())
		}
		if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls, tokAdmin, map[string]any{"seats": 2}); rec.Code != http.StatusOK {
			t.Fatalf("seats equal to taken: want 200, got %d (%s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("cancelling a class frees its students", func(t *testing.T) {
		cls := e.seedClass(t, l2, teacherID, "Guard L2 cancelled", "open", 5)
		activeID, activeEmail := e.seedStudent(t, "Active", "Guard")
		pendingID, pendingEmail := e.seedStudent(t, "Pending", "Guard")
		tokActive := e.token(t, activeID, activeEmail)
		tokPending := e.token(t, pendingID, pendingEmail)
		e.placeStudent(t, activeID, l2)
		e.placeStudent(t, pendingID, l2)
		mustEnroll(t, cls, tokActive)
		mustEnroll(t, cls, tokPending)
		mustPatch(t, cls, activeID, map[string]any{"status": "active"})

		if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls, tokAdmin, map[string]any{"status": "cancelled"}); rec.Code != http.StatusOK {
			t.Fatalf("cancel class: want 200, got %d (%s)", rec.Code, rec.Body.String())
		}
		status := func(studentID string) string {
			var s string
			if err := e.pool.QueryRow(ctx, `select status from app.enrollments where class_id = $1 and student_id = $2`, cls, studentID).Scan(&s); err != nil {
				t.Fatalf("read enrollment: %v", err)
			}
			return s
		}
		if s := status(activeID); s != "withdrawn" {
			t.Fatalf("active student in a cancelled class: want withdrawn, got %s", s)
		}
		if s := status(pendingID); s != "cancelled" {
			t.Fatalf("pending request in a cancelled class: want cancelled, got %s", s)
		}
		// Both can join another class at their level.
		mustEnroll(t, classL2, tokActive)
		mustEnroll(t, classL2, tokPending)
	})

	t.Run("completing a class drops requests that never started", func(t *testing.T) {
		cls := e.seedClass(t, l2, teacherID, "Guard L2 completed", "open", 5)
		activeID, activeEmail := e.seedStudent(t, "Stays", "Guard")
		pendingID, pendingEmail := e.seedStudent(t, "Dropped", "Guard")
		e.placeStudent(t, activeID, l2)
		e.placeStudent(t, pendingID, l2)
		mustEnroll(t, cls, e.token(t, activeID, activeEmail))
		mustEnroll(t, cls, e.token(t, pendingID, pendingEmail))
		mustPatch(t, cls, activeID, map[string]any{"status": "active"})
		if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls, tokAdmin, map[string]any{"status": "completed"}); rec.Code != http.StatusOK {
			t.Fatalf("complete class: want 200, got %d (%s)", rec.Code, rec.Body.String())
		}
		var activeStatus, pendingStatus string
		if err := e.pool.QueryRow(ctx, `
			select (select status from app.enrollments where class_id = $1 and student_id = $2),
			       (select status from app.enrollments where class_id = $1 and student_id = $3)`, cls, activeID, pendingID).
			Scan(&activeStatus, &pendingStatus); err != nil {
			t.Fatalf("read enrollments: %v", err)
		}
		if activeStatus != "active" || pendingStatus != "cancelled" {
			t.Fatalf("completed class: want active student kept and request cancelled, got %s / %s", activeStatus, pendingStatus)
		}
	})
}

// TestClassDetailCanOperate checks that the class detail tells the dashboard whether to show its change buttons,
// matching what the operate routes allow.
func TestClassDetailCanOperate(t *testing.T) {
	e := openTestEnv(t)

	adminID, adminEmail := e.seedStaff(t, "admin")
	teacherID, teacherAcc := e.seedTeacher(t, "Own Teacher")
	_, otherTeacherAcc := e.seedTeacher(t, "Other Teacher")
	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	accID, accEmail := e.seedTeamStaff(t, "consultant", "accountant", []string{"surgalt"})
	viewerID, viewerEmail := e.seedTeamStaff(t, "viewer", "staff", []string{"surgalt"})

	course, _ := e.seedCourseWithSteps(t, "OP-"+time.Now().Format("150405.000"), "Operate", []string{"Ch 1"})
	cls := e.seedClass(t, course, teacherID, "Operate A", "open", 5)

	cases := []struct {
		name string
		tok  string
		want bool
	}{
		{"admin", e.token(t, adminID, adminEmail), true},
		{"surgalt manager", e.token(t, mgrID, mgrEmail), true},
		{"the class's teacher", e.token(t, teacherAcc, "own@test.local"), true},
		{"another teacher", e.token(t, otherTeacherAcc, "other@test.local"), false},
		{"surgalt accountant", e.token(t, accID, accEmail), false},
		{"viewer", e.token(t, viewerID, viewerEmail), false},
	}
	for _, c := range cases {
		rec := e.do(t, http.MethodGet, "/admin/v1/training/classes/"+cls, c.tok, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: GET class: want 200, got %d (%s)", c.name, rec.Code, rec.Body.String())
		}
		got := mustDecodeJSON[struct {
			CanOperate bool `json:"canOperate"`
		}](t, rec.Body.Bytes())
		if got.CanOperate != c.want {
			t.Fatalf("%s: canOperate = %v, want %v", c.name, got.CanOperate, c.want)
		}
		// Whatever the flag says, the operate routes agree.
		start := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Minute)
		patch := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls+"/sessions", c.tok, map[string]any{
			"title": "Check " + c.name, "startsAt": start, "endsAt": start.Add(time.Hour),
		})
		if allowed := patch.Code == http.StatusCreated; allowed != c.want {
			t.Fatalf("%s: create session answered %d, but canOperate = %v", c.name, patch.Code, c.want)
		}
	}
}
