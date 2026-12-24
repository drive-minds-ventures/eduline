package kt

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

type bill struct {
	ID           string     `json:"id"`
	StudentID    string     `json:"studentId"`
	StudentName  string     `json:"studentName"`
	DealID       *string    `json:"dealId"`
	BillMonth    string     `json:"billMonth"` // YYYY-MM
	AmountKRW    int64      `json:"amountKrw"`
	DueOn        *string    `json:"dueOn"` // YYYY-MM-DD
	Phone        *string    `json:"phone"`
	State        string     `json:"state"` // due | marked_paid | withdrawn
	Overdue      bool       `json:"overdue"`
	NothingToPay bool       `json:"nothingToPay"`
	MarkedPaidAt *time.Time `json:"markedPaidAt"`
	HasReceipt   bool       `json:"hasReceipt"`
	Manual       bool       `json:"manual"` // added by hand, not from a sheet
	ImportID     *string    `json:"importId"`
	ImportRowNo  *int       `json:"importRowNo"`
	EditReason   string     `json:"editReason"`
	UpdatedAt    time.Time  `json:"updatedAt"`
	// RemindedAt: the last reminder about this bill (the hourly job's or the agent's), nil when there was none.
	RemindedAt *time.Time `json:"remindedAt"`

	// PaidBeforeKRW: what the student had marked paid when the amount changed. They owe the difference; on a bill
	// marked paid it is more than the new amount (they paid too much). Nil when there is none.
	PaidBeforeKRW *int64 `json:"paidBeforeKrw"`

	// NotReceived: staff set it back to unpaid because the money didn't come, and no receipt was sent since.
	NotReceived bool `json:"notReceived"`
	// CanUndoPaid: the student can still take "I paid" back (set in their own answers only).
	CanUndoPaid bool `json:"canUndoPaid"`

	month time.Time
	due   *time.Time
}

const billSelect = `
	select b.id::text, b.student_id::text, trim(concat_ws(' ', s.last_name, s.first_name)), b.deal_id::text, b.bill_month,
	       b.amount_krw, b.due_on, b.phone, b.state, b.marked_paid_at, b.receipt_key is not null, b.import_id is null,
	       b.import_id::text, b.import_row_no, b.edit_reason, b.updated_at, b.reminded_at, b.paid_before_krw, b.not_received_at is not null
	from app.kt_bills b join app.students s on s.account_id = b.student_id`

func (m *Module) scanBill(row pgx.Row) (bill, error) {
	var b bill
	err := row.Scan(&b.ID, &b.StudentID, &b.StudentName, &b.DealID, &b.month, &b.AmountKRW, &b.due, &b.Phone, &b.State,
		&b.MarkedPaidAt, &b.HasReceipt, &b.Manual, &b.ImportID, &b.ImportRowNo, &b.EditReason, &b.UpdatedAt, &b.RemindedAt, &b.PaidBeforeKRW, &b.NotReceived)
	if err != nil {
		return b, err
	}
	b.BillMonth = b.month.Format("2006-01")
	if b.due != nil {
		d := b.due.Format("2006-01-02")
		b.DueOn = &d
		b.Overdue = b.State == "due" && b.AmountKRW > 0 && b.due.Before(m.today())
	}
	b.NothingToPay = b.AmountKRW <= 0
	return b, nil
}

func (m *Module) collectBills(rows pgx.Rows, err error) ([]bill, error) {
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (bill, error) { return m.scanBill(r) })
	if out == nil {
		out = []bill{}
	}
	return out, err
}

// paidSoFar is what the student says they paid for a bill: its amount when it is marked paid, or what an earlier
// amount was when that one was.
func paidSoFar(amount int64, before *int64, marked bool) int64 {
	var paid int64
	if before != nil {
		paid = *before
	}
	if marked {
		paid = max(paid, amount)
	}
	return paid
}

// afterNewAmount: a bill's new amount never makes a payment disappear. Still less than it, the student owes the
// difference; covered, the bill stays marked paid. message is what the student is told (billMessage).
func afterNewAmount(amount, paid int64) (state string, before *int64, message string) {
	switch {
	case paid <= 0:
		return "due", nil, "changed"
	case amount > paid:
		return "due", &paid, "short"
	case amount == paid:
		return "marked_paid", nil, "covered"
	}
	return "marked_paid", &paid, "covered"
}

// payable is the SQL rule (on kt_bills b) for the bills a student can pay: every one still due, or with the
// "sheet carries earlier months" setting (bills.earlierUnpaid = hide) only the newest. $%d is earlierUnpaid = show.
const payable = `($%d or not exists (select 1 from app.kt_bills n
	where n.student_id = b.student_id and n.bill_month > b.bill_month and n.state <> 'withdrawn'))`

/* ───────────── Staff ───────────── */

// GET /admin/v1/kt/bills?month=YYYY-MM&state=due|marked_paid|withdrawn|overdue&q=
// The paid / not paid list for a month (the dashboard exports it to Excel).
func (m *Module) listBills(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	month, ok := parseMonth(q.Get("month"))
	if !ok {
		return httpx.BadRequest("month must be YYYY-MM")
	}
	where := []string{"b.bill_month = $1"}
	args := []any{month}
	switch st := q.Get("state"); st {
	case "":
	case "due", "marked_paid", "withdrawn":
		args = append(args, st)
		where = append(where, "b.state = $2")
	case "overdue":
		args = append(args, m.today())
		where = append(where, "b.state = 'due' and b.amount_krw > 0 and b.due_on < $2")
	default:
		return httpx.BadRequest("state must be due, marked_paid, withdrawn or overdue")
	}
	if s := strings.TrimSpace(q.Get("q")); s != "" {
		args = append(args, "%"+likeEscape(s)+"%", numberPattern(s))
		n := strconv.Itoa(len(args) - 1)
		where = append(where, "(s.first_name ilike $"+n+" or s.last_name ilike $"+n+" or coalesce(b.phone, '') like $"+strconv.Itoa(len(args))+")")
	}
	list, err := m.collectBills(m.d.DB.Query(r.Context(), billSelect+` where `+strings.Join(where, " and ")+
		` order by s.last_name, s.first_name limit 5000`, args...))
	if err != nil {
		return err
	}
	sum := map[string]int64{"due": 0, "marked_paid": 0, "overdue": 0, "count": int64(len(list))}
	for _, b := range list {
		if b.State == "withdrawn" || b.AmountKRW <= 0 {
			continue
		}
		owed := b.AmountKRW
		if b.State == "due" {
			paid := min(paidSoFar(0, b.PaidBeforeKRW, false), owed)
			owed -= paid
			sum["marked_paid"] += paid
		}
		sum[b.State] += owed
		if b.Overdue {
			sum["overdue"] += owed
		}
	}
	return httpx.OK(w, map[string]any{"items": list, "totals": sum})
}

// POST /admin/v1/kt/bills {studentId, month, amountKrw, dueOn, reason}
// A bill added by hand, for a student the sheet left out. The student is told, as for a sheet.
func (m *Module) addBill(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canWork() {
		return httpx.ErrForbidden
	}
	var in struct {
		StudentID string `json:"studentId"`
		Month     string `json:"month"`
		AmountKRW int64  `json:"amountKrw"`
		DueOn     string `json:"dueOn"`
		Reason    string `json:"reason"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	month, ok := parseMonth(in.Month)
	if !ok {
		return httpx.BadRequest("month must be YYYY-MM")
	}
	due, err := time.Parse("2006-01-02", in.DueOn)
	if err != nil {
		return httpx.BadRequest("dueOn must be YYYY-MM-DD")
	}
	if in.AmountKRW < 0 || in.AmountKRW > 100_000_000 {
		return httpx.BadRequest("amountKrw must be 0 to 100,000,000")
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" || len([]rune(in.Reason)) > 500 {
		return httpx.BadRequest("say why the bill is added by hand (at most 500 characters)")
	}
	if _, err := uuid.Parse(in.StudentID); err != nil {
		return httpx.BadRequest("studentId is required")
	}
	ctx := r.Context()
	var id string
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var dealID, phone *string
		err := tx.QueryRow(ctx, `
			select id::text, korean_number from app.kt_deals where student_id = $1
			order by (status not in ('cancelled', 'ended')) desc, created_at desc limit 1`, in.StudentID).Scan(&dealID, &phone)
		if db.IsNoRows(err) {
			return httpx.NewError(http.StatusBadRequest, "no_kt_number", "this student has no KT number")
		}
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `
			insert into app.kt_bills (deal_id, student_id, bill_month, amount_krw, due_on, phone, edited_by, edit_reason)
			values ($1, $2, $3, $4, $5, $6, $7, $8)
			on conflict (student_id, bill_month) do nothing returning id::text`,
			dealID, in.StudentID, month, in.AmountKRW, due, phone, a.AccountID, in.Reason).Scan(&id)
		if db.IsNoRows(err) {
			return httpx.NewError(http.StatusConflict, "bill_exists", "the student already has a bill for this month: change that one")
		}
		if err != nil {
			return err
		}
		if in.AmountKRW > 0 {
			if err := m.tellBill(ctx, tx, id, in.StudentID, month, "ready"); err != nil {
				return err
			}
		}
		return audit.Log(ctx, tx, a.AccountID, "kt.bill.add", id, in)
	})
	if err != nil {
		return err
	}
	b, err := m.scanBill(m.d.DB.QueryRow(ctx, billSelect+` where b.id = $1`, id))
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, b)
}

// PATCH /admin/v1/kt/bills/{id} {amountKrw?, dueOn?, state?, reason}
// A fix by hand, always with a reason. state can be set to due (clears a wrong "I paid"), marked_paid (KT
// confirmed the payment) or withdrawn. After a new amount the student owes what they haven't marked paid yet
// (afterNewAmount). Every change the student would notice is told: a new amount or due day, a bill withdrawn or
// brought back, and a payment that didn't arrive (marked_paid set back to due).
func (m *Module) patchBill(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canWork() {
		return httpx.ErrForbidden
	}
	var in struct {
		AmountKRW *int64  `json:"amountKrw"`
		DueOn     *string `json:"dueOn"`
		State     *string `json:"state"`
		Reason    string  `json:"reason"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" || len([]rune(in.Reason)) > 500 {
		return httpx.BadRequest("say why the bill is changed (at most 500 characters)")
	}
	if in.AmountKRW != nil && (*in.AmountKRW < 0 || *in.AmountKRW > 100_000_000) {
		return httpx.BadRequest("amountKrw must be 0 to 100,000,000")
	}
	var due *time.Time
	if in.DueOn != nil {
		d, err := time.Parse("2006-01-02", *in.DueOn)
		if err != nil {
			return httpx.BadRequest("dueOn must be YYYY-MM-DD")
		}
		due = &d
	}
	if in.State != nil && *in.State != "due" && *in.State != "marked_paid" && *in.State != "withdrawn" {
		return httpx.BadRequest("state must be due, marked_paid or withdrawn")
	}
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		return httpx.ErrNotFound
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		old, err := m.scanBill(tx.QueryRow(ctx, billSelect+` where b.id = $1 for update of b`, id))
		if db.IsNoRows(err) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		amount, state := old.AmountKRW, old.State
		markedAt := old.MarkedPaidAt
		newAmount := in.AmountKRW != nil && *in.AmountKRW != old.AmountKRW
		before := old.PaidBeforeKRW
		message := ""
		if newAmount {
			amount = *in.AmountKRW
			paid := paidSoFar(old.AmountKRW, before, markedAt != nil)
			state, before, message = afterNewAmount(amount, paid)
			switch {
			case state == "due":
				markedAt = nil
			case markedAt == nil:
				now := m.now()
				markedAt = &now
			}
			if old.State == "withdrawn" { // a withdrawn bill stays so until it is brought back on purpose
				state, message = old.State, ""
			}
		}
		if in.State != nil {
			state = *in.State
			switch state {
			case "marked_paid":
				if markedAt == nil {
					now := m.now()
					markedAt = &now
				}
			case "due":
				// The payment didn't arrive (or the mark was wrong): the whole amount is owed.
				markedAt, before = nil, nil
			}
			if state != old.State {
				message = map[string]string{"due": "ready", "withdrawn": "withdrawn", "marked_paid": ""}[state]
				if state == "due" && old.State == "marked_paid" {
					message = "not_received"
				}
			}
		}
		notReceived := message == "not_received"
		dueOn := old.due
		if due != nil {
			dueOn = due
		}
		if _, err := tx.Exec(ctx, `
			update app.kt_bills set amount_krw = $2, due_on = $3, state = $4, marked_paid_at = $5, edited_by = $6, edit_reason = $7, paid_before_krw = $8,
			       not_received_at = case when $9 then $10 else not_received_at end
			where id = $1`, id, amount, dueOn, state, markedAt, a.AccountID, in.Reason, before, notReceived, m.now()); err != nil {
			return err
		}
		if newAmount || (due != nil && !sameDay(old.due, due)) {
			if _, err := tx.Exec(ctx, `delete from app.kt_sent where key like $1`, "bill:"+id+":%"); err != nil {
				return err
			}
		}
		if message == "" && state == "due" && due != nil && !sameDay(old.due, due) {
			message = "due_day"
		}
		if message != "" && (amount > 0 || state == "withdrawn" && old.AmountKRW > 0) {
			if err := m.tellBill(ctx, tx, id, old.StudentID, old.month, message); err != nil {
				return err
			}
		}
		return audit.Log(ctx, tx, a.AccountID, "kt.bill.edit", id, map[string]any{
			"old": map[string]any{"amountKrw": old.AmountKRW, "dueOn": old.DueOn, "state": old.State},
			"new": map[string]any{"amountKrw": amount, "dueOn": dueOn, "state": state}, "reason": in.Reason})
	})
	if err != nil {
		return err
	}
	b, err := m.scanBill(m.d.DB.QueryRow(ctx, billSelect+` where b.id = $1`, id))
	if err != nil {
		return err
	}
	return httpx.OK(w, b)
}

// GET /admin/v1/kt/bills/{id}/receipt → a link to the student's receipt photo, for 10 minutes.
func (m *Module) billReceipt(w http.ResponseWriter, r *http.Request) error {
	// Receipts are for admins and the KT agent; accounting reads the bills and paid marks, not students' receipts.
	if !accessFrom(r.Context()).canSeeDeals() {
		return httpx.ErrForbidden
	}
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		return httpx.ErrNotFound
	}
	var key *string
	err := m.d.DB.QueryRow(r.Context(), `select receipt_key from app.kt_bills where id = $1`, id).Scan(&key)
	if db.IsNoRows(err) || (err == nil && key == nil) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	url, err := m.d.Storage.PresignGet(r.Context(), *key, 10*time.Minute)
	if err != nil {
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "")
	}
	return httpx.OK(w, map[string]string{"url": url})
}

/* ───────────── Student ───────────── */

type studentKT struct {
	Deal *studentDeal `json:"deal"`
	// Plans on sale, and whether the student can ask for one now.
	Plans   []plan      `json:"plans"`
	Request requestInfo `json:"request"`
	// Bill is the newest month's bill. One before it that is still due is in EarlierUnpaid, payable as well.
	Bill *bill `json:"bill"`
	// Earlier: the bills before, newest first (12 at most).
	Earlier []bill `json:"earlier"`
	// EarlierUnpaid: earlier bills not marked paid, unless the setting says KT's sheet already carries them.
	EarlierUnpaid []bill `json:"earlierUnpaid"`
	// PayTo is shown only to a student with a bill: who to pay and how.
	PayTo *PayTo `json:"payTo"`
	// PayToChangedOn: the account changed in the last 30 days; the app shows "the account changed on …".
	PayToChangedOn *string `json:"payToChangedOn"`
	Help           Help    `json:"help"`
	CanUndoPaid    bool    `json:"canUndoPaid"`
	// Offers: plan offers this student got that still show; OffersMuted: they turned offers off.
	Offers      []studentOffer `json:"offers"`
	OffersMuted bool           `json:"offersMuted"`
	// ChatUnread: the KT agent's messages the student hasn't read (the chat button's badge).
	ChatUnread int `json:"chatUnread"`
}

// GET /v1/kt — the student's own KT number and bills.
func (m *Module) studentHome(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	ctx := r.Context()
	out := studentKT{Earlier: []bill{}, EarlierUnpaid: []bill{}}
	s, err := m.settings(ctx, m.d.DB)
	if err != nil {
		return err
	}
	if out.Deal, err = m.studentDeal(ctx, m.d.DB, p.AccountID, s); err != nil {
		return err
	}
	if out.Plans, err = m.plansForSale(ctx, m.d.DB); err != nil {
		return err
	}
	if out.Request, err = m.requestState(ctx, m.d.DB, p.AccountID, s); err != nil {
		return err
	}
	if out.Offers, err = m.studentOffers(ctx, m.d.DB, p.AccountID); err != nil {
		return err
	}
	if out.OffersMuted, err = offersMuted(ctx, m.d.DB, p.AccountID); err != nil {
		return err
	}
	if out.ChatUnread, err = m.studentChatUnread(ctx, p.AccountID); err != nil {
		return err
	}
	// A withdrawn bill they had paid stays in the list, so the payment doesn't vanish.
	all, err := m.collectBills(m.d.DB.Query(ctx, billSelect+`
		where b.student_id = $1 and (b.state <> 'withdrawn' or b.marked_paid_at is not null or b.paid_before_krw is not null)
		order by b.bill_month desc limit 13`, p.AccountID))
	if err != nil {
		return err
	}
	out.Help = s.Help
	for _, b := range all {
		// Students don't see who edited or why, or the sheet row.
		b.EditReason, b.ImportID, b.ImportRowNo, b.StudentName = "", nil, nil, ""
		b.CanUndoPaid = m.canUndo(&b, s.Bills)
		if out.Bill == nil && b.State != "withdrawn" {
			out.Bill = &b
		} else {
			out.Earlier = append(out.Earlier, b)
		}
	}
	if out.Bill != nil {
		for _, b := range out.Earlier {
			if s.Bills.EarlierUnpaid == "show" && b.State == "due" && b.AmountKRW > 0 {
				out.EarlierUnpaid = append(out.EarlierUnpaid, b)
			}
		}
		out.CanUndoPaid = out.Bill.CanUndoPaid
		pt, at, err := m.payTo(ctx, m.d.DB)
		if err != nil {
			return err
		}
		if !pt.empty() {
			out.PayTo = &pt
			if at != nil && m.now().Sub(*at) < 30*24*time.Hour {
				on := at.In(seoul).Format("2006-01-02")
				out.PayToChangedOn = &on
			}
		}
	}
	return httpx.OK(w, out)
}

// canUndo: "I paid" can be taken back the same Seoul day, or within the hours the setting gives.
func (m *Module) canUndo(b *bill, rules BillRules) bool {
	if b == nil || b.State != "marked_paid" || b.MarkedPaidAt == nil {
		return false
	}
	if rules.MarkPaidUndoHours > 0 {
		return m.now().Sub(*b.MarkedPaidAt) < time.Duration(rules.MarkPaidUndoHours)*time.Hour
	}
	return b.MarkedPaidAt.In(seoul).Format("2006-01-02") == m.now().In(seoul).Format("2006-01-02")
}

// ownBill loads the caller's own bill (404 for anyone else's).
func (m *Module) ownBill(ctx context.Context, q querier, studentID, id string, lock bool) (bill, error) {
	if _, err := uuid.Parse(id); err != nil {
		return bill{}, httpx.ErrNotFound
	}
	sql := billSelect + ` where b.id = $1 and b.student_id = $2 and b.state <> 'withdrawn'`
	if lock {
		sql += ` for update of b`
	}
	b, err := m.scanBill(q.QueryRow(ctx, sql, id, studentID))
	if db.IsNoRows(err) {
		return b, httpx.ErrNotFound
	}
	return b, err
}

// POST /v1/kt/bills/{id}/paid — the student says they paid. It is their word, shown to staff as "marked paid";
// KT's next sheet is what shows the payment.
func (m *Module) markPaid(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		b, err := m.ownBill(ctx, tx, p.AccountID, id, true)
		if err != nil {
			return err
		}
		if b.State == "marked_paid" {
			return nil
		}
		if b.AmountKRW <= 0 {
			return httpx.NewError(http.StatusConflict, "nothing_to_pay", "this bill has nothing to pay")
		}
		if _, err := tx.Exec(ctx, `update app.kt_bills set state = 'marked_paid', marked_paid_at = $2 where id = $1`, id, m.now()); err != nil {
			return err
		}
		return audit.Log(ctx, tx, p.AccountID, "kt.bill.marked_paid", id, nil)
	})
	if err != nil {
		return err
	}
	return m.studentHome(w, r)
}

// DELETE /v1/kt/bills/{id}/paid — taken back (a mistake), the same day.
func (m *Module) undoPaid(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		b, err := m.ownBill(ctx, tx, p.AccountID, id, true)
		if err != nil {
			return err
		}
		if b.State != "marked_paid" {
			return nil
		}
		s, err := m.settings(ctx, tx)
		if err != nil {
			return err
		}
		if !m.canUndo(&b, s.Bills) {
			return httpx.NewError(http.StatusConflict, "undo_closed", "\"I paid\" can only be taken back the same day; ask the KT agent")
		}
		if _, err := tx.Exec(ctx, `
			update app.kt_bills set state = 'due', marked_paid_at = null,
			       -- paid more than the amount, and it was a mistake: nothing was paid
			       paid_before_krw = case when paid_before_krw < amount_krw then paid_before_krw end
			where id = $1`, id); err != nil {
			return err
		}
		return audit.Log(ctx, tx, p.AccountID, "kt.bill.unmarked_paid", id, nil)
	})
	if err != nil {
		return err
	}
	return m.studentHome(w, r)
}

// maxReceiptBytes: the design and the contract allow JPG, PNG, HEIC or PDF up to 20 MB.
const maxReceiptBytes = 20 << 20

var receiptTypes = map[string]string{
	"image/jpeg":      ".jpg",
	"image/png":       ".png",
	"image/webp":      ".webp",
	"application/pdf": ".pdf",
	"image/heic":      ".heic",
}

// receiptType reads the file's first bytes. Go can't recognise HEIC, so its ISO box ("ftyp" + brand) is read here.
func receiptType(prefix []byte) string {
	if len(prefix) >= 12 && string(prefix[4:8]) == "ftyp" {
		switch string(prefix[8:12]) {
		case "heic", "heix", "heim", "heis", "hevc", "hevx", "mif1", "msf1":
			return "image/heic"
		}
	}
	return http.DetectContentType(prefix)
}

// POST /v1/kt/bills/{id}/receipt (multipart: file) — a photo of the payment, optional, on a bill marked paid.
func (m *Module) uploadReceipt(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	if _, err := m.ownBill(ctx, m.d.DB, p.AccountID, id, false); err != nil {
		return err
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxReceiptBytes+(64<<10))
	if err := r.ParseMultipartForm(1 << 20); err != nil { //nolint:gosec // G120: the body is capped by MaxBytesReader above
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return httpx.NewError(http.StatusRequestEntityTooLarge, "file_too_large", "the file must be 20 MB or less")
		}
		return httpx.BadRequest("expected a multipart file")
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	file, header, err := r.FormFile("file")
	if err != nil {
		return httpx.BadRequest("file is required")
	}
	defer file.Close()
	if header.Size > maxReceiptBytes {
		return httpx.NewError(http.StatusRequestEntityTooLarge, "file_too_large", "the file must be 20 MB or less")
	}
	var prefix [512]byte
	n, readErr := io.ReadFull(file, prefix[:])
	if n == 0 || (readErr != nil && !errors.Is(readErr, io.ErrUnexpectedEOF)) {
		return httpx.BadRequest("file is empty or unreadable")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	ct := receiptType(prefix[:n])
	ext, ok := receiptTypes[ct]
	if !ok {
		return httpx.NewError(http.StatusUnsupportedMediaType, "unsupported_file", "send a JPG, PNG, HEIC, WebP or PDF")
	}
	key := storage.Key("kt-receipts", p.AccountID, "receipt"+ext)
	if err := m.d.Storage.Put(ctx, key, file, header.Size, ct); err != nil {
		slog.WarnContext(ctx, "kt: receipt storage failed", "err", err)
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "")
	}
	var oldKey *string
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		b, err := m.ownBill(ctx, tx, p.AccountID, id, true)
		if err != nil {
			return err
		}
		if b.AmountKRW <= 0 {
			return httpx.NewError(http.StatusConflict, "nothing_to_pay", "this bill has nothing to pay")
		}
		if err := tx.QueryRow(ctx, `select receipt_key from app.kt_bills where id = $1`, id).Scan(&oldKey); err != nil {
			return err
		}
		// A receipt says they paid: mark it, if they haven't.
		if _, err := tx.Exec(ctx, `
			update app.kt_bills set receipt_key = $2, receipt_at = $3, not_received_at = null,
			       state = 'marked_paid', marked_paid_at = coalesce(marked_paid_at, $3)
			where id = $1`, id, key, m.now()); err != nil {
			return err
		}
		return audit.Log(ctx, tx, p.AccountID, "kt.bill.receipt", id, nil)
	})
	if err != nil {
		_ = m.d.Storage.Delete(context.WithoutCancel(ctx), key)
		return err
	}
	if oldKey != nil {
		if err := m.d.Storage.Delete(ctx, *oldKey); err != nil {
			slog.WarnContext(ctx, "kt: old receipt not deleted", "err", err)
		}
	}
	return m.studentHome(w, r)
}
