package crm_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

// Each approver sees only their own side's refunds, Mongolia's covers while Seoul's is away, a consultant can take
// their own student's refund past approval, and an amount other than the worked out one needs a reason.
func TestRefundAmountAndApprovers(t *testing.T) {
	e := openDemo(t)
	e.Exec(t, `delete from app.org_settings where key like 'refunds.%'`)
	e.Exec(t, `truncate app.refund_workings`)
	t.Cleanup(func() { e.Exec(t, `delete from app.org_settings where key like 'refunds.%'`) })
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	const typ = "UF_CRM_23_REFUND_TYPE"
	list := "entityTypeId=1080&categoryId=71&active=0&columns=" + typ
	seoul := func(r rowOut) bool { return fmt.Sprint(r.Values[typ]) == "2913" }
	own := func(r rowOut) bool {
		return !seoul(r) && r.AssignedByID != nil && *r.AssignedByID != 1 && r.StageID != "DT1080_71:SUCCESS"
	}
	kr, mn := e.find(t, admin, list, seoul), e.find(t, admin, list, own)

	// As the approvers' test accounts: other tests' staff may hold these Bitrix24 users, so the settings name new ones.
	who := func(bitrix int64, team string) string {
		id, _, tok := e.staff(t, auth.RoleConsultant, "manager", team)
		e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, id, bitrix)
		return tok
	}
	e.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id in (900047, 900001)`)
	indra, director := who(900047, "d2kr"), who(900001, "mgmt")
	put := func(tok, key string, v any, want int) {
		t.Helper()
		if rec := e.do(t, "PUT", "/admin/v1/settings/"+key, tok, map[string]any{"value": v}); rec.Code != want {
			t.Fatalf("%s: %d %s", key, rec.Code, rec.Body)
		}
	}
	put(indra, "refunds.approvers", map[string]any{"seoul": []int{900047}, "mongolia": []int{900001}}, 403)
	put(admin, "refunds.approvers", map[string]any{"seoul": []int{}, "mongolia": []int{900001}}, 400)
	put(admin, "refunds.approvers", map[string]any{"seoul": []int{900047}, "mongolia": []int{900001}}, 200)
	opens := func(what, tok string, id int64, want int) {
		t.Helper()
		if rec := e.do(t, "GET", fmt.Sprintf("/admin/v1/crm/record/1080/%d", id), tok, nil); rec.Code != want {
			t.Fatalf("%s: %d %s", what, rec.Code, rec.Body)
		}
	}
	opens("Seoul's approver, Seoul's refund", indra, kr.ID, 200)
	opens("Seoul's approver, the other's", indra, mn.ID, 403)
	opens("the director, their own", director, mn.ID, 200)
	opens("the director, Seoul's", director, kr.ID, 403)
	put(indra, "refunds.seoul_away", true, 200)
	opens("the director covers", director, kr.ID, 200)
	opens("the director's own meanwhile", director, mn.ID, 200)
	opens("Seoul's approver meanwhile", indra, mn.ID, 403)
	put(director, "refunds.seoul_away", false, 200)
	opens("back again", director, kr.ID, 403)

	cid, _, cons := e.staff(t, auth.RoleConsultant, "staff", "d2mn", "d4mn", "surgalt")
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, cid, *mn.AssignedByID)
	path := fmt.Sprintf("/admin/v1/crm/refunds/%d", mn.ID)
	body := func(paid float64, more map[string]any) map[string]any {
		out := map[string]any{"ruleId": "d4_visa_refused", "answers": map[string]any{"paid": paid}}
		for k, v := range more {
			out[k] = v
		}
		return out
	}
	type working struct {
		Amount  float64  `json:"amount"`
		Missing []string `json:"missing"`
	}
	if w := decode[working](t, e.do(t, "POST", path+"/work-out", cons, body(1650000, nil)), 200); w.Amount != 1350000 {
		t.Fatalf("worked out: %+v", w)
	}
	refused := func(what, tok, method, path string, b any, status int, code string) {
		t.Helper()
		rec := e.do(t, method, path, tok, b)
		if rec.Code != status || decode[errOut](t, rec, status).Error.Code != code {
			t.Fatalf("%s: %d %s", what, rec.Code, rec.Body)
		}
	}
	record := fmt.Sprintf("/admin/v1/crm/record/1080/%d", mn.ID)
	refused("typed past the working", cons, "PATCH", record, map[string]any{"fields": map[string]any{"UF_CRM_23_REFUND_AMOUNT": 1}}, 422, "refund_amount")
	refused("another amount without a reason", cons, "PUT", path, body(1650000, map[string]any{"amount": 1000000}), 422, "reason_needed")
	refused("more than was paid", cons, "PUT", path, body(1650000, map[string]any{"amount": 1700000, "reason": "x"}), 400, "too_much")
	refused("an answer missing", cons, "PUT", path, map[string]any{"ruleId": "d4_registration", "answers": map[string]any{"paid": 330000}}, 422, "missing_answers")
	type view struct {
		Saved *struct {
			Amount    float64 `json:"amount"`
			Suggested float64 `json:"suggested"`
			Reason    string  `json:"reason"`
		} `json:"saved"`
		CanEdit bool `json:"canEdit"`
	}
	v := decode[view](t, e.do(t, "PUT", path, cons, body(1650000, map[string]any{"amount": 1000000, "reason": "Сургуулийн зардал"})), 200)
	if v.Saved == nil || v.Saved.Amount != 1000000 || v.Saved.Suggested != 1350000 || v.Saved.Reason == "" {
		t.Fatalf("saved: %+v", v)
	}
	if c := e.card(t, cons, 1080, mn.ID); fmt.Sprint(c.Values["UF_CRM_23_REFUND_AMOUNT"]) != "1000000" && fmt.Sprint(c.Values["UF_CRM_23_REFUND_AMOUNT"]) != "1e+06" {
		t.Fatalf("amount on the card: %v", c.Values["UF_CRM_23_REFUND_AMOUNT"])
	}
	// Their own student's refund, approved by them; from then on the amount is agreed.
	if rec := e.do(t, "POST", record+"/stage", cons, map[string]any{"stageId": "DT1080_71:UC_ACCOUNT"}); rec.Code != 200 {
		t.Fatalf("a consultant approves their student's refund: %d %s", rec.Code, rec.Body)
	}
	refused("the agreed amount", cons, "PUT", path, body(1650000, nil), 403, "refund_settled")
	if v := decode[view](t, e.do(t, "GET", path, cons, nil), 200); v.CanEdit {
		t.Fatal("the agreed amount can still be changed")
	}
}

// The team's history is as silent about the other side's refunds as their cards are.
func TestApproverLogHidesTheOtherSidesRefunds(t *testing.T) {
	e := openDemo(t)
	e.Exec(t, `delete from app.org_settings where key like 'refunds.%'`)
	t.Cleanup(func() { e.Exec(t, `delete from app.org_settings where key like 'refunds.%'`) })
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	const typ = "UF_CRM_23_REFUND_TYPE"
	list := "entityTypeId=1080&categoryId=71&active=0&columns=" + typ
	seoul := func(r rowOut) bool { return fmt.Sprint(r.Values[typ]) == "2913" }
	kr, mn := e.find(t, admin, list, seoul), e.find(t, admin, list, func(r rowOut) bool { return !seoul(r) })
	colleague, director := e.withUser(t, "manager", 900048, "mgmt"), e.withUser(t, "manager", 900001, "mgmt")
	if rec := e.do(t, "PUT", "/admin/v1/settings/refunds.approvers", admin, map[string]any{"value": map[string]any{"seoul": []int{900047}, "mongolia": []int{900001}}}); rec.Code != 200 {
		t.Fatalf("approvers: %d %s", rec.Code, rec.Body)
	}
	for _, id := range []int64{kr.ID, mn.ID} {
		title := map[string]any{"fields": map[string]any{"TITLE": fmt.Sprintf("log test %d %d", id, time.Now().UnixNano())}}
		if rec := e.do(t, "PATCH", fmt.Sprintf("/admin/v1/crm/record/1080/%d", id), colleague, title); rec.Code != 200 {
			t.Fatalf("change: %d %s", rec.Code, rec.Body)
		}
	}
	ids := map[int64]bool{}
	for _, x := range decode[[]struct {
		ItemID *int64 `json:"item_id"`
	}](t, e.do(t, "GET", "/admin/v1/crm/log", director, nil), 200) {
		if x.ItemID != nil {
			ids[*x.ItemID] = true
		}
	}
	if ids[kr.ID] || !ids[mn.ID] {
		t.Fatalf("Seoul's in the director's list: %v, their own: %v", ids[kr.ID], ids[mn.ID])
	}
}

// Which payment the "same month" limit runs from: the one of this amount, not the deal's first. Unclear: asked.
func TestRefundStartsFromItsOwnPayment(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	it := e.find(t, admin, "entityTypeId=1080&categoryId=71&active=0", func(rowOut) bool { return true })
	var got struct {
		Item struct {
			Deal int64 `json:"parentId2"`
		} `json:"item"`
	}
	e.InBitrix(t, "crm.item.get", map[string]any{"entityTypeId": 1080, "id": it.ID}, &got)
	type view struct {
		PaidOn  string `json:"paidOn"`
		Answers struct {
			Paid float64 `json:"paid"`
		} `json:"answers"`
	}
	path := fmt.Sprintf("/admin/v1/crm/refunds/%d", it.ID)
	paid := decode[view](t, e.do(t, "GET", path, admin, nil), 200).Answers.Paid
	if got.Item.Deal == 0 || paid == 0 {
		t.Fatalf("the demo refund: %+v %v", got, paid)
	}
	pay := func(amount float64, on string) {
		e.Exec(t, `insert into app.fin_payments (branch, direction, kind, amount, currency, method, paid_on, bitrix_deal_id) values ('mn', 'in', 'fee', $1, 'MNT', 'bank', $2, $3)`, amount, on, got.Item.Deal)
	}
	e.Exec(t, `delete from app.fin_payments where bitrix_deal_id = $1`, got.Item.Deal)
	t.Cleanup(func() { e.Exec(t, `delete from app.fin_payments where bitrix_deal_id = $1`, got.Item.Deal) })
	paidOn := func(want string) {
		t.Helper()
		if v := decode[view](t, e.do(t, "GET", path, admin, nil), 200); v.PaidOn != want {
			t.Fatalf("paid on %q, want %q", v.PaidOn, want)
		}
	}
	pay(paid+1, "2026-09-03")
	paidOn("2026-09-03") // the only payment
	pay(paid+2, "2026-11-20")
	paidOn("") // either
	pay(paid, "2026-12-01")
	paidOn("2026-12-01")
}
