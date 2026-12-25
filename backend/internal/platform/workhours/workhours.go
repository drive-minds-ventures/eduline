// Package workhours is when each office works: the days, open and close, lunch, meeting length and holidays, which
// admins change in Settings → Rules. Times are the office's own (Ulaanbaatar or Seoul), never the server's.
//
//	ok, err := workhours.IsWorkingTime(ctx, db, workhours.KR, time.Now())
//	due, err := workhours.AddWorkingDays(ctx, db, workhours.MN, time.Now(), 3)
//
// Load an Office once and use its methods when there are many times to ask about.
package workhours

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // the offices' time zones, even on an image without zoneinfo
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
)

// The offices.
const (
	MN = "mn" // Ulaanbaatar
	KR = "kr" // Seoul
)

// Holiday is one day off for the whole office.
type Holiday struct {
	Date string `json:"date"` // YYYY-MM-DD
	Name string `json:"name"`
}

// Office is one office's hours. Times are "HH:MM"; no lunch = both empty.
type Office struct {
	Days           []int     `json:"days"` // 1 = Monday … 7 = Sunday
	Open           string    `json:"open"`
	Close          string    `json:"close"`
	LunchFrom      string    `json:"lunchFrom"`
	LunchTo        string    `json:"lunchTo"`
	MeetingMinutes int       `json:"meetingMinutes"`
	Holidays       []Holiday `json:"holidays"`

	loc *time.Location
}

// Offices is the stored setting.
type Offices struct {
	MN Office `json:"mn"`
	KR Office `json:"kr"`
}

var zones = map[string]*time.Location{MN: mustZone("Asia/Ulaanbaatar"), KR: mustZone("Asia/Seoul")}

func mustZone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

func weekdays() Office {
	return Office{Days: []int{1, 2, 3, 4, 5}, Open: "09:00", Close: "17:00", MeetingMinutes: 30, Holidays: []Holiday{}}
}

// Setting is what admins change: Settings → Rules → Office hours and meetings.
var Setting = orgset.Table(orgset.Def{Key: "office.hours", Group: "office",
	Label: orgset.Text{MN: "Оффисын ажлын цаг", EN: "Office hours", KO: "사무실 근무 시간"},
	Hint: orgset.Text{
		MN: "Сурагч апп-аас энэ цагт л уулзалт захиална. Яаралтай бус мэдэгдэл ч энэ цагт очно. Цаг нь тухайн хотын цагаар. Захиалсан уулзалт хэвээр үлдэнэ.",
		EN: "Students book meetings in the app only inside these hours, in that city's own time. Alerts that can wait go out in these hours too. Meetings already booked stay."},
}, "office_hours", Offices{MN: weekdays(), KR: weekdays()}, func(o Offices) error {
	if err := o.MN.check(); err != nil {
		return fmt.Errorf("Улаанбаатар: %w", err) //nolint:staticcheck // shown to the person as it is
	}
	if err := o.KR.check(); err != nil {
		return fmt.Errorf("Сөүл: %w", err) //nolint:staticcheck // shown to the person as it is
	}
	return nil
})

func minutes(s string) (int, bool) {
	h, m, ok := strings.Cut(s, ":")
	if !ok || len(h) != 2 || len(m) != 2 {
		return 0, false
	}
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	return hh*60 + mm, err1 == nil && err2 == nil && hh >= 0 && mm >= 0 && mm < 60 && hh*60+mm <= 24*60
}

func (o Office) check() error {
	open, ok1 := minutes(o.Open)
	closes, ok2 := minutes(o.Close)
	if !ok1 || !ok2 || closes <= open {
		return errors.New("хаах цаг нээх цагаас хойш байх ёстой.") //nolint:staticcheck // shown to the person as it is
	}
	if len(o.Days) == 0 || len(o.Days) > 7 {
		return errors.New("дор хаяж нэг ажлын өдөр сонгоно уу.") //nolint:staticcheck // shown to the person as it is
	}
	for i, d := range o.Days {
		if d < 1 || d > 7 || slices.Contains(o.Days[:i], d) {
			return errors.New("ажлын өдөр буруу байна.") //nolint:staticcheck // shown to the person as it is
		}
	}
	if o.LunchFrom != "" || o.LunchTo != "" {
		from, ok1 := minutes(o.LunchFrom)
		to, ok2 := minutes(o.LunchTo)
		if !ok1 || !ok2 || to <= from || from < open || to > closes {
			return errors.New("цайны цаг ажлын цагийн дотор байх ёстой.") //nolint:staticcheck // shown to the person as it is
		}
	}
	if o.MeetingMinutes < 10 || o.MeetingMinutes > 240 {
		return errors.New("уулзалт 10–240 минут байна.") //nolint:staticcheck // shown to the person as it is
	}
	if len(o.Holidays) > 200 {
		return errors.New("амралтын өдөр хэт олон байна.") //nolint:staticcheck // shown to the person as it is
	}
	for i, h := range o.Holidays {
		if _, err := time.Parse(time.DateOnly, h.Date); err != nil || utf8.RuneCountInString(h.Name) > 80 {
			return errors.New("амралтын өдрийн огноо буруу байна.") //nolint:staticcheck // shown to the person as it is
		}
		if slices.ContainsFunc(o.Holidays[:i], func(x Holiday) bool { return x.Date == h.Date }) {
			return fmt.Errorf("%s хоёр удаа бичигдсэн байна.", h.Date) //nolint:staticcheck // shown to the person as it is
		}
	}
	return nil
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Load reads an office's hours now. Any name but KR is Ulaanbaatar.
func Load(ctx context.Context, q querier, office string) (Office, error) {
	all, err := Setting.Get(ctx, q)
	if office == KR {
		return all.KR.In(KR), err
	}
	return all.MN.In(MN), err
}

// In puts an office's hours on its own clock.
func (o Office) In(office string) Office {
	o.loc = zones[office]
	return o
}

// OfTeams is the office a staff member works in, by their teams: Seoul for D2 Korea and its accountant.
func OfTeams(teams []string) string {
	if slices.Contains(teams, "d2kr") || slices.Contains(teams, "acc_kr") {
		return KR
	}
	return MN
}

// IsWorkingTime: whether the office is open at t (lunch and holidays are not).
func IsWorkingTime(ctx context.Context, q querier, office string, t time.Time) (bool, error) {
	o, err := Load(ctx, q, office)
	return o.IsWorking(t), err
}

// AddWorkingDays is t moved n working days of the office forward (n > 0) or back (n < 0), at the same time of day. The
// day of t itself is not counted.
func AddWorkingDays(ctx context.Context, q querier, office string, t time.Time, n int) (time.Time, error) {
	o, err := Load(ctx, q, office)
	return o.AddWorkingDays(t, n), err
}

// Location is the office's time zone.
func (o Office) Location() *time.Location { return o.loc }

// WorksOn: whether the office works on t's date there.
func (o Office) WorksOn(t time.Time) bool {
	t = t.In(o.loc)
	wd := int(t.Weekday())
	if wd == 0 {
		wd = 7
	}
	date := t.Format(time.DateOnly)
	return slices.Contains(o.Days, wd) && !slices.ContainsFunc(o.Holidays, func(h Holiday) bool { return h.Date == date })
}

// Hours is t's day at the office, in minutes after midnight; 0, 0 on a day off.
func (o Office) Hours(t time.Time) (open, closes int) {
	if !o.WorksOn(t) {
		return 0, 0
	}
	open, _ = minutes(o.Open)
	closes, _ = minutes(o.Close)
	return open, closes
}

// Lunch in minutes after midnight; 0, 0 when there is none.
func (o Office) Lunch() (from, to int) {
	if o.LunchFrom == "" {
		return 0, 0
	}
	from, _ = minutes(o.LunchFrom)
	to, _ = minutes(o.LunchTo)
	return from, to
}

// spans are the stretches the office works on t's date.
func (o Office) spans(t time.Time) [][2]time.Time {
	open, closes := o.Hours(t)
	if closes == 0 {
		return nil
	}
	t = t.In(o.loc)
	at := func(m int) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, m, 0, 0, o.loc) }
	if from, to := o.Lunch(); to > 0 {
		return [][2]time.Time{{at(open), at(from)}, {at(to), at(closes)}}
	}
	return [][2]time.Time{{at(open), at(closes)}}
}

// IsWorking: whether the office is open at t.
func (o Office) IsWorking(t time.Time) bool {
	return slices.ContainsFunc(o.spans(t), func(s [2]time.Time) bool { return !t.Before(s[0]) && t.Before(s[1]) })
}

// maxSpan: working time is counted day by day; nothing asks about more than this.
const maxSpan = 400

// Worked is how much working time passed between two moments, e.g. how long a customer has waited. Counting stops after
// about a year.
func (o Office) Worked(from, to time.Time) time.Duration {
	var sum time.Duration
	day := from.In(o.loc)
	day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, o.loc)
	for i := 0; i < maxSpan && day.Before(to); i, day = i+1, day.AddDate(0, 0, 1) {
		for _, s := range o.spans(day) {
			a, b := s[0], s[1]
			if a.Before(from) {
				a = from
			}
			if b.After(to) {
				b = to
			}
			if b.After(a) {
				sum += b.Sub(a)
			}
		}
	}
	return sum
}

// AddWorkingDays: see the function of the same name.
func (o Office) AddWorkingDays(t time.Time, n int) time.Time {
	t = t.In(o.loc)
	step := 1
	if n < 0 {
		step, n = -1, -n
	}
	for i := 0; n > 0 && i < 5000; i++ {
		t = t.AddDate(0, 0, step)
		if o.WorksOn(t) {
			n--
		}
	}
	return t
}
