package crmsync_test

import (
	"testing"
	"time"
)

// The four workflows that start on a change (crm/robots_on_change.go): off they do nothing, on they act once, and
// what Bitrix24's own workflow has done (its flags) isn't done again.
func TestWorkflowsOnChange(t *testing.T) {
	l := openRobotLab(t)
	at := func(days int) string {
		return time.Now().AddDate(0, 0, days).UTC().Truncate(time.Second).Format(time.RFC3339)
	}
	set := func(et int, id int64, fields map[string]any) {
		t.Helper()
		l.s.call(t, "crm.item.update", map[string]any{"entityTypeId": et, "id": id, "useOriginalUfNames": "Y", "fields": fields})
		l.s.run(t)
		l.s.rules(t)
		l.s.rules(t)
	}
	due := func(id int64) {
		t.Helper()
		l.s.Exec(t, `update app.crm_bizproc_steps set due_at = now() - interval '1 minute' where item_id = $1 and status = 'waiting'`, id)
		l.s.rules(t)
		l.s.rules(t)
	}
	d2 := func(title, stage string, category int) int64 {
		return l.add(t, 1046, map[string]any{"title": title, "categoryId": category, "stageId": stage, "assignedById": 5})
	}
	fee, free, sent := d2("test Claude fee", "DT1046_31:PREPARATION", 31), d2("test Claude free", "DT1046_31:PREPARATION", 31), d2("test Claude sent", "DT1046_31:PREPARATION", 31)
	talk, early, number := d2("test Claude talk", "DT1046_25:CLIENT", 25), d2("test Claude early", "DT1046_25:CLIENT", 25), d2("test Claude number", "DT1046_31:PREPARATION", 31)
	d4 := l.add(t, 1042, map[string]any{"title": "test Claude d4", "categoryId": 19, "stageId": "DT1042_19:UC_0CK6X6", "assignedById": 5})

	// Off: nothing, whatever changes.
	set(1046, early, map[string]any{"UF_CRM_11_INTERVIEW_AT": at(5)})
	if n := get[int](t, l.s.env, `select count(*) from app.crm_bizproc_steps where template_id in (713, 715, 723, 725)`); n != 0 {
		t.Fatalf("off, but %d steps", n)
	}

	// Preview: written down, nothing changed.
	l.s.json(t, "PUT", "/admin/v1/crm/automation/1046-wf713", map[string]any{"mode": "preview"}, nil)
	l.s.Exec(t, `update app.crm_rule_pipelines set since = since - interval '2 seconds'`)
	set(1046, fee, map[string]any{"UF_CRM_11_1792015589588": "2585"})
	if l.emails(t, fee, "1046-713-0") != 0 || l.field(t, 1046, fee, "UF_CRM_11_MEDIATION_INV_SENT") != "" {
		t.Fatal("preview changed something")
	}
	time.Sleep(1100 * time.Millisecond) // Bitrix24's times are whole seconds
	for _, k := range []string{"1046-wf713", "1046-wf715", "1046-wf723", "1042-wf725"} {
		l.on(t, k)
	}
	l.s.Exec(t, `update app.crm_rule_pipelines set since = now()`)
	time.Sleep(1100 * time.Millisecond)

	// 713: the invoice e-mail once and the flag; nothing to pay: only the flag; sent by Bitrix24: nothing.
	set(1046, fee, map[string]any{"title": "test Claude fee 2"})
	set(1046, free, map[string]any{"UF_CRM_11_1792015589588": "2589"})
	set(1046, sent, map[string]any{"UF_CRM_11_1792015589588": "2585", "UF_CRM_11_MEDIATION_INV_SENT": "Y"})
	if a, b, c := l.emails(t, fee, "1046-713-0"), l.emails(t, free, "1046-713-0"), l.emails(t, sent, "1046-713-0"); a != 1 || b != 0 || c != 0 {
		t.Errorf("fee e-mails %d %d %d, want 1 0 0", a, b, c)
	}
	if l.field(t, 1046, fee, "UF_CRM_11_MEDIATION_INV_SENT") != "Y" || l.field(t, 1046, free, "UF_CRM_11_MEDIATION_INV_SENT") != "Y" {
		t.Error("the sent flag isn't set")
	}

	// 715: a day before, the e-mail; a day after, the to-do. A moved interview starts again, the old day is dropped.
	set(1046, talk, map[string]any{"UF_CRM_11_INTERVIEW_AT": at(5)})
	if l.emails(t, talk, "1046-715-0") != 0 {
		t.Error("reminded five days before")
	}
	set(1046, talk, map[string]any{"UF_CRM_11_INTERVIEW_AT": at(9)})
	due(talk)
	if n := l.emails(t, talk, "1046-715-0"); n != 1 {
		t.Errorf("interview e-mails %d, want 1", n)
	}
	due(talk)
	if n := l.todos(t, talk, 5); n != 1 {
		t.Errorf("interview to-dos %d, want 1", n)
	}
	// Moved on before the day: no e-mail. (Its date was there before the switch: not ours until it changes.)
	if l.field(t, 1046, early, "UF_CRM_11_INTERVIEW_REMIND") != "" {
		t.Error("a record nobody touched since the switch was picked up")
	}
	set(1046, early, map[string]any{"UF_CRM_11_INTERVIEW_AT": at(6)})
	set(1046, early, map[string]any{"stageId": "DT1046_25:UC_EP0QW9"})
	due(early)
	due(early)
	if l.emails(t, early, "1046-715-0") != 0 || l.todos(t, early, 5) != 0 {
		t.Error("reminded about an interview the student is past")
	}

	// 723: one copy in 3. СОЛОНГОС ДУГААР.
	set(1046, number, map[string]any{"UF_CRM_11_KR_NUM_WANT": "Y"})
	l.s.work(t)
	l.s.run(t)
	l.s.rules(t)
	l.s.work(t)
	n := 0
	for _, it := range l.items(t, 1046, 37) {
		if it["title"] == "test Claude number" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("Korean number items %d, want 1", n)
	}

	// 725: the test date once; the dormitory invoice once, and the to-do only while no receipt is there.
	set(1042, d4, map[string]any{"UF_CRM_9_LEVEL_TEST_AT": at(4)})
	set(1042, d4, map[string]any{"UF_CRM_9_LEVEL_TEST_AT": at(6)})
	if n := l.emails(t, d4, "1042-725-0"); n != 1 {
		t.Errorf("placement test e-mails %d, want 1", n)
	}
	l.s.Exec(t, `insert into app.crm_files (id, entity_type_id, item_id, field, filename, content_type, object_key, size)
		values (gen_random_uuid(), 1042, $1, 'UF_CRM_9_DORM_INVOICE', 'invoice.pdf', 'application/pdf', 'crm/test-dorm-invoice', 10)`, d4)
	set(1042, d4, map[string]any{"UF_CRM_9_DORM_DEADLINE": at(3)[:10]})
	if n := l.emails(t, d4, "1042-725-1"); n != 1 {
		t.Errorf("dormitory invoice e-mails %d, want 1", n)
	}
	due(d4)
	if n := l.todos(t, d4, 5); n != 1 {
		t.Errorf("unpaid dormitory to-dos %d, want 1", n)
	}

	// They are listed in Settings → Automation with what they did.
	var list struct {
		Pipelines []struct {
			Pipeline string         `json:"pipeline"`
			Mode     string         `json:"mode"`
			LastWeek map[string]int `json:"lastWeek"`
		} `json:"pipelines"`
	}
	l.s.json(t, "GET", "/admin/v1/crm/automation", nil, &list)
	seen := 0
	for _, p := range list.Pipelines {
		if len(p.Pipeline) > 5 && p.Pipeline[5:7] == "wf" {
			seen++
			if p.Mode != "on" || p.LastWeek["done"] == 0 {
				t.Errorf("%s: %+v", p.Pipeline, p)
			}
		}
	}
	if seen != 4 {
		t.Errorf("%d workflows listed, want 4", seen)
	}
}
