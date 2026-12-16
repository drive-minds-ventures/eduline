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

// sponsorDocs are the sponsor's papers: the box shows them in their own group, apart from the student's own.
var sponsorDocs = map[string]bool{"bank": true, "sponsorWork": true}

// appChecklist is the student's list by group, in two groups: the student's own papers and the financial
// sponsor's. Academy has no documents step. purpose says what the papers are for (the D-4 or D-2 visa, or the
// application from Korea).
func appChecklist(group, applyFrom string) []Group {
	var docs []appDoc
	var purpose string
	switch {
	case group == "language":
		docs, purpose = appLanguage, "D-4 визэнд"
	case group == "higher" && applyFrom == "kr":
		docs, purpose = appHigherKR, "Их сургуулийн өргөдөлд"
	case group == "higher":
		docs, purpose = appHigherMN, "D-2 визэнд"
	default:
		return nil
	}
	own := Group{ID: appGroupID, Title: "Хувийн бичиг баримт", Hint: purpose}
	sponsor := Group{ID: appGroupID + "-sponsor", Title: "Санхүүгийн батлан даагч", Hint: purpose}
	for _, d := range docs {
		line := Requirement{ID: appGroupID + ":" + d.id, Label: d.label, Section: purpose}
		if sponsorDocs[d.id] {
			sponsor.Lines = append(sponsor.Lines, line)
		} else {
			own.Lines = append(own.Lines, line)
		}
	}
	out := []Group{own}
	if len(sponsor.Lines) > 0 {
		out = append(out, sponsor)
	}
	return out
}
