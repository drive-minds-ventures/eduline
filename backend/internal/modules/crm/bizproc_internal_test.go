package crm

import (
	"slices"
	"strconv"
	"testing"
	"time"
)

// Every stage our app can run asks only for actions the engine does, e-mails it has, and values and pauses it can
// work out. Each stage's robots run without doing anything: with an empty record, then once for each option value
// they ask about, so every branch is reached.
func TestBizprocDataIsRunnable(t *testing.T) {
	supported := map[string]bool{"set": true, "move": true, "email": true, "wait": true, "create": true, "todo": true,
		"responsible": true, "copy": true, "observers": true, "read": true, "update": true, "document": true, "formlink": true}
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, ruleZone)
	ref := func(object, path string, _ bool) (any, error) {
		switch object {
		case "System":
			return now, nil
		case "Document":
			return "2026-12-24T10:00:00+03:00", nil // a date, so pauses and dateadd can be worked out
		}
		return "x", nil // another item's field, read by an earlier step
	}
	runs, stays, acts := 0, 0, 0
	for _, p := range bizprocPipelines() {
		for i := range p.Templates {
			tpl := &p.Templates[i]
			if len(tpl.Stays) > 0 {
				stays++
				continue
			}
			runs++
			if got := pipelineKey(p.EntityTypeID, tpl.Stage); got != p.Pipeline {
				t.Errorf("%d %s is in %s, not %s", tpl.ID, tpl.Stage, p.Pipeline, got)
			}
			if bpTemplateAt(p.EntityTypeID, tpl.Stage) == nil {
				t.Errorf("%d %s: not found by its stage", tpl.ID, tpl.Stage)
			}
			names := map[string]bpNode{}
			check := &bpCheck{ref: ref, asked: map[string][]int{}}
			check.act = func(n bpNode) {
				acts++
				where := func(msg string, args ...any) {
					t.Helper()
					t.Errorf("template %d (%s) step %s: "+msg, append([]any{tpl.ID, tpl.Stage, n.ID}, args...)...)
				}
				if old, ok := names[n.ID]; ok && old.Type != n.Type {
					where("the name is used by a %s step too", old.Type)
				}
				names[n.ID] = n
				if !supported[n.Type] {
					where("type %s", n.Type)
				}
				if n.Type == "document" && !slices.Contains(robotDocuments, n.Key) {
					where("document template %s isn't in robotDocuments (read in at start)", n.Key)
				}
				if n.Type == "formlink" && regForms[n.Key] == nil {
					where("form %s isn't one of ours (forms_schema.go)", n.Key)
				}
				if n.Type == "email" && robotEmailByKey(n.Key) == nil {
					where("e-mail %s isn't in robots.json", n.Key)
				}
				for code, v := range n.Fields {
					if _, err := bpValue(v, ref); err != nil {
						where("%s: %v", code, err)
					}
				}
				if n.Type == "wait" {
					if n.Until != "" {
						if v, err := bpValue(n.Until, ref); err != nil {
							where("until: %v", err)
						} else if _, ok := bpTime(v); !ok {
							where("until is not a time: %v", v)
						}
					} else if _, _, err := bpInterval(n.After); err != nil {
						where("after: %v", err)
					}
				}
				if n.Due != "" {
					if _, err := bpValue(n.Due, ref); err != nil {
						where("due: %v", err)
					}
				}
				if (n.Type == "todo" || n.Type == "responsible" || n.Type == "observers" || n.Type == "copy") && n.To != "head" && n.To != nil {
					if _, err := bpValue(n.To, ref); err != nil {
						where("to: %v", err)
					}
				}
				if n.Type == "copy" || n.Type == "move" {
					if n.Stage == "" || (n.Type == "copy" && n.Category == 0) {
						where("no pipeline or stage")
					}
					if _, err := bpValue(n.Name, ref); err != nil {
						where("title: %v", err)
					}
				}
				if n.Type == "read" || n.Type == "update" {
					if n.EntityTypeID == 0 || (n.Type == "update" && n.ItemID == "" && len(n.Filter) == 0) {
						where("no items to %s", n.Type)
					}
					for _, g := range n.Filter {
						for _, c := range g {
							if _, err := bpValue(c.Value, ref); err != nil {
								where("filter %s: %v", c.Field, err)
							}
						}
					}
				}
			}
			try := func(it item) {
				r := &bpRun{e: ruleEntry{ET: p.EntityTypeID, Item: it}, t: tpl, now: now,
					steps: map[string]bpStep{}, live: true, check: check}
				if err := tpl.code.Run(&robot{r: r}); err != nil {
					t.Errorf("template %d (%s): %v", tpl.ID, tpl.Stage, err)
				}
			}
			for _, school := range sampleSchools {
				check.school = school
				try(item{})
				asked := check.asked
				check.asked = map[string][]int{}
				for code, values := range asked {
					for _, v := range values {
						try(item{code: strconv.Itoa(v)})
					}
				}
			}
		}
	}
	if runs == 0 || acts == 0 {
		t.Fatalf("%d stages run here (%d actions), %d stay with Bitrix24", runs, acts, stays)
	}
	// The stages another switch runs on dashboard moves stay with Bitrix24.
	for _, s := range []struct {
		et    int
		stage string
	}{{2, "C9:EXECUTING"}, {2, "C7:PREPAYMENT_INVOICE"}, {2, "C7:WON"}, {2, "C9:WON"}, {2, "C5:WON"}, {2, "C3:UC_OQQN2T"}} {
		if bpTemplateAt(s.et, s.stage) != nil {
			t.Errorf("%s runs here; its contract, invoice or items are another switch's", s.stage)
		}
	}
}

func TestBizprocFormulas(t *testing.T) {
	now := time.Date(2026, 12, 18, 15, 30, 0, 0, ruleZone) // a Friday
	doc := item{"UF_CRM_1": "217", "UF_CRM_2": "Seoul", "UF_CRM_D": "2026-12-24T00:00:00+03:00", "title": "test Cyberio"}
	ref := func(object, path string, printable bool) (any, error) {
		if object == "System" {
			return now, nil
		}
		v := docField(doc, path)
		if printable {
			return "label:" + bpText(v), nil
		}
		return v, nil
	}
	cases := []struct {
		in   any
		want string
	}{
		{"{=Document:TITLE}", "test Cyberio"},
		{"[{=Document:UF_CRM_1}] {=Document:TITLE}", "[217] test Cyberio"},
		{`=if({=Document:UF_CRM_1}=217,{=Document:UF_CRM_2},{=Document:UF_CRM_1 > printable})&", "&"x"`, "Seoul, x"},
		{`=if({=Document:UF_CRM_1}=218,{=Document:UF_CRM_2},{=Document:UF_CRM_1 > printable})`, "label:217"},
		{`=dateadd({=Document:UF_CRM_D},'-1d')`, "2026-12-23T05:00:00+08:00"},
		// 9:00 Seoul (the portal's UTC+3 plus 21600 s) the day after.
		{`=settime(dateadd({=Document:UF_CRM_D},"1d"), 9, 0, 21600)`, "2026-12-25T08:00:00+08:00"},
		{`=workdateadd({=System:Now}, "1d")`, "2026-12-21T15:30:00+08:00"},
		{`=dateadd({=System:Now},"24h")`, "2026-12-19T15:30:00+08:00"},
		{`={=Document:UF_CRM_1}-17`, "200"},
	}
	for _, c := range cases {
		v, err := bpValue(c.in, ref)
		if err != nil {
			t.Errorf("%v: %v", c.in, err)
			continue
		}
		if got := bpText(bpFieldValue(v)); got != c.want {
			t.Errorf("%v = %q, want %q", c.in, got, c.want)
		}
	}
	if _, err := bpValue("=nosuch(1)", ref); err == nil {
		t.Error("an unknown function must fail the step")
	}
	if camelCode("ASSIGNED_BY_ID") != "assignedById" || writeCode("UF_CRM_1") != "UF_CRM_1" || writeCode("CURRENCY_ID") != "currencyId" {
		t.Error("field codes")
	}
	if pipelineKey(2, "C9:WON") != "2-9" || pipelineKey(2, "NEW") != "2-0" || pipelineKey(1042, "DT1042_19:NEW") != "1042-19" {
		t.Error("pipeline keys")
	}
}

// A new item's fields as crm.item.add takes them: people as numbers, Bitrix24's own names, flat lists.
func TestBizprocFieldValues(t *testing.T) {
	if got := writeCode("CREATED_BY_ID"); got != "createdBy" {
		t.Errorf("CREATED_BY_ID → %q", got)
	}
	if got := writeCode("ASSIGNED_BY_ID"); got != "assignedById" {
		t.Errorf("ASSIGNED_BY_ID → %q", got)
	}
	if got := bpFieldFor("ASSIGNED_BY_ID", "user_47"); got != int64(47) {
		t.Errorf("user_47 → %#v", got)
	}
	got, ok := bpFieldFor("CONTACT_IDS", []any{[]any{"12", "13"}, ""}).([]any)
	if !ok || len(got) != 2 || got[0] != "12" || got[1] != "13" {
		t.Errorf("CONTACT_IDS → %#v", got)
	}
	if got := bpFieldFor("TITLE", "user_47"); got != "user_47" {
		t.Errorf("a title stays text: %#v", got)
	}
}

// Other items are found by groups (any) of conditions (all), lists included.
func TestBizprocMatches(t *testing.T) {
	it := item{"categoryId": "27", "contactId": "12", "UF_CRM_13_1786430297": []any{"155", "157"}}
	if !matches(it, [][]emailCond{{{Field: "CATEGORY_ID", Op: "=", Value: "27"}, {Field: "CONTACT_ID", Op: "=", Value: "12"}}}) {
		t.Error("all hold, no match")
	}
	if matches(it, [][]emailCond{{{Field: "CATEGORY_ID", Op: "=", Value: "27"}, {Field: "CONTACT_ID", Op: "=", Value: "13"}}}) {
		t.Error("another contact matched")
	}
	if !matches(it, [][]emailCond{{{Field: "CONTACT_ID", Op: "=", Value: "13"}}, {{Field: "UF_CRM_13_1786430297", Op: "=", Value: "157"}}}) {
		t.Error("the second group holds, no match")
	}
}
