package crm_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

// A Seoul contract signed in the app is confirmed as if the student had used the e-mailed link: once everyone has signed,
// never for a voided one. A "declined" left from an earlier contract doesn't stop it.
func TestSeoulSignatureConfirms(t *testing.T) {
	const status, at = "UF_CRM_1795160621745", "UF_CRM_1795160668496"
	e := openStops(t, 9, "C9:UC_2V8BP4", "C9:EXECUTING")
	e.Deps.Storage = storage.NewMemory()
	clear := func() {
		e.Exec(t, `delete from app.jobs where kind = any($1)`, []string{crm.KindContractSigned, "contract.finalize"}) // other tests run the shared queue
	}
	clear()
	t.Cleanup(clear)
	e.Exec(t, `delete from app.contract_bitrix_documents where deal_id = $1`, e.deal)
	e.Exec(t, `update app.student_contracts set bitrix_deal_id = null where bitrix_deal_id = $1`, e.deal)
	e.Exec(t, `update app.students set group_id = 'higher', apply_from = 'kr', birth_date = $2 where account_id = $1`, e.sid, time.Now().AddDate(-16, 0, 0))
	guardian, _ := e.SeedGuardian(t)
	e.LinkGuardian(t, guardian, e.sid)
	// The contract details are asked for until the contract is made; a form never sent then goes away.
	e.Exec(t, `insert into app.advisor_forms (student_id, form_key, status) values ($1, 'contract_seoul', 'draft')`, e.sid)
	asked := func() bool {
		t.Helper()
		for _, f := range decode[[]struct{ Key string }](t, e.do(t, "GET", "/v1/advisor-forms", e.student, nil), 200) {
			if f.Key == "contract_seoul" {
				return true
			}
		}
		return false
	}
	if !asked() {
		t.Fatal("before the contract its details aren't asked for")
	}
	e.move(t, e.admin, "C9:EXECUTING", "ok", 200)
	if asked() {
		t.Fatal("the contract is made and its details are still asked for")
	}

	value := func(field string) string {
		t.Helper()
		v := decode[struct{ Values map[string]any }](t, e.do(t, "GET", e.record, e.admin, nil), 200).Values[field]
		if v == nil {
			return ""
		}
		return fmt.Sprint(v)
	}
	waiting := func() (n int) {
		t.Helper()
		if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.jobs where kind = $1 and done_at is null`, crm.KindContractSigned).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// run does the queued confirmations now and returns how many there were.
	run := func() int {
		t.Helper()
		n := waiting()
		for range 2 { // delivered at least once: the second run changes nothing
			for waiting() > 0 {
				if ran, err := e.Deps.Jobs.RunOnce(t.Context()); err != nil || !ran {
					t.Fatalf("jobs: ran %v, %v", ran, err)
				}
			}
			e.Exec(t, `update app.jobs set done_at = null, attempts = 0, run_at = now() where kind = $1`, crm.KindContractSigned)
		}
		clear()
		return n
	}
	void := func() {
		t.Helper()
		if w := e.do(t, "POST", "/admin/v1/students/"+e.sid+"/contract/void", e.admin, map[string]any{}); w.Code != 204 {
			t.Fatalf("void: %d %s", w.Code, w.Body)
		}
	}
	parent := "/v1/guardian/children/" + e.sid + "/contract"

	e.signPath(t, "/v1/contract", "/v1/contract/sign", e.student)
	if n := run(); n != 0 || value(status) != "" {
		t.Fatalf("before the parent: %d jobs, %q", n, value(status))
	}
	e.signPath(t, parent, parent+"/sign", e.Token(t, guardian))
	void()
	if n := run(); n != 1 || value(status) != "" {
		t.Fatalf("voided before the job ran: %d jobs, %q", n, value(status))
	}

	e.signPath(t, "/v1/contract", "/v1/contract/sign", e.student)
	e.signPath(t, parent, parent+"/sign", e.Token(t, guardian))
	if n := run(); n != 1 || value(status) != "2757" || value(at) == "" {
		t.Fatalf("after both signed: %d jobs, %q at %q", n, value(status), value(at))
	}

	// The card opens the signed PDF, and says that "Test Name" isn't who the contract is for.
	x := decode[struct {
		AppContract struct{ StudentID, SignerName, ContractName string }
	}](t, e.do(t, "GET", fmt.Sprintf("/admin/v1/crm/flow/extras/2/%d", e.deal), e.admin, nil), 200).AppContract
	if x.StudentID != e.sid || x.SignerName != "Test Name" || x.ContractName == "" {
		t.Fatalf("the card: %+v", x)
	}
	void()

	decode[map[string]any](t, e.do(t, "PATCH", e.record, e.admin, map[string]any{"fields": map[string]any{status: "2759"}}), 200)
	e.Exec(t, `update app.students set birth_date = $2 where account_id = $1`, e.sid, time.Now().AddDate(-20, 0, 0))
	e.signPath(t, "/v1/contract", "/v1/contract/sign", e.student)
	if n := run(); n != 1 || value(status) != "2757" {
		t.Fatalf("declined once, then signed the next contract: %d jobs, %q", n, value(status))
	}
	void()

	// Another stage was picked as the contract one (Settings → Stages): a signature at it counts, one at the old stage doesn't.
	t.Cleanup(func() { e.Exec(t, `delete from app.stage_maps`) })
	for _, c := range []struct{ picked, want string }{{"C9:PREPAYMENT_INVOICE", ""}, {"C9:EXECUTING", "2757"}} {
		e.Exec(t, `insert into app.stage_maps (category_id, consult_stage, contract_stage, updated_by) values (9, 'C9:PREPARATION', 'C9:EXECUTING', 'x@example.com')
			on conflict (category_id) do update set contract_stage = excluded.contract_stage`)
		decode[map[string]any](t, e.do(t, "PATCH", e.record, e.admin, map[string]any{"fields": map[string]any{status: ""}}), 200)
		e.signPath(t, "/v1/contract", "/v1/contract/sign", e.student)
		e.Exec(t, `update app.stage_maps set contract_stage = $1 where category_id = 9`, c.picked)
		if n := run(); n != 1 || value(status) != c.want {
			t.Fatalf("contract stage %s: %d jobs, %q, want %q", c.picked, n, value(status), c.want)
		}
		void()
	}
}
