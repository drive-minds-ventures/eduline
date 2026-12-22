package crm_test

import (
	"fmt"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

type languageSchoolOut struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	City     string  `json:"city"`
	District string  `json:"district"`
	OpenTerm *string `json:"openTerm"`
	Terms    []struct {
		Term string `json:"term"`
	} `json:"terms"`
}

type languageChoiceOut struct {
	Choice *struct {
		School languageSchoolOut `json:"school"`
		Intake string            `json:"intake"`
	} `json:"choice"`
}

// MU-4: the app's language centres come from the database, a D4 student picks one, and their consultant sees it
// on the card next to the deal's D4 school.
func TestLanguageSchoolChoice(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	sid, _ := e.SeedStudent(t, "Тэмүүлэн", "Бат")
	stu := e.Token(t, sid)
	// The test database is shared: start from the seeded centres, and leave them so.
	e.Exec(t, `update app.schools set published = true where slug = 'inha-klc'`)
	t.Cleanup(func() { e.Exec(t, `update app.schools set published = true where slug = 'inha-klc'`) })

	list := decode[struct{ Items []languageSchoolOut }](t, e.do(t, "GET", "/v1/language-schools", stu, nil), 200)
	if len(list.Items) < 8 || list.Items[0].ID != "yonsei-klc" || list.Items[0].City != "Сөүл" || len(list.Items[0].Terms) != 4 ||
		list.Items[0].OpenTerm != nil {
		t.Fatalf("list: %+v", list.Items)
	}
	// A hidden centre is not listed and can't be picked.
	e.Exec(t, `update app.schools set published = false where slug = 'inha-klc'`)
	list = decode[struct{ Items []languageSchoolOut }](t, e.do(t, "GET", "/v1/language-schools", stu, nil), 200)
	for _, s := range list.Items {
		if s.ID == "inha-klc" {
			t.Fatal("a hidden centre is listed")
		}
	}
	if r := e.do(t, "PUT", "/v1/language-school-choice", stu, map[string]any{"schoolId": "inha-klc"}); r.Code != 400 {
		t.Fatalf("pick a hidden centre: %d %s", r.Code, r.Body)
	}

	if c := decode[languageChoiceOut](t, e.do(t, "GET", "/v1/language-school-choice", stu, nil), 200); c.Choice != nil {
		t.Fatalf("start: %+v", c.Choice)
	}
	c := decode[languageChoiceOut](t, e.do(t, "PUT", "/v1/language-school-choice", stu, map[string]any{"schoolId": "pusan-klc", "intake": "Намар"}), 200)
	if c.Choice == nil || c.Choice.School.ID != "pusan-klc" || c.Choice.Intake != "Намар" {
		t.Fatalf("pick: %+v", c.Choice)
	}
	// A new pick replaces the old one; an intake the school doesn't have is dropped.
	c = decode[languageChoiceOut](t, e.do(t, "PUT", "/v1/language-school-choice", stu, map[string]any{"schoolId": "yonsei-klc", "intake": "Сар"}), 200)
	if c.Choice == nil || c.Choice.School.ID != "yonsei-klc" || c.Choice.Intake != "" {
		t.Fatalf("re-pick: %+v", c.Choice)
	}

	// The consultant sees it on the student's D4 deal, with the deal's own D4 school.
	deal := e.find(t, admin, "entityTypeId=2&categoryId=5", func(r rowOut) bool { return r.ContactID != nil })
	e.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id = $1`, *deal.ContactID)
	e.Exec(t, `update app.students set bitrix_contact_id = $2, bitrix_deal_id = $3, bitrix_status = 'matched' where account_id = $1`,
		sid, *deal.ContactID, deal.ID)
	card := decode[struct {
		InApp  bool `json:"inApp"`
		Choice *struct {
			School languageSchoolOut `json:"school"`
		} `json:"choice"`
		Deal *struct {
			ID     int64  `json:"id"`
			School string `json:"school"`
		} `json:"deal"`
	}](t, e.do(t, "GET", fmt.Sprintf("/admin/v1/crm/record/2/%d/language-school", deal.ID), admin, nil), 200)
	if !card.InApp || card.Choice == nil || card.Choice.School.ID != "yonsei-klc" || card.Deal == nil || card.Deal.ID != deal.ID {
		t.Fatalf("card: %+v", card)
	}

	// Guardians and staff can't pick for a student.
	if r := e.do(t, "PUT", "/v1/language-school-choice", admin, map[string]any{"schoolId": "yonsei-klc"}); r.Code != 403 {
		t.Fatalf("staff pick: %d", r.Code)
	}
}
