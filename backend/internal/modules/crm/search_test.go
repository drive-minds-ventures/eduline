package crm

import (
	"slices"
	"testing"
)

func TestPhoneSearchValues(t *testing.T) {
	cases := map[string][]string{
		"99112233":     {"99112233", "97699112233", "+97699112233"},
		"97699112233":  {"97699112233", "99112233", "+97699112233"},
		"01012345678":  {"01012345678", "821012345678", "+821012345678"},
		"821012345678": {"821012345678", "01012345678", "1012345678", "+821012345678"},
		"1012345678":   {"1012345678", "01012345678", "821012345678", "+821012345678"},
		"123456":       {"123456"},
	}
	for in, want := range cases {
		if got := phoneSearchValues(in); !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", in, got, want)
		}
	}
}

func TestPhoneParts(t *testing.T) {
	cases := map[string][]string{
		"2233":            {"2233"},
		"9911-22":         {"991122"},
		"+976 9911 2233":  {"97699112233", "99112233"},
		"+976 9911":       {"9769911", "9911"},
		"97611223":        {"97611223"}, // a local number that starts with 976
		"010-1234":        {"0101234", "101234"},
		"010-1234-5678":   {"01012345678", "1012345678"},
		"+82 10 1234 567": {"82101234567", "101234567"},
		"0123":            {"0123"},
	}
	for in, want := range cases {
		if got := phoneParts(in); !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", in, got, want)
		}
	}
}
