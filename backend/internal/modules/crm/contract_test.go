package crm_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// contractDeal makes a [ТЕСТ] deal ready for the contract stage, with the given fields on top.
func (e env) contractDeal(t *testing.T, admin string, cat int, stage string, extra map[string]any) int64 {
	t.Helper()
	made := decode[struct {
		ID int64 `json:"id"`
	}](t, e.do(t, "POST", "/admin/v1/crm/test/records", admin, map[string]any{"categoryId": cat, "email": "contract@example.com", "phone": "99112233"}), 200)
	t.Cleanup(func() { e.Exec(t, `delete from app.crm_test_records where item_id = $1`, made.ID) })
	fill := decode[struct {
		Values map[string]any `json:"values"`
	}](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/test/fill/2/%d", made.ID), admin, map[string]any{"stageId": stage}), 200)
	fields := map[string]any{}
	for k, v := range fill.Values {
		fields[k] = v
	}
	for k, v := range extra {
		fields[k] = v
	}
	decode[map[string]any](t, e.do(t, "PATCH", fmt.Sprintf("/admin/v1/crm/record/2/%d", made.ID), admin, map[string]any{"fields": fields}), 200)
	return made.ID
}

// checkContract moves the deal to its contract stage and checks the app made the contract: the robot's skip flag,
// the stored PDF and its public link.
func (e env) checkContract(t *testing.T, admin string, deal int64, stage string) cardOut {
	t.Helper()
	decode[map[string]any](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/2/%d/stage", deal), admin, map[string]any{"stageId": stage}), 200)
	// The two new fields aren't in the portal schema the card shows yet: read them from the demo portal.
	var got struct {
		Item map[string]any `json:"item"`
	}
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.get", map[string]any{"entityTypeId": 2, "id": deal}, &got); err != nil {
		t.Fatal(err)
	}
	c := e.card(t, admin, 2, deal)
	if c.StageID != stage || got.Item["UF_CRM_CONTRACT_BY_APP"] != "Y" {
		t.Fatalf("after the move: %s %v", c.StageID, got.Item["UF_CRM_CONTRACT_BY_APP"])
	}
	link, _ := got.Item["UF_CRM_CONTRACT_PDF_URL"].(string)
	i := strings.Index(link, "/v1/contract/file/")
	if i < 0 {
		t.Fatalf("contract link: %q", link)
	}
	if r := e.do(t, "GET", link[i:], "", nil); r.Code != 302 {
		t.Fatalf("contract link answered %d", r.Code)
	}
	if r := e.do(t, "GET", "/v1/contract/file/"+strings.Repeat("x", 32), "", nil); r.Code != 404 {
		t.Fatalf("unknown contract link answered %d", r.Code)
	}
	var title string
	if err := e.Pool.QueryRow(t.Context(), `select title from app.contract_app_documents where deal_id = $1 order by id desc limit 1`, deal).
		Scan(&title); err != nil || !strings.HasPrefix(title, "Гэрээ ") {
		t.Fatalf("stored contract: %q %v", title, err)
	}
	return c
}

// With CRM_CONTRACTS the move to 4.1 puts the fee and the contract on a [ТЕСТ] deal in place of robots 349/413.
func TestContractMadeHere(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMContracts = "test" })}
	e.Deps.Storage = storage.NewMemory()
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")

	t.Run("Korea", func(t *testing.T) {
		// A master's student with two 300k schools: the first in full, the second halved.
		deal := e.contractDeal(t, admin, 9, "C9:EXECUTING", map[string]any{
			"UF_CRM_1785657202": "719", "UF_CRM_1785406192": "149", "UF_CRM_1785639619": "263", "UF_CRM_1795152770637": ""})
		c := e.checkContract(t, admin, deal, "C9:EXECUTING")
		if fmt.Sprint(c.Values["UF_CRM_1795152318460"]) != "2751" {
			t.Fatalf("KR fee type: %v", c.Values["UF_CRM_1795152318460"])
		}
		if got := fmt.Sprint(c.Values["OPPORTUNITY"]); got != "450000" {
			t.Fatalf("fee: %s, want 450000", got)
		}
		if s, _ := c.Values["UF_CRM_1795359989"].(string); !strings.Contains(s, " болон ") {
			t.Fatalf("contract schools: %q", s)
		}
	})
	t.Run("Mongolia", func(t *testing.T) {
		deal := e.contractDeal(t, admin, 7, "C7:PREPAYMENT_INVOICE", map[string]any{"UF_CRM_1789377157591": "1839"})
		c := e.checkContract(t, admin, deal, "C7:PREPAYMENT_INVOICE")
		if got := fmt.Sprint(c.Values["OPPORTUNITY"]); got != "385000" {
			t.Fatalf("fee: %s, want 385000 (770000 at 50%%)", got)
		}
	})
}
