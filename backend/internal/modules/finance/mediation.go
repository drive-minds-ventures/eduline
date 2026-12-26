package finance

// Mongolia's mediation fees (зуучлалын төлбөр): agreed at the visa step and paid there. The visa records in Bitrix24
// hold them; sync copies them here, so the income report can show each one on the day it became due and on the day it
// was paid. A day in a closed month moves to the first open day, and a line already in a closed month stays as it was.
// Months closed before the report had these fees were reported without them: those fees keep their own days and are left
// out, or years of them would land in the first open month.

import (
	"context"
	"math"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

func (m *Module) syncMediation(ctx context.Context) error {
	fees, err := m.feed.MediationFees(ctx)
	if err != nil {
		return httpx.NewError(http.StatusBadGateway, "bitrix_unavailable", "Bitrix24 didn't answer: "+err.Error())
	}
	closed, err := m.closedThrough(ctx, "mn")
	if err != nil {
		return err
	}
	// The first day after the months closed without these fees.
	var oldUntil time.Time
	if err := m.d.DB.QueryRow(ctx, `select coalesce(max(month) + interval '1 month', '0001-01-01')::date from app.fin_month_closes where branch = 'mn' and before_mediation`).Scan(&oldUntil); err != nil {
		return err
	}
	open := func(day time.Time) bool { return closed == nil || monthOf(day, "mn").After(*closed) }
	date := func(t time.Time) string { return t.In(Zone("mn")).Format("2006-01-02") }
	return m.inTx(ctx, func(tx pgx.Tx) error {
		seen := []int64{}
		for _, f := range fees {
			seen = append(seen, f.DealID)
			agreed := date(f.AgreedAt)
			if agreed >= oldUntil.Format("2006-01-02") {
				if agreed, err = openDay(ctx, tx, "mn", agreed); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, `insert into app.fin_mediation_fees (deal_id, item_id, team, currency, agreed_on, amount) values ($1, $2, $3, $4, $5::date, $6)
				on conflict (deal_id) do nothing`, f.DealID, f.ItemID, f.Team, f.Currency, agreed, f.Amount); err != nil {
				return err
			}
			var on time.Time
			var paidOn *time.Time
			var amount float64
			if err := tx.QueryRow(ctx, `select agreed_on, amount::float8, paid_on from app.fin_mediation_fees where deal_id = $1`, f.DealID).Scan(&on, &amount, &paidOn); err != nil {
				return err
			}
			if amount != float64(f.Amount) && open(on) {
				if _, err := tx.Exec(ctx, `update app.fin_mediation_fees set amount = $2 where deal_id = $1`, f.DealID, f.Amount); err != nil {
					return err
				}
			}
			switch {
			case f.PaidAt == nil && paidOn != nil && open(*paidOn):
				_, err = tx.Exec(ctx, `update app.fin_mediation_fees set paid_on = null, paid_amount = null where deal_id = $1`, f.DealID)
			case f.PaidAt != nil && (paidOn == nil || open(*paidOn)):
				// Bitrix24 keeps only a yes for D4: a payment recorded here says the day.
				_, err = tx.Exec(ctx, `update app.fin_mediation_fees set paid_amount = $2::numeric, paid_on = (select case when d.day < $5::date then d.day else app.fin_open_day('mn', d.day) end from (select coalesce(
					(select min(p.paid_on) from app.fin_payments p where p.bitrix_deal_id = $1 and p.kind = 'fee' and p.direction = 'in' and p.voided_at is null and p.amount = $2::numeric and p.currency = $4),
					paid_on, $3::date) as day) d) where deal_id = $1`, f.DealID, f.Amount, date(*f.PaidAt), f.Currency, oldUntil)
			}
			if err != nil {
				return err
			}
		}
		// Taken back in Bitrix24 before it was paid (the visa was refused, another fee type): off the report, or, once its
		// month is closed, taken off on the first open day.
		var since *string
		if closed != nil {
			s := closed.AddDate(0, 1, 0).Format("2006-01-02")
			since = &s
		}
		if _, err := tx.Exec(ctx, `delete from app.fin_mediation_fees where paid_on is null and deal_id <> all($1) and ($2::date is null or agreed_on >= $2::date)`, seen, since); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update app.fin_mediation_fees set gone_on = null where gone_on is not null and deal_id = any($1) and ($2::date is null or gone_on >= $2::date)`, seen, since); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `update app.fin_mediation_fees set gone_on = app.fin_open_day('mn', $2::date) where paid_on is null and gone_on is null and deal_id <> all($1)`, seen, date(m.now()))
		return err
	})
}

// mediationPaid: deal → the day its mediation fee was paid.
func (m *Module) mediationPaid(ctx context.Context) (map[int64]*time.Time, error) {
	rows, err := m.d.DB.Query(ctx, `select deal_id, to_char(paid_on, 'YYYY-MM-DD') from app.fin_mediation_fees where paid_on is not null`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]*time.Time{}
	for rows.Next() {
		var deal int64
		var day string
		if err := rows.Scan(&deal, &day); err != nil {
			return nil, err
		}
		at, err := dayIn(day, "mn")
		if err != nil {
			return nil, err
		}
		out[deal] = &at
	}
	return out, rows.Err()
}

// MediationLine is one mediation fee in the income report. When: "signed" (it became due, and counts in the period's
// income like the other fees; negative when it was taken back later) or "received" (the money came; shown, not added again).
type MediationLine struct {
	When     string  `json:"when"`
	Date     string  `json:"date"`
	Team     string  `json:"team"`
	Name     string  `json:"name"`
	DealID   int64   `json:"dealId"`
	Amount   float64 `json:"amount"` // with VAT
	NetOfVAT float64 `json:"netOfVat"`
	Currency string  `json:"currency"`
}

// mediationLines: the fees due and the fees received between two days.
func (m *Module) mediationLines(ctx context.Context, from, to time.Time, vatPct float64) ([]MediationLine, error) {
	rows, err := m.d.DB.Query(ctx, `
		select x.kind, to_char(x.day, 'YYYY-MM-DD'), f.team, coalesce(c.title, ''), f.deal_id, x.amount::float8, f.currency
		from app.fin_mediation_fees f left join app.fin_contracts c on c.bitrix_deal_id = f.deal_id
		cross join lateral (values ('signed', f.agreed_on, f.amount, f.agreed_on), ('received', f.paid_on, f.paid_amount, f.paid_on), ('signed', f.gone_on, -f.amount, f.agreed_on)) x(kind, day, amount, since)
		where x.day between $1::date and $2::date
		  and x.since >= (select coalesce(max(month) + interval '1 month', '0001-01-01')::date from app.fin_month_closes where branch = 'mn' and before_mediation)
		order by x.day, f.deal_id, x.kind desc`, from.Format("2006-01-02"), to.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MediationLine{}
	for rows.Next() {
		var l MediationLine
		if err := rows.Scan(&l.When, &l.Date, &l.Team, &l.Name, &l.DealID, &l.Amount, &l.Currency); err != nil {
			return nil, err
		}
		l.NetOfVAT = math.Round(l.Amount / (1 + vatPct/100))
		out = append(out, l)
	}
	return out, rows.Err()
}
