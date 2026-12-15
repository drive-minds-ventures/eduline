package documents

// The app's own document list (step 3 / step 4 "Бичиг баримт"), used until Bitrix24 has a checklist for
// the student. Bitrix24 only gets one in the visa / application phase (after the deal is БАТАЛГААЖСАН and
// a school is chosen), so before that the box asks for what the step 3/4 forms ask for.
//
// Line ids are "app:<docId>"; the docIds match apps/student/src/features/step3/definitions.ts
// (documentList and the form's upload tiles). Change both together.

const appGroupID = "app"

type appDoc struct{ id, label string }

var (
	appLanguage = []appDoc{
		{"passport", "Гадаад паспорт"},
		{"diploma", "Боловсролын гэрчилгээ"},
		{"bank", "Банкны хуулга"},
		{"sponsorWork", "Батлан даагчийн ажлын тодорхойлолт"},
		{"photo", "3×4 цээж зураг"},
	}
	appHigherKR = []appDoc{
		{"passport", "Гадаад паспорт"},
		{"diploma", "Боловсролын гэрчилгээ"},
		{"topik", "TOPIK гэрчилгээ"},
		{"langSchool", "Хэлний сургуулийн тодорхойлолт"},
		{"bank", "Банкны хуулга"},
	}
	appHigherMN = []appDoc{
		{"passport", "Гадаад паспорт"},
		{"diploma", "Боловсролын гэрчилгээ (апостиль)"},
		{"topik", "TOPIK гэрчилгээ"},
		{"bank", "Банкны хуулга"},
		{"sponsorWork", "Батлан даагчийн ажлын тодорхойлолт"},
	}
)

// appChecklist is the student's list by group; academy has no documents step.
func appChecklist(group, applyFrom string) *Group {
	var docs []appDoc
	var title string
	switch {
	case group == "language":
		docs, title = appLanguage, "D-4 визийн бичиг баримт"
	case group == "higher" && applyFrom == "kr":
		docs, title = appHigherKR, "Өргөдлийн бичиг баримт"
	case group == "higher":
		docs, title = appHigherMN, "D-2 визийн бичиг баримт"
	default:
		return nil
	}
	g := &Group{ID: appGroupID, Title: title}
	for _, d := range docs {
		g.Lines = append(g.Lines, Requirement{ID: appGroupID + ":" + d.id, Label: d.label, Section: title})
	}
	return g
}
