package crm

// Schools, milestones and the Seoul (D2 Korea) university items: ports of apps/admin/shared/fieldmeta.ts
// (the "Бусад" school), milestones.ts and krflow.ts. testdata/rule-cases.json checks them.

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// otherNameFor: the typed-name field beside a school field (codes are unique across record types).
func otherNameFor(code string) string {
	for _, m := range rules.Schools.OtherName {
		if n := m[code]; n != "" {
			return n
		}
	}
	return ""
}

// isOtherOption: the list option meaning "a school not on the list" (Бусад…).
func isOtherOption(label string) bool {
	return label != "" && otherOptionRe.MatchString(strings.TrimFunc(label, isJSSpace))
}

func isBlank(v any) bool {
	return v == nil || v == "" || (isString(v) && strings.TrimFunc(v.(string), isJSSpace) == "")
}

func isString(v any) bool { _, ok := v.(string); return ok }

// otherNamesMissing: name fields still empty while their school says "Бусад".
func otherNamesMissing(et int, values map[string]any, isOther func(code string, v any) bool) []string {
	var out []string
	for school, name := range rules.Schools.OtherName[strconv.Itoa(et)] {
		v := values[school]
		if v == nil || v == "" || !isOther(school, v) {
			continue
		}
		if isBlank(values[name]) && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

func milestoneOf(stageID string) string { return milestoneByStage[stageID] }

// destinationOf: where the student is headed. Сургалт (its deals, levels and classes) is in Mongolia.
func destinationOf(et, cat int) string {
	if et == spSurgalt || et == spClasses || (et == 2 && cat == 3) {
		return "MN"
	}
	return "KR"
}

var (
	reTrailingParen = regexp.MustCompile(`[` + jsSpaces + `]*\((.*)\)[` + jsSpaces + `]*$`)
	reUniWords      = regexp.MustCompile(`(?i)\b(University|College|Institute)( of)?\b`)
	reMnWords       = regexp.MustCompile(`(?i)их сургууль|сургууль|대학교`)
	reSpaces        = regexp.MustCompile(`[` + jsSpaces + `]+`)
	reCityOnly      = regexp.MustCompile(`(?i)^(korea|seoul|busan)$`)
)

// shortSchool: "Gachon University" → "Gachon", "Ханян их сургууль" → "Ханян". "Korea University" stays whole.
func shortSchool(name string) string {
	s := reTrailingParen.ReplaceAllString(name, "")
	s = reUniWords.ReplaceAllString(s, "")
	s = reMnWords.ReplaceAllString(s, "")
	s = strings.TrimFunc(reSpaces.ReplaceAllString(s, " "), isJSSpace)
	if s != "" && !reCityOnly.MatchString(s) {
		return s
	}
	return strings.TrimFunc(name, isJSSpace)
}

// Step is one step of a Seoul university item. The exam step had no Bitrix24 stage before 24 Nov 2026.
type Step struct {
	Key   string  `json:"key"`
	Stage *string `json:"stage"`
}

// StepPrefs: a university's own step order, and the steps it doesn't have.
type StepPrefs struct {
	Order []string `json:"order"`
	Skip  []string `json:"skip"`
}

func cleanPrefs(raw json.RawMessage) StepPrefs {
	var p struct {
		Order []any `json:"order"`
		Skip  []any `json:"skip"`
	}
	_ = json.Unmarshal(raw, &p)
	out := StepPrefs{Order: []string{}, Skip: []string{}}
	for _, k := range p.Order {
		if s, ok := k.(string); ok && slices.Contains(rules.KR.Movable, s) && !slices.Contains(out.Order, s) {
			out.Order = append(out.Order, s)
		}
	}
	for _, k := range rules.KR.DefaultOrder {
		if !slices.Contains(out.Order, k) {
			out.Order = append(out.Order, k)
		}
	}
	for _, k := range p.Skip {
		if s, ok := k.(string); ok && slices.Contains(rules.KR.Skippable, s) && !slices.Contains(out.Skip, s) {
			out.Skip = append(out.Skip, s)
		}
	}
	return out
}

func stepByKey(key string) Step {
	for _, s := range rules.KR.Steps {
		if s.Key == key {
			return s
		}
	}
	return Step{Key: key}
}

// stepsFor: the item's steps in this university's order, skipped steps left out.
func stepsFor(p StepPrefs) []Step {
	var fixed []Step
	for _, s := range rules.KR.Steps {
		if !slices.Contains(rules.KR.Movable, s.Key) {
			fixed = append(fixed, s)
		}
	}
	out := []Step{fixed[0], fixed[1]}
	for _, k := range p.Order {
		if !slices.Contains(p.Skip, k) {
			out = append(out, stepByKey(k))
		}
	}
	return append(out, fixed[2:]...)
}

// currentStep: which step the item is at (the old dashboard-only exam note counts while the stage is unchanged).
func currentStep(steps []Step, stageID string, examFromStage string) string {
	if examFromStage != "" && examFromStage == stageID && slices.ContainsFunc(steps, func(s Step) bool { return s.Key == "exam" }) {
		return "exam"
	}
	for _, list := range [][]Step{steps, rules.KR.Steps} {
		for _, s := range list {
			if s.Stage != nil && *s.Stage == stageID {
				return s.Key
			}
		}
	}
	return ""
}

func jsString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case json.Number:
		return x.String()
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	return fmt.Sprint(v)
}

// schoolKey: the university's key for saved preferences: the school list value, or with the typed "Бусад" name.
func schoolKey(values map[string]any) string {
	v := values[rules.KR.SchoolField]
	if list, ok := v.([]any); ok {
		if len(list) == 0 {
			return ""
		}
		v = list[0]
	}
	if v == nil || v == "" {
		return ""
	}
	other := ""
	if o := values[rules.KR.OtherName]; o != nil && o != "" && o != false {
		other = strings.ToLower(strings.TrimFunc(jsString(o), isJSSpace))
	}
	if other != "" {
		if r := []rune(other); len(r) > 80 {
			other = string(r[:80])
		}
		return jsString(v) + ":" + other
	}
	return jsString(v)
}

type krItem struct {
	CategoryID int    `json:"categoryId"`
	StageID    string `json:"stageId"`
}

// needsDecision: every Seoul application of a confirmed deal ended with no school chosen ("rejected" when all
// were rejected, "declined" when offers were turned down too). Swapped and cancelled schools don't count.
func needsDecision(items []krItem) string {
	it := rules.KR.Item
	var kr []krItem
	for _, i := range items {
		if i.CategoryID == rules.KR.SPA["KR"] && i.StageID != it["SWAPPED"] && i.StageID != it["CANCELLED"] {
			kr = append(kr, i)
		}
	}
	if len(kr) == 0 {
		return ""
	}
	closed := []string{it["CHOSEN"], it["REJECTED"], it["NOT_CHOSEN"], it["SWAPPED"], it["CANCELLED"]}
	allRejected := true
	for _, i := range kr {
		if !slices.Contains(closed, i.StageID) || i.StageID == it["CHOSEN"] {
			return ""
		}
		if i.StageID != it["REJECTED"] {
			allRejected = false
		}
	}
	if allRejected {
		return "rejected"
	}
	return "declined"
}

// cleanAdmissions keeps known keys as short strings and drops what the persona may not see.
func cleanAdmissions(input map[string]any, allowed []string) map[string]string {
	out := map[string]string{}
	for k, v := range input {
		i := slices.IndexFunc(rules.Admissions, func(a admissionsField) bool { return a.Key == k })
		if i < 0 {
			continue
		}
		d := rules.Admissions[i]
		if d.Sensitive != "" && !slices.Contains(allowed, d.Sensitive) {
			continue
		}
		limit := 200
		if d.Type == "textarea" {
			limit = 2000
		}
		out[k] = utf16Cut(jsString(v), limit)
	}
	return out
}

// utf16Cut is JavaScript's s.slice(0, n): n UTF-16 code units.
func utf16Cut(s string, n int) string {
	units := 0
	for i, r := range s {
		w := 1
		if r > 0xFFFF {
			w = 2
		}
		if units+w > n {
			return s[:i]
		}
		units += w
	}
	return s
}
