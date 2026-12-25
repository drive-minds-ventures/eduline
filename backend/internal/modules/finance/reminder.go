package finance

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

const reminderJob = "finance.invoice.remind"

type invoiceNotifier interface {
	NotifyTx(context.Context, pgx.Tx, string, string, string, string, map[string]any) error
}

// Schedule only on the original insert. Use the database clock even for bulk issuance.
func scheduleReminder(ctx context.Context, tx pgx.Tx, id string) error {
	_, err := tx.Exec(ctx, `insert into app.jobs(kind,payload,run_at)
 select $2,to_jsonb(id::text),created_at + interval '168 hours'
 from app.qpay_invoices where id=$1`, id, reminderJob)
	return err
}

func (m *Module) remindInvoice(ctx context.Context, raw json.RawMessage) error {
	var id string
	if err := json.Unmarshal(raw, &id); err != nil {
		return err
	}
	mode := m.d.Config.QPay.Mode
	if mode == "" || mode == "off" {
		return nil
	}
	return m.inTx(ctx, func(tx pgx.Tx) error {
		// Serialize against payment, cancellation and duplicate job deliveries.
		// The JSON lookup also works on installations preceding invoice retirement.
		var student string
		err := tx.QueryRow(ctx, `select i.student_id::text from app.qpay_invoices i
 join app.accounts a on a.id=i.student_id
 where i.id=$1 and i.mode=$2 and a.deleted_at is null
 and i.created_at <= now()-interval '168 hours'
 and i.paid_at is null and i.ledger_id is null and (to_jsonb(i)->>'retired_at') is null
 for update of i`, id, mode).Scan(&student)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		var sent bool
		if err := tx.QueryRow(ctx, `select exists(select 1 from app.notifications where account_id=$1
 and data->>'invoiceId'=$2 and data->>'event'='invoice.week')`, student, id).Scan(&sent); err != nil || sent {
			return err
		}
		title := "Төлбөрийн сануулга"
		if mode == "mock" || mode == "sandbox" {
			title = "Туршилт · " + title
		}
		return m.notif.NotifyTx(ctx, tx, student, "app", title,
			"Нэхэмжлэхийн төлөвөө «Төлбөр» хэсгээс шалгана уу. Хэрэв төлсөн бол дахин төлөх шаардлагагүй.",
			map[string]any{"route": "/payments", "invoiceId": id, "event": "invoice.week"})
	})
}
