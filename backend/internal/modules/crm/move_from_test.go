package crm_test

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

// The card names the empty required fields the person may not see, so they hear of it before they try the move.
func TestCardNamesHiddenMissingFields(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	deal := e.find(t, admin, "entityTypeId=2&categoryId=7&stage="+url.QueryEscape("C7:EXECUTING"), nil)
	_, _, acc := e.staff(t, auth.RoleConsultant, "accountant", "acc_mn")
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d", deal.ID)
	set := func(v string) {
		t.Helper()
		if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.update", map[string]any{"entityTypeId": 2, "id": deal.ID, "useOriginalUfNames": "Y",
			"fields": map[string]any{visaHistory[0]: v, visaHistory[1]: v}}, nil); err != nil {
			t.Fatal(err)
		}
	}
	type card struct {
		Values        map[string]any
		HiddenMissing map[string][]string
	}
	set("")
	got := decode[card](t, e.do(t, "GET", path, acc, nil), 200)
	names := got.HiddenMissing["C7:WON"]
	if len(names) != 2 || !slices.ContainsFunc(names, func(s string) bool { return strings.Contains(s, "хууль бусаар") }) {
		t.Fatalf("the accountant is told: %v", got.HiddenMissing)
	}
	for _, code := range visaHistory {
		if _, ok := got.Values[code]; ok {
			t.Fatalf("the accountant got the value of %s", code)
		}
	}
	// The rule itself stays: the move is refused for the same fields.
	if miss := decode[errOut](t, e.do(t, "POST", path+"/stage", acc, map[string]any{"stageId": "C7:WON"}), 422).Error.Missing; !slices.Contains(miss, visaHistory[0]) || !slices.Contains(miss, visaHistory[1]) {
		t.Fatalf("refused for %v", miss)
	}
	if got := decode[card](t, e.do(t, "GET", path, admin, nil), 200); len(got.HiddenMissing) != 0 {
		t.Fatalf("an admin sees every field, yet: %v", got.HiddenMissing)
	}
	set("1")
	if got := decode[card](t, e.do(t, "GET", path, acc, nil), 200); len(got.HiddenMissing["C7:WON"]) != 0 {
		t.Fatalf("filled in, yet: %v", got.HiddenMissing)
	}
}

// A move made from an old screen changes nothing.
func TestMoveFromAnOldScreen(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	deal := e.find(t, admin, "entityTypeId=2&categoryId=7&stage="+url.QueryEscape("C7:NEW"), nil)
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d/stage", deal.ID)
	decode[map[string]any](t, e.do(t, "POST", path, admin, map[string]any{"stageId": "C7:LOSE", "fromStageId": "C7:NEW"}), 200)
	refused := decode[struct {
		Error struct{ Code, Message, StageID string }
	}](t, e.do(t, "POST", path, admin, map[string]any{"stageId": "C7:NEW", "fromStageId": "C7:NEW"}), 409).Error
	if refused.Code != "stage_changed" || refused.StageID != "C7:LOSE" || refused.Message == "" {
		t.Fatalf("refused with %+v", refused)
	}
	if c := e.card(t, admin, 2, deal.ID); c.StageID != "C7:LOSE" {
		t.Fatalf("the old screen moved the student to %s", c.StageID)
	}
	// Without fromStageId it moves, as before.
	decode[map[string]any](t, e.do(t, "POST", path, admin, map[string]any{"stageId": "C7:NEW"}), 200)
}
