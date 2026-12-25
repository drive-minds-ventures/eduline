package documents

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

type screening struct {
	reason          string
	issued, expires *time.Time
}

type scanLine struct {
	text      string
	uncertain bool
}

var (
	datePattern = regexp.MustCompile(`\b(?:[12][0-9]{3}[-./][0-9]{1,2}[-./][0-9]{1,2}|[0-9]{1,2} [a-z]{3} [12][0-9]{3})\b`)
	otherDate   = regexp.MustCompile(`\b(?:[0-9]{1,2}[-./][0-9]{1,2}[-./][0-9]{2,4}|[0-9]{1,2} [a-z]{3,9} [0-9]{2,4}|[a-z]{3,9} [0-9]{1,2},? [0-9]{4})\b`)
	separators  = regexp.MustCompile(`\s*(?:оны|сарын|년|월|[./-])\s*`)
)

func contains(s string, words ...string) bool {
	for _, word := range words {
		if strings.Contains(s, word) {
			return true
		}
	}
	return false
}

func readDates(lines []scanLine) (screening, *time.Time) {
	var out screening
	var tested *time.Time
	for _, line := range lines {
		s := strings.ToLower(line.text)
		issue := contains(s, "date of issue", "issue date", "issued on", "олгосон", "гаргасан огноо", "발급일", "발행일")
		expiry := contains(s, "expiry", "expiration", "expires", "valid until", "valid through", "хүчинтэй хугацаа", "дуусах", "만료일", "유효기간")
		test := contains(s, "test date", "date of test", "шалгалтын огноо", "시험일")
		if !issue && !expiry && !test {
			continue
		}
		normalized := separators.ReplaceAllString(s, "-")
		matches := datePattern.FindAllString(normalized, -1)
		if otherDate.MatchString(datePattern.ReplaceAllString(normalized, " ")) {
			out.reason = "unclear"
			continue
		}
		if line.uncertain || len(matches) != 1 || issue && expiry || test && (issue || expiry) || contains(s, "birth", "төрсөн", "생년월일") {
			out.reason = "unclear"
			continue
		}
		d, err := time.Parse("2006-1-2", matches[0])
		if err != nil {
			d, err = time.Parse("2 Jan 2006", matches[0])
		}
		field := &out.issued
		if expiry {
			field = &out.expires
		} else if test {
			field = &tested
		}
		if err != nil || *field != nil && !(*field).Equal(d) {
			out.reason = "unclear"
			continue
		}
		*field = &d
	}
	if out.reason != "" {
		return screening{reason: "unclear"}, nil
	}
	return out, tested
}

// A date check cannot establish authenticity, identity or school acceptance.
func screen(req, label string, lines []scanLine, now time.Time) screening {
	out, tested := readDates(lines)
	if out.reason != "" {
		return out
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	var body, raw strings.Builder
	for _, l := range lines {
		raw.WriteString(strings.ToLower(l.text) + " ")
		if !l.uncertain {
			body.WriteString(strings.ToLower(l.text))
			body.WriteByte(' ')
		}
	}
	text := body.String()
	key := strings.ToLower(req + " " + label)
	switch {
	case out.issued != nil && out.expires != nil && out.issued.After(*out.expires):
		out.reason = "inverted"
	case out.issued != nil && out.issued.After(today) || tested != nil && tested.After(today):
		out.reason = "future"
	case out.expires != nil && out.expires.Before(today):
		out.reason = "expired"
	case out.expires != nil && out.expires.After(today.AddDate(20, 0, 0)):
		out.reason = "implausible"
		out.expires = nil
	case strings.Contains(req, "UF_CRM_11_1786435330"):
		out.reason = "visa"
	case contains(key, "зураг", "app:photo", "portfolio", "бүтээл"):
		out.reason = "visual"
	case strings.TrimSpace(text) == "":
		out.reason = "unreadable"
	case contains(key, "апостиль", "apostille"):
		out.reason = "apostille"
	case contains(key, "эрүүгийн"):
		out.reason = "police"
	case contains(key, "сүрьеэ"):
		out.reason = "tb"
	case contains(key, "хураамж"):
		out.reason = "fee"
	case contains(key, "урилга"):
		out.reason = "invitation"
	case contains(key, "шагнал", "сайн дурын"):
		out.reason = "achievement"
	case contains(key, "хилээр нэвтэрсэн", "출입국사실증명서"):
		out.reason = "travel"
	case contains(key, "재학증명서", "성적증명서", "аттестат", "сурч буй", "ирцийн"):
		out.reason = "academic"
	case contains(key, "банк", "bank", "орлого"):
		out.reason = "finance"
		if strings.HasPrefix(req, "1050:") {
			label = strings.TrimSuffix(strings.TrimSuffix(label, " /Тэнцсэний дараа/"), " /Тэнцэхийн өмнө/")
		}
		if (strings.HasPrefix(req, "school:") || strings.HasPrefix(req, "1050:")) && belowMinimum(label, lines) {
			out.reason = "balance"
		}
	case contains(key, "ажлын газрын", "sponsorwork", "ажлын тодорхойлолт"):
		out.reason = "employment"
	case contains(key, "судалгааны-ажлын-төлөвлөгөө", "суралцах төлөвлөгөө", "суралцах-төлөвлөгөө", "танилцуулга", "анкет"):
		out.reason = "application"
	case contains(key, "хил нэвтэрсэн", "хил-нэвтэрсэн"):
		out.reason = "travel"
	case contains(key, "тодорхойлох зах", "тодорхойлох-зах", "суралцаж байгаа", "ажлын туршлага"):
		out.reason = "academic"
	case contains(key, "жүжиглэх", "ур чадвар", "ур-чадвар"):
		out.reason = "visual"
	case contains(key, "хэлний оноо", "хэлний-оноо", "topik", "ielts", "kiip"):
		switch {
		case !contains(text, "ielts", "topik", "kiip", "한국어능력시험"):
			out.reason = "type"
		case contains(text, "ielts") && tested != nil && tested.AddDate(2, 0, 0).Before(today):
			out.reason = "ielts"
		default:
			out.reason = "score"
		}
	case contains(key, "паспорт", "пасспорт", "passport", "여권", "үнэмлэх"):
		passport := contains(key, "паспорт", "пасспорт", "passport", "여권")
		switch {
		case contains(raw.String(), "application", "apply for", "request form", "өргөдөл", "анкет", "хүсэлт", "신청"):
			out.reason = "type"
		case passport && !contains(text, "passport", "паспорт", "여권") || !passport && !contains(text, "үнэмлэх", "identity card", "residence card", "등록증"):
			out.reason = "type"
		case out.expires == nil:
			out.reason = "missing"
		case passport && !validMRZ(lines, *out.expires):
			out.reason = "mrz"
		case contains(key, "эцэг", "эхийн", "parents"):
			out.reason = "family"
		default:
			out.reason = "date_ok"
		}
	case contains(key, "gpa", "дүнг", "diploma", "боловсрол", "төгссөн", "langschool"):
		out.reason = "academic"
	case contains(key, "гэрл", "төрс", "төрөл", "нас бар", "нас-бар", "салсан"):
		out.reason = "family"
	case contains(key, "эрүүл", "даатгал"):
		out.reason = "health"
	default:
		out.reason = "manual"
	}
	// The D2 timing requirement applies to the whole visa bundle. It is not an upload slot.
	if strings.HasPrefix(req, "1046:") && out.reason == "date_ok" {
		out.reason = "visa"
	}
	return out
}

// bankStatement counts a bank statement's validity from its issue date: banks print no expiry on it.
func (s *screening) bankStatement(name string, days int, now time.Time) {
	if s.issued == nil || s.expires != nil || (s.reason != "finance" && s.reason != "balance") || !contains(strings.ToLower(name), "банк", "bank") {
		return
	}
	end := s.issued.AddDate(0, 0, days)
	s.expires = &end
	if end.Before(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)) {
		s.reason = "expired"
	}
}

// Compare only one explicit KRW balance to one unconditional school minimum.
// Keep monetary figures in memory, never publish them in the review or audit log.
var (
	schoolMinimum = regexp.MustCompile(`(?i)^банкны баталгаа\s*-\s*([0-9]{1,3}(?:,[0-9]{3})+)w$`)
	krwBalance    = regexp.MustCompile(`(?i)^(?:closing balance|balance|үлдэгдэл|잔액)\s*:?\s*(?:(?:krw|₩)\s*([0-9,]+)|([0-9,]+)\s*(?:krw|₩|원))$`)
	amountFormat  = regexp.MustCompile(`^(?:[0-9]+|[0-9]{1,3}(?:,[0-9]{3})+)$`)
)

func belowMinimum(label string, lines []scanLine) bool {
	minimum := schoolMinimum.FindStringSubmatch(strings.ToLower(strings.TrimSpace(label)))
	if minimum == nil {
		return false
	}
	threshold, err := strconv.ParseInt(strings.ReplaceAll(minimum[1], ",", ""), 10, 64)
	if err != nil {
		return false
	}
	var found bool
	for _, line := range lines {
		if !contains(strings.ToLower(line.text), "balance", "үлдэгдэл", "잔액") {
			continue
		}
		m := krwBalance.FindStringSubmatch(strings.TrimSpace(line.text))
		if found || line.uncertain || m == nil || !amountFormat.MatchString(m[1]+m[2]) {
			return false
		}
		value, err := strconv.ParseInt(strings.ReplaceAll(m[1]+m[2], ",", ""), 10, 64)
		if err != nil || value >= threshold {
			return false
		}
		found = true
	}
	return found
}
