package kt

// The KT agent's queue: requests from the app (and numbers added by hand) in four steps, Requested → Visit
// booked → Signed and paid → SIM handed over, sorted by flight date because the flight is the real deadline.
// Each step is one form; the student is told at each step. The design's "Ending soon" list is here too.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

// endingSoonDays: a contract ending within this many days shows in "Ending soon" when the renewal message is off.
const endingSoonDays = 30

// endingSoon: the "Ending soon" window, the same as the renewal message's.
func endingSoon(s Settings) int {
	if s.Reminders.RenewalDays > 0 {
		return s.Reminders.RenewalDays
	}
	return endingSoonDays
}

var queueTabs = []string{"requested", "visit_booked", "signed", "sim_handed", "cancelled", "ending_soon"}

// queueRow is a deal with what the queue shows beside it.
type queueRow struct {
	deal
	FlightSoon bool `json:"flightSoon"`
	// PlanNow: today's price of the plan, when it differs from the price saved with the request.
	PlanNow *planSnapshot `json:"planNow"`
	// Consultant: who answers the student's chat (the app's only record of their consultant).
	Consultant string `json:"consultant"`
}

// GET /admin/v1/kt/queue?tab=&q= → {counts, items}
func (m *Module) queue(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canSeeDeals() {
		return httpx.ErrForbidden
	}
	ctx := r.Context()
	tab := r.URL.Query().Get("tab")
	if tab == "" {
		tab = "requested"
	}
	if !contains(queueTabs, tab) {
		return httpx.BadRequest("tab must be one of " + strings.Join(queueTabs, ", "))
	}
	s, err := m.settings(ctx, m.d.DB)
	if err != nil {
		return err
	}
	today := m.today()
	soon := today.AddDate(0, 0, endingSoon(s))
	counts := map[string]int{}
	rows, err := m.d.DB.Query(ctx, `
		select status, count(*)::int from app.kt_deals
		where status <> 'cancelled' or updated_at > now() - interval '90 days' group by status
		union all
		select 'ending_soon', count(*)::int from app.kt_deals where status = 'sim_handed' and contract_ends_on between $1 and $2`,
		today, soon)
	if err != nil {
		return err
	}
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			rows.Close()
			return err
		}
		counts[k] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, t := range queueTabs {
		counts[t] += 0
	}

	where, args := "d.status = $1", []any{tab}
	order := "d.flight_at nulls last, d.created_at"
	switch tab {
	case "ending_soon":
		where, args, order = "d.status = 'sim_handed' and d.contract_ends_on between $1 and $2", []any{today, soon}, "d.contract_ends_on"
	case "cancelled":
		where += " and d.updated_at > now() - interval '90 days'"
		order = "d.updated_at desc"
	case "sim_handed":
		order = "d.sim_handed_on desc nulls last, d.created_at desc"
	}
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		args = append(args, "%"+likeEscape(q)+"%", numberPattern(q))
		n := len(args)
		where += fmt.Sprintf(" and (s.first_name ilike $%d or s.last_name ilike $%d or coalesce(d.korean_number, '') like $%d)", n-1, n-1, n)
	}
	rows, err = m.d.DB.Query(ctx, dealSelect+` where `+where+` order by `+order+` limit 500`, args...) //nolint:gosec // G202: where and order come from the fixed cases above
	list, err := collectDealsAs(rows, err, a)
	if err != nil {
		return err
	}
	plans, err := m.plansByID(ctx)
	if err != nil {
		return err
	}
	consultants, err := m.consultantsOf(ctx, list)
	if err != nil {
		return err
	}
	out := make([]queueRow, len(list))
	for i, d := range list {
		out[i] = queueRow{deal: d, FlightSoon: m.flightSoon(d.Status, d.FlightAt, s), PlanNow: planNow(d, plans),
			Consultant: consultants[d.StudentID]}
	}
	return httpx.OK(w, map[string]any{"counts": counts, "items": out})
}

// consultantsOf: each listed student's chat consultant, by display name.
func (m *Module) consultantsOf(ctx context.Context, list []deal) (map[string]string, error) {
	ids := make([]string, 0, len(list))
	for _, d := range list {
		ids = append(ids, d.StudentID)
	}
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := m.d.DB.Query(ctx, `
		select c.student_id::text, coalesce(nullif(sm.display_name, ''), split_part(coalesce(ac.email, ''), '@', 1))
		from app.conversations c join app.accounts ac on ac.id = c.consultant_id
		join app.students st on st.account_id = c.student_id and c.program = coalesce(st.group_id, '') -- the main program's chat
		left join app.staff_members sm on sm.account_id = ac.id
		where c.student_id = any($1::uuid[])`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

func collectDealsAs(rows pgx.Rows, err error, a access) ([]deal, error) {
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (deal, error) { return scanDeal(r, a) })
	if list == nil {
		list = []deal{}
	}
	return list, err
}

func (m *Module) plansByID(ctx context.Context) (map[string]plan, error) {
	rows, err := m.d.DB.Query(ctx, planSelect)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (plan, error) { return scanPlan(r) })
	out := make(map[string]plan, len(list))
	for _, p := range list {
		out[p.ID] = p
	}
	return out, err
}

// planNow: the plan's price today, when it differs from what the student saw when they asked.
func planNow(d deal, plans map[string]plan) *planSnapshot {
	if d.PlanID == nil || d.PlanSnapshot == nil {
		return nil
	}
	p, ok := plans[*d.PlanID]
	if !ok {
		return nil
	}
	var then planSnapshot
	if json.Unmarshal(d.PlanSnapshot, &then) != nil {
		return nil
	}
	now := p.snapshot()
	if eqInt(then.MonthlyKRW, now.MonthlyKRW) && eqFloat(then.ConnectionFee, now.ConnectionFee) &&
		then.ConnectionFeeCurrency == now.ConnectionFeeCurrency && eqInt(then.ContractMonths, now.ContractMonths) {
		return nil
	}
	return &now
}

func eqInt(a, b *int) bool       { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }
func eqFloat(a, b *float64) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

/* ───────────── The steps ───────────── */

// step runs one queue action on a deal: locked, checked against the version the agent opened, logged, and
// answered with the deal as it is now.
func (m *Module) step(w http.ResponseWriter, r *http.Request, action string, in any, fn func(ctx context.Context, tx pgx.Tx, d deal, a access) error) error {
	a := accessFrom(r.Context())
	if !a.canWork() {
		return httpx.ErrForbidden
	}
	var raw json.RawMessage
	if err := httpx.Decode(r, &raw); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, in); err != nil {
		return httpx.BadRequest("bad request body")
	}
	var v struct {
		Version int `json:"version"`
	}
	if json.Unmarshal(raw, &v) != nil || v.Version < 1 {
		return httpx.BadRequest("version is required")
	}
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		d, err := m.loadDeal(ctx, tx, id, access{Admin: true}, true)
		if err != nil {
			return err
		}
		if d.Version != v.Version {
			return httpx.NewError(http.StatusConflict, "stale", "someone changed this request since you opened it: reload it")
		}
		if err := fn(ctx, tx, d, a); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "kt.deal."+action, id, raw)
	})
	if err != nil {
		return err
	}
	d, err := m.loadDeal(ctx, m.d.DB, id, a, false)
	if err != nil {
		return err
	}
	return httpx.OK(w, d)
}

func needStatus(d deal, allowed ...string) error {
	if !contains(allowed, d.Status) {
		return httpx.NewError(http.StatusConflict, "wrong_step", "this can't be done at the "+d.Status+" step")
	}
	return nil
}

// mnDateTime: "12-р сарын 20, 14:00 (Улаанбаатарын цагаар)": some students read it in Korea, an hour ahead.
func mnDateTime(t time.Time) string {
	t = t.In(ulaanbaatar)
	return fmt.Sprintf("%d-р сарын %d, %s (Улаанбаатарын цагаар)", int(t.Month()), t.Day(), t.Format("15:04"))
}

// POST /admin/v1/kt/deals/{id}/visit {version, visitAt, place} — book or move the office visit.
func (m *Module) bookVisit(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		VisitAt string `json:"visitAt"`
		Place   string `json:"place"`
	}
	return m.step(w, r, "visit", &in, func(ctx context.Context, tx pgx.Tx, d deal, a access) error {
		if err := needStatus(d, "requested", "visit_booked"); err != nil {
			return err
		}
		at, err := time.Parse(time.RFC3339, in.VisitAt)
		if err != nil {
			return httpx.BadRequest("visitAt must be a date and time (RFC 3339)")
		}
		if at.Before(m.now()) {
			return httpx.NewError(http.StatusBadRequest, "visit_in_past", "visitAt is in the past")
		}
		place := strings.TrimSpace(in.Place)
		if place == "" || len([]rune(place)) > 300 {
			return httpx.BadRequest("place is required (at most 300 characters)")
		}
		if err := m.applyDealChanges(ctx, tx, d, dealChanges{set: map[string]any{"status": "visit_booked", "visit_at": at, "visit_place": place}}, a); err != nil {
			return err
		}
		title := "KT-д очих цаг товлогдлоо"
		if d.Status == "visit_booked" {
			title = "KT-д очих цаг өөрчлөгдлөө"
		}
		return m.notif.NotifyTx(ctx, tx, d.StudentID, "app", title, mnDateTime(at)+". Хаана очихыг аппаас харна уу.",
			map[string]any{"route": requestRoute, "ktDealId": d.ID})
	})
}

// POST /admin/v1/kt/deals/{id}/sign {version, koreanNumber, connectionFee, connectionFeeCurrency, feeWaived,
// signedOn, contractMonths, simType, handOver, handedOn} — the student signed with KT and paid. handOver records
// the SIM handover in the same form (the usual one-visit case).
func (m *Module) recordSigning(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		KoreanNumber          string   `json:"koreanNumber"`
		ConnectionFee         *float64 `json:"connectionFee"`
		ConnectionFeeCurrency string   `json:"connectionFeeCurrency"`
		FeeWaived             bool     `json:"feeWaived"`
		SignedOn              *string  `json:"signedOn"`
		ContractMonths        *int     `json:"contractMonths"`
		SimType               string   `json:"simType"`
		HandOver              bool     `json:"handOver"`
		HandedOn              *string  `json:"handedOn"`
	}
	var number string
	err := m.step(w, r, "sign", &in, func(ctx context.Context, tx pgx.Tx, d deal, a access) error {
		if err := needStatus(d, "requested", "visit_booked", "signed"); err != nil {
			return err
		}
		number = NormalizePhone(in.KoreanNumber)
		if number == "" {
			return httpx.NewError(http.StatusBadRequest, "bad_number", "koreanNumber must be a Korean mobile number (010-1234-5678)")
		}
		set := map[string]any{"korean_number": number, "fee_waived": in.FeeWaived}
		switch {
		case in.FeeWaived:
			set["connection_fee"], set["connection_fee_currency"] = nil, nil
		case in.ConnectionFee == nil:
			// Bitrix24's success trigger needs a fee: none means "waived", said so on purpose.
			return httpx.BadRequest("connectionFee is required, or tick feeWaived")
		case *in.ConnectionFee < 0 || *in.ConnectionFee > 100_000_000:
			return httpx.BadRequest("connectionFee must be 0 or more")
		default:
			cur := in.ConnectionFeeCurrency
			if cur == "" {
				cur = "KRW"
			}
			if cur != "KRW" && cur != "MNT" {
				return httpx.BadRequest("connectionFeeCurrency must be KRW or MNT")
			}
			set["connection_fee"], set["connection_fee_currency"] = *in.ConnectionFee, cur
		}
		signed := m.today()
		if in.SignedOn != nil && *in.SignedOn != "" {
			t, err := time.Parse(time.DateOnly, *in.SignedOn)
			if err != nil {
				return httpx.BadRequest("signedOn must be YYYY-MM-DD")
			}
			signed = t
		}
		set["signed_on"] = signed
		months := in.ContractMonths
		if months == nil && d.PlanSnapshot != nil {
			var snap planSnapshot
			if json.Unmarshal(d.PlanSnapshot, &snap) == nil {
				months = snap.ContractMonths
			}
		}
		if months != nil && (*months < 1 || *months > 60) {
			return httpx.BadRequest("contractMonths must be 1 to 60")
		}
		start := signed
		set["status"] = "signed"
		if in.SimType != "" {
			if in.SimType != "sim" && in.SimType != "esim" {
				return httpx.BadRequest("simType must be sim or esim")
			}
			set["sim_type"] = in.SimType
		}
		if in.HandOver {
			handed, err := m.handOver(set, d, in.SimType, in.HandedOn, signed)
			if err != nil {
				return err
			}
			start = handed
		}
		if months != nil {
			set["contract_months"] = *months
			set["contract_ends_on"] = start.AddDate(0, *months, 0)
		}
		ch := dealChanges{set: set}
		if d.KoreanNumber != nil && *d.KoreanNumber != number {
			ch.newNumber = &number
		}
		if err := m.numberFree(ctx, tx, number, d.ID); err != nil {
			return err
		}
		if err := m.applyDealChanges(ctx, tx, d, ch, a); err != nil {
			return err
		}
		if err := m.queueRecord(ctx, tx, d.ID); err != nil {
			return err
		}
		if in.HandOver {
			return m.tellHandedOver(ctx, tx, d)
		}
		return nil
	})
	return err
}

// handOver fills in the handover: the SIM type and the day (an eSIM's day is the day it was sent).
func (m *Module) handOver(set map[string]any, d deal, simType string, on *string, def time.Time) (time.Time, error) {
	if simType == "" && d.SimType != nil {
		simType = *d.SimType
	}
	if simType != "sim" && simType != "esim" {
		return def, httpx.BadRequest("simType (sim or esim) is required to hand over")
	}
	day := def
	if on != nil && *on != "" {
		t, err := time.Parse(time.DateOnly, *on)
		if err != nil {
			return def, httpx.BadRequest("handedOn must be YYYY-MM-DD")
		}
		day = t
	}
	set["status"], set["sim_type"], set["sim_handed_on"] = "sim_handed", simType, day
	if simType == "esim" {
		set["esim_sent_on"] = day // no QR code is kept: only the day it was sent
	}
	return day, nil
}

// POST /admin/v1/kt/deals/{id}/handover {version, simType, handedOn}
func (m *Module) recordHandover(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		SimType  string  `json:"simType"`
		HandedOn *string `json:"handedOn"`
	}
	return m.step(w, r, "handover", &in, func(ctx context.Context, tx pgx.Tx, d deal, a access) error {
		if err := needStatus(d, "signed"); err != nil {
			return err
		}
		if d.KoreanNumber == nil {
			return httpx.BadRequest("record the number first")
		}
		set := map[string]any{}
		day, err := m.handOver(set, d, in.SimType, in.HandedOn, m.today())
		if err != nil {
			return err
		}
		// The contract runs from the handover when its length is known.
		if d.ContractMonths != nil {
			set["contract_ends_on"] = day.AddDate(0, *d.ContractMonths, 0)
		}
		if err := m.applyDealChanges(ctx, tx, d, dealChanges{set: set}, a); err != nil {
			return err
		}
		return m.tellHandedOver(ctx, tx, d)
	})
}

func (m *Module) tellHandedOver(ctx context.Context, tx pgx.Tx, d deal) error {
	return m.notif.NotifyTx(ctx, tx, d.StudentID, "app", "Таны KT дугаар бэлэн боллоо",
		"Солонгост очсоныхоо дараа хийх алхмуудыг аппаас харна уу.", map[string]any{"route": requestRoute, "ktDealId": d.ID})
}

// POST /admin/v1/kt/deals/{id}/cancel {version, reason, note} — reason from the settings' list.
func (m *Module) cancelDeal(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Reason string `json:"reason"`
		Note   string `json:"note"`
	}
	return m.step(w, r, "cancel", &in, func(ctx context.Context, tx pgx.Tx, d deal, a access) error {
		if err := needStatus(d, "requested", "visit_booked", "signed"); err != nil {
			return err
		}
		s, err := m.settings(ctx, tx)
		if err != nil {
			return err
		}
		if !contains(s.Requests.CancelReasons, in.Reason) {
			return httpx.BadRequest("reason must be one of the cancel reasons in KT settings")
		}
		note := strings.TrimSpace(in.Note)
		if len([]rune(note)) > 500 {
			return httpx.BadRequest("note must have at most 500 characters")
		}
		set := map[string]any{"status": "cancelled", "cancel_reason": in.Reason, "cancelled_by": "staff"}
		if note != "" {
			// The student reads the reason; the note is for staff only.
			set["note"] = strings.TrimSpace(d.Note + "\n" + note)
		}
		if err := m.applyDealChanges(ctx, tx, d, dealChanges{set: set}, a); err != nil {
			return err
		}
		return m.notif.NotifyTx(ctx, tx, d.StudentID, "app", "Таны KT хүсэлт цуцлагдлаа", "Шалтгааныг аппаас харна уу.",
			map[string]any{"route": requestRoute, "ktDealId": d.ID})
	})
}

// POST /admin/v1/kt/deals/{id}/bitrix {version} — write this deal to Bitrix24 again (after a failure).
func (m *Module) retryBitrix(w http.ResponseWriter, r *http.Request) error {
	var in struct{}
	return m.step(w, r, "bitrix_retry", &in, func(ctx context.Context, tx pgx.Tx, d deal, a access) error {
		if err := needStatus(d, "requested", "visit_booked", "signed", "sim_handed"); err != nil {
			return err
		}
		s, err := m.settings(ctx, tx)
		if err != nil {
			return err
		}
		if !s.Bitrix.Write {
			return httpx.NewError(http.StatusConflict, "bitrix_write_off", "writing to Bitrix24 is off in KT settings")
		}
		step := "request"
		if d.KoreanNumber != nil {
			step = "record"
		}
		if _, err := tx.Exec(ctx, `update app.kt_deals set bitrix_sync = 'pending', bitrix_error = '', version = version + 1 where id = $1`, d.ID); err != nil {
			return err
		}
		return jobs.EnqueueTx(ctx, tx, KindBitrix, bitrixJob{DealID: d.ID, Step: step})
	})
}

// POST /admin/v1/kt/deals/{id}/bitrix-item {version, entityType, itemId} — link the deal to a KT item in Bitrix24
// by hand (when the automatic link can't tell which one it is).
func (m *Module) linkBitrixItem(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		EntityType int   `json:"entityType"`
		ItemID     int64 `json:"itemId"`
	}
	return m.step(w, r, "bitrix_link", &in, func(ctx context.Context, tx pgx.Tx, d deal, a access) error {
		if in.EntityType != 1042 && in.EntityType != 1046 {
			return httpx.BadRequest("entityType must be 1042 (D4) or 1046 (D2 Mongolia)")
		}
		if in.ItemID < 1 {
			return httpx.BadRequest("itemId is required")
		}
		return m.applyDealChanges(ctx, tx, d, dealChanges{set: map[string]any{"bitrix_entity_type": in.EntityType, "bitrix_item_id": in.ItemID}}, a)
	})
}

// queueRecord: when Bitrix24 writing is on, write the number to the deal's KT item after this change commits.
func (m *Module) queueRecord(ctx context.Context, tx pgx.Tx, dealID string) error {
	s, err := m.settings(ctx, tx)
	if err != nil || !s.Bitrix.Write {
		return err
	}
	if _, err := tx.Exec(ctx, `update app.kt_deals set bitrix_sync = 'pending', bitrix_error = '' where id = $1`, dealID); err != nil {
		return err
	}
	return jobs.EnqueueTx(ctx, tx, KindBitrix, bitrixJob{DealID: dealID, Step: "record"})
}

// numberFree checks the number isn't another open deal's before it is saved, and says whose it is, so the
// agent can fix the wrong one. (A clash after this check still fails on the unique index, as number_taken.)
func (m *Module) numberFree(ctx context.Context, q querier, number, dealID string) error {
	var name string
	err := q.QueryRow(ctx, `select trim(concat_ws(' ', s.last_name, s.first_name)) from app.kt_deals d
		join app.students s on s.account_id = d.student_id
		where d.korean_number = $1 and d.id <> $2 and d.status not in ('cancelled', 'ended') limit 1`, number, dealID).Scan(&name)
	if db.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return httpx.NewError(http.StatusConflict, "number_taken", name+" already has this number").With("student", name)
}
