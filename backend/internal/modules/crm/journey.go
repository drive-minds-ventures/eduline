package crm

// What the dashboard keeps beside a student after the contract, in one answer for the card (translation, the parcel to
// Seoul, services, terms in Korea, the registration fee's year), and what of it needs the consultant now.

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const (
	ownSigned     = "OWN_SIGNED"
	dealConfirmed = "UF_CRM_1795160668496" // Гэрээ баталгаажуулсан огноо
	dealFeePaid   = "UF_CRM_1789181770267" // Бүртгэлийн хураамж төлсөн өдөр
)

// feeYear: the registration fee is good for a year from the contract (D2 Mongolia and D4 contracts, 5.2).
type feeYear struct {
	ContractOn string `json:"contractOn"`
	Until      string `json:"until"`
	DaysLeft   int    `json:"daysLeft"`
	Warn       bool   `json:"warn"`
}

// contractDates: when each deal's contract was made: typed by the team, else signed in the app, else confirmed, else paid.
func (m *Module) contractDates(ctx context.Context, deals map[int64]item) (map[int64]string, error) {
	ids := make([]int64, 0, len(deals))
	for id := range deals {
		ids = append(ids, id)
	}
	own, err := ownValues(ctx, m.d.DB, ids)
	if err != nil {
		return nil, err
	}
	signed := map[int64]string{}
	rows, err := m.d.DB.Query(ctx, `select bitrix_deal_id, to_char(max(signed_at) at time zone 'Asia/Ulaanbaatar', 'YYYY-MM-DD') from app.student_contracts
		where bitrix_deal_id = any($1) and training_class_id is null and voided_at is null group by 1`, ids)
	if err != nil {
		return nil, err
	}
	var id int64
	var on string
	if _, err := pgx.ForEachRow(rows, []any{&id, &on}, func() error { signed[id] = on; return nil }); err != nil {
		return nil, err
	}
	out := map[int64]string{}
	for id, d := range deals {
		for _, v := range []string{own[id][ownSigned], signed[id], jsString(d[dealConfirmed]), jsString(d[dealFeePaid])} {
			if len(v) >= 10 && isDate(v[:10]) {
				out[id] = v[:10]
				break
			}
		}
	}
	return out, nil
}

func feeYearOf(contractOn string, valid, warn float64, now time.Time) *feeYear {
	day, err := time.Parse(time.DateOnly, contractOn)
	if err != nil {
		return nil
	}
	until := day.AddDate(0, 0, int(valid))
	left := daysTo(until, now)
	return &feeYear{ContractOn: contractOn, Until: until.Format(time.DateOnly), DaysLeft: left, Warn: left <= int(warn)}
}

func (m *Module) feeSettings(ctx context.Context) (valid, warn float64, err error) {
	if valid, err = feeValidDays.Get(ctx, m.d.DB); err != nil {
		return
	}
	warn, err = feeWarnDays.Get(ctx, m.d.DB)
	return
}

// pastFee: stages where the registration fee's year no longer matters, because the student got their visa.
var pastFee = map[int][]int{spD2MN: {37}, spD4: {41, 43, 47}}

// GET /admin/v1/crm/journey/{et}/{id}
func (m *Module) journey(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	if !slices.Contains([]int{2, spD4, spD2MN, spD2KR}, et) {
		return httpx.BadRequest("no journey for this kind of record")
	}
	ctx := r.Context()
	p := personaFrom(ctx)
	it, ref, err := m.pageItem(ctx, et, id)
	if err != nil {
		return err
	}
	if !CanRead(p, ref) {
		return errCantOpen
	}
	money := seesServiceMoney(p)
	out := map[string]any{"canEdit": CanEdit(p, ref), "canConfirm": serviceMoney(p), "ownStudent": !CanConfirmFeeOn(p, ref) && CanConfirmFee(p),
		"canPay": paysUniversities(p), "canArrivals": seesArrivals(p), "money": money, "dealId": int64(0), "own": map[string]string{}, "canEditDeal": false,
		"fee": nil, "batch": nil, "terms": []koreaTerm{}, "limits": nil, "degreeDeal": int64(0)}

	dealID, err := m.itemDealID(ctx, et, it)
	if err != nil {
		return bitrixUnavailable(err)
	}
	if dealID != 0 {
		deal, dref, err := m.pageItem(ctx, 2, dealID)
		switch {
		case err != nil:
			logWarn(ctx, "crm: the card's deal not read", err)
		case CanRead(p, dref):
			own, err := ownValues(ctx, m.d.DB, []int64{dealID})
			if err != nil {
				return err
			}
			if own[dealID] != nil {
				out["own"] = own[dealID]
			}
			out["dealId"], out["canEditDeal"] = dealID, CanEdit(p, dref)
			if (dref.CategoryID == 7 || dref.CategoryID == 5) && !slices.Contains(pastFee[et], ref.CategoryID) {
				dates, err := m.contractDates(ctx, map[int64]item{dealID: deal})
				if err != nil {
					return err
				}
				valid, warn, err := m.feeSettings(ctx)
				if err != nil {
					return err
				}
				if f := feeYearOf(dates[dealID], valid, warn, time.Now().In(ulaanbaatar)); f != nil {
					out["fee"] = f
				}
			}
		default: // the translation is no secret from who works on the student's papers
			own, err := ownValues(ctx, m.d.DB, []int64{dealID})
			if err != nil {
				return err
			}
			some := map[string]string{}
			for _, k := range []string{ownTranslate, ownTrStatus, ownTrNote} {
				if v := own[dealID][k]; v != "" {
					some[k] = v
				}
			}
			out["own"] = some
			if doesTranslations(p) {
				out["dealId"] = dealID
			}
		}
	}
	list := []studentService{}
	if contact := num(it["contactId"]); contact != 0 {
		if list, err = m.services(ctx, m.d.DB, `where s.contact_id = $1 and (s.kind not in ('app_fee', 'visa_seoul') or (s.entity_type_id = $2 and s.item_id = $3))
			order by s.status = 'cancelled', s.created_at`, contact, et, id); err != nil {
			return err
		}
		if !money {
			for i := range list {
				list[i].Amount, list[i].Receipt = nil, nil
			}
		}
	}
	out["services"] = list
	var batch struct {
		SentOn      string  `json:"sentOn"`
		Carrier     string  `json:"carrier"`
		Tracking    string  `json:"tracking"`
		ReceivedOn  *string `json:"receivedOn"`
		ForwardedOn *string `json:"forwardedOn"`
	}
	err = m.d.DB.QueryRow(ctx, `select b.sent_on::text, b.carrier, b.tracking, b.received_on::text, i.forwarded_on::text from app.paper_batch_items i
		join app.paper_batches b on b.id = i.batch_id where i.entity_type_id = $1 and i.item_id = $2`, et, id).Scan(&batch.SentOn, &batch.Carrier, &batch.Tracking, &batch.ReceivedOn, &batch.ForwardedOn)
	if err == nil {
		out["batch"] = batch
	} else if !db.IsNoRows(err) {
		return err
	}
	if et == spD4 && ref.CategoryID == d4KoreaCategory {
		limits, err := m.attendanceLimits(ctx)
		if err != nil {
			return err
		}
		ours, err := m.ourTerms(ctx, []int64{id})
		if err != nil {
			return err
		}
		out["limits"], out["terms"] = limits, termsOf(m.portalNow(ctx, false).Portal, it, ours[id], limits)
		if out["degreeDeal"], err = m.degreeDeal(ctx, num(it["contactId"])); err != nil {
			return err
		}
	}
	return httpx.OK(w, out)
}

type journeyAlert struct {
	Kind         string   `json:"kind"` // fee_year | attendance
	EntityTypeID int      `json:"entityTypeId"`
	ID           int64    `json:"id"`
	Student      string   `json:"student"`
	ContactID    int64    `json:"contactId"`
	AssignedByID *int64   `json:"assignedById"`
	DaysLeft     int      `json:"daysLeft"`       // fee_year: below zero, it has run out
	Until        string   `json:"until"`          // fee_year
	Term         int      `json:"term,omitempty"` // attendance
	Attendance   *float64 `json:"attendance,omitempty"`
	Level        string   `json:"level,omitempty"`
	Legal        float64  `json:"legal,omitempty"`
}

// feeAlertUntil: how long a fee that ran out stays on the list.
const feeAlertUntil = -30

// GET /admin/v1/crm/journey-alerts?team=d2mn|d4mn&mine=1: registration fees about to run out, and D4 students in Korea whose
// attendance is under the warning and whose family nobody has told.
func (m *Module) journeyAlerts(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := personaFrom(ctx)
	out := []journeyAlert{}
	q := ListQuery{Team: r.URL.Query().Get("team"), IncludeReadOnly: true}
	if q.Team != "d2mn" && q.Team != "d4mn" {
		return httpx.OK(w, out)
	}
	mine := r.URL.Query().Get("mine") == "1"
	list := func(et int, filter map[string]any, sel []string) ([]item, error) {
		// A person's scope for this pipeline: their own students, or everyone's
		cat, _ := filter["categoryId"].(int)
		q.EntityTypeID, q.CategoryID = &et, &cat
		scopes := scopesForQuery(p, q)
		if len(scopes) == 0 {
			return nil, nil
		}
		if scopes[0].Own || mine {
			if p.BitrixUserID == nil {
				return nil, nil
			}
			filter["assignedById"] = *p.BitrixUserID
		}
		items, err := m.listItems(ctx, et, filter, append(slices.Clone(baseSelect), sel...), nil, 3000)
		if err != nil {
			return nil, bitrixUnavailable(err)
		}
		return items, nil
	}
	alertOf := func(kind string, et int, it item) journeyAlert {
		return journeyAlert{Kind: kind, EntityTypeID: et, ID: num(it["id"]), Student: str(it["title"]), ContactID: num(it["contactId"]), AssignedByID: nullable(num(it["assignedById"]))}
	}

	pipeline, et, won := 7, spD2MN, "C7:WON"
	if q.Team == "d4mn" {
		pipeline, et, won = 5, spD4, "C5:WON"
	}
	deals, err := list(2, map[string]any{"categoryId": pipeline, "stageId": won}, []string{dealConfirmed, dealFeePaid})
	if err != nil {
		return err
	}
	byID := map[int64]item{}
	for _, d := range deals {
		byID[num(d["id"])] = d
	}
	dates, err := m.contractDates(ctx, byID)
	if err != nil {
		return err
	}
	valid, warn, err := m.feeSettings(ctx)
	if err != nil {
		return err
	}
	var fees []journeyAlert
	var contacts []int64
	for _, d := range deals {
		f := feeYearOf(dates[num(d["id"])], valid, warn, time.Now().In(ulaanbaatar))
		if f == nil || !f.Warn || f.DaysLeft < feeAlertUntil {
			continue
		}
		a := alertOf("fee_year", 2, d)
		a.DaysLeft, a.Until = f.DaysLeft, f.Until
		fees, contacts = append(fees, a), append(contacts, a.ContactID)
	}
	if len(fees) > 0 {
		// Only while the student is still on the way: one of their cards is open before the visa.
		waiting := map[int64]bool{}
		for i := 0; i < len(contacts); i += 50 {
			cards, err := m.listItems(ctx, et, map[string]any{"@contactId": contacts[i:min(i+50, len(contacts))]}, []string{"id", "contactId", "categoryId", "stageId"}, nil, 1000)
			if err != nil {
				return bitrixUnavailable(err)
			}
			portal := m.portalNow(ctx, false).Portal
			for _, c := range cards {
				s := portal.StageOf(str(c["stageId"]))
				if s != nil && s.Semantics == "process" && !slices.Contains(pastFee[et], int(num(c["categoryId"]))) {
					waiting[num(c["contactId"])] = true
				}
			}
		}
		for _, a := range fees {
			if waiting[a.ContactID] {
				out = append(out, a)
			}
		}
	}

	if q.Team == "d4mn" {
		if out, err = m.attendanceAlerts(ctx, out, list, alertOf); err != nil {
			return err
		}
	}
	ids := make([]int64, len(out))
	for i, a := range out {
		ids[i] = a.ContactID
	}
	names, err := m.contactNames(ctx, ids)
	if err != nil {
		return err
	}
	for i := range out {
		if n := names[out[i].ContactID]; n != "" {
			out[i].Student = n
		}
	}
	return httpx.OK(w, out)
}

func (m *Module) attendanceAlerts(ctx context.Context, out []journeyAlert, list func(int, map[string]any, []string) ([]item, error), alertOf func(string, int, item) journeyAlert) ([]journeyAlert, error) {
	var sel []string
	for _, f := range d4TermFields {
		sel = append(sel, f.attendance)
	}
	items, err := list(spD4, map[string]any{"categoryId": d4KoreaCategory}, sel)
	if err != nil {
		return out, err
	}
	limits, err := m.attendanceLimits(ctx)
	if err != nil {
		return out, err
	}
	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = num(it["id"])
	}
	ours, err := m.ourTerms(ctx, ids)
	if err != nil {
		return out, err
	}
	portal := m.portalNow(ctx, false).Portal
	rank := map[string]int{"legal": 0, "urgent": 1, "warn": 2}
	from := len(out)
	for _, it := range items {
		if s := portal.StageOf(str(it["stageId"])); s == nil || s.Semantics != "process" {
			continue
		}
		var last *koreaTerm // the newest term with an attendance is the one immigration looks at next
		for _, t := range termsOf(portal, it, ours[num(it["id"])], limits) {
			if t.Attendance != nil {
				last = &t
			}
		}
		if last == nil || last.Level == "" || last.ContactedAt != nil {
			continue
		}
		a := alertOf("attendance", spD4, it)
		a.Term, a.Attendance, a.Level, a.Legal = last.Term, last.Attendance, last.Level, limits.Legal
		out = append(out, a)
	}
	slices.SortStableFunc(out[from:], func(a, b journeyAlert) int {
		if d := rank[a.Level] - rank[b.Level]; d != 0 {
			return d
		}
		return strings.Compare(a.Student, b.Student)
	})
	return out, nil
}
