package crm_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/documents"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

func TestLinkedSchoolChecklists(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	_, _, viewer := e.staff(t, auth.RoleViewer, "staff", "d4mn")
	deal := e.find(t, admin, "entityTypeId=2&categoryId=5", func(r rowOut) bool { return r.ContactID != nil })
	sid, _ := e.SeedStudent(t, "test", "Linked")
	other, _ := e.SeedStudent(t, "test", "Other")
	token := e.Token(t, sid)
	base := fmt.Sprintf("/admin/v1/crm/record/2/%d/", deal.ID)
	e.Exec(t, "update app.students set bitrix_contact_id=null where bitrix_contact_id=$1", *deal.ContactID)
	if r := e.do(t, "GET", base+"checklists", admin, nil); r.Code == 200 {
		t.Fatal("unlinked record returned progress")
	}
	e.Exec(t, "update app.students set group_id='higher',apply_from='mn',degree='ba',bitrix_contact_id=$2 where account_id=$1", sid, *deal.ContactID)
	e.Exec(t, "insert into app.student_school_choices(student_id,rank,school_id) select $1,1,id from app.schools where name='Hanyang University'", sid)
	box := func() documents.Box {
		t.Helper()
		a := e.do(t, "GET", "/v1/checklists", token, nil)
		b := e.do(t, "GET", base+"checklists", admin, nil)
		if a.Code != 200 || a.Body.String() != b.Body.String() {
			t.Fatalf("checklists differ: %s %s", a.Body, b.Body)
		}
		got := decode[documents.Box](t, e.do(t, "GET", "/v1/documents", token, nil), 200)
		summary := decode[struct{ Materials struct{ Done, Total int } }](t, a, 200).Materials
		if summary.Done != got.Checklist.Done || summary.Total != got.Checklist.Total || summary.Total-summary.Done != got.Outstanding {
			t.Fatal("incorrect document progress")
		}
		return got
	}
	// The first school needs one item in Korea and another only after admission.
	// The second needs both in Mongolia today, and shares a third with the first.
	e.Exec(t, "insert into app.student_school_choices(student_id,rank,school_id) select $1,2,id from app.schools where name='Hanyang University ERICA'", sid)
	e.Exec(t, `insert into app.school_requirements(school_id,degree,code,position,section,kind,title)
 select c.school_id,'ba',r.code||$1::uuid::text,900+r.n,case when c.rank=1 then r.section else 'mn' end,'document',r.code
 from app.student_school_choices c cross join (values ('test-location',1,'kr'),('test-later',2,'kr_after_admission'),('test-both',3,'mn')) as r(code,n,section)
 where c.student_id=$1`, sid)
	defer e.Exec(t, "delete from app.school_requirements where code in ('test-location'||$1::text,'test-later'||$1::text,'test-both'||$1::text)", sid)
	initial := box()
	seen := map[string]int{}
	for _, row := range initial.Checklist.Rows {
		seen[row.ID]++
	}
	for _, code := range []string{"test-location", "test-later", "test-both"} {
		if seen["school:"+code+sid] != 1 {
			t.Errorf("expected one active row for %s", code)
		}
	}
	var req string
	for _, row := range initial.Checklist.Rows {
		if strings.HasPrefix(row.ID, "school:") {
			req = row.ID
			break
		}
	}
	if req == "" {
		t.Fatal("missing school requirements")
	}
	upload := func(student, key string) string {
		var id string
		if err := e.Pool.QueryRow(t.Context(), `insert into app.student_documents(student_id,requirement,label,object_key,filename,status,uploaded_at) values($1,$2,'Test',$3,'test.pdf','uploaded',now()) returning id`, student, req, student+"/"+key).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return base + "documents/" + id + "/verify"
	}
	requested := func() bool {
		for _, g := range box().Groups {
			for _, line := range g.Items {
				if line.ID == req {
					return line.Requested
				}
			}
		}
		return false
	}
	ask, body := base+"documents/request", map[string]any{"requirement": req}
	if requested() || e.do(t, "POST", ask, viewer, body).Code != 403 ||
		e.do(t, "POST", ask, admin, map[string]any{"requirement": "school:nope"}).Code != 404 {
		t.Fatal("invalid document request")
	}
	for range 2 {
		if w := e.do(t, "POST", ask, admin, body); w.Code != 204 || !requested() {
			t.Fatalf("request %d %s", w.Code, w.Body)
		}
	}
	file := upload(sid, "test/first")
	if requested() {
		t.Fatal("still requested after the upload")
	}
	if box().Checklist.Done != initial.Checklist.Done+1 {
		t.Fatal("upload missing")
	}
	if e.do(t, "POST", file, viewer, nil).Code != 403 || e.do(t, "POST", upload(other, "test/other"), admin, nil).Code != 404 {
		t.Fatal("invalid verification permissions")
	}
	received := func() bool {
		b := box()
		if b.Checklist.Done != initial.Checklist.Done+1 {
			t.Fatal("duplicate count")
		}
		for _, g := range b.Groups {
			for _, line := range g.Items {
				if line.ID == req {
					return line.Received
				}
			}
		}
		t.Fatal("missing line")
		return false
	}
	if received() {
		t.Fatal("unreviewed file")
	}
	e.Exec(t, "update app.student_documents set ocr_reason='date_ok',ocr_expires_on='2000-01-01' where student_id=$1", sid)
	if !strings.Contains(e.do(t, "GET", base+"checklists", admin, nil).Body.String(), `"reviewCount":1`) ||
		!strings.Contains(e.do(t, "GET", base+"documents", admin, nil).Body.String(), `"ocrReason":"expired"`) {
		t.Fatal("staff missing expiry warning")
	}
	if strings.Contains(e.do(t, "GET", "/v1/checklists", token, nil).Body.String(), "reviewCount") ||
		strings.Contains(e.do(t, "GET", base+"documents", viewer, nil).Body.String(), "ocrReason") {
		t.Fatal("review exposed")
	}
	for range 2 {
		if r := e.do(t, "POST", file, admin, nil); r.Code != 204 {
			t.Fatalf("verify %d %s", r.Code, r.Body)
		}
	}
	if !received() {
		t.Fatal("verification missing")
	}
	// A file approved before its expiry returns to the team queue once.
	e.Exec(t, `update app.student_documents set verified_at='1999-12-01' where student_id=$1`, sid)
	queue := "/admin/v1/crm/records?entityTypeId=2&categoryId=5&reviews=1"
	if !strings.Contains(e.do(t, "GET", queue, admin, nil).Body.String(), `"reviewCount":1`) || strings.Contains(e.do(t, "GET", queue, viewer, nil).Body.String(), "reviewCount") {
		t.Fatal("team review queue permissions")
	}
	if !strings.Contains(e.do(t, "GET", base+"documents", admin, nil).Body.String(), `"ocrReason":"expired"`) {
		t.Fatal("expiry did not reopen")
	}
	if e.do(t, "POST", file, admin, nil).Code != 204 || !received() {
		t.Fatal("review did not close")
	}
	upload(sid, "test/second")
	if received() {
		t.Fatal("second file inherited verification")
	}
	e.Exec(t, "update app.student_school_choices set status='declined' where student_id=$1", sid)
	if box().Checklist.Total >= initial.Checklist.Total {
		t.Fatal("declined choice still required")
	}
}
