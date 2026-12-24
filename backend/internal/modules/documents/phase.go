package documents

import (
	"slices"
	"strings"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
)

// When a paper is asked for. After the contract the student's Bitrix24 records say how far they are, so the box asks
// only for what the current stage needs: a list is due, comes later, or its time has passed. A passed list keeps the
// lines with a file, a staff tick or a consultant's request, and asks for nothing else.
//
// Only stages listed here change anything: a stage added in Bitrix24 later keeps asking, as before.

type due int

const (
	dueNow due = iota
	dueLater
	duePast
)

// papersDone: the open stages at which a record's own papers have already gone out.
var papersDone = stageSet(
	// Хэлний бэлтгэл: 1. Сургууль (the visa papers are asked for again at 2.1), 2. Виз
	"DT1042_19:PREPARATION", "DT1042_19:CLIENT", "DT1042_19:UC_T9JOE9", "DT1042_19:UC_4C7R12", "DT1042_19:UC_SA20MK",
	"DT1042_19:UC_JJ0W19", "DT1042_19:UC_IVPHZN", "DT1042_19:UC_0CK6X6", "DT1042_19:UC_0NQF10", "DT1042_19:UC_C8L9ZE",
	"DT1042_21:UC_DKSYXZ", "DT1042_21:UC_PPYECO",
	// Үндсэн анги (mn): posted to the school (1.3) and after, the visa applied for (2.2) and after
	"DT1046_25:UC_D3WEKG", "DT1046_25:CLIENT", "DT1046_25:UC_EP0QW9", "DT1046_25:UC_1NFBPZ", "DT1046_25:UC_N5RWDO",
	"DT1046_25:UC_BKCXGD", "DT1046_25:UC_3V444Z",
	"DT1046_31:UC_N7DNTQ", "DT1046_31:PREPARATION", "DT1046_31:UC_1U747V",
	// Үндсэн анги (kr): Mongolia's papers complete, the application sent (2.3) and after
	"DT1050_33:UC_T0Q802", "DT1050_33:UC_XU3GY2",
	"DT1050_27:CLIENT", "DT1050_27:UC_O5ALGL", "DT1050_27:UC_658QFR", "DT1050_27:UC_ME3XE2",
	"DT1050_35:CLIENT",
)

// The stages at which a school's papers for after the interview, and for after admission, are due.
var (
	admitted = stageSet("DT1046_25:UC_1NFBPZ", "DT1046_25:UC_N5RWDO", "DT1046_25:UC_BKCXGD", "DT1046_25:UC_3V444Z",
		"DT1046_31:NEW", "DT1050_27:UC_ME3XE2", "DT1050_35:NEW")
	interviewed = stageSet("DT1046_25:UC_EP0QW9", "DT1050_27:UC_658QFR")
)

// The pipelines a school application runs in, by smart process. The rest of a process comes after it.
var applicationPipelines = map[int][]int{
	bitrix.SPALanguage: {19}, bitrix.SPADegreeMN: {25}, bitrix.SPADegreeKR: {27, 33},
}

func stageSet(ids ...string) map[string]bool {
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out
}

// phase is where the student's records of their own program are.
type phase struct {
	started     bool // there is a record: the contract is done
	applying    bool // a school application is open
	collecting  bool // … and its papers are still gathered
	interviewed bool
	admitted    bool
}

// phaseOf reads the records of the student's current deal: an earlier application that ended says nothing about a new one.
func (ix *checklistIndex) phaseOf(items []bxItem, deal int64, group, applyFrom string) phase {
	et := bitrix.SPADegreeMN
	switch {
	case group == "language":
		et = bitrix.SPALanguage
	case applyFrom == "kr":
		et = bitrix.SPADegreeKR
	}
	var p phase
	for _, it := range items {
		if parent := int64(number(it.Values["parentId2"])); it.EntityTypeID != et || parent != 0 && parent != deal {
			continue
		}
		p.started = true
		if st := ix.portal.StageOf(it.StageID); st != nil && st.Semantics != "process" {
			continue
		}
		if slices.Contains(applicationPipelines[et], it.CategoryID) {
			p.applying = true
			p.collecting = p.collecting || !papersDone[it.StageID]
		}
		p.admitted = p.admitted || admitted[it.StageID]
		p.interviewed = p.interviewed || interviewed[it.StageID] || admitted[it.StageID]
	}
	return p
}

// early: when the app's own list (visa papers, mostly) is due.
func (p phase) early() due {
	switch {
	case !p.started || p.collecting:
		return dueNow
	case p.applying:
		return dueLater
	}
	return duePast
}

// school: when a section of the chosen universities' lists is due.
func (p phase) school(section string) due {
	switch {
	case strings.HasSuffix(section, "kr_after_interview"):
		return p.after(p.interviewed)
	case strings.HasSuffix(section, "kr_after_admission"):
		return p.after(p.admitted)
	case !p.started || p.collecting:
		return dueNow
	}
	return duePast
}

func (p phase) after(reached bool) due {
	switch {
	case reached:
		return dueNow
	case !p.started || p.applying:
		return dueLater
	}
	return duePast
}

func (g *Group) at(d due) {
	g.Later, g.Past = d == dueLater, d == duePast
}
