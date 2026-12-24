package kt

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// Student messages. They never carry an amount or an account number: a push shows on a locked screen.
func billReadyText(month time.Time) (title, body string) {
	return "KT-ийн төлбөр", fmt.Sprintf("%d-р сарын KT-ийн төлбөрийн мэдээлэл ирлээ. Дүн, төлөх дансаа аппаас харна уу.", int(month.Month()))
}

func billChangedText(month time.Time) (title, body string) {
	return "KT-ийн төлбөр өөрчлөгдлөө",
		fmt.Sprintf("%d-р сарын KT-ийн төлбөрийн дүн өөрчлөгдлөө. Шинэ дүнгээ аппаас харна уу.", int(month.Month()))
}

// dueSoonText: "Your KT bill is due on Dec 25". Pushes show on the lock screen, so no amount and no account.
func dueSoonText(dueOn time.Time) (title, body string) {
	return "KT-ийн төлбөр", fmt.Sprintf("KT-ийн төлбөр %d-р сарын %d-нд төлөгдөнө. Төлсөн бол аппаас \"Төлсөн\" гэж тэмдэглээрэй.",
		int(dueOn.Month()), dueOn.Day())
}

func dueTodayText() (title, body string) {
	return "KT-ийн төлбөр", "KT-ийн төлбөр төлөх хугацаа өнөөдөр дуусна. Төлсөн бол аппаас \"Төлсөн\" гэж тэмдэглээрэй."
}

// billRoute is the student app's KT screen, where the bill is.
const billRoute = "/partners/kt"

// POST /admin/v1/kt/imports/{id}/publish {confirmSameFile}
//
// One transaction: the month's bills are made from the matched rows, the sheet published before for the month (if
// any) is marked replaced, and each student is told. A bill whose amount didn't change keeps its "I paid" mark;
// after a changed amount the student owes only what they haven't marked paid (afterNewAmount). Bills the old sheet made for
// students no longer on the sheet are withdrawn. A number the KT agent linked to a student who had another number
// becomes the student's number, and the old one moves to their past numbers.
func (m *Module) publishImport(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canWork() {
		return httpx.ErrForbidden
	}
	var in struct {
		ConfirmSameFile bool `json:"confirmSameFile"`
	}
	if r.ContentLength != 0 {
		if err := httpx.Decode(r, &in); err != nil {
			return err
		}
	}
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	var made, changed, withdrawn int
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		x, err := m.loadImport(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if x.Status != "draft" {
			return httpx.NewError(http.StatusConflict, "not_draft", "this sheet is already "+x.Status)
		}
		if !x.ColumnMap.complete() {
			return httpx.NewError(http.StatusConflict, "columns_incomplete", "choose the number, amount and due date columns first")
		}
		// One publish per month at a time: lock the month's published sheet, if there is one.
		var prevID *string
		if err := tx.QueryRow(ctx, `select id::text from app.kt_imports where bill_month = $1 and status = 'published' for update`, x.month).Scan(&prevID); err != nil && !db.IsNoRows(err) {
			return err
		}
		if err := m.recompute(ctx, tx, id); err != nil {
			return err
		}
		rv, err := m.buildReview(ctx, tx, x)
		if err != nil {
			return err
		}
		if len(rv.NeedsDecision) > 0 {
			return httpx.NewError(http.StatusConflict, "rows_need_decision",
				fmt.Sprintf("%d rows need a student or to be ignored first", len(rv.NeedsDecision))).With("rows", rv.NeedsDecision)
		}
		if rv.SameFileAs != nil && !in.ConfirmSameFile {
			return httpx.NewError(http.StatusConflict, "same_file",
				"this is the same file as the "+rv.SameFileAs.BillMonth+" sheet; confirm it is the "+x.BillMonth+" sheet").With("sameFileAs", rv.SameFileAs.ID)
		}
		if rv.Counts["matched"] == 0 {
			return httpx.NewError(http.StatusConflict, "no_rows", "no row on this sheet is matched to a student")
		}

		// Numbers that changed: a row the KT agent linked, whose number isn't the student's yet.
		today := m.today()
		for _, row := range rv.Rows {
			if row.Match != "matched" || !row.Linked || row.Phone == "" || row.Deal == nil || row.Deal.Number == row.Phone || row.Deal.Status == "cancelled" || row.Deal.Status == "ended" {
				continue
			}
			var taken bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from app.kt_deals where korean_number = $1 and status not in ('cancelled', 'ended'))`, row.Phone).Scan(&taken); err != nil {
				return err
			}
			if taken {
				continue // another student's number: the bill goes where the agent linked it, the number stays
			}
			if err := changeNumber(ctx, tx, row.Deal.ID, row.Deal.Number, row.Phone, today, a.AccountID); err != nil {
				return err
			}
		}

		// Bills.
		students := map[string]bool{}
		for _, row := range rv.Rows {
			if row.Match != "matched" || row.Deal == nil || row.Amount == nil {
				continue
			}
			students[row.Deal.StudentID] = true
			res, err := m.putBill(ctx, tx, x, row, a.AccountID)
			if err != nil {
				return err
			}
			switch res {
			case "made":
				made++
			case "changed":
				changed++
			}
		}
		if prevID != nil {
			rows, err := tx.Query(ctx, `
				update app.kt_bills set state = 'withdrawn', edited_by = $2, edit_reason = 'Шинэ хүснэгтэд байхгүй'
				where import_id = $1 and state <> 'withdrawn' and not (student_id = any($3))
				returning id::text, student_id::text, amount_krw`, *prevID, a.AccountID, keys(students))
			if err != nil {
				return err
			}
			list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[goneBill])
			if err != nil {
				return err
			}
			withdrawn = len(list)
			if err := m.tellWithdrawn(ctx, tx, list, x.month); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `update app.kt_imports set status = 'replaced' where id = $1`, *prevID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			update app.kt_imports set status = 'published', published_by = $2, published_at = now(), replaces_id = $3
			where id = $1`, id, a.AccountID, prevID); err != nil {
			return err
		}
		// Offer this column map for next month's sheet.
		if err := putSetting(ctx, tx, "sheet", x.ColumnMap, a.AccountID); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "kt.import.publish", id, map[string]any{
			"month": x.BillMonth, "replaces": prevID, "billsMade": made, "billsChanged": changed, "billsWithdrawn": withdrawn,
			"confirmedSameFile": rv.SameFileAs != nil})
	})
	if err != nil {
		return err
	}
	return m.writeReview(w, r, id, http.StatusOK)
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// changeNumber gives a deal a new number and keeps the old one as a past number.
func changeNumber(ctx context.Context, tx pgx.Tx, dealID, old, number string, today time.Time, by string) error {
	if old != "" {
		if _, err := tx.Exec(ctx, `
			insert into app.kt_numbers (deal_id, number, to_on, added_by) values ($1, $2, $3, $4)
			on conflict (deal_id, number) do update set to_on = excluded.to_on`, dealID, old, today, by); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `update app.kt_deals set korean_number = $2, version = version + 1 where id = $1`, dealID, number); err != nil {
		return err
	}
	return audit.Log(ctx, tx, by, "kt.deal.number", dealID, map[string]string{"old": old, "new": number})
}

// putBill makes or updates one student's bill for the month from a sheet row: "made", "changed", "kept".
func (m *Module) putBill(ctx context.Context, tx pgx.Tx, x importInfo, row rowOut, by string) (string, error) {
	var (
		id, state string
		amount    int64
		notified  bool
		paid      bool // marked paid, also before it was withdrawn
		before    *int64
		oldDue    *time.Time
	)
	err := tx.QueryRow(ctx, `
		select id::text, state, amount_krw, ready_notified_at is not null, marked_paid_at is not null, paid_before_krw, due_on from app.kt_bills
		where student_id = $1 and bill_month = $2 for update`, row.Deal.StudentID, x.month).Scan(&id, &state, &amount, &notified, &paid, &before, &oldDue)
	phone := nullable(row.Phone)
	switch {
	case db.IsNoRows(err):
		if err := tx.QueryRow(ctx, `
			insert into app.kt_bills (deal_id, student_id, bill_month, amount_krw, due_on, phone, import_id, import_row_no, edited_by)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9) returning id::text`,
			row.Deal.ID, row.Deal.StudentID, x.month, *row.Amount, row.DueOn, phone, x.ID, row.RowNo, by).Scan(&id); err != nil {
			return "", err
		}
		if *row.Amount > 0 {
			if err := m.tellBill(ctx, tx, id, row.Deal.StudentID, x.month, "ready"); err != nil {
				return "", err
			}
		}
		return "made", nil
	case err != nil:
		return "", err
	}
	if amount == *row.Amount && (state != "withdrawn" || paid) {
		// Same amount: the "I paid" mark stays, or comes back when the sheet before this one was withdrawn.
		if _, err := tx.Exec(ctx, `
			update app.kt_bills set deal_id = $2, due_on = $3, phone = $4, import_id = $5, import_row_no = $6, edited_by = $7, edit_reason = '',
			       state = case when state = 'withdrawn' then 'marked_paid' else state end
			where id = $1`, id, row.Deal.ID, row.DueOn, phone, x.ID, row.RowNo, by); err != nil {
			return "", err
		}
		if state == "withdrawn" && amount > 0 {
			return "kept", m.tellBill(ctx, tx, id, row.Deal.StudentID, x.month, "restored")
		}
		if state != "due" || sameDay(oldDue, row.DueOn) || amount <= 0 {
			return "kept", nil
		}
		// Still to pay, on another day: reminders start over and the student is told the new day.
		if _, err := tx.Exec(ctx, `delete from app.kt_sent where key like $1`, "bill:"+id+":%"); err != nil {
			return "", err
		}
		return "kept", m.tellBill(ctx, tx, id, row.Deal.StudentID, x.month, "due_day")
	}
	newState, before, message := afterNewAmount(*row.Amount, paidSoFar(amount, before, paid))
	if message == "changed" && (!notified || state == "withdrawn") {
		message = "ready"
	}
	if _, err := tx.Exec(ctx, `
		update app.kt_bills set deal_id = $2, amount_krw = $3, due_on = $4, phone = $5, import_id = $6, import_row_no = $7,
		       state = $9, marked_paid_at = case when $9 = 'marked_paid' then coalesce(marked_paid_at, $11) end,
		       paid_before_krw = $10, edited_by = $8, edit_reason = ''
		where id = $1`, id, row.Deal.ID, *row.Amount, row.DueOn, phone, x.ID, row.RowNo, by, newState, before, m.now()); err != nil {
		return "", err
	}
	// Messages already sent about the old amount (reminders) may go out again for the new one.
	if _, err := tx.Exec(ctx, `delete from app.kt_sent where key like $1`, "bill:"+id+":%"); err != nil {
		return "", err
	}
	if *row.Amount > 0 {
		if err := m.tellBill(ctx, tx, id, row.Deal.StudentID, x.month, message); err != nil {
			return "", err
		}
	}
	return "changed", nil
}

// billMessage is what the student is told about a bill. No amount and no account, as in every KT push.
func billMessage(kind string, month time.Time, due *time.Time) (title, body string) {
	n := int(month.Month())
	switch kind {
	case "changed":
		return billChangedText(month)
	case "short":
		return "KT-ийн төлбөр өөрчлөгдлөө", fmt.Sprintf("%d-р сарын KT-ийн төлбөрийн дүн нэмэгдсэн. "+
			"Та өмнө төлсөн гэж тэмдэглэсэн тул зөвхөн зөрүүг төлнө. Аппаас харна уу.", n)
	case "covered":
		return "KT-ийн төлбөр өөрчлөгдлөө", fmt.Sprintf("%d-р сарын KT-ийн төлбөрийн дүн өөрчлөгдсөн. "+
			"Таны төлсөн дүн хүрэлцэж байгаа тул нэмж төлөхгүй. Илүү төлсөн бол KT-ийн агенттай холбогдоорой.", n)
	case "due_day":
		if due != nil {
			return "KT-ийн төлбөр төлөх өдөр өөрчлөгдлөө",
				fmt.Sprintf("%d-р сарын KT-ийн төлбөрийг %d-р сарын %d-нд төлнө.", n, int(due.Month()), due.Day())
		}
	case "withdrawn":
		return "KT-ийн төлбөр хүчингүй боллоо", fmt.Sprintf("%d-р сарын KT-ийн төлбөрийг төлөх шаардлагагүй. "+
			"Аль хэдийн төлсөн бол KT-ийн агенттай холбогдоорой.", n)
	case "restored":
		return "KT-ийн төлбөр дахин хүчинтэй боллоо", fmt.Sprintf("%d-р сарын KT-ийн төлбөр зөв байжээ. "+
			"Таныг төлсөн гэж тэмдэглэсэн хэвээр тул дахин төлөх шаардлагагүй.", n)
	case "not_received":
		return "KT-ийн төлбөр орж ирээгүй байна", fmt.Sprintf("%d-р сарын KT-ийн төлбөр орж ирээгүй байна. "+
			"Шилжүүлгээ шалгаад KT-ийн агенттай холбогдоорой.", n)
	}
	return billReadyText(month)
}

// goneBill is a bill just withdrawn.
type goneBill struct {
	ID, Student string
	Amount      int64
}

// tellWithdrawn tells each student whose bill was withdrawn: they may be about to pay it.
func (m *Module) tellWithdrawn(ctx context.Context, tx pgx.Tx, list []goneBill, month time.Time) error {
	for _, b := range list {
		if b.Amount <= 0 {
			continue
		}
		if err := m.tellBill(ctx, tx, b.ID, b.Student, month, "withdrawn"); err != nil {
			return err
		}
	}
	return nil
}

// tellBill puts one of billMessage's messages in the student's inbox, with a push.
func (m *Module) tellBill(ctx context.Context, tx pgx.Tx, billID, studentID string, month time.Time, kind string) error {
	var due *time.Time
	if err := tx.QueryRow(ctx, `select due_on from app.kt_bills where id = $1`, billID).Scan(&due); err != nil {
		return err
	}
	title, body := billMessage(kind, month, due)
	if err := m.notif.NotifyTx(ctx, tx, studentID, "app", title, body, map[string]any{"route": billRoute, "ktBillId": billID}); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `update app.kt_bills set ready_notified_at = $2 where id = $1`, billID, m.now())
	return err
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// POST /admin/v1/kt/imports/{id}/withdraw {reason}
//
// A draft is set aside. A published sheet's bills are withdrawn: students are told, no longer see them and get no
// reminder. Nothing is published for the month until a sheet is published again.
func (m *Module) withdrawImport(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canWork() {
		return httpx.ErrForbidden
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" || len([]rune(in.Reason)) > 500 {
		return httpx.BadRequest("say why the sheet is withdrawn (at most 500 characters)")
	}
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		x, err := m.loadImport(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if x.Status != "draft" && x.Status != "published" {
			return httpx.NewError(http.StatusConflict, "not_withdrawable", "this sheet is already "+x.Status)
		}
		var n int64
		if x.Status == "published" {
			rows, err := tx.Query(ctx, `
				update app.kt_bills set state = 'withdrawn', edited_by = $2, edit_reason = $3
				where import_id = $1 and state <> 'withdrawn'
				returning id::text, student_id::text, amount_krw`, id, a.AccountID, "Хүснэгтийг хүчингүй болгосон: "+in.Reason)
			if err != nil {
				return err
			}
			list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[goneBill])
			if err != nil {
				return err
			}
			n = int64(len(list))
			if err := m.tellWithdrawn(ctx, tx, list, x.month); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			update app.kt_imports set status = 'withdrawn', withdrawn_by = $2, withdrawn_at = now(), withdraw_reason = $3
			where id = $1`, id, a.AccountID, in.Reason); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "kt.import.withdraw", id, map[string]any{"reason": in.Reason, "was": x.Status, "billsWithdrawn": n})
	})
	if err != nil {
		return err
	}
	return m.writeReview(w, r, id, http.StatusOK)
}
