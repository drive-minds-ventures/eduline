package crm_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/workday"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// D2 Mongolia: the fee is due 3 working days after the school's yes (contract 2.3), not after the visa.
func TestMongoliaAgencyFeeAfterAdmission(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo())}
	student, tok, item := e.payStudent(t, 1046, 25, "DT1046_25:UC_1NFBPZ", map[string]any{"UF_CRM_11_1792015589588": 2585, "UF_CRM_11_1792015603677": ""})
	receipt := fmt.Sprintf("1046:%d:RECEIPT", item)
	// Paid on the student's other school: they pay once.
	var all struct{ Items []map[string]any }
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.list", map[string]any{"entityTypeId": 1046, "useOriginalUfNames": "Y"}, &all); err != nil {
		t.Fatal(err)
	}
	if decode[applicationsOut](t, e.do(t, "GET", "/v1/applications", tok, nil), 200).payment(receipt) != nil {
		t.Fatal("the demo's other record is paid: want nothing to pay")
	}
	for _, it := range all.Items {
		if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.update", map[string]any{"entityTypeId": 1046, "id": it["id"], "fields": map[string]any{"UF_CRM_11_1792015603677": ""}}, nil); err != nil {
			t.Fatal(err)
		}
	}
	// The copy of the record notes when the fee starts (migration 00107). The demo portal here has no copy.
	e.Exec(t, `delete from app.agency_fee_starts where entity_type_id = 1046 and item_id = $1`, item)
	e.Exec(t, `delete from app.crm_records where entity_type_id = 1046 and id = $1`, item)
	e.Exec(t, `insert into app.crm_records (entity_type_id, id, fields, updated_at) values (1046, $1, '{"stageId": "DT1046_25:UC_EP0QW9"}', now())`, item)
	e.Exec(t, `update app.crm_records set fields = '{"stageId": "DT1046_25:UC_1NFBPZ"}' where entity_type_id = 1046 and id = $1`, item)
	t.Cleanup(func() {
		e.Exec(t, `delete from app.crm_records where entity_type_id = 1046 and id = $1`, item)
		e.Exec(t, `delete from app.agency_fee_starts where entity_type_id = 1046 and item_id = $1`, item)
	})
	last := workday.Add(time.Now().In(time.FixedZone("", 8*3600)), 3).Format(time.DateOnly)
	p := decode[applicationsOut](t, e.do(t, "GET", "/v1/applications", tok, nil), 200).payment(receipt)
	if p == nil || p.Amount != 990000 || p.Deadline != last || p.AccountNumber == "" {
		t.Fatalf("want 990,000 by %s, got %+v", last, p)
	}
	// App builds up to 1.4 have no payment on this step: the key dates say it.
	if body := e.do(t, "GET", "/v1/key-dates", tok, nil).Body.String(); !strings.Contains(body, "Зуучлалын төлбөр төлөх (990,000₮)") || !strings.Contains(body, last) {
		t.Fatalf("key dates: %s", body)
	}

	// The last day to pay is a working day, so it is always told by then. Once the receipt is sent, nobody is reminded.
	lastDay, _ := time.ParseInLocation(time.DateOnly, last, time.FixedZone("", 8*3600))
	reminded := func() int {
		t.Helper()
		if _, err := e.App.CRM.SendReminders(t.Context(), lastDay.Add(11*time.Hour)); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.notifications where account_id = $1 and alert_kind = 'reminder' and body like '%Зуучлалын төлбөр%'`, student).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	e.Exec(t, `insert into app.student_documents (student_id, requirement, label, object_key, filename, status) values ($1, $2, 'r', gen_random_uuid()::text, 'r.pdf', 'uploaded')`, student, receipt)
	if n := reminded(); n != 0 {
		t.Fatalf("the receipt is with staff, still reminded %d times", n)
	}
	e.Exec(t, `delete from app.student_documents where student_id = $1`, student)
	if n := reminded(); n != 1 {
		t.Fatalf("without a receipt: %d reminders, want 1", n)
	}
}

func TestAgencyPrices(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo())}
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	_, _, manager := e.staff(t, auth.RoleConsultant, "manager", "d4mn")
	type row struct {
		OptionID, EntityTypeID int
		Name                   string
		Amount                 int64
	}
	read := func() map[int]row {
		out := map[int]row{}
		for _, r := range decode[[]row](t, e.do(t, "GET", "/admin/v1/crm/agency-prices", admin, nil), 200) {
			out[r.OptionID] = r
		}
		return out
	}
	before := read()
	if before[1709].Amount != 1150000 || before[1991].Amount != 1650000 || before[2585].Amount != 990000 {
		t.Fatalf("the owner's prices: %+v", before)
	}
	const path = "/admin/v1/crm/agency-prices/1713"
	if res := e.do(t, "PATCH", path, manager, map[string]any{"amount": 1}); res.Code != 403 {
		t.Fatalf("a manager: %d", res.Code)
	}
	if res := e.do(t, "PATCH", path, admin, map[string]any{"amount": -1}); res.Code != 400 {
		t.Fatalf("below zero: %d", res.Code)
	}
	t.Cleanup(func() {
		e.do(t, "PATCH", path, admin, map[string]any{"name": before[1713].Name, "amount": before[1713].Amount})
	})
	if res := e.do(t, "PATCH", path, admin, map[string]any{"name": "Академийн суралцагч - 825,000₮", "amount": 800000}); res.Code != 200 {
		t.Fatalf("an admin: %d %s", res.Code, res.Body)
	}
	if got := read()[1713]; got.Name != "Академийн суралцагч" || got.Amount != 800000 {
		t.Fatalf("got %+v", got)
	}
	// The list staff pick from says the same, with the normal price first.
	type portal struct {
		Fields map[string]map[string]struct{ Items []struct{ ID, Value string } }
	}
	items := decode[portal](t, e.do(t, "GET", "/admin/v1/crm/portal", admin, nil), 200).Fields["1042"]["UF_CRM_9_1787908663068"].Items
	if len(items) == 0 || items[0].ID != "1991" || items[0].Value != "Үндсэн - 1,650,000₮" {
		t.Fatalf("the normal price isn't first: %+v", items)
	}
	found := false
	for _, it := range items {
		found = found || it.ID == "1713" && it.Value == "Академийн суралцагч - 800,000₮"
	}
	if !found {
		t.Fatalf("the new name isn't in the list: %+v", items)
	}
}
