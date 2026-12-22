package crm_test

import (
	"fmt"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

// The student's anket in the app and the card's admissions details are one set of answers: what the student sends
// shows on each of their university items, and what a consultant changes there shows in the app and on the student's
// other items. Drafts stay the student's; per-university fields stay on their item.
func TestAnketSyncsBothWays(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")

	// A student with two university items.
	byContact := map[int64][]int64{}
	var contact int64
	for _, cat := range []int{27, 33} {
		rows := decode[struct {
			Rows []rowOut `json:"rows"`
		}](t, e.do(t, "GET", fmt.Sprintf("/admin/v1/crm/records?entityTypeId=1050&categoryId=%d", cat), admin, nil), 200).Rows
		for _, r := range rows {
			if r.ContactID != nil {
				byContact[*r.ContactID] = append(byContact[*r.ContactID], r.ID)
				if len(byContact[*r.ContactID]) == 2 && contact == 0 {
					contact = *r.ContactID
				}
			}
		}
	}
	if contact == 0 {
		t.Fatal("the demo portal needs a student with two university items")
	}
	a, b := byContact[contact][0], byContact[contact][1]
	e.Exec(t, "delete from app.crm_extras where entity_type_id = 1050 and item_id = any($1)", []int64{a, b}) // the test database is shared
	sid, _ := e.SeedStudent(t, "test", "Anket")
	e.Exec(t, "update app.students set bitrix_contact_id=null where bitrix_contact_id=$1", contact)
	e.Exec(t, "update app.students set bitrix_contact_id=$2 where account_id=$1", sid, contact)
	stu := e.Token(t, sid)

	extras := func(id int64) map[string]any {
		t.Helper()
		return decode[map[string]map[string]any](t, e.do(t, "GET", fmt.Sprintf("/admin/v1/crm/flow/extras/1050/%d", id), admin, nil), 200)["admissions"]
	}
	put := func(id int64, v map[string]any) {
		t.Helper()
		decode[map[string]any](t, e.do(t, "PUT", fmt.Sprintf("/admin/v1/crm/flow/extras/1050/%d/admissions", id), admin, map[string]any{"value": v}), 200)
	}
	type formOut struct {
		Status   string
		Revision int
		Answers  map[string][]string
	}
	const form = "/v1/advisor-forms/admission_personal"
	read := func() formOut { t.Helper(); return decode[formOut](t, e.do(t, "GET", form, stu, nil), 200) }
	send := func(submit bool, answers map[string][]string) {
		t.Helper()
		decode[formOut](t, e.do(t, "PUT", form, stu, map[string]any{"revision": read().Revision, "submit": submit, "answers": answers}), 200)
	}

	// Typed by a consultant before the student opened the form: the app shows it, and so does the other item.
	put(a, map[string]any{"addressMn": "Улаанбаатар", "portalNote": "only this school"})
	e.runJobs(t)
	if f := read(); f.Status != "draft" || len(f.Answers["addressMn"]) != 1 || f.Answers["addressMn"][0] != "Улаанбаатар" {
		t.Fatalf("consultant's answer not in the app: %+v", f)
	}
	if x := extras(b); x["addressMn"] != "Улаанбаатар" || x["portalNote"] != nil {
		t.Fatalf("shared field not on the other item, or per-university field copied: %v", x)
	}

	// A draft stays the student's.
	send(false, map[string][]string{"nameKorean": {"바트"}, "addressMn": {"Улаанбаатар"}})
	e.runJobs(t)
	if x := extras(a); x["nameKorean"] != nil {
		t.Fatalf("draft reached the card: %v", x)
	}

	// Sent: on both items, the per-university field kept.
	send(true, map[string][]string{"nameKorean": {"바트"}, "addressMn": {"Дархан"}, "gender": {"Эрэгтэй"}})
	e.runJobs(t)
	for _, id := range []int64{a, b} {
		if x := extras(id); x["nameKorean"] != "바트" || x["addressMn"] != "Дархан" || x["gender"] != "Эрэгтэй" {
			t.Fatalf("item %d after the student sent: %v", id, x)
		}
	}
	if x := extras(a); x["portalNote"] != "only this school" {
		t.Fatalf("per-university field lost: %v", x)
	}

	// A consultant corrects one: the app shows it (still sent, waiting for review), and so does the other item.
	put(b, map[string]any{"nameKorean": "바트르"})
	e.runJobs(t)
	if f := read(); f.Status != "submitted" || f.Answers["nameKorean"][0] != "바트르" || f.Answers["addressMn"][0] != "Дархан" {
		t.Fatalf("app after the consultant's change: %+v", f)
	}
	if x := extras(a); x["nameKorean"] != "바트르" {
		t.Fatalf("other item after the consultant's change: %v", x)
	}

	// Running the copy again changes nothing more.
	count := func() (n int) {
		t.Helper()
		if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.audit_log where target = $1`, fmt.Sprintf("crm:1050:%d", a)).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := count()
	e.Exec(t, `insert into app.jobs (kind, payload) values ('crm.anket_to_items', jsonb_build_object('student', $1::text, 'keys', '["nameKorean"]'::jsonb))`, sid)
	e.runJobs(t)
	if count() != before {
		t.Fatal("a repeated copy logged a change")
	}
}
