package crm_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

// The visa history questions: needed for the D2 contract, hidden from accounting (immigration).
var visaHistory = []string{"UF_CRM_1779887855", "UF_CRM_1779949846"}

// A record's history opens for whoever may open the record, without the values of fields hidden from them.
func TestRecordHistoryNeedsTheRecord(t *testing.T) {
	e := openDemo(t)
	adminID, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	deal := e.find(t, admin, "entityTypeId=2&categoryId=7&stage="+url.QueryEscape("C7:EXECUTING"), func(r rowOut) bool { return r.AssignedByID != nil })
	target := crm.RecordTarget(2, deal.ID)
	e.Exec(t, `delete from app.audit_log where target = $1`, target)
	if err := audit.Log(t.Context(), e.Pool, adminID, "update", target, crm.LogData{Title: "test", Changes: []crm.Change{
		{Code: visaHistory[0], Label: "Визний түүх", Before: "secret-before", After: "secret-after"},
		{Code: "CONTACT." + nationalID, Label: "Регистр", After: "secret-register"},
		{Code: "COMMENTS", Label: "Тайлбар", After: "open"}}}); err != nil {
		t.Fatal(err)
	}
	history := fmt.Sprintf("/admin/v1/crm/log?entityTypeId=2&itemId=%d", deal.ID)
	card := fmt.Sprintf("/admin/v1/crm/record/2/%d", deal.ID)

	mine, _, own := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, mine, *deal.AssignedByID)
	other, _, colleague := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, other, *deal.AssignedByID+5000)
	_, _, kt := e.staff(t, auth.RoleConsultant, "staff", "kt")
	for who, tok := range map[string]string{"colleague": colleague, "another team": kt} {
		if w := e.do(t, "GET", history, tok, nil); w.Code != 403 {
			t.Fatalf("%s reads the history: %d %s", who, w.Code, w.Body)
		}
	}

	_, _, acc := e.staff(t, auth.RoleConsultant, "accountant", "acc_mn")
	for _, x := range []struct {
		who, tok string
		visa     bool
	}{{"consultant", own, true}, {"accountant", acc, false}, {"admin", admin, true}} {
		rows := decode[[]logOut](t, e.do(t, "GET", history, x.tok, nil), 200)
		if len(rows) != 1 || len(rows[0].Changes) != 3 || rows[0].Changes[0].Label != "Визний түүх" || rows[0].Changes[2].After != "open" {
			t.Fatalf("%s: %+v", x.who, rows)
		}
		for _, path := range []string{history, card} {
			body := e.do(t, "GET", path, x.tok, nil).Body.String()
			if strings.Contains(body, "secret-after") != x.visa || strings.Contains(body, "secret-before") != x.visa || strings.Contains(body, "secret-register") {
				t.Errorf("%s at %s sees the wrong values", x.who, path)
			}
		}
	}
}
