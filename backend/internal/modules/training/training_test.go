package training_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/training"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/mail"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/push"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/server"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

const testJWTSecret = "test-only-jwt-secret-0123456789abcdef"

type testEnv struct {
	pool     *pgxpool.Pool
	verifier *auth.Verifier
	router   http.Handler
	app      *server.App
}

func openTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dsn := testutil.DSN(t) // this package's own database, migrated
	ctx := context.Background()
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(pool.Close)

	v, err := auth.NewVerifier(auth.Options{Secret: testJWTSecret, Issuer: "eduline", Audience: "eduline-app"})
	if err != nil {
		t.Fatalf("verifier: %v", err)
	}
	store, err := storage.New(storage.Options{})
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	d := &deps.Deps{
		Config:  config.Config{Env: "test", CORSOrigins: []string{"*"}},
		DB:      pool,
		Bitrix:  bitrix.New(bitrix.Options{}),
		Jobs:    jobs.New(pool),
		Storage: store,
		Push:    push.New("log", ""),
		Mail:    mail.Log("test@eduline.mn"),
	}
	app := server.New(d, v)
	return &testEnv{pool: pool, verifier: v, router: app.Router, app: app}
}

func (e *testEnv) token(t *testing.T, accountID, email string) string {
	t.Helper()
	tok, _, err := e.verifier.Issue(accountID, email, time.Hour)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	return tok
}

func (e *testEnv) do(t *testing.T, method, path, tok string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func (e *testEnv) seedStudent(t *testing.T, first, last string) (string, string) {
	t.Helper()
	ctx := context.Background()
	id := uuid.NewString()
	email := "stu-" + id[:8] + "@test.local"
	if _, err := e.pool.Exec(ctx, `insert into app.accounts (id, kind, email) values ($1, 'student', $2)`, id, email); err != nil {
		t.Fatalf("insert student account: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `insert into app.students (account_id, first_name, last_name, group_id) values ($1, $2, $3, 'academy')`, id, first, last); err != nil {
		t.Fatalf("insert student: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `insert into app.student_programs (student_id, group_id, status) values ($1, 'academy', 'active')`, id); err != nil {
		t.Fatalf("insert student program: %v", err)
	}
	return id, email
}

func (e *testEnv) seedAccount(t *testing.T, kind string) (string, string) {
	t.Helper()
	ctx := context.Background()
	id := uuid.NewString()
	email := kind + "-" + id[:8] + "@test.local"
	if _, err := e.pool.Exec(ctx, `insert into app.accounts (id, kind, email) values ($1, $2, $3)`, id, kind, email); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	return id, email
}

func (e *testEnv) seedTeacher(t *testing.T, name string) (teacherID, accountID string) {
	t.Helper()
	ctx := context.Background()
	accountID, _ = e.seedAccount(t, "staff")
	if _, err := e.pool.Exec(ctx, `insert into app.staff_members (account_id, role, dashboard_role, teams, active) values ($1, 'consultant', 'staff', array['surgalt'], true)`, accountID); err != nil {
		t.Fatalf("insert staff_member: %v", err)
	}
	teacherID = uuid.NewString()
	if _, err := e.pool.Exec(ctx, `insert into app.teachers (id, account_id, full_name) values ($1, $2, $3)`, teacherID, accountID, name); err != nil {
		t.Fatalf("insert teacher: %v", err)
	}
	return teacherID, accountID
}

func (e *testEnv) seedStaff(t *testing.T, role string) (string, string) {
	t.Helper()
	ctx := context.Background()
	id, email := e.seedAccount(t, "staff")
	if _, err := e.pool.Exec(ctx, `insert into app.staff_members (account_id, role, active) values ($1, $2, true)`, id, role); err != nil {
		t.Fatalf("insert staff_member %s: %v", role, err)
	}
	return id, email
}

func (e *testEnv) placeStudent(t *testing.T, studentID, courseID string) {
	t.Helper()
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `
		update app.students
		set eligible_course_id = $2, eligibility_source = 'assessment', eligibility_updated_at = now()
		where account_id = $1`, studentID, courseID); err != nil {
		t.Fatalf("place student: %v", err)
	}
}

func (e *testEnv) seedCourseWithSteps(t *testing.T, code, title string, stepTitles []string) (courseID string, stepIDs []string) {
	t.Helper()
	ctx := context.Background()
	courseID = uuid.NewString()
	if _, err := e.pool.Exec(ctx, `
		insert into app.courses (id, level_code, title, description, mode, active)
		values ($1, $2, $3, 'desc', 'hybrid', true)`, courseID, code, title); err != nil {
		t.Fatalf("insert course: %v", err)
	}
	for i, st := range stepTitles {
		sid := uuid.NewString()
		if _, err := e.pool.Exec(ctx, `
			insert into app.curriculum_steps (id, course_id, step_order, title) values ($1, $2, $3, $4)`,
			sid, courseID, i+1, st); err != nil {
			t.Fatalf("insert step: %v", err)
		}
		stepIDs = append(stepIDs, sid)
	}
	return courseID, stepIDs
}

func (e *testEnv) seedClass(t *testing.T, courseID, teacherID, name, status string, seats int) string {
	t.Helper()
	ctx := context.Background()
	id := uuid.NewString()
	if _, err := e.pool.Exec(ctx, `
		insert into app.course_classes (id, course_id, teacher_id, name, seats, status, schedule)
		values ($1, $2, $3, $4, $5, $6, '{"days":"Mon-Thu","time":"18:30"}')`,
		id, courseID, teacherID, name, seats, status); err != nil {
		t.Fatalf("insert class: %v", err)
	}
	return id
}

/* ───────────── 1. Schema Constraints & ON DELETE RESTRICT Proof ───────────── */

func TestSchemaConstraintsAndRestrict(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	teacherID, teacherAccID := e.seedTeacher(t, "Teacher Kim")
	studentID, _ := e.seedStudent(t, "Bat", "Erdene")
	codeA := "LVL-" + uuid.NewString()[:8]
	courseA, stepsA := e.seedCourseWithSteps(t, codeA, "Course A", []string{"Unit 1", "Unit 2"})
	courseB, stepsB := e.seedCourseWithSteps(t, "LVL-"+uuid.NewString()[:8], "Course B", []string{"Other 1"})
	classID := e.seedClass(t, courseA, teacherID, "Evening", "open", 10)

	// 1. ends_at <= starts_at must be rejected.
	now := time.Now().UTC()
	if _, err := e.pool.Exec(ctx, `
		insert into app.class_sessions (class_id, teacher_id, starts_at, ends_at)
		values ($1, $2, $3, $4)`, classID, teacherID, now, now.Add(-time.Hour)); err == nil {
		t.Fatal("expected check constraint error for ends_at <= starts_at, got nil")
	}

	// 2. Duplicate (course_id, step_order) must be rejected.
	if _, err := e.pool.Exec(ctx, `
		insert into app.curriculum_steps (course_id, step_order, title)
		values ($1, 1, 'Duplicate order')`, courseA); err == nil {
		t.Fatal("expected unique error for duplicate (course_id, step_order)")
	}

	// 3. Duplicate active level_code rejected, but allowed once original is soft-deleted.
	if _, err := e.pool.Exec(ctx, `
		insert into app.courses (level_code, title) values ($1, 'Dup')`, codeA); err == nil {
		t.Fatal("expected unique index violation for active level_code")
	}
	tempCode := "SOFT-" + uuid.NewString()[:8]
	tempCourseID := uuid.NewString()
	if _, err := e.pool.Exec(ctx, `insert into app.courses (id, level_code, title) values ($1, $2, 'Old')`, tempCourseID, tempCode); err != nil {
		t.Fatalf("insert temp course: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `update app.courses set deleted_at = now() where id = $1`, tempCourseID); err != nil {
		t.Fatalf("soft delete temp course: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `insert into app.courses (level_code, title) values ($1, 'Reused')`, tempCode); err != nil {
		t.Fatalf("expected level_code reuse after soft-delete to succeed: %v", err)
	}

	// 4. Cross-course last_completed_step_id must be rejected by composite FK.
	if _, err := e.pool.Exec(ctx, `
		insert into app.student_progress (student_id, course_id, last_completed_step_id, status)
		values ($1, $2, $3, 'in_progress')`, studentID, courseA, stepsB[0]); err == nil {
		t.Fatal("expected FK rejection when last_completed_step_id belongs to another course")
	}
	_ = courseB

	// 5. Valid enrollment, session, attendance, and progress.
	if _, err := e.pool.Exec(ctx, `insert into app.enrollments (class_id, student_id, status) values ($1, $2, 'active')`, classID, studentID); err != nil {
		t.Fatalf("insert enrollment: %v", err)
	}
	sessionID := uuid.NewString()
	if _, err := e.pool.Exec(ctx, `
		insert into app.class_sessions (id, class_id, teacher_id, title, starts_at, ends_at)
		values ($1, $2, $3, 'Lesson 1', $4, $5)`, sessionID, classID, teacherID, now.Add(-2*time.Hour), now.Add(-time.Hour)); err != nil {
		t.Fatalf("insert session: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `
		insert into app.attendance_records (session_id, student_id, status, recorded_by)
		values ($1, $2, 'present', $3)`, sessionID, studentID, teacherAccID); err != nil {
		t.Fatalf("insert attendance: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `
		insert into app.student_progress (student_id, course_id, last_completed_step_id, status, updated_by)
		values ($1, $2, $3, 'in_progress', $4)`, studentID, courseA, stepsA[0], teacherAccID); err != nil {
		t.Fatalf("insert progress: %v", err)
	}

	// 6. Safety proof: hard delete of app.accounts is BLOCKED by ON DELETE RESTRICT on training history,
	// whereas soft delete (accounts.deleted_at = now()) succeeds.
	if _, err := e.pool.Exec(ctx, `delete from app.accounts where id = $1`, studentID); err == nil {
		t.Fatal("expected ON DELETE RESTRICT to block hard delete of student account with training records")
	}
	if _, err := e.pool.Exec(ctx, `delete from app.course_classes where id = $1`, classID); err == nil {
		t.Fatal("expected ON DELETE RESTRICT to block hard delete of class with sessions/enrollments")
	}
	if _, err := e.pool.Exec(ctx, `update app.accounts set deleted_at = now() where id = $1`, studentID); err != nil {
		t.Fatalf("expected soft delete to succeed: %v", err)
	}
}

/* ───────────── 2. Student Endpoints, Pagination, Enrollment & RBAC ───────────── */

func TestStudentTrainingFlowAndRBAC(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	teacherID, teacherAccID := e.seedTeacher(t, "Park Seonsaengnim")
	studentAID, studentAEmail := e.seedStudent(t, "Temuulen", "B")
	studentBID, studentBEmail := e.seedStudent(t, "Nomin", "D")
	guardianID, guardianEmail := e.seedAccount(t, "guardian")
	staffID, staffEmail := e.seedAccount(t, "staff")

	courseID, steps := e.seedCourseWithSteps(t, "SJ-"+uuid.NewString()[:6], "Sejong 1A", []string{"Step 1", "Step 2", "Step 3"})
	activeClassID := e.seedClass(t, courseID, teacherID, "Active Evening", "in_progress", 15)
	openClassID := e.seedClass(t, courseID, teacherID, "Open Morning", "open", 1)

	if _, err := e.pool.Exec(ctx, `insert into app.enrollments (class_id, student_id, status) values ($1, $2, 'active')`, activeClassID, studentAID); err != nil {
		t.Fatalf("enroll A: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `
		insert into app.student_progress (student_id, course_id, last_completed_step_id, status, updated_by)
		values ($1, $2, $3, 'in_progress', $4)`, studentAID, courseID, steps[1], teacherAccID); err != nil {
		t.Fatalf("seed progress: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	// Seed 6 upcoming sessions + 1 cancelled upcoming session; /training/me must return at most 5 non-cancelled.
	for i := 1; i <= 6; i++ {
		st := now.Add(time.Duration(i*24) * time.Hour)
		if _, err := e.pool.Exec(ctx, `
			insert into app.class_sessions (class_id, teacher_id, title, starts_at, ends_at, location_or_link, status)
			values ($1, $2, $3, $4, $5, 'Room 302', 'scheduled')`,
			activeClassID, teacherID, "Upcoming "+string(rune('0'+i)), st, st.Add(2*time.Hour)); err != nil {
			t.Fatalf("seed upcoming session: %v", err)
		}
	}
	if _, err := e.pool.Exec(ctx, `
		insert into app.class_sessions (class_id, teacher_id, title, starts_at, ends_at, status)
		values ($1, $2, 'Cancelled', $3, $4, 'cancelled')`,
		activeClassID, teacherID, now.Add(12*time.Hour), now.Add(14*time.Hour)); err != nil {
		t.Fatalf("seed cancelled session: %v", err)
	}

	// Seed 3 past sessions with mixed attendance states.
	pastStates := []struct {
		offset time.Duration
		status string
		note   string
	}{
		{-72 * time.Hour, "present", "Great work"},
		{-48 * time.Hour, "late", "5 min late"},
		{-24 * time.Hour, "absent", "Missed class"},
	}
	for _, ps := range pastStates {
		sid := uuid.NewString()
		st := now.Add(ps.offset)
		if _, err := e.pool.Exec(ctx, `
			insert into app.class_sessions (id, class_id, teacher_id, title, starts_at, ends_at, status)
			values ($1, $2, $3, 'Past lesson', $4, $5, 'completed')`,
			sid, activeClassID, teacherID, st, st.Add(2*time.Hour)); err != nil {
			t.Fatalf("seed past session: %v", err)
		}
		if _, err := e.pool.Exec(ctx, `
			insert into app.attendance_records (session_id, student_id, status, note, recorded_by)
			values ($1, $2, $3, $4, $5)`,
			sid, studentAID, ps.status, ps.note, teacherAccID); err != nil {
			t.Fatalf("seed attendance: %v", err)
		}
	}

	// Seed Student C (placed in courseID with no active enrollment) for open-class enrollment & capacity tests.
	studentCID, studentCEmail := e.seedStudent(t, "Sarnai", "T")
	e.placeStudent(t, studentAID, courseID)
	e.placeStudent(t, studentBID, courseID)
	e.placeStudent(t, studentCID, courseID)

	tokA := e.token(t, studentAID, studentAEmail)
	tokB := e.token(t, studentBID, studentBEmail)
	tokC := e.token(t, studentCID, studentCEmail)
	tokGuardian := e.token(t, guardianID, guardianEmail)
	tokStaff := e.token(t, staffID, staffEmail)

	// GET /v1/training/me
	rec := e.do(t, http.MethodGet, "/v1/training/me", tokA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/training/me: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var me training.TrainingMe
	if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil {
		t.Fatalf("decode /training/me: %v", err)
	}
	if me.Profile.FullName != "Temuulen B" || me.Profile.TrainingStatus != "active" {
		t.Fatalf("unexpected profile: %+v", me.Profile)
	}
	if len(me.UpcomingSessions) != 5 {
		t.Fatalf("want 5 upcoming sessions, got %d", len(me.UpcomingSessions))
	}
	for _, s := range me.UpcomingSessions {
		if s.Status == "cancelled" {
			t.Fatal("cancelled session leaked into upcomingSessions")
		}
	}
	if len(me.Progress) != 1 || me.Progress[0].CompletedSteps != 2 || me.Progress[0].TotalSteps != 3 {
		t.Fatalf("unexpected progress: %+v", me.Progress)
	}
	if !me.Progress[0].Steps[0].Completed || !me.Progress[0].Steps[1].Completed || me.Progress[0].Steps[2].Completed {
		t.Fatalf("unexpected step completion flags: %+v", me.Progress[0].Steps)
	}
	if me.AttendanceSummary.Present != 1 || me.AttendanceSummary.Late != 1 || me.AttendanceSummary.Absent != 1 || me.AttendanceSummary.Total != 3 {
		t.Fatalf("unexpected attendance summary: %+v", me.AttendanceSummary)
	}

	// GET /v1/training/me/attendance pagination (limit=2 -> 2 items + cursor -> 1 item) & status filter
	rec = e.do(t, http.MethodGet, "/v1/training/me/attendance?limit=2", tokA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("attendance page 1: want 200, got %d", rec.Code)
	}
	var page1 training.TrainingAttendanceHistory
	if err := json.Unmarshal(rec.Body.Bytes(), &page1); err != nil {
		t.Fatalf("decode page1: %v", err)
	}
	if len(page1.Items) != 2 || page1.NextCursor == "" {
		t.Fatalf("want 2 items + nextCursor, got %d items cursor=%q", len(page1.Items), page1.NextCursor)
	}
	rec = e.do(t, http.MethodGet, "/v1/training/me/attendance?limit=2&cursor="+page1.NextCursor, tokA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("attendance page 2: want 200, got %d", rec.Code)
	}
	var page2 training.TrainingAttendanceHistory
	if err := json.Unmarshal(rec.Body.Bytes(), &page2); err != nil {
		t.Fatalf("decode page2: %v", err)
	}
	if len(page2.Items) != 1 || page2.NextCursor != "" {
		t.Fatalf("want 1 item + empty cursor, got %d items cursor=%q", len(page2.Items), page2.NextCursor)
	}
	rec = e.do(t, http.MethodGet, "/v1/training/me/attendance?status=late", tokA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("attendance filter: want 200, got %d", rec.Code)
	}
	var filtered training.TrainingAttendanceHistory
	_ = json.Unmarshal(rec.Body.Bytes(), &filtered)
	if len(filtered.Items) != 1 || filtered.Items[0].Status != "late" || filtered.Items[0].Note != "5 min late" {
		t.Fatalf("unexpected filtered attendance: %+v", filtered.Items)
	}
	if rec := e.do(t, http.MethodGet, "/v1/training/me/attendance?status=invalid", tokA, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid status filter: want 400, got %d", rec.Code)
	}

	// GET /v1/training/courses and /v1/training/courses/{id}
	rec = e.do(t, http.MethodGet, "/v1/training/courses", tokA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/training/courses: want 200, got %d", rec.Code)
	}
	rec = e.do(t, http.MethodGet, "/v1/training/courses/"+courseID, tokA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/training/courses/{id}: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var detail training.TrainingCourseDetail
	_ = json.Unmarshal(rec.Body.Bytes(), &detail)
	if len(detail.Steps) != 3 || len(detail.Classes) != 2 {
		t.Fatalf("unexpected course detail: steps=%d classes=%d", len(detail.Steps), len(detail.Classes))
	}

	// POST & DELETE /v1/training/classes/{id}/enroll
	// Student A already has an active enrollment in activeClassID -> 409 active_enrollment_exists
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+openClassID+"/enroll", tokA, nil); rec.Code != http.StatusConflict {
		t.Fatalf("enroll while active elsewhere: want 409, got %d (%s)", rec.Code, rec.Body.String())
	}
	// Student C (placed, no active enrollment) enrolls -> 201
	rec = e.do(t, http.MethodPost, "/v1/training/classes/"+openClassID+"/enroll", tokC, map[string]string{"note": "Evening preferred"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST enroll: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	// Duplicate pending enrollment -> 409
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+openClassID+"/enroll", tokC, nil); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate enroll: want 409, got %d", rec.Code)
	}
	// Seat capacity (seats = 1): Student B must get 409 class_full
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+openClassID+"/enroll", tokB, nil); rec.Code != http.StatusConflict {
		t.Fatalf("full class enroll: want 409, got %d", rec.Code)
	}
	// Student B cannot cancel Student C's enrollment -> 404
	if rec := e.do(t, http.MethodDelete, "/v1/training/classes/"+openClassID+"/enroll", tokB, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-student cancel: want 404, got %d", rec.Code)
	}
	// Student A cannot cancel an active enrollment -> 409
	if rec := e.do(t, http.MethodDelete, "/v1/training/classes/"+activeClassID+"/enroll", tokA, nil); rec.Code != http.StatusConflict {
		t.Fatalf("cancel active enrollment: want 409, got %d", rec.Code)
	}
	// Student C cancels own pending enrollment -> 204, then can re-enroll -> 201
	if rec := e.do(t, http.MethodDelete, "/v1/training/classes/"+openClassID+"/enroll", tokC, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("cancel pending enrollment: want 204, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+openClassID+"/enroll", tokC, nil); rec.Code != http.StatusCreated {
		t.Fatalf("re-enroll after cancel: want 201, got %d", rec.Code)
	}

	// RBAC negative tests: guardian and staff receive 403 on student-only routes.
	studentOnly := []struct{ method, path string }{
		{http.MethodGet, "/v1/training/me"},
		{http.MethodGet, "/v1/training/me/attendance"},
		{http.MethodPost, "/v1/training/assessments"},
		{http.MethodDelete, "/v1/training/assessments/" + uuid.NewString()},
		{http.MethodPost, "/v1/training/classes/" + openClassID + "/enroll"},
		{http.MethodDelete, "/v1/training/classes/" + openClassID + "/enroll"},
	}
	for _, tc := range studentOnly {
		for name, tok := range map[string]string{"guardian": tokGuardian, "staff": tokStaff} {
			if rec := e.do(t, tc.method, tc.path, tok, nil); rec.Code != http.StatusForbidden {
				t.Fatalf("%s on %s %s: want 403, got %d", name, tc.method, tc.path, rec.Code)
			}
		}
	}
}

/* ───────────── 3. Input Validation, Enrollment State Guards & Soft Deletes ───────────── */

func TestEdgeCasesAndValidation(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	teacherID, _ := e.seedTeacher(t, "Teacher Lee")
	courseID, _ := e.seedCourseWithSteps(t, "EDGE-"+uuid.NewString()[:6], "Edge Course", []string{"S1"})
	deletedCourseID, _ := e.seedCourseWithSteps(t, "DEL-"+uuid.NewString()[:6], "Deleted Course", []string{"S1"})
	if _, err := e.pool.Exec(ctx, `update app.courses set deleted_at = now() where id = $1`, deletedCourseID); err != nil {
		t.Fatalf("soft-delete course: %v", err)
	}
	openClassID := e.seedClass(t, courseID, teacherID, "Open Class", "open", 10)

	// Student account with NO app.students row yet (signed up but skipped PUT /me/profile).
	noProfileID, noProfileEmail := e.seedAccount(t, "student")
	tokNoProfile := e.token(t, noProfileID, noProfileEmail)
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+openClassID+"/enroll", tokNoProfile, nil); rec.Code != http.StatusConflict {
		t.Fatalf("enroll without student profile: want 409, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Withdrawn student cannot enroll.
	withdrawnID, withdrawnEmail := e.seedStudent(t, "Withdrawn", "Student")
	if _, err := e.pool.Exec(ctx, `update app.students set training_status = 'withdrawn' where account_id = $1`, withdrawnID); err != nil {
		t.Fatalf("mark withdrawn: %v", err)
	}
	tokWithdrawn := e.token(t, withdrawnID, withdrawnEmail)
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+openClassID+"/enroll", tokWithdrawn, nil); rec.Code != http.StatusConflict {
		t.Fatalf("withdrawn student enroll: want 409, got %d", rec.Code)
	}

	// Completed enrollment must NOT be overwritten back to pending.
	stuID, stuEmail := e.seedStudent(t, "Grad", "Student")
	e.placeStudent(t, stuID, courseID)
	tokStu := e.token(t, stuID, stuEmail)
	if _, err := e.pool.Exec(ctx, `insert into app.enrollments (class_id, student_id, status) values ($1, $2, 'completed')`, openClassID, stuID); err != nil {
		t.Fatalf("insert completed enrollment: %v", err)
	}
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+openClassID+"/enroll", tokStu, nil); rec.Code != http.StatusConflict {
		t.Fatalf("re-enroll completed class: want 409, got %d", rec.Code)
	}
	var currentStatus string
	if err := e.pool.QueryRow(ctx, `select status from app.enrollments where class_id = $1 and student_id = $2`, openClassID, stuID).Scan(&currentStatus); err != nil || currentStatus != "completed" {
		t.Fatalf("completed enrollment was corrupted: status=%q err=%v", currentStatus, err)
	}

	// Chunked empty POST body (ContentLength = -1) succeeds with 201; malformed JSON returns 400.
	openClass2 := e.seedClass(t, courseID, teacherID, "Chunked Class", "open", 10)
	req := httptest.NewRequest(http.MethodPost, "/v1/training/classes/"+openClass2+"/enroll", strings.NewReader(""))
	req.ContentLength = -1
	req.Header.Set("Authorization", "Bearer "+tokStu)
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("chunked empty POST enroll: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}

	reqBad := httptest.NewRequest(http.MethodPost, "/v1/training/classes/"+openClass2+"/enroll", strings.NewReader(`{"unknown":1}`))
	reqBad.Header.Set("Authorization", "Bearer "+tokStu)
	reqBad.Header.Set("Content-Type", "application/json")
	recBad := httptest.NewRecorder()
	e.router.ServeHTTP(recBad, reqBad)
	// The app's routes ignore a field they don't know (a build newer than this server), so this request gets as
	// far as "already enrolled"; a body that isn't JSON is still a 400.
	if recBad.Code != http.StatusConflict {
		t.Fatalf("unknown JSON field enroll: want 409 (already enrolled), got %d (%s)", recBad.Code, recBad.Body.String())
	}
	reqBroken := httptest.NewRequest(http.MethodPost, "/v1/training/classes/"+openClass2+"/enroll", strings.NewReader(`{"waitlist"`))
	reqBroken.Header.Set("Authorization", "Bearer "+tokStu)
	reqBroken.Header.Set("Content-Type", "application/json")
	recBroken := httptest.NewRecorder()
	e.router.ServeHTTP(recBroken, reqBroken)
	if recBroken.Code != http.StatusBadRequest {
		t.Fatalf("broken JSON enroll: want 400, got %d", recBroken.Code)
	}

	// Invalid UUID and soft-deleted course detail.
	if rec := e.do(t, http.MethodGet, "/v1/training/courses/not-a-uuid", tokStu, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid course UUID: want 400, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodGet, "/v1/training/courses/"+deletedCourseID, tokStu, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("soft-deleted course: want 404, got %d", rec.Code)
	}

	// Malformed attendance cursors return 400.
	for _, bad := range []string{"!!!", "bm90LXNlcGFyYXRlZA", "bm90YW5pbnR8MDAwMDAwMDAtMDAwMC0wMDAwLTAwMDAtMDAwMDAwMDAwMDAw", "MTIzfG5vdC11dWlk"} {
		if rec := e.do(t, http.MethodGet, "/v1/training/me/attendance?cursor="+bad, tokStu, nil); rec.Code != http.StatusBadRequest {
			t.Fatalf("bad cursor %q: want 400, got %d", bad, rec.Code)
		}
	}
}

/* ───────────── 4. Query Plan Verification (EXPLAIN ANALYZE) ───────────── */

func TestDashboardExplainAnalyze(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()
	studentID, _ := e.seedStudent(t, "Plan", "Check")

	queries := []struct {
		name string
		sql  string
	}{
		{
			name: "upcoming_sessions",
			sql: `explain analyze
				select cs.id, cs.starts_at
				from app.enrollments e
				join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
				join app.class_sessions cs on cs.class_id = cc.id
				where e.student_id = $1 and e.status = 'active' and cs.status in ('scheduled', 'in_progress') and cs.ends_at >= now()
				order by cs.starts_at asc limit 5`,
		},
		{
			name: "attendance_history",
			sql: `explain analyze
				select ar.id, cs.starts_at
				from app.attendance_records ar
				join app.class_sessions cs on cs.id = ar.session_id
				where ar.student_id = $1
				order by cs.starts_at desc, ar.id desc limit 20`,
		},
	}

	for _, q := range queries {
		rows, err := e.pool.Query(ctx, q.sql, studentID)
		if err != nil {
			t.Fatalf("explain %s: %v", q.name, err)
		}
		var lines []string
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				rows.Close()
				t.Fatalf("scan explain %s: %v", q.name, err)
			}
			lines = append(lines, line)
		}
		rows.Close()
		if len(lines) == 0 || !strings.Contains(strings.Join(lines, "\n"), "Execution Time") {
			t.Fatalf("explain %s did not return execution plan: %v", q.name, lines)
		}
	}
}

/* ───────────── 5. Dynamic Levels/Schedules, Placement Gating, Exam Pass/Fail & Unified Attendance ───────────── */

func TestDynamicCatalogPlacementGatingAndExamProgression(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	adminID, adminEmail := e.seedStaff(t, "admin")
	viewerID, viewerEmail := e.seedStaff(t, "viewer")
	if _, err := e.pool.Exec(ctx, `update app.staff_members set teams = array['surgalt'] where account_id = $1`, viewerID); err != nil {
		t.Fatalf("assign viewer to surgalt: %v", err)
	}
	teacherID, teacherAccID := e.seedTeacher(t, "Teacher Choi")
	stuID, stuEmail := e.seedStudent(t, "Anu", "G")
	retakeID, retakeEmail := e.seedStudent(t, "Bilguun", "B")

	tokAdmin := e.token(t, adminID, adminEmail)
	tokViewer := e.token(t, viewerID, viewerEmail)
	tokTeacher := e.token(t, teacherAccID, "teacher@test.local")
	tokStu := e.token(t, stuID, stuEmail)
	tokRetake := e.token(t, retakeID, retakeEmail)

	// 1. Dynamic schedule types: create comingSoon type, then toggle comingSoon -> false.
	schedCode := "sat-" + uuid.NewString()[:6]
	rec := e.do(t, http.MethodPost, "/admin/v1/training/schedule-types", tokAdmin, map[string]any{
		"code": schedCode, "label": "Амралтын анги", "sortOrder": 95, "comingSoon": true,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST schedule-type: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	var sched training.TrainingScheduleType
	_ = json.Unmarshal(rec.Body.Bytes(), &sched)
	if !sched.ComingSoon || sched.Code != schedCode {
		t.Fatalf("unexpected schedule type: %+v", sched)
	}
	// Duplicate code rejected with 409.
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/schedule-types", tokAdmin, map[string]any{
		"code": schedCode, "label": "Dup",
	}); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate schedule type: want 409, got %d", rec.Code)
	}
	// Viewer can read schedule types, cannot patch.
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/schedule-types", tokViewer, nil); rec.Code != http.StatusOK {
		t.Fatalf("viewer GET schedule-types: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/schedule-types/"+sched.ID, tokViewer, map[string]any{"comingSoon": false}); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer PATCH schedule-type: want 403, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/schedule-types/"+sched.ID, tokAdmin, map[string]any{"comingSoon": false}); rec.Code != http.StatusOK {
		t.Fatalf("admin PATCH schedule-type: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 2. Dynamic courses chained via nextCourseId (L1 -> L2 -> NULL) + classes linked to scheduleTypeId.
	rec = e.do(t, http.MethodPost, "/admin/v1/training/courses", tokAdmin, map[string]any{
		"levelCode": "D2-" + uuid.NewString()[:4], "title": "Dynamic Level 2", "sortOrder": 200,
		"steps": []map[string]string{{"title": "Ch 1"}, {"title": "Final Exam"}},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create L2: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	var level2 training.TrainingCourse
	_ = json.Unmarshal(rec.Body.Bytes(), &level2)

	rec = e.do(t, http.MethodPost, "/admin/v1/training/courses", tokAdmin, map[string]any{
		"levelCode": "D1-" + uuid.NewString()[:4], "title": "Dynamic Level 1", "sortOrder": 100,
		"nextCourseId": level2.ID,
		"steps":        []map[string]string{{"title": "Ch 1"}, {"title": "Final Exam"}},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create L1: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	var level1 training.TrainingCourse
	_ = json.Unmarshal(rec.Body.Bytes(), &level1)
	if level1.NextCourseID == nil || *level1.NextCourseID != level2.ID {
		t.Fatalf("expected L1.nextCourseId=%s, got %v", level2.ID, level1.NextCourseID)
	}
	// Self-link rejected with 400.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/courses/"+level1.ID, tokAdmin, map[string]any{"nextCourseId": level1.ID}); rec.Code != http.StatusBadRequest {
		t.Fatalf("self nextCourseId: want 400, got %d", rec.Code)
	}

	createClass := func(courseID, name string) training.TrainingClass {
		t.Helper()
		r := e.do(t, http.MethodPost, "/admin/v1/training/courses/"+courseID+"/classes", tokAdmin, map[string]any{
			"name": name, "scheduleTypeId": sched.ID, "teacherId": teacherID, "seats": 10, "status": "open",
		})
		if r.Code != http.StatusCreated {
			t.Fatalf("create class %s: want 201, got %d (%s)", name, r.Code, r.Body.String())
		}
		var cl training.TrainingClass
		_ = json.Unmarshal(r.Body.Bytes(), &cl)
		return cl
	}
	classL1A := createClass(level1.ID, "L1 Cohort A")
	classL1B := createClass(level1.ID, "L1 Cohort B")
	classL2A := createClass(level2.ID, "L2 Cohort A")
	if classL1A.ScheduleType == nil || classL1A.ScheduleType.ID != sched.ID {
		t.Fatalf("expected class scheduleType=%s, got %+v", sched.ID, classL1A.ScheduleType)
	}

	// 3. Mandatory placement assessment gate for unplaced student.
	rec = e.do(t, http.MethodPost, "/v1/training/classes/"+classL1A.ID+"/enroll", tokStu, nil)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "assessment_required") {
		t.Fatalf("unplaced student enroll: want 403 assessment_required, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Student requests online assessment, duplicate rejected, cancels, re-requests in_person.
	rec = e.do(t, http.MethodPost, "/v1/training/assessments", tokStu, map[string]string{"format": "online", "note": "Weekday evening"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST assessment: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	var assess training.PlacementAssessment
	_ = json.Unmarshal(rec.Body.Bytes(), &assess)
	if rec := e.do(t, http.MethodPost, "/v1/training/assessments", tokStu, map[string]string{"format": "in_person"}); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate open assessment: want 409, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodDelete, "/v1/training/assessments/"+assess.ID, tokStu, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("cancel open assessment: want 204, got %d", rec.Code)
	}
	rec = e.do(t, http.MethodPost, "/v1/training/assessments", tokStu, map[string]string{"format": "online"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("re-request assessment: want 201, got %d", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &assess)

	// Teacher schedules with testUrl, then completes placing student into L1.
	schedTime := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Second)
	rec = e.do(t, http.MethodPatch, "/admin/v1/training/assessments/"+assess.ID, tokTeacher, map[string]any{
		"status": "scheduled", "scheduledAt": schedTime, "testUrl": "https://test.eduline.mn/placement/1",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("schedule assessment: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	rec = e.do(t, http.MethodGet, "/v1/training/me", tokStu, nil)
	var me training.TrainingMe
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	if me.LatestAssessment == nil || me.LatestAssessment.Status != "scheduled" || me.LatestAssessment.TestURL != "https://test.eduline.mn/placement/1" {
		t.Fatalf("expected scheduled assessment on /me, got %+v", me.LatestAssessment)
	}

	// Completing without placedCourseId -> 400.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/assessments/"+assess.ID, tokTeacher, map[string]any{"status": "completed"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("complete without placedCourseId: want 400, got %d", rec.Code)
	}
	// Complete placement into L1 -> student eligible for L1, still blocked from L2.
	rec = e.do(t, http.MethodPatch, "/admin/v1/training/assessments/"+assess.ID, tokTeacher, map[string]any{
		"status": "completed", "placedCourseId": level1.ID, "note": "Placed in L1",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("complete assessment: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	rec = e.do(t, http.MethodPost, "/v1/training/classes/"+classL2A.ID+"/enroll", tokStu, nil)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "level_not_eligible") {
		t.Fatalf("wrong level enroll: want 403 level_not_eligible, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 4. Enroll in L1, activate, mark attendance, and verify sync to /v1/training/me/attendance.
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+classL1A.ID+"/enroll", tokStu, nil); rec.Code != http.StatusCreated {
		t.Fatalf("enroll L1: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	rec = e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+classL1A.ID+"/enrollments/"+stuID, tokAdmin, map[string]any{"status": "active"})
	if rec.Code != http.StatusOK {
		t.Fatalf("activate enrollment: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	now := time.Now().UTC().Truncate(time.Minute)
	rec = e.do(t, http.MethodPost, "/admin/v1/training/classes/"+classL1A.ID+"/sessions", tokTeacher, map[string]any{
		"title": "Day 1", "startsAt": now, "endsAt": now.Add(2 * time.Hour),
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST class session: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	var sessL1 training.ClassSessionItem
	_ = json.Unmarshal(rec.Body.Bytes(), &sessL1)

	rec = e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+sessL1.ID+"/attendance", tokTeacher, map[string]any{
		"marks": []map[string]any{
			{"accountId": stuID, "mark": "late", "reason": "Traffic"},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT session attendance: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var attDay training.SessionAttendance
	_ = json.Unmarshal(rec.Body.Bytes(), &attDay)
	if len(attDay.Items) != 1 || attDay.Items[0].Mark == nil || *attDay.Items[0].Mark != "late" || attDay.Items[0].Rate == nil || *attDay.Items[0].Rate != 1.0 {
		t.Fatalf("unexpected session attendance: %+v", attDay)
	}
	rec = e.do(t, http.MethodGet, "/v1/training/me/attendance", tokStu, nil)
	var stuAtt training.TrainingAttendanceHistory
	_ = json.Unmarshal(rec.Body.Bytes(), &stuAtt)
	if stuAtt.Summary.Late != 1 || len(stuAtt.Items) != 1 || stuAtt.Items[0].Note != "Traffic" {
		t.Fatalf("unified attendance did not appear in student history: %+v", stuAtt)
	}

	// 5. Final exam PASSED -> unlocks L2 automatically WITHOUT auto-enrolling in L2.
	rec = e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+classL1A.ID+"/enrollments/"+stuID, tokTeacher, map[string]any{"examResult": "passed"})
	if rec.Code != http.StatusOK {
		t.Fatalf("grade exam passed: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	rec = e.do(t, http.MethodGet, "/v1/training/me", tokStu, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	if me.Eligibility.EligibleCourseID == nil || *me.Eligibility.EligibleCourseID != level2.ID || me.Eligibility.Source == nil || *me.Eligibility.Source != "exam_passed" {
		t.Fatalf("expected eligibility to unlock L2 via exam_passed, got %+v", me.Eligibility)
	}
	for _, en := range me.Enrollments {
		if en.CourseID == level2.ID {
			t.Fatalf("student must NOT be auto-enrolled in L2 after passing L1: %+v", en)
		}
	}
	// Student chooses to continue -> enrolls in L2 -> 201, activate -> pass terminal L2 -> eligibleCourseId becomes nil.
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+classL2A.ID+"/enroll", tokStu, nil); rec.Code != http.StatusCreated {
		t.Fatalf("enroll unlocked L2: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+classL2A.ID+"/enrollments/"+stuID, tokAdmin, map[string]any{"status": "active"}); rec.Code != http.StatusOK {
		t.Fatalf("activate L2: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+classL2A.ID+"/enrollments/"+stuID, tokTeacher, map[string]any{"examResult": "passed"}); rec.Code != http.StatusOK {
		t.Fatalf("pass terminal L2: want 200, got %d", rec.Code)
	}
	rec = e.do(t, http.MethodGet, "/v1/training/me", tokStu, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	if me.Eligibility.EligibleCourseID != nil || me.Eligibility.Source == nil || *me.Eligibility.Source != "exam_passed" {
		t.Fatalf("terminal level pass should clear eligibleCourseId with exam_passed source, got %+v", me.Eligibility)
	}

	// 6. Final exam FAILED -> pins student to same level (repeat_required) so they retake in a new cohort.
	e.placeStudent(t, retakeID, level1.ID)
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+classL1A.ID+"/enroll", tokRetake, nil); rec.Code != http.StatusCreated {
		t.Fatalf("retake student enroll L1A: want 201, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+classL1A.ID+"/enrollments/"+retakeID, tokAdmin, map[string]any{"status": "active"}); rec.Code != http.StatusOK {
		t.Fatalf("activate retake student: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+classL1A.ID+"/enrollments/"+retakeID, tokTeacher, map[string]any{"examResult": "failed"}); rec.Code != http.StatusOK {
		t.Fatalf("grade exam failed: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	// Still blocked from L2, allowed to enroll in new L1 cohort (classL1B).
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+classL2A.ID+"/enroll", tokRetake, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("failed L1 student must be blocked from L2: want 403, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+classL1B.ID+"/enroll", tokRetake, nil); rec.Code != http.StatusCreated {
		t.Fatalf("failed L1 student re-enrolling in new L1 cohort: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Verify DB check constraint: completed assessment without placed_course_id is rejected at SQL layer too.
	if _, err := e.pool.Exec(ctx, `
		insert into app.placement_assessments (student_id, format, status)
		values ($1, 'online', 'completed')`, stuID); err == nil {
		t.Fatal("expected SQL check constraint to reject completed assessment with null placed_course_id")
	}
}

/* ───────────── 6. Review Regressions: Soft-Delete Filtering, State Transitions & Privacy ───────────── */

func TestReviewRegressions(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()

	adminID, adminEmail := e.seedStaff(t, "admin")
	tokAdmin := e.token(t, adminID, adminEmail)

	stuID, stuEmail := e.seedStudent(t, "Oyun", "S")
	tokStu := e.token(t, stuID, stuEmail)

	courseID, steps := e.seedCourseWithSteps(t, "REG-"+uuid.NewString()[:6], "Regression Level", []string{"Ch 1"})
	// Class without teacher_id exercises resolveTeacherForSession privacy check.
	classID := uuid.NewString()
	if _, err := e.pool.Exec(ctx, `
		insert into app.course_classes (id, course_id, name, seats, status)
		values ($1, $2, 'No-Teacher Cohort', 5, 'open')`, classID, courseID); err != nil {
		t.Fatalf("seed teacherless class: %v", err)
	}

	// 1. Placement assessment: bad testUrl rejected (400); completed -> scheduled rejected (409).
	rec := e.do(t, http.MethodPost, "/v1/training/assessments", tokStu, map[string]string{"format": "online"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("request assessment: want 201, got %d", rec.Code)
	}
	var assess training.PlacementAssessment
	_ = json.Unmarshal(rec.Body.Bytes(), &assess)

	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/assessments/"+assess.ID, tokAdmin, map[string]any{
		"status": "scheduled", "testUrl": "javascript:alert(1)",
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad testUrl scheme: want 400, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/assessments/"+assess.ID, tokAdmin, map[string]any{
		"status": "completed", "placedCourseId": courseID,
	}); rec.Code != http.StatusOK {
		t.Fatalf("complete assessment: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/assessments/"+assess.ID, tokAdmin, map[string]any{
		"status": "scheduled",
	}); rec.Code != http.StatusConflict {
		t.Fatalf("revert completed assessment to scheduled: want 409, got %d", rec.Code)
	}

	// 2. Enroll, activate, verify teacherless class requires explicit teacherId (does not silently promote admin to app.teachers).
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+classID+"/enroll", tokStu, nil); rec.Code != http.StatusCreated {
		t.Fatalf("enroll: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+classID+"/enrollments/"+stuID, tokAdmin, map[string]any{"status": "active"}); rec.Code != http.StatusOK {
		t.Fatalf("activate: want 200, got %d", rec.Code)
	}
	now := time.Now().UTC().Truncate(time.Minute)
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+classID+"/sessions", tokAdmin, map[string]any{
		"title": "No Teacher", "startsAt": now, "endsAt": now.Add(2 * time.Hour),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("session on teacherless class without teacherId: want 400, got %d (%s)", rec.Code, rec.Body.String())
	}
	teacherID, _ := e.seedTeacher(t, "Explicit Session Teacher")
	sessRec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+classID+"/sessions", tokAdmin, map[string]any{
		"title": "With Teacher", "startsAt": now, "endsAt": now.Add(2 * time.Hour), "teacherId": teacherID,
	})
	if sessRec.Code != http.StatusCreated {
		t.Fatalf("create session with explicit teacherId: want 201, got %d (%s)", sessRec.Code, sessRec.Body.String())
	}
	var sess training.ClassSessionItem
	_ = json.Unmarshal(sessRec.Body.Bytes(), &sess)
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/sessions/"+sess.ID+"/attendance", tokAdmin, map[string]any{
		"marks": []map[string]any{{"accountId": stuID, "mark": "present"}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("put attendance: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	rec = e.do(t, http.MethodGet, "/v1/training/me/attendance", tokStu, nil)
	var att training.TrainingAttendanceHistory
	_ = json.Unmarshal(rec.Body.Bytes(), &att)
	if len(att.Items) != 1 || att.Items[0].TeacherName == adminEmail || strings.Contains(att.Items[0].TeacherName, "@") {
		t.Fatalf("staff email leaked as teacherName: %+v", att.Items)
	}

	// 3. Pass exam, then verify completed enrollment cannot be flipped back to active (409).
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+classID+"/enrollments/"+stuID, tokAdmin, map[string]any{"examResult": "passed"}); rec.Code != http.StatusOK {
		t.Fatalf("pass exam: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+classID+"/enrollments/"+stuID, tokAdmin, map[string]any{"status": "active"}); rec.Code != http.StatusConflict {
		t.Fatalf("reactivate completed enrollment: want 409, got %d", rec.Code)
	}

	// 4. Archiving a course with an open class is blocked (409); after closing class, soft-deleted course/class
	//    must disappear from /v1/training/me (progress, attendanceSummary, eligibility) and /v1/training/me/attendance.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/courses/"+courseID, tokAdmin, map[string]any{"archived": true}); rec.Code != http.StatusConflict {
		t.Fatalf("archive course with open class: want 409, got %d", rec.Code)
	}
	e.placeStudent(t, stuID, courseID)
	if _, err := e.pool.Exec(ctx, `update app.student_progress set last_completed_step_id = $3 where student_id = $1 and course_id = $2`, stuID, courseID, steps[0]); err != nil {
		t.Fatalf("update progress: %v", err)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+classID, tokAdmin, map[string]any{"status": "completed"}); rec.Code != http.StatusOK {
		t.Fatalf("close class: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/courses/"+courseID, tokAdmin, map[string]any{"archived": true}); rec.Code != http.StatusNoContent {
		t.Fatalf("archive course after closing classes: want 204, got %d (%s)", rec.Code, rec.Body.String())
	}

	rec = e.do(t, http.MethodGet, "/v1/training/me", tokStu, nil)
	var me training.TrainingMe
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	if me.Eligibility.EligibleCourseID != nil {
		t.Fatalf("archived course leaked into eligibleCourseId: %+v", me.Eligibility)
	}
	if len(me.Progress) != 0 {
		t.Fatalf("archived course leaked into progress: %+v", me.Progress)
	}
	if me.AttendanceSummary.Total != 0 {
		t.Fatalf("archived course leaked into attendanceSummary: %+v", me.AttendanceSummary)
	}
	rec = e.do(t, http.MethodGet, "/v1/training/me/attendance", tokStu, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &att)
	if len(att.Items) != 0 {
		t.Fatalf("archived course leaked into attendance history: %+v", att.Items)
	}
}
