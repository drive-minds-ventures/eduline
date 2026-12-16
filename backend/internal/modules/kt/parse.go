package kt

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

/* ───────────── Amounts ───────────── */

// parseAmount reads a bill amount in whole won: 45000, 45,000, ₩45,000, 45,000원, KRW 45 000, -5,000, (5,000).
// ok is false for anything else: decimals (won has none, so it's a wrong column or a typo), text, empty.
func parseAmount(s string) (n int64, ok bool) {
	s = strings.TrimSpace(s)
	neg := false
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		neg, s = true, s[1:len(s)-1]
	}
	s = strings.TrimSpace(s)
	for _, cut := range []string{"₩", "￦", "KRW", "krw", "원", "won", "WON", "вон"} {
		s = strings.ReplaceAll(s, cut, "")
	}
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "-") || strings.HasPrefix(s, "−") {
		neg = !neg
		s = strings.TrimLeft(s, "-−")
	}
	var b strings.Builder
	for i, r := range s {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ',' || r == ' ' || r == ' ' || r == ' ' || r == '\'':
			// thousands separators
		case r == '.':
			// 45000.00 is still whole won; 45000.5 is not
			rest := s[i+1:]
			if strings.Trim(rest, "0") != "" {
				return 0, false
			}
			goto done
		default:
			return 0, false
		}
	}
done:
	if b.Len() == 0 || b.Len() > 12 {
		return 0, false
	}
	n, err := strconv.ParseInt(b.String(), 10, 64)
	if err != nil {
		return 0, false
	}
	if neg {
		n = -n
	}
	return n, true
}

/* ───────────── Dates ───────────── */

var (
	ymdRE   = regexp.MustCompile(`^(\d{4})\s*[-./년]\s*(\d{1,2})\s*[-./월]\s*(\d{1,2})\s*[.일]?`)
	ymdFlat = regexp.MustCompile(`^(\d{4})(\d{2})(\d{2})$`)
	mdRE    = regexp.MustCompile(`^(\d{1,2})\s*[-./월]\s*(\d{1,2})\s*[.일]?$`)
)

// parseDueDate reads a due date as KT's sheet may write it: a date cell (an Excel day number), 2026-12-25,
// 2026.12.25, 2026. 12. 25., 2026/12/25, 2026년 12월 25일, 20261225, or a month and day (12/25, 12.25, 12월 25일),
// which takes its year from the bill month (a January date on a December sheet is next year's).
func parseDueDate(s string, billMonth time.Time) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	if n, err := strconv.Atoi(s); err == nil {
		if m := ymdFlat.FindStringSubmatch(s); m != nil {
			return ymd(m[1], m[2], m[3])
		}
		// An Excel date: days since 1899-12-30. 20000 is 1954, 80000 is 2119; anything else isn't a date.
		if n >= 20000 && n <= 80000 {
			return time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, n), true
		}
		return time.Time{}, false
	}
	if m := ymdRE.FindStringSubmatch(s); m != nil {
		return ymd(m[1], m[2], m[3])
	}
	if m := mdRE.FindStringSubmatch(s); m != nil {
		mo, _ := strconv.Atoi(m[1])
		y := billMonth.Year()
		if mo < int(billMonth.Month()) {
			y++
		}
		return ymd(strconv.Itoa(y), m[1], m[2])
	}
	return time.Time{}, false
}

func ymd(ys, ms, ds string) (time.Time, bool) {
	y, _ := strconv.Atoi(ys)
	m, _ := strconv.Atoi(ms)
	d, _ := strconv.Atoi(ds)
	if y < 2000 || y > 2100 || m < 1 || m > 12 || d < 1 || d > 31 {
		return time.Time{}, false
	}
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	if t.Day() != d { // 31 February
		return time.Time{}, false
	}
	return t, true
}

/* ───────────── Names ───────────── */

// cyrLat: Mongolian Cyrillic to the Latin letters passports use, so "Батбаяр" on the app matches "BATBAYAR" on
// KT's sheet. Rough on purpose: a name that doesn't match only adds a warning for the KT agent to look at.
var cyrLat = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "yo", 'ж': "j", 'з': "z", 'и': "i", 'й': "i",
	'к': "k", 'л': "l", 'м': "m", 'н': "n", 'о': "o", 'ө': "u", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u",
	'ү': "u", 'ф': "f", 'х': "kh", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "sh", 'ъ': "", 'ы': "i", 'ь': "i", 'э': "e",
	'ю': "yu", 'я': "ya",
}

// nameKey lowercases, transliterates Cyrillic and keeps letters only, folding the spellings passports vary on.
func nameKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if l, ok := cyrLat[r]; ok {
			b.WriteString(l)
			continue
		}
		if unicode.IsLetter(r) {
			b.WriteRune(r)
		}
	}
	k := b.String()
	for _, f := range [][2]string{{"kh", "h"}, {"ts", "c"}, {"yo", "e"}, {"yu", "u"}, {"ya", "a"}, {"ii", "i"}, {"y", "i"}, {"o", "u"}, {"e", "a"}} {
		k = strings.ReplaceAll(k, f[0], f[1])
	}
	return k
}

// namesAgree: the sheet's name shares a word of 3+ letters with the student's first or last name. An empty name
// on either side agrees (nothing to compare), and so does Korean script, which the app doesn't hold.
func namesAgree(sheetName, first, last string) bool {
	if strings.TrimSpace(sheetName) == "" || strings.TrimSpace(first+last) == "" {
		return true
	}
	for _, r := range sheetName {
		if unicode.Is(unicode.Hangul, r) {
			return true
		}
	}
	words := strings.FieldsFunc(sheetName, func(r rune) bool { return !unicode.IsLetter(r) })
	app := []string{}
	for _, w := range strings.FieldsFunc(first+" "+last, func(r rune) bool { return !unicode.IsLetter(r) }) {
		if k := nameKey(w); len(k) >= 3 {
			app = append(app, k)
		}
	}
	if len(app) == 0 {
		return true
	}
	for _, w := range words {
		k := nameKey(w)
		if len(k) < 3 {
			continue
		}
		for _, a := range app {
			if k == a || strings.HasPrefix(k, a) || strings.HasPrefix(a, k) {
				return true
			}
		}
	}
	return false
}
