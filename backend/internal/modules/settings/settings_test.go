package settings_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/changereq"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

var (
	days = orgset.Number(orgset.Def{Key: "times.test_days", Group: "times", Unit: "days", Min: 1, Max: 60, Managers: true,
		Label: orgset.Text{MN: "Туршилт", EN: "Test"}}, 7)
	adminOnly = orgset.Switch(orgset.Def{Key: "access.test_switch", Group: "access", Label: orgset.Text{MN: "Туршилт", EN: "Test"}}, false)
	ofTeam    = orgset.Switch(orgset.Def{Key: "fees.test_team", Group: "fees", Managers: true, Team: "d2kr", Label: orgset.Text{MN: "Туршилт", EN: "Test"}}, false)
)

func TestSettings(t *testing.T) {
	env := testutil.Open(t)
	ctx := context.Background()
	staff := func(role string, teams ...string) string {
		id, _ := env.SeedStaff(t, auth.RoleConsultant)
		env.SetDashboard(t, id, role, teams...)
		return env.Token(t, id)
	}
	consultant, manager, other := staff("staff", "d2kr"), staff("manager", "d2kr"), staff("manager", "d4")
	reception := staff("manager", "cc")
	adminID, _ := env.SeedStaff(t, auth.RoleAdmin)
	admin := env.Token(t, adminID)
	put := func(tok, key, value string, want int) {
		t.Helper()
		w := env.Do(t, "PUT", "/admin/v1/settings/"+key, tok, map[string]any{"value": json.RawMessage(value)})
		if w.Code != want {
			t.Fatalf("PUT %s %s: %d %s, want %d", key, value, w.Code, w.Body, want)
		}
	}
	value := func(want float64) {
		t.Helper()
		if v, err := days.Get(ctx, env.Pool); err != nil || v != want {
			t.Fatalf("days = %v, %v; want %v", v, err, want)
		}
	}
	value(7)
	put(consultant, days.Key, "9", http.StatusForbidden)
	put(reception, days.Key, "9", http.StatusForbidden)
	put(manager, days.Key, "9", http.StatusOK)
	value(9)
	for _, bad := range []string{"0", "61", `"9"`, "null"} {
		put(manager, days.Key, bad, http.StatusBadRequest)
	}
	put(manager, adminOnly.Key, "true", http.StatusForbidden)
	put(admin, adminOnly.Key, "true", http.StatusOK)
	put(other, ofTeam.Key, "true", http.StatusForbidden)
	put(manager, ofTeam.Key, "true", http.StatusOK)
	put(admin, "times.nothing", "1", http.StatusNotFound)
	// A stored value the code can't go by doesn't stop anyone.
	if _, err := env.Pool.Exec(ctx, `update app.org_settings set value = '"x"' where key = $1`, days.Key); err != nil {
		t.Fatal(err)
	}
	value(7)
	if w := env.Do(t, "DELETE", "/admin/v1/settings/"+days.Key, manager, nil); w.Code != http.StatusOK {
		t.Fatalf("reset: %d %s", w.Code, w.Body)
	}
	if w := env.Do(t, "GET", "/admin/v1/settings", consultant, nil); w.Code != http.StatusOK {
		t.Fatalf("list: %d %s", w.Code, w.Body)
	}
}

func TestChangeRequests(t *testing.T) {
	env := testutil.Open(t)
	ctx := context.Background()
	id, _ := env.SeedStaff(t, auth.RoleConsultant)
	env.SetDashboard(t, id, "staff", "d2kr")
	boss, _ := env.SeedStaff(t, auth.RoleConsultant)
	env.SetDashboard(t, boss, "manager", "d2kr")
	other, _ := env.SeedStaff(t, auth.RoleConsultant)
	env.SetDashboard(t, other, "manager", "d4")
	ask := func() (req string) {
		t.Helper()
		if err := pgx.BeginFunc(ctx, env.Pool, func(tx pgx.Tx) (err error) {
			req, err = changereq.Create(ctx, tx, id, changereq.Request{Kind: "test.none", Target: "x", Title: "Туршилт", Team: "d2kr", After: 1})
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return req
	}
	decide := func(who, req, decision string, want int) {
		t.Helper()
		w := env.Do(t, "POST", "/admin/v1/change-requests/"+req+"/decision", env.Token(t, who), map[string]any{"decision": decision})
		if w.Code != want {
			t.Fatalf("%s: %d %s, want %d", decision, w.Code, w.Body, want)
		}
	}
	first := ask()
	second := ask() // replaces the first
	decide(boss, first, "decline", http.StatusConflict)
	decide(id, second, "approve", http.StatusForbidden)
	decide(other, second, "decline", http.StatusNotFound)
	decide(boss, second, "approve", http.StatusConflict) // nobody applies this kind: it stays pending
	decide(boss, second, "decline", http.StatusOK)
	decide(id, ask(), "withdraw", http.StatusOK)
}

// KT's own people read the office hours and nothing else: not the prices, refunds or pay.
func TestKTReadsOnlyOfficeHours(t *testing.T) {
	env := testutil.Open(t)
	keys := func(role string, teams ...string) []string {
		t.Helper()
		id, _ := env.SeedStaff(t, auth.RoleConsultant)
		env.SetDashboard(t, id, role, teams...)
		w := env.Do(t, "GET", "/admin/v1/settings", env.Token(t, id), nil)
		var out struct {
			Groups []struct{ ID string }  `json:"groups"`
			Items  []struct{ Key string } `json:"items"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		got := []string{}
		for _, x := range out.Items {
			got = append(got, x.Key)
		}
		if role == "manager" && len(out.Groups) != 1 {
			t.Errorf("groups: %v", out.Groups)
		}
		return got
	}
	if got := keys("manager", "kt"); len(got) != 1 || got[0] != "office.hours" {
		t.Errorf("KT's manager reads %v", got)
	}
	if got := keys("staff", "kt", "d2mn"); len(got) < 10 {
		t.Errorf("an Eduline person who works KT too reads %v", got)
	}
}
