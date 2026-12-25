// Package alerts says when a phone alert may go out: urgent kinds at any time, the rest in the working hours of the
// person's office (Settings → Rules, "Messages to students"). notifications.sendJob asks it for every alert, so no
// sender has to think of the hours. A sender only says more about an alert when its source and route don't (With).
package alerts

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
)

// Kinds of alert, in the order the settings page shows them.
const (
	Chat         = "chat"         // a message in the chat
	Consultant   = "consultant"   // "your consultant would like to talk with you"
	Meeting      = "meeting"      // a meeting booked, moved, cancelled
	Contract     = "contract"     // a signature is needed
	Payment      = "payment"      // an invoice, a payment settled
	KT           = "kt"           // a KT bill or request (kt has its own reminder hour)
	Journey      = "journey"      // the application moved on
	School       = "school"       // universities chosen or suggested, papers asked for
	Training     = "training"     // classes and exams
	Reminder     = "reminder"     // payments and key dates coming up
	News         = "news"         // a post
	Announcement = "announcement" // what staff send to many
	Other        = "other"
)

var Kinds = []string{Chat, Consultant, Meeting, Contract, Payment, KT, Journey, School, Training, Reminder, News, Announcement, Other}

// Record is the stage of a Bitrix24 record an alert tells about.
type Record struct {
	ET    int    `json:"et"`
	ID    int64  `json:"id"` // Bitrix24's id, as in app.bitrix_stages
	Stage string `json:"stage"`
}

// Meta is what a sender says about an alert beyond its words.
type Meta struct {
	Kind string
	// About: once the record is at another stage the waiting alert is dropped; that move has its own.
	About *Record
	// Expires: not sent after this.
	Expires *time.Time
}

const metaKey = "\x00alert" // never leaves the server: Take removes it before the row is written

// With adds m to an alert's data. The data map given is not changed.
func With(data map[string]any, m Meta) map[string]any {
	out := maps.Clone(data)
	if out == nil {
		out = map[string]any{}
	}
	out[metaKey] = m
	return out
}

// Take splits data into what the phone gets and what With added.
func Take(data map[string]any) (map[string]any, Meta) {
	out := maps.Clone(data)
	if out == nil {
		out = map[string]any{}
	}
	m, _ := out[metaKey].(Meta)
	delete(out, metaKey)
	return out, m
}

// KindOf is the kind of an alert whose sender named none, by who sent it and the screen it opens.
func KindOf(source string, data map[string]any) string {
	route, _ := data["route"].(string)
	if source == "chat" {
		return Chat
	}
	if data["announcementId"] != nil {
		return Announcement
	}
	for _, x := range []struct{ prefix, kind string }{
		{"/news", News}, {"/chat", Consultant}, {"/meetings", Meeting}, {"/contract", Contract}, {"/guardian/contract", Contract},
		{"/payments", Payment}, {"/partners/kt", KT}, {"/training", Training}, {"/my-schools", School}, {"/documents", School}, {"/journey", Journey},
	} {
		if strings.HasPrefix(route, x.prefix) {
			return x.kind
		}
	}
	return Other
}

// OfficeHours is one office's working week, on its own clock.
type OfficeHours struct {
	Days []int  `json:"days"` // 1 Monday … 7 Sunday
	From string `json:"from"` // "09:00"
	To   string `json:"to"`   // "18:00", up to "24:00"
}

// Hours of the two offices: MN for students who apply from Mongolia, KR for those who apply from Korea.
type Hours struct {
	MN OfficeHours `json:"mn"`
	KR OfficeHours `json:"kr"`
}

var (
	zoneMN = time.FixedZone("ULAT", 8*3600)
	zoneKR = time.FixedZone("KST", 9*3600)
)

func minutes(s string) (int, bool) {
	var h, m int
	if len(s) != 5 || s[2] != ':' {
		return 0, false
	}
	if _, err := fmt.Sscanf(s, "%02d:%02d", &h, &m); err != nil || h < 0 || h > 24 || m < 0 || m > 59 || h == 24 && m > 0 {
		return 0, false
	}
	return h*60 + m, true
}

func (o OfficeHours) check() error {
	from, ok1 := minutes(o.From)
	to, ok2 := minutes(o.To)
	switch {
	case !ok1 || !ok2:
		return errors.New("Цагаа 09:00 гэсэн хэлбэрээр оруулна уу.") //nolint:staticcheck // shown to the person as it is
	case from >= to:
		return errors.New("Дуусах цаг эхлэх цагаас хойш байна.") //nolint:staticcheck // shown to the person as it is
	case len(o.Days) == 0 || slices.ContainsFunc(o.Days, func(d int) bool { return d < 1 || d > 7 }):
		return errors.New("Дор хаяж нэг ажлын өдөр сонгоно уу.") //nolint:staticcheck // shown to the person as it is
	}
	return nil
}

var week = OfficeHours{Days: []int{1, 2, 3, 4, 5}, From: "09:00", To: "18:00"}

// HoursSetting: when alerts that can wait go out.
var HoursSetting = orgset.Table(orgset.Def{Key: "messages.hours", Group: "messages",
	Label: orgset.Text{MN: "Яаралтай бус мэдэгдэл явуулах цаг", EN: "Hours for alerts that can wait", KO: "급하지 않은 알림 발송 시간"},
	Hint: orgset.Text{MN: "Энэ цагаас гадуур гарсан яаралтай бус мэдэгдэл дараагийн ажлын цаг эхлэхэд очно.",
		EN: "An alert that can wait and comes up outside these hours goes out when the office next opens.",
		KO: "이 시간 외에 생긴 급하지 않은 알림은 다음 근무 시작 시간에 발송됩니다."}},
	"alertHours", Hours{MN: week, KR: week}, func(h Hours) error {
		if err := h.MN.check(); err != nil {
			return err
		}
		return h.KR.check()
	})

// UrgentSetting: the kinds that go out at any time.
var UrgentSetting = orgset.Table(orgset.Def{Key: "messages.urgent", Group: "messages",
	Label: orgset.Text{MN: "Хэзээ ч очих яаралтай мэдэгдэл", EN: "Urgent alerts, sent at any time", KO: "언제든 발송하는 긴급 알림"},
	Hint: orgset.Text{MN: "Сонгосон нь шөнө ч шууд очно. Бусад нь ажлын цагт очно.",
		EN: "The ones picked go out at once, also at night. The rest go out in working hours.",
		KO: "선택한 알림은 밤에도 바로 발송되고, 나머지는 근무 시간에 발송됩니다."}},
	"alertKinds", []string{Chat, Consultant, Meeting, Contract, Payment, KT}, func(l []string) error {
		for i, k := range l {
			if !slices.Contains(Kinds, k) || slices.Contains(l[:i], k) {
				return errors.New("Мэдэгдлийн төрөл буруу байна.") //nolint:staticcheck // shown to the person as it is
			}
		}
		return nil
	})

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Rules are the settings as they are now, read once for a batch of alerts.
type Rules struct {
	Hours  Hours
	Urgent []string
}

func Load(ctx context.Context, q querier) (Rules, error) {
	h, err := HoursSetting.Get(ctx, q)
	if err != nil {
		return Rules{}, err
	}
	u, err := UrgentSetting.Get(ctx, q)
	return Rules{Hours: h, Urgent: u}, err
}

// SendAt is when an alert of that kind may go to a person of that office ("kr" or "mn"): now, or the next opening.
func (r Rules) SendAt(kind, office string, now time.Time) time.Time {
	if slices.Contains(r.Urgent, kind) {
		return now
	}
	return r.NextOpen(office, now)
}

// NextOpen is now while the office is open, else its next opening.
func (r Rules) NextOpen(office string, now time.Time) time.Time {
	o, zone := r.Hours.MN, zoneMN
	if office == "kr" {
		o, zone = r.Hours.KR, zoneKR
	}
	from, _ := minutes(o.From)
	to, _ := minutes(o.To)
	t := now.In(zone)
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, zone)
	for range 8 {
		wd := int(day.Weekday())
		if wd == 0 {
			wd = 7
		}
		if slices.Contains(o.Days, wd) {
			opens, closes := day.Add(time.Duration(from)*time.Minute), day.Add(time.Duration(to)*time.Minute)
			if t.Before(opens) {
				return opens
			}
			if t.Before(closes) {
				return now
			}
		}
		day = day.AddDate(0, 0, 1)
	}
	return now
}

// Today is the calendar day at the office.
func Today(office string, now time.Time) time.Time {
	zone := zoneMN
	if office == "kr" {
		zone = zoneKR
	}
	t := now.In(zone)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, zone)
}

// Working: the office works on that calendar day.
func (r Rules) Working(office string, day time.Time) bool {
	o := r.Hours.MN
	if office == "kr" {
		o = r.Hours.KR
	}
	wd := int(day.Weekday())
	if wd == 0 {
		wd = 7
	}
	return slices.Contains(o.Days, wd)
}

// RemindOn is the day to remind someone of a date: before days ahead, or the last working day before that.
func (r Rules) RemindOn(office string, date time.Time, before int) time.Time {
	day := date.AddDate(0, 0, -before)
	for range 7 {
		if r.Working(office, day) {
			return day
		}
		day = day.AddDate(0, 0, -1)
	}
	return date.AddDate(0, 0, -before)
}
