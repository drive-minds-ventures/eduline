package training

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

func (m *Module) queryScheduleTypes(ctx context.Context, activeOnly bool) ([]TrainingScheduleType, error) {
	rows, err := m.d.DB.Query(ctx, `
		select id, code, label, description, sort_order, active, coming_soon, bitrix_option_id
		from app.training_schedule_types
		where deleted_at is null
		  and ($1 = false or active = true)
		order by sort_order asc, label asc`, activeOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []TrainingScheduleType{}
	for rows.Next() {
		var it TrainingScheduleType
		if err := rows.Scan(&it.ID, &it.Code, &it.Label, &it.Description, &it.SortOrder, &it.Active, &it.ComingSoon, &it.BitrixOptionID); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

const courseAccessStateSQL = `
	case
	  when nullif($2, '') is null then null
	  when exists (
	    select 1 from app.enrollments e
	    join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
	    where cc.course_id = c.id and e.student_id = nullif($2, '')::uuid and e.status in ('active', 'pending', 'paused')
	  ) then 'enrolled'
	  when exists (
	    select 1 from app.students s
	    where s.account_id = nullif($2, '')::uuid and s.deleted_at is null and s.eligible_course_id = c.id
	  ) then 'eligible'
	  when exists (
	    select 1 from app.enrollments e
	    join app.course_classes cc on cc.id = e.class_id
	    where cc.course_id = c.id and e.student_id = nullif($2, '')::uuid and e.status = 'completed'
	  ) or exists (
	    select 1 from app.student_progress sp
	    where sp.course_id = c.id and sp.student_id = nullif($2, '')::uuid and sp.status = 'completed'
	  ) then 'completed'
	  else 'locked'
	end`

func (m *Module) queryCourses(ctx context.Context, activeOnly bool, studentID string) ([]TrainingCourse, error) {
	rows, err := m.d.DB.Query(ctx, `
		select c.id, c.level_code, c.title, c.sort_order, c.next_course_id, c.bitrix_option_id,
		       c.description, c.mode, c.active, c.curriculum_version,
		       (select count(*) from app.curriculum_steps cs
		        where cs.course_id = c.id and cs.curriculum_version = c.curriculum_version) as step_count,
		       (select count(*) from app.course_classes cc
		        where cc.course_id = c.id and cc.deleted_at is null and cc.status = 'open') as open_class_count,
		       `+courseAccessStateSQL+` as access_state
		from app.courses c
		where c.deleted_at is null
		  and ($1 = false or c.active = true)
		order by c.sort_order asc, c.title asc`, activeOnly, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []TrainingCourse{}
	for rows.Next() {
		var it TrainingCourse
		if err := rows.Scan(&it.ID, &it.LevelCode, &it.Title, &it.SortOrder, &it.NextCourseID,
			&it.BitrixOptionID, &it.Description, &it.Mode, &it.Active, &it.CurriculumVersion,
			&it.StepCount, &it.OpenClassCount, &it.AccessState); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func (m *Module) queryCourseDetail(ctx context.Context, courseID, studentID string, activeOnly bool) (TrainingCourseDetail, error) {
	var d TrainingCourseDetail
	err := m.d.DB.QueryRow(ctx, `
		select c.id, c.level_code, c.title, c.sort_order, c.next_course_id, c.description, c.mode,
		       c.curriculum_version, `+courseAccessStateSQL+` as access_state
		from app.courses c
		where c.id = $1 and c.deleted_at is null and ($3 = false or c.active = true)`, courseID, studentID, activeOnly).
		Scan(&d.ID, &d.LevelCode, &d.Title, &d.SortOrder, &d.NextCourseID, &d.Description, &d.Mode,
			&d.CurriculumVersion, &d.AccessState)
	if err != nil {
		return d, err
	}

	steps, err := queryStepsForVersion(ctx, m.d.DB, courseID, d.CurriculumVersion)
	if err != nil {
		return d, err
	}
	d.Steps = steps

	classRows, err := m.d.DB.Query(ctx, `
		select cc.id, cc.course_id, cc.name, to_char(cc.starts_on, 'YYYY-MM-DD'),
		       cc.schedule, st.id, st.code, st.label, st.coming_soon, cc.seats,
		       (select count(*) from app.enrollments e
		        where e.class_id = cc.id and (e.status in ('pending', 'active') or `+stoppedSQL+`)) as seats_taken,
		       cc.status, cc.curriculum_version, cc.teacher_id, t.full_name,
		       (select e.status from app.enrollments e
		        where e.class_id = cc.id and e.student_id = nullif($2, '')::uuid) as enrollment_status
		from app.course_classes cc
		left join app.training_schedule_types st on st.id = cc.schedule_type_id and st.deleted_at is null
		left join app.teachers t on t.id = cc.teacher_id and t.deleted_at is null
		where cc.course_id = $1 and cc.deleted_at is null and ($3 = false or cc.status <> 'cancelled')
		order by coalesce(st.sort_order, 999), cc.starts_on nulls last, cc.name`, courseID, studentID, activeOnly)
	if err != nil {
		return d, err
	}
	defer classRows.Close()

	d.Classes = []TrainingClass{}
	for classRows.Next() {
		var cl TrainingClass
		var stID, stCode, stLabel *string
		var stSoon *bool
		if err := classRows.Scan(&cl.ID, &cl.CourseID, &cl.Name, &cl.StartsOn, &cl.Schedule,
			&stID, &stCode, &stLabel, &stSoon, &cl.Seats,
			&cl.SeatsTaken, &cl.Status, &cl.CurriculumVersion, &cl.TeacherID, &cl.TeacherName, &cl.EnrollmentStatus); err != nil {
			return d, err
		}
		if cl.Schedule == nil {
			cl.Schedule = map[string]any{}
		}
		cl.ScheduleType = buildScheduleTypeRef(stID, stCode, stLabel, stSoon)
		d.Classes = append(d.Classes, cl)
	}
	return d, classRows.Err()
}

func (m *Module) queryStudentMe(ctx context.Context, studentID string) (TrainingMe, error) {
	var out TrainingMe
	var first, last string
	err := m.d.DB.QueryRow(ctx, `
		select s.account_id, s.first_name, s.last_name, s.training_status,
		       ec.id, ec.level_code, ec.title, s.eligibility_source, s.eligibility_updated_at
		from app.students s
		join app.accounts a on a.id = s.account_id
		left join app.courses ec on ec.id = s.eligible_course_id and ec.active = true and ec.deleted_at is null
		where s.account_id = $1 and s.deleted_at is null and a.deleted_at is null`, studentID).
		Scan(&out.Profile.AccountID, &first, &last, &out.Profile.TrainingStatus,
			&out.Eligibility.EligibleCourseID, &out.Eligibility.EligibleLevelCode, &out.Eligibility.EligibleCourseTitle,
			&out.Eligibility.Source, &out.Eligibility.UpdatedAt)
	if err != nil {
		return out, err
	}
	out.Profile.FullName = strings.TrimSpace(first + " " + last)

	latestAssessment, err := m.queryLatestAssessment(ctx, studentID)
	if err != nil {
		return out, err
	}
	out.LatestAssessment = latestAssessment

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

	summary, err := m.queryAttendanceSummary(ctx, studentID, "")
	if err != nil {
		return out, err
	}
	out.AttendanceSummary = summary
	return out, nil
}

const placementAssessmentSelect = `
	select pa.id, pa.student_id, trim(s.last_name || ' ' || s.first_name),
	       pa.format, pa.method, pa.attempt_id, pta.score, pta.max_score,
	       pa.status, pa.scheduled_at, pa.test_url,
	       pa.placed_course_id, pc.level_code, pc.title,
	       pa.evaluated_at, pa.note, pa.created_at
	from app.placement_assessments pa
	join app.students s on s.account_id = pa.student_id
	left join app.courses pc on pc.id = pa.placed_course_id
	left join app.placement_test_attempts pta on pta.id = pa.attempt_id`

func scanPlacementAssessment(r rowScanner) (PlacementAssessment, error) {
	var a PlacementAssessment
	err := r.Scan(&a.ID, &a.StudentID, &a.StudentName,
		&a.Format, &a.Method, &a.AttemptID, &a.Score, &a.MaxScore,
		&a.Status, &a.ScheduledAt, &a.TestURL, &a.PlacedCourseID, &a.PlacedLevelCode, &a.PlacedCourseTitle,
		&a.EvaluatedAt, &a.Note, &a.CreatedAt)
	return a, err
}

func (m *Module) queryLatestAssessment(ctx context.Context, studentID string) (*PlacementAssessment, error) {
	a, err := scanPlacementAssessment(m.d.DB.QueryRow(ctx, placementAssessmentSelect+`
		where pa.student_id = $1 and pa.status <> 'cancelled'
		order by case pa.status when 'scheduled' then 0 when 'requested' then 1 else 2 end, pa.created_at desc
		limit 1`, studentID))
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (m *Module) createPlacementAssessment(ctx context.Context, studentID, format, note string) (PlacementAssessment, error) {
	var tell func(pgx.Tx, string, string, *int, *int) error
	if m.tell != nil {
		tell = m.tell.PrepareTrainingActivity(ctx, studentID)
	}
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return PlacementAssessment{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var (
		trainingStatus    string
		eligibilitySource *string
	)
	err = tx.QueryRow(ctx, `
		select s.training_status, s.eligibility_source
		from app.students s
		join app.accounts a on a.id = s.account_id
		where s.account_id = $1 and s.deleted_at is null and a.deleted_at is null
		for update of s`, studentID).Scan(&trainingStatus, &eligibilitySource)
	if db.IsNoRows(err) {
		return PlacementAssessment{}, httpx.NewError(http.StatusConflict, "profile_required", "complete your student profile before requesting an assessment")
	}
	if err != nil {
		return PlacementAssessment{}, err
	}
	if trainingStatus == "withdrawn" {
		return PlacementAssessment{}, httpx.NewError(http.StatusConflict, "student_not_active", "withdrawn students cannot request assessments")
	}
	var inAcademy bool
	if err := tx.QueryRow(ctx, `
		select exists (select 1 from app.student_programs where student_id = $1 and group_id = 'academy' and status = 'active')`,
		studentID).Scan(&inAcademy); err != nil {
		return PlacementAssessment{}, err
	}
	if !inAcademy {
		return PlacementAssessment{}, httpx.NewError(http.StatusForbidden, "program_not_enrolled", "student is not enrolled in the training program")
	}
	if settled, err := placementSettled(ctx, tx, studentID, eligibilitySource); err != nil {
		return PlacementAssessment{}, err
	} else if settled {
		return PlacementAssessment{}, httpx.NewError(http.StatusConflict, "already_placed", "your level is already set by your class")
	}

	var id string
	err = tx.QueryRow(ctx, `
		insert into app.placement_assessments (student_id, format, status, note)
		values ($1, $2, 'requested', $3)
		returning id`, studentID, format, note).Scan(&id)
	if err != nil {
		if isPGCode(err, "23505") {
			return PlacementAssessment{}, httpx.NewError(http.StatusConflict, "assessment_already_open", "you already have an open placement assessment request")
		}
		return PlacementAssessment{}, err
	}

	out, err := scanPlacementAssessment(tx.QueryRow(ctx, placementAssessmentSelect+` where pa.id = $1`, id))
	if err != nil {
		return PlacementAssessment{}, err
	}
	if tell != nil {
		if err := tell(tx, "meeting", "", nil, nil); err != nil {
			return PlacementAssessment{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return PlacementAssessment{}, err
	}
	return out, nil
}

func (m *Module) cancelStudentAssessment(ctx context.Context, studentID, assessmentID string) error {
	var tell func(pgx.Tx, string, string, *int, *int) error
	if m.tell != nil {
		tell = m.tell.PrepareTrainingActivity(ctx, studentID)
	}
	var cancelled bool
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			update app.placement_assessments set status = 'cancelled', updated_at = now()
			where id = $1 and student_id = $2 and status in ('requested', 'scheduled')`, assessmentID, studentID)
		if err != nil {
			return err
		}
		cancelled = tag.RowsAffected() == 1
		if !cancelled || tell == nil {
			return nil
		}
		return tell(tx, "meeting_cancelled", "", nil, nil)
	}); err != nil {
		return err
	}
	if cancelled {
		return nil
	}
	var exists bool
	if err := m.d.DB.QueryRow(ctx, `
		select exists (select 1 from app.placement_assessments where id = $1 and student_id = $2)`, assessmentID, studentID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return httpx.ErrNotFound
	}
	return httpx.NewError(http.StatusConflict, "cannot_cancel", "only open assessments can be cancelled")
}

const paymentReportedSQL = `
	coalesce(
	  (select sc.payment_reported_at from app.student_contracts sc
	   where sc.student_id = e.student_id and sc.training_class_id = e.class_id and sc.voided_at is null),
	  case when e.status in ('active', 'paused') and e.contract_signed_at is not null then
	    (select sc.payment_reported_at
	     from app.student_contracts sc
	     join app.course_classes prev_cc on prev_cc.id = sc.training_class_id and prev_cc.deleted_at is null
	     join app.course_classes cur_cc on cur_cc.id = e.class_id and cur_cc.deleted_at is null
	     where sc.student_id = e.student_id
	       and prev_cc.course_id = cur_cc.course_id
	       and sc.voided_at is null
	       and sc.payment_reported_at is not null
	       and not exists (
	         select 1 from app.enrollments pe
	         where pe.class_id = sc.training_class_id
	           and pe.student_id = e.student_id
	           and pe.status in ('completed', 'failed')
	       )
	     order by sc.payment_reported_at desc
	     limit 1)
	  end
	)`

// studentGraduatedSQL distinguishes terminal graduates from students who passed a level whose next course is inactive.
// Requires aliases s (app.students) and ec (left join to active, non-deleted eligible app.courses).
const studentGraduatedSQL = `(
	s.training_status = 'completed'
	or (
	  not exists (
	    select 1 from app.enrollments oe
	    where oe.student_id = s.account_id and oe.status in ('active', 'pending', 'paused')
	  )
	  and ec.id is null
	  and s.eligibility_source = 'exam_passed'
	  and exists (
	    select 1 from app.enrollments ce
	    where ce.student_id = s.account_id and ce.status = 'completed'
	  )
	  and not exists (
	    select 1
	    from (
	      select c.next_course_id
	      from app.enrollments ce
	      join app.course_classes cc on cc.id = ce.class_id and cc.deleted_at is null
	      join app.courses c on c.id = cc.course_id and c.deleted_at is null
	      where ce.student_id = s.account_id and ce.status = 'completed'
	      order by coalesce(ce.exam_graded_at, ce.created_at) desc
	      limit 1
	    ) latest_pass
	    join app.courses nc on nc.id = latest_pass.next_course_id and nc.deleted_at is null
	  )
	)
)`

const contractStatusSQL = `
	case
	  when e.contract_signed_at is not null then 'signed'
	  when exists (
	    select 1
	    from app.student_contracts sc
	    join app.students st_age on st_age.account_id = sc.student_id
	    left join app.guardian_contract_signatures gcs on gcs.contract_id = sc.id
	    where sc.student_id = e.student_id
	      and sc.training_class_id = e.class_id
	      and sc.voided_at is null
	      and gcs.id is null
	      and st_age.birth_date is not null
	      and st_age.birth_date + interval '18 years' > (sc.signed_at at time zone 'UTC')
	  ) then 'pending_guardian'
	  else 'unsigned'
	end`

const enrolledClassSelect = `
	select cc.id, cc.name, cc.status, to_char(cc.starts_on, 'YYYY-MM-DD'),
	       c.id, c.title, c.level_code, t.full_name,
	       cc.schedule, st.id, st.code, st.label, st.coming_soon,
	       e.status, e.paid_at, e.contract_signed_at, ` + contractStatusSQL + `,
	       e.exam_result, e.note, e.created_at
	from app.enrollments e
	join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
	join app.courses c on c.id = cc.course_id and c.deleted_at is null
	left join app.training_schedule_types st on st.id = cc.schedule_type_id and st.deleted_at is null
	left join app.teachers t on t.id = cc.teacher_id and t.deleted_at is null`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanEnrolledClassRow(r rowScanner) (EnrolledClass, error) {
	var ec EnrolledClass
	var stID, stCode, stLabel *string
	var stSoon *bool
	err := r.Scan(&ec.ClassID, &ec.ClassName, &ec.ClassStatus, &ec.StartsOn,
		&ec.CourseID, &ec.CourseTitle, &ec.LevelCode,
		&ec.TeacherName, &ec.Schedule, &stID, &stCode, &stLabel, &stSoon,
		&ec.EnrollmentStatus, &ec.PaidAt, &ec.ContractSignedAt, &ec.ContractStatus,
		&ec.ExamResult, &ec.Note, &ec.EnrolledAt)
	if ec.Schedule == nil {
		ec.Schedule = map[string]any{}
	}
	ec.ScheduleType = buildScheduleTypeRef(stID, stCode, stLabel, stSoon)
	return ec, err
}

func (m *Module) queryStudentEnrollments(ctx context.Context, studentID string) ([]EnrolledClass, error) {
	rows, err := m.d.DB.Query(ctx, enrolledClassSelect+`
		where e.student_id = $1 and e.status in ('active', 'pending', 'paused', 'completed', 'failed')
		order by case e.status
		           when 'active' then 0
		           when 'pending' then 1
		           when 'paused' then 2
		           when 'failed' then 3
		           else 4
		         end, e.created_at desc`, studentID)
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
		join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null and cc.status <> 'cancelled'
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
	// Resolve each course's authoritative cohort (active -> paused -> completed -> failed) so ongoing students
	// always see the curriculum version pinned to their class rather than later template edits.
	rows, err := m.d.DB.Query(ctx, `
		with best_enroll as (
			select distinct on (cc.course_id)
			       cc.course_id, cc.curriculum_version, e.status as enroll_status, e.last_completed_step_id
			from app.enrollments e
			join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
			where e.student_id = $1 and e.status in ('active', 'paused', 'completed', 'failed')
			order by cc.course_id,
			         case e.status when 'active' then 0 when 'paused' then 1 when 'completed' then 2 else 3 end,
			         e.updated_at desc, e.created_at desc
		),
		resolved as (
			select sp.course_id, c.title, c.level_code, sp.updated_at, c.sort_order,
			       coalesce(be.curriculum_version, sps.curriculum_version, c.curriculum_version) as resolved_version,
			       case
			         when be.enroll_status in ('active', 'paused') and sp.status = 'completed' then
			           case when be.last_completed_step_id is not null then 'in_progress' else 'not_started' end
			         else sp.status
			       end as status,
			       case
			         when be.enroll_status in ('active', 'paused') and sp.status = 'completed' then be.last_completed_step_id
			         else coalesce(
			           be.last_completed_step_id,
			           case when sps.curriculum_version = coalesce(be.curriculum_version, sps.curriculum_version, c.curriculum_version)
			                then sp.last_completed_step_id end
			         )
			       end as effective_step_id
			from app.student_progress sp
			join app.courses c on c.id = sp.course_id and c.deleted_at is null
			left join best_enroll be on be.course_id = sp.course_id
			left join app.curriculum_steps sps on sps.id = sp.last_completed_step_id
			where sp.student_id = $1
		)
		select r.course_id, r.title, r.level_code, r.status,
		       r.effective_step_id, coalesce(ls.step_order, 0), r.resolved_version, r.updated_at
		from resolved r
		left join app.curriculum_steps ls on ls.id = r.effective_step_id
		order by case r.status when 'in_progress' then 0 when 'not_started' then 1 when 'completed' then 2 else 3 end,
		         r.sort_order desc, r.updated_at desc`, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type rowMeta struct {
		progress       CourseProgress
		completedOrder int
		version        int
	}
	var metas []rowMeta
	var courseIDs []string
	var versions []int
	for rows.Next() {
		var rm rowMeta
		if err := rows.Scan(&rm.progress.CourseID, &rm.progress.CourseTitle, &rm.progress.LevelCode,
			&rm.progress.Status, &rm.progress.LastCompletedStepID, &rm.completedOrder, &rm.version, &rm.progress.UpdatedAt); err != nil {
			return nil, err
		}
		rm.progress.Steps = []CurriculumStep{}
		metas = append(metas, rm)
		courseIDs = append(courseIDs, rm.progress.CourseID)
		versions = append(versions, rm.version)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(metas) == 0 {
		return []CourseProgress{}, nil
	}

	stepRows, err := m.d.DB.Query(ctx, `
		select cs.course_id, cs.id, cs.step_order, cs.title, cs.description
		from app.curriculum_steps cs
		join unnest($1::uuid[], $2::int[]) as v(course_id, curriculum_version)
		  on cs.course_id = v.course_id and cs.curriculum_version = v.curriculum_version
		order by cs.course_id, cs.step_order asc`, courseIDs, versions)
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

func (m *Module) queryAttendanceSummary(ctx context.Context, studentID, classID string) (AttendanceSummary, error) {
	var s AttendanceSummary
	err := m.d.DB.QueryRow(ctx, `
		select count(*) filter (where ar.status = 'present'),
		       count(*) filter (where ar.status = 'absent'),
		       count(*) filter (where ar.status = 'late'),
		       count(*) filter (where ar.status = 'excused'),
		       count(*)
		from app.attendance_records ar
		join app.class_sessions cs on cs.id = ar.session_id and cs.status <> 'cancelled'
		join app.course_classes cc on cc.id = cs.class_id and cc.deleted_at is null
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where ar.student_id = $1
		  and ($2 = '' or cs.class_id = nullif($2, '')::uuid)`, studentID, classID).
		Scan(&s.Present, &s.Absent, &s.Late, &s.Excused, &s.Total)
	return s, err
}

func (m *Module) queryStudentAttendance(ctx context.Context, studentID, classID, statusFilter string, limit int, cur *attendanceCursor) (TrainingAttendanceHistory, error) {
	summary, err := m.queryAttendanceSummary(ctx, studentID, classID)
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
		join app.class_sessions cs on cs.id = ar.session_id and cs.status <> 'cancelled'
		join app.course_classes cc on cc.id = cs.class_id and cc.deleted_at is null
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		join app.teachers t on t.id = cs.teacher_id
		where ar.student_id = $1
		  and ($2 = '' or cs.class_id = nullif($2, '')::uuid)
		  and ($3 = '' or ar.status = $3)
		  and ($4::timestamptz is null or (cs.starts_at, ar.id) < ($4::timestamptz, $5::uuid))
		order by cs.starts_at desc, ar.id desc
		limit $6`, studentID, classID, statusFilter, curTime, curID, limit+1)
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

	// Lock student row so eligibility and single-active-enrollment invariants stay race-free.
	var (
		trainingStatus   string
		eligibleCourseID *string
	)
	err = tx.QueryRow(ctx, `
		select s.training_status, ec.id
		from app.students s
		join app.accounts a on a.id = s.account_id
		left join app.courses ec on ec.id = s.eligible_course_id and ec.active = true and ec.deleted_at is null
		where s.account_id = $1 and s.deleted_at is null and a.deleted_at is null
		for update of s`, studentID).Scan(&trainingStatus, &eligibleCourseID)
	if db.IsNoRows(err) {
		return EnrolledClass{}, httpx.NewError(http.StatusConflict, "profile_required", "complete your student profile before enrolling")
	}
	if err != nil {
		return EnrolledClass{}, err
	}
	if trainingStatus == "withdrawn" {
		return EnrolledClass{}, httpx.NewError(http.StatusConflict, "student_not_active", "withdrawn students cannot enroll in classes")
	}
	var inAcademy bool
	if err := tx.QueryRow(ctx, `
		select exists (select 1 from app.student_programs where student_id = $1 and group_id = 'academy' and status = 'active')`,
		studentID).Scan(&inAcademy); err != nil {
		return EnrolledClass{}, err
	}
	if !inAcademy {
		return EnrolledClass{}, httpx.NewError(http.StatusForbidden, "program_not_enrolled", "student is not enrolled in the training program")
	}
	if eligibleCourseID == nil {
		return EnrolledClass{}, httpx.NewError(http.StatusForbidden, "assessment_required", "complete a placement assessment before enrolling in a class")
	}

	// Lock the class row to keep seat capacity checks race-free under concurrent enrollments.
	var (
		courseID    string
		classStatus string
		seats       *int
	)
	err = tx.QueryRow(ctx, `
		select cc.course_id, cc.status, cc.seats
		from app.course_classes cc
		join app.courses c on c.id = cc.course_id
		where cc.id = $1 and cc.deleted_at is null and c.active = true and c.deleted_at is null
		for update of cc`, classID).Scan(&courseID, &classStatus, &seats)
	if db.IsNoRows(err) {
		return EnrolledClass{}, httpx.ErrNotFound
	}
	if err != nil {
		return EnrolledClass{}, err
	}
	if courseID != *eligibleCourseID {
		return EnrolledClass{}, httpx.NewError(http.StatusForbidden, "level_not_eligible", "you are not eligible to enroll in this course level")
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

	if err := assertNoOtherOpenEnrollment(ctx, tx, studentID, []string{classID}); err != nil {
		return EnrolledClass{}, err
	}
	if err := assertSeatAvailable(ctx, tx, classID, seats); err != nil {
		return EnrolledClass{}, err
	}

	if _, err := tx.Exec(ctx, `
		insert into app.enrollments (class_id, student_id, status, note)
		values ($1, $2, 'pending', $3)
		on conflict (class_id, student_id) do update
		  set status = 'pending',
		      note = excluded.note,
		      last_completed_step_id = null,
		      exam_result = null,
		      exam_graded_at = null,
		      exam_graded_by = null,
		      paid_at = null,
		      contract_signed_at = null,
		      created_at = now(), -- a re-enrollment is a new enrollment: grading compares created_at
		      updated_at = now()`,
		classID, studentID, note); err != nil {
		return EnrolledClass{}, err
	}
	if err := m.carryPayment(ctx, tx, classID, studentID); err != nil {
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
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var (
		status string
		paidAt *time.Time
	)
	err = tx.QueryRow(ctx, `
		select status, paid_at from app.enrollments
		where class_id = $1 and student_id = $2
		for update`, classID, studentID).Scan(&status, &paidAt)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != "pending" || paidAt != nil {
		return httpx.NewError(http.StatusConflict, "cannot_cancel", "only unpaid pending enrollments can be cancelled")
	}
	if _, err := tx.Exec(ctx, `
		update app.enrollments
		set status = 'cancelled', contract_signed_at = null, updated_at = now()
		where class_id = $1 and student_id = $2`, classID, studentID); err != nil {
		return err
	}
	if err := voidPendingClassContract(ctx, tx, studentID, classID, studentID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func assertNoOtherOpenEnrollment(ctx context.Context, tx pgx.Tx, studentID string, excludeClassIDs []string) error {
	var hasOtherOpen bool
	if err := tx.QueryRow(ctx, `
		select exists (
			select 1 from app.enrollments e
			join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null and cc.status <> 'cancelled'
			where e.student_id = $1 and not (e.class_id = any($2::uuid[])) and e.status in ('active', 'pending', 'paused')
		)`, studentID, excludeClassIDs).Scan(&hasOtherOpen); err != nil {
		return err
	}
	if hasOtherOpen {
		return httpx.NewError(http.StatusConflict, "active_enrollment_exists", "student already has an active, pending, or paused enrollment in another class")
	}
	return nil
}

func assertSeatAvailable(ctx context.Context, tx pgx.Tx, classID string, seats *int) error {
	if seats == nil {
		return nil
	}
	var taken int
	if err := tx.QueryRow(ctx, `
		select count(*) from app.enrollments e
		where class_id = $1 and (status in ('pending', 'active') or `+stoppedSQL+`)`, classID).Scan(&taken); err != nil {
		return err
	}
	if taken >= *seats {
		return httpx.NewError(http.StatusConflict, "class_full", "no seats left in this class")
	}
	return nil
}

// syncStudentProgress upserts app.student_progress without downgrading an already-completed course.
func syncStudentProgress(ctx context.Context, tx pgx.Tx, studentID, courseID string, stepID *string, nextStatus, updatedBy string) (string, error) {
	var outStatus string
	err := tx.QueryRow(ctx, `
		insert into app.student_progress (student_id, course_id, last_completed_step_id, status, updated_by)
		values ($1, $2, $3, $4, $5)
		on conflict (student_id, course_id) do update
		  set last_completed_step_id = case when app.student_progress.status = 'completed'
		                                    then app.student_progress.last_completed_step_id
		                                    else excluded.last_completed_step_id end,
		      status = case when app.student_progress.status = 'completed' then 'completed' else excluded.status end,
		      updated_by = excluded.updated_by
		returning status`,
		studentID, courseID, stepID, nextStatus, updatedBy).Scan(&outStatus)
	return outStatus, err
}

// ensureAcademyProgramTx upserts an active 'academy' program row, clearing any stale deal when
// reactivating a non-active row, and enqueues a Bitrix link job if the deal is null.
func ensureAcademyProgramTx(ctx context.Context, tx pgx.Tx, studentID string) error {
	var needsLink bool
	if err := tx.QueryRow(ctx, `
		insert into app.student_programs (student_id, group_id, status) values ($1, 'academy', 'active')
		on conflict (student_id, group_id) do update
		  set status = 'active',
		      bitrix_deal_id = case when app.student_programs.status <> 'active' then null else app.student_programs.bitrix_deal_id end,
		      updated_at = now()
		returning (bitrix_deal_id is null)`, studentID).Scan(&needsLink); err != nil {
		return err
	}
	if needsLink {
		return jobs.EnqueueTx(ctx, tx, jobs.KindBitrixLink, map[string]string{"accountId": studentID, "group": "academy"})
	}
	return nil
}
