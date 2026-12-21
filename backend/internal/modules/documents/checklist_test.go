package documents

import "testing"

// The export snapshot's checklists: if a card section is renamed or a field retired, this says so.
func TestIndexFromSnapshot(t *testing.T) {
	ix := loadIndex()
	want := map[string]int{"1042:21": 10, "1046:31": 10, "1050:27": 12, "1050:33": 1}
	for key, n := range want {
		if got := len(ix.byPipeline[key]); got != n {
			t.Errorf("%s: %d lines, want %d", key, got, n)
		}
	}
	for key := range ix.byPipeline {
		if _, ok := want[key]; !ok {
			t.Errorf("new checklist %s: check it and add it here (and a title in groupTitles if needed)", key)
		}
	}
}

func TestCleanLabel(t *testing.T) {
	for in, want := range map[string]string{
		"⭐ Гадаад пасспорт /Өөрийн/ ":           "Гадаад пасспорт /Өөрийн/",
		" Иргэний  эрүүгийн хариуцлага":         "Иргэний эрүүгийн хариуцлага",
		"ОЮУТНЫ СОЛОНГОСООС БҮРДҮҮЛЭХ МАТЕРИАЛ": "Оюутны солонгосоос бүрдүүлэх материал",
		"АПОСТИЛЬ": "Апостиль",
	} {
		if got := cleanLabel(in); got != want {
			t.Errorf("cleanLabel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTicked(t *testing.T) {
	for v, want := range map[any]bool{"Y": true, "N": false, true: true, false: false, float64(1): true, nil: false, "": false} {
		if ticked(v) != want {
			t.Errorf("ticked(%v) != %v", v, want)
		}
	}
}

func TestStaffProgressAcrossStages(t *testing.T) {
	ix := loadIndex()
	items := []bxItem{
		{EntityTypeID: 1046, CategoryID: 31, ID: 81, StageID: "DT1046_31:NEW"},
		{EntityTypeID: 1046, CategoryID: 31, ID: 82, StageID: "DT1046_31:FAIL"},
	}
	before := ix.checklist(items, true)
	items[0].StageID = "DT1046_31:SUCCESS"
	after := ix.checklist(items, true)
	if len(before) != 1 || len(after) != 1 || len(after[0].Lines) != 10 {
		t.Fatal("expected only the successful visa checklist to persist")
	}
	for i, l := range before[0].Lines {
		if after[0].Lines[i].ID != l.ID {
			t.Fatal("progress lost requirement identity")
		}
	}
	if len(ix.checklist(items, false)) != 0 {
		t.Fatal("closed items must not become upload targets")
	}
}
