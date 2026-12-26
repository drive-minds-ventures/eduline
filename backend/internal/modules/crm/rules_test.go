package crm

// The TypeScript rules (apps/admin/shared) computed testdata/rule-cases.json; Go must give the same answers.
// If this fails after `npm run export-rules`, port the TypeScript change to this package.

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type ruleCases struct {
	Personas []struct {
		Teams           []string `json:"teams"`
		Role            Role     `json:"role"`
		BitrixUserID    *int64   `json:"bitrixUserId"`
		HideRefunds     string   `json:"hideRefunds"`
		Scopes          []Scope  `json:"scopes"`
		SensitiveGroups []string `json:"sensitiveGroups"`
	} `json:"personas"`
	Perms struct {
		Rows [][]any `json:"rows"`
	} `json:"perms"`
	Sensitive [][]any `json:"sensitive"`
	Hidden    []struct {
		Label  string
		Items  []Item
		Hidden bool
	} `json:"-"`
	HiddenRaw [][]json.RawMessage `json:"hidden"`
	Stages    []struct {
		ET       int      `json:"et"`
		Cat      int      `json:"cat"`
		Stage    string   `json:"stage"`
		Required []string `json:"required"`
		Next     *string  `json:"next"`
	} `json:"stages"`
}

func loadCases(t *testing.T) ruleCases {
	t.Helper()
	b, err := os.ReadFile("testdata/rule-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var c ruleCases
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func (c ruleCases) persona(i int) Persona {
	p := c.Personas[i]
	return Persona{Email: "case@test.local", Name: "Case", Teams: p.Teams, Role: p.Role, BitrixUserID: p.BitrixUserID, HideRefunds: p.HideRefunds}
}

func TestScopesAndSensitiveGroupsMatchTypeScript(t *testing.T) {
	c := loadCases(t)
	for i, want := range c.Personas {
		p := c.persona(i)
		if got := ScopesFor(p); !reflect.DeepEqual(got, want.Scopes) {
			t.Errorf("ScopesFor(%v %s):\n got %+v\nwant %+v", p.Teams, p.Role, got, want.Scopes)
		}
		if got := SensitiveGroupsFor(p); !reflect.DeepEqual(got, want.SensitiveGroups) {
			t.Errorf("SensitiveGroupsFor(%v %s) = %v, want %v", p.Teams, p.Role, got, want.SensitiveGroups)
		}
	}
}

func TestCanReadCanEditMatchTypeScript(t *testing.T) {
	c := loadCases(t)
	if len(c.Perms.Rows) < 1000 {
		t.Fatalf("only %d permission cases; the export is broken", len(c.Perms.Rows))
	}
	bad := 0
	for _, row := range c.Perms.Rows {
		p := c.persona(int(row[0].(float64)))
		r := RecordRef{EntityTypeID: int(row[1].(float64)), CategoryID: int(row[2].(float64))}
		if s, ok := row[3].(string); ok {
			r.StageID = s
		}
		if a, ok := row[4].(float64); ok {
			id := int64(a)
			r.AssignedByID = &id
		}
		if len(row) > 7 {
			if v, ok := row[7].(map[string]any); ok {
				r.Values = v
			}
		}
		read, edit := row[5].(bool), row[6].(bool)
		if CanRead(p, r) != read || CanEdit(p, r) != edit {
			bad++
			if bad <= 20 {
				t.Errorf("%v %s on %+v: canRead %v canEdit %v, TypeScript says %v %v",
					p.Teams, p.Role, r, CanRead(p, r), CanEdit(p, r), read, edit)
			}
		}
	}
	if bad > 20 {
		t.Errorf("… and %d more", bad-20)
	}
}

func TestSensitiveFieldsMatchTypeScript(t *testing.T) {
	c := loadCases(t)
	for _, row := range c.Sensitive {
		code, label, typ := row[0].(string), row[1].(string), row[2].(string)
		want, _ := row[3].(string)
		if got := SensitiveGroup(code, label, typ); got != want {
			t.Errorf("SensitiveGroup(%s, %q, %s) = %q, TypeScript says %q", code, label, typ, got, want)
		}
	}
}

func TestHiddenFieldsMatchTypeScript(t *testing.T) {
	c := loadCases(t)
	for _, row := range c.HiddenRaw {
		var def FieldDef
		var want bool
		_ = json.Unmarshal(row[0], &def.Label)
		_ = json.Unmarshal(row[1], &def.Items)
		_ = json.Unmarshal(row[2], &want)
		if got := IsHiddenField(&def); got != want {
			t.Errorf("IsHiddenField(%q, %v) = %v, TypeScript says %v", def.Label, def.Items, got, want)
		}
	}
}

func TestRequiredAndNextStageMatchTypeScript(t *testing.T) {
	c := loadCases(t)
	p := Snapshot()
	for _, s := range c.Stages {
		got := p.RequiredAt(s.ET, s.Cat, s.Stage)
		slices.Sort(got)
		if !reflect.DeepEqual(got, s.Required) {
			t.Errorf("RequiredAt(%d, %d, %s) = %v, TypeScript says %v", s.ET, s.Cat, s.Stage, got, s.Required)
		}
		next := NextStage(p.PipelineOf(s.ET, s.Cat), s.Stage)
		if (next == nil) != (s.Next == nil) || (next != nil && next.ID != *s.Next) {
			t.Errorf("NextStage(%d, %d, %s) = %v, TypeScript says %v", s.ET, s.Cat, s.Stage, next, s.Next)
		}
	}
}

// JavaScript's \s matches no-break and thin spaces; Go's doesn't. The translation must keep the JS meaning.
func TestJSRegexTranslation(t *testing.T) {
	re := mustJS(jsRegex{Source: `ашиглалтаас\s*гарах`, Flags: "i"})
	for _, s := range []string{"ашиглалтаас гарах", "АШИГЛАЛТААС ГАРАХ", "ашиглалтаас гарах", "ашиглалтаасгарах"} {
		if !re.MatchString(s) {
			t.Errorf("%q should match", s)
		}
	}
	cls := mustJS(jsRegex{Source: `a[\s,]b`})
	if !cls.MatchString("a b") || !cls.MatchString("a,b") {
		t.Error(`[\s,] should keep JavaScript's spaces`)
	}
	if _, err := jsRegexToGo(jsRegex{Source: `\bx`}); err == nil {
		t.Error(`\b must be refused: JavaScript's is ASCII-only, Go's is too, but the intent is usually Unicode`)
	}
}

func TestEntryRulesMatchTypeScript(t *testing.T) {
	b, err := os.ReadFile("testdata/rule-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Entry [][]json.RawMessage `json:"entry"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Entry) == 0 {
		t.Fatal("no entry cases: run npm run export-rules in apps/admin")
	}
	type want struct {
		Trigger int     `json:"trigger"`
		Need    []Need  `json:"need"`
		Guards  []Guard `json:"guards"`
		ByForms bool    `json:"byForms"`
	}
	p := Snapshot()
	for _, row := range c.Entry {
		var et int
		var to string
		var from *string
		var w *want
		_ = json.Unmarshal(row[0], &et)
		_ = json.Unmarshal(row[1], &to)
		_ = json.Unmarshal(row[2], &from)
		_ = json.Unmarshal(row[3], &w)
		f := ""
		if from != nil {
			f = *from
		}
		got := entryRule(p, et, to, f)
		if (got == nil) != (w == nil) {
			t.Errorf("entryRule(%d, %s, %q): got %v, want %v", et, to, f, got, w)
			continue
		}
		if got == nil {
			continue
		}
		g := want{Trigger: got.Trigger.ID, Need: got.Need, Guards: got.Guards, ByForms: got.ByForms}
		if !reflect.DeepEqual(g, *w) {
			t.Errorf("entryRule(%d, %s, %q):\n got %+v\nwant %+v", et, to, f, g, *w)
		}
	}
}

// A team the table hides everything from still says so: left out, the dashboard would fall back to the defaults.
func TestPersonaSaysNoSensitiveGroups(t *testing.T) {
	raw, err := json.Marshal(Persona{Sensitive: []string{}})
	if err != nil || !strings.Contains(string(raw), `"sensitive":[]`) {
		t.Fatalf("%s %v", raw, err)
	}
}
