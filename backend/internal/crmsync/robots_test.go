package crmsync_test

import (
	encjson "encoding/json"
	"fmt"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
)

// A move whose contract our app makes (CRM_CONTRACTS) is saved here at once, even with CRM_SAVE_FIRST off and
// Bitrix24 down: the contract is made from our own prices and template, and Bitrix24 gets the fee's product rows and
// then the move (with the robots' skip flags) once it is back.
func TestContractMoveDoesNotWaitForBitrix(t *testing.T) {
	s := openSaver(t, "", func(c *config.Config) { c.CRMContracts, c.CRMEmails = "test", "test" })
	made := struct {
		ID int64 `json:"id"`
	}{}
	s.json(t, "POST", "/admin/v1/crm/test/records", map[string]any{"categoryId": 9, "email": "contract.first@example.com", "phone": "99112233"}, &made)
	t.Cleanup(func() { s.Exec(t, `delete from app.crm_test_records where item_id = $1`, made.ID) })
	var fill struct {
		Values map[string]any `json:"values"`
	}
	s.json(t, "POST", fmt.Sprintf("/admin/v1/crm/test/fill/2/%d", made.ID), map[string]any{"stageId": "C9:EXECUTING"}, &fill)
	// A master's student with two 300k schools: 300k + 150k (as TestContractMadeHere in crm).
	fill.Values["UF_CRM_1785657202"], fill.Values["UF_CRM_1785406192"], fill.Values["UF_CRM_1785639619"] = "719", "149", "263"
	fill.Values["UF_CRM_1795152770637"] = ""
	s.json(t, "PATCH", fmt.Sprintf("/admin/v1/crm/record/2/%d", made.ID), map[string]any{"fields": fill.Values}, nil)
	s.run(t)
	s.id = made.ID
	// The test database is shared and the demo portal's ids start again each run.
	s.Exec(t, `delete from app.contract_app_documents where deal_id = $1`, s.id)

	s.bx.set("down")
	s.bx.arrived()
	if w := s.Do(t, "POST", s.path()+"/stage", s.tok, map[string]any{"stageId": "C9:EXECUTING"}); w.Code != 200 {
		t.Fatalf("move with Bitrix24 down: %d %s", w.Code, w.Body)
	}
	c := s.card(t)
	if c.StageID != "C9:EXECUTING" || len(c.Unsent) != 2 || s.bx.arrived() != 0 {
		t.Fatalf("right after the move: stage %s, %d unsent", c.StageID, len(c.Unsent))
	}
	if n := get[int](t, s.env, `select count(*) from app.contract_app_documents where deal_id = $1`, s.id); n != 1 {
		t.Fatalf("%d contracts made", n)
	}
	if n := get[int](t, s.env, `select count(*) from app.contract_templates`); n == 0 {
		t.Fatal("the template wasn't kept in our database")
	}
	if n := get[int](t, s.env, `select count(*) from app.jobs where kind = 'crm.email' and payload->>'dealId' = $1`, fmt.Sprint(s.id)); n == 0 {
		t.Fatal("the move's e-mails weren't queued")
	}
	s.work(t)
	if it := s.inBitrix(t); it["stageId"] == "C9:EXECUTING" {
		t.Fatal("Bitrix24 is down: it can't have the move yet")
	}

	s.bx.set("")
	s.due(t)
	s.work(t)
	it := s.inBitrix(t)
	if it["stageId"] != "C9:EXECUTING" || it["UF_CRM_CONTRACT_BY_APP"] != "Y" || it["UF_CRM_EMAIL_BY_APP"] != "C9:EXECUTING" || s.waiting(t) != 0 {
		t.Fatalf("in Bitrix24: %v %v %v, %d waiting", it["stageId"], it["UF_CRM_CONTRACT_BY_APP"], it["UF_CRM_EMAIL_BY_APP"], s.waiting(t))
	}
	if fmt.Sprint(it["opportunity"]) != "450000" {
		t.Fatalf("the fee's rows didn't reach the deal: amount %v, want 450000", it["opportunity"])
	}
}

// json calls the API as the saver's staff member and reads the answer into out (nil: ignore it).
func (s saver) json(t *testing.T, method, path string, body, out any) {
	t.Helper()
	w := s.Do(t, method, path, s.tok, body)
	if w.Code != 200 {
		t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
	}
	if out != nil {
		if err := encjson.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
}
