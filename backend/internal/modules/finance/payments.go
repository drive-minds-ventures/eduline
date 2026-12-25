package finance

// Payments: money that actually moved, by the day it moved. Fees received are recorded when accounting presses
// "Төлсөн" in the dashboard (crm/flow.go feePaid) or by hand here; budget items and payrolls are recorded when
// they are marked paid. The cash report is this table, so each line can be ticked off against the bank statement.
// It sits beside the income and expense report (reports.go), which stays by signing date.

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type Payment struct {
	InvoiceRef      string     `json:"invoiceRef,omitempty"`
	ID              int64      `json:"id"`
	Branch          string     `json:"branch"`
	Direction       string     `json:"direction"` // in | out
	Kind            string     `json:"kind"`      // fee | refund | budget | payroll | other
	Amount          float64    `json:"amount"`
	Currency        string     `json:"currency"`
	PaidOn          string     `json:"paidOn"`
	Method          string     `json:"method"` // "" | bank | cash | card | qpay | other
	Reference       string     `json:"reference"`
	Description     string     `json:"description"`
	BitrixDealID    *int64     `json:"bitrixDealId"`
	BudgetRequestID *int64     `json:"budgetRequestId"`
	PayrollRunID    *int64     `json:"payrollRunId"`
	Note            string     `json:"note"`
	CreatedBy       *string    `json:"createdBy"`
	CreatedAt       time.Time  `json:"createdAt"`
	VoidedAt        *time.Time `json:"voidedAt"`
	VoidReason      string     `json:"voidReason"`
}

var (
	paymentKinds   = []string{"fee", "refund", "budget", "payroll", "other"}
	paymentMethods = []string{"", "bank", "cash", "card", "qpay", "other"}
)

// paymentIn: what a person types for a payment; also the optional method and reference on "mark paid".
type paymentIn struct {
	Branch       string  `json:"branch"`
	Direction    string  `json:"direction"`
	Kind         string  `json:"kind"`
	Amount       float64 `json:"amount"`
	Currency     string  `json:"currency"`
	PaidOn       string  `json:"paidOn"`
	Method       string  `json:"method"`
	Reference    string  `json:"reference"`
	Description  string  `json:"description"`
	BitrixDealID *int64  `json:"bitrixDealId"`
	Note         string  `json:"note"`
}

// recordPayment writes one payment inside tx. budgetID and runID link it to what it paid.
func recordPayment(r *http.Request, tx pgx.Tx, actor string, p paymentIn, budgetID, runID *int64) (int64, error) {
	ctx := r.Context()
	if !slices.Contains(paymentMethods, p.Method) {
		return 0, httpx.BadRequest("method must be bank, cash, card, qpay or other")
	}
	// Money dated in a closed month is recorded on the first day of the first open month, keeping its date in the note.
	on, err := openDay(ctx, tx, p.Branch, p.PaidOn)
	if err != nil {
		return 0, err
	}
	if on != p.PaidOn {
		p.Note = movedNote(textIn(p.Note, 400), p.PaidOn)
		p.PaidOn = on
	}
	var id int64
	err = tx.QueryRow(ctx, `
		insert into app.fin_payments (branch, direction, kind, amount, currency, paid_on, method, reference, description,
		                              bitrix_deal_id, budget_request_id, payroll_run_id, note, created_by)
		values ($1, $2, $3, $4, $5, $6::date, $7, $8, $9, $10, $11, $12, $13, $14) returning id`,
		p.Branch, p.Direction, p.Kind, p.Amount, p.Currency, p.PaidOn, p.Method, textIn(p.Reference, 120), textIn(p.Description, 300),
		p.BitrixDealID, budgetID, runID, textIn(p.Note, 500), actor).Scan(&id)
	if err != nil {
		return 0, err
	}
	return id, audit.Log(ctx, tx, actor, "finance.payment.record", target("payment", id), p)
}

// GET /finance/payments?from=&to=&branch=&voided=1: the cash report, by the day the money moved, with totals per
// currency. Voided lines are left out of the totals and only listed when asked for.
func (m *Module) listPayments(w http.ResponseWriter, r *http.Request) error {
	seen, err := m.branchFilter(r)
	if err != nil {
		return err
	}
	from, to, err := dateRange(r, m.now())
	if err != nil {
		return err
	}
	withVoided := r.URL.Query().Get("voided") == "1"
	rows, err := m.d.DB.Query(r.Context(), `
		select id, branch, direction, kind, amount::float8, currency, to_char(paid_on, 'YYYY-MM-DD'), method, reference, description,
		       bitrix_deal_id, budget_request_id, payroll_run_id, note, created_by::text, created_at, voided_at, void_reason,
 coalesce((select i.reference from app.qpay_invoices i where i.ledger_id=fin_payments.id),'')
		from app.fin_payments
		where branch = any($1) and paid_on between $2 and $3 and ($4 or voided_at is null)
		order by paid_on, id`, seen, from, to, withVoided)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Payment{}
	type total struct {
		Currency string  `json:"currency"`
		In       float64 `json:"in"`
		Out      float64 `json:"out"`
		Net      float64 `json:"net"`
	}
	totals := map[string]*total{}
	var order []string
	var ids []string
	for rows.Next() {
		var p Payment
		if err := rows.Scan(&p.ID, &p.Branch, &p.Direction, &p.Kind, &p.Amount, &p.Currency, &p.PaidOn, &p.Method, &p.Reference, &p.Description,
			&p.BitrixDealID, &p.BudgetRequestID, &p.PayrollRunID, &p.Note, &p.CreatedBy, &p.CreatedAt, &p.VoidedAt, &p.VoidReason, &p.InvoiceRef); err != nil {
			return err
		}
		out = append(out, p)
		if p.CreatedBy != nil {
			ids = append(ids, *p.CreatedBy)
		}
		if p.VoidedAt != nil {
			continue
		}
		t := totals[p.Currency]
		if t == nil {
			t = &total{Currency: p.Currency}
			totals[p.Currency] = t
			order = append(order, p.Currency)
		}
		if p.Direction == "in" {
			t.In = fromCents(cents(t.In) + cents(p.Amount))
		} else {
			t.Out = fromCents(cents(t.Out) + cents(p.Amount))
		}
		t.Net = fromCents(cents(t.In) - cents(t.Out))
	}
	if err := rows.Err(); err != nil {
		return err
	}
	sum := []total{}
	for _, c := range order {
		sum = append(sum, *totals[c])
	}
	names, err := m.names(r.Context(), ids)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"rows": out, "totals": sum, "names": names})
}

// POST /finance/payments: record money received or paid that no other step records (a fee paid in Mongolia, a
// refund, rent). Accounting only.
func (m *Module) addPayment(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	var in paymentIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := validBranch(in.Branch); err != nil {
		return err
	}
	if !a.keepsBooks(in.Branch) {
		return httpx.ErrForbidden
	}
	if in.Direction != "in" && in.Direction != "out" {
		return httpx.BadRequest(`direction must be "in" or "out"`)
	}
	// Budget items and payrolls are recorded by their own "paid" step, so they aren't typed in twice.
	if !slices.Contains(paymentKinds, in.Kind) || in.Kind == "budget" || in.Kind == "payroll" {
		return httpx.BadRequest("kind must be fee, refund or other")
	}
	if err := validCurrency(in.Currency); err != nil {
		return err
	}
	amount, err := money(in.Amount)
	if err != nil {
		return err
	}
	if amount <= 0 {
		return httpx.BadRequest("amount must be more than 0")
	}
	in.Amount = amount
	if _, err := parseDate(in.PaidOn); err != nil {
		return err
	}
	if in.BitrixDealID != nil && *in.BitrixDealID <= 0 {
		in.BitrixDealID = nil
	}
	var id int64
	err = m.inTx(r.Context(), func(tx pgx.Tx) error {
		if in.Direction == "in" && in.Kind == "fee" && (m.d.Config.QPay.Mode == "mock" || m.d.Config.QPay.Mode == "bank") {
			var linked bool
			err := tx.QueryRow(r.Context(), `select exists(select 1 from app.qpay_invoices where retired_at is null and mode=$3 and
 ((journey->>'Deal')::bigint=$1 or ($2::text<>'' and upper($2) in (upper(reference),upper(provider_payment),substr(upper(provider_payment),6)))))`, in.BitrixDealID, strings.TrimSpace(in.Reference), m.d.Config.QPay.Mode).Scan(&linked)
			if err != nil {
				return err
			}
			if linked {
				return conflict("invoice_exists", "Confirm this fee on the invoice")
			}
		}
		id, err = recordPayment(r, tx, a.AccountID, in, nil, nil)
		return err
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, map[string]any{"id": id})
}

// POST /finance/payments/{id}/void {reason}: a wrong line is voided with a reason, never deleted. Accounting only,
// and not by the person who recorded it. A payroll's payment takes the payroll back to approved.
func (m *Module) voidPayment(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	var branch string
	var by *string
	var on time.Time
	if err := m.d.DB.QueryRow(r.Context(), `select branch, created_by::text, paid_on from app.fin_payments where id = $1`, id).Scan(&branch, &by, &on); err != nil {
		return httpx.ErrNotFound
	}
	if !a.keepsBooks(branch) {
		return httpx.ErrForbidden
	}
	if err := m.checkDayOpen(r.Context(), branch, on); err != nil {
		return err
	}
	if by != nil && *by == a.AccountID {
		return conflict("own_payment", "Someone other than the person who recorded this payment has to void it.")
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	reason := textIn(in.Reason, 500)
	if reason == "" {
		return httpx.BadRequest("write why this payment is voided")
	}
	err := m.inTx(r.Context(), func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `update app.fin_payments set voided_at = now(), voided_by = $2, void_reason = $3 where id = $1 and voided_at is null`,
			id, a.AccountID, reason)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return conflict("already_voided", "This payment is already voided.")
		}
		// Preserve the original receipt for audit, but release its bank transaction
		// and allow the student's next refresh to recover a still-due fee.
		if _, err := tx.Exec(r.Context(), `update app.qpay_invoices i set retired_at=now()
    from app.fin_payments p where p.id=$1 and i.ledger_id=p.id and p.method='bank'
    and i.mode in ('bank','mock') and i.provider_payment like 'bank-%'`, id); err != nil {
			return err
		}
		// A payroll whose payment is voided is no longer paid: back to approved, so the accountant can pay it again.
		if _, err := tx.Exec(r.Context(), `update app.fin_payroll_runs set status = 'approved', paid_by = null, paid_at = null
			where id = (select payroll_run_id from app.fin_payments where id = $1) and status = 'paid'`, id); err != nil {
			return err
		}
		return audit.Log(r.Context(), tx, a.AccountID, "finance.payment.void", target("payment", id), map[string]any{"reason": reason})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"ok": true})
}
