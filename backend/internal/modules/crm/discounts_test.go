package crm_test

import (
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

// A consultant types a discount only while their team's managers have it open; it closes by itself after its last day,
// and once the contract is made it takes a manager with a reason.
func TestDiscountNeedsTheTeamsSwitch(t *testing.T) {
	const discount, key = "UF_CRM_1795152770637", "/admin/v1/settings/fees.discount."
	e := openStops(t, 7, "C7:UC_5TDJ46", "C7:PREPAYMENT_INVOICE")
	clean := func() { e.Exec(t, "delete from app.org_settings where key like 'fees.discount.%'") }
	clean()
	t.Cleanup(clean)
	id, _, consultant := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	e.Exec(t, "update app.staff_members set bitrix_user_id = null where bitrix_user_id = 1")
	e.Exec(t, "update app.staff_members set bitrix_user_id = 1 where account_id = $1", id)
	_, _, manager := e.staff(t, auth.RoleEditor, "manager", "d2mn")
	_, _, other := e.staff(t, auth.RoleEditor, "manager", "d2kr")
	decode[map[string]any](t, e.do(t, "PATCH", e.record, e.admin, map[string]any{"fields": map[string]any{"ASSIGNED_BY_ID": 1}}), 200)

	set := func(tok string, v any, want int) string {
		t.Helper()
		w := e.do(t, "PATCH", e.record, tok, map[string]any{"fields": map[string]any{discount: v}})
		if w.Code != want {
			t.Fatalf("discount %v: %d %s", v, w.Code, w.Body)
		}
		if want == 200 {
			return ""
		}
		return decode[struct{ Error struct{ Code string } }](t, w, want).Error.Code
	}
	window := func(tok, team string, on bool, until string, want int) {
		t.Helper()
		if w := e.do(t, "PUT", key+team, tok, map[string]any{"value": map[string]any{"on": on, "until": until}}); w.Code != want {
			t.Fatalf("switch %s: %d %s", team, w.Code, w.Body)
		}
	}

	if got := set(consultant, 20, 403); got != "discount_closed" {
		t.Fatal(got)
	}
	set(manager, 20, 200) // a manager needs no switch
	window(consultant, "d2mn", true, "", 403)
	window(other, "d2mn", true, "", 403)
	window(manager, "d2mn", true, "soon", 400)
	window(other, "d2kr", true, "", 200) // another team's
	if got := set(consultant, 30, 403); got != "discount_closed" {
		t.Fatal(got)
	}
	seoul := time.FixedZone("KST", 9*3600)
	window(manager, "d2mn", true, time.Now().In(seoul).AddDate(0, 0, -1).Format("2006-01-02"), 200)
	set(consultant, 30, 403) // it ended yesterday
	window(manager, "d2mn", true, time.Now().In(seoul).Format("2006-01-02"), 200)
	set(consultant, 35, 200)
	set(consultant, 35, 200)
	set(consultant, 101, 400)
	set(consultant, "", 200) // taken away again

}

// The Mongolia contract covers three universities: a fourth takes a manager with a reason.
func TestMongoliaDealTakesThreeSchools(t *testing.T) {
	e := openStops(t, 7, "C7:UC_5TDJ46", "C7:PREPAYMENT_INVOICE")
	_, _, manager := e.staff(t, auth.RoleEditor, "manager", "d2mn")
	put := func(want int, body map[string]any) string {
		t.Helper()
		w := e.do(t, "PATCH", e.record, manager, body)
		if w.Code != want {
			t.Fatalf("%v: %d %s", body, w.Code, w.Body)
		}
		if want == 200 {
			return ""
		}
		return decode[struct{ Error struct{ Code string } }](t, w, want).Error.Code
	}
	three := map[string]any{slotSchools[0]: "149", slotSchools[1]: "263", slotSchools[2]: "149", slotSchools[3]: "", slotSchools[4]: ""}
	put(200, map[string]any{"fields": three})
	four := map[string]any{slotSchools[3]: "263"}
	if got := put(409, map[string]any{"fields": four}); got != "too_many_schools" {
		t.Fatal(got)
	}
	put(200, map[string]any{"fields": four, "force": true, "reason": "Захирал зөвшөөрсөн"})
	put(200, map[string]any{"fields": map[string]any{slotSchools[0]: "263"}}) // changing one of them stays possible
}
