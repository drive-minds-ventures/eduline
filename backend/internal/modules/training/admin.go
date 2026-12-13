package training

import (
	"context"
	"encoding/json"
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

var ulatZone = time.FixedZone("ULAT", 8*3600)

type courseAuditSnapshot struct {
	LevelCode      *string `json:"levelCode"`
	Title          string  `json:"title"`
	Level          *int    `json:"level"`
	SortOrder      int     `json:"sortOrder"`
	NextCourseID   *string `json:"nextCourseId"`
	BitrixOptionID *int64  `json:"bitrixOptionId"`
	Mode           *string `json:"mode"`
	Active         bool    `json:"active"`
}

type classAuditSnapshot struct {
	Name           string         `json:"name"`
	ScheduleTypeID *string        `json:"scheduleTypeId"`
	TeacherID      *string        `json:"teacherId"`
	StartsOn       *string        `json:"startsOn"`
	Schedule       map[string]any `json:"schedule"`
	Seats          *int           `json:"seats"`
	Status         string         `json:"status"`
}

var assessmentAuditAction = map[string]string{
	"scheduled": "training.assessment.schedule",
	"completed": "training.assessment.complete",
	"cancelled": "training.assessment.cancel",
}

/* ───────────── Admin: Courses ───────────── */

func (m *Module) adminListCourses(w http.ResponseWriter, r *http.Request) error {
	items, err := m.queryCourses(r.Context(), false, "")
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items})
}

func (m *Module) adminGetCourse(w http.ResponseWriter, r *http.Request) error {
	courseID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	detail, err := m.queryCourseDetail(r.Context(), courseID, "", false)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, detail)
}

func (m *Module) adminListTeachers(w http.ResponseWriter, r *http.Request) error {
	rows, err := m.d.DB.Query(r.Context(), `
		select id, full_name, status
		from app.teachers
		where deleted_at is null and status = 'active'
		order by full_name asc`)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []TrainingTeacher{}
	for rows.Next() {
		var t TrainingTeacher
		if err := rows.Scan(&t.ID, &t.FullName, &t.Status); err != nil {
			return err
		}
		items = append(items, t)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items})
}

func (m *Module) adminCreateCourse(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var in struct {
		LevelCode      *string `json:"levelCode"`
		Title          string  `json:"title"`
		Level          *int    `json:"level"`
		SortOrder      int     `json:"sortOrder"`
		NextCourseID   *string `json:"nextCourseId"`
		BitrixOptionID *int64  `json:"bitrixOptionId"`
		Description    string  `json:"description"`
		Mode           *string `json:"mode"`
		Active         *bool   `json:"active"`
		Steps          []struct {
			Title       string `json:"title"`
			Description string `json:"description"`
		} `json:"steps"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Title = clipText(in.Title, 200)
	if in.Title == "" {
		return httpx.BadRequest("title is required")
	}
	if in.LevelCode != nil {
		if trimmed := clipText(*in.LevelCode, 40); trimmed == "" {
			in.LevelCode = nil
		} else {
			in.LevelCode = &trimmed
		}
	}
	if in.Mode != nil {
		trimmed := strings.TrimSpace(*in.Mode)
		if trimmed == "" {
			in.Mode = nil
		} else if !validCourseMode(trimmed) {
			return httpx.BadRequest("mode must be offline, online, or hybrid")
		} else {
			in.Mode = &trimmed
		}
	}
	nextCourseID, err := parseOptionalUUID(in.NextCourseID, "nextCourseId")
	if err != nil {
		return err
	}
	active := in.Active == nil || *in.Active

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var id string
	err = tx.QueryRow(r.Context(), `
		insert into app.courses (level_code, title, level, sort_order, next_course_id, bitrix_option_id, description, mode, active)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		returning id`,
		in.LevelCode, in.Title, in.Level, in.SortOrder, nextCourseID, in.BitrixOptionID,
		clipText(in.Description, 2000), in.Mode, active).Scan(&id)
	if err != nil {
		if isPGCode(err, "23505") {
			return httpx.NewError(http.StatusConflict, "course_conflict", "levelCode or bitrixOptionId already exists")
		}
		if isPGCode(err, "23503") {
			return httpx.BadRequest("nextCourseId does not exist")
		}
		return err
	}

	for i, st := range in.Steps {
		title := clipText(st.Title, 200)
		if title == "" {
			return httpx.BadRequest("step title is required")
		}
		if _, err := tx.Exec(r.Context(), `
			insert into app.curriculum_steps (course_id, step_order, title, description)
			values ($1, $2, $3, $4)`, id, i+1, title, clipText(st.Description, 1000)); err != nil {
			return err
		}
	}

	if err := audit.Log(r.Context(), tx, p.AccountID, "training.course.create", "training:course:"+id, map[string]any{
		"levelCode":      in.LevelCode,
		"title":          in.Title,
		"level":          in.Level,
		"sortOrder":      in.SortOrder,
		"nextCourseId":   nextCourseID,
		"bitrixOptionId": in.BitrixOptionID,
		"mode":           in.Mode,
		"active":         active,
		"steps":          len(in.Steps),
	}); err != nil {
		return err
	}

	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	course, err := m.queryCourseByID(r.Context(), id)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, course)
}

func (m *Module) adminPatchCourse(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	courseID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		LevelCode      *string `json:"levelCode"`
		Title          *string `json:"title"`
		Level          *int    `json:"level"`
		SortOrder      *int    `json:"sortOrder"`
		NextCourseID   *string `json:"nextCourseId"`
		BitrixOptionID *int64  `json:"bitrixOptionId"`
		Description    *string `json:"description"`
		Mode           *string `json:"mode"`
		Active         *bool   `json:"active"`
		Archived       *bool   `json:"archived"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var cur courseAuditSnapshot
	var description string
	err = tx.QueryRow(r.Context(), `
		select level_code, title, level, sort_order, next_course_id, bitrix_option_id, description, mode, active
		from app.courses where id = $1 and deleted_at is null for update`, courseID).
		Scan(&cur.LevelCode, &cur.Title, &cur.Level, &cur.SortOrder, &cur.NextCourseID, &cur.BitrixOptionID, &description, &cur.Mode, &cur.Active)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	before := cur

	if in.Archived != nil && *in.Archived {
		var inUse bool
		if err := tx.QueryRow(r.Context(), `
			select exists (
				select 1 from app.course_classes
				where course_id = $1 and deleted_at is null and status in ('open', 'in_progress')
			)`, courseID).Scan(&inUse); err != nil {
			return err
		}
		if inUse {
			return httpx.NewError(http.StatusConflict, "course_in_use", "close or complete open classes before archiving this course")
		}
		if _, err := tx.Exec(r.Context(), `
			update app.courses set deleted_at = now(), active = false where id = $1 and deleted_at is null`, courseID); err != nil {
			return err
		}
		if err := audit.Log(r.Context(), tx, p.AccountID, "training.course.archive", "training:course:"+courseID, map[string]any{
			"levelCode": before.LevelCode,
			"title":     before.Title,
		}); err != nil {
			return err
		}
		if err := tx.Commit(r.Context()); err != nil {
			return err
		}
		return httpx.JSON(w, http.StatusNoContent, nil)
	}

	if in.Title != nil {
		t := clipText(*in.Title, 200)
		if t == "" {
			return httpx.BadRequest("title cannot be empty")
		}
		cur.Title = t
	}
	if in.LevelCode != nil {
		if t := clipText(*in.LevelCode, 40); t == "" {
			cur.LevelCode = nil
		} else {
			cur.LevelCode = &t
		}
	}
	if in.Level != nil {
		cur.Level = in.Level
	}
	if in.SortOrder != nil {
		cur.SortOrder = *in.SortOrder
	}
	if in.NextCourseID != nil {
		nextID, err := parseOptionalUUID(in.NextCourseID, "nextCourseId")
		if err != nil {
			return err
		}
		if nextID != nil && *nextID == courseID {
			return httpx.BadRequest("nextCourseId cannot reference the same course")
		}
		cur.NextCourseID = nextID
	}
	if in.BitrixOptionID != nil {
		if *in.BitrixOptionID <= 0 {
			cur.BitrixOptionID = nil
		} else {
			cur.BitrixOptionID = in.BitrixOptionID
		}
	}
	if in.Description != nil {
		description = clipText(*in.Description, 2000)
	}
	if in.Mode != nil {
		t := strings.TrimSpace(*in.Mode)
		if t == "" {
			cur.Mode = nil
		} else if !validCourseMode(t) {
			return httpx.BadRequest("mode must be offline, online, or hybrid")
		} else {
			cur.Mode = &t
		}
	}
	if in.Active != nil {
		cur.Active = *in.Active
	}

	_, err = tx.Exec(r.Context(), `
		update app.courses
		set level_code = $2, title = $3, level = $4, sort_order = $5, next_course_id = $6,
		    bitrix_option_id = $7, description = $8, mode = $9, active = $10
		where id = $1 and deleted_at is null`,
		courseID, cur.LevelCode, cur.Title, cur.Level, cur.SortOrder, cur.NextCourseID,
		cur.BitrixOptionID, description, cur.Mode, cur.Active)
	if err != nil {
		if isPGCode(err, "23505") {
			return httpx.NewError(http.StatusConflict, "course_conflict", "levelCode or bitrixOptionId already exists")
		}
		if isPGCode(err, "23503") {
			return httpx.BadRequest("nextCourseId does not exist")
		}
		return err
	}
	if err := audit.Log(r.Context(), tx, p.AccountID, "training.course.update", "training:course:"+courseID, map[string]any{
		"before": before,
		"after":  cur,
	}); err != nil {
		return err
	}

	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	course, err := m.queryCourseByID(r.Context(), courseID)
	if err != nil {
		return err
	}
	return httpx.OK(w, course)
}

func (m *Module) queryCourseByID(ctx context.Context, courseID string) (TrainingCourse, error) {
	var it TrainingCourse
	err := m.d.DB.QueryRow(ctx, `
		select c.id, c.level_code, c.title, c.level, c.sort_order, c.next_course_id, c.bitrix_option_id,
		       c.description, c.mode, c.active, c.curriculum_version,
		       (select count(*) from app.curriculum_steps cs
		        where cs.course_id = c.id and cs.curriculum_version = c.curriculum_version) as step_count,
		       (select count(*) from app.course_classes cc
		        where cc.course_id = c.id and cc.deleted_at is null and cc.status = 'open') as open_class_count
		from app.courses c
		where c.id = $1 and c.deleted_at is null`, courseID).
		Scan(&it.ID, &it.LevelCode, &it.Title, &it.Level, &it.SortOrder, &it.NextCourseID,
			&it.BitrixOptionID, &it.Description, &it.Mode, &it.Active, &it.CurriculumVersion, &it.StepCount, &it.OpenClassCount)
	return it, err
}

/* ───────────── Admin: Schedule Types ───────────── */

func (m *Module) adminListScheduleTypes(w http.ResponseWriter, r *http.Request) error {
	items, err := m.queryScheduleTypes(r.Context(), false)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items})
}

func (m *Module) adminCreateScheduleType(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var in struct {
		Code           string `json:"code"`
		Label          string `json:"label"`
		Description    string `json:"description"`
		SortOrder      int    `json:"sortOrder"`
		Active         *bool  `json:"active"`
		ComingSoon     bool   `json:"comingSoon"`
		BitrixOptionID *int64 `json:"bitrixOptionId"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Code = strings.ToLower(clipText(in.Code, 40))
	in.Label = clipText(in.Label, 120)
	if in.Code == "" || in.Label == "" {
		return httpx.BadRequest("code and label are required")
	}
	active := in.Active == nil || *in.Active

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var out TrainingScheduleType
	err = tx.QueryRow(r.Context(), `
		insert into app.training_schedule_types (code, label, description, sort_order, active, coming_soon, bitrix_option_id)
		values ($1, $2, $3, $4, $5, $6, $7)
		returning id, code, label, description, sort_order, active, coming_soon, bitrix_option_id`,
		in.Code, in.Label, clipText(in.Description, 500), in.SortOrder, active, in.ComingSoon, in.BitrixOptionID).
		Scan(&out.ID, &out.Code, &out.Label, &out.Description, &out.SortOrder, &out.Active, &out.ComingSoon, &out.BitrixOptionID)
	if err != nil {
		if isPGCode(err, "23505") {
			return httpx.NewError(http.StatusConflict, "schedule_type_conflict", "code or bitrixOptionId already exists")
		}
		return err
	}
	if err := audit.Log(r.Context(), tx, p.AccountID, "training.schedule-type.create", "training:schedule-type:"+out.ID, out); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, out)
}

func (m *Module) adminPatchScheduleType(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	stID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Code           *string `json:"code"`
		Label          *string `json:"label"`
		Description    *string `json:"description"`
		SortOrder      *int    `json:"sortOrder"`
		Active         *bool   `json:"active"`
		ComingSoon     *bool   `json:"comingSoon"`
		BitrixOptionID *int64  `json:"bitrixOptionId"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var cur TrainingScheduleType
	err = tx.QueryRow(r.Context(), `
		select id, code, label, description, sort_order, active, coming_soon, bitrix_option_id
		from app.training_schedule_types where id = $1 and deleted_at is null for update`, stID).
		Scan(&cur.ID, &cur.Code, &cur.Label, &cur.Description, &cur.SortOrder, &cur.Active, &cur.ComingSoon, &cur.BitrixOptionID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	before := cur

	if in.Code != nil {
		c := strings.ToLower(clipText(*in.Code, 40))
		if c == "" {
			return httpx.BadRequest("code cannot be empty")
		}
		cur.Code = c
	}
	if in.Label != nil {
		l := clipText(*in.Label, 120)
		if l == "" {
			return httpx.BadRequest("label cannot be empty")
		}
		cur.Label = l
	}
	if in.Description != nil {
		cur.Description = clipText(*in.Description, 500)
	}
	if in.SortOrder != nil {
		cur.SortOrder = *in.SortOrder
	}
	if in.Active != nil {
		cur.Active = *in.Active
	}
	if in.ComingSoon != nil {
		cur.ComingSoon = *in.ComingSoon
	}
	if in.BitrixOptionID != nil {
		if *in.BitrixOptionID <= 0 {
			cur.BitrixOptionID = nil
		} else {
			cur.BitrixOptionID = in.BitrixOptionID
		}
	}

	var after TrainingScheduleType
	err = tx.QueryRow(r.Context(), `
		update app.training_schedule_types
		set code = $2, label = $3, description = $4, sort_order = $5,
		    active = $6, coming_soon = $7, bitrix_option_id = $8
		where id = $1 and deleted_at is null
		returning id, code, label, description, sort_order, active, coming_soon, bitrix_option_id`,
		stID, cur.Code, cur.Label, cur.Description, cur.SortOrder, cur.Active, cur.ComingSoon, cur.BitrixOptionID).
		Scan(&after.ID, &after.Code, &after.Label, &after.Description, &after.SortOrder, &after.Active, &after.ComingSoon, &after.BitrixOptionID)
	if err != nil {
		if isPGCode(err, "23505") {
			return httpx.NewError(http.StatusConflict, "schedule_type_conflict", "code or bitrixOptionId already exists")
		}
		return err
	}
	if err := audit.Log(r.Context(), tx, p.AccountID, "training.schedule-type.update", "training:schedule-type:"+stID, map[string]any{
		"before": before,
		"after":  after,
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.OK(w, after)
}

/* ───────────── Admin: Classes ───────────── */

func (m *Module) adminCreateClass(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	courseID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Name           string         `json:"name"`
		ScheduleTypeID *string        `json:"scheduleTypeId"`
		TeacherID      *string        `json:"teacherId"`
		StartsOn       *string        `json:"startsOn"`
		Schedule       map[string]any `json:"schedule"`
		Seats          *int           `json:"seats"`
		Status         string         `json:"status"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Name = clipText(in.Name, 200)
	if in.Name == "" {
		return httpx.BadRequest("name is required")
	}
	if in.Status == "" {
		in.Status = "open"
	}
	if !validClassStatus(in.Status) {
		return httpx.BadRequest("invalid class status")
	}
	if in.Seats != nil && *in.Seats < 1 {
		return httpx.BadRequest("seats must be at least 1")
	}
	schedTypeID, err := parseOptionalUUID(in.ScheduleTypeID, "scheduleTypeId")
	if err != nil {
		return err
	}
	teacherID, err := parseOptionalUUID(in.TeacherID, "teacherId")
	if err != nil {
		return err
	}
	startsOn, err := parseOptionalDate(in.StartsOn, "startsOn")
	if err != nil {
		return err
	}
	if in.Schedule == nil {
		in.Schedule = map[string]any{}
	}
	schedJSON, err := json.Marshal(in.Schedule)
	if err != nil {
		return httpx.BadRequest("invalid schedule")
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	// Pin the new class instance to the course template's current curriculum_version.
	var curriculumVersion int
	err = tx.QueryRow(r.Context(), `
		select curriculum_version from app.courses where id = $1 and deleted_at is null for share`, courseID).Scan(&curriculumVersion)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}

	var classID string
	err = tx.QueryRow(r.Context(), `
		insert into app.course_classes (course_id, schedule_type_id, teacher_id, name, starts_on, schedule, seats, status, curriculum_version)
		values ($1, $2, $3, $4, $5::date, $6::jsonb, $7, $8, $9)
		returning id`,
		courseID, schedTypeID, teacherID, in.Name, startsOn, string(schedJSON), in.Seats, in.Status, curriculumVersion).Scan(&classID)
	if err != nil {
		if isPGCode(err, "23503") {
			return httpx.BadRequest("scheduleTypeId or teacherId does not exist")
		}
		return err
	}
	if err := audit.Log(r.Context(), tx, p.AccountID, "training.class.create", "training:class:"+classID, map[string]any{
		"courseId":          courseID,
		"name":              in.Name,
		"scheduleTypeId":    schedTypeID,
		"teacherId":         teacherID,
		"startsOn":          startsOn,
		"schedule":          in.Schedule,
		"seats":             in.Seats,
		"status":            in.Status,
		"curriculumVersion": curriculumVersion,
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}

	cl, err := m.queryClassByID(r.Context(), classID)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, cl)
}

func (m *Module) adminPatchClass(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Name           *string        `json:"name"`
		ScheduleTypeID *string        `json:"scheduleTypeId"`
		TeacherID      *string        `json:"teacherId"`
		StartsOn       *string        `json:"startsOn"`
		Schedule       map[string]any `json:"schedule"`
		Seats          *int           `json:"seats"`
		Status         *string        `json:"status"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var courseID string
	var cur classAuditSnapshot
	err = tx.QueryRow(r.Context(), `
		select course_id, name, schedule_type_id, teacher_id, to_char(starts_on, 'YYYY-MM-DD'), schedule, seats, status
		from app.course_classes where id = $1 and deleted_at is null for update`, classID).
		Scan(&courseID, &cur.Name, &cur.ScheduleTypeID, &cur.TeacherID, &cur.StartsOn, &cur.Schedule, &cur.Seats, &cur.Status)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if cur.Schedule == nil {
		cur.Schedule = map[string]any{}
	}
	before := cur

	if in.Name != nil {
		n := clipText(*in.Name, 200)
		if n == "" {
			return httpx.BadRequest("name cannot be empty")
		}
		cur.Name = n
	}
	if in.ScheduleTypeID != nil {
		if cur.ScheduleTypeID, err = parseOptionalUUID(in.ScheduleTypeID, "scheduleTypeId"); err != nil {
			return err
		}
	}
	if in.TeacherID != nil {
		if cur.TeacherID, err = parseOptionalUUID(in.TeacherID, "teacherId"); err != nil {
			return err
		}
	}
	if in.StartsOn != nil {
		if cur.StartsOn, err = parseOptionalDate(in.StartsOn, "startsOn"); err != nil {
			return err
		}
	}
	if in.Schedule != nil {
		cur.Schedule = in.Schedule
	}
	if in.Seats != nil {
		if *in.Seats < 1 {
			return httpx.BadRequest("seats must be at least 1")
		}
		cur.Seats = in.Seats
	}
	if in.Status != nil {
		if !validClassStatus(*in.Status) {
			return httpx.BadRequest("invalid class status")
		}
		cur.Status = *in.Status
	}

	schedJSON, err := json.Marshal(cur.Schedule)
	if err != nil {
		return httpx.BadRequest("invalid schedule")
	}

	_, err = tx.Exec(r.Context(), `
		update app.course_classes
		set name = $2, schedule_type_id = $3, teacher_id = $4, starts_on = $5::date,
		    schedule = $6::jsonb, seats = $7, status = $8
		where id = $1 and deleted_at is null`,
		classID, cur.Name, cur.ScheduleTypeID, cur.TeacherID, cur.StartsOn, string(schedJSON), cur.Seats, cur.Status)
	if err != nil {
		if isPGCode(err, "23503") {
			return httpx.BadRequest("scheduleTypeId or teacherId does not exist")
		}
		return err
	}
	if err := audit.Log(r.Context(), tx, p.AccountID, "training.class.update", "training:class:"+classID, map[string]any{
		"courseId": courseID,
		"before":   before,
		"after":    cur,
	}); err != nil {
		return err
	}

	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	cl, err := m.queryClassByID(r.Context(), classID)
	if err != nil {
		return err
	}
	return httpx.OK(w, cl)
}

func (m *Module) queryClassByID(ctx context.Context, classID string) (TrainingClass, error) {
	var cl TrainingClass
	var stID, stCode, stLabel *string
	var stSoon *bool
	err := m.d.DB.QueryRow(ctx, `
		select cc.id, cc.course_id, cc.name, to_char(cc.starts_on, 'YYYY-MM-DD'),
		       cc.schedule, st.id, st.code, st.label, st.coming_soon, cc.seats,
		       (select count(*) from app.enrollments e
		        where e.class_id = cc.id and e.status in ('pending', 'active')) as seats_taken,
		       cc.status, cc.curriculum_version, cc.teacher_id, t.full_name
		from app.course_classes cc
		left join app.training_schedule_types st on st.id = cc.schedule_type_id and st.deleted_at is null
		left join app.teachers t on t.id = cc.teacher_id and t.deleted_at is null
		where cc.id = $1 and cc.deleted_at is null`, classID).
		Scan(&cl.ID, &cl.CourseID, &cl.Name, &cl.StartsOn, &cl.Schedule,
			&stID, &stCode, &stLabel, &stSoon, &cl.Seats, &cl.SeatsTaken, &cl.Status, &cl.CurriculumVersion, &cl.TeacherID, &cl.TeacherName)
	if cl.Schedule == nil {
		cl.Schedule = map[string]any{}
	}
	cl.ScheduleType = buildScheduleTypeRef(stID, stCode, stLabel, stSoon)
	return cl, err
}

/* ───────────── Admin: Class Enrollments & Exam Grading ───────────── */

func (m *Module) adminListClassEnrollments(w http.ResponseWriter, r *http.Request) error {
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var exists bool
	if err := m.d.DB.QueryRow(r.Context(), `
		select exists (select 1 from app.course_classes where id = $1 and deleted_at is null)`, classID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return httpx.ErrNotFound
	}

	rows, err := m.d.DB.Query(r.Context(), `
		select s.account_id, trim(s.first_name || ' ' || s.last_name), s.bitrix_contact_id,
		       e.status, e.exam_result, e.last_completed_step_id, e.paid_at, e.contract_signed_at, e.created_at
		from app.enrollments e
		join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
		join app.students s on s.account_id = e.student_id
		where e.class_id = $1
		order by case e.status
		           when 'active' then 0
		           when 'pending' then 1
		           when 'paused' then 2
		           when 'completed' then 3
		           when 'failed' then 4
		           else 5
		         end, e.created_at asc`, classID)
	if err != nil {
		return err
	}
	defer rows.Close()

	items := []TrainingEnrollmentItem{}
	for rows.Next() {
		var it TrainingEnrollmentItem
		if err := rows.Scan(&it.AccountID, &it.FullName, &it.BitrixContactID, &it.Status,
			&it.ExamResult, &it.LastCompletedStepID, &it.PaidAt, &it.ContractSignedAt, &it.EnrolledAt); err != nil {
			return err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items})
}

func (m *Module) adminPatchEnrollment(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	studentID, err := parseUUIDParam(r, "studentId")
	if err != nil {
		return err
	}

	var in struct {
		Status         *string `json:"status"`
		ExamResult     *string `json:"examResult"`
		MarkPaid       *bool   `json:"markPaid"`
		MarkContracted *bool   `json:"markContracted"`
		Note           *string `json:"note"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Status == nil && in.ExamResult == nil && in.MarkPaid == nil && in.MarkContracted == nil && in.Note == nil {
		return httpx.BadRequest("at least one field is required")
	}
	if in.ExamResult != nil {
		er := strings.TrimSpace(*in.ExamResult)
		if er != "passed" && er != "failed" {
			return httpx.BadRequest("examResult must be passed or failed")
		}
		in.ExamResult = &er
		if in.Status != nil {
			want := "completed"
			if er == "failed" {
				want = "failed"
			}
			if *in.Status != want {
				return httpx.BadRequest("status conflicts with examResult")
			}
		}
	} else if in.Status != nil {
		switch *in.Status {
		case "active", "paused", "withdrawn", "rejected", "cancelled":
		case "completed", "failed":
			return httpx.BadRequest("submit examResult (passed or failed) to record final exam outcome")
		default:
			return httpx.BadRequest("invalid enrollment status")
		}
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	// Consistent global lock hierarchy: students -> course_classes -> enrollments.
	var studentLocked bool
	if err := tx.QueryRow(r.Context(), `
		select true from app.students where account_id = $1 for update`, studentID).Scan(&studentLocked); err != nil && !db.IsNoRows(err) {
		return err
	}

	var (
		curStatus         string
		curStepID         *string
		courseID          string
		curriculumVersion int
		nextCourseID      *string
		seats             *int
	)
	err = tx.QueryRow(r.Context(), `
		select cc.course_id, cc.curriculum_version, c.next_course_id, cc.seats
		from app.course_classes cc
		join app.courses c on c.id = cc.course_id
		where cc.id = $1 and cc.deleted_at is null
		for update of cc`, classID).Scan(&courseID, &curriculumVersion, &nextCourseID, &seats)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	err = tx.QueryRow(r.Context(), `
		select status, last_completed_step_id
		from app.enrollments
		where class_id = $1 and student_id = $2
		for update`, classID, studentID).Scan(&curStatus, &curStepID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}

	var noteArg *string
	if in.Note != nil {
		clipped := clipText(*in.Note, 500)
		noteArg = &clipped
	}

	if in.ExamResult != nil {
		if curStatus != "active" && curStatus != "completed" && curStatus != "failed" {
			return httpx.NewError(http.StatusConflict, "enrollment_not_active", "only active enrollments can be graded")
		}
		if *in.ExamResult == "passed" {
			var finalStepID *string
			if err := tx.QueryRow(r.Context(), `
				select id from app.curriculum_steps
				where course_id = $1 and curriculum_version = $2
				order by step_order desc limit 1`, courseID, curriculumVersion).Scan(&finalStepID); err != nil && !db.IsNoRows(err) {
				return err
			}
			if _, err := tx.Exec(r.Context(), `
				update app.enrollments
				set status = 'completed', exam_result = 'passed', exam_graded_at = now(), exam_graded_by = $3,
				    last_completed_step_id = coalesce($4, last_completed_step_id),
				    note = coalesce($5, note)
				where class_id = $1 and student_id = $2`, classID, studentID, p.AccountID, finalStepID, noteArg); err != nil {
				return err
			}
			if _, err := tx.Exec(r.Context(), `
				insert into app.student_progress (student_id, course_id, last_completed_step_id, status, updated_by)
				values ($1, $2, $3, 'completed', $4)
				on conflict (student_id, course_id) do update
				  set last_completed_step_id = coalesce(excluded.last_completed_step_id, app.student_progress.last_completed_step_id),
				      status = 'completed',
				      updated_by = excluded.updated_by`, studentID, courseID, finalStepID, p.AccountID); err != nil {
				return err
			}
			// Unlock next level dynamically without auto-enrolling (student chooses to pay & sign next contract).
			if _, err := tx.Exec(r.Context(), `
				update app.students
				set eligible_course_id = $2,
				    eligibility_source = 'exam_passed',
				    eligibility_updated_at = now()
				where account_id = $1`, studentID, nextCourseID); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(r.Context(), `
				update app.enrollments
				set status = 'failed', exam_result = 'failed', exam_graded_at = now(), exam_graded_by = $3,
				    note = coalesce($4, note)
				where class_id = $1 and student_id = $2`, classID, studentID, p.AccountID, noteArg); err != nil {
				return err
			}
			if _, err := tx.Exec(r.Context(), `
				update app.students
				set eligible_course_id = $2,
				    eligibility_source = 'repeat_required',
				    eligibility_updated_at = now()
				where account_id = $1`, studentID, courseID); err != nil {
				return err
			}
		}
	} else {
		newStatus := curStatus
		if in.Status != nil {
			newStatus = *in.Status
		}
		if newStatus == "active" && curStatus != "active" {
			if curStatus != "pending" && curStatus != "paused" {
				return httpx.NewError(http.StatusConflict, "invalid_transition", "only pending or paused enrollments can be activated")
			}
			var hasOtherActive bool
			if err := tx.QueryRow(r.Context(), `
				select exists (
					select 1 from app.enrollments e
					join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
					where e.student_id = $1 and e.class_id <> $2 and e.status = 'active'
				)`, studentID, classID).Scan(&hasOtherActive); err != nil {
				return err
			}
			if hasOtherActive {
				return httpx.NewError(http.StatusConflict, "active_enrollment_exists", "student already has an active enrollment in another class")
			}
			if curStatus == "paused" && seats != nil {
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
		}

		stampPaid := (in.MarkPaid != nil && *in.MarkPaid) || (in.Status != nil && *in.Status == "active" && (in.MarkPaid == nil || *in.MarkPaid))
		stampContract := (in.MarkContracted != nil && *in.MarkContracted) || (in.Status != nil && *in.Status == "active" && (in.MarkContracted == nil || *in.MarkContracted))

		if _, err := tx.Exec(r.Context(), `
			update app.enrollments
			set status = $3,
			    paid_at = case when $4 then coalesce(paid_at, now()) else paid_at end,
			    contract_signed_at = case when $5 then coalesce(contract_signed_at, now()) else contract_signed_at end,
			    note = coalesce($6, note)
			where class_id = $1 and student_id = $2`,
			classID, studentID, newStatus, stampPaid, stampContract, noteArg); err != nil {
			return err
		}
		if newStatus == "active" {
			if _, err := tx.Exec(r.Context(), `
				insert into app.student_progress (student_id, course_id, last_completed_step_id, status, updated_by)
				values ($1, $2, $3, 'in_progress', $4)
				on conflict (student_id, course_id) do update
				  set last_completed_step_id = case when app.student_progress.status = 'completed'
				                                    then app.student_progress.last_completed_step_id
				                                    else excluded.last_completed_step_id end,
				      status = case when app.student_progress.status = 'completed' then 'completed' else 'in_progress' end,
				      updated_by = excluded.updated_by`, studentID, courseID, curStepID, p.AccountID); err != nil {
				return err
			}
		}
	}

	out, err := queryEnrollmentItem(r.Context(), tx, classID, studentID)
	if err != nil {
		return err
	}

	auditTarget := "training:enrollment:" + classID + ":" + studentID
	if in.ExamResult != nil {
		eligibleCourseID := nextCourseID
		if *in.ExamResult == "failed" {
			eligibleCourseID = &courseID
		}
		if err := audit.Log(r.Context(), tx, p.AccountID, "training.enrollment.grade", auditTarget, map[string]any{
			"classId":          classID,
			"studentId":        studentID,
			"beforeStatus":     curStatus,
			"status":           out.Status,
			"examResult":       *in.ExamResult,
			"eligibleCourseId": eligibleCourseID,
		}); err != nil {
			return err
		}
	} else {
		if err := audit.Log(r.Context(), tx, p.AccountID, "training.enrollment.update", auditTarget, map[string]any{
			"classId":      classID,
			"studentId":    studentID,
			"beforeStatus": curStatus,
			"status":       out.Status,
			"paid":         out.PaidAt != nil,
			"contracted":   out.ContractSignedAt != nil,
		}); err != nil {
			return err
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.OK(w, out)
}

func (m *Module) adminPatchStudentProgress(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	studentID, err := parseUUIDParam(r, "studentId")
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
		enrollStat        string
		beforeStepID      *string
	)
	err = tx.QueryRow(r.Context(), `
		select cc.course_id, cc.curriculum_version, e.status, e.last_completed_step_id
		from app.enrollments e
		join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
		where e.class_id = $1 and e.student_id = $2
		for update of e`, classID, studentID).Scan(&courseID, &curriculumVersion, &enrollStat, &beforeStepID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if enrollStat != "active" && enrollStat != "paused" {
		return httpx.NewError(http.StatusConflict, "enrollment_not_active", "only active or paused enrollments can update chapter progress")
	}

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

	if _, err := tx.Exec(r.Context(), `
		update app.enrollments set last_completed_step_id = $3 where class_id = $1 and student_id = $2`,
		classID, studentID, stepID); err != nil {
		return err
	}

	nextStatus := "not_started"
	if stepID != nil {
		nextStatus = "in_progress"
	}

	// Only sync app.student_progress when the student does not have a different active cohort in this course,
	// and never downgrade an already-completed course record.
	var hasOtherActiveSameCourse bool
	if err := tx.QueryRow(r.Context(), `
		select exists (
			select 1 from app.enrollments e
			join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
			where e.student_id = $1 and cc.course_id = $2 and e.class_id <> $3 and e.status = 'active'
		)`, studentID, courseID, classID).Scan(&hasOtherActiveSameCourse); err != nil {
		return err
	}
	outStatus := nextStatus
	if !hasOtherActiveSameCourse {
		if err := tx.QueryRow(r.Context(), `
			insert into app.student_progress (student_id, course_id, last_completed_step_id, status, updated_by)
			values ($1, $2, $3, $4, $5)
			on conflict (student_id, course_id) do update
			  set last_completed_step_id = case when app.student_progress.status = 'completed'
			                                    then app.student_progress.last_completed_step_id
			                                    else excluded.last_completed_step_id end,
			      status = case when app.student_progress.status = 'completed' then 'completed' else excluded.status end,
			      updated_by = excluded.updated_by
			returning status`,
			studentID, courseID, stepID, nextStatus, p.AccountID).Scan(&outStatus); err != nil {
			return err
		}
	}
	if err := audit.Log(r.Context(), tx, p.AccountID, "training.progress.update", "training:progress:"+classID+":"+studentID, map[string]any{
		"classId":                   classID,
		"courseId":                  courseID,
		"studentId":                 studentID,
		"beforeLastCompletedStepId": beforeStepID,
		"lastCompletedStepId":       stepID,
		"status":                    outStatus,
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{
		"studentId":           studentID,
		"courseId":            courseID,
		"lastCompletedStepId": stepID,
		"status":              outStatus,
	})
}

/* ───────────── Admin: Daily Class Attendance (unified with app.class_sessions + app.attendance_records) ───────────── */

func parseAttendanceDay(raw string) (string, time.Time, time.Time, error) {
	if raw == "" {
		raw = time.Now().In(ulatZone).Format("2006-01-02")
	}
	d, err := time.ParseInLocation("2006-01-02", raw, ulatZone)
	if err != nil {
		return "", time.Time{}, time.Time{}, httpx.BadRequest("date must be YYYY-MM-DD")
	}
	return raw, d.UTC(), d.AddDate(0, 0, 1).UTC(), nil
}

func (m *Module) adminGetClassAttendance(w http.ResponseWriter, r *http.Request) error {
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	dateStr, dayStart, dayEnd, err := parseAttendanceDay(strings.TrimSpace(r.URL.Query().Get("date")))
	if err != nil {
		return err
	}
	out, err := m.queryClassAttendanceDay(r.Context(), classID, dateStr, dayStart, dayEnd)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

func (m *Module) adminPutClassAttendance(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Date  string `json:"date"`
		Marks []struct {
			AccountID string  `json:"accountId"`
			Mark      string  `json:"mark"`
			Reason    *string `json:"reason"`
		} `json:"marks"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	dateStr, dayStart, dayEnd, err := parseAttendanceDay(strings.TrimSpace(in.Date))
	if err != nil {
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

	// Lock the class row so concurrent daily attendance saves never create duplicate sessions for the same day.
	var (
		className string
		teacherID *string
	)
	err = tx.QueryRow(r.Context(), `
		select name, teacher_id from app.course_classes where id = $1 and deleted_at is null for update`, classID).
		Scan(&className, &teacherID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}

	if len(in.Marks) > 0 {
		var sessionID string
		err = tx.QueryRow(r.Context(), `
			select id from app.class_sessions
			where class_id = $1 and status <> 'cancelled' and starts_at >= $2 and starts_at < $3
			order by starts_at desc limit 1`, classID, dayStart, dayEnd).Scan(&sessionID)
		if db.IsNoRows(err) {
			resolvedTeacherID, err := m.resolveTeacherForSession(r.Context(), tx, teacherID, p.AccountID)
			if err != nil {
				return err
			}
			startsAt := dayStart.Add(9 * time.Hour)
			endsAt := dayStart.Add(11 * time.Hour)
			if err := tx.QueryRow(r.Context(), `
				insert into app.class_sessions (class_id, teacher_id, title, starts_at, ends_at, status)
				values ($1, $2, $3, $4, $5, 'completed')
				returning id`, classID, resolvedTeacherID, dateStr+" · "+className, startsAt, endsAt).Scan(&sessionID); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}

		// Load enrolled roster once instead of running one EXISTS query per student mark.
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
		if err := audit.Log(r.Context(), tx, p.AccountID, "training.attendance.save", "training:attendance:"+classID+":"+dateStr, map[string]any{
			"classId":   classID,
			"date":      dateStr,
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
	out, err := m.queryClassAttendanceDay(r.Context(), classID, dateStr, dayStart, dayEnd)
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

func (m *Module) resolveTeacherForSession(ctx context.Context, tx pgx.Tx, classTeacherID *string, staffAccountID string) (string, error) {
	if classTeacherID != nil && *classTeacherID != "" {
		return *classTeacherID, nil
	}
	var tid string
	err := tx.QueryRow(ctx, `select id from app.teachers where account_id = $1 and deleted_at is null`, staffAccountID).Scan(&tid)
	if err == nil {
		return tid, nil
	}
	if !db.IsNoRows(err) {
		return "", err
	}
	// Use staff display_name (never raw email) so internal addresses are never exposed to students.
	label := "Багш"
	_ = tx.QueryRow(ctx, `
		select coalesce(nullif(trim(display_name), ''), 'Багш')
		from app.staff_members where account_id = $1`, staffAccountID).Scan(&label)
	err = tx.QueryRow(ctx, `
		insert into app.teachers (account_id, full_name, status)
		values ($1, $2, 'active')
		on conflict (account_id) do update set deleted_at = null
		returning id`, staffAccountID, label).Scan(&tid)
	return tid, err
}

func (m *Module) queryClassAttendanceDay(ctx context.Context, classID, dateStr string, dayStart, dayEnd time.Time) (AttendanceDay, error) {
	var exists bool
	if err := m.d.DB.QueryRow(ctx, `
		select exists (select 1 from app.course_classes where id = $1 and deleted_at is null)`, classID).Scan(&exists); err != nil {
		return AttendanceDay{}, err
	}
	if !exists {
		return AttendanceDay{}, pgx.ErrNoRows
	}

	rows, err := m.d.DB.Query(ctx, `
		with day_session as (
			select id from app.class_sessions
			where class_id = $1 and status <> 'cancelled' and starts_at >= $2 and starts_at < $3
			order by starts_at desc
			limit 1
		),
		rates as (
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
		left join day_session ds on true
		left join app.attendance_records ar on ar.session_id = ds.id and ar.student_id = s.account_id
		left join rates r on r.student_id = s.account_id
		where e.class_id = $1
		  and (e.status = 'active' or ar.id is not null)
		order by full_name asc`, classID, dayStart, dayEnd)
	if err != nil {
		return AttendanceDay{}, err
	}
	defer rows.Close()

	items := []AttendanceDayItem{}
	for rows.Next() {
		var it AttendanceDayItem
		if err := rows.Scan(&it.AccountID, &it.FullName, &it.Mark, &it.Reason, &it.Rate); err != nil {
			return AttendanceDay{}, err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return AttendanceDay{}, err
	}
	return AttendanceDay{ClassID: classID, Date: dateStr, Items: items}, nil
}

/* ───────────── Admin: Placement Assessments ───────────── */

func (m *Module) adminListAssessments(w http.ResponseWriter, r *http.Request) error {
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	if statusFilter != "" {
		switch statusFilter {
		case "open", "requested", "scheduled", "completed", "cancelled":
		default:
			return httpx.BadRequest("status must be open, requested, scheduled, completed, or cancelled")
		}
	}

	rows, err := m.d.DB.Query(r.Context(), placementAssessmentSelect+`
		where ($1 = '' or ($1 = 'open' and pa.status in ('requested', 'scheduled')) or pa.status = $1)
		order by case pa.status when 'requested' then 0 when 'scheduled' then 1 when 'completed' then 2 else 3 end,
		         pa.created_at desc
		limit 200`, statusFilter)
	if err != nil {
		return err
	}
	defer rows.Close()

	items := []PlacementAssessment{}
	for rows.Next() {
		a, err := scanPlacementAssessment(rows)
		if err != nil {
			return err
		}
		items = append(items, a)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items})
}

func (m *Module) adminPatchAssessment(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	assessmentID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Status         string     `json:"status"`
		ScheduledAt    *time.Time `json:"scheduledAt"`
		TestURL        *string    `json:"testUrl"`
		PlacedCourseID *string    `json:"placedCourseId"`
		Note           *string    `json:"note"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Status = strings.TrimSpace(in.Status)
	auditAction, ok := assessmentAuditAction[in.Status]
	if !ok {
		return httpx.BadRequest("status must be scheduled, completed, or cancelled")
	}

	var testURLArg *string
	if in.TestURL != nil {
		t := clipText(*in.TestURL, 500)
		if t != "" && !validHTTPURL(t) {
			return httpx.BadRequest("testUrl must start with http:// or https://")
		}
		testURLArg = &t
	}

	var placedCourseID *string
	if in.Status == "completed" {
		placedCourseID, err = parseOptionalUUID(in.PlacedCourseID, "placedCourseId")
		if err != nil {
			return err
		}
		if placedCourseID == nil {
			return httpx.BadRequest("placedCourseId is required when completing an assessment")
		}
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var (
		studentID            string
		curStatus            string
		beforePlacedCourseID *string
	)
	err = tx.QueryRow(r.Context(), `
		select student_id, status, placed_course_id from app.placement_assessments where id = $1 for update`, assessmentID).
		Scan(&studentID, &curStatus, &beforePlacedCourseID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}

	if curStatus == "cancelled" {
		return httpx.NewError(http.StatusConflict, "assessment_closed", "cancelled assessments cannot be modified")
	}
	if curStatus == "completed" && in.Status != "completed" {
		return httpx.NewError(http.StatusConflict, "assessment_closed", "completed assessments cannot be reopened or cancelled")
	}

	var noteArg *string
	if in.Note != nil {
		n := clipText(*in.Note, 500)
		noteArg = &n
	}

	if in.Status == "completed" {
		var courseOK bool
		if err := tx.QueryRow(r.Context(), `
			select exists (select 1 from app.courses where id = $1 and active = true and deleted_at is null)`,
			*placedCourseID).Scan(&courseOK); err != nil {
			return err
		}
		if !courseOK {
			return httpx.BadRequest("placedCourseId must reference an active course")
		}
		if _, err := tx.Exec(r.Context(), `
			update app.placement_assessments
			set status = 'completed',
			    scheduled_at = coalesce($2, scheduled_at),
			    test_url = coalesce($3, test_url),
			    placed_course_id = $4,
			    evaluated_by = $5,
			    evaluated_at = now(),
			    note = coalesce($6, note)
			where id = $1`, assessmentID, in.ScheduledAt, testURLArg, *placedCourseID, p.AccountID, noteArg); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `
			update app.students
			set eligible_course_id = $2,
			    eligibility_source = 'assessment',
			    eligibility_updated_at = now()
			where account_id = $1`, studentID, *placedCourseID); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(r.Context(), `
			update app.placement_assessments
			set status = $2,
			    scheduled_at = coalesce($3, scheduled_at),
			    test_url = coalesce($4, test_url),
			    note = coalesce($5, note)
			where id = $1`, assessmentID, in.Status, in.ScheduledAt, testURLArg, noteArg); err != nil {
			return err
		}
	}

	out, err := scanPlacementAssessment(tx.QueryRow(r.Context(), placementAssessmentSelect+` where pa.id = $1`, assessmentID))
	if err != nil {
		return err
	}
	if err := audit.Log(r.Context(), tx, p.AccountID, auditAction, "training:assessment:"+assessmentID, map[string]any{
		"studentId":            studentID,
		"beforeStatus":         curStatus,
		"status":               out.Status,
		"scheduledAt":          out.ScheduledAt,
		"beforePlacedCourseId": beforePlacedCourseID,
		"placedCourseId":       out.PlacedCourseID,
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.OK(w, out)
}
