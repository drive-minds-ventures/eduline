// Package alerts says when a phone alert may go out: urgent kinds at any time, the rest in the working hours of the
// person's office (Settings → Rules, "Office hours"). notifications.sendJob asks it for every alert, so no
// sender has to think of the hours. A sender only says more about an alert when its source and route don't (With).
package alerts

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/workhours"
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

// UrgentSetting: the kinds that go out at any time.
var UrgentSetting = orgset.Table(orgset.Def{Key: "messages.urgent", Group: "messages",
	Label: orgset.Text{MN: "Хэзээ ч очих яаралтай мэдэгдэл", EN: "Urgent alerts, sent at any time", KO: "언제든 발송하는 긴급 알림"},
	Hint: orgset.Text{MN: "Сонгосон нь шөнө ч шууд очно. Бусад нь оффисын ажлын цагт очно.",
		EN: "The ones picked go out at once, also at night. The rest go out in the office's hours.",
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
	MN, KR workhours.Office // office.hours, the one table of working hours
	Urgent []string
}

func Load(ctx context.Context, q querier) (Rules, error) {
	mn, err := workhours.Load(ctx, q, workhours.MN)
	if err != nil {
		return Rules{}, err
	}
	kr, err := workhours.Load(ctx, q, workhours.KR)
	if err != nil {
		return Rules{}, err
	}
	u, err := UrgentSetting.Get(ctx, q)
	return Rules{MN: mn, KR: kr, Urgent: u}, err
}

func (r Rules) office(name string) workhours.Office {
	if name == workhours.KR {
		return r.KR
	}
	return r.MN
}

// SendAt is when an alert of that kind may go to a person of that office ("kr" or "mn"): now, or the next opening.
func (r Rules) SendAt(kind, office string, now time.Time) time.Time {
	if slices.Contains(r.Urgent, kind) {
		return now
	}
	return r.NextOpen(office, now)
}

// NextOpen is now while the office is open (its lunch hour counts as open here), else its next opening.
func (r Rules) NextOpen(office string, now time.Time) time.Time {
	o := r.office(office)
	t := now.In(o.Location())
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	for range 30 { // longer than any holiday
		if from, to := o.Hours(day); to > 0 {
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
func (r Rules) Today(office string, now time.Time) time.Time {
	t := now.In(r.office(office).Location())
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// RemindOn is the day to remind someone of a date: before days ahead, or the last working day before that.
func (r Rules) RemindOn(office string, date time.Time, before int) time.Time {
	day := date.AddDate(0, 0, -before)
	for range 14 {
		if r.office(office).WorksOn(day) {
			return day
		}
		day = day.AddDate(0, 0, -1)
	}
	return date.AddDate(0, 0, -before)
}
