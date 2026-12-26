package find

import (
	"regexp"
	"slices"
	"strings"
)

// People are found by a name, a phone number in any form, or an e-mail.

var (
	notDigits  = regexp.MustCompile(`\D`)
	manyDigits = regexp.MustCompile(`^\d{4,}$`)
)

// PhoneText: a search that is a phone number or part of one, in any way people write it.
var PhoneText = regexp.MustCompile(`^\+?[\d\s().-]+$`)

// PhoneParts: the digits to look for inside the stored numbers. The same rule as phoneMatches in
// apps/admin/shared/text.ts, plus a start typed with its country code ("+976 9911") or the Korean 0 ("010-1234").
func PhoneParts(q string) []string {
	digits := notDigits.ReplaceAllString(q, "")
	out := []string{digits}
	core := digits
	n, plus := len(digits), strings.HasPrefix(q, "+")
	switch {
	case strings.HasPrefix(digits, "976") && (n == 11 || plus):
		core = digits[3:]
	case strings.HasPrefix(digits, "82") && (n == 11 || n == 12 || plus):
		core = digits[2:]
	case strings.HasPrefix(digits, "010"), strings.HasPrefix(digits, "0") && (n == 10 || n == 11):
		core = digits[1:]
	}
	if len(core) >= 4 && core != digits {
		out = append(out, core)
	}
	return out
}

// Person is someone to be found.
type Person struct {
	Name   string
	Phones []string // as written
	Emails []string
	fields []Field
	digits []string
}

// NewPerson: second is a name shown elsewhere than in the name itself (""  for none).
func NewPerson(name, second string, phones, emails []string) *Person {
	p := &Person{Name: name, Phones: phones, Emails: emails, fields: []Field{Text(name, 1)}}
	if second != "" {
		p.fields = append(p.fields, Text(second, 0.95))
	}
	for _, v := range phones {
		p.digits = append(p.digits, notDigits.ReplaceAllString(v, ""))
	}
	for _, v := range emails {
		local, _, _ := strings.Cut(v, "@")
		p.fields = append(p.fields, Text(local, 0.85))
	}
	return p
}

// PersonQuery is what someone typed to find a person, taken apart once.
type PersonQuery struct {
	Text   string
	Email  string
	Phones []string // the whole of it is a phone number, or part of one
	Words  Query    // the words that aren't numbers
	mixed  []string // numbers beside words: "Бат 2233"
}

func ParsePerson(q string) PersonQuery {
	out := PersonQuery{Text: strings.TrimSpace(q)}
	switch {
	case strings.Contains(q, "@"):
		out.Email = strings.ToLower(out.Text)
		return out
	case PhoneText.MatchString(q) && len(notDigits.ReplaceAllString(q, "")) >= 4:
		out.Phones = PhoneParts(q)
		return out
	}
	var words []string
	for _, w := range strings.Fields(q) {
		if manyDigits.MatchString(w) {
			out.mixed = append(out.mixed, w)
		} else {
			words = append(words, w)
		}
	}
	out.Words = Parse(strings.Join(words, " "))
	return out
}

// Score says how well the person answers (Query.Score), and by which phone or e-mail when it wasn't by the name.
func (q PersonQuery) Score(p *Person) (score float64, by string) {
	switch {
	case q.Email != "":
		for _, v := range p.Emails {
			switch e := strings.ToLower(v); {
			case e == q.Email:
				return 1, v
			case strings.HasPrefix(e, q.Email):
				return 0.95, v
			case strings.Contains(e, q.Email):
				return 0.85, v
			}
		}
		return 0, ""
	case len(q.Phones) > 0:
		for i, h := range p.digits {
			for _, d := range q.Phones {
				s := 0.0
				switch {
				case h == d:
					s = 1
				case strings.HasSuffix(h, d): // people often search by the last four
					s = 0.95
				case strings.Contains(h, d):
					s = 0.88
				}
				if s > score {
					score, by = s, p.Phones[i]
				}
			}
		}
		return score, by
	case q.Words.Empty():
		return 0, ""
	}
	for _, d := range q.mixed {
		i := slices.IndexFunc(p.digits, func(h string) bool { return strings.Contains(h, d) })
		if i < 0 {
			return 0, ""
		}
		by = p.Phones[i]
	}
	return q.Words.Score(p.fields...), by
}
