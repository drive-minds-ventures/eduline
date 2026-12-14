package schools_test

import (
	"encoding/json"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// The student app's university pages, as migration 00025 seeded them.
func TestUniversityPages(t *testing.T) {
	env := testutil.Open(t)
	sid, _ := env.SeedStudent(t, "Bat", "Dorj")
	tok := env.Token(t, sid)
	get := func(path string, want int, v any) {
		t.Helper()
		rec := env.Do(t, "GET", path, tok, nil)
		if rec.Code != want {
			t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body.String())
		}
		if v != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
				t.Fatal(err)
			}
		}
	}

	var list struct {
		Updated      string           `json:"updated"`
		Universities []map[string]any `json:"universities"`
	}
	get("/v1/universities", 200, &list)
	if len(list.Universities) != 79 || list.Updated != "2026-10-22" {
		t.Fatalf("%d pages, updated %q", len(list.Universities), list.Updated)
	}
	if u := list.Universities[0]; u["id"] == "" || u["name"] == "" || u["level"] == "" || u["slug"] == "" {
		t.Fatalf("first page: %v", u)
	}

	var detail struct {
		ID       string           `json:"id"`
		Overview map[string]any   `json:"overview"`
		Programs []map[string]any `json:"programs"`
		Tuition  []any            `json:"tuition"`
		Dorms    []any            `json:"dorms"`
	}
	get("/v1/universities/u-korea-university", 200, &detail)
	if detail.ID != "u-korea-university" || len(detail.Programs) == 0 || detail.Overview["University"] != "Korea University" || detail.Dorms == nil {
		t.Fatalf("Korea University: %+v", detail.Overview)
	}
	get("/v1/universities/u-nowhere", 404, nil)

	var fields struct {
		Fields map[string]map[string]any `json:"fields"`
	}
	get("/v1/study-fields", 200, &fields)
	if len(fields.Fields) != 118 || fields.Fields[detail.Programs[0]["field"].(string)] == nil {
		t.Fatalf("%d fields; first programme's field %v", len(fields.Fields), detail.Programs[0]["field"])
	}

	// Hiding a school hides its pages.
	t.Cleanup(func() { env.Exec(t, `update app.schools set published = true where slug = 'korea-university'`) })
	env.Exec(t, `update app.schools set published = false where slug = 'korea-university'`)
	get("/v1/universities", 200, &list)
	if len(list.Universities) != 77 {
		t.Fatalf("%d pages with Korea University hidden", len(list.Universities))
	}
	get("/v1/universities/g-korea-university", 404, nil)

	if rec := env.Do(t, "GET", "/v1/universities", "", nil); rec.Code != 401 {
		t.Fatalf("signed out: %d", rec.Code)
	}
}
