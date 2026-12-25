package crm_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

type feeRows struct {
	Rows []struct {
		ID  int64
		Fee *struct {
			SaidAt, SaidBy, Note, Due string
			Deferred                  bool
		}
	}
}

// "Said paid" and "confirmed" are two things: the consultant may say the first, only accounting or a manager the second.
func TestFeeSaidIsNotConfirmed(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	list := "entityTypeId=2&categoryId=7&stage=" + url.QueryEscape("C7:EXECUTING")
	deal := e.find(t, admin, list, nil)
	e.Exec(t, `delete from app.crm_extras where entity_type_id = 2 and item_id = $1`, deal.ID)
	e.Exec(t, `delete from app.staff_todos where item_id = $1`, deal.ID)
	cid, _, cons := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, cid, *deal.AssignedByID)
	_, _, acc := e.staff(t, auth.RoleConsultant, "accountant", "acc_mn")
	said := fmt.Sprintf("/admin/v1/crm/flow/deal/%d/fee-said", deal.ID)
	feeOf := func(tok string) (out struct {
		Said bool
		By   string
	}) {
		for _, r := range decode[feeRows](t, e.do(t, "GET", "/admin/v1/crm/records?"+list, tok, nil), 200).Rows {
			if r.ID == deal.ID && r.Fee != nil {
				out.Said, out.By = r.Fee.SaidAt != "", r.Fee.SaidBy
			}
		}
		return out
	}
	decode[map[string]any](t, e.do(t, "POST", said, cons, map[string]any{"said": true}), 200)
	if got := feeOf(acc); !got.Said || got.By == "" {
		t.Fatalf("the accountants' list doesn't say who said it: %+v", got)
	}
	if c := e.card(t, admin, 2, deal.ID); c.StageID != "C7:EXECUTING" {
		t.Fatalf("saying it moved the deal to %s", c.StageID)
	}
	// Accounting doesn't find the money: the consultant hears why, and the mark is gone.
	decode[map[string]any](t, e.do(t, "POST", said, acc, map[string]any{"said": false, "note": "дүн зөрүүтэй"}), 200)
	if got := feeOf(acc); got.Said {
		t.Fatalf("still said paid: %+v", got)
	}
	var text string
	if err := e.Pool.QueryRow(t.Context(), `select text from app.staff_todos where item_id = $1 and bitrix_user_id = $2 and done_at is null`,
		deal.ID, *deal.AssignedByID).Scan(&text); err != nil || !strings.Contains(text, "дүн зөрүүтэй") {
		t.Fatalf("the consultant's to-do: %q %v", text, err)
	}
	// Any consultant may go on before the fee; the team's manager and the accountant hear of it.
	mid, _, manager := e.staff(t, auth.RoleConsultant, "manager", "d2mn")
	e.Exec(t, `update app.staff_members set bitrix_user_id = 990071 where account_id = $1`, mid)
	aid, _, acc2 := e.staff(t, auth.RoleConsultant, "accountant", "acc_mn")
	e.Exec(t, `update app.staff_members set bitrix_user_id = 990072 where account_id = $1`, aid)
	t.Cleanup(func() {
		e.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id in (990071, 990072)`)
		e.Exec(t, `delete from app.crm_extras where entity_type_id = 2 and item_id = $1`, deal.ID)
		e.Exec(t, `delete from app.staff_todos where item_id = $1`, deal.ID)
	})
	flow := fmt.Sprintf("/admin/v1/crm/flow/deal/%d", deal.ID)
	go1 := map[string]any{"note": "Цалингаа буухаар төлнө", "due": "2027-01-05"}
	if res := e.do(t, "POST", flow+"/defer-fee", cons, go1); res.Code == 422 { // the demo deal lacks details; a manager may go on
		if unpaid := e.do(t, "GET", "/admin/v1/crm/flow/unpaid", admin, nil).Body.String(); strings.Contains(unpaid, "Цалингаа буухаар") {
			t.Fatal("refused, but marked unpaid")
		}
		go1["force"] = true
		decode[map[string]any](t, e.do(t, "POST", flow+"/defer-fee", admin, go1), 200)
	} else if res.Code != 200 {
		t.Fatalf("go on unpaid: %d %s", res.Code, res.Body)
	}
	if c := e.card(t, admin, 2, deal.ID); c.StageID != "C7:WON" {
		t.Fatalf("after going on: %s", c.StageID)
	}
	open := func() (n int) {
		if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.staff_todos where item_id = $1 and bitrix_user_id in (990071, 990072) and done_at is null`, deal.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := open(); n != 2 {
		t.Fatalf("want the manager and the accountant told, got %d to-dos", n)
	}
	unpaid := func(tok string) bool {
		for _, r := range decode[feeRows](t, e.do(t, "GET", "/admin/v1/crm/flow/unpaid", tok, nil), 200).Rows {
			if r.ID == deal.ID {
				return r.Fee != nil && r.Fee.Deferred && r.Fee.Due == "2027-01-05"
			}
		}
		return false
	}
	if !unpaid(manager) || !unpaid(acc2) {
		t.Fatal("the unpaid list lacks the student")
	}
	if r := e.do(t, "POST", flow+"/fee-paid", cons, map[string]any{}); r.Code != 403 {
		t.Fatalf("the consultant confirmed the fee: %d", r.Code)
	}
	decode[map[string]any](t, e.do(t, "POST", flow+"/fee-paid", acc2, map[string]any{}), 200)
	if unpaid(acc2) || open() != 0 {
		t.Fatal("paid: still in the unpaid list, or to-dos left")
	}
}
