package crm

import (
	"reflect"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
)

func TestKeyDates(t *testing.T) {
	now := time.Date(2027, 1, 10, 10, 0, 0, 0, ulaanbaatar)
	items := []datedItem{
		{et: spD4, stageID: "DT1042_19:CLIENT", values: map[string]any{
			"UF_CRM_9_1789392244584": "2027-01-15T10:30:00+08:00", // interview: in 5 days, at 10:30
			"UF_CRM_9_1789396642927": "2027-01-01T00:00:00+08:00", // tuition deadline 9 days ago: late
			"UF_CRM_9_1789396658065": "2026-12-01T00:00:00+08:00", // dorm deadline 40 days ago: gone
			"UF_CRM_9_1788082672":    []any{"2027-05-01T08:00:00+08:00"},
			"UF_CRM_9_1789392201838": "2027-01-20", // documents: closed once past 1.UC_RSS1BZ
		}},
		{et: spD4, stageID: "DT1042_19:FAIL", values: map[string]any{"UF_CRM_9_1789392244584": "2027-01-12T09:00:00+08:00"}},
		{et: 2, stageID: "C7:NEW", values: map[string]any{"UF_CRM_1791265298": "2026-12-01"}}, // class started: gone
	}
	got := collectKeyDates(Snapshot(), rules.Dates, items, now)
	type short struct {
		Label string
		Days  int
		Time  string
	}
	var have []short
	for _, d := range got {
		have = append(have, short{d.Label, d.Days, deref(d.Time)})
	}
	want := []short{
		{"Сургалтын төлбөр төлөх хугацаа", -9, ""},
		{"Ярилцлага авах өдөр", 5, "10:30"},
		{"Нислэгийн өдөр цаг", 111, "08:00"},
	}
	// Two schools with the same date are two dates, each with its school.
	a, b := "Ёнсэй", "Инха"
	two := collectKeyDates(Snapshot(), rules.Dates, []datedItem{
		{et: spD4, stageID: "DT1042_19:CLIENT", school: &a, values: map[string]any{"UF_CRM_9_1789392244584": "2027-01-15T10:30:00+08:00"}},
		{et: spD4, stageID: "DT1042_19:CLIENT", school: &b, values: map[string]any{"UF_CRM_9_1789392244584": "2027-01-15T10:30:00+08:00"}},
	}, now)
	if len(two) != 2 || deref(two[0].School) != a || deref(two[1].School) != b {
		t.Errorf("one interview day at two schools: %+v", two)
	}
	// The flight was moved on the visa record: the old day on the finished school record doesn't show too.
	moved := collectKeyDates(Snapshot(), rules.Dates, []datedItem{
		{et: spD4, stageID: "DT1042_19:SUCCESS", school: &a, values: map[string]any{"UF_CRM_9_1788082672": "2027-02-01T08:00:00+08:00"}},
		{et: spD4, stageID: "DT1042_21:UC_PPYECO", school: &a, values: map[string]any{"UF_CRM_9_1788082672": "2027-02-05T08:00:00+08:00"}},
	}, now)
	if len(moved) != 1 || moved[0].Date != "2027-02-05" {
		t.Errorf("a flight moved to another day: %+v", moved)
	}
	if !reflect.DeepEqual(have, want) {
		t.Errorf("key dates:\n got %+v\nwant %+v", have, want)
	}
}

// Every date the dashboard shows staff is one the student may see: a field missing from bitrix.Filter would vanish.
func TestKeyDateFieldsReachStudents(t *testing.T) {
	for _, f := range rules.Dates {
		entity := bitrix.EntitySPA
		if f.ET == 2 {
			entity = bitrix.EntityDeal
		}
		if len(bitrix.Filter(entity, map[string]any{f.Code: "2027-01-01"}, bitrix.AudienceStudent)) == 0 {
			t.Errorf("%d %s is in dates.ts but not shown to students in bitrix/fields.go", f.ET, f.Code)
		}
	}
}
