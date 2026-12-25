package crmsync_test

import (
	"context"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
)

// D4 "1. СУРГУУЛЬ" as code (crm/robots_d4_school.go): a Sungshin student in round 2 of the December 2026 intake
// entering 1.0 gets the school's interview, payment type and dormitory room, the contract e-mail and goes on to 1.1;
// there the D4 UNIVERSITY ID table gives SUNGSHIN-…-R2, whose ИХ СУРГУУЛИЙН МЭДЭЭЛЭЛ row gives the deadlines. A
// student at a school with no ID gets the to-do once the minute's pause is over.
func TestCodePipelineD4School(t *testing.T) {
	s := openSaver(t, "", func(c *config.Config) { c.CRMRules = "all" })
	s.Exec(t, `truncate app.crm_rule_entries, app.crm_rule_runs, app.crm_rule_state, app.crm_rule_pipelines, app.crm_bizproc_steps, app.staff_todos`)
	ctx := context.Background()
	add := func(et int, fields map[string]any) int64 {
		var made struct {
			Item struct {
				ID int64 `json:"id"`
			} `json:"item"`
		}
		if err := s.Deps.Bitrix.Call(ctx, "crm.item.add", map[string]any{"entityTypeId": et, "useOriginalUfNames": "Y", "fields": fields}, &made); err != nil {
			t.Fatal(err)
		}
		return made.Item.ID
	}
	add(1056, map[string]any{"title": "test Claude D4 info", "UF_CRM_15_1789390262": "SUNGSHIN-D4-2026-12-R2",
		"UF_CRM_15_1789390878": "2026-10-01"})
	student := func(school string) int64 {
		return add(1042, map[string]any{"title": "test Claude D4 school", "categoryId": 19, "stageId": "DT1042_19:FAIL",
			"assignedById": 5, "UF_CRM_9_1787655637": school, "UF_CRM_9_1787546688": "669", "UF_CRM_9_1788071172": "453",
			"UF_CRM_9_1788697631068": "1823"})
	}
	// Sungshin's visa type and first dates, as staff type them on the school's page.
	info := get[string](t, s.env, `select id::text from app.school_info where 611 = any(bitrix_ids)`)
	s.Exec(t, `insert into app.school_info_sections (info_id, team, section, value) values ($1, 'd4mn', 'visa', '{"types": {"*": "group"}}')
		on conflict (info_id, team, section) do update set value = excluded.value`, info)
	s.Exec(t, `update app.school_info_sections set value = jsonb_set(value, '{rounds,1,dates}', '{"classes": "2026-12-07"}') where info_id = $1 and section = 'rounds'`, info)
	t.Cleanup(func() {
		s.Exec(t, `delete from app.school_info_sections where info_id = $1 and team = 'd4mn' and section = 'visa'`, info)
	})
	sungshin, other := student("611"), student("631")
	s.run(t)
	s.rules(t)
	s.json(t, "PUT", "/admin/v1/crm/automation/1042-19", map[string]any{"mode": "on"}, nil)
	if err := s.Deps.Bitrix.Call(t.Context(), "demo.copyRobots.off", map[string]any{}, nil); err != nil { // Bitrix24's copy robots are off
		t.Fatal(err)
	}
	s.Exec(t, `update app.crm_rule_pipelines set since = since - interval '2 seconds'`)
	for _, id := range []int64{sungshin, other} {
		s.call(t, "crm.item.update", map[string]any{"entityTypeId": 1042, "id": id, "fields": map[string]any{"stageId": "DT1042_19:NEW"}})
	}
	s.run(t)
	s.rules(t) // 1.0, which moves on to 1.1
	s.rules(t) // 1.1
	s.rules(t) // nothing twice
	field := func(id int64, k string) string {
		return get[string](t, s.env, `select coalesce(fields->>$2, '') from app.crm_records where entity_type_id = 1042 and id = $1`, id, k)
	}
	emails := func(id int64, key string) int {
		return get[int](t, s.env, `select count(*) from app.jobs where kind = 'crm.email' and payload->>'key' = $1 and (payload->>'dealId')::bigint = $2`, key, id)
	}
	todos := func(id int64) int {
		return get[int](t, s.env, `select count(*) from app.staff_todos where item_id = $1 and bitrix_user_id = 5`, id)
	}
	// 1.0's interview and dormitory room are overwritten on 1.1 from the school's row (empty here), as in Bitrix24, so
	// they are checked in the steps 1.0 wrote.
	note := func(id int64, step string) string {
		return get[string](t, s.env, `select coalesce(max(note), '') from app.crm_bizproc_steps where item_id = $1 and step = $2`, id, step)
	}
	if n := note(sungshin, "361:interview"); !strings.Contains(n, "1681") {
		t.Errorf("Sungshin interview step %q, want 1681 Ярилцлагагүй", n)
	}
	if n := note(sungshin, "361:dorm-room"); !strings.Contains(n, "1965") {
		t.Errorf("Sungshin dormitory step %q, want 1965 Хүрэлцээ сайн", n)
	}
	if n := note(other, "361:dorm-room"); !strings.Contains(n, "1967") {
		t.Errorf("school 631 dormitory step %q, want 1967 Хүрэлцээ бага", n)
	}
	for k, want := range map[string]string{
		"UF_CRM_9_1788073911":    "1719", // Цаас
		"UF_CRM_9_1789392827330": "SUNGSHIN-D4-2026-12-R2",
		"UF_CRM_9_1789662424167": "1987", // the school's visa type, without anyone choosing it
		"stageId":                "DT1042_19:UC_RSS1BZ",
	} {
		if got := field(sungshin, k); got != want {
			t.Errorf("Sungshin %s = %q, want %q", k, got, want)
		}
	}
	if got := field(sungshin, "UF_CRM_9_1789396756712"); !strings.HasPrefix(got, "2026-12-07") {
		t.Errorf("classes start %q, want 2026-12-07 from the school's page", got)
	}
	if got := field(other, "UF_CRM_9_1789662424167"); got != "" {
		t.Errorf("a school without a visa type gave %q", got)
	}
	if got := field(sungshin, "UF_CRM_9_1789392201838"); !strings.HasPrefix(got, "2026-10-01") {
		t.Errorf("documents deadline %q, want 2026-10-01 from the school's row", got)
	}
	if emails(sungshin, "1042-361-0") != 1 || emails(sungshin, "1042-593-0") != 1 {
		t.Errorf("e-mails: contract %d, documents %d; want 1 and 1", emails(sungshin, "1042-361-0"), emails(sungshin, "1042-593-0"))
	}
	if todos(sungshin) != 0 || todos(other) != 0 {
		t.Fatalf("to-dos before the pause: %d and %d", todos(sungshin), todos(other))
	}
	s.Exec(t, `update app.crm_bizproc_steps set due_at = now() - interval '1 minute' where status = 'waiting'`)
	s.rules(t)
	if todos(sungshin) != 0 || todos(other) != 1 {
		t.Errorf("to-dos after the pause: Sungshin %d (has an ID), school 631 %d (none); want 0 and 1", todos(sungshin), todos(other))
	}
}

// D4 "5. СОЛОНГОС ДУГААР" as code (crm/robots_d4_phone.go): 5.1 gives the responsible person a to-do; ТӨЛСӨН sends
// the e-mail once the number is in.
func TestCodePipelineD4Phone(t *testing.T) {
	s := openSaver(t, "", func(c *config.Config) { c.CRMRules = "all" })
	s.Exec(t, `truncate app.crm_rule_entries, app.crm_rule_runs, app.crm_rule_state, app.crm_rule_pipelines, app.crm_bizproc_steps, app.staff_todos`)
	ctx := context.Background()
	var made struct {
		Item struct {
			ID int64 `json:"id"`
		} `json:"item"`
	}
	if err := s.Deps.Bitrix.Call(ctx, "crm.item.add", map[string]any{"entityTypeId": 1042, "useOriginalUfNames": "Y", "fields": map[string]any{
		"title": "test Claude D4 phone", "categoryId": 47, "stageId": "DT1042_47:FAIL", "assignedById": 5}}, &made); err != nil {
		t.Fatal(err)
	}
	id := made.Item.ID
	s.run(t)
	s.rules(t)
	s.json(t, "PUT", "/admin/v1/crm/automation/1042-47", map[string]any{"mode": "on"}, nil)
	if err := s.Deps.Bitrix.Call(t.Context(), "demo.copyRobots.off", map[string]any{}, nil); err != nil { // Bitrix24's copy robots are off
		t.Fatal(err)
	}
	s.Exec(t, `update app.crm_rule_pipelines set since = since - interval '2 seconds'`)
	enter := func(fields map[string]any) {
		s.call(t, "crm.item.update", map[string]any{"entityTypeId": 1042, "id": id, "fields": fields})
		s.run(t)
		s.rules(t)
		s.rules(t) // nothing twice
	}
	enter(map[string]any{"stageId": "DT1042_47:NEW"})
	if n := get[int](t, s.env, `select count(*) from app.staff_todos where item_id = $1 and bitrix_user_id = 5`, id); n != 1 {
		t.Errorf("to-dos: %d, want 1", n)
	}
	enter(map[string]any{"stageId": "DT1042_47:SUCCESS", "UF_CRM_9_KR_NUMBER": "010-1234-5678"})
	if n := get[int](t, s.env, `select count(*) from app.jobs where kind = 'crm.email' and payload->>'key' = '1042-705-0' and (payload->>'dealId')::bigint = $1`, id); n != 1 {
		t.Errorf("number e-mails: %d, want 1", n)
	}
}
