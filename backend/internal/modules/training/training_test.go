package training_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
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
)

const testJWTSecret = "test-only-jwt-secret-0123456789abcdef"

type testEnv struct {
	pool     *pgxpool.Pool
	verifier *auth.Verifier
	router   http.Handler
}

func openTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL and DATABASE_URL not set; skipping Postgres tests")
	}

	ctx := context.Background()
	if err := db.Migrate(dsn, "up"); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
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
		Mail:    mail.New("log", "test@eduline.mn"),
	}
	app := server.New(d, v)
	return &testEnv{pool: pool, verifier: v, router: app.Router}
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
	teacherID = uuid.NewString()
	if _, err := e.pool.Exec(ctx, `insert into app.teachers (id, account_id, full_name) values ($1, $2, $3)`, teacherID, accountID, name); err != nil {
		t.Fatalf("insert teacher: %v", err)
	}
	return teacherID, accountID
}

func (e *testEnv) seedCourseWithSteps(t *testing.T, code, title string, stepTitles []string) (courseID string, stepIDs []string) {
	t.Helper()
	ctx := context.Background()
	courseID = uuid.NewString()
	if _, err := e.pool.Exec(ctx, `
		insert into app.courses (id, level_code, title, level, description, mode, active)
		values ($1, $2, $3, 1, 'desc', 'hybrid', true)`, courseID, code, title); err != nil {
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

	tokA := e.token(t, studentAID, studentAEmail)
	tokB := e.token(t, studentBID, studentBEmail)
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
	rec = e.do(t, http.MethodPost, "/v1/training/classes/"+openClassID+"/enroll", tokA, map[string]string{"note": "Evening preferred"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST enroll: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	// Duplicate pending enrollment -> 409
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+openClassID+"/enroll", tokA, nil); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate enroll: want 409, got %d", rec.Code)
	}
	// Seat capacity (seats = 1): Student B must get 409 class_full
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+openClassID+"/enroll", tokB, nil); rec.Code != http.StatusConflict {
		t.Fatalf("full class enroll: want 409, got %d", rec.Code)
	}
	// Student B cannot cancel Student A's enrollment -> 404
	if rec := e.do(t, http.MethodDelete, "/v1/training/classes/"+openClassID+"/enroll", tokB, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-student cancel: want 404, got %d", rec.Code)
	}
	// Student A cannot cancel an active enrollment -> 409
	if rec := e.do(t, http.MethodDelete, "/v1/training/classes/"+activeClassID+"/enroll", tokA, nil); rec.Code != http.StatusConflict {
		t.Fatalf("cancel active enrollment: want 409, got %d", rec.Code)
	}
	// Student A cancels own pending enrollment -> 204, then can re-enroll -> 201
	if rec := e.do(t, http.MethodDelete, "/v1/training/classes/"+openClassID+"/enroll", tokA, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("cancel pending enrollment: want 204, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPost, "/v1/training/classes/"+openClassID+"/enroll", tokA, nil); rec.Code != http.StatusCreated {
		t.Fatalf("re-enroll after cancel: want 201, got %d", rec.Code)
	}

	// RBAC negative tests: guardian and staff receive 403 on student-only routes.
	studentOnly := []struct{ method, path string }{
		{http.MethodGet, "/v1/training/me"},
		{http.MethodGet, "/v1/training/me/attendance"},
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
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("unknown JSON field enroll: want 400, got %d", recBad.Code)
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
