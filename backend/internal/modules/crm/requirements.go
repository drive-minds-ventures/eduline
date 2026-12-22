package crm

// University requirements: what each university asks a student for (documents, per programme) and the questions
// asked for the university applications, in app.school_requirements and app.application_forms. Migrations 00025 and
// 00026 seeded them once from the team's workbooks and the student app's university pages; from then on the
// database is the source and staff keep it up to date.

import (
	"strings"
	"unicode"
)

// Degrees with a requirements list: bachelor's and master's.
var reqDegrees = []string{"ba", "ma"}

// Sections of a university's list, in order. mn: gathered in Mongolia; mn_plus: the same, for special family
// cases (a parent who died, divorced, remarried); kr: brought in Korea, then its extra and after-the-result parts.
var reqSections = []string{"mn", "mn_plus", "kr", "kr_extra", "kr_after_interview", "kr_after_admission"}

// A line of a document: which form it takes, how to get it and where.
type reqLine struct {
	Form  string `json:"form"`
	How   string `json:"how"`
	Where string `json:"where"`
}

// A part of a document that has several (one per family member, say).
// normSchool squeezes a school name for matching: lower case, letters and digits only, without the words that
// every name has ("University", "of", "campus", 대학교). "KYUNGHEE (SEOUL) UNIVERSITY" and "Kyung Hee (Seoul)" both
// become "kyungheeseoul". app.schools.match_names holds every squeezed name a school goes by.
func normSchool(s string) string {
	var b strings.Builder
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		switch w {
		case "university", "univ", "of", "the", "campus":
			continue
		}
		w = strings.TrimSuffix(w, "대학교")
		b.WriteString(w)
	}
	return b.String()
}

// NormalizeSchoolName squeezes a school name for canonical matching against app.schools.match_names.
func NormalizeSchoolName(s string) string { return normSchool(s) }

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
