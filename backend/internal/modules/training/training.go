// Package training — Module 9: Сургалтын төв (training centre: dynamic levels & schedules,
// placement assessments, level-gated enrollment, classes, sessions, attendance, and progress).
// Owner: Tushig. Bitrix: pipeline C3, SPA 1038 (students per level), SPA 1062 (classes and seats).
package training

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// GuardianChecker verifies whether a guardian has an active link to a student (implemented by modules/guardians).
type GuardianChecker interface {
	CanRead(ctx context.Context, guardianID, studentID string) (bool, error)
}

// ActivityTeller records student placement actions in the staff activity bell (implemented by modules/crm.Activity).
type ActivityTeller interface {
	// The recorder takes how the student was placed: a test's method, self_beginner, or (no level yet) meeting and
	// meeting_cancelled.
	PrepareTrainingActivity(ctx context.Context, student string) func(pgx.Tx, string, string, *int, *int) error
}

type Module struct {
	d      *deps.Deps
	guard  GuardianChecker
	tell   ActivityTeller
	notify Notifier
	now    func() time.Time
}

func New(d *deps.Deps, guard GuardianChecker, tell ActivityTeller, notify Notifier) *Module {
	return &Module{d: d, guard: guard, tell: tell, notify: notify, now: time.Now}
}

func (m *Module) Routes(r chi.Router) {
	r.Get("/training/schedule-types", httpx.H(m.listScheduleTypes))
	r.Get("/training/courses", httpx.H(m.listCourses))
	r.Get("/training/courses/{id}", httpx.H(m.getCourse))

	r.Group(func(r chi.Router) {
		r.Use(auth.RequireKind(auth.KindStudent))
		r.Get("/training/me", httpx.H(m.getMe))
		r.Get("/training/me/attendance", httpx.H(m.getMyAttendance))
		r.Get("/training/placement-test", httpx.H(m.getStudentPlacementTest))
		r.Post("/training/placement-test/attempts", httpx.H(m.startPlacementTestAttempt))
		r.Patch("/training/placement-test/attempts/{id}/answers", httpx.H(m.savePlacementTestAnswers))
		r.Post("/training/placement-test/attempts/{id}/submit", httpx.H(m.submitPlacementTestAttempt))
		r.Post("/training/placement-test/beginner", httpx.H(m.selectBeginnerPlacement))
		r.Post("/training/assessments", httpx.H(m.requestAssessment))
		r.Delete("/training/assessments/{id}", httpx.H(m.cancelAssessment))
		r.Post("/training/classes/{id}/enroll", httpx.H(m.enrollClass))
		r.Delete("/training/classes/{id}/enroll", httpx.H(m.cancelEnrollment))
	})

	r.Group(func(r chi.Router) {
		r.Use(auth.RequireKind(auth.KindGuardian))
		r.Get("/guardian/children/{studentID}/training", httpx.H(m.guardianChildTraining))
		r.Get("/guardian/children/{studentID}/training/attendance", httpx.H(m.guardianChildAttendance))
	})
}

func (m *Module) AdminRoutes(r chi.Router) {
	r.Route("/training", func(r chi.Router) {
		// Read endpoints: admins and surgalt team members (including viewers).
		r.Group(func(r chi.Router) {
			r.Use(m.withAccess)
			r.Use(requireTrainingAccess(staffAccess.canView))
			r.Get("/courses", httpx.H(m.adminListCourses))
			r.Get("/courses/{id}", httpx.H(m.adminGetCourse))
			r.Get("/classes", httpx.H(m.adminListClasses))
			r.Get("/classes/{id}", httpx.H(m.adminGetClass))
			r.Get("/classes/{id}/attendance-matrix", httpx.H(m.adminGetClassAttendanceMatrix))
			r.Get("/sessions", httpx.H(m.adminListSessions))
			r.Get("/classes/{id}/sessions", httpx.H(m.adminListClassSessions))
			r.Get("/sessions/{id}/attendance", httpx.H(m.adminGetSessionAttendance))
			r.Get("/schedule-types", httpx.H(m.adminListScheduleTypes))
			r.Get("/teachers", httpx.H(m.adminListTeachers))
			r.Get("/students", httpx.H(m.adminListTrainingStudents))
			r.Get("/students/{studentId}", httpx.H(m.adminGetTrainingStudent))
			r.Get("/students/{studentId}/attendance", httpx.H(m.adminGetTrainingStudentAttendance))
			r.Get("/classes/{id}/enrollments", httpx.H(m.adminListClassEnrollments))
			r.Get("/classes/{id}/fees", httpx.NotImplemented("Tushig"))
			r.Get("/classes/{id}/payments", httpx.H(m.adminListClassPayments))
			r.Get("/payments", httpx.H(m.adminListWaitingPayments))
			r.Get("/assessments", httpx.H(m.adminListAssessments))
			r.Get("/placement-test", httpx.H(m.adminGetPlacementTest))
			r.Get("/placement-test/attempts/{id}", httpx.H(m.adminGetPlacementTestAttempt))
		})

		// Daily teacher/staff operations: admins and non-viewer, non-accountant surgalt staff/managers.
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireStaff(auth.RoleConsultant, auth.RoleEditor))
			r.Use(m.withAccess)
			r.Use(requireTrainingAccess(staffAccess.canOperate))
			r.Patch("/students/{studentId}/eligibility", httpx.H(m.adminSetStudentEligibility))
			// A teacher registers students to their own classes and marks them paid (process map CP-020, CP-021).
			r.Post("/classes/{id}/enrollments", httpx.H(m.adminEnrollStudent))
			r.Post("/classes/{id}/enrollments/{studentId}/transfer", httpx.H(m.adminTransferEnrollment))
			r.Post("/payments/{id}/{action}", httpx.H(m.adminPaymentAction))
			r.Patch("/classes/{id}/enrollments/{studentId}", httpx.H(m.adminPatchEnrollment))
			r.Patch("/classes/{id}/progress", httpx.H(m.adminBulkPatchClassProgress))
			r.Patch("/classes/{id}/students/{studentId}/progress", httpx.H(m.adminPatchStudentProgress))
			r.Post("/classes/{id}/sessions", httpx.H(m.adminCreateClassSession))
			r.Post("/classes/{id}/sessions/generate", httpx.H(m.adminGenerateClassSessions))
			r.Patch("/sessions/{id}", httpx.H(m.adminPatchSession))
			r.Put("/sessions/{id}/attendance", httpx.H(m.adminPutSessionAttendance))
			r.Delete("/sessions/{id}", httpx.H(m.adminDeleteSession))
			r.Patch("/assessments/{id}", httpx.H(m.adminPatchAssessment))
		})

		// Catalog and teachers: admins and surgalt managers only.
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireStaff(auth.RoleConsultant, auth.RoleEditor))
			r.Use(m.withAccess)
			r.Use(requireTrainingAccess(staffAccess.canManageCatalog))
			r.Get("/teachers/setup", httpx.H(m.adminTeacherSetup))
			r.Post("/teachers", httpx.H(m.adminCreateTeacher))
			r.Patch("/teachers/{id}", httpx.H(m.adminPatchTeacher))
			r.Post("/courses", httpx.H(m.adminCreateCourse))
			r.Patch("/courses/{id}", httpx.H(m.adminPatchCourse))
			r.Put("/courses/{id}/steps", httpx.H(m.adminPutCourseSteps))
			r.Post("/schedule-types", httpx.H(m.adminCreateScheduleType))
			r.Patch("/schedule-types/{id}", httpx.H(m.adminPatchScheduleType))
			r.Post("/courses/{id}/classes", httpx.H(m.adminCreateClass))
			r.Patch("/classes/{id}", httpx.H(m.adminPatchClass))
			r.Put("/placement-test/draft", httpx.H(m.adminPutPlacementTestDraft))
			r.Post("/placement-test/publish", httpx.H(m.adminPublishPlacementTest))
			r.Patch("/placement-test", httpx.H(m.adminPatchPlacementTest))
			r.Post("/placement-test/uploads", httpx.H(m.adminUploadPlacementTestMedia))
		})
	})
}

/* ───────────── DTOs ───────────── */

type TrainingScheduleType struct {
	ID             string `json:"id"`
	Code           string `json:"code"`
	Label          string `json:"label"`
	Description    string `json:"description"`
	SortOrder      int    `json:"sortOrder"`
	Active         bool   `json:"active"`
	ComingSoon     bool   `json:"comingSoon"`
	BitrixOptionID *int64 `json:"bitrixOptionId"`
}

type ScheduleTypeRef struct {
	ID         string `json:"id"`
	Code       string `json:"code"`
	Label      string `json:"label"`
	ComingSoon bool   `json:"comingSoon"`
}

type TrainingCourse struct {
	ID                string  `json:"id"`
	LevelCode         *string `json:"levelCode"`
	Title             string  `json:"title"`
	SortOrder         int     `json:"sortOrder"`
	NextCourseID      *string `json:"nextCourseId"`
	BitrixOptionID    *int64  `json:"bitrixOptionId,omitempty"`
	Description       string  `json:"description"`
	Mode              *string `json:"mode"`
	Active            bool    `json:"active"`
	CurriculumVersion int     `json:"curriculumVersion"`
	StepCount         int     `json:"stepCount"`
	OpenClassCount    int     `json:"openClassCount"`
	AccessState       *string `json:"accessState"`
}

type CurriculumStep struct {
	ID          string `json:"id"`
	StepOrder   int    `json:"stepOrder"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Completed   bool   `json:"completed"`
}

type TrainingClass struct {
	ID                string           `json:"id"`
	CourseID          string           `json:"courseId"`
	Name              string           `json:"name"`
	StartsOn          *string          `json:"startsOn"`
	Schedule          map[string]any   `json:"schedule"`
	ScheduleType      *ScheduleTypeRef `json:"scheduleType"`
	Seats             *int             `json:"seats"`
	SeatsTaken        int              `json:"seatsTaken"`
	Status            string           `json:"status"`
	CurriculumVersion int              `json:"curriculumVersion"`
	TeacherID         *string          `json:"teacherId"`
	TeacherName       *string          `json:"teacherName"`
	EnrollmentStatus  *string          `json:"enrollmentStatus"`
}

type AdminTrainingClass struct {
	TrainingClass
	CourseTitle string  `json:"courseTitle"`
	LevelCode   *string `json:"levelCode"`
	// MonthlyFee: tögrög, printed on the training contract; nil until staff set it.
	MonthlyFee           *int `json:"monthlyFee"`
	SessionCount         int  `json:"sessionCount"`
	UpcomingSessionCount int  `json:"upcomingSessionCount"`
	PendingCount         int  `json:"pendingCount"`
	UnmarkedSessionCount int  `json:"unmarkedSessionCount"`
	IsMine               bool `json:"isMine"`
	// CanOperate says whether the caller may change this class's roster, progress, sessions and attendance:
	// admins, surgalt managers, and the class's own teacher (any surgalt operator when it has no teacher).
	CanOperate bool `json:"canOperate"`
}

type AdminTrainingClassDetail struct {
	AdminTrainingClass
	Steps []CurriculumStep `json:"steps"`
}

type AdminStudentEnrollment struct {
	EnrolledClass
	CurriculumVersion   int        `json:"curriculumVersion"`
	LastCompletedStepID *string    `json:"lastCompletedStepId"`
	CanOperate          bool       `json:"canOperate"`
	PaymentReportedAt   *time.Time `json:"paymentReportedAt"`
	AttendanceRate      *float64   `json:"attendanceRate"`
}

type AdminTrainingStudentDetail struct {
	Profile                    TrainingProfile          `json:"profile"`
	Phone                      *string                  `json:"phone"`
	Email                      *string                  `json:"email"`
	BitrixContactID            *int64                   `json:"bitrixContactId"`
	AcademyBitrixDealID        *int64                   `json:"academyBitrixDealId"`
	Graduated                  bool                     `json:"graduated"`
	Eligibility                TrainingEligibility      `json:"eligibility"`
	LatestAssessment           *PlacementAssessment     `json:"latestAssessment"`
	HasExpiredPlacementAttempt bool                     `json:"hasExpiredPlacementAttempt"`
	Enrollments                []AdminStudentEnrollment `json:"enrollments"`
	Progress                   []CourseProgress         `json:"progress"`
	AttendanceSummary          AttendanceSummary        `json:"attendanceSummary"`
}

type ClassSessionItem struct {
	ID              string    `json:"id"`
	ClassID         string    `json:"classId"`
	TeacherID       string    `json:"teacherId"`
	TeacherName     string    `json:"teacherName"`
	Title           string    `json:"title"`
	StartsAt        time.Time `json:"startsAt"`
	EndsAt          time.Time `json:"endsAt"`
	LocationOrLink  string    `json:"locationOrLink"`
	Status          string    `json:"status"`
	AttendanceCount int       `json:"attendanceCount"`
	CanOperate      bool      `json:"canOperate"`
}

type AdminTrainingSession struct {
	ClassSessionItem
	ClassName           string  `json:"className"`
	CourseID            string  `json:"courseId"`
	CourseTitle         string  `json:"courseTitle"`
	LevelCode           *string `json:"levelCode"`
	ClassStatus         string  `json:"classStatus"`
	IsMine              bool    `json:"isMine"`
	ActiveStudentsCount int     `json:"activeStudentsCount"`
	PresentCount        int     `json:"presentCount"`
}

type SessionAttendance struct {
	SessionID string              `json:"sessionId"`
	ClassID   string              `json:"classId"`
	Date      string              `json:"date"`
	Items     []AttendanceDayItem `json:"items"`
}

type AttendanceMatrixSession struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	StartsAt   time.Time `json:"startsAt"`
	Status     string    `json:"status"`
	CanOperate bool      `json:"canOperate"`
}

type AttendanceMatrixStudent struct {
	AccountID           string            `json:"accountId"`
	FullName            string            `json:"fullName"`
	Status              string            `json:"status"`
	Rate                *float64          `json:"rate"`
	ConsecutiveAbsences int               `json:"consecutiveAbsences"`
	Marks               map[string]string `json:"marks"`
}

type ClassAttendanceMatrix struct {
	ClassID  string                    `json:"classId"`
	Sessions []AttendanceMatrixSession `json:"sessions"`
	Students []AttendanceMatrixStudent `json:"students"`
}

type TrainingStudentOption struct {
	AccountID                  string     `json:"accountId"`
	FullName                   string     `json:"fullName"`
	Phone                      *string    `json:"phone"`
	TrainingStatus             string     `json:"trainingStatus"`
	Graduated                  bool       `json:"graduated"`
	EligibleCourseID           *string    `json:"eligibleCourseId"`
	EligibleLevelCode          *string    `json:"eligibleLevelCode"`
	EligibilitySource          *string    `json:"eligibilitySource"`
	ActiveClassID              *string    `json:"activeClassId"`
	ActiveClassName            *string    `json:"activeClassName"`
	ActiveClassCourseID        *string    `json:"activeClassCourseId"`
	ActiveClassLevelCode       *string    `json:"activeClassLevelCode"`
	EnrollmentStatus           *string    `json:"enrollmentStatus"`
	PaidAt                     *time.Time `json:"paidAt"`
	PaymentReportedAt          *time.Time `json:"paymentReportedAt"`
	ContractStatus             *string    `json:"contractStatus"`
	EnrolledAt                 *time.Time `json:"enrolledAt"`
	StageSince                 *time.Time `json:"stageSince"`
	CompletedCycles            int        `json:"completedCycles"`
	AcademyBitrixDealID        *int64     `json:"academyBitrixDealId"`
	AttendanceRate             *float64   `json:"attendanceRate"`
	TeacherName                *string    `json:"teacherName"`
	CompletedSteps             int        `json:"completedSteps"`
	TotalSteps                 int        `json:"totalSteps"`
	OpenAssessmentID           *string    `json:"openAssessmentId"`
	OpenAssessmentStatus       *string    `json:"openAssessmentStatus"`
	HasExpiredPlacementAttempt bool       `json:"hasExpiredPlacementAttempt"`
	IsMyStudent                bool       `json:"isMyStudent"`
	EligibleForCourse          bool       `json:"eligibleForCourse"`
}

type CourseStepsResult struct {
	CourseID          string           `json:"courseId"`
	CurriculumVersion int              `json:"curriculumVersion"`
	Steps             []CurriculumStep `json:"steps"`
}

type BulkProgressResult struct {
	ClassID             string  `json:"classId"`
	LastCompletedStepID *string `json:"lastCompletedStepId"`
	UpdatedCount        int     `json:"updatedCount"`
}

type TrainingTeacher struct {
	ID       string `json:"id"`
	FullName string `json:"fullName"`
	Status   string `json:"status"`
}

type TrainingCourseDetail struct {
	ID                string           `json:"id"`
	LevelCode         *string          `json:"levelCode"`
	Title             string           `json:"title"`
	SortOrder         int              `json:"sortOrder"`
	NextCourseID      *string          `json:"nextCourseId"`
	Description       string           `json:"description"`
	Mode              *string          `json:"mode"`
	CurriculumVersion int              `json:"curriculumVersion"`
	AccessState       *string          `json:"accessState"`
	Steps             []CurriculumStep `json:"steps"`
	Classes           []TrainingClass  `json:"classes"`
}

type TrainingProfile struct {
	AccountID      string `json:"accountId"`
	FullName       string `json:"fullName"`
	TrainingStatus string `json:"trainingStatus"`
}

type TrainingEligibility struct {
	EligibleCourseID    *string    `json:"eligibleCourseId"`
	EligibleLevelCode   *string    `json:"eligibleLevelCode"`
	EligibleCourseTitle *string    `json:"eligibleCourseTitle"`
	Source              *string    `json:"source"`
	UpdatedAt           *time.Time `json:"updatedAt"`
}

type PlacementAssessment struct {
	ID                string     `json:"id"`
	StudentID         string     `json:"studentId"`
	StudentName       string     `json:"studentName,omitempty"`
	Format            string     `json:"format"`
	Method            string     `json:"method,omitempty"`
	AttemptID         *string    `json:"attemptId,omitempty"`
	Score             *int       `json:"score,omitempty"`
	MaxScore          *int       `json:"maxScore,omitempty"`
	Status            string     `json:"status"`
	ScheduledAt       *time.Time `json:"scheduledAt"`
	TestURL           string     `json:"testUrl"`
	PlacedCourseID    *string    `json:"placedCourseId"`
	PlacedLevelCode   *string    `json:"placedLevelCode"`
	PlacedCourseTitle *string    `json:"placedCourseTitle"`
	EvaluatedAt       *time.Time `json:"evaluatedAt"`
	Note              string     `json:"note"`
	CreatedAt         time.Time  `json:"createdAt"`
}

type EnrolledClass struct {
	ClassID          string           `json:"classId"`
	ClassName        string           `json:"className"`
	ClassStatus      string           `json:"classStatus"`
	StartsOn         *string          `json:"startsOn"`
	CourseID         string           `json:"courseId"`
	CourseTitle      string           `json:"courseTitle"`
	LevelCode        *string          `json:"levelCode"`
	TeacherName      *string          `json:"teacherName"`
	Schedule         map[string]any   `json:"schedule"`
	ScheduleType     *ScheduleTypeRef `json:"scheduleType"`
	EnrollmentStatus string           `json:"enrollmentStatus"`
	PaidAt           *time.Time       `json:"paidAt"`
	ContractSignedAt *time.Time       `json:"contractSignedAt"`
	ContractStatus   string           `json:"contractStatus"`
	ExamResult       *string          `json:"examResult"`
	Note             string           `json:"note"`
	EnrolledAt       time.Time        `json:"enrolledAt"`
}

type UpcomingSession struct {
	ID             string    `json:"id"`
	ClassID        string    `json:"classId"`
	ClassName      string    `json:"className"`
	CourseTitle    string    `json:"courseTitle"`
	LevelCode      *string   `json:"levelCode"`
	Title          string    `json:"title"`
	StartsAt       time.Time `json:"startsAt"`
	EndsAt         time.Time `json:"endsAt"`
	LocationOrLink string    `json:"locationOrLink"`
	Status         string    `json:"status"`
	TeacherName    string    `json:"teacherName"`
}

type CourseProgress struct {
	CourseID            string           `json:"courseId"`
	CourseTitle         string           `json:"courseTitle"`
	LevelCode           *string          `json:"levelCode"`
	Status              string           `json:"status"`
	LastCompletedStepID *string          `json:"lastCompletedStepId"`
	CompletedSteps      int              `json:"completedSteps"`
	TotalSteps          int              `json:"totalSteps"`
	UpdatedAt           time.Time        `json:"updatedAt"`
	Steps               []CurriculumStep `json:"steps"`
}

type AttendanceSummary struct {
	Present int `json:"present"`
	Absent  int `json:"absent"`
	Late    int `json:"late"`
	Excused int `json:"excused"`
	Total   int `json:"total"`
}

type TrainingMe struct {
	Profile           TrainingProfile      `json:"profile"`
	Eligibility       TrainingEligibility  `json:"eligibility"`
	LatestAssessment  *PlacementAssessment `json:"latestAssessment"`
	Enrollments       []EnrolledClass      `json:"enrollments"`
	UpcomingSessions  []UpcomingSession    `json:"upcomingSessions"`
	Progress          []CourseProgress     `json:"progress"`
	AttendanceSummary AttendanceSummary    `json:"attendanceSummary"`
}

type AttendanceRecord struct {
	ID           string    `json:"id"`
	SessionID    string    `json:"sessionId"`
	SessionTitle string    `json:"sessionTitle"`
	ClassName    string    `json:"className"`
	CourseTitle  string    `json:"courseTitle"`
	TeacherName  string    `json:"teacherName"`
	StartsAt     time.Time `json:"startsAt"`
	EndsAt       time.Time `json:"endsAt"`
	Status       string    `json:"status"`
	Note         string    `json:"note"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type TrainingAttendanceHistory struct {
	Summary    AttendanceSummary  `json:"summary"`
	Items      []AttendanceRecord `json:"items"`
	NextCursor string             `json:"nextCursor"`
}

type TrainingEnrollmentItem struct {
	AccountID           string     `json:"accountId"`
	FullName            string     `json:"fullName"`
	BitrixContactID     *int64     `json:"bitrixContactId"`
	Status              string     `json:"status"`
	ExamResult          *string    `json:"examResult"`
	LastCompletedStepID *string    `json:"lastCompletedStepId"`
	PaidAt              *time.Time `json:"paidAt"`
	ContractSignedAt    *time.Time `json:"contractSignedAt"`
	ContractStatus      string     `json:"contractStatus"`
	PaymentReportedAt   *time.Time `json:"paymentReportedAt"` // the student says they transferred the fee
	AttendanceRate      *float64   `json:"attendanceRate"`
	EnrolledAt          time.Time  `json:"enrolledAt"`
}

type AttendanceDayItem struct {
	AccountID string   `json:"accountId"`
	FullName  string   `json:"fullName"`
	Mark      *string  `json:"mark"`
	Reason    *string  `json:"reason"`
	Rate      *float64 `json:"rate"`
}

/* ───────────── Student / App Handlers ───────────── */

func (m *Module) listScheduleTypes(w http.ResponseWriter, r *http.Request) error {
	items, err := m.queryScheduleTypes(r.Context(), true)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items})
}

func (m *Module) listCourses(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var studentID string
	if p.Kind == auth.KindStudent {
		studentID = p.AccountID
	}
	items, err := m.queryCourses(r.Context(), true, studentID)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items})
}

func (m *Module) getCourse(w http.ResponseWriter, r *http.Request) error {
	courseID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	p := auth.MustFrom(r.Context())
	var studentID string
	if p.Kind == auth.KindStudent {
		studentID = p.AccountID
	}
	detail, err := m.queryCourseDetail(r.Context(), courseID, studentID, true)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, detail)
}

func (m *Module) getMe(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	me, err := m.queryStudentMe(r.Context(), p.AccountID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, me)
}

func (m *Module) getMyAttendance(w http.ResponseWriter, r *http.Request) error {
	return m.serveStudentAttendance(w, r, auth.MustFrom(r.Context()).AccountID)
}

func (m *Module) serveStudentAttendance(w http.ResponseWriter, r *http.Request, studentID string) error {
	return m.serveStudentAttendanceFiltered(w, r, studentID, "")
}

func (m *Module) serveStudentAttendanceFiltered(w http.ResponseWriter, r *http.Request, studentID, classID string) error {
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	if statusFilter != "" && !validAttendanceStatus(statusFilter) {
		return httpx.BadRequest("status must be present, absent, late, or excused")
	}
	page := httpx.PageFrom(r)
	var cur *attendanceCursor
	if page.Cursor != "" {
		c, err := decodeAttendanceCursor(page.Cursor)
		if err != nil {
			return httpx.BadRequest("invalid cursor")
		}
		cur = &c
	}
	res, err := m.queryStudentAttendance(r.Context(), studentID, classID, statusFilter, page.Limit, cur)
	if err != nil {
		return err
	}
	return httpx.OK(w, res)
}

func (m *Module) authorizeGuardianChild(r *http.Request) (string, error) {
	if m.guard == nil {
		return "", httpx.ErrNotFound
	}
	studentID := strings.TrimSpace(chi.URLParam(r, "studentID"))
	if _, err := uuid.Parse(studentID); err != nil {
		return "", httpx.ErrNotFound
	}
	ok, err := m.guard.CanRead(r.Context(), auth.MustFrom(r.Context()).AccountID, studentID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", httpx.ErrNotFound
	}
	return studentID, nil
}

func (m *Module) guardianChildTraining(w http.ResponseWriter, r *http.Request) error {
	studentID, err := m.authorizeGuardianChild(r)
	if err != nil {
		return err
	}
	me, err := m.queryStudentMe(r.Context(), studentID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, me)
}

func (m *Module) guardianChildAttendance(w http.ResponseWriter, r *http.Request) error {
	studentID, err := m.authorizeGuardianChild(r)
	if err != nil {
		return err
	}
	var alive bool
	if err := m.d.DB.QueryRow(r.Context(), `
		select exists (
			select 1 from app.students s
			join app.accounts a on a.id = s.account_id
			where s.account_id = $1 and s.deleted_at is null and a.deleted_at is null
		)`, studentID).Scan(&alive); err != nil {
		return err
	}
	if !alive {
		return httpx.ErrNotFound
	}
	return m.serveStudentAttendance(w, r, studentID)
}

func (m *Module) requestAssessment(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var in struct {
		Format string `json:"format"`
		Note   string `json:"note"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Format = strings.TrimSpace(in.Format)
	if in.Format != "in_person" && in.Format != "online" {
		return httpx.BadRequest("format must be in_person or online")
	}
	in.Note = clipText(in.Note, 500)
	res, err := m.createPlacementAssessment(r.Context(), p.AccountID, in.Format, in.Note)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, res)
}

func (m *Module) cancelAssessment(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	assessmentID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	if err := m.cancelStudentAssessment(r.Context(), p.AccountID, assessmentID); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusNoContent, nil)
}

func (m *Module) enrollClass(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Note string `json:"note"`
	}
	if err := httpx.DecodeOptional(r, &in); err != nil {
		return err
	}
	in.Note = clipText(in.Note, 500)

	enrolled, err := m.createPendingEnrollment(r.Context(), p.AccountID, classID, in.Note)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, enrolled)
}

func (m *Module) cancelEnrollment(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	if err := m.cancelPendingEnrollment(r.Context(), p.AccountID, classID); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusNoContent, nil)
}

/* ───────────── Pure boundary helpers ───────────── */

func parseOptionalUUID(ptr *string, field string) (*string, error) {
	if ptr == nil {
		return nil, nil
	}
	t := strings.TrimSpace(*ptr)
	if t == "" {
		return nil, nil
	}
	id, err := uuid.Parse(t)
	if err != nil {
		return nil, httpx.BadRequest("invalid " + field)
	}
	s := id.String()
	return &s, nil
}

func parseOptionalDate(ptr *string, field string) (*string, error) {
	if ptr == nil {
		return nil, nil
	}
	t := strings.TrimSpace(*ptr)
	if t == "" {
		return nil, nil
	}
	if _, err := time.Parse("2006-01-02", t); err != nil {
		return nil, httpx.BadRequest(field + " must be YYYY-MM-DD")
	}
	return &t, nil
}

func validHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") && u.Host != "" && !strings.ContainsAny(raw, " \t\r\n")
}

func parseUUIDParam(r *http.Request, name string) (string, error) {
	raw := chi.URLParam(r, name)
	id, err := uuid.Parse(raw)
	if err != nil {
		return "", httpx.BadRequest("invalid " + name)
	}
	return id.String(), nil
}

func validAttendanceStatus(s string) bool {
	switch s {
	case "present", "absent", "late", "excused":
		return true
	default:
		return false
	}
}

func validClassStatus(s string) bool {
	switch s {
	case "open", "full", "in_progress", "completed", "cancelled":
		return true
	default:
		return false
	}
}

func validCourseMode(s string) bool {
	switch s {
	case "offline", "online", "hybrid":
		return true
	default:
		return false
	}
}

func clipText(s string, max int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > max {
		return string(r[:max])
	}
	return s
}

func isPGCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}

func buildScheduleTypeRef(id, code, label *string, comingSoon *bool) *ScheduleTypeRef {
	if id == nil || code == nil || label == nil {
		return nil
	}
	cs := false
	if comingSoon != nil {
		cs = *comingSoon
	}
	return &ScheduleTypeRef{ID: *id, Code: *code, Label: *label, ComingSoon: cs}
}

type attendanceCursor struct {
	StartsAt time.Time
	ID       string
}

func encodeAttendanceCursor(startsAt time.Time, id string) string {
	raw := strconv.FormatInt(startsAt.UTC().UnixNano(), 10) + "|" + id
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeAttendanceCursor(token string) (attendanceCursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return attendanceCursor{}, err
	}
	parts := strings.SplitN(string(b), "|", 2)
	if len(parts) != 2 {
		return attendanceCursor{}, errors.New("malformed cursor")
	}
	ns, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return attendanceCursor{}, err
	}
	uid, err := uuid.Parse(parts[1])
	if err != nil {
		return attendanceCursor{}, err
	}
	return attendanceCursor{StartsAt: time.Unix(0, ns).UTC(), ID: uid.String()}, nil
}
