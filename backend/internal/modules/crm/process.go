package crm

// How Bitrix24 moves a student on by itself (apps/admin/shared/process.ts). Most stage changes in this portal are
// made by automation triggers ("when this field says Тийм, move the card on"), read from the configuration export
// into the portal snapshot. A stage move from the dashboard follows the same rules: a consultant can't move a
// student somewhere the trigger's guard rules out (managers can). testdata/rule-cases.json "entry" keeps this
// port and the TypeScript in step.

import (
	"encoding/json"
	"slices"
	"strconv"
)

// Trigger is one Bitrix24 automation trigger from the export.
type Trigger struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	ET   int    `json:"et"`
	Code string `json:"code"`
	To   string `json:"to"`
	When []struct {
		Field string  `json:"field"`
		Op    string  `json:"op"`
		Value *string `json:"value,omitempty"`
	} `json:"when"`
}

// Need is a field the trigger waits for: filled in, or (with Value) set to that list option.
type Need struct {
	Code  string  `json:"code"`
	Value *string `json:"value,omitempty"`
}

// Guard: the trigger fires only while the field is NOT this option.
type Guard struct {
	Code  string `json:"code"`
	Value string `json:"value"`
}

type EntryRule struct {
	Trigger Trigger
	Need    []Need
	Guards  []Guard
	ByForms bool // the trigger waits for an answer eduline-forms writes (the signed contract)
}

// formsOwned: fields the eduline-forms worker owns (contract confirmation, personal form links). The dashboard
// never asks for them or writes them, except on test students and in demo mode.
func isFormsOwned(code string) bool { return slices.Contains(rules.FormsOwned, code) }

var followedOps = map[string]bool{"=": true, "!=": true, "!empty": true, "empty": true}

func (p *Portal) triggers() []Trigger {
	var out []Trigger
	if len(p.Triggers) > 0 {
		_ = json.Unmarshal(p.Triggers, &out)
	}
	return out
}

// entryRule is the one trigger that moves a record of type et into stage `to` (coming from `from` when known).
// nil when no trigger leads there, or when several do (different paths: the person picks).
func entryRule(p *Portal, et int, to, from string) *EntryRule {
	var found []Trigger
	for _, t := range p.triggers() {
		if t.ET != et || t.To != to {
			continue
		}
		fits := true
		for _, w := range t.When {
			if w.Field == "STAGE_ID" {
				if from != "" {
					v := ""
					if w.Value != nil {
						v = *w.Value
					}
					fits = (w.Op == "!=") == (v != from)
				}
				break
			}
		}
		if fits {
			found = append(found, t)
		}
	}
	if len(found) != 1 {
		return nil
	}
	t := found[0]
	conds := t.When[:0:0]
	for _, w := range t.When {
		if w.Field != "STAGE_ID" {
			conds = append(conds, w)
		}
	}
	for _, w := range conds {
		if !followedOps[w.Op] {
			return nil
		}
	}
	// The export flattens "any of" groups into one list; a field that must equal two values at once is one of those.
	for _, a := range conds {
		for _, b := range conds {
			if a.Op == "=" && b.Op == "=" && a.Field == b.Field && !sameValue(a.Value, b.Value) {
				return nil
			}
		}
	}
	defs := p.Fields[strconv.Itoa(et)]
	typeOf := func(code string) string {
		if d := defs[code]; d != nil {
			return d.Type
		}
		return ""
	}
	// "seats = 0" and other number comparisons are counters Bitrix24 keeps, not an answer someone gives.
	for _, w := range conds {
		if w.Op == "=" && w.Value != nil && typeOf(w.Field) != "enumeration" && typeOf(w.Field) != "boolean" {
			return nil
		}
	}
	r := &EntryRule{Trigger: t, Need: []Need{}, Guards: []Guard{}}
	for _, w := range conds {
		if isFormsOwned(w.Field) {
			r.ByForms = true
		}
		if isFormsOwned(w.Field) || slices.ContainsFunc(r.Need, func(n Need) bool { return n.Code == w.Field }) {
			continue
		}
		switch w.Op {
		case "!empty":
			r.Need = append(r.Need, Need{Code: w.Field})
		case "=":
			v := w.Value
			if v == nil && typeOf(w.Field) == "boolean" { // a yes/no field exported without its value means "= Y"
				y := "Y"
				v = &y
			}
			r.Need = append(r.Need, Need{Code: w.Field, Value: v})
		}
	}
	for _, w := range conds {
		if w.Op == "!=" && w.Value != nil && !isFormsOwned(w.Field) {
			r.Guards = append(r.Guards, Guard{Code: w.Field, Value: *w.Value})
		}
	}
	return r
}

func sameValue(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// asList: a field's value as a list of strings, empty parts dropped (JS String()).
func asList(v any) []string {
	vals, ok := v.([]any)
	if !ok {
		vals = []any{v}
	}
	var out []string
	for _, x := range vals {
		if x == nil || x == "" {
			continue
		}
		out = append(out, jsString(x))
	}
	return out
}

// guardsBroken: the guards this record breaks; Bitrix24 would never move it there by itself.
func guardsBroken(r *EntryRule, values map[string]any) []Guard {
	if r == nil {
		return nil
	}
	var out []Guard
	for _, g := range r.Guards {
		if slices.Contains(asList(values[g.Code]), g.Value) {
			out = append(out, g)
		}
	}
	return out
}

// systemTypes: the types of the non-UF fields (shared/portal.ts SYSTEM_FIELDS).
var systemTypes = map[string]string{
	"TITLE": "string", "ASSIGNED_BY_ID": "employee", "COMMENTS": "text", "OPPORTUNITY": "money",
	"SOURCE_DESCRIPTION": "text", "BEGINDATE": "date", "CLOSEDATE": "date",
}

// systemLabels: the dashboard's names for the non-UF fields, for the change log.
var systemLabels = map[string]string{
	"TITLE": "Нэр", "ASSIGNED_BY_ID": "Хариуцагч", "COMMENTS": "Тайлбар", "OPPORTUNITY": "Дүн",
	"SOURCE_DESCRIPTION": "Эх сурвалжийн тайлбар", "BEGINDATE": "Эхэлсэн", "CLOSEDATE": "Дуусах",
}

// fieldValue: a field's value on a crm.item.get item (useOriginalUfNames=Y).
func fieldValue(it item, code string) any {
	if key, ok := systemFields[code]; ok {
		return it[key]
	}
	return it[code]
}

// stageGaps: the required fields still empty for moving the item to stageID: its own, and the contract stage's when the
// move passes it (contract_info.go; contract is the pipeline's contract stage, contractStageOf). after is the item with what goes along with the move.
func stageGaps(p *Portal, et int, it, after item, contract, stageID string) []string {
	out := missingFor(p, et, after, stageID)
	if entersContract(p, et, it, contract, stageID) {
		needs := missingFor(p, et, after, contract)
		if def := contractStages[int(num(it["categoryId"]))]; contract != def {
			// A stage picked in Settings → Stages needs what the contract always needs (rules.ContractFields is by stage).
			needs = append(needs, missingOf(p, et, after, rules.ContractFields[def])...)
		}
		for _, code := range needs {
			if !slices.Contains(out, code) {
				out = append(out, code)
			}
		}
	}
	return out
}

// hiddenGaps: by stage, the names of the empty required fields this person may not see. They can't fill them in, so the
// move sheet says who must before the move is tried. Names only: never a value, and never a field that is filled in.
func hiddenGaps(p *Portal, et int, it item, contract string, hidden map[string]bool) map[string][]string {
	out := map[string][]string{}
	pipe := p.PipelineOf(et, int(num(it["categoryId"])))
	if pipe == nil {
		return out
	}
	for _, s := range pipe.Stages {
		for _, code := range stageGaps(p, et, it, it, contract, s.ID) {
			if !hidden[code] {
				continue
			}
			label := code
			if d := p.Fields[strconv.Itoa(et)][code]; d != nil && d.Label != "" {
				label = d.Label
			}
			out[s.ID] = append(out[s.ID], label)
		}
		slices.Sort(out[s.ID])
	}
	return out
}

// missingFor: empty fields that must be filled before moving the item to stageID.
func missingFor(p *Portal, et int, it item, stageID string) []string {
	return missingOf(p, et, it, p.RequiredAt(et, int(num(it["categoryId"])), stageID))
}

// missingOf: the fields among codes that are still empty.
func missingOf(p *Portal, et int, it item, codes []string) []string {
	defs := p.Fields[strconv.Itoa(et)]
	var out []string
	for _, code := range codes {
		typ := systemTypes[code]
		if d := defs[code]; d != nil {
			typ = d.Type
		}
		if isEmpty(fieldValue(it, code), typ) {
			out = append(out, code)
		}
	}
	return out
}
