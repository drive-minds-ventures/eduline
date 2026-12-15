package crm

import (
	"encoding/json"
	"os"
	"slices"
	"sort"
	"testing"
)

// The school-only stages and fields (Soongsil's property step) must be skipped the same way by the staff dashboard
// (apps/admin/shared/schoolOnly.ts) and by My work's next step here.
func TestSchoolOnlyMatchesTypeScript(t *testing.T) {
	b, err := os.ReadFile("testdata/rule-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		SchoolSkips [][]json.RawMessage `json:"schoolSkips"`
		SkipNext    [][]json.RawMessage `json:"skipNext"`
		SchoolText  [][2]string         `json:"schoolText"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.SchoolSkips) == 0 || len(c.SkipNext) == 0 || len(c.SchoolText) == 0 {
		t.Fatal("no school-only cases: run npm run export-rules in apps/admin")
	}
	keys := func(m map[string]bool) []string {
		out := []string{}
		for k := range m {
			out = append(out, k)
		}
		sort.Strings(out)
		return out
	}
	for _, row := range c.SchoolSkips {
		var et, cat int
		var names, stages, fields []string
		_ = json.Unmarshal(row[0], &et)
		_ = json.Unmarshal(row[1], &cat)
		_ = json.Unmarshal(row[2], &names)
		_ = json.Unmarshal(row[3], &stages)
		_ = json.Unmarshal(row[4], &fields)
		got := skipsFor(et, cat, names)
		if !slices.Equal(keys(got.Stages), stages) || !slices.Equal(keys(got.Fields), fields) {
			t.Errorf("skipsFor(%d, %d, %q) = %v %v, want %v %v", et, cat, names, keys(got.Stages), keys(got.Fields), stages, fields)
		}
	}
	p := Snapshot()
	for _, row := range c.SkipNext {
		var et, cat int
		var stage string
		var want *string
		_ = json.Unmarshal(row[0], &et)
		_ = json.Unmarshal(row[1], &cat)
		_ = json.Unmarshal(row[2], &stage)
		_ = json.Unmarshal(row[3], &want)
		pipe := p.PipelineOf(et, cat)
		if pipe == nil {
			t.Fatalf("no pipeline %d:%d", et, cat)
		}
		got := nextStageSkipping(pipe, stage, skipsFor(et, cat, []string{"Seoul National University"}).Stages)
		if (got == nil) != (want == nil) || (got != nil && got.ID != *want) {
			t.Errorf("next after %s skipping another school's stages: got %v, want %v", stage, got, want)
		}
	}
	for _, x := range c.SchoolText {
		if got := schoolText(x[0]); got != x[1] {
			t.Errorf("schoolText(%q) = %q, want %q", x[0], got, x[1])
		}
	}
	// A Soongsil student keeps the step; everyone else whose school is known passes over it.
	if s := skipsFor(1046, 25, []string{"Soongsil University"}); len(s.Stages) != 0 {
		t.Error("Soongsil students must keep the property step")
	}
	if s := skipsFor(1046, 25, []string{"Gachon University"}); !s.Stages["DT1046_25:UC_BKCXGD"] || !s.Fields["UF_CRM_11_1792220306710"] {
		t.Error("other students must pass over the property step and its fields")
	}
}

// The 1.6 robot's plain list decides once it's set; "Бусад" there falls back to the item's school field.
func TestSchoolNamesMainField(t *testing.T) {
	p := Snapshot()
	m := &Module{}
	main := rules.SchoolOnly.MainSchoolField["1046"]
	d := p.Fields["1046"][main]
	if d == nil {
		t.Fatal("the main university field is missing from the portal snapshot")
	}
	soongsil, other := "", ""
	for _, it := range d.Items {
		if schoolText(it.Value) == "soongsiluniversity" {
			soongsil = it.ID
		}
		if isOtherOption(it.Value) {
			other = it.ID
		}
	}
	if soongsil == "" {
		t.Fatal("Soongsil University is missing from the main university list")
	}
	if got := m.schoolNames(t.Context(), p, 1046, map[string]any{main: soongsil}); len(got) != 1 || schoolText(got[0]) != "soongsiluniversity" {
		t.Errorf("main field set to Soongsil: %v", got)
	}
	if got := m.schoolNames(t.Context(), p, 1046, map[string]any{}); got != nil {
		t.Errorf("nothing set: %v", got)
	}
	if other != "" {
		if got := m.schoolNames(t.Context(), p, 1046, map[string]any{main: other}); got != nil {
			t.Errorf("main field set to Бусад with no school: %v", got)
		}
	}
}
