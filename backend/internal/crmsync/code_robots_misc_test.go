package crmsync_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
)

// robotLab: a demo portal with the robot engine on, for the pipelines written as code.
type robotLab struct {
	s   saver
	ctx context.Context
}

func openRobotLab(t *testing.T) robotLab {
	s := openSaver(t, "", func(c *config.Config) { c.CRMRules = "all" })
	s.Exec(t, `truncate app.crm_rule_entries, app.crm_rule_runs, app.crm_rule_state, app.crm_rule_pipelines, app.crm_bizproc_steps, app.staff_todos`)
	return robotLab{s: s, ctx: context.Background()}
}

// add makes a test item in Bitrix24 and lets our copy see it.
func (l robotLab) add(t *testing.T, et int, fields map[string]any) int64 {
	t.Helper()
	var made struct {
		Item struct {
			ID int64 `json:"id"`
		} `json:"item"`
	}
	if err := l.s.Deps.Bitrix.Call(l.ctx, "crm.item.add", map[string]any{"entityTypeId": et, "useOriginalUfNames": "Y", "fields": fields}, &made); err != nil {
		t.Fatal(err)
	}
	l.s.run(t)
	l.s.rules(t)
	return made.Item.ID
}

// on switches a pipeline's robots on here.
func (l robotLab) on(t *testing.T, key string) {
	t.Helper()
	l.s.json(t, "PUT", "/admin/v1/crm/automation/"+key, map[string]any{"mode": "on"}, nil)
	if err := l.s.Deps.Bitrix.Call(t.Context(), "demo.copyRobots.off", map[string]any{}, nil); err != nil { // Bitrix24's copy robots are off
		t.Fatal(err)
	}
	l.s.Exec(t, `update app.crm_rule_pipelines set since = since - interval '2 seconds'`)
}

// enter moves an item into a stage and runs the robots (twice: nothing happens twice).
func (l robotLab) enter(t *testing.T, et int, id int64, stage string) {
	t.Helper()
	l.s.call(t, "crm.item.update", map[string]any{"entityTypeId": et, "id": id, "fields": map[string]any{"stageId": stage}})
	l.s.run(t)
	l.s.rules(t)
	l.s.rules(t)
}

func (l robotLab) field(t *testing.T, et int, id int64, k string) string {
	t.Helper()
	return get[string](t, l.s.env, `select coalesce(fields->>$3, '') from app.crm_records where entity_type_id = $1 and id = $2`, et, id, k)
}

func (l robotLab) emails(t *testing.T, id int64, key string) int {
	t.Helper()
	return get[int](t, l.s.env, `select count(*) from app.jobs where kind = 'crm.email' and payload->>'key' = $1 and (payload->>'dealId')::bigint = $2`, key, id)
}

func (l robotLab) todos(t *testing.T, id int64, user int) int {
	t.Helper()
	return get[int](t, l.s.env, `select count(*) from app.staff_todos where item_id = $1 and bitrix_user_id = $2`, id, user)
}

// items lists Bitrix24's items of a type in a pipeline.
func (l robotLab) items(t *testing.T, et, category int) []map[string]any {
	t.Helper()
	var list struct {
		Items []map[string]any `json:"items"`
	}
	if err := l.s.Deps.Bitrix.Call(l.ctx, "crm.item.list", map[string]any{"entityTypeId": et, "filter": map[string]any{"categoryId": category}}, &list); err != nil {
		t.Fatal(err)
	}
	return list.Items
}

// SPA 1050 "2. СОЛОНГОС" (crm/robots_d2kr_korea.go): a bachelor's student who chose Seoul National University gets
// its application link, skips the interview (no interview there), and at СОНГОСОН СУРГУУЛЬ gets the school and a
// copy in "3. СОНГОСОН СУРГУУЛЬ".
func TestCodePipelineD2KRKorea(t *testing.T) {
	l := openRobotLab(t)
	id := l.add(t, 1050, map[string]any{"title": "test Claude d2kr", "categoryId": 27, "stageId": "DT1050_27:UC_LCDFHV",
		"assignedById": 5, "UF_CRM_13_1788612651": "717", "UF_CRM_13_1786430324": "265", "UF_CRM_13_1789723148": "Law"})
	l.on(t, "1050-27")

	l.enter(t, 1050, id, "DT1050_27:PREPARATION")
	if got := l.field(t, 1050, id, "UF_CRM_13_1786430429"); got != "https://admission.snu.ac.kr" {
		t.Errorf("application link %q, want SNU's bachelor's link", got)
	}

	l.enter(t, 1050, id, "DT1050_27:CLIENT")
	if got := l.field(t, 1050, id, "stageId"); got != "DT1050_27:UC_658QFR" {
		t.Errorf("stage after 2.3.1: %s, want 2.4 (SNU has no interview)", got)
	}
	if n := l.emails(t, id, "1050-423-0"); n != 0 {
		t.Errorf("interview e-mails: %d, want none after the move", n)
	}

	l.enter(t, 1050, id, "DT1050_27:SUCCESS")
	if got := l.field(t, 1050, id, "UF_CRM_13_1791997308"); got != "2403" {
		t.Errorf("chosen school %q, want 2403 Seoul National University", got)
	}
	if got := l.field(t, 1050, id, "UF_CRM_13_1791997173450"); got != "Law" {
		t.Errorf("major %q, want Law", got)
	}
	l.s.work(t)
	n := 0
	for _, it := range l.items(t, 1050, 35) {
		if strings.HasPrefix(fmt.Sprint(it["title"]), "test Claude d2kr - ") && fmt.Sprint(it["stageId"]) == "DT1050_35:NEW" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("copies in 3. СОНГОСОН СУРГУУЛЬ: %d, want 1", n)
	}
}

// SPA 1050 "1. МОНГОЛ" (crm/robots_d2kr.go): МАТЕРИАЛ БҮРДҮҮЛЭЛТ hands the student to user 53; МАТЕРИАЛ ИЛГЭЭСЭН
// gives Seoul a task and dates the student's 2. СОЛОНГОС item for the same school.
func TestCodePipelineD2KRMongolia(t *testing.T) {
	l := openRobotLab(t)
	korea := l.add(t, 1050, map[string]any{"title": "test Claude d2kr seoul", "categoryId": 27, "stageId": "DT1050_27:UC_O5ALGL",
		"contactId": 9101, "UF_CRM_13_1786430297": "191"})
	other := l.add(t, 1050, map[string]any{"title": "test Claude d2kr seoul other", "categoryId": 27, "stageId": "DT1050_27:UC_O5ALGL",
		"contactId": 9101, "UF_CRM_13_1786430297": "151"})
	mn := l.add(t, 1050, map[string]any{"title": "test Claude d2kr mn", "categoryId": 33, "stageId": "DT1050_33:UC_0E6F5U",
		"assignedById": 5, "contactId": 9101, "UF_CRM_13_1786430297": "191"})
	l.on(t, "1050-33")

	l.enter(t, 1050, mn, "DT1050_33:NEW")
	if got := l.field(t, 1050, mn, "assignedById"); got != "53" {
		t.Errorf("responsible %s, want 53", got)
	}
	l.enter(t, 1050, mn, "DT1050_33:SUCCESS")
	if n := l.todos(t, mn, 1233); n != 1 {
		t.Errorf("tasks for 1233: %d, want 1", n)
	}
	if got := l.field(t, 1050, korea, "UF_CRM_13_MN_DOCS_SENT"); got == "" {
		t.Error("the SNU item in 2. СОЛОНГОС has no documents-sent date")
	}
	if got := l.field(t, 1050, other, "UF_CRM_13_MN_DOCS_SENT"); got != "" {
		t.Errorf("another school's item got a documents-sent date: %s", got)
	}
}

// SPA 1050 "3. СОНГОСОН СУРГУУЛЬ" (crm/robots_d2kr.go): the tuition e-mail, then at АМЖИЛТТАЙ a master's student
// in ЭДҮЛАЙН ОЮУТНУУД's master's pipeline.
func TestCodePipelineD2KRChosen(t *testing.T) {
	l := openRobotLab(t)
	id := l.add(t, 1050, map[string]any{"title": "test Claude d2kr chosen", "categoryId": 35, "stageId": "DT1050_35:CLIENT",
		"assignedById": 5, "UF_CRM_13_1788612651": "719", "UF_CRM_13_1791997308": "2437"})
	l.on(t, "1050-35")
	l.enter(t, 1050, id, "DT1050_35:NEW")
	if n := l.emails(t, id, "1050-613-0"); n != 1 {
		t.Errorf("tuition e-mails: %d, want 1", n)
	}
	before := len(l.items(t, 1068, 65))
	l.enter(t, 1050, id, "DT1050_35:SUCCESS")
	l.s.work(t)
	if got := len(l.items(t, 1068, 65)) - before; got != 1 {
		t.Errorf("new ЭДҮЛАЙН ОЮУТНУУД master's items: %d, want 1", got)
	}
	if n := len(l.items(t, 1068, 63)); n != 0 {
		t.Errorf("bachelor's items: %d, want none", n)
	}
}

// SPA 1062 СУРГАЛТЫН АНГИ (crm/robots_academy_classes.go): a class with students moves on from Бэлтгэл, and then
// counts its seats left and opens.
func TestCodePipelineAcademyClasses(t *testing.T) {
	l := openRobotLab(t)
	id := l.add(t, 1062, map[string]any{"title": "test Claude class", "categoryId": 59, "stageId": "DT1062_59:PREPARATION",
		"UF_CRM_17_1791222923": 12, "UF_CRM_17_1791222955": 5})
	l.on(t, "1062-59")
	l.enter(t, 1062, id, "DT1062_59:NEW")
	l.s.run(t)
	l.s.rules(t)
	if got := l.field(t, 1062, id, "stageId"); got != "DT1062_59:UC_EX0C6B" {
		t.Fatalf("stage %s, want Элсэлт явагдаж байна", got)
	}
	if got := l.field(t, 1062, id, "UF_CRM_17_1791222978"); got != "7" {
		t.Errorf("seats left %q, want 7", got)
	}
	if got := l.field(t, 1062, id, "UF_CRM_17_1791223027"); got != "2259" {
		t.Errorf("enrolling %q, want 2259", got)
	}
	l.enter(t, 1062, id, "DT1062_59:PREPARATION")
	if got := l.field(t, 1062, id, "UF_CRM_17_1791223185"); got != "2271" {
		t.Errorf("on the website %q, want 2271 Үгүй", got)
	}
}

// SPA 1080 Буцаалт (crm/robots_refunds.go): a Seoul service-fee refund goes to Seoul's approver and no accountant;
// another refund to Mongolia's approver and both accountants.
func TestCodePipelineRefunds(t *testing.T) {
	l := openRobotLab(t)
	seoul := l.add(t, 1080, map[string]any{"title": "test Claude refund seoul", "categoryId": 71, "stageId": "DT1080_71:NEW",
		"UF_CRM_23_REFUND_TYPE": 2913})
	mn := l.add(t, 1080, map[string]any{"title": "test Claude refund mn", "categoryId": 71, "stageId": "DT1080_71:NEW",
		"UF_CRM_23_REFUND_TYPE": 2915})
	l.on(t, "1080-71")
	for _, id := range []int64{seoul, mn} {
		l.enter(t, 1080, id, "DT1080_71:CLIENT")
		l.enter(t, 1080, id, "DT1080_71:UC_ACCOUNT")
	}
	if l.todos(t, seoul, 47) != 1 || l.todos(t, seoul, 1) != 0 || l.todos(t, seoul, 13) != 0 {
		t.Errorf("Seoul refund to-dos: 47 %d, 1 %d, 13 %d; want 1, 0, 0", l.todos(t, seoul, 47), l.todos(t, seoul, 1), l.todos(t, seoul, 13))
	}
	if l.todos(t, mn, 1) != 1 || l.todos(t, mn, 47) != 0 || l.todos(t, mn, 13) != 1 || l.todos(t, mn, 15) != 1 {
		t.Errorf("Mongolia refund to-dos: 1 %d, 47 %d, 13 %d, 15 %d; want 1, 0, 1, 1",
			l.todos(t, mn, 1), l.todos(t, mn, 47), l.todos(t, mn, 13), l.todos(t, mn, 15))
	}
}
