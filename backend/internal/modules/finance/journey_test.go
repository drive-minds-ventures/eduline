package finance_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func TestJourneyBilling(t *testing.T) {
	for _, mode := range []string{"mock", "bank"} {
		t.Run(mode, func(t *testing.T) { testJourneyBilling(t, mode) })
	}
}
func testJourneyBilling(t *testing.T, mode string) {
	e := testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) {
		c.QPay.Mode = mode
		c.CRMEmails = "all"
		c.QPay.KRWTransfer = &config.Transfer{Bank: "KR", Beneficiary: "company", Account: "123"}
		c.QPay.MockAddr = "127.0.0.1:55811"
		c.QPay.Transfer = &config.Transfer{Bank: "Demo", Account: "DEMO", Beneficiary: "Demo"}
	})
	ctx := context.Background()
	add := func(et int, fields map[string]any) int64 {
		fields["title"] = "[ТЕСТ] Bank"
		var res struct{ Item struct{ ID int64 } }
		if err := e.Deps.Bitrix.Call(ctx, "crm.item.add", map[string]any{"entityTypeId": et, "fields": fields}, &res); err != nil {
			t.Fatal(err)
		}
		return res.Item.ID
	}
	clean(t, e)
	admin := seed(t, e, auth.RoleAdmin, "admin")

	for _, tc := range []struct {
		cat                           int
		stage, option, currency, next string
		amount                        int
		charge                        bool
	}{
		{7, "C7:WON", "2585", "MNT", "DT1046_31:UC_1U747V", 990000, true},
		{7, "C7:WON", "2587", "MNT", "DT1046_31:UC_1U747V", 495000, true},
		{7, "C7:WON", "2589", "MNT", "", 0, false},
		{5, "C5:WON", "1991", "MNT", "DT1042_21:UC_DKSYXZ", 1650000, true},
		{7, "C7:EXECUTING", "1839", "MNT", "C7:WON", 385000, true},
		{5, "C5:PREPAYMENT_INVOICE", "1683", "MNT", "C5:WON", 330000, true},
		{9, "C9:PREPAYMENT_INVOICE", "2751", "KRW", "C9:WON", 300000, true},
		{9, "C9:WON", "2751", "KRW", "C9:WON", 100000, true},
		{9, "C9:PREPAYMENT_INVOICE", "2753", "KRW", "", 300000, false},
		{7, "C7:EXECUTING", "1837", "MNT", "", 0, false},
		{7, "C7:EXECUTING", "1839", "MNT", "", 770000, false},
		{3, "C3:UC_OQQN2T", "", "MNT", "C3:WON", 89000, true},
	} {
		t.Run(tc.stage+tc.option, func(t *testing.T) {
			if mode == "bank" && tc.cat == 3 {
				return
			}
			contact := int64(uuid.New().ID()) + 9000000000
			s, _ := e.SeedStudent(t, "Journey", "Preview")
			start := tc.stage
			if tc.cat == 3 {
				start = "C3:NEW"
			}
			dealFields := map[string]any{"stageId": start, "categoryId": tc.cat, "currencyId": tc.currency, "opportunity": tc.amount, "contactId": contact, "UF_CRM_1795152318460": tc.option, "UF_CRM_1789377157591": tc.option, "UF_CRM_1787840057199": tc.option}
			if tc.cat == 3 { // what the academy's contract needs (crm/contract_info.go)
				phone := func(v string) map[string]any { return map[string]any{"VALUE": v, "VALUE_TYPE": "MOBILE"} }
				var company int64
				for _, x := range []struct {
					method string
					fields map[string]any
					id     *int64
				}{
					{"crm.contact.add", map[string]any{"NAME": "Journey", "LAST_NAME": "Preview", "UF_CRM_1779882720": "УБ99112233", "PHONE": []any{phone("99112233"), phone("88112233")}}, &contact},
					{"crm.company.add", map[string]any{"TITLE": "Parents", "PHONE": []any{phone("99001122")}}, &company},
				} {
					if err := e.Deps.Bitrix.Call(ctx, x.method, map[string]any{"fields": x.fields}, x.id); err != nil {
						t.Fatal(err)
					}
				}
				dealFields["contactId"], dealFields["companyId"] = contact, company
				for _, code := range []string{"UF_CRM_1791775656", "UF_CRM_1782110589", "UF_CRM_1781515601", "UF_CRM_1791776987", "UF_CRM_1791776373", "UF_CRM_1782108767", "UF_CRM_1782108610"} {
					dealFields[code] = "1"
				}
			}
			deal := add(2, dealFields)
			if mode == "bank" && tc.stage == "C9:WON" {
				e.Exec(t, `insert into app.crm_extras(entity_type_id,item_id,key,value,updated_by) values(2,$1,'fee','{"deferred":true}','Test') on conflict(entity_type_id,item_id,key) do update set value=excluded.value`, deal)
			}
			et, item := 2, deal
			switch tc.stage {
			case "C7:WON":
				et = 1046
				item = add(et, map[string]any{"categoryId": 31, "contactId": contact, "stageId": "DT1046_31:PREPARATION", "UF_CRM_11_1792017834774": "2605", "UF_CRM_11_1792015589588": tc.option})
			case "C5:WON":
				et = 1042
				item = add(et, map[string]any{"categoryId": 21, "parentId2": deal, "contactId": contact, "stageId": "DT1042_21:PREPARATION", "UF_CRM_9_1789671498060": tc.option})
			}
			t.Cleanup(func() {
				e.Exec(t, `update app.students set bitrix_contact_id=null, bitrix_deal_id=null where account_id=$1`, s)
			})
			e.Exec(t, `update app.students set bitrix_contact_id=$1,bitrix_deal_id=$2 where account_id=$3`, contact, deal, s)
			if tc.cat == 3 {
				// The academy is the secondary program. Only its consultant should receive the settlement.
				e.Exec(t, `update app.students set group_id='higher',bitrix_deal_id=$2 where account_id=$1`, s, contact)
				e.Exec(t, `update app.student_programs set bitrix_deal_id=$2 where student_id=$1 and group_id='academy'`, s, deal)
				e.Exec(t, `insert into app.student_programs(student_id,group_id,bitrix_deal_id) values($1,'higher',$2)`, s, contact)
				e.Exec(t, `insert into app.conversations(student_id,program,consultant_id) values ($1,'academy',$2),($1,'higher',$2)`, s, admin.id)
				course, class := uuid.NewString(), uuid.NewString()
				e.Exec(t, `insert into app.courses(id,level_code,title,description,mode,active) values($1,$2,'test','test','hybrid',true)`, course, "J"+course[:6])
				e.Exec(t, `insert into app.course_classes(id,course_id,name,seats,status,schedule) values($1,$2,'Test',10,'open','{}')`, class, course)
				e.Exec(t, `update app.students set eligible_course_id=$1 where account_id=$2`, course, s)
				e.Exec(t, `insert into app.enrollments(student_id,class_id,status,contract_signed_at) values($1,$2,'pending',now())`, s, class)
			}
			if tc.cat == 3 {
				res := e.Do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/2/%d/stage", deal), admin.tok, map[string]any{"stageId": tc.stage})
				if res.Code != 200 {
					t.Fatal(res.Code, res.Body.String())
				}
				var total int
				if err := e.Pool.QueryRow(ctx, `select amount from app.qpay_invoices where student_id=$1`, s).Scan(&total); err != nil || total != tc.amount {
					t.Fatalf("training send: %d %v", total, err)
				}
			}
			if mode == "bank" && tc.charge {
				res := e.Do(t, "POST", fmt.Sprintf("/admin/v1/crm/test/fill/%d/%d", et, item), admin.tok, map[string]any{"stageId": tc.next})
				var fill struct {
					Values  map[string]any
					Skipped []string
				}
				if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &fill) != nil {
					t.Fatal(res.Body.String())
				}
				for _, code := range fill.Skipped {
					fill.Values[code] = "1"
				}
				for _, key := range []string{"UF_CRM_1789181770267", "UF_CRM_11_1792015603677", "UF_CRM_9_1790883872247"} {
					delete(fill.Values, key)
				}
				if err := e.Deps.Bitrix.Call(ctx, "crm.item.update", map[string]any{"entityTypeId": et, "id": item, "fields": fill.Values}, nil); err != nil {
					t.Fatal(err)
				}
			}
			tok := e.Token(t, s)
			var list struct {
				Invoices []struct {
					ID     string
					Amount int
				}
			}
			for range 2 {
				res := e.Do(t, "POST", "/v1/payments/refresh?summary=1", tok, nil)
				if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &list) != nil {
					t.Fatalf("refresh %d %s", res.Code, res.Body.String())
				}
			}
			var notices int
			if err := e.Pool.QueryRow(ctx, `select count(*) from app.notifications where account_id=$1 and data->>'route'='/payments'`, s).Scan(&notices); err != nil || notices != len(list.Invoices) {
				t.Fatalf("notifications %d invoices %d: %v", notices, len(list.Invoices), err)
			}
			if !tc.charge {
				if len(list.Invoices) != 0 {
					t.Fatal("unexpected charge")
				}
				return
			}
			if len(list.Invoices) != 1 || list.Invoices[0].Amount != tc.amount {
				t.Fatalf("invoices %+v", list)
			}
			id := list.Invoices[0].ID
			if mode == "bank" && tc.cat == 5 && tc.stage == "C5:WON" {
				kr := seed(t, e, auth.RoleConsultant, "accountant", "acc_kr")
				// A scholarship replaces the standard agency fee after issuance.
				if err := e.Deps.Bitrix.Call(ctx, "crm.item.update", map[string]any{"entityTypeId": et, "id": item, "fields": map[string]any{"UF_CRM_9_1789671498060": "", "UF_CRM_9_1787908663068": "1705"}}, nil); err != nil {
					t.Fatal(err)
				}
				oldReceipt := map[string]any{"transaction": s, "paidOn": time.Now().In(time.FixedZone("mn", 8*3600)).Format(time.DateOnly), "amount": tc.amount}
				call(t, e, admin, "POST", "/qpay/"+id+"/bank", oldReceipt, 409)
				tc.amount = 1150000
				path := "/qpay/" + id + "/reissue"
				call(t, e, kr, "POST", path, nil, 403)
				call(t, e, admin, "POST", path, nil, 200)
				call(t, e, admin, "POST", path, nil, 404)
				for range 2 {
					res := e.Do(t, "POST", "/v1/payments/refresh", tok, nil)
					if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &list) != nil || len(list.Invoices) != 1 || list.Invoices[0].ID == id || list.Invoices[0].Amount != tc.amount {
						t.Fatal(res.Code, res.Body.String())
					}
				}
				call(t, e, admin, "POST", "/qpay/"+id+"/bank", oldReceipt, 404)
				// Retired notices are suppressed. Only the replacement gets a fresh week.
				for _, invoice := range []string{id, list.Invoices[0].ID} {
					e.Exec(t, `update app.qpay_invoices set created_at=now()-interval '169 hours' where id=$1`, invoice)
					e.Exec(t, `update app.jobs set run_at='1998-01-01' where kind='finance.invoice.remind' and payload=to_jsonb($1::text)`, invoice)
					if ok, err := e.Deps.Jobs.RunOnce(ctx); !ok || err != nil {
						t.Fatal(ok, err)
					}
					var n int
					if err := e.Pool.QueryRow(ctx, `select count(*) from app.notifications where data->>'invoiceId'=$1 and data->>'event'='invoice.week'`, invoice).Scan(&n); err != nil || (invoice == id && n != 0) || (invoice != id && n != 1) {
						t.Fatal("reissue reminder", n, err)
					}
				}
				id = list.Invoices[0].ID
			}
			if mode == "mock" && tc.cat == 7 && tc.stage == "C7:EXECUTING" {
				for _, method := range []string{"bank", "qpay"} {
					res := e.Do(t, "POST", "/v1/payments/"+id+"/method", tok, map[string]string{"method": method})
					if res.Code != 200 {
						t.Fatal(res.Code, res.Body.String())
					}
					if method == "bank" && e.Do(t, "POST", "/v1/payments/"+id+"/simulate", tok, nil).Code != 404 {
						t.Fatal("QR still active")
					}
				}
			}
			if mode == "mock" && et == 1046 {
				// A previously displayed QR cannot settle if the visa decision has changed.
				for _, result := range []int{2607, 2605} {
					if err := e.Deps.Bitrix.Call(ctx, "crm.item.update", map[string]any{"entityTypeId": et, "id": item, "fields": map[string]any{"UF_CRM_11_1792017834774": result}}, nil); err != nil {
						t.Fatal(err)
					}
					if result == 2607 {
						res := e.Do(t, "POST", "/v1/payments/"+id+"/simulate", tok, nil)
						if res.Code != 409 {
							t.Fatal("stale visa", res.Code)
						}
					}
				}
			}
			if tc.cat == 9 {
				if e.Do(t, "POST", "/v1/payments/"+id+"/simulate", tok, nil).Code != 404 {
					t.Fatal("Seoul accepted automatic payment")
				}
				if e.Do(t, "POST", "/v1/payments/"+id+"/method", tok, map[string]string{"method": "qpay"}).Code != 404 {
					t.Fatal("Seoul allowed switching to QPay")
				}
				kr := seed(t, e, auth.RoleConsultant, "accountant", "acc_kr")
				mn := seed(t, e, auth.RoleConsultant, "accountant", "acc_mn")
				receipt := map[string]any{"transaction": s, "amount": tc.amount, "paidOn": time.Now().UTC().Add(9 * time.Hour).Format(time.DateOnly)}
				call(t, e, mn, "POST", "/qpay/"+id+"/bank", receipt, 403)
				call(t, e, kr, "POST", "/qpay/"+id+"/bank", receipt, 200)
			} else if mode == "bank" {
				if e.Do(t, "POST", "/v1/payments/"+id+"/simulate", tok, nil).Code != 404 {
					t.Fatal("simulated bank payment")
				}
				receipt := map[string]any{"transaction": s, "amount": tc.amount, "paidOn": time.Now().UTC().Add(8 * time.Hour).Format(time.DateOnly)}
				mn := seed(t, e, auth.RoleConsultant, "accountant", "acc_mn")
				for range 2 {
					call(t, e, mn, "POST", "/qpay/"+id+"/bank", receipt, 200)
				}
			} else {
				if tc.cat == 3 {
					// A bank deposit can arrive even though the student left QPay selected.
					receipt := map[string]any{"transaction": s, "amount": tc.amount, "paidOn": time.Now().In(time.FixedZone("mn", 8*3600)).Format(time.DateOnly)}
					call(t, e, admin, "POST", "/qpay/"+id+"/bank", receipt, 200)
					call(t, e, admin, "POST", "/qpay/"+id+"/bank", receipt, 200)
				}
				for range 2 {
					res := e.Do(t, "POST", "/v1/payments/"+id+"/simulate", tok, nil)
					if res.Code != 200 {
						t.Fatal(res.Code, res.Body.String())
					}
				}
			}
			if mode == "bank" {
				e.Exec(t, `update app.jobs set failed_at=now() where kind='finance.bank.advance' and payload=to_jsonb($1::text)`, id)
				for range 2 {
					call(t, e, admin, "POST", "/qpay/"+id+"/retry", nil, 200)
				}
				var n int
				if err := e.Pool.QueryRow(ctx, `select count(*) from app.jobs where kind='finance.bank.advance' and failed_at is null and payload=to_jsonb($1::text)`, id).Scan(&n); err != nil || n != 1 {
					t.Fatal(n, err)
				}
			}
			e.Exec(t, `update app.jobs set run_at='2000-01-01' where kind in ('finance.demo.advance','finance.bank.advance') and payload=to_jsonb($1::text)`, id)
			if ok, err := e.Deps.Jobs.RunOnce(ctx); !ok || err != nil {
				t.Fatal(err)
			}
			if mode == "bank" {
				if tc.stage == "C9:WON" {
					var notified bool
					if err := e.Pool.QueryRow(ctx, `select exists(select 1 from app.jobs where kind='crm.email' and payload->>'key'='deal-415-0' and payload->>'dealId'=$1)`, fmt.Sprint(deal)).Scan(&notified); err != nil || !notified {
						t.Fatal("deferred payment email missing", err)
					}
				}
				var done bool
				if err := e.Pool.QueryRow(ctx, `select progressed_at is not null from app.qpay_invoices where id=$1`, id).Scan(&done); err != nil || !done {
					t.Fatal("CRM advance did not complete", err)
				}
			}
			if tc.cat != 3 {
				var method, branch, currency string
				var amount int64
				if err := e.Pool.QueryRow(ctx, `select p.method,p.branch,p.currency,p.amount::bigint from app.fin_payments p join app.qpay_invoices i on i.ledger_id=p.id where i.id=$1`, id).Scan(&method, &branch, &currency, &amount); err != nil {
					t.Fatal(err)
				}
				wantMethod, wantBranch := "qpay", "mn"
				if mode == "bank" {
					wantMethod = "bank"
				}
				if tc.cat == 9 {
					wantBranch, wantMethod = "kr", "bank"
				}
				if method != wantMethod || branch != wantBranch || currency != tc.currency || amount != int64(tc.amount) {
					t.Fatal(method, branch, currency, amount)
				}
			}
			if tc.cat == 3 {
				var programs []string
				if err := e.Pool.QueryRow(ctx, `select array_agg(c.program) from app.notifications n join app.conversations c on c.id::text=n.data->>'conversationId' where n.account_id=$1 and n.data->>'invoiceId'=$2`, admin.id, id).Scan(&programs); err != nil || len(programs) != 1 || programs[0] != "academy" {
					t.Fatal(programs, err)
				}
			}
			var out struct{ Item map[string]any }
			if err := e.Deps.Bitrix.Call(ctx, "crm.item.get", map[string]any{"entityTypeId": et, "id": item}, &out); err != nil {
				t.Fatal(err)
			}
			if tc.cat == 9 && out.Item["UF_CRM_1789181770267"] == nil {
				t.Fatal("missing KR fee date")
			}
			if et == 1046 && out.Item["UF_CRM_11_1792015603677"] == nil {
				t.Fatal("missing agency paid date")
			}
			if et == 1042 && fmt.Sprint(out.Item["UF_CRM_9_1790883872247"]) != "2147" {
				t.Fatal("missing agency confirmation")
			}
			if fmt.Sprint(out.Item["stageId"]) != tc.next {
				t.Fatal(out.Item["stageId"])
			}
		})
	}
}

// Simultaneous refreshes used to pin the pool while the CRM mirror needed
// a second connection. Bound each request so regressions fail instead of hanging.
func TestMirrorRefreshBurst(t *testing.T) {
	e := testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) {
		c.CRMMirror = true
		c.QPay.Mode = "bank"
		c.QPay.Transfer = &config.Transfer{Bank: "test", Account: "demo", Beneficiary: "test"}
	})
	id, _ := e.SeedStudent(t, "Mirror", "Burst")
	contact := int64(uuid.New().ID()) + 9000000000
	var added struct{ Item struct{ ID int64 } }
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.add", map[string]any{"entityTypeId": 2, "fields": map[string]any{"title": "[ТЕСТ] Mirror", "contactId": contact, "stageId": "C7:EXECUTING", "categoryId": 7, "opportunity": 385000, "currencyId": "MNT", "UF_CRM_1789377157591": "1839"}}, &added); err != nil {
		t.Fatal(err)
	}
	e.Exec(t, `update app.students set bitrix_contact_id=$2,bitrix_deal_id=$3 where account_id=$1`, id, contact, added.Item.ID)
	tok := e.Token(t, id)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	results := make(chan int, 60)
	for range cap(results) {
		go func() {
			r := httptest.NewRequestWithContext(ctx, "POST", "/v1/payments/refresh?summary=1", nil)
			r.Header.Set("Authorization", "Bearer "+tok)
			w := httptest.NewRecorder()
			e.Router.ServeHTTP(w, r)
			results <- w.Code
		}()
	}
	for range cap(results) {
		if status := <-results; status != 200 {
			t.Errorf("refresh returned %d", status)
		}
	}
	var count int
	if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.qpay_invoices where student_id=$1`, id).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}
