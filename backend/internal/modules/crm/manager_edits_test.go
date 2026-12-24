package crm_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

type passOut struct {
	Error struct {
		Code     string `json:"code"`
		Override bool   `json:"override"`
	} `json:"error"`
}

// A manager goes past a check with a written reason, and the history keeps it; nobody else can.
func TestManagerPassesACheckWithAReason(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	deal := e.find(t, admin, "entityTypeId=2&categoryId=7", func(r rowOut) bool { return r.AssignedByID != nil && r.StageID == "C7:NEW" })
	id, _, cons := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	e.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id = $1`, *deal.AssignedByID)
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, id, *deal.AssignedByID)
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d4mn") // another team's manager
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d", deal.ID)

	var target string
	for _, s := range e.pipeline(t, admin, 2, 7) {
		if s == deal.StageID {
			continue
		}
		if w := e.do(t, "POST", path+"/stage", boss, map[string]any{"stageId": s}); w.Code == http.StatusUnprocessableEntity {
			if !decode[passOut](t, w, 422).Error.Override {
				t.Fatalf("the manager isn't told they may go on: %s", w.Body)
			}
			target = s
			break
		} else if w.Code == 200 {
			t.Logf("%s needed nothing", s)
		}
	}
	if target == "" {
		t.Fatal("no stage in pipeline 7 needs fields in the demo data")
	}
	move := func(tok string, extra map[string]any) (int, string) {
		body := map[string]any{"stageId": target}
		for k, v := range extra {
			body[k] = v
		}
		w := e.do(t, "POST", path+"/stage", tok, body)
		return w.Code, w.Body.String()
	}
	if code, body := move(cons, map[string]any{"force": true, "reason": "please"}); code != 422 {
		t.Fatalf("a consultant went past it: %d %s", code, body)
	}
	if code, body := move(boss, map[string]any{"force": true}); code != 422 {
		t.Fatalf("no reason: %d %s", code, body)
	}
	if code, body := move(boss, map[string]any{"force": true, "reason": "test: paper contract"}); code != 200 {
		t.Fatalf("the manager was stopped: %d %s", code, body)
	}
	var logged bool
	if err := e.Pool.QueryRow(t.Context(), `select exists (select 1 from app.audit_log where target = $1 and data->>'reason' = 'test: paper contract' and data::text like '%OVERRIDE%')`,
		fmt.Sprintf("crm:2:%d", deal.ID)).Scan(&logged); err != nil || !logged {
		t.Fatalf("not in the history: %v", err)
	}
}

// The phone and e-mail are typed over like any other field, one number in place of the old one.
func TestPhoneAndEmailTyped(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d2kr")
	deal := e.find(t, admin, "entityTypeId=2&categoryId=7", func(r rowOut) bool { return r.ContactID != nil })
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d/contact", deal.ID)
	for name, fields := range map[string]map[string]any{"empty": {"PHONE": ""}, "not a number": {"PHONE": "later"}, "not an address": {"EMAIL": "x"}} {
		if w := e.do(t, "PATCH", path, boss, map[string]any{"fields": fields}); w.Code != 400 {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	decode[map[string]any](t, e.do(t, "PATCH", path, boss, map[string]any{"fields": map[string]any{"PHONE": "+97688000011", "EMAIL": "typed@example.com"}}), 200)
	type contact struct {
		Rows []struct {
			ID      int64
			Contact struct{ Phone, Email string }
		}
	}
	l := decode[contact](t, e.do(t, "GET", "/admin/v1/crm/records?entityTypeId=2&categoryId=7", admin, nil), 200)
	for _, r := range l.Rows {
		if r.ID == deal.ID && (r.Contact.Phone != "+97688000011" || r.Contact.Email != "typed@example.com") {
			t.Fatalf("after typing: %+v", r)
		}
	}
}

// The Seoul team's register: the next student code, a check per school, and the price list managers keep.
func TestSeoulRegister(t *testing.T) {
	e := open(t)
	_, _, staff := e.staff(t, auth.RoleConsultant, "staff", "d2kr")
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d2kr")
	clean := func() {
		e.Exec(t, `delete from app.crm_own_values`)
		e.Exec(t, `delete from app.crm_sheet_prices`)
		e.Exec(t, `delete from app.crm_sheet_rules`)
	}
	clean()
	t.Cleanup(clean)
	set := func(deal string, fields map[string]any) map[string]string {
		t.Helper()
		return decode[ownOut](t, e.do(t, "PATCH", "/admin/v1/crm/own/"+deal, boss, map[string]any{"fields": fields}), 200).Own
	}
	set("104", map[string]any{"OWN_CODE": "S0041"})
	if own := set("105", map[string]any{"OWN_CODE": "new"}); own["OWN_CODE"] != "S0042" {
		t.Fatalf("next code: %v", own)
	}
	set("105", map[string]any{"OWN_PAY_OK": true, "OWN_S2_PAY_OK": true})
	if own := set("105", map[string]any{"OWN_S2_PAY_1_SUM": "50000"}); own["OWN_PAY_OK"] != "Y" || own["OWN_S2_PAY_OK"] != "" {
		t.Fatalf("one school's payment changed another's check: %v", own)
	}

	list := map[string]any{"prices": []any{map[string]any{"key": "testu", "name": "Test U", "nameKo": "시험대", "examUg": 100000, "examGrad": nil, "serviceUg": 0, "serviceGrad": 300000}},
		"rules": map[string]any{"free": []int{0, 50000}, "full": 300000, "fullAgain": 150000, "cancelled": 50000}}
	if w := e.do(t, "PUT", "/admin/v1/crm/sheet-prices", staff, list); w.Code != 403 {
		t.Fatalf("a consultant changed the prices: %d", w.Code)
	}
	decode[map[string]any](t, e.do(t, "PUT", "/admin/v1/crm/sheet-prices", boss, list), 200)
	got := decode[struct {
		Prices []struct {
			Key      string
			ExamUg   *float64
			ExamGrad *float64
		}
		Rules struct{ Cancelled float64 }
	}](t, e.do(t, "GET", "/admin/v1/crm/sheet-prices", staff, nil), 200)
	if len(got.Prices) != 1 || got.Prices[0].ExamUg == nil || *got.Prices[0].ExamUg != 100000 || got.Prices[0].ExamGrad != nil || got.Rules.Cancelled != 50000 {
		t.Fatalf("price list: %+v", got)
	}
}

// What the student's card answers on a university's list is corrected by a manager, and comes back when they clear it.
func TestUniCorrection(t *testing.T) {
	e := openUni(t, true)
	id, _, staff := e.staff(t, auth.RoleConsultant, "staff", "d2kr")
	e.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id = 31`)
	e.Exec(t, `update app.staff_members set bitrix_user_id = 31 where account_id = $1`, id)
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d2kr")
	var row uniRowOut
	for _, in := range decode[uniOut](t, e.do(t, "GET", uniBase, staff, nil), 200).Intakes {
		for _, r := range decode[uniOut](t, e.do(t, "GET", uniBase+"?intake="+in.Key, staff, nil), 200).Rows {
			if slices.Contains(r.Locked, "major") {
				row = r
			}
		}
	}
	if row.Key == "" {
		t.Fatal("the demo portal needs an application with a major")
	}
	patch := func(tok, v string, want int) uniRowOut {
		t.Helper()
		w := e.do(t, "PATCH", uniBase+"/rows/"+row.Key, tok, map[string]any{"fields": map[string]string{"major": v}})
		if want != 200 {
			if w.Code != want {
				t.Fatalf("%q: %d %s", v, w.Code, w.Body)
			}
			return uniRowOut{}
		}
		return decode[uniRowOut](t, w, 200)
	}
	patch(staff, "Test major", http.StatusConflict)
	if r := patch(boss, "Test major", 200); r.Values["major"] != "Test major" || !slices.Contains(r.Corrected, "major") {
		t.Fatalf("corrected: %+v", r)
	}
	if r := patch(boss, "", 200); r.Values["major"] != row.Values["major"] || len(r.Corrected) != 0 {
		t.Fatalf("cleared: %+v, was %q", r, row.Values["major"])
	}
}
