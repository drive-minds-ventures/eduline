package kt

// The KT section's roles are written in TypeScript (apps/admin/shared/perms.ts ktAccess) for the dashboard and in
// Go (Rules) for the API. `npm run export-rules` in apps/admin writes the TypeScript's answers into
// crm/testdata/rule-cases.json; Go must give the same.

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func TestRulesMatchDashboard(t *testing.T) {
	b, err := os.ReadFile("../crm/testdata/rule-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases struct {
		KT [][3]json.RawMessage `json:"kt"`
	}
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases.KT) == 0 {
		t.Fatal("rule-cases.json has no kt cases: run npm run export-rules in apps/admin")
	}
	for _, c := range cases.KT {
		var teams []string
		var role string
		var want Rules
		if err := json.Unmarshal(c[0], &teams); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(c[1], &role); err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(bytes.NewReader(c[2]))
		dec.DisallowUnknownFields() // a new TypeScript field must be added here too
		if err := dec.Decode(&want); err != nil {
			t.Fatalf("%v %s: %v", teams, role, err)
		}
		if got := accessOf(access{}, role, teams).rules(); got != want {
			t.Errorf("%v %s: Go %+v, TypeScript %+v", teams, role, got, want)
		}
	}

	// The app role "viewer" only reads, whatever the dashboard says (Go only: the dashboard has no app roles).
	if got := accessOf(access{ReadOnly: true}, "admin", []string{"kt"}).rules(); got.Work || got.Settings || got.PayToChange || got.CommissionEnter || !got.Deals || !got.CommissionRead {
		t.Errorf("viewer admin: %+v", got)
	}
}
