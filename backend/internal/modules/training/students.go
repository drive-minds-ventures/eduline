package training

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// trainingStudentScopeSQL restricts admin student reads to accounts that belong to training,
// keeping study-abroad-only (D2/D4) student PII out of /admin/v1/training.
const trainingStudentScopeSQL = `
	(
	  exists (select 1 from app.student_programs sp where sp.student_id = s.account_id and sp.group_id = 'academy')
	  or s.eligible_course_id is not null
	  or exists (select 1 from app.enrollments e where e.student_id = s.account_id)
	  or exists (select 1 from app.placement_assessments pa where pa.student_id = s.account_id)
	)`

func (m *Module) ensureTrainingStudent(ctx context.Context, studentID string) error {
	var ok bool
	if err := m.d.DB.QueryRow(ctx, `
		select exists (
			select 1
			from app.students s
			join app.accounts a on a.id = s.account_id and a.deleted_at is null and a.kind = 'student'
			where s.account_id = $1 and s.deleted_at is null
			  and `+trainingStudentScopeSQL+`
		)`, studentID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return httpx.ErrNotFound
	}
	return nil
}

func (m *Module) adminGetTrainingStudent(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	studentID, err := parseUUIDParam(r, "studentId")
	if err != nil {
		return err
	}
	if err := m.ensureTrainingStudent(r.Context(), studentID); err != nil {
		return err
	}

	var out AdminTrainingStudentDetail
	var first, last string
	err = m.d.DB.QueryRow(r.Context(), `
		select s.account_id, s.first_name, s.last_name, s.training_status,
		       a.phone, a.email, s.bitrix_contact_id,
		       coalesce(
		         (select sp.bitrix_deal_id from app.student_programs sp where sp.student_id = s.account_id and sp.group_id = 'academy'),
		         case when s.group_id = 'academy' then s.bitrix_deal_id end
		       ) as academy_bitrix_deal_id,
		       `+studentGraduatedSQL+` as graduated,
		       ec.id, ec.level_code, ec.title, s.eligibility_source, s.eligibility_updated_at,
		       (ec.id is null and exists (
		           select 1 from app.placement_test_attempts pta
		           where pta.student_id = s.account_id
		             and pta.cleared_at is null
		             and (
		               pta.status = 'expired'
		               or (pta.status = 'in_progress' and pta.expires_at is not null and pta.expires_at + interval '30 seconds' < now())
		             )
		       )) as has_expired_attempt
		from app.students s
		join app.accounts a on a.id = s.account_id and a.deleted_at is null and a.kind = 'student'
		left join app.courses ec on ec.id = s.eligible_course_id and ec.active = true and ec.deleted_at is null
		where s.account_id = $1 and s.deleted_at is null`, studentID).
		Scan(&out.Profile.AccountID, &first, &last, &out.Profile.TrainingStatus,
			&out.Phone, &out.Email, &out.BitrixContactID, &out.AcademyBitrixDealID,
			&out.Graduated,
			&out.Eligibility.EligibleCourseID, &out.Eligibility.EligibleLevelCode, &out.Eligibility.EligibleCourseTitle,
			&out.Eligibility.Source, &out.Eligibility.UpdatedAt, &out.HasExpiredPlacementAttempt)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	out.Profile.FullName = strings.TrimSpace(first + " " + last)

	latestAssessment, err := m.queryLatestAssessment(r.Context(), studentID)
	if err != nil {
		return err
	}
	out.LatestAssessment = latestAssessment

	enrollments, err := m.queryAdminStudentEnrollments(r.Context(), p, studentID)
	if err != nil {
		return err
	}
	out.Enrollments = enrollments

	progress, err := m.queryStudentProgress(r.Context(), studentID)
	if err != nil {
		return err
	}
	out.Progress = progress

	summary, err := m.queryAttendanceSummary(r.Context(), studentID, "")
	if err != nil {
		return err
	}
	out.AttendanceSummary = summary

	return httpx.OK(w, out)
}

func (m *Module) queryAdminStudentEnrollments(ctx context.Context, p auth.Principal, studentID string) ([]AdminStudentEnrollment, error) {
	rows, err := m.d.DB.Query(ctx, `
		select cc.id, cc.name, cc.status, to_char(cc.starts_on, 'YYYY-MM-DD'),
		       c.id, c.title, c.level_code, t.full_name,
		       cc.schedule, st.id, st.code, st.label, st.coming_soon,
		       e.status, e.paid_at, `+paymentReportedSQL+`, e.contract_signed_at, `+contractStatusSQL+`,
		       e.exam_result, e.note, e.created_at,
		       cc.curriculum_version, e.last_completed_step_id,
		       cc.teacher_id, coalesce(t.account_id = $1::uuid, false) as owns_class,
		       `+enrollmentAttendanceRateSQL+`
		from app.enrollments e
		join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		left join app.training_schedule_types st on st.id = cc.schedule_type_id and st.deleted_at is null
		left join app.teachers t on t.id = cc.teacher_id and t.deleted_at is null
		where e.student_id = $2
		order by case e.status
		           when 'active' then 0
		           when 'pending' then 1
		           when 'paused' then 2
		           when 'failed' then 3
		           when 'completed' then 4
		           else 5
		         end, e.created_at desc`, p.AccountID, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []AdminStudentEnrollment{}
	for rows.Next() {
		var item AdminStudentEnrollment
		var stID, stCode, stLabel *string
		var stSoon *bool
		var teacherID *string
		var ownsClass bool
		if err := rows.Scan(
			&item.ClassID, &item.ClassName, &item.ClassStatus, &item.StartsOn,
			&item.CourseID, &item.CourseTitle, &item.LevelCode, &item.TeacherName,
			&item.Schedule, &stID, &stCode, &stLabel, &stSoon,
			&item.EnrollmentStatus, &item.PaidAt, &item.PaymentReportedAt, &item.ContractSignedAt, &item.ContractStatus,
			&item.ExamResult, &item.Note, &item.EnrolledAt,
			&item.CurriculumVersion, &item.LastCompletedStepID,
			&teacherID, &ownsClass, &item.AttendanceRate,
		); err != nil {
			return nil, err
		}
		if item.Schedule == nil {
			item.Schedule = map[string]any{}
		}
		item.ScheduleType = buildScheduleTypeRef(stID, stCode, stLabel, stSoon)
		item.CanOperate = callerCanOperateClass(ctx, p, teacherID, ownsClass)
		out = append(out, item)
	}
	return out, rows.Err()
}

func (m *Module) adminGetTrainingStudentAttendance(w http.ResponseWriter, r *http.Request) error {
	studentID, err := parseUUIDParam(r, "studentId")
	if err != nil {
		return err
	}
	classID := strings.TrimSpace(r.URL.Query().Get("classId"))
	if classID != "" {
		if _, err := uuid.Parse(classID); err != nil {
			return httpx.BadRequest("invalid classId")
		}
	}
	if err := m.ensureTrainingStudent(r.Context(), studentID); err != nil {
		return err
	}
	return m.serveStudentAttendanceFiltered(w, r, studentID, classID)
}

func decodeEligibilityBody(r *http.Request) (courseID *string, note string, err error) {
	var raw map[string]json.RawMessage
	if err := httpx.Decode(r, &raw); err != nil {
		return nil, "", err
	}
	for k := range raw {
		if k != "courseId" && k != "note" {
			return nil, "", httpx.BadRequest("unknown field: " + k)
		}
	}
	courseRaw, hasKey := raw["courseId"]
	if !hasKey {
		return nil, "", httpx.BadRequest("courseId is required (uuid or null)")
	}
	if trimmed := strings.TrimSpace(string(courseRaw)); trimmed != "null" {
		var s string
		if err := json.Unmarshal(courseRaw, &s); err != nil {
			return nil, "", httpx.BadRequest("courseId must be a uuid or null")
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return nil, "", httpx.BadRequest("courseId must be a valid uuid or null")
		}
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, "", httpx.BadRequest("courseId must be a valid uuid or null")
		}
		canon := id.String()
		courseID = &canon
	}
	if noteRaw, ok := raw["note"]; ok && strings.TrimSpace(string(noteRaw)) != "null" {
		var n string
		if err := json.Unmarshal(noteRaw, &n); err != nil {
			return nil, "", httpx.BadRequest("note must be a string")
		}
		note = clipText(n, 500)
	}
	return courseID, note, nil
}

// applyEligibilityTx validates the two-tier teacher rule, auto-completes any open
// placement assessments, and updates app.students eligibility inside tx.
func applyEligibilityTx(
	ctx context.Context,
	tx pgx.Tx,
	actorAccountID string,
	canMoveFreely bool,
	studentID string,
	targetCourseID string,
	beforeCourseID *string,
	beforeSource *string,
	note string,
	teacherConflictErr error,
) (*string, error) {
	if !canMoveFreely {
		if beforeCourseID != nil {
			return nil, teacherConflictErr
		}
		settled, err := placementSettled(ctx, tx, studentID, beforeSource)
		if err != nil {
			return nil, err
		}
		if settled {
			return nil, httpx.ErrForbidden
		}
	}

	var completedAssessmentID *string
	var aid string
	err := tx.QueryRow(ctx, `
		update app.placement_assessments
		set status = 'completed',
		    placed_course_id = $2,
		    evaluated_by = $3,
		    evaluated_at = now(),
		    note = case when $4 <> '' then $4 else note end
		where student_id = $1 and status in ('requested', 'scheduled')
		returning id`, studentID, targetCourseID, actorAccountID, note).Scan(&aid)
	if err == nil {
		completedAssessmentID = &aid
	} else if !db.IsNoRows(err) {
		return nil, err
	}

	nextSource := "staff_override"
	if !canMoveFreely && completedAssessmentID != nil {
		nextSource = "assessment"
	}
	if _, err := tx.Exec(ctx, `
		update app.students
		set eligible_course_id = $2,
		    eligibility_source = $3,
		    eligibility_updated_at = now()
		where account_id = $1`, studentID, targetCourseID, nextSource); err != nil {
		return nil, err
	}
	if err := expireOpenPlacementAttemptsTx(ctx, tx, studentID); err != nil {
		return nil, err
	}
	return completedAssessmentID, nil
}

// adminSetStudentEligibility enforces the two-tier level rule:
//   - Admins and surgalt managers can move any training student freely to any active level (or clear with null).
//   - Surgalt teachers can only set the initial level of an unplaced student (eligible_course_id IS NULL and not settled).
//
// Open placement requests are auto-completed on non-null moves.
func (m *Module) adminSetStudentEligibility(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	canMoveFreely := staffAccessFrom(r.Context()).canManageCatalog()
	studentID, err := parseUUIDParam(r, "studentId")
	if err != nil {
		return err
	}
	courseID, note, err := decodeEligibilityBody(r)
	if err != nil {
		return err
	}
	if !canMoveFreely && courseID == nil {
		return httpx.ErrForbidden
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var (
		beforeCourseID *string
		beforeSource   *string
	)
	err = tx.QueryRow(r.Context(), `
		select s.eligible_course_id, s.eligibility_source
		from app.students s
		join app.accounts a on a.id = s.account_id and a.deleted_at is null and a.kind = 'student'
		where s.account_id = $1 and s.deleted_at is null
		  and `+trainingStudentScopeSQL+`
		for update of s`, studentID).Scan(&beforeCourseID, &beforeSource)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}

	var completedAssessmentID *string
	if courseID != nil {
		var courseOK bool
		if err := tx.QueryRow(r.Context(), `
			select exists (select 1 from app.courses where id = $1 and active = true and deleted_at is null)`,
			*courseID).Scan(&courseOK); err != nil {
			return err
		}
		if !courseOK {
			return httpx.BadRequest("courseId must reference an active course")
		}
		completedAssessmentID, err = applyEligibilityTx(
			r.Context(), tx, p.AccountID, canMoveFreely, studentID, *courseID,
			beforeCourseID, beforeSource, note, httpx.ErrForbidden,
		)
		if err != nil {
			return err
		}
		if err := ensureAcademyProgramTx(r.Context(), tx, studentID); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(r.Context(), `
			update app.students
			set eligible_course_id = null,
			    eligibility_source = null,
			    eligibility_updated_at = now()
			where account_id = $1`, studentID); err != nil {
			return err
		}
		if err := clearPlacementAttemptsTx(r.Context(), tx, studentID); err != nil {
			return err
		}
	}

	var out TrainingEligibility
	if err := tx.QueryRow(r.Context(), `
		select ec.id, ec.level_code, ec.title, s.eligibility_source, s.eligibility_updated_at
		from app.students s
		left join app.courses ec on ec.id = s.eligible_course_id and ec.active = true and ec.deleted_at is null
		where s.account_id = $1`, studentID).
		Scan(&out.EligibleCourseID, &out.EligibleLevelCode, &out.EligibleCourseTitle, &out.Source, &out.UpdatedAt); err != nil {
		return err
	}

	mode := "initial_placement"
	if canMoveFreely {
		mode = "admin_override"
	}
	if err := audit.Log(r.Context(), tx, p.AccountID, "training.student.eligibility.update", "training:student:"+studentID, map[string]any{
		"beforeCourseId":        beforeCourseID,
		"beforeSource":          beforeSource,
		"afterCourseId":         courseID,
		"note":                  note,
		"completedAssessmentId": completedAssessmentID,
		"mode":                  mode,
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.OK(w, out)
}
