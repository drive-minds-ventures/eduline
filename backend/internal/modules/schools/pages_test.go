package schools_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type obj = map[string]any

// A school of this test's own, with an undergrad page, and a caller as an editor.
type editor struct {
	t      *testing.T
	env    *testutil.Env
	tok    string
	id     string
	page   string
	viewer string
}

func newEditor(t *testing.T) *editor {
	env := testutil.Open(t)
	staff, _ := env.SeedStaff(t, auth.RoleEditor)
	viewer, _ := env.SeedStaff(t, auth.RoleViewer)
	e := &editor{t: t, env: env, tok: env.Token(t, staff), viewer: env.Token(t, viewer)}
	tag := uuid.NewString()[:8]
	t.Cleanup(func() { env.Exec(t, `delete from app.schools where slug like $1`, "test-%"+tag+"%") })
	s := e.do("POST", "/admin/v1/schools", obj{"name": "Test " + tag, "city": "Seoul"}, 201)
	e.id = s["id"].(string)
	e.page = s["pages"].([]any)[0].(obj)["id"].(string)
	return e
}

func (e *editor) do(method, path string, body any, want int) obj {
	e.t.Helper()
	rec := e.env.Do(e.t, method, path, e.tok, body)
	if rec.Code != want {
		e.t.Fatalf("%s %s: %d, want %d: %s", method, path, rec.Code, want, rec.Body.String())
	}
	var out obj
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func (e *editor) pagePath() string { return "/admin/v1/schools/" + e.id + "/pages/" + e.page }

// save reads the page and saves the sections given.
func (e *editor) save(content obj, want int) obj {
	e.t.Helper()
	now := e.do("GET", e.pagePath(), nil, 200)
	return e.do("PUT", e.pagePath(), obj{"updatedAt": now["updatedAt"], "content": content}, want)
}

func (e *editor) inApp() (summary, detail obj) {
	e.t.Helper()
	for _, u := range e.do("GET", "/v1/universities", nil, 200)["universities"].([]any) {
		if u.(obj)["id"] == e.page {
			summary = u.(obj)
		}
	}
	return summary, e.do("GET", "/v1/universities/"+e.page, nil, 200)
}

func TestEditUniversityPage(t *testing.T) {
	e := newEditor(t)
	e.do("PATCH", "/admin/v1/schools/"+e.id, obj{"published": true}, 200)

	// Tuition rows and the application fee: the app's list and page say the same.
	basics := e.do("GET", e.pagePath(), nil, 200)["content"].(obj)["basics"].(obj)
	basics["appFee"], basics["campus"] = 123000, "Main"
	e.save(obj{"basics": basics, "tuition": []obj{
		{"group": "Engineering", "perSemester": 9900000, "oneTime": nil}, {"group": "Arts", "perSemester": 9000000, "oneTime": nil},
	}, "dorms": []obj{{"name": "A", "fee": nil}, {"name": "B", "fee": 700000}}, "overview": obj{"Contact": " a@b.kr ", "TOPIK requirement": ""}}, 200)
	s, d := e.inApp()
	ov := d["overview"].(obj)
	if s["tuitionMin"] != 9e6 || s["tuitionMax"] != 9.9e6 || s["appFee"] != 123e3 || ov["Application fee (KRW)"] != "123,000" ||
		s["dormMin"] != 7e5 || s["hasDormFees"] != true || ov["Contact"] != "a@b.kr" || ov["Campus / location"] != "Main" || ov["TOPIK requirement"] != nil {
		t.Fatalf("in the app: %v\n%v", s, ov)
	}

	// Programmes: added at the end, changed by id, removed in place so the others keep theirs.
	e.save(obj{"programs": []obj{
		{"id": "", "name": "Magic", "field": "no-such-field", "langs": []string{"ko"}, "degrees": []string{}, "tuition": 1},
		{"id": "", "name": "Law", "langs": []string{"en"}, "degrees": []string{}, "tuition": nil},
	}}, 400) // not a field of study the app knows
	e.save(obj{"programs": []obj{
		{"id": "", "name": "Business", "field": "business", "langs": []string{"ko"}, "degrees": []string{}, "tuition": 1},
		{"id": "", "name": "Law", "langs": []string{"en"}, "degrees": []string{}, "tuition": nil},
	}}, 200)
	e.save(obj{"programs": []obj{{"id": e.page + "~0", "name": "Business", "field": "business", "langs": []string{"ko"}, "degrees": []string{}, "tuition": 1, "removed": true}}}, 200)
	s, d = e.inApp()
	ps := d["programs"].([]any)
	if len(ps) != 2 || ps[1].(obj)["id"] != e.page+"~1" || ps[1].(obj)["name"] != "Law" || !strings.Contains(ps[0].(obj)["nameMn"].(string), "элсэлт авахгүй") ||
		s["programCount"] != 1.0 || len(s["fields"].([]any)) != 0 || s["search"] != "law" {
		t.Fatalf("programmes in the app: %v %v", s, ps)
	}
	student, _ := e.env.SeedStudent(t, "Bat", "Dorj")
	stok := e.env.Token(t, student)
	pick := func(i int) int {
		return e.env.Do(t, "PUT", "/v1/school-choices", stok, obj{"choices": []obj{{"pageId": e.page, "programIndex": i}}}).Code
	}
	if a, b := pick(0), pick(1); a != 400 || b != 200 {
		t.Fatalf("choosing a removed programme: %d; the next one: %d", a, b)
	}
	e.save(obj{"programs": []obj{{"id": "u-korea-university~0", "name": "x", "langs": []string{}, "degrees": []string{}, "tuition": nil}}}, 400)

	// Refused values.
	for _, bad := range []obj{
		{"rounds": []obj{{"n": 1, "start": "2027-13-01", "end": nil, "closed": false, "otherIntake": false}}},
		{"rounds": []obj{{"n": 1, "start": "2027-03-02", "end": "2027-03-01", "closed": false, "otherIntake": false}}},
		{"tuition": []obj{{"group": "", "perSemester": 1, "oneTime": nil}}},
		{"dorms": []obj{{"name": "A", "fee": -1}}},
		{"overview": obj{"University": "Other"}},
		{"colour": "red"},
	} {
		e.save(bad, 400)
	}

	// A save from an old copy of the page is refused, and so is a viewer's.
	old := e.do("GET", e.pagePath(), nil, 200)
	e.save(obj{"dorms": []obj{{"name": "C", "fee": 1}}}, 200)
	if got := e.do("PUT", e.pagePath(), obj{"updatedAt": old["updatedAt"], "content": obj{"dorms": []obj{}}}, 409); got["error"].(obj)["code"] != "changed_since" {
		t.Fatalf("old copy: %v", got)
	}
	if rec := e.env.Do(t, "PUT", e.pagePath(), e.viewer, obj{"updatedAt": "", "content": obj{}}); rec.Code != 403 {
		t.Fatalf("viewer: %d", rec.Code)
	}

	// Undo: the last save, then the programmes' first save (both removed again, in place).
	history := func() []any {
		return e.do("GET", "/admin/v1/schools/"+e.id+"/history", nil, 200)["items"].([]any)
	}
	h := history()
	undo := func(x any) {
		e.do("POST", fmt.Sprintf("/admin/v1/schools/%s/history/%.0f/undo", e.id, x.(obj)["id"]), nil, 200)
	}
	undo(h[0])
	undo(h[2])
	if s, d = e.inApp(); s["dormMin"] != 7e5 || s["programCount"] != 0.0 || len(d["programs"].([]any)) != 2 {
		t.Fatalf("after undo: %v", s)
	}
	if h = history(); len(h) != 6 || h[0].(obj)["undo"] != true || h[0].(obj)["by"] == "" {
		t.Fatalf("history: %d %v", len(h), h[0])
	}
	e.do("POST", "/admin/v1/schools/"+e.id+"/history/1/undo", nil, 404)

	// A second level's page, linked with the first; only once.
	e.do("POST", "/admin/v1/schools/"+e.id+"/pages", obj{"level": "grad"}, 201)
	e.do("POST", "/admin/v1/schools/"+e.id+"/pages", obj{"level": "grad"}, 409)
	if s, _ = e.inApp(); len(s["related"].([]any)) != 1 {
		t.Fatalf("related: %v", s["related"])
	}
}

func TestEditSchoolRequirements(t *testing.T) {
	e := newEditor(t)
	e.do("PATCH", "/admin/v1/schools/"+e.id, obj{"published": true}, 200)
	path := "/admin/v1/schools/" + e.id + "/requirements/ba"
	list := e.do("GET", path, nil, 200)
	if list["updatedAt"] != "" || len(list["documents"].([]any)) != 0 {
		t.Fatalf("a new school's list: %v", list)
	}

	// A document another university asks for keeps that code, so a student uploads it once; a new one gets its own.
	var code, title string
	if err := e.env.Pool.QueryRow(t.Context(), `select code, title from app.school_requirements where section = 'mn' and kind = 'document'
		group by code, title order by count(*) desc, code limit 1`).Scan(&code, &title); err != nil {
		t.Fatal(err)
	}
	doc := func(section, title string) obj {
		return obj{"code": "", "section": section, "kind": "document", "number": "", "title": title, "conditional": false, "lines": []obj{},
			"parts": []obj{{"code": "", "title": "Part", "lines": []obj{}}}}
	}
	own := "Туршилтын бичиг " + uuid.NewString()
	saved := e.do("PUT", path, obj{"updatedAt": "", "documents": []obj{doc("kr", own), doc("mn", title)}}, 200)
	docs := saved["documents"].([]any)
	if docs[0].(obj)["code"] != code || docs[1].(obj)["title"] != own || !strings.HasPrefix(docs[1].(obj)["code"].(string), "kr.туршилтын-бичиг") ||
		docs[1].(obj)["parts"].([]any)[0].(obj)["code"] != docs[1].(obj)["code"].(string)+"/1" {
		t.Fatalf("saved: %v", docs)
	}
	inApp := func() string {
		return e.env.Do(t, "GET", "/v1/school-documents?page="+e.page, e.tok, nil).Body.String()
	}
	if !strings.Contains(inApp(), own) {
		t.Fatalf("not in the app: %s", inApp())
	}

	// Renaming keeps the code. An old copy, a document twice and an unknown section are refused.
	was := docs[1].(obj)["code"]
	docs[1].(obj)["title"] = own + " 2"
	saved2 := e.do("PUT", path, obj{"updatedAt": saved["updatedAt"], "documents": docs}, 200)
	if got := saved2["documents"].([]any)[1].(obj); got["code"] != was || got["title"] != own+" 2" {
		t.Fatalf("renamed: %v", got)
	}
	e.do("PUT", path, obj{"updatedAt": saved["updatedAt"], "documents": docs}, 409)
	e.do("PUT", path, obj{"updatedAt": saved2["updatedAt"], "documents": []any{docs[0], docs[0]}}, 400)
	e.do("PUT", path, obj{"updatedAt": saved2["updatedAt"], "documents": []obj{doc("moon", "x")}}, 400)

	// Undo the rename.
	h := e.do("GET", "/admin/v1/schools/"+e.id+"/history", nil, 200)["items"].([]any)
	e.do("POST", fmt.Sprintf("/admin/v1/schools/%s/history/%.0f/undo", e.id, h[0].(obj)["id"]), nil, 200)
	if b := inApp(); !strings.Contains(b, own) || strings.Contains(b, own+" 2") {
		t.Fatalf("after undo: %s", b)
	}

	// The seeded lists save as they are: reading one and saving it changes nothing.
	rows, err := e.env.Pool.Query(t.Context(), `select school_id::text || '/requirements/' || degree from app.school_requirement_sets`)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for rows.Next() {
		var p string
		_ = rows.Scan(&p)
		paths = append(paths, p)
	}
	for _, p := range paths {
		p = "/admin/v1/schools/" + p
		l := e.do("GET", p, nil, 200)
		if again := e.do("PUT", p, obj{"updatedAt": l["updatedAt"], "documents": l["documents"]}, 200); again["updatedAt"] != l["updatedAt"] {
			t.Fatalf("%s changed when saved as it was", p)
		}
	}

	e.do("GET", "/admin/v1/schools/export", nil, 403) // an editor; only managers and admins take lists out
	boss, _ := e.env.SeedStaff(t, auth.RoleEditor)
	e.env.SetDashboard(t, boss, "manager", "d2mn")
	e.tok = e.env.Token(t, boss)
	out := e.do("GET", "/admin/v1/schools/export", nil, 200)
	if n := len(out["schools"].([]any)); n < 77 {
		t.Fatalf("export: %d schools", n)
	}
}
