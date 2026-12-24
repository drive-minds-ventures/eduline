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
			{ID: "app", Hint: "x", Lines: []Requirement{{ID: app, Label: "Гадаад паспорт"}, {ID: "app:diploma"}}},
			{ID: "school:kr", Lines: []Requirement{{ID: school, Label: "Гадаад пасспорт /Өөрийн/", NeededFor: []string{"Ajou"}, Optional: true}}},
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
	got := joinTwins(lists(), files, asked, nil)
	if !slices.Equal(ids(got), []string{"app:diploma", school}) || got[1].Lines[0].Optional {
		t.Fatalf("one passport line, still required: %+v", got)
	}
	if f := files[school]; len(f) != 2 || f[0].ID != "1" || !asked[school].Equal(late) {
		t.Fatalf("files or request lost: %+v %v", f, asked)
	}
	// Without the university's line the app's shows, with a file sent for a university that was since declined.
	files = map[string][]BoxFile{school: {{ID: "1", UploadedAt: &early}}}
	if got = joinTwins(lists()[:1], files, map[string]time.Time{}, map[string]string{school: "passport"}); !slices.Contains(ids(got), app) || len(files[app]) != 1 {
		t.Fatalf("%+v %+v", got, files)
	}
	// The history group goes when its only line is shown elsewhere.
	if got = joinTwins([]Group{lists()[1], {ID: "app", Title: "Өмнө илгээсэн", Lines: []Requirement{{ID: app, Label: "Гадаад паспорт"}}}}, files, map[string]time.Time{}, map[string]string{school: "passport"}); len(got) != 1 {
		t.Fatalf("%+v", got)
	}
}

// Bitrix24's line stands for the lists' lines of the same paper, and one upload counts for every school's record.
func TestJoinTwinsAcrossRecords(t *testing.T) {
	at := time.Unix(100, 0)
	const a, b, list, parents = "1050:1:UF_CRM_13_1786433616", "1050:2:UF_CRM_13_1786433616", "school:kr.гадаад-пасспорт-өөрийн", "school:mn.гадаад-пасспорт-эцэг-эх-тус-бүрийн"
	files := map[string][]BoxFile{list: {{ID: "f", UploadedAt: &at}}}
	got := joinTwins([]Group{
		{ID: "1050:1", Lines: []Requirement{{ID: a, Label: "Гадаад пасспорт /Өөрийн/"}}},
		{ID: "1050:2", Lines: []Requirement{{ID: b, Label: "Гадаад пасспорт /Өөрийн/"}}},
		{ID: "school:kr", Lines: []Requirement{{ID: list, Label: "Гадаад пасспорт /Өөрийн/"}}},
		{ID: "school:mn", Lines: []Requirement{{ID: parents, Label: "Гадаад пасспорт /Эцэг, эх тус бүрийн/"}}},
	}, files, map[string]time.Time{}, nil)
	if len(got) != 3 || got[2].Lines[0].ID != parents {
		t.Fatalf("the list's own passport line goes, the parents' stays: %+v", got)
	}
	if len(files[a]) != 1 || len(files[b]) != 1 || len(files[parents]) != 0 {
		t.Fatalf("one upload counts for both records: %+v", files)
	}
}

// The bank guarantee before admission and the one after it are two papers.
func TestBankGuarantees(t *testing.T) {
	before := paperOf(Group{ID: "1050:1"}, Requirement{Label: "Банкны баталгаа- 20,000,000W /Тэнцэхийн өмнө/"})
	after := paperOf(Group{ID: "1050:1:after"}, Requirement{Label: "Банкны баталгаа- 20,000,000W /Тэнцсэний дараа/"})
	list := paperOf(Group{ID: "school:kr_after_admission"}, Requirement{Label: "Банкны баталгаа- 20,000,000W"})
	if before != "" || after == "" || after != list {
		t.Fatalf("%q %q %q", before, after, list)
	}
}
