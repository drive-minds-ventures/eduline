package crmsync_test

import (
	encjson "encoding/json"
	"fmt"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
)

// The Seoul actions (go ahead unpaid, payment confirmed, contact later, back again, swap a school) decide on our own
// copy and save there first: they work with Bitrix24 unreachable for reads as well as writes, and Bitrix24 gets every
// change afterwards, in order.
func TestSeoulActionsDoNotWaitForBitrix(t *testing.T) {
	s := openSaver(t, "all", func(c *config.Config) { c.CRMWonItems, c.CRMEmails = "test", "test" })
	made := struct {
		ID int64 `json:"id"`
	}{}
	s.json(t, "POST", "/admin/v1/crm/test/records", map[string]any{"categoryId": 9, "email": "flows.first@example.com", "phone": "99112233"}, &made)
	t.Cleanup(func() { s.Exec(t, `delete from app.crm_test_records where item_id = $1`, made.ID) })
	var fill struct {
		Values map[string]any `json:"values"`
	}
	s.json(t, "POST", fmt.Sprintf("/admin/v1/crm/test/fill/2/%d", made.ID), map[string]any{"stageId": "C9:WON"}, &fill)
	var fee struct {
		Values map[string]any `json:"values"`
	}
	s.json(t, "POST", fmt.Sprintf("/admin/v1/crm/test/fill/2/%d", made.ID), map[string]any{"stageId": "C9:PREPAYMENT_INVOICE"}, &fee)
	for k, v := range fee.Values {
		fill.Values[k] = v
	}
	fill.Values["UF_CRM_1785657202"], fill.Values["UF_CRM_1785406192"], fill.Values["UF_CRM_1785639619"] = "719", "149", "263"
	s.json(t, "PATCH", fmt.Sprintf("/admin/v1/crm/record/2/%d", made.ID), map[string]any{"fields": fill.Values}, nil)
	s.contractReady(t, made.ID)
	// A fee to wait for: a free deal goes straight on to БАТАЛГААЖСАН.
	s.work(t)
	s.call(t, "crm.item.update", map[string]any{"entityTypeId": 2, "id": made.ID, "fields": map[string]any{"opportunity": 300000}})
	s.json(t, "POST", fmt.Sprintf("/admin/v1/crm/record/2/%d/stage", made.ID), map[string]any{"stageId": "C9:PREPAYMENT_INVOICE"}, nil)
	s.work(t)
	s.run(t)
	s.id = made.ID
	flow := fmt.Sprintf("/admin/v1/crm/flow/deal/%d/", s.id)
	stage := func() string { return s.card(t).StageID }
	if got := stage(); got != "C9:PREPAYMENT_INVOICE" {
		t.Fatalf("the deal should wait for its fee, is at %s", got)
	}

	// Bitrix24 can't be reached at all.
	s.bx.set("dead")
	s.json(t, "POST", flow+"defer-fee", map[string]any{"note": "эцэг эх дараа долоо хоногт төлнө"}, nil)
	if got := stage(); got != "C9:WON" {
		t.Fatalf("after going ahead unpaid: %s", got)
	}
	// Accounting (someone else than the student's own consultant) confirms the payment: the e-mail is ours to send.
	other := pair{env: s.env}.staff(t, "admin", 99)
	var paid struct {
		EmailSent *bool `json:"emailSent"`
	}
	if w := s.Do(t, "POST", flow+"fee-paid", other, map[string]any{}); w.Code != 200 {
		t.Fatalf("fee paid with Bitrix24 unreachable: %d %s", w.Code, w.Body)
	} else if err := encjson.Unmarshal(w.Body.Bytes(), &paid); err != nil || paid.EmailSent == nil || !*paid.EmailSent {
		t.Fatalf("the payment e-mail wasn't ours: %s", w.Body)
	}
	if n := get[int](t, s.env, `select count(*) from app.jobs where kind = 'crm.email' and payload->>'key' = 'deal-415-0' and payload->>'dealId' = $1`, fmt.Sprint(s.id)); n != 1 {
		t.Fatalf("%d payment e-mails queued, want 1", n)
	}
	if it := func() string { s.bx.set(""); defer s.bx.set("dead"); return fmt.Sprint(s.inBitrix(t)["stageId"]) }(); it != "C9:PREPAYMENT_INVOICE" {
		t.Fatalf("Bitrix24 was unreachable, yet its deal is at %s", it)
	}

	// Bitrix24 is back for a moment: it gets the move, and the school items made on the way to БАТАЛГААЖСАН.
	s.bx.set("")
	s.due(t)
	s.work(t)
	s.run(t)
	contact := get[int64](t, s.env, `select (fields->>'contactId')::bigint from app.crm_records where entity_type_id = 2 and id = $1`, s.id)
	school := get[int64](t, s.env, `select min(id) from app.crm_records where entity_type_id = 1050 and fields->>'contactId' = $1
		and fields->>'categoryId' = '27' and deleted_at is null`, fmt.Sprint(contact))
	if school == 0 || s.inBitrix(t)["stageId"] != "C9:WON" || s.waiting(t) != 0 {
		t.Fatalf("after Bitrix24 came back: school item %d, deal %v, %d waiting", school, s.inBitrix(t)["stageId"], s.waiting(t))
	}

	// Gone again. The student drops a school: decided on our copy's items, saved here.
	s.bx.set("dead")
	var swap struct {
		Moved []int64 `json:"moved"`
	}
	s.json(t, "POST", flow+"swap", map[string]any{"items": []int64{school}, "reason": "өөр сургууль сонгосон"}, &swap)
	if got := stage(); got != "C9:UC_2V8BP4" || len(swap.Moved) == 0 {
		t.Fatalf("after the swap: deal at %s, moved %v", got, swap.Moved)
	}
	const dropped = "DT1050_27:UC_OLUV5K" // Сургууль солих
	if st := get[string](t, s.env, `select fields->>'stageId' from app.crm_records where entity_type_id = 1050 and id = $1`, school); st != dropped {
		t.Fatalf("the dropped school's item is at %q in our copy", st)
	}
	s.json(t, "POST", flow+"later", map[string]any{"reason": "хавар ирнэ", "date": "2027-03-01"}, nil)
	if got := stage(); got != "C9:LOSE" {
		t.Fatalf("after contact later: %s", got)
	}
	s.json(t, "POST", flow+"revive", map[string]any{}, nil)
	if got := stage(); got != "C9:UC_2V8BP4" {
		t.Fatalf("after coming back: %s", got)
	}

	// Bitrix24 is back: it gets everything, in order.
	s.bx.set("")
	s.due(t)
	s.work(t)
	it := s.inBitrix(t)
	if it["stageId"] != "C9:UC_2V8BP4" || s.waiting(t) != 0 {
		t.Fatalf("in Bitrix24: %v, %d changes waiting", it["stageId"], s.waiting(t))
	}
	if fmt.Sprint(it["UF_CRM_1789181770267"]) == "" || it["UF_CRM_1789181770267"] == nil {
		t.Fatal("the fee date didn't reach Bitrix24")
	}
	var item struct {
		Item map[string]any `json:"item"`
	}
	if err := s.Deps.Bitrix.Call(t.Context(), "crm.item.get", map[string]any{"entityTypeId": 1050, "id": school}, &item); err != nil || item.Item["stageId"] != dropped {
		t.Fatalf("the dropped school in Bitrix24: %v (want %s), %v", item.Item["stageId"], dropped, err)
	}
	var notes []map[string]any
	if err := s.Deps.Bitrix.Call(t.Context(), "crm.timeline.comment.list", map[string]any{"filter": map[string]any{"ENTITY_ID": s.id, "ENTITY_TYPE": "deal"}}, &notes); err != nil || len(notes) < 4 {
		t.Fatalf("%d notes on the deal's Bitrix24 timeline, want one per action: %v", len(notes), err)
	}
	if n := get[int](t, s.env, `select count(*) from app.crm_unsent where status = 'refused'`); n != 0 {
		t.Fatalf("%d changes refused", n)
	}
}
