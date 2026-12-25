package training

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/contracts"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

// ResolveContractClass resolves which training class's contract a student/guardian/admin call targets.
// When explicitClassID is empty, it picks the student's current pending enrollment, else active enrollment,
// else most recent signed training contract. For active transferred enrollments without a contract on the
// new class, it falls back to the signed contract on the prior same-course class.
func (m *Module) ResolveContractClass(ctx context.Context, studentID, explicitClassID string) (*string, error) {
	explicitClassID = strings.TrimSpace(explicitClassID)
	if explicitClassID != "" {
		if _, err := uuid.Parse(explicitClassID); err != nil {
			return nil, httpx.BadRequest("invalid classId")
		}
		cid, err := m.resolveTransferContractClass(ctx, studentID, explicitClassID)
		if err != nil {
			return nil, err
		}
		return &cid, nil
	}

	var openClassID string
	err := m.d.DB.QueryRow(ctx, `
		select e.class_id
		from app.enrollments e
		join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
		where e.student_id = $1 and e.status in ('pending', 'active', 'paused')
		order by case e.status when 'pending' then 0 when 'active' then 1 else 2 end, e.created_at desc
		limit 1`, studentID).Scan(&openClassID)
	if err == nil {
		cid, err := m.resolveTransferContractClass(ctx, studentID, openClassID)
		if err != nil {
			return nil, err
		}
		return &cid, nil
	}
	if !db.IsNoRows(err) {
		return nil, err
	}

	var signedClassID string
	err = m.d.DB.QueryRow(ctx, `
		select training_class_id
		from app.student_contracts
		where student_id = $1 and training_class_id is not null and voided_at is null
		order by signed_at desc
		limit 1`, studentID).Scan(&signedClassID)
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &signedClassID, nil
}

// resolveTransferContractClass keeps a transferred active enrollment's signed contract viewable by falling back
// to a live contract on a prior withdrawn enrollment in the same course when the target class has none.
func (m *Module) resolveTransferContractClass(ctx context.Context, studentID, classID string) (string, error) {
	var hasDirect bool
	if err := m.d.DB.QueryRow(ctx, `
		select exists (
			select 1 from app.student_contracts
			where student_id = $1 and training_class_id = $2 and voided_at is null
		)`, studentID, classID).Scan(&hasDirect); err != nil {
		return "", err
	}
	if hasDirect {
		return classID, nil
	}

	var priorClassID string
	err := m.d.DB.QueryRow(ctx, `
		select sc.training_class_id
		from app.enrollments e
		join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
		join app.course_classes prev_cc on prev_cc.course_id = cc.course_id and prev_cc.deleted_at is null
		join app.student_contracts sc on sc.student_id = e.student_id
			and sc.training_class_id = prev_cc.id
			and sc.voided_at is null
		where e.student_id = $1
			and e.class_id = $2
			and e.status in ('active', 'paused')
			and e.contract_signed_at is not null
		order by sc.signed_at desc
		limit 1`, studentID, classID).Scan(&priorClassID)
	if err == nil {
		return priorClassID, nil
	}
	if !db.IsNoRows(err) {
		return "", err
	}
	return classID, nil
}

// TrainingOffer returns the selected class details for an unsigned pending or early-activated enrollment so the contract
// template can render class-specific terms. Returns nil when the student has no matching unsigned enrollment in classID.
func (m *Module) TrainingOffer(ctx context.Context, studentID, classID string) (*contracts.TrainingTerms, error) {
	var (
		terms    contracts.TrainingTerms
		level    *string
		sched    map[string]any
		stLabel  *string
		teacher  *string
		startsOn *time.Time
	)
	err := m.d.DB.QueryRow(ctx, `
		select c.title, c.level_code, cc.name, cc.schedule, st.label, t.full_name, cc.starts_on, coalesce(cc.monthly_fee, 0), e.contract_no
		from app.enrollments e
		join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
		join app.courses c on c.id = cc.course_id and c.deleted_at is null and c.active = true
		left join app.training_schedule_types st on st.id = cc.schedule_type_id and st.deleted_at is null
		left join app.teachers t on t.id = cc.teacher_id and t.deleted_at is null
		where e.student_id = $1 and e.class_id = $2 and e.status in ('pending', 'active') and e.contract_signed_at is null`,
		studentID, classID).
		Scan(&terms.CourseTitle, &level, &terms.ClassName, &sched, &stLabel, &teacher, &startsOn, &terms.MonthlyFee, &terms.Number)
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if level != nil {
		terms.LevelCode = *level
	}
	if stLabel != nil {
		terms.ScheduleLabel = *stLabel
	}
	if teacher != nil {
		terms.TeacherName = *teacher
	}
	terms.StartsOn = startsOn
	terms.ScheduleDays = scheduleField(sched, "days")
	terms.ScheduleTime = scheduleField(sched, "time")
	terms.Location = scheduleField(sched, "location")
	return &terms, nil
}

// PaymentDue: the student's place in the class (or in the class of the same course they moved to) isn't paid yet.
func (m *Module) PaymentDue(ctx context.Context, studentID, classID string) (due bool, err error) {
	err = m.d.DB.QueryRow(ctx, `
		select exists (
			select 1
			from app.enrollments e
			join app.course_classes cc on cc.id = e.class_id
			join app.course_classes signed on signed.id = $2 and signed.course_id = cc.course_id
			where e.student_id = $1 and e.status in ('pending', 'active', 'paused') and e.paid_at is null
		)`, studentID, classID).Scan(&due)
	return due, err
}

func scheduleField(sched map[string]any, key string) string {
	if sched == nil {
		return ""
	}
	v, ok := sched[key]
	if !ok || v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

// LockForSigning acquires locks in the global hierarchy (students -> course_classes -> enrollments) before
// student_contracts is modified so signing, guardian co-signing, voiding, and staff status updates never deadlock.
// When requireOpen is true, it also ensures the enrollment is still pending or active and unsigned.
func (m *Module) LockForSigning(ctx context.Context, tx pgx.Tx, studentID, classID string, requireOpen bool) error {
	var studentOK int
	err := tx.QueryRow(ctx, `select 1 from app.students where account_id = $1 for update`, studentID).Scan(&studentOK)
	if err != nil && (!db.IsNoRows(err) || requireOpen) {
		if db.IsNoRows(err) {
			return httpx.NewError(http.StatusUnprocessableEntity, "not_ready", "Your contract isn't ready yet.")
		}
		return err
	}

	if !requireOpen {
		rows, err := tx.Query(ctx, `
			select cc.id
			from app.course_classes cc
			where cc.deleted_at is null
			  and (
			    cc.id = $1
			    or exists (
			      select 1
			      from app.course_classes cc_src
			      join app.enrollments e on e.class_id = cc.id
			      where cc_src.id = $1
			        and cc.course_id = cc_src.course_id
			        and e.student_id = $2
			        and e.status in ('pending', 'active', 'paused')
			    )
			  )
			order by cc.id asc
			for update of cc`, classID, studentID)
		if err != nil {
			return err
		}
		for rows.Next() {
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()

		eRows, err := tx.Query(ctx, `
			select e.class_id
			from app.enrollments e
			join app.course_classes cc_target on cc_target.id = e.class_id
			join app.course_classes cc_src on cc_src.id = $1
			where e.student_id = $2
			  and (e.class_id = $1 or (cc_target.course_id = cc_src.course_id and e.status in ('pending', 'active', 'paused')))
			order by e.class_id asc
			for update of e`, classID, studentID)
		if err != nil {
			return err
		}
		for eRows.Next() {
		}
		err = eRows.Err()
		eRows.Close()
		return err
	}

	var classOK int
	err = tx.QueryRow(ctx, `select 1 from app.course_classes where id = $1 and deleted_at is null for update`, classID).Scan(&classOK)
	if err != nil {
		if db.IsNoRows(err) {
			return httpx.NewError(http.StatusUnprocessableEntity, "not_ready", "Your contract isn't ready yet.")
		}
		return err
	}

	var (
		status   string
		signedAt *time.Time
	)
	err = tx.QueryRow(ctx, `
		select status, contract_signed_at
		from app.enrollments
		where class_id = $1 and student_id = $2
		for update`, classID, studentID).Scan(&status, &signedAt)
	if err != nil {
		if db.IsNoRows(err) {
			return httpx.NewError(http.StatusUnprocessableEntity, "not_ready", "Your contract isn't ready yet.")
		}
		return err
	}
	if (status != "pending" && status != "active") || signedAt != nil {
		return httpx.NewError(http.StatusUnprocessableEntity, "not_ready", "Your contract isn't ready yet.")
	}
	return nil
}

// OnContractCompleted runs inside the signing tx once all required signatures (student, plus guardian if <18)
// are complete. It stamps enrollments.contract_signed_at and activates pending -> active if payment is confirmed.
func (m *Module) OnContractCompleted(ctx context.Context, tx pgx.Tx, studentID, classID string, signedAt time.Time, actorID string) error {
	// Follow the global lock order: students -> course_classes -> enrollments.
	var (
		trainingStatus   string
		eligibleCourseID *string
	)
	if err := tx.QueryRow(ctx, `
		select training_status, eligible_course_id
		from app.students where account_id = $1 for update`, studentID).
		Scan(&trainingStatus, &eligibleCourseID); err != nil {
		if db.IsNoRows(err) {
			return nil
		}
		return err
	}

	var (
		courseID    string
		classStatus string
	)
	if err := tx.QueryRow(ctx, `
		select cc.course_id, cc.status
		from app.course_classes cc
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cc.id = $1 and cc.deleted_at is null
		for update of cc`, classID).
		Scan(&courseID, &classStatus); err != nil {
		if db.IsNoRows(err) {
			return nil
		}
		return err
	}

	var (
		status    string
		curStepID *string
		paidAt    *time.Time
	)
	err := tx.QueryRow(ctx, `
		select status, last_completed_step_id, paid_at
		from app.enrollments
		where class_id = $1 and student_id = $2
		for update`, classID, studentID).
		Scan(&status, &curStepID, &paidAt)
	if db.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}

	if status != "pending" && status != "active" && status != "paused" {
		return nil
	}

	if _, err := tx.Exec(ctx, `
		update app.enrollments
		set contract_signed_at = coalesce(contract_signed_at, $3),
		    updated_at = now()
		where class_id = $1 and student_id = $2 and status in ('pending', 'active', 'paused')`, classID, studentID, signedAt); err != nil {
		return err
	}

	// The CRM invoice may already be finalized when the last signature arrives.
	if status == "pending" && paidAt == nil && m.d.Config.BitrixDemo && m.d.Config.QPay.Mode == "mock" {
		return jobs.EnqueueTx(ctx, tx, jobs.KindDemoFeeSync, studentID)
	}
	if status != "pending" || paidAt == nil {
		return nil
	}
	if trainingStatus == "withdrawn" ||
		(classStatus != "open" && classStatus != "in_progress" && classStatus != "full") ||
		eligibleCourseID == nil || *eligibleCourseID != courseID {
		return nil
	}
	if err := assertNoOtherOpenEnrollment(ctx, tx, studentID, []string{classID}); err != nil {
		var he *httpx.Error
		if errors.As(err, &he) {
			return nil
		}
		return err
	}

	if _, err := tx.Exec(ctx, `
		update app.enrollments
		set status = 'active', updated_at = now()
		where class_id = $1 and student_id = $2`, classID, studentID); err != nil {
		return err
	}
	if _, err := syncStudentProgress(ctx, tx, studentID, courseID, curStepID, "in_progress", actorID); err != nil {
		return err
	}
	return audit.Log(ctx, tx, actorID, "training.enrollment.auto_activate", "training:enrollment:"+classID+":"+studentID, map[string]any{
		"classId":   classID,
		"studentId": studentID,
		"trigger":   "contract_completed",
	})
}

// OnContractVoided clears enrollments.contract_signed_at when staff void a live training contract so the
// student can re-sign a fresh copy (including after a same-level transfer whose contract stayed on the prior class).
func (m *Module) OnContractVoided(ctx context.Context, tx pgx.Tx, studentID, classID string) error {
	_, err := tx.Exec(ctx, `
		update app.enrollments e
		set contract_signed_at = null, updated_at = now()
		from app.course_classes cc_target, app.course_classes cc_src
		where cc_target.id = e.class_id
		  and cc_src.id = $1
		  and e.student_id = $2
		  and e.status in ('pending', 'active', 'paused')
		  and (e.class_id = $1 or cc_target.course_id = cc_src.course_id)
		  and not exists (
		    select 1 from app.student_contracts sc2
		    where sc2.student_id = e.student_id
		      and sc2.training_class_id = e.class_id
		      and sc2.voided_at is null
		  )`, classID, studentID)
	return err
}

// voidPendingClassContract voids any live contract for an unactivated enrollment when cancelled or rejected.
func voidPendingClassContract(ctx context.Context, tx pgx.Tx, studentID, classID, actorID string) error {
	var id string
	err := tx.QueryRow(ctx, `
		update app.student_contracts
		set voided_at = now(), voided_by = $3
		where student_id = $1 and training_class_id = $2 and voided_at is null
		returning id`, studentID, classID, actorID).Scan(&id)
	if db.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return audit.Log(ctx, tx, actorID, "contract.void", id, map[string]any{
		"student": studentID,
		"classId": classID,
		"reason":  "enrollment_closed",
	})
}
