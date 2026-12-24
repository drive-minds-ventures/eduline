package finance_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func clock(t *testing.T, env *testutil.Env, s staff, method, path string, body any, want int) map[string]any {
	t.Helper()
	rec := env.Do(t, method, "/admin/v1/timeclock"+path, s.tok, body)
	if rec.Code != want {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, rec.Code, want, rec.Body.String())
	}
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func code(m map[string]any) any {
	if e, ok := m["error"].(map[string]any); ok {
		return e["code"]
	}
	return nil
}

func at(t *testing.T, s string) time.Time {
	t.Helper()
	x, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

// A made-up office; 0.001° of latitude is about 111 m.
var (
	office  = map[string]any{"lat": 10.0, "lng": 20.0, "accuracy": 30}
	street  = map[string]any{"lat": 10.01, "lng": 20.0, "accuracy": 30}
	vague   = map[string]any{"lat": 10.01, "lng": 20.0, "accuracy": 25000}
	nowhere = map[string]any{}
)

func because(l map[string]any, why string) map[string]any {
	out := map[string]any{"reason": why}
	for k, v := range l {
		out[k] = v
	}
	return out
}

func clockSetup(t *testing.T) (*testutil.Env, staff, func(string)) {
	env := testutil.Open(t)
	clean(t, env)
	env.Exec(t, `truncate app.clock_changes, app.clock_shifts, app.clock_places cascade`)
	admin := seed(t, env, auth.RoleAdmin, "admin")
	setNow := func(s string) { env.App.Finance.SetClock(func() time.Time { return at(t, s) }) }
	return env, admin, setNow
}

func TestClockInOutAndLocation(t *testing.T) {
	env, admin, setNow := clockSetup(t)
	bat := seed(t, env, auth.RoleConsultant, "staff", "d2kr")
	viewer := seed(t, env, auth.RoleViewer, "staff", "d2kr")

	// 00:30 UTC on the 1st is 09:30 the same day in Seoul.
	setNow("2026-12-01T00:30:40Z")
	if me := clock(t, env, bat, "GET", "/me", nil, 200); me["on"] != false {
		t.Fatalf("no places yet, me = %v", me)
	}
	if c := code(clock(t, env, bat, "POST", "/in", office, http.StatusConflict)); c != "clock_off" {
		t.Fatalf("code = %v", c)
	}
	// Only admins set places, with a distance.
	place := map[string]any{"name": "Seoul", "lat": 10.0, "lng": 20.0, "radiusM": 200}
	clock(t, env, bat, "POST", "/places", place, http.StatusForbidden)
	clock(t, env, bat, "GET", "/places", nil, http.StatusForbidden)
	clock(t, env, admin, "POST", "/places", map[string]any{"name": "x", "lat": 1, "lng": 1}, http.StatusBadRequest)
	clock(t, env, admin, "POST", "/places", place, http.StatusCreated)

	clock(t, env, viewer, "POST", "/in", office, http.StatusForbidden)
	clock(t, env, bat, "POST", "/out", office, http.StatusConflict)
	clock(t, env, bat, "POST", "/in", map[string]any{"lat": 200, "lng": 1}, http.StatusBadRequest)

	// Somewhere else, too vague, or no location: a reason is asked for, and nothing is recorded without it.
	for want, loc := range map[string]map[string]any{"outside": street, "unsure": vague, "no_location": nowhere} {
		e := clock(t, env, bat, "POST", "/in", loc, http.StatusUnprocessableEntity)["error"].(map[string]any)
		if e["code"] != "reason_needed" || e["status"] != want {
			t.Fatalf("%s: %v", want, e)
		}
	}
	me := clock(t, env, bat, "POST", "/in", office, 200)
	open := me["open"].(map[string]any)
	if open["workDate"] != "2026-12-01" || open["needsCheck"] != false || open["start"].(map[string]any)["place"] != "Seoul" {
		t.Fatalf("open = %v", open)
	}
	if c := code(clock(t, env, bat, "POST", "/in", office, http.StatusConflict)); c != "already_in" {
		t.Fatalf("code = %v", c)
	}
	// 09:30 to 18:00 as shown on screen is 510 minutes, whatever the seconds.
	setNow("2026-12-01T09:00:05Z")
	if me = clock(t, env, bat, "POST", "/out", office, 200); me["open"] != nil || me["todayMinutes"].(float64) != 510 {
		t.Fatalf("after out = %v", me)
	}
	// The coordinates are kept nowhere, the audit log included.
	var n int
	if err := env.Pool.QueryRow(t.Context(), `select count(*) from app.audit_log a where actor_id::text = $1 and action like 'timeclock.%' and a::text ~ '(lat|lng)"'`, bat.id).Scan(&n); err != nil || n != 0 {
		t.Fatalf("coordinates in the audit log: %d %v", n, err)
	}
}

func TestClockCorrections(t *testing.T) {
	env, admin, setNow := clockSetup(t)
	bat := seed(t, env, auth.RoleConsultant, "staff", "d2kr")
	manager := seed(t, env, auth.RoleConsultant, "manager", "d2kr")
	other := seed(t, env, auth.RoleConsultant, "manager", "d2mn")
	clock(t, env, admin, "POST", "/places", map[string]any{"name": "Seoul", "lat": 10, "lng": 20, "radiusM": 200}, 201)

	setNow("2026-12-01T00:00:00Z")
	clock(t, env, bat, "POST", "/in", because(street, "visiting a university"), 200)
	if me := clock(t, env, manager, "GET", "/me", nil, 200); me["toCheck"].(float64) != 1 {
		t.Fatalf("manager me = %v", me)
	}
	if me := clock(t, env, other, "GET", "/me", nil, 200); me["toCheck"].(float64) != 0 {
		t.Fatalf("another team's manager me = %v", me)
	}

	// The next morning the forgotten day has to be finished first; the person says when, and it waits for a check.
	setNow("2026-12-02T00:00:00Z")
	if c := code(clock(t, env, bat, "POST", "/in", office, 409)); c != "forgotten" {
		t.Fatalf("code = %v", c)
	}
	if c := code(clock(t, env, bat, "POST", "/out", office, 409)); c != "forgotten" {
		t.Fatalf("code = %v", c)
	}
	clock(t, env, bat, "POST", "/forgotten", map[string]any{"end": "2026-12-01T08:00"}, 400) // before the start (09:00 in Seoul)
	clock(t, env, bat, "POST", "/forgotten", map[string]any{"end": "2026-12-02T10:00"}, 400) // not yet
	clock(t, env, bat, "POST", "/forgotten", map[string]any{"end": "2026-12-01T18:00"}, 200)
	clock(t, env, bat, "POST", "/in", office, 200)

	list := clock(t, env, manager, "GET", "/shifts?month=2026-12&view=team", nil, 200)["shifts"].([]any)
	if len(list) != 2 {
		t.Fatalf("team list = %v", list)
	}
	first := list[1].(map[string]any)
	id := int(first["id"].(float64))
	if first["needsCheck"] != true || first["minutes"].(float64) != 540 || first["canEdit"] != true {
		t.Fatalf("first = %v", first)
	}
	path := fmt.Sprintf("/shifts/%d", id)
	if l := clock(t, env, manager, "GET", "/shifts?view=check", nil, 200)["shifts"].([]any); len(l) != 1 {
		t.Fatalf("to check = %v", l)
	}
	clock(t, env, bat, "GET", "/shifts?view=check", nil, 403)

	// Not by oneself, not by another team's manager.
	clock(t, env, bat, "POST", "/confirm", map[string]any{"ids": []int{id}}, 403)
	clock(t, env, bat, "PATCH", path, map[string]any{"start": "2026-12-01T07:00", "end": "2026-12-01T18:00", "reason": "x"}, 403)
	clock(t, env, other, "PATCH", path, map[string]any{"start": "2026-12-01T07:00", "end": "2026-12-01T18:00", "reason": "x"}, 404)
	clock(t, env, bat, "GET", "/shifts?month=2026-12&view=team", nil, 403)
	clock(t, env, bat, "GET", "/hours?branch=kr&month=2026-12", nil, 403)

	clock(t, env, manager, "POST", "/confirm", map[string]any{"ids": []int{id}}, 200)
	clock(t, env, manager, "PATCH", path, map[string]any{"start": "2026-12-01T09:00", "end": "2026-12-01T17:00"}, 400) // no reason
	clock(t, env, manager, "PATCH", path, map[string]any{"start": "2026-12-01T09:00", "reason": "x"}, 400)             // a finished day can't lose its end
	clock(t, env, manager, "PATCH", path, map[string]any{"start": "2026-12-01T09:00", "end": "2026-12-01T17:00", "reason": "left early"}, 200)

	// Added hours can't cover hours already there, but may touch them.
	add := map[string]any{"accountId": bat.id, "start": "2026-12-01T16:00", "end": "2026-12-01T19:00", "reason": "evening event"}
	if c := code(clock(t, env, manager, "POST", "/shifts", add, 409)); c != "overlap" {
		t.Fatalf("code = %v", c)
	}
	add["start"] = "2026-12-01T17:00"
	clock(t, env, manager, "POST", "/shifts", add, 201)
	add["accountId"] = manager.id
	clock(t, env, manager, "POST", "/shifts", add, 403)

	// The person sees who changed what, and from which time.
	mine := clock(t, env, bat, "GET", "/shifts?month=2026-12", nil, 200)["shifts"].([]any)
	var edited map[string]any
	for _, x := range mine {
		if s := x.(map[string]any); int(s["id"].(float64)) == id {
			edited = s
		}
	}
	ch := edited["changes"].([]any)
	last := ch[len(ch)-1].(map[string]any)
	if len(ch) != 3 || last["action"] != "edit" || last["reason"] != "left early" || !at(t, last["oldEnded"].(string)).Equal(at(t, "2026-12-01T09:00:00Z")) || edited["canEdit"] != false {
		t.Fatalf("changes = %v", ch)
	}

	clock(t, env, manager, "POST", path+"/remove", map[string]any{"reason": "entered twice"}, 200)
	clock(t, env, manager, "PATCH", path, map[string]any{"start": "2026-12-01T09:00", "end": "2026-12-01T17:00", "reason": "x"}, 409)
}

func TestClockHoursReachPayroll(t *testing.T) {
	env, admin, setNow := clockSetup(t)
	acc := seed(t, env, auth.RoleConsultant, "accountant", "acc_kr")
	director := seed(t, env, auth.RoleConsultant, "staff", "mgmt")
	bat := seed(t, env, auth.RoleConsultant, "staff", "d2kr")
	clock(t, env, admin, "POST", "/places", map[string]any{"name": "Seoul", "lat": 10, "lng": 20, "radiusM": 200}, 201)
	eid := call(t, env, acc, "POST", "/employees", map[string]any{"name": "Bat", "branch": "kr", "accountId": bat.id}, 201)["id"].(string)
	call(t, env, acc, "POST", "/employees/"+eid+"/pay-rules", map[string]any{"effectiveMonth": "2026-11", "rule": map[string]any{"currency": "KRW", "hourlyWage": 12000}}, 201)

	setNow("2026-12-02T00:00:00Z")
	for _, d := range []string{"02", "03"} {
		clock(t, env, acc, "POST", "/shifts", map[string]any{"accountId": bat.id, "start": "2026-11-" + d + "T09:00", "end": "2026-11-" + d + "T17:20", "reason": "paper sheet"}, 201)
	}
	// 23:30 on the last day of November in Seoul belongs to November, though it ends in December.
	setNow("2026-11-30T14:30:00Z")
	clock(t, env, bat, "POST", "/in", office, 200)
	setNow("2026-11-30T16:30:00Z")
	clock(t, env, bat, "POST", "/out", because(nowhere, "browser had no location"), 200)

	hours := func() map[string]any {
		return clock(t, env, acc, "GET", "/hours?branch=kr&month=2026-11", nil, 200)["rows"].([]any)[0].(map[string]any)
	}
	if h := hours(); h["hours"].(float64) != 16.67 || h["waiting"].(float64) != 1 || h["employeeId"] != eid {
		t.Fatalf("hours = %v", h)
	}
	list := clock(t, env, acc, "GET", "/shifts?month=2026-11&view=team", nil, 200)["shifts"].([]any)
	id := int(list[0].(map[string]any)["id"].(float64))
	clock(t, env, acc, "POST", "/confirm", map[string]any{"ids": []int{id}}, 200)
	h := hours()
	if h["hours"].(float64) != 18.67 || h["waiting"].(float64) != 0 {
		t.Fatalf("hours = %v", h)
	}

	call(t, env, acc, "PUT", "/timesheets/2026-11", map[string]any{"rows": []map[string]any{{"employeeId": eid, "regularHours": h["hours"]}}}, 200)
	run := call(t, env, acc, "POST", "/payroll/kr/2026-11/calculate", nil, 200)["run"].(map[string]any)
	if g := run["lines"].([]any)[0].(map[string]any)["gross"].(float64); g != 224040 {
		t.Fatalf("gross = %v", g)
	}
	call(t, env, director, "POST", "/payroll/kr/2026-11/approve", nil, 200)

	// Approved: the month stays as it was paid, for corrections and for hours moved or added into it.
	fix := map[string]any{"start": "2026-11-30T20:00", "end": "2026-11-30T21:00", "reason": "x"}
	if c := code(clock(t, env, admin, "PATCH", fmt.Sprintf("/shifts/%d", id), fix, 409)); c != "month_locked" {
		t.Fatalf("code = %v", c)
	}
	setNow("2026-12-02T00:00:00Z")
	fix["accountId"] = bat.id
	fix["start"], fix["end"] = "2026-11-20T09:00", "2026-11-20T10:00"
	clock(t, env, admin, "POST", "/shifts", fix, 409)
}
