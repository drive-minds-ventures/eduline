package workday

import (
	"testing"
	"time"
)

func TestAdd(t *testing.T) {
	for _, c := range []struct {
		from string
		days int
		want string
	}{
		{"2026-12-23", 3, "2026-12-28"}, // Wednesday: Thursday, Friday, Monday
		{"2026-12-26", 1, "2026-12-28"}, // Saturday
		{"2026-12-21", 3, "2026-12-24"},
		{"2026-12-28", -1, "2026-12-25"},
	} {
		d, _ := time.Parse(time.DateOnly, c.from)
		if got := Add(d, c.days).Format(time.DateOnly); got != c.want {
			t.Errorf("%s %+d: got %s, want %s", c.from, c.days, got, c.want)
		}
	}
}
