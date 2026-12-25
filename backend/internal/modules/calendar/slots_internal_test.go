package calendar

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/workhours"
)

func TestFreeSlots(t *testing.T) {
	ub, _ := time.LoadLocation("Asia/Ulaanbaatar")
	now := time.Date(2026, 12, 20, 8, 0, 0, 0, ub) // a Sunday
	short := func(date string) day { return day{Date: date, StartMin: 9 * 60, EndMin: 10*60 + 15} }
	h := []day{{Date: "2026-12-20"}, short("2026-12-21"), {Date: "2026-12-22"}, short("2026-12-28")}
	busy := [][2]time.Time{{time.Date(2026, 12, 21, 9, 0, 0, 0, ub), time.Date(2026, 12, 21, 9, 30, 0, 0, ub)}}

	o := ulaanbaatar(t)
	got := freeSlots(o, h, busy, now)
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
	for _, s := range freeSlots(o, h, nil, time.Date(2026, 12, 21, 9, 20, 0, 0, ub)) {
		if s.Before(time.Date(2026, 12, 22, 0, 0, 0, 0, ub)) {
			t.Errorf("slot %v is inside the minimum notice", s)
		}
	}
}

func ulaanbaatar(t *testing.T) workhours.Office { return office(t, workhours.MN, "") }

// office is an office's default hours, or with this lunch ("12:00-13:00").
func office(t *testing.T, name, lunch string) workhours.Office {
	t.Helper()
	o, err := workhours.Load(t.Context(), stored{lunch}, name)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// stored answers workhours.Load without a database.
type stored struct{ lunch string }

func (s stored) QueryRow(context.Context, string, ...any) pgx.Row { return s }
func (s stored) Scan(dst ...any) error {
	if s.lunch == "" {
		return pgx.ErrNoRows
	}
	from, to, _ := strings.Cut(s.lunch, "-")
	o := `{"days":[1,2,3,4,5],"open":"09:00","close":"17:00","meetingMinutes":60,"holidays":[],"lunchFrom":"` + from + `","lunchTo":"` + to + `"}`
	*dst[0].(*json.RawMessage) = json.RawMessage(`{"mn":` + o + `,"kr":` + o + `}`)
	return nil
}

func TestDefaultDay(t *testing.T) {
	o := ulaanbaatar(t)
	for date, want := range map[string]int{"2026-12-21": 8 * 60, "2026-12-25": 8 * 60, "2026-12-26": 0, "2026-12-27": 0} {
		d, _ := time.ParseInLocation(time.DateOnly, date, o.Location())
		if got := defaultDay(o, d); got.EndMin-got.StartMin != want || (want > 0 && got.StartMin != 9*60) {
			t.Errorf("%s: got %+v", date, got)
		}
	}
}

// Seoul's day starts at 09:00 in Seoul, 08:00 in Ulaanbaatar; nobody is booked over lunch, and the length is the office's.
func TestSeoulSlots(t *testing.T) {
	o := office(t, workhours.KR, "12:00-13:00")
	now := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	got := freeSlots(o, []day{defaultDay(o, time.Date(2026, 12, 21, 3, 0, 0, 0, time.UTC))}, nil, now)
	if len(got) != 7 || got[0].Format("15:04") != "00:00" || got[3].Format("15:04") != "04:00" {
		t.Errorf("Seoul's hour-long meetings around lunch: %v", got)
	}
}

func TestDayOnAnotherClock(t *testing.T) {
	d := day{Date: "2026-12-21", StartMin: 9 * 60, EndMin: 17 * 60}
	if got := d.onClock("Asia/Ulaanbaatar", office(t, workhours.KR, "").Location()); got.StartMin != 10*60 || got.EndMin != 18*60 {
		t.Errorf("09:00–17:00 in Ulaanbaatar is 10:00–18:00 in Seoul, got %+v", got)
	}
}
