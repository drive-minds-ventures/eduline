package finance

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
)

// IssueClassInvoice makes the invoice for a training class's next payment (training/periods.go), which accounting then
// confirms like any other. It returns "" where the app doesn't take payments by itself (off, or QPay's own gateway, whose
// invoices accounting makes), or the training centre has no bank account set: the student is still told.
func IssueClassInvoice(ctx context.Context, tx pgx.Tx, q config.QPay, student, ref, description string, amount int64) (string, error) {
	if q.Mode != "bank" && q.Mode != "mock" {
		return "", nil
	}
	var transfer *config.Transfer
	if q.Mode == "bank" {
		var err error
		if transfer, err = bankTransfer(ctx, tx, 3, "MNT"); err != nil || transfer == nil {
			return "", err
		}
	}
	id := uuid.NewString()
	if err := tx.QueryRow(ctx, `insert into app.qpay_invoices(id,mode,student_id,issued_by,reference,amount,description,provider_id,callback_key,qr,links,currency,transfer)
 values($1,$2,$3,$3,$4,$5,$6,$7,$8,'','[]','MNT',$9) on conflict(mode,reference) do update set reference=excluded.reference returning id::text`,
		id, q.Mode, student, ref, amount, textIn(description, 150), q.Mode+"-"+id, uuid.NewString(), transfer).Scan(&id); err != nil {
		return "", err
	}
	return id, audit.Log(ctx, tx, "", "finance.class.issue", "invoice:"+id, map[string]any{"amount": amount, "reference": ref})
}
