package kt

import (
	"slices"
	"strings"
	"time"
)

// ColumnMap says where things are on KT's sheet. Columns are 0-based (0 = A); -1 means the sheet has none.
type ColumnMap struct {
	Sheet     string `json:"sheet"`     // "" = the first sheet
	HeaderRow int    `json:"headerRow"` // rows 1..HeaderRow are headings; 0 = no heading row
	Phone     int    `json:"phone"`
	Amount    int    `json:"amount"`
	DueDate   int    `json:"dueDate"`
	Name      int    `json:"name"`
	// FixedDueOn (YYYY-MM-DD) is the due date for every row when the sheet has no due date column.
	FixedDueOn string `json:"fixedDueOn,omitempty"`
}

func (c ColumnMap) complete() bool {
	return c.Phone >= 0 && c.Amount >= 0 && (c.DueDate >= 0 || c.FixedDueOn != "")
}

func (c ColumnMap) valid() bool {
	for _, v := range []int{c.Phone, c.Amount, c.DueDate, c.Name} {
		if v < -1 || v >= maxSheetCols {
			return false
		}
	}
	if c.HeaderRow < 0 || c.HeaderRow > 20 {
		return false
	}
	if c.FixedDueOn != "" {
		if _, err := time.Parse("2006-01-02", c.FixedDueOn); err != nil {
			return false
		}
	}
	return true
}

// Row warnings. The ones in blocking stop the sheet from being published until the KT agent links or ignores
// the row; the others are shown for a look.
const (
	wPhoneUnreadable  = "phone_unreadable"   // the number cell isn't a Korean mobile number
	wNotFound         = "not_found"          // no student has this number
	wDuplicateNumber  = "duplicate_number"   // the same number is on two or more rows
	wSameStudentTwice = "same_student_twice" // two rows lead to one student
	wOldNumber        = "old_number"         // found by a number the student had before
	wDealEnded        = "deal_ended"         // the student's KT contract is marked ended
	wDealCancelled    = "deal_cancelled"     // the student's KT request was cancelled
	wNameMismatch     = "name_mismatch"      // the sheet's name doesn't look like the student's
	wAmountUnreadable = "amount_unreadable"
	wNothingToPay     = "nothing_to_pay" // 0 or less: a bill with nothing to pay, no reminders
	wDueUnreadable    = "due_unreadable"
	wDueOutsideMonth  = "due_outside_month" // not in the bill month or the month after
	wDuePassed        = "due_passed"        // already past: the student is told the bill is there, no reminders
)

var blocking = []string{wAmountUnreadable, wDueUnreadable, wDealCancelled, wSameStudentTwice}

// dealRef is what matching needs to know about a deal.
type dealRef struct {
	ID        string `json:"id"`
	StudentID string `json:"studentId"`
	First     string `json:"firstName"`
	Last      string `json:"lastName"`
	Status    string `json:"status"`
	Number    string `json:"number"`
}

func (d dealRef) open() bool { return d.Status != "cancelled" && d.Status != "ended" }

type numberIndex struct {
	open   map[string]dealRef   // the number of an open deal
	past   map[string][]dealRef // a number a deal had before
	closed map[string][]dealRef // the number of an ended or cancelled deal
	byID   map[string]dealRef
}

func newIndex(deals []dealRef, past map[string][]string) numberIndex {
	ix := numberIndex{open: map[string]dealRef{}, past: map[string][]dealRef{}, closed: map[string][]dealRef{}, byID: map[string]dealRef{}}
	for _, d := range deals {
		ix.byID[d.ID] = d
		if d.Number == "" {
			continue
		}
		if d.open() {
			ix.open[d.Number] = d
		} else {
			ix.closed[d.Number] = append(ix.closed[d.Number], d)
		}
	}
	for num, ids := range past {
		for _, id := range ids {
			if d, ok := ix.byID[id]; ok {
				ix.past[num] = append(ix.past[num], d)
			}
		}
	}
	return ix
}

// lookup finds the one deal a number belongs to: an open deal first, then a number an open deal had before, then
// a closed deal. ok is false for no deal, or more than one at the first level that has any.
func (ix numberIndex) lookup(phone string) (d dealRef, warn string, ok bool) {
	if d, ok := ix.open[phone]; ok {
		return d, "", true
	}
	var openPast []dealRef
	for _, p := range ix.past[phone] {
		if p.open() {
			openPast = append(openPast, p)
		}
	}
	if len(openPast) == 1 {
		return openPast[0], wOldNumber, true
	}
	if len(openPast) > 1 {
		return dealRef{}, "", false
	}
	closed := ix.closed[phone]
	if len(closed) == 0 {
		return dealRef{}, "", false
	}
	// The newest closed deal is last (deals are loaded oldest first).
	d = closed[len(closed)-1]
	if d.Status == "ended" {
		return d, wDealEnded, true
	}
	return d, wDealCancelled, true
}

type rowIn struct {
	RowNo        int
	Raw          []string
	LinkedDealID string
	Ignored      bool
}

type rowOut struct {
	RowNo    int        `json:"rowNo"`
	Raw      []string   `json:"raw"`
	PhoneRaw string     `json:"phoneRaw"`
	Phone    string     `json:"phone,omitempty"`
	Amount   *int64     `json:"amountKrw"`
	DueOn    *time.Time `json:"dueOn"`
	NameRaw  string     `json:"nameRaw"`
	Match    string     `json:"match"` // header | matched | unmatched | duplicate | ignored | skipped
	Deal     *dealRef   `json:"deal"`
	Warnings []string   `json:"warnings"`
	Linked   bool       `json:"linked"` // the KT agent chose the student
	Ignored  bool       `json:"ignored"`
}

// needsDecision: the sheet can't be published while a row like this has no decision.
func (r rowOut) needsDecision() bool {
	switch r.Match {
	case "unmatched", "duplicate":
		return true
	case "matched":
		for _, w := range r.Warnings {
			if slices.Contains(blocking, w) {
				return true
			}
		}
	}
	return false
}

func cell(raw []string, c int) string {
	if c < 0 || c >= len(raw) {
		return ""
	}
	return strings.TrimSpace(raw[c])
}

func emptyRow(raw []string) bool {
	for _, v := range raw {
		if strings.TrimSpace(v) != "" {
			return false
		}
	}
	return true
}

// computeRows reads each row through the column map and matches it to a student. month is the bill month
// (first day, UTC); today is today's Seoul date.
func computeRows(rows []rowIn, cm ColumnMap, month, today time.Time, ix numberIndex) []rowOut {
	out := make([]rowOut, 0, len(rows))
	var fixedDue *time.Time
	if cm.FixedDueOn != "" {
		if t, err := time.Parse("2006-01-02", cm.FixedDueOn); err == nil {
			fixedDue = &t
		}
	}
	nextMonthEnd := month.AddDate(0, 2, -1)
	for _, in := range rows {
		r := rowOut{RowNo: in.RowNo, Raw: in.Raw, Warnings: []string{}, Ignored: in.Ignored}
		if in.RowNo <= cm.HeaderRow {
			r.Match = "header"
			out = append(out, r)
			continue
		}
		r.PhoneRaw = cell(in.Raw, cm.Phone)
		r.NameRaw = cell(in.Raw, cm.Name)
		if r.PhoneRaw == "" && in.LinkedDealID == "" {
			// A blank line, a totals row, a note under the table.
			r.Match = "skipped"
			out = append(out, r)
			continue
		}
		r.Phone = NormalizePhone(r.PhoneRaw)

		if amt, ok := parseAmount(cell(in.Raw, cm.Amount)); ok {
			r.Amount = &amt
			if amt <= 0 {
				r.Warnings = append(r.Warnings, wNothingToPay)
			}
		} else {
			r.Warnings = append(r.Warnings, wAmountUnreadable)
		}
		if cm.DueDate >= 0 {
			if d, ok := parseDueDate(cell(in.Raw, cm.DueDate), month); ok {
				r.DueOn = &d
			} else if fixedDue != nil && cell(in.Raw, cm.DueDate) == "" {
				r.DueOn = fixedDue
			} else {
				r.Warnings = append(r.Warnings, wDueUnreadable)
			}
		} else if fixedDue != nil {
			r.DueOn = fixedDue
		} else {
			r.Warnings = append(r.Warnings, wDueUnreadable)
		}
		if r.DueOn != nil {
			if r.DueOn.Before(month) || r.DueOn.After(nextMonthEnd) {
				r.Warnings = append(r.Warnings, wDueOutsideMonth)
			}
			if r.DueOn.Before(today) {
				r.Warnings = append(r.Warnings, wDuePassed)
			}
		}

		switch {
		case in.Ignored:
			r.Match = "ignored"
		case in.LinkedDealID != "":
			if d, ok := ix.byID[in.LinkedDealID]; ok {
				r.Match, r.Deal, r.Linked = "matched", &d, true
				switch d.Status {
				case "cancelled":
					r.Warnings = append(r.Warnings, wDealCancelled)
				case "ended":
					r.Warnings = append(r.Warnings, wDealEnded)
				}
			} else {
				r.Match = "unmatched"
				r.Warnings = append(r.Warnings, wNotFound)
			}
		case r.Phone == "":
			r.Match = "unmatched"
			r.Warnings = append(r.Warnings, wPhoneUnreadable)
		default:
			if d, w, ok := ix.lookup(r.Phone); ok {
				r.Match, r.Deal = "matched", &d
				if w != "" {
					r.Warnings = append(r.Warnings, w)
				}
			} else {
				r.Match = "unmatched"
				r.Warnings = append(r.Warnings, wNotFound)
			}
		}
		if r.Deal != nil && !namesAgree(r.NameRaw, r.Deal.First, r.Deal.Last) {
			r.Warnings = append(r.Warnings, wNameMismatch)
		}
		out = append(out, r)
	}

	// The same number twice: neither row can be trusted to be the bill until the KT agent picks.
	count := map[string]int{}
	for _, r := range out {
		if r.Phone != "" && (r.Match == "matched" || r.Match == "unmatched") && !r.Linked {
			count[r.Phone]++
		}
	}
	for i := range out {
		r := &out[i]
		if r.Phone != "" && count[r.Phone] > 1 && (r.Match == "matched" || r.Match == "unmatched") && !r.Linked {
			r.Match, r.Deal = "duplicate", nil
			r.Warnings = slices.DeleteFunc(r.Warnings, func(w string) bool { return w == wNotFound || w == wNameMismatch })
			r.Warnings = append(r.Warnings, wDuplicateNumber)
		}
	}
	// Two rows (two numbers) for one student: one bill a month per student, so one row has to go.
	perDeal := map[string]int{}
	for _, r := range out {
		if r.Match == "matched" {
			perDeal[r.Deal.ID]++
		}
	}
	for i := range out {
		r := &out[i]
		if r.Match == "matched" && perDeal[r.Deal.ID] > 1 {
			r.Warnings = append(r.Warnings, wSameStudentTwice)
		}
	}
	return out
}

/* ───────────── Guessing the columns ───────────── */

var headerWords = map[string][]string{
	"phone":  {"전화", "휴대폰", "핸드폰", "개통번호", "회선", "phone", "mobile", "number", "утас", "дугаар"},
	"amount": {"금액", "청구", "요금", "합계", "amount", "total", "дүн", "төлбөр"},
	"due":    {"기한", "마감", "납기", "납부일", "due", "deadline", "хугацаа", "огноо", "өдөр", "date", "일자"},
	"name":   {"이름", "성명", "고객명", "가입자", "name", "нэр"},
}

// guessColumns proposes a column map for a sheet: a heading row near the top whose cells name the columns, and
// for the number, the column whose cells read as Korean mobile numbers. The KT agent checks it before anything
// is matched for good.
func guessColumns(s sheet) ColumnMap {
	cm := ColumnMap{Sheet: s.Name, Phone: -1, Amount: -1, DueDate: -1, Name: -1}
	bestRow, bestHits := 0, 1
	for i := 0; i < len(s.Rows) && i < 10; i++ {
		hits := 0
		for _, v := range s.Rows[i] {
			if headerKind(v) != "" {
				hits++
			}
		}
		if hits > bestHits {
			bestRow, bestHits = i+1, hits
		}
	}
	cm.HeaderRow = bestRow
	if bestRow > 0 {
		for c, v := range s.Rows[bestRow-1] {
			switch headerKind(v) {
			case "phone":
				if cm.Phone < 0 {
					cm.Phone = c
				}
			case "amount":
				if cm.Amount < 0 {
					cm.Amount = c
				}
			case "due":
				if cm.DueDate < 0 {
					cm.DueDate = c
				}
			case "name":
				if cm.Name < 0 {
					cm.Name = c
				}
			}
		}
	}
	// The number column is the one whose cells are phone numbers, whatever its heading says.
	data := s.Rows
	if bestRow < len(data) {
		data = data[bestRow:]
	} else {
		data = nil
	}
	bestCol, bestShare := -1, 0.5
	for c := 0; c < maxSheetCols; c++ {
		filled, phones := 0, 0
		for _, row := range data {
			v := cell(row, c)
			if v == "" {
				continue
			}
			filled++
			if NormalizePhone(v) != "" {
				phones++
			}
		}
		if filled > 0 && float64(phones)/float64(filled) > bestShare {
			bestCol, bestShare = c, float64(phones)/float64(filled)
		}
	}
	if bestCol >= 0 {
		cm.Phone = bestCol
	}
	return cm
}

func headerKind(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" || len([]rune(v)) > 40 {
		return ""
	}
	// Order matters: "납부금액" is an amount, "납부기한" a due date.
	for _, k := range []string{"due", "amount", "name", "phone"} {
		for _, w := range headerWords[k] {
			if strings.Contains(v, w) {
				return k
			}
		}
	}
	return ""
}
