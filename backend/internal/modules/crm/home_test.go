package crm_test

import (
	"slices"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

func TestMyWork(t *testing.T) {
	e := open(t)
	_, _, noBitrix := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	out := decode[map[string]any](t, e.do(t, "GET", "/admin/v1/crm/mywork", noBitrix, nil), 200)
	if out["needsUser"] != true {
		t.Fatalf("no Bitrix24 user: %v", out)
	}
	id, _, tok := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	e.Exec(t, `update app.staff_members set bitrix_user_id = 10 where account_id = $1`, id)
	w := decode[struct {
		Rows []struct {
			ID      int64                `json:"id"`
			Next    *struct{ ID string } `json:"next"`
			Missing []string             `json:"missing"`
			Stale   bool                 `json:"stale"`
		} `json:"rows"`
		Tasks []struct {
			ID    int64  `json:"id"`
			Title string `json:"title"`
			Crm   []any  `json:"crm"`
		} `json:"tasks"`
	}](t, e.do(t, "GET", "/admin/v1/crm/mywork", tok, nil), 200)
	if len(w.Rows) != 1 || w.Rows[0].ID != 101 || w.Rows[0].Next == nil || w.Rows[0].Missing == nil || w.Rows[0].Stale {
		t.Fatalf("my work rows: %+v", w.Rows)
	}
	if len(w.Tasks) != 1 || w.Tasks[0].ID != 77 || len(w.Tasks[0].Crm) != 1 {
		t.Fatalf("tasks: %+v", w.Tasks)
	}
}

func TestCheer(t *testing.T) {
	e := open(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	c := decode[struct {
		Wins []struct {
			Key, First, Milestone, Dest string
			Mine                        bool
		} `json:"wins"`
		Helped struct {
			Count int    `json:"count"`
			Scope string `json:"scope"`
		} `json:"helped"`
	}](t, e.do(t, "GET", "/admin/v1/crm/cheer", admin, nil), 200)
	if len(c.Wins) != 1 || c.Wins[0].Key != "2:104" || c.Wins[0].First != "Сараа" || c.Wins[0].Milestone != "contract" || c.Wins[0].Dest != "KR" {
		t.Fatalf("wins: %+v", c.Wins)
	}
	// Admin, no team: everyone's students together (two contacts across the fake deals), never a ranking.
	if c.Helped.Scope != "all" || c.Helped.Count != 2 {
		t.Fatalf("helped: %+v", c.Helped)
	}
	_, _, staff := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	c2 := decode[map[string]any](t, e.do(t, "GET", "/admin/v1/crm/cheer?team=d2mn", staff, nil), 200)
	if h := c2["helped"].(map[string]any); h["scope"] != "me" || h["count"] != float64(0) {
		t.Fatalf("consultant without Bitrix24: %v", h)
	}
}

func TestSeoulFlowReads(t *testing.T) {
	e := open(t)
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d2kr")
	_, _, ccTok := e.staff(t, auth.RoleConsultant, "staff", "cc")
	_, _, accTok := e.staff(t, auth.RoleConsultant, "accountant", "acc_kr")
	e.Exec(t, `delete from app.crm_extras where entity_type_id = 2 and item_id in (104, 105)`)
	e.Exec(t, `insert into app.crm_extras (entity_type_id, item_id, key, value, updated_by) values
		(2, 104, 'admissions', '{"passportNo": "E1234567", "lastNameLatin": "BAT", "junk": 1}', 'Test'),
		(2, 105, 'later', '{"date": "2026-12-20", "reason": "note"}', 'Test')`)

	ex := decode[map[string]map[string]any](t, e.do(t, "GET", "/admin/v1/crm/flow/extras/2/104", boss, nil), 200)
	if a := ex["admissions"]; a["passportNo"] != "E1234567" || a["lastNameLatin"] != "BAT" || a["junk"] != nil || a["_by"] != "Test" {
		t.Fatalf("extras for the Seoul manager: %v", ex)
	}
	// The Seoul accountant may open the deal but not see passport numbers.
	if rec := e.do(t, "GET", "/admin/v1/crm/flow/extras/2/104", accTok, nil); rec.Code == 200 {
		ex = decode[map[string]map[string]any](t, rec, 200)
		if _, ok := ex["admissions"]["passportNo"]; ok {
			t.Fatalf("accountant sees the passport: %v", ex)
		}
	}
	if rec := e.do(t, "GET", "/admin/v1/crm/flow/extras/2/104", ccTok, nil); rec.Code != 403 {
		t.Fatalf("cc extras: %d", rec.Code)
	}

	e.Exec(t, `insert into app.crm_school_prefs (school_key, steps, materials, updated_by) values ('12:gachon', '{"order": ["exam"], "skip": ["interview"]}', '[{"id": "m1", "label": "TOPIK"}]', 'Test')
		on conflict (school_key) do update set steps = excluded.steps, materials = excluded.materials`)
	sp := decode[struct {
		Steps struct {
			Order []string `json:"order"`
			Skip  []string `json:"skip"`
		} `json:"steps"`
		Custom    bool  `json:"custom"`
		Materials []any `json:"materials"`
	}](t, e.do(t, "GET", "/admin/v1/crm/flow/school/12:gachon", boss, nil), 200)
	if !sp.Custom || !slices.Equal(sp.Steps.Order, []string{"exam", "online", "interview"}) || len(sp.Materials) != 1 {
		t.Fatalf("school prefs: %+v", sp)
	}
	none := decode[map[string]any](t, e.do(t, "GET", "/admin/v1/crm/flow/school/nope", boss, nil), 200)
	if none["custom"] != false || none["by"] != nil {
		t.Fatalf("no prefs: %v", none)
	}

	f := decode[struct {
		Decisions []struct {
			ID      int64  `json:"id"`
			Kind    string `json:"kind"`
			Schools int    `json:"schools"`
		} `json:"decisions"`
		Later []struct {
			ID     int64   `json:"id"`
			Date   *string `json:"date"`
			Reason any     `json:"reason"`
		} `json:"later"`
	}](t, e.do(t, "GET", "/admin/v1/crm/flow/kr/followups", boss, nil), 200)
	if len(f.Decisions) != 1 || f.Decisions[0].ID != 104 || f.Decisions[0].Kind != "rejected" || f.Decisions[0].Schools != 1 {
		t.Fatalf("decisions: %+v", f.Decisions)
	}
	if len(f.Later) != 1 || f.Later[0].ID != 105 || f.Later[0].Date == nil || *f.Later[0].Date != "2026-12-20" || f.Later[0].Reason != "Шалгалт" {
		t.Fatalf("later: %+v", f.Later)
	}
	// Customer Center doesn't work on Seoul deals.
	cc := decode[map[string][]any](t, e.do(t, "GET", "/admin/v1/crm/flow/kr/followups", ccTok, nil), 200)
	if len(cc["decisions"]) != 0 || len(cc["later"]) != 0 {
		t.Fatalf("cc followups: %v", cc)
	}
}
