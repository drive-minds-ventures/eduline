package crm_test

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

type reqDoc struct {
	Code        string `json:"code"`
	Section     string `json:"section"`
	Kind        string `json:"kind"`
	Number      string `json:"number"`
	Title       string `json:"title"`
	Conditional bool   `json:"conditional"`
	Lines       []struct {
		Form, How, Where string
	} `json:"lines"`
	Parts []struct {
		Code   string `json:"code"`
		Title  string `json:"title"`
		Status *struct {
			Status string `json:"status"`
		} `json:"status"`
	} `json:"parts"`
	Status *struct {
		Status string `json:"status"`
		Note   string `json:"note"`
		By     string `json:"by"`
	} `json:"status"`
}

type itemReqOut struct {
	Item struct {
		Part string `json:"part"`
	} `json:"item"`
	BitrixSchool  string `json:"bitrixSchool"`
	BitrixProgram string `json:"bitrixProgram"`
	School        *struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
	} `json:"school"`
	SchoolFrom string   `json:"schoolFrom"`
	Degree     *string  `json:"degree"`
	DegreeFrom string   `json:"degreeFrom"`
	Degrees    []string `json:"degrees"`
	Documents  []reqDoc `json:"documents"`
	Candidates []any    `json:"candidates"`
	Summary    *struct {
		Documents int            `json:"documents"`
		ByStatus  map[string]int `json:"byStatus"`
	} `json:"summary"`
}

func TestRequirementsImport(t *testing.T) {
	e := openDemo(t)
	ctx := t.Context()
	// A school the app already has, under the slug the import uses: matched, not renamed or published.
	e.Exec(t, `insert into app.schools (slug, name, city, published, degrees) values ('pusan-national-university', 'Pusan National Univ.', 'Busan', true, '{phd}')
		on conflict (slug) do update set name = excluded.name, published = true, degrees = '{phd}', match_names = '{}'`)
	// One the app has under another slug, found by its name.
	e.Exec(t, `insert into app.schools (slug, name, city) values ('yonsei', 'Yonsei University', 'Seoul') on conflict (slug) do nothing`)

	res, err := crm.ImportRequirements(ctx, e.Pool, true)
	if err != nil {
		t.Fatal(err)
	}
	if res.Lists["ba"] != 41 || res.Lists["ma"] != 26 {
		t.Fatalf("lists %v, want 41 bachelor and 26 master", res.Lists)
	}
	if res.Forms != 5 || res.Fields != 82 {
		t.Fatalf("forms %d fields %d", res.Forms, res.Fields)
	}
	var n int
	_ = e.Pool.QueryRow(ctx, `select count(*) from app.schools where match_names <> '{}'`).Scan(&n)
	if n != 43 {
		t.Fatalf("%d schools linked, want 43", n)
	}
	var name string
	var published bool
	var degrees []string
	_ = e.Pool.QueryRow(ctx, `select name, published, degrees from app.schools where slug = 'pusan-national-university'`).Scan(&name, &published, &degrees)
	if name != "Pusan National Univ." || !published || fmt.Sprint(degrees) != "[ba phd]" {
		t.Fatalf("existing school changed: %q %v %v", name, published, degrees)
	}
	_ = e.Pool.QueryRow(ctx, `select count(*) from app.schools where slug in ('yonsei', 'yonsei-university')`).Scan(&n)
	if n != 1 {
		t.Fatalf("Yonsei twice (%d rows)", n)
	}
	_ = e.Pool.QueryRow(ctx, `select count(*) from app.school_requirement_sets rs join app.schools s on s.id = rs.school_id where s.slug = 'yonsei'`).Scan(&n)
	if n != 2 {
		t.Fatalf("Yonsei has %d lists, want bachelor and master", n)
	}
	_ = e.Pool.QueryRow(ctx, `select count(*) from app.schools where published and slug = 'kookmin-university'`).Scan(&n)
	if n != 0 {
		t.Fatal("an added school was published")
	}

	// The same data again: nothing to do.
	again, err := crm.ImportRequirements(ctx, e.Pool, false)
	if err != nil || !again.Skipped {
		t.Fatalf("second import: %+v %v", again, err)
	}
}

func TestRequirementRoutes(t *testing.T) {
	e := openDemo(t)
	if _, err := crm.ImportRequirements(t.Context(), e.Pool, true); err != nil {
		t.Fatal(err)
	}
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	_, _, cc := e.staff(t, auth.RoleConsultant, "staff", "cc")
	_, _, viewer := e.staff(t, auth.RoleViewer, "admin")

	all := decode[struct {
		Schools []struct {
			Slug    string                    `json:"slug"`
			Degrees map[string]map[string]any `json:"degrees"`
		} `json:"schools"`
		Forms []struct {
			Key    string `json:"key"`
			Fields int    `json:"fields"`
		} `json:"forms"`
	}](t, e.do(t, "GET", "/admin/v1/crm/requirements", cc, nil), 200)
	ba, ma := 0, 0
	for _, s := range all.Schools {
		if s.Degrees["ba"] != nil {
			ba++
		}
		if s.Degrees["ma"] != nil {
			ma++
		}
	}
	if ba != 41 || ma != 26 || len(all.Forms) != 5 || all.Forms[1].Key != "school_application" || all.Forms[1].Fields != 44 {
		t.Fatalf("list: %d bachelor, %d master, forms %+v", ba, ma, all.Forms)
	}

	korea := decode[struct {
		Lists map[string][]reqDoc `json:"lists"`
	}](t, e.do(t, "GET", "/admin/v1/crm/requirements/korea-university?degree=ba", cc, nil), 200)
	docs := korea.Lists["ba"]
	if len(korea.Lists) != 1 || len(docs) == 0 || docs[0].Section != "mn" || docs[0].Number != "1" || len(docs[0].Parts) == 0 {
		t.Fatalf("Korea bachelor: %+v", korea.Lists)
	}
	sections := map[string]int{}
	for _, d := range docs {
		sections[d.Section]++
	}
	if sections["mn"] == 0 || sections["mn_plus"] == 0 || sections["kr"] == 0 || sections["kr_extra"] == 0 {
		t.Fatalf("Korea bachelor sections: %v", sections)
	}
	if rec := e.do(t, "GET", "/admin/v1/crm/requirements/soongsil-university?degree=ba", cc, nil); rec.Code != 404 {
		t.Fatalf("Soongsil has no bachelor list: %d", rec.Code)
	}
	if rec := e.do(t, "GET", "/admin/v1/crm/requirements/nowhere", cc, nil); rec.Code != 404 {
		t.Fatalf("unknown school: %d", rec.Code)
	}
	forms := decode[struct {
		Forms []struct {
			Key    string `json:"key"`
			Fields []struct {
				Label   string   `json:"label"`
				Type    string   `json:"type"`
				Format  string   `json:"format"`
				Options []string `json:"options"`
			} `json:"fields"`
		} `json:"forms"`
		Formats []struct {
			Key     string `json:"key"`
			Pattern string `json:"pattern"`
			Example string `json:"example"`
		} `json:"formats"`
	}](t, e.do(t, "GET", "/admin/v1/crm/requirements/forms", cc, nil), 200)
	if f := forms.Forms[1].Fields[3]; f.Type != "select" || len(f.Options) != 4 {
		t.Fatalf("programme field: %+v", f)
	}
	// Passport and phone come back as text fields with a format, and the formats list carries their checks.
	if f := forms.Forms[1].Fields[5]; f.Type != "string" || f.Format != "passport" {
		t.Fatalf("passport field: %+v", f)
	}
	if f := forms.Forms[1].Fields[11]; f.Type != "string" || f.Format != "phone" {
		t.Fatalf("phone field: %+v", f)
	}
	if len(forms.Formats) != 5 || forms.Formats[0].Key != "phone" || forms.Formats[0].Pattern == "" {
		t.Fatalf("formats: %+v", forms.Formats)
	}

	// Demo item 1521: Seoul pipeline, Korea University (list 37), Бакалавр.
	got := decode[itemReqOut](t, e.do(t, "GET", "/admin/v1/crm/flow/requirements/1050/1521", admin, nil), 200)
	if got.School == nil || got.School.Slug != "korea-university" || got.Degree == nil || *got.Degree != "ba" || got.Item.Part != "KR" {
		t.Fatalf("item 1521: %+v", got)
	}
	if got.Summary == nil || got.Summary.Documents == 0 || got.Summary.ByStatus["required"] != got.Summary.Documents {
		t.Fatalf("item 1521 summary: %+v", got.Summary)
	}
	if rec := e.do(t, "GET", "/admin/v1/crm/flow/requirements/1050/1521", cc, nil); rec.Code != 403 {
		t.Fatalf("call centre reads a Seoul item: %d", rec.Code)
	}
	// Hongik has no list: the item's school is named, with nothing matched.
	hongik := decode[itemReqOut](t, e.do(t, "GET", "/admin/v1/crm/flow/requirements/1050/1515", admin, nil), 200)
	if hongik.School != nil || hongik.BitrixSchool != "Hongik University" || len(hongik.Documents) != 0 {
		t.Fatalf("Hongik: %+v", hongik)
	}
	// …and a chosen university and programme override it.
	chosen := decode[itemReqOut](t, e.do(t, "GET", "/admin/v1/crm/flow/requirements/1050/1515?school=korea-university&degree=ma", admin, nil), 200)
	if chosen.School == nil || chosen.School.Slug != "korea-university" || *chosen.Degree != "ma" || chosen.SchoolFrom != "chosen" || len(chosen.Documents) == 0 {
		t.Fatalf("chosen: %+v", chosen)
	}
	if rec := e.do(t, "GET", "/admin/v1/crm/flow/requirements/2/1513", admin, nil); rec.Code != 400 {
		t.Fatalf("a deal has no list: %d", rec.Code)
	}

	put := func(tok string, body map[string]any) int {
		t.Helper()
		return e.do(t, "PUT", "/admin/v1/crm/flow/requirements/1050/1521", tok, body).Code
	}
	first := got.Documents[0]
	bundle := ""
	for _, d := range got.Documents {
		if len(d.Parts) > 0 {
			bundle = d.Parts[0].Code
			break
		}
	}
	base := func(code, status, note string) map[string]any {
		return map[string]any{"school": "korea-university", "degree": "ba", "code": code, "status": status, "note": note}
	}
	if c := put(viewer, base(first.Code, "uploaded", "")); c != 403 {
		t.Fatalf("viewer writes: %d", c)
	}
	if c := put(admin, base(first.Code, "returned", " ")); c != 400 {
		t.Fatalf("returned without a note: %d", c)
	}
	if c := put(admin, base(first.Code, "lost", "")); c != 400 {
		t.Fatalf("unknown status: %d", c)
	}
	if c := put(admin, base("kr.nothing", "uploaded", "")); c != 404 {
		t.Fatalf("unknown document: %d", c)
	}
	if c := put(admin, map[string]any{"school": "korea-university", "degree": "ma", "code": first.Code, "status": "uploaded"}); c != 404 {
		t.Fatalf("a bachelor code on the master list: %d", c)
	}
	if c := put(admin, base(first.Code, "returned", "Тамга дутуу")); c != 200 {
		t.Fatalf("return: %d", c)
	}
	if c := put(admin, base(bundle, "checked", "")); c != 200 {
		t.Fatalf("bundle paper: %d", c)
	}
	got = decode[itemReqOut](t, e.do(t, "GET", "/admin/v1/crm/flow/requirements/1050/1521", admin, nil), 200)
	if s := got.Documents[0].Status; s == nil || s.Status != "returned" || s.Note != "Тамга дутуу" || s.By == "" {
		t.Fatalf("status: %+v", s)
	}
	if got.Summary.ByStatus["returned"] != 1 || got.Summary.ByStatus["required"] != got.Summary.Documents-1 {
		t.Fatalf("summary: %+v", got.Summary)
	}
	found := false
	for _, d := range got.Documents {
		for _, p := range d.Parts {
			if p.Code == bundle {
				found = p.Status != nil && p.Status.Status == "checked"
			}
		}
	}
	if !found {
		t.Fatal("bundle paper's status not shown")
	}
	// Progress outlives a re-import, and "required" clears it.
	if _, err := crm.ImportRequirements(t.Context(), e.Pool, true); err != nil {
		t.Fatal(err)
	}
	got = decode[itemReqOut](t, e.do(t, "GET", "/admin/v1/crm/flow/requirements/1050/1521", admin, nil), 200)
	if got.Documents[0].Status == nil {
		t.Fatal("re-import lost a student's progress")
	}
	if c := put(admin, base(first.Code, "required", "")); c != 200 {
		t.Fatalf("clear: %d", c)
	}
	got = decode[itemReqOut](t, e.do(t, "GET", "/admin/v1/crm/flow/requirements/1050/1521", admin, nil), 200)
	if got.Documents[0].Status != nil {
		t.Fatal("not cleared")
	}
}

// The student app's university page asks for the document list by the page's name and programme level.
func TestStudentSchoolDocuments(t *testing.T) {
	e := open(t)
	if _, err := crm.ImportRequirements(t.Context(), e.Pool, true); err != nil {
		t.Fatal(err)
	}
	sid, _ := e.SeedStudent(t, "Bat", "Dorj")
	tok := e.Token(t, sid)
	type out struct {
		School struct {
			Slug string `json:"slug"`
		} `json:"school"`
		Degree   string `json:"degree"`
		Sections []struct {
			Key       string `json:"key"`
			Label     string `json:"label"`
			Documents []struct {
				Title       string   `json:"title"`
				Conditional bool     `json:"conditional"`
				Parts       []string `json:"parts"`
			} `json:"documents"`
		} `json:"sections"`
	}
	get := func(name, degree string) *httptest.ResponseRecorder {
		return e.do(t, "GET", "/v1/school-documents?"+url.Values{"name": {name}, "degree": {degree}}.Encode(), tok, nil)
	}

	// The app's names, with and without brackets, find the sheet's university.
	for name, slug := range map[string]string{
		"Korea University":                            "korea-university",
		"Hanyang University (Seoul)":                  "hanyang-university",
		"Sungkyunkwan University (SKKU)":              "sungkyunkwan-university",
		"Gachon University (Global Campus)":           "gachon-university",
		"Hanyang University ERICA":                    "hanyang-university-erica",
		"Catholic University of Korea":                "the-catholic-university-of-korea",
		"Seojeong University":                         "seojeong-university", // a college; its list is in the bachelor workbook
		"Hankuk University of Foreign Studies (HUFS)": "hankuk-university-of-foreign-studies",
	} {
		got := decode[out](t, get(name, "ba"), 200)
		if got.School.Slug != slug || got.Degree != "ba" || len(got.Sections) == 0 {
			t.Errorf("%s: %+v", name, got.School)
		}
	}

	// Korea University's bachelor list, as the student sees it: documents in section order, the same count the
	// database holds, with the conditional ones marked.
	got := decode[out](t, get("Korea University", "ba"), 200)
	var docs, cond int
	if err := e.Pool.QueryRow(t.Context(), `select count(*), count(*) filter (where r.conditional)
		from app.school_requirements r join app.schools s on s.id = r.school_id
		where s.slug = 'korea-university' and r.degree = 'ba' and r.kind = 'document'`).Scan(&docs, &cond); err != nil {
		t.Fatal(err)
	}
	n, c, parts := 0, 0, 0
	for i, s := range got.Sections {
		if s.Label == "" || len(s.Documents) == 0 {
			t.Errorf("section %d: %+v", i, s)
		}
		for _, d := range s.Documents {
			n++
			parts += len(d.Parts)
			if d.Conditional {
				c++
			}
			if d.Title == "" {
				t.Error("a document with no title")
			}
		}
	}
	if got.Sections[0].Key != "mn" || n != docs || c != cond || parts == 0 {
		t.Fatalf("sections %d, documents %d of %d, conditional %d of %d, parts %d", len(got.Sections), n, docs, c, cond, parts)
	}

	// Only the documents go out: no notes, no how-and-where lines, no codes, no progress.
	raw := get("Korea University", "ba").Body.String()
	for _, staffOnly := range []string{`"lines"`, `"code"`, `"status"`, `"kind"`, "E-MONGOLIA-с апостиль", `"how"`} {
		if strings.Contains(raw, staffOnly) {
			t.Errorf("student list carries %s", staffOnly)
		}
	}

	// The list is read when asked, so a change staff save shows straight away.
	e.Exec(t, `update app.school_requirements r set title = 'Шинэ нэр' from app.schools s
		where s.id = r.school_id and s.slug = 'korea-university' and r.degree = 'ba' and r.kind = 'document' and r.position = (
			select min(position) from app.school_requirements x where x.school_id = s.id and x.degree = 'ba' and x.kind = 'document')`)
	if got := decode[out](t, get("Korea University", "ba"), 200); got.Sections[0].Documents[0].Title != "Шинэ нэр" {
		t.Fatalf("edit not shown: %q", got.Sections[0].Documents[0].Title)
	}

	// Published or not makes no difference: the app's pages don't come from the schools list.
	e.Exec(t, `update app.schools set published = false where slug = 'korea-university'`)
	decode[out](t, get("Korea University", "ma"), 200)

	// No list: a university the sheets don't have, a programme a university has no list for, the UIC page that
	// isn't Yonsei's main list.
	for _, c := range [][2]string{{"Seoul National University", "ba"}, {"Soongsil University", "ba"},
		{"Yonsei University – Underwood International College (UIC)", "ba"}} {
		if rec := get(c[0], c[1]); rec.Code != 404 || !strings.Contains(rec.Body.String(), "no_list") {
			t.Errorf("%s %s: %d %s", c[0], c[1], rec.Code, rec.Body.String())
		}
	}
	for _, q := range []string{"name=Korea+University", "name=Korea+University&degree=phd", "degree=ba", "name=+&degree=ba"} {
		if rec := e.do(t, "GET", "/v1/school-documents?"+q, tok, nil); rec.Code != 400 {
			t.Errorf("%s: %d", q, rec.Code)
		}
	}
	if rec := e.do(t, "GET", "/v1/school-documents?name=Korea+University&degree=ba", "", nil); rec.Code != 401 {
		t.Errorf("signed out: %d", rec.Code)
	}
	// Put back what this test changed, for the tests after it.
	if _, err := crm.ImportRequirements(t.Context(), e.Pool, true); err != nil {
		t.Fatal(err)
	}
}
