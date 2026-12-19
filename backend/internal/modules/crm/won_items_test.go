package crm_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type itemOut struct {
	ID         int64          `json:"id"`
	Title      string         `json:"title"`
	CategoryID int            `json:"categoryId"`
	StageID    string         `json:"stageId"`
	Values     map[string]any `json:"values"`
}

// wonDeal makes a [ТЕСТ] deal in the pipeline with two schools chosen and returns its id.
func (e env) wonDeal(t *testing.T, admin string, cat int) int64 {
	t.Helper()
	return e.wonDealFor(t, admin, cat, "won.items@example.com")
}

// wonDealFor: a test deal ready for WON whose contact has this e-mail.
func (e env) wonDealFor(t *testing.T, admin string, cat int, email string) int64 {
	t.Helper()
	made := decode[struct {
		ID int64 `json:"id"`
	}](t, e.do(t, "POST", "/admin/v1/crm/test/records", admin, map[string]any{"categoryId": cat, "email": email, "phone": "99112233"}), 200)
	// The test database is shared: TestTestStudents expects no one else's test records.
	t.Cleanup(func() { e.Exec(t, `delete from app.crm_test_records where item_id = $1`, made.ID) })
	stage := fmt.Sprintf("C%d:WON", cat)
	fill := decode[struct {
		Values map[string]any `json:"values"`
	}](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/test/fill/2/%d", made.ID), admin, map[string]any{"stageId": stage}), 200)
	fields := map[string]any{}
	for k, v := range fill.Values {
		fields[k] = v
	}
	fields["UF_CRM_1785406192"], fields["UF_CRM_1785639619"] = "3701", "3902"
	fields["UF_CRM_1789722943"], fields["UF_CRM_1795355741"] = "Computer science", "Duolingo 120"
	decode[map[string]any](t, e.do(t, "PATCH", fmt.Sprintf("/admin/v1/crm/record/2/%d", made.ID), admin, map[string]any{"fields": fields}), 200)
	return made.ID
}

func (e env) schoolItems(t *testing.T, admin string, et int, deal int64) []itemOut {
	t.Helper()
	var out []itemOut
	for _, ch := range e.card(t, admin, 2, deal).Children {
		if ch.EntityTypeID == et {
			out = append(out, decode[itemOut](t, e.do(t, "GET", fmt.Sprintf("/admin/v1/crm/record/%d/%d", et, ch.ID), admin, nil), 200))
		}
	}
	return out
}

// With CRM_WON_ITEMS the dashboard makes the D2 school items on БАТАЛГААЖСАН, as robots 355 and 415 would, and sets
// the flags that make the robots skip them: one item per school, none twice.
func TestWonItemsMadeHere(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMWonItems = "test" })}
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")

	mn := e.wonDeal(t, admin, 7)
	decode[map[string]any](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/2/%d/stage", mn), admin, map[string]any{"stageId": "C7:WON"}), 200)
	items := e.schoolItems(t, admin, 1046, mn)
	if len(items) != 2 {
		t.Fatalf("C7 school items: %+v", items)
	}
	for n, it := range items {
		if it.CategoryID != 25 || it.StageID != "DT1046_25:NEW" || it.Title == "" || it.Title[len(it.Title)-1] != byte('1'+n) {
			t.Fatalf("C7 item %d: %+v", n, it)
		}
	}
	if items[0].Values["UF_CRM_11_1785406270"] != "3701" || items[1].Values["UF_CRM_11_1785641792"] != "3902" {
		t.Fatalf("C7 schools: %v / %v", items[0].Values["UF_CRM_11_1785406270"], items[1].Values["UF_CRM_11_1785641792"])
	}
	if items[0].Values["UF_CRM_11_1789723086"] != "Computer science" {
		t.Fatalf("C7 major: %v", items[0].Values["UF_CRM_11_1789723086"])
	}
	if c := e.card(t, admin, 2, mn); c.Values["UF_CRM_AUTO_SLOT1_ITEMS"] != "Y" || c.Values["UF_CRM_AUTO_SLOT2_ITEMS"] != "Y" || c.StageID != "C7:WON" {
		t.Fatalf("C7 deal after: %s %v %v", c.StageID, c.Values["UF_CRM_AUTO_SLOT1_ITEMS"], c.Values["UF_CRM_AUTO_SLOT2_ITEMS"])
	}

	kr := e.wonDeal(t, admin, 9)
	decode[map[string]any](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/2/%d/stage", kr), admin, map[string]any{"stageId": "C9:WON"}), 200)
	items = e.schoolItems(t, admin, 1050, kr)
	if len(items) != 4 {
		t.Fatalf("C9 school items: %+v", items)
	}
	cats := map[int]int{}
	for _, it := range items {
		cats[it.CategoryID]++
		if it.Values["UF_CRM_13_1790556589"] != "DT1056_57:CLIENT" {
			t.Fatalf("C9 item %d university info: %v", it.ID, it.Values["UF_CRM_13_1790556589"])
		}
	}
	if cats[33] != 2 || cats[27] != 2 {
		t.Fatalf("C9 categories: %v", cats)
	}
	// Slot 2's school goes in slot 2's field, as robot 415 does.
	if items[2].Values["UF_CRM_13_1786430324"] != "3902" || items[0].Values["UF_CRM_13_1786430297"] != "3701" {
		t.Fatalf("C9 schools: %v / %v", items[0].Values["UF_CRM_13_1786430297"], items[2].Values["UF_CRM_13_1786430324"])
	}
	// Robot 415's titles: slot 1's Mongolia item shows any phone, the others only a work phone.
	if !strings.HasSuffix(items[0].Title, "| 99112233") || strings.Contains(items[1].Title, "99112233") {
		t.Fatalf("C9 titles: %q, %q", items[0].Title, items[1].Title)
	}
	if s, _ := items[0].Values["UF_CRM_13_1786430284"].(string); !strings.HasPrefix(s, "LEVEL: ") || !strings.HasSuffix(s, "| Duolingo 120") {
		t.Fatalf("C9 scores: %q", s)
	}
}

// Off, or for a real student in test mode, the robots make the items as before.
func TestWonItemsLeftToTheRobot(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	mn := e.wonDeal(t, admin, 7)
	decode[map[string]any](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/2/%d/stage", mn), admin, map[string]any{"stageId": "C7:WON"}), 200)
	items := e.schoolItems(t, admin, 1046, mn)
	if len(items) != 2 {
		t.Fatalf("robot's C7 items: %+v", items)
	}
	// The demo robot names items its own way: the dashboard didn't make these.
	for _, it := range items {
		if it.Values["UF_CRM_11_1789723086"] != nil && it.Values["UF_CRM_11_1789723086"] != "" {
			t.Fatalf("the dashboard made the item: %+v", it)
		}
	}
}
