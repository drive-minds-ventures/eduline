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
	s.contractReady(t, made.ID)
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
	if n := get[int](t, s.env, `select count(*) from app.contract_templates where template_id = '53'`); n != 0 {
		t.Fatal("the contract's template came from Bitrix24, not from our own file")
	}
	if n := get[int](t, s.env, `select count(*) from app.jobs where kind = 'crm.email' and payload->>'dealId' = $1`, fmt.Sprint(s.id)); n == 0 {
		t.Fatal("the move's e-mails weren't queued")
	}
	s.work(t)
	if it := s.inBitrix(t); it["stageId"] == "C9:EXECUTING" {
		t.Fatal("Bitrix24 is down: it can't have the move yet")
	}

	// The student signs it in the app while Bitrix24 can't even be read: the deal and the contract are ours.
	contact := get[int64](t, s.env, `select (fields->>'contactId')::bigint from app.crm_records where entity_type_id = 2 and id = $1`, s.id)
	student, _ := s.SeedStudent(t, "test", "signs")
	s.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where bitrix_contact_id = $1 or bitrix_deal_id = $2`, contact, s.id)
	s.Exec(t, `update app.students set bitrix_deal_id = $2, bitrix_contact_id = $3, group_id = 'higher', birth_date = '2000-01-01'
		where account_id = $1`, student, s.id, contact)
	t.Cleanup(func() { s.Exec(t, `delete from app.student_contracts where student_id = $1`, student) })
	stok := s.Token(t, student)
	s.bx.set("dead")
	var offer struct {
		Status   string `json:"status"`
		Contract *struct {
			Version string `json:"version"`
			Hash    string `json:"hash"`
		} `json:"contract"`
	}
	if w := s.Do(t, "GET", "/v1/contract", stok, nil); w.Code != 200 || encjson.Unmarshal(w.Body.Bytes(), &offer) != nil || offer.Contract == nil {
		t.Fatalf("the student's contract with Bitrix24 unreachable: %d %s", w.Code, w.Body)
	}
	sign := map[string]any{"version": offer.Contract.Version, "hash": offer.Contract.Hash, "signerName": "test signs", "agreed": true,
		"signature": map[string]any{"path": "M10 20 L12.5 21 L14 23", "width": 320, "height": 160}}
	if w := s.Do(t, "POST", "/v1/contract/sign", stok, sign); w.Code != 200 {
		t.Fatalf("signing with Bitrix24 unreachable: %d %s", w.Code, w.Body)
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

// contractReady fills in what the deal's contract still needs (crm/contract_info.go) and sends it to Bitrix24.
func (s saver) contractReady(t *testing.T, deal int64) {
	t.Helper()
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d", deal)
	var info struct {
		StageID string `json:"stageId"`
		Fields  []struct {
			Key    string `json:"key"`
			Filled bool   `json:"filled"`
		} `json:"fields"`
	}
	s.json(t, "GET", path+"/contract-info", nil, &info)
	var card struct {
		Values   map[string]any      `json:"values"`
		Required map[string][]string `json:"required"`
	}
	s.json(t, "GET", path, nil, &card)
	var fill struct {
		Values map[string]any `json:"values"`
	}
	s.json(t, "POST", fmt.Sprintf("/admin/v1/crm/test/fill/2/%d", deal), map[string]any{"stageId": info.StageID}, &fill)
	fields := map[string]any{}
	for _, code := range card.Required[info.StageID] {
		if v, ok := fill.Values[code]; ok && (card.Values[code] == nil || card.Values[code] == "") {
			fields[code] = v
		}
	}
	if len(fields) > 0 {
		s.json(t, "PATCH", path, map[string]any{"fields": fields}, nil)
	}
	all, answers := map[string]string{"registrationNo": "УБ99112233", "passportNo": "E1234567", "phone2": "88112233", "facebook": "fb.com/test",
		"address": "УБ, СБД", "parentPhone": "99001122", "parentPhone2": "99001133", "parentFacebook": "fb.com/parent"}, map[string]string{}
	for _, f := range info.Fields {
		if v, ok := all[f.Key]; ok && !f.Filled {
			answers[f.Key] = v
		}
	}
	s.json(t, "PUT", path+"/contract-info", map[string]any{"answers": answers}, nil)
	s.work(t)
}

// A move whose school items our app makes (CRM_WON_ITEMS) is saved here at once too. The items are made in Bitrix24
// once it answers, before the move and its "item made" flags, and only once even when an answer was lost.
func TestWonMoveDoesNotWaitForBitrix(t *testing.T) {
	s := openSaver(t, "", func(c *config.Config) { c.CRMWonItems = "test" })
	made := struct {
		ID int64 `json:"id"`
	}{}
	s.json(t, "POST", "/admin/v1/crm/test/records", map[string]any{"categoryId": 7, "email": "won.first@example.com", "phone": "99112233"}, &made)
	t.Cleanup(func() { s.Exec(t, `delete from app.crm_test_records where item_id = $1`, made.ID) })
	var fill struct {
		Values map[string]any `json:"values"`
	}
	s.json(t, "POST", fmt.Sprintf("/admin/v1/crm/test/fill/2/%d", made.ID), map[string]any{"stageId": "C7:WON"}, &fill)
	// Two schools, as TestWonItemsMadeHere in crm.
	fill.Values["UF_CRM_1785406192"], fill.Values["UF_CRM_1785639619"] = "3701", "3902"
	fill.Values["UF_CRM_1789722943"], fill.Values["UF_CRM_1795355741"] = "Computer science", "Duolingo 120"
	s.json(t, "PATCH", fmt.Sprintf("/admin/v1/crm/record/2/%d", made.ID), map[string]any{"fields": fill.Values}, nil)
	s.contractReady(t, made.ID)
	s.run(t)
	s.id = made.ID
	contact := get[int64](t, s.env, `select (fields->>'contactId')::bigint from app.crm_records where entity_type_id = 2 and id = $1`, s.id)
	items := func() int {
		var out struct {
			Items []map[string]any `json:"items"`
		}
		if err := s.Deps.Bitrix.Call(t.Context(), "crm.item.list", map[string]any{"entityTypeId": 1046, "filter": map[string]any{"contactId": contact}}, &out); err != nil {
			t.Fatal(err)
		}
		return len(out.Items)
	}

	// The fee is confirmed by someone else than the student's own consultant (the test lab made s.tok's user that).
	other := pair{env: s.env}.staff(t, "admin", 99)
	s.bx.set("down")
	if w := s.Do(t, "POST", s.path()+"/stage", other, map[string]any{"stageId": "C7:WON"}); w.Code != 200 {
		t.Fatalf("move with Bitrix24 down: %d %s", w.Code, w.Body)
	}
	if c := s.card(t); c.StageID != "C7:WON" || len(c.Unsent) != 3 {
		t.Fatalf("right after the move: stage %s, %d unsent (want 2 items and the move)", c.StageID, len(c.Unsent))
	}
	// The first item arrives but its answer is lost: the next try finds it instead of making it again.
	s.bx.set("lost")
	s.work(t)
	s.bx.set("")
	s.due(t)
	s.work(t)
	if n := items(); n != 2 || s.waiting(t) != 0 {
		t.Fatalf("%d school items in Bitrix24, %d changes waiting; want 2 and 0", n, s.waiting(t))
	}
	it := s.inBitrix(t)
	if it["stageId"] != "C7:WON" || it["UF_CRM_AUTO_SLOT1_ITEMS"] != "Y" || it["UF_CRM_AUTO_SLOT2_ITEMS"] != "Y" {
		t.Fatalf("in Bitrix24: %v %v %v", it["stageId"], it["UF_CRM_AUTO_SLOT1_ITEMS"], it["UF_CRM_AUTO_SLOT2_ITEMS"])
	}
}

// A move where a robot makes a smart invoice (CRM_INVOICES) is saved here at once too. The invoice is made in
// Bitrix24 once it answers, linked to the deal and with the deal's product rows, before the move, which carries the
// robot's own "invoice made" flag; a lost answer doesn't make a second one.
func TestInvoiceMoveDoesNotWaitForBitrix(t *testing.T) {
	s := openSaver(t, "", func(c *config.Config) { c.CRMInvoices = "test" })
	made := struct {
		ID int64 `json:"id"`
	}{}
	s.json(t, "POST", "/admin/v1/crm/test/records", map[string]any{"categoryId": 7, "email": "invoice.first@example.com", "phone": "99112233"}, &made)
	t.Cleanup(func() { s.Exec(t, `delete from app.crm_test_records where item_id = $1`, made.ID) })
	var fill struct {
		Values map[string]any `json:"values"`
	}
	s.json(t, "POST", fmt.Sprintf("/admin/v1/crm/test/fill/2/%d", made.ID), map[string]any{"stageId": "C7:EXECUTING"}, &fill)
	s.json(t, "PATCH", fmt.Sprintf("/admin/v1/crm/record/2/%d", made.ID), map[string]any{"fields": fill.Values}, nil)
	s.contractReady(t, made.ID)
	s.id = made.ID
	// The fee's rows, as the contract step left them at 4.1.
	if err := s.Deps.Bitrix.Call(t.Context(), "crm.item.productrow.set", map[string]any{"ownerType": "D", "ownerId": s.id,
		"productRows": []any{map[string]any{"productId": 7, "price": 770000, "quantity": 1}}}, nil); err != nil {
		t.Fatal(err)
	}
	s.run(t)
	contact := get[int64](t, s.env, `select (fields->>'contactId')::bigint from app.crm_records where entity_type_id = 2 and id = $1`, s.id)
	invoices := func() []map[string]any {
		var out struct {
			Items []map[string]any `json:"items"`
		}
		if err := s.Deps.Bitrix.Call(t.Context(), "crm.item.list", map[string]any{"entityTypeId": 31, "filter": map[string]any{"contactId": contact}}, &out); err != nil {
			t.Fatal(err)
		}
		return out.Items
	}

	s.bx.set("down")
	if w := s.Do(t, "POST", s.path()+"/stage", s.tok, map[string]any{"stageId": "C7:EXECUTING"}); w.Code != 200 {
		t.Fatalf("move with Bitrix24 down: %d %s", w.Code, w.Body)
	}
	if c := s.card(t); c.StageID != "C7:EXECUTING" || len(c.Unsent) != 2 {
		t.Fatalf("right after the move: stage %s, %d unsent (want the invoice and the move)", c.StageID, len(c.Unsent))
	}
	s.bx.set("lost")
	s.work(t)
	s.bx.set("")
	s.due(t)
	s.work(t)
	list := invoices()
	if len(list) != 1 || s.waiting(t) != 0 {
		t.Fatalf("%d invoices in Bitrix24, %d changes waiting; want 1 and 0", len(list), s.waiting(t))
	}
	inv := list[0]
	if fmt.Sprint(inv["categoryId"]) != "11" || inv["stageId"] != "DT31_11:N" || fmt.Sprint(inv["opportunity"]) != "770000" ||
		fmt.Sprint(inv["parentId2"]) != fmt.Sprint(s.id) {
		t.Fatalf("the invoice: %v %v amount %v deal %v", inv["categoryId"], inv["stageId"], inv["opportunity"], inv["parentId2"])
	}
	if it := s.inBitrix(t); it["stageId"] != "C7:EXECUTING" || it["UF_CRM_AUTO_INVOICE_RAN"] != "C7:EXECUTING" {
		t.Fatalf("in Bitrix24: %v %v", it["stageId"], it["UF_CRM_AUTO_INVOICE_RAN"])
	}
}
