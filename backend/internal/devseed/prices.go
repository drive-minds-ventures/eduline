package devseed

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
)

// demoPrices lets the demo portal's made-up schools and programmes take the real price table: its schools join the rows
// of the real ones, and each row for a programme gets one for the demo's own (6101 bachelor, 6102 master, 6103 college).
// Once: whatever somebody then changes in Settings → Prices stays.
func demoPrices(ctx context.Context, d *deps.Deps) error {
	return pgx.BeginFunc(ctx, d.DB, func(tx pgx.Tx) error {
		var done bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from app.contract_prices where category_id = 9 and (3701 = any(school_ids) or program like '610_'))
			or exists (select 1 from app.contract_price_edits)`).Scan(&done); err != nil || done {
			return err
		}
		for first, ids := range map[int][]int{193: {3701, 3901, 4101, 4301, 4501}, 165: {3703}, 161: {3704, 3903, 4102, 4302, 4502}, 151: {3705}, 175: {3706}} {
			if _, err := tx.Exec(ctx, `update app.contract_prices set school_ids = school_ids || $2::int[] where category_id = 9 and $1 = any(school_ids)`, first, ids); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `insert into app.contract_prices (category_id, program, school_ids, product_id, price, discount)
			select 9, p.demo, c.school_ids, c.product_id, c.price, c.discount
			from app.contract_prices c join (values ('717', '6101'), ('719', '6102'), ('723', '6103')) p (live, demo) on p.live = c.program
			where c.category_id = 9`); err != nil {
			return err
		}
		// Our copy of the portal's lists is an hour old at most: read them again now, with the schools the demo got
		_, err := tx.Exec(ctx, `update app.crm_sync_state set checked_at = null where entity_type_id = 0`)
		return err
	})
}
