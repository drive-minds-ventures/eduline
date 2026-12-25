package finance

// The contracts bonuses are paid on. Most come from Bitrix24 (sync): a deal at its pipeline's success stage is a
// signed contract, in the month it moved there, credited to the deal's responsible person. A Seoul deal that went
// ahead before the student paid is held as fee_pending (no bonus, no income) until the fee date is filled, and then
// counts from the fee date, moved into the first open payroll month if that month is already approved; a deal we hold as signed
// that later sits at a failure stage is cancelled, in the month it moved there. The accountant can add one by hand,
// credit it to someone else, leave it out of bonuses, or mark it cancelled; each change is logged.

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type ContractRow struct {
	ID           int64      `json:"id"`
	Source       string     `json:"source"`
	BitrixDealID *int64     `json:"bitrixDealId"`
	CategoryID   *int       `json:"categoryId"`
	Team         string     `json:"team"`
	Branch       string     `json:"branch"`
	Title        string     `json:"title"`
	BitrixUserID *int64     `json:"bitrixUserId"`
	EmployeeID   *string    `json:"employeeId"` // set by hand
	CreditedTo   *string    `json:"creditedTo"` // who the bonus goes to (EmployeeID, else the Bitrix24 user's employee)
	CreditedName string     `json:"creditedName"`
	Amount       float64    `json:"amount"`
	Currency     string     `json:"currency"`
	SignedAt     time.Time  `json:"signedAt"`
	CancelledAt  *time.Time `json:"cancelledAt"`
	CancelReason string     `json:"cancelReason"`
	Excluded     bool       `json:"excluded"`
	FeePending   bool       `json:"feePending"` // at the success stage but the fee isn't paid: not counted yet
	Note         string     `json:"note"`
	// BonusBasis: "signed" (the bonus counts in the month of signing), or "paid" or "visa" (only once the mediation fee is
	// paid or the student's visa is approved, from BonusAt). BonusOnCancel: cancelling the contract took the bonus back
	// (the team's rule when it was cancelled, bonus_rules.go). BonusLostAt: accepted by a university but decided to enrol in none, so the bonus is taken back then,
	// unless the accountant keeps it (BonusKept). Income doesn't depend on any of these.
	BonusBasis      string     `json:"bonusBasis"`
	BonusAt         *time.Time `json:"bonusAt"`
	BonusLostAt     *time.Time `json:"bonusLostAt"`
	BonusLostReason string     `json:"bonusLostReason"` // the universities that accepted them
	BonusKept       bool       `json:"bonusKept"`
	BonusOnCancel   bool       `json:"bonusOnCancel"`
	// Code: the code of the newest contract our app made for the deal (D2KR2709-000001), "" when none.
	Code string `json:"code"`
}

const contractSelect = `
	select c.id, c.source, c.bitrix_deal_id, c.category_id, c.team, c.title, c.bitrix_user_id, c.employee_id::text,
	       coalesce(c.employee_id, e.id)::text, coalesce(ce.name, e.name, ''),
	       c.amount::float8, c.currency, c.signed_at, c.cancelled_at, c.cancel_reason, c.excluded, c.fee_pending, c.note,
	       c.bonus_basis, c.bonus_at, c.bonus_lost_at, c.bonus_lost_reason, c.bonus_kept, c.bonus_on_cancel,
	       coalesce((select d.code from app.contract_app_documents d where d.deal_id = c.bitrix_deal_id and d.code is not null order by d.id desc limit 1), '')
	from app.fin_contracts c
	left join app.fin_employees e on c.employee_id is null and e.bitrix_user_id = c.bitrix_user_id
	left join app.fin_employees ce on ce.id = c.employee_id`

func scanContract(row pgx.Row) (ContractRow, error) {
	var c ContractRow
	err := row.Scan(&c.ID, &c.Source, &c.BitrixDealID, &c.CategoryID, &c.Team, &c.Title, &c.BitrixUserID, &c.EmployeeID,
		&c.CreditedTo, &c.CreditedName, &c.Amount, &c.Currency, &c.SignedAt, &c.CancelledAt, &c.CancelReason, &c.Excluded, &c.FeePending, &c.Note,
		&c.BonusBasis, &c.BonusAt, &c.BonusLostAt, &c.BonusLostReason, &c.BonusKept, &c.BonusOnCancel, &c.Code)
	c.Branch = BranchOfTeam(c.Team)
	return c, err
}

// bonusDates: when the contract's bonus is earned and when it is taken back; false while it isn't earned yet.
func (c ContractRow) bonusDates() (earned time.Time, lost *time.Time, ok bool) {
	earned = c.SignedAt
	if c.BonusOnCancel {
		lost = c.CancelledAt
	}
	if c.BonusBasis != onSigned {
		if c.BonusAt == nil {
			return earned, lost, false
		}
		if c.BonusAt.After(earned) {
			earned = *c.BonusAt
		}
	}
	if c.BonusLostAt != nil && !c.BonusKept && (lost == nil || c.BonusLostAt.Before(*lost)) {
		lost = c.BonusLostAt
	}
	return earned, lost, true
}

func (m *Module) contracts(ctx context.Context, where string, args ...any) ([]ContractRow, error) {
	rows, err := m.d.DB.Query(ctx, contractSelect+" where "+where+" order by c.signed_at desc, c.id desc", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ContractRow{}
	for rows.Next() {
		c, err := scanContract(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GET /finance/contracts?from=YYYY-MM-DD&to=YYYY-MM-DD (signed or cancelled in [from, to]), team=, q= (search, any month)
func (m *Module) listContracts(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.anyFinance() {
		return httpx.ErrForbidden
	}
	q := r.URL.Query()
	to := m.now()
	from := to.AddDate(0, -3, 0)
	var err error
	if s := q.Get("from"); s != "" {
		if from, err = parseDate(s); err != nil {
			return err
		}
	}
	if s := q.Get("to"); s != "" {
		if to, err = parseDate(s); err != nil {
			return err
		}
		to = to.AddDate(0, 0, 1)
	}
	var list []ContractRow
	if text := strings.TrimSpace(q.Get("q")); text != "" {
		// A search looks at every month: a contract code (or part of one), the student's name or the deal's number.
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(text) + "%"
		list, err = m.contracts(r.Context(), `c.title ilike $1 or c.bitrix_deal_id::text = $2 or exists (select 1 from app.contract_app_documents d
			where d.deal_id = c.bitrix_deal_id and d.code ilike $1)`, like, text)
	} else {
		list, err = m.contracts(r.Context(), `(c.signed_at >= $1 and c.signed_at < $2) or (c.cancelled_at >= $1 and c.cancelled_at < $2)
			or (c.bonus_at >= $1 and c.bonus_at < $2) or (c.bonus_lost_at >= $1 and c.bonus_lost_at < $2)`, from, to)
	}
	if err != nil {
		return err
	}
	out := []ContractRow{}
	team := q.Get("team")
	for _, c := range list {
		if a.seesBranch(c.Branch) && (team == "" || c.Team == team) {
			out = append(out, c)
		}
	}
	var last *time.Time
	if err := m.d.DB.QueryRow(r.Context(), `select max(synced_at) from app.fin_contracts`).Scan(&last); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"contracts": out, "lastSync": last, "feed": m.feed != nil})
}

type contractIn struct {
	Team         string   `json:"team"`
	Title        string   `json:"title"`
	EmployeeID   *string  `json:"employeeId"`
	Amount       *float64 `json:"amount"`
	Currency     string   `json:"currency"`
	SignedOn     string   `json:"signedOn"` // YYYY-MM-DD
	CancelledOn  *string  `json:"cancelledOn"`
	CancelReason *string  `json:"cancelReason"`
	Excluded     *bool    `json:"excluded"`
	BonusKept    *bool    `json:"bonusKept"` // keep a bonus that would be taken back (bonusLostAt)
	Note         *string  `json:"note"`
}

// dayIn: noon on that day in the branch's zone (so it lands in the right month whatever the zone).
func dayIn(s, branch string) (time.Time, error) {
	d, err := parseDate(s)
	if err != nil {
		return d, err
	}
	return time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, Zone(branch)), nil
}

// POST /finance/contracts: a contract Bitrix24 doesn't have (or doesn't show as signed).
func (m *Module) addContract(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	var in contractIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Team == "" || textIn(in.Title, 200) == "" || in.EmployeeID == nil {
		return httpx.BadRequest("team, student and who signed are needed")
	}
	branch := BranchOfTeam(in.Team)
	if !a.keepsBooks(branch) {
		return httpx.ErrForbidden
	}
	signed, err := dayIn(in.SignedOn, branch)
	if err != nil {
		return err
	}
	// Signed in a closed month: counted on the first day of the first open month, with the date kept in the note.
	closed, err := m.closedThrough(r.Context(), branch)
	if err != nil {
		return err
	}
	if closed != nil && !monthOf(signed, branch).After(*closed) {
		next := closed.AddDate(0, 1, 0)
		note := movedNote(textIn(deref(in.Note), 400), signed.In(Zone(branch)).Format("2006-01-02"))
		in.Note = &note
		signed = time.Date(next.Year(), next.Month(), 1, 12, 0, 0, 0, Zone(branch))
	}
	if _, err := m.employee(r.Context(), *in.EmployeeID); err != nil {
		return err
	}
	amount := 0.0
	if in.Amount != nil && *in.Amount > 0 {
		if amount, err = money(*in.Amount); err != nil {
			return err
		}
	}
	var id int64
	err = m.inTx(r.Context(), func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), `
			insert into app.fin_contracts (source, team, title, employee_id, amount, currency, signed_at, note)
			values ('manual', $1, $2, $3::uuid, $4, $5, $6, $7) returning id`,
			textIn(in.Team, 30), textIn(in.Title, 200), *in.EmployeeID, amount, textIn(in.Currency, 3), signed, textIn(deref(in.Note), 500)).Scan(&id); err != nil {
			return err
		}
		return audit.Log(r.Context(), tx, a.AccountID, "finance.contract.add", target("contract", id), in)
	})
	if err != nil {
		return err
	}
	rows, err := m.contracts(r.Context(), "c.id = $1", id)
	if err != nil || len(rows) == 0 {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, rows[0])
}

// PATCH /finance/contracts/{id} {employeeId?, excluded?, bonusKept?, note?, cancelledOn?, cancelReason?}
// cancelledOn "" un-cancels. Signed and cancelled dates inside an approved payroll can't move; a contract signed in one
// can still be cancelled on a later day. Only a field whose value changes is checked, as the form sends them all.
func (m *Module) patchContract(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	rows, err := m.contracts(r.Context(), "c.id = $1", id)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return httpx.ErrNotFound
	}
	c := rows[0]
	if !a.keepsBooks(c.Branch) {
		return httpx.ErrForbidden
	}
	var in contractIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	before := c
	ctx := r.Context()
	if (in.EmployeeID != nil && *in.EmployeeID != deref(c.EmployeeID)) || (in.Excluded != nil && *in.Excluded != c.Excluded) {
		// Who gets the bonus, and whether it counts, are settled once the payroll of the month it counts in is approved.
		if earned, _, ok := c.bonusDates(); ok {
			if err := m.checkContractOpen(ctx, c.Branch, monthOf(earned, c.Branch)); err != nil {
				return err
			}
		}
	}
	if in.EmployeeID != nil {
		if *in.EmployeeID == "" {
			c.EmployeeID = nil
		} else {
			if _, err := m.employee(ctx, *in.EmployeeID); err != nil {
				return err
			}
			c.EmployeeID = in.EmployeeID
		}
	}
	if in.Excluded != nil {
		c.Excluded = *in.Excluded
	}
	if in.BonusKept != nil && *in.BonusKept != c.BonusKept {
		if c.BonusLostAt == nil {
			return httpx.BadRequest("this contract's bonus isn't being taken back")
		}
		if err := m.checkContractOpen(ctx, c.Branch, monthOf(*c.BonusLostAt, c.Branch)); err != nil {
			return err
		}
		c.BonusKept = *in.BonusKept
	}
	if in.Note != nil {
		c.Note = textIn(*in.Note, 500)
	}
	// The same day sent again changes nothing, so it isn't checked either.
	day := ""
	if c.CancelledAt != nil {
		day = c.CancelledAt.In(Zone(c.Branch)).Format("2006-01-02")
	}
	if in.CancelReason != nil && c.CancelledAt != nil {
		c.CancelReason = textIn(*in.CancelReason, 300)
	}
	if in.CancelledOn != nil && *in.CancelledOn != day {
		if c.CancelledAt != nil {
			if err := m.checkContractOpen(ctx, c.Branch, monthOf(*c.CancelledAt, c.Branch)); err != nil {
				return err
			}
		}
		if *in.CancelledOn == "" {
			c.CancelledAt, c.CancelReason = nil, ""
		} else {
			t, err := dayIn(*in.CancelledOn, c.Branch)
			if err != nil {
				return err
			}
			if t.Before(c.SignedAt) {
				return httpx.BadRequest("a contract can't be cancelled before it was signed")
			}
			if m.checkContractOpen(ctx, c.Branch, monthOf(t, c.Branch)) != nil {
				first, err := m.firstOpenMoment(ctx, c.Branch, t)
				if err != nil {
					return err
				}
				return conflict("month_locked", "The payroll for "+monthKey(monthOf(t, c.Branch))+" is already approved. Choose a cancellation day from "+first.In(Zone(c.Branch)).Format("2006-01-02")+" on.")
			}
			rule, err := m.bonusRule(ctx, c.Team)
			if err != nil {
				return err
			}
			c.CancelledAt, c.BonusOnCancel = &t, rule.Cancelled
			c.CancelReason = textIn(deref(in.CancelReason), 300)
		}
	}
	err = m.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update app.fin_contracts set employee_id = $2::uuid, excluded = $3, note = $4, cancelled_at = $5, cancel_reason = $6, bonus_kept = $7, bonus_on_cancel = $8 where id = $1`,
			c.ID, c.EmployeeID, c.Excluded, c.Note, c.CancelledAt, c.CancelReason, c.BonusKept, c.BonusOnCancel); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "finance.contract.update", target("contract", c.ID), map[string]any{"before": before, "change": in})
	})
	if err != nil {
		return err
	}
	rows, err = m.contracts(ctx, "c.id = $1", id)
	if err != nil || len(rows) == 0 {
		return err
	}
	return httpx.OK(w, rows[0])
}

// monthOf: the first of the month t falls in, in the branch's zone, as a plain date.
func monthOf(t time.Time, branch string) time.Time {
	l := t.In(Zone(branch))
	return time.Date(l.Year(), l.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// SyncResult says what a sync changed.
type SyncResult struct {
	Added     int    `json:"added"`
	Pending   int    `json:"pending"` // held until the fee is paid
	Paid      int    `json:"paid"`    // held before, now paid and counted
	Cancelled int    `json:"cancelled"`
	Restored  int    `json:"restored"`
	Updated   int    `json:"updated"`
	Earned    int    `json:"earned"` // bonuses that count from now on (the visa came)
	Lost      int    `json:"lost"`   // bonuses taken back (accepted, enrolled nowhere)
	Error     string `json:"error,omitempty"`
}

// POST /finance/contracts/sync
func (m *Module) syncContracts(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.Admin && len(a.Accountant) == 0 {
		return httpx.ErrForbidden
	}
	res, err := m.sync(r.Context(), a.AccountID)
	if err != nil {
		return err
	}
	return httpx.OK(w, res)
}

// sync reads the last 13 months of signed contracts from Bitrix24, and checks every one we hold as signed.
// A cancellation that would land in an already approved payroll month is booked on the first day of the next open
// month instead, so approved months never change.
func (m *Module) sync(ctx context.Context, actor string) (SyncResult, error) {
	var res SyncResult
	if m.feed == nil {
		return res, httpx.NewError(http.StatusServiceUnavailable, "no_feed", "Bitrix24 is not connected.")
	}
	since := m.now().AddDate(0, -13, 0)
	open, pending := []int64{}, []int64{}
	rows, err := m.d.DB.Query(ctx, `select bitrix_deal_id, fee_pending from app.fin_contracts where source = 'bitrix' and bitrix_deal_id is not null and cancelled_at is null`)
	if err != nil {
		return res, err
	}
	for rows.Next() {
		var id int64
		var held bool
		if err := rows.Scan(&id, &held); err != nil {
			rows.Close()
			return res, err
		}
		open = append(open, id)
		if held {
			pending = append(pending, id)
		}
	}
	rows.Close()
	deals, err := m.feed.ContractDeals(ctx, since, open, pending)
	if err != nil {
		return res, httpx.NewError(http.StatusBadGateway, "bitrix_unavailable", "Bitrix24 didn't answer: "+err.Error())
	}
	teamRules := map[string]BonusRule{}
	for _, d := range deals {
		if _, ok := teamRules[d.Team]; !ok {
			if teamRules[d.Team], err = m.bonusRule(ctx, d.Team); err != nil {
				return res, err
			}
		}
	}
	err = m.inTx(ctx, func(tx pgx.Tx) error {
		for _, d := range deals {
			branch := BranchOfTeam(d.Team)
			var id int64
			var cancelled *time.Time
			var held bool
			var signedAt time.Time
			var oldAmount float64
			var oldCurrency string
			err := tx.QueryRow(ctx, `select id, cancelled_at, fee_pending, signed_at, amount::float8, currency from app.fin_contracts where bitrix_deal_id = $1`, d.DealID).
				Scan(&id, &cancelled, &held, &signedAt, &oldAmount, &oldCurrency)
			exists := err == nil
			if err != nil && !db.IsNoRows(err) {
				return err
			}
			switch d.State {
			case "signed", "deferred":
				deferred := d.State == "deferred"
				if !exists {
					// A deal that reached Bitrix24's success stage in a closed month, or one whose payroll is approved,
					// counts from the first open day, so those months don't change; its own date goes in the note.
					at, err := m.firstOpenMoment(ctx, branch, d.At)
					if err != nil {
						return err
					}
					note := ""
					if !at.Equal(d.At) {
						note = movedNote("", d.At.In(Zone(branch)).Format("2006-01-02"))
					}
					if err := tx.QueryRow(ctx, `
						insert into app.fin_contracts (source, bitrix_deal_id, category_id, team, title, bitrix_user_id, amount, currency, signed_at, fee_pending, note, bonus_basis, synced_at)
						values ('bitrix', $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, now()) returning id`,
						d.DealID, d.CategoryID, d.Team, textIn(d.Title, 200), nilZero(d.AssignedTo), d.Amount, d.Currency, at, deferred, note, basisOf(teamRules[d.Team])).Scan(&id); err != nil {
						return err
					}
					if deferred {
						res.Pending++
					} else {
						res.Added++
					}
					if err := audit.Log(ctx, tx, actor, "finance.contract.synced", target("contract", id), map[string]any{"deal": d.DealID, "state": d.State, "at": d.At}); err != nil {
						return err
					}
					continue
				}
				switch {
				case held && !deferred:
					// The fee came in: count it from the fee date, after the newest approved payroll month if need be.
					at, err := m.firstOpenMoment(ctx, branch, d.At)
					if err != nil {
						return err
					}
					if _, err := tx.Exec(ctx, `update app.fin_contracts set fee_pending = false, signed_at = $2, title = $3, amount = $4, currency = $5, synced_at = now() where id = $1`,
						id, at, textIn(d.Title, 200), d.Amount, d.Currency); err != nil {
						return err
					}
					res.Paid++
					if err := audit.Log(ctx, tx, actor, "finance.contract.synced", target("contract", id), map[string]any{"deal": d.DealID, "state": "fee_paid", "at": at, "was": signedAt}); err != nil {
						return err
					}
					if err := logAmountChange(ctx, tx, actor, id, d, oldAmount, oldCurrency); err != nil {
						return err
					}
					continue
				case !held && deferred && cancelled == nil:
					// Counted before this rule existed but still unpaid: hold it, unless its month's payroll is approved
					// (then it was paid out already) or the month is closed, since neither may change.
					if m.checkContractOpen(ctx, branch, monthOf(signedAt, branch)) == nil {
						if _, err := tx.Exec(ctx, `update app.fin_contracts set fee_pending = true, synced_at = now() where id = $1`, id); err != nil {
							return err
						}
						held = true
						res.Pending++
						if err := audit.Log(ctx, tx, actor, "finance.contract.synced", target("contract", id), map[string]any{"deal": d.DealID, "state": "deferred"}); err != nil {
							return err
						}
					}
				}
				if cancelled != nil {
					// Back at the success stage after being cancelled (a stage moved by mistake): count it again, unless
					// the cancellation is already inside an approved payroll or a closed month.
					if m.checkContractOpen(ctx, branch, monthOf(*cancelled, branch)) == nil {
						if _, err := tx.Exec(ctx, `update app.fin_contracts set cancelled_at = null, cancel_reason = '', fee_pending = $2, synced_at = now() where id = $1`, id, deferred); err != nil {
							return err
						}
						res.Restored++
						if err := audit.Log(ctx, tx, actor, "finance.contract.synced", target("contract", id), map[string]any{"deal": d.DealID, "state": "restored"}); err != nil {
							return err
						}
						continue
					}
				}
				amount, currency := d.Amount, d.Currency
				if cancelled != nil {
					// Still cancelled: its signing and cancellation already cancel out, so the amount stays as booked.
					amount, currency = oldAmount, oldCurrency
				} else if !held && amountChanged(d, oldAmount, oldCurrency) && m.checkMonthOpen(ctx, branch, monthOf(signedAt, branch)) != nil {
					// Signed in a closed month: that month keeps its income, and the difference goes on the first open day.
					if err := bookAdjustment(ctx, tx, id, branch, m.now(), oldAmount, oldCurrency, d.Amount, d.Currency); err != nil {
						return err
					}
				}
				if _, err := tx.Exec(ctx, `update app.fin_contracts set title = $2, amount = $3, currency = $4, synced_at = now() where id = $1`,
					id, textIn(d.Title, 200), amount, currency); err != nil {
					return err
				}
				if cancelled == nil {
					if err := logAmountChange(ctx, tx, actor, id, d, oldAmount, oldCurrency); err != nil {
						return err
					}
				}
				res.Updated++
			case "cancelled":
				if !exists || cancelled != nil {
					continue
				}
				at, err := m.firstOpenMoment(ctx, branch, d.At)
				if err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `update app.fin_contracts set cancelled_at = $2, cancel_reason = $3, bonus_on_cancel = $4, synced_at = now() where id = $1`,
					id, at, textIn("Bitrix24: "+d.StageName, 300), teamRules[d.Team].Cancelled); err != nil {
					return err
				}
				res.Cancelled++
				if err := audit.Log(ctx, tx, actor, "finance.contract.synced", target("contract", id), map[string]any{"deal": d.DealID, "state": "cancelled", "at": at, "stage": d.StageName}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return res, err
	}
	if err := m.syncMediation(ctx); err != nil {
		return res, err
	}
	return res, m.syncBonuses(ctx, actor, &res)
}

// basisOf: what a new contract's bonus waits for. Seoul's and the academy's contracts are only confirmed once their one
// fee is paid (a Seoul deal that went ahead unpaid is held until then), so for them "paid" is the day they are signed.
func basisOf(r BonusRule) string {
	if r.Earned == onPaid && r.Team != "d2mn" && r.Team != "d4mn" {
		return onSigned
	}
	return r.Earned
}

// syncBonuses sets when the contracts' bonuses are earned (the visa, or the mediation fee) and taken back (accepted,
// enrolled nowhere). Like a cancellation, a date inside an approved payroll moves to the first open day, and one
// already inside an approved payroll stays.
func (m *Module) syncBonuses(ctx context.Context, actor string, res *SyncResult) error {
	held, err := m.contracts(ctx, `c.source = 'bitrix' and c.bitrix_deal_id is not null and (c.cancelled_at is null or not c.bonus_on_cancel) and (c.bonus_basis <> 'signed' or c.team = 'd2kr')`)
	if err != nil || len(held) == 0 {
		return err
	}
	ids := make([]int64, 0, len(held))
	for _, c := range held {
		ids = append(ids, *c.BitrixDealID)
	}
	signals, err := m.feed.BonusSignals(ctx, ids)
	if err != nil {
		return httpx.NewError(http.StatusBadGateway, "bitrix_unavailable", "Bitrix24 didn't answer: "+err.Error())
	}
	by := map[int64]BonusSignal{}
	for _, s := range signals {
		by[s.DealID] = s
	}
	paid, err := m.mediationPaid(ctx)
	if err != nil {
		return err
	}
	seoul, err := m.bonusRule(ctx, "d2kr")
	if err != nil {
		return err
	}
	return m.inTx(ctx, func(tx pgx.Tx) error {
		set := func(c ContractRow, state string, was, now *time.Time, reason string, counted *int) error {
			if (was == nil) == (now == nil) {
				return nil
			}
			if now == nil {
				if m.checkContractOpen(ctx, c.Branch, monthOf(*was, c.Branch)) != nil {
					return nil //nolint:nilerr // already paid (or taken back) in an approved payroll; a read error is tried again at the next sync
				}
				state += "_undone"
			} else {
				at := *now
				if at.Before(c.SignedAt) {
					at = c.SignedAt
				}
				at, err := m.firstOpenMoment(ctx, c.Branch, at)
				if err != nil {
					return err
				}
				now = &at
				*counted++
			}
			sql, args := `update app.fin_contracts set bonus_at = $2 where id = $1`, []any{c.ID, now}
			if state == "bonus_lost" || state == "bonus_lost_undone" {
				// With nothing taken back there is nothing to keep.
				sql, args = `update app.fin_contracts set bonus_lost_at = $2, bonus_lost_reason = $3, bonus_kept = bonus_kept and $4 where id = $1`, []any{c.ID, now, reason, now != nil}
			}
			if _, err := tx.Exec(ctx, sql, args...); err != nil {
				return err
			}
			return audit.Log(ctx, tx, actor, "finance.contract.synced", target("contract", c.ID), map[string]any{"deal": *c.BitrixDealID, "state": state, "at": now})
		}
		for _, c := range held {
			s := by[*c.BitrixDealID]
			switch c.BonusBasis {
			case onVisa:
				if err := set(c, "bonus_earned", c.BonusAt, s.VisaAt, "", &res.Earned); err != nil {
					return err
				}
			case onPaid:
				if err := set(c, "bonus_earned", c.BonusAt, paid[*c.BitrixDealID], "", &res.Earned); err != nil {
					return err
				}
			}
			// Switched off, nothing new is taken back, and what was taken back stays.
			if c.Team == "d2kr" && (seoul.Declined || c.BonusLostAt != nil && s.LostAt == nil) {
				if err := set(c, "bonus_lost", c.BonusLostAt, s.LostAt, textIn(s.LostReason, 300), &res.Lost); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// logAmountChange writes the audit entry for a deal whose amount or currency changed in Bitrix24 since the last sync,
// so a fee changed there after signing is visible here with what it was before.
func amountChanged(d DealSignal, oldAmount float64, oldCurrency string) bool {
	return math.Abs(d.Amount-oldAmount) >= 0.005 || d.Currency != oldCurrency
}

// bookAdjustment records a contract's amount change on the branch's first open day: the difference in the same
// currency, or the old amount out and the new one in when the currency changed.
func bookAdjustment(ctx context.Context, tx pgx.Tx, id int64, branch string, now time.Time, oldAmount float64, oldCurrency string, newAmount float64, newCurrency string) error {
	type line struct {
		amount   float64
		currency string
	}
	lines := []line{{newAmount - oldAmount, newCurrency}}
	if newCurrency != oldCurrency {
		lines = []line{{-oldAmount, oldCurrency}, {newAmount, newCurrency}}
	}
	day := now.In(Zone(branch)).Format("2006-01-02")
	for _, l := range lines {
		if math.Abs(l.amount) < 0.005 {
			continue
		}
		if _, err := tx.Exec(ctx, `insert into app.fin_contract_adjustments (contract_id, on_date, amount, currency)
			values ($1, app.fin_open_day($2, $3::date), $4, $5)`, id, branch, day, l.amount, l.currency); err != nil {
			return err
		}
	}
	return nil
}

func logAmountChange(ctx context.Context, tx pgx.Tx, actor string, id int64, d DealSignal, oldAmount float64, oldCurrency string) error {
	if !amountChanged(d, oldAmount, oldCurrency) {
		return nil
	}
	return audit.Log(ctx, tx, actor, "finance.contract.amount", target("contract", id), map[string]any{
		"deal": d.DealID, "before": map[string]any{"amount": oldAmount, "currency": oldCurrency}, "after": map[string]any{"amount": d.Amount, "currency": d.Currency}})
}

// firstOpenMoment moves t past the newest approved payroll month and the newest closed month of the branch, if it
// falls in or before either.
func (m *Module) firstOpenMoment(ctx context.Context, branch string, t time.Time) (time.Time, error) {
	locked, err := m.lockedThrough(ctx, branch)
	if err != nil {
		return t, err
	}
	closed, err := m.closedThrough(ctx, branch)
	if err != nil {
		return t, err
	}
	if closed != nil && (locked == nil || closed.After(*locked)) {
		locked = closed
	}
	if locked == nil || monthOf(t, branch).After(*locked) {
		return t, nil
	}
	next := locked.AddDate(0, 1, 0)
	return time.Date(next.Year(), next.Month(), 1, 12, 0, 0, 0, Zone(branch)), nil
}

// checkContractOpen: a contract's signing or cancellation in a month whose payroll is approved, or that is closed,
// stays as it is.
func (m *Module) checkContractOpen(ctx context.Context, branch string, month time.Time) error {
	if err := m.checkPayrollOpen(ctx, branch, month); err != nil {
		return err
	}
	return m.checkMonthOpen(ctx, branch, month)
}

func nilZero(n int64) *int64 {
	if n == 0 {
		return nil
	}
	return &n
}
