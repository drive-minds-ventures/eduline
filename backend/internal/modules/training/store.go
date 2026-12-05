package training

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

func (m *Module) queryCourses(ctx context.Context) ([]TrainingCourse, error) {
	rows, err := m.d.DB.Query(ctx, `
		select c.id, c.level_code, c.title, c.level, c.description, c.mode,
		       (select count(*) from app.curriculum_steps cs where cs.course_id = c.id) as step_count,
		       (select count(*) from app.course_classes cc
		        where cc.course_id = c.id and cc.deleted_at is null and cc.status = 'open') as open_class_count
		from app.courses c
		where c.active = true and c.deleted_at is null
		order by coalesce(c.level, 99), c.title`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []TrainingCourse{}
	for rows.Next() {
		var it TrainingCourse
		if err := rows.Scan(&it.ID, &it.LevelCode, &it.Title, &it.Level, &it.Description, &it.Mode, &it.StepCount, &it.OpenClassCount); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func (m *Module) queryCourseDetail(ctx context.Context, courseID, studentID string) (TrainingCourseDetail, error) {
	var d TrainingCourseDetail
	err := m.d.DB.QueryRow(ctx, `
		select id, level_code, title, level, description, mode
		from app.courses
		where id = $1 and active = true and deleted_at is null`, courseID).
		Scan(&d.ID, &d.LevelCode, &d.Title, &d.Level, &d.Description, &d.Mode)
	if err != nil {
		return d, err
	}

	stepRows, err := m.d.DB.Query(ctx, `
		select id, step_order, title, description
		from app.curriculum_steps
		where course_id = $1
		order by step_order asc`, courseID)
	if err != nil {
		return d, err
	}
	defer stepRows.Close()

	d.Steps = []CurriculumStep{}
	for stepRows.Next() {
		var s CurriculumStep
		if err := stepRows.Scan(&s.ID, &s.StepOrder, &s.Title, &s.Description); err != nil {
			return d, err
		}
		d.Steps = append(d.Steps, s)
	}
	if err := stepRows.Err(); err != nil {
		return d, err
	}

	classRows, err := m.d.DB.Query(ctx, `
		select cc.id, cc.course_id, cc.name, to_char(cc.starts_on, 'YYYY-MM-DD'),
		       cc.schedule, cc.seats,
		       (select count(*) from app.enrollments e
		        where e.class_id = cc.id and e.status in ('pending', 'active')) as seats_taken,
		       cc.status, t.full_name,
		       (select e.status from app.enrollments e
		        where e.class_id = cc.id and e.student_id = nullif($2, '')::uuid) as enrollment_status
		from app.course_classes cc
		left join app.teachers t on t.id = cc.teacher_id and t.deleted_at is null
		where cc.course_id = $1 and cc.deleted_at is null and cc.status <> 'cancelled'
		order by cc.starts_on nulls last, cc.name`, courseID, studentID)
	if err != nil {
		return d, err
	}
	defer classRows.Close()

	d.Classes = []TrainingClass{}
	for classRows.Next() {
		var cl TrainingClass
		if err := classRows.Scan(&cl.ID, &cl.CourseID, &cl.Name, &cl.StartsOn, &cl.Schedule, &cl.Seats,
			&cl.SeatsTaken, &cl.Status, &cl.TeacherName, &cl.EnrollmentStatus); err != nil {
			return d, err
		}
		if cl.Schedule == nil {
			cl.Schedule = map[string]any{}
		}
		d.Classes = append(d.Classes, cl)
	}
	return d, classRows.Err()
}

func (m *Module) queryStudentMe(ctx context.Context, studentID string) (TrainingMe, error) {
	var out TrainingMe
	var first, last string
	err := m.d.DB.QueryRow(ctx, `
		select s.account_id, s.first_name, s.last_name, s.training_status
		from app.students s
		join app.accounts a on a.id = s.account_id
		where s.account_id = $1 and s.deleted_at is null and a.deleted_at is null`, studentID).
		Scan(&out.Profile.AccountID, &first, &last, &out.Profile.TrainingStatus)
	if err != nil {
		return out, err
	}
	out.Profile.FullName = strings.TrimSpace(first + " " + last)

	enrollments, err := m.queryStudentEnrollments(ctx, studentID)
	if err != nil {
		return out, err
	}
	out.Enrollments = enrollments

	sessions, err := m.queryUpcomingSessions(ctx, studentID, 5)
	if err != nil {
		return out, err
	}
	out.UpcomingSessions = sessions

	progress, err := m.queryStudentProgress(ctx, studentID)
	if err != nil {
		return out, err
	}
	out.Progress = progress

	summary, err := m.queryAttendanceSummary(ctx, studentID)
	if err != nil {
		return out, err
	}
	out.AttendanceSummary = summary
	return out, nil
}

const enrolledClassSelect = `
	select cc.id, cc.name, c.id, c.title, c.level_code, t.full_name,
	       cc.schedule, e.status, e.note, e.created_at
	from app.enrollments e
	join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
	join app.courses c on c.id = cc.course_id and c.deleted_at is null
	left join app.teachers t on t.id = cc.teacher_id and t.deleted_at is null`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanEnrolledClassRow(r rowScanner) (EnrolledClass, error) {
	var ec EnrolledClass
	err := r.Scan(&ec.ClassID, &ec.ClassName, &ec.CourseID, &ec.CourseTitle, &ec.LevelCode,
		&ec.TeacherName, &ec.Schedule, &ec.EnrollmentStatus, &ec.Note, &ec.EnrolledAt)
	if ec.Schedule == nil {
		ec.Schedule = map[string]any{}
	}
	return ec, err
}

func (m *Module) queryStudentEnrollments(ctx context.Context, studentID string) ([]EnrolledClass, error) {
	rows, err := m.d.DB.Query(ctx, enrolledClassSelect+`
		where e.student_id = $1 and e.status in ('active', 'pending', 'paused')
		order by case e.status when 'active' then 0 when 'pending' then 1 else 2 end, e.created_at desc`, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []EnrolledClass{}
	for rows.Next() {
		ec, err := scanEnrolledClassRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ec)
	}
	return out, rows.Err()
}

func (m *Module) queryUpcomingSessions(ctx context.Context, studentID string, limit int) ([]UpcomingSession, error) {
	rows, err := m.d.DB.Query(ctx, `
		select cs.id, cc.id, cc.name, c.title, c.level_code,
		       cs.title, cs.starts_at, cs.ends_at, cs.location_or_link, cs.status, t.full_name
		from app.enrollments e
		join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		join app.class_sessions cs on cs.class_id = cc.id
		join app.teachers t on t.id = cs.teacher_id
		where e.student_id = $1
		  and e.status = 'active'
		  and cs.status in ('scheduled', 'in_progress')
		  and cs.ends_at >= now()
		order by cs.starts_at asc, cs.id asc
		limit $2`, studentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []UpcomingSession{}
	for rows.Next() {
		var s UpcomingSession
		if err := rows.Scan(&s.ID, &s.ClassID, &s.ClassName, &s.CourseTitle, &s.LevelCode,
			&s.Title, &s.StartsAt, &s.EndsAt, &s.LocationOrLink, &s.Status, &s.TeacherName); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (m *Module) queryStudentProgress(ctx context.Context, studentID string) ([]CourseProgress, error) {
	rows, err := m.d.DB.Query(ctx, `
		select sp.course_id, c.title, c.level_code, sp.status,
		       sp.last_completed_step_id, coalesce(ls.step_order, 0), sp.updated_at
		from app.student_progress sp
		join app.courses c on c.id = sp.course_id
		left join app.curriculum_steps ls on ls.id = sp.last_completed_step_id
		where sp.student_id = $1
		order by case sp.status when 'in_progress' then 0 when 'not_started' then 1 when 'completed' then 2 else 3 end,
		         sp.updated_at desc`, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type rowMeta struct {
		progress       CourseProgress
		completedOrder int
	}
	var metas []rowMeta
	var courseIDs []string
	for rows.Next() {
		var rm rowMeta
		if err := rows.Scan(&rm.progress.CourseID, &rm.progress.CourseTitle, &rm.progress.LevelCode,
			&rm.progress.Status, &rm.progress.LastCompletedStepID, &rm.completedOrder, &rm.progress.UpdatedAt); err != nil {
			return nil, err
		}
		rm.progress.Steps = []CurriculumStep{}
		metas = append(metas, rm)
		courseIDs = append(courseIDs, rm.progress.CourseID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(metas) == 0 {
		return []CourseProgress{}, nil
	}

	stepRows, err := m.d.DB.Query(ctx, `
		select course_id, id, step_order, title, description
		from app.curriculum_steps
		where course_id = any($1::uuid[])
		order by course_id, step_order asc`, courseIDs)
	if err != nil {
		return nil, err
	}
	defer stepRows.Close()

	byCourse := make(map[string][]CurriculumStep, len(metas))
	for stepRows.Next() {
		var cid string
		var st CurriculumStep
		if err := stepRows.Scan(&cid, &st.ID, &st.StepOrder, &st.Title, &st.Description); err != nil {
			return nil, err
		}
		byCourse[cid] = append(byCourse[cid], st)
	}
	if err := stepRows.Err(); err != nil {
		return nil, err
	}

	out := make([]CourseProgress, 0, len(metas))
	for _, rm := range metas {
		steps := byCourse[rm.progress.CourseID]
		completed := 0
		for i := range steps {
			if rm.completedOrder > 0 && steps[i].StepOrder <= rm.completedOrder {
				steps[i].Completed = true
				completed++
			}
		}
		if steps == nil {
			steps = []CurriculumStep{}
		}
		rm.progress.Steps = steps
		rm.progress.CompletedSteps = completed
		rm.progress.TotalSteps = len(steps)
		out = append(out, rm.progress)
	}
	return out, nil
}

func (m *Module) queryAttendanceSummary(ctx context.Context, studentID string) (AttendanceSummary, error) {
	var s AttendanceSummary
	err := m.d.DB.QueryRow(ctx, `
		select count(*) filter (where status = 'present'),
		       count(*) filter (where status = 'absent'),
		       count(*) filter (where status = 'late'),
		       count(*) filter (where status = 'excused'),
		       count(*)
		from app.attendance_records
		where student_id = $1`, studentID).
		Scan(&s.Present, &s.Absent, &s.Late, &s.Excused, &s.Total)
	return s, err
}

func (m *Module) queryStudentAttendance(ctx context.Context, studentID, statusFilter string, limit int, cur *attendanceCursor) (TrainingAttendanceHistory, error) {
	summary, err := m.queryAttendanceSummary(ctx, studentID)
	if err != nil {
		return TrainingAttendanceHistory{}, err
	}

	var curTime *time.Time
	var curID *string
	if cur != nil {
		t := cur.StartsAt
		id := cur.ID
		curTime = &t
		curID = &id
	}

	rows, err := m.d.DB.Query(ctx, `
		select ar.id, cs.id, cs.title, cc.name, c.title, t.full_name,
		       cs.starts_at, cs.ends_at, ar.status, ar.note, ar.updated_at
		from app.attendance_records ar
		join app.class_sessions cs on cs.id = ar.session_id
		join app.course_classes cc on cc.id = cs.class_id
		join app.courses c on c.id = cc.course_id
		join app.teachers t on t.id = cs.teacher_id
		where ar.student_id = $1
		  and ($2 = '' or ar.status = $2)
		  and ($3::timestamptz is null or (cs.starts_at, ar.id) < ($3::timestamptz, $4::uuid))
		order by cs.starts_at desc, ar.id desc
		limit $5`, studentID, statusFilter, curTime, curID, limit+1)
	if err != nil {
		return TrainingAttendanceHistory{}, err
	}
	defer rows.Close()

	items := []AttendanceRecord{}
	for rows.Next() {
		var rec AttendanceRecord
		if err := rows.Scan(&rec.ID, &rec.SessionID, &rec.SessionTitle, &rec.ClassName, &rec.CourseTitle,
			&rec.TeacherName, &rec.StartsAt, &rec.EndsAt, &rec.Status, &rec.Note, &rec.UpdatedAt); err != nil {
			return TrainingAttendanceHistory{}, err
		}
		items = append(items, rec)
	}
	if err := rows.Err(); err != nil {
		return TrainingAttendanceHistory{}, err
	}

	nextCursor := ""
	if len(items) > limit {
		items = items[:limit]
		last := items[len(items)-1]
		nextCursor = encodeAttendanceCursor(last.StartsAt, last.ID)
	}

	return TrainingAttendanceHistory{
		Summary:    summary,
		Items:      items,
		NextCursor: nextCursor,
	}, nil
}

func (m *Module) createPendingEnrollment(ctx context.Context, studentID, classID, note string) (EnrolledClass, error) {
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return EnrolledClass{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var trainingStatus string
	err = tx.QueryRow(ctx, `
		select s.training_status
		from app.students s
		join app.accounts a on a.id = s.account_id
		where s.account_id = $1 and s.deleted_at is null and a.deleted_at is null`, studentID).Scan(&trainingStatus)
	if db.IsNoRows(err) {
		return EnrolledClass{}, httpx.NewError(http.StatusConflict, "profile_required", "complete your student profile before enrolling")
	}
	if err != nil {
		return EnrolledClass{}, err
	}
	if trainingStatus == "withdrawn" {
		return EnrolledClass{}, httpx.NewError(http.StatusConflict, "student_not_active", "withdrawn students cannot enroll in classes")
	}

	// Lock the class row to keep seat capacity checks race-free under concurrent enrollments.
	var (
		classStatus string
		seats       *int
	)
	err = tx.QueryRow(ctx, `
		select cc.status, cc.seats
		from app.course_classes cc
		join app.courses c on c.id = cc.course_id
		where cc.id = $1 and cc.deleted_at is null and c.active = true and c.deleted_at is null
		for update of cc`, classID).Scan(&classStatus, &seats)
	if db.IsNoRows(err) {
		return EnrolledClass{}, httpx.ErrNotFound
	}
	if err != nil {
		return EnrolledClass{}, err
	}
	if classStatus != "open" {
		return EnrolledClass{}, httpx.NewError(http.StatusConflict, "class_not_open", "class is not accepting enrollments")
	}

	var existingStatus string
	err = tx.QueryRow(ctx, `
		select status from app.enrollments where class_id = $1 and student_id = $2`, classID, studentID).Scan(&existingStatus)
	if err != nil && !db.IsNoRows(err) {
		return EnrolledClass{}, err
	}
	if err == nil && existingStatus != "cancelled" && existingStatus != "rejected" {
		return EnrolledClass{}, httpx.NewError(http.StatusConflict, "already_enrolled", "already enrolled in this class")
	}

	if seats != nil {
		var taken int
		if err := tx.QueryRow(ctx, `
			select count(*) from app.enrollments
			where class_id = $1 and status in ('pending', 'active')`, classID).Scan(&taken); err != nil {
			return EnrolledClass{}, err
		}
		if taken >= *seats {
			return EnrolledClass{}, httpx.NewError(http.StatusConflict, "class_full", "no seats left in this class")
		}
	}

	if _, err := tx.Exec(ctx, `
		insert into app.enrollments (class_id, student_id, status, note)
		values ($1, $2, 'pending', $3)
		on conflict (class_id, student_id) do update
		  set status = 'pending', note = excluded.note, updated_at = now()`,
		classID, studentID, note); err != nil {
		return EnrolledClass{}, err
	}

	enrolled, err := scanEnrolledClassRow(tx.QueryRow(ctx, enrolledClassSelect+`
		where e.class_id = $1 and e.student_id = $2`, classID, studentID))
	if err != nil {
		return EnrolledClass{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return EnrolledClass{}, err
	}
	return enrolled, nil
}

func (m *Module) cancelPendingEnrollment(ctx context.Context, studentID, classID string) error {
	tag, err := m.d.DB.Exec(ctx, `
		update app.enrollments set status = 'cancelled', updated_at = now()
		where class_id = $1 and student_id = $2 and status = 'pending'`, classID, studentID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	var exists bool
	if err := m.d.DB.QueryRow(ctx, `
		select exists (select 1 from app.enrollments where class_id = $1 and student_id = $2)`, classID, studentID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return httpx.ErrNotFound
	}
	return httpx.NewError(http.StatusConflict, "cannot_cancel", "only pending enrollments can be cancelled")
}
