package documents

import (
	"strings"
	"testing"
)

// At the three property stages the record's own group is the property papers, which is what the step's button opens and
// counts; the visa papers beside them keep their line ids, so files already sent stay with their lines.
func TestPropertyPapers(t *testing.T) {
	for _, it := range []bxItem{
		{EntityTypeID: 1042, ID: 7, StageID: "DT1042_19:UC_JJ0W19", CategoryID: 19},
		{EntityTypeID: 1042, ID: 7, StageID: "DT1042_21:UC_41LF8J", CategoryID: 21},
		{EntityTypeID: 1046, ID: 7, StageID: "DT1046_25:UC_BKCXGD", CategoryID: 25},
	} {
		gs := propertyGroups([]bxItem{it})
		if len(gs) != 1 || len(gs[0].Lines) != 2 {
			t.Fatalf("%s: %+v", it.StageID, gs)
		}
		own := loadIndex().checklist([]bxItem{it}, false)
		if it.CategoryID == 21 && len(own) == 0 {
			t.Error("the visa papers are gone")
		}
		for _, g := range own {
			if g.ID == gs[0].ID {
				t.Errorf("%s: %s opens %q too", it.StageID, g.ID, g.Title)
			}
			for _, l := range g.Lines {
				if strings.Contains(l.ID, "papers") {
					t.Errorf("%s: the line id changed: %s", it.StageID, l.ID)
				}
			}
		}
	}
	if gs := propertyGroups([]bxItem{{EntityTypeID: 1042, ID: 7, StageID: "DT1042_21:NEW"}}); gs != nil {
		t.Errorf("before the step: %+v", gs)
	}
}
