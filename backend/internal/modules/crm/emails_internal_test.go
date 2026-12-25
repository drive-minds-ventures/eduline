package crm

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

var typedYear = regexp.MustCompile(`20\d\d(?: |&nbsp;)*/(?: |&nbsp;)*\{=Document:ID\}`)

func TestRobotEmailsData(t *testing.T) {
	es := robotEmails()
	if len(es) < 60 {
		t.Fatalf("%d e-mails", len(es))
	}
	ops := map[string]bool{"=": true, "!=": true, ">": true, "<": true, ">=": true, "<=": true, "empty": true, "!empty": true}
	p := Snapshot()
	for _, e := range es {
		if emailByApp[e.EntityTypeID] == "" || e.Subject == "" {
			t.Errorf("%s: entity %d, subject %q", e.Key, e.EntityTypeID, e.Subject)
		}
		// The e-mails of the workflows on a change (robots_on_change.go) go with no stage.
		if pipe := p.PipelineOfStage(e.Stage); e.Stage != "" && (pipe == nil || pipe.EntityTypeID != e.EntityTypeID) {
			t.Errorf("%s: stage %s not in the portal", e.Key, e.Stage)
		}
		body, err := emailFiles.ReadFile("data/emails/" + e.Key + ".html")
		if err != nil {
			t.Errorf("%s: %v", e.Key, err)
		}
		if typedYear.Match(body) {
			t.Errorf("%s: the contract number's year is typed in: it is wrong from 1 January", e.Key)
		}
		for _, b := range e.When {
			for _, g := range b {
				for _, c := range g {
					if !ops[c.Op] {
						t.Errorf("%s: operator %q", e.Key, c.Op)
					}
				}
			}
		}
		for _, pz := range e.Pauses {
			if pauseLength(pz.After) == 0 {
				t.Errorf("%s: pause %q", e.Key, pz.After)
			}
		}
	}
}

func TestRobotEmailRules(t *testing.T) {
	// 591.0: the tuition type is "Цаас" OR "Flywire эсвэл…" (an OR joiner).
	e := robotEmailByKey("1042-591-0")
	if e == nil || !e.holds(item{"UF_CRM_9_1788073911": "1719"}) || !e.holds(item{"UF_CRM_9_1788073911": "1721"}) || e.holds(item{"UF_CRM_9_1788073911": "1723"}) {
		t.Fatalf("591.0 conditions: %+v", e)
	}
	// 355: paid or free, once.
	paid, free := robotEmailByKey("deal-355-0"), robotEmailByKey("deal-355-1")
	if !paid.holds(item{"opportunity": "385000.00"}) || free.holds(item{"opportunity": "385000.00"}) || !free.holds(item{"opportunity": 0.0}) {
		t.Fatal("355 paid/free")
	}
	if paid.holds(item{"opportunity": "1", "UF_CRM_AUTO_WON_RAN": "C7:WON"}) {
		t.Fatal("355 ran twice")
	}
	// 603: 7 days, then 12:00 Seoul time (offset 21600 from the portal's UTC+3) 7 days later.
	move := time.Date(2026, 12, 19, 20, 0, 0, 0, time.UTC)
	if got := robotEmailByKey("deal-603-0").due(move); !got.Equal(time.Date(2027, 1, 3, 3, 0, 0, 0, time.UTC)) {
		t.Fatalf("603 due %v", got)
	}
	if got := robotEmailByKey("deal-557-0").due(move); !got.Equal(move.Add(28 * 24 * time.Hour)) {
		t.Fatalf("557 due %v", got)
	}
}

func TestEmailPrinting(t *testing.T) {
	if printDate("2026-11-20T00:00:00+03:00") != "11/20/2026" || printDateTime("2026-09-29T09:00:00+03:00") != "09/29/2026 09:00:00" {
		t.Fatal("dates")
	}
	txt := htmlToText("<p>\n\t Сайн байна уу&nbsp;👋\n</p>\n<ul><li>A</li></ul>")
	if !strings.HasPrefix(txt, "Сайн байна уу 👋") || strings.Contains(txt, "<") {
		t.Fatalf("text %q", txt)
	}
}
