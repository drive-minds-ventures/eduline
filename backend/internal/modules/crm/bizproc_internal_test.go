package crm

import (
	"strings"
	"testing"
	"time"
)

// Every stage our app can run has only steps the engine does, e-mails it has, and values and pauses it can work out.
func TestBizprocDataIsRunnable(t *testing.T) {
	supported := map[string]bool{"seq": true, "par": true, "if": true, "branch": true, "set": true, "move": true, "email": true,
		"wait": true, "create": true, "todo": true, "responsible": true}
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, ruleZone)
	ref := func(object, path string, _ bool) (any, error) {
		switch object {
		case "System":
			return now, nil
		case "Document":
			return "2026-12-24T10:00:00+03:00", nil // a date, so pauses and dateadd can be worked out
		}
		t.Errorf("{=%s:%s}", object, path)
		return nil, nil
	}
	runs, stays := 0, 0
	for _, p := range bizprocPipelines() {
		for _, tpl := range p.Templates {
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
			var walk func([]bpNode)
			walk = func(nodes []bpNode) {
				for _, n := range nodes {
					where := func(msg string, args ...any) {
						t.Helper()
						t.Errorf("template %d (%s) step %s %q: "+msg, append([]any{tpl.ID, tpl.Stage, n.ID, n.Title}, args...)...)
					}
					if !supported[n.Type] {
						where("type %s", n.Type)
					}
					if n.Type == "branch" && n.When != nil {
						for _, g := range *n.When {
							for _, c := range g {
								if !strings.Contains("= != > < >= <= empty !empty", c.Op) || len(c.Value) == 32 && !strings.ContainsAny(c.Value, "ghijklmnopqrstuvwxyz") {
									where("condition %v (an XML_ID not turned into an option id?)", c)
								}
							}
						}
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
					if n.Type == "todo" || n.Type == "responsible" {
						if _, err := bpValue(n.To, ref); err != nil {
							where("to: %v", err)
						}
					}
					walk(n.Do)
					walk(n.Branches)
				}
			}
			walk(tpl.Tree)
		}
	}
	if runs == 0 {
		t.Fatalf("%d stages run here, %d stay with Bitrix24", runs, stays)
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
