package schools_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func TestAdminSchools(t *testing.T) {
	env := testutil.Open(t)
	editor, _ := env.SeedStaff(t, auth.RoleEditor)
	tok := env.Token(t, editor)
	tag := uuid.NewString()[:8]
	var id string
	if err := env.Pool.QueryRow(t.Context(), `insert into app.schools (slug, name, city) values ($1, $2, 'Seoul') returning id`,
		"hidden-"+tag, "Hidden "+tag).Scan(&id); err != nil {
		t.Fatal(err)
	}
	type page struct {
		Items []struct {
			ID        string `json:"id"`
			Published bool   `json:"published"`
		} `json:"items"`
	}
	list := func(path string) page {
		t.Helper()
		rec := env.Do(t, "GET", path, tok, nil)
		if rec.Code != 200 {
			t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body.String())
		}
		var p page
		_ = json.Unmarshal(rec.Body.Bytes(), &p)
		return p
	}
	if p := list("/admin/v1/schools?q=" + tag); len(p.Items) != 1 || p.Items[0].Published {
		t.Fatalf("admin list should include the hidden school: %+v", p.Items)
	}
	if p := list("/v1/schools?q=" + tag); len(p.Items) != 0 {
		t.Fatalf("the app's list must not show a hidden school: %+v", p.Items)
	}
	if rec := env.Do(t, "PATCH", "/admin/v1/schools/"+id, tok, map[string]any{"published": true}); rec.Code != 200 {
		t.Fatalf("publish: %d %s", rec.Code, rec.Body.String())
	}
	if p := list("/v1/schools?q=" + tag); len(p.Items) != 1 {
		t.Fatalf("published school should be in the app's list: %+v", p.Items)
	}
	viewer, _ := env.SeedStaff(t, auth.RoleViewer)
	if rec := env.Do(t, "PATCH", "/admin/v1/schools/"+id, env.Token(t, viewer), map[string]any{"published": false}); rec.Code != 403 {
		t.Fatalf("viewer may not change schools: %d", rec.Code)
	}
}

// MU-6: a school added in the dashboard, and a page edited there, reach what the app reads.
func TestAdminAddAndEditSchool(t *testing.T) {
	env := testutil.Open(t)
	editor, _ := env.SeedStaff(t, auth.RoleEditor)
	tok := env.Token(t, editor)
	tag := uuid.NewString()[:8]
	// Leave the shared test database's app lists as they were.
	t.Cleanup(func() { env.Exec(t, `delete from app.schools where slug like $1`, "test-%"+tag+"%") })
	type detail struct {
		ID        string `json:"id"`
		Slug      string `json:"slug"`
		Published bool   `json:"published"`
		Pages     []struct {
			ID    string `json:"id"`
			Level string `json:"level"`
			Name  string `json:"name"`
		} `json:"pages"`
	}
	do := func(method, path string, body any, want int) detail {
		t.Helper()
		rec := env.Do(t, method, path, tok, body)
		if rec.Code != want {
			t.Fatalf("%s %s: %d, want %d: %s", method, path, rec.Code, want, rec.Body.String())
		}
		var d detail
		_ = json.Unmarshal(rec.Body.Bytes(), &d)
		return d
	}
	appPages := func() map[string]map[string]any {
		t.Helper()
		var out struct{ Universities []map[string]any }
		_ = json.Unmarshal(env.Do(t, "GET", "/v1/universities", tok, nil).Body.Bytes(), &out)
		m := map[string]map[string]any{}
		for _, u := range out.Universities {
			m[u["id"].(string)] = u
		}
		return m
	}

	// Refused: no name, a city the app has no region for, an unknown kind.
	do("POST", "/admin/v1/schools", map[string]any{"city": "Seoul"}, 400)
	do("POST", "/admin/v1/schools", map[string]any{"name": "Test " + tag, "city": "Сөүл"}, 400)
	do("POST", "/admin/v1/schools", map[string]any{"name": "Test " + tag, "city": "Seoul", "kind": "castle"}, 400)

	// A university with ba and ma: hidden, with an undergrad and a grad page.
	s := do("POST", "/admin/v1/schools", map[string]any{"name": "Test Univ " + tag, "nameKo": "테스트", "city": "Busan", "degrees": []string{"ba", "ma"}}, 201)
	if s.Published || len(s.Pages) != 2 || s.Pages[0].Level != "undergrad" || s.Pages[1].Level != "grad" {
		t.Fatalf("created: %+v", s)
	}
	u := s.Pages[0].ID
	if _, ok := appPages()[u]; ok {
		t.Fatal("a hidden school's page is in the app")
	}
	do("PATCH", "/admin/v1/schools/"+s.ID, map[string]any{"published": true}, 200)
	if p := appPages()[u]; p == nil || p["name"] != "Test Univ "+tag || p["koreanName"] != "테스트" || p["region"] != "Busan" {
		t.Fatalf("published page in the app: %+v", p)
	}
	var page map[string]any
	_ = json.Unmarshal(env.Do(t, "GET", "/v1/universities/"+u, tok, nil).Body.Bytes(), &page)
	if ov, _ := page["overview"].(map[string]any); page["programs"] == nil || ov["University"] != "Test Univ "+tag {
		t.Fatalf("the new page's detail: %+v", page)
	}

	// The same name again gets its own slug.
	if again := do("POST", "/admin/v1/schools", map[string]any{"name": "Test Univ " + tag, "city": "Seoul"}, 201); again.Slug == s.Slug {
		t.Fatalf("slug reused: %s", again.Slug)
	}

	// A language centre: no page; its app details are edited on the school, and only there.
	l := do("POST", "/admin/v1/schools", map[string]any{"name": "Test Lang " + tag, "city": "Сөүл", "kind": "language_school"}, 201)
	if len(l.Pages) != 0 || l.Slug != "test-lang-"+tag+"-klc" {
		t.Fatalf("language centre: %+v", l)
	}
	do("PATCH", "/admin/v1/schools/"+l.ID, map[string]any{"details": map[string]any{"district": "Сэдэмүн", "fees": map[string]string{"tuition": "₩1,700,000"}, "noDorm": true}}, 200)
	var details struct{ Details map[string]any }
	_ = json.Unmarshal(env.Do(t, "GET", "/admin/v1/schools/"+l.ID, tok, nil).Body.Bytes(), &details)
	if details.Details["district"] != "Сэдэмүн" || details.Details["noDorm"] != true {
		t.Fatalf("details: %+v", details.Details)
	}
	do("PATCH", "/admin/v1/schools/"+l.ID, map[string]any{"details": map[string]any{"district": nil}}, 200)
	details.Details = nil // Unmarshal into a map keeps its old keys
	_ = json.Unmarshal(env.Do(t, "GET", "/admin/v1/schools/"+l.ID, tok, nil).Body.Bytes(), &details)
	if _, ok := details.Details["district"]; ok {
		t.Fatalf("district not removed: %+v", details.Details)
	}
	do("PATCH", "/admin/v1/schools/"+l.ID, map[string]any{"details": map[string]any{"colour": "red"}}, 400)
	do("PATCH", "/admin/v1/schools/"+s.ID, map[string]any{"details": map[string]any{"district": "x"}}, 400)

	// Viewers read but don't add or edit.
	viewer, _ := env.SeedStaff(t, auth.RoleViewer)
	vt := env.Token(t, viewer)
	if rec := env.Do(t, "POST", "/admin/v1/schools", vt, map[string]any{"name": "x", "city": "Seoul"}); rec.Code != 403 {
		t.Fatalf("viewer add: %d", rec.Code)
	}
	if rec := env.Do(t, "GET", "/admin/v1/schools/"+s.ID, vt, nil); rec.Code != 200 {
		t.Fatalf("viewer read: %d", rec.Code)
	}
}

// The list says what a language centre still lacks, so staff know which ones say "ask your consultant" in the app.
func TestAdminListMissingLanguageDetails(t *testing.T) {
	env := testutil.Open(t)
	editor, _ := env.SeedStaff(t, auth.RoleEditor)
	tok := env.Token(t, editor)
	tag := uuid.NewString()[:8]
	t.Cleanup(func() { env.Exec(t, `delete from app.schools where slug like $1`, "%-"+tag) })
	add := func(name, kind string, dorm bool, details string) {
		t.Helper()
		env.Exec(t, `insert into app.schools (slug, name, city, kind, has_dorm, details) values ($1, $2, 'Seoul', $3, $4, $5)`,
			name+"-"+tag, name+" "+tag, kind, dorm, details)
	}
	add("empty", "language_school", false, `{}`)
	add("dorm", "language_school", true, `{"openTerm": "Хавар", "fees": {"registration": "1", "tuition": "2"}, "paymentNote": "x"}`)
	add("full", "language_school", false, `{"openTerm": "Хавар", "fees": {"registration": "1", "tuition": "2"}, "paymentNote": "x", "noDorm": true}`)
	add("uni", "university", false, `{}`)

	rec := env.Do(t, "GET", "/admin/v1/schools?q="+tag, tok, nil)
	var out struct {
		Items []struct {
			Name    string   `json:"name"`
			Missing []string `json:"missing"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Items) != 4 {
		t.Fatalf("%d %s (%v)", rec.Code, rec.Body.String(), err)
	}
	want := map[string]string{
		"empty": "openTerm registration tuition hasDorm paymentNote", "dorm": "dormFee", "full": "", "uni": "",
	}
	for _, s := range out.Items {
		name := strings.TrimSuffix(s.Name, " "+tag)
		if got := strings.Join(s.Missing, " "); s.Missing == nil || got != want[name] {
			t.Errorf("%s: missing %q, want %q", name, got, want[name])
		}
	}
}
