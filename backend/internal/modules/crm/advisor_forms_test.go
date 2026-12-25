package crm_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

func TestAdvisorForms(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	_, _, viewer := e.staff(t, auth.RoleViewer, "staff", "d4mn")
	deal := e.find(t, admin, "entityTypeId=2&categoryId=5", func(r rowOut) bool { return r.ContactID != nil })
	sid, _ := e.SeedStudent(t, "test", "Form")
	other, _ := e.SeedStudent(t, "test", "Other")
	e.SetStudentGroup(t, sid, "language")
	e.SetStudentGroup(t, other, "language")
	stu := e.Token(t, sid)
	e.Exec(t, "update app.students set bitrix_contact_id=null where bitrix_contact_id=$1", *deal.ContactID)
	e.Exec(t, "update app.students set bitrix_contact_id=$2 where account_id=$1", sid, *deal.ContactID)
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d/advisor-forms", deal.ID)
	const student = "/v1/advisor-forms/admission_language"
	type form struct {
		Key, Status, Feedback string
		Revision              int
		Answers               map[string][]string
		Fields                []struct {
			Code    string
			Options []string
		}
	}
	list := func() form {
		for _, f := range decode[[]form](t, e.do(t, "GET", path, admin, nil), 200) {
			if f.Key == "admission_language" {
				return f
			}
		}
		t.Fatal("template missing")
		return form{}
	}
	review := func(action string, rev int, feedback string, want int) {
		r := e.do(t, "POST", path, admin, map[string]any{"studentId": sid, "key": "admission_language", "action": action, "revision": rev, "feedback": feedback})
		if r.Code != want {
			t.Fatalf("%s: %d %s", action, r.Code, r.Body)
		}
	}
	if e.do(t, "GET", path, viewer, nil).Code != 403 || e.do(t, "GET", student, stu, nil).Code != 200 {
		t.Fatal("access before request")
	}
	base := strings.TrimSuffix(path, "advisor-forms")
	check := func(done int) {
		t.Helper()
		studentLists := e.do(t, "GET", "/v1/checklists", stu, nil)
		staffLists := e.do(t, "GET", base+"checklists", admin, nil)
		if staffLists.Code != 200 || studentLists.Body.String() != staffLists.Body.String() || strings.Contains(staffLists.Body.String(), "answers") {
			t.Fatalf("different checklists: %s %s", studentLists.Body, staffLists.Body)
		}
		lists := decode[struct{ Forms struct{ Done, Total int } }](t, studentLists, 200)
		if lists.Forms.Done != done || lists.Forms.Total == 0 {
			t.Fatalf("form progress: %+v", lists)
		}
	}
	review("request", 0, "", 200)
	review("request", 0, "", 409)
	if blank := decode[form](t, e.do(t, "GET", student, e.Token(t, other), nil), 200); blank.Status != "new" || len(blank.Answers) != 0 {
		t.Fatal("other student's answers visible")
	}
	f := list()
	field := f.Fields[0]
	save := func(rev int, submit bool, value string, want int) {
		r := e.do(t, "PUT", student, stu, map[string]any{"revision": rev, "submit": submit, "answers": map[string][]string{field.Code: {value}}})
		if r.Code != want {
			t.Fatalf("save: %d %s", r.Code, r.Body)
		}
	}
	save(1, true, "", 422)
	save(1, true, "invalid", 422)
	save(1, false, field.Options[0], 200)
	check(0)
	if x := list(); x.Status != "draft" || len(x.Answers) != 0 {
		t.Fatal("draft leaked")
	}
	save(1, true, field.Options[1], 409)
	save(2, true, field.Options[1], 200)
	check(1)
	if x := list(); x.Status != "submitted" || len(x.Answers) != 1 {
		t.Fatal("missing submission")
	}
	save(3, false, field.Options[0], 409)
	review("correct", 3, "", 400)
	review("correct", 3, "Please check", 200)
	check(0)
	x := decode[form](t, e.do(t, "GET", student, stu, nil), 200)
	if x.Status != "correction" || x.Feedback != "Please check" || len(x.Answers) != 1 {
		t.Fatal("correction lost")
	}
	save(4, true, field.Options[0], 200)
	if list().Feedback != "" {
		t.Fatal("stale feedback after resubmission")
	}
	review("approve", 5, "", 200)
	check(1)
	var count int
	if err := e.Pool.QueryRow(t.Context(), "select count(*) from app.audit_log where target=$1 and data='{}'::jsonb", "advisor_form:"+sid+":admission_language").Scan(&count); err != nil || count != 6 {
		t.Fatalf("audit count %d: %v", count, err)
	}
	save(6, false, field.Options[1], 409)
	if list().Status != "approved" {
		t.Fatal("not approved")
	}
}

func TestRestrictedFormReview(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	cid, _, consultant := e.staff(t, auth.RoleConsultant, "staff", "cc")
	deal := e.find(t, admin, "entityTypeId=2&categoryId=1", func(r rowOut) bool { return r.AssignedByID != nil && r.ContactID != nil })
	e.Exec(t, "update app.staff_members set bitrix_user_id=null where bitrix_user_id=$1", *deal.AssignedByID)
	e.Exec(t, "update app.staff_members set bitrix_user_id=$1 where account_id=$2", *deal.AssignedByID, cid)
	sid, _ := e.SeedStudent(t, "test", "Restricted")
	e.Exec(t, "update app.students set bitrix_contact_id=null where bitrix_contact_id=$1", *deal.ContactID)
	e.Exec(t, "update app.students set bitrix_contact_id=$2 where account_id=$1", sid, *deal.ContactID)
	const key = "admission_personal"
	e.Exec(t, `insert into app.advisor_forms(student_id,form_key,status,feedback,answers) values($1,$2,'submitted','private','{"answer":["private"]}')`, sid, key)
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d/advisor-forms", deal.ID)
	type row struct {
		Key, Feedback string
		Answers       map[string][]string
		CanReview     bool
	}
	for _, f := range decode[[]row](t, e.do(t, "GET", path, consultant, nil), 200) {
		if f.Key != key {
			continue
		}
		if f.CanReview || f.Feedback != "" || len(f.Answers) > 0 {
			t.Fatal("restricted review details disclosed")
		}
		if r := e.do(t, "POST", path, consultant, map[string]any{"studentId": sid, "key": key, "revision": 1, "action": "approve"}); r.Code != 403 {
			t.Fatalf("restricted approval: %d", r.Code)
		}
		return
	}
	t.Fatal("missing template")
}

func TestAdvisorTemplateRoundTrips(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	deal := e.find(t, admin, "entityTypeId=2&categoryId=5", func(r rowOut) bool { return r.ContactID != nil })
	sid, _ := e.SeedStudent(t, "test", "Templates")
	stu := e.Token(t, sid)
	e.Exec(t, "update app.students set bitrix_contact_id=null where bitrix_contact_id=$1", *deal.ContactID)
	e.Exec(t, "update app.students set bitrix_contact_id=$2 where account_id=$1", sid, *deal.ContactID)
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d/advisor-forms", deal.ID)
	type form struct {
		Key, Status string
		Answers     map[string][]string
		Fields      []struct {
			Code, Type, Format string
			Options            []string
			ShowIf             *struct{ Code, Value string }
		}
	}
	e.Exec(t, "update app.students set group_id='higher', apply_from='kr' where account_id=$1", sid)
	cases := map[string][3]int{}
	for _, retired := range []string{"admission_portal", "consultation", "school_placement_test", "topik", "ielts_toefl", "school_application"} {
		if res := e.do(t, "POST", path, admin, map[string]any{"studentId": sid, "action": "request", "key": retired, "revision": 0}); res.Code != 404 {
			t.Fatalf("unexpected request for %s: %d", retired, res.Code)
		}
	}
	e.Exec(t, `insert into app.advisor_forms(student_id,form_key,status) values($1,'topik','approved')`, sid)
	if res := e.do(t, "GET", "/v1/advisor-forms/topik", stu, nil); res.Code != 200 {
		t.Fatal("previously sent card unavailable")
	}
	for section, count := range map[string]int{"personal": 14, "education": 9, "family": 11, "finance": 5, "language": 5, "history": 4} {
		cases["admission_"+section] = [3]int{count, count, count}
	}
	for _, f := range decode[[]form](t, e.do(t, "GET", path, admin, nil), 200) {
		if f.Key == "school_application" {
			t.Fatal("old worksheet exposed")
		}
		for _, q := range f.Fields {
			if strings.HasPrefix(q.Code, "portal") {
				t.Fatalf("private field %s", q.Code)
			}
		}
	}
	for key, counts := range cases {
		t.Run(key, func(t *testing.T) {
			action := func(name string, rev int) {
				r := e.do(t, "POST", path, admin, map[string]any{"studentId": sid, "action": name, "key": key, "revision": rev, "feedback": "Check"})
				if r.Code != 200 {
					t.Fatalf("%s: %d %s", name, r.Code, r.Body)
				}
			}
			action("request", 0)
			url := "/v1/advisor-forms/" + key
			f := decode[form](t, e.do(t, "GET", url, stu, nil), 200)
			if len(f.Fields) != counts[0] {
				t.Fatalf("questions: %d", len(f.Fields))
			}
			answers := map[string][]string{}
			for _, q := range f.Fields {
				v := "Test"
				switch q.Type {
				case "select", "yesno", "multiselect":
					v = q.Options[0]
				case "date":
					v = "2028-02-29"
				case "link":
					v = "https://example.com"
				case "string":
					if q.Format != "" {
						v = map[string]string{"arc": "990101-5123456", "passport": "E1234567", "phone": "+976 99112233", "postal_code": "02841", "bank_account": "110-123-456789", "register": "УБ99112233", "email": "info@example.com"}[q.Format]
					}
				}
				answers[q.Code] = []string{v}
			}
			save := func(rev int, submit bool, count int) {
				saved := decode[form](t, e.do(t, "PUT", url, stu, map[string]any{"revision": rev, "submit": submit, "answers": answers}), 200)
				if len(saved.Answers) != count {
					t.Fatalf("revision %d: got %d answers want %d", rev, len(saved.Answers), count)
				}
				for _, q := range f.Fields {
					if q.ShowIf != nil {
						_, got := saved.Answers[q.Code]
						if got != strings.EqualFold(answers[q.ShowIf.Code][0], q.ShowIf.Value) {
							t.Fatalf("incorrect conditional answer %s", q.Code)
						}
					}
				}
			}
			save(1, false, counts[1])
			save(2, true, counts[1])
			action("correct", 3)
			for _, q := range f.Fields {
				if q.Type == "yesno" {
					answers[q.Code] = []string{q.Options[1]}
				}
			}
			save(4, true, counts[2])
			action("approve", 5)
			if decode[form](t, e.do(t, "GET", url, stu, nil), 200).Status != "approved" {
				t.Fatal("approval missing")
			}
		})
	}
}

// The registration number and dates are staff's to fill in. A form a student sent while they were still asked stays
// readable, and isn't offered.
func TestRegistrationNotAsked(t *testing.T) {
	e := openDemo(t)
	sid, _ := e.SeedStudent(t, "test", "Schools")
	other, _ := e.SeedStudent(t, "test", "Other")
	e.SetStudentGroup(t, sid, "higher")
	e.SetStudentGroup(t, other, "higher")
	token := e.Token(t, sid)
	e.Exec(t, `insert into app.student_school_choices(student_id,rank,school_id)
 select $1,row_number() over(order by id),id from app.schools where published order by id limit 2`, sid)
	e.Exec(t, `insert into app.advisor_forms(student_id,form_key,status,answers)
 select $1,'admission_portal_'||id::text,'draft','{"applicationNo":["123"]}' from app.student_school_choices where student_id=$1 and rank=1`, sid)
	const path = "/v1/advisor-forms"
	rows := decode[[]struct{ Key string }](t, e.do(t, "GET", path, token, nil), 200)
	if len(rows) != 6 {
		t.Fatalf("school forms %+v", rows)
	}
	for _, f := range rows {
		if strings.HasPrefix(f.Key, "admission_portal") {
			t.Fatalf("the registration is asked: %+v", rows)
		}
	}
	var first, second string
	if err := e.Pool.QueryRow(t.Context(), `select max(id::text) filter (where rank=1), max(id::text) filter (where rank=2)
 from app.student_school_choices where student_id=$1`, sid).Scan(&first, &second); err != nil {
		t.Fatal(err)
	}
	first, second = path+"/admission_portal_"+first, path+"/admission_portal_"+second
	if f := decode[struct{ Answers map[string][]string }](t, e.do(t, "GET", first, token, nil), 200); f.Answers["applicationNo"][0] != "123" {
		t.Fatalf("sent answers lost: %+v", f)
	}
	if e.do(t, "GET", second, token, nil).Code != 404 {
		t.Fatal("a form nobody sent")
	}
	if e.do(t, "GET", first, e.Token(t, other), nil).Code != 404 {
		t.Fatal("another student's school")
	}
	for _, field := range []string{"portalId", "portalPassword", "portalNote"} {
		if e.do(t, "PUT", first, token, map[string]any{"revision": 1, "answers": map[string][]string{field: {"123"}}}).Code != 400 {
			t.Fatal(field)
		}
	}
	e.Exec(t, "update app.student_school_choices set status='declined' where student_id=$1 and rank=1", sid)
	if e.do(t, "GET", first, token, nil).Code != 404 {
		t.Fatal("inactive school")
	}
}

// A training centre student applies to no school and for no visa: no anket, unless they also joined another programme.
func TestNoAnketForTraining(t *testing.T) {
	e := openDemo(t)
	sid, _ := e.SeedStudent(t, "test", "Training")
	e.SetStudentGroup(t, sid, "academy")
	token := e.Token(t, sid)
	anket := func() (n int) {
		for _, f := range decode[[]struct{ Key string }](t, e.do(t, "GET", "/v1/advisor-forms", token, nil), 200) {
			if strings.HasPrefix(f.Key, "admission_") {
				n++
			}
		}
		return n
	}
	if n := anket(); n != 0 {
		t.Fatalf("%d anket forms", n)
	}
	if e.do(t, "GET", "/v1/advisor-forms/admission_personal", token, nil).Code != 404 {
		t.Fatal("the anket opens")
	}
	e.Exec(t, `insert into app.advisor_forms(student_id,form_key,status,answers) values($1,'admission_family','submitted','{"fatherName":["Test"]}')`, sid)
	if n := anket(); n != 1 {
		t.Fatalf("a form already sent: %d", n)
	}
	e.Exec(t, `insert into app.student_programs(student_id,group_id,status) values($1,'language','active')
 on conflict (student_id,group_id) do update set status='active'`, sid)
	if n := anket(); n != 6 {
		t.Fatalf("also a language student: %d", n)
	}
}

// The contract form asks the visa history of everyone but D2 Korea's students, so only theirs asks it in the anket.
func TestVisaHistoryAskedOnce(t *testing.T) {
	e := openDemo(t)
	const path = "/v1/advisor-forms/admission_history"
	type form struct {
		Revision int
		Answers  map[string][]string
		Fields   []struct{ Code string }
	}
	for _, c := range []struct {
		group, from string
		asked       bool
	}{{"language", "mn", false}, {"higher", "mn", false}, {"higher", "kr", true}} {
		sid, _ := e.SeedStudent(t, "test", "Visa")
		e.Exec(t, "update app.students set group_id=$2, apply_from=$3 where account_id=$1", sid, c.group, c.from)
		token := e.Token(t, sid)
		has := func(f form) bool {
			return slices.ContainsFunc(f.Fields, func(q struct{ Code string }) bool { return q.Code == "visaRefused" || q.Code == "illegalStay" })
		}
		if f := decode[form](t, e.do(t, "GET", path, token, nil), 200); has(f) != c.asked || len(f.Fields) == 0 {
			t.Fatalf("%s %s: %+v", c.group, c.from, f.Fields)
		}
		// An app that opened the form before still sends them.
		saved := decode[form](t, e.do(t, "PUT", path, token, map[string]any{"revision": 0, "answers": map[string][]string{"visaRefused": {"Үгүй"}}}), 200)
		if _, kept := saved.Answers["visaRefused"]; kept != c.asked {
			t.Fatalf("%s %s: saved %v", c.group, c.from, saved.Answers)
		}
	}
}

func TestSchoolRequiredWorkbookForm(t *testing.T) {
	e := openDemo(t)
	sid, _ := e.SeedStudent(t, "test", "SchoolForm")
	var schoolID string
	if err := e.Pool.QueryRow(t.Context(), `select school_id from app.school_requirement_sets rs
 where degree='ba' and not exists (select from app.school_required_forms f where f.school_id=rs.school_id and f.degree=rs.degree and form_key='topik')
 order by school_id limit 1`).Scan(&schoolID); err != nil {
		t.Fatal(err)
	}
	e.Exec(t, `insert into app.school_required_forms(school_id,degree,form_key) values ($1,'ba','topik')`, schoolID)
	t.Cleanup(func() {
		e.Exec(t, `delete from app.school_required_forms where school_id=$1 and degree='ba' and form_key='topik'`, schoolID)
	})
	e.Exec(t, `insert into app.student_school_choices(student_id,rank,school_id) values ($1,1,$2)`, sid, schoolID)
	token := e.Token(t, sid)
	hasForm := func() bool {
		rows := decode[[]struct{ Key string }](t, e.do(t, "GET", "/v1/advisor-forms", token, nil), 200)
		for _, row := range rows {
			if row.Key == "topik" {
				return true
			}
		}
		return false
	}
	if !hasForm() {
		t.Fatal("selected school's required form missing")
	}
	e.Exec(t, "update app.students set degree='ma' where account_id=$1", sid)
	if hasForm() {
		t.Fatal("bachelor form included for a master's application")
	}
	e.Exec(t, "update app.students set degree='ba' where account_id=$1", sid)
	e.Exec(t, "update app.student_school_choices set status='declined' where student_id=$1", sid)
	if hasForm() {
		t.Fatal("declined school's form still required")
	}
}

func TestStudentFormList(t *testing.T) {
	e := openDemo(t)
	id, _ := e.SeedStudent(t, "test", "List")
	other, _ := e.SeedStudent(t, "test", "Other")
	e.SetStudentGroup(t, id, "higher")
	e.SetStudentGroup(t, other, "higher")
	e.Exec(t, `insert into app.advisor_forms(student_id,form_key,status,feedback,answers) values
 ($1,'admission_education','correction','Check year','{"highSchool":["Private school"]}'),
 ($1,'school_application','draft','private','{}'),
 ($1,'topik','approved','','{}')`, id)
	const path = "/v1/advisor-forms"
	token := e.Token(t, other)
	fresh := decode[[]struct {
		Key, Status, Feedback string
		Filled                int
	}](t, e.do(t, "GET", path, token, nil), 200)
	if len(fresh) != 6 {
		t.Fatalf("got %d templates", len(fresh))
	}
	for _, r := range fresh {
		if r.Status != "new" || r.Feedback != "" || r.Filled != 0 {
			t.Fatal("another student's data leaked")
		}
		if e.do(t, "GET", path+"/"+r.Key, token, nil).Code != 200 {
			t.Fatal(r.Key)
		}
	}
	if e.do(t, "GET", path+"/topik", token, nil).Code != 404 {
		t.Fatal("retired form exposed")
	}
	for _, submit := range []bool{false, true} {
		url := path + "/admission_education"
		if submit {
			url = path + "/admission_family"
		}
		key := "highSchool"
		if submit {
			key = "fatherName"
		}
		body := map[string]any{"revision": 0, "submit": submit, "answers": map[string][]string{key: {"Test"}}}
		saved := decode[struct {
			Status   string
			Revision int
		}](t, e.do(t, "PUT", url, token, body), 200)
		if saved.Revision != 1 || submit && saved.Status != "submitted" || !submit && saved.Status != "draft" {
			t.Fatal(saved)
		}
		if e.do(t, "PUT", url, token, body).Code != 409 {
			t.Fatal("duplicate first save")
		}
	}
	res := e.do(t, "GET", path, e.Token(t, id), nil)
	if strings.Contains(res.Body.String(), "Private school") || strings.Contains(res.Body.String(), "answers") || res.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("answer data or cache policy")
	}
	rows := decode[[]struct {
		Key, Status, Feedback string
		Filled, Total         int
	}](t, res, 200)
	if len(rows) != 6 || rows[1].Key != "admission_education" || rows[1].Feedback != "Check year" || rows[1].Filled != 1 || rows[1].Total != 9 {
		t.Fatalf("summaries: %+v", rows)
	}
}

// At the online registration the forms staff register with are due; at the stage before they aren't.
func TestFormsDueAtRegistration(t *testing.T) {
	e := openDemo(t)
	sid, _ := e.SeedStudent(t, "test", "Registering")
	var list struct {
		Items []struct{ ID, ContactID, ParentID2 int64 }
	}
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.list", map[string]any{"entityTypeId": 1046, "filter": map[string]any{"categoryId": 25}}, &list); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list.Items, func(x struct{ ID, ContactID, ParentID2 int64 }) bool { return x.ContactID > 0 })
	if i < 0 {
		t.Fatal("no application in the demo portal")
	}
	it := list.Items[i]
	e.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id = $1`, it.ContactID)
	e.Exec(t, `update app.students set group_id = 'higher', apply_from = 'mn', bitrix_contact_id = $2, bitrix_deal_id = nullif($3::bigint, 0) where account_id = $1`,
		sid, it.ContactID, it.ParentID2)
	t.Cleanup(func() {
		e.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where account_id = $1`, sid)
	})
	due := func(stage string) (keys []string) {
		t.Helper()
		if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.update", map[string]any{"entityTypeId": 1046, "id": it.ID,
			"fields": map[string]any{"stageId": stage}}, nil); err != nil {
			t.Fatal(err)
		}
		for _, f := range decode[[]struct {
			Key string
			Due bool
		}](t, e.do(t, "GET", "/v1/advisor-forms", e.Token(t, sid), nil), 200) {
			if f.Due && strings.HasPrefix(f.Key, "admission_") {
				keys = append(keys, f.Key)
			}
		}
		return keys
	}
	if got := due("DT1046_25:UC_DGBEVJ"); len(got) != 0 {
		t.Fatalf("collecting papers: %v", got)
	}
	want := []string{"admission_personal", "admission_education", "admission_family", "admission_language"}
	if got := due("DT1046_25:PREPARATION"); !slices.Equal(got, want) {
		t.Fatalf("at the registration: %v", got)
	}
}
