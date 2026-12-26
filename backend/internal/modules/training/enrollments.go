package training

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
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

const enrollmentAttendanceRateSQL = `
	(select count(*) filter (where ar.status in ('present', 'late'))::double precision / nullif(count(*), 0)
	 from app.attendance_records ar
	 join app.class_sessions cs on cs.id = ar.session_id and cs.status <> 'cancelled'
	 where cs.class_id = e.class_id and ar.student_id = e.student_id)`

func queryEnrollmentItem(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, classID, studentID string) (TrainingEnrollmentItem, error) {
	var out TrainingEnrollmentItem
	err := q.QueryRow(ctx, `
		select s.account_id, trim(s.last_name || ' ' || s.first_name), s.bitrix_contact_id,
		       e.status, e.exam_result, e.last_completed_step_id, e.paid_at, e.contract_signed_at, `+contractStatusSQL+`, `+paymentReportedSQL+`, `+enrollmentAttendanceRateSQL+`, e.created_at
		from app.enrollments e
		join app.students s on s.account_id = e.student_id
		where e.class_id = $1 and e.student_id = $2`, classID, studentID).
		Scan(&out.AccountID, &out.FullName, &out.BitrixContactID, &out.Status,
			&out.ExamResult, &out.LastCompletedStepID, &out.PaidAt, &out.ContractSignedAt, &out.ContractStatus, &out.PaymentReportedAt, &out.AttendanceRate, &out.EnrolledAt)
	return out, err
}
func validEnrollmentTransition(from, to string) bool {
	switch from {
	case "pending":
		return to == "active" || to == "rejected" || to == "cancelled"
	case "active":
		return to == "paused" || to == "withdrawn"
	case "paused":
		return to == "active" || to == "withdrawn"
	default:
		return false
	}
}

/* ───────────── Admin: Class Enrollments & Exam Grading ───────────── */

func (m *Module) adminListClassEnrollments(w http.ResponseWriter, r *http.Request) error {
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
		select s.account_id, trim(s.last_name || ' ' || s.first_name), s.bitrix_contact_id,
		       e.status, e.exam_result, e.last_completed_step_id, e.paid_at, e.contract_signed_at, `+contractStatusSQL+`, `+paymentReportedSQL+`, `+enrollmentAttendanceRateSQL+`, e.created_at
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
			&it.ExamResult, &it.LastCompletedStepID, &it.PaidAt, &it.ContractSignedAt, &it.ContractStatus, &it.PaymentReportedAt, &it.AttendanceRate, &it.EnrolledAt); err != nil {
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
	var (
		studentTrainingStatus string
		eligibleCourseID      *string
	)
	if err := tx.QueryRow(r.Context(), `
		select training_status, eligible_course_id from app.students where account_id = $1 for update`, studentID).
		Scan(&studentTrainingStatus, &eligibleCourseID); err != nil && !db.IsNoRows(err) {
		return err
	}

	var (
		curStatus         string
		curStepID         *string
		curCreatedAt      time.Time
		curPaidAt         *time.Time
		curSignedAt       *time.Time
		courseID          string
		curriculumVersion int
		nextCourseID      *string
		seats             *int
		classStatus       string
		classTeacherID    *string
	)
	err = tx.QueryRow(r.Context(), `
		select cc.course_id, cc.curriculum_version, nc.id, cc.seats, cc.status, cc.teacher_id
		from app.course_classes cc
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		left join app.courses nc on nc.id = c.next_course_id and nc.active = true and nc.deleted_at is null
		where cc.id = $1 and cc.deleted_at is null
		for update of cc`, classID).Scan(&courseID, &curriculumVersion, &nextCourseID, &seats, &classStatus, &classTeacherID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := ensureClassOperatorAccess(r.Context(), tx, p.AccountID, classTeacherID); err != nil {
		return err
	}
	err = tx.QueryRow(r.Context(), `
		select status, last_completed_step_id, created_at, paid_at, contract_signed_at
		from app.enrollments
		where class_id = $1 and student_id = $2
		for update`, classID, studentID).Scan(&curStatus, &curStepID, &curCreatedAt, &curPaidAt, &curSignedAt)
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

	// skipEligibilityUpdate: a grade corrected after the student moved on to another class leaves their level alone.
	skipEligibilityUpdate := false
	if in.ExamResult != nil {
		if curStatus != "active" && curStatus != "completed" && curStatus != "failed" {
			return httpx.NewError(http.StatusConflict, "enrollment_not_active", "only active enrollments can be graded")
		}
		if curStatus != "active" {
			if err := tx.QueryRow(r.Context(), `
				select exists (
					select 1 from app.enrollments e
					join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
					where e.student_id = $1 and e.class_id <> $2
					  and (e.status in ('active', 'pending', 'paused')
					       or (e.status in ('completed', 'failed') and e.created_at > $3))
				)`, studentID, classID, curCreatedAt).Scan(&skipEligibilityUpdate); err != nil {
				return err
			}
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
			if !skipEligibilityUpdate {
				// Unlock next level dynamically without auto-enrolling (student chooses to pay & sign next contract).
				if _, err := tx.Exec(r.Context(), `
					update app.students
					set eligible_course_id = $2,
					    eligibility_source = 'exam_passed',
					    eligibility_updated_at = now()
					where account_id = $1`, studentID, nextCourseID); err != nil {
					return err
				}
			}
		} else {
			if _, err := tx.Exec(r.Context(), `
				update app.enrollments
				set status = 'failed', exam_result = 'failed', exam_graded_at = now(), exam_graded_by = $3,
				    note = coalesce($4, note)
				where class_id = $1 and student_id = $2`, classID, studentID, p.AccountID, noteArg); err != nil {
				return err
			}
			if curStatus == "completed" {
				var otherCompleted bool
				if err := tx.QueryRow(r.Context(), `
					select exists (
						select 1 from app.enrollments e
						join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
						where e.student_id = $1 and cc.course_id = $2 and e.class_id <> $3 and e.status = 'completed'
					)`, studentID, courseID, classID).Scan(&otherCompleted); err != nil {
					return err
				}
				if !otherCompleted {
					reverted := "not_started"
					if curStepID != nil {
						reverted = "in_progress"
					}
					if _, err := tx.Exec(r.Context(), `
						update app.student_progress
						set status = $3, last_completed_step_id = $4, updated_by = $5
						where student_id = $1 and course_id = $2`, studentID, courseID, reverted, curStepID, p.AccountID); err != nil {
						return err
					}
				}
			}
			if !skipEligibilityUpdate {
				if _, err := tx.Exec(r.Context(), `
					update app.students
					set eligible_course_id = $2,
					    eligibility_source = 'repeat_required',
					    eligibility_updated_at = now()
					where account_id = $1`, studentID, courseID); err != nil {
					return err
				}
			}
		}
	} else {
		newStatus := curStatus
		if in.Status != nil {
			newStatus = *in.Status
		} else if curStatus == "pending" {
			willBePaid := curPaidAt != nil || (in.MarkPaid != nil && *in.MarkPaid)
			willBeContracted := curSignedAt != nil || (in.MarkContracted != nil && *in.MarkContracted)
			if ((in.MarkPaid != nil && *in.MarkPaid) || (in.MarkContracted != nil && *in.MarkContracted)) &&
				willBePaid && willBeContracted {
				newStatus = "active"
			}
		}
		if newStatus != curStatus && !validEnrollmentTransition(curStatus, newStatus) {
			return httpx.NewError(http.StatusConflict, "invalid_transition", "enrollment cannot transition from "+curStatus+" to "+newStatus)
		}
		if newStatus == "active" && curStatus == "paused" {
			// Stopped for a missing payment: that takes a decision with a reason (periods.go), not a plain resume.
			var stopped bool
			if err := tx.QueryRow(r.Context(), `select `+stoppedSQL+` from app.enrollments e where e.class_id = $1 and e.student_id = $2`, classID, studentID).Scan(&stopped); err != nil {
				return err
			}
			if stopped {
				return httpx.NewError(http.StatusConflict, "payment_decision_needed", "The student is stopped for a missing payment. Mark it paid, or decide with a reason.")
			}
		}
		if newStatus == "active" && curStatus != "active" {
			if studentTrainingStatus == "withdrawn" {
				return httpx.NewError(http.StatusConflict, "student_not_active", "withdrawn students cannot be activated")
			}
			if classStatus != "open" && classStatus != "in_progress" && classStatus != "full" {
				return httpx.NewError(http.StatusConflict, "class_not_open", "class is not accepting active enrollments")
			}
			// The student asked for this class at their level then; a placement or exam since may have changed it.
			if curStatus == "pending" && (eligibleCourseID == nil || *eligibleCourseID != courseID) {
				return httpx.NewError(http.StatusConflict, "level_not_eligible", "the student's level changed since they asked for this class")
			}
			if err := assertNoOtherOpenEnrollment(r.Context(), tx, studentID, []string{classID}); err != nil {
				return err
			}
			if curStatus == "paused" {
				if err := assertSeatAvailable(r.Context(), tx, classID, seats); err != nil {
					return err
				}
			}
		}

		// status: "active" is an honest override and never fabricates paid_at or contract_signed_at
		// unless markPaid / markContracted explicitly request it.
		stampPaid := in.MarkPaid != nil && *in.MarkPaid
		stampContract := in.MarkContracted != nil && *in.MarkContracted
		closingPending := curStatus == "pending" && (newStatus == "rejected" || newStatus == "cancelled")

		if _, err := tx.Exec(r.Context(), `
			update app.enrollments
			set status = $3,
			    paid_at = case when $4 then coalesce(paid_at, now()) else paid_at end,
			    contract_signed_at = case when $7 then null when $5 then coalesce(contract_signed_at, now()) else contract_signed_at end,
			    note = coalesce($6, note)
			where class_id = $1 and student_id = $2`,
			classID, studentID, newStatus, stampPaid, stampContract, noteArg, closingPending); err != nil {
			return err
		}
		if stampPaid && curPaidAt == nil && newStatus != "pending" {
			if err := m.settleFirst(r.Context(), tx, classID, studentID, p.AccountID); err != nil {
				return err
			}
		}
		if closingPending {
			if err := voidPendingClassContract(r.Context(), tx, studentID, classID, p.AccountID); err != nil {
				return err
			}
		}
		if newStatus == "active" {
			if _, err := syncStudentProgress(r.Context(), tx, studentID, courseID, curStepID, "in_progress", p.AccountID); err != nil {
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
		if out.Status != curStatus { // the same grade sent again is not news
			if err := m.notifyGraded(r.Context(), tx, studentID, courseID, *in.ExamResult == "passed", !skipEligibilityUpdate, nextCourseID); err != nil {
				return err
			}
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
		classTeacherID    *string
	)
	err = tx.QueryRow(r.Context(), `
		select cc.course_id, cc.curriculum_version, e.status, e.last_completed_step_id, cc.teacher_id
		from app.enrollments e
		join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where e.class_id = $1 and e.student_id = $2
		for update of e`, classID, studentID).Scan(&courseID, &curriculumVersion, &enrollStat, &beforeStepID, &classTeacherID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := ensureClassOperatorAccess(r.Context(), tx, p.AccountID, classTeacherID); err != nil {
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
		if outStatus, err = syncStudentProgress(r.Context(), tx, studentID, courseID, stepID, nextStatus, p.AccountID); err != nil {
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
	if enrollStat == "active" {
		if err := m.notifyExamNext(r.Context(), tx, classID, courseID, curriculumVersion, stepID, []string{studentID}); err != nil {
			return err
		}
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

/* ───────────── Admin: Student Picker, Direct Enroll, Transfer & Bulk Pacing ───────────── */

// listedStudentSQL: whom the academy's student list has (app.students s). The dashboard's search finds the same people (find.go).
const listedStudentSQL = `s.deleted_at is null
			  and s.training_status <> 'withdrawn'
			  and (
			    exists (select 1 from app.student_programs sp where sp.student_id = s.account_id and sp.group_id = 'academy' and sp.status = 'active')
			    or s.eligible_course_id is not null
			    or exists (select 1 from app.enrollments e where e.student_id = s.account_id)
			    or exists (select 1 from app.placement_assessments pa where pa.student_id = s.account_id)
			  )`

// isMyStudentExpr: in a class of the teacher whose account is $3.
const isMyStudentExpr = `exists (
		select 1 from app.enrollments e
		join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
		join app.teachers t on t.id = cc.teacher_id and t.deleted_at is null and t.status = 'active'
		where e.student_id = s.account_id
		  and t.account_id = $3::uuid
		  and e.status in ('active', 'pending', 'paused', 'completed', 'failed')
	)`

func (m *Module) adminListTrainingStudents(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	courseID := strings.TrimSpace(r.URL.Query().Get("courseId"))
	if courseID != "" {
		if _, err := uuid.Parse(courseID); err != nil {
			return httpx.BadRequest("invalid courseId")
		}
	}
	mineParam := strings.TrimSpace(r.URL.Query().Get("mine"))
	mineOnly := mineParam == "1" || strings.EqualFold(mineParam, "true")
	// Operating teachers querying the full levels list (no courseId picker) see their own class students + unplaced students.
	if courseID == "" && !staffAccessFrom(r.Context()).canViewAllStudents() {
		mineOnly = true
	}
	limit := 30
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		n, err := strconv.Atoi(rawLimit)
		if err != nil || n < 1 || n > 200 {
			return httpx.BadRequest("limit must be between 1 and 200")
		}
		limit = n
	}
	offset := 0
	if rawCursor := strings.TrimSpace(r.URL.Query().Get("cursor")); rawCursor != "" {
		decoded, err := base64.RawURLEncoding.DecodeString(rawCursor)
		if err != nil {
			return httpx.BadRequest("invalid cursor")
		}
		n, err := strconv.Atoi(string(decoded))
		if err != nil || n < 0 {
			return httpx.BadRequest("invalid cursor")
		}
		offset = n
	}
	like := ""
	if q != "" {
		like = "%" + escapeLike(strings.ToLower(q)) + "%"
	}

	orderSQL := `order by m.graduated asc, m.has_open_enrollment desc, (m.open_assessment_id is not null) desc, (m.eligible_course_id is not null) desc, m.full_name asc, m.account_id asc`
	if courseID != "" {
		orderSQL = `order by coalesce(m.eligible_course_id = nullif($2, '')::uuid, false) desc, m.has_open_enrollment asc, m.full_name asc, m.account_id asc`
	}

	rows, err := m.d.DB.Query(r.Context(), `
		with matched as (
			select s.account_id,
			       trim(s.last_name || ' ' || s.first_name) as full_name,
			       a.phone,
			       a.created_at as account_created_at,
			       (select sp.enrolled_at from app.student_programs sp where sp.student_id = s.account_id and sp.group_id = 'academy' limit 1) as academy_enrolled_at,
			       coalesce(
			         (select sp.bitrix_deal_id from app.student_programs sp where sp.student_id = s.account_id and sp.group_id = 'academy'),
			         case when s.group_id = 'academy' then s.bitrix_deal_id end
			       ) as academy_bitrix_deal_id,
			       s.training_status,
			       `+studentGraduatedSQL+` as graduated,
			       ec.id as eligible_course_id,
			       ec.level_code as eligible_level_code,
			       s.eligibility_source,
			       s.eligibility_updated_at,
			       oa.id as open_assessment_id,
			       oa.status as open_assessment_status,
			       oa.created_at as open_assessment_created_at,
			       (ec.id is null and exists (
			           select 1 from app.placement_test_attempts pta
			           where pta.student_id = s.account_id
			             and pta.cleared_at is null
			             and (
			               pta.status = 'expired'
			               or (pta.status = 'in_progress' and pta.expires_at is not null and pta.expires_at + interval '30 seconds' < now())
			             )
			       )) as has_expired_attempt,
			       (select count(*) from app.enrollments ce where ce.student_id = s.account_id and ce.status in ('completed', 'failed'))::int as completed_cycles,
			       `+isMyStudentExpr+` as is_my_student,
			       exists (select 1 from app.enrollments e where e.student_id = s.account_id and e.status in ('active', 'pending', 'paused')) as has_open_enrollment
			from app.students s
			join app.accounts a on a.id = s.account_id and a.deleted_at is null and a.kind = 'student'
			left join app.courses ec on ec.id = s.eligible_course_id and ec.active = true and ec.deleted_at is null
			left join lateral (
				select pa.id, pa.status, pa.created_at
				from app.placement_assessments pa
				where pa.student_id = s.account_id and pa.status in ('requested', 'scheduled')
				order by pa.created_at desc
				limit 1
			) oa on true
			where `+listedStudentSQL+`
			  and ($1 = '' or lower(trim(s.last_name || ' ' || s.first_name)) like $1 escape '\'
			               or lower(trim(s.first_name || ' ' || s.last_name)) like $1 escape '\'
			               or lower(coalesce(a.phone, '')) like $1 escape '\')
			  and (not $4 or ec.id is null or `+isMyStudentExpr+`)
		),
		limited as (
			select * from matched m
			`+orderSQL+`
			limit $5 offset $6
		)
		select m.account_id,
		       m.full_name,
		       m.phone,
		       m.training_status,
		       m.graduated,
		       m.eligible_course_id,
		       m.eligible_level_code,
		       m.eligibility_source,
		       ac.class_id,
		       ac.class_name,
		       ac.active_class_course_id,
		       ac.active_class_level_code,
		       ac.enrollment_status,
		       ac.paid_at,
		       ac.payment_reported_at,
		       ac.contract_status,
		       ac.enrolled_at,
		       case
		         when ac.class_id is not null then
		           case
		             when ac.contract_status = 'pending_guardian' then coalesce(ac.contract_student_signed_at, ac.enrolled_at)
		             when ac.contract_status = 'unsigned' then ac.enrolled_at
		             when ac.paid_at is null then coalesce(ac.payment_reported_at, ac.contract_signed_at, ac.enrolled_at)
		             else ac.enrolled_at
		           end
		         when m.open_assessment_status in ('requested', 'scheduled') then m.open_assessment_created_at
		         when m.eligible_course_id is not null then coalesce(m.eligibility_updated_at, m.academy_enrolled_at, m.account_created_at)
		         else coalesce(m.academy_enrolled_at, m.account_created_at)
		       end as stage_since,
		       m.completed_cycles,
		       m.academy_bitrix_deal_id,
		       ac.attendance_rate,
		       ac.teacher_name,
		       coalesce(ac.completed_steps, 0),
		       coalesce(ac.total_steps, 0),
		       m.open_assessment_id,
		       m.open_assessment_status,
		       m.has_expired_attempt,
		       m.is_my_student,
		       coalesce(m.eligible_course_id = nullif($2, '')::uuid, false) as eligible_for_course
		from limited m
		left join lateral (
			select cc.id as class_id,
			       cc.name as class_name,
			       cc.course_id as active_class_course_id,
			       ac_c.level_code as active_class_level_code,
			       e.status as enrollment_status,
			       e.paid_at as paid_at,
			       `+paymentReportedSQL+` as payment_reported_at,
			       e.created_at as enrolled_at,
			       e.contract_signed_at as contract_signed_at,
			       (select sc.signed_at from app.student_contracts sc where sc.student_id = e.student_id and sc.training_class_id = e.class_id and sc.voided_at is null limit 1) as contract_student_signed_at,
			       `+contractStatusSQL+` as contract_status,
			       `+enrollmentAttendanceRateSQL+` as attendance_rate,
			       ct.full_name as teacher_name,
			       coalesce((select cs.step_order from app.curriculum_steps cs
			                 where cs.id = e.last_completed_step_id
			                   and cs.course_id = cc.course_id
			                   and cs.curriculum_version = cc.curriculum_version), 0) as completed_steps,
			       (select count(*) from app.curriculum_steps cs
			        where cs.course_id = cc.course_id
			          and cs.curriculum_version = cc.curriculum_version) as total_steps
			from app.enrollments e
			join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
			join app.courses ac_c on ac_c.id = cc.course_id and ac_c.deleted_at is null
			left join app.teachers ct on ct.id = cc.teacher_id and ct.deleted_at is null
			where e.student_id = m.account_id and e.status in ('active', 'pending', 'paused')
			order by case e.status when 'active' then 0 when 'pending' then 1 else 2 end, e.created_at desc
			limit 1
		) ac on true
		`+orderSQL, like, courseID, p.AccountID, mineOnly, limit+1, offset)
	if err != nil {
		return err
	}
	defer rows.Close()

	items := []TrainingStudentOption{}
	for rows.Next() {
		var it TrainingStudentOption
		if err := rows.Scan(&it.AccountID, &it.FullName, &it.Phone, &it.TrainingStatus,
			&it.Graduated, &it.EligibleCourseID, &it.EligibleLevelCode, &it.EligibilitySource,
			&it.ActiveClassID, &it.ActiveClassName,
			&it.ActiveClassCourseID, &it.ActiveClassLevelCode, &it.EnrollmentStatus,
			&it.PaidAt, &it.PaymentReportedAt, &it.ContractStatus, &it.EnrolledAt, &it.StageSince,
			&it.CompletedCycles, &it.AcademyBitrixDealID, &it.AttendanceRate, &it.TeacherName,
			&it.CompletedSteps, &it.TotalSteps,
			&it.OpenAssessmentID, &it.OpenAssessmentStatus, &it.HasExpiredPlacementAttempt,
			&it.IsMyStudent, &it.EligibleForCourse); err != nil {
			return err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var nextCursor *string
	if len(items) > limit {
		items = items[:limit]
		tok := base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(offset + limit)))
		nextCursor = &tok
	}
	return httpx.OK(w, map[string]any{"items": items, "nextCursor": nextCursor})
}

func (m *Module) adminEnrollStudent(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		StudentID           string `json:"studentId"`
		Status              string `json:"status"`
		Note                string `json:"note"`
		OverrideEligibility bool   `json:"overrideEligibility"`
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
		trainingStatus      string
		rawEligibleCourseID *string
		beforeSource        *string
		eligibleCourseID    *string
	)
	err = tx.QueryRow(r.Context(), `
		select s.training_status, s.eligible_course_id, s.eligibility_source, ec.id
		from app.students s
		join app.accounts a on a.id = s.account_id and a.deleted_at is null and a.kind = 'student'
		left join app.courses ec on ec.id = s.eligible_course_id and ec.active = true and ec.deleted_at is null
		where s.account_id = $1 and s.deleted_at is null
		  and `+trainingStudentScopeSQL+`
		for update of s`, studentID).Scan(&trainingStatus, &rawEligibleCourseID, &beforeSource, &eligibleCourseID)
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
		courseID       string
		courseActive   bool
		classStatus    string
		seats          *int
		classTeacherID *string
	)
	err = tx.QueryRow(r.Context(), `
		select cc.course_id, c.active, cc.status, cc.seats, cc.teacher_id
		from app.course_classes cc
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cc.id = $1 and cc.deleted_at is null
		for update of cc`, classID).Scan(&courseID, &courseActive, &classStatus, &seats, &classTeacherID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := ensureClassOperatorAccess(r.Context(), tx, p.AccountID, classTeacherID); err != nil {
		return err
	}
	if !courseActive {
		return httpx.NewError(http.StatusConflict, "course_inactive", "course is inactive")
	}
	if classStatus != "open" && classStatus != "in_progress" {
		return httpx.NewError(http.StatusConflict, "class_not_open", "class is not accepting enrollments")
	}
	needsOverride := eligibleCourseID == nil || *eligibleCourseID != courseID
	canMoveFreely := staffAccessFrom(r.Context()).canManageCatalog()
	if needsOverride && !in.OverrideEligibility {
		if eligibleCourseID == nil {
			return httpx.NewError(http.StatusForbidden, "assessment_required", "student must complete placement assessment before enrollment")
		}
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

	if err := assertNoOtherOpenEnrollment(r.Context(), tx, studentID, []string{classID}); err != nil {
		return err
	}
	if err := assertSeatAvailable(r.Context(), tx, classID, seats); err != nil {
		return err
	}

	var completedAssessmentID *string
	if needsOverride {
		completedAssessmentID, err = applyEligibilityTx(
			r.Context(), tx, p.AccountID, canMoveFreely, studentID, courseID,
			rawEligibleCourseID, beforeSource, note,
			httpx.NewError(http.StatusForbidden, "level_not_eligible", "student is not eligible for this course level"),
		)
		if err != nil {
			return err
		}
	}

	if _, err := tx.Exec(r.Context(), `
		insert into app.enrollments (class_id, student_id, status, note, last_completed_step_id, paid_at, contract_signed_at)
		values ($1, $2, $3, $4, null, null, null)
		on conflict (class_id, student_id) do update
		  set status = excluded.status,
		      note = excluded.note,
		      last_completed_step_id = null,
		      exam_result = null,
		      exam_graded_at = null,
		      exam_graded_by = null,
		      paid_at = null,
		      contract_signed_at = null,
		      created_at = now(), -- a re-enrollment is a new enrollment: grading compares created_at
		      updated_at = now()`,
		classID, studentID, in.Status, note); err != nil {
		return err
	}

	if in.Status == "active" {
		if _, err := syncStudentProgress(r.Context(), tx, studentID, courseID, nil, "in_progress", p.AccountID); err != nil {
			return err
		}
	}
	if err := ensureAcademyProgramTx(r.Context(), tx, studentID); err != nil {
		return err
	}
	if err := m.carryPayment(r.Context(), tx, classID, studentID); err != nil {
		return err
	}

	out, err := queryEnrollmentItem(r.Context(), tx, classID, studentID)
	if err != nil {
		return err
	}

	auditMeta := map[string]any{
		"classId":             classID,
		"courseId":            courseID,
		"studentId":           studentID,
		"status":              out.Status,
		"overrideEligibility": needsOverride,
	}
	if needsOverride {
		auditMeta["previousEligibleCourseId"] = rawEligibleCourseID
		auditMeta["completedAssessmentId"] = completedAssessmentID
	}
	if err := audit.Log(r.Context(), tx, p.AccountID, "training.enrollment.create", "training:enrollment:"+classID+":"+studentID, auditMeta); err != nil {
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
		teacherID            *string
	}
	classRows, err := tx.Query(r.Context(), `
		select cc.id, cc.course_id, cc.status, cc.curriculum_version, cc.seats, cc.teacher_id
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
		if err := classRows.Scan(&lc.id, &lc.courseID, &lc.status, &lc.curriculumVersion, &lc.seats, &lc.teacherID); err != nil {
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
	if err := ensureClassOperatorAccess(r.Context(), tx, p.AccountID, src.teacherID); err != nil {
		return err
	}
	if err := ensureClassOperatorAccess(r.Context(), tx, p.AccountID, dst.teacherID); err != nil {
		return err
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

	// Ensure transferring cannot violate single-open-enrollment.
	if err := assertNoOtherOpenEnrollment(r.Context(), tx, studentID, []string{sourceClassID, targetClassID}); err != nil {
		return err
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

	if srcStatus == "active" {
		if err := assertSeatAvailable(r.Context(), tx, targetClassID, dst.seats); err != nil {
			return err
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
		      paid_at = excluded.paid_at,
		      contract_signed_at = excluded.contract_signed_at,
		      created_at = now(), -- a re-enrollment is a new enrollment: grading compares created_at
		      updated_at = now()`,
		targetClassID, studentID, srcStatus, note, mappedStepID, srcPaidAt, srcSignedAt); err != nil {
		return err
	}

	if err := movePayments(r.Context(), tx, sourceClassID, targetClassID, studentID); err != nil {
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
		if _, err := syncStudentProgress(r.Context(), tx, studentID, dst.courseID, mappedStepID, progStatus, p.AccountID); err != nil {
			return err
		}
	}

	out, err := queryEnrollmentItem(r.Context(), tx, targetClassID, studentID)
	if err != nil {
		return err
	}

	if err := audit.Log(r.Context(), tx, p.AccountID, "training.enrollment.transfer", "training:enrollment:"+targetClassID+":"+studentID, map[string]any{
		"sourceClassId": sourceClassID,
		"targetClassId": targetClassID,
		"courseId":      dst.courseID,
		"studentId":     studentID,
		"status":        out.Status,
		"sourceStepId":  srcStepID,
		"mappedStepId":  mappedStepID,
		"sourceVersion": src.curriculumVersion,
		"targetVersion": dst.curriculumVersion,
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
		classTeacherID    *string
	)
	err = tx.QueryRow(r.Context(), `
		select cc.course_id, cc.curriculum_version, cc.teacher_id
		from app.course_classes cc
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cc.id = $1 and cc.deleted_at is null
		for share of cc`, classID).Scan(&courseID, &curriculumVersion, &classTeacherID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := ensureClassOperatorAccess(r.Context(), tx, p.AccountID, classTeacherID); err != nil {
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
	if err := m.notifyExamNext(r.Context(), tx, classID, courseID, curriculumVersion, stepID, studentIDs); err != nil {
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
