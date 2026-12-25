package crm

import (
	"slices"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/schoolinfo"
)

func school(uni, chosen int, values map[string]any) *schoolinfo.Info {
	s, err := schoolinfo.New("Test University", values)
	if err != nil {
		panic(err)
	}
	s.BitrixUni, s.BitrixChosen = uni, chosen
	return s
}

// sampleSchools: schools the robots' tests go through every branch with: unknown, one we know nothing of, and two
// that differ in everything.
var sampleSchools = []*schoolinfo.Info{nil, school(0, 0, nil),
	school(2505, 2367, map[string]any{
		"/address":     schoolinfo.Address{Office: "국제처", Address: "서울", Phone: "02"},
		"d2/steps":     schoolinfo.Steps{Interview: map[string]string{"bachelor": "no", "master": "yes"}},
		"d2/online":    schoolinfo.Online{Links: map[string]string{"bachelor": "https://a.example", "master": "https://b.example"}},
		"d2mn/visa":    schoolinfo.Visa{Types: map[string]string{"*": "top", "master": "evisa"}},
		"d4mn/visa":    schoolinfo.Visa{Types: map[string]string{"*": "code"}},
		"d4mn/steps":   schoolinfo.Steps{Interview: map[string]string{"*": "yes"}},
		"d4mn/online":  schoolinfo.Online{Online: "yes", Links: map[string]string{"*": "https://c.example"}},
		"d4mn/payment": schoolinfo.Payment{Pay: "paper", Room: "good"},
	}),
	school(2513, 2375, map[string]any{
		"d2mn/visa":    schoolinfo.Visa{Types: map[string]string{"*": "paper"}},
		"d4mn/visa":    schoolinfo.Visa{Types: map[string]string{"*": "invite"}},
		"d4mn/steps":   schoolinfo.Steps{Interview: map[string]string{"*": "no"}},
		"d4mn/online":  schoolinfo.Online{Online: "no"},
		"d4mn/payment": schoolinfo.Payment{Pay: "flywire", Room: "none"},
	}),
}

func TestSchoolSteps(t *testing.T) {
	if !slices.Equal(schoolinfo.DefaultOrder, rules.KR.DefaultOrder) {
		t.Fatalf("schoolinfo.DefaultOrder %v, krflow.ts %v", schoolinfo.DefaultOrder, rules.KR.DefaultOrder)
	}
	s := schoolinfo.Steps{Order: []string{"interview"}, Interview: map[string]string{"bachelor": "no"}, Exam: map[string]string{"*": "no"}}
	for degree, skip := range map[string][]string{"bachelor": {"exam", "interview"}, "master": {"exam"}, "": {"exam"}} {
		if p := prefsOf(s, degree); !slices.Equal(p.Skip, skip) || p.Order[0] != "interview" || len(p.Order) != 3 {
			t.Errorf("%q: %+v, want to skip %v", degree, p, skip)
		}
	}
	// What was saved before the schools had a page still counts, over what we know of the interviews.
	m := mergeSteps(s, StepPrefs{Order: []string{"exam", "online", "interview"}, Skip: []string{"interview"}})
	if p := prefsOf(m, "master"); p.Order[0] != "exam" || !slices.Equal(p.Skip, []string{"exam", "interview"}) {
		t.Errorf("merged: %+v", p)
	}
}

func TestD4Intake(t *testing.T) {
	for name, want := range map[string]string{"Хавар": "03", "Зун": "06", "Намар": "09", "Өвөл": "12", "12-р сар": "12", "3-р сар": "03", "": ""} {
		if got := d4sIntakeMonth("1", name); got != want {
			t.Errorf("%q → %q, want %q", name, got, want)
		}
	}
	if d4sIntakeMonth("669", "669") != "12" {
		t.Error("669 is December")
	}
}
