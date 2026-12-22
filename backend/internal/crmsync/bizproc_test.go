package crmsync_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
)

// A pipeline switched on in Settings → Automation runs its Bitrix24 robots here: a test deal that enters
// C7 "2. Зөвлөгөө мэдээлэл өгөх" (robot template 347) gets its consultant as the responsible person, the welcome
// e-mail, a to-do for the visa history, and after the 3-day pause a reminder to-do. In preview nothing changes:
// the steps are only written down.
func TestPipelineRobotsRunHere(t *testing.T) {
	s := openSaver(t, "", func(c *config.Config) { c.CRMRules = "all" })
	s.Exec(t, `truncate app.crm_rule_entries, app.crm_rule_runs, app.crm_rule_state, app.crm_rule_pipelines, app.crm_bizproc_steps, app.staff_todos`)
	ctx := context.Background()
	newDeal := func(email string) int64 {
		made := struct {
			ID int64 `json:"id"`
		}{}
		s.json(t, "POST", "/admin/v1/crm/test/records", map[string]any{"categoryId": 7, "email": email, "phone": "99112255"}, &made)
		t.Cleanup(func() { s.Exec(t, `delete from app.crm_test_records where item_id = $1`, made.ID) })
		return made.ID
	}
	enter := func(id int64) {
		s.call(t, "crm.item.update", map[string]any{"entityTypeId": 2, "id": id, "fields": map[string]any{"stageId": "C7:PREPARATION",
			"UF_CRM_1785660288": 5, "UF_CRM_1779887855": "2633"}})
		s.run(t)
		s.rules(t)
	}
	field := func(id int64, k string) string {
		return get[string](t, s.env, `select coalesce(fields->>$2, '') from app.crm_records where entity_type_id = 2 and id = $1`, id, k)
	}
	steps := func(id int64, status string) int {
		return get[int](t, s.env, `select count(*) from app.crm_bizproc_steps where item_id = $1 and status = $2 and note not like 'A%' and note <> '-'`, id, status)
	}
	todos := func(id int64) int {
		return get[int](t, s.env, `select count(*) from app.staff_todos where item_id = $1 and bitrix_user_id = 5`, id)
	}
	emails := func(id int64) int {
		return get[int](t, s.env, `select count(*) from app.jobs where kind = 'crm.email' and payload->>'key' = 'deal-347-0' and (payload->>'dealId')::bigint = $1`, id)
	}

	on := newDeal("pipeline.on@example.com")
	s.run(t)
	s.rules(t)
	s.json(t, "PUT", "/admin/v1/crm/automation/2-7", map[string]any{"mode": "on"}, nil)
	if err := s.Deps.Bitrix.Call(t.Context(), "demo.copyRobots.off", map[string]any{}, nil); err != nil { // Bitrix24's copy robots are off
		t.Fatal(err)
	}
	s.Exec(t, `update app.crm_rule_pipelines set since = since - interval '2 seconds'`)
	enter(on)
	if got := field(on, "assignedById"); got != "5" {
		t.Errorf("responsible person: %q, want the consultant 5", got)
	}
	if got := field(on, "UF_CRM_1785660288"); got != "" {
		t.Errorf("consultant field after the robots: %q, want emptied", got)
	}
	if todos(on) != 1 || emails(on) != 1 || steps(on, "waiting") != 1 {
		t.Fatalf("after entering: %d to-dos, %d e-mails, %d pauses waiting; want 1, 1, 1", todos(on), emails(on), steps(on, "waiting"))
	}
	// Another sweep does nothing twice.
	s.rules(t)
	if todos(on) != 1 || emails(on) != 1 {
		t.Fatalf("second sweep: %d to-dos, %d e-mails", todos(on), emails(on))
	}
	// Three days later: the reminder.
	s.Exec(t, `update app.crm_bizproc_steps set due_at = now() - interval '1 minute' where status = 'waiting'`)
	s.rules(t)
	if todos(on) != 2 || steps(on, "waiting") != 0 {
		t.Fatalf("after the pause: %d to-dos, %d pauses waiting; want 2 and 0", todos(on), steps(on, "waiting"))
	}
	// The changes reach Bitrix24 through the queue.
	s.work(t)
	var live struct {
		Item map[string]any `json:"item"`
	}
	if err := s.Deps.Bitrix.Call(ctx, "crm.item.get", map[string]any{"entityTypeId": 2, "id": on}, &live); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(live.Item["assignedById"]) != "5" {
		t.Errorf("in Bitrix24: responsible %v", live.Item["assignedById"])
	}

	// Preview: written down, nothing done.
	s.json(t, "PUT", "/admin/v1/crm/automation/2-7", map[string]any{"mode": "preview"}, nil)
	s.Exec(t, `update app.crm_rule_pipelines set since = since - interval '2 seconds'`)
	seen := newDeal("pipeline.preview@example.com")
	s.run(t)
	s.rules(t) // its first stage is noted before it enters the one we look at
	before := field(seen, "assignedById")
	enter(seen)
	if field(seen, "assignedById") != before || todos(seen) != 0 || emails(seen) != 0 {
		t.Fatalf("preview changed something: responsible %s (was %s), %d to-dos, %d e-mails", field(seen, "assignedById"), before, todos(seen), emails(seen))
	}
	if n := steps(seen, "would"); n < 3 {
		t.Fatalf("preview wrote down %d steps, want the responsible person, the e-mail, the field and the to-do", n)
	}

	var page struct {
		Engine    string `json:"engine"`
		Pipelines []struct {
			Pipeline string         `json:"pipeline"`
			Mode     string         `json:"mode"`
			LastWeek map[string]int `json:"lastWeek"`
		} `json:"pipelines"`
	}
	s.json(t, "GET", "/admin/v1/crm/automation", nil, &page)
	for _, p := range page.Pipelines {
		if p.Pipeline == "2-7" && (p.Mode != "preview" || p.LastWeek["done"] == 0 || p.LastWeek["would"] == 0) {
			t.Errorf("automation page: %+v", p)
		}
	}
	var log []map[string]any
	s.json(t, "GET", "/admin/v1/crm/automation/log?pipeline=2-7", nil, &log)
	if len(log) == 0 {
		t.Error("automation log is empty")
	}

	// The record moves on: what the robots did at the stage it left stays in the pipeline's log and its counts.
	s.call(t, "crm.item.update", map[string]any{"entityTypeId": 2, "id": seen, "fields": map[string]any{"stageId": "C7:NEW"}})
	s.run(t)
	s.rules(t)
	log = nil
	s.json(t, "GET", "/admin/v1/crm/automation/log?pipeline=2-7", nil, &log)
	left := 0
	for _, x := range log {
		if fmt.Sprint(x["itemId"]) == fmt.Sprint(seen) && x["stage"] == "C7:PREPARATION" && x["status"] == "would" {
			left++
		}
	}
	if left == 0 {
		t.Errorf("after the record left C7:PREPARATION its preview steps are gone from the log: %v", log)
	}
	s.json(t, "GET", "/admin/v1/crm/automation", nil, &page)
	for _, p := range page.Pipelines {
		if p.Pipeline == "2-7" && p.LastWeek["would"] == 0 {
			t.Errorf("after the record moved on, the week's previews: %+v", p.LastWeek)
		}
	}
}

// Robots that reach past their record: C7 "ХЭЛНИЙ БЭЛТГЭЛД ШИЛЖҮҮЛЭХ" (template 357) adds the responsible person as
// an observer and copies the deal into C5 at its first stage, which reaches Bitrix24 as a new deal.
func TestPipelineRobotsCopyTheDeal(t *testing.T) {
	s := openSaver(t, "", func(c *config.Config) { c.CRMRules = "all" })
	s.Exec(t, `truncate app.crm_rule_entries, app.crm_rule_runs, app.crm_rule_state, app.crm_rule_pipelines, app.crm_bizproc_steps, app.staff_todos`)
	ctx := context.Background()
	made := struct {
		ID int64 `json:"id"`
	}{}
	s.json(t, "POST", "/admin/v1/crm/test/records", map[string]any{"categoryId": 7, "email": "pipeline.copy@example.com", "phone": "99112256"}, &made)
	t.Cleanup(func() { s.Exec(t, `delete from app.crm_test_records where item_id = $1`, made.ID) })
	s.run(t)
	s.rules(t)
	s.json(t, "PUT", "/admin/v1/crm/automation/2-7", map[string]any{"mode": "on"}, nil)
	if err := s.Deps.Bitrix.Call(t.Context(), "demo.copyRobots.off", map[string]any{}, nil); err != nil { // Bitrix24's copy robots are off
		t.Fatal(err)
	}
	s.Exec(t, `update app.crm_rule_pipelines set since = since - interval '2 seconds'`)
	s.call(t, "crm.item.update", map[string]any{"entityTypeId": 2, "id": made.ID, "fields": map[string]any{"stageId": "C7:LOSE", "assignedById": 5}})
	s.run(t)
	s.rules(t)
	s.rules(t) // nothing twice
	if got := get[string](t, s.env, `select coalesce(fields->>'observers', '') from app.crm_records where entity_type_id = 2 and id = $1`, made.ID); got != "[5]" {
		t.Errorf("observers: %s, want [5]", got)
	}
	s.work(t)
	var orig, list struct {
		Item  map[string]any   `json:"item"`
		Items []map[string]any `json:"items"`
	}
	if err := s.Deps.Bitrix.Call(ctx, "crm.item.get", map[string]any{"entityTypeId": 2, "id": made.ID}, &orig); err != nil {
		t.Fatal(err)
	}
	if err := s.Deps.Bitrix.Call(ctx, "crm.item.list", map[string]any{"entityTypeId": 2,
		"filter": map[string]any{"categoryId": 5, "title": orig.Item["title"]}}, &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 {
		t.Fatalf("copies in C5: %d, want 1", len(list.Items))
	}
	c := list.Items[0]
	if fmt.Sprint(c["stageId"]) != "C5:NEW" || fmt.Sprint(c["contactId"]) != fmt.Sprint(orig.Item["contactId"]) {
		t.Errorf("copy: stage %v, contact %v (deal's contact %v)", c["stageId"], c["contactId"], orig.Item["contactId"])
	}
}

// A pipeline written as code (crm/robots_d2mn_visa.go) runs like the converted ones: entering 2.1 at an accredited
// university sets the visa class and sends that class's e-mail once; ВИЗ ГАРСАН for a master's student makes the
// ЭДҮЛАЙН ОЮУТНУУД item in the master's pipeline.
func TestCodePipelineD2MNVisa(t *testing.T) {
	s := openSaver(t, "", func(c *config.Config) { c.CRMRules = "all" })
	s.Exec(t, `truncate app.crm_rule_entries, app.crm_rule_runs, app.crm_rule_state, app.crm_rule_pipelines, app.crm_bizproc_steps, app.staff_todos`)
	ctx := context.Background()
	var made struct {
		Item struct {
			ID int64 `json:"id"`
		} `json:"item"`
	}
	if err := s.Deps.Bitrix.Call(ctx, "crm.item.add", map[string]any{"entityTypeId": 1046, "useOriginalUfNames": "Y", "fields": map[string]any{
		"title": "test Claude visa", "categoryId": 31, "stageId": "DT1046_31:UC_N7DNTQ", "assignedById": 5,
		"UF_CRM_11_1792010235851": "2481", "UF_CRM_11_1788612375": "719"}}, &made); err != nil {
		t.Fatal(err)
	}
	id := made.Item.ID
	s.run(t)
	s.rules(t)
	s.json(t, "PUT", "/admin/v1/crm/automation/1046-31", map[string]any{"mode": "on"}, nil)
	if err := s.Deps.Bitrix.Call(t.Context(), "demo.copyRobots.off", map[string]any{}, nil); err != nil { // Bitrix24's copy robots are off
		t.Fatal(err)
	}
	s.Exec(t, `update app.crm_rule_pipelines set since = since - interval '2 seconds'`)
	enter := func(stage string) {
		s.call(t, "crm.item.update", map[string]any{"entityTypeId": 1046, "id": id, "fields": map[string]any{"stageId": stage}})
		s.run(t)
		s.rules(t)
		s.rules(t) // nothing twice
	}
	emails := func(key string) int {
		return get[int](t, s.env, `select count(*) from app.jobs where kind = 'crm.email' and payload->>'key' = $1 and (payload->>'dealId')::bigint = $2`, key, id)
	}
	enter("DT1046_31:NEW")
	if got := get[string](t, s.env, `select coalesce(fields->>'UF_CRM_11_1792015721520', '') from app.crm_records where entity_type_id = 1046 and id = $1`, id); got != "2591" {
		t.Errorf("visa class %q, want 2591 Шилдэг магадлан", got)
	}
	if emails("1046-465-0") != 1 || emails("1046-465-2") != 0 {
		t.Errorf("documents e-mails: top %d, paper %d; want 1 and 0", emails("1046-465-0"), emails("1046-465-2"))
	}
	enter("DT1046_31:SUCCESS")
	if emails("1046-473-0") != 1 {
		t.Errorf("congratulations e-mails: %d", emails("1046-473-0"))
	}
	s.work(t)
	var list struct {
		Items []map[string]any `json:"items"`
	}
	if err := s.Deps.Bitrix.Call(ctx, "crm.item.list", map[string]any{"entityTypeId": 1068, "filter": map[string]any{"categoryId": 65}}, &list); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, it := range list.Items {
		if strings.HasPrefix(fmt.Sprint(it["title"]), "Ajou") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("ЭДҮЛАЙН ОЮУТНУУД master's items for the student: %d, want 1", n)
	}
}
