package finance

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
)

// ChildInvoice is a student's invoice as their parent reads it: what it is for, how much, and whether it is paid. No
// QR, link or staff detail; the account to transfer to is there while it is unpaid.
type ChildInvoice struct {
	ID          string           `json:"id"`
	Description string           `json:"description"`
	Reference   string           `json:"reference"`
	Amount      int64            `json:"amount"`
	Currency    string           `json:"currency"`
	CreatedAt   time.Time        `json:"createdAt"`
	PaidAt      *time.Time       `json:"paidAt"`
	Transfer    *config.Transfer `json:"transfer"`
}

// ChildInvoices are the student's invoices in this payment mode (config.QPay.Mode), unpaid first. A payment taken back
// by the accountant is left out.
func ChildInvoices(ctx context.Context, q *pgxpool.Pool, mode, student string) ([]ChildInvoice, error) {
	rows, err := q.Query(ctx, `select i.id::text, i.description, i.reference, i.amount, i.currency, i.created_at, i.paid_at,
			case when i.paid_at is null then i.transfer end
		from app.qpay_invoices i left join app.fin_payments p on p.id = i.ledger_id
		where i.mode = $1 and i.student_id = $2 and p.voided_at is null and not `+classSettledSQL+`
		order by i.paid_at is null desc, coalesce(i.paid_at, i.created_at) desc`, mode, student)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ChildInvoice, error) {
		var v ChildInvoice
		return v, r.Scan(&v.ID, &v.Description, &v.Reference, &v.Amount, &v.Currency, &v.CreatedAt, &v.PaidAt, &v.Transfer)
	})
	if out == nil {
		out = []ChildInvoice{}
	}
	return out, err
}
