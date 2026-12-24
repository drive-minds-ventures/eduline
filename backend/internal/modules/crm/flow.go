package crm

// The D2 Korea student card's actions: what the dashboard keeps beside Bitrix24 (exam step,
// material ticks, admissions details, university settings), and the moves that need more than a plain stage change:
// going ahead before the fee is paid, confirming the fee, "contact later" and Revive, and the "plans changed"
// actions that move a student's university items together (cancel the contract, swap schools, apply again, turn
// down every offer). Spec: /mnt/project-files/kr-student-journey.md §4 and §6. Bitrix24's robots do the rest.
//
// flow_extras.go   what the dashboard keeps beside Bitrix24 (exam step, admissions details)
// flow_prefs.go    per university: step order and extra materials
// flow_fee.go      going ahead before the fee is paid, confirming the fee
// flow_later.go    contact later and Revive
// flow_plans.go    when plans change: cancel, swap, apply again, decline offers, choose

import (
	"regexp"
	"strings"
	"time"
)

var (
	itemKeys = []string{"exam", "materials", "admissions"} // on a university item (1050)
	dealKeys = []string{"later"}                           // on a deal
	dateRe   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	matIDRe  = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,40}$`)
	notIDRe  = regexp.MustCompile(`[^a-zA-Z0-9_-]`)
	// paidEmailBP: the Bitrix24 business process that sends the "payment confirmed" e-mail, found by name.
	paidEmailBP = regexp.MustCompile(`(?i)хураамж\s+баталгаажсан`)
	otherWordRe = regexp.MustCompile(`(?i)(^|[\s/(])бусад`)
)

func krDealStage(key string) string { s, _ := rules.KR.Deal[key].(string); return s }
func krCat() int                    { f, _ := rules.KR.Deal["CAT"].(float64); return int(f) }
func itemStage(key string) string   { return rules.KR.Item[key] }
func spa() int                      { return rules.KR.SPA["ET"] }

// today is the calendar day in Seoul, where the D2 Korea deals these actions change are worked on. (The UTC day is
// still yesterday there until 09:00.)
func today() string { return seoulDay(time.Now()) }

func seoulDay(t time.Time) string { return t.In(feeZone).Format("2006-01-02") }

func isDate(v string) bool { return dateRe.MatchString(v) }

// textIn: a trimmed text from the body, cut to n characters (JS slice).
func textIn(s string, n int) string { return utf16Cut(strings.TrimFunc(s, isJSSpace), n) }
