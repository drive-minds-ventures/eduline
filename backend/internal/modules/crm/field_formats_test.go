package crm

import (
	"errors"
	"regexp"
	"testing"
)

func TestCheckFieldValue(t *testing.T) {
	ok := []struct{ format, in, want string }{
		{"phone", "010-1234-5678", "010-1234-5678"},
		{"phone", " +82 10  1234 5678 ", "+82 10 1234 5678"},
		{"phone", "99112233", "99112233"},
		{"phone", "+976 9911 2233", "+976 9911 2233"},
		{"phone", "(02) 123-4567", "(02) 123-4567"},
		{"phone", "01012345678", "01012345678"}, // the leading 0 a Number field would drop
		{"passport", "e1234567", "E1234567"},
		{"passport", "MA123456", "MA123456"},
		{"arc", "9901015123456", "990101-5123456"},
		{"arc", "990101-5123456", "990101-5123456"},
		{"arc", "990101 5123456", "990101-5123456"},
		{"postal_code", "02841", "02841"},
		{"postal_code", "14200", "14200"},
		{"postal_code", "210648", "210648"},
		{"bank_account", "110-123-456789", "110-123-456789"},
		{"bank_account", "3333 01 1234567", "3333 01 1234567"},
		{"", "anything at all", "anything at all"},
		{"phone", "  ", ""}, // empty answers pass; required is not a format question
	}
	for _, c := range ok {
		got, err := CheckFieldValue(c.format, c.in)
		if err != nil || got != c.want {
			t.Errorf("%s %q → %q, %v; want %q", c.format, c.in, got, err, c.want)
		}
	}
	bad := []struct{ format, in string }{
		{"phone", "12345"},                // too few digits
		{"phone", "1234567890123456"},     // too many
		{"phone", "010-1234-567a"},        // a letter
		{"phone", "++82 10 1234 5678"},    // two pluses
		{"phone", "010 1234 5678 ext. 2"}, // words
		{"passport", "E 1234567"},         // a space inside
		{"passport", "E12"},
		{"passport", "E1234567890123"},
		{"passport", "Е1234567"}, // a Cyrillic Е
		{"arc", "990101-512345"},
		{"arc", "99010-15123456"},
		{"postal_code", "2841"},
		{"postal_code", "02-841"},
		{"bank_account", "123456789"},         // 9 digits
		{"bank_account", "110--123-456789"},   // two separators in a row
		{"bank_account", "11012345678901234"}, // 17 digits
	}
	for _, c := range bad {
		if got, err := CheckFieldValue(c.format, c.in); !errors.Is(err, ErrFieldFormat) {
			t.Errorf("%s %q passed as %q", c.format, c.in, got)
		}
	}
	if _, err := CheckFieldValue("shoe_size", "42"); err == nil || errors.Is(err, ErrFieldFormat) {
		t.Errorf("unknown format: %v", err)
	}
}

// The patterns go to the browser as they are, so they must not use what JavaScript reads differently from RE2.
func TestFieldFormatPatternsPortable(t *testing.T) {
	risky := regexp.MustCompile(`\\[dswDSWbBpPQEAzZ]|(^|[^\\])\(\?[^:]|\[\[:`)
	for _, f := range fieldFormats {
		if risky.MatchString(f.Pattern) {
			t.Errorf("%s: pattern %s uses syntax JavaScript reads differently", f.Key, f.Pattern)
		}
		if _, err := CheckFieldValue(f.Key, f.Example); err != nil {
			t.Errorf("%s: its own example %q fails: %v", f.Key, f.Example, err)
		}
	}
}
