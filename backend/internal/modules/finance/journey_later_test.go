package finance_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// billed is a student with a deal, whose fee comes as an invoice.
type billed struct {
	*testutil.Env
	student, tok string
	deal         int64
	mode         string
}

type openInvoice struct {
	ID     string
	Amount int
	PaidAt *string
}

func openBilled(t *testing.T, mode string, deal map[string]any) billed {
	t.Helper()
	e := testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) {
		c.QPay.Mode = mode
		c.QPay.MockAddr = "127.0.0.1:55811"
		c.QPay.Transfer = &config.Transfer{Bank: "Demo", Account: "DEMO", Beneficiary: "Demo"}
	})
	clean(t, e)
	contact := int64(uuid.New().ID()) + 9000000000
	deal["title"], deal["contactId"] = "[ТЕСТ] Later", contact
	var res struct{ Item struct{ ID int64 } }
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.add", map[string]any{"entityTypeId": 2, "fields": deal}, &res); err != nil {
		t.Fatal(err)
	}
	s, _ := e.SeedStudent(t, "Later", "Fee")
	e.Exec(t, `delete from app.crm_extras where entity_type_id = 2 and item_id = $1`, res.Item.ID)
	e.Exec(t, `delete from app.qpay_invoices where journey->>'Deal' = $1::bigint::text`, res.Item.ID)
	e.Exec(t, `update app.students set bitrix_contact_id=$1,bitrix_deal_id=$2 where account_id=$3`, contact, res.Item.ID, s)
	t.Cleanup(func() {
		e.Exec(t, `delete from app.crm_extras where entity_type_id = 2 and item_id = $1`, res.Item.ID)
		e.Exec(t, `update app.students set bitrix_contact_id=null, bitrix_deal_id=null where account_id=$1`, s)
	})
	return billed{e, s, e.Token(t, s), res.Item.ID, mode}
}

// complete fills what the bank mode's stage move asks for, which the demo's checks leave to the caller.
func (b billed) complete(t *testing.T, stage string) {
	t.Helper()
	if b.mode != "bank" {
		return
	}
	admin := seed(t, b.Env, auth.RoleAdmin, "admin")
	var fill struct {
		Values  map[string]any
		Skipped []string
	}
	res := b.Do(t, "POST", fmt.Sprintf("/admin/v1/crm/test/fill/2/%d", b.deal), admin.tok, map[string]any{"stageId": stage})
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &fill) != nil {
		t.Fatal(res.Body.String())
	}
	for _, code := range fill.Skipped {
		fill.Values[code] = "1"
	}
	delete(fill.Values, "UF_CRM_1789181770267")
	b.change(t, fill.Values)
}

func (b billed) invoices(t *testing.T) []openInvoice {
	t.Helper()
	var list struct{ Invoices []openInvoice }
	res := b.Do(t, "POST", "/v1/payments/refresh?summary=1", b.tok, nil)
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &list) != nil {
		t.Fatalf("refresh %d %s", res.Code, res.Body.String())
	}
	return list.Invoices
}

func (b billed) fee(t *testing.T, note string) {
	t.Helper()
	b.Exec(t, `insert into app.crm_extras (entity_type_id, item_id, key, value, updated_by) values (2, $1, 'fee', $2::jsonb, 'test')
		on conflict (entity_type_id, item_id, key) do update set value = excluded.value`, b.deal, note)
}

func (b billed) change(t *testing.T, fields map[string]any) {
	t.Helper()
	if err := b.Deps.Bitrix.Call(t.Context(), "crm.item.update", map[string]any{"entityTypeId": 2, "id": b.deal, "fields": fields}, nil); err != nil {
		t.Fatal(err)
	}
}

// receive is accounting matching the bank statement to the invoice, and the job that follows.
func (b billed) receive(t *testing.T, acc staff, inv openInvoice) {
	t.Helper()
	call(t, b.Env, acc, "POST", "/qpay/"+inv.ID+"/bank", map[string]any{"transaction": uuid.NewString(), "amount": inv.Amount,
		"paidOn": time.Now().UTC().Add(9 * time.Hour).Format(time.DateOnly)}, 200)
	b.Exec(t, `update app.jobs set run_at='2000-01-01' where kind in ('finance.demo.advance','finance.bank.advance') and payload=to_jsonb($1::text)`, inv.ID)
	if ok, err := b.Deps.Jobs.RunOnce(t.Context()); !ok || err != nil {
		t.Fatal(ok, err)
	}
}

func (b billed) note(t *testing.T) (deferred bool, credit float64) {
	t.Helper()
	if err := b.Pool.QueryRow(t.Context(), `select coalesce((value->>'deferred')::boolean, false), coalesce((value->>'credit')::float8, 0)
		from app.crm_extras where entity_type_id = 2 and item_id = $1 and key = 'fee'`, b.deal).Scan(&deferred, &credit); err != nil {
		t.Fatal(err)
	}
	return deferred, credit
}

// The contract takes the deal's discount or the price's, whichever is larger; the invoice must too.
func TestInvoiceTakesTheDiscount(t *testing.T) {
	for _, mode := range []string{"mock", "bank"} {
		for _, tc := range []struct {
			cat           int
			stage, option string
			field         string
			amount        int
		}{{7, "C7:EXECUTING", "2109", "UF_CRM_1789377157591", 616000}, {7, "C7:EXECUTING", "1839", "UF_CRM_1789377157591", 385000}, {5, "C5:PREPAYMENT_INVOICE", "1683", "UF_CRM_1787840057199", 264000}} {
			t.Run(fmt.Sprintf("%s %s", mode, tc.option), func(t *testing.T) {
				b := openBilled(t, mode, map[string]any{"categoryId": tc.cat, "stageId": tc.stage, "currencyId": "MNT", "opportunity": tc.amount,
					tc.field: tc.option, "UF_CRM_1795152770637": 20})
				if got := b.invoices(t); len(got) != 1 || got[0].Amount != tc.amount {
					t.Fatalf("a 20%% discount: want one invoice of %d, got %+v", tc.amount, got)
				}
			})
		}
	}
}

// "Continue unpaid" moves the deal on; its invoice is still the one to pay, and paying it ends the unpaid mark.
func TestInvoiceAfterGoingOnUnpaid(t *testing.T) {
	for _, mode := range []string{"mock", "bank"} {
		for _, tc := range []struct {
			cat              int
			stage, won, code string
			option, currency string
			team             string
			amount           int
		}{
			{7, "C7:EXECUTING", "C7:WON", "UF_CRM_1789377157591", "1839", "MNT", "acc_mn", 385000},
			{5, "C5:PREPAYMENT_INVOICE", "C5:WON", "UF_CRM_1787840057199", "1683", "MNT", "acc_mn", 330000},
			{9, "C9:PREPAYMENT_INVOICE", "C9:WON", "UF_CRM_1795152318460", "2751", "KRW", "acc_kr", 300000},
		} {
			t.Run(mode+" "+tc.won, func(t *testing.T) {
				b := openBilled(t, mode, map[string]any{"categoryId": tc.cat, "stageId": tc.stage, "currencyId": tc.currency, "opportunity": tc.amount, tc.code: tc.option})
				if got := b.invoices(t); len(got) != 1 {
					t.Fatalf("before: %+v", got)
				}
				b.fee(t, `{"deferred": true, "since": "2026-12-20", "note": "later"}`)
				b.change(t, map[string]any{"stageId": tc.won})
				got := b.invoices(t)
				if len(got) != 1 || got[0].Amount != tc.amount {
					t.Fatalf("after going on: %+v", got)
				}
				b.receive(t, seed(t, b.Env, auth.RoleConsultant, "accountant", tc.team), got[0])
				if deferred, _ := b.note(t); deferred {
					t.Fatal("paid, and still marked unpaid")
				}
			})
		}
	}
}

// Changed schools: what was paid under the first contract counts, and the new contract has an invoice of its own.
func TestInvoiceForTheDifference(t *testing.T) {
	for _, mode := range []string{"mock", "bank"} {
		t.Run(mode, func(t *testing.T) {
			deal := func() map[string]any {
				return map[string]any{"categoryId": 9, "stageId": "C9:PREPAYMENT_INVOICE", "currencyId": "KRW", "opportunity": 300000, "UF_CRM_1795152318460": "2751"}
			}
			b := openBilled(t, mode, deal())
			b.complete(t, "C9:WON")
			acc := seed(t, b.Env, auth.RoleConsultant, "accountant", "acc_kr")
			b.receive(t, acc, b.invoices(t)[0])
			b.fee(t, `{"credit": 300000}`)
			b.change(t, map[string]any{"stageId": "C9:PREPAYMENT_INVOICE", "opportunity": 450000})
			got := b.invoices(t)
			if len(got) != 2 || got[0].PaidAt != nil || got[0].Amount != 150000 {
				t.Fatalf("want a second invoice of 150,000: %+v", got)
			}
			b.receive(t, acc, got[0])
			if _, credit := b.note(t); credit != 0 {
				t.Fatalf("the difference is paid, and the credit still counts: %v", credit)
			}
			// Cheaper schools: the student gets money back, nothing to pay.
			b.fee(t, `{"credit": 450000}`)
			b.change(t, map[string]any{"stageId": "C9:PREPAYMENT_INVOICE", "opportunity": 300000})
			if got := b.invoices(t); len(got) != 2 || got[0].PaidAt == nil {
				t.Fatalf("money back, but invoiced: %+v", got)
			}

			// Changed before paying: the open invoice takes the new amount.
			b = openBilled(t, mode, deal())
			b.complete(t, "C9:WON")
			acc = seed(t, b.Env, auth.RoleConsultant, "accountant", "acc_kr")
			first := b.invoices(t)[0]
			b.change(t, map[string]any{"opportunity": 450000})
			if got := b.invoices(t); len(got) != 1 || got[0].ID != first.ID || got[0].Amount != 450000 {
				t.Fatalf("the open invoice keeps the old contract's amount: %+v", got)
			}
			b.receive(t, acc, b.invoices(t)[0])
		})
	}
}

// Mongolia's agency fee is due from the school's yes, when the record isn't with accounting: confirming it still works.
func TestAgencyInvoiceBeforeTheVisa(t *testing.T) {
	for _, mode := range []string{"mock", "bank"} {
		t.Run(mode, func(t *testing.T) {
			b := openBilled(t, mode, map[string]any{"categoryId": 7, "stageId": "C7:WON", "currencyId": "MNT", "opportunity": 385000})
			var contact int64
			if err := b.Pool.QueryRow(t.Context(), `select bitrix_contact_id from app.students where account_id = $1`, b.student).Scan(&contact); err != nil {
				t.Fatal(err)
			}
			var res struct{ Item struct{ ID int64 } }
			if err := b.Deps.Bitrix.Call(t.Context(), "crm.item.add", map[string]any{"entityTypeId": 1046, "fields": map[string]any{"title": "[ТЕСТ] Later",
				"categoryId": 25, "contactId": contact, "parentId2": b.deal, "stageId": "DT1046_25:UC_1NFBPZ", "UF_CRM_11_1792015589588": "2585"}}, &res); err != nil {
				t.Fatal(err)
			}
			got := b.invoices(t)
			if len(got) != 1 || got[0].Amount != 990000 {
				t.Fatalf("%+v", got)
			}
			b.receive(t, seed(t, b.Env, auth.RoleConsultant, "accountant", "acc_mn"), got[0])
			var out struct{ Item map[string]any }
			if err := b.Deps.Bitrix.Call(t.Context(), "crm.item.get", map[string]any{"entityTypeId": 1046, "id": res.Item.ID}, &out); err != nil {
				t.Fatal(err)
			}
			if out.Item["UF_CRM_11_1792015603677"] == nil || out.Item["stageId"] != "DT1046_25:UC_1NFBPZ" {
				t.Fatalf("not marked paid: %v at %v", out.Item["UF_CRM_11_1792015603677"], out.Item["stageId"])
			}
		})
	}
}
