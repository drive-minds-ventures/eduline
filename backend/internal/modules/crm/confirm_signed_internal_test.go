package crm

import "testing"

func TestSameName(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		same bool
	}{
		{"Бат Болд", "болд  БАТ", true},
		{"Бат-Эрдэнэ Болд", "Болд Бат Эрдэнэ", true},
		{"BAT, Bold", "Bat Bold", true},
		{"Болд", "Бат Болд", false},
		{"Бат Болд", "Bat Bold", false},
	} {
		if sameName(tc.a, tc.b) != tc.same {
			t.Errorf("sameName(%q, %q) = %v", tc.a, tc.b, !tc.same)
		}
	}
}
