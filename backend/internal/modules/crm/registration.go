package crm

// The school's online registration of one application: its number, when it was sent, and the interview, exam and result
// dates. Staff fill them in on the application's card (app.crm_extras "admissions", the per-university fields of
// apps/admin/shared/admissions.ts): Eduline registers the student and hears the dates first. Bitrix24 has no fields for
// them, except D2 Mongolia's interview. The student sees them on the application's card (application.Details) and
// among their key dates.

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

const f1046InterviewAt = "UF_CRM_11_INTERVIEW_AT" // Ярилцлагын огноо, цаг

// registrationKeys: what may be kept beside a D2 Mongolia application, which has no admissions pop-up of its own.
var registrationKeys = []string{"applicationNo", "appliedAt", "examAt", "resultAt"}

// registrationPipelines: where an application is registered with the school.
var registrationPipelines = []string{"DT1050_27:", "DT1046_25:"}

// registrationDates: the dates, how the student reads them, and the stage that is about each.
var registrationDates = []struct {
	key, label string
	stages     []string
}{
	{"interviewAt", "Ярилцлага", []string{"DT1050_27:CLIENT", "DT1046_25:CLIENT"}},
	{"examAt", "Шалгалт", []string{"DT1050_27:UC_O5ALGL"}},
	{"resultAt", "Хариу гарах өдөр", []string{"DT1050_27:UC_658QFR", "DT1046_25:UC_EP0QW9"}},
}

// propertyStages: where the student makes the property pledge contract at the office (documents/property.go lists the
// papers for it).
var propertyStages = []string{"DT1042_19:UC_JJ0W19", "DT1042_21:UC_41LF8J", "DT1046_25:UC_BKCXGD"}

const propertyHow = "Өмчлөгч өөрөө эсвэл итгэмжлэгдсэн төлөөлөгч нь оффис дээр ирж байгуулна. Өдрөө зөвлөхтэйгөө тохироорой."

// AtPropertyStage: the application waits for the property papers and contract.
func AtPropertyStage(stageID string) bool { return slices.Contains(propertyStages, stageID) }

func inRegistration(stageID string) bool {
	return slices.ContainsFunc(registrationPipelines, func(p string) bool { return strings.HasPrefix(stageID, p) })
}

type itemKey struct {
	et int
	id int64
}

// registrations: what staff filled in for each of these applications. Only the fields a student sees.
func (m *Module) registrations(ctx context.Context, keys []itemKey) (map[itemKey]map[string]string, error) {
	out := map[itemKey]map[string]string{}
	if len(keys) == 0 {
		return out, nil
	}
	ets, ids := make([]int, len(keys)), make([]int64, len(keys))
	for i, k := range keys {
		ets[i], ids[i] = k.et, k.id
	}
	rows, err := m.d.DB.Query(ctx, `select entity_type_id, item_id, coalesce(value->>'applicationNo', ''), coalesce(value->>'appliedAt', ''),
		coalesce(value->>'interviewAt', ''), coalesce(value->>'examAt', ''), coalesce(value->>'resultAt', '')
		from app.crm_extras where key = 'admissions' and (entity_type_id, item_id) in (select * from unnest($1::int[], $2::bigint[]))`, ets, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k itemKey
		var no, applied, interview, exam, result string
		if err := rows.Scan(&k.et, &k.id, &no, &applied, &interview, &exam, &result); err != nil {
			return nil, err
		}
		out[k] = map[string]string{"applicationNo": strings.TrimSpace(no), "appliedAt": applied, "interviewAt": interview, "examAt": exam, "resultAt": result}
	}
	return out, rows.Err()
}

// readDate reads "2027-01-15", "2027-01-15T10:30" or Bitrix24's "2027-01-15T10:30:00+08:00". at is "" without a time of day.
func readDate(v string) (day time.Time, at string, ok bool) {
	x := dateValue.FindStringSubmatch(v)
	if x == nil {
		return day, "", false
	}
	day, err := time.Parse(time.DateOnly, x[1])
	if err != nil {
		return day, "", false
	}
	if x[2] != "" && x[2]+":"+x[3] != "00:00" {
		at = x[2] + ":" + x[3]
	}
	return day, at, true
}

func dayInWords(day time.Time, at string) string {
	s := fmt.Sprintf("%d-р сарын %d", int(day.Month()), day.Day())
	if at != "" {
		s += ", " + at
	}
	return s
}

func daysTo(day, now time.Time) int {
	today, _ := time.Parse(time.DateOnly, now.Format(time.DateOnly))
	return int(day.Sub(today).Hours() / 24)
}

// registrationKeyDates: the key dates of one application that is still going on.
func registrationKeyDates(p *Portal, stageID string, school *string, reg map[string]string, now time.Time) []keyDate {
	if s := p.StageOf(stageID); !inRegistration(stageID) || s == nil || s.Semantics != "process" {
		return nil
	}
	var out []keyDate
	for _, d := range registrationDates {
		day, at, ok := readDate(reg[d.key])
		if !ok || daysTo(day, now) < 0 {
			continue
		}
		out = append(out, keyDate{Kind: "interview", Label: d.label, Date: day.Format(time.DateOnly), Time: nilIfBlank(at), Days: daysTo(day, now), School: school})
	}
	return out
}

// appDetail is a line on the application's card: "Ярилцлага: 1-р сарын 15, 10:30".
type appDetail struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// stepDetails: what the student should know at this application's step. A date that isn't known yet says so when the
// step is about it.
func stepDetails(p *Portal, stageID string, reg map[string]string, now time.Time) []appDetail {
	out := []appDetail{}
	if AtPropertyStage(stageID) {
		return append(out, appDetail{"Гэрээ", propertyHow})
	}
	if s := p.StageOf(stageID); !inRegistration(stageID) || s == nil || s.Semantics != "process" {
		return out
	}
	if reg["applicationNo"] != "" {
		out = append(out, appDetail{"Бүртгэлийн дугаар", reg["applicationNo"]})
	}
	if day, _, ok := readDate(reg["appliedAt"]); ok {
		out = append(out, appDetail{"Бүртгэл илгээсэн", dayInWords(day, "")})
	}
	for _, d := range registrationDates {
		here := slices.Contains(d.stages, stageID)
		day, at, ok := readDate(reg[d.key])
		switch {
		case ok && (here || daysTo(day, now) >= 0):
			out = append(out, appDetail{d.label, dayInWords(day, at)})
		case !ok && here && d.key != "resultAt":
			out = append(out, appDetail{d.label, "өдрийг зөвлөх тань удахгүй оруулна"})
		}
	}
	return out
}

// addDetails fills in the applications' details.
func (m *Module) addDetails(ctx context.Context, tracks []appTrack, items []spaItem) error {
	byKey := map[string]spaItem{}
	var keys []itemKey
	for _, it := range items {
		byKey[strconv.Itoa(it.et)+":"+strconv.FormatInt(it.id, 10)] = it
		if inRegistration(it.stage) {
			keys = append(keys, itemKey{it.et, it.id})
		}
	}
	regs, err := m.registrations(ctx, keys)
	if err != nil {
		return err
	}
	p, now := m.portalNow(ctx, false).Portal, time.Now().In(ulaanbaatar)
	for t := range tracks {
		for a := range tracks[t].Applications {
			app := &tracks[t].Applications[a]
			it := byKey[app.Key]
			reg := regs[itemKey{it.et, it.id}]
			if it.interviewAt != "" {
				if reg == nil {
					reg = map[string]string{}
				}
				reg["interviewAt"] = it.interviewAt
			}
			app.Details = stepDetails(p, it.stage, reg, now)
		}
	}
	return nil
}
