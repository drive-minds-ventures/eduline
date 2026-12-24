package training

import (
	"context"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type courseAuditSnapshot struct {
	LevelCode      *string `json:"levelCode"`
	Title          string  `json:"title"`
	SortOrder      int     `json:"sortOrder"`
	NextCourseID   *string `json:"nextCourseId"`
	BitrixOptionID *int64  `json:"bitrixOptionId"`
	Mode           *string `json:"mode"`
	Active         bool    `json:"active"`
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
func (m *Module) adminCreateCourse(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var in struct {
		LevelCode      *string `json:"levelCode"`
		Title          string  `json:"title"`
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
	if len(in.Steps) > 50 {
		return httpx.BadRequest("at most 50 curriculum steps are allowed")
	}
	if in.BitrixOptionID != nil && *in.BitrixOptionID <= 0 {
		in.BitrixOptionID = nil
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
		insert into app.courses (level_code, title, sort_order, next_course_id, bitrix_option_id, description, mode, active)
		values ($1, $2, $3, $4, $5, $6, $7, $8)
		returning id`,
		in.LevelCode, in.Title, in.SortOrder, nextCourseID, in.BitrixOptionID,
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
		select level_code, title, sort_order, next_course_id, bitrix_option_id, description, mode, active
		from app.courses where id = $1 and deleted_at is null for update`, courseID).
		Scan(&cur.LevelCode, &cur.Title, &cur.SortOrder, &cur.NextCourseID, &cur.BitrixOptionID, &description, &cur.Mode, &cur.Active)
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
				where course_id = $1 and deleted_at is null and status in ('open', 'full', 'in_progress')
			)`, courseID).Scan(&inUse); err != nil {
			return err
		}
		if inUse {
			return httpx.NewError(http.StatusConflict, "course_in_use", "close or complete open classes before archiving this course")
		}
		if inTest, err := courseInActivePlacementTest(r.Context(), tx, courseID); err != nil {
			return err
		} else if inTest {
			return httpx.NewError(http.StatusConflict, "course_in_placement_test", "update the placement test bands or beginner level before archiving this course")
		}
		if _, err := tx.Exec(r.Context(), `
			update app.courses set next_course_id = null where next_course_id = $1 and deleted_at is null`, courseID); err != nil {
			return err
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
		if !*in.Active && cur.Active {
			if inTest, err := courseInActivePlacementTest(r.Context(), tx, courseID); err != nil {
				return err
			} else if inTest {
				return httpx.NewError(http.StatusConflict, "course_in_placement_test", "update the placement test bands or beginner level before deactivating this course")
			}
		}
		cur.Active = *in.Active
	}

	_, err = tx.Exec(r.Context(), `
		update app.courses
		set level_code = $2, title = $3, sort_order = $4, next_course_id = $5,
		    bitrix_option_id = $6, description = $7, mode = $8, active = $9
		where id = $1 and deleted_at is null`,
		courseID, cur.LevelCode, cur.Title, cur.SortOrder, cur.NextCourseID,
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
		select c.id, c.level_code, c.title, c.sort_order, c.next_course_id, c.bitrix_option_id,
		       c.description, c.mode, c.active, c.curriculum_version,
		       (select count(*) from app.curriculum_steps cs
		        where cs.course_id = c.id and cs.curriculum_version = c.curriculum_version) as step_count,
		       (select count(*) from app.course_classes cc
		        where cc.course_id = c.id and cc.deleted_at is null and cc.status = 'open') as open_class_count
		from app.courses c
		where c.id = $1 and c.deleted_at is null`, courseID).
		Scan(&it.ID, &it.LevelCode, &it.Title, &it.SortOrder, &it.NextCourseID,
			&it.BitrixOptionID, &it.Description, &it.Mode, &it.Active, &it.CurriculumVersion, &it.StepCount, &it.OpenClassCount)
	return it, err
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
	if in.BitrixOptionID != nil && *in.BitrixOptionID <= 0 {
		in.BitrixOptionID = nil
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
