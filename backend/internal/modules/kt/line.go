package kt

// The KT line on a student's page in the dashboard ("KT: SIM handed over, plan X, number +8210…, December bill
// marked paid"), for anyone who may open that student's record. Read-only, and without bank details, amounts,
// commission or staff notes.

import (
	"context"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
)

// Line is the student's latest KT deal and bill, in short.
type Line struct {
	Status         string     `json:"status"` // requested | visit_booked | signed | sim_handed | cancelled | ended
	Plan           *string    `json:"plan"`
	KoreanNumber   *string    `json:"koreanNumber"`
	RequestedAt    time.Time  `json:"requestedAt"`
	VisitAt        *time.Time `json:"visitAt"`
	SimHandedOn    *string    `json:"simHandedOn"`
	ContractEndsOn *string    `json:"contractEndsOn"`
	// Bill: the newest bill's month and state (due | marked_paid), without the amount.
	Bill *LineBill `json:"bill"`
}

type LineBill struct {
	Month string  `json:"month"` // YYYY-MM
	State string  `json:"state"`
	DueOn *string `json:"dueOn"`
}

// StudentLine: the KT line of one student, nil when they have no KT deal or bill. The open deal comes first, else
// the newest one.
func StudentLine(ctx context.Context, q querier, studentID string) (*Line, error) {
	var l Line
	var handed, ends *time.Time
	err := q.QueryRow(ctx, `
		select d.status, coalesce(nullif(d.plan_snapshot->>'nameMn', ''), p.name_mn), d.korean_number, d.created_at,
		       d.visit_at, d.sim_handed_on, d.contract_ends_on
		from app.kt_deals d left join app.kt_plans p on p.id = d.plan_id
		where d.student_id = $1
		order by (d.status not in ('cancelled', 'ended')) desc, d.created_at desc limit 1`, studentID).Scan(
		&l.Status, &l.Plan, &l.KoreanNumber, &l.RequestedAt, &l.VisitAt, &handed, &ends)
	found := err == nil
	if err != nil && !db.IsNoRows(err) {
		return nil, err
	}
	l.SimHandedOn, l.ContractEndsOn = dateStr(handed), dateStr(ends)
	var b LineBill
	var month time.Time
	var due *time.Time
	err = q.QueryRow(ctx, `
		select bill_month, state, due_on from app.kt_bills
		where student_id = $1 and state <> 'withdrawn' order by bill_month desc limit 1`, studentID).Scan(&month, &b.State, &due)
	switch {
	case err == nil:
		b.Month, b.DueOn = month.Format("2006-01"), dateStr(due)
		l.Bill = &b
	case !db.IsNoRows(err):
		return nil, err
	}
	if !found && l.Bill == nil {
		return nil, nil
	}
	return &l, nil
}
