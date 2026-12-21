package crm

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The forms came from eduline-forms. testdata/forms holds what its own code gives (made with its src/forms/*.js and
// engine.js, 21 Dec 2026): the three schemas, and the engine's answers for a set of cases. The Go port must give the same.

var formsNow = time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)

func roundTrip(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}

func TestFormSchemasMatchEdulineForms(t *testing.T) {
	for _, slug := range formSlugs {
		b, err := os.ReadFile("testdata/forms/" + slug + ".json")
		if err != nil {
			t.Fatal(err)
		}
		// The link to the Сөүл form is ours now.
		b = []byte(strings.ReplaceAll(string(b), `"/f/seoul"`, `"/v1/forms/seoul"`))
		var want any
		if err := json.Unmarshal(b, &want); err != nil {
			t.Fatal(err)
		}
		got := roundTrip(t, regForms[slug].schema(formEnv{PrivacyURL: "PRIVACY_URL", LangSchools: []string{"LANG_SCHOOLS"}}, formsNow))
		if !reflect.DeepEqual(got, want) {
			gb, _ := json.MarshalIndent(got, "", " ")
			t.Errorf("%s: schema differs from eduline-forms'\n%s", slug, gb)
		}
	}
}

func TestFormEngineMatchesEdulineForms(t *testing.T) {
	var data struct {
		Phones []struct {
			CC, N string
			R     map[string]string
		}
		Emails []struct {
			E string
			R map[string]string
		}
		Cases []struct {
			Slug    string
			Raw     map[string]any
			Answers map[string]any
			Errors  map[string]string
			Build   map[string]any
		}
	}
	readJSON(t, "testdata/forms/engine-cases.json", &data)
	for _, p := range data.Phones {
		got, e := normalizePhone(p.CC, p.N)
		want := p.R
		if e != "" {
			if want["error"] != e {
				t.Errorf("phone %s %q: error %q, want %v", p.CC, p.N, e, want)
			}
		} else if want["e164"] != got.E164 || want["national"] != got.National || want["cc"] != got.CC {
			t.Errorf("phone %s %q: %+v, want %v", p.CC, p.N, got, want)
		}
	}
	for _, x := range data.Emails {
		v, e := normalizeEmail(x.E)
		if x.R["error"] != e || x.R["value"] != v {
			t.Errorf("email %q: %q %q, want %v", x.E, v, e, x.R)
		}
	}
	for i, c := range data.Cases {
		def := regForms[c.Slug]
		s := def.schema(formEnv{PrivacyURL: "PRIVACY_URL", LangSchools: []string{"LANG_SCHOOLS"}}, formsNow)
		answers, errs := evaluateForm(s, c.Raw, formsNow)
		if !reflect.DeepEqual(errs, c.Errors) {
			t.Errorf("case %d (%s): errors %v, want %v", i, c.Slug, errs, c.Errors)
		}
		if got := roundTrip(t, answers); !reflect.DeepEqual(got, roundTrip(t, c.Answers)) {
			t.Errorf("case %d (%s): answers %v, want %v", i, c.Slug, got, c.Answers)
		}
		if c.Build == nil || len(errs) > 0 {
			continue
		}
		out := def.build(answers, s)
		delete(out.Deal, fConsultDate) // today's date
		want := c.Build
		if cat := want["categoryId"]; cat != itoaJS(out.CategoryID) || want["stageId"] != out.StageID || want["titleSuffix"] != out.TitleSuffix {
			t.Errorf("case %d: pipeline %d %s %s, want %v %v %v", i, out.CategoryID, out.StageID, out.TitleSuffix, cat, want["stageId"], want["titleSuffix"])
		}
		if !reflect.DeepEqual(roundTrip(t, out.Contact), want["contact"]) {
			t.Errorf("case %d: contact %v, want %v", i, out.Contact, want["contact"])
		}
		if !reflect.DeepEqual(roundTrip(t, out.Phone), want["phone"]) || out.Email != want["email"] {
			t.Errorf("case %d: phone/e-mail %v %s, want %v %v", i, out.Phone, out.Email, want["phone"], want["email"])
		}
		if wp, ok := want["parentPhone"]; ok != (out.ParentPhone != nil) || (ok && !reflect.DeepEqual(roundTrip(t, out.ParentPhone), wp)) {
			t.Errorf("case %d: parent phone %v, want %v", i, out.ParentPhone, wp)
		}
		// STAGE_ID in crm.deal names is stageId in ours.
		wantDeal := cleanFormFields(want["deal"].(map[string]any))
		if v, ok := wantDeal["STAGE_ID"]; ok {
			wantDeal["stageId"] = v
			delete(wantDeal, "STAGE_ID")
		}
		if got := roundTrip(t, cleanFormFields(out.Deal)); !reflect.DeepEqual(got, roundTrip(t, wantDeal)) {
			t.Errorf("case %d: deal %v, want %v", i, got, wantDeal)
		}
		var wantLookups []string
		for _, l := range want["lookups"].([]any) {
			m := l.(map[string]any)
			if name, ok := m["name"]; ok { // a list element
				wantLookups = append(wantLookups, m["field"].(string)+"="+name.(string))
				continue
			}
			names := []string{}
			for _, n := range m["names"].([]any) {
				names = append(names, n.(string))
			}
			wantLookups = append(wantLookups, m["field"].(string)+"="+strings.Join(names, ","))
		}
		var gotLookups []string
		for _, l := range out.Lookups {
			gotLookups = append(gotLookups, l.Field+"="+strings.Join(l.Names, ","))
		}
		if !reflect.DeepEqual(gotLookups, wantLookups) {
			t.Errorf("case %d: lookups %v, want %v", i, gotLookups, wantLookups)
		}
	}
}

func itoaJS(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestConsultantCode(t *testing.T) {
	taken := map[string]bool{"undrakh": true}
	for name, want := range map[string]string{
		"Ундрах Гантулга":   "undrakh-gantulga",
		"Хүслэн":            "khuslen",
		"Ө":                 "u-x",
		"":                  "consultant",
		"Эрдэнэ-Түвшин Бат": "erdene-tuvshin-bat",
	} {
		if got := consultantCode(name, func(s string) bool { return taken[s] }); got != want {
			t.Errorf("%q → %q, want %q", name, got, want)
		}
	}
	if got := consultantCode("Ундрах", func(s string) bool { return taken[s] }); got != "undrakh-2" {
		t.Errorf("taken code → %q", got)
	}
}
