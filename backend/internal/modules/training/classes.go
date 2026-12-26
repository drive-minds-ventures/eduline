package training

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type classAuditSnapshot struct {
	Name           string         `json:"name"`
	ScheduleTypeID *string        `json:"scheduleTypeId"`
	TeacherID      *string        `json:"teacherId"`
	StartsOn       *string        `json:"startsOn"`
	Schedule       map[string]any `json:"schedule"`
	Seats          *int           `json:"seats"`
	MonthlyFee     *int           `json:"monthlyFee"`
	Status         string         `json:"status"`
}

// validFee: a class's monthly fee in tögrög. The upper limit catches a slip of the finger before a contract names it.
func validFee(v int) bool { return v >= 1_000 && v <= 100_000_000 }

var errMonthlyFee = httpx.BadRequest("monthlyFee must be between 1000 and 100000000")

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

/* ───────────── Admin: Flat Class Instances & Pinned Class Detail ───────────── */

const adminClassSelect = `
	select cc.id, cc.course_id, cc.name, to_char(cc.starts_on, 'YYYY-MM-DD'),
	       cc.schedule, st.id, st.code, st.label, st.coming_soon, cc.seats,
	       (select count(*) from app.enrollments e
	        where e.class_id = cc.id and (e.status in ('pending', 'active') or ` + stoppedSQL + `)) as seats_taken,
	       cc.status, cc.curriculum_version, cc.teacher_id, t.full_name,
	       c.title, c.level_code, cc.monthly_fee,
	       (select count(*) from app.class_sessions cs
	        where cs.class_id = cc.id and cs.status <> 'cancelled') as session_count,
	       (select count(*) from app.class_sessions cs
	        where cs.class_id = cc.id and cs.status in ('scheduled', 'in_progress') and cs.ends_at >= now()) as upcoming_session_count,
	       (select count(*) from app.enrollments e
	        where e.class_id = cc.id and e.status = 'pending') as pending_count,
	       (select count(*) from app.class_sessions cs
	        where cs.class_id = cc.id
	          and cc.status in ('in_progress', 'completed')
	          and cs.status <> 'cancelled'
	          and cs.ends_at < now()
	          and ` + classHasMarkableStudentsSQL + `
	          and not exists (select 1 from app.attendance_records ar where ar.session_id = cs.id)) as unmarked_session_count,
	       coalesce(t.account_id = $1::uuid and t.status = 'active', false) as is_mine,
	       coalesce(t.account_id = $1::uuid, false) as owns_class
	from app.course_classes cc
	join app.courses c on c.id = cc.course_id and c.deleted_at is null
	left join app.training_schedule_types st on st.id = cc.schedule_type_id and st.deleted_at is null
	left join app.teachers t on t.id = cc.teacher_id and t.deleted_at is null`

func scanAdminClassRow(ctx context.Context, r rowScanner, p auth.Principal) (AdminTrainingClass, error) {
	var cl AdminTrainingClass
	var stID, stCode, stLabel *string
	var stSoon *bool
	var ownsClass bool
	err := r.Scan(
		&cl.ID, &cl.CourseID, &cl.Name, &cl.StartsOn, &cl.Schedule,
		&stID, &stCode, &stLabel, &stSoon, &cl.Seats, &cl.SeatsTaken,
		&cl.Status, &cl.CurriculumVersion, &cl.TeacherID, &cl.TeacherName,
		&cl.CourseTitle, &cl.LevelCode, &cl.MonthlyFee, &cl.SessionCount, &cl.UpcomingSessionCount,
		&cl.PendingCount, &cl.UnmarkedSessionCount, &cl.IsMine, &ownsClass,
	)
	if cl.Schedule == nil {
		cl.Schedule = map[string]any{}
	}
	cl.ScheduleType = buildScheduleTypeRef(stID, stCode, stLabel, stSoon)
	cl.CanOperate = callerCanOperateClass(ctx, p, cl.TeacherID, ownsClass)
	return cl, err
}

func (m *Module) adminListClasses(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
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
		  and ($2 = '' or cc.course_id = nullif($2, '')::uuid)
		  and ($3 = '' or cc.status = $3)
		  and ($4 = '' or cc.teacher_id = nullif($4, '')::uuid)
		order by case cc.status
		           when 'in_progress' then 0
		           when 'open' then 1
		           when 'full' then 2
		           when 'completed' then 3
		           else 4
		         end, c.sort_order asc, cc.starts_on nulls last, cc.name asc
		limit 200`,
		p.AccountID, courseID, status, teacherID)
	if err != nil {
		return err
	}
	defer rows.Close()

	items := []AdminTrainingClass{}
	for rows.Next() {
		cl, err := scanAdminClassRow(r.Context(), rows, p)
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
	p := auth.MustFrom(r.Context())
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	cl, err := scanAdminClassRow(r.Context(), m.d.DB.QueryRow(r.Context(), adminClassSelect+`
		where cc.id = $2 and cc.deleted_at is null`, p.AccountID, classID), p)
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
		MonthlyFee     *int           `json:"monthlyFee"`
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
	if in.MonthlyFee != nil && !validFee(*in.MonthlyFee) {
		return errMonthlyFee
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
		insert into app.course_classes (course_id, schedule_type_id, teacher_id, name, starts_on, schedule, seats, status, curriculum_version, monthly_fee)
		values ($1, $2, $3, $4, $5::date, $6::jsonb, $7, $8, $9, $10)
		returning id`,
		courseID, schedTypeID, teacherID, in.Name, startsOn, string(schedJSON), in.Seats, in.Status, curriculumVersion, in.MonthlyFee).Scan(&classID)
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
		"monthlyFee":        in.MonthlyFee,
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
		MonthlyFee     *int           `json:"monthlyFee"`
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
		select cc.course_id, cc.name, cc.schedule_type_id, cc.teacher_id, to_char(cc.starts_on, 'YYYY-MM-DD'), cc.schedule, cc.seats, cc.monthly_fee, cc.status
		from app.course_classes cc
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cc.id = $1 and cc.deleted_at is null for update of cc`, classID).
		Scan(&courseID, &cur.Name, &cur.ScheduleTypeID, &cur.TeacherID, &cur.StartsOn, &cur.Schedule, &cur.Seats, &cur.MonthlyFee, &cur.Status)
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
		var taken int
		if err := tx.QueryRow(r.Context(), `
			select count(*) from app.enrollments e where class_id = $1 and (status in ('pending', 'active') or `+stoppedSQL+`)`, classID).Scan(&taken); err != nil {
			return err
		}
		if *in.Seats < taken {
			return httpx.NewError(http.StatusConflict, "seats_below_taken", "seats cannot be fewer than the students already in the class")
		}
		cur.Seats = in.Seats
	}
	if in.MonthlyFee != nil {
		if !validFee(*in.MonthlyFee) {
			return errMonthlyFee
		}
		cur.MonthlyFee = in.MonthlyFee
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
		    schedule = $6::jsonb, seats = $7, status = $8, monthly_fee = $9
		where id = $1 and deleted_at is null`,
		classID, cur.Name, cur.ScheduleTypeID, cur.TeacherID, cur.StartsOn, string(schedJSON), cur.Seats, cur.Status, cur.MonthlyFee)
	if err != nil {
		if isPGCode(err, "23503") {
			return httpx.BadRequest("scheduleTypeId or teacherId does not exist")
		}
		return err
	}
	if before.StartsOn != nil && cur.StartsOn != nil && *before.StartsOn != *cur.StartsOn {
		if err := m.moveFirstPayments(r.Context(), tx, classID, *before.StartsOn, *cur.StartsOn); err != nil {
			return err
		}
	}
	// A cancelled class ends its enrollments: requests are cancelled and students are withdrawn, so they can join
	// another class. A completed class only drops the requests that never started; active students stay for grading.
	var closed int64
	if cur.Status != before.Status && (cur.Status == "cancelled" || cur.Status == "completed") {
		tag, err := tx.Exec(r.Context(), `
			update app.enrollments
			set status = case when status = 'pending' then 'cancelled' else 'withdrawn' end,
			    contract_signed_at = case when status = 'pending' then null else contract_signed_at end,
			    updated_at = now()
			where class_id = $1 and (status = 'pending' or ($2 and status in ('active', 'paused')))`,
			classID, cur.Status == "cancelled")
		if err != nil {
			return err
		}
		closed = tag.RowsAffected()
		if closed > 0 {
			type voidedRow struct {
				id, studentID string
			}
			vRows, err := tx.Query(r.Context(), `
				update app.student_contracts sc
				set voided_at = now(), voided_by = $2
				from app.enrollments e
				where sc.training_class_id = $1
				  and sc.student_id = e.student_id
				  and sc.voided_at is null
				  and e.class_id = $1
				  and e.status = 'cancelled'
				returning sc.id, sc.student_id`, classID, p.AccountID)
			if err != nil {
				return err
			}
			var voided []voidedRow
			for vRows.Next() {
				var vr voidedRow
				if err := vRows.Scan(&vr.id, &vr.studentID); err != nil {
					vRows.Close()
					return err
				}
				voided = append(voided, vr)
			}
			if err := vRows.Err(); err != nil {
				vRows.Close()
				return err
			}
			vRows.Close()
			for _, vr := range voided {
				if err := audit.Log(r.Context(), tx, p.AccountID, "contract.void", vr.id, map[string]any{
					"student": vr.studentID,
					"classId": classID,
					"reason":  "class_" + cur.Status,
				}); err != nil {
					return err
				}
			}
		}
	}
	if err := audit.Log(r.Context(), tx, p.AccountID, "training.class.update", "training:class:"+classID, map[string]any{
		"courseId":          courseID,
		"before":            before,
		"after":             cur,
		"closedEnrollments": closed,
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
		        where e.class_id = cc.id and (e.status in ('pending', 'active') or `+stoppedSQL+`)) as seats_taken,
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
