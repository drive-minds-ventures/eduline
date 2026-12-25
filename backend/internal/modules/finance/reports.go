package finance

// Hand-entered income and expenses, and the income and expense rows every report is built from. The rows come
// from four places, so nothing is entered twice:
//   - contracts signed (income: the deal's amount in Bitrix24) and Mongolia's mediation fees (mediation.go), source "contract"
//   - budget requests paid (expense: the amount paid, on the day paid), source "budget"
//   - approved payrolls (expense: each person's gross pay, on the month's last day), source "payroll"
//   - the ledger the accountant keeps by hand (anything else: rent, a refund, a course fee paid in cash), source "manual"
// The dashboard filters these rows and writes the Excel files (apps/admin/web/screens/Finance.tsx).

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type LedgerRow struct {
	ID          int64      `json:"id"`
	Branch      string     `json:"branch"`
	Team        string     `json:"team"`
	OnDate      string     `json:"onDate"`
	Direction   string     `json:"direction"`
	Category    string     `json:"category"`
	Amount      float64    `json:"amount"`
	Currency    string     `json:"currency"`
	Description string     `json:"description"`
	CreatedBy   *string    `json:"createdBy"`
	CreatedAt   time.Time  `json:"createdAt"`
	VoidedAt    *time.Time `json:"voidedAt"`
}

func dateRange(r *http.Request, now time.Time) (time.Time, time.Time, error) {
	q := r.URL.Query()
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 1, -1)
	var err error
	if s := q.Get("from"); s != "" {
		if from, err = parseDate(s); err != nil {
			return from, to, err
		}
	}
	if s := q.Get("to"); s != "" {
		if to, err = parseDate(s); err != nil {
			return from, to, err
		}
	}
	if to.Before(from) || to.Sub(from) > 3*366*24*time.Hour {
		return from, to, httpx.BadRequest("choose a range of at most three years")
	}
	return from, to, nil
}

func (m *Module) branchFilter(r *http.Request) ([]string, error) {
	a := accessFrom(r.Context())
	seen := a.seenBranches()
	if b := r.URL.Query().Get("branch"); b != "" {
		if !a.seesBranch(b) {
			return nil, httpx.ErrForbidden
		}
		seen = []string{b}
	}
	if len(seen) == 0 {
		return nil, httpx.ErrForbidden
	}
	return seen, nil
}

// GET /finance/ledger?from=&to=&branch=
func (m *Module) listLedger(w http.ResponseWriter, r *http.Request) error {
	seen, err := m.branchFilter(r)
	if err != nil {
		return err
	}
	from, to, err := dateRange(r, m.now())
	if err != nil {
		return err
	}
	rows, err := m.d.DB.Query(r.Context(), `
		select id, branch, team, to_char(on_date, 'YYYY-MM-DD'), direction, category, amount::float8, currency, description,
		       created_by::text, created_at, voided_at
		from app.fin_ledger where branch = any($1) and on_date between $2 and $3 order by on_date desc, id desc`, seen, from, to)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []LedgerRow{}
	for rows.Next() {
		var l LedgerRow
		if err := rows.Scan(&l.ID, &l.Branch, &l.Team, &l.OnDate, &l.Direction, &l.Category, &l.Amount, &l.Currency, &l.Description,
			&l.CreatedBy, &l.CreatedAt, &l.VoidedAt); err != nil {
			return err
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"rows": out})
}

// POST /finance/ledger {branch, team?, onDate, direction, category, amount, currency, description}
func (m *Module) addLedger(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	var in LedgerRow
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := validBranch(in.Branch); err != nil {
		return err
	}
	if !a.keepsBooks(in.Branch) {
		return httpx.ErrForbidden
	}
	if in.Direction != "income" && in.Direction != "expense" {
		return httpx.BadRequest(`direction must be "income" or "expense"`)
	}
	s, err := m.settings(r.Context())
	if err != nil {
		return err
	}
	cats := s.IncomeCategories
	if in.Direction == "expense" {
		cats = s.ExpenseCategories
	}
	if !slices.Contains(cats, in.Category) {
		return httpx.BadRequest("choose one of the categories")
	}
	if err := validCurrency(in.Currency); err != nil {
		return err
	}
	amount, err := money(in.Amount)
	if err != nil {
		return err
	}
	if _, err := parseDate(in.OnDate); err != nil {
		return err
	}
	var id int64
	err = m.inTx(r.Context(), func(tx pgx.Tx) error {
		// A line dated in a closed month goes on the first day of the first open month, keeping its date in the text.
		on, err := openDay(r.Context(), tx, in.Branch, in.OnDate)
		if err != nil {
			return err
		}
		desc := textIn(in.Description, 500)
		if on != in.OnDate {
			desc = movedNote(desc, in.OnDate)
		}
		in.OnDate, in.Description = on, desc
		if err := tx.QueryRow(r.Context(), `
			insert into app.fin_ledger (branch, team, on_date, direction, category, amount, currency, description, created_by)
			values ($1, $2, $3::date, $4, $5, $6, $7, $8, $9) returning id`,
			in.Branch, textIn(in.Team, 30), in.OnDate, in.Direction, in.Category, amount, in.Currency, desc, a.AccountID).Scan(&id); err != nil {
			return err
		}
		return audit.Log(r.Context(), tx, a.AccountID, "finance.ledger.add", target("ledger", id), in)
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, map[string]any{"id": id, "onDate": in.OnDate})
}

// POST /finance/ledger/{id}/void {note}: rows are never deleted, only voided (and left out of reports).
func (m *Module) voidLedger(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	var branch string
	var on time.Time
	if err := m.d.DB.QueryRow(r.Context(), `select branch, on_date from app.fin_ledger where id = $1`, id).Scan(&branch, &on); err != nil {
		return httpx.ErrNotFound
	}
	if !a.keepsBooks(branch) {
		return httpx.ErrForbidden
	}
	if err := m.checkDayOpen(r.Context(), branch, on); err != nil {
		return err
	}
	var in struct {
		Note string `json:"note"`
	}
	if r.ContentLength > 0 {
		if err := httpx.Decode(r, &in); err != nil {
			return err
		}
	}
	err := m.inTx(r.Context(), func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `update app.fin_ledger set voided_at = now(), voided_by = $2 where id = $1 and voided_at is null`, id, a.AccountID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return conflict("already_voided", "This row is already voided.")
		}
		return audit.Log(r.Context(), tx, a.AccountID, "finance.ledger.void", target("ledger", id), map[string]any{"note": textIn(in.Note, 500)})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"ok": true})
}

// ReportRow is one line of the income and expense report.
type ReportRow struct {
	Date        string  `json:"date"`
	Branch      string  `json:"branch"`
	Team        string  `json:"team"`
	Direction   string  `json:"direction"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Amount      float64 `json:"amount"`
	Currency    string  `json:"currency"`
	Source      string  `json:"source"` // contract | budget | payroll | manual
	Ref         string  `json:"ref"`
}

// GET /finance/reports/income-expense?from=&to=&branch=&team=
func (m *Module) incomeExpense(w http.ResponseWriter, r *http.Request) error {
	seen, err := m.branchFilter(r)
	if err != nil {
		return err
	}
	from, to, err := dateRange(r, m.now())
	if err != nil {
		return err
	}
	team := r.URL.Query().Get("team")
	ctx := r.Context()
	out := []ReportRow{}
	keep := func(row ReportRow) {
		if slices.Contains(seen, row.Branch) && (team == "" || row.Team == team) {
			out = append(out, row)
		}
	}

	// Contracts: income on the day signed (in the branch's zone); a deal whose fee is unpaid isn't income yet.
	end := to.AddDate(0, 0, 2) // zone margin; checked per row below
	// The signing row shows the amount as it was booked: an amount changed after its month closed is taken off here
	// and shown on its own day below.
	list, err := m.contracts(ctx, `c.signed_at >= $1 and c.signed_at < $2 and not c.fee_pending
		and (c.amount > 0 or exists (select 1 from app.fin_contract_adjustments x where x.contract_id = c.id))`, from.AddDate(0, 0, -1), end)
	if err != nil {
		return err
	}
	ids := make([]int64, len(list))
	for i, c := range list {
		ids[i] = c.ID
	}
	adjusted, err := m.adjustmentSums(ctx, ids)
	if err != nil {
		return err
	}
	for _, c := range list {
		day := c.SignedAt.In(Zone(c.Branch)).Format("2006-01-02")
		if day < from.Format("2006-01-02") || day > to.Format("2006-01-02") {
			continue
		}
		desc := c.Title
		if c.CancelledAt != nil {
			desc += " (цуцалсан " + c.CancelledAt.In(Zone(c.Branch)).Format("2006-01-02") + ")"
		}
		for _, b := range bookedAmounts(c, adjusted[c.ID]) {
			keep(ReportRow{Date: day, Branch: c.Branch, Team: c.Team, Direction: "income", Category: "service_fee", Description: desc,
				Amount: b.Amount, Currency: b.Currency, Source: "contract", Ref: refDeal(c)})
		}
	}

	// Amount changes to contracts signed in a closed month, on the day they were recorded.
	adjRows, err := m.d.DB.Query(ctx, `select contract_id, to_char(on_date, 'YYYY-MM-DD'), amount::float8, currency
		from app.fin_contract_adjustments where on_date between $1::date and $2::date order by on_date, id`,
		from.Format("2006-01-02"), to.Format("2006-01-02"))
	if err != nil {
		return err
	}
	type adj struct {
		id       int64
		day      string
		amount   float64
		currency string
	}
	var adjs []adj
	adjIDs := []int64{}
	for adjRows.Next() {
		var a adj
		if err := adjRows.Scan(&a.id, &a.day, &a.amount, &a.currency); err != nil {
			adjRows.Close()
			return err
		}
		adjs = append(adjs, a)
		adjIDs = append(adjIDs, a.id)
	}
	adjRows.Close()
	if err := adjRows.Err(); err != nil {
		return err
	}
	if len(adjs) > 0 {
		byID := map[int64]ContractRow{}
		cs, err := m.contracts(ctx, `c.id = any($1)`, adjIDs)
		if err != nil {
			return err
		}
		for _, c := range cs {
			byID[c.ID] = c
		}
		for _, a := range adjs {
			c, ok := byID[a.id]
			if !ok {
				continue
			}
			keep(ReportRow{Date: a.day, Branch: c.Branch, Team: c.Team, Direction: "income", Category: "service_fee",
				Description: "Дүнгийн өөрчлөлт: " + c.Title, Amount: a.amount, Currency: a.currency, Source: "contract", Ref: refDeal(c)})
		}
	}

	// Cancellations: the contract's income taken back on the day it was cancelled, so a period's income is what
	// stayed sold. The signing row above stays as it was, since a closed month's figures shouldn't change.
	cancelled, err := m.contracts(ctx, `c.cancelled_at >= $1 and c.cancelled_at < $2 and c.amount > 0 and not c.fee_pending`, from.AddDate(0, 0, -1), end)
	if err != nil {
		return err
	}
	for _, c := range cancelled {
		day := c.CancelledAt.In(Zone(c.Branch)).Format("2006-01-02")
		if day < from.Format("2006-01-02") || day > to.Format("2006-01-02") {
			continue
		}
		desc := "Цуцалсан: " + c.Title
		if c.CancelReason != "" {
			desc += " (" + c.CancelReason + ")"
		}
		keep(ReportRow{Date: day, Branch: c.Branch, Team: c.Team, Direction: "income", Category: "service_fee", Description: desc,
			Amount: -c.Amount, Currency: c.Currency, Source: "contract", Ref: refDeal(c)})
	}

	// Mongolia's mediation fees: income when they became due. The ones received are listed beside it, not added again.
	vat, err := VAT.Get(ctx, m.d.DB)
	if err != nil {
		return err
	}
	mediation := []MediationLine{}
	if slices.Contains(seen, "mn") {
		all, err := m.mediationLines(ctx, from, to, vat)
		if err != nil {
			return err
		}
		for _, l := range all {
			if team != "" && l.Team != team {
				continue
			}
			mediation = append(mediation, l)
			if l.When == "signed" {
				keep(ReportRow{Date: l.Date, Branch: "mn", Team: l.Team, Direction: "income", Category: "mediation_fee", Description: l.Name,
					Amount: l.Amount, Currency: l.Currency, Source: "contract", Ref: "deal:" + strconv.FormatInt(l.DealID, 10)})
			}
		}
	}

	// Budget requests paid.
	rows, err := m.d.DB.Query(ctx, `
		select id, branch, team, category, title, vendor, paid_amount::float8, currency, to_char(paid_on, 'YYYY-MM-DD')
		from app.fin_budget_requests where status = 'paid' and paid_on between $1 and $2`, from, to)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var row ReportRow
		var vendor string
		if err := rows.Scan(&id, &row.Branch, &row.Team, &row.Category, &row.Description, &vendor, &row.Amount, &row.Currency, &row.Date); err != nil {
			rows.Close()
			return err
		}
		if vendor != "" {
			row.Description += ", " + vendor
		}
		row.Direction, row.Source, row.Ref = "expense", "budget", "budget:"+strconv.FormatInt(id, 10)
		keep(row)
	}
	rows.Close()

	// Approved payrolls whose month ends in the range.
	rows, err = m.d.DB.Query(ctx, `
		select branch, month, lines from app.fin_payroll_runs
		where status in ('approved', 'paid') and (month + interval '1 month' - interval '1 day')::date between $1 and $2`, from, to)
	if err != nil {
		return err
	}
	type runRow struct {
		branch string
		month  time.Time
		lines  []byte
	}
	var runs []runRow
	for rows.Next() {
		var x runRow
		if err := rows.Scan(&x.branch, &x.month, &x.lines); err != nil {
			rows.Close()
			return err
		}
		runs = append(runs, x)
	}
	rows.Close()
	for _, x := range runs {
		var lines []PayLine
		if err := json.Unmarshal(x.lines, &lines); err != nil {
			return err
		}
		day := x.month.AddDate(0, 1, -1).Format("2006-01-02")
		for _, l := range lines {
			if l.Gross <= 0 {
				continue
			}
			keep(ReportRow{Date: day, Branch: x.branch, Direction: "expense", Category: "salary", Description: l.Name,
				Amount: float64(l.Gross), Currency: l.Currency, Source: "payroll", Ref: "payroll:" + x.branch + ":" + monthKey(x.month)})
		}
	}

	// The hand-kept ledger.
	rows, err = m.d.DB.Query(ctx, `
		select id, branch, team, to_char(on_date, 'YYYY-MM-DD'), direction, category, description, amount::float8, currency
		from app.fin_ledger where voided_at is null and on_date between $1 and $2`, from, to)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var row ReportRow
		if err := rows.Scan(&id, &row.Branch, &row.Team, &row.Date, &row.Direction, &row.Category, &row.Description, &row.Amount, &row.Currency); err != nil {
			rows.Close()
			return err
		}
		row.Source, row.Ref = "manual", "ledger:"+strconv.FormatInt(id, 10)
		keep(row)
	}
	rows.Close()

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].Direction > out[j].Direction // income first
	})
	return httpx.OK(w, map[string]any{"rows": out, "from": from.Format("2006-01-02"), "to": to.Format("2006-01-02"), "summary": summarize(out),
		"mediation": mediation, "vatPct": vat})
}

func refDeal(c ContractRow) string {
	if c.BitrixDealID != nil {
		return "deal:" + strconv.FormatInt(*c.BitrixDealID, 10)
	}
	return "contract:" + strconv.FormatInt(c.ID, 10)
}

// Summary per currency: income, expense and what is left, and each category's total.
type Summary struct {
	Currency   string             `json:"currency"`
	Income     float64            `json:"income"`
	Expense    float64            `json:"expense"`
	Net        float64            `json:"net"`
	ByCategory map[string]float64 `json:"byCategory"`
}

func summarize(rows []ReportRow) []Summary {
	type sums struct {
		income, expense int64
		cat             map[string]int64
	}
	by := map[string]*sums{}
	for _, r := range rows {
		s := by[r.Currency]
		if s == nil {
			s = &sums{cat: map[string]int64{}}
			by[r.Currency] = s
		}
		c := cents(r.Amount)
		if r.Direction == "income" {
			s.income += c
		} else {
			s.expense += c
		}
		s.cat[r.Direction+":"+r.Category] += c
	}
	out := []Summary{}
	for cur, s := range by {
		sum := Summary{Currency: cur, Income: fromCents(s.income), Expense: fromCents(s.expense), Net: fromCents(s.income - s.expense),
			ByCategory: map[string]float64{}}
		for k, v := range s.cat {
			sum.ByCategory[k] = fromCents(v)
		}
		out = append(out, sum)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Currency < out[j].Currency })
	return out
}

type currencyAmount struct {
	Amount   float64
	Currency string
}

// adjustmentSums: per contract and currency, the amount changes booked after the contract's month closed.
func (m *Module) adjustmentSums(ctx context.Context, ids []int64) (map[int64]map[string]float64, error) {
	out := map[int64]map[string]float64{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := m.d.DB.Query(ctx, `select contract_id, currency, sum(amount)::float8 from app.fin_contract_adjustments
		where contract_id = any($1) group by contract_id, currency`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var cur string
		var sum float64
		if err := rows.Scan(&id, &cur, &sum); err != nil {
			return nil, err
		}
		if out[id] == nil {
			out[id] = map[string]float64{}
		}
		out[id][cur] = sum
	}
	return out, rows.Err()
}

// bookedAmounts: what a contract's signing row showed, which is its amount now less the later changes, per currency.
func bookedAmounts(c ContractRow, adjusted map[string]float64) []currencyAmount {
	if len(adjusted) == 0 {
		if c.Amount > 0 {
			return []currencyAmount{{c.Amount, c.Currency}}
		}
		return nil
	}
	booked := map[string]float64{}
	if c.Amount > 0 {
		booked[c.Currency] = c.Amount
	}
	for cur, sum := range adjusted {
		booked[cur] -= sum
	}
	curs := make([]string, 0, len(booked))
	for cur := range booked {
		curs = append(curs, cur)
	}
	slices.Sort(curs)
	out := []currencyAmount{}
	for _, cur := range curs {
		if v := math.Round(booked[cur]*100) / 100; math.Abs(v) >= 0.005 {
			out = append(out, currencyAmount{v, cur})
		}
	}
	return out
}
