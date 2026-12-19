package forms_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type formOut struct {
	Started         bool           `json:"started"`
	Answers         map[string]any `json:"answers"`
	Done            []int          `json:"done"`
	SubmittedAt     *string        `json:"submittedAt"`
	VisaSubmittedAt *string        `json:"visaSubmittedAt"`
}

func TestStudentForm(t *testing.T) {
	e := testutil.Open(t)
	student, _ := e.SeedStudent(t, "test", "Form")
	tok := e.Token(t, student)

	read := func(path string) (formOut, map[string]any) {
		t.Helper()
		res := e.Do(t, http.MethodGet, path, tok, nil)
		if res.Code != http.StatusOK {
			t.Fatalf("GET %s: %d %s", path, res.Code, res.Body)
		}
		var f formOut
		var raw map[string]any
		_ = json.Unmarshal(res.Body.Bytes(), &f)
		_ = json.Unmarshal(res.Body.Bytes(), &raw)
		return f, raw
	}
	put := func(body map[string]any) formOut {
		t.Helper()
		res := e.Do(t, http.MethodPut, "/v1/me/form", tok, body)
		if res.Code != http.StatusOK {
			t.Fatalf("PUT: %d %s", res.Code, res.Body)
		}
		var f formOut
		_ = json.Unmarshal(res.Body.Bytes(), &f)
		return f
	}

	if f, _ := read("/v1/me/form"); f.Started {
		t.Fatalf("new student: want not started, got %+v", f)
	}
	if _, me := read("/v1/me"); me["formStartedAt"] != nil {
		t.Fatalf("profile: formStartedAt before the first save: %v", me["formStartedAt"])
	}

	sections := []map[string]any{{"title": "Хувийн мэдээлэл", "fields": []map[string]any{{"key": "name", "label": "Нэр"}}}}
	f := put(map[string]any{"answers": map[string]any{"name": "test Form", "times": []string{"Өглөө", "Орой"}}, "sections": sections, "done": []int{0}})
	if !f.Started || f.Answers["name"] != "test Form" || len(f.Done) != 1 || f.SubmittedAt != nil {
		t.Fatalf("first save: %+v", f)
	}
	if _, me := read("/v1/me"); me["formStartedAt"] == nil || me["formSubmittedAt"] != nil {
		t.Fatalf("profile after the first save: started %v, submitted %v", me["formStartedAt"], me["formSubmittedAt"])
	}

	// Sending keeps the first time; a later save without submit doesn't clear it.
	f = put(map[string]any{"answers": map[string]any{"name": "test Form"}, "sections": sections, "done": []int{0, 1}, "submit": "info"})
	if f.SubmittedAt == nil {
		t.Fatal("submit: no submittedAt")
	}
	first := *f.SubmittedAt
	f = put(map[string]any{"answers": map[string]any{"name": "test Form 2"}, "sections": sections, "done": []int{0, 1}, "submit": "info"})
	if f.SubmittedAt == nil || *f.SubmittedAt != first || f.Answers["name"] != "test Form 2" {
		t.Fatalf("second submit: %+v (first %s)", f, first)
	}
	if _, me := read("/v1/me"); me["formSubmittedAt"] == nil {
		t.Fatal("profile: formSubmittedAt not set")
	}

	bad := []map[string]any{
		{"answers": map[string]any{"name": 3}, "sections": sections, "done": []int{}},
		{"answers": map[string]any{"name": strings.Repeat("я", 1001)}, "sections": sections, "done": []int{}},
		{"answers": map[string]any{}, "sections": sections, "done": []int{4}},
		{"answers": map[string]any{}, "sections": sections, "done": []int{}, "submit": "other"},
	}
	for i, b := range bad {
		if res := e.Do(t, http.MethodPut, "/v1/me/form", tok, b); res.Code != http.StatusBadRequest {
			t.Errorf("bad body %d: %d %s", i, res.Code, res.Body)
		}
	}

	// Another student sees only their own form.
	other, _ := e.SeedStudent(t, "test", "Other")
	res := e.Do(t, http.MethodGet, "/v1/me/form", e.Token(t, other), nil)
	var o formOut
	_ = json.Unmarshal(res.Body.Bytes(), &o)
	if res.Code != http.StatusOK || o.Started {
		t.Fatalf("other student: %d %+v", res.Code, o)
	}
}

// Sending from the documents screen waits for every required document, except on test accounts.
func TestSubmitNeedsDocuments(t *testing.T) {
	e := testutil.Open(t)
	sections := []map[string]any{}
	submit := func(id, part string) int {
		t.Helper()
		tok := e.Token(t, id)
		// The first save opens the document box (step 3), then the submit.
		e.Do(t, http.MethodPut, "/v1/me/form", tok, map[string]any{"answers": map[string]any{}, "sections": sections, "done": []int{}})
		return e.Do(t, http.MethodPut, "/v1/me/form", tok, map[string]any{"answers": map[string]any{}, "sections": sections, "done": []int{0, 1, 2, 3}, "submit": part}).Code
	}

	lang, _ := e.SeedStudent(t, "test", "Language")
	e.Exec(t, `update app.students set group_id = 'language' where account_id = $1`, lang)
	if code := submit(lang, "info"); code != http.StatusConflict {
		t.Fatalf("language, nothing uploaded: %d, want 409", code)
	}

	higher, _ := e.SeedStudent(t, "test", "Higher")
	e.Exec(t, `update app.students set group_id = 'higher', apply_from = 'mn' where account_id = $1`, higher)
	if code := submit(higher, "info"); code != http.StatusOK {
		t.Fatalf("higher-ed step 3 (documents come in step 4): %d, want 200", code)
	}
	if code := submit(higher, "visa"); code != http.StatusConflict {
		t.Fatalf("higher-ed step 4, nothing uploaded: %d, want 409", code)
	}

	seeded, _ := e.SeedStudent(t, "test", "Seeded")
	e.Exec(t, `update app.students set group_id = 'language', demo_journey_step = 3 where account_id = $1`, seeded)
	if code := submit(seeded, "info"); code != http.StatusOK {
		t.Fatalf("seed-demo account: %d, want 200", code)
	}

	example, _ := e.SeedStudent(t, "test", "Example")
	e.Exec(t, `update app.students set group_id = 'language' where account_id = $1`, example)
	e.Exec(t, `update app.accounts set email = $2 where id = $1`, example, "test."+example[:8]+"@example.com")
	if code := submit(example, "info"); code != http.StatusOK {
		t.Fatalf("@example.com account: %d, want 200", code)
	}
}
