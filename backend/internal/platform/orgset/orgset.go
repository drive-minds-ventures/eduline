// Package orgset holds what the company decides itself and changes in the dashboard (Settings → Rules) instead of in
// the code: amounts, days, percentages, switches, short lists. The package that uses a setting declares it once, with
// its default and the words the dashboard shows, and reads it where the old constant was:
//
//	var freeSchoolStep = orgset.Number(orgset.Def{Key: "fees.kr.free_step", Group: "fees", Unit: "KRW", …}, 50000)
//	step, err := freeSchoolStep.Get(ctx, tx)
//
// A key nobody changed has no row in app.org_settings and goes by the default. A stored value that no longer passes the
// check goes by the default too, so an old row can't stop anyone's work.
package orgset

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// Text is one label in the dashboard's languages. KO may be empty: the dashboard then shows EN.
type Text struct {
	MN string `json:"mn"`
	EN string `json:"en"`
	KO string `json:"ko,omitempty"`
}

// Option is one choice of a Choice setting.
type Option struct {
	ID    string `json:"id"`
	Label Text   `json:"label"`
}

// Def describes a setting. Key is "<group>.<…>" and never changes once released: rows are stored by it.
type Def struct {
	Key   string
	Group string // one of Groups
	Label Text
	Hint  Text   // what follows from it, in one sentence
	Unit  string // "KRW", "MNT", "%", "days", "hours", "minutes" or ""
	Min   float64
	Max   float64 // 0 = no limit
	// Managers: a manager of a consultant team or a director may change it too, not only admins. With Team set, only
	// that team's managers.
	Managers bool
	Team     string
	Options  []Option // Choice

	kind  string
	def   json.RawMessage
	check func(json.RawMessage) error
}

func (d *Def) Kind() string             { return d.kind }
func (d *Def) Default() json.RawMessage { return d.def }

// Check refuses a value the code couldn't go by. The message is shown to the person.
func (d *Def) Check(v json.RawMessage) error { return d.check(v) }

// Group is a card on the page.
type Group struct {
	ID    string `json:"id"`
	Label Text   `json:"label"`
}

// Groups in the order the page shows them.
var Groups = []Group{
	{"fees", Text{MN: "Үнэ, хөнгөлөлт", EN: "Prices and discounts", KO: "요금 및 할인"}},
	{"refunds", Text{MN: "Буцаалт", EN: "Refunds", KO: "환불"}},
	{"bonus", Text{MN: "Бонус, цалин", EN: "Bonus and pay", KO: "보너스 및 급여"}},
	{"times", Text{MN: "Хугацаа, анхааруулга", EN: "Days and warnings", KO: "기간 및 알림"}},
	{"office", Text{MN: "Ажлын цаг, уулзалт", EN: "Office hours and meetings", KO: "근무 시간 및 상담"}},
	{"messages", Text{MN: "Сурагчид очих мэдэгдэл", EN: "Messages to students", KO: "학생 알림"}},
	{"privacy", Text{MN: "Хувийн мэдээлэл", EN: "Personal data", KO: "개인정보"}},
	{"access", Text{MN: "Эрх", EN: "Access", KO: "권한"}},
	{"customers", Text{MN: "Харилцагчийн төв", EN: "Customer centre", KO: "고객 센터"}},
}

var all []*Def

// All are the declared settings, by group and then in the order they were declared.
func All() []*Def {
	out := slices.Clone(all)
	at := func(d *Def) int { return slices.IndexFunc(Groups, func(g Group) bool { return g.ID == d.Group }) }
	slices.SortStableFunc(out, func(a, b *Def) int { return at(a) - at(b) })
	return out
}

// Find is the setting of that key, nil when there is none.
func Find(key string) *Def {
	for _, d := range all {
		if d.Key == key {
			return d
		}
	}
	return nil
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Setting is a declared setting whose value is a T.
type Setting[T any] struct {
	*Def
	fallback T
}

// Get is the value to go by now.
func (s Setting[T]) Get(ctx context.Context, q querier) (T, error) {
	var raw json.RawMessage
	err := q.QueryRow(ctx, `select value from app.org_settings where key = $1`, s.Key).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return s.fallback, nil
	}
	if err != nil {
		return s.fallback, err
	}
	var v T
	if err := s.check(raw); err == nil {
		if err = json.Unmarshal(raw, &v); err == nil {
			return v, nil
		}
	}
	slog.Warn("orgset: a stored value is not valid, going by the default", "key", s.Key)
	return s.fallback, nil
}

func register[T any](d Def, kind string, fallback T, check func(T) error) Setting[T] {
	d.kind = kind
	raw, err := json.Marshal(fallback)
	if err != nil {
		panic(fmt.Sprintf("orgset %s: %v", d.Key, err))
	}
	d.def = raw
	d.check = func(v json.RawMessage) error {
		var x T
		dec := json.NewDecoder(bytes.NewReader(v))
		dec.DisallowUnknownFields()
		if len(bytes.TrimSpace(v)) == 0 || bytes.Equal(bytes.TrimSpace(v), []byte("null")) || dec.Decode(&x) != nil {
			return errors.New("Утга буруу байна.") //nolint:staticcheck // shown to the person as it is
		}
		return check(x)
	}
	switch {
	case Find(d.Key) != nil:
		panic("orgset: declared twice: " + d.Key)
	case !slices.ContainsFunc(Groups, func(g Group) bool { return g.ID == d.Group }):
		panic("orgset: no such group: " + d.Group)
	case d.Label.MN == "" || d.Label.EN == "":
		panic("orgset: no label: " + d.Key)
	}
	if err := d.check(raw); err != nil {
		panic(fmt.Sprintf("orgset %s: the default is refused: %v", d.Key, err))
	}
	all = append(all, &d)
	return Setting[T]{Def: &d, fallback: fallback}
}

// Number is an amount, a number of days, a percentage.
func Number(d Def, fallback float64) Setting[float64] {
	return register(d, "number", fallback, func(v float64) error {
		if math.IsNaN(v) || v < d.Min || (d.Max > 0 && v > d.Max) {
			if d.Max > 0 {
				return fmt.Errorf("%v-аас %v хүртэл тоо оруулна уу.", d.Min, d.Max) //nolint:staticcheck // shown to the person as it is
			}
			return fmt.Errorf("%v-аас багагүй тоо оруулна уу.", d.Min) //nolint:staticcheck // shown to the person as it is
		}
		return nil
	})
}

// Switch is on or off.
func Switch(d Def, fallback bool) Setting[bool] {
	return register(d, "switch", fallback, func(bool) error { return nil })
}

// Words is a short text.
func Words(d Def, fallback string) Setting[string] {
	return register(d, "text", fallback, func(v string) error {
		if strings.TrimSpace(v) == "" || utf8.RuneCountInString(v) > 2000 {
			return errors.New("Бичвэр хоосон эсвэл хэт урт байна.") //nolint:staticcheck // shown to the person as it is
		}
		return nil
	})
}

// Choice is one of d.Options.
func Choice(d Def, fallback string) Setting[string] {
	return register(d, "choice", fallback, func(v string) error {
		if !slices.ContainsFunc(d.Options, func(o Option) bool { return o.ID == v }) {
			return errors.New("Сонголтоос сонгоно уу.") //nolint:staticcheck // shown to the person as it is
		}
		return nil
	})
}

// Table is anything with a shape of its own (rows of refunds, office hours). kind names the editor the dashboard has
// for it (web/rules/editors.tsx).
func Table[T any](d Def, kind string, fallback T, check func(T) error) Setting[T] {
	return register(d, kind, fallback, check)
}
