package calendar_test

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type teamDates struct {
	Items []struct {
		ID      string `json:"id"`
		Kind    string `json:"kind"`
		School  string `json:"school"`
		Student string `json:"student"`
		ItemID  *int64 `json:"itemId"`
		Note    string `json:"note"`
		Hidden  bool   `json:"hidden"`
		CanEdit bool   `json:"canEdit"`
	} `json:"items"`
}

func read[T any](t *testing.T, w *httptest.ResponseRecorder, code int) T {
	t.Helper()
	var out T
	if w.Code != code {
		t.Fatalf("%d %s, want %d", w.Code, w.Body, code)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// The team shares its dates; a colleague sees that a student has an interview, not who the student is.
func TestTeamDates(t *testing.T) {
	e := testutil.Open(t, testutil.WithBitrixDemo())
	e.Exec(t, `truncate app.team_dates`)
	person := func(role, team string, user int64) string {
		id, _ := e.SeedStaff(t, auth.RoleConsultant)
		e.SetDashboard(t, id, role, team)
		e.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id = $1`, user)
		e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, id, user)
		return e.Token(t, id)
	}
	boss := person("manager", "d2mn", 990001)
	rows := read[struct {
		Rows []struct {
			ID           int64  `json:"id"`
			AssignedByID *int64 `json:"assignedById"`
		} `json:"rows"`
	}](t, e.Do(t, "GET", "/admin/v1/crm/records?team=d2mn", boss, nil), 200).Rows
	var deal, owner int64
	for _, r := range rows {
		if r.AssignedByID != nil {
			deal, owner = r.ID, *r.AssignedByID
			break
		}
	}
	mine, colleague, other := person("staff", "d2mn", owner), person("staff", "d2mn", 990002), person("staff", "d2kr", 990003)
	day := time.Now().AddDate(0, 0, 3).Format(time.DateOnly)
	const path = "/admin/v1/calendar/team-dates"
	entity := 2
	add := func(tok string, body map[string]any, code int) string {
		return read[struct {
			ID string `json:"id"`
		}](t, e.Do(t, "POST", path, tok, body), code).ID
	}
	mineID := add(mine, map[string]any{"kind": "interview", "day": day, "atMin": 600, "school": "인하대학교", "note": "zoom", "entityTypeId": entity, "itemId": deal}, 201)
	schoolID := add(mine, map[string]any{"kind": "result", "day": day, "school": "한양대학교"}, 201)
	add(mine, map[string]any{"kind": "result", "day": day}, 400)
	add(mine, map[string]any{"kind": "result", "day": "soon", "school": "x"}, 400)
	add(colleague, map[string]any{"kind": "exam", "day": day, "entityTypeId": entity, "itemId": deal}, 404) // not their student
	add(other, map[string]any{"kind": "exam", "day": day, "school": "x", "team": "d2mn"}, 403)

	list := path + "?from=" + day + "&to=" + day
	for who, tok := range map[string]string{"owner": mine, "manager": boss, "colleague": colleague} {
		got := read[teamDates](t, e.Do(t, "GET", list+"&team=d2mn", tok, nil), 200).Items
		if len(got) != 2 {
			t.Fatalf("%s sees %+v", who, got)
		}
		for _, x := range got {
			if x.ID != mineID {
				continue
			}
			if hidden := who == "colleague"; x.Hidden != hidden || (x.Student == "") != hidden || (x.ItemID == nil) != hidden || (x.Note == "") != hidden || x.CanEdit == hidden || x.School == "" {
				t.Errorf("%s: %+v", who, x)
			}
		}
	}
	if w := e.Do(t, "GET", list+"&team=d2mn", other, nil); w.Code != 403 {
		t.Fatalf("another team: %d", w.Code)
	}
	if got := read[teamDates](t, e.Do(t, "GET", list, other, nil), 200).Items; len(got) != 0 {
		t.Fatalf("another team: %+v", got)
	}
	card := fmt.Sprintf("%s?entityTypeId=2&itemId=%d", path, deal)
	if got := read[teamDates](t, e.Do(t, "GET", card, mine, nil), 200).Items; len(got) != 1 {
		t.Fatalf("card: %+v", got)
	}
	if w := e.Do(t, "GET", card, colleague, nil); w.Code != 404 {
		t.Fatalf("a colleague's card: %d", w.Code)
	}
	for _, id := range []string{mineID, schoolID} {
		if w := e.Do(t, "PATCH", path+"/"+id, colleague, map[string]any{"note": "x"}); w.Code != 403 {
			t.Fatalf("a colleague changes it: %d", w.Code)
		}
	}
	if w := e.Do(t, "PATCH", path+"/"+mineID, mine, map[string]any{"atMin": -1, "kind": "exam"}); w.Code != 200 || !strings.Contains(w.Body.String(), `"atMin":null`) {
		t.Fatalf("change: %d %s", w.Code, w.Body)
	}
	if w := e.Do(t, "DELETE", path+"/"+schoolID, boss, nil); w.Code != 204 {
		t.Fatalf("the manager removes it: %d", w.Code)
	}
	if got := read[teamDates](t, e.Do(t, "GET", list, mine, nil), 200).Items; len(got) != 1 || got[0].Kind != "exam" {
		t.Fatalf("after: %+v", got)
	}
}
