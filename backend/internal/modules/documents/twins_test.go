package documents

import (
	"slices"
	"testing"
	"time"
)

func TestJoinTwins(t *testing.T) {
	early, late := time.Unix(100, 0), time.Unix(200, 0)
	const app, school = "app:passport", "school:kr.гадаад-пасспорт-өөрийн"
	lists := func() []Group {
		return []Group{
			{ID: "app", Hint: "x", Lines: []Requirement{{ID: app}, {ID: "app:diploma"}}},
			{ID: "school:kr", Lines: []Requirement{{ID: school, NeededFor: []string{"Ajou"}, Optional: true}}},
		}
	}
	ids := func(gs []Group) (out []string) {
		for _, g := range gs {
			for _, l := range g.Lines {
				out = append(out, l.ID)
			}
		}
		return out
	}
	files := map[string][]BoxFile{app: {{ID: "2", UploadedAt: &late}}, school: {{ID: "1", UploadedAt: &early}}}
	asked := map[string]time.Time{app: late}
	got := joinTwins(lists(), files, asked)
	if !slices.Equal(ids(got), []string{"app:diploma", school}) || got[1].Lines[0].Optional {
		t.Fatalf("one passport line, still required: %+v", got)
	}
	if f := files[school]; len(f) != 2 || f[0].ID != "1" || !asked[school].Equal(late) {
		t.Fatalf("files or request lost: %+v %v", f, asked)
	}
	// Without the university's line the app's shows, with a file sent for a university that was since declined.
	files = map[string][]BoxFile{school: {{ID: "1", UploadedAt: &early}}}
	if got = joinTwins(lists()[:1], files, map[string]time.Time{}); !slices.Contains(ids(got), app) || len(files[app]) != 1 {
		t.Fatalf("%+v %+v", got, files)
	}
	// The history group goes when its only line is shown elsewhere.
	if got = joinTwins([]Group{lists()[1], {ID: "app", Title: "Өмнө илгээсэн", Lines: []Requirement{{ID: app}}}}, files, map[string]time.Time{}); len(got) != 1 {
		t.Fatalf("%+v", got)
	}
}
