package training_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/training"
)

func TestPR171ReviewFixes(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	tokMgr := e.token(t, mgrID, mgrEmail)

	teacherAID, teacherAAcc := e.seedTeacher(t, "Primary Teacher")
	teacherBID, teacherBAcc := e.seedTeacher(t, "Sub Teacher")
	tokTeacherB := e.token(t, teacherBAcc, "sub-teacher@test.local")

	course := mustDecodeJSON[training.TrainingCourse](t, e.do(t, http.MethodPost, "/admin/v1/training/courses", tokMgr, map[string]any{
		"levelCode": "PR171-" + uuid.NewString()[:6],
		"title":     "PR 171 Review Course",
	}).Body.Bytes())
	cls := mustDecodeJSON[training.TrainingClass](t, e.do(t, http.MethodPost, "/admin/v1/training/courses/"+course.ID+"/classes", tokMgr, map[string]any{
		"name": "PR171 Cohort", "teacherId": teacherAID, "seats": 10, "status": "in_progress",
	}).Body.Bytes())

	// Seed 3 academy students enrolled in cls with a unique tag for scoped pagination.
	stuTag := "PR171-" + uuid.NewString()[:6]
	s1, _ := e.seedStudent(t, "Alpha", "One "+stuTag)
	s2, _ := e.seedStudent(t, "Beta", "Two "+stuTag)
	s3, _ := e.seedStudent(t, "Gamma", "Three "+stuTag)
	for _, sid := range []string{s1, s2, s3} {
		e.placeStudent(t, sid, course.ID)
		if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls.ID+"/enrollments", tokMgr, map[string]any{
			"studentId": sid, "status": "active",
		}); rec.Code != http.StatusCreated {
			t.Fatalf("enroll %s: want 201, got %d (%s)", sid, rec.Code, rec.Body.String())
		}
	}

	// 1. Substitute teacher gets canOperate=true only on their own session in both
	// GET /classes/{id}/sessions and GET /classes/{id}/attendance-matrix.
	now := time.Now().UTC().Truncate(time.Minute)
	primarySess := mustDecodeJSON[training.ClassSessionItem](t, e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls.ID+"/sessions", tokMgr, map[string]any{
		"title": "Primary Lesson", "startsAt": now.Add(-4 * time.Hour), "endsAt": now.Add(-3 * time.Hour), "teacherId": teacherAID,
	}).Body.Bytes())
	subSess := mustDecodeJSON[training.ClassSessionItem](t, e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls.ID+"/sessions", tokMgr, map[string]any{
		"title": "Substitute Lesson", "startsAt": now.Add(-2 * time.Hour), "endsAt": now.Add(-1 * time.Hour), "teacherId": teacherBID,
	}).Body.Bytes())
	thirdSess := mustDecodeJSON[training.ClassSessionItem](t, e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls.ID+"/sessions", tokMgr, map[string]any{
		"title": "Third Lesson", "startsAt": now.Add(24 * time.Hour), "endsAt": now.Add(25 * time.Hour), "teacherId": teacherAID,
	}).Body.Bytes())
	_ = thirdSess

	sessResp := mustDecodeJSON[struct {
		Items []training.ClassSessionItem `json:"items"`
	}](t, e.do(t, http.MethodGet, "/admin/v1/training/classes/"+cls.ID+"/sessions", tokTeacherB, nil).Body.Bytes())
	sessOps := map[string]bool{}
	for _, s := range sessResp.Items {
		sessOps[s.ID] = s.CanOperate
	}
	if sessOps[primarySess.ID] || !sessOps[subSess.ID] {
		t.Fatalf("substitute session canOperate mismatch on /classes/{id}/sessions: primary=%v sub=%v", sessOps[primarySess.ID], sessOps[subSess.ID])
	}

	mxResp := mustDecodeJSON[training.ClassAttendanceMatrix](t, e.do(t, http.MethodGet, "/admin/v1/training/classes/"+cls.ID+"/attendance-matrix", tokTeacherB, nil).Body.Bytes())
	mxOps := map[string]bool{}
	for _, s := range mxResp.Sessions {
		mxOps[s.ID] = s.CanOperate
	}
	if mxOps[primarySess.ID] || !mxOps[subSess.ID] {
		t.Fatalf("substitute session canOperate mismatch on /attendance-matrix: primary=%v sub=%v", mxOps[primarySess.ID], mxOps[subSess.ID])
	}

	// Also verify substitute teacher can mark attendance on subSess.
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+subSess.ID+"/attendance", tokTeacherB, map[string]any{
		"marks": []map[string]any{{"accountId": s1, "mark": "late", "reason": "10 минут хоцорч орсон."}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("sub mark attendance: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 2a. Omitting `reason` (matrix click) preserves existing note.
	attKeep := mustDecodeJSON[training.SessionAttendance](t, e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+subSess.ID+"/attendance", tokTeacherB, map[string]any{
		"marks": []map[string]any{{"accountId": s1, "mark": "absent"}},
	}).Body.Bytes())
	if len(attKeep.Items) == 0 || attKeep.Items[0].Reason == nil || *attKeep.Items[0].Reason != "10 минут хоцорч орсон." {
		t.Fatalf("omitting reason wiped existing note: %+v", attKeep.Items)
	}

	// 2b. Explicit `reason: null` (list view) clears existing note.
	attClearNote := mustDecodeJSON[training.SessionAttendance](t, e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+subSess.ID+"/attendance", tokTeacherB, map[string]any{
		"marks": []map[string]any{{"accountId": s1, "mark": "absent", "reason": nil}},
	}).Body.Bytes())
	if len(attClearNote.Items) == 0 || attClearNote.Items[0].Reason != nil {
		t.Fatalf("explicit reason:null should clear note: %+v", attClearNote.Items)
	}

	// 2c. Sending `mark: null` deletes the attendance record so the session can be deleted.
	attCleared := mustDecodeJSON[training.SessionAttendance](t, e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+subSess.ID+"/attendance", tokTeacherB, map[string]any{
		"marks": []map[string]any{{"accountId": s1, "mark": nil}},
	}).Body.Bytes())
	for _, it := range attCleared.Items {
		if it.AccountID == s1 && it.Mark != nil {
			t.Fatalf("expected mark cleared to nil for %s, got %+v", s1, it)
		}
	}
	if rec := e.do(t, http.MethodDelete, "/admin/v1/training/sessions/"+subSess.ID, tokMgr, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete session after clearing last mark: want 204, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 3. Cursor pagination on /students and /sessions (ASC and unmarked DESC).
	seenStu := map[string]bool{}
	cursor := ""
	pages := 0
	for {
		path := "/admin/v1/training/students?q=" + stuTag + "&limit=2"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		page := mustDecodeJSON[struct {
			Items      []training.TrainingStudentOption `json:"items"`
			NextCursor *string                          `json:"nextCursor"`
		}](t, e.do(t, http.MethodGet, path, tokMgr, nil).Body.Bytes())
		pages++
		for _, it := range page.Items {
			if seenStu[it.AccountID] {
				t.Fatalf("duplicate student across pages: %s", it.AccountID)
			}
			seenStu[it.AccountID] = true
		}
		if page.NextCursor == nil {
			break
		}
		cursor = *page.NextCursor
		if pages > 20 {
			t.Fatalf("students pagination did not terminate")
		}
	}
	for _, sid := range []string{s1, s2, s3} {
		if !seenStu[sid] {
			t.Fatalf("missing student %s after paginating /students", sid)
		}
	}
	if pages < 2 {
		t.Fatalf("expected at least 2 pages for limit=2 with >=3 students, got %d", pages)
	}

	// /sessions pagination scoped to cls (has primarySess and thirdSess = 2 sessions; limit=1 -> 2 pages).
	sessSeen := map[string]bool{}
	sCur := ""
	sPages := 0
	for {
		path := "/admin/v1/training/sessions?classId=" + cls.ID + "&limit=1"
		if sCur != "" {
			path += "&cursor=" + sCur
		}
		page := mustDecodeJSON[struct {
			Items      []training.AdminTrainingSession `json:"items"`
			NextCursor *string                         `json:"nextCursor"`
		}](t, e.do(t, http.MethodGet, path, tokMgr, nil).Body.Bytes())
		sPages++
		for _, it := range page.Items {
			if sessSeen[it.ID] {
				t.Fatalf("duplicate session across pages: %s", it.ID)
			}
			sessSeen[it.ID] = true
		}
		if page.NextCursor == nil {
			break
		}
		sCur = *page.NextCursor
		if sPages > 10 {
			t.Fatalf("sessions pagination did not terminate")
		}
	}
	if sPages != 2 || !sessSeen[primarySess.ID] || !sessSeen[thirdSess.ID] {
		t.Fatalf("expected 2 session pages containing both sessions, got pages=%d seen=%+v", sPages, sessSeen)
	}

	// Also verify bad cursor returns 400 on both endpoints.
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/students?cursor=!!!bad!!!", tokMgr, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid students cursor: want 400, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/sessions?cursor=!!!bad!!!", tokMgr, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid sessions cursor: want 400, got %d", rec.Code)
	}

	// 4. paymentReportedAt returned on GET /admin/v1/training/students/{studentId}.
	reportedAt := time.Now().UTC().Truncate(time.Second)
	if _, err := e.pool.Exec(ctx, `
		insert into app.student_contracts
			(student_id, training_class_id, template_version, title, body, body_sha256, signer_name, signature_svg, signed_at, payment_reported_at)
		values ($1, $2, 'draft-2026-12-training', 'Training Contract', '{}'::jsonb, 'abc', 'Alpha One', '<svg/>', $3, $3)`,
		s1, cls.ID, reportedAt); err != nil {
		t.Fatalf("insert student_contract: %v", err)
	}
	detail := mustDecodeJSON[training.AdminTrainingStudentDetail](t, e.do(t, http.MethodGet, "/admin/v1/training/students/"+s1, tokMgr, nil).Body.Bytes())
	if len(detail.Enrollments) != 1 || detail.Enrollments[0].PaymentReportedAt == nil {
		t.Fatalf("expected paymentReportedAt on AdminStudentEnrollment, got %+v", detail.Enrollments)
	}
	if !detail.Enrollments[0].PaymentReportedAt.Equal(reportedAt) {
		t.Fatalf("paymentReportedAt mismatch: want %v, got %v", reportedAt, detail.Enrollments[0].PaymentReportedAt)
	}

	// Unused import guard for teacherAAcc.
	_ = teacherAAcc
}
