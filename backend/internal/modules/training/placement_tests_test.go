package training_test

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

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

func openTestEnvWithMemoryStorage(t *testing.T) (*testEnv, *storage.Memory) {
	t.Helper()
	dsn := testutil.DSN(t)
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
	mem := storage.NewMemory()
	d := &deps.Deps{
		Config:  config.Config{Env: "test", CORSOrigins: []string{"*"}},
		DB:      pool,
		Bitrix:  bitrix.New(bitrix.Options{}),
		Jobs:    jobs.New(pool),
		Storage: mem,
		Push:    push.New("log", ""),
		Mail:    mail.Log("test@eduline.mn"),
	}
	app := server.New(d, v)
	return &testEnv{pool: pool, verifier: v, router: app.Router}, mem
}

func TestPlacementTestEndToEndRBACMediaVersioningAndGuards(t *testing.T) {
	e, mem := openTestEnvWithMemoryStorage(t)
	ctx := context.Background()
	resetPT := func() {
		for _, q := range []string{
			`delete from app.placement_assessments where attempt_id is not null`,
			`delete from app.placement_test_attempts`,
			`delete from app.placement_test_versions`,
			`delete from app.placement_tests`,
		} {
			if _, err := e.pool.Exec(ctx, q); err != nil {
				t.Fatalf("reset placement test tables (%s): %v", q, err)
			}
		}
	}
	resetPT()
	t.Cleanup(resetPT)

	// Seed roles
	adminID, adminEmail := e.seedTeamStaff(t, "admin", "admin", []string{})
	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	_, teacherAccID := e.seedTeacher(t, "PT Teacher")
	viewerID, viewerEmail := e.seedTeamStaff(t, "viewer", "manager", []string{"surgalt"})
	d2ID, d2Email := e.seedTeamStaff(t, "consultant", "manager", []string{"d2mn"})

	stu1ID, stu1Email := e.seedStudent(t, "Test", "One")
	stu2ID, stu2Email := e.seedStudent(t, "Test", "Two")
	stu3ID, stu3Email := e.seedStudent(t, "Test", "Three")

	tokAdmin := e.token(t, adminID, adminEmail)
	tokMgr := e.token(t, mgrID, mgrEmail)
	tokTeacher := e.token(t, teacherAccID, "pt-teacher@test.local")
	tokViewer := e.token(t, viewerID, viewerEmail)
	tokD2 := e.token(t, d2ID, d2Email)
	tokStu1 := e.token(t, stu1ID, stu1Email)
	tokStu2 := e.token(t, stu2ID, stu2Email)
	tokStu3 := e.token(t, stu3ID, stu3Email)

	// Seed 2 active courses (sort_order ascending)
	c1ID, _ := e.seedCourseWithSteps(t, "PT1A-"+uuid.NewString()[:4], "PT Level 1A", []string{"S1"})
	c2ID, _ := e.seedCourseWithSteps(t, "PT1B-"+uuid.NewString()[:4], "PT Level 1B", []string{"S1"})
	if _, err := e.pool.Exec(ctx, `update app.courses set sort_order = 10 where id = $1`, c1ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `update app.courses set sort_order = 20 where id = $1`, c2ID); err != nil {
		t.Fatal(err)
	}

	// 1. RBAC matrix on admin placement test endpoints
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/placement-test", tokD2, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("d2 manager GET placement-test: want 403, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/placement-test", tokViewer, nil); rec.Code != http.StatusOK {
		t.Fatalf("viewer GET placement-test: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/placement-test", tokTeacher, nil); rec.Code != http.StatusOK {
		t.Fatalf("teacher GET placement-test: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/placement-test/draft", tokTeacher, map[string]any{"title": "Nope"}); rec.Code != http.StatusForbidden {
		t.Fatalf("teacher PUT draft: want 403, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/placement-test/publish", tokTeacher, map[string]any{}); rec.Code != http.StatusForbidden {
		t.Fatalf("teacher POST publish: want 403, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/placement-test", tokMgr, map[string]any{"active": true}); rec.Code != http.StatusConflict {
		t.Fatalf("activate before publish: want 409, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/placement-test", tokMgr, map[string]any{"bogus": true}); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown patch field: want 400, got %d", rec.Code)
	}

	// 2. Upload validation & magic-byte checks
	badUploads := []map[string]any{
		{"filename": "evil.svg", "kind": "image", "sizeBytes": 100},
		{"filename": "clip.ogg", "kind": "audio", "sizeBytes": 100},
		{"filename": "tool.exe", "kind": "image", "sizeBytes": 100},
		{"filename": "huge.png", "kind": "image", "sizeBytes": 6 << 20},
		{"filename": "huge.mp3", "kind": "audio", "sizeBytes": 11 << 20},
	}
	for _, body := range badUploads {
		if rec := e.do(t, http.MethodPost, "/admin/v1/training/placement-test/uploads", tokMgr, body); rec.Code != http.StatusBadRequest {
			t.Fatalf("bad upload %v: want 400, got %d (%s)", body, rec.Code, rec.Body.String())
		}
	}

	imgUp := mustDecodeJSON[struct{ Key, URL string }](t, e.do(t, http.MethodPost, "/admin/v1/training/placement-test/uploads", tokMgr, map[string]any{
		"filename": "q1.png", "kind": "image", "sizeBytes": 128,
	}).Body.Bytes())
	audUp := mustDecodeJSON[struct{ Key, URL string }](t, e.do(t, http.MethodPost, "/admin/v1/training/placement-test/uploads", tokMgr, map[string]any{
		"filename": "q1.mp3", "kind": "audio", "sizeBytes": 128,
	}).Body.Bytes())

	// Put spoofed bytes first and confirm publish rejects it.
	if err := mem.Put(ctx, imgUp.Key, bytes.NewReader([]byte("not a png at all")), 16, "image/png"); err != nil {
		t.Fatal(err)
	}
	if err := mem.Put(ctx, audUp.Key, bytes.NewReader([]byte("ID3\x03\x00\x00\x00\x00\x00\x00audio")), 15, "audio/mpeg"); err != nil {
		t.Fatal(err)
	}

	q1ID := uuid.NewString()
	q1OptA := uuid.NewString()
	q1OptB := uuid.NewString()
	q2ID := uuid.NewString()
	q2OptA := uuid.NewString()
	q2OptB := uuid.NewString()

	// Foreign S3 key rejected on draft
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/placement-test/draft", tokMgr, map[string]any{
		"title": "Draft",
		"questions": []map[string]any{{
			"id": q1ID, "prompt": "Q1", "points": 1, "imageKey": "students/abc/passport.png",
			"options": []map[string]any{{"id": q1OptA, "text": "A", "isCorrect": true}, {"id": q1OptB, "text": "B", "isCorrect": false}},
		}},
		"bands": []map[string]any{},
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("foreign key draft: want 400, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Partial draft succeeds
	partial := map[string]any{
		"title": "Korean Test v1", "description": "desc", "timeLimitMinutes": 15, "scoringMode": "score_bands",
		"questions": []map[string]any{{
			"id": q1ID, "prompt": "Q1", "points": 1, "imageKey": imgUp.Key, "audioKey": audUp.Key,
			"options": []map[string]any{{"id": q1OptA, "text": "A", "isCorrect": true}, {"id": q1OptB, "text": "B", "isCorrect": false}},
		}},
		"bands": []map[string]any{{"minScore": 0, "maxScore": 1, "courseId": c1ID}},
	}
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/placement-test/draft", tokMgr, partial); rec.Code != http.StatusOK {
		t.Fatalf("save partial draft: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Publish rejects spoofed PNG magic bytes
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/placement-test/publish", tokMgr, map[string]any{}); rec.Code != http.StatusBadRequest {
		t.Fatalf("spoofed png publish: want 400, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Put valid PNG magic bytes
	validPNG := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00}
	if err := mem.Put(ctx, imgUp.Key, bytes.NewReader(validPNG), int64(len(validPNG)), "image/png"); err != nil {
		t.Fatal(err)
	}

	// Publish rejects band gap (0..0, missing 1..2)
	v1Draft := map[string]any{
		"title": "Korean Test v1", "description": "v1 desc", "timeLimitMinutes": 15, "scoringMode": "score_bands",
		"questions": []map[string]any{
			{
				"id": q1ID, "prompt": "Q1", "points": 1, "imageKey": imgUp.Key, "audioKey": audUp.Key,
				"options": []map[string]any{{"id": q1OptA, "text": "A", "isCorrect": true}, {"id": q1OptB, "text": "B", "isCorrect": false}},
			},
			{
				"id": q2ID, "prompt": "Q2", "points": 1,
				"options": []map[string]any{{"id": q2OptA, "text": "X", "isCorrect": false}, {"id": q2OptB, "text": "Y", "isCorrect": true}},
			},
		},
		"bands": []map[string]any{
			{"minScore": 0, "maxScore": 0, "courseId": c1ID},
			{"minScore": 2, "maxScore": 2, "courseId": c2ID},
		},
	}
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/placement-test/publish", tokMgr, map[string]any{"draft": v1Draft}); rec.Code != http.StatusBadRequest {
		t.Fatalf("band gap publish: want 400, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Fix bands and publish v1
	v1Draft["bands"] = []map[string]any{
		{"minScore": 0, "maxScore": 1, "courseId": c1ID},
		{"minScore": 2, "maxScore": 2, "courseId": c2ID},
	}
	rec := e.do(t, http.MethodPost, "/admin/v1/training/placement-test/publish", tokMgr, map[string]any{"draft": v1Draft})
	if rec.Code != http.StatusOK {
		t.Fatalf("publish v1: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	pub1 := mustDecodeJSON[training.AdminPlacementTest](t, rec.Body.Bytes())
	if !pub1.Active || pub1.PublishedVersion == nil || *pub1.PublishedVersion != 1 {
		t.Fatalf("expected active v1, got active=%v version=%v", pub1.Active, pub1.PublishedVersion)
	}

	// Set beginner course = c1ID and ensure course deactivation is blocked while referenced
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/placement-test", tokMgr, map[string]any{"beginnerCourseId": c1ID}); rec.Code != http.StatusOK {
		t.Fatalf("set beginnerCourseId: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/courses/"+c1ID, tokAdmin, map[string]any{"active": false}); rec.Code != http.StatusConflict {
		t.Fatalf("deactivate course in test: want 409, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 3. Student 1 gets test metadata (no answer keys or bands) and starts v1
	infoRec := e.do(t, http.MethodGet, "/v1/training/placement-test", tokStu1, nil)
	if infoRec.Code != http.StatusOK {
		t.Fatalf("student GET placement-test: want 200, got %d (%s)", infoRec.Code, infoRec.Body.String())
	}
	if strings.Contains(infoRec.Body.String(), "isCorrect") || strings.Contains(infoRec.Body.String(), `"bands"`) {
		t.Fatalf("answer keys leaked in GET placement-test: %s", infoRec.Body.String())
	}

	startRec := e.do(t, http.MethodPost, "/v1/training/placement-test/attempts", tokStu1, nil)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("student start attempt: want 201, got %d (%s)", startRec.Code, startRec.Body.String())
	}
	if strings.Contains(startRec.Body.String(), "isCorrect") || strings.Contains(startRec.Body.String(), `"bands"`) {
		t.Fatalf("answer keys leaked in start attempt: %s", startRec.Body.String())
	}
	attempt := mustDecodeJSON[training.PlacementTestAttempt](t, startRec.Body.Bytes())
	if attempt.Version != 1 {
		t.Fatalf("expected version 1, got %d", attempt.Version)
	}
	if attempt.Questions[0].ImageURL == nil || attempt.Questions[0].AudioURL == nil {
		t.Fatalf("expected hydrated imageUrl and audioUrl on student question")
	}

	// Resume returns same attempt ID with 200
	resumeRec := e.do(t, http.MethodPost, "/v1/training/placement-test/attempts", tokStu1, nil)
	if resumeRec.Code != http.StatusOK {
		t.Fatalf("resume attempt: want 200, got %d", resumeRec.Code)
	}

	// Cross-student access denied
	if rec := e.do(t, http.MethodPatch, "/v1/training/placement-test/attempts/"+attempt.ID+"/answers", tokStu2, map[string]any{
		"answers": map[string]string{q1ID: q1OptA},
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-student autosave: want 404, got %d", rec.Code)
	}

	// Student 1 autosaves answers (2/2 correct in v1)
	if rec := e.do(t, http.MethodPatch, "/v1/training/placement-test/attempts/"+attempt.ID+"/answers", tokStu1, map[string]any{
		"answers": map[string]string{q1ID: q1OptA, q2ID: q2OptB},
	}); rec.Code != http.StatusOK {
		t.Fatalf("autosave answers: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 4. Admin publishes v2 flipping correct answer on Q1 and changing bands — v1 attempt must still grade against v1!
	v2Draft := map[string]any{
		"title": "Korean Test v2", "description": "v2 desc", "timeLimitMinutes": 15, "scoringMode": "score_bands",
		"questions": []map[string]any{
			{
				"id": q1ID, "prompt": "Q1 v2", "points": 1,
				"options": []map[string]any{{"id": q1OptA, "text": "A", "isCorrect": false}, {"id": q1OptB, "text": "B", "isCorrect": true}},
			},
			{
				"id": q2ID, "prompt": "Q2 v2", "points": 1,
				"options": []map[string]any{{"id": q2OptA, "text": "X", "isCorrect": true}, {"id": q2OptB, "text": "Y", "isCorrect": false}},
			},
		},
		"bands": []map[string]any{{"minScore": 0, "maxScore": 2, "courseId": c1ID}},
	}
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/placement-test/publish", tokMgr, map[string]any{"draft": v2Draft}); rec.Code != http.StatusOK {
		t.Fatalf("publish v2: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Submit v1 attempt -> graded strictly against v1 (2/2 -> c2ID)
	sub1Rec := e.do(t, http.MethodPost, "/v1/training/placement-test/attempts/"+attempt.ID+"/submit", tokStu1, map[string]any{})
	if sub1Rec.Code != http.StatusOK {
		t.Fatalf("submit v1: want 200, got %d (%s)", sub1Rec.Code, sub1Rec.Body.String())
	}
	res1 := mustDecodeJSON[training.PlacementTestResult](t, sub1Rec.Body.Bytes())
	if res1.Score != 2 || res1.MaxScore != 2 || res1.PlacedCourseID != c2ID {
		t.Fatalf("expected v1 grade 2/2 -> %s, got %+v", c2ID, res1)
	}

	// Idempotent double-submit returns identical result
	sub1Again := mustDecodeJSON[training.PlacementTestResult](t, e.do(t, http.MethodPost, "/v1/training/placement-test/attempts/"+attempt.ID+"/submit", tokStu1, map[string]any{}).Body.Bytes())
	if sub1Again.AttemptID != res1.AttemptID || sub1Again.Score != res1.Score || sub1Again.PlacedCourseID != res1.PlacedCourseID {
		t.Fatalf("double-submit mismatch: %+v vs %+v", res1, sub1Again)
	}

	// Retake blocked after placement and GET placement-test reflects placed state
	if rec := e.do(t, http.MethodPost, "/v1/training/placement-test/attempts", tokStu1, nil); rec.Code != http.StatusConflict {
		t.Fatalf("retake after placement: want 409, got %d", rec.Code)
	}
	afterInfoRec := e.do(t, http.MethodGet, "/v1/training/placement-test", tokStu1, nil)
	if afterInfoRec.Code != http.StatusOK {
		t.Fatalf("student GET placement-test after placement: want 200, got %d (%s)", afterInfoRec.Code, afterInfoRec.Body.String())
	}
	afterInfo := mustDecodeJSON[training.PlacementTestStudentInfo](t, afterInfoRec.Body.Bytes())
	if afterInfo.Available || afterInfo.ActiveAttemptID != nil {
		t.Fatalf("expected available=false and activeAttemptId=nil after placement, got %+v", afterInfo)
	}
	if afterInfo.LatestResult == nil || afterInfo.LatestResult.PlacedCourseID != c2ID || afterInfo.LatestResult.Score != 2 {
		t.Fatalf("expected latestResult placed=%s score=2, got %+v", c2ID, afterInfo.LatestResult)
	}

	// Admin review endpoint shows breakdown
	revRec := e.do(t, http.MethodGet, "/admin/v1/training/placement-test/attempts/"+attempt.ID, tokTeacher, nil)
	if revRec.Code != http.StatusOK {
		t.Fatalf("teacher GET attempt review: want 200, got %d (%s)", revRec.Code, revRec.Body.String())
	}
	rev := mustDecodeJSON[training.PlacementTestAttemptDetail](t, revRec.Body.Bytes())
	if len(rev.Items) != 2 || !rev.Items[0].IsCorrect || !rev.Items[1].IsCorrect {
		t.Fatalf("unexpected attempt review: %+v", rev)
	}

	// Verify placement_assessments row has method=auto_test & attemptId
	me1 := mustDecodeJSON[training.TrainingMe](t, e.do(t, http.MethodGet, "/v1/training/me", tokStu1, nil).Body.Bytes())
	if me1.LatestAssessment == nil || me1.LatestAssessment.Method != "auto_test" || me1.LatestAssessment.AttemptID == nil || *me1.LatestAssessment.AttemptID != attempt.ID {
		t.Fatalf("unexpected latestAssessment: %+v", me1.LatestAssessment)
	}

	// Manager clears stu1 eligibility -> test available and retake allowed again
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/students/"+stu1ID+"/eligibility", tokMgr, map[string]any{"courseId": nil}); rec.Code != http.StatusOK {
		t.Fatalf("clear eligibility: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	clearedInfo := mustDecodeJSON[training.PlacementTestStudentInfo](t, e.do(t, http.MethodGet, "/v1/training/placement-test", tokStu1, nil).Body.Bytes())
	if !clearedInfo.Available {
		t.Fatalf("expected available=true after clearing eligibility, got %+v", clearedInfo)
	}
	if rec := e.do(t, http.MethodPost, "/v1/training/placement-test/attempts", tokStu1, nil); rec.Code != http.StatusCreated {
		t.Fatalf("retake after clear eligibility: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 5. Complete-beginner fast-path (stu2)
	begRec := e.do(t, http.MethodPost, "/v1/training/placement-test/beginner", tokStu2, nil)
	if begRec.Code != http.StatusOK {
		t.Fatalf("beginner placement: want 200, got %d (%s)", begRec.Code, begRec.Body.String())
	}
	beg := mustDecodeJSON[training.BeginnerPlacementResult](t, begRec.Body.Bytes())
	if beg.PlacedCourseID != c1ID {
		t.Fatalf("beginner placedCourseId: want %s, got %s", c1ID, beg.PlacedCourseID)
	}
	me2 := mustDecodeJSON[training.TrainingMe](t, e.do(t, http.MethodGet, "/v1/training/me", tokStu2, nil).Body.Bytes())
	if me2.LatestAssessment == nil || me2.LatestAssessment.Method != "self_beginner" {
		t.Fatalf("expected self_beginner method, got %+v", me2.LatestAssessment)
	}
	if rec := e.do(t, http.MethodPost, "/v1/training/placement-test/beginner", tokStu2, nil); rec.Code != http.StatusConflict {
		t.Fatalf("second beginner placement: want 409, got %d", rec.Code)
	}
	stu2Info := mustDecodeJSON[training.PlacementTestStudentInfo](t, e.do(t, http.MethodGet, "/v1/training/placement-test", tokStu2, nil).Body.Bytes())
	if stu2Info.Available || stu2Info.ActiveAttemptID != nil {
		t.Fatalf("expected available=false after beginner placement, got %+v", stu2Info)
	}

	// 6. Option A: expired attempt with partial answers does NOT auto-place on resume;
	// student sees expiredAttempt on GET /placement-test and can either retake once or explicitly submit saved answers.
	a3 := mustDecodeJSON[training.PlacementTestAttempt](t, e.do(t, http.MethodPost, "/v1/training/placement-test/attempts", tokStu3, nil).Body.Bytes())
	if a3.ServerTime.IsZero() {
		t.Fatalf("expected non-zero serverTime on attempt")
	}
	if rec := e.do(t, http.MethodPatch, "/v1/training/placement-test/attempts/"+a3.ID+"/answers", tokStu3, map[string]any{
		"answers": map[string]string{q1ID: q1OptB, q2ID: q2OptA}, // 2/2 correct in v2
	}); rec.Code != http.StatusOK {
		t.Fatalf("stu3 autosave: want 200, got %d", rec.Code)
	}
	if _, err := e.pool.Exec(ctx, `update app.placement_test_attempts set expires_at = $2 where id = $1`, a3.ID, time.Now().Add(-2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	info3 := mustDecodeJSON[training.PlacementTestStudentInfo](t, e.do(t, http.MethodGet, "/v1/training/placement-test", tokStu3, nil).Body.Bytes())
	if info3.ExpiredAttempt == nil || !info3.ExpiredAttempt.CanRetake || info3.ExpiredAttempt.AnsweredCount != 2 {
		t.Fatalf("expected expiredAttempt(canRetake=true, answered=2), got %+v", info3.ExpiredAttempt)
	}
	// Explicit submit of the expired attempt with saved partial answers grades it.
	res3 := mustDecodeJSON[training.PlacementTestResult](t, e.do(t, http.MethodPost, "/v1/training/placement-test/attempts/"+a3.ID+"/submit", tokStu3, nil).Body.Bytes())
	if res3.Score != 2 || res3.PlacedCourseID != c1ID {
		t.Fatalf("expected stu3 score=2 placed into %s, got %+v", c1ID, res3)
	}
	me3 := mustDecodeJSON[training.TrainingMe](t, e.do(t, http.MethodGet, "/v1/training/me", tokStu3, nil).Body.Bytes())
	if me3.Eligibility.EligibleCourseID == nil || *me3.Eligibility.EligibleCourseID != c1ID {
		t.Fatalf("expected stu3 placed into %s, got %+v", c1ID, me3.Eligibility)
	}
	if me3.LatestAssessment == nil || me3.LatestAssessment.Score == nil || *me3.LatestAssessment.Score != 2 {
		t.Fatalf("expected stu3 score=2, got %+v", me3.LatestAssessment)
	}

	// 7. Audit log verification
	var auditCount int
	if err := e.pool.QueryRow(ctx, `
		select count(*)::int from app.audit_log
		where action in ('training.placement_test.draft', 'training.placement_test.publish', 'training.placement_test.update')`).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount < 4 {
		t.Fatalf("expected >=4 placement_test audit log rows, got %d", auditCount)
	}
}

func TestPlacementTestSecurityEdgeCasesAndMagicBytes(t *testing.T) {
	e, mem := openTestEnvWithMemoryStorage(t)
	ctx := context.Background()
	resetPT := func() {
		for _, q := range []string{
			`delete from app.placement_assessments where attempt_id is not null`,
			`delete from app.placement_test_attempts`,
			`delete from app.placement_test_versions`,
			`delete from app.placement_tests`,
		} {
			if _, err := e.pool.Exec(ctx, q); err != nil {
				t.Fatalf("reset placement test tables (%s): %v", q, err)
			}
		}
	}
	resetPT()
	t.Cleanup(resetPT)

	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	_, teacherAccID := e.seedTeacher(t, "PT Guard Teacher")
	viewerID, viewerEmail := e.seedTeamStaff(t, "viewer", "manager", []string{"surgalt"})
	guardID, guardEmail := e.seedAccount(t, "guardian")

	var teacherEmail string
	if err := e.pool.QueryRow(ctx, `select email from app.accounts where id = $1`, teacherAccID).Scan(&teacherEmail); err != nil {
		t.Fatal(err)
	}
	tokMgr := e.token(t, mgrID, mgrEmail)
	tokTeacher := e.token(t, teacherAccID, teacherEmail)
	tokViewer := e.token(t, viewerID, viewerEmail)
	tokGuard := e.token(t, guardID, guardEmail)

	c1ID, _ := e.seedCourseWithSteps(t, "PTSEC1-"+uuid.NewString()[:4], "Level 1", []string{"S1"})
	c2ID, _ := e.seedCourseWithSteps(t, "PTSEC2-"+uuid.NewString()[:4], "Level 2", []string{"S1"})

	// RBAC: guardian blocked on student route; teacher & viewer blocked on PATCH & uploads
	if rec := e.do(t, http.MethodGet, "/v1/training/placement-test", tokGuard, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("guardian GET placement-test: want 403, got %d", rec.Code)
	}
	for _, tc := range []struct {
		name, tok string
	}{
		{"teacher", tokTeacher},
		{"viewer", tokViewer},
	} {
		if rec := e.do(t, http.MethodPatch, "/admin/v1/training/placement-test", tc.tok, map[string]any{"active": false}); rec.Code != http.StatusForbidden {
			t.Fatalf("%s PATCH placement-test: want 403, got %d", tc.name, rec.Code)
		}
		if rec := e.do(t, http.MethodPost, "/admin/v1/training/placement-test/uploads", tc.tok, map[string]any{
			"filename": "x.png", "kind": "image", "sizeBytes": 100,
		}); rec.Code != http.StatusForbidden {
			t.Fatalf("%s POST uploads: want 403, got %d", tc.name, rec.Code)
		}
	}

	// Publish a simple 2-question test covering JPEG/WebP/M4A/WAV/raw-MP3 magic bytes
	uploadBytes := func(filename, kind string, content []byte) string {
		rec := e.do(t, http.MethodPost, "/admin/v1/training/placement-test/uploads", tokMgr, map[string]any{
			"filename": filename, "kind": kind, "sizeBytes": len(content),
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("upload %s: want 200, got %d (%s)", filename, rec.Code, rec.Body.String())
		}
		key := mustDecodeJSON[map[string]string](t, rec.Body.Bytes())["key"]
		if err := mem.Put(ctx, key, bytes.NewReader(content), int64(len(content)), ""); err != nil {
			t.Fatal(err)
		}
		return key
	}

	jpegKey := uploadBytes("a.jpg", "image", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10})
	webpKey := uploadBytes("b.webp", "image", append([]byte("RIFF\x10\x00\x00\x00WEBP"), make([]byte, 8)...))
	m4aKey := uploadBytes("c.m4a", "audio", append([]byte{0x00, 0x00, 0x00, 0x18}, []byte("ftypM4A \x00\x00\x00\x00")...))
	wavKey := uploadBytes("d.wav", "audio", append([]byte("RIFF\x24\x00\x00\x00WAVE"), make([]byte, 8)...))
	mp3RawKey := uploadBytes("e.mp3", "audio", []byte{0xFF, 0xFB, 0x90, 0x64, 0x00, 0x00})
	htmlAsPngKey := uploadBytes("evil.png", "image", []byte("<html><script>alert(1)</script></html>"))

	q1ID, q2ID := uuid.NewString(), uuid.NewString()
	q1OptA, q1OptB := uuid.NewString(), uuid.NewString()
	q2OptA, q2OptB := uuid.NewString(), uuid.NewString()

	buildDraft := func(imgKey string) map[string]any {
		return map[string]any{
			"title":            "Security Test",
			"timeLimitMinutes": 10,
			"scoringMode":      "score_bands",
			"questions": []map[string]any{
				{
					"id":       q1ID,
					"prompt":   "Q1",
					"points":   1,
					"imageKey": imgKey,
					"audioKey": m4aKey,
					"options": []map[string]any{
						{"id": q1OptA, "text": "A", "imageKey": webpKey, "isCorrect": true},
						{"id": q1OptB, "text": "B", "isCorrect": false},
					},
				},
				{
					"id":       q2ID,
					"prompt":   "Q2",
					"points":   1,
					"audioKey": wavKey,
					"options": []map[string]any{
						{"id": q2OptA, "text": "A", "isCorrect": true},
						{"id": q2OptB, "text": "B", "isCorrect": false},
					},
				},
			},
			"bands": []map[string]any{
				{"minScore": 0, "maxScore": 1, "courseId": c1ID},
				{"minScore": 2, "maxScore": 2, "courseId": c2ID},
			},
		}
	}

	// HTML disguised as PNG must be rejected on publish
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/placement-test/publish", tokMgr, map[string]any{
		"draft": buildDraft(htmlAsPngKey),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("html disguised as png: want 400, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Valid JPEG + WebP + M4A + WAV + raw MPEG MP3 publish succeeds
	validDraft := buildDraft(jpegKey)
	qs := validDraft["questions"].([]map[string]any)
	qs[0]["options"].([]map[string]any)[1]["text"] = "B"
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/placement-test/publish", tokMgr, map[string]any{
		"draft": validDraft,
	}); rec.Code != http.StatusOK {
		t.Fatalf("publish valid magic bytes: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	// Verify raw MP3 frame header also passes
	qs[1]["audioKey"] = mp3RawKey
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/placement-test/publish", tokMgr, map[string]any{
		"draft": validDraft,
	}); rec.Code != http.StatusOK {
		t.Fatalf("publish raw mp3: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 1. Deactivate test -> deactivate band course -> reactivate test must fail with 400
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/placement-test", tokMgr, map[string]any{"active": false}); rec.Code != http.StatusOK {
		t.Fatalf("deactivate test: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/courses/"+c2ID, tokMgr, map[string]any{"active": false}); rec.Code != http.StatusOK {
		t.Fatalf("deactivate band course: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/placement-test", tokMgr, map[string]any{"active": true}); rec.Code != http.StatusBadRequest {
		t.Fatalf("reactivate test with inactive band course: want 400, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/courses/"+c2ID, tokMgr, map[string]any{"active": true}); rec.Code != http.StatusOK {
		t.Fatalf("re-enable band course: want 200, got %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/placement-test", tokMgr, map[string]any{"active": true}); rec.Code != http.StatusOK {
		t.Fatalf("reactivate test after course restored: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/placement-test", tokMgr, map[string]any{"active": nil}); rec.Code != http.StatusBadRequest {
		t.Fatalf("patch active null: want 400, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 2. Non-academy student & withdrawn student checks
	nonAcadID, nonAcadEmail := e.seedStudent(t, "Non", "Academy")
	if _, err := e.pool.Exec(ctx, `delete from app.student_programs where student_id = $1 and group_id = 'academy'`, nonAcadID); err != nil {
		t.Fatal(err)
	}
	tokNonAcad := e.token(t, nonAcadID, nonAcadEmail)
	naInfo := mustDecodeJSON[training.PlacementTestStudentInfo](t, e.do(t, http.MethodGet, "/v1/training/placement-test", tokNonAcad, nil).Body.Bytes())
	if naInfo.Available {
		t.Fatalf("expected non-academy GET placement-test available=false, got %+v", naInfo)
	}
	if rec := e.do(t, http.MethodPost, "/v1/training/placement-test/attempts", tokNonAcad, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("non-academy start attempt: want 403, got %d", rec.Code)
	}

	wdID, wdEmail := e.seedStudent(t, "With", "Drawn")
	tokWd := e.token(t, wdID, wdEmail)
	wdAtt := mustDecodeJSON[training.PlacementTestAttempt](t, e.do(t, http.MethodPost, "/v1/training/placement-test/attempts", tokWd, nil).Body.Bytes())
	if _, err := e.pool.Exec(ctx, `update app.students set training_status = 'withdrawn' where account_id = $1`, wdID); err != nil {
		t.Fatal(err)
	}
	wdInfo := mustDecodeJSON[training.PlacementTestStudentInfo](t, e.do(t, http.MethodGet, "/v1/training/placement-test", tokWd, nil).Body.Bytes())
	if wdInfo.Available || wdInfo.ActiveAttemptID != nil {
		t.Fatalf("withdrawn student GET placement-test: want unavailable, got %+v", wdInfo)
	}
	if rec := e.do(t, http.MethodPatch, "/v1/training/placement-test/attempts/"+wdAtt.ID+"/answers", tokWd, map[string]any{
		"answers": map[string]string{q1ID: q1OptA},
	}); rec.Code != http.StatusConflict {
		t.Fatalf("withdrawn mid-attempt autosave: want 409 student_not_active, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPost, "/v1/training/placement-test/attempts/"+wdAtt.ID+"/submit", tokWd, map[string]any{}); rec.Code != http.StatusConflict {
		t.Fatalf("withdrawn mid-attempt submit: want 409 student_not_active, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 3. Stale in_progress attempt expired by beginner shortcut and manager clear
	stuStaleID, stuStaleEmail := e.seedStudent(t, "Stale", "Attempt")
	tokStale := e.token(t, stuStaleID, stuStaleEmail)
	oldAtt := mustDecodeJSON[training.PlacementTestAttempt](t, e.do(t, http.MethodPost, "/v1/training/placement-test/attempts", tokStale, nil).Body.Bytes())
	if rec := e.do(t, http.MethodPost, "/v1/training/placement-test/beginner", tokStale, nil); rec.Code != http.StatusOK {
		t.Fatalf("beginner shortcut: want 200, got %d", rec.Code)
	}
	// Clear eligibility for retake -> oldAtt must be expired and NOT resumed
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/students/"+stuStaleID+"/eligibility", tokMgr, map[string]any{"courseId": nil}); rec.Code != http.StatusOK {
		t.Fatalf("clear eligibility: want 200, got %d", rec.Code)
	}
	staleInfo := mustDecodeJSON[training.PlacementTestStudentInfo](t, e.do(t, http.MethodGet, "/v1/training/placement-test", tokStale, nil).Body.Bytes())
	if !staleInfo.Available || staleInfo.ActiveAttemptID != nil {
		t.Fatalf("after clear eligibility expected available=true activeAttemptId=nil, got %+v", staleInfo)
	}
	newAtt := mustDecodeJSON[training.PlacementTestAttempt](t, e.do(t, http.MethodPost, "/v1/training/placement-test/attempts", tokStale, nil).Body.Bytes())
	if newAtt.ID == oldAtt.ID {
		t.Fatalf("expected fresh attempt after clear, got old attempt %s", oldAtt.ID)
	}

	// 4. Late submit ignores late body answers past expires_at + 30s; autosave returns 409 attempt_expired
	if rec := e.do(t, http.MethodPatch, "/v1/training/placement-test/attempts/"+newAtt.ID+"/answers", tokStale, map[string]any{
		"answers": map[string]string{q1ID: q1OptB}, // wrong
	}); rec.Code != http.StatusOK {
		t.Fatalf("save before expiry: want 200, got %d", rec.Code)
	}
	if _, err := e.pool.Exec(ctx, `update app.placement_test_attempts set expires_at = $2 where id = $1`, newAtt.ID, time.Now().Add(-2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if rec := e.do(t, http.MethodPatch, "/v1/training/placement-test/attempts/"+newAtt.ID+"/answers", tokStale, map[string]any{
		"answers": map[string]string{q1ID: q1OptA, q2ID: q2OptA},
	}); rec.Code != http.StatusConflict {
		t.Fatalf("autosave after expiry: want 409 attempt_expired, got %d", rec.Code)
	}
	lateRes := mustDecodeJSON[training.PlacementTestResult](t, e.do(t, http.MethodPost, "/v1/training/placement-test/attempts/"+newAtt.ID+"/submit", tokStale, map[string]any{
		"answers": map[string]string{q1ID: q1OptA, q2ID: q2OptA}, // must be ignored
	}).Body.Bytes())
	if lateRes.Score != 0 || lateRes.PlacedCourseID != c1ID {
		t.Fatalf("expected late submit to ignore late answers (score=0 -> %s), got %+v", c1ID, lateRes)
	}

	// 5. Teacher cannot mutate auto_test assessment via PATCH /admin/v1/training/assessments/{id}
	meStale := mustDecodeJSON[training.TrainingMe](t, e.do(t, http.MethodGet, "/v1/training/me", tokStale, nil).Body.Bytes())
	if meStale.LatestAssessment == nil {
		t.Fatalf("expected latestAssessment on stuStale")
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/assessments/"+meStale.LatestAssessment.ID, tokTeacher, map[string]any{
		"status":         "completed",
		"placedCourseId": c2ID,
	}); rec.Code != http.StatusConflict {
		t.Fatalf("teacher edit auto_test assessment: want 409 assessment_closed, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestPlacementTestOptionAExpiryAudioShuffleAndActivityBell(t *testing.T) {
	e, mem := openTestEnvWithMemoryStorage(t)
	ctx := context.Background()
	for _, q := range []string{
		`delete from app.student_activity`,
		`delete from app.placement_assessments where attempt_id is not null`,
		`delete from app.placement_test_attempts`,
		`delete from app.placement_test_versions`,
		`delete from app.placement_tests`,
	} {
		if _, err := e.pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}

	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	if _, err := e.pool.Exec(ctx, `update app.staff_members set bitrix_user_id = 9102 where account_id = $1`, mgrID); err != nil {
		t.Fatal(err)
	}
	stuID, stuEmail := e.seedStudent(t, "Opt", "Student")
	begID, begEmail := e.seedStudent(t, "Beg", "Student")
	tokMgr := e.token(t, mgrID, mgrEmail)
	tokStu := e.token(t, stuID, stuEmail)
	tokBeg := e.token(t, begID, begEmail)
	c1ID, _ := e.seedCourseWithSteps(t, "PTOPT1-"+uuid.NewString()[:4], "Course 1A", []string{"S1"})
	c2ID, _ := e.seedCourseWithSteps(t, "PTOPT2-"+uuid.NewString()[:4], "Course 1B", []string{"S1"})

	// Upload a valid MP3 (ID3 header) so we can exercise audioPlays & hasAudio.
	upRec := e.do(t, http.MethodPost, "/admin/v1/training/placement-test/uploads", tokMgr, map[string]any{
		"filename": "listen.mp3", "kind": "audio", "sizeBytes": 16,
	})
	if upRec.Code != http.StatusOK {
		t.Fatalf("audio upload presign: %d %s", upRec.Code, upRec.Body.String())
	}
	up := mustDecodeJSON[map[string]string](t, upRec.Body.Bytes())
	mp3 := []byte("ID3\x04\x00\x00\x00\x00\x00\x00dummy")
	if err := mem.Put(ctx, up["key"], bytes.NewReader(mp3), int64(len(mp3)), "audio/mpeg"); err != nil {
		t.Fatal(err)
	}

	qID := "77100000-0000-4000-8000-000000000001"
	o1, o2, o3, o4 := "78100000-0000-4000-8000-000000000001", "78100000-0000-4000-8000-000000000002", "78100000-0000-4000-8000-000000000003", "78100000-0000-4000-8000-000000000004"
	draft := map[string]any{
		"title":            "Option A Test",
		"description":      "Audio + shuffle",
		"timeLimitMinutes": 10,
		"scoringMode":      "score_bands",
		"questions": []map[string]any{{
			"id":            qID,
			"prompt":        "Listen",
			"points":        1,
			"audioKey":      up["key"],
			"maxAudioPlays": 2,
			"options": []map[string]any{
				{"id": o1, "text": "A", "isCorrect": false},
				{"id": o2, "text": "B", "isCorrect": true},
				{"id": o3, "text": "C", "isCorrect": false},
				{"id": o4, "text": "D", "isCorrect": false},
			},
		}},
		"bands": []map[string]any{
			{"minScore": 0, "maxScore": 0, "courseId": c1ID},
			{"minScore": 1, "maxScore": 1, "courseId": c2ID},
		},
	}
	// Save draft with beginnerCourseId unified in payload.
	putBody := map[string]any{
		"title": draft["title"], "description": draft["description"],
		"timeLimitMinutes": draft["timeLimitMinutes"], "scoringMode": draft["scoringMode"],
		"questions": draft["questions"], "bands": draft["bands"],
		"beginnerCourseId": c1ID,
	}
	if rec := e.do(t, http.MethodPut, "/admin/v1/training/placement-test/draft", tokMgr, putBody); rec.Code != http.StatusOK {
		t.Fatalf("put draft with beginnerCourseId: %d %s", rec.Code, rec.Body.String())
	}
	pubRec := e.do(t, http.MethodPost, "/admin/v1/training/placement-test/publish", tokMgr, map[string]any{
		"draft": draft, "beginnerCourseId": c1ID,
	})
	if pubRec.Code != http.StatusOK {
		t.Fatalf("publish: %d %s", pubRec.Code, pubRec.Body.String())
	}
	pub := mustDecodeJSON[training.AdminPlacementTest](t, pubRec.Body.Bytes())
	if pub.BeginnerCourseID == nil || *pub.BeginnerCourseID != c1ID {
		t.Fatalf("expected beginnerCourseId=%s after publish, got %+v", c1ID, pub.BeginnerCourseID)
	}

	info := mustDecodeJSON[training.PlacementTestStudentInfo](t, e.do(t, http.MethodGet, "/v1/training/placement-test", tokStu, nil).Body.Bytes())
	if !info.HasAudio {
		t.Fatalf("expected hasAudio=true")
	}

	// Attempt 1: deterministic shuffle + monotonic audioPlays + 0-answer expiry rejected.
	a1 := mustDecodeJSON[training.PlacementTestAttempt](t, e.do(t, http.MethodPost, "/v1/training/placement-test/attempts", tokStu, nil).Body.Bytes())
	if a1.ServerTime.IsZero() {
		t.Fatalf("expected serverTime on attempt")
	}
	a1Order := make([]string, len(a1.Questions[0].Options))
	for i, o := range a1.Questions[0].Options {
		a1Order[i] = o.ID
	}
	// Monotonic audioPlays: 0 -> 1 -> 2 -> 1 stays 2
	if rec := e.do(t, http.MethodPatch, "/v1/training/placement-test/attempts/"+a1.ID+"/answers", tokStu, map[string]any{
		"audioPlays": map[string]int{qID: 2},
	}); rec.Code != http.StatusOK {
		t.Fatalf("save audioPlays=2: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodPatch, "/v1/training/placement-test/attempts/"+a1.ID+"/answers", tokStu, map[string]any{
		"audioPlays": map[string]int{qID: 1},
	}); rec.Code != http.StatusOK {
		t.Fatalf("save lower audioPlays=1: %d %s", rec.Code, rec.Body.String())
	}
	a1Resume := mustDecodeJSON[training.PlacementTestAttempt](t, e.do(t, http.MethodPost, "/v1/training/placement-test/attempts", tokStu, nil).Body.Bytes())
	if a1Resume.AudioPlays[qID] != 2 {
		t.Fatalf("expected monotonic audioPlays=2 on resume, got %+v", a1Resume.AudioPlays)
	}
	for i, o := range a1Resume.Questions[0].Options {
		if o.ID != a1Order[i] {
			t.Fatalf("expected deterministic option order on resume: got %v want %v", a1Resume.Questions[0].Options, a1Order)
		}
	}

	// Expire attempt 1 with 0 answers: submit must return 409 attempt_expired_empty (never auto-place).
	if _, err := e.pool.Exec(ctx, `update app.placement_test_attempts set expires_at = $2 where id = $1`, a1.ID, time.Now().Add(-2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	expSubmit := e.do(t, http.MethodPost, "/v1/training/placement-test/attempts/"+a1.ID+"/submit", tokStu, nil)
	if expSubmit.Code != http.StatusConflict || !strings.Contains(expSubmit.Body.String(), "attempt_expired_empty") {
		t.Fatalf("empty expired submit: want 409 attempt_expired_empty, got %d %s", expSubmit.Code, expSubmit.Body.String())
	}
	// Student gets 1 retake (attempt 2).
	a2Rec := e.do(t, http.MethodPost, "/v1/training/placement-test/attempts", tokStu, nil)
	if a2Rec.Code != http.StatusCreated {
		t.Fatalf("retake attempt 2: want 201, got %d %s", a2Rec.Code, a2Rec.Body.String())
	}
	a2 := mustDecodeJSON[training.PlacementTestAttempt](t, a2Rec.Body.Bytes())
	if rec := e.do(t, http.MethodPatch, "/v1/training/placement-test/attempts/"+a2.ID+"/answers", tokStu, map[string]any{
		"answers": map[string]string{qID: o2},
	}); rec.Code != http.StatusOK {
		t.Fatalf("save a2 answer: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := e.pool.Exec(ctx, `update app.placement_test_attempts set expires_at = $2 where id = $1`, a2.ID, time.Now().Add(-2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	// 3rd start is blocked (2 expired attempts).
	a3Rec := e.do(t, http.MethodPost, "/v1/training/placement-test/attempts", tokStu, nil)
	if a3Rec.Code != http.StatusConflict || !strings.Contains(a3Rec.Body.String(), "retake_limit_reached") {
		t.Fatalf("3rd attempt after 2 expired: want 409 retake_limit_reached, got %d %s", a3Rec.Code, a3Rec.Body.String())
	}
	infoBlocked := mustDecodeJSON[training.PlacementTestStudentInfo](t, e.do(t, http.MethodGet, "/v1/training/placement-test", tokStu, nil).Body.Bytes())
	if !infoBlocked.RetakeBlocked || infoBlocked.Available {
		t.Fatalf("expected retakeBlocked=true available=false, got %+v", infoBlocked)
	}
	// Admin detail reports hasExpiredPlacementAttempt=true.
	detail := mustDecodeJSON[training.AdminTrainingStudentDetail](t, e.do(t, http.MethodGet, "/admin/v1/training/students/"+stuID, tokMgr, nil).Body.Bytes())
	if !detail.HasExpiredPlacementAttempt {
		t.Fatalf("expected hasExpiredPlacementAttempt=true on admin student detail")
	}

	// Staff reset clears expired attempts and allows retake.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/students/"+stuID+"/eligibility", tokMgr, map[string]any{"courseId": nil}); rec.Code != http.StatusOK {
		t.Fatalf("staff clear expired attempts: %d %s", rec.Code, rec.Body.String())
	}
	a3Fresh := mustDecodeJSON[training.PlacementTestAttempt](t, e.do(t, http.MethodPost, "/v1/training/placement-test/attempts", tokStu, nil).Body.Bytes())
	if res := e.do(t, http.MethodPost, "/v1/training/placement-test/attempts/"+a3Fresh.ID+"/submit", tokStu, map[string]any{
		"answers": map[string]string{qID: o2},
	}); res.Code != http.StatusOK {
		t.Fatalf("submit after reset: %d %s", res.Code, res.Body.String())
	}

	// An app before 1.4.0 asks for a meeting instead: the bell says so, and that it was taken back.
	oldID, oldEmail := e.seedStudent(t, "Old", "Student")
	tokOld := e.token(t, oldID, oldEmail)
	req := e.do(t, http.MethodPost, "/v1/training/assessments", tokOld, map[string]any{"format": "online"})
	if req.Code != http.StatusCreated {
		t.Fatalf("meeting request: %d %s", req.Code, req.Body.String())
	}
	asked := mustDecodeJSON[training.PlacementAssessment](t, req.Body.Bytes())
	for range 2 { // the second time there is nothing to take back, and nothing to say
		e.do(t, http.MethodDelete, "/v1/training/assessments/"+asked.ID, tokOld, nil)
	}
	for _, kind := range []string{"placement_meeting", "placement_meeting_cancelled"} {
		var n int
		if err := e.pool.QueryRow(ctx, `select count(*)::int from app.student_activity where kind = $1 and student_id = $2 and staff @> array[9102::bigint]`, kind, oldID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Fatalf("%s: want 1 bell row for manager 9102, got %d", kind, n)
		}
	}

	// Beginner shortcut also records activity bell event.
	if rec := e.do(t, http.MethodPost, "/v1/training/placement-test/beginner", tokBeg, nil); rec.Code != http.StatusOK {
		t.Fatalf("beginner shortcut: %d %s", rec.Code, rec.Body.String())
	}
	var ptAct, begAct int
	if err := e.pool.QueryRow(ctx, `select count(*)::int from app.student_activity where kind = 'placement_test' and staff @> array[9102::bigint]`).Scan(&ptAct); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `select count(*)::int from app.student_activity where kind = 'placement_beginner' and staff @> array[9102::bigint]`).Scan(&begAct); err != nil {
		t.Fatal(err)
	}
	if ptAct != 1 || begAct != 1 {
		t.Fatalf("expected 1 placement_test and 1 placement_beginner activity row for manager 9102, got pt=%d beg=%d", ptAct, begAct)
	}
}
