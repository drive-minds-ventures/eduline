package documents

import (
	"strings"
	"time"
)

// Cross-check TD3 lines when present. No MRZ values leave the worker.
// ICAO Doc 9303 part 4, lower machine-readable line.
func validMRZ(lines []scanLine, expiry time.Time) bool {
	seen := false
	for i, l := range lines {
		first := strings.ToUpper(strings.Join(strings.Fields(l.text), ""))
		if !strings.HasPrefix(first, "P<") {
			continue
		}
		if seen || len(first) != 44 || l.uncertain || i+1 >= len(lines) || lines[i+1].uncertain {
			return false
		}
		seen = true
		s := strings.ToUpper(strings.Join(strings.Fields(lines[i+1].text), ""))
		if len(s) != 44 || s[21:27] != expiry.Format("060102") {
			return false
		}
		if !mrzCheck(s[:9], s[9]) || !mrzCheck(s[13:19], s[19]) || !mrzCheck(s[21:27], s[27]) || !mrzCheck(s[:10]+s[13:20]+s[21:43], s[43]) {
			return false
		}
		if s[42] == '<' {
			if strings.Trim(s[28:42], "<") != "" {
				return false
			}
		} else if !mrzCheck(s[28:42], s[42]) {
			return false
		}
	}
	return true
}

func mrzCheck(field string, digit byte) bool {
	sum := 0
	for i, c := range field {
		v := 0
		switch {
		case c == '<':
		case c >= '0' && c <= '9':
			v = int(c - '0')
		case c >= 'A' && c <= 'Z':
			v = int(c-'A') + 10
		default:
			return false
		}
		sum += v * [3]int{7, 3, 1}[i%3]
	}
	return int(digit)-'0' == sum%10
}
