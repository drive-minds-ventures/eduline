package crm_test

import (
	"fmt"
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
	stu := e.Token(t, sid)
	e.Exec(t, "update app.students set bitrix_contact_id=null where bitrix_contact_id=$1", *deal.ContactID)
	e.Exec(t, "update app.students set bitrix_contact_id=$2 where account_id=$1", sid, *deal.ContactID)
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d/advisor-forms", deal.ID)
	const student = "/v1/advisor-forms/topik"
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
			if f.Key == "topik" {
				return f
			}
		}
		t.Fatal("template missing")
		return form{}
	}
	review := func(action string, rev int, feedback string, want int) {
		r := e.do(t, "POST", path, admin, map[string]any{"studentId": sid, "key": "topik", "action": action, "revision": rev, "feedback": feedback})
		if r.Code != want {
			t.Fatalf("%s: %d %s", action, r.Code, r.Body)
		}
	}
	if e.do(t, "GET", path, viewer, nil).Code != 403 || e.do(t, "GET", student, stu, nil).Code != 404 {
		t.Fatal("access before request")
	}
	review("request", 0, "", 200)
	review("request", 0, "", 409)
	if e.do(t, "GET", student, e.Token(t, other), nil).Code != 404 {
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
	if e.do(t, "PUT", student, stu, map[string]any{"revision": 1, "submit": true, "answers": map[string][]string{f.Fields[1].Code: {"TOPIK II"}}}).Code != 422 {
		t.Fatal("exam choice missing")
	}
	save(1, true, "", 422)
	save(1, true, "invalid", 422)
	save(1, false, field.Options[0], 200)
	if x := list(); x.Status != "draft" || len(x.Answers) != 0 {
		t.Fatal("draft leaked")
	}
	save(1, true, field.Options[1], 409)
	save(2, true, field.Options[1], 200)
	if x := list(); x.Status != "submitted" || len(x.Answers) != 1 {
		t.Fatal("missing submission")
	}
	save(3, false, field.Options[0], 409)
	review("correct", 3, "", 400)
	review("correct", 3, "Please check", 200)
	x := decode[form](t, e.do(t, "GET", student, stu, nil), 200)
	if x.Status != "correction" || x.Feedback != "Please check" || len(x.Answers) != 1 {
		t.Fatal("correction lost")
	}
	save(4, true, field.Options[0], 200)
	if list().Feedback != "" {
		t.Fatal("stale feedback after resubmission")
	}
	review("approve", 5, "", 200)
	var count int
	if err := e.Pool.QueryRow(t.Context(), "select count(*) from app.audit_log where target=$1 and data='{}'::jsonb", "advisor_form:"+sid+":topik").Scan(&count); err != nil || count != 6 {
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
	const key = "school_application"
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
	cases := map[string][3]int{"consultation": {20, 20, 19}, "school_application": {44, 43, 39}, "school_placement_test": {12, 12, 11}, "topik": {3, 3, 1}, "ielts_toefl": {3, 3, 1}}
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
						v = map[string]string{"arc": "990101-5123456", "passport": "E1234567", "phone": "+976 99112233", "postal_code": "02841", "bank_account": "110-123-456789"}[q.Format]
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

func TestAdvisorSchoolSuggestions(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	deal := e.find(t, admin, "entityTypeId=2&categoryId=5", func(r rowOut) bool { return r.ContactID != nil })
	sid, _ := e.SeedStudent(t, "test", "Suggestions")
	e.Exec(t, "update app.students set bitrix_contact_id=null where bitrix_contact_id=$1", *deal.ContactID)
	e.Exec(t, "update app.students set bitrix_contact_id=$2 where account_id=$1", sid, *deal.ContactID)
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d/advisor-forms", deal.ID)
	type row struct {
		Key              string
		SuggestedSchools []string
	}
	check := func(want int) {
		t.Helper()
		forms := decode[[]row](t, e.do(t, "GET", path, admin, nil), 200)
		if len(forms) != 5 {
			t.Fatal("missing forms")
		}
		for _, f := range forms {
			n := want
			if f.Key == "consultation" || f.Key == "school_placement_test" {
				n = 0
			}
			if len(f.SuggestedSchools) != n {
				t.Fatalf("%s: got %d suggestions want %d", f.Key, len(f.SuggestedSchools), n)
			}
		}
	}
	check(0)
	for _, degree := range []string{"ba", "ma"} {
		e.Exec(t, `update app.students set group_id='higher',degree=$2 where account_id=$1`, sid, degree)
		e.Exec(t, `insert into app.student_school_choices(student_id,rank,school_id,page_id)
 select $1,1,p.school_id,p.id from app.school_pages p join app.school_requirements r on r.school_id=p.school_id
 join app.schools s on s.id=p.school_id and s.published
 where r.degree=$2 and p.level=case when $2='ba' then 'undergrad' else 'grad' end
 and r.title ilike '%TOPIK%' and r.title ilike '%IELTS%' limit 1`, sid, degree)
		check(1)
		e.Exec(t, "update app.student_school_choices set status='declined' where student_id=$1", sid)
		check(0)
		e.Exec(t, "delete from app.student_school_choices where student_id=$1", sid)
	}
}
