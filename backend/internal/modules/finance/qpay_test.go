package finance_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func TestQPay(t *testing.T) {
	e := testutil.Open(t, func(c *config.Config) { c.QPay.Mode = "mock" })
	staffMN := seed(t, e, auth.RoleConsultant, "accountant", "acc_mn")
	staffKR := seed(t, e, auth.RoleConsultant, "accountant", "acc_kr")
	student, email := e.SeedStudent(t, "Test", "One")
	other, _ := e.SeedStudent(t, "Test", "Two")
	tok := e.Token(t, student)
	ref := "TEST-" + student
	in := map[string]any{"email": email, "amount": 5000, "description": "Training", "reference": ref}
	call(t, e, staffKR, "POST", "/qpay", in, 403)
	id := call(t, e, staffMN, "POST", "/qpay", in, 201)["id"].(string)
	call(t, e, staffMN, "POST", "/qpay", in, 409)
	path := "/v1/payments/" + id + "/simulate"
	if got := e.Do(t, "POST", path, e.Token(t, other), nil); got.Code != 404 {
		t.Fatal(got.Code)
	}
	if got := e.Do(t, "GET", "/v1/payments", e.Token(t, other), nil); strings.Contains(got.Body.String(), id) {
		t.Fatal("cross student invoice")
	}
	if got := e.Do(t, "GET", "/webhooks/qpay/"+id+"?payment_id=untrusted", "", nil); got.Code != 404 {
		t.Fatal(got.Code)
	}
	if got := e.Do(t, "POST", "/webhooks/qpay/"+id, "", map[string]string{"status": "PAID"}); got.Code != 404 {
		t.Fatal(got.Code)
	}
	var count int
	check := func(want int) {
		if err := e.Pool.QueryRow(context.Background(), `select count(*) from app.fin_payments where note=$1 and method='qpay' and currency='MNT' and direction='in' and amount=5000`, strings.ToUpper(ref)).Scan(&count); err != nil || count != want {
			t.Fatal(err, count)
		}
	}
	check(0)
	responses := make(chan *httptest.ResponseRecorder, 4)
	for range cap(responses) {
		go func() { responses <- e.Do(t, "POST", path, tok, nil) }()
	}
	for range cap(responses) {
		got := <-responses
		if got.Code != http.StatusOK {
			t.Fatalf("%d %s", got.Code, got.Body.String())
		}
	}
	check(1)
	var out struct {
		Invoices []struct {
			PaidAt    *string
			PaymentID string
		}
	}
	got := e.Do(t, "GET", "/v1/payments", tok, nil)
	if err := json.Unmarshal(got.Body.Bytes(), &out); err != nil || len(out.Invoices) != 1 || out.Invoices[0].PaidAt == nil || out.Invoices[0].PaymentID == "" {
		t.Fatal(got.Body.String())
	}
	if strings.Contains(got.Body.String(), "ledgerId") || !strings.Contains(got.Body.String(), "DEMO-") {
		t.Fatal("invalid student receipt")
	}
	var notices int
	if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.notifications where account_id=$1 and data->>'invoiceId'=$2`, student, id).Scan(&notices); err != nil || notices != 1 {
		t.Fatal(err, notices)
	}
	cash := call(t, e, staffMN, "GET", "/payments?branch=mn", nil, 200)
	rows, err := json.Marshal(cash["rows"])
	if err != nil || !strings.Contains(string(rows), strings.ToUpper(ref)) {
		t.Fatal("cash report missing invoice", string(rows))
	}
	call(t, e, staffMN, "POST", "/payments", map[string]any{"branch": "mn", "direction": "in", "kind": "fee", "amount": 5000, "currency": "MNT", "reference": ref, "paidOn": time.Now().Format(time.DateOnly)}, 409)
	register := call(t, e, staffMN, "GET", "/qpay", nil, 200)
	if register["mode"] != "mock" {
		t.Fatal("wrong mode")
	}
}

// Exercise the real Merchant V2 request/response path without contacting QPay.
type testMerchant func(*http.Request) (*http.Response, error)

func (f testMerchant) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMerchantCallback(t *testing.T) {
	e := testutil.Open(t, func(c *config.Config) {
		c.QPay = config.QPay{Mode: "sandbox", ClientID: "client", Secret: "secret", Code: "TEST", CallbackOrigin: "https://example.test"}
	})
	admin := seed(t, e, auth.RoleAdmin, "admin")
	student, email := e.SeedStudent(t, "Merchant", "Test")
	var callback string
	var checks int
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = testMerchant(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "merchant-sandbox.qpay.mn" || r.Method != "POST" {
			t.Fatal("unexpected destination")
		}
		if r.URL.Path != "/v2/auth/token" && r.Header.Get("Authorization") != "Bearer test" {
			t.Fatal("missing authorization")
		}
		out := httptest.NewRecorder()
		switch r.URL.Path {
		case "/v2/auth/token":
			user, pass, ok := r.BasicAuth()
			if !ok || user != "client" || pass != "secret" {
				t.Fatal("invalid basic auth")
			}
			out.WriteString(`{"access_token":"test"}`)
		case "/v2/invoice":
			var in map[string]any
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in["amount"] != float64(8900) || in["invoice_code"] != "TEST" {
				t.Fatal("bad invoice")
			}
			callback = strings.TrimPrefix(in["callback_url"].(string), "https://example.test")
			fmt.Fprintf(out, `{"invoice_id":%q,"qr_image":"YWJj","urls":[{"name":"Test bank","link":"testbank://pay/1"},{"name":"invalid","link":"javascript:alert(1)"}]}`, student)
		case "/v2/payment/check":
			var in map[string]any
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in["object_type"] != "INVOICE" || in["object_id"] != student {
				t.Fatal("wrong invoice")
			}
			checks++
			if checks == 1 {
				out.WriteString(`{"count":0,"rows":[]}`)
				break
			}
			row := map[string]any{"payment_status": "PAID", "payment_amount": "8900.00", "payment_currency": "MNT", "payment_id": time.Now().UnixNano(), "payment_date": "2026-12-19T20:00:00Z", "object_id": student}
			switch checks {
			case 2:
				row["payment_amount"] = "8900.01"
			case 3:
				row["payment_currency"] = "USD"
			case 4:
				row["payment_status"] = "FAILED"
			case 5:
				row["object_id"] = "different"
			}
			if err := json.NewEncoder(out).Encode(map[string]any{"count": 1, "rows": []any{row}}); err != nil {
				t.Fatal(err)
			}
		default:
			t.Fatal("unexpected provider route")
		}
		return out.Result(), nil
	})
	id := call(t, e, admin, "POST", "/qpay", map[string]any{"email": email, "amount": 8900, "description": "Course", "reference": student}, 201)["id"].(string)
	tok := e.Token(t, student)
	if got := e.Do(t, "POST", "/v1/payments/"+id+"/simulate", tok, nil); got.Code != 404 {
		t.Fatal("sandbox simulation")
	}
	got := e.Do(t, "GET", "/v1/payments", tok, nil)
	if !strings.Contains(got.Body.String(), "testbank://") || strings.Contains(got.Body.String(), "javascript:") || strings.Contains(got.Body.String(), callback) {
		t.Fatal("incorrect checkout")
	}
	// Existing provider activity blocks manual matching before the callback arrives.
	bank := map[string]any{"transaction": student, "amount": 8900, "paidOn": time.Now().UTC().Add(8 * time.Hour).Format(time.DateOnly)}
	checks = 5
	call(t, e, admin, "POST", "/qpay/"+id+"/bank", bank, 409)
	checks = 0
	for _, want := range []int{502, 502, 502, 502, 502, 200, 200} {
		got = e.Do(t, "POST", callback, "", map[string]string{"payment_status": "PAID"})
		if got.Code != want {
			t.Fatalf("check %d: %d want %d", checks, got.Code, want)
		}
	}
	call(t, e, admin, "POST", "/qpay/"+id+"/bank", bank, 409)
	if checks != 6 {
		t.Fatal("duplicate callback reached provider")
	}
	var n int
	if err := e.Pool.QueryRow(context.Background(), `select count(*) from app.qpay_invoices q join app.fin_payments p on q.ledger_id=p.id where q.id=$1 and p.amount=8900 and p.paid_on='2026-12-20'`, id).Scan(&n); err != nil || n != 1 {
		t.Fatal(err, n)
	}
}

func TestQRCheckout(t *testing.T) {
	e := testutil.Open(t, func(c *config.Config) { c.QPay = config.QPay{Mode: "mock", MockAddr: "127.0.0.1:55811"} })
	staff := seed(t, e, auth.RoleAdmin, "admin")
	student, email := e.SeedStudent(t, "QR", "Demo")
	id := call(t, e, staff, "POST", "/qpay", map[string]any{"email": email, "amount": 150000, "description": "QR", "reference": student}, 201)["id"].(string)
	var key string
	if err := e.Pool.QueryRow(t.Context(), "select callback_key::text from app.qpay_invoices where id=$1", id).Scan(&key); err != nil {
		t.Fatal(err)
	}
	tok := e.Token(t, student)
	list := func() string { return e.Do(t, "GET", "/v1/payments", tok, nil).Body.String() }
	if s := list(); !strings.Contains(s, "iVBOR") || strings.Contains(s, key) {
		t.Fatal("missing QR or plaintext key")
	}
	handler := e.App.Finance.MockCheckout()
	request := func(method, body string) string {
		r := httptest.NewRequest(method, "/pay/"+key, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w.Body.String()
	}
	if !strings.Contains(request("GET", ""), "150000") || !strings.Contains(list(), "iVBOR") {
		t.Fatal("scan should only show checkout")
	}
	if !strings.Contains(request("POST", "confirm=yes"), "Төлсөн") || strings.Contains(list(), "iVBOR") {
		t.Fatal("payment did not clear QR")
	}
	if !strings.Contains(request("POST", "confirm=yes"), "Төлсөн") {
		t.Fatal("duplicate submission")
	}
}

func TestBankReceipt(t *testing.T) {
	for _, mode := range []string{"mock", "bank"} {
		t.Run(mode, func(t *testing.T) { testBankReceipt(t, mode) })
	}
}
func testBankReceipt(t *testing.T, mode string) {

	e := testutil.Open(t, func(c *config.Config) {
		c.QPay.Mode = mode
		c.QPay.Transfer = &config.Transfer{Bank: "Demo", Beneficiary: "Demo", Account: "DEMO-ONLY"}
	})
	mn := seed(t, e, auth.RoleConsultant, "accountant", "acc_mn")
	kr := seed(t, e, auth.RoleConsultant, "accountant", "acc_kr")
	student, email := e.SeedStudent(t, "Bank", "Test")
	in := map[string]any{"email": email, "amount": 5000, "description": "Training", "reference": student, "method": "bank"}
	if mode == "bank" {
		in["method"] = "qpay"
		call(t, e, mn, "POST", "/qpay", in, 400)
		in["method"] = "bank"
	}
	id := call(t, e, mn, "POST", "/qpay", in, 201)["id"].(string)
	tok := e.Token(t, student)
	res := e.Do(t, "GET", "/v1/payments", tok, nil)
	if !strings.Contains(res.Body.String(), "DEMO-ONLY") || strings.Contains(res.Body.String(), `"qr"`) {
		t.Fatal("invalid transfer instructions")
	}
	if e.Do(t, "POST", "/v1/payments/"+id+"/simulate", tok, nil).Code != 404 {
		t.Fatal("student settlement")
	}
	path := "/qpay/" + id + "/bank"
	receipt := map[string]any{"transaction": student, "amount": 1, "paidOn": time.Now().UTC().Add(8 * time.Hour).Format(time.DateOnly)}
	call(t, e, kr, "POST", path, receipt, 403)
	call(t, e, mn, "POST", path, receipt, 400)
	receipt["amount"] = 5000
	call(t, e, mn, "POST", path, receipt, 200)
	call(t, e, mn, "POST", path, receipt, 200)
	in["reference"] = "B-" + student
	second := call(t, e, mn, "POST", "/qpay", in, 201)["id"].(string)
	call(t, e, mn, "POST", "/qpay/"+second+"/bank", receipt, 409)
	var n int
	if err := e.Pool.QueryRow(context.Background(), `select count(*) from app.fin_payments where method='bank' and reference=$1`, "bank-"+strings.ToUpper(student)).Scan(&n); err != nil || n != 1 {
		t.Fatal(err, n)
	}
	var ledger int64
	if err := e.Pool.QueryRow(t.Context(), `select ledger_id from app.qpay_invoices where id=$1`, id).Scan(&ledger); err != nil {
		t.Fatal(err)
	}
	other := seed(t, e, auth.RoleConsultant, "accountant", "acc_mn")
	call(t, e, other, "POST", fmt.Sprintf("/payments/%d/void", ledger), map[string]string{"reason": "Wrong invoice"}, 200)
	call(t, e, mn, "POST", "/qpay/"+second+"/bank", receipt, 200)
	if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.fin_payments where reference=$1 and voided_at is null`, "bank-"+strings.ToUpper(student)).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestMockReconciliation(t *testing.T) {
	e := testutil.Open(t, func(c *config.Config) {
		c.QPay.Mode = "mock"
		c.QPay.Transfer = &config.Transfer{Bank: "Demo", Beneficiary: "Demo", Account: "TEST"}
	})
	clean(t, e)
	mn := seed(t, e, auth.RoleConsultant, "accountant", "acc_mn")
	kr := seed(t, e, auth.RoleConsultant, "accountant", "acc_kr")
	director := seed(t, e, auth.RoleConsultant, "manager", "mgmt")
	second := seed(t, e, auth.RoleConsultant, "accountant", "acc_mn")
	student, email := e.SeedStudent(t, "Late", "Payment")
	id := call(t, e, mn, "POST", "/qpay", map[string]any{"email": email, "amount": 30000, "reference": student, "description": "Fee", "method": "bank"}, 201)["id"].(string)
	e.Exec(t, `update app.qpay_invoices set created_at='2025-08-01' where id=$1`, id)
	e.Exec(t, `insert into app.fin_month_closes(branch,month) values('mn','2025-08-01')`)
	list := func(who staff) string {
		b, err := json.Marshal(call(t, e, who, "GET", "/qpay", nil, 200)["invoices"])
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if strings.Contains(list(kr), id) || !strings.Contains(list(director), id) || !strings.Contains(list(mn), `"overdue":true`) {
		t.Fatal("wrong invoice visibility or deadline")
	}
	path := "/qpay/" + id + "/bank"
	receipt := map[string]any{"transaction": student, "paidOn": "2025-08-22", "amount": 30000}
	call(t, e, director, "POST", path, receipt, 403)
	call(t, e, mn, "POST", path, receipt, 200)
	if !strings.Contains(list(mn), `"bookedOn":"2025-09-01"`) {
		t.Fatal("closed month changed")
	}
	var ledger int64
	if err := e.Pool.QueryRow(t.Context(), `select ledger_id from app.qpay_invoices where id=$1`, id).Scan(&ledger); err != nil {
		t.Fatal(err)
	}
	call(t, e, second, "POST", fmt.Sprintf("/payments/%d/void", ledger), map[string]string{"reason": "Test correction"}, 200)
	if !strings.Contains(list(mn), `"voided":true`) || strings.Contains(list(mn), "mockReceipt") {
		t.Fatal("cash void not reflected")
	}
	call(t, e, mn, "POST", path, receipt, 200)
	var count int
	if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.fin_payments where voided_at is null`).Scan(&count); err != nil || count != 0 {
		t.Fatal(err, count)
	}
}

func TestWeekReminder(t *testing.T) {
	ctx := context.Background()
	e := testutil.Open(t, func(c *config.Config) {
		c.QPay.Mode = "mock"
		c.QPay.Transfer = &config.Transfer{Bank: "Demo", Beneficiary: "Demo", Account: "DEMO-ONLY"}
	})
	staff := seed(t, e, auth.RoleConsultant, "accountant", "acc_mn")
	student, email := e.SeedStudent(t, "Week", "Test")
	for _, method := range []string{"bank", "qpay"} {
		id := call(t, e, staff, "POST", "/qpay", map[string]any{"email": email, "amount": 5000, "description": "Fee", "reference": method + student, "method": method}, 201)["id"].(string)
		var n int
		if err := e.Pool.QueryRow(ctx, `select count(*) from app.jobs j join app.qpay_invoices i on j.payload=to_jsonb(i.id::text)
 where i.id=$1 and j.kind='finance.invoice.remind' and j.run_at=i.created_at+interval '168 hours'`, id).Scan(&n); err != nil || n != 1 {
			t.Fatal("schedule", n, err)
		}
		run := func(want int) {
			t.Helper()
			e.Exec(t, `update app.jobs set run_at='2000-01-01',done_at=null where kind='finance.invoice.remind' and payload=to_jsonb($1::text)`, id)
			if ok, err := e.Deps.Jobs.RunOnce(ctx); !ok || err != nil {
				t.Fatal(ok, err)
			}
			if err := e.Pool.QueryRow(ctx, `select count(*) from app.notifications n join app.jobs j on j.kind='push.send' and j.payload->>'notificationId'=n.id::text
 where n.account_id=$1 and n.data->>'invoiceId'=$2 and n.data->>'event'='invoice.week' and n.data->>'route'='/payments'`, student, id).Scan(&n); err != nil || n != want {
				t.Fatal("reminders", n, want, err)
			}
		}
		run(0)
		if method == "qpay" {
			if r := e.Do(t, "POST", "/v1/payments/"+id+"/simulate", e.Token(t, student), nil); r.Code != 200 {
				t.Fatal(r.Code)
			}
		}
		e.Exec(t, `update app.qpay_invoices set created_at=now()-interval '168 hours' where id=$1`, id)
		if method == "bank" {
			for _, mode := range []string{"off", "bank"} {
				e.Deps.Config.QPay.Mode = mode
				run(0)
			}
			e.Deps.Config.QPay.Mode = "mock"
			e.Exec(t, `update app.accounts set deleted_at=now() where id=$1`, student)
			run(0)
			e.Exec(t, `update app.accounts set deleted_at=null where id=$1`, student)
			run(1)
			run(1)
			// A bank receipt can clear while a push is waiting for its worker.
			e.Exec(t, `insert into app.devices(token,account_id,platform) values($1,$2,'ios')`, "test-"+student, student)
			call(t, e, staff, "POST", "/qpay/"+id+"/bank", map[string]any{"transaction": student, "amount": 5000, "paidOn": time.Now().UTC().Add(8 * time.Hour).Format(time.DateOnly)}, 200)
			e.Exec(t, `update app.jobs j set run_at='1999-01-01' from app.notifications n where j.kind='push.send' and j.payload->>'notificationId'=n.id::text and n.data->>'invoiceId'=$1 and n.data->>'event'='invoice.week'`, id)
			if ok, err := e.Deps.Jobs.RunOnce(ctx); !ok || err != nil {
				t.Fatal(ok, err)
			}
			var status string
			if err := e.Pool.QueryRow(ctx, `select push_status from app.notifications where data->>'invoiceId'=$1 and data->>'event'='invoice.week'`, id).Scan(&status); err != nil || status != "skipped" {
				t.Fatal("late push", status, err)
			}
		} else {
			run(0)
		}
	}
}

func TestPaymentRacingWeekReminder(t *testing.T) {
	e := testutil.Open(t, func(c *config.Config) { c.QPay.Mode = "mock" })
	staff := seed(t, e, auth.RoleConsultant, "accountant", "acc_mn")
	student, email := e.SeedStudent(t, "Payment", "Race")
	token := e.Token(t, student)
	id := call(t, e, staff, "POST", "/qpay", map[string]any{"email": email, "amount": 5000, "description": "Fee", "reference": student}, 201)["id"].(string)
	e.Exec(t, `update app.qpay_invoices set created_at=now()-interval '8 days' where id=$1`, id)
	// Duplicate delivery can overlap the student's settlement.
	e.Exec(t, `update app.jobs set run_at='1997-01-01' where kind='finance.invoice.remind' and payload=to_jsonb($1::text)`, id)
	e.Exec(t, `insert into app.jobs(kind,payload,run_at) values('finance.invoice.remind',to_jsonb($1::text),'1997-01-01')`, id)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	start := make(chan struct{})
	result := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			ok, err := e.Deps.Jobs.RunOnce(ctx)
			if !ok && err == nil {
				err = fmt.Errorf("reminder worker idle")
			}
			result <- err
		}()
	}
	close(start)
	r := e.Do(t, "POST", "/v1/payments/"+id+"/simulate", token, nil)
	for range 2 {
		if err := <-result; err != nil {
			t.Error(err)
		}
	}
	if r.Code != 200 {
		t.Fatal(r.Code)
	}
	var paid bool
	var reminders int
	if err := e.Pool.QueryRow(ctx, `select i.paid_at is not null and i.ledger_id is not null,
 (select count(*) from app.notifications where account_id=i.student_id and data->>'event'='invoice.week' and data->>'invoiceId'=i.id::text)
 from app.qpay_invoices i where i.id=$1`, id).Scan(&paid, &reminders); err != nil || !paid || reminders > 1 {
		t.Fatal(paid, reminders, err)
	}
}
