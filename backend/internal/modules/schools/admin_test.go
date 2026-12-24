package schools_test

import (
	"encoding/json"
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
			ID     string `json:"id"`
			Level  string `json:"level"`
			Name   string `json:"name"`
			Region string `json:"region"`
			AppFee *int64 `json:"appFee"`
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
	if s.Published || len(s.Pages) != 2 || s.Pages[0].Level != "undergrad" || s.Pages[1].Level != "grad" || s.Pages[0].Region != "Busan" {
		t.Fatalf("created: %+v", s)
	}
	u := s.Pages[0].ID
	if _, ok := appPages()[u]; ok {
		t.Fatal("a hidden school's page is in the app")
	}
	do("PATCH", "/admin/v1/schools/"+s.ID, map[string]any{"published": true}, 200)
	if p := appPages()[u]; p == nil || p["name"] != "Test Univ "+tag || p["koreanName"] != "테스트" {
		t.Fatalf("published page in the app: %+v", p)
	}
	var page map[string]any
	_ = json.Unmarshal(env.Do(t, "GET", "/v1/universities/"+u, tok, nil).Body.Bytes(), &page)
	if ov, _ := page["overview"].(map[string]any); page["programs"] == nil || ov["University"] != "Test Univ "+tag {
		t.Fatalf("the new page's detail: %+v", page)
	}

	// Editing the page reaches the app's list and the page's overview; empty text clears, a fee may be null.
	e := do("PATCH", "/admin/v1/schools/"+s.ID+"/pages/"+u, map[string]any{"name": "Test Univ (Busan) " + tag, "campus": "Main",
		"appFee": 150000, "region": "Daegu"}, 200)
	if e.Pages[0].Name != "Test Univ (Busan) "+tag || e.Pages[0].AppFee == nil || *e.Pages[0].AppFee != 150000 {
		t.Fatalf("after edit: %+v", e.Pages[0])
	}
	if p := appPages()[u]; p["name"] != "Test Univ (Busan) "+tag || p["campus"] != "Main" || p["region"] != "Daegu" || p["appFee"] != float64(150000) {
		t.Fatalf("edited page in the app: %+v", p)
	}
	// The list and the page agree on the fees: the application fee reaches the Тойм tab, the tuition rows the
	// Төлбөр tab and the list's range.
	overview := func() map[string]any {
		t.Helper()
		var pg map[string]any
		_ = json.Unmarshal(env.Do(t, "GET", "/v1/universities/"+u, tok, nil).Body.Bytes(), &pg)
		ov, _ := pg["overview"].(map[string]any)
		ov["_tuition"] = pg["tuition"]
		return ov
	}
	if ov := overview(); ov["Application fee (KRW)"] != "150,000" {
		t.Fatalf("app fee in the overview: %+v", ov)
	}
	do("PATCH", "/admin/v1/schools/"+s.ID+"/pages/"+u, map[string]any{"appFee": 123000, "appFeeText": "123,000 (Shinhan Bank)"}, 200)
	if ov := overview(); ov["Application fee (KRW)"] != "123,000 (Shinhan Bank)" {
		t.Fatalf("app fee text: %+v", ov)
	}
	e = do("PATCH", "/admin/v1/schools/"+s.ID+"/pages/"+u, map[string]any{"tuition": []map[string]any{
		{"group": "Humanities", "perSemester": 9000000, "oneTime": nil},
		{"group": "Engineering", "appliesTo": "Engineering, ICT", "perSemester": 9900000, "oneTime": 300000, "notes": "lab fee"},
		{"group": "Admission fee", "perSemester": nil, "oneTime": 500000},
	}}, 200)
	if p := appPages()[u]; p["tuitionMin"] != float64(9000000) || p["tuitionMax"] != float64(9900000) {
		t.Fatalf("tuition range in the list: %+v", p)
	}
	if rows, _ := overview()["_tuition"].([]any); len(rows) != 3 || rows[1].(map[string]any)["perSemester"] != float64(9900000) {
		t.Fatalf("tuition rows on the page: %+v", rows)
	}
	var edited struct {
		Pages []struct {
			Tuition    []map[string]any `json:"tuition"`
			AppFeeText string           `json:"appFeeText"`
		} `json:"pages"`
	}
	_ = json.Unmarshal(env.Do(t, "GET", "/admin/v1/schools/"+s.ID, tok, nil).Body.Bytes(), &edited)
	if len(edited.Pages[0].Tuition) != 3 || edited.Pages[0].AppFeeText != "123,000 (Shinhan Bank)" {
		t.Fatalf("editor's page: %+v", edited.Pages[0])
	}
	do("PATCH", "/admin/v1/schools/"+s.ID+"/pages/"+u, map[string]any{"tuitionMin": 1}, 400)
	do("PATCH", "/admin/v1/schools/"+s.ID+"/pages/"+u, map[string]any{"tuition": []map[string]any{{"group": "", "perSemester": 1}}}, 400)
	do("PATCH", "/admin/v1/schools/"+s.ID+"/pages/"+u, map[string]any{"tuition": []map[string]any{{"group": "x", "perSemester": -1}}}, 400)
	do("PATCH", "/admin/v1/schools/"+s.ID+"/pages/"+u, map[string]any{"tuition": []any{}}, 200)
	if p := appPages()[u]; p["tuitionMin"] != nil || p["tuitionMax"] != nil {
		t.Fatalf("no rows, no range: %+v", p)
	}

	do("PATCH", "/admin/v1/schools/"+s.ID+"/pages/"+u, map[string]any{"campus": "", "appFee": nil}, 200)
	if p := appPages()[u]; p["campus"] != nil || p["appFee"] != nil {
		t.Fatalf("cleared: %+v", p)
	}
	if ov := overview(); ov["Application fee (KRW)"] != nil {
		t.Fatalf("app fee left in the overview: %+v", ov)
	}
	_ = json.Unmarshal(env.Do(t, "GET", "/v1/universities/"+u, tok, nil).Body.Bytes(), &page)
	if ov, _ := page["overview"].(map[string]any); ov["University"] != "Test Univ (Busan) "+tag || ov["Campus / location"] != nil {
		t.Fatalf("overview after edits: %+v", ov)
	}
	// Bad values and other schools' pages are refused.
	do("PATCH", "/admin/v1/schools/"+s.ID+"/pages/"+u, map[string]any{"region": "Mars"}, 400)
	do("PATCH", "/admin/v1/schools/"+s.ID+"/pages/"+u, map[string]any{"programs": []any{}}, 400)
	do("PATCH", "/admin/v1/schools/"+s.ID+"/pages/"+u, map[string]any{"name": ""}, 400)
	do("PATCH", "/admin/v1/schools/"+s.ID+"/pages/u-korea-university", map[string]any{"campus": "x"}, 404)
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
