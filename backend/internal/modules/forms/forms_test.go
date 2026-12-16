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
