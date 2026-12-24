package crm

import (
	"testing"
	"time"
)

func TestSeoulDay(t *testing.T) {
	for at, want := range map[string]string{
		"2026-12-31T14:59:00Z": "2026-12-31",
		"2026-12-31T15:00:00Z": "2027-01-01", // midnight in Seoul: still 31 December in UTC
		"2026-12-31T23:30:00Z": "2027-01-01",
	} {
		x, err := time.Parse(time.RFC3339, at)
		if err != nil {
			t.Fatal(err)
		}
		if got := seoulDay(x); got != want {
			t.Errorf("%s: %s, want %s", at, got, want)
		}
	}
}
