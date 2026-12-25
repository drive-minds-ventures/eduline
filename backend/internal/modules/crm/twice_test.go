package crm

import (
	"slices"
	"testing"
)

func TestSplitTwice(t *testing.T) {
	type it struct {
		id   int64
		cat  int
		slot int
		m    string
		won  bool
	}
	split := func(items ...it) [][]int64 {
		out := [][]int64{}
		for _, g := range splitTwice(items, func(x it) applying { return applying{x.slot, x.m} }, func(x it) bool { return x.cat == 27 }, func(x it) bool { return x.won }) {
			ids := []int64{}
			for _, x := range g {
				ids = append(ids, x.id)
			}
			out = append(out, ids)
		}
		return out
	}
	for name, c := range map[string]struct {
		in   []it
		want [][]int64
	}{
		"one application":                  {[]it{{1, 27, 1, "a", true}, {2, 33, 1, "a", false}, {3, 35, 0, "", false}}, [][]int64{{1, 2, 3}}},
		"no first item":                    {[]it{{2, 33, 1, "", false}, {3, 35, 2, "", false}}, [][]int64{{2, 3}}},
		"the same choice made twice":       {[]it{{1, 27, 1, "a", false}, {2, 27, 1, "", false}}, [][]int64{{1, 2}}},
		"two choices":                      {[]it{{1, 27, 1, "", false}, {2, 27, 2, "", false}, {3, 33, 2, "", false}, {4, 33, 1, "", false}}, [][]int64{{1, 4}, {2, 3}}},
		"two majors in one choice":         {[]it{{1, 27, 1, "a", false}, {2, 27, 1, "b", false}, {3, 33, 1, "b", false}}, [][]int64{{1}, {2, 3}}},
		"the next step of the chosen one":  {[]it{{1, 27, 1, "", false}, {2, 27, 2, "", true}, {3, 35, 0, "", false}}, [][]int64{{1}, {2, 3}}},
		"its own choice before the chosen": {[]it{{1, 27, 1, "", false}, {2, 27, 2, "", true}, {3, 33, 1, "", false}}, [][]int64{{1, 3}, {2}}},
	} {
		if got := split(c.in...); !slices.EqualFunc(got, c.want, slices.Equal) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func TestTracksShowTwoApplicationsToOneSchool(t *testing.T) {
	school := "Инха"
	item := func(id int64, stage string, slot int, major string) spaItem {
		place, ok := SPAStepOf(stage)
		if !ok {
			t.Fatal(stage)
		}
		return spaItem{et: spD2KR, id: id, stage: stage, school: &school, place: place, applying: applying{slot, uniWord(major)}, major: major}
	}
	apps := buildTracks([]spaItem{item(1, "DT1050_27:NEW", 1, "Law"), item(2, "DT1050_27:NEW", 2, "Art"), item(3, "DT1050_33:NEW", 2, "")})[0].Applications
	if len(apps) != 2 || *apps[0].School != "Инха · Art" || *apps[1].School != "Инха · Law" || len(apps[0].Items) != 2 {
		t.Fatalf("%+v", apps)
	}
	apps = buildTracks([]spaItem{item(1, "DT1050_27:NEW", 1, "Law"), item(3, "DT1050_33:NEW", 2, "")})[0].Applications
	if len(apps) != 1 || *apps[0].School != school {
		t.Fatalf("one application: %+v", apps)
	}
}
