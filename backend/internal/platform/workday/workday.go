// Package workday counts working days: Monday to Friday. There is no table of public holidays yet; when there is one,
// this is the place to skip them.
package workday

import "time"

// Is: people work that day.
func Is(t time.Time) bool { return t.Weekday() != time.Saturday && t.Weekday() != time.Sunday }

// Add adds working days (Bitrix24's workdateadd without the portal's holidays).
func Add(t time.Time, days int) time.Time {
	step := 1
	if days < 0 {
		step, days = -1, -days
	}
	for days > 0 {
		if t = t.AddDate(0, 0, step); Is(t) {
			days--
		}
	}
	return t
}
