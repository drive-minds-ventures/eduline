package kt

// The commission report: what KT pays Eduline for each number, as the KT agent entered it on the deal. Admins and
// accounting read it; the KT agent enters commission on a deal but doesn't read it back (the design's roles).
// How KT pays Eduline isn't known yet (per deal, per active line or monthly), so the report lists deals signed in
// a period with the amount entered on each, and the totals per currency.

import (
	"math"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// commissionMaxDays: the longest period one report covers.
const commissionMaxDays = 400

type commissionRow struct {
	DealID   string   `json:"dealId"`
	Student  string   `json:"student"`
	Number   *string  `json:"koreanNumber"`
	Plan     *string  `json:"plan"` // the plan's name when the student asked, else the plan's name now
	Status   string   `json:"status"`
	SignedOn string   `json:"signedOn"`
	Amount   *float64 `json:"amount"` // null: not entered yet
	Currency *string  `json:"currency"`
}

type commissionTotal struct {
	Currency string  `json:"currency"`
	Amount   float64 `json:"amount"`
	Deals    int     `json:"deals"`
}

// GET /admin/v1/kt/commission?from=YYYY-MM-DD&to=YYYY-MM-DD — deals signed from..to (both days included; this
// month by default), cancelled ones left out unless commission was entered on them.
func (m *Module) commissionReport(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canReadCommission() {
		return httpx.ErrForbidden
	}
	today := m.today()
	from := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 1, -1)
	q := r.URL.Query()
	for _, p := range []struct {
		name string
		dst  *time.Time
	}{{"from", &from}, {"to", &to}} {
		if v := q.Get(p.name); v != "" {
			t, err := time.Parse(time.DateOnly, v)
			if err != nil {
				return httpx.BadRequest(p.name + " must be YYYY-MM-DD")
			}
			*p.dst = t
		}
	}
	if to.Before(from) {
		return httpx.BadRequest("to must be on or after from")
	}
	if to.Sub(from) > commissionMaxDays*24*time.Hour {
		return httpx.BadRequest("the period can be at most 400 days")
	}
	rows, err := m.d.DB.Query(r.Context(), `
		select d.id::text, trim(concat_ws(' ', s.last_name, s.first_name)), d.korean_number,
		       coalesce(nullif(d.plan_snapshot->>'nameMn', ''), p.name_mn), d.status, d.signed_on,
		       d.commission_amount::float8, d.commission_currency
		from app.kt_deals d
		join app.students s on s.account_id = d.student_id
		left join app.kt_plans p on p.id = d.plan_id
		where d.signed_on between $1 and $2 and (d.status <> 'cancelled' or d.commission_amount is not null)
		order by d.signed_on, s.last_name, s.first_name`, from, to)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (commissionRow, error) {
		var c commissionRow
		var signed time.Time
		err := r.Scan(&c.DealID, &c.Student, &c.Number, &c.Plan, &c.Status, &signed, &c.Amount, &c.Currency)
		c.SignedOn = signed.Format(time.DateOnly)
		return c, err
	})
	if err != nil {
		return err
	}
	if list == nil {
		list = []commissionRow{}
	}
	// Sums in cents, so 0.10 + 0.20 is 0.30 (amounts are stored with two decimals).
	totals := []commissionTotal{}
	cents := []int64{}
	missing := 0
	for _, c := range list {
		if c.Amount == nil || c.Currency == nil {
			missing++
			continue
		}
		i := 0
		for i < len(totals) && totals[i].Currency != *c.Currency {
			i++
		}
		if i == len(totals) {
			totals = append(totals, commissionTotal{Currency: *c.Currency})
			cents = append(cents, 0)
		}
		cents[i] += int64(math.Round(*c.Amount * 100))
		totals[i].Deals++
	}
	for i := range totals {
		totals[i].Amount = float64(cents[i]) / 100
	}
	return httpx.OK(w, map[string]any{"from": from.Format(time.DateOnly), "to": to.Format(time.DateOnly),
		"items": list, "totals": totals, "missing": missing})
}
