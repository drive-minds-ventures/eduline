package crm_test

import (
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// A deal can't enter or skip past its contract stage without the contract's details. The student fills them in and a
// consultant approves them, and then the move goes through.
func TestContractNeedsDetails(t *testing.T) {
	key := base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMTokenKey = key })}
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	_, _, viewer := e.staff(t, auth.RoleViewer, "staff", "d4mn")
	made := decode[struct{ ID int64 }](t, e.do(t, "POST", "/admin/v1/crm/test/records", admin,
		map[string]any{"categoryId": 5, "email": "info@example.com", "phone": "99112233"}), 200)
	t.Cleanup(func() { e.Exec(t, `delete from app.crm_test_records where item_id = $1`, made.ID) })
	var got struct{ Item struct{ ContactID int64 } }
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.get", map[string]any{"entityTypeId": 2, "id": made.ID}, &got); err != nil {
		t.Fatal(err)
	}
	// The demo portal's ids start again each run; the test database keeps the last run's sealed number.
	e.Exec(t, `delete from app.crm_secrets where entity_type_id = 3 and id = $1`, got.Item.ContactID)
	record := fmt.Sprintf("/admin/v1/crm/record/2/%d", made.ID)
	move := func(stage string, want int) []string {
		t.Helper()
		return decode[errOut](t, e.do(t, "POST", record+"/stage", admin, map[string]any{"stageId": stage}), want).Error.Missing
	}
	fill := func(stage string) {
		t.Helper()
		v := decode[struct{ Values map[string]any }](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/test/fill/2/%d", made.ID), admin, map[string]any{"stageId": stage}), 200)
		v.Values["UF_CRM_1785660288"] = "1" // the consultant
		decode[map[string]any](t, e.do(t, "PATCH", record, admin, map[string]any{"fields": v.Values}), 200)
	}
	fill("C5:UC_ACIQ3T")
	move("C5:UC_ACIQ3T", 200)
	for _, stage := range []string{"C5:PREPARATION", "C5:PREPAYMENT_INVOICE"} { // into it, and past it
		got := move(stage, 422)
		for _, want := range []string{"registrationNo", "parentPhone2", "address", "UF_CRM_1779950008", "UF_CRM_1790518341559"} {
			if !slices.Contains(got, want) {
				t.Fatalf("%s: %s isn't asked for: %v", stage, want, got)
			}
		}
	}
	fill("C5:PREPARATION")

	// The student's side.
	sid, _ := e.SeedStudent(t, "Contract", "Info")
	e.Exec(t, `update app.students set bitrix_deal_id = $2, bitrix_contact_id = $3 where account_id = $1`, sid, made.ID, got.Item.ContactID)
	t.Cleanup(func() {
		e.Exec(t, `update app.students set bitrix_deal_id = null, bitrix_contact_id = null where account_id = $1`, sid)
	})
	student := e.Token(t, sid)
	form := func() (status string, due bool) {
		t.Helper()
		for _, f := range decode[[]struct {
			Key, Status string
			Due         bool
		}](t, e.do(t, "GET", "/v1/advisor-forms", student, nil), 200) {
			if f.Key == "contract_language" {
				return f.Status, f.Due
			}
		}
		t.Fatal("no contract form")
		return "", false
	}
	if status, due := form(); status != "new" || !due {
		t.Fatalf("form: %s due %v", status, due)
	}
	path := "/v1/advisor-forms/contract_language"
	open := decode[struct {
		Answers map[string][]string
		Fields  []struct {
			Code    string
			Options []string
		}
	}](t, e.do(t, "GET", path, student, nil), 200)
	answers := open.Answers
	if len(answers["phone"]) != 1 {
		t.Fatalf("what is on file isn't shown: %v", answers)
	}
	for k, v := range map[string]string{"lastName": "Бат", "firstName": "Номин", "registrationNo": "уб99112233", "phone2": answers["phone"][0], "email": "info@example.com",
		"facebook": "fb.com/s", "address": "УБ", "parentPhone": "99001122", "parentPhone2": "99001133", "parentFacebook": "fb.com/p"} {
		answers[k] = []string{v}
	}
	for _, f := range open.Fields {
		if len(f.Options) > 0 {
			answers[f.Code] = f.Options[:1]
			if slices.Contains(f.Options, "Үгүй") { // "yes" to the stay and visa questions needs a manager's OK
				answers[f.Code] = []string{"Үгүй"}
			}
		}
	}
	send := func(want int) string {
		t.Helper()
		w := e.do(t, "PUT", path, student, map[string]any{"revision": 0, "submit": true, "answers": answers})
		if w.Code != want {
			t.Fatalf("send: %d %s", w.Code, w.Body)
		}
		return w.Body.String()
	}
	send(422) // the same phone twice
	answers["phone2"] = []string{"88112233"}
	send(200)
	move("C5:PREPARATION", 422) // sent isn't approved
	decode[map[string]any](t, e.do(t, "POST", record+"/advisor-forms", admin,
		map[string]any{"studentId": sid, "key": "contract_language", "action": "approve", "revision": 1}), 200)
	info := e.do(t, "GET", record+"/contract-info", admin, nil)
	if strings.Contains(info.Body.String(), "УБ99112233") {
		t.Fatal("the register number is shown")
	}
	if left := decode[contractInfoOut](t, info, 200).missing(); len(left) > 0 {
		t.Fatalf("after approval still missing: %v", left)
	}
	if status, due := form(); status != "approved" || due {
		t.Fatalf("form after approval: %s due %v", status, due)
	}
	var reg []byte
	if err := e.Pool.QueryRow(t.Context(), `select sealed from app.crm_secrets where entity_type_id = 3 and id = $1 and field = 'UF_CRM_1779882720'`, got.Item.ContactID).Scan(&reg); err != nil || len(reg) == 0 {
		t.Fatalf("the register number isn't kept: %v", err)
	}
	if w := e.do(t, "PUT", record+"/contract-info", viewer, map[string]any{"answers": map[string]string{"address": "x"}}); w.Code != 403 {
		t.Fatalf("a viewer changed the details: %d", w.Code)
	}
	move("C5:PREPARATION", 200)
	move("C5:PREPAYMENT_INVOICE", 200)
}

// Every pipeline's contract stage asks, the academy's too, and what it asks is Eduline's own list.
func TestContractDetailsByPipeline(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	for _, tc := range []struct {
		cat         int
		stage       string
		asks, never []string
	}{
		{3, "C3:UC_OQQN2T", []string{"registrationNo", "phone2", "parentPhone", "UF_CRM_1791775656", "UF_CRM_1782108767", "UF_CRM_1782108610"}, []string{"facebook", "passportNo", "parentPhone2"}},
		{7, "C7:PREPAYMENT_INVOICE", []string{"registrationNo", "facebook", "parentFacebook", "UF_CRM_1785654583", "UF_CRM_1779950008", "UF_CRM_1790518341559"}, []string{"passportNo"}},
		{9, "C9:EXECUTING", []string{"passportNo", "UF_CRM_1785654583", "UF_CRM_1790518341559"}, []string{"facebook", "registrationNo", "address", "parentPhone"}},
	} {
		made := decode[struct{ ID int64 }](t, e.do(t, "POST", "/admin/v1/crm/test/records", admin,
			map[string]any{"categoryId": tc.cat, "email": "info@example.com", "phone": "99112233"}), 200)
		t.Cleanup(func() { e.Exec(t, `delete from app.crm_test_records where item_id = $1`, made.ID) })
		got := decode[errOut](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/2/%d/stage", made.ID), admin, map[string]any{"stageId": tc.stage}), 422).Error.Missing
		for _, k := range tc.asks {
			if !slices.Contains(got, k) {
				t.Errorf("%s doesn't ask for %s: %v", tc.stage, k, got)
			}
		}
		for _, k := range tc.never {
			if slices.Contains(got, k) {
				t.Errorf("%s asks for %s", tc.stage, k)
			}
		}
	}
}
