package calendar

import (
	"testing"
	"time"
)

func TestFreeSlots(t *testing.T) {
	ub, _ := time.LoadLocation("Asia/Ulaanbaatar")
	now := time.Date(2026, 12, 20, 8, 0, 0, 0, ub) // a Sunday
	short := func(date string) day { return day{Date: date, StartMin: 9 * 60, EndMin: 10*60 + 15} }
	h := []day{{Date: "2026-12-20"}, short("2026-12-21"), {Date: "2026-12-22"}, short("2026-12-28")}
	busy := [][2]time.Time{{time.Date(2026, 12, 21, 9, 0, 0, 0, ub), time.Date(2026, 12, 21, 9, 30, 0, 0, ub)}}

	got := freeSlots(h, busy, now)
	// 21 Dec and 28 Dec; the 20th and 22nd are days off; 9:00 on the 21st is busy, and 9:45 doesn't fit a 30-minute slot before 10:15
	want := []time.Time{time.Date(2026, 12, 21, 9, 30, 0, 0, ub), time.Date(2026, 12, 28, 9, 0, 0, 0, ub), time.Date(2026, 12, 28, 9, 30, 0, 0, ub)}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if !got[i].Equal(want[i]) {
			t.Errorf("slot %d: got %v, want %v", i, got[i], want[i])
		}
	}
	// Minimum notice: at 9:20 on Monday the 21st, nothing that day is left
	for _, s := range freeSlots(h, nil, time.Date(2026, 12, 21, 9, 20, 0, 0, ub)) {
		if s.Before(time.Date(2026, 12, 22, 0, 0, 0, 0, ub)) {
			t.Errorf("slot %v is inside the minimum notice", s)
		}
	}
}

func TestDefaultDay(t *testing.T) {
	for date, want := range map[string]int{"2026-12-21": 8 * 60, "2026-12-25": 8 * 60, "2026-12-26": 0, "2026-12-27": 0} {
		d, _ := time.ParseInLocation(time.DateOnly, date, zone)
		if got := defaultDay(d); got.EndMin-got.StartMin != want || (want > 0 && got.StartMin != 9*60) {
			t.Errorf("%s: got %+v", date, got)
		}
	}
}
