package workhours

import (
	"testing"
	"time"
)

func office() Office {
	o := weekdays()
	o.LunchFrom, o.LunchTo = "12:00", "13:00"
	o.Holidays = []Holiday{{Date: "2026-12-29", Name: "x"}}
	return o.In(KR)
}

func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, zones[KR])
	if err != nil {
		panic(err)
	}
	return t
}

func TestIsWorking(t *testing.T) {
	for when, want := range map[string]bool{
		"2026-12-28 08:59": false, "2026-12-28 09:00": true, "2026-12-28 12:00": false, "2026-12-28 13:00": true,
		"2026-12-28 16:59": true, "2026-12-28 17:00": false,
		"2026-12-29 10:00": false, // a holiday
		"2026-12-27 10:00": false, // a Sunday
	} {
		if got := office().IsWorking(at(when)); got != want {
			t.Errorf("%s: %v, want %v", when, got, want)
		}
	}
	// The same moment in Ulaanbaatar is an hour earlier
	if ub := weekdays().In(MN); ub.IsWorking(at("2026-12-28 09:30")) || !ub.IsWorking(at("2026-12-28 17:30")) {
		t.Error("Ulaanbaatar goes by its own clock")
	}
}

func TestWorkedAndDays(t *testing.T) {
	o := office()
	// Friday 16:30 to Monday 09:20: half an hour on Friday, 20 minutes on Monday
	if got := o.Worked(at("2026-12-25 16:30"), at("2026-12-28 09:20")); got != 50*time.Minute {
		t.Errorf("worked %v, want 50m", got)
	}
	if got := o.Worked(at("2026-12-28 11:30"), at("2026-12-28 13:30")); got != time.Hour {
		t.Errorf("worked over lunch %v, want 1h", got)
	}
	// From Friday, 2 working days: Monday, then Wednesday (Tuesday is a holiday)
	if got := o.AddWorkingDays(at("2026-12-25 10:00"), 2).Format("2006-01-02 15:04"); got != "2026-12-30 10:00" {
		t.Errorf("2 working days: %s", got)
	}
	if got := o.AddWorkingDays(at("2026-12-28 10:00"), -1).Format(time.DateOnly); got != "2026-12-25" {
		t.Errorf("a working day back: %s", got)
	}
}

func TestCheck(t *testing.T) {
	for name, change := range map[string]func(*Office){
		"closes before it opens": func(o *Office) { o.Close = "08:00" },
		"no days":                func(o *Office) { o.Days = nil },
		"lunch outside":          func(o *Office) { o.LunchFrom, o.LunchTo = "16:30", "17:30" },
		"half a lunch":           func(o *Office) { o.LunchTo = "" },
		"no meeting length":      func(o *Office) { o.MeetingMinutes = 0 },
		"a holiday twice":        func(o *Office) { o.Holidays = append(o.Holidays, o.Holidays[0]) },
	} {
		o := office()
		change(&o)
		if o.check() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := office().check(); err != nil {
		t.Error(err)
	}
}
