package find

import (
	"encoding/json"
	"os"
	"testing"
)

// The same cases are checked against the dashboard's copy of these rules (apps/admin/test/searchMatch.test.ts).
func TestCases(t *testing.T) {
	raw, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases struct{ Strong, Found, Missed [][2]string }
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	check := func(list [][2]string, what string, ok func(float64) bool) {
		for _, c := range list {
			if s := Parse(c[0]).Score(Text(c[1], 1)); !ok(s) {
				t.Errorf("%q in %q: %.2f, want %s", c[0], c[1], s, what)
			}
		}
	}
	check(cases.Strong, "strong", func(s float64) bool { return s >= Strong })
	check(cases.Found, "found", func(s float64) bool { return s > 0 && s < Strong })
	check(cases.Missed, "none", func(s float64) bool { return s == 0 })
}

func TestBestFirst(t *testing.T) {
	q := Parse("бат")
	order := []string{"Бат Дорж", "Батаа", "Батболд", "Ганбат"}
	last := 2.0
	for _, name := range order {
		s := q.Score(Text(name, 1))
		if s <= 0 || s > last {
			t.Errorf("%s: %.3f after %.3f", name, s, last)
		}
		last = s
	}
}

func BenchmarkScore(b *testing.B) {
	f := []Field{Text("Оюунчимэг Батболд", 1), Text("Мөнхэрдэнэ", 0.9)}
	q := Parse("oyunchimge")
	for b.Loop() {
		q.Score(f...)
	}
}
