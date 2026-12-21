package crm

// The school applications the seeded test accounts past the contract see (test.<profile>.6@example.com,
// app.students.demo_after_contract) where they have no Bitrix24 link: any server but the demo portal, production included,
// and show each kind of card (accepted, waiting on the school, the student's turn, chosen, another school chosen).

import "fmt"

type demoItem struct {
	id            int64
	stage, school string
}

var demoApplications = map[string][]demoItem{
	"academy": {{1, "DT1038_29:UC_0UIEOA", ""}},
	"language": {
		{1, "DT1042_19:SUCCESS", "Ёнсэй"},
		{2, "DT1042_21:PREPARATION", "Ёнсэй"},
	},
	"higher/mn": {
		{1, "DT1046_25:UC_1NFBPZ", "Ёнсэй"},
		{2, "DT1046_25:UC_EP0QW9", "Корё"},
		{3, "DT1046_25:UC_DGBEVJ", "Ханян"},
	},
	"higher/kr": {
		{1, "DT1050_33:SUCCESS", "Сөүл"},
		{2, "DT1050_27:SUCCESS", "Сөүл"},
		{3, "DT1050_35:NEW", "Сөүл"},
		{4, "DT1050_33:SUCCESS", "Корё"},
		{5, "DT1050_27:UC_OW1CBD", "Корё"},
	},
}

// demoSPAItems: the fixture for a group (and, for higher education, where the student applies from).
func demoSPAItems(group, applyFrom string) []spaItem {
	key := group
	if group == "higher" {
		key = "higher/mn"
		if applyFrom == "kr" {
			key = "higher/kr"
		}
	}
	var out []spaItem
	for _, d := range demoApplications[key] {
		place, ok := SPAStepOf(d.stage)
		if !ok {
			continue
		}
		var school *string
		if d.school != "" {
			s := d.school
			school = &s
		}
		var et int
		_, _ = fmt.Sscanf(d.stage, "DT%d_", &et)
		out = append(out, spaItem{et: et, id: d.id, stage: d.stage, school: school, place: place})
	}
	return out
}
