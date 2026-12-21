package kt

import (
	"strings"
	"unicode"
)

// NormalizePhone turns a Korean mobile number as people write it into +8210XXXXXXXX, or "" when it isn't one.
// Accepted: 010-1234-5678, 01012345678, 010 1234 5678, (010)1234.5678, +82 10 1234 5678, +82-010-1234-5678,
// 821012345678, 8201012345678, 1012345678. Excel can drop the leading 0 of a number typed as a number, which is
// why 10XXXXXXXX counts too. Full-width digits (from a Korean keyboard) are read as digits.
func NormalizePhone(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		switch {
		case r >= '０' && r <= '９':
			b.WriteRune('0' + (r - '０'))
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && b.Len() == 0:
			// a leading plus only says "country code follows"; the digits decide
		case unicode.IsSpace(r), strings.ContainsRune("-.()/_‐‑‒–—−", r):
		default:
			return "" // letters, extensions, two numbers in one cell: not one number
		}
	}
	d := b.String()
	switch {
	case strings.HasPrefix(d, "8210") && len(d) == 12:
		d = d[2:]
	case strings.HasPrefix(d, "82010") && len(d) == 13:
		d = d[3:]
	case strings.HasPrefix(d, "10") && len(d) == 10:
	case strings.HasPrefix(d, "010") && len(d) == 11:
		d = d[1:]
	default:
		return ""
	}
	return "+82" + d
}

// LocalPhone shows +821012345678 as 010-1234-5678, the way KT's staff and students write it.
func LocalPhone(n string) string {
	if !strings.HasPrefix(n, "+8210") || len(n) != 13 {
		return n
	}
	d := "0" + n[3:]
	return d[:3] + "-" + d[3:7] + "-" + d[7:]
}
