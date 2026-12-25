package crm

import (
	"context"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// SchoolOnly: stages and fields only one university asks for (apps/admin/shared/schoolOnly.ts). D2 Mongolia
// applications all pass "1.6.1. SOONGSIL ҮЛ ХӨДЛӨХ", but only Soongsil students sign the property contract there;
// a Bitrix24 robot moves everyone else straight on. Once an item's university is known and isn't that one, the
// next step passes over the stage.
type SchoolOnly struct {
	EntityTypeID int      `json:"et"`
	CategoryID   int      `json:"categoryId"`
	Match        []string `json:"match"`
	Stages       []string `json:"stages"`
	Fields       []string `json:"fields"`
}

// Skips: what doesn't apply to one item.
type Skips struct {
	Stages map[string]bool
	Fields map[string]bool
}

// schoolText: "Soongsil University" → "soongsiluniversity" (letters and digits only, as the TypeScript does).
func schoolText(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(norm.NFKC.String(name)) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func hasSchoolOnly(et, categoryID int) bool {
	return slices.ContainsFunc(rules.SchoolOnly.Rules, func(s SchoolOnly) bool { return s.EntityTypeID == et && s.CategoryID == categoryID })
}

// skipsFor: the stages and fields that belong to another university, given the names this item's university goes
// by. With no name known (or only "Бусад"), nothing is skipped.
func skipsFor(et, categoryID int, names []string) Skips {
	out := Skips{Stages: map[string]bool{}, Fields: map[string]bool{}}
	var known []string
	for _, n := range names {
		if isOtherOption(n) {
			continue
		}
		if t := schoolText(n); t != "" {
			known = append(known, t)
		}
	}
	if len(known) == 0 {
		return out
	}
	for _, s := range rules.SchoolOnly.Rules {
		if s.EntityTypeID != et || s.CategoryID != categoryID {
			continue
		}
		if slices.ContainsFunc(known, func(n string) bool {
			return slices.ContainsFunc(s.Match, func(m string) bool { return strings.Contains(n, m) })
		}) {
			continue
		}
		for _, x := range s.Stages {
			out.Stages[x] = true
		}
		for _, x := range s.Fields {
			out.Fields[x] = true
		}
	}
	return out
}

// schoolNames: the name a record's university goes by. The 1.6 robot's plain list ("ҮНДСЭН АНГИЙН ИХ СУРГУУЛЬ")
// decides once it's set, as Bitrix24's own robots at the Soongsil stage go by it; before that, the item's school
// field (one per deal slot, each with its own Bitrix24 list; "Бусад" gives the typed name). Port of
// apps/admin/web/university.ts schoolNames and resolveUniversity.
func (m *Module) schoolNames(ctx context.Context, p *Portal, et int, values map[string]any) []string {
	key := jsString(et)
	if main := rules.SchoolOnly.MainSchoolField[key]; main != "" {
		if v := first(values[main]); !isEmpty(v, "") && jsString(v) != "0" {
			if d := p.Fields[key][main]; d != nil {
				for _, it := range d.Items {
					if it.ID == jsString(v) && !isOtherOption(it.Value) {
						return []string{it.Value}
					}
				}
			}
		}
	}
	for _, school := range sortedKeys(rules.Schools.OtherName[key]) {
		v := first(values[school])
		if isEmpty(v, "") || jsString(v) == "0" {
			continue
		}
		typed := strings.TrimSpace(jsString(values[rules.Schools.OtherName[key][school]]))
		name := m.schoolName(ctx, p, et, school, v)
		if isOtherOption(name) {
			if typed == "" {
				return nil // "Бусад" with no name typed: not known yet
			}
			return []string{typed}
		}
		if strings.HasPrefix(name, "#") {
			name = typed // list not reachable, or an option that no longer exists
		}
		if name != "" {
			return []string{name}
		}
	}
	return nil
}

// ResolveSchoolsFromFields extracts deduplicated school display names from a mirrored Bitrix24 record
// using locally cached field items (for enumerations such as SPA 1046 mainSchoolField) and iblock lists.
// Pure and zero Bitrix24 calls; covers all 6 deal school slots as well as SPAs 1042, 1046, and 1050.
func ResolveSchoolsFromFields(et int, fields map[string]any, fieldItems map[string]map[string]string, listOpts map[int]map[string]string) []string {
	key := jsString(et)
	snapFields := sharedSnapshot().Fields[key]
	seen := map[string]bool{}
	var out []string
	add := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" || isOtherOption(raw) || noSchoolRe.MatchString(raw) {
			return
		}
		norm := normSchool(raw)
		if norm == "" || seen[norm] {
			return
		}
		seen[norm] = true
		out = append(out, raw)
	}
	if main := rules.SchoolOnly.MainSchoolField[key]; main != "" {
		if v := first(fields[main]); !isEmpty(v, "") && jsString(v) != "0" {
			id := jsString(v)
			if label := fieldItems[main][id]; label != "" {
				add(label)
			} else if d := snapFields[main]; d != nil {
				for _, it := range d.Items {
					if it.ID == id {
						add(it.Value)
						break
					}
				}
			}
		}
	}
	for _, school := range sortedKeys(rules.Schools.OtherName[key]) {
		v := first(fields[school])
		if isEmpty(v, "") || jsString(v) == "0" {
			continue
		}
		id := jsString(v)
		typed := strings.TrimSpace(jsString(fields[rules.Schools.OtherName[key][school]]))
		var label string
		if d := snapFields[school]; d != nil && d.IblockID != 0 {
			label = listOpts[d.IblockID][id]
		}
		if noSchoolRe.MatchString(label) {
			continue
		}
		if isOtherOption(label) || label == "" {
			add(typed)
		} else {
			add(label)
		}
	}
	return out
}

// nextStageSkipping is NextStage with stages that don't apply to this item passed over (its own stage counts).
func nextStageSkipping(pipe *Pipeline, stageID string, skip map[string]bool) *Stage {
	if noNextStages[stageID] {
		return nil
	}
	var order []Stage
	for _, s := range pipe.Stages {
		if s.Semantics != "failure" && ((!sideStages[s.ID] && !skip[s.ID]) || s.ID == stageID) {
			order = append(order, s)
		}
	}
	for i, s := range order {
		if s.ID == stageID && i+1 < len(order) {
			return &order[i+1]
		}
	}
	return nil
}
