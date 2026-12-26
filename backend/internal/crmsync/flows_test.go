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
	s := seoulAtFee(t)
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
	// A day that doesn't exist is refused before the deal moves, or the money would never be recorded.
	if w := s.Do(t, "POST", flow+"fee-paid", other, map[string]any{"date": "2030-13-45"}); w.Code != 400 {
		t.Fatalf("a made-up day: %d %s", w.Code, w.Body)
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
		Moved                 []int64 `json:"moved"`
		Fee, Paid, Difference float64
	}
	var plan struct {
		Schools []struct {
			Slot   int
			ItemID int64
			Sent   bool
		}
		Locked    bool
		Fee, Paid float64
	}
	s.json(t, "GET", flow+"swap", nil, &plan)
	if plan.Locked || plan.Fee != 300000 || plan.Paid != 300000 || len(plan.Schools) == 0 || plan.Schools[0].ItemID == 0 {
		t.Fatalf("the change-school form: %+v", plan)
	}
	s.json(t, "POST", flow+"swap", map[string]any{"items": []int64{school}, "preview": true}, &swap)
	if got := stage(); got != "C9:WON" || swap.Paid != 300000 || swap.Difference != swap.Fee-300000 {
		t.Fatalf("a preview changes nothing: deal at %s, %+v", got, swap)
	}
	// While accounting confirms the fee, a swap would carry over what was paid before it: it waits.
	conn, err := s.Pool.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(t.Context(), `select pg_advisory_lock(hashtext('crm-fee-paid'), hashtext($1))`, fmt.Sprint(s.id)); err != nil {
		t.Fatal(err)
	}
	busy := s.Do(t, "POST", flow+"swap", s.tok, map[string]any{"items": []int64{school}, "reason": "x"})
	if _, err := conn.Exec(t.Context(), `select pg_advisory_unlock(hashtext('crm-fee-paid'), hashtext($1))`, fmt.Sprint(s.id)); err != nil {
		t.Fatal(err)
	}
	if busy.Code != 409 || stage() != "C9:WON" {
		t.Fatalf("a swap during a confirmation: %d, deal at %s", busy.Code, stage())
	}
	// The replaced contract's unpaid invoice goes with it.
	student, _ := s.SeedStudent(t, "Swap", "Invoice")
	s.Exec(t, `insert into app.qpay_invoices (id, mode, student_id, issued_by, reference, amount, description, provider_id, callback_key, qr, links, currency, transfer, journey)
		values (gen_random_uuid(), 'bank', $1::uuid, $1::uuid, 'SWAP-' || gen_random_uuid(), 300000, 'x', gen_random_uuid()::text, gen_random_uuid(), '', '[]', 'KRW', '{}', jsonb_build_object('Category', 9, 'Entity', 2, 'Deal', $2::bigint))`, student, s.id)
	s.json(t, "POST", flow+"swap", map[string]any{"items": []int64{school}, "reason": "өөр сургууль сонгосон"}, &swap)
	if n := get[int](t, s.env, `select count(*) from app.qpay_invoices where student_id = $1`, student); n != 0 {
		t.Fatal("the replaced contract's invoice is still to be paid")
	}
	if credit := get[float64](t, s.env, `select (value->>'credit')::float8 from app.crm_extras where entity_type_id = 2 and item_id = $1 and key = 'fee'`, s.id); credit != 300000 {
		t.Fatalf("what the student paid counts towards the new contract: %v", credit)
	}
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

	// The new contract costs less than what was paid: accounting confirms by giving the rest back.
	s.Exec(t, `update app.crm_records set fields = fields || '{"stageId":"C9:PREPAYMENT_INVOICE","opportunity":100000}' where entity_type_id = 2 and id = $1`, s.id)
	if w := s.Do(t, "POST", flow+"fee-paid", other, map[string]any{"amount": 0}); w.Code != 200 {
		t.Fatalf("giving the difference back: %d %s", w.Code, w.Body)
	}
	if got := get[string](t, s.env, `select concat_ws(' ', direction, kind, amount::int) from app.fin_payments where bitrix_deal_id = $1 order by id desc limit 1`, s.id); got != "out refund 200000" {
		t.Fatalf("the refund on record: %q", got)
	}
}

// seoulAtFee is a Seoul student whose contract is confirmed and who waits for the fee, ₩300,000, at 4.2.
func seoulAtFee(t *testing.T) saver {
	t.Helper()
	s := openSaver(t, "all", func(c *config.Config) { c.CRMWonItems, c.CRMEmails = "test", "test" })
	// The demo portal numbers its records from the start again on every run.
	s.Exec(t, `delete from app.crm_extras where entity_type_id in (2, 1050)`)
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
	return s
}

// Once an application is submitted the deal is locked; a student every school turned down applies again under a separate
// deal, which their app follows, and the first deal keeps its schools.
func TestAppliesAgainUnderASeparateDeal(t *testing.T) {
	s := seoulAtFee(t)
	flow, record := fmt.Sprintf("/admin/v1/crm/flow/deal/%d/", s.id), fmt.Sprintf("/admin/v1/crm/record/2/%d", s.id)
	other := pair{env: s.env}.staff(t, "admin", 99)
	refused := func(method, path string, body any) (code string, override bool) {
		t.Helper()
		w := s.Do(t, method, path, other, body)
		var out struct {
			Error struct {
				Code     string
				Override bool
			}
		}
		if err := encjson.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 409 {
			t.Fatalf("%s: want 409, got %d %s", path, w.Code, w.Body)
		}
		return out.Error.Code, out.Error.Override
	}
	if w := s.Do(t, "POST", flow+"fee-paid", other, map[string]any{}); w.Code != 200 {
		t.Fatalf("fee paid: %d %s", w.Code, w.Body)
	}
	s.work(t)
	s.run(t)
	contact := get[int64](t, s.env, `select (fields->>'contactId')::bigint from app.crm_records where entity_type_id = 2 and id = $1`, s.id)
	student, _ := s.SeedStudent(t, "Дахин", "Бүртгүүлэх")
	s.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id = $1`, contact) // another test's
	s.Exec(t, `update app.students set group_id = 'higher', apply_from = 'kr', bitrix_contact_id = $2, bitrix_deal_id = $3 where account_id = $1`, student, contact, s.id)
	t.Cleanup(func() {
		s.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where account_id = $1`, student)
	})

	// The schools on the card change through "change school" only; a manager corrects a mistake with a reason.
	if code, over := refused("PATCH", record, map[string]any{"fields": map[string]any{"UF_CRM_1785639619": ""}}); code != "schools_locked" || !over {
		t.Fatalf("a school typed over on a confirmed deal: %s %v", code, over)
	}
	if code, _ := refused("POST", record+"/stage", map[string]any{"stageId": "C9:UC_2V8BP4"}); code != "schools_locked" {
		t.Fatalf("a paid deal moved back by hand: %s", code)
	}
	if code, _ := refused("POST", flow+"new-contract", map[string]any{}); code != "not_finished" {
		t.Fatalf("applying again while a school is open: %s", code)
	}

	items := get[[]int64](t, s.env, `select array_agg(id) from app.crm_records where entity_type_id = 1050 and fields->>'contactId' = $1 and fields->>'categoryId' = '27' and deleted_at is null`, fmt.Sprint(contact))
	if len(items) == 0 {
		t.Fatal("no school items")
	}
	set := func(id int64, fields string) {
		s.Exec(t, `update app.crm_records set fields = fields || $2::jsonb where entity_type_id = 1050 and id = $1`, id, fields)
	}
	set(items[0], `{"stageId":"DT1050_27:CLIENT"}`)
	for _, do := range []struct {
		path string
		body map[string]any
	}{{"swap", map[string]any{"slots": []int{1, 2}, "reason": "x"}}, {"swap", map[string]any{"slots": []int{1}, "preview": true}}} {
		if code, over := refused("POST", flow+do.path, do.body); code != "deal_locked" || over {
			t.Fatalf("a school changed after applying: %s %v", code, over)
		}
	}

	for _, id := range items {
		set(id, `{"stageId":"DT1050_27:FAIL"}`)
	}
	// A refusal doesn't open the first deal again: no change and no refund, only a separate deal.
	if code, _ := refused("POST", flow+"swap", map[string]any{"slots": []int{1}, "preview": true}); code != "deal_locked" {
		t.Fatalf("a school changed after every school refused: %s", code)
	}
	var made struct{ ID int64 }
	s.json(t, "POST", flow+"new-contract", map[string]any{"reason": "хавар дахин"}, &made)
	if made.ID == 0 || made.ID == s.id {
		t.Fatalf("no separate deal: %+v", made)
	}
	if got := get[string](t, s.env, `select concat_ws(' ', fields->>'stageId', fields->>'contactId', fields->>'UF_CRM_1785657202', coalesce(fields->>'UF_CRM_1785406192', ''))
		from app.crm_records where entity_type_id = 2 and id = $1`, made.ID); got != fmt.Sprintf("C9:UC_2V8BP4 %d 719 ", contact) {
		t.Fatalf("the new deal: %q", got)
	}
	if got := s.card(t).StageID; got != "C9:WON" {
		t.Fatalf("the first deal moved to %s", got)
	}
	if deal := get[int64](t, s.env, `select bitrix_deal_id from app.students where account_id = $1`, student); deal != made.ID {
		t.Fatalf("the student's app follows deal %d, want %d", deal, made.ID)
	}
	children := func(deal int64) int {
		var rec struct {
			Children []struct{ EntityTypeID int }
		}
		s.json(t, "GET", fmt.Sprintf("/admin/v1/crm/record/2/%d", deal), nil, &rec)
		n := 0
		for _, c := range rec.Children {
			if c.EntityTypeID == 1050 {
				n++
			}
		}
		return n
	}
	if first, second := children(s.id), children(made.ID); first < len(items) || second != 0 {
		t.Fatalf("schools on the first deal %d, on the new one %d", first, second)
	}
	if code, _ := refused("POST", flow+"new-contract", map[string]any{}); code != "already_open" {
		t.Fatalf("a second press: %s", code)
	}
	s.work(t)
	if n := get[int](t, s.env, `select count(*) from app.crm_unsent where status = 'refused'`); n != 0 {
		t.Fatalf("%d changes refused by Bitrix24", n)
	}
}
