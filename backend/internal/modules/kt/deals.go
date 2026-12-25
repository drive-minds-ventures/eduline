package kt

// KT numbers (app.kt_deals): the list, one number with its history, adding one by hand, changes by the KT agent,
// and the one-off copy of the KT items already in Bitrix24.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

var dealStatuses = []string{"requested", "visit_booked", "signed", "sim_handed", "cancelled", "ended"}

type deal struct {
	ID                    string          `json:"id"`
	StudentID             string          `json:"studentId"`
	StudentName           string          `json:"studentName"`
	Status                string          `json:"status"`
	PlanID                *string         `json:"planId"`
	PlanSnapshot          json.RawMessage `json:"planSnapshot"`
	SimType               *string         `json:"simType"`
	VisitAt               *time.Time      `json:"visitAt"`
	VisitPlace            string          `json:"visitPlace"`
	KoreanNumber          *string         `json:"koreanNumber"`
	ConnectionFee         *float64        `json:"connectionFee"`
	ConnectionFeeCurrency *string         `json:"connectionFeeCurrency"`
	FeeWaived             bool            `json:"feeWaived"`
	SignedOn              *string         `json:"signedOn"`
	SimHandedOn           *string         `json:"simHandedOn"`
	EsimSentOn            *string         `json:"esimSentOn"`
	ContractMonths        *int            `json:"contractMonths"`
	ContractEndsOn        *string         `json:"contractEndsOn"`
	// Commission: shown to admins only; the KT agent can enter it but not read it back.
	CommissionAmount   *float64     `json:"commissionAmount,omitempty"`
	CommissionCurrency *string      `json:"commissionCurrency,omitempty"`
	HasCommission      bool         `json:"hasCommission"`
	BitrixEntityType   *int         `json:"bitrixEntityType"`
	BitrixItemID       *int64       `json:"bitrixItemId"`
	Source             string       `json:"source"`
	Note               string       `json:"note"`
	RequestNote        string       `json:"requestNote"`
	ConsentAt          *time.Time   `json:"consentAt"`
	CancelReason       string       `json:"cancelReason"`
	CancelledBy        *string      `json:"cancelledBy"`
	FlightAt           *time.Time   `json:"flightAt"`
	BitrixSync         string       `json:"bitrixSync"`
	BitrixError        string       `json:"bitrixError"`
	Version            int          `json:"version"`
	Process            string       `json:"process"`
	PastNumbers        []pastNumber `json:"pastNumbers,omitempty"`
	CreatedAt          time.Time    `json:"createdAt"`
	UpdatedAt          time.Time    `json:"updatedAt"`
}

type pastNumber struct {
	Number string  `json:"number"`
	FromOn *string `json:"fromOn"`
	ToOn   *string `json:"toOn"`
}

const dealSelect = `
	select d.id::text, d.student_id::text, trim(concat_ws(' ', s.last_name, s.first_name)), d.status, d.plan_id::text,
	       d.plan_snapshot, d.sim_type, d.visit_at, d.visit_place, d.korean_number, d.connection_fee::float8,
	       d.connection_fee_currency, d.fee_waived, d.signed_on, d.sim_handed_on, d.esim_sent_on, d.contract_months,
	       d.contract_ends_on, d.commission_amount::float8, d.commission_currency, d.bitrix_entity_type, d.bitrix_item_id,
	       d.source, d.note, d.request_note, d.consent_at, d.cancel_reason, d.cancelled_by, d.flight_at, d.bitrix_sync,
	       d.bitrix_error, d.version, d.process, d.created_at, d.updated_at
	from app.kt_deals d join app.students s on s.account_id = d.student_id`

func scanDeal(row pgx.Row, a access) (deal, error) {
	var d deal
	var signed, handed, esim, ends *time.Time
	err := row.Scan(&d.ID, &d.StudentID, &d.StudentName, &d.Status, &d.PlanID, &d.PlanSnapshot, &d.SimType, &d.VisitAt,
		&d.VisitPlace, &d.KoreanNumber, &d.ConnectionFee, &d.ConnectionFeeCurrency, &d.FeeWaived, &signed, &handed, &esim,
		&d.ContractMonths, &ends, &d.CommissionAmount, &d.CommissionCurrency, &d.BitrixEntityType, &d.BitrixItemID,
		&d.Source, &d.Note, &d.RequestNote, &d.ConsentAt, &d.CancelReason, &d.CancelledBy, &d.FlightAt, &d.BitrixSync,
		&d.BitrixError, &d.Version, &d.Process, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return d, err
	}
	d.SignedOn, d.SimHandedOn, d.EsimSentOn, d.ContractEndsOn = dateStr(signed), dateStr(handed), dateStr(esim), dateStr(ends)
	d.HasCommission = d.CommissionAmount != nil
	if !a.Admin {
		d.CommissionAmount, d.CommissionCurrency = nil, nil
	}
	if len(d.PlanSnapshot) == 0 {
		d.PlanSnapshot = nil
	}
	return d, nil
}

func dateStr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format("2006-01-02")
	return &s
}

// GET /admin/v1/kt/deals?status=&q=
func (m *Module) listDeals(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canSeeDeals() {
		return httpx.ErrForbidden
	}
	q := r.URL.Query()
	where := []string{"true"}
	args := []any{}
	if st := q.Get("status"); st != "" {
		switch st {
		case "open":
			where = append(where, "d.status not in ('cancelled', 'ended')")
		default:
			if !contains(dealStatuses, st) {
				return httpx.BadRequest("status must be open or one of " + strings.Join(dealStatuses, ", "))
			}
			args = append(args, st)
			where = append(where, fmt.Sprintf("d.status = $%d", len(args)))
		}
	}
	if s := strings.TrimSpace(q.Get("q")); s != "" {
		args = append(args, "%"+likeEscape(s)+"%", numberPattern(s))
		n := len(args)
		where = append(where, fmt.Sprintf("(s.first_name ilike $%d or s.last_name ilike $%d or coalesce(d.korean_number, '') like $%d)", n-1, n-1, n))
	}
	rows, err := m.d.DB.Query(r.Context(), dealSelect+` where `+strings.Join(where, " and ")+` order by d.updated_at desc limit 1000`, args...)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (deal, error) { return scanDeal(r, a) })
	if err != nil {
		return err
	}
	if list == nil {
		list = []deal{}
	}
	return httpx.OK(w, map[string]any{"items": list})
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func (m *Module) loadDeal(ctx context.Context, q querier, id string, a access, lock bool) (deal, error) {
	if _, err := uuid.Parse(id); err != nil {
		return deal{}, httpx.ErrNotFound
	}
	sql := dealSelect + ` where d.id = $1`
	if lock {
		sql += ` for update of d`
	}
	d, err := scanDeal(q.QueryRow(ctx, sql, id), a)
	if db.IsNoRows(err) {
		return d, httpx.ErrNotFound
	}
	if err != nil {
		return d, err
	}
	rows, err := q.Query(ctx, `select number, from_on, to_on from app.kt_numbers where deal_id = $1 order by id desc`, id)
	if err != nil {
		return d, err
	}
	d.PastNumbers, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (pastNumber, error) {
		var p pastNumber
		var from, to *time.Time
		err := r.Scan(&p.Number, &from, &to)
		p.FromOn, p.ToOn = dateStr(from), dateStr(to)
		return p, err
	})
	return d, err
}

// GET /admin/v1/kt/deals/{id}
func (m *Module) getDeal(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canSeeDeals() {
		return httpx.ErrForbidden
	}
	d, err := m.loadDeal(r.Context(), m.d.DB, chi.URLParam(r, "id"), a, false)
	if err != nil {
		return err
	}
	return httpx.OK(w, d)
}

// uniqueError explains which one-at-a-time rule a write broke.
func uniqueError(err error) error {
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "23505" {
		return err
	}
	switch pg.ConstraintName {
	case "kt_deals_open_student":
		return httpx.NewError(http.StatusConflict, "student_has_open_deal", "this student already has a KT number in progress")
	case "kt_deals_open_number":
		return httpx.NewError(http.StatusConflict, "number_taken", "another student already has this number")
	case "kt_deals_bitrix_item":
		return httpx.NewError(http.StatusConflict, "bitrix_item_taken", "this Bitrix24 item is already linked to a KT number")
	}
	return httpx.NewError(http.StatusConflict, "conflict", "")
}

// POST /admin/v1/kt/deals {studentId, koreanNumber, status, simType, signedOn, simHandedOn, note}
// A number the KT agent adds by hand (sold before the app, or outside it).
func (m *Module) createDeal(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canWork() {
		return httpx.ErrForbidden
	}
	var in struct {
		StudentID    string  `json:"studentId"`
		KoreanNumber string  `json:"koreanNumber"`
		Status       string  `json:"status"`
		SimType      *string `json:"simType"`
		SignedOn     *string `json:"signedOn"`
		SimHandedOn  *string `json:"simHandedOn"`
		Note         string  `json:"note"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if _, err := uuid.Parse(in.StudentID); err != nil {
		return httpx.BadRequest("studentId is required")
	}
	var number *string
	if strings.TrimSpace(in.KoreanNumber) != "" {
		n := NormalizePhone(in.KoreanNumber)
		if n == "" {
			return httpx.NewError(http.StatusBadRequest, "bad_number", "koreanNumber must be a Korean mobile number (010-1234-5678)")
		}
		number = &n
	}
	if in.Status == "" {
		in.Status = "requested"
		if number != nil {
			in.Status = "sim_handed"
		}
	}
	if !contains(dealStatuses, in.Status) || in.Status == "cancelled" || in.Status == "ended" {
		return httpx.BadRequest("status must be requested, visit_booked, signed or sim_handed")
	}
	if in.SimType != nil && *in.SimType != "sim" && *in.SimType != "esim" {
		return httpx.BadRequest("simType must be sim or esim")
	}
	signed, err := optDate(in.SignedOn, "signedOn")
	if err != nil {
		return err
	}
	handed, err := optDate(in.SimHandedOn, "simHandedOn")
	if err != nil {
		return err
	}
	if len([]rune(in.Note)) > 1000 {
		return httpx.BadRequest("note must have at most 1000 characters")
	}
	ctx := r.Context()
	if err := m.mayReach(ctx, a, in.StudentID); err != nil {
		return err
	}
	var id string
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var ok bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from app.students where account_id = $1)`, in.StudentID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return httpx.BadRequest("no such student")
		}
		if err := tx.QueryRow(ctx, `
			insert into app.kt_deals (student_id, status, korean_number, sim_type, signed_on, sim_handed_on, note, source, created_by, process)
			values ($1, $2, $3, $4, $5, $6, $7, 'consultant', $8, (select `+processOf+` from app.students s where s.account_id = $1)) returning id::text`,
			in.StudentID, in.Status, number, in.SimType, signed, handed, strings.TrimSpace(in.Note), a.AccountID).Scan(&id); err != nil {
			return uniqueError(err)
		}
		return audit.Log(ctx, tx, a.AccountID, "kt.deal.create", id, in)
	})
	if err != nil {
		return err
	}
	d, err := m.loadDeal(ctx, m.d.DB, id, a, false)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, d)
}

func optDate(s *string, field string) (*time.Time, error) {
	if s == nil || *s == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", *s)
	if err != nil {
		return nil, httpx.BadRequest(field + " must be YYYY-MM-DD")
	}
	return &t, nil
}

// PATCH /admin/v1/kt/deals/{id} {version, …fields to change}
// version is the deal's version as read: a change made since then is refused (409), not overwritten. A field
// sent as null is cleared. A new number moves the old one to the deal's past numbers.
func (m *Module) patchDeal(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canWork() {
		return httpx.ErrForbidden
	}
	var in map[string]json.RawMessage
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	var version int
	if err := json.Unmarshal(in["version"], &version); err != nil || version < 1 {
		return httpx.BadRequest("version is required")
	}
	delete(in, "version")
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		before, err := m.loadDeal(ctx, tx, id, access{Admin: true}, true)
		if err != nil {
			return err
		}
		if before.Version != version {
			return httpx.NewError(http.StatusConflict, "stale", "someone changed this number since you opened it: reload it")
		}
		ch, err := parseDealChanges(in, before)
		if err != nil {
			return err
		}
		if len(ch.set) == 0 {
			return nil
		}
		if err := m.applyDealChanges(ctx, tx, before, ch, a); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "kt.deal.edit", id, map[string]any{"changes": ch.audit})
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

type dealChanges struct {
	set   map[string]any // column → value
	audit map[string]any // field → value as sent (commission left out)
	// newNumber: the number changes (old one to the past numbers).
	newNumber *string
}

// parseDealChanges checks each field sent and turns it into a column value.
func parseDealChanges(in map[string]json.RawMessage, before deal) (dealChanges, error) {
	ch := dealChanges{set: map[string]any{}, audit: map[string]any{}}
	isNull := func(raw json.RawMessage) bool { return string(raw) == "null" }
	str := func(field string, raw json.RawMessage, max int) (*string, error) {
		if isNull(raw) {
			return nil, nil
		}
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, httpx.BadRequest(field + " must be text")
		}
		s = strings.TrimSpace(s)
		if len([]rune(s)) > max {
			return nil, httpx.BadRequest(fmt.Sprintf("%s must have at most %d characters", field, max))
		}
		return &s, nil
	}
	date := func(field string, raw json.RawMessage) (*time.Time, error) {
		s, err := str(field, raw, 10)
		if err != nil || s == nil || *s == "" {
			return nil, err
		}
		return optDate(s, field)
	}
	for field, raw := range in {
		var col string
		var val any
		switch field {
		case "status":
			s, err := str(field, raw, 20)
			if err != nil || s == nil || !contains(dealStatuses, *s) {
				return ch, httpx.BadRequest("status must be one of " + strings.Join(dealStatuses, ", "))
			}
			col, val = "status", *s
		case "koreanNumber":
			s, err := str(field, raw, 40)
			if err != nil {
				return ch, err
			}
			if s == nil || *s == "" {
				col, val = "korean_number", nil
				break
			}
			n := NormalizePhone(*s)
			if n == "" {
				return ch, httpx.NewError(http.StatusBadRequest, "bad_number", "koreanNumber must be a Korean mobile number (010-1234-5678)")
			}
			if before.KoreanNumber != nil && *before.KoreanNumber == n {
				continue
			}
			ch.newNumber = &n
			col, val = "korean_number", n
		case "simType":
			s, err := str(field, raw, 10)
			if err != nil || (s != nil && *s != "sim" && *s != "esim") {
				return ch, httpx.BadRequest("simType must be sim, esim or null")
			}
			col, val = "sim_type", s
		case "visitAt":
			if isNull(raw) {
				col, val = "visit_at", nil
				break
			}
			var t time.Time
			if err := json.Unmarshal(raw, &t); err != nil {
				return ch, httpx.BadRequest("visitAt must be a date and time (RFC 3339)")
			}
			col, val = "visit_at", t
		case "visitPlace", "note", "cancelReason":
			s, err := str(field, raw, 1000)
			if err != nil {
				return ch, err
			}
			v := ""
			if s != nil {
				v = *s
			}
			col, val = map[string]string{"visitPlace": "visit_place", "note": "note", "cancelReason": "cancel_reason"}[field], v
		case "connectionFee", "commissionAmount":
			var f *float64
			if !isNull(raw) {
				var v float64
				if err := json.Unmarshal(raw, &v); err != nil || v < 0 || v > 1e9 {
					return ch, httpx.BadRequest(field + " must be a number of 0 or more")
				}
				f = &v
			}
			col, val = map[string]string{"connectionFee": "connection_fee", "commissionAmount": "commission_amount"}[field], f
		case "connectionFeeCurrency":
			s, err := str(field, raw, 3)
			if err != nil || (s != nil && *s != "KRW" && *s != "MNT") {
				return ch, httpx.BadRequest("connectionFeeCurrency must be KRW, MNT or null")
			}
			col, val = "connection_fee_currency", s
		case "commissionCurrency":
			s, err := str(field, raw, 3)
			if err != nil || (s != nil && *s != "KRW" && *s != "MNT" && *s != "USD") {
				return ch, httpx.BadRequest("commissionCurrency must be KRW, MNT, USD or null")
			}
			col, val = "commission_currency", s
		case "feeWaived":
			var b bool
			if err := json.Unmarshal(raw, &b); err != nil {
				return ch, httpx.BadRequest("feeWaived must be true or false")
			}
			col, val = "fee_waived", b
		case "signedOn", "simHandedOn", "esimSentOn", "contractEndsOn":
			t, err := date(field, raw)
			if err != nil {
				return ch, err
			}
			col = map[string]string{"signedOn": "signed_on", "simHandedOn": "sim_handed_on", "esimSentOn": "esim_sent_on", "contractEndsOn": "contract_ends_on"}[field]
			val = t
		case "contractMonths":
			var n *int
			if !isNull(raw) {
				var v int
				if err := json.Unmarshal(raw, &v); err != nil || v < 1 || v > 60 {
					return ch, httpx.BadRequest("contractMonths must be 1 to 60")
				}
				n = &v
			}
			col, val = "contract_months", n
		default:
			return ch, httpx.BadRequest("unknown field " + field)
		}
		ch.set[col] = val
		if field == "commissionAmount" || field == "commissionCurrency" {
			ch.audit[field] = "(set)"
		} else {
			ch.audit[field] = val
		}
	}
	if st, ok := ch.set["status"].(string); ok && st == "cancelled" {
		reason, _ := ch.set["cancel_reason"].(string)
		if reason == "" && before.CancelReason == "" {
			return ch, httpx.BadRequest("say why the request is cancelled (cancelReason)")
		}
	}
	return ch, nil
}

func (m *Module) applyDealChanges(ctx context.Context, tx pgx.Tx, before deal, ch dealChanges, a access) error {
	if ch.newNumber != nil && before.KoreanNumber != nil {
		if _, err := tx.Exec(ctx, `
			insert into app.kt_numbers (deal_id, number, to_on, added_by) values ($1, $2, $3, $4)
			on conflict (deal_id, number) do update set to_on = excluded.to_on`, before.ID, *before.KoreanNumber, m.today(), a.AccountID); err != nil {
			return err
		}
	}
	cols := make([]string, 0, len(ch.set))
	args := []any{before.ID}
	for col, val := range ch.set {
		args = append(args, val)
		cols = append(cols, fmt.Sprintf("%s = $%d", col, len(args)))
	}
	sql := `update app.kt_deals set ` + strings.Join(cols, ", ") + `, version = version + 1 where id = $1`
	if _, err := tx.Exec(ctx, sql, args...); err != nil { //nolint:gosec // G202: column names come from the fixed list in parseDealChanges
		return uniqueError(err)
	}
	return nil
}

/* ───────────── Copy from Bitrix24 ───────────── */

type backfillResult struct {
	Created   int               `json:"created"`
	Linked    int               `json:"linked"`   // an existing number now linked to its Bitrix24 item
	Existing  int               `json:"existing"` // already copied
	NoStudent int               `json:"noStudent"`
	NoNumber  int               `json:"noNumber"`
	NotPaid   int               `json:"notPaid"` // at ТӨЛӨӨГҮЙ: not copied
	Problems  []backfillProblem `json:"problems"`
}

type backfillProblem struct {
	EntityType int    `json:"entityType"`
	ItemID     int64  `json:"itemId"`
	Title      string `json:"title"`
	Number     string `json:"number"`
	Problem    string `json:"problem"` // bad_number | number_taken | student_has_other_number
	StudentID  string `json:"studentId,omitempty"`
}

// POST /admin/v1/kt/deals/backfill — copy the KT items Bitrix24 already has (D4 pipeline 47, D2 Mongolia
// pipeline 37) whose contact is an app student. Safe to run again: an item already copied is left alone. An item
// at ТӨЛСӨН becomes a handed-over number, one at ШИНЭ ДУГААР a signed one; ТӨЛӨӨГҮЙ items are not copied. Numbers
// that can't be read, or that clash, come back as a list to fix by hand.
func (m *Module) backfill(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canWork() {
		return httpx.ErrForbidden
	}
	if m.feed == nil {
		return httpx.NewError(http.StatusServiceUnavailable, "bitrix_unavailable", "")
	}
	ctx := r.Context()
	items, err := m.feed.KTItems(ctx)
	if err != nil {
		return httpx.NewError(http.StatusBadGateway, "bitrix_error", "Bitrix24 didn't answer: try again")
	}
	res := backfillResult{Problems: []backfillProblem{}}
	for _, it := range items {
		if err := m.backfillItem(ctx, it, a, &res); err != nil {
			return err
		}
	}
	if err := audit.Log(ctx, m.d.DB, a.AccountID, "kt.deal.backfill", "", map[string]any{
		"created": res.Created, "linked": res.Linked, "existing": res.Existing, "problems": len(res.Problems)}); err != nil {
		return err
	}
	return httpx.OK(w, res)
}

func (m *Module) backfillItem(ctx context.Context, it Item, a access, res *backfillResult) error {
	problem := func(kind, student string) {
		res.Problems = append(res.Problems, backfillProblem{EntityType: it.EntityType, ItemID: it.ID, Title: it.Title,
			Number: it.Number, Problem: kind, StudentID: student})
	}
	var exists bool
	if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.kt_deals where bitrix_entity_type = $1 and bitrix_item_id = $2)`,
		it.EntityType, it.ID).Scan(&exists); err != nil {
		return err
	}
	if exists {
		res.Existing++
		return nil
	}
	if it.Stage == "not_paid" {
		res.NotPaid++
		return nil
	}
	var student string
	err := m.d.DB.QueryRow(ctx, `select account_id::text from app.students where bitrix_contact_id = $1`, it.ContactID).Scan(&student)
	if db.IsNoRows(err) || it.ContactID == 0 {
		res.NoStudent++
		return nil
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(it.Number) == "" {
		res.NoNumber++
		return nil
	}
	number := NormalizePhone(it.Number)
	if number == "" {
		problem("bad_number", student)
		return nil
	}
	if !isKT(it.Carrier) {
		problem("other_carrier", student)
		return nil
	}
	status := "signed"
	var handed *time.Time
	if it.Stage == "paid" {
		status = "sim_handed"
		// The "connected on" date when the agent filled it, else the day the item was made.
		if d, err := time.Parse(time.DateOnly, firstN(it.Connected, 10)); err == nil {
			handed = &d
		} else if !it.Created.IsZero() {
			d := it.Created.In(seoul)
			day := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
			handed = &day
		}
	}
	return pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		// The student's open number, if they have one: the same number gets linked, another one is a clash.
		var openID, openNumber *string
		var openItem *int64
		err := tx.QueryRow(ctx, `
			select id::text, korean_number, bitrix_item_id from app.kt_deals
			where student_id = $1 and status not in ('cancelled', 'ended') for update`, student).Scan(&openID, &openNumber, &openItem)
		if err != nil && !db.IsNoRows(err) {
			return err
		}
		if openID != nil {
			if openNumber != nil && *openNumber == number && openItem == nil {
				if _, err := tx.Exec(ctx, `update app.kt_deals set bitrix_entity_type = $2, bitrix_item_id = $3, version = version + 1 where id = $1`,
					*openID, it.EntityType, it.ID); err != nil {
					return err
				}
				res.Linked++
				return nil
			}
			problem("student_has_other_number", student)
			return nil
		}
		var taken bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from app.kt_deals where korean_number = $1 and status not in ('cancelled', 'ended'))`,
			number).Scan(&taken); err != nil {
			return err
		}
		if taken {
			problem("number_taken", student)
			return nil
		}
		if _, err := tx.Exec(ctx, `
			insert into app.kt_deals (student_id, status, korean_number, sim_handed_on, bitrix_entity_type, bitrix_item_id, source, created_by, process)
			values ($1, $2, $3, $4, $5, $6, 'backfill', $7, (select `+processOf+` from app.students s where s.account_id = $1))`, student, status, number, handed, it.EntityType, it.ID, a.AccountID); err != nil {
			return uniqueError(err)
		}
		res.Created++
		return nil
	})
}

// isKT: the item's carrier is KT, or not filled in (the pipelines are for KT numbers, and most items leave the
// field empty). Another carrier's number is listed for the agent, not copied.
func isKT(carrier string) bool {
	c := strings.ToLower(strings.Join(strings.Fields(carrier), ""))
	if c == "" {
		return true
	}
	return c == "kt" || c == "кт" || strings.HasPrefix(c, "kt(") || strings.HasPrefix(c, "ktcorp") || c == "olleh" ||
		strings.Contains(c, "케이티") || c == "kt모바일" || c == "ktm" || c == "ktmmobile"
}

func firstN(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// numberPattern turns what the agent types into a LIKE pattern on the stored +8210… form: a whole number in any
// format, or part of one ("0104444" from the start, "4444-4444" anywhere). Text that isn't a number matches nothing.
func numberPattern(q string) string {
	if n := NormalizePhone(q); n != "" {
		return n
	}
	var d strings.Builder
	for _, r := range q {
		switch {
		case r >= '0' && r <= '9':
			d.WriteRune(r)
		case unicode.IsSpace(r), strings.ContainsRune("+-.()", r):
		default:
			return "-" // never matches: stored numbers have no dash
		}
	}
	digits := d.String()
	switch {
	case len(digits) < 3:
		return "-"
	case strings.HasPrefix(digits, "82"):
		return "+" + digits + "%"
	case strings.HasPrefix(digits, "0"):
		return "+82" + digits[1:] + "%"
	}
	return "%" + digits + "%"
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(s)
}
