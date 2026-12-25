package crmsync_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
)

// d4 is a test of one SPA 1042 pipeline written as code (crm/robots_d4_*.go).
type d4 struct {
	s  saver
	id int64
}

func openD4(t *testing.T, pipeline string, category int, stage string, fields map[string]any) d4 {
	s := openSaver(t, "", func(c *config.Config) { c.CRMRules = "all" })
	s.Exec(t, `truncate app.crm_rule_entries, app.crm_rule_runs, app.crm_rule_state, app.crm_rule_pipelines, app.crm_bizproc_steps, app.staff_todos`)
	var made struct {
		Item struct {
			ID int64 `json:"id"`
		} `json:"item"`
	}
	f := map[string]any{"title": "test Claude " + pipeline, "categoryId": category, "stageId": stage, "assignedById": 5}
	for k, v := range fields {
		f[k] = v
	}
	if err := s.Deps.Bitrix.Call(context.Background(), "crm.item.add", map[string]any{"entityTypeId": 1042, "useOriginalUfNames": "Y", "fields": f}, &made); err != nil {
		t.Fatal(err)
	}
	s.run(t)
	s.rules(t)
	s.json(t, "PUT", "/admin/v1/crm/automation/"+pipeline, map[string]any{"mode": "on"}, nil)
	if err := s.Deps.Bitrix.Call(t.Context(), "demo.copyRobots.off", map[string]any{}, nil); err != nil { // Bitrix24's copy robots are off
		t.Fatal(err)
	}
	s.Exec(t, `update app.crm_rule_pipelines set since = since - interval '2 seconds'`)
	return d4{s: s, id: made.Item.ID}
}

// update changes the record in Bitrix24 and sweeps twice (nothing is done twice).
func (d d4) update(t *testing.T, fields map[string]any) {
	d.s.call(t, "crm.item.update", map[string]any{"entityTypeId": 1042, "id": d.id, "useOriginalUfNames": "Y", "fields": fields})
	d.sweep(t)
}

func (d d4) sweep(t *testing.T) {
	d.s.run(t)
	d.s.rules(t)
	d.s.rules(t)
}

func (d d4) emails(t *testing.T, key string) int {
	return get[int](t, d.s.env, `select count(*) from app.jobs where kind = 'crm.email' and payload->>'key' = $1 and (payload->>'dealId')::bigint = $2`, key, d.id)
}

func (d d4) field(t *testing.T, code string) string {
	return get[string](t, d.s.env, `select coalesce(fields->>$2, '') from app.crm_records where entity_type_id = 1042 and id = $1`, d.id, code)
}

func (d d4) todos(t *testing.T) int {
	return get[int](t, d.s.env, `select count(*) from app.staff_todos where item_id = $1 and bitrix_user_id = 5`, d.id)
}

// items lists Bitrix24 items of a pipeline whose title starts with prefix.
func (d d4) items(t *testing.T, et, category int, prefix string) []map[string]any {
	d.s.work(t)
	var list struct {
		Items []map[string]any `json:"items"`
	}
	if err := d.s.Deps.Bitrix.Call(context.Background(), "crm.item.list", map[string]any{"entityTypeId": et, "filter": map[string]any{"categoryId": category}}, &list); err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	for _, it := range list.Items {
		if strings.HasPrefix(fmt.Sprint(it["title"]), prefix) {
			out = append(out, it)
		}
	}
	return out
}

// 2. VISA (crm/robots_d4_visa.go): 2.1 sends the invitation visa's property e-mail once and its documents e-mail; a
// class changed later doesn't send another (Bitrix24 checks once). ВИЗ ГАРСАН sends the ticket e-mail once (2.5 then
// doesn't) and copies the student into 3. СОЛОНГОС ЯВАХ.
func TestCodePipelineD4Visa(t *testing.T) {
	d := openD4(t, "1042-21", 21, "DT1042_21:FAIL", map[string]any{"UF_CRM_9_1789662424167": "1989"})
	d.update(t, map[string]any{"stageId": "DT1042_21:NEW"})
	if d.emails(t, "1042-477-0") != 1 || d.emails(t, "1042-477-3") != 1 || d.field(t, "UF_CRM_9_PROPERTY_MAIL_SENT") != "Y" {
		t.Errorf("2.1, invitation: property %d, documents %d, flag %q; want 1, 1, Y", d.emails(t, "1042-477-0"), d.emails(t, "1042-477-3"), d.field(t, "UF_CRM_9_PROPERTY_MAIL_SENT"))
	}
	d.update(t, map[string]any{"UF_CRM_9_1789662424167": "1987"})
	if n := d.emails(t, "1042-477-1"); n != 0 {
		t.Errorf("class changed after entering 2.1: %d top-invite e-mails, want 0", n)
	}
	d.update(t, map[string]any{"stageId": "DT1042_21:SUCCESS"})
	if d.emails(t, "1042-485-0") != 1 || d.emails(t, "1042-485-1") != 1 || d.field(t, "UF_CRM_9_TICKET_MAIL_SENT") != "Y" {
		t.Errorf("ВИЗ ГАРСАН: visa %d, ticket %d e-mails, flag %q", d.emails(t, "1042-485-0"), d.emails(t, "1042-485-1"), d.field(t, "UF_CRM_9_TICKET_MAIL_SENT"))
	}
	if d.field(t, "UF_CRM_9_1790885173167") == "" {
		t.Error("ВИЗ ГАРСАН: no visa date")
	}
	if got := d.items(t, 1042, 41, "test Claude 1042-21"); len(got) != 1 || fmt.Sprint(got[0]["stageId"]) != "DT1042_41:PREPARATION" {
		t.Errorf("copies in 3. СОЛОНГОС ЯВАХ: %v, want one at 3.1", got)
	}
	d.update(t, map[string]any{"stageId": "DT1042_21:UC_PPYECO"})
	if n := d.emails(t, "1042-511-0"); n != 0 {
		t.Errorf("2.5 after the ticket e-mail: %d, want 0", n)
	}
}

// 3. СОЛОНГОС ЯВАХ (crm/robots_d4_going.go): 3.1 without the ticket file gives the to-do, not the e-mail; the day
// before the flight it moves to 3.2.1, which sends the pick-up advice and, the day after the flight, the arrival
// to-do once.
func TestCodePipelineD4Going(t *testing.T) {
	flight := time.Now().Add(72 * time.Hour).Format(time.RFC3339)
	d := openD4(t, "1042-41", 41, "DT1042_41:FAIL", map[string]any{"UF_CRM_9_1788082672": flight, "UF_CRM_9_1788082718": "1737"})
	waiting := func() int {
		return get[int](t, d.s.env, `select count(*) from app.crm_bizproc_steps where item_id = $1 and status = 'waiting'`, d.id)
	}
	d.update(t, map[string]any{"stageId": "DT1042_41:PREPARATION"})
	if d.todos(t) != 1 || d.emails(t, "1042-531-0") != 0 || waiting() != 1 {
		t.Fatalf("3.1 without the ticket: %d to-dos, %d e-mails, %d pauses; want 1, 0, 1", d.todos(t), d.emails(t, "1042-531-0"), waiting())
	}
	if got := d.field(t, "stageId"); got != "DT1042_41:PREPARATION" {
		t.Fatalf("moved before the day before the flight: %s", got)
	}
	d.s.Exec(t, `update app.crm_bizproc_steps set due_at = now() - interval '1 minute' where status = 'waiting'`)
	d.sweep(t)
	d.sweep(t) // the new stage's entry
	if got := d.field(t, "stageId"); got != "DT1042_41:UC_605N4R" {
		t.Fatalf("after the pause: stage %s, want 3.2.1", got)
	}
	if d.emails(t, "1042-649-0") != 1 || d.emails(t, "1042-649-1") != 0 || waiting() != 1 {
		t.Fatalf("3.2.1 with pick-up: %d, without %d e-mails, %d pauses; want 1, 0, 1", d.emails(t, "1042-649-0"), d.emails(t, "1042-649-1"), waiting())
	}
	d.s.Exec(t, `update app.crm_bizproc_steps set due_at = now() - interval '1 minute' where status = 'waiting'`)
	d.sweep(t)
	if d.todos(t) != 2 || d.field(t, "UF_CRM_9_ARRIVAL_NOTIFIED") != "Y" {
		t.Errorf("the day after the flight: %d to-dos, flag %q; want 2 and Y", d.todos(t), d.field(t, "UF_CRM_9_ARRIVAL_NOTIFIED"))
	}
}

// 4. СОЛОНГОСТ БАЙГАА ОЮУТНУУД (crm/robots_d4_in_korea.go): 1-р улирал marks the deposit held (a property contract)
// and the student active; 2-р улирал makes nothing: the degree deal in ҮНДСЭН АНГИ (kr) is made when staff say so.
func TestCodePipelineD4InKorea(t *testing.T) {
	d := openD4(t, "1042-43", 43, "DT1042_43:FAIL", map[string]any{"UF_CRM_9_1788077676": "1733"})
	d.update(t, map[string]any{"stageId": "DT1042_43:NEW"})
	if d.field(t, "UF_CRM_9_1790892501690") != "2185" || d.field(t, "UF_CRM_9_1790892467346") != "2177" {
		t.Errorf("1-р улирал: deposit %q, status %q; want 2185 and 2177", d.field(t, "UF_CRM_9_1790892501690"), d.field(t, "UF_CRM_9_1790892467346"))
	}
	d.update(t, map[string]any{"stageId": "DT1042_43:UC_B2PLD6"})
	d.s.work(t)
	degree := func() map[string]any {
		var list struct {
			Items []map[string]any `json:"items"`
		}
		if err := d.s.Deps.Bitrix.Call(context.Background(), "crm.item.list", map[string]any{"entityTypeId": 2,
			"filter": map[string]any{"categoryId": 9, "stageId": "C9:UC_GUHVWY", "assignedById": 47}, "order": map[string]any{"id": "desc"}}, &list); err != nil {
			t.Fatal(err)
		}
		for _, it := range list.Items {
			if strings.HasSuffix(fmt.Sprint(it["title"]), "- Эдүлайн оюутан") {
				return it
			}
		}
		return nil
	}
	if made := degree(); made != nil {
		t.Errorf("term 2 made a degree deal by itself: %v", made)
	}
	var contact struct {
		Item struct {
			ID int64 `json:"id"`
		} `json:"item"`
	}
	if err := d.s.Deps.Bitrix.Call(t.Context(), "crm.item.add", map[string]any{"entityTypeId": 3, "fields": map[string]any{"name": "Улирал", "lastName": "Test"}}, &contact); err != nil {
		t.Fatal(err)
	}
	d.update(t, map[string]any{"contactId": contact.Item.ID})
	d.s.json(t, "POST", fmt.Sprintf("/admin/v1/crm/flow/d4/%d/to-d2", d.id), nil, nil)
	made := degree()
	if made == nil || fmt.Sprint(made["UF_CRM_1779951164"]) != "1833" {
		t.Errorf("degree deal: %v", made)
	}
}

// 2.2.1. ЦАХИМ БУС - ҮЛ ХӨДЛӨХ (and 1.6.2): our app makes the training contract and the property pledge from our own
// templates, once; staff see them on the card and open them by link.
func TestCodePipelineD4Documents(t *testing.T) {
	d := openD4(t, "1042-21", 21, "DT1042_21:FAIL", map[string]any{"UF_CRM_9_1788075919": "D4-77"})
	d.s.Exec(t, `delete from app.crm_documents where entity_type_id = 1042 and item_id = $1`, d.id)
	d.update(t, map[string]any{"stageId": "DT1042_21:CLIENT"})
	d.sweep(t)
	if n := get[int](t, d.s.env, `select count(*) from app.crm_documents where entity_type_id = 1042 and item_id = $1`, d.id); n != 2 {
		t.Fatalf("documents at 2.2.1: %d, want 2 (made once)", n)
	}
	var list struct {
		Items []struct {
			ID         int64  `json:"id"`
			TemplateID string `json:"templateId"`
			Title      string `json:"title"`
		} `json:"items"`
	}
	d.s.json(t, "GET", fmt.Sprintf("/admin/v1/crm/record/1042/%d/made-documents", d.id), nil, &list)
	if len(list.Items) != 2 {
		t.Fatalf("made-documents: %+v", list.Items)
	}
	w := d.s.Do(t, "GET", fmt.Sprintf("/admin/v1/crm/documents/%d/pdf", list.Items[0].ID), d.s.tok, nil)
	if w.Code != 302 || w.Header().Get("Location") == "" {
		t.Errorf("open: %d %s", w.Code, w.Body.String())
	}
	if w := d.s.Do(t, "GET", "/admin/v1/crm/documents/999999999/pdf", d.s.tok, nil); w.Code != 404 {
		t.Errorf("no such document: %d", w.Code)
	}
}
