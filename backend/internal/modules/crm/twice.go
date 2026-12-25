package crm

// A student may apply to one university twice in an intake: two rounds, or two majors (the owner, Dec 2026). In
// Bitrix24 the two are different choices (1st … 5th school) of the same student, or the same choice with another
// major. Both the University lists and the student's own page show them apart; the items later pipelines copy from an
// application stay with the one they came from.

import (
	"slices"
	"strings"
)

// applying is what tells one application to a school from another: its choice (1–5, 0 = none) and its major there.
type applying struct {
	slot  int
	major string
}

func (a applying) same(b applying) bool {
	return (a.slot == b.slot || a.slot == 0 || b.slot == 0) && (a.major == b.major || a.major == "" || b.major == "")
}

// spaMajors: the major for each of the five choices.
var spaMajors = map[int][5]string{
	spD2MN: f1046Majors,
	spD2KR: {"UF_CRM_13_1789723148", "UF_CRM_13_1789723156", "UF_CRM_13_1789723165", "UF_CRM_13_1789723175", "UF_CRM_13_1789723186"},
}

var spaChoices = map[int][5]string{spD2MN: f1046Choice, spD2KR: f1050Choices}

// applyingOf reads an item: its first filled school field, and the major that goes with it.
func applyingOf(et int, it item) (applying, string) {
	majors := spaMajors[et]
	for n, code := range spaChoices[et] {
		if v := first(it[code]); !isEmpty(v, "") && jsString(v) != "0" {
			raw := strings.TrimSpace(jsString(it[majors[n]]))
			return applying{n + 1, uniWord(raw)}, raw
		}
	}
	return applying{}, ""
}

// splitTwice splits the items of one student, school and intake into applications. lead: the item an application
// starts with (the first pipeline's); won: its stage says it went on. One or no lead is one application, as always.
func splitTwice[T any](items []T, of func(T) applying, lead, won func(T) bool) [][]T {
	type group struct {
		a     applying
		won   bool
		items []T
	}
	var groups []*group
	for _, it := range items {
		if !lead(it) {
			continue
		}
		a := of(it)
		n := slices.IndexFunc(groups, func(g *group) bool { return g.a.same(a) })
		if n < 0 {
			groups = append(groups, &group{a: a})
			n = len(groups) - 1
		}
		g := groups[n]
		if g.a.slot == 0 {
			g.a.slot = a.slot
		}
		if g.a.major == "" {
			g.a.major = a.major
		}
		g.won = g.won || won(it)
	}
	if len(groups) < 2 {
		return [][]T{items}
	}
	for _, it := range items {
		a, best, score := of(it), 0, -1
		for n, g := range groups {
			s := 0
			if g.a.same(a) {
				s += 4
				if a.slot != 0 && a.slot == g.a.slot {
					s += 2
				}
			}
			if !lead(it) && g.won { // a later pipeline's item comes from the one that went on
				s++
			}
			if s > score {
				best, score = n, s
			}
		}
		groups[best].items = append(groups[best].items, it)
	}
	out := make([][]T, len(groups))
	for n, g := range groups {
		out[n] = g.items
	}
	return out
}
