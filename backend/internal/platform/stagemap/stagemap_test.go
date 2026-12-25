package stagemap_test

import (
	"slices"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/stagemap"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func TestMap(t *testing.T) {
	e := testutil.Open(t)
	clean := func() { e.Exec(t, `delete from app.stage_maps`) }
	clean()
	t.Cleanup(clean)
	in := func(ids ...string) func(string) bool {
		return func(id string) bool { return slices.Contains(ids, id) }
	}
	check := func(what string, exists func(string) bool, consult, contract string) {
		t.Helper()
		m, err := stagemap.For(t.Context(), e.Pool, 7, exists)
		if err != nil || m.Consult != consult || m.Contract != contract {
			t.Errorf("%s: %+v (%v), want %s and %s", what, m, err, consult, contract)
		}
	}
	old := []string{"C7:PREPARATION", "C7:PREPAYMENT_INVOICE"}
	check("never changed", in(old...), "C7:PREPARATION", "C7:PREPAYMENT_INVOICE")
	check("never changed, gone from Bitrix24", in(), "", "")

	e.Exec(t, `insert into app.stage_maps (category_id, consult_stage, contract_stage, updated_by) values (7, 'C7:UC_A', 'C7:UC_B', 'x@example.com')`)
	check("picked", in(append(old, "C7:UC_A", "C7:UC_B")...), "C7:UC_A", "C7:UC_B")
	check("picked, then gone", in(old...), "C7:PREPARATION", "C7:PREPAYMENT_INVOICE")

	for stage, want := range map[string]string{
		"C7:UC_A": "C7:PREPARATION", "C7:UC_B": "C7:PREPAYMENT_INVOICE", "C7:EXECUTING": "C7:EXECUTING",
		"C9:UC_A": "C9:UC_A", "DT1046_25:NEW": "DT1046_25:NEW", "NEW": "NEW",
	} {
		if got, err := stagemap.StandsFor(t.Context(), e.Pool, stage); err != nil || got != want {
			t.Errorf("%s stands for %s (%v), want %s", stage, got, err, want)
		}
	}
	for stage, want := range map[string]bool{"C7:UC_B": true, "C7:PREPAYMENT_INVOICE": false, "C9:EXECUTING": true, "NEW": false} {
		if got, err := stagemap.IsContract(t.Context(), e.Pool, stage); err != nil || got != want {
			t.Errorf("%s is the contract stage: %v (%v), want %v", stage, got, err, want)
		}
	}
}
