package documents

import (
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
)

// What each list asks for at the stages where it changes.
func TestPhase(t *testing.T) {
	ix := loadIndex()
	item := func(et, cat int, stage string) bxItem {
		return bxItem{EntityTypeID: et, CategoryID: cat, StageID: stage, Values: map[string]any{"parentId2": float64(7)}}
	}
	cases := []struct {
		name, group, from                string
		items                            []bxItem
		early, papers, interview, admitd due
	}{
		{"before the contract", "higher", "mn", nil, dueNow, dueNow, dueLater, dueLater},
		{"D4 collecting", "language", "", []bxItem{item(1042, 19, "DT1042_19:UC_RSS1BZ")}, dueNow, dueNow, dueLater, dueLater},
		{"D4 interview", "language", "", []bxItem{item(1042, 19, "DT1042_19:CLIENT")}, dueLater, duePast, dueLater, dueLater},
		{"D4 in Korea", "language", "", []bxItem{item(1042, 19, "DT1042_19:SUCCESS"), item(1042, 43, "DT1042_43:NEW")}, duePast, duePast, duePast, duePast},
		{"D4 not admitted", "language", "", []bxItem{item(1042, 19, "DT1042_19:UC_NNSZ2P")}, duePast, duePast, duePast, duePast},
		{"D2 one school still collecting", "higher", "mn", []bxItem{item(1046, 25, "DT1046_25:CLIENT"), item(1046, 25, "DT1046_25:NEW")}, dueNow, dueNow, dueLater, dueLater},
		{"D2 interviewed", "higher", "mn", []bxItem{item(1046, 25, "DT1046_25:UC_EP0QW9")}, dueLater, duePast, dueNow, dueLater},
		{"D2 admitted", "higher", "mn", []bxItem{item(1046, 25, "DT1046_25:UC_1NFBPZ")}, dueLater, duePast, dueNow, dueNow},
		{"D2 visa papers", "higher", "mn", []bxItem{item(1046, 25, "DT1046_25:SUCCESS"), item(1046, 31, "DT1046_31:NEW")}, duePast, duePast, dueNow, dueNow},
		{"D2 visa applied for", "higher", "mn", []bxItem{item(1046, 31, "DT1046_31:UC_N7DNTQ")}, duePast, duePast, duePast, duePast},
		{"D2 Korea fee", "higher", "kr", []bxItem{item(1050, 27, "DT1050_27:SUCCESS"), item(1050, 35, "DT1050_35:NEW")}, duePast, duePast, dueNow, dueNow},
		{"another program's record", "higher", "mn", []bxItem{item(1042, 43, "DT1042_43:NEW")}, dueNow, dueNow, dueLater, dueLater},
		{"a stage we don't know", "higher", "mn", []bxItem{item(1046, 25, "DT1046_25:UC_BRANDNEW")}, dueNow, dueNow, dueLater, dueLater},
	}
	for _, c := range cases {
		p := ix.phaseOf(c.items, 7, c.group, c.from)
		if got := [4]due{p.early(), p.school("school:mn"), p.school("school:kr_after_interview"), p.school("school:kr_after_admission")}; got != [4]due{c.early, c.papers, c.interview, c.admitd} {
			t.Errorf("%s: %v", c.name, got)
		}
	}
	if p := ix.phaseOf([]bxItem{item(1046, 25, "DT1046_25:FAIL")}, 8, "higher", "mn"); p.early() != dueNow {
		t.Error("an earlier deal's record closed the new application's list")
	}
}

// Every stage named in phase.go is one of the portal's.
func TestPhaseStagesExist(t *testing.T) {
	for _, set := range []map[string]bool{papersDone, admitted, interviewed} {
		for id := range set {
			if st := crm.Snapshot().StageOf(id); st == nil || st.Semantics != "process" {
				t.Errorf("%s: %+v", id, st)
			}
		}
	}
}
