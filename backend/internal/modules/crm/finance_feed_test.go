package crm

import (
	"testing"
	"time"
)

func TestFeeState(t *testing.T) {
	moved := time.Date(2026, 11, 5, 6, 0, 0, 0, time.UTC)
	fee := rules.KR.FeeDate
	cases := []struct {
		name   string
		it     item
		cat    int
		amount float64
		state  string
		at     time.Time
	}{
		{"Mongolian pipeline", item{}, 7, 100, "signed", moved},
		{"Seoul, no fee to pay", item{}, krCat(), 0, "signed", moved},
		{"Seoul, went ahead unpaid", item{}, krCat(), 1500000, "deferred", moved},
		{"Seoul, paid before the move", item{fee: "2026-11-01T00:00:00+03:00"}, krCat(), 1500000, "signed", moved},
		{"Seoul, paid after the move", item{fee: "2026-12-03T00:00:00+03:00"}, krCat(), 1500000, "signed", time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		state, at := feeState(c.it, c.cat, moved, c.amount, FeeState{})
		if state != c.state || !at.Equal(c.at) {
			t.Errorf("%s: %s %s, want %s %s", c.name, state, at, c.state, c.at)
		}
	}
}
