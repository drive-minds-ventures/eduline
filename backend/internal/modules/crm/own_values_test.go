package crm_test

import (
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

type ownOut struct {
	OK  bool              `json:"ok"`
	Own map[string]string `json:"own"`
}

func TestTeamsOwnColumns(t *testing.T) {
	e := open(t)
	id, _, staff := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	e.Exec(t, `update app.staff_members set bitrix_user_id = 10 where account_id = $1`, id)
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d2mn")
	clean := func() { e.Exec(t, `delete from app.crm_own_values where deal_id in (101, 102, 104, 105)`) }
	clean()
	t.Cleanup(clean)
	set := func(tok, deal string, fields map[string]any) map[string]string {
		t.Helper()
		return decode[ownOut](t, e.do(t, "PATCH", "/admin/v1/crm/own/"+deal, tok, map[string]any{"fields": fields}), 200).Own
	}

	// A number typed the way people write one is kept clean.
	if own := set(staff, "101", map[string]any{"OWN_ROUND_2": "3", "OWN_PAY_1_SUM": "300,000", "OWN_PAY_1_DATE": "2026-12-01"}); own["OWN_ROUND_2"] != "3" || own["OWN_PAY_1_SUM"] != "300000" {
		t.Fatalf("saved: %v", own)
	}
	for name, c := range map[string]struct {
		tok, deal string
		fields    map[string]any
		want      int
	}{
		"unknown column":       {staff, "101", map[string]any{"OWN_NOPE": "1"}, 400},
		"unknown option":       {staff, "101", map[string]any{"OWN_ROUND_1": "9"}, 400},
		"not a number":         {staff, "101", map[string]any{"OWN_PAY_1_SUM": "many"}, 400},
		"not a date":           {staff, "101", map[string]any{"OWN_PAY_1_DATE": "soon"}, 400},
		"someone else's deal":  {staff, "102", map[string]any{"OWN_ROUND_1": "1"}, 403},
		"check, not a manager": {staff, "101", map[string]any{"OWN_PAY_OK": true}, 403},
	} {
		if rec := e.do(t, "PATCH", "/admin/v1/crm/own/"+c.deal, c.tok, map[string]any{"fields": c.fields}); rec.Code != c.want {
			t.Errorf("%s: %d, want %d: %s", name, rec.Code, c.want, rec.Body)
		}
	}

	// The manager's check stays while other columns change and goes when a payment figure does.
	set(boss, "101", map[string]any{"OWN_PAY_OK": true})
	if own := set(staff, "101", map[string]any{"OWN_ROUND_1": "1"}); own["OWN_PAY_OK"] != "Y" {
		t.Fatalf("check lost: %v", own)
	}
	if own := set(staff, "101", map[string]any{"OWN_PAY_1_SUM": "200000"}); own["OWN_PAY_OK"] != "" {
		t.Fatalf("check kept: %v", own)
	}
	if own := set(staff, "101", map[string]any{"OWN_ROUND_1": ""}); own["OWN_ROUND_1"] != "" || own["OWN_ROUND_2"] != "3" {
		t.Fatalf("emptied: %v", own)
	}

	// The list brings them only when asked.
	for q, want := range map[string]string{"": "", "&own=1": "200000"} {
		l := decode[listOut](t, e.do(t, "GET", "/admin/v1/crm/records?team=d2mn"+q, staff, nil), 200)
		if len(l.Rows) != 1 || l.Rows[0].Own["OWN_PAY_1_SUM"] != want {
			t.Fatalf("list %q: %+v", q, l.Rows)
		}
	}
}

// Robots leave an item's parentId2 empty: its values are those of the contact's newest deal in that pipeline.
func TestItemsCarryTheirDealsOwnColumns(t *testing.T) {
	e := open(t)
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d2kr")
	clean := func() { e.Exec(t, `delete from app.crm_own_values where deal_id in (104, 105)`) }
	clean()
	t.Cleanup(clean)
	e.Exec(t, `insert into app.crm_own_values (deal_id, field, value) values (105, 'OWN_ROUND_1', '2'), (104, 'OWN_ROUND_1', '4')`)
	// A parent's phone nobody typed is the one the student gave when inviting the parent in the app.
	student, _ := e.SeedStudent(t, "Сараа", "Бат")
	e.Exec(t, `update app.students set bitrix_contact_id = 502 where account_id = $1`, student)
	t.Cleanup(func() { e.Exec(t, `update app.students set bitrix_contact_id = null where account_id = $1`, student) })
	e.Exec(t, `insert into app.guardian_links (student_id, relation, full_name, phone) values ($1, 'mother', 'Test', '+97688000001')`, student)
	l := decode[listOut](t, e.do(t, "GET", "/admin/v1/crm/records?team=d2kr&entityTypeId=1050&active=0&own=1", boss, nil), 200)
	if len(l.Rows) != 1 || l.Rows[0].DealID != 105 || l.Rows[0].Own["OWN_ROUND_1"] != "2" || l.Rows[0].Own["OWN_PARENT_PHONE"] != "+97688000001" {
		t.Fatalf("items: %+v", l.Rows)
	}
	decode[ownOut](t, e.do(t, "PATCH", "/admin/v1/crm/own/105", boss, map[string]any{"fields": map[string]any{"OWN_PARENT_PHONE": "+97688000002"}}), 200)
	l = decode[listOut](t, e.do(t, "GET", "/admin/v1/crm/records?team=d2kr&entityTypeId=1050&active=0&own=1", boss, nil), 200)
	if l.Rows[0].Own["OWN_PARENT_PHONE"] != "+97688000002" {
		t.Fatalf("typed parent: %+v", l.Rows)
	}

	// Someone who may see the item but not open the deal gets nothing of the deal.
	before := fakeSeoulItems
	fakeSeoulItems = []map[string]any{{"id": 302, "title": "Gachon", "stageId": "DT1050_33:NEW", "categoryId": 33, "assignedById": 30, "contactId": 502}}
	t.Cleanup(func() { fakeSeoulItems = before })
	_, _, docs := e.staff(t, auth.RoleConsultant, "staff", "docs")
	l = decode[listOut](t, e.do(t, "GET", "/admin/v1/crm/records?team=docs&entityTypeId=1050&active=0&own=1", docs, nil), 200)
	if len(l.Rows) != 1 || l.Rows[0].DealID != 0 || l.Rows[0].Own != nil {
		t.Fatalf("hidden deal: %+v", l.Rows)
	}
}
