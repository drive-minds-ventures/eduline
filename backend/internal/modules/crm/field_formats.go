package crm

import (
	"errors"
	"regexp"
	"strings"
)

// FieldFormat is how a form field that holds an identifier is checked. The sheets type passport, blue card, phone,
// bank account and zip code fields Number, but they are text: a number would drop the letters of a passport, the +
// and leading 0 of a phone number and the 0 a zip code can start with. So these fields are strings with a format.
//
// Pattern applies to the value with spaces trimmed from both ends, in RE2 syntax that JavaScript reads the same way,
// so a form can check as the student types; CheckFieldValue is the check the server makes.
type FieldFormat struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Pattern string `json:"pattern"`
	Example string `json:"example"`
	re      *regexp.Regexp
	norm    func(string) string
}

var fieldFormats = []*FieldFormat{
	// 6 to 15 digits, an optional leading + (country code), and spaces, hyphens or brackets between digits:
	// 010-1234-5678, +82 10 1234 5678, 99112233, +976 9911 2233, (02) 123-4567.
	{Key: "phone", Label: "Утасны дугаар", Pattern: `^\+?\(?[0-9](?:[ ()-]*[0-9]){5,14}$`, Example: "+82 10-1234-5678",
		norm: squeezeSpaces},
	// Letters and digits, 6 to 12 of them (Mongolia E1234567, Myanmar MA123456). Stored in capitals.
	{Key: "passport", Label: "Гадаад паспортын дугаар", Pattern: `^[A-Za-z0-9]{6,12}$`, Example: "E1234567",
		norm: strings.ToUpper},
	// The Korean alien registration card (цэнхэр үнэмлэх): 13 digits, stored as 6-7.
	{Key: "arc", Label: "Цэнхэр үнэмлэхний дугаар", Pattern: `^[0-9]{6}[ -]?[0-9]{7}$`, Example: "990101-5123456",
		norm: func(s string) string { d := digitsOnly(s); return d[:6] + "-" + d[6:] }},
	// Korean and Mongolian zip codes are 5 digits; 6 allows the older Mongolian ones.
	{Key: "postal_code", Label: "Zip code", Pattern: `^[0-9]{5,6}$`, Example: "02841"},
	// The Mongolian register number: two Cyrillic letters and 8 digits.
	{Key: "register", Label: "Регистрийн дугаар", Pattern: `^[А-Яа-яЁёӨөҮү]{2} ?[0-9]{8}$`, Example: "УБ99112233",
		norm: func(s string) string { return strings.ToUpper(strings.ReplaceAll(s, " ", "")) }},
	{Key: "email", Label: "И-мэйл", Pattern: `^[^@ ]+@[^@ ]+[.][^@ .]{2,}$`, Example: "name@example.com"},
	// 10 to 16 digits with single spaces or hyphens between them, kept as written: banks print them differently.
	{Key: "bank_account", Label: "Банкны дансны дугаар", Pattern: `^[0-9](?:[ -]?[0-9]){9,15}$`, Example: "110-123-456789",
		norm: squeezeSpaces},
}

var fieldFormatByKey = func() map[string]*FieldFormat {
	m := map[string]*FieldFormat{}
	for _, f := range fieldFormats {
		f.re = regexp.MustCompile(f.Pattern)
		m[f.Key] = f
	}
	return m
}()

// ErrFieldFormat is returned when a value doesn't fit its field's format.
var ErrFieldFormat = errors.New("value doesn't fit the field's format")

// CheckFieldValue checks a form answer against the field's format and returns it as it should be stored. An empty
// format (a plain text field) or an empty answer passes unchanged; whether an answer is required is not a format
// question.
func CheckFieldValue(format, value string) (string, error) {
	v := strings.TrimSpace(value)
	if format == "" || v == "" {
		return v, nil
	}
	f := fieldFormatByKey[format]
	if f == nil {
		return "", errors.New("unknown field format " + format)
	}
	if !f.re.MatchString(v) {
		return "", ErrFieldFormat
	}
	if f.norm != nil {
		v = f.norm(v)
	}
	return v, nil
}

func squeezeSpaces(s string) string { return strings.Join(strings.Fields(s), " ") }

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
