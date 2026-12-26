// Package find matches what a person typed in the search box with names and titles, the way people type: in Cyrillic or
// Latin letters (Бат = Bat), with Ө for О and Ү for У, with the keyboard left in the wrong language (dgm = бат), with a
// letter wrong, the words in any order, or only their beginning. The dashboard has the same rules for what it searches
// itself (apps/admin/web/searchMatch.ts); testdata/cases.json is checked against both.
package find

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const (
	// Strong: a hit nobody would call a guess. When there is one, hits under Weak are left out (Keep).
	Strong = 0.8
	Weak   = 0.65

	layoutCost = 0.9 // the keyboard was in the other language
)

// The Mongolian Cyrillic keyboard, key by key beside the QWERTY one.
const (
	qwerty   = "qwertyuiop[]asdfghjkl;'zxcvbnm,./-="
	cyrillic = "фцужэнгшүзкъйыбөахролдпячёсмитьвюещ"
)

var toCyrillic, toLatin = func() (map[rune]rune, map[rune]rune) {
	a, b := map[rune]rune{}, map[rune]rune{}
	cyr := []rune(cyrillic)
	for i, q := range []rune(qwerty) {
		a[q], b[cyr[i]] = cyr[i], q
	}
	return a, b
}()

// letters: each Cyrillic letter as Mongolians write it in Latin ones. Ө and О, Ү and У are one letter here.
var letters = map[rune]string{'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "io", 'ж': "j", 'з': "z", 'и': "i", 'й': "i",
	'к': "k", 'л': "l", 'м': "m", 'н': "n", 'о': "o", 'ө': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ү': "u", 'ф': "f", 'х': "h",
	'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "sh", 'ъ': "", 'ы': "i", 'ь': "", 'э': "e", 'ю': "iu", 'я': "ia"}

// pairs: Latin letters that stand for one Cyrillic one, spelled as letters has it.
var pairs = map[string]string{"kh": "h", "tz": "ts", "zh": "j", "dj": "j", "ye": "e", "yo": "io", "yu": "iu", "ya": "ia", "ch": "ch", "ck": "k"}

var singles = map[rune]string{'y': "i", 'x': "h", 'w': "v", 'q': "k"}

// jamo: the consonants a Korean keyboard gives by themselves, as they stand at the start of a syllable.
var jamo = func() map[rune]rune {
	out := map[rune]rune{}
	for i, r := range []rune("ㄱㄲㄴㄷㄸㄹㅁㅂㅃㅅㅆㅇㅈㅉㅊㅋㅌㅍㅎ") {
		out[r] = 0x1100 + rune(i) //nolint:gosec // 19 letters
	}
	return out
}()

// Words: the words of a text in one spelling. A doubled letter counts once (Болормаа = Bolorma).
func Words(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' && r != '’' && !unicode.Is(unicode.Mn, r)
	}) {
		if f := fold(w); f != "" {
			out = append(out, f)
		}
	}
	return out
}

func fold(w string) string {
	rs := []rune(norm.NFC.String(w))
	b := make([]rune, 0, len(rs)+4)
	add := func(s string) {
		for _, r := range s {
			if n := len(b); n > 0 && b[n-1] == r && !unicode.IsDigit(r) {
				continue
			}
			b = append(b, r)
		}
	}
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if s, ok := letters[r]; ok {
			add(s)
			continue
		}
		if i+1 < len(rs) {
			if s, ok := pairs[string(rs[i:i+2])]; ok {
				add(s)
				i++
				continue
			}
		}
		s, single := singles[r]
		switch {
		case r == '\'' || r == '’':
		case single:
			add(s)
		case r == 'c' && i+1 < len(rs):
			add("ts") // Cend = Ценд
		case r >= 0xC0 && r < 0x250 || r >= 0xAC00 && r <= 0xD7A3: // é → e; 김 → its letters
			for _, x := range norm.NFD.String(string(r)) {
				if !unicode.Is(unicode.Mn, x) {
					add(string(x))
				}
			}
		case jamo[r] != 0:
			add(string(jamo[r]))
		default:
			add(string(r))
		}
	}
	return string(b)
}

// Query is what someone typed.
type Query struct{ ways []way }

type way struct {
	words []string
	cost  float64
}

// Parse reads what someone typed, also as if the keyboard had been in the other language.
func Parse(q string) Query {
	var out Query
	if w := Words(q); len(w) > 0 {
		out.ways = append(out.ways, way{words: w, cost: 1})
	}
	other := swapped(q)
	if w := Words(other); other != "" && len(w) > 0 {
		out.ways = append(out.ways, way{words: w, cost: layoutCost})
	}
	return out
}

func swapped(q string) string {
	q = strings.ToLower(norm.NFC.String(strings.TrimSpace(q)))
	table := toLatin
	if strings.ContainsFunc(q, func(r rune) bool { return r >= 'a' && r <= 'z' }) {
		if strings.ContainsFunc(q, func(r rune) bool { _, ok := letters[r]; return ok }) {
			return "" // typed in both: nothing to turn around
		}
		table = toCyrillic
	} else if !strings.ContainsFunc(q, func(r rune) bool { _, ok := letters[r]; return ok }) {
		return ""
	}
	return strings.Map(func(r rune) rune {
		if x, ok := table[r]; ok {
			return x
		}
		return r
	}, q)
}

// Empty: nothing to search by.
func (q Query) Empty() bool { return len(q.ways) == 0 }

// Field is one text a thing is found by.
type Field struct {
	words  []string
	joined string
	Weight float64
}

// Text makes a Field; weight 1 is the thing's own name.
func Text(s string, weight float64) Field {
	w := Words(s)
	return Field{words: w, joined: strings.Join(w, ""), Weight: weight}
}

// Score says how well the fields answer the query: 0 not at all, about 1 exactly. Every word typed must be found.
func (q Query) Score(fields ...Field) float64 {
	best := 0.0
	for _, w := range q.ways {
		best = max(best, w.score(fields)*w.cost)
	}
	return best
}

func (w way) score(fields []Field) float64 {
	sum := 0.0
	for _, x := range w.words {
		hit := 0.0
		for _, f := range fields {
			for _, y := range f.words {
				hit = max(hit, word(x, y, w.cost == 1)*f.Weight)
			}
		}
		if hit == 0 {
			sum = 0
			break
		}
		sum += hit
	}
	best := sum / float64(len(w.words))
	// Written together or apart: "batbold" and "Бат Болд", "мөнх эрдэнэ" and "Мөнхэрдэнэ"
	all := strings.Join(w.words, "")
	for _, f := range fields {
		if len(w.words)+len(f.words) < 3 {
			continue
		}
		switch {
		case all == f.joined:
			best = max(best, 0.98*f.Weight)
		case len(all) >= 4 && strings.HasPrefix(f.joined, all):
			best = max(best, 0.88*f.Weight)
		}
	}
	return best
}

// word compares one typed word with one of the text's.
func word(x, y string, typos bool) float64 {
	if x == y {
		return 1
	}
	if strings.HasPrefix(y, x) {
		return 0.85 + 0.1*float64(len(x))/float64(len(y))
	}
	if len(x) >= 3 && strings.Contains(y, x) {
		return 0.72
	}
	if !typos {
		return 0
	}
	return near(x, y)
}

// near: a word with a letter wrong, missing, doubled or swapped. О and У, which stand for Ө and Ү as people like, cost little.
func near(x, y string) float64 {
	a, b := []rune(x), []rune(y)
	limit := 0.3
	switch {
	case len(a) < 3:
		return 0
	case len(a) >= 7:
		limit = 2
	case len(a) >= 4:
		limit = 1
	}
	if a[0] >= '0' && a[0] <= '9' || len(b) < len(a)-int(limit) {
		return 0
	}
	if len(a) < 6 && swapCost(a[0], b[0]) > 0.3 {
		return 0
	}
	if len(b) > len(a)+int(limit) {
		b = b[:len(a)+int(limit)] // the rest hasn't been typed yet
	}
	rows := [3][]float64{make([]float64, len(b)+1), make([]float64, len(b)+1), make([]float64, len(b)+1)}
	for j := range rows[0] {
		rows[0][j] = float64(j)
	}
	prev2, prev, cur := rows[2], rows[0], rows[1]
	for i := 1; i <= len(a); i++ {
		cur[0] = float64(i)
		low := cur[0]
		for j := 1; j <= len(b); j++ {
			c := min(prev[j]+1, cur[j-1]+1, prev[j-1]+swapCost(a[i-1], b[j-1]))
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				c = min(c, prev2[j-2]+1)
			}
			cur[j] = c
			low = min(low, c)
		}
		if low > limit {
			return 0
		}
		prev2, prev, cur = prev, cur, prev2
	}
	dist := prev[len(b)]
	for j := len(b) - 1; j > 0; j-- {
		dist = min(dist, prev[j]) // the beginning of the word is enough
	}
	if dist > limit {
		return 0
	}
	return 0.9 - 0.3*dist
}

func swapCost(a, b rune) float64 {
	switch {
	case a == b:
		return 0
	case a == 'o' && b == 'u', a == 'u' && b == 'o':
		return 0.25
	}
	return 1
}

// Keep says whether a hit is worth showing beside the best one found.
func Keep(score, best float64) bool { return score > 0 && (best < Strong || score >= Weak) }

// Best sorts what was found, the best hit and then the newest first, leaves out the guesses when something better was
// found, and cuts the list at limit; more says that it did.
func Best[T any](list []T, by func(T) (float64, time.Time), limit int) (kept []T, more bool) {
	best := 0.0
	for _, x := range list {
		s, _ := by(x)
		best = max(best, s)
	}
	kept = []T{}
	for _, x := range list {
		if s, _ := by(x); Keep(s, best) {
			kept = append(kept, x)
		}
	}
	slices.SortStableFunc(kept, func(a, b T) int {
		sa, ta := by(a)
		sb, tb := by(b)
		return cmp.Or(cmp.Compare(sb, sa), tb.Compare(ta))
	})
	if len(kept) > limit {
		return kept[:limit], true
	}
	return kept, false
}
