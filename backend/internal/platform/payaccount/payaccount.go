// Package payaccount reads the company account a student transfers their fee to: one per programme, the one its
// contract prints (app.payment_accounts).
package payaccount

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
)

// Account is where the money goes; Number is free text, as the contract prints it.
type Account struct{ Bank, Number, Holder, Currency string }

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// For is the account of a deal pipeline (3 academy, 5 language, 7 university from Mongolia, 9 from Korea), nil when it
// has none.
func For(ctx context.Context, q querier, category int) (*Account, error) {
	var a Account
	err := q.QueryRow(ctx, `select bank_name, account_number, account_name, currency from app.payment_accounts
		where category_id = $1`, category).Scan(&a.Bank, &a.Number, &a.Holder, &a.Currency)
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}
