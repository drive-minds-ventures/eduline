package training_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/training"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
)

func mustDecodeJSON[T any](t *testing.T, data []byte) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("unmarshal %T: %v (raw=%s)", out, err, string(data))
	}
	return out
}

func TestAdminAuditTrail(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	adminID, adminEmail := e.seedStaff(t, "admin")
	viewerID, viewerEmail := e.seedStaff(t, "viewer")
	teacherID, _ := e.seedTeacher(t, "Audit Teacher")
	stuPassID, stuPassEmail := e.seedStudent(t, "Pass", "Audit")
	stuFailID, stuFailEmail := e.seedStudent(t, "Fail", "Audit")
	stuCancelID, stuCancelEmail := e.seedStudent(t, "Cancel", "Audit")

	tokAdmin := e.token(t, adminID, adminEmail)
	tokViewer := e.token(t, viewerID, viewerEmail)
	tokPass := e.token(t, stuPassID, stuPassEmail)
	tokFail := e.token(t, stuFailID, stuFailEmail)
	tokCancel := e.token(t, stuCancelID, stuCancelEmail)

	// 1. Schedule type: create + update; viewer 403 and duplicate 409 must not write audit entries.
	stCode := "aud-" + uuid.NewString()[:8]
	rec := e.do(t, http.MethodPost, "/admin/v1/training/schedule-types", tokAdmin, map[string]any{
		"code": stCode, "label": "Audit Sched", "sortOrder": 50, "comingSoon": true,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create schedule-type: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	st := mustDecodeJSON[training.TrainingScheduleType](t, rec.Body.Bytes())

	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/schedule-types/"+st.ID, tokViewer, map[string]any{"comingSoon": false}); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer patch schedule-type: want 403, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/schedule-types", tokAdmin, map[string]any{
		"code": stCode, "label": "Dup",
	}); rec.Code != http.StatusConflict {
		t.Fatalf("dup schedule-type: want 409, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/schedule-types/"+st.ID, tokAdmin, map[string]any{
		"label": "Audit Sched Updated", "comingSoon": false,
	}); rec.Code != http.StatusOK {
		t.Fatalf("patch schedule-type: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 2. Courses: create L2 (terminal, nextCourseId=nil) + L1 (chained -> L2), update L1.
	rec = e.do(t, http.MethodPost, "/admin/v1/training/courses", tokAdmin, map[string]any{
		"levelCode": "AL2-" + uuid.NewString()[:8], "title": "Audit L2", "sortOrder": 20,
		"steps": []map[string]string{{"title": "Unit 1"}},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create L2: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	courseL2 := mustDecodeJSON[training.TrainingCourse](t, rec.Body.Bytes())

	rec = e.do(t, http.MethodPost, "/admin/v1/training/courses", tokAdmin, map[string]any{
		"levelCode": "AL1-" + uuid.NewString()[:8], "title": "Audit L1", "sortOrder": 10,
		"nextCourseId": courseL2.ID,
		"steps":        []map[string]string{{"title": "Unit 1"}, {"title": "Exam"}},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create L1: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	courseL1 := mustDecodeJSON[training.TrainingCourse](t, rec.Body.Bytes())

	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/courses/"+courseL1.ID, tokAdmin, map[string]any{
		"title": "Audit L1 Renamed", "mode": "hybrid",
	}); rec.Code != http.StatusOK {
		t.Fatalf("patch L1: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	// Bad self-link 400 must not emit an audit row.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/courses/"+courseL1.ID, tokAdmin, map[string]any{
		"nextCourseId": courseL1.ID,
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("self-link course: want 400, got %d", rec.Code)
	}

	// 3. Classes: create + update on L1 (including schedule map change) and create on terminal L2.
	rec = e.do(t, http.MethodPost, "/admin/v1/training/courses/"+courseL1.ID+"/classes", tokAdmin, map[string]any{
		"name": "Audit Class", "scheduleTypeId": st.ID, "teacherId": teacherID, "seats": 8, "status": "open",
		"schedule": map[string]any{"days": []string{"Mon", "Wed"}},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create class L1: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	cls := mustDecodeJSON[training.TrainingClass](t, rec.Body.Bytes())

	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls.ID, tokAdmin, map[string]any{
		"seats": 12, "startsOn": "2027-01-15", "schedule": map[string]any{"days": []string{"Tue", "Thu"}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("patch class L1: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	rec = e.do(t, http.MethodPost, "/admin/v1/training/courses/"+courseL2.ID+"/classes", tokAdmin, map[string]any{
		"name": "Audit Class L2", "scheduleTypeId": st.ID, "teacherId": teacherID, "seats": 8, "status": "open",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create class L2: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	clsL2 := mustDecodeJSON[training.TrainingClass](t, rec.Body.Bytes())

	// 4. Placement assessments: schedule -> complete (L2) -> re-place (L1), plus cancel (stuCancel).
	rec = e.do(t, http.MethodPost, "/v1/training/assessments", tokPass, map[string]string{"format": "online"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("request pass assessment: want 201, got %d", rec.Code)
	}
	assessPass := mustDecodeJSON[training.PlacementAssessment](t, rec.Body.Bytes())

	schedAt := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second)
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/assessments/"+assessPass.ID, tokAdmin, map[string]any{
		"status": "scheduled", "scheduledAt": schedAt, "testUrl": "https://test.eduline.mn/a1",
	}); rec.Code != http.StatusOK {
		t.Fatalf("schedule assessment: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/assessments/"+assessPass.ID, tokAdmin, map[string]any{
		"status": "completed", "placedCourseId": courseL2.ID,
	}); rec.Code != http.StatusOK {
		t.Fatalf("complete assessment initial: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/assessments/"+assessPass.ID, tokAdmin, map[string]any{
		"status": "completed", "placedCourseId": courseL1.ID,
	}); rec.Code != http.StatusOK {
		t.Fatalf("re-place completed assessment: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	rec = e.do(t, http.MethodPost, "/v1/training/assessments", tokCancel, map[string]string{"format": "in_person"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("request cancel assessment: want 201, got %d", rec.Code)
	}
	assessCancel := mustDecodeJSON[training.PlacementAssessment](t, rec.Body.Bytes())
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/assessments/"+assessCancel.ID, tokAdmin, map[string]any{
		"status": "cancelled",
	}); rec.Code != http.StatusOK {
		t.Fatalf("cancel assessment: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 5. Enrollments: activate + pause (persisted paid/contracted stays true) + reactivate.
	e.placeStudent(t, stuFailID, courseL1.ID)
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+cls.ID+"/enroll", tokPass, nil); rec.Code != http.StatusCreated {
		t.Fatalf("enroll pass student: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+cls.ID+"/enroll", tokFail, nil); rec.Code != http.StatusCreated {
		t.Fatalf("enroll fail student: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	for _, body := range []map[string]any{
		{"status": "active", "markPaid": true, "markContracted": true},
		{"status": "paused"},
		{"status": "active"},
	} {
		if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls.ID+"/enrollments/"+stuPassID, tokAdmin, body); rec.Code != http.StatusOK {
			t.Fatalf("patch pass student %v: want 200, got %d (%s)", body, rec.Code, rec.Body.String())
		}
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls.ID+"/enrollments/"+stuFailID, tokAdmin, map[string]any{
		"status": "active",
	}); rec.Code != http.StatusOK {
		t.Fatalf("activate fail student: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 6. Attendance: create session, empty marks is a no-op (zero attendance audit rows); non-empty marks logs {accountId, mark} without reason.
	dayStart := time.Date(2027, 1, 16, 1, 0, 0, 0, time.UTC)
	rec = e.do(t, http.MethodPost, "/admin/v1/training/classes/"+cls.ID+"/sessions", tokAdmin, map[string]any{
		"title": "Audit Session", "startsAt": dayStart, "endsAt": dayStart.Add(2 * time.Hour),
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create audit session: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	auditSess := mustDecodeJSON[training.ClassSessionItem](t, rec.Body.Bytes())
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+auditSess.ID+"/attendance", tokAdmin, map[string]any{
		"marks": []any{},
	}); rec.Code != http.StatusOK {
		t.Fatalf("empty attendance PUT: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+auditSess.ID+"/attendance", tokAdmin, map[string]any{
		"marks": []map[string]any{
			{"accountId": stuPassID, "mark": "present"},
			{"accountId": stuFailID, "mark": "absent", "reason": "Private medical note"},
		},
	}); rec.Code != http.StatusOK {
		t.Fatalf("save attendance: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 7. Grade exams: L1 pass unlocks L2; L1 fail pins L1; terminal L2 pass clears eligibleCourseId to null.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls.ID+"/enrollments/"+stuPassID, tokAdmin, map[string]any{
		"examResult": "passed",
	}); rec.Code != http.StatusOK {
		t.Fatalf("grade L1 passed: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+cls.ID+"/enrollments/"+stuFailID, tokAdmin, map[string]any{
		"examResult": "failed",
	}); rec.Code != http.StatusOK {
		t.Fatalf("grade L1 failed: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+clsL2.ID+"/enroll", tokPass, nil); rec.Code != http.StatusCreated {
		t.Fatalf("enroll terminal L2: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+clsL2.ID+"/enrollments/"+stuPassID, tokAdmin, map[string]any{
		"status": "active",
	}); rec.Code != http.StatusOK {
		t.Fatalf("activate terminal L2: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+clsL2.ID+"/enrollments/"+stuPassID, tokAdmin, map[string]any{
		"examResult": "passed",
	}); rec.Code != http.StatusOK {
		t.Fatalf("grade terminal L2 passed: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 8. Close L2 class and archive courseL2 -> training.course.archive.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+clsL2.ID, tokAdmin, map[string]any{
		"status": "completed",
	}); rec.Code != http.StatusOK {
		t.Fatalf("close class L2: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/courses/"+courseL2.ID, tokAdmin, map[string]any{
		"archived": true,
	}); rec.Code != http.StatusNoContent {
		t.Fatalf("archive L2: want 204, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Assert viewer wrote ZERO audit rows (non-vacuous check on viewerID directly).
	viewerEntries, err := audit.List(ctx, e.pool, audit.Filter{ActorID: viewerID, Limit: 50})
	if err != nil {
		t.Fatalf("audit.List viewer: %v", err)
	}
	if len(viewerEntries) != 0 {
		t.Fatalf("viewer 403 must write 0 audit rows, got %d: %+v", len(viewerEntries), viewerEntries)
	}

	// Assert every training mutation wrote its expected audit row with exact action, target, actor, and data.
	entries, err := audit.List(ctx, e.pool, audit.Filter{ActionPrefix: "training.", ActorID: adminID, Limit: 100})
	if err != nil {
		t.Fatalf("audit.List admin: %v", err)
	}

	findAll := func(action, target string) []audit.Entry {
		var out []audit.Entry
		for _, en := range entries {
			if en.Action == action && en.Target == target {
				out = append(out, en)
			}
		}
		return out
	}
	mustOne := func(action, target string) map[string]any {
		t.Helper()
		got := findAll(action, target)
		if len(got) != 1 {
			t.Fatalf("audit (%s, %s): want 1 row, got %d", action, target, len(got))
		}
		if got[0].ActorID == nil || *got[0].ActorID != adminID {
			t.Fatalf("audit (%s, %s): wrong actor %v", action, target, got[0].ActorID)
		}
		return mustDecodeJSON[map[string]any](t, got[0].Data)
	}

	// Schedule type create + update (dup 409 did not add a 2nd create).
	mustOne("training.schedule-type.create", "training:schedule-type:"+st.ID)
	stUpd := mustOne("training.schedule-type.update", "training:schedule-type:"+st.ID)
	if before, ok := stUpd["before"].(map[string]any); !ok || before["comingSoon"] != true || before["label"] != "Audit Sched" {
		t.Fatalf("schedule-type update wrong before snapshot: %+v", stUpd)
	}
	if after, ok := stUpd["after"].(map[string]any); !ok || after["comingSoon"] != false || after["label"] != "Audit Sched Updated" {
		t.Fatalf("schedule-type update wrong after snapshot: %+v", stUpd)
	}

	// Courses create, update (both before & after checked; 400 self-link did not add a 2nd update), archive.
	mustOne("training.course.create", "training:course:"+courseL1.ID)
	mustOne("training.course.create", "training:course:"+courseL2.ID)
	cUpd := mustOne("training.course.update", "training:course:"+courseL1.ID)
	if before, ok := cUpd["before"].(map[string]any); !ok || before["title"] != "Audit L1" || before["mode"] != nil {
		t.Fatalf("course update wrong before snapshot: %+v", cUpd)
	}
	if after, ok := cUpd["after"].(map[string]any); !ok || after["title"] != "Audit L1 Renamed" || after["mode"] != "hybrid" {
		t.Fatalf("course update wrong after snapshot: %+v", cUpd)
	}
	mustOne("training.course.archive", "training:course:"+courseL2.ID)

	// Class create + update (both before & after checked, including non-aliased schedule map).
	clCreate := mustOne("training.class.create", "training:class:"+cls.ID)
	if clCreate["courseId"] != courseL1.ID || clCreate["teacherId"] != teacherID {
		t.Fatalf("class create missing courseId/teacherId: %+v", clCreate)
	}
	clUpd := mustOne("training.class.update", "training:class:"+cls.ID)
	beforeCls, okB := clUpd["before"].(map[string]any)
	afterCls, okA := clUpd["after"].(map[string]any)
	if !okB || !okA || beforeCls["seats"] != float64(8) || beforeCls["startsOn"] != nil || afterCls["seats"] != float64(12) || afterCls["startsOn"] != "2027-01-15" {
		t.Fatalf("class update wrong before/after: %+v", clUpd)
	}
	beforeDays, _ := json.Marshal(beforeCls["schedule"])
	afterDays, _ := json.Marshal(afterCls["schedule"])
	if !strings.Contains(string(beforeDays), "Mon") || !strings.Contains(string(afterDays), "Tue") {
		t.Fatalf("class schedule before/after aliased or wrong: before=%s after=%s", beforeDays, afterDays)
	}

	// Assessments: schedule, initial complete (beforePlacedCourseId=nil), re-place complete (beforePlacedCourseId=courseL2), cancel.
	aSched := mustOne("training.assessment.schedule", "training:assessment:"+assessPass.ID)
	if aSched["scheduledAt"] == nil || aSched["beforeStatus"] != "requested" {
		t.Fatalf("assessment schedule missing fields: %+v", aSched)
	}
	if _, hasURL := aSched["testUrl"]; hasURL {
		t.Fatalf("assessment schedule unexpectedly logged testUrl: %+v", aSched)
	}
	aComps := findAll("training.assessment.complete", "training:assessment:"+assessPass.ID)
	if len(aComps) != 2 {
		t.Fatalf("assessment complete rows: want 2 (initial + re-place), got %d", len(aComps))
	}
	// audit.List returns newest first: aComps[0] is re-place, aComps[1] is initial complete.
	rePlace := mustDecodeJSON[map[string]any](t, aComps[0].Data)
	initComp := mustDecodeJSON[map[string]any](t, aComps[1].Data)
	if initComp["beforeStatus"] != "scheduled" || initComp["beforePlacedCourseId"] != nil || initComp["placedCourseId"] != courseL2.ID {
		t.Fatalf("initial assessment complete wrong payload: %+v", initComp)
	}
	if rePlace["beforeStatus"] != "completed" || rePlace["beforePlacedCourseId"] != courseL2.ID || rePlace["placedCourseId"] != courseL1.ID {
		t.Fatalf("re-placed assessment complete wrong payload: %+v", rePlace)
	}
	mustOne("training.assessment.cancel", "training:assessment:"+assessCancel.ID)

	// Enrollment updates (pause keeps persisted paid=true, contracted=true) + exam pass, fail, and terminal pass.
	passUpds := findAll("training.enrollment.update", "training:enrollment:"+cls.ID+":"+stuPassID)
	if len(passUpds) != 3 {
		t.Fatalf("pass student enrollment updates: want 3 (activate, pause, reactivate), got %d", len(passUpds))
	}
	var sawPausedWithPaid bool
	for _, en := range passUpds {
		m := mustDecodeJSON[map[string]any](t, en.Data)
		if m["status"] == "paused" && m["paid"] == true && m["contracted"] == true {
			sawPausedWithPaid = true
		}
	}
	if !sawPausedWithPaid {
		t.Fatalf("expected paused enrollment audit entry to reflect persisted paid=true & contracted=true")
	}

	passGrade := mustOne("training.enrollment.grade", "training:enrollment:"+cls.ID+":"+stuPassID)
	if passGrade["examResult"] != "passed" || passGrade["eligibleCourseId"] != courseL2.ID {
		t.Fatalf("pass grade wrong eligibleCourseId: %+v", passGrade)
	}
	failGrade := mustOne("training.enrollment.grade", "training:enrollment:"+cls.ID+":"+stuFailID)
	if failGrade["examResult"] != "failed" || failGrade["eligibleCourseId"] != courseL1.ID {
		t.Fatalf("fail grade wrong eligibleCourseId: %+v", failGrade)
	}
	termGrade := mustOne("training.enrollment.grade", "training:enrollment:"+clsL2.ID+":"+stuPassID)
	eligVal, hasEligKey := termGrade["eligibleCourseId"]
	if termGrade["examResult"] != "passed" || termGrade["beforeStatus"] != "active" || termGrade["status"] != "completed" || !hasEligKey || eligVal != nil {
		t.Fatalf("terminal grade must set eligibleCourseId=null: %+v", termGrade)
	}

	// Session create + attendance: exactly 1 attendance row (empty marks skipped), exact per-student {accountId, mark} pairs, no free-text reason.
	mustOne("training.session.create", "training:session:"+auditSess.ID)
	attData := mustOne("training.attendance.save", "training:attendance:"+auditSess.ID)
	if attData["count"] != float64(2) {
		t.Fatalf("attendance save wrong count: %+v", attData)
	}
	rawAtt, _ := json.Marshal(attData)
	if strings.Contains(string(rawAtt), "Private medical note") {
		t.Fatalf("attendance audit log leaked free-text reason: %s", string(rawAtt))
	}
	gotMarks := map[string]string{}
	marksList, ok := attData["marks"].([]any)
	if !ok || len(marksList) != 2 {
		t.Fatalf("attendance marks wrong shape: %+v", attData["marks"])
	}
	for _, item := range marksList {
		m, _ := item.(map[string]any)
		acc, _ := m["accountId"].(string)
		mk, _ := m["mark"].(string)
		gotMarks[acc] = mk
	}
	if gotMarks[stuPassID] != "present" || gotMarks[stuFailID] != "absent" {
		t.Fatalf("attendance marks mismatch: got %+v", gotMarks)
	}

	// Total row count: 2 sched + 4 course + 4 class (create L1, patch L1, create L2, close L2)
	// + 4 assess (schedule, complete, re-place, cancel) + 5 enroll update (3 pass L1 + 1 fail L1 + 1 pass L2)
	// + 3 enroll grade (L1 pass, L1 fail, L2 terminal pass) + 1 session create + 1 att = 24.
	if len(entries) != 24 {
		t.Fatalf("unexpected total training audit rows for admin: want 24, got %d", len(entries))
	}
}
