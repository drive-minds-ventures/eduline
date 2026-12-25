package alerts

import (
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/workhours"
)

func TestSendAt(t *testing.T) {
	r := Rules{
		MN: workhours.Office{Days: []int{1, 2, 3, 4, 5}, Open: "09:00", Close: "18:00", LunchFrom: "13:00", LunchTo: "14:00",
			Holidays: []workhours.Holiday{{Date: "2026-12-29"}}}.In(workhours.MN),
		KR:     workhours.Office{Days: []int{1, 6}, Open: "10:00", Close: "17:00"}.In(workhours.KR),
		Urgent: []string{Chat},
	}
	at := func(s string) time.Time { x, _ := time.Parse(time.RFC3339, s); return x }
	for _, c := range []struct{ kind, office, now, want string }{
		{Chat, "mn", "2026-12-26T03:00:00+08:00", "2026-12-26T03:00:00+08:00"},    // urgent: Saturday night
		{Journey, "mn", "2026-12-24T10:00:00+08:00", "2026-12-24T10:00:00+08:00"}, // Thursday, open
		{Journey, "mn", "2026-12-24T08:59:00+08:00", "2026-12-24T09:00:00+08:00"},
		{Journey, "mn", "2026-12-24T18:00:00+08:00", "2026-12-25T09:00:00+08:00"},
		{Journey, "mn", "2026-12-25T18:30:00+08:00", "2026-12-28T09:00:00+08:00"}, // Friday evening → Monday
		{Journey, "mn", "2026-12-28T19:00:00+08:00", "2026-12-30T09:00:00+08:00"}, // Tuesday is a holiday
		{Journey, "mn", "2026-12-24T13:30:00+08:00", "2026-12-24T13:30:00+08:00"}, // lunch
		{Journey, "kr", "2026-12-25T18:30:00+09:00", "2026-12-26T10:00:00+09:00"}, // that office works on Saturday
		{Journey, "kr", "2026-12-25T23:30:00+08:00", "2026-12-26T10:00:00+09:00"}, // already Saturday in Korea
	} {
		if got := r.SendAt(c.kind, c.office, at(c.now)); !got.Equal(at(c.want)) {
			t.Errorf("%s %s at %s: %s, want %s", c.kind, c.office, c.now, got, c.want)
		}
	}
}

func TestMetaNeverReachesThePhone(t *testing.T) {
	in := map[string]any{"route": "/chat"}
	data, m := Take(With(in, Meta{Kind: Consultant}))
	if m.Kind != Consultant || len(data) != 1 || len(in) != 1 {
		t.Fatal(data, m, in)
	}
	if k := KindOf("bitrix", map[string]any{"route": "/journey"}); k != Journey {
		t.Fatal(k)
	}
}
