package crm_test

import (
	"fmt"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

// The student card's App tab and the documents the student sent from the app, on the demo portal.
func TestAppTabAndDocuments(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	deal := e.find(t, admin, "entityTypeId=2&categoryId=7", func(r rowOut) bool { return r.AssignedByID != nil })
	other := e.find(t, admin, "entityTypeId=2&categoryId=7", func(r rowOut) bool { return r.AssignedByID != nil && *r.AssignedByID != *deal.AssignedByID })
	cid, _, cons := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, cid, *deal.AssignedByID)
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "surgalt")
	_, _, teacher := e.staff(t, auth.RoleConsultant, "staff", "surgalt")
	if deal.ContactID == nil {
		t.Fatal("demo deal has no contact")
	}
	// The test database outlives the run: an earlier run's student may still hold this demo contact.
	e.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id = $1`, *deal.ContactID)

	// Access: managers get the app menu, surgalt team members (managers + teachers) get training; schools are admin only.
	acc := decode[map[string]bool](t, e.do(t, "GET", "/admin/v1/crm/app/access", boss, nil), 200)
	if !acc["menu"] || !acc["training"] || acc["schools"] || !acc["configured"] {
		t.Fatalf("manager access: %v", acc)
	}
	if acc := decode[map[string]bool](t, e.do(t, "GET", "/admin/v1/crm/app/access", teacher, nil), 200); acc["menu"] || !acc["training"] || acc["schools"] {
		t.Fatalf("surgalt teacher access: %v", acc)
	}
	if acc := decode[map[string]bool](t, e.do(t, "GET", "/admin/v1/crm/app/access", cons, nil), 200); acc["menu"] || acc["training"] {
		t.Fatalf("consultant access: %v", acc)
	}

	path := fmt.Sprintf("/admin/v1/crm/app/record/2/%d", deal.ID)
	link := decode[struct {
		Student  *map[string]any `json:"student"`
		CanWrite bool            `json:"canWrite"`
	}](t, e.do(t, "GET", path, cons, nil), 200)
	if link.Student != nil || !link.CanWrite {
		t.Fatalf("before sign-up: %+v", link)
	}
	docs := fmt.Sprintf("/admin/v1/crm/record/2/%d/documents", deal.ID)
	if d := decode[map[string]any](t, e.do(t, "GET", docs, cons, nil), 200); d["inApp"] != false {
		t.Fatalf("documents before sign-up: %v", d)
	}

	// The student signs up and is linked to the deal's contact; they send a document.
	sid, _ := e.SeedStudent(t, "Сарнай", "Бат")
	e.Exec(t, `update app.students set bitrix_contact_id = $2, bitrix_status = 'matched' where account_id = $1`, sid, *deal.ContactID)
	var docID string
	if err := e.Pool.QueryRow(t.Context(), `insert into app.student_documents (student_id, requirement, label, object_key, filename, status, size_bytes, uploaded_at)
		values ($1::uuid, '1046:1:UF_X', 'Паспорт', 'students/' || $1::text || '/passport.pdf', 'passport.pdf', 'uploaded', 2048, now()) returning id::text`, sid).Scan(&docID); err != nil {
		t.Fatal(err)
	}

	link = decode[struct {
		Student  *map[string]any `json:"student"`
		CanWrite bool            `json:"canWrite"`
	}](t, e.do(t, "GET", path, cons, nil), 200)
	if link.Student == nil || (*link.Student)["firstName"] != "Сарнай" || (*link.Student)["bitrixStatus"] != "matched" {
		t.Fatalf("after sign-up: %+v", link)
	}
	d := decode[struct {
		InApp bool `json:"inApp"`
		Items []struct {
			ID       string `json:"id"`
			Label    string `json:"label"`
			Filename string `json:"filename"`
		} `json:"items"`
	}](t, e.do(t, "GET", docs, cons, nil), 200)
	if !d.InApp || len(d.Items) != 1 || d.Items[0].Label != "Паспорт" || d.Items[0].ID != docID {
		t.Fatalf("documents: %+v", d)
	}
	// With the files, the box as the student sees it, so staff see what is missing and what each line is for.
	withBox := decode[struct {
		Box *struct {
			Groups      []map[string]any `json:"groups"`
			Outstanding *int             `json:"outstanding"`
		} `json:"box"`
	}](t, e.do(t, "GET", docs, cons, nil), 200)
	if withBox.Box == nil || withBox.Box.Groups == nil || withBox.Box.Outstanding == nil {
		t.Fatalf("documents: no box: %+v", withBox)
	}
	// The test API has no S3: the link can't be made, but only after every check passed.
	if r := decode[errOut](t, e.do(t, "GET", docs+"/"+docID+"/file", cons, nil), 503); r.Error.Code != "storage_unavailable" {
		t.Fatalf("file: %+v", r)
	}
	if r := e.do(t, "GET", docs+"/00000000-0000-0000-0000-000000000000/file", cons, nil); r.Code != 404 {
		t.Fatalf("unknown file: %d", r.Code)
	}

	// The step 3 form: none yet, then what the student saved, with each question's label.
	form := fmt.Sprintf("/admin/v1/crm/record/2/%d/form", deal.ID)
	type formResp struct {
		InApp bool `json:"inApp"`
		Form  struct {
			Started  bool           `json:"started"`
			Answers  map[string]any `json:"answers"`
			Sections []struct {
				Title  string `json:"title"`
				Fields []struct {
					Key, Label string
				} `json:"fields"`
			} `json:"sections"`
		} `json:"form"`
	}
	if f := decode[formResp](t, e.do(t, "GET", form, cons, nil), 200); !f.InApp || f.Form.Started {
		t.Fatalf("form before the student opened it: %+v", f)
	}
	e.Exec(t, `insert into app.student_forms (student_id, answers, sections, done) values ($1, '{"gpa":"3.4"}',
		'[{"title":"Боловсрол","fields":[{"key":"gpa","label":"Голч дүн"}]}]', '{1}')`, sid)
	if f := decode[formResp](t, e.do(t, "GET", form, cons, nil), 200); !f.Form.Started || f.Form.Answers["gpa"] != "3.4" ||
		len(f.Form.Sections) != 1 || f.Form.Sections[0].Fields[0].Label != "Голч дүн" {
		t.Fatalf("form: %+v", f)
	}

	// Another consultant's student: no card, no documents, no form.
	for _, p := range []string{
		fmt.Sprintf("/admin/v1/crm/app/record/2/%d", other.ID),
		fmt.Sprintf("/admin/v1/crm/record/2/%d/form", other.ID),
		fmt.Sprintf("/admin/v1/crm/record/2/%d/documents", other.ID),
		fmt.Sprintf("/admin/v1/crm/record/2/%d/documents/%s/file", other.ID, docID),
	} {
		if r := e.do(t, "GET", p, cons, nil); r.Code != 403 {
			t.Fatalf("%s: %d", p, r.Code)
		}
	}
}
