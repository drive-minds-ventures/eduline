// Package workday counts working days the way Bitrix24's robots do: Monday to Friday, without the holidays. Deadlines of
// ours go by an office's own calendar instead: platform/workhours.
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
