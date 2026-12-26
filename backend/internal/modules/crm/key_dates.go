package crm

// The student's key dates: interviews, payment and document deadlines, flights, class starts. They are the same
// Bitrix24 date fields as the dashboard's Хуваарь (apps/admin/shared/dates.ts, in data/rules.json as "dates"), read
// from the student's deal and the smart-process items on their contact, through bitrix.Filter. The dates Bitrix24 has no
// field for are kept here by staff (registration.go).

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// A deadline that passed stays this many days, as late (dates.ts collectDates' past).
const keyDatesLate = 14

type keyDate struct {
	Kind     string  `json:"kind"`
	Label    string  `json:"label"`
	Date     string  `json:"date"` // YYYY-MM-DD
	Time     *string `json:"time"` // HH:MM when the field has a time of day
	Days     int     `json:"days"` // from today; negative = late
	Deadline bool    `json:"deadline"`
	School   *string `json:"school"` // whose date it is, when the record names a university
	paid     bool    // the receipt of this payment is in: shown, but nobody is reminded (reminders.go)
}

// datedItem is one of the student's records, already through bitrix.Filter.
type datedItem struct {
	et      int
	id      int64
	stageID string
	values  map[string]any
	school  *string
	paid    map[string]bool // date fields whose payment has its receipt
}

// GET /v1/key-dates → {dates}: the student's upcoming dates, soonest first, and deadlines up to 14 days late.
func (m *Module) studentKeyDates(w http.ResponseWriter, r *http.Request) error {
	res, err := m.KeyDates(r.Context(), auth.MustFrom(r.Context()).AccountID)
	if err != nil {
		return err
	}
	return httpx.OK(w, res)
}

// KeyDates is what GET /v1/key-dates answers for the student. Guardians read their child's (modules/guardians).
func (m *Module) KeyDates(ctx context.Context, studentID string) (map[string]any, error) {
	dates, err := m.keyDates(ctx, studentID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"dates": dates}, nil
}

func (m *Module) keyDates(ctx context.Context, studentID string) ([]keyDate, error) {
	none := []keyDate{}
	var contactID, dealID *int64
	err := m.d.DB.QueryRow(ctx, `select bitrix_contact_id, bitrix_deal_id from app.students where account_id = $1`, studentID).
		Scan(&contactID, &dealID)
	if db.IsNoRows(err) || (err == nil && contactID == nil) || !m.d.Bitrix.Configured() {
		return none, nil
	}
	if err != nil {
		return nil, err
	}
	codes := map[int][]string{}
	for _, f := range rules.Dates {
		codes[f.ET] = append(codes[f.ET], f.Code)
	}
	if codes[spD2KR] == nil {
		codes[spD2KR] = []string{} // no date fields in Bitrix24, but registrations of ours
	}
	cmds := map[string]bitrix.Cmd{}
	for et, cs := range codes {
		filter := map[string]any{"contactId": *contactID}
		switch {
		case et == 2 && dealID != nil:
			filter["@id"] = []int64{*dealID} // answered by our copy; a plain "id" goes to Bitrix24
		case et == 2 || !slices.Contains(childTypes, et):
			continue
		}
		sel := append([]string{"id", "stageId", "contactId"}, cs...)
		if et != 2 {
			sel = append(sel, receiptFields(et)...)
			for code, other := range rules.Schools.OtherName[strconv.Itoa(et)] {
				sel = append(sel, code, other)
			}
		}
		cmds[strconv.Itoa(et)] = bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{"entityTypeId": et, "filter": filter,
			"select": sel, "useOriginalUfNames": "Y"}}
	}
	if len(cmds) == 0 {
		return none, nil
	}
	res, err := m.copy.Batch(ctx, cmds)
	if err != nil {
		return nil, bitrixUnavailable(err)
	}
	p := m.portalNow(ctx, false).Portal
	var items []datedItem
	for key := range cmds {
		et, _ := strconv.Atoi(key)
		entity := bitrix.EntitySPA
		if et == 2 {
			entity = bitrix.EntityDeal
		}
		for _, it := range decodeItems(res.Results[key], "items") {
			if num(it["contactId"]) != *contactID { // the filter should have done it; another student's dates never go out
				continue
			}
			var school *string
			if et != 2 { // the deal's date (class start) is not one school's
				school = m.itemSchoolName(ctx, p, et, it)
			}
			paid, err := m.paidDates(ctx, studentID, et, num(it["id"]), it)
			if err != nil {
				return nil, err
			}
			items = append(items, datedItem{paid: paid, et: et, id: num(it["id"]), stageID: str(it["stageId"]), school: school, values: bitrix.Filter(entity, it, bitrix.AudienceStudent)})
		}
	}
	var applications []itemKey
	for _, it := range items {
		if inRegistration(it.stageID) {
			applications = append(applications, itemKey{it.et, it.id})
		}
	}
	regs, err := m.registrations(ctx, applications)
	if err != nil {
		return nil, err
	}
	now := time.Now().In(ulaanbaatar)
	dates := collectKeyDates(p, rules.Dates, items, now)
	for _, it := range items {
		dates = append(dates, registrationKeyDates(p, it.stageID, it.school, regs[itemKey{it.et, it.id}], now)...)
	}
	fees, err := m.agencyKeyDates(ctx, studentID, *contactID, dealID, now)
	if err != nil {
		return nil, err
	}
	dates = append(dates, fees...)
	sortKeyDates(dates)
	return dates, nil
}

var dateValue = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})(?:[T ](\d{2}):(\d{2}))?`)

// collectKeyDates is dates.ts collectDates for one student, without its "ahead" limit (a student wants the flight
// even months away) and without records in a failure stage (a school they dropped).
func collectKeyDates(p *Portal, fields []dateField, items []datedItem, now time.Time) []keyDate {
	today, _ := time.Parse(time.DateOnly, now.Format(time.DateOnly))
	out := []keyDate{}
	seen := map[string]bool{}
	// Robots copy a school's dates to its next record (visa, travel). The furthest record has the date staff keep up:
	// the copies left behind on the earlier ones don't show beside it.
	far := func(it datedItem) int {
		place, _ := SPAStepOf(it.stageID)
		return place.Milestone
	}
	items = slices.Clone(items)
	slices.SortStableFunc(items, func(a, b datedItem) int { return far(b) - far(a) })
	newest := map[string]int{}
	for _, it := range items {
		if s := p.StageOf(it.stageID); s != nil && s.Semantics == "failure" {
			continue
		}
		for _, f := range fields {
			def := p.Fields[strconv.Itoa(f.ET)][f.Code]
			if f.ET != it.et || def == nil || (def.Type != "date" && def.Type != "datetime") || !openAt(f.OpenAt, it.stageID) {
				continue
			}
			v := it.values[f.Code]
			if isEmpty(v, def.Type) {
				continue
			}
			if it.school != nil {
				k := f.Code + *it.school
				if at, ok := newest[k]; ok && at > far(it) {
					continue
				}
				newest[k] = far(it)
			}
			if list, ok := v.([]any); ok && len(list) > 0 {
				v = list[0]
			}
			s, _ := v.(string)
			m := dateValue.FindStringSubmatch(s)
			if m == nil {
				continue
			}
			day, err := time.Parse(time.DateOnly, m[1])
			if err != nil {
				continue
			}
			var at *string
			if f.ValidDays > 0 {
				day = day.AddDate(0, 0, f.ValidDays)
			} else if m[2] != "" && m[2]+":"+m[3] != "00:00" {
				hm := m[2] + ":" + m[3]
				at = &hm
			}
			days := int(day.Sub(today).Hours() / 24)
			if days < 0 && (!f.Deadline || -days > keyDatesLate) {
				continue
			}
			key := f.Code + day.Format(time.DateOnly) + deref(it.school)
			if seen[key] {
				continue
			}
			seen[key] = true
			label := strings.TrimRight(strings.TrimSpace(def.Label), " :")
			out = append(out, keyDate{Kind: f.Kind, Label: label, Date: day.Format(time.DateOnly), Time: at, Days: days, Deadline: f.Deadline, School: it.school, paid: it.paid[f.Code]})
		}
	}
	sortKeyDates(out)
	return out
}

func sortKeyDates(dates []keyDate) {
	slices.SortStableFunc(dates, func(a, b keyDate) int {
		if a.Days != b.Days {
			return a.Days - b.Days
		}
		return strings.Compare(deref(a.Time), deref(b.Time))
	})
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// openAt: dates.ts open(). No stages = any stage; "DT1042_21:*" = any stage of that pipeline.
func openAt(stages []string, stageID string) bool {
	if len(stages) == 0 {
		return true
	}
	return slices.ContainsFunc(stages, func(s string) bool {
		if p, ok := strings.CutSuffix(s, "*"); ok {
			return strings.HasPrefix(stageID, p)
		}
		return s == stageID
	})
}
