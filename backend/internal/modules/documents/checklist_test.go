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
