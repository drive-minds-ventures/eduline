package crmsync_test

import (
	"context"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
)

// SPA 1046 pipelines written as code (crm/robots_d2mn_school.go, robots_d2mn_phone.go): 1. СУРГУУЛЬ's university
// table drives 1.0 (the school's address, then on to 1.1), 1.4 (no interview: on to 1.5) and 1.6 (the university
// option, with Sungshin fixed); 3. СОЛОНГОС ДУГААР gives the responsible person a to-do.
func TestCodePipelinesD2MNSchoolAndPhone(t *testing.T) {
	s := openSaver(t, "", func(c *config.Config) { c.CRMRules = "all" })
	s.Exec(t, `truncate app.crm_rule_entries, app.crm_rule_runs, app.crm_rule_state, app.crm_rule_pipelines, app.crm_bizproc_steps, app.staff_todos`)
	ctx := context.Background()
	add := func(title string, category int, stage string, fields map[string]any) int64 {
		var made struct {
			Item struct {
				ID int64 `json:"id"`
			} `json:"item"`
		}
		f := map[string]any{"title": title, "categoryId": category, "stageId": stage, "assignedById": 5}
		for k, v := range fields {
			f[k] = v
		}
		if err := s.Deps.Bitrix.Call(ctx, "crm.item.add", map[string]any{"entityTypeId": 1046, "useOriginalUfNames": "Y", "fields": f}, &made); err != nil {
			t.Fatal(err)
		}
		return made.Item.ID
	}
	enter := func(id int64, stage string) {
		s.call(t, "crm.item.update", map[string]any{"entityTypeId": 1046, "id": id, "fields": map[string]any{"stageId": stage}})
		s.run(t)
		s.rules(t)
		s.rules(t) // nothing twice
	}
	field := func(id int64, k string) string {
		return get[string](t, s.env, `select coalesce(fields->>$2, '') from app.crm_records where entity_type_id = 1046 and id = $1`, id, k)
	}
	emails := func(id int64, key string) int {
		return get[int](t, s.env, `select count(*) from app.jobs where kind = 'crm.email' and payload->>'key' = $1 and (payload->>'dealId')::bigint = $2`, key, id)
	}

	// Made before the switch: entering their first stage is not ours.
	ajou := add("test Claude ajou", 25, "DT1046_25:UC_67QD00", map[string]any{"UF_CRM_11_1785641792": "237"})         // Ajou, 2nd choice
	sungshin := add("test Claude sungshin", 25, "DT1046_25:UC_67QD00", map[string]any{"UF_CRM_11_1785406270": "203"}) // Sungshin
	sunmoon := add("test Claude sunmoon", 25, "DT1046_25:UC_67QD00", map[string]any{"UF_CRM_11_1785641852": "365"})   // Sunmoon, 4th choice
	snu := add("test Claude snu", 25, "DT1046_25:UC_67QD00", map[string]any{"UF_CRM_11_1785641824": "323", "UF_CRM_11_1788612375": "717"})
	kim := add("test Claude kim", 25, "DT1046_25:UC_67QD00", map[string]any{"UF_CRM_11_1785406270": "163", "UF_CRM_11_1788612375": "717"})
	phone := add("test Claude phone", 37, "DT1046_37:SUCCESS", nil)
	s.run(t)
	s.rules(t)
	for _, p := range []string{"1046-25", "1046-37"} {
		s.json(t, "PUT", "/admin/v1/crm/automation/"+p, map[string]any{"mode": "on"}, nil)
		if err := s.Deps.Bitrix.Call(t.Context(), "demo.copyRobots.off", map[string]any{}, nil); err != nil { // Bitrix24's copy robots are off
			t.Fatal(err)
		}
	}
	s.Exec(t, `update app.crm_rule_pipelines set since = since - interval '2 seconds'`)

	// 1.0: Ajou's office and address, then on to 1.1 and its e-mail.
	enter(ajou, "DT1046_25:NEW")
	if got := field(ajou, "UF_CRM_11_1786946324"); got != "아주대학교 유학생입학팀" {
		t.Errorf("Ajou office %q", got)
	}
	if got := field(ajou, "stageId"); got != "DT1046_25:UC_DGBEVJ" {
		t.Errorf("after 1.0: stage %q, want 1.1 DT1046_25:UC_DGBEVJ", got)
	}
	s.run(t)
	s.rules(t)
	if n := emails(ajou, "1046-665-0"); n != 1 {
		t.Errorf("1.1 documents e-mails: %d, want 1", n)
	}

	// 1.6: the university option; Sungshin and Sunmoon each get their own (Bitrix24 gave Sungshin none).
	for _, c := range []struct {
		id   int64
		want string
	}{{sungshin, "2563"}, {sunmoon, "2565"}} {
		enter(c.id, "DT1046_25:UC_N5RWDO")
		if got := field(c.id, "UF_CRM_11_1792010235851"); got != c.want {
			t.Errorf("item %d: university %q, want %s", c.id, got, c.want)
		}
		if n := emails(c.id, "1046-449-0"); n != 1 {
			t.Errorf("item %d: tuition e-mails %d, want 1", c.id, n)
		}
	}

	// 1.4: SNU bachelor's has no interview: on to 1.5 without the interview e-mail; Ajou has one.
	enter(snu, "DT1046_25:CLIENT")
	if got := field(snu, "stageId"); got != "DT1046_25:UC_EP0QW9" || emails(snu, "1046-383-0") != 0 {
		t.Errorf("SNU at 1.4: stage %q, %d interview e-mails; want 1.5 and none", got, emails(snu, "1046-383-0"))
	}
	enter(kim, "DT1046_25:CLIENT")
	if got := field(kim, "stageId"); got != "DT1046_25:CLIENT" || emails(kim, "1046-383-0") != 1 {
		t.Errorf("Ajou at 1.4: stage %q, %d interview e-mails; want to stay and 1", got, emails(kim, "1046-383-0"))
	}

	// 3. СОЛОНГОС ДУГААР: a to-do for the responsible person, once.
	enter(phone, "DT1046_37:NEW")
	if n := get[int](t, s.env, `select count(*) from app.staff_todos where item_id = $1 and bitrix_user_id = 5`, phone); n != 1 {
		t.Errorf("phone to-dos: %d, want 1", n)
	}
}
