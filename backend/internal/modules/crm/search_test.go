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
