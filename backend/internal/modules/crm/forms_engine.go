package crm

// The forms' answer rules, as the browser runs them (eduline-forms src/engine.js, sent inside data/forms/form.js): which
// questions show, what an answer must look like and how it is cleaned up. The server checks every submission again
// with these, so a change here must also be made in form.js (forms_engine_test.go runs the same cases).

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

var formMsg = struct {
	required, choose, chooseAgain, tooLong, name, nameInitial, nameDotted, email, number, date, dateInvalid, consent,
	phoneMn, phoneMnLooksKr, phoneKr, phoneKrLooksMn, phoneOther string
}{
	required:       "Энэ асуултад хариулна уу.",
	choose:         "Нэг хариулт сонгоно уу.",
	chooseAgain:    "Сонголт өөрчлөгдсөн тул дахин сонгоно уу.",
	tooLong:        "Хэт урт байна.",
	name:           "Латин үсгээр бичнэ үү (кирилл үсэг болохгүй). Жишээ: Batbaatar",
	nameInitial:    "Товчилж болохгүй. Паспорт дээрх бүтэн нэрийг бичнэ үү. Жишээ: «T.» биш «Tumurbaatar».",
	nameDotted:     "Цэг (.) болон товчлол бичихгүй. «T.Batbaatar» биш: овог талбарт «Tumurbaatar», нэр талбарт «Batbaatar».",
	email:          "И-мэйл хаяг буруу байна. Жишээ: bold@gmail.com",
	number:         "Тоо оруулна уу.",
	date:           "Он, сар, өдрөө бүрэн сонгоно уу.",
	dateInvalid:    "Ийм огноо байхгүй байна.",
	consent:        "Үргэлжлүүлэхийн тулд зөвшөөрнө үү.",
	phoneMn:        "Монгол дугаар 8 оронтой байна. Жишээ: 9911 2233",
	phoneMnLooksKr: "Энэ Солонгос дугаар шиг байна. Улсын кодоос +82 сонгоно уу.",
	phoneKr:        "Солонгос дугаар 010-1234-5678 хэлбэртэй байна.",
	phoneKrLooksMn: "Энэ Монгол дугаар шиг байна. Улсын кодоос +976 сонгоно уу.",
	phoneOther:     "Улсын кодтой нь бүтэн бичнэ үү. Жишээ: +1 202 555 0123",
}

func formRangeMsg(min, max string) string {
	return min + "–" + max + " хооронд байх ёстой."
}
func formAgeMsg(min, max int) string {
	return fmt.Sprintf("Төрсөн он %d–%d хооронд байх ёстой.", min, max)
}

// formPhone is a checked phone number.
type formPhone struct {
	CC       string `json:"cc"`
	E164     string `json:"e164"`
	National string `json:"national"`
}

// formStr is JavaScript's String(v) for what JSON can hold.
func formStr(v any) string {
	switch x := v.(type) {
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			if e != nil {
				parts[i] = formStr(e)
			}
		}
		return strings.Join(parts, ",")
	case []string:
		return strings.Join(x, ",")
	case map[string]any, formPhone:
		return "[object Object]"
	case nil:
		return "null"
	}
	return jsString(v)
}

// formArray: asArray (nil and "" are no values).
func formArray(v any) []string {
	switch x := v.(type) {
	case []any:
		out := make([]string, len(x))
		for i, e := range x {
			out[i] = formStr(e)
		}
		return out
	case []string:
		return x
	case nil:
		return nil
	case string:
		if x == "" {
			return nil
		}
	}
	return []string{formStr(v)}
}

func condMet(c *formCond, answers formAnswers) bool {
	if c == nil {
		return true
	}
	if c.All != nil {
		for i := range c.All {
			if !condMet(&c.All[i], answers) {
				return false
			}
		}
		return true
	}
	if c.Any != nil {
		for i := range c.Any {
			if condMet(&c.Any[i], answers) {
				return true
			}
		}
		return false
	}
	vals := formArray(answers[c.Q])
	if c.In != nil {
		return slices.ContainsFunc(vals, func(v string) bool { return slices.Contains(c.In, v) })
	}
	if c.NotIn != nil {
		return len(vals) > 0 && !slices.ContainsFunc(vals, func(v string) bool { return slices.Contains(c.NotIn, v) })
	}
	if c.Filled {
		return len(vals) > 0
	}
	return false
}

func visibleOptions(q regQuestion, answers formAnswers) []formOption {
	var out []formOption
	for _, o := range q.Options {
		if condMet(o.ShowIf, answers) {
			out = append(out, o)
		}
	}
	return out
}

var (
	reNonDigit   = regexp.MustCompile(`\D`)
	reKrMobile   = regexp.MustCompile(`^0?1[016789]\d{7,8}$`)
	reMnMobile   = regexp.MustCompile(`^[5-9]\d{7}$`)
	reKrNational = regexp.MustCompile(`^01[016789]\d{7,8}$`)
	reIntl       = regexp.MustCompile(`^[1-9]\d{7,14}$`)
	reFormEmail  = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[a-z]{2,}$`)
	reFormName   = regexp.MustCompile(`^[A-Za-z][A-Za-z\s.'-]*$`)
	reNameParts  = regexp.MustCompile(`[\s.'-]+`)
	reFormNumber = regexp.MustCompile(`^\d+(\.\d+)?$`)
	reFormDate   = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})$`)
	reFormSpaces = regexp.MustCompile(`[\s\v\x{00A0}\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}\x{FEFF}]+`)
)

// normalizePhone: the number as +<code><number>, or the message saying what is wrong.
func normalizePhone(cc, raw string) (formPhone, string) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return formPhone{}, formMsg.required
	}
	d := reNonDigit.ReplaceAllString(text, "")
	switch cc {
	case "976":
		if strings.HasPrefix(text, "+") && !strings.HasPrefix(text, "+976") {
			return formPhone{}, formMsg.phoneMn
		}
		if strings.HasPrefix(d, "976") && len(d) == 11 {
			d = d[3:]
		}
		if reKrMobile.MatchString(d) || (strings.HasPrefix(d, "82") && len(d) >= 11) {
			return formPhone{}, formMsg.phoneMnLooksKr
		}
		if !reMnMobile.MatchString(d) {
			return formPhone{}, formMsg.phoneMn
		}
		return formPhone{CC: cc, E164: "+976" + d, National: d}, ""
	case "82":
		if strings.HasPrefix(text, "+") && !strings.HasPrefix(text, "+82") {
			return formPhone{}, formMsg.phoneKr
		}
		if strings.HasPrefix(d, "82") && len(d) >= 11 {
			d = d[2:]
		}
		if reMnMobile.MatchString(d) {
			return formPhone{}, formMsg.phoneKrLooksMn
		}
		if strings.HasPrefix(d, "1") {
			d = "0" + d
		}
		if !reKrNational.MatchString(d) {
			return formPhone{}, formMsg.phoneKr
		}
		return formPhone{CC: cc, E164: "+82" + d[1:], National: d}, ""
	}
	if !reIntl.MatchString(d) {
		return formPhone{}, formMsg.phoneOther
	}
	return formPhone{CC: "other", E164: "+" + d, National: d}, ""
}

func normalizeEmail(raw string) (string, string) {
	v := reFormSpaces.ReplaceAllString(strings.ToLower(strings.TrimSpace(raw)), "")
	if !reFormEmail.MatchString(v) {
		return "", formMsg.email
	}
	return v, ""
}

func jsLen(s string) int { return len(utf16.Encode([]rune(s))) }

func formNum(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// checkAnswer validates one visible question: its value, an error, or skip for an empty optional answer.
func checkAnswer(q regQuestion, raw any, answers formAnswers, now time.Time) (value any, errMsg string, skip bool) {
	rawMap, _ := raw.(map[string]any)
	empty := raw == nil || raw == "" ||
		(func() bool { a, ok := raw.([]any); return ok && len(a) == 0 })() ||
		(q.Type == "phone" && (raw == false || raw == 0.0 || strings.TrimSpace(phoneNumberOf(rawMap)) == "")) ||
		(q.Type == "consent" && raw != true)
	if empty {
		if q.Type == "consent" && q.Required {
			return nil, formMsg.consent, false
		}
		if q.Required {
			if q.Type == "choice" || q.Type == "select" {
				return nil, formMsg.choose, false
			}
			return nil, formMsg.required, false
		}
		return nil, "", true
	}

	switch q.Type {
	case "text", "textarea", "datalist":
		v := strings.TrimSpace(reFormSpaces.ReplaceAllString(strings.TrimSpace(formStr(raw)), " "))
		if v == "" {
			if q.Required {
				return nil, formMsg.required, false
			}
			return nil, "", true
		}
		limit := q.MaxLength
		if limit == 0 {
			limit = 200
		}
		if jsLen(v) > limit {
			return nil, formMsg.tooLong, false
		}
		return v, "", false
	case "name":
		v := reFormSpaces.ReplaceAllString(strings.TrimSpace(formStr(raw)), " ")
		if v == "" {
			return nil, formMsg.required, false
		}
		if jsLen(v) > 60 {
			return nil, formMsg.tooLong, false
		}
		if !reFormName.MatchString(v) {
			return nil, formMsg.name, false
		}
		var parts []string
		for _, p := range reNameParts.Split(v, -1) {
			if p != "" {
				parts = append(parts, p)
			}
		}
		if len(parts) == 1 && len(parts[0]) < 2 {
			return nil, formMsg.nameInitial, false
		}
		if strings.Contains(v, ".") || slices.ContainsFunc(parts, func(p string) bool { return len(p) < 2 }) {
			return nil, formMsg.nameDotted, false
		}
		return v, "", false
	case "email":
		v, e := normalizeEmail(formStr(raw))
		if e != "" {
			return nil, e, false
		}
		return v, "", false
	case "phone":
		cc := jsTruthy(rawMap["cc"])
		if cc == "" {
			cc = q.DefaultCc
		}
		if cc == "" {
			cc = "976"
		}
		p, e := normalizePhone(cc, phoneNumberOf(rawMap))
		if e != "" {
			return nil, e, false
		}
		return p, "", false
	case "number":
		s := strings.Replace(strings.TrimSpace(formStr(raw)), ",", ".", 1)
		if !reFormNumber.MatchString(s) {
			return nil, formMsg.number, false
		}
		n, err := strconv.ParseFloat(s, 64)
		if err != nil || (q.Integer && n != float64(int64(n))) {
			return nil, formMsg.number, false
		}
		if (q.Min != nil && n < *q.Min) || (q.Max != nil && n > *q.Max) {
			lo, hi := "0", "∞"
			if q.Min != nil {
				lo = formNum(*q.Min)
			}
			if q.Max != nil {
				hi = formNum(*q.Max)
			}
			return nil, formRangeMsg(lo, hi), false
		}
		return n, "", false
	case "date":
		s := formStr(raw)
		m := reFormDate.FindStringSubmatch(s)
		if m == nil {
			return nil, formMsg.date, false
		}
		y, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		d, _ := strconv.Atoi(m[3])
		if t := time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.UTC); t.Year() != y || int(t.Month()) != mo || t.Day() != d {
			return nil, formMsg.dateInvalid, false
		}
		if q.Birthdate {
			maxAge, minAge := q.MaxAge, q.MinAge
			if maxAge == 0 {
				maxAge = 60
			}
			if minAge == 0 {
				minAge = 14
			}
			year := now.UTC().Year()
			if lo, hi := year-maxAge, year-minAge; y < lo || y > hi {
				return nil, formAgeMsg(lo, hi), false
			}
		}
		return s, "", false
	case "choice", "select":
		v := formStr(raw)
		if !slices.ContainsFunc(q.Options, func(o formOption) bool { return o.Value == v }) {
			return nil, formMsg.choose, false
		}
		if !slices.ContainsFunc(visibleOptions(q, answers), func(o formOption) bool { return o.Value == v }) {
			return nil, formMsg.chooseAgain, false
		}
		return v, "", false
	case "multi":
		var vals []string
		for _, v := range formArray(raw) {
			if !slices.Contains(vals, v) {
				vals = append(vals, v)
			}
		}
		visible := visibleOptions(q, answers)
		var exclusive []string
		for _, v := range vals {
			i := slices.IndexFunc(visible, func(o formOption) bool { return o.Value == v })
			if i < 0 {
				return nil, formMsg.chooseAgain, false
			}
			if visible[i].Exclusive {
				exclusive = append(exclusive, v)
			}
		}
		if len(exclusive) > 0 && len(vals) > 1 {
			return exclusive[:1], "", false
		}
		return vals, "", false
	case "consent":
		return true, "", false
	}
	return nil, "", true
}

// phoneNumberOf: String(raw.number ?? "").
func phoneNumberOf(raw map[string]any) string {
	v, ok := raw["number"]
	if !ok || v == nil {
		return ""
	}
	return formStr(v)
}

// jsTruthy: String(v) when v is truthy, else "".
func jsTruthy(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case bool:
		if !x {
			return ""
		}
	case float64:
		if x == 0 {
			return ""
		}
	case string:
		return x
	}
	return formStr(v)
}

// evaluateForm walks the questions in order; a hidden question's answer is dropped, so later rules only see visible
// answers.
func evaluateForm(s formSchema, raw map[string]any, now time.Time) (formAnswers, map[string]string) {
	answers, errs := formAnswers{}, map[string]string{}
	for _, st := range s.Steps {
		for _, q := range st.Questions {
			if q.Type == "note" || !condMet(q.ShowIf, answers) {
				continue
			}
			v, e, skip := checkAnswer(q, raw[q.ID], answers, now)
			switch {
			case e != "":
				errs[q.ID] = e
			case !skip:
				answers[q.ID] = v
			}
		}
	}
	return answers, errs
}

// displayValue: an answer as the summary comment prints it.
func displayValue(q regQuestion, v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		if x == "" {
			return ""
		}
	case formPhone:
		return x.E164
	}
	switch q.Type {
	case "multi":
		var labels []string
		for _, s := range formArray(v) {
			labels = append(labels, optionLabelOf(q, s))
		}
		return strings.Join(labels, ", ")
	case "choice", "select":
		return optionLabelOf(q, formStr(v))
	case "consent":
		if v == true {
			return "Тийм"
		}
		return ""
	}
	return formStr(v)
}

// decodeAnswers: the submission's answers as an object (anything else is no answers).
func decodeAnswers(raw json.RawMessage) map[string]any {
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil || out == nil {
		return map[string]any{}
	}
	return out
}
