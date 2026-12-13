package training

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

func validSessionStatus(s string) bool {
	switch s {
	case "scheduled", "in_progress", "completed", "cancelled":
		return true
	default:
		return false
	}
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func parseClockHM(raw, field string) (int, int, error) {
	t, err := time.Parse("15:04", strings.TrimSpace(raw))
	if err != nil {
		return 0, 0, httpx.BadRequest(field + " must be HH:MM (24h)")
	}
	return t.Hour(), t.Minute(), nil
}

func decodeStepIDBody(r *http.Request) (*string, error) {
	var raw map[string]json.RawMessage
	if err := httpx.Decode(r, &raw); err != nil {
		return nil, err
	}
	stepRaw, hasKey := raw["lastCompletedStepId"]
	if !hasKey || len(raw) != 1 {
		return nil, httpx.BadRequest("lastCompletedStepId is required (uuid or null)")
	}
	if strings.TrimSpace(string(stepRaw)) == "null" {
		return nil, nil
	}
	var s string
	if err := json.Unmarshal(stepRaw, &s); err != nil {
		return nil, httpx.BadRequest("lastCompletedStepId must be a uuid or null")
	}
	s = strings.TrimSpace(s)
	if _, err := uuid.Parse(s); err != nil {
		return nil, httpx.BadRequest("lastCompletedStepId must be a valid uuid or null")
	}
	return &s, nil
}

func queryEnrollmentItem(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, classID, studentID string) (TrainingEnrollmentItem, error) {
	var out TrainingEnrollmentItem
	err := q.QueryRow(ctx, `
		select s.account_id, trim(s.first_name || ' ' || s.last_name), s.bitrix_contact_id,
		       e.status, e.exam_result, e.last_completed_step_id, e.paid_at, e.contract_signed_at, e.created_at
		from app.enrollments e
		join app.students s on s.account_id = e.student_id
		where e.class_id = $1 and e.student_id = $2`, classID, studentID).
		Scan(&out.AccountID, &out.FullName, &out.BitrixContactID, &out.Status,
			&out.ExamResult, &out.LastCompletedStepID, &out.PaidAt, &out.ContractSignedAt, &out.EnrolledAt)
	return out, err
}

func (m *Module) resolveExplicitOrClassTeacher(ctx context.Context, tx pgx.Tx, explicitTeacherID, classTeacherID *string, staffAccountID string) (string, error) {
	if explicitTeacherID != nil {
		if err := m.verifyExplicitTeacher(ctx, tx, *explicitTeacherID); err != nil {
			return "", err
		}
		return *explicitTeacherID, nil
	}
	return m.resolveTeacherForSession(ctx, tx, classTeacherID, staffAccountID)
}

/* ───────────── Admin: Versioned Course Template Curriculum ───────────── */

func (m *Module) adminPutCourseSteps(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	courseID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Steps *[]struct {
			Title       string `json:"title"`
			Description string `json:"description"`
		} `json:"steps"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Steps == nil {
		return httpx.BadRequest("steps array is required")
	}
	if len(*in.Steps) > 50 {
		return httpx.BadRequest("at most 50 curriculum steps are allowed")
	}
	type stepInput struct {
		title, desc string
	}
	cleaned := make([]stepInput, 0, len(*in.Steps))
	for _, st := range *in.Steps {
		title := clipText(st.Title, 200)
		if title == "" {
			return httpx.BadRequest("step title is required")
		}
		cleaned = append(cleaned, stepInput{
			title: title,
			desc:  clipText(st.Description, 1000),
		})
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var curVersion int
	err = tx.QueryRow(r.Context(), `
		select curriculum_version from app.courses where id = $1 and deleted_at is null for update`, courseID).
		Scan(&curVersion)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}

	// Load current version's steps so an identical save is a clean no-op without bumping curriculum_version.
	existing, err := queryStepsForVersion(r.Context(), tx, courseID, curVersion)
	if err != nil {
		return err
	}
	unchanged := len(existing) == len(cleaned)
	if unchanged {
		for i := range cleaned {
			if existing[i].Title != cleaned[i].title || existing[i].Description != cleaned[i].desc {
				unchanged = false
				break
			}
		}
	}
	if unchanged {
		if err := tx.Commit(r.Context()); err != nil {
			return err
		}
		return httpx.OK(w, CourseStepsResult{
			CourseID:          courseID,
			CurriculumVersion: curVersion,
			Steps:             existing,
		})
	}

	nextVersion := curVersion + 1
	if _, err := tx.Exec(r.Context(), `
		update app.courses set curriculum_version = $2 where id = $1`, courseID, nextVersion); err != nil {
		return err
	}

	outSteps := make([]CurriculumStep, 0, len(cleaned))
	for i, st := range cleaned {
		var s CurriculumStep
		if err := tx.QueryRow(r.Context(), `
			insert into app.curriculum_steps (course_id, curriculum_version, step_order, title, description)
			values ($1, $2, $3, $4, $5)
			returning id, step_order, title, description`,
			courseID, nextVersion, i+1, st.title, st.desc).Scan(&s.ID, &s.StepOrder, &s.Title, &s.Description); err != nil {
			return err
		}
		outSteps = append(outSteps, s)
	}

	if err := audit.Log(r.Context(), tx, p.AccountID, "training.course.steps.update", "training:course:"+courseID, map[string]any{
		"beforeVersion": curVersion,
		"afterVersion":  nextVersion,
		"beforeCount":   len(existing),
		"afterCount":    len(outSteps),
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.OK(w, CourseStepsResult{
		CourseID:          courseID,
		CurriculumVersion: nextVersion,
		Steps:             outSteps,
	})
}

func queryStepsForVersion(ctx context.Context, q interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, courseID string, version int) ([]CurriculumStep, error) {
	rows, err := q.Query(ctx, `
		select id, step_order, title, description
		from app.curriculum_steps
		where course_id = $1 and curriculum_version = $2
		order by step_order asc`, courseID, version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CurriculumStep{}
	for rows.Next() {
		var s CurriculumStep
		if err := rows.Scan(&s.ID, &s.StepOrder, &s.Title, &s.Description); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

/* ───────────── Admin: Flat Class Instances & Pinned Class Detail ───────────── */

const adminClassSelect = `
	select cc.id, cc.course_id, cc.name, to_char(cc.starts_on, 'YYYY-MM-DD'),
	       cc.schedule, st.id, st.code, st.label, st.coming_soon, cc.seats,
	       (select count(*) from app.enrollments e
	        where e.class_id = cc.id and e.status in ('pending', 'active')) as seats_taken,
	       cc.status, cc.curriculum_version, cc.teacher_id, t.full_name,
	       c.title, c.level_code,
	       (select count(*) from app.class_sessions cs
	        where cs.class_id = cc.id and cs.status <> 'cancelled') as session_count,
	       (select count(*) from app.class_sessions cs
	        where cs.class_id = cc.id and cs.status in ('scheduled', 'in_progress') and cs.ends_at >= now()) as upcoming_session_count
	from app.course_classes cc
	join app.courses c on c.id = cc.course_id and c.deleted_at is null
	left join app.training_schedule_types st on st.id = cc.schedule_type_id and st.deleted_at is null
	left join app.teachers t on t.id = cc.teacher_id and t.deleted_at is null`

func scanAdminClassRow(r rowScanner) (AdminTrainingClass, error) {
	var cl AdminTrainingClass
	var stID, stCode, stLabel *string
	var stSoon *bool
	err := r.Scan(
		&cl.ID, &cl.CourseID, &cl.Name, &cl.StartsOn, &cl.Schedule,
		&stID, &stCode, &stLabel, &stSoon, &cl.Seats, &cl.SeatsTaken,
		&cl.Status, &cl.CurriculumVersion, &cl.TeacherID, &cl.TeacherName,
		&cl.CourseTitle, &cl.LevelCode, &cl.SessionCount, &cl.UpcomingSessionCount,
	)
	if cl.Schedule == nil {
		cl.Schedule = map[string]any{}
	}
	cl.ScheduleType = buildScheduleTypeRef(stID, stCode, stLabel, stSoon)
	return cl, err
}

func (m *Module) adminListClasses(w http.ResponseWriter, r *http.Request) error {
	courseID := strings.TrimSpace(r.URL.Query().Get("courseId"))
	if courseID != "" {
		if _, err := uuid.Parse(courseID); err != nil {
			return httpx.BadRequest("invalid courseId")
		}
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" && !validClassStatus(status) {
		return httpx.BadRequest("invalid class status")
	}
	teacherID := strings.TrimSpace(r.URL.Query().Get("teacherId"))
	if teacherID != "" {
		if _, err := uuid.Parse(teacherID); err != nil {
			return httpx.BadRequest("invalid teacherId")
		}
	}

	rows, err := m.d.DB.Query(r.Context(), adminClassSelect+`
		where cc.deleted_at is null
		  and ($1 = '' or cc.course_id = nullif($1, '')::uuid)
		  and ($2 = '' or cc.status = $2)
		  and ($3 = '' or cc.teacher_id = nullif($3, '')::uuid)
		order by case cc.status
		           when 'in_progress' then 0
		           when 'open' then 1
		           when 'full' then 2
		           when 'completed' then 3
		           else 4
		         end, c.sort_order asc, cc.starts_on nulls last, cc.name asc`,
		courseID, status, teacherID)
	if err != nil {
		return err
	}
	defer rows.Close()

	items := []AdminTrainingClass{}
	for rows.Next() {
		cl, err := scanAdminClassRow(rows)
		if err != nil {
			return err
		}
		items = append(items, cl)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items})
}

func (m *Module) adminGetClass(w http.ResponseWriter, r *http.Request) error {
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	cl, err := scanAdminClassRow(m.d.DB.QueryRow(r.Context(), adminClassSelect+`
		where cc.id = $1 and cc.deleted_at is null`, classID))
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	steps, err := queryStepsForVersion(r.Context(), m.d.DB, cl.CourseID, cl.CurriculumVersion)
	if err != nil {
		return err
	}
	return httpx.OK(w, AdminTrainingClassDetail{
		AdminTrainingClass: cl,
		Steps:              steps,
	})
}

/* ───────────── Admin: Class Sessions CRUD & Recurring Generator ───────────── */

func (m *Module) adminListClassSessions(w http.ResponseWriter, r *http.Request) error {
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var exists bool
	if err := m.d.DB.QueryRow(r.Context(), `
		select exists (
			select 1 from app.course_classes cc
			join app.courses c on c.id = cc.course_id and c.deleted_at is null
			where cc.id = $1 and cc.deleted_at is null
		)`, classID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return httpx.ErrNotFound
	}

	rows, err := m.d.DB.Query(r.Context(), `
		select cs.id, cs.class_id, cs.teacher_id, t.full_name, cs.title,
		       cs.starts_at, cs.ends_at, cs.location_or_link, cs.status,
		       (select count(*) from app.attendance_records ar where ar.session_id = cs.id) as att_count
		from app.class_sessions cs
		join app.teachers t on t.id = cs.teacher_id
		where cs.class_id = $1
		order by cs.starts_at asc, cs.id asc`, classID)
	if err != nil {
		return err
	}
	defer rows.Close()

	items := []ClassSessionItem{}
	for rows.Next() {
		var s ClassSessionItem
		if err := rows.Scan(&s.ID, &s.ClassID, &s.TeacherID, &s.TeacherName, &s.Title,
			&s.StartsAt, &s.EndsAt, &s.LocationOrLink, &s.Status, &s.AttendanceCount); err != nil {
			return err
		}
		items = append(items, s)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items})
}

func (m *Module) verifyExplicitTeacher(ctx context.Context, tx pgx.Tx, teacherID string) error {
	var ok bool
	if err := tx.QueryRow(ctx, `
		select exists (select 1 from app.teachers where id = $1 and deleted_at is null)`, teacherID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return httpx.BadRequest("teacherId does not exist")
	}
	return nil
}

func (m *Module) querySessionByID(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, sessionID string) (ClassSessionItem, error) {
	var s ClassSessionItem
	err := q.QueryRow(ctx, `
		select cs.id, cs.class_id, cs.teacher_id, t.full_name, cs.title,
		       cs.starts_at, cs.ends_at, cs.location_or_link, cs.status,
		       (select count(*) from app.attendance_records ar where ar.session_id = cs.id) as att_count
		from app.class_sessions cs
		join app.teachers t on t.id = cs.teacher_id
		where cs.id = $1`, sessionID).
		Scan(&s.ID, &s.ClassID, &s.TeacherID, &s.TeacherName, &s.Title,
			&s.StartsAt, &s.EndsAt, &s.LocationOrLink, &s.Status, &s.AttendanceCount)
	return s, err
}

func (m *Module) adminCreateClassSession(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Title          string    `json:"title"`
		StartsAt       time.Time `json:"startsAt"`
		EndsAt         time.Time `json:"endsAt"`
		LocationOrLink string    `json:"locationOrLink"`
		TeacherID      *string   `json:"teacherId"`
		Status         string    `json:"status"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.StartsAt.IsZero() || in.EndsAt.IsZero() {
		return httpx.BadRequest("startsAt and endsAt are required")
	}
	if !in.EndsAt.After(in.StartsAt) {
		return httpx.BadRequest("endsAt must be after startsAt")
	}
	if in.Status == "" {
		in.Status = "scheduled"
	}
	if !validSessionStatus(in.Status) {
		return httpx.BadRequest("invalid session status")
	}
	explicitTeacherID, err := parseOptionalUUID(in.TeacherID, "teacherId")
	if err != nil {
		return err
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var (
		className      string
		classTeacherID *string
	)
	err = tx.QueryRow(r.Context(), `
		select cc.name, cc.teacher_id
		from app.course_classes cc
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cc.id = $1 and cc.deleted_at is null
		for update of cc`, classID).Scan(&className, &classTeacherID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}

	resolvedTeacherID, err := m.resolveExplicitOrClassTeacher(r.Context(), tx, explicitTeacherID, classTeacherID, p.AccountID)
	if err != nil {
		return err
	}

	title := clipText(in.Title, 200)
	if title == "" {
		title = className
	}
	loc := clipText(in.LocationOrLink, 500)

	var sessionID string
	if err := tx.QueryRow(r.Context(), `
		insert into app.class_sessions (class_id, teacher_id, title, starts_at, ends_at, location_or_link, status)
		values ($1, $2, $3, $4, $5, $6, $7)
		returning id`,
		classID, resolvedTeacherID, title, in.StartsAt.UTC(), in.EndsAt.UTC(), loc, in.Status).Scan(&sessionID); err != nil {
		return err
	}
	out, err := m.querySessionByID(r.Context(), tx, sessionID)
	if err != nil {
		return err
	}
	if err := audit.Log(r.Context(), tx, p.AccountID, "training.session.create", "training:session:"+sessionID, map[string]any{
		"classId":  classID,
		"title":    title,
		"startsAt": out.StartsAt,
		"endsAt":   out.EndsAt,
		"status":   out.Status,
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, out)
}

func (m *Module) adminGenerateClassSessions(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		StartDate      string  `json:"startDate"`
		Weekdays       []int   `json:"weekdays"` // ISO 1=Mon .. 7=Sun
		StartTime      string  `json:"startTime"`
		EndTime        string  `json:"endTime"`
		Count          int     `json:"count"`
		LocationOrLink string  `json:"locationOrLink"`
		TitlePrefix    string  `json:"titlePrefix"`
		TeacherID      *string `json:"teacherId"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	startDay, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(in.StartDate), ulatZone)
	if err != nil {
		return httpx.BadRequest("startDate must be YYYY-MM-DD")
	}
	if len(in.Weekdays) == 0 {
		return httpx.BadRequest("weekdays must contain at least one day (1=Mon..7=Sun)")
	}
	daySet := make(map[time.Weekday]bool, 7)
	for _, wd := range in.Weekdays {
		if wd < 1 || wd > 7 {
			return httpx.BadRequest("weekdays values must be 1 (Mon) through 7 (Sun)")
		}
		// Map ISO 7 -> time.Sunday (0); 1..6 match time.Monday..time.Saturday.
		daySet[time.Weekday(wd%7)] = true
	}
	sh, sm, err := parseClockHM(in.StartTime, "startTime")
	if err != nil {
		return err
	}
	eh, em, err := parseClockHM(in.EndTime, "endTime")
	if err != nil {
		return err
	}
	if eh*60+em <= sh*60+sm {
		return httpx.BadRequest("endTime must be after startTime")
	}
	if in.Count < 1 || in.Count > 60 {
		return httpx.BadRequest("count must be between 1 and 60")
	}
	explicitTeacherID, err := parseOptionalUUID(in.TeacherID, "teacherId")
	if err != nil {
		return err
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var (
		className      string
		classTeacherID *string
		classSchedule  map[string]any
	)
	err = tx.QueryRow(r.Context(), `
		select cc.name, cc.teacher_id, cc.schedule
		from app.course_classes cc
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cc.id = $1 and cc.deleted_at is null
		for update of cc`, classID).Scan(&className, &classTeacherID, &classSchedule)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}

	resolvedTeacherID, err := m.resolveExplicitOrClassTeacher(r.Context(), tx, explicitTeacherID, classTeacherID, p.AccountID)
	if err != nil {
		return err
	}
	var resolvedTeacherName string
	if err := tx.QueryRow(r.Context(), `select full_name from app.teachers where id = $1`, resolvedTeacherID).Scan(&resolvedTeacherName); err != nil {
		return err
	}

	loc := clipText(in.LocationOrLink, 500)
	if loc == "" && classSchedule != nil {
		if v, ok := classSchedule["location"].(string); ok {
			loc = clipText(v, 500)
		}
	}
	prefix := clipText(in.TitlePrefix, 150)

	// Collect existing non-cancelled starts_at to keep re-runs idempotent.
	existingRows, err := tx.Query(r.Context(), `
		select starts_at from app.class_sessions
		where class_id = $1 and status <> 'cancelled'`, classID)
	if err != nil {
		return err
	}
	existingStarts := make(map[int64]bool)
	for existingRows.Next() {
		var t time.Time
		if err := existingRows.Scan(&t); err != nil {
			existingRows.Close()
			return err
		}
		existingStarts[t.UTC().Truncate(time.Minute).Unix()] = true
	}
	existingRows.Close()
	if err := existingRows.Err(); err != nil {
		return err
	}

	created := []ClassSessionItem{}
	skipped := 0
	seen := 0
	// Scan up to in.Count*7 calendar days so even a 1-day/week schedule with count=60 finds every occurrence.
	for dayOffset := 0; seen < in.Count && dayOffset < in.Count*7; dayOffset++ {
		d := startDay.AddDate(0, 0, dayOffset)
		if !daySet[d.Weekday()] {
			continue
		}
		seen++
		startsAt := time.Date(d.Year(), d.Month(), d.Day(), sh, sm, 0, 0, ulatZone).UTC()
		endsAt := time.Date(d.Year(), d.Month(), d.Day(), eh, em, 0, 0, ulatZone).UTC()
		key := startsAt.Truncate(time.Minute).Unix()
		if existingStarts[key] {
			skipped++
			continue
		}
		title := fmt.Sprintf("%d-р хичээл", seen)
		if prefix != "" {
			title = fmt.Sprintf("%s · %d", prefix, seen)
		}
		var sid string
		if err := tx.QueryRow(r.Context(), `
			insert into app.class_sessions (class_id, teacher_id, title, starts_at, ends_at, location_or_link, status)
			values ($1, $2, $3, $4, $5, $6, 'scheduled')
			returning id`,
			classID, resolvedTeacherID, title, startsAt, endsAt, loc).Scan(&sid); err != nil {
			return err
		}
		existingStarts[key] = true
		created = append(created, ClassSessionItem{
			ID:              sid,
			ClassID:         classID,
			TeacherID:       resolvedTeacherID,
			TeacherName:     resolvedTeacherName,
			Title:           title,
			StartsAt:        startsAt,
			EndsAt:          endsAt,
			LocationOrLink:  loc,
			Status:          "scheduled",
			AttendanceCount: 0,
		})
	}

	if err := audit.Log(r.Context(), tx, p.AccountID, "training.session.generate", "training:class:"+classID, map[string]any{
		"startDate": in.StartDate,
		"weekdays":  in.Weekdays,
		"startTime": in.StartTime,
		"endTime":   in.EndTime,
		"requested": in.Count,
		"created":   len(created),
		"skipped":   skipped,
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, map[string]any{
		"items":   created,
		"created": len(created),
		"skipped": skipped,
	})
}

func (m *Module) adminPatchSession(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	sessionID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Title          *string    `json:"title"`
		StartsAt       *time.Time `json:"startsAt"`
		EndsAt         *time.Time `json:"endsAt"`
		LocationOrLink *string    `json:"locationOrLink"`
		TeacherID      *string    `json:"teacherId"`
		Status         *string    `json:"status"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Status != nil && !validSessionStatus(*in.Status) {
		return httpx.BadRequest("invalid session status")
	}
	explicitTeacherID, err := parseOptionalUUID(in.TeacherID, "teacherId")
	if err != nil {
		return err
	}
	if in.TeacherID != nil && explicitTeacherID == nil {
		return httpx.BadRequest("teacherId cannot be empty")
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var (
		classID   string
		className string
		teacherID string
		title     string
		startsAt  time.Time
		endsAt    time.Time
		loc       string
		status    string
	)
	err = tx.QueryRow(r.Context(), `
		select cs.class_id, cc.name, cs.teacher_id, cs.title, cs.starts_at, cs.ends_at, cs.location_or_link, cs.status
		from app.class_sessions cs
		join app.course_classes cc on cc.id = cs.class_id and cc.deleted_at is null
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cs.id = $1
		for update of cs`, sessionID).
		Scan(&classID, &className, &teacherID, &title, &startsAt, &endsAt, &loc, &status)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	beforeStatus := status

	if in.Title != nil {
		t := clipText(*in.Title, 200)
		if t == "" {
			t = className
		}
		title = t
	}
	if in.StartsAt != nil {
		startsAt = in.StartsAt.UTC()
	}
	if in.EndsAt != nil {
		endsAt = in.EndsAt.UTC()
	}
	if !endsAt.After(startsAt) {
		return httpx.BadRequest("endsAt must be after startsAt")
	}
	if in.LocationOrLink != nil {
		loc = clipText(*in.LocationOrLink, 500)
	}
	if explicitTeacherID != nil {
		if err := m.verifyExplicitTeacher(r.Context(), tx, *explicitTeacherID); err != nil {
			return err
		}
		teacherID = *explicitTeacherID
	}
	if in.Status != nil {
		status = *in.Status
	}

	if _, err := tx.Exec(r.Context(), `
		update app.class_sessions
		set teacher_id = $2, title = $3, starts_at = $4, ends_at = $5, location_or_link = $6, status = $7
		where id = $1`, sessionID, teacherID, title, startsAt, endsAt, loc, status); err != nil {
		return err
	}
	out, err := m.querySessionByID(r.Context(), tx, sessionID)
	if err != nil {
		return err
	}
	if err := audit.Log(r.Context(), tx, p.AccountID, "training.session.update", "training:session:"+sessionID, map[string]any{
		"classId":      classID,
		"beforeStatus": beforeStatus,
		"status":       out.Status,
		"startsAt":     out.StartsAt,
		"endsAt":       out.EndsAt,
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.OK(w, out)
}

func (m *Module) adminDeleteSession(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	sessionID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var (
		classID  string
		title    string
		startsAt time.Time
	)
	err = tx.QueryRow(r.Context(), `
		select cs.class_id, cs.title, cs.starts_at
		from app.class_sessions cs
		join app.course_classes cc on cc.id = cs.class_id and cc.deleted_at is null
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cs.id = $1
		for update of cs`, sessionID).Scan(&classID, &title, &startsAt)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}

	var attCount int
	if err := tx.QueryRow(r.Context(), `
		select count(*) from app.attendance_records where session_id = $1`, sessionID).Scan(&attCount); err != nil {
		return err
	}
	if attCount > 0 {
		return httpx.NewError(http.StatusConflict, "session_has_attendance", "sessions with attendance records cannot be deleted; mark as cancelled instead")
	}

	if _, err := tx.Exec(r.Context(), `delete from app.class_sessions where id = $1`, sessionID); err != nil {
		if isPGCode(err, "23503") {
			return httpx.NewError(http.StatusConflict, "session_has_attendance", "sessions with attendance records cannot be deleted; mark as cancelled instead")
		}
		return err
	}
	if err := audit.Log(r.Context(), tx, p.AccountID, "training.session.delete", "training:session:"+sessionID, map[string]any{
		"classId":  classID,
		"title":    title,
		"startsAt": startsAt,
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusNoContent, nil)
}

func (m *Module) querySessionAttendance(ctx context.Context, sessionID string) (SessionAttendance, error) {
	var (
		classID  string
		startsAt time.Time
	)
	err := m.d.DB.QueryRow(ctx, `
		select cs.class_id, cs.starts_at
		from app.class_sessions cs
		join app.course_classes cc on cc.id = cs.class_id and cc.deleted_at is null
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cs.id = $1`, sessionID).Scan(&classID, &startsAt)
	if err != nil {
		return SessionAttendance{}, err
	}

	rows, err := m.d.DB.Query(ctx, `
		with rates as (
			select ar.student_id,
			       count(*) filter (where ar.status in ('present', 'late'))::double precision / nullif(count(*), 0) as rate
			from app.attendance_records ar
			join app.class_sessions cs on cs.id = ar.session_id
			where cs.class_id = $1
			group by ar.student_id
		)
		select s.account_id,
		       trim(s.first_name || ' ' || s.last_name) as full_name,
		       ar.status,
		       nullif(ar.note, ''),
		       r.rate
		from app.enrollments e
		join app.students s on s.account_id = e.student_id
		left join app.attendance_records ar on ar.session_id = $2 and ar.student_id = s.account_id
		left join rates r on r.student_id = s.account_id
		where e.class_id = $1
		  and (e.status = 'active' or ar.id is not null)
		order by full_name asc`, classID, sessionID)
	if err != nil {
		return SessionAttendance{}, err
	}
	defer rows.Close()

	items := []AttendanceDayItem{}
	for rows.Next() {
		var it AttendanceDayItem
		if err := rows.Scan(&it.AccountID, &it.FullName, &it.Mark, &it.Reason, &it.Rate); err != nil {
			return SessionAttendance{}, err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return SessionAttendance{}, err
	}
	return SessionAttendance{
		SessionID: sessionID,
		ClassID:   classID,
		Date:      startsAt.In(ulatZone).Format("2006-01-02"),
		Items:     items,
	}, nil
}

func (m *Module) adminGetSessionAttendance(w http.ResponseWriter, r *http.Request) error {
	sessionID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	out, err := m.querySessionAttendance(r.Context(), sessionID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

func (m *Module) adminPutSessionAttendance(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	sessionID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Marks []struct {
			AccountID string  `json:"accountId"`
			Mark      string  `json:"mark"`
			Reason    *string `json:"reason"`
		} `json:"marks"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	for _, mk := range in.Marks {
		if _, err := uuid.Parse(mk.AccountID); err != nil {
			return httpx.BadRequest("invalid accountId in marks")
		}
		if !validAttendanceStatus(mk.Mark) {
			return httpx.BadRequest("mark must be present, absent, late, or excused")
		}
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var (
		classID  string
		startsAt time.Time
		status   string
	)
	err = tx.QueryRow(r.Context(), `
		select cs.class_id, cs.starts_at, cs.status
		from app.class_sessions cs
		join app.course_classes cc on cc.id = cs.class_id and cc.deleted_at is null
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cs.id = $1
		for update of cs`, sessionID).Scan(&classID, &startsAt, &status)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if status == "cancelled" {
		return httpx.NewError(http.StatusConflict, "session_cancelled", "cannot record attendance for a cancelled session")
	}

	if len(in.Marks) > 0 {
		rosterRows, err := tx.Query(r.Context(), `
			select student_id from app.enrollments
			where class_id = $1 and status in ('active', 'completed', 'failed', 'paused')`, classID)
		if err != nil {
			return err
		}
		enrolledSet := make(map[string]bool)
		for rosterRows.Next() {
			var sid string
			if err := rosterRows.Scan(&sid); err != nil {
				rosterRows.Close()
				return err
			}
			enrolledSet[sid] = true
		}
		rosterRows.Close()
		if err := rosterRows.Err(); err != nil {
			return err
		}

		auditMarks := make([]map[string]string, 0, len(in.Marks))
		for _, mk := range in.Marks {
			if !enrolledSet[mk.AccountID] {
				return httpx.BadRequest("student " + mk.AccountID + " is not enrolled in this class")
			}
			note := ""
			if mk.Reason != nil && mk.Mark != "present" {
				note = clipText(*mk.Reason, 500)
			}
			if _, err := tx.Exec(r.Context(), `
				insert into app.attendance_records (session_id, student_id, status, note, recorded_by)
				values ($1, $2, $3, $4, $5)
				on conflict (session_id, student_id) do update
				  set status = excluded.status,
				      note = excluded.note,
				      recorded_by = excluded.recorded_by,
				      updated_at = now()`,
				sessionID, mk.AccountID, mk.Mark, note, p.AccountID); err != nil {
				return err
			}
			auditMarks = append(auditMarks, map[string]string{"accountId": mk.AccountID, "mark": mk.Mark})
		}
		if err := audit.Log(r.Context(), tx, p.AccountID, "training.attendance.save", "training:attendance:"+sessionID, map[string]any{
			"classId":   classID,
			"date":      startsAt.In(ulatZone).Format("2006-01-02"),
			"sessionId": sessionID,
			"count":     len(auditMarks),
			"marks":     auditMarks,
		}); err != nil {
			return err
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	out, err := m.querySessionAttendance(r.Context(), sessionID)
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

/* ───────────── Admin: Student Picker, Direct Enroll, Transfer & Bulk Pacing ───────────── */

func (m *Module) adminListTrainingStudents(w http.ResponseWriter, r *http.Request) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	courseID := strings.TrimSpace(r.URL.Query().Get("courseId"))
	if courseID != "" {
		if _, err := uuid.Parse(courseID); err != nil {
			return httpx.BadRequest("invalid courseId")
		}
	}
	like := ""
	if q != "" {
		like = "%" + escapeLike(strings.ToLower(q)) + "%"
	}

	rows, err := m.d.DB.Query(r.Context(), `
		select s.account_id,
		       trim(s.first_name || ' ' || s.last_name) as full_name,
		       a.phone,
		       s.training_status,
		       s.eligible_course_id,
		       ec.level_code,
		       ac.class_id,
		       ac.class_name,
		       coalesce(s.eligible_course_id = nullif($2, '')::uuid, false) as eligible_for_course
		from app.students s
		join app.accounts a on a.id = s.account_id and a.deleted_at is null and a.kind = 'student'
		left join app.courses ec on ec.id = s.eligible_course_id and ec.deleted_at is null
		left join lateral (
			select cc.id as class_id, cc.name as class_name
			from app.enrollments e
			join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
			where e.student_id = s.account_id and e.status in ('active', 'pending')
			order by case e.status when 'active' then 0 else 1 end, e.created_at desc
			limit 1
		) ac on true
		where s.deleted_at is null
		  and s.training_status <> 'withdrawn'
		  and ($1 = '' or lower(trim(s.first_name || ' ' || s.last_name)) like $1 escape '\'
		               or lower(coalesce(a.phone, '')) like $1 escape '\')
		order by coalesce(s.eligible_course_id = nullif($2, '')::uuid, false) desc,
		         (ac.class_id is null) desc,
		         full_name asc
		limit 30`, like, courseID)
	if err != nil {
		return err
	}
	defer rows.Close()

	items := []TrainingStudentOption{}
	for rows.Next() {
		var it TrainingStudentOption
		if err := rows.Scan(&it.AccountID, &it.FullName, &it.Phone, &it.TrainingStatus,
			&it.EligibleCourseID, &it.EligibleLevelCode, &it.ActiveClassID, &it.ActiveClassName,
			&it.EligibleForCourse); err != nil {
			return err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items})
}

func (m *Module) adminEnrollStudent(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		StudentID string `json:"studentId"`
		Status    string `json:"status"`
		Note      string `json:"note"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if _, err := uuid.Parse(strings.TrimSpace(in.StudentID)); err != nil {
		return httpx.BadRequest("valid studentId is required")
	}
	studentID := strings.TrimSpace(in.StudentID)
	if in.Status == "" {
		in.Status = "active"
	}
	if in.Status != "active" && in.Status != "pending" {
		return httpx.BadRequest("status must be active or pending")
	}
	note := clipText(in.Note, 500)

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	// Lock student first (consistent with createPendingEnrollment) to prevent lock inversions.
	var (
		trainingStatus   string
		eligibleCourseID *string
	)
	err = tx.QueryRow(r.Context(), `
		select s.training_status, s.eligible_course_id
		from app.students s
		join app.accounts a on a.id = s.account_id and a.deleted_at is null and a.kind = 'student'
		where s.account_id = $1 and s.deleted_at is null
		for update of s`, studentID).Scan(&trainingStatus, &eligibleCourseID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if trainingStatus == "withdrawn" {
		return httpx.NewError(http.StatusConflict, "student_not_active", "withdrawn students cannot be enrolled")
	}

	var (
		courseID     string
		courseActive bool
		classStatus  string
		seats        *int
	)
	err = tx.QueryRow(r.Context(), `
		select cc.course_id, c.active, cc.status, cc.seats
		from app.course_classes cc
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cc.id = $1 and cc.deleted_at is null
		for update of cc`, classID).Scan(&courseID, &courseActive, &classStatus, &seats)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !courseActive {
		return httpx.NewError(http.StatusConflict, "course_inactive", "course is inactive")
	}
	if classStatus != "open" && classStatus != "in_progress" {
		return httpx.NewError(http.StatusConflict, "class_not_open", "class is not accepting enrollments")
	}
	if eligibleCourseID == nil {
		return httpx.NewError(http.StatusForbidden, "assessment_required", "student must complete placement assessment before enrollment")
	}
	if *eligibleCourseID != courseID {
		return httpx.NewError(http.StatusForbidden, "level_not_eligible", "student is not eligible for this course level")
	}

	var existingStatus string
	err = tx.QueryRow(r.Context(), `
		select status from app.enrollments where class_id = $1 and student_id = $2`, classID, studentID).Scan(&existingStatus)
	if err != nil && !db.IsNoRows(err) {
		return err
	}
	if err == nil && existingStatus != "cancelled" && existingStatus != "rejected" && existingStatus != "withdrawn" {
		return httpx.NewError(http.StatusConflict, "already_enrolled", "student is already enrolled in this class")
	}

	var hasOtherOpen bool
	if err := tx.QueryRow(r.Context(), `
		select exists (
			select 1 from app.enrollments e
			join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
			where e.student_id = $1 and e.class_id <> $2 and e.status in ('active', 'pending')
		)`, studentID, classID).Scan(&hasOtherOpen); err != nil {
		return err
	}
	if hasOtherOpen {
		return httpx.NewError(http.StatusConflict, "active_enrollment_exists", "student already has an active or pending enrollment in another class")
	}

	if seats != nil {
		var taken int
		if err := tx.QueryRow(r.Context(), `
			select count(*) from app.enrollments
			where class_id = $1 and status in ('pending', 'active')`, classID).Scan(&taken); err != nil {
			return err
		}
		if taken >= *seats {
			return httpx.NewError(http.StatusConflict, "class_full", "no seats left in this class")
		}
	}

	stamp := in.Status == "active"
	if _, err := tx.Exec(r.Context(), `
		insert into app.enrollments (class_id, student_id, status, note, last_completed_step_id, paid_at, contract_signed_at)
		values ($1, $2, $3, $4, null,
		        case when $5 then now() else null end,
		        case when $5 then now() else null end)
		on conflict (class_id, student_id) do update
		  set status = excluded.status,
		      note = excluded.note,
		      last_completed_step_id = null,
		      exam_result = null,
		      exam_graded_at = null,
		      exam_graded_by = null,
		      paid_at = case when $5 then coalesce(app.enrollments.paid_at, now()) else app.enrollments.paid_at end,
		      contract_signed_at = case when $5 then coalesce(app.enrollments.contract_signed_at, now()) else app.enrollments.contract_signed_at end,
		      updated_at = now()`,
		classID, studentID, in.Status, note, stamp); err != nil {
		return err
	}

	if in.Status == "active" {
		if _, err := tx.Exec(r.Context(), `
			insert into app.student_progress (student_id, course_id, last_completed_step_id, status, updated_by)
			values ($1, $2, null, 'in_progress', $3)
			on conflict (student_id, course_id) do update
			  set last_completed_step_id = case when app.student_progress.status = 'completed'
			                                    then app.student_progress.last_completed_step_id
			                                    else null end,
			      status = case when app.student_progress.status = 'completed' then 'completed' else 'in_progress' end,
			      updated_by = excluded.updated_by`,
			studentID, courseID, p.AccountID); err != nil {
			return err
		}
	}

	out, err := queryEnrollmentItem(r.Context(), tx, classID, studentID)
	if err != nil {
		return err
	}

	if err := audit.Log(r.Context(), tx, p.AccountID, "training.enrollment.create", "training:enrollment:"+classID+":"+studentID, map[string]any{
		"classId":   classID,
		"courseId":  courseID,
		"studentId": studentID,
		"status":    out.Status,
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, out)
}

func (m *Module) adminTransferEnrollment(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	sourceClassID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	studentID, err := parseUUIDParam(r, "studentId")
	if err != nil {
		return err
	}
	var in struct {
		TargetClassID string `json:"targetClassId"`
		Note          string `json:"note"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	targetClassID := strings.TrimSpace(in.TargetClassID)
	if _, err := uuid.Parse(targetClassID); err != nil {
		return httpx.BadRequest("valid targetClassId is required")
	}
	if targetClassID == sourceClassID {
		return httpx.BadRequest("targetClassId must differ from source class")
	}
	note := clipText(in.Note, 500)

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	// Lock student first (verifying non-deleted account & active training_status), then both classes in deterministic UUID order.
	var trainingStatus string
	err = tx.QueryRow(r.Context(), `
		select s.training_status
		from app.students s
		join app.accounts a on a.id = s.account_id and a.deleted_at is null and a.kind = 'student'
		where s.account_id = $1 and s.deleted_at is null
		for update of s`, studentID).Scan(&trainingStatus)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if trainingStatus == "withdrawn" {
		return httpx.NewError(http.StatusConflict, "student_not_active", "withdrawn students cannot be transferred")
	}

	type lockedClass struct {
		id, courseID, status string
		curriculumVersion    int
		seats                *int
	}
	classRows, err := tx.Query(r.Context(), `
		select cc.id, cc.course_id, cc.status, cc.curriculum_version, cc.seats
		from app.course_classes cc
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cc.id = any($1::uuid[]) and cc.deleted_at is null
		order by cc.id asc
		for update of cc`, []string{sourceClassID, targetClassID})
	if err != nil {
		return err
	}
	byID := make(map[string]lockedClass, 2)
	for classRows.Next() {
		var lc lockedClass
		if err := classRows.Scan(&lc.id, &lc.courseID, &lc.status, &lc.curriculumVersion, &lc.seats); err != nil {
			classRows.Close()
			return err
		}
		byID[lc.id] = lc
	}
	classRows.Close()
	if err := classRows.Err(); err != nil {
		return err
	}
	src, okSrc := byID[sourceClassID]
	dst, okDst := byID[targetClassID]
	if !okSrc || !okDst {
		return httpx.ErrNotFound
	}
	if src.courseID != dst.courseID {
		return httpx.NewError(http.StatusBadRequest, "cross_course_transfer", "students can only be transferred between classes of the same course level")
	}
	if dst.status != "open" && dst.status != "in_progress" {
		return httpx.NewError(http.StatusConflict, "class_not_open", "target class is not accepting enrollments")
	}

	var (
		srcStatus   string
		srcStepID   *string
		srcPaidAt   *time.Time
		srcSignedAt *time.Time
	)
	err = tx.QueryRow(r.Context(), `
		select status, last_completed_step_id, paid_at, contract_signed_at
		from app.enrollments
		where class_id = $1 and student_id = $2
		for update`, sourceClassID, studentID).
		Scan(&srcStatus, &srcStepID, &srcPaidAt, &srcSignedAt)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if srcStatus != "active" && srcStatus != "paused" {
		return httpx.NewError(http.StatusConflict, "enrollment_not_active", "only active or paused enrollments can be transferred")
	}

	// Ensure transferring cannot violate single-active-enrollment (e.g. student paused in A and active in C).
	if srcStatus == "active" {
		var hasOtherActive bool
		if err := tx.QueryRow(r.Context(), `
			select exists (
				select 1 from app.enrollments e
				join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
				where e.student_id = $1 and e.class_id not in ($2, $3) and e.status = 'active'
			)`, studentID, sourceClassID, targetClassID).Scan(&hasOtherActive); err != nil {
			return err
		}
		if hasOtherActive {
			return httpx.NewError(http.StatusConflict, "active_enrollment_exists", "student already has another active enrollment")
		}
	}

	// Target must not already have a live/completed/failed enrollment for this student.
	var dstExistingStatus string
	err = tx.QueryRow(r.Context(), `
		select status from app.enrollments where class_id = $1 and student_id = $2`, targetClassID, studentID).
		Scan(&dstExistingStatus)
	if err != nil && !db.IsNoRows(err) {
		return err
	}
	if err == nil && dstExistingStatus != "cancelled" && dstExistingStatus != "rejected" && dstExistingStatus != "withdrawn" {
		return httpx.NewError(http.StatusConflict, "already_enrolled", "student already has an enrollment in the target class")
	}

	if srcStatus == "active" && dst.seats != nil {
		var taken int
		if err := tx.QueryRow(r.Context(), `
			select count(*) from app.enrollments
			where class_id = $1 and status in ('pending', 'active')`, targetClassID).Scan(&taken); err != nil {
			return err
		}
		if taken >= *dst.seats {
			return httpx.NewError(http.StatusConflict, "class_full", "no seats left in target class")
		}
	}

	// Map chapter progress safely into target class's curriculum_version (clamped by step_order).
	var mappedStepID *string
	if srcStepID != nil {
		if src.curriculumVersion == dst.curriculumVersion {
			mappedStepID = srcStepID
		} else {
			var srcOrder int
			if err := tx.QueryRow(r.Context(), `
				select step_order from app.curriculum_steps where id = $1`, *srcStepID).Scan(&srcOrder); err != nil && !db.IsNoRows(err) {
				return err
			}
			if srcOrder > 0 {
				var targetStep string
				err := tx.QueryRow(r.Context(), `
					select id from app.curriculum_steps
					where course_id = $1 and curriculum_version = $2 and step_order <= $3
					order by step_order desc limit 1`,
					dst.courseID, dst.curriculumVersion, srcOrder).Scan(&targetStep)
				if err == nil {
					mappedStepID = &targetStep
				} else if !db.IsNoRows(err) {
					return err
				}
			}
		}
	}

	withdrawNote := "Transferred to class " + targetClassID
	if note != "" {
		withdrawNote = note
	}
	if _, err := tx.Exec(r.Context(), `
		update app.enrollments set status = 'withdrawn', note = $3, updated_at = now()
		where class_id = $1 and student_id = $2`, sourceClassID, studentID, withdrawNote); err != nil {
		return err
	}

	if _, err := tx.Exec(r.Context(), `
		insert into app.enrollments (class_id, student_id, status, note, last_completed_step_id, paid_at, contract_signed_at)
		values ($1, $2, $3, $4, $5, $6, $7)
		on conflict (class_id, student_id) do update
		  set status = excluded.status,
		      note = excluded.note,
		      last_completed_step_id = excluded.last_completed_step_id,
		      exam_result = null,
		      exam_graded_at = null,
		      exam_graded_by = null,
		      paid_at = coalesce(excluded.paid_at, app.enrollments.paid_at),
		      contract_signed_at = coalesce(excluded.contract_signed_at, app.enrollments.contract_signed_at),
		      updated_at = now()`,
		targetClassID, studentID, srcStatus, note, mappedStepID, srcPaidAt, srcSignedAt); err != nil {
		return err
	}

	// Only sync app.student_progress when no other active cohort in this course exists (protects paused transfer while active elsewhere).
	skipProgressSync := false
	if srcStatus != "active" {
		if err := tx.QueryRow(r.Context(), `
			select exists (
				select 1 from app.enrollments e
				join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
				where e.student_id = $1 and cc.course_id = $2 and e.class_id not in ($3, $4) and e.status = 'active'
			)`, studentID, dst.courseID, sourceClassID, targetClassID).Scan(&skipProgressSync); err != nil {
			return err
		}
	}
	if !skipProgressSync {
		progStatus := "not_started"
		if mappedStepID != nil || srcStatus == "active" {
			progStatus = "in_progress"
		}
		if _, err := tx.Exec(r.Context(), `
			insert into app.student_progress (student_id, course_id, last_completed_step_id, status, updated_by)
			values ($1, $2, $3, $4, $5)
			on conflict (student_id, course_id) do update
			  set last_completed_step_id = case when app.student_progress.status = 'completed'
			                                    then app.student_progress.last_completed_step_id
			                                    else excluded.last_completed_step_id end,
			      status = case when app.student_progress.status = 'completed' then 'completed' else excluded.status end,
			      updated_by = excluded.updated_by`,
			studentID, dst.courseID, mappedStepID, progStatus, p.AccountID); err != nil {
			return err
		}
	}

	out, err := queryEnrollmentItem(r.Context(), tx, targetClassID, studentID)
	if err != nil {
		return err
	}

	if err := audit.Log(r.Context(), tx, p.AccountID, "training.enrollment.transfer", "training:enrollment:"+targetClassID+":"+studentID, map[string]any{
		"sourceClassId":       sourceClassID,
		"targetClassId":       targetClassID,
		"courseId":            dst.courseID,
		"studentId":           studentID,
		"status":              out.Status,
		"sourceStepId":        srcStepID,
		"mappedStepId":        mappedStepID,
		"sourceVersion":       src.curriculumVersion,
		"targetVersion":       dst.curriculumVersion,
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.OK(w, out)
}

func (m *Module) adminBulkPatchClassProgress(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	stepID, err := decodeStepIDBody(r)
	if err != nil {
		return err
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var (
		courseID          string
		curriculumVersion int
	)
	err = tx.QueryRow(r.Context(), `
		select cc.course_id, cc.curriculum_version
		from app.course_classes cc
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cc.id = $1 and cc.deleted_at is null
		for share of cc`, classID).Scan(&courseID, &curriculumVersion)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}

	// Always validate step against this class's pinned curriculum version, even if 0 active students exist.
	if stepID != nil {
		var stepOK bool
		if err := tx.QueryRow(r.Context(), `
			select exists (
				select 1 from app.curriculum_steps
				where id = $1 and course_id = $2 and curriculum_version = $3
			)`, *stepID, courseID, curriculumVersion).Scan(&stepOK); err != nil {
			return err
		}
		if !stepOK {
			return httpx.BadRequest("lastCompletedStepId does not belong to this class's curriculum version")
		}
	}

	// Lock active enrollments in deterministic order.
	rows, err := tx.Query(r.Context(), `
		select student_id from app.enrollments
		where class_id = $1 and status = 'active'
		order by student_id asc
		for update`, classID)
	if err != nil {
		return err
	}
	var studentIDs []string
	for rows.Next() {
		var sid string
		if err := rows.Scan(&sid); err != nil {
			rows.Close()
			return err
		}
		studentIDs = append(studentIDs, sid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	nextStatus := "not_started"
	if stepID != nil {
		nextStatus = "in_progress"
	}

	if len(studentIDs) > 0 {
		if _, err := tx.Exec(r.Context(), `
			update app.enrollments
			set last_completed_step_id = $2
			where class_id = $1 and student_id = any($3::uuid[]) and status = 'active'`,
			classID, stepID, studentIDs); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `
			insert into app.student_progress (student_id, course_id, last_completed_step_id, status, updated_by)
			select sid, $2, $3, $4, $5
			from unnest($1::uuid[]) as sid
			on conflict (student_id, course_id) do update
			  set last_completed_step_id = case when app.student_progress.status = 'completed'
			                                    then app.student_progress.last_completed_step_id
			                                    else excluded.last_completed_step_id end,
			      status = case when app.student_progress.status = 'completed' then 'completed' else excluded.status end,
			      updated_by = excluded.updated_by`,
			studentIDs, courseID, stepID, nextStatus, p.AccountID); err != nil {
			return err
		}
	}

	if err := audit.Log(r.Context(), tx, p.AccountID, "training.class.progress.bulk_update", "training:class:"+classID, map[string]any{
		"classId":             classID,
		"courseId":            courseID,
		"curriculumVersion":   curriculumVersion,
		"lastCompletedStepId": stepID,
		"updatedCount":        len(studentIDs),
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.OK(w, BulkProgressResult{
		ClassID:             classID,
		LastCompletedStepID: stepID,
		UpdatedCount:        len(studentIDs),
	})
}
