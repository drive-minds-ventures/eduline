package crm

// The portal's pipelines, stages and fields (apps/admin/shared/portal.ts): the export snapshot
// (data/portal.json), refreshed with live names and options from Bitrix24 by live.go.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

//go:embed data/portal.json
var portalJSON []byte

type Stage struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Sort      int     `json:"sort"`
	Color     *string `json:"color"`
	Semantics string  `json:"semantics"` // process | success | failure
}

type Pipeline struct {
	EntityTypeID int     `json:"entityTypeId"`
	CategoryID   int     `json:"categoryId"`
	Name         string  `json:"name"`
	Stages       []Stage `json:"stages"`
}

type Item struct {
	ID    string `json:"id"`
	Value string `json:"value"`
}

type FieldDef struct {
	Label     string `json:"label"`
	Type      string `json:"type"`
	Multiple  bool   `json:"multiple"`
	Mandatory bool   `json:"mandatory"`
	Items     []Item `json:"items,omitempty"`
	IblockID  int    `json:"iblockId,omitempty"`
	Readonly  *bool  `json:"readonly,omitempty"`
}

// Portal is the shape the dashboard's web app reads from /portal. Parts Go doesn't use yet stay raw.
type Portal struct {
	GeneratedFrom string                            `json:"generatedFrom,omitempty"`
	GeneratedAt   string                            `json:"generatedAt,omitempty"`
	Types         map[string]json.RawMessage        `json:"types"`
	Pipelines     []Pipeline                        `json:"pipelines"`
	Fields        map[string]map[string]*FieldDef   `json:"fields"`
	Required      map[string]map[string][][2]string `json:"required"`
	Cards         json.RawMessage                   `json:"cards"`
	Triggers      json.RawMessage                   `json:"triggers,omitempty"`
}

// Snapshot returns a fresh copy of the export snapshot (callers may change it).
func Snapshot() *Portal {
	var p Portal
	if err := json.Unmarshal(portalJSON, &p); err != nil {
		panic(fmt.Sprintf("crm: data/portal.json: %v", err))
	}
	p.plainNames()
	return &p
}

// plainLabels: fields whose name in Bitrix24 is an English word that doesn't say what to write.
// "<entity type>/<code>": {Bitrix24's name, ours}.
var plainLabels = map[string][2]string{
	"1046/UF_CRM_11_1786349816": {"Comment", "Шуудангийн тухай тэмдэглэл"},
	"1046/UF_CRM_11_1786435762": {"Сургуулийн урилга file", "Сургуулийн урилга (файл)"},
	"1046/UF_CRM_11_1787555566": {"Visa-ийн илгээсэн материал", "Визийн илгээсэн материал"},
}

// plainNames puts our names on plainLabels' fields, unless the field was renamed in Bitrix24 since: then its new
// name stays.
func (p *Portal) plainNames() {
	for key, name := range plainLabels {
		et, code, _ := strings.Cut(key, "/")
		if f := p.Fields[et][code]; f != nil && f.Label == name[0] {
			f.Label = name[1]
		}
	}
}

// sharedSnapshot is the snapshot decoded once, for code that runs per record and only reads it. Never change it.
var sharedSnapshot = sync.OnceValue(Snapshot)

func (p *Portal) PipelineOf(et, cat int) *Pipeline {
	for i := range p.Pipelines {
		if p.Pipelines[i].EntityTypeID == et && p.Pipelines[i].CategoryID == cat {
			return &p.Pipelines[i]
		}
	}
	return nil
}

func (p *Portal) PipelineOfStage(stageID string) *Pipeline {
	for i := range p.Pipelines {
		for _, s := range p.Pipelines[i].Stages {
			if s.ID == stageID {
				return &p.Pipelines[i]
			}
		}
	}
	return nil
}

func (pipe *Pipeline) stage(id string) *Stage {
	for i := range pipe.Stages {
		if pipe.Stages[i].ID == id {
			return &pipe.Stages[i]
		}
	}
	return nil
}

func (p *Portal) StageOf(stageID string) *Stage {
	if pipe := p.PipelineOfStage(stageID); pipe != nil {
		return pipe.stage(stageID)
	}
	return nil
}

// askedTooEarly: Bitrix24 asks for these two on the way into 1.9 ДОТУУР БАЙРНЫ ТӨЛБӨР, but the invoice and the receipt
// only come during it. The stage's own trigger waits for the newer receipt field (UF_CRM_9_DORM_RECEIPT) before it
// moves the student on, so nothing is skipped. The same rule is ASKED_TOO_EARLY in apps/admin/shared/portal.ts.
func askedTooEarly(code, stageID string) bool {
	return stageID == "DT1042_19:UC_C8L9ZE" && (code == "UF_CRM_9_1787827791660" || code == "UF_CRM_9_1787827811776")
}

// RequiredAt lists the codes required while an item sits in stageID (Bitrix24 "required from stage X to Y"),
// plus always-required fields, minus retired and robot fields. Order is not meaningful.
func (p *Portal) RequiredAt(et, cat int, stageID string) []string {
	out := []string{}
	add := func(code string) {
		if !slices.Contains(out, code) {
			out = append(out, code)
		}
	}
	if pipe := p.PipelineOf(et, cat); pipe != nil {
		if here := pipe.stage(stageID); here != nil {
			for code, ranges := range p.Required[strconv.Itoa(et)+":"+strconv.Itoa(cat)] {
				for _, rg := range ranges {
					a, b := pipe.stage(rg[0]), pipe.stage(rg[1])
					if a == nil || b == nil {
						continue
					}
					// A failure stage is only covered by ranges that name failure stages; the progress range
					// covers process + success.
					if (here.Semantics == "failure") != (a.Semantics == "failure") {
						continue
					}
					if here.Sort >= min(a.Sort, b.Sort) && here.Sort <= max(a.Sort, b.Sort) && !askedTooEarly(code, stageID) {
						add(code)
					}
				}
			}
		}
	}
	defs := p.Fields[strconv.Itoa(et)]
	if et == 2 {
		for _, code := range rules.ContractFields[stageID] {
			if defs[code] != nil {
				add(code)
			}
		}
	}
	for code, f := range defs {
		if f.Mandatory {
			add(code)
		}
	}
	return slices.DeleteFunc(out, func(code string) bool { return IsHiddenField(defs[code]) })
}

// NextStage is the next process stage after the current one by sort order, skipping side entrances.
func NextStage(pipe *Pipeline, stageID string) *Stage {
	return nextStageSkipping(pipe, stageID, nil)
}

// SensitiveGroup says which sensitive group a field belongs to ("" = none). Checkbox fields
// (document checklists) are never sensitive. Port of apps/admin/shared/sensitive.ts.
func SensitiveGroup(code, label, typ string) string {
	if g := rules.Sensitive.Codes[code]; g != "" {
		return g
	}
	if typ == "boolean" {
		return ""
	}
	for _, p := range sensitivePatterns {
		if p.re.MatchString(label) {
			return p.group
		}
	}
	return ""
}

// IsHiddenField: retired fields, fields replaced by others, and robot bookkeeping are never shown,
// filtered on or asked for. Port of isHiddenField in apps/admin/shared/fieldmeta.ts.
func IsHiddenField(def *FieldDef) bool {
	if def == nil {
		return false
	}
	if retiredRe.MatchString(def.Label) {
		return true
	}
	for _, re := range robotLabelRes {
		if re.MatchString(def.Label) {
			return true
		}
	}
	vals := make([]string, len(def.Items))
	for i, it := range def.Items {
		vals[i] = strings.ToLower(strings.TrimFunc(it.Value, isJSSpace))
	}
	for _, set := range hiddenItemSets {
		if len(vals) != len(set) {
			continue
		}
		all := true
		for _, re := range set {
			if !slices.ContainsFunc(vals, re.MatchString) {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}

// isJSSpace is what JavaScript's String.prototype.trim removes.
func isJSSpace(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' }

// HiddenCodes: the sensitive fields of an entity type this persona may not see.
func HiddenCodes(p *Portal, persona Persona, et int) map[string]bool {
	allowed := SensitiveGroupsFor(persona)
	out := map[string]bool{}
	for code, f := range p.Fields[strconv.Itoa(et)] {
		if g := SensitiveGroup(code, f.Label, f.Type); g != "" && !slices.Contains(allowed, g) {
			out[code] = true
		}
	}
	return out
}
