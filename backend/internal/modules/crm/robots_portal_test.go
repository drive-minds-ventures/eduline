package crm

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Every stage, field and option the robots name exists on the portal (data/portal.json), and each goes with its own
// entity type: a field deleted or an option renumbered in Bitrix24 shows here after `npm run export-rules`, not as a
// robot that quietly does nothing. List elements (schools, programmes) aren't in portal.json, so they aren't checked.
func TestRobotsMatchThePortal(t *testing.T) {
	portal := Snapshot()
	// Stages of pipelines portal.json leaves out (Bitrix24's Default deal pipeline).
	stage := func(et, category int, id string) bool {
		pipe := portal.PipelineOf(et, category)
		return (pipe != nil && pipe.stage(id) != nil) || (et == 2 && category == 0)
	}
	seen := map[string]bool{}
	once := func(msg string) {
		if !seen[msg] {
			seen[msg] = true
			t.Error(msg)
		}
	}
	checked := 0
	all := bizprocPipelines()
	for _, f := range changeFlows { // the workflows on a change (robots_on_change.go) name fields and stages too
		p := bpPipeline{Pipeline: f.Key, EntityTypeID: f.EntityTypeID}
		for _, part := range f.Parts {
			p.Templates = append(p.Templates, bpTemplate{ID: f.Template, code: &codeStage{Template: f.Template, Run: part.Run}})
		}
		all = append(slices.Clone(all), p)
	}
	for _, s := range []string{stageInterview, stageMediationFee} {
		if portal.PipelineOf(spD2MN, 25).stage(s) == nil && portal.PipelineOf(spD2MN, 31).stage(s) == nil {
			t.Errorf("no stage %s", s)
		}
	}
	for _, p := range all {
		for i := range p.Templates {
			tpl := &p.Templates[i]
			at := strconv.Itoa(tpl.ID) + " " + tpl.Stage + ": "
			if tpl.Stage != "" && !stage(p.EntityTypeID, p.CategoryID, tpl.Stage) {
				once(at + "no such stage")
			}
			if tpl.code == nil {
				continue
			}
			field := func(et int, code string) *FieldDef {
				code = strings.TrimSuffix(code, "_PRINTABLE")
				if !strings.HasPrefix(code, "UF_") {
					return &FieldDef{}
				}
				checked++
				def := portal.Fields[strconv.Itoa(et)][code]
				if def == nil {
					once(at + strconv.Itoa(et) + " has no field " + code)
					return &FieldDef{}
				}
				return def
			}
			option := func(et int, code, value string) {
				def := field(et, code)
				if def.Type != "enumeration" || value == "" {
					return
				}
				for _, it := range def.Items {
					if it.ID == value {
						return
					}
				}
				once(at + code + " (" + strings.TrimSpace(def.Label) + ") has no option " + value)
			}
			ref := func(object, path string, _ bool) (any, error) {
				if object == "Document" && !strings.HasPrefix(path, "CONTACT.") {
					field(p.EntityTypeID, path)
				}
				return "2026-12-24T10:00:00+03:00", nil
			}
			// fields a robot writes on an item of et; plain numbers and texts in a list field must be its options.
			writes := func(et int, fields map[string]any) {
				for code, v := range fields {
					def := field(et, code)
					if s := bpText(v); def.Type == "enumeration" && !strings.Contains(s, "{=") {
						option(et, code, s)
					}
					if _, err := bpValue(v, ref); err != nil {
						once(at + code + ": " + err.Error())
					}
				}
			}
			check := &bpCheck{ref: ref, asked: map[string][]int{}}
			check.act = func(n bpNode) {
				switch n.Type {
				case "set":
					writes(p.EntityTypeID, n.Fields)
				case "move", "copy":
					category := n.Category
					if category == 0 {
						category = p.CategoryID
					}
					if !stage(p.EntityTypeID, category, n.Stage) {
						once(at + n.Type + " to " + n.Stage + ", which pipeline " + strconv.Itoa(category) + " doesn't have")
					}
				case "create":
					writes(n.EntityTypeID, n.Fields)
					category, _ := strconv.Atoi(bpText(n.Fields["CATEGORY_ID"]))
					if s := bpText(n.Fields["STAGE_ID"]); !stage(n.EntityTypeID, category, s) {
						once(at + "new item at " + s + ", which pipeline " + strconv.Itoa(category) + " doesn't have")
					}
				case "read", "update":
					writes(n.EntityTypeID, n.Fields)
					for _, code := range n.Read {
						field(n.EntityTypeID, code)
					}
					for _, g := range n.Filter {
						for _, c := range g {
							field(n.EntityTypeID, c.Field)
						}
					}
				}
				for _, s := range []string{n.Text, n.Due, n.Until, n.Name} {
					_, _ = bpValue(s, ref) // its fields; TestBizprocDataIsRunnable checks it can be worked out
				}
			}
			run := func(it item) {
				r := &bpRun{e: ruleEntry{ET: p.EntityTypeID, Item: it}, t: tpl, now: time.Now(), steps: map[string]bpStep{}, live: true, check: check}
				if err := tpl.code.Run(&robot{r: r}); err != nil {
					t.Errorf("%s%v", at, err)
				}
			}
			for _, school := range sampleSchools {
				check.school = school
				run(item{})
				asked := check.asked
				check.asked = map[string][]int{}
				for code, values := range asked {
					for _, v := range values {
						option(p.EntityTypeID, code, strconv.Itoa(v))
						run(item{code: strconv.Itoa(v)})
					}
				}
			}
		}
	}
	if checked < 200 {
		t.Fatalf("only %d fields checked", checked)
	}
}
