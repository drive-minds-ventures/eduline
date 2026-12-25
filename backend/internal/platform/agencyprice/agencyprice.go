// Package agencyprice reads what the agency fee's packages cost (app.agency_prices, Settings → Prices) and when a
// student's fee is due.
package agencyprice

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/workhours"
)

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Days a student has to pay the agency fee, from the school's yes (D2 Mongolia) or the visa code (D4).
var Days = orgset.Number(orgset.Def{Key: "times.agency_fee_days", Group: "times", Unit: "days", Min: 1, Max: 60,
	Label: orgset.Text{MN: "Зуучлалын төлбөр төлөх хугацаа (ажлын өдөр)", EN: "Working days to pay the agency fee", KO: "중개 수수료 납부 기한(영업일)"},
	Hint: orgset.Text{MN: "D2 Монгол: сургуульд тэнцсэнээс хойш. D4: визний код эсвэл урилга ирснээс хойш. Гэрээнд 3 гэж бичсэн тул гэрээгээ сольж байж өөрчилнө.",
		EN: "D2 Mongolia: from the school's yes. D4: from the visa code or invitation. The contracts say 3, so change them first.",
		KO: "D2 몽골: 합격 후. D4: 비자 코드 또는 초청장 도착 후. 계약서에 3일로 되어 있으므로 계약서를 먼저 바꿔야 합니다."}}, 3)

// For is each package's price for the student of this deal: as it was when they signed, or when their contract was made
// if they didn't sign in the app; today's when neither is known (deal 0 too).
func For(ctx context.Context, q querier, deal int64) (bitrix.AgencyPrices, error) {
	rows, err := q.Query(ctx, `with at as (select coalesce(
			(select max(signed_at) from app.student_contracts where bitrix_deal_id = $1 and voided_at is null and training_class_id is null),
			(select max(made_at) from app.contract_app_documents where deal_id = $1), now()) as t)
		select p.option_id::text, coalesce((select c.amount from app.agency_price_changes c, at
			where c.option_id = p.option_id and c.valid_until > at.t order by c.valid_until limit 1), p.amount)
		from app.agency_prices p`, deal)
	if err != nil {
		return nil, err
	}
	out := bitrix.AgencyPrices{}
	var id string
	var amount int64
	_, err = pgx.ForEachRow(rows, []any{&id, &amount}, func() error { out[id] = amount; return nil })
	return out, err
}

// Deadline is the last day to pay, by the earliest of these records the fee started on; "" when it hasn't.
func Deadline(ctx context.Context, q querier, et int, items []int64) (string, error) {
	var at *time.Time
	err := q.QueryRow(ctx, `select min(started_at) from app.agency_fee_starts where entity_type_id = $1 and item_id = any($2)`, et, items).Scan(&at)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if at == nil {
		return "", nil
	}
	days, err := Days.Get(ctx, q)
	if err != nil {
		return "", err
	}
	// The Ulaanbaatar office's calendar: weekends and the holidays it entered don't count.
	office, err := workhours.Load(ctx, q, workhours.MN)
	if err != nil {
		return "", err
	}
	return office.AddWorkingDays(at.In(office.Location()), int(days)).Format(time.DateOnly), nil
}
