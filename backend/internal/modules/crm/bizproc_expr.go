package crm

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Bitrix24's robot values, as the robot engine (bizproc.go) works them out: text with {=Document:FIELD} in it, or a
// formula after "=": if(…), dateadd(…), workdateadd(…), settime(…), & joins text, = <> > < >= <= compare, + - add.
// Only what the portal's robots use (Dec 2026 export).

// bpRef reads one {=Object:Path} (Path may end in " > printable").
type bpRef func(object, path string, printable bool) (any, error)

var bpRefPattern = regexp.MustCompile(`\{=([A-Za-z0-9_]+):([^}]+)\}`)

// bpValue works out a robot value: a formula when it starts with "=", a single {=…} as the field's own value (a list
// stays a list), else text with each {=…} printed into it.
func bpValue(v any, ref bpRef) (any, error) {
	switch x := v.(type) {
	case []any:
		out := make([]any, 0, len(x))
		for _, e := range x {
			r, err := bpValue(e, ref)
			if err != nil {
				return nil, err
			}
			out = append(out, r)
		}
		return out, nil
	case string:
		s := strings.TrimSpace(x)
		if strings.HasPrefix(s, "=") && len(s) > 1 {
			return bpFormula(s[1:], ref)
		}
		if m := bpRefPattern.FindStringSubmatchIndex(s); m != nil && m[0] == 0 && m[1] == len(s) {
			return bpReadRef(s[m[2]:m[3]], s[m[4]:m[5]], ref)
		}
		var err error
		out := bpRefPattern.ReplaceAllStringFunc(x, func(r string) string {
			g := bpRefPattern.FindStringSubmatch(r)
			got, e := bpReadRef(g[1], g[2], ref)
			if e != nil {
				err = e
			}
			return bpText(got)
		})
		return out, err
	}
	return v, nil
}

func bpReadRef(object, path string, ref bpRef) (any, error) {
	path = strings.TrimSpace(path)
	printable := false
	if p, ok := strings.CutSuffix(path, "> printable"); ok {
		path, printable = strings.TrimSpace(p), true
	}
	return ref(object, path, printable)
}

// bpText: a value as robots print it into text.
func bpText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case time.Time:
		return x.In(ruleZone).Format("01/02/2006 15:04:05")
	case float64:
		if x == math.Trunc(x) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "Y"
		}
		return "N"
	}
	return listString(v)
}

// bpTime reads a date or date-time value (ISO, as our copy keeps them, or m/d/Y as Bitrix24 prints them).
func bpTime(v any) (time.Time, bool) {
	if t, ok := v.(time.Time); ok {
		return t, true
	}
	s := strings.TrimSpace(listString(v))
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02", "01/02/2006 15:04:05", "01/02/2006"} {
		if t, err := time.ParseInLocation(layout, s, ruleZone); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// bpInterval reads "14d", "-1d", "24h", "5m", "1d 2h" (Bitrix24's dateadd intervals).
func bpInterval(s string) (days int, d time.Duration, err error) {
	s = strings.ReplaceAll(strings.TrimSpace(s), " ", "")
	sign := 1
	if strings.HasPrefix(s, "-") {
		sign, s = -1, s[1:]
	}
	if s == "" {
		return 0, 0, errors.New("empty interval")
	}
	for s != "" {
		i := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == 0 || i == len(s) {
			return 0, 0, fmt.Errorf("bad interval %q", s)
		}
		n, _ := strconv.Atoi(s[:i])
		switch s[i] {
		case 'y':
			days += 365 * n
		case 'w':
			days += 7 * n
		case 'd':
			days += n
		case 'h':
			d += time.Duration(n) * time.Hour
		case 'i', 'm':
			d += time.Duration(n) * time.Minute
		case 's':
			d += time.Duration(n) * time.Second
		default:
			return 0, 0, fmt.Errorf("bad interval unit %q", s[i])
		}
		s = s[i+1:]
	}
	return sign * days, time.Duration(sign) * d, nil
}

// bpFormula works out a formula (without its leading "=").
func bpFormula(src string, ref bpRef) (any, error) {
	p := &bpParser{src: src, ref: ref}
	v, err := p.expr()
	if err != nil {
		return nil, err
	}
	p.space()
	if p.pos < len(p.src) {
		return nil, fmt.Errorf("formula: unexpected %q", p.src[p.pos:])
	}
	return v, nil
}

type bpParser struct {
	src string
	pos int
	ref bpRef
}

func (p *bpParser) space() {
	for p.pos < len(p.src) && unicode.IsSpace(rune(p.src[p.pos])) {
		p.pos++
	}
}

func (p *bpParser) eat(s string) bool {
	p.space()
	if strings.HasPrefix(p.src[p.pos:], s) {
		p.pos += len(s)
		return true
	}
	return false
}

func (p *bpParser) expr() (any, error) {
	v, err := p.compare()
	if err != nil {
		return nil, err
	}
	for p.eat("&") {
		w, err := p.compare()
		if err != nil {
			return nil, err
		}
		v = bpText(v) + bpText(w)
	}
	return v, nil
}

func (p *bpParser) compare() (any, error) {
	a, err := p.sum()
	if err != nil {
		return nil, err
	}
	for _, op := range []string{"<>", "!=", ">=", "<=", "=", ">", "<"} {
		if p.eat(op) {
			b, err := p.sum()
			if err != nil {
				return nil, err
			}
			return bpCompare(op, a, b), nil
		}
	}
	return a, nil
}

func bpCompare(op string, a, b any) bool {
	x, err1 := strconv.ParseFloat(strings.TrimSpace(bpText(a)), 64)
	y, err2 := strconv.ParseFloat(strings.TrimSpace(bpText(b)), 64)
	var c int
	switch {
	case err1 != nil || err2 != nil:
		c = strings.Compare(bpText(a), bpText(b))
	case x < y:
		c = -1
	case x > y:
		c = 1
	}
	switch op {
	case "=":
		return c == 0
	case "<>", "!=":
		return c != 0
	case ">":
		return c > 0
	case "<":
		return c < 0
	case ">=":
		return c >= 0
	}
	return c <= 0
}

func (p *bpParser) sum() (any, error) {
	v, err := p.unary()
	if err != nil {
		return nil, err
	}
	for {
		var sign float64
		switch {
		case p.eat("+"):
			sign = 1
		case p.eat("-"):
			sign = -1
		default:
			return v, nil
		}
		w, err := p.unary()
		if err != nil {
			return nil, err
		}
		v = floatOf(bpText(v)) + sign*floatOf(bpText(w))
	}
}

func (p *bpParser) unary() (any, error) {
	if p.eat("-") {
		v, err := p.unary()
		if err != nil {
			return nil, err
		}
		return -floatOf(bpText(v)), nil
	}
	return p.primary()
}

func (p *bpParser) primary() (any, error) {
	p.space()
	if p.pos >= len(p.src) {
		return nil, errors.New("formula: ends too soon")
	}
	switch c := p.src[p.pos]; {
	case c == '(':
		p.pos++
		v, err := p.expr()
		if err != nil {
			return nil, err
		}
		if !p.eat(")") {
			return nil, errors.New("formula: missing )")
		}
		return v, nil
	case c == '"' || c == '\'':
		end := strings.IndexByte(p.src[p.pos+1:], c)
		if end < 0 {
			return nil, errors.New("formula: unclosed text")
		}
		s := p.src[p.pos+1 : p.pos+1+end]
		p.pos += end + 2
		return s, nil
	case c == '{':
		m := bpRefPattern.FindStringSubmatchIndex(p.src[p.pos:])
		if m == nil || m[0] != 0 {
			return nil, fmt.Errorf("formula: bad reference at %q", p.src[p.pos:])
		}
		obj, path := p.src[p.pos+m[2]:p.pos+m[3]], p.src[p.pos+m[4]:p.pos+m[5]]
		p.pos += m[1]
		return bpReadRef(obj, path, p.ref)
	case c >= '0' && c <= '9' || c == '.':
		start := p.pos
		for p.pos < len(p.src) && (p.src[p.pos] >= '0' && p.src[p.pos] <= '9' || p.src[p.pos] == '.') {
			p.pos++
		}
		f, err := strconv.ParseFloat(p.src[start:p.pos], 64)
		return f, err
	case unicode.IsLetter(rune(c)):
		start := p.pos
		for p.pos < len(p.src) && (unicode.IsLetter(rune(p.src[p.pos])) || unicode.IsDigit(rune(p.src[p.pos])) || p.src[p.pos] == '_') {
			p.pos++
		}
		name := strings.ToLower(p.src[start:p.pos])
		switch name {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
		if !p.eat("(") {
			return nil, fmt.Errorf("formula: unknown word %q", name)
		}
		var args []any
		if !p.eat(")") {
			for {
				a, err := p.expr()
				if err != nil {
					return nil, err
				}
				args = append(args, a)
				if p.eat(")") {
					break
				}
				if !p.eat(",") {
					return nil, errors.New("formula: missing , or )")
				}
			}
		}
		return bpCall(name, args)
	}
	return nil, fmt.Errorf("formula: unexpected %q", p.src[p.pos:])
}

// bpCall runs one of the formula functions the portal's robots use.
func bpCall(name string, args []any) (any, error) {
	arg := func(i int) any {
		if i < len(args) {
			return args[i]
		}
		return nil
	}
	switch name {
	case "if":
		if bpTrue(arg(0)) {
			return arg(1), nil
		}
		return arg(2), nil
	case "dateadd", "workdateadd":
		t, ok := bpTime(arg(0))
		if !ok {
			return nil, fmt.Errorf("%s: not a date: %v", name, arg(0))
		}
		days, d, err := bpInterval(bpText(arg(1)))
		if err != nil {
			return nil, err
		}
		if name == "workdateadd" {
			return addWorkDays(t, days).Add(d), nil
		}
		return t.AddDate(0, 0, days).Add(d), nil
	case "settime":
		t, ok := bpTime(arg(0))
		if !ok {
			return nil, fmt.Errorf("settime: not a date: %v", arg(0))
		}
		// The offset is seconds from the portal server's time, UTC+3 (emails.go, portalOffset).
		z := time.FixedZone("", portalOffset+int(floatOf(bpText(arg(3)))))
		t = t.In(z)
		return time.Date(t.Year(), t.Month(), t.Day(), int(floatOf(bpText(arg(1)))), int(floatOf(bpText(arg(2)))), 0, 0, z), nil
	}
	return nil, fmt.Errorf("formula: the engine doesn't know %s()", name)
}

func bpTrue(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case nil:
		return false
	case float64:
		return x != 0
	}
	s := strings.TrimSpace(bpText(v))
	return s != "" && s != "0" && s != "N"
}

// addWorkDays adds days, Monday to Friday (Bitrix24's workdateadd without the portal's holidays).
func addWorkDays(t time.Time, days int) time.Time {
	step := 1
	if days < 0 {
		step, days = -1, -days
	}
	for days > 0 {
		t = t.AddDate(0, 0, step)
		if wd := t.Weekday(); wd != time.Saturday && wd != time.Sunday {
			days--
		}
	}
	return t
}
