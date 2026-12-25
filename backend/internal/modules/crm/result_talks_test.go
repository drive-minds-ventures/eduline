package crm_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
)

// talkFirst: a school has just said no. Neither the phone, the app nor the e-mail tells the student or a parent until
// the consultant has.
func (e env) talkFirst(t *testing.T, admin string, id, contact int64, emails func() int) {
	t.Helper()
	stu, _ := e.SeedStudent(t, "Talk", "First")
	e.SetStudentGroup(t, stu, "higher")
	e.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id = $1`, contact)
	e.Exec(t, `update app.students set bitrix_contact_id = $2 where account_id = $1`, stu, contact)
	parent, _ := e.SeedGuardian(t)
	e.Exec(t, `insert into app.guardian_links (student_id, guardian_id, relation, full_name, phone, status) values ($1, $2, 'mother', 'M', '99110011', 'active')`, stu, parent)
	e.Exec(t, `insert into app.bitrix_stages (entity_type_id, item_id, stage_id) values (1046, $1, 'DT1046_25:UC_EP0QW9')
		on conflict (entity_type_id, item_id) do update set stage_id = excluded.stage_id, moved_at = null`, id)
	event := func() {
		t.Helper()
		if err := e.App.Journey.OnBitrixEvent(t.Context(), bitrix.Event{Event: "ONCRMDYNAMICITEMUPDATE", EntityTypeID: 1046, ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	event()
	event()
	var title, body string
	if err := e.Pool.QueryRow(t.Context(), `select title, body from app.notifications where account_id = $1`, stu).Scan(&title, &body); err != nil {
		t.Fatal(err)
	}
	if title != "Зөвлөхтэйгөө яриарай" || strings.Contains(title+body, "тэнц") {
		t.Fatalf("alert: %s: %s", title, body)
	}
	mine := func(path, tok string) (step string, outcome *string) {
		t.Helper()
		res := decode[struct {
			Tracks []struct {
				Applications []struct {
					Items   []string `json:"items"`
					Step    string   `json:"step"`
					Outcome *string  `json:"outcome"`
				} `json:"applications"`
			} `json:"tracks"`
		}](t, e.do(t, "GET", path, tok, nil), 200)
		for _, tr := range res.Tracks {
			for _, a := range tr.Applications {
				b, _ := json.Marshal(a.Items)
				if strings.Contains(string(b), fmt.Sprintf(`"1046:%d"`, id)) {
					return a.Step, a.Outcome
				}
			}
		}
		t.Fatalf("application not shown: %+v", res)
		return "", nil
	}
	child := "/v1/guardian/children/" + stu + "/applications"
	for path, tok := range map[string]string{"/v1/applications": e.Token(t, stu), child: e.Token(t, parent)} {
		if step, outcome := mine(path, tok); outcome != nil || strings.Contains(step, "тэнцээгүй") {
			t.Fatalf("%s gives it away: %q %v", path, step, *outcome)
		}
	}
	count := func(q string) (n int) {
		if err := e.Pool.QueryRow(t.Context(), q, fmt.Sprintf("talk:1046:%d", id)).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(`select count(*) from app.staff_todos where source = $1 and done_at is null`); n == 0 {
		t.Fatal("no to-do for the consultant")
	}
	if n := emails(); n != 0 {
		t.Fatalf("%d e-mails before the talk", n)
	}
	record := fmt.Sprintf("/admin/v1/crm/record/1046/%d", id)
	if c := decode[map[string]any](t, e.do(t, "GET", record, admin, nil), 200); c["resultWaits"] != true {
		t.Fatalf("card: %v", c["resultWaits"])
	}
	if c := decode[map[string]any](t, e.do(t, "POST", record+"/talked", admin, nil), 200); c["resultWaits"] != false {
		t.Fatalf("card after the talk: %v", c["resultWaits"])
	}
	if n := count(`select count(*) from app.staff_todos where source = $1 and done_at is null`); n != 0 {
		t.Fatal("the to-do is still open")
	}
	for path, tok := range map[string]string{"/v1/applications": e.Token(t, stu), child: e.Token(t, parent)} {
		if step, outcome := mine(path, tok); outcome == nil || *outcome != "rejected" {
			t.Fatalf("%s after the talk: %q %v", path, step, outcome)
		}
	}
	event()
	if n := 0; true {
		_ = e.Pool.QueryRow(t.Context(), `select count(*) from app.notifications where account_id = $1`, stu).Scan(&n)
		if n != 1 {
			t.Fatalf("%d alerts", n)
		}
	}
}

// The company changes a step's words and whose turn it is: the app and the staff list go by it.
func TestStudentStepsSetting(t *testing.T) {
	e := open(t)
	_, _, admin := e.staff(t, "admin", "admin")
	t.Cleanup(func() { e.Exec(t, `delete from app.org_settings where key = 'messages.steps'`) })
	put := func(v any) int {
		return e.do(t, "PUT", "/admin/v1/settings/messages.steps", admin, map[string]any{"value": v}).Code
	}
	if c := put(map[string]any{"DT1042_19:NOPE": map[string]string{"label": "Туршилт", "waitingOn": "you"}}); c != 400 {
		t.Fatalf("an unknown stage: %d", c)
	}
	if c := put(map[string]any{"DT1042_19:FAIL": map[string]string{"label": "", "waitingOn": "you"}}); c != 400 {
		t.Fatalf("whose turn at an end: %d", c)
	}
	if c := put(map[string]any{"DT1042_19:UC_T9JOE9": map[string]string{"label": "Хариугаа хүлээгээрэй", "waitingOn": "us"}}); c != 200 && c != 204 {
		t.Fatalf("a change: %d", c)
	}
	res := e.do(t, "GET", "/admin/v1/crm/student-steps", admin, nil)
	if res.Code != 200 || !strings.Contains(res.Body.String(), "DT1050_33:NEW") {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
}
