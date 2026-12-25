package crmsync_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
)

// The deal pipelines written as code (crm/robots_deals.go, robots_deal_*.go): each test makes a test deal in the
// demo portal, switches its pipeline on and moves the deal through the stages that run here.

type dealBench struct {
	saver
	t *testing.T
}

func newDealBench(t *testing.T) dealBench {
	s := openSaver(t, "", func(c *config.Config) { c.CRMRules, c.FormsEnabled = "all", true })
	s.Exec(t, `truncate app.crm_rule_entries, app.crm_rule_runs, app.crm_rule_state, app.crm_rule_pipelines, app.crm_bizproc_steps, app.staff_todos`)
	return dealBench{saver: s, t: t}
}

// add makes an item in the demo portal (fields by their REST names) and syncs it.
func (b dealBench) add(et int, fields map[string]any) int64 {
	b.t.Helper()
	var made struct {
		Item struct {
			ID int64 `json:"id"`
		} `json:"item"`
	}
	if err := b.Deps.Bitrix.Call(context.Background(), "crm.item.add", map[string]any{"entityTypeId": et, "useOriginalUfNames": "Y",
		"fields": fields}, &made); err != nil {
		b.t.Fatal(err)
	}
	b.run(b.t)
	b.rules(b.t)
	return made.Item.ID
}

func (b dealBench) deal(category int, stage string, more map[string]any) int64 {
	b.t.Helper()
	fields := map[string]any{"title": fmt.Sprintf("test Claude deal C%d %s", category, b.t.Name()), "categoryId": category,
		"stageId": stage, "assignedById": 5}
	for k, v := range more {
		fields[k] = v
	}
	return b.add(2, fields)
}

func (b dealBench) on(pipeline string) {
	b.t.Helper()
	b.json(b.t, "PUT", "/admin/v1/crm/automation/"+pipeline, map[string]any{"mode": "on"}, nil)
	b.Exec(b.t, `update app.crm_rule_pipelines set since = since - interval '2 seconds'`)
}

// enter moves the deal into a stage (with other fields), and runs the robots twice: nothing is done twice.
func (b dealBench) enter(id int64, stage string, more map[string]any) {
	b.t.Helper()
	fields := map[string]any{"stageId": stage}
	for k, v := range more {
		fields[k] = v
	}
	b.call(b.t, "crm.item.update", map[string]any{"entityTypeId": 2, "id": id, "fields": fields})
	b.run(b.t)
	b.rules(b.t)
	b.rules(b.t)
}

// later: every pause of the deal is over.
func (b dealBench) later(id int64) {
	b.t.Helper()
	b.Exec(b.t, `update app.crm_bizproc_steps set due_at = now() - interval '1 minute' where status = 'waiting' and item_id = $1`, id)
	b.rules(b.t)
}

func (b dealBench) field(id int64, k string) string {
	b.t.Helper()
	return get[string](b.t, b.env, `select coalesce(fields->>$2, '') from app.crm_records where entity_type_id = 2 and id = $1`, id, k)
}

func (b dealBench) todos(id int64) int {
	b.t.Helper()
	return get[int](b.t, b.env, `select count(*) from app.staff_todos where entity_type_id = 2 and item_id = $1`, id)
}

func (b dealBench) waiting(id int64) int {
	b.t.Helper()
	return get[int](b.t, b.env, `select count(*) from app.crm_bizproc_steps where item_id = $1 and status = 'waiting'`, id)
}

func (b dealBench) emails(id int64, key string) int {
	b.t.Helper()
	return get[int](b.t, b.env, `select count(*) from app.jobs where kind = 'crm.email' and payload->>'key' = $1 and (payload->>'dealId')::bigint = $2`, key, id)
}

// copies: deals in a pipeline with this title, in the demo portal.
func (b dealBench) copies(category int, title string) []map[string]any {
	b.t.Helper()
	b.work(b.t)
	var list struct {
		Items []map[string]any `json:"items"`
	}
	if err := b.Deps.Bitrix.Call(context.Background(), "crm.item.list", map[string]any{"entityTypeId": 2,
		"filter": map[string]any{"categoryId": category, "title": title}}, &list); err != nil {
		b.t.Fatal(err)
	}
	return list.Items
}

// Default pipeline (Bitrix24's demo robots): In progress gives a note and, after 4 days, one for the head; a call
// in New goes to CUSTOMER CENTER before any note.
func TestCodePipelineDealDefault(t *testing.T) {
	b := newDealBench(t)
	id := b.deal(0, "WON", nil)
	call := b.deal(0, "WON", map[string]any{"sourceId": "CALL"})
	b.on("2-0")
	b.enter(id, "EXECUTING", nil)
	if b.todos(id) != 1 || b.waiting(id) != 1 {
		t.Fatalf("In progress: %d to-dos, %d pauses; want 1 and 1", b.todos(id), b.waiting(id))
	}
	b.later(id)
	if b.todos(id) != 2 || b.waiting(id) != 0 {
		t.Fatalf("after 4 days: %d to-dos, %d pauses; want 2 and 0", b.todos(id), b.waiting(id))
	}
	b.enter(call, "NEW", nil)
	if b.field(call, "categoryId") != "1" || b.field(call, "stageId") != "C1:NEW" || b.todos(call) != 0 || b.waiting(call) != 0 {
		t.Errorf("a call: pipeline %s, stage %s, %d to-dos, %d pauses; want C1:NEW and none", b.field(call, "categoryId"),
			b.field(call, "stageId"), b.todos(call), b.waiting(call))
	}
}

// C1 CUSTOMER CENTER: an Instagram chat goes on to ШИНЭ ЧАТ; D4 copies the deal into C5. Our copy of the CRM leaves
// Customer Center deals out, so the dashboard refuses to switch the pipeline on (Bitrix24 keeps its robots); the
// robots' code is checked on a deal our copy holds (one a robot moved there, as here by hand), switched on directly.
func TestCodePipelineDealCustomerCenter(t *testing.T) {
	b := newDealBench(t)
	b.call(t, "demo.copyRobots.off", map[string]any{}) // our rules make the copies
	id := b.deal(7, "C7:UC_1AJE9D", map[string]any{"sourceId": "3|FBINSTAGRAMDIRECT"})
	if w := b.Do(t, "PUT", "/admin/v1/crm/automation/2-1", b.tok, map[string]any{"mode": "on"}); w.Code != 409 {
		t.Errorf("switching 2-1 on: %d %s, want 409 not_copied", w.Code, w.Body)
	}
	b.Exec(t, `insert into app.crm_rule_pipelines (pipeline, mode, since) values ('2-1', 'on', now() - interval '2 seconds')
		on conflict (pipeline) do update set mode = 'on', since = excluded.since`)
	into := func(stage string) {
		b.call(t, "crm.item.update", map[string]any{"entityTypeId": 2, "id": id, "fields": map[string]any{"categoryId": 1, "stageId": stage}})
		b.Exec(t, `update app.crm_records set fields = fields || jsonb_build_object('categoryId', 1, 'stageId', $2::text,
			'movedTime', to_char(now() at time zone 'utc', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')) where entity_type_id = 2 and id = $1`, id, stage)
		b.rules(t)
		b.rules(t)
	}
	into("C1:NEW")
	if got := b.field(id, "stageId"); got != "C1:PREPARATION" {
		t.Errorf("a chat: stage %s, want C1:PREPARATION", got)
	}
	into("C1:UC_Z57UA5")
	if c := b.copies(5, b.field(id, "title")); len(c) != 1 || fmt.Sprint(c[0]["stageId"]) != "C5:NEW" {
		t.Errorf("copies in C5: %v, want one at C5:NEW", c)
	}
}

// C3 СУРГАЛТ, ШИНЭ ЭЛСЭЛТ: the class chosen by its code (SPA 1062) fills the deal: its details as text, then the
// class type, level, time, teacher and branch.
func TestCodePipelineDealAcademy(t *testing.T) {
	b := newDealBench(t)
	b.add(1062, map[string]any{"title": "test Claude class", "categoryId": 59, "stageId": "DT1062_59:PREPARATION",
		"UF_CRM_17_1791221970": "TEST-C3-1", "UF_CRM_17_1791221996": 2201, "UF_CRM_17_1791222185": 2215,
		"UF_CRM_17_1791222366": 2253, "UF_CRM_17_1791222445": 7, "UF_CRM_17_1791222477": "2027-02-01",
		"UF_CRM_17_1791222503": 2257})
	id := b.deal(3, "C3:LOSE", map[string]any{"UF_CRM_1791257294968": "TEST-C3-1"})
	b.on("2-3")
	b.enter(id, "C3:NEW", nil)
	for k, want := range map[string]string{
		"UF_CRM_1791265134": "Үндсэн элсэлт - 7 хоногийн 5 өдөр",
		"UF_CRM_1791775656": "1201", // class type
		"UF_CRM_1781515601": "695",  // level 2-A
		"UF_CRM_1791776987": "695",  // 14:00 - 16:00
		"UF_CRM_1782108767": "7",    // teacher
		"UF_CRM_1791776373": "1215", // Салбар 2
	} {
		if got := b.field(id, k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
}

// C5 ХЭЛНИЙ БЭЛТГЭЛ: the consultant becomes responsible with the e-mail; ДАРАА БҮРТГЭХ without a date asks for one;
// 3. БҮРТГЭХ БОЛОМЖТОЙ asks to call the student after two weeks.
func TestCodePipelineDealD4(t *testing.T) {
	b := newDealBench(t)
	id := b.deal(5, "C5:UC_41CK1S", nil)
	b.on("2-5")
	b.enter(id, "C5:UC_8O3XVR", map[string]any{"UF_CRM_1785660288": 7})
	if b.field(id, "assignedById") != "7" || b.emails(id, "deal-495-0") != 1 {
		t.Fatalf("consultation: responsible %s, %d e-mails; want 7 and 1", b.field(id, "assignedById"), b.emails(id, "deal-495-0"))
	}
	b.enter(id, "C5:LOSE", nil)
	if b.todos(id) != 1 || b.waiting(id) != 0 {
		t.Fatalf("no date to contact again: %d to-dos, %d pauses; want 1 and 0", b.todos(id), b.waiting(id))
	}
	b.enter(id, "C5:UC_ACIQ3T", nil)
	if b.todos(id) != 1 || b.waiting(id) != 1 {
		t.Fatalf("3.: %d to-dos, %d pauses; want 1 and 1", b.todos(id), b.waiting(id))
	}
	b.later(id)
	if b.todos(id) != 2 {
		t.Errorf("after two weeks: %d to-dos, want 2", b.todos(id))
	}
}

// C7 ҮНДСЭН АНГИ (mn): 1.2 marks an Eduline student; 3. БҮРТГЭХ БОЛОМЖТОЙ gives a to-do after 2 weeks and the e-mail
// 2 weeks after that; a student signing up from Korea goes to C9.
func TestCodePipelineDealD2MN(t *testing.T) {
	b := newDealBench(t)
	id := b.deal(7, "C7:UC_1AJE9D", nil)
	b.on("2-7")
	b.enter(id, "C7:UC_CRYD6T", nil)
	if got := b.field(id, "UF_CRM_1779950008"); got != "169" {
		t.Errorf("language centre %q, want 169 Eduline", got)
	}
	b.enter(id, "C7:UC_5TDJ46", nil)
	if b.todos(id) != 0 || b.waiting(id) != 1 {
		t.Fatalf("3.: %d to-dos, %d pauses; want 0 and 1", b.todos(id), b.waiting(id))
	}
	b.later(id)
	if b.todos(id) != 1 || b.waiting(id) != 1 || b.emails(id, "deal-557-0") != 0 {
		t.Fatalf("after 2 weeks: %d to-dos, %d pauses, %d e-mails; want 1, 1, 0", b.todos(id), b.waiting(id), b.emails(id, "deal-557-0"))
	}
	b.later(id)
	if b.emails(id, "deal-557-0") != 1 {
		t.Fatalf("after 4 weeks: %d e-mails, want 1", b.emails(id, "deal-557-0"))
	}
	b.enter(id, "C7:NEW", map[string]any{"UF_CRM_1782214266": 791})
	if b.field(id, "categoryId") != "9" || b.field(id, "stageId") != "C9:NEW" {
		t.Errorf("from Korea: pipeline %s, stage %s; want C9:NEW", b.field(id, "categoryId"), b.field(id, "stageId"))
	}
}

// C9 ҮНДСЭН АНГИ (kr): 4.2 prices the deal in won (the demo portal's own robot moves a free one on, so this one
// costs something); 3. БҮРТГЭХ БОЛОМЖТОЙ gives a
// to-do after a week and, a week later, the e-mail unless the contract is confirmed; ЭРГЭН ХОЛБОГДОХ reminds on the
// date.
func TestCodePipelineDealD2KR(t *testing.T) {
	b := newDealBench(t)
	id := b.deal(9, "C9:UC_3PNRTD", map[string]any{"opportunity": 1000000, "currencyId": "MNT"})
	chat := b.deal(9, "C9:UC_3PNRTD", map[string]any{"sourceId": "1|FACEBOOK", "assignedById": 45})
	b.on("2-9")
	// 1.1: someone else's student goes to user 47; a student from Facebook chat gets their Сөүл form link, once.
	b.enter(id, "C9:NEW", nil)
	b.enter(chat, "C9:NEW", nil)
	if b.field(id, "assignedById") != "47" || b.field(id, "currencyId") != "KRW" || b.field(id, "UF_CRM_1795011715") != "" {
		t.Errorf("1.1: responsible %s, currency %s, link %q; want 47, KRW, none", b.field(id, "assignedById"), b.field(id, "currencyId"), b.field(id, "UF_CRM_1795011715"))
	}
	if link := b.field(chat, "UF_CRM_1795011715"); b.field(chat, "assignedById") != "45" || !strings.Contains(link, "/v1/forms/seoul?t=") {
		t.Errorf("1.1 from chat: responsible %s, link %q; want 45 and a Сөүл link", b.field(chat, "assignedById"), link)
	}
	if n := get[int](t, b.env, `select count(*) from app.form_links where deal_id = $1`, chat); n != 1 {
		t.Errorf("%d links, want 1", n)
	}
	b.enter(id, "C9:PREPAYMENT_INVOICE", nil)
	if b.field(id, "currencyId") != "KRW" || b.field(id, "stageId") != "C9:PREPAYMENT_INVOICE" {
		t.Errorf("4.2: currency %s, stage %s; want KRW, still at 4.2", b.field(id, "currencyId"), b.field(id, "stageId"))
	}
	b.enter(id, "C9:UC_2V8BP4", nil)
	if b.waiting(id) != 1 {
		t.Fatalf("3.: %d pauses, want 1", b.waiting(id))
	}
	b.later(id)
	if b.todos(id) != 1 || b.waiting(id) != 1 {
		t.Fatalf("after a week: %d to-dos, %d pauses; want 1 and 1", b.todos(id), b.waiting(id))
	}
	b.later(id)
	if b.emails(id, "deal-603-0") != 1 {
		t.Fatalf("after two weeks: %d e-mails, want 1", b.emails(id, "deal-603-0"))
	}
	b.enter(id, "C9:LOSE", map[string]any{"UF_CRM_RECONTACT_DATE": "2027-06-01", "UF_CRM_RECONTACT_REASON": "test"})
	if b.todos(id) != 1 || b.waiting(id) != 1 {
		t.Fatalf("ЭРГЭН ХОЛБОГДОХ with a date: %d to-dos, %d pauses; want 1 and 1", b.todos(id), b.waiting(id))
	}
	b.later(id)
	if b.todos(id) != 2 {
		t.Errorf("on the date: %d to-dos, want 2", b.todos(id))
	}
}
