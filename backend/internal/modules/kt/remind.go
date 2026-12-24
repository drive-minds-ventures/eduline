package kt

import (
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// remindMax: the most bills one call can name (without a list it is the whole month).
const remindMax = 500

func overdueText(month time.Time) (title, body string) {
	return "KT-ийн төлбөр", fmt.Sprintf("%d-р сарын KT-ийн төлбөрийн хугацаа өнгөрсөн байна. Төлсөн бол аппаас \"Төлсөн\" гэж тэмдэглээрэй.", int(month.Month()))
}

// remindText is a bill's reminder on a given day. No amount and no account, as in every KT push.
func remindText(b bill, today time.Time) (title, body string) {
	switch {
	case b.Overdue:
		return overdueText(b.month)
	case b.due == nil:
		return billReadyText(b.month)
	case sameDay(b.due, &today):
		return dueTodayText()
	}
	return dueSoonText(*b.due)
}

// POST /admin/v1/kt/bills/remind {month, billIds?} → {sent, skipped, notDue}
//
// The agent reminds students now, on top of the automatic reminders: the listed bills of the month, or without a
// list every unpaid one. Only bills still due with something to pay are reminded, and none twice on one Seoul day
// (the "bill is ready" message and the automatic reminder count too): those are skipped.
// notDue counts the listed bills with nothing left to pay there (paid in the meantime, withdrawn, or an earlier
// month KT's newer sheet already carries: bills.earlierUnpaid).
func (m *Module) remindBills(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canWork() {
		return httpx.ErrForbidden
	}
	var in struct {
		Month   string   `json:"month"`
		BillIDs []string `json:"billIds"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	month, ok := parseMonth(in.Month)
	if !ok {
		return httpx.BadRequest("month must be YYYY-MM")
	}
	if in.BillIDs != nil && len(in.BillIDs) == 0 || len(in.BillIDs) > remindMax {
		return httpx.BadRequest("billIds: 1 to 500 bills, or leave it out for every unpaid bill of the month")
	}
	for _, id := range in.BillIDs {
		if uuid.Validate(id) != nil {
			return httpx.BadRequest("billIds: unknown bill")
		}
	}
	ctx := r.Context()
	set, err := m.settings(ctx, m.d.DB)
	if err != nil {
		return err
	}
	today := m.today()
	sent, skipped, notDue := 0, 0, 0
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		// Locked, so two presses at once send one reminder.
		list, err := m.collectBills(tx.Query(ctx, billSelect+`
			where b.bill_month = $1 and ($2::uuid[] is null or b.id = any($2::uuid[]))
			  and b.state = 'due' and b.amount_krw > 0 and `+fmt.Sprintf(payable, 3)+`
			order by b.id for update of b`, month, in.BillIDs, set.Bills.EarlierUnpaid == "show"))
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			select id::text from app.kt_bills where bill_month = $1 and state = 'due'
			  and ((ready_notified_at at time zone 'Asia/Seoul')::date = $2::date or (reminded_at at time zone 'Asia/Seoul')::date = $2::date)`,
			month, today)
		if err != nil {
			return err
		}
		told := map[string]bool{}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, id := range ids {
			told[id] = true
		}
		var reminded []string
		for _, b := range list {
			if told[b.ID] {
				continue
			}
			title, body := remindText(b, today)
			if err := m.notif.NotifyTx(ctx, tx, b.StudentID, "app", title, body, map[string]any{"route": billRoute, "ktBillId": b.ID}); err != nil {
				return err
			}
			reminded = append(reminded, b.ID)
		}
		sent, skipped = len(reminded), len(list)-len(reminded)
		if in.BillIDs != nil {
			notDue = len(in.BillIDs) - len(list)
		}
		if sent == 0 {
			return nil
		}
		if _, err := tx.Exec(ctx, `update app.kt_bills set reminded_at = $2 where id = any($1::uuid[])`, reminded, m.now()); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "kt.bill.remind", month.Format("2006-01"), map[string]any{"bills": reminded})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]int{"sent": sent, "skipped": skipped, "notDue": notDue})
}
