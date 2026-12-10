// Package training — Module 9: Сургалтын төв (training centre: courses, classes, sessions, attendance, progress).
// Owner: Tushig. Bitrix: pipeline C3, SPA 1038 (students per level), SPA 1062 (classes and seats).
package training

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type Module struct{ d *deps.Deps }

func New(d *deps.Deps) *Module { return &Module{d: d} }

func (m *Module) Routes(r chi.Router) {
	r.Get("/training/courses", httpx.H(m.listCourses))
	r.Get("/training/courses/{id}", httpx.H(m.getCourse))

	r.Group(func(r chi.Router) {
		r.Use(auth.RequireKind(auth.KindStudent))
		r.Get("/training/me", httpx.H(m.getMe))
		r.Get("/training/me/attendance", httpx.H(m.getMyAttendance))
		r.Post("/training/classes/{id}/enroll", httpx.H(m.enrollClass))
		r.Delete("/training/classes/{id}/enroll", httpx.H(m.cancelEnrollment))
	})
}

func (m *Module) AdminRoutes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireStaff(auth.RoleEditor, auth.RoleConsultant))
		r.Get("/training/courses", httpx.NotImplemented("Tushig"))
		r.Post("/training/courses", httpx.NotImplemented("Tushig"))
		r.Patch("/training/courses/{id}", httpx.NotImplemented("Tushig"))
		r.Post("/training/courses/{id}/classes", httpx.NotImplemented("Tushig"))
		r.Get("/training/classes/{id}/enrollments", httpx.NotImplemented("Tushig"))
		// The dashboard's class sheet (apps/admin/docs/app-backend-api.md): attendance by day and monthly fees.
		r.Get("/training/classes/{id}/attendance", httpx.NotImplemented("Tushig"))
		r.Put("/training/classes/{id}/attendance", httpx.NotImplemented("Tushig"))
		r.Get("/training/classes/{id}/fees", httpx.NotImplemented("Tushig"))
	})
}

/* ───────────── DTOs ───────────── */

type TrainingCourse struct {
	ID             string  `json:"id"`
	LevelCode      *string `json:"levelCode"`
	Title          string  `json:"title"`
	Level          *int    `json:"level"`
	Description    string  `json:"description"`
	Mode           *string `json:"mode"`
	StepCount      int     `json:"stepCount"`
	OpenClassCount int     `json:"openClassCount"`
}

type CurriculumStep struct {
	ID          string `json:"id"`
	StepOrder   int    `json:"stepOrder"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Completed   bool   `json:"completed"`
}

type TrainingClass struct {
	ID               string         `json:"id"`
	CourseID         string         `json:"courseId"`
	Name             string         `json:"name"`
	StartsOn         *string        `json:"startsOn"`
	Schedule         map[string]any `json:"schedule"`
	Seats            *int           `json:"seats"`
	SeatsTaken       int            `json:"seatsTaken"`
	Status           string         `json:"status"`
	TeacherName      *string        `json:"teacherName"`
	EnrollmentStatus *string        `json:"enrollmentStatus"`
}

type TrainingCourseDetail struct {
	ID          string           `json:"id"`
	LevelCode   *string          `json:"levelCode"`
	Title       string           `json:"title"`
	Level       *int             `json:"level"`
	Description string           `json:"description"`
	Mode        *string          `json:"mode"`
	Steps       []CurriculumStep `json:"steps"`
	Classes     []TrainingClass  `json:"classes"`
}

type TrainingProfile struct {
	AccountID      string `json:"accountId"`
	FullName       string `json:"fullName"`
	TrainingStatus string `json:"trainingStatus"`
}

type EnrolledClass struct {
	ClassID          string         `json:"classId"`
	ClassName        string         `json:"className"`
	CourseID         string         `json:"courseId"`
	CourseTitle      string         `json:"courseTitle"`
	LevelCode        *string        `json:"levelCode"`
	TeacherName      *string        `json:"teacherName"`
	Schedule         map[string]any `json:"schedule"`
	EnrollmentStatus string         `json:"enrollmentStatus"`
	Note             string         `json:"note"`
	EnrolledAt       time.Time      `json:"enrolledAt"`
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
	Profile           TrainingProfile   `json:"profile"`
	Enrollments       []EnrolledClass   `json:"enrollments"`
	UpcomingSessions  []UpcomingSession `json:"upcomingSessions"`
	Progress          []CourseProgress  `json:"progress"`
	AttendanceSummary AttendanceSummary `json:"attendanceSummary"`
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

/* ───────────── Handlers ───────────── */

func (m *Module) listCourses(w http.ResponseWriter, r *http.Request) error {
	items, err := m.queryCourses(r.Context())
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
	detail, err := m.queryCourseDetail(r.Context(), courseID, studentID)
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
	p := auth.MustFrom(r.Context())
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
	res, err := m.queryStudentAttendance(r.Context(), p.AccountID, statusFilter, page.Limit, cur)
	if err != nil {
		return err
	}
	return httpx.OK(w, res)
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
	if r.Body != nil {
		raw, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 1<<20))
		if err != nil {
			return httpx.BadRequest("invalid JSON body: " + err.Error())
		}
		if len(bytes.TrimSpace(raw)) > 0 {
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&in); err != nil {
				return httpx.BadRequest("invalid JSON body: " + err.Error())
			}
		}
	}
	in.Note = clipText(in.Note, 500)

	// shortcut: enrollment stays pending without parent/staff approval or payment gate;
	// wire the approval workflow in Milestone 2/3 once the team confirms who approves.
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

func clipText(s string, max int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > max {
		return string(r[:max])
	}
	return s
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
