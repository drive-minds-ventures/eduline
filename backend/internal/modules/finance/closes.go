package finance

// Month close. The branch's accountant closes a month once it has been checked against the bank; closing a month
// closes every month before it. Only an admin reopens the newest closed month, with a reason. While a month is
// closed:
//   - anything dated in it that arrives later (a ledger line, a payment, a budget request paid, a contract signed or
//     cancelled, a contract found by the Bitrix24 sync) is dated the first day of the first open month instead
//     (app.fin_open_day), so reports for closed months stop changing;
//   - nothing dated in it is voided or un-cancelled, and its payroll isn't calculated, approved or reopened.

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// openDay: day (YYYY-MM-DD) when its month is open for the branch, else the first day of the first open month.
func openDay(ctx context.Context, q rowQuerier, branch, day string) (string, error) {
	var out string
	err := q.QueryRow(ctx, `select to_char(app.fin_open_day($1, $2::date), 'YYYY-MM-DD')`, branch, day).Scan(&out)
	return out, err
}

// closedThrough: the newest closed month of the branch (its first day), or nil.
func (m *Module) closedThrough(ctx context.Context, branch string) (*time.Time, error) {
	var t *time.Time
	err := m.d.DB.QueryRow(ctx, `select max(month) from app.fin_month_closes where branch = $1`, branch).Scan(&t)
	return t, err
}

// checkMonthOpen refuses a change to something dated in a closed month (month is the first of a month).
func (m *Module) checkMonthOpen(ctx context.Context, branch string, month time.Time) error {
	closed, err := m.closedThrough(ctx, branch)
	if err != nil {
		return err
	}
	if closed != nil && !month.After(*closed) {
		return conflict("month_closed", monthKey(month)+" is closed. Record a correction in an open month, or ask an admin to reopen it.")
	}
	return nil
}

func firstOfMonth(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
}

type MonthClose struct {
	Branch        string     `json:"branch"`
	ClosedThrough *string    `json:"closedThrough"` // YYYY-MM
	ClosedAt      *time.Time `json:"closedAt"`
	ClosedBy      *string    `json:"closedBy"`
	NextToClose   string     `json:"nextToClose"` // YYYY-MM
	CanClose      bool       `json:"canClose"`
	CanReopen     bool       `json:"canReopen"`
}

// GET /finance/closes: each branch the caller sees, how far it is closed and what they may do.
func (m *Module) listCloses(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	out := []MonthClose{}
	var ids []string
	for _, b := range a.seenBranches() {
		c := MonthClose{Branch: b}
		var month *time.Time
		if err := m.d.DB.QueryRow(r.Context(), `
			select month, closed_at, closed_by::text from app.fin_month_closes where branch = $1 order by month desc limit 1`, b).
			Scan(&month, &c.ClosedAt, &c.ClosedBy); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		current := monthOf(m.now(), b)
		next := current.AddDate(0, -1, 0)
		if month != nil {
			s := monthKey(*month)
			c.ClosedThrough = &s
			next = month.AddDate(0, 1, 0)
		}
		c.NextToClose = monthKey(next)
		c.CanClose = a.keepsBooks(b) && next.Before(current)
		c.CanReopen = a.Admin && month != nil
		if c.ClosedBy != nil {
			ids = append(ids, *c.ClosedBy)
		}
		out = append(out, c)
	}
	names, err := m.names(r.Context(), ids)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"closes": out, "names": names})
}

// POST /finance/closes/{branch}/{month}: the branch's accountant closes the month after the newest closed one (or,
// with none closed yet, any month that has ended). A payroll still in draft for that month has to be settled first.
func (m *Module) closeMonth(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	ctx := r.Context()
	branch, month, err := runParams(r)
	if err != nil {
		return err
	}
	if !a.keepsBooks(branch) {
		return forbidden("The branch's accountant closes a month.")
	}
	if !month.Before(monthOf(m.now(), branch)) {
		return conflict("not_ended", "A month can be closed once it has ended.")
	}
	closed, err := m.closedThrough(ctx, branch)
	if err != nil {
		return err
	}
	if closed != nil && !month.Equal(closed.AddDate(0, 1, 0)) {
		if !month.After(*closed) {
			return conflict("already_closed", monthKey(month)+" is already closed.")
		}
		return conflict("close_in_order", "Close "+monthKey(closed.AddDate(0, 1, 0))+" first.")
	}
	var draft bool
	if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.fin_payroll_runs where branch = $1 and month <= $2 and status = 'draft')`,
		branch, month).Scan(&draft); err != nil {
		return err
	}
	if draft {
		return conflict("payroll_draft", "A payroll up to "+monthKey(month)+" is still a draft. Approve it, or recalculate it in an open month, before closing.")
	}
	// A closed month's payroll can't be calculated, so the month's own payroll has to be approved or paid first.
	// A branch with nobody on its books has no payroll to wait for.
	var settled, staffed bool
	if err := m.d.DB.QueryRow(ctx, `
		select exists (select 1 from app.fin_payroll_runs where branch = $1 and month = $2 and status in ('approved', 'paid')),
		       exists (select 1 from app.fin_employees where branch = $1 and active)`,
		branch, month).Scan(&settled, &staffed); err != nil {
		return err
	}
	if staffed && !settled {
		return conflict("payroll_missing", "Approve the payroll for "+monthKey(month)+" before closing it. Once the month is closed, its payroll can't be calculated.")
	}
	err = m.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into app.fin_month_closes (branch, month, closed_by) values ($1, $2, $3)`, branch, month, a.AccountID); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "finance.month.close", target("month", branch+":"+monthKey(month)), nil)
	})
	if err != nil {
		return err
	}
	return m.listCloses(w, r)
}

// POST /finance/closes/{branch}/{month}/reopen {reason}: an admin reopens the newest closed month.
func (m *Module) reopenMonth(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	ctx := r.Context()
	branch, month, err := runParams(r)
	if err != nil {
		return err
	}
	if !a.Admin {
		return forbidden("Only an admin reopens a closed month.")
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	reason := textIn(in.Reason, 500)
	if reason == "" {
		return httpx.BadRequest("write why the month is reopened")
	}
	closed, err := m.closedThrough(ctx, branch)
	if err != nil {
		return err
	}
	if closed == nil || !month.Equal(*closed) {
		return conflict("not_newest", "Only the newest closed month can be reopened.")
	}
	err = m.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from app.fin_month_closes where branch = $1 and month = $2`, branch, month); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "finance.month.reopen", target("month", branch+":"+monthKey(month)), map[string]any{"reason": reason})
	})
	if err != nil {
		return err
	}
	return m.listCloses(w, r)
}

// checkDayOpen refuses a change to something dated on a day of a closed month.
func (m *Module) checkDayOpen(ctx context.Context, branch string, day time.Time) error {
	return m.checkMonthOpen(ctx, branch, firstOfMonth(day))
}

// movedNote: the words added to a line whose day fell in a closed month, so the original date isn't lost.
func movedNote(text, from string) string {
	note := "dated " + from + ", recorded after that month was closed"
	if text == "" {
		return note
	}
	return text + " (" + note + ")"
}
