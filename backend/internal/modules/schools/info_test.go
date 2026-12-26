package schools_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/schoolinfo"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// What the migration put in is what the code accepts, and the mistakes of the old tables are gone.
func TestSeededSchoolInfo(t *testing.T) {
	env := testutil.Open(t)
	all, err := schoolinfo.Load(context.Background(), env.Pool)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, i := range all {
		for _, part := range schoolinfo.Parts {
			for _, s := range schoolinfo.Sections(part) {
				raw := i.Raw(part, s)
				if raw == nil || i.Meta(part, s).Source != "seed" {
					continue
				}
				n++
				clean, err := schoolinfo.Clean(part, s, raw)
				if err != nil || schoolinfo.Version(clean) != schoolinfo.Version(raw) {
					t.Errorf("%s %s/%s: %v\n%s\n%s", i.Name, part, s, err, raw, clean)
				}
			}
		}
	}
	if n < 100 {
		t.Fatalf("only %d seeded sections", n)
	}
	find := func(name string) *schoolinfo.Info {
		s := schoolinfo.Find(all, 0, name)
		if s == nil {
			t.Fatalf("no %s", name)
		}
		return s
	}
	if a := find("Keimyung University").Address(); a.Address != "" {
		t.Errorf("Keimyung has an address again: %+v", a) // it was Silla's
	}
	inha := find("Inha University")
	for _, r := range inha.Rounds(schoolinfo.D4MN) {
		for _, x := range inha.Rounds(schoolinfo.D4MN) {
			if r.N != x.N && r.Intake == x.Intake && r.Key != "" && r.Key == x.Key {
				t.Errorf("Inha's rounds %d and %d share dates", r.N, x.N)
			}
		}
	}
}

func section(t *testing.T, school obj, part, name string) obj {
	t.Helper()
	for _, s := range school["sections"].([]any) {
		if s := s.(obj); s["part"] == part && s["section"] == name {
			return s
		}
	}
	t.Fatalf("no %s/%s in %v", part, name, school)
	return nil
}

func TestSchoolInfoEdits(t *testing.T) {
	env := testutil.Open(t)
	person := func(role string, teams ...string) string {
		staffRole := auth.RoleConsultant
		if role == "admin" {
			staffRole = auth.RoleAdmin
		}
		id, _ := env.SeedStaff(t, staffRole)
		env.SetDashboard(t, id, role, teams...)
		return env.Token(t, id)
	}
	admin, boss, other := person("admin"), person("manager", "d4mn"), person("manager", "d2mn")
	staff, colleague := person("staff", "d4mn"), person("staff", "d4mn")
	do := func(tok, method, path string, body any, want int) obj {
		t.Helper()
		rec := env.Do(t, method, "/admin/v1/"+path, tok, body)
		if rec.Code != want {
			t.Fatalf("%s %s: %d, want %d: %s", method, path, rec.Code, want, rec.Body)
		}
		var out obj
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}
	name := "Test " + uuid.NewString()[:8]
	t.Cleanup(func() { env.Exec(t, `delete from app.school_info where name = $1`, name) })

	do(staff, "POST", "school-info", obj{"name": name, "teams": []string{"d4mn"}}, http.StatusForbidden)
	do(boss, "POST", "school-info", obj{"name": name, "teams": []string{"d9"}}, http.StatusBadRequest)
	id := do(boss, "POST", "school-info", obj{"name": name, "teams": []string{"d4mn"}}, http.StatusCreated)["id"].(string)
	do(boss, "POST", "school-info", obj{"name": " " + name, "teams": []string{"d4mn"}}, http.StatusConflict)
	row := func() []any {
		t.Helper()
		for _, s := range do(staff, "GET", "school-info", nil, 200)["schools"].([]any) {
			if s.(obj)["id"] == id {
				return s.(obj)["missing"].(obj)["d4mn"].([]any)
			}
		}
		t.Fatal("not in the list")
		return nil
	}
	if got := row(); len(got) != 4 {
		t.Fatalf("missing of a new school: %v", got)
	}

	get := func(tok, part, sec string) obj {
		t.Helper()
		return section(t, do(tok, "GET", "school-info/"+id, nil, 200), part, sec)
	}
	put := func(tok, part, sec string, value, seen any, want int) obj {
		t.Helper()
		return do(tok, "PUT", "school-info/"+id+"/"+part+"/"+sec, obj{"value": value, "seen": seen}, want)
	}

	// The team's manager edits at once; another team's can't.
	put(other, "all", "address", obj{"address": "서울"}, "", http.StatusForbidden)
	if got := put(boss, "all", "address", obj{"address": "서울", "phone": "02"}, "", 200); got["applied"] != true {
		t.Fatalf("a manager's edit: %v", got)
	}
	if a := get(staff, "all", "address"); a["edit"] != "suggest" || a["source"] != "person" || a["value"].(obj)["address"] != "서울" {
		t.Fatalf("the address: %v", a)
	}
	put(boss, "all", "address", obj{"address": "부산"}, "", http.StatusConflict) // edited from an old copy

	// A consultant suggests; they and the manager see it, a colleague doesn't.
	seen := get(staff, "all", "address")["seen"]
	put(staff, "all", "address", obj{"address": "서울", "phone": "02"}, seen, http.StatusBadRequest) // nothing changed
	if got := put(staff, "all", "address", obj{"address": "대전"}, seen, 200); got["applied"] != false || got["requestId"] == nil {
		t.Fatalf("a consultant's edit: %v", got)
	}
	waiting := func(tok string) []any { return get(tok, "all", "address")["requests"].([]any) }
	if a := get(staff, "all", "address"); a["value"].(obj)["address"] != "서울" {
		t.Fatal("a suggestion was made at once")
	}
	if len(waiting(staff)) != 1 || len(waiting(boss)) != 1 || len(waiting(colleague)) != 0 {
		t.Fatalf("who sees it: %v %v %v", waiting(staff), waiting(boss), waiting(colleague))
	}
	decide := func(tok, req, decision string, want int) {
		t.Helper()
		do(tok, "POST", "change-requests/"+req+"/decision", obj{"decision": decision}, want)
	}
	req := waiting(boss)[0].(obj)["id"].(string)
	decide(boss, req, "approve", 200)
	if a := get(staff, "all", "address"); a["value"].(obj)["address"] != "대전" || a["requests"].([]any)[0].(obj)["status"] != "approved" {
		t.Fatalf("after approval: %v", a)
	}

	// One made before somebody else's change isn't approved over it.
	seen = get(staff, "all", "address")["seen"]
	req = put(staff, "all", "address", obj{"address": "광주"}, seen, 200)["requestId"].(string)
	put(boss, "all", "address", obj{"address": "제주"}, seen, 200)
	decide(boss, req, "approve", http.StatusConflict)
	if a := get(boss, "all", "address"); a["value"].(obj)["address"] != "제주" {
		t.Fatalf("overwritten: %v", a)
	}
	decide(boss, req, "decline", 200)

	// A D4 school's visa type is the admin's to decide, for a manager too.
	visa := obj{"types": obj{"*": "code"}}
	put(staff, "d4mn", "visa", obj{"types": obj{"*": "top"}}, "", http.StatusBadRequest) // D2's word
	req = put(staff, "d4mn", "visa", visa, "", 200)["requestId"].(string)
	decide(boss, req, "approve", http.StatusNotFound) // not on a manager's list
	decide(admin, req, "approve", 200)
	if got := put(boss, "d4mn", "steps", obj{"interview": obj{"*": "no"}}, "", 200); got["applied"] != false {
		t.Fatalf("a manager changed the interview: %v", got)
	}
	if got := put(admin, "d4mn", "steps", obj{"interview": obj{"*": "no"}}, "", 200); got["applied"] != true {
		t.Fatalf("an admin's edit: %v", got)
	}

	next := time.Now().AddDate(0, 2, 0)
	put(boss, "d4mn", "rounds", obj{"rounds": []obj{{"intake": next.Format("2006-01"), "n": 1, "dates": obj{"documents": "tomorrow"}}}}, "", http.StatusBadRequest)
	put(boss, "d4mn", "rounds", obj{"rounds": []obj{{"intake": next.Format("2006-01"), "n": 1, "dates": obj{"documents": next.Format(time.DateOnly)}}}}, "", 200)
	if got := row(); len(got) != 0 {
		t.Fatalf("still missing: %v", got)
	}
	do(boss, "PUT", "school-info/"+id+"/d2/steps", obj{"value": obj{}, "seen": ""}, http.StatusForbidden)
	do(boss, "PUT", "school-info/"+id+"/d4mn/address", obj{"value": obj{}, "seen": ""}, http.StatusNotFound)
	do(boss, "GET", "school-info/"+uuid.NewString(), nil, http.StatusNotFound)
}

// The D2 rounds are the app page's own.
func TestSchoolInfoPageRounds(t *testing.T) {
	e := newEditor(t)
	var info string
	if err := e.env.Pool.QueryRow(context.Background(), `insert into app.school_info (name, school_id, teams) values ('Info ' || $1::text, $1::text::uuid, '{d2kr}') returning id::text`, e.id).Scan(&info); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.env.Exec(t, `delete from app.school_info where id = $1`, info) })
	boss, _ := e.env.SeedStaff(t, auth.RoleConsultant)
	e.env.SetDashboard(t, boss, "manager", "d2kr")
	e.tok = e.env.Token(t, boss)
	s := section(t, e.do("GET", "/admin/v1/school-info/"+info, nil, 200), "d2", "rounds")
	if s["edit"] != "direct" {
		t.Fatalf("rounds: %v", s)
	}
	value := obj{"pages": []obj{{"id": e.page, "rounds": []obj{{"n": 1, "start": "2027-03-02", "end": "2027-03-20", "closed": false, "otherIntake": false}}}}}
	e.do("PUT", "/admin/v1/school-info/"+info+"/d2/rounds", obj{"value": value, "seen": s["seen"]}, 200)
	e.do("PUT", "/admin/v1/school-info/"+info+"/d2/rounds", obj{"value": obj{"pages": []obj{{"id": e.page, "rounds": []obj{}}}}, "seen": s["seen"]}, 409)
	s = section(t, e.do("GET", "/admin/v1/school-info/"+info, nil, 200), "d2", "rounds")
	r := s["value"].(obj)["pages"].([]any)[0].(obj)["rounds"].([]any)[0].(obj)
	if r["end"] != "2027-03-20" || r["app"] != "2027-03-02 → 2027-03-20" {
		t.Fatalf("saved round: %v", r)
	}
}

// Two people save the same thing at the same moment: the second is told, and doesn't write over the first.
func TestSchoolSavesAtOnce(t *testing.T) {
	e := newEditor(t)
	var info string
	if err := e.env.Pool.QueryRow(context.Background(), `insert into app.school_info (name, school_id, teams) values ('Info ' || $1::text, $1::text::uuid, '{d2kr}') returning id::text`, e.id).Scan(&info); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.env.Exec(t, `delete from app.school_info where id = $1`, info) })
	boss, _ := e.env.SeedStaff(t, auth.RoleEditor)
	e.env.SetDashboard(t, boss, "admin")
	e.tok = e.env.Token(t, boss)
	round := func(end string) []obj {
		return []obj{{"n": 1, "start": "2027-03-02", "end": end, "closed": false, "otherIntake": false}}
	}
	// meanwhile runs the save while another person's of the same rounds is about to be finished.
	meanwhile := func(end, method, path string, body any) {
		t.Helper()
		tx, err := e.env.Pool.Begin(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(context.Background()) //nolint:errcheck
		if _, err := tx.Exec(context.Background(), `update app.school_pages set summary = jsonb_set(summary, '{rounds}', $2) where id = $1`, e.page, round(end)); err != nil {
			t.Fatal(err)
		}
		code := make(chan int)
		go func() { code <- e.env.Do(t, method, path, e.tok, body).Code }()
		time.Sleep(300 * time.Millisecond)
		if err := tx.Commit(context.Background()); err != nil {
			t.Fatal(err)
		}
		if got := <-code; got != http.StatusConflict {
			t.Errorf("%s: %d, want 409", path, got)
		}
	}

	s := section(t, e.do("GET", "/admin/v1/school-info/"+info, nil, 200), "d2", "rounds")
	meanwhile("2027-03-10", "PUT", "/admin/v1/school-info/"+info+"/d2/rounds",
		obj{"value": obj{"pages": []obj{{"id": e.page, "rounds": round("2027-03-20")}}}, "seen": s["seen"]})

	var slug string
	if err := e.env.Pool.QueryRow(context.Background(), `select slug from app.schools where id = $1`, e.id).Scan(&slug); err != nil {
		t.Fatal(err)
	}
	file := obj{"schools": []obj{{"slug": slug, "pages": []obj{{"id": e.page, "summary": obj{"rounds": round("2027-03-20")}}}}}}
	c := e.do("POST", "/admin/v1/schools/import/preview", file, 200)["changes"].([]any)[0].(obj)
	file["apply"] = []obj{{"key": c["key"], "seen": c["seen"]}}
	meanwhile("2027-03-11", "POST", "/admin/v1/schools/import", file)
}

// The export goes back in without a change; a changed part is listed, with who edited it here, and saved when picked.
func TestImportSchools(t *testing.T) {
	e := newEditor(t)
	// Downloading is for managers and admins; an editor who manages a team does the whole round.
	boss, _ := e.env.SeedStaff(t, auth.RoleEditor)
	e.env.SetDashboard(t, boss, "manager", "d2kr")
	e.tok = e.env.Token(t, boss)
	export := func() obj { return e.do("GET", "/admin/v1/schools/export", nil, 200) }
	all := export()
	got := e.do("POST", "/admin/v1/schools/import/preview", all, 200)
	if c, p := got["changes"].([]any), got["problems"].([]any); len(c) != 0 || len(p) != 0 {
		t.Fatalf("the export as it is: %d changes, %d problems: %.2000v %.500v", len(c), len(p), c, p)
	}
	e.save(obj{"dorms": []obj{{"name": "A", "fee": 1}}}, 200)

	mine := func(f obj) obj { // only this test's school
		for _, s := range f["schools"].([]any) {
			if ps := s.(obj)["pages"].([]any); len(ps) > 0 && ps[0].(obj)["id"] == e.page {
				return obj{"schools": []any{s}}
			}
		}
		t.Fatal("not in the export")
		return nil
	}
	file := mine(export())
	page := file["schools"].([]any)[0].(obj)["pages"].([]any)[0].(obj)
	page["detail"].(obj)["dorms"] = []obj{{"name": "A", "fee": 2}}
	page["summary"].(obj)["rounds"] = []obj{{"n": 1, "start": "2027-03-02", "end": "2027-03-20", "closed": false, "otherIntake": false}}
	got = e.do("POST", "/admin/v1/schools/import/preview", file, 200)
	changes := got["changes"].([]any)
	var dorms, rounds obj
	for _, c := range changes {
		switch c := c.(obj); c["section"] {
		case "dorms":
			dorms = c
		case "rounds":
			rounds = c
		}
	}
	if len(changes) != 2 || dorms == nil || rounds == nil || dorms["edited"] == nil || rounds["edited"] != nil {
		t.Fatalf("preview: %v", got)
	}
	pick := func(c obj) obj { return obj{"key": c["key"], "seen": c["seen"]} }
	file["apply"] = []obj{pick(rounds)}
	if n := e.do("POST", "/admin/v1/schools/import", file, 200)["saved"]; n != 1.0 {
		t.Fatalf("saved %v", n)
	}
	now := e.do("GET", e.pagePath(), nil, 200)["content"].(obj)
	if len(now["rounds"].([]any)) != 1 || now["dorms"].([]any)[0].(obj)["fee"] != 1.0 {
		t.Fatalf("after: %v", now)
	}
	// The dorms changed here since the preview: nothing is saved over that.
	e.save(obj{"dorms": []obj{{"name": "A", "fee": 3}}}, 200)
	file["apply"] = []obj{pick(dorms)}
	e.do("POST", "/admin/v1/schools/import", file, 409)
	// An import isn't a person's edit.
	page["summary"].(obj)["rounds"] = []obj{}
	for _, c := range e.do("POST", "/admin/v1/schools/import/preview", file, 200)["changes"].([]any) {
		if c := c.(obj); c["section"] == "rounds" && c["edited"] != nil {
			t.Fatalf("imported rounds said to be edited: %v", c)
		}
	}
	e.do("POST", "/admin/v1/schools/import/preview", obj{"schools": []obj{{"slug": "no-such"}}}, 200)
	e.do("POST", "/admin/v1/schools/import/preview", obj{}, 400)
	e.tok = e.viewer
	e.do("POST", "/admin/v1/schools/import/preview", file, 403)
	e.do("POST", "/admin/v1/schools/import", file, 403)
}

// Only a student who applies through the Seoul office sees Eduline's fee; for the others it is null, never 0 ("free").
func TestAgencyFeeShown(t *testing.T) {
	env := testutil.Open(t)
	fee := func(account string) []any {
		t.Helper()
		var out struct {
			Universities []map[string]any `json:"universities"`
		}
		rec := env.Do(t, "GET", "/v1/universities", env.Token(t, account), nil)
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Universities) == 0 {
			t.Fatalf("%d %.300s", rec.Code, rec.Body)
		}
		fees := []any{}
		for _, u := range out.Universities {
			v, ok := u["agencyFee"]
			if !ok {
				t.Fatal("no agencyFee field: old builds read it")
			}
			fees = append(fees, v)
		}
		return fees
	}
	known := func(fees []any) bool { return slices.ContainsFunc(fees, func(v any) bool { return v != nil }) }
	student := func(group, from string) string {
		id, _ := env.SeedStudent(t, "Bat", "Dorj")
		env.SetStudentGroup(t, id, group)
		env.Exec(t, `update app.students set apply_from = $2 where account_id = $1`, id, from)
		return id
	}
	kr, mn := student("higher", "kr"), student("higher", "mn")
	for id, want := range map[string]bool{kr: true, mn: false, student("academy", "kr"): false} {
		if got := known(fee(id)); got != want {
			t.Errorf("student %s sees a fee: %v, want %v", id, got, want)
		}
	}
	parent, _ := env.SeedGuardian(t)
	env.LinkGuardian(t, parent, kr)
	if !known(fee(parent)) {
		t.Error("a D2 Korea student's parent sees no fee")
	}
	env.LinkGuardian(t, parent, mn)
	if known(fee(parent)) {
		t.Error("a D2 Mongolia student's parent sees a fee")
	}
}
