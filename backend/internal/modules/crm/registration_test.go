package crm_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

// Staff fill in the school's registration number and dates; the student sees them on the application and in key dates.
func TestRegistrationReachesStudent(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	day := time.Now().AddDate(0, 0, 20).Format(time.DateOnly)
	for _, c := range []struct {
		et          int
		stage, date string // date: the one kept with us
	}{{1050, "DT1050_27:CLIENT", "interviewAt"}, {1046, "DT1046_25:CLIENT", "resultAt"}} {
		pipeline := 27
		if c.et == 1046 {
			pipeline = 25
		}
		it := e.find(t, admin, fmt.Sprintf("entityTypeId=%d&categoryId=%d", c.et, pipeline), func(r rowOut) bool { return r.ContactID != nil && *r.ContactID > 0 })
		if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.update", map[string]any{"entityTypeId": c.et, "id": it.ID,
			"fields": map[string]any{"stageId": c.stage}}, nil); err != nil {
			t.Fatal(err)
		}
		sid, _ := e.SeedStudent(t, "test", "Registration")
		e.Exec(t, "update app.students set bitrix_contact_id=null where bitrix_contact_id=$1", *it.ContactID)
		e.Exec(t, "update app.students set group_id='higher', bitrix_contact_id=$2 where account_id=$1", sid, *it.ContactID)
		put := func(v map[string]any) int {
			return e.do(t, "PUT", fmt.Sprintf("/admin/v1/crm/flow/extras/%d/%d/admissions", c.et, it.ID), admin, map[string]any{"value": v}).Code
		}
		if code := put(map[string]any{"applicationNo": "A-17", c.date: day + "T10:30", "nameKorean": "바트"}); code != 200 {
			t.Fatalf("%d: save %d", c.et, code)
		}
		if code := put(map[string]any{"resultAt": "soon"}); code != 400 {
			t.Fatalf("%d: a date that isn't one: %d", c.et, code)
		}
		saved := e.do(t, "GET", fmt.Sprintf("/admin/v1/crm/flow/extras/%d/%d", c.et, it.ID), admin, nil).Body.String()
		if strings.Contains(saved, "바트") != (c.et == 1050) {
			t.Fatalf("%d: kept %s", c.et, saved)
		}
		token := e.Token(t, sid)
		if body := e.do(t, "GET", "/v1/applications", token, nil).Body.String(); !strings.Contains(body, "A-17") || !strings.Contains(body, ", 10:30") {
			t.Fatalf("%d: the application: %s", c.et, body)
		}
		if body := e.do(t, "GET", "/v1/key-dates", token, nil).Body.String(); !strings.Contains(body, day) {
			t.Fatalf("%d: key dates: %s", c.et, body)
		}
	}
}
