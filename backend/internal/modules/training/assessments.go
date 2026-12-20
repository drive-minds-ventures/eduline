package training

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

var assessmentAuditAction = map[string]string{
	"scheduled": "training.assessment.schedule",
	"completed": "training.assessment.complete",
	"cancelled": "training.assessment.cancel",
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

	var studentID string
	err = tx.QueryRow(r.Context(), `
		select student_id from app.placement_assessments where id = $1`, assessmentID).Scan(&studentID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}

	// Lock app.students before app.placement_assessments to match createPlacementAssessment lock order.
	var eligibilitySource *string
	if err := tx.QueryRow(r.Context(), `
		select eligibility_source from app.students where account_id = $1 for update`, studentID).Scan(&eligibilitySource); err != nil && !db.IsNoRows(err) {
		return err
	}

	var (
		curStatus            string
		beforePlacedCourseID *string
	)
	err = tx.QueryRow(r.Context(), `
		select status, placed_course_id from app.placement_assessments where id = $1 for update`, assessmentID).
		Scan(&curStatus, &beforePlacedCourseID)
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
	// Placing a student (first time or again) must not undo what a class decided: a pending/active/paused
	// enrollment, a passed exam that unlocked the next level, or a failed exam that requires a repeat.
	if in.Status == "completed" {
		placed, err := placementSettled(r.Context(), tx, studentID, eligibilitySource)
		if err != nil {
			return err
		}
		if placed {
			return httpx.NewError(http.StatusConflict, "assessment_closed", "student has already enrolled or advanced past placement")
		}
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
		var needsLink bool
		if err := tx.QueryRow(r.Context(), `
			insert into app.student_programs (student_id, group_id, status) values ($1, 'academy', 'active')
			on conflict (student_id, group_id) do update
			  set status = 'active',
			      bitrix_deal_id = case when app.student_programs.status <> 'active' then null else app.student_programs.bitrix_deal_id end,
			      updated_at = now()
			returning (bitrix_deal_id is null)`, studentID).Scan(&needsLink); err != nil {
			return err
		}
		if needsLink {
			if err := jobs.EnqueueTx(r.Context(), tx, jobs.KindBitrixLink, map[string]string{"accountId": studentID, "group": "academy"}); err != nil {
				return err
			}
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

// placementSettled reports whether a student's level is already decided by a class: an open enrollment
// (pending, active or paused) or an exam outcome (passed or repeat required). Then a placement assessment must
// not change it. Call it inside the transaction that holds the student row lock.
func placementSettled(ctx context.Context, tx pgx.Tx, studentID string, eligibilitySource *string) (bool, error) {
	if eligibilitySource != nil && (*eligibilitySource == "exam_passed" || *eligibilitySource == "repeat_required") {
		return true, nil
	}
	var open bool
	err := tx.QueryRow(ctx, `
		select exists (
			select 1 from app.enrollments e
			join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
			where e.student_id = $1 and e.status in ('pending', 'active', 'paused')
		)`, studentID).Scan(&open)
	return open, err
}
