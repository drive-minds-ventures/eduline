package bitrix

import "testing"

// A register, residence card or passport number stays here; a phone after a short word is not one.
func TestHasPersonalNumber(t *testing.T) {
	for text, want := range map[string]bool{
		"РД: УБ05210512":               true,
		"уб05210512 гэж бичсэн":        true,
		"УБ 85051512":                  true,
		"уб 05210512":                  true,
		"ӨҮ99010112":                   true,
		"990101-1234567":               true,
		"паспорт E12345678":            true,
		"дугаар нь 99112233":           false,
		"Эх 88112233, аав нь 95112233": false,
		"ээж 99112233":                 false,
		"99112233":                     false,
		"дүн 1650000":                  false,
	} {
		if got := HasPersonalNumber(text); got != want {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
	got, _ := scrub("crm.deal.update", "", map[string]any{"COMMENTS": "Ээж нь 99112233, РД УБ05210512"})
	if s := got.(map[string]any)["COMMENTS"]; s != "Ээж нь 99112233, РД •••" {
		t.Errorf("the comment became %q", s)
	}
}
