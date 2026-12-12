package finance

// Budget requests: a team manager asks for money (an event, a third party's service, things for the office …),
// the branch's approver (Settings: Нурсауле in Mongolia, Индра in Seoul) approves or rejects it, and the
// branch's accountant pays it (or sends it back with a reason). Each step is kept in fin_budget_events and the
// audit log. Paid requests are expenses in the income and expense report.

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type BudgetRequest struct {
	ID            int64         `json:"id"`
	Branch        string        `json:"branch"`
	Team          string        `json:"team"`
	Category      string        `json:"category"`
	Title         string        `json:"title"`
	Description   string        `json:"description"`
	Vendor        string        `json:"vendor"`
	Amount        float64       `json:"amount"`
	Currency      string        `json:"currency"`
	NeededBy      *string       `json:"neededBy"`
	Status        string        `json:"status"`
	RequestedBy   string        `json:"requestedBy"`
	RequesterName string        `json:"requesterName"`
	PaidAmount    *float64      `json:"paidAmount"`
	PaidOn        *string       `json:"paidOn"`
	CreatedAt     time.Time     `json:"createdAt"`
	UpdatedAt     time.Time     `json:"updatedAt"`
	Events        []BudgetEvent `json:"events,omitempty"`
	Can           []string      `json:"can"` // the actions the caller may take now
}

type BudgetEvent struct {
	Action    string    `json:"action"`
	Note      string    `json:"note"`
	ActorID   *string   `json:"actorId"`
	ActorName string    `json:"actorName"`
	At        time.Time `json:"at"`
}

const budgetSelect = `
	select b.id, b.branch, b.team, b.category, b.title, b.description, b.vendor, b.amount::float8, b.currency,
	       to_char(b.needed_by, 'YYYY-MM-DD'), b.status, b.requested_by::text,
	       coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1), ''),
	       b.paid_amount::float8, to_char(b.paid_on, 'YYYY-MM-DD'), b.created_at, b.updated_at
	from app.fin_budget_requests b
	left join app.accounts a on a.id = b.requested_by
	left join app.staff_members s on s.account_id = b.requested_by`

func scanBudget(row pgx.Row) (BudgetRequest, error) {
	var b BudgetRequest
	err := row.Scan(&b.ID, &b.Branch, &b.Team, &b.Category, &b.Title, &b.Description, &b.Vendor, &b.Amount, &b.Currency,
		&b.NeededBy, &b.Status, &b.RequestedBy, &b.RequesterName, &b.PaidAmount, &b.PaidOn, &b.CreatedAt, &b.UpdatedAt)
	return b, err
}

// actionsFor: what a may do with b now. Nobody, an admin included, approves or pays their own request.
func actionsFor(a access, b BudgetRequest) []string {
	can := []string{}
	if a.ReadOnly {
		return can
	}
	mine := b.RequestedBy == a.AccountID
	switch b.Status {
	case "pending":
		if (slices.Contains(a.BudgetApprover, b.Branch) || a.Admin) && !mine {
			can = append(can, "approve", "reject")
		}
		if mine {
			can = append(can, "withdraw")
		}
	case "approved":
		if a.keepsBooks(b.Branch) && !mine {
			can = append(can, "pay", "reject")
		}
	}
	if b.Status == "pending" || b.Status == "approved" {
		if mine || a.seesBranch(b.Branch) {
			can = append(can, "comment")
		}
	}
	return can
}

func (a access) seesBudget(b BudgetRequest) bool {
	return b.RequestedBy == a.AccountID || a.seesBranch(b.Branch)
}

// GET /finance/budget?status=&branch=&mine=1&from=&to=
func (m *Module) listBudget(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	q := r.URL.Query()
	where := "true"
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where += " and " + cond + strconv.Itoa(len(args))
	}
	if s := q.Get("status"); s != "" {
		add("b.status = $", s)
	}
	if s := q.Get("branch"); s != "" {
		add("b.branch = $", s)
	}
	if q.Get("mine") == "1" || !a.anyFinance() {
		add("b.requested_by::text = $", a.AccountID)
	}
	if s := q.Get("from"); s != "" {
		d, err := parseDate(s)
		if err != nil {
			return err
		}
		add("b.created_at >= $", d)
	}
	if s := q.Get("to"); s != "" {
		d, err := parseDate(s)
		if err != nil {
			return err
		}
		add("b.created_at < $", d.AddDate(0, 0, 1))
	}
	rows, err := m.d.DB.Query(r.Context(), budgetSelect+" where "+where+" order by b.created_at desc limit 500", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []BudgetRequest{}
	for rows.Next() {
		b, err := scanBudget(rows)
		if err != nil {
			return err
		}
		if a.seesBudget(b) {
			b.Can = actionsFor(a, b)
			out = append(out, b)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"requests": out})
}

func (m *Module) budget(ctx context.Context, id int64) (BudgetRequest, error) {
	b, err := scanBudget(m.d.DB.QueryRow(ctx, budgetSelect+" where b.id = $1", id))
	if db.IsNoRows(err) {
		return b, httpx.ErrNotFound
	}
	if err != nil {
		return b, err
	}
	rows, err := m.d.DB.Query(ctx, `
		select e.action, e.note, e.actor_id::text, coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1), ''), e.at
		from app.fin_budget_events e left join app.accounts a on a.id = e.actor_id left join app.staff_members s on s.account_id = e.actor_id
		where e.request_id = $1 order by e.at, e.id`, id)
	if err != nil {
		return b, err
	}
	defer rows.Close()
	b.Events = []BudgetEvent{}
	for rows.Next() {
		var e BudgetEvent
		if err := rows.Scan(&e.Action, &e.Note, &e.ActorID, &e.ActorName, &e.At); err != nil {
			return b, err
		}
		b.Events = append(b.Events, e)
	}
	return b, rows.Err()
}

// GET /finance/budget/{id}
func (m *Module) getBudget(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	b, err := m.budget(r.Context(), id)
	if err != nil {
		return err
	}
	if !a.seesBudget(b) {
		return httpx.ErrNotFound
	}
	b.Can = actionsFor(a, b)
	return httpx.OK(w, b)
}

type budgetIn struct {
	Branch      string  `json:"branch"`
	Team        string  `json:"team"`
	Category    string  `json:"category"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Vendor      string  `json:"vendor"`
	Amount      float64 `json:"amount"`
	Currency    string  `json:"currency"`
	NeededBy    string  `json:"neededBy"`
}

// POST /finance/budget
func (m *Module) createBudget(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canRequestBudget() {
		return forbidden("Only team managers ask for budgets.")
	}
	var in budgetIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Branch == "" {
		in.Branch = a.Branch
	}
	if err := validBranch(in.Branch); err != nil {
		return err
	}
	if in.Team == "" && len(a.Teams) > 0 {
		in.Team = a.Teams[0]
	}
	if textIn(in.Title, 200) == "" {
		return httpx.BadRequest("write what the money is for")
	}
	s, err := m.settings(r.Context())
	if err != nil {
		return err
	}
	if !slices.Contains(s.BudgetCategories, in.Category) {
		return httpx.BadRequest("choose one of the categories")
	}
	if err := validCurrency(in.Currency); err != nil {
		return err
	}
	amount, err := money(in.Amount)
	if err != nil {
		return err
	}
	var needed *time.Time
	if in.NeededBy != "" {
		d, err := parseDate(in.NeededBy)
		if err != nil {
			return err
		}
		needed = &d
	}
	var id int64
	err = m.inTx(r.Context(), func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), `
			insert into app.fin_budget_requests (branch, team, category, title, description, vendor, amount, currency, needed_by, status, requested_by)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'pending', $10) returning id`,
			in.Branch, textIn(in.Team, 30), in.Category, textIn(in.Title, 200), textIn(in.Description, 4000), textIn(in.Vendor, 200),
			amount, in.Currency, needed, a.AccountID).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `insert into app.fin_budget_events (request_id, actor_id, action) values ($1, $2, 'submitted')`, id, a.AccountID); err != nil {
			return err
		}
		return audit.Log(r.Context(), tx, a.AccountID, "finance.budget.submit", target("budget", id), in)
	})
	if err != nil {
		return err
	}
	b, err := m.budget(r.Context(), id)
	if err != nil {
		return err
	}
	b.Can = actionsFor(a, b)
	return httpx.JSON(w, http.StatusCreated, b)
}

// POST /finance/budget/{id}/{action} {note?, paidAmount?, paidOn?}: approve | reject | pay | withdraw | comment.
// A rejection needs a reason.
func (m *Module) budgetAction(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	ctx := r.Context()
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	action := chi.URLParam(r, "action")
	b, err := m.budget(ctx, id)
	if err != nil {
		return err
	}
	if !a.seesBudget(b) {
		return httpx.ErrNotFound
	}
	if !slices.Contains(actionsFor(a, b), action) {
		if slices.Contains([]string{"approve", "reject", "pay", "withdraw", "comment"}, action) {
			return conflict("not_allowed_now", "You can't do that with this request now.")
		}
		return httpx.ErrNotFound
	}
	var in struct {
		Note       string   `json:"note"`
		PaidAmount *float64 `json:"paidAmount"`
		PaidOn     string   `json:"paidOn"`
		Method     string   `json:"method"`
		Reference  string   `json:"reference"`
	}
	if r.ContentLength > 0 {
		if err := httpx.Decode(r, &in); err != nil {
			return err
		}
	}
	note := textIn(in.Note, 2000)
	if (action == "reject" || action == "comment") && note == "" {
		return httpx.BadRequest("write a reason")
	}
	status := map[string]string{"approve": "approved", "reject": "rejected", "pay": "paid", "withdraw": "withdrawn", "comment": b.Status}[action]
	err = m.inTx(ctx, func(tx pgx.Tx) error {
		if action == "pay" {
			paid := b.Amount
			if in.PaidAmount != nil {
				if paid, err = money(*in.PaidAmount); err != nil {
					return err
				}
			}
			if paid > b.Amount {
				return conflict("over_approved", "That is more than was approved. Pay the approved amount and raise a new request for the rest.")
			}
			if paid < b.Amount && note == "" {
				return httpx.BadRequest("write why less was paid than approved")
			}
			on := time.Now().In(Zone(b.Branch)).Format("2006-01-02")
			if in.PaidOn != "" {
				if _, err := parseDate(in.PaidOn); err != nil {
					return err
				}
				on = in.PaidOn
			}
			// Paid on a day of a closed month: dated the first day of the first open month (the payment keeps the date).
			moved, err := openDay(ctx, tx, b.Branch, on)
			if err != nil {
				return err
			}
			if moved != on {
				note = movedNote(note, on)
			}
			if _, err := tx.Exec(ctx, `update app.fin_budget_requests set paid_amount = $2, paid_on = $3::date where id = $1`, id, paid, moved); err != nil {
				return err
			}
			desc := b.Title
			if b.Vendor != "" {
				desc += " — " + b.Vendor
			}
			if _, err := recordPayment(r, tx, a.AccountID, paymentIn{Branch: b.Branch, Direction: "out", Kind: "budget", Amount: paid, Currency: b.Currency,
				PaidOn: on, Method: in.Method, Reference: in.Reference, Description: desc, Note: note}, &id, nil); err != nil {
				return err
			}
		}
		tag, err := tx.Exec(ctx, `update app.fin_budget_requests set status = $3 where id = $1 and status = $2`, id, b.Status, status)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return conflict("changed", "Someone else just changed this request. Open it again.")
		}
		if _, err := tx.Exec(ctx, `insert into app.fin_budget_events (request_id, actor_id, action, note) values ($1, $2, $3, $4)`,
			id, a.AccountID, map[string]string{"approve": "approved", "reject": "rejected", "pay": "paid", "withdraw": "withdrawn", "comment": "comment"}[action], note); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "finance.budget."+action, target("budget", id),
			map[string]any{"from": b.Status, "to": status, "note": note, "paidAmount": in.PaidAmount, "paidOn": in.PaidOn})
	})
	if err != nil {
		return err
	}
	b, err = m.budget(ctx, id)
	if err != nil {
		return err
	}
	b.Can = actionsFor(a, b)
	return httpx.OK(w, b)
}
