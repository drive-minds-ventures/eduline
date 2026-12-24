package crm

import (
	"slices"
	"testing"
	"time"
)

func app(et int, school string, at time.Time, v map[string]string) uniRow {
	return uniRow{EntityTypeID: et, School: school, Values: v, at: at}
}

func TestUniOutcome(t *testing.T) {
	st := func(ids ...string) []item {
		var out []item
		for _, id := range ids {
			out = append(out, item{"stageId": id})
		}
		return out
	}
	for name, c := range map[string]struct {
		et    int
		items []item
		want  map[string]string
	}{
		"under way":                    {1050, st("DT1050_27:UC_658QFR", "DT1050_33:SUCCESS"), map[string]string{}},
		"accepted":                     {1050, st("DT1050_27:UC_ME3XE2"), map[string]string{"result": "accepted"}},
		"rejected":                     {1050, st("DT1050_27:FAIL"), map[string]string{"result": "rejected"}},
		"chosen, tuition":              {1050, st("DT1050_27:SUCCESS", "DT1050_35:NEW"), map[string]string{"result": "accepted", "enrol": "yes"}},
		"enrolled":                     {1050, st("DT1050_27:SUCCESS", "DT1050_35:SUCCESS"), map[string]string{"result": "accepted", "enrol": "yes", "visa": "approved", "final": "yes"}},
		"dropped at tuition":           {1050, st("DT1050_27:SUCCESS", "DT1050_35:FAIL"), map[string]string{"result": "accepted", "enrol": "no", "final": "no"}},
		"passed, went elsewhere":       {1050, []item{{"stageId": "DT1050_27:UC_OW1CBD", uniKRResult: "2333"}}, map[string]string{"result": "accepted", "enrol": "no"}},
		"contract cancelled":           {1050, st("DT1050_27:UC_9RTVKX"), map[string]string{"enrol": "no"}},
		"mongolia, visa applied":       {1046, st("DT1046_25:SUCCESS", "DT1046_31:UC_N7DNTQ"), map[string]string{"result": "accepted", "enrol": "yes", "visa": "pending"}},
		"mongolia, visa approved":      {1046, st("DT1046_31:PREPARATION"), map[string]string{"result": "accepted", "enrol": "yes", "visa": "approved"}},
		"mongolia, visa refused":       {1046, st("DT1046_31:FAIL"), map[string]string{"result": "accepted", "enrol": "yes", "visa": "refused", "final": "no"}},
		"mongolia, a stray visa field": {1046, []item{{"stageId": "DT1046_25:UC_DGBEVJ", uniMNVisa: "2605"}}, map[string]string{}},
	} {
		got := uniOutcome(c.et, c.items)
		if len(got) != len(c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
			continue
		}
		for k, v := range c.want {
			if got[k] != v {
				t.Errorf("%s: %v, want %v", name, got, c.want)
			}
		}
	}
}

func TestUniBonus(t *testing.T) {
	d := func(n int) time.Time { return time.Date(2027, 1, n, 12, 0, 0, 0, time.UTC) }
	yes, no, asked := map[string]string{"result": "accepted", "enrol": "yes"}, map[string]string{"result": "accepted", "enrol": "no"}, map[string]string{"result": "accepted"}
	for name, c := range map[string]struct {
		rows []uniRow
		lost bool
	}{
		"accepted, enrols nowhere":           {[]uniRow{app(1050, "A", d(3), no), app(1050, "B", d(9), map[string]string{"result": "rejected"})}, true},
		"one of the two is chosen":           {[]uniRow{app(1050, "A", d(3), no), app(1050, "B", d(9), yes)}, false},
		"still deciding":                     {[]uniRow{app(1050, "A", d(3), no), app(1050, "B", d(9), asked)}, false},
		"another university hasn't answered": {[]uniRow{app(1050, "A", d(3), no), app(1050, "B", d(9), map[string]string{})}, false},
		"rejected everywhere":                {[]uniRow{app(1050, "A", d(3), map[string]string{"result": "rejected"})}, false},
		"put off to the next intake":         {[]uniRow{app(1050, "A", d(3), map[string]string{"result": "accepted", "enrol": "no", "reason": "Элсэлт хойшилсон"})}, false},
		"the visa was refused":               {[]uniRow{app(1050, "A", d(3), map[string]string{"result": "accepted", "enrol": "no", "visa": "refused"})}, false},
		"no applications":                    {nil, false},
		"mongolia, accepted, enrols nowhere": {[]uniRow{app(1046, "A", d(3), no)}, false},
	} {
		s, ok := uniBonus(c.rows)
		if ok != c.lost || (s.LostAt != nil) != c.lost {
			t.Errorf("%s: %+v %v", name, s, ok)
		}
		if c.lost && (!s.LostAt.Equal(d(9)) || s.LostReason != "A") {
			t.Errorf("%s: %v %q", name, s.LostAt, s.LostReason)
		}
	}
	visa := app(1046, "A", d(20), map[string]string{"result": "accepted", "enrol": "yes", "visa": "approved"})
	visa.visaAt = d(12)
	if s, ok := uniBonus([]uniRow{visa}); !ok || !s.VisaAt.Equal(d(12)) || s.LostAt != nil {
		t.Errorf("visa approved: %+v %v", s, ok)
	}
	if s, ok := uniBonus([]uniRow{app(1046, "A", d(20), map[string]string{"result": "accepted", "visa": "pending"})}); ok {
		t.Errorf("visa pending: %+v", s)
	}
}

func TestUniCleanReadsTheSpreadsheet(t *testing.T) {
	for _, c := range [][3]string{{"result", "합격", "accepted"}, {"result", "불합격", "rejected"}, {"enrol", "입학 포기", "no"}, {"visa", "비자 변경 중", "pending"},
		{"final", "최종 입학", "yes"}, {"final", "자퇴", "left"}, {"entry", "편입", "transfer"}, {"degree", "대학원", "master"}, {"round", "2차", "2"}, {"topik", " TOPIK 4 ", "TOPIK 4"}, {"major", "", ""}} {
		if got, ok := uniClean(c[0], c[1]); !ok || got != c[2] {
			t.Errorf("%s %q: %q %v, want %q", c[0], c[1], got, ok, c[2])
		}
	}
	for _, c := range [][2]string{{"result", "베트남"}, {"nope", "x"}, {"round", "12"}} {
		if got, ok := uniClean(c[0], c[1]); ok {
			t.Errorf("%s %q read as %q", c[0], c[1], got)
		}
	}
	for in, want := range map[string]string{"2004-01-31": "2004-01-31", "2004.1.3": "2004-01-03", "20040131": "2004-01-31", "2004년 1월 3일": "2004-01-03", "2004-02-31": "", "31/01/2004": "", "": ""} {
		got, ok := uniDate(in)
		if !ok {
			got = ""
		}
		if got != want {
			t.Errorf("date %q: %q, want %q", in, got, want)
		}
	}
}

func TestUniIntakes(t *testing.T) {
	if uniIntake("2027", "Хавар") != "2027-spring" || uniIntake("2027", "Намар") != "2027-fall" || uniIntake("2027", "") != "" || uniIntake("x", "Хавар") != "" {
		t.Error("intake names")
	}
	list := []uniIntakeCount{{"2027-fall", 1}, {"2027-spring", 9}, {"2026-fall", 9}, {"", 3}}
	for day, want := range map[string]string{"2026-12-24": "2027-spring", "2027-04-10": "2027-spring", "2027-06-01": "2027-fall", "2028-01-01": "2027-fall", "2026-10-01": "2026-fall"} {
		now, _ := time.Parse("2006-01-02", day)
		if got := uniDefault(list, now); got != want {
			t.Errorf("%s: %s, want %s", day, got, want)
		}
	}
	now := time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		v    map[string]string
		want []string
	}{
		{map[string]string{}, []string{"result"}},
		{map[string]string{"result": "rejected"}, nil},
		{map[string]string{"result": "accepted", "examNo": "1"}, []string{"enrol"}},
		{map[string]string{"result": "accepted", "enrol": "no"}, []string{"examNo", "reason"}},
		{map[string]string{"result": "accepted", "enrol": "yes", "examNo": "1"}, []string{"final"}},
	} {
		if got := uniMissing(uniRow{Intake: "2027-spring", Values: c.v}, now); !slices.Equal(got, c.want) {
			t.Errorf("missing %v: %v, want %v", c.v, got, c.want)
		}
	}
}
