package crm_test

import (
	"slices"
	"strconv"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type stageMapOut struct {
	CategoryID                                               int
	Stages                                                   []struct{ ID, Semantics string }
	ConsultStage, ConsultInUse, ContractStage, ContractInUse string
	UpdatedBy                                                *string
}

// An admin picks another stage in the dashboard and the student's app follows at once; a choice that would break the
// app is refused.
func TestStageMaps(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo())}
	clean := func() { e.Exec(t, `delete from app.stage_maps`) }
	clean()
	t.Cleanup(clean)
	adminID, email, admin := e.staff(t, auth.RoleAdmin, "admin")
	_, _, manager := e.staff(t, auth.RoleConsultant, "manager", "d2mn")
	const path = "/admin/v1/crm/stage-maps"

	get := func() stageMapOut {
		t.Helper()
		for _, m := range decode[[]stageMapOut](t, e.do(t, "GET", path, admin, nil), 200) {
			if m.CategoryID == 7 {
				return m
			}
		}
		t.Fatal("no map for pipeline 7")
		return stageMapOut{}
	}
	m := get()
	if m.ConsultStage != "C7:PREPARATION" || m.ContractStage != "C7:PREPAYMENT_INVOICE" || m.UpdatedBy != nil {
		t.Fatalf("defaults: %+v", m)
	}
	body := func(consult, contract string) map[string]any {
		return map[string]any{"consultStage": consult, "contractStage": contract}
	}
	if res := e.do(t, "PUT", path+"/7", manager, body("C7:NEW", "C7:PREPAYMENT_INVOICE")); res.Code != 403 {
		t.Fatalf("not an admin: %d", res.Code)
	}
	for what, b := range map[string]map[string]any{
		"no such stage":                body("C7:NOPE", "C7:PREPAYMENT_INVOICE"),
		"another pipeline's":           body("C9:PREPARATION", "C7:PREPAYMENT_INVOICE"),
		"a lost stage":                 body("C7:LOSE", "C7:PREPAYMENT_INVOICE"),
		"contract at won":              body("C7:PREPARATION", "C7:WON"),
		"no contract":                  body("C7:PREPARATION", ""),
		"contract before consultation": body("C7:PREPAYMENT_INVOICE", "C7:PREPARATION"),
	} {
		if res := e.do(t, "PUT", path+"/7", admin, b); res.Code != 400 {
			t.Errorf("%s: %d %s", what, res.Code, res.Body)
		}
	}
	if res := e.do(t, "PUT", path+"/3", admin, body("C3:NEW", "C3:UC_OQQN2T")); res.Code != 404 {
		t.Errorf("the academy has no map: %d", res.Code)
	}

	// A student one stage past the consultation.
	made := decode[struct{ ID int64 }](t, e.do(t, "POST", "/admin/v1/crm/test/records", admin,
		map[string]any{"categoryId": 7, "email": "info@example.com", "phone": "99112233"}), 200)
	t.Cleanup(func() { e.Exec(t, `delete from app.crm_test_records where item_id = $1`, made.ID) })
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.update", map[string]any{"entityTypeId": 2, "id": made.ID,
		"fields": map[string]any{"stageId": "C7:UC_5TDJ46"}}, nil); err != nil {
		t.Fatal(err)
	}
	var got struct{ Item struct{ ContactID int64 } }
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.get", map[string]any{"entityTypeId": 2, "id": made.ID}, &got); err != nil {
		t.Fatal(err)
	}
	sid, _ := e.SeedStudent(t, "Stage", "Map")
	e.Exec(t, `update app.students set bitrix_deal_id = $2, bitrix_contact_id = $3 where account_id = $1`, sid, made.ID, got.Item.ContactID)
	t.Cleanup(func() {
		e.Exec(t, `update app.students set bitrix_deal_id = null, bitrix_contact_id = null where account_id = $1`, sid)
	})
	student := e.Token(t, sid)
	app := func(what string, waiting, contract bool) {
		t.Helper()
		s := decode[struct {
			Deal struct {
				WaitingForConsultant, ContractOpen bool
			}
		}](t, e.do(t, "GET", "/v1/application-status", student, nil), 200).Deal
		if s.WaitingForConsultant != waiting || s.ContractOpen != contract {
			t.Errorf("%s: waiting %v, contract %v", what, s.WaitingForConsultant, s.ContractOpen)
		}
	}
	app("defaults", false, false)
	put := func(b map[string]any) stageMapOut {
		t.Helper()
		return decode[stageMapOut](t, e.do(t, "PUT", path+"/7", admin, b), 200)
	}
	m = put(body("C7:PREPAYMENT_INVOICE", "C7:EXECUTING"))
	if m.ConsultInUse != "C7:PREPAYMENT_INVOICE" || m.UpdatedBy == nil || *m.UpdatedBy != email {
		t.Fatalf("saved: %+v", m)
	}
	app("a later consultation", true, false)
	put(body("C7:PREPARATION", "C7:UC_5TDJ46"))
	app("an earlier contract", false, true)

	var logged int
	if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.audit_log where actor_id = $1 and action = 'stage_map.change' and target = 'stage_map:7'`, adminID).Scan(&logged); err != nil || logged != 2 {
		t.Errorf("activity log: %d rows (%v), want 2", logged, err)
	}

	// The new contract stage asks staff for the contract's details, like the old one.
	missing := decode[errOut](t, e.do(t, "POST", "/admin/v1/crm/record/2/"+strconv.FormatInt(made.ID, 10)+"/stage", admin, map[string]any{"stageId": "C7:PREPAYMENT_INVOICE"}), 422).Error.Missing
	if len(missing) == 0 {
		t.Error("nothing asked for before the contract")
	}
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.update", map[string]any{"entityTypeId": 2, "id": made.ID,
		"fields": map[string]any{"stageId": "C7:PREPARATION"}}, nil); err != nil {
		t.Fatal(err)
	}
	missing = decode[errOut](t, e.do(t, "POST", "/admin/v1/crm/record/2/"+strconv.FormatInt(made.ID, 10)+"/stage", admin, map[string]any{"stageId": "C7:UC_5TDJ46"}), 422).Error.Missing
	for _, want := range []string{"registrationNo", "UF_CRM_1790518341559"} {
		if !slices.Contains(missing, want) {
			t.Errorf("%s isn't asked for at the new contract stage: %v", want, missing)
		}
	}

	// The picked stage is deleted in Bitrix24: the app goes by the default, and the dashboard says so.
	e.Exec(t, `update app.stage_maps set consult_stage = 'C7:UC_DELETED', contract_stage = 'C7:UC_DELETED2' where category_id = 7`)
	if m = get(); m.ConsultInUse != "C7:PREPARATION" || m.ContractInUse != "C7:PREPAYMENT_INVOICE" || m.ConsultStage != "C7:UC_DELETED" {
		t.Errorf("a deleted stage: %+v", m)
	}
	app("a deleted stage", false, false)
}
