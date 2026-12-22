package crm

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// The rules name only stages and fields the portal has, every level has its chain, and the last half sends no invoice.
func TestStageRulesMatchThePortal(t *testing.T) {
	p := Snapshot()
	stages := map[string]bool{}
	for _, pipe := range p.Pipelines {
		for _, s := range pipe.Stages {
			stages[s.ID] = true
		}
	}
	keys := map[string]bool{}
	for _, r := range stageRules() {
		if keys[r.Key] {
			t.Fatalf("rule %s twice", r.Key)
		}
		keys[r.Key] = true
		if !stages[r.Stage] || (r.Move != "" && !stages[r.Move]) {
			t.Fatalf("rule %s: unknown stage %s → %s", r.Key, r.Stage, r.Move)
		}
		defs := p.Fields["1038"]
		for k := range r.Set {
			if defs[k] == nil {
				t.Fatalf("rule %s sets unknown field %s", r.Key, k)
			}
		}
		if r.Email != nil {
			if _, err := robotFiles.ReadFile("data/robots/" + r.Email.Template + ".html"); err != nil || r.Email.Subject == "" || r.Email.Code == "" {
				t.Fatalf("rule %s: e-mail %+v", r.Key, r.Email)
			}
		}
	}
	if len(stageRules()) != 59 || keys["1038-L6-B3"] || !keys["1038-L6-B4"] || !keys["1038-L5-B3"] {
		t.Fatalf("%d rules", len(stageRules()))
	}
}

// Times are Ulaanbaatar time, counted from the half's start date; a rule waits while the date is empty.
func TestStageRuleDue(t *testing.T) {
	r := stageRules()[0]
	for _, x := range stageRules() {
		if x.Key == "1038-L2-A3" {
			r = x
		}
	}
	at, ok := r.due(time.Now(), item{fCourseStart: "2026-12-01T00:00:00+03:00"})
	if !ok || !at.Equal(time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC)) {
		t.Fatalf("2A invoice due %v", at)
	}
	if _, ok := r.due(time.Now(), item{}); ok {
		t.Fatal("due without a start date")
	}
	var b *ruleEmail
	for _, x := range stageRules() {
		if x.Key == "1038-L2-B3" {
			b = x.Email
		}
	}
	body, _ := robotFiles.ReadFile("data/robots/course-invoice.html")
	got := fillCourseEmail(string(body), b, item{fCourseStart: "2026-12-31"}, map[string]any{"NAME": "Бат<b>",
		"PHONE": []any{map[string]any{"VALUE": "88112233"}}})
	for _, want := range []string{"анги : 2В", "Шалгалтын дараа суралцах анги тодорхой болно", "28.01.2027", "Бат&lt;b&gt; – 88112233 – 3А"} {
		if !strings.Contains(got, want) {
			t.Fatalf("lacks %q", want)
		}
	}
	if strings.Contains(got, "{{") {
		t.Fatal("placeholder left")
	}
	var n json.Number = "1791"
	if !whenHolds(r.When, item{}) || whenHolds([][][]emailCond{{{{Field: "x", Op: "=", Value: "1791"}}}}, item{"x": n}) == false {
		t.Fatal("conditions")
	}
}
