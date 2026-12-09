package crm

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"
)

type krCases struct {
	ShortSchool   [][2]string         `json:"shortSchool"`
	OtherOption   [][]json.RawMessage `json:"otherOption"`
	Steps         [][]json.RawMessage `json:"steps"`
	SchoolKey     [][]json.RawMessage `json:"schoolKey"`
	NeedsDecision [][]json.RawMessage `json:"needsDecision"`
	MatchKey      [][]json.RawMessage `json:"schoolMatchKey"`
}

func loadKRCases(t *testing.T) krCases {
	b, err := os.ReadFile("testdata/rule-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var c krCases
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.ShortSchool) == 0 || len(c.Steps) == 0 || len(c.SchoolKey) == 0 || len(c.NeedsDecision) == 0 || len(c.MatchKey) == 0 {
		t.Fatal("rule-cases.json has no school/step cases: run npm run export-rules in apps/admin")
	}
	return c
}

func TestSchoolsAndStepsMatchTypeScript(t *testing.T) {
	c := loadKRCases(t)
	for _, x := range c.ShortSchool {
		if got := shortSchool(x[0]); got != x[1] {
			t.Errorf("shortSchool(%q) = %q, TypeScript %q", x[0], got, x[1])
		}
	}
	for _, x := range c.OtherOption {
		var label string
		var want bool
		_ = json.Unmarshal(x[0], &label)
		_ = json.Unmarshal(x[1], &want)
		if got := isOtherOption(label); got != want {
			t.Errorf("isOtherOption(%q) = %v, TypeScript %v", label, got, want)
		}
	}
	for _, x := range c.Steps {
		var want StepPrefs
		var keys []string
		_ = json.Unmarshal(x[1], &want)
		_ = json.Unmarshal(x[2], &keys)
		got := cleanPrefs(x[0])
		if !slices.Equal(got.Order, want.Order) || !slices.Equal(got.Skip, want.Skip) {
			t.Errorf("cleanPrefs(%s) = %+v, TypeScript %+v", x[0], got, want)
		}
		var gotKeys []string
		for _, s := range stepsFor(got) {
			gotKeys = append(gotKeys, s.Key)
		}
		if !slices.Equal(gotKeys, keys) {
			t.Errorf("stepsFor(%s) = %v, TypeScript %v", x[0], gotKeys, keys)
		}
	}
	for _, x := range c.SchoolKey {
		dec := json.NewDecoder(bytes.NewReader(x[0]))
		dec.UseNumber()
		var values map[string]any
		_ = dec.Decode(&values)
		var want *string
		_ = json.Unmarshal(x[1], &want)
		got := schoolKey(values)
		if (want == nil && got != "") || (want != nil && got != *want) {
			t.Errorf("schoolKey(%s) = %q, TypeScript %s", x[0], got, x[1])
		}
	}
	for _, x := range c.NeedsDecision {
		var items []krItem
		var want *string
		_ = json.Unmarshal(x[0], &items)
		_ = json.Unmarshal(x[1], &want)
		got := needsDecision(items)
		if (want == nil && got != "") || (want != nil && got != *want) {
			t.Errorf("needsDecision(%s) = %q, TypeScript %s", x[0], got, x[1])
		}
	}
}

func TestMilestonesAndOtherNames(t *testing.T) {
	if milestoneOf("C9:WON") != "contract" || milestoneOf("DT1050_27:UC_ME3XE2") != "admitted" || milestoneOf("C9:NEW") != "" {
		t.Fatal("milestones")
	}
	if destinationOf(2, 3) != "MN" || destinationOf(2, 9) != "KR" || destinationOf(spSurgalt, 15) != "MN" {
		t.Fatal("destination")
	}
	if otherNameFor("UF_CRM_13_1786430297") != "UF_CRM_13_1795444548" || otherNameFor("UF_X") != "" {
		t.Fatal("otherNameFor")
	}
	values := map[string]any{"UF_CRM_13_1786430297": "5", "UF_CRM_13_1795444548": "  ", "UF_CRM_13_1786430324": "6", "UF_CRM_13_1786430340": "5"}
	got := otherNamesMissing(1050, values, func(_ string, v any) bool { return v == "5" })
	if !slices.Equal(got, []string{"UF_CRM_13_1795444548"}) {
		t.Fatalf("otherNamesMissing: %v", got)
	}
	a := cleanAdmissions(map[string]any{"lastNameLatin": "Bat", "zzz": "x"}, nil)
	if len(a) != 1 || a["lastNameLatin"] != "Bat" {
		t.Fatalf("cleanAdmissions: %v", a)
	}
}

// The key that pairs a Seoul application with its Mongolia-side twin when plans change.
func TestSchoolMatchKeyMatchesTypeScript(t *testing.T) {
	for _, x := range loadKRCases(t).MatchKey {
		var name, want string
		var other any
		if json.Unmarshal(x[0], &name) != nil || json.Unmarshal(x[1], &other) != nil || json.Unmarshal(x[2], &want) != nil {
			t.Fatalf("bad case %s", x)
		}
		if got := schoolMatchKey(name, other); got != want {
			t.Errorf("schoolMatchKey(%q, %v) = %q, TypeScript %q", name, other, got, want)
		}
	}
}
