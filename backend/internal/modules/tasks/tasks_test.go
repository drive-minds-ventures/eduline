package tasks_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type obj = map[string]any

type board struct {
	*testutil.Env
	t *testing.T
}

func (b board) call(tok, method, path string, body any, want int) obj {
	b.t.Helper()
	w := b.Do(b.t, method, "/admin/v1/tasks"+path, tok, body)
	if w.Code != want {
		b.t.Fatalf("%s %s: %d %s, want %d", method, path, w.Code, w.Body, want)
	}
	out := obj{}
	if w.Body.Len() > 0 {
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			b.t.Fatal(err)
		}
	}
	return out
}

func (b board) staff(role string, teams ...string) (id, tok string) {
	b.t.Helper()
	id, _ = b.SeedStaff(b.t, auth.RoleConsultant)
	b.SetDashboard(b.t, id, role, teams...)
	return id, b.Token(b.t, id)
}

// has: whether the view lists the task.
func (b board) has(tok, view, id string) bool {
	b.t.Helper()
	for _, x := range b.call(tok, "GET", "?view="+view, nil, 200)["items"].([]any) {
		if x.(obj)["id"] == id {
			return true
		}
	}
	return false
}

// news: the kind of the newest change on the task the person hasn't seen, "" when there is none.
func (b board) news(tok, id string) string {
	b.t.Helper()
	for _, x := range b.call(tok, "GET", "/news", nil, 200)["items"].([]any) {
		if x.(obj)["taskId"] == id {
			return x.(obj)["kind"].(string)
		}
	}
	return ""
}

// A task given across teams: who sees it, who changes it, and who hears what.
func TestGiveATask(t *testing.T) {
	b := board{testutil.Open(t), t}
	_, giver := b.staff("staff", "d2mn")
	docsID, docs := b.staff("staff", "docs")
	_, docsMate := b.staff("staff", "docs")
	_, docsManager := b.staff("manager", "docs")
	_, outsider := b.staff("manager", "d4mn")

	x := b.call(giver, "POST", "", obj{"title": " Орчуулга ", "assigneeId": docsID, "team": "d2mn", "dueOn": "2026-12-30", "urgent": true}, 201)
	id := x["id"].(string)
	if x["title"] != "Орчуулга" || x["team"] != "docs" || x["dueOn"] != "2026-12-30" || x["status"] != "todo" {
		t.Fatalf("created: %v", x)
	}
	if !b.has(docs, "mine", id) || !b.has(giver, "given", id) || !b.has(docsMate, "team&team=docs", id) || b.has(giver, "mine", id) {
		t.Fatal("the task is on the wrong boards")
	}
	b.call(outsider, "GET", "/"+id, nil, 404)
	b.call(outsider, "GET", "?view=team&team=docs", nil, 403)
	b.call(outsider, "PATCH", "/"+id, obj{"status": "done"}, 404)
	b.call(docsMate, "PATCH", "/"+id, obj{"status": "done"}, 403)
	b.call(docs, "DELETE", "/"+id, nil, 403)

	if got := b.news(docs, id); got != "created" {
		t.Fatalf("its person hears of it: %q", got)
	}
	if got := b.news(giver, id); got != "" {
		t.Fatalf("one's own change is not news: %q", got)
	}
	b.call(docs, "POST", "/"+id+"/seen", nil, 204)
	b.call(giver, "PATCH", "/"+id, obj{"note": "2 хувь"}, 200)
	if got := b.news(docs, id); got != "" {
		t.Fatalf("seen, and a changed detail is not news: %q", got)
	}
	b.call(docs, "POST", "/"+id+"/comments", obj{"text": "Маргааш"}, 204)
	if got := b.news(giver, id); got != "comment" {
		t.Fatalf("the giver hears of a comment: %q", got)
	}
	done := b.call(docs, "PATCH", "/"+id, obj{"status": "done"}, 200)
	if done["doneAt"] == nil || done["note"] != "2 хувь" || b.news(giver, id) != "status" {
		t.Fatalf("done: %v", done)
	}
	if x := b.call(docsManager, "PATCH", "/"+id, obj{"status": "todo"}, 200); x["doneAt"] != nil {
		t.Fatalf("a manager reopens it: %v", x)
	}
	if n := len(b.call(giver, "GET", "/"+id, nil, 200)["events"].([]any)); n != 5 {
		t.Fatalf("%d lines of history, want 5", n)
	}
	b.call(docsManager, "DELETE", "/"+id, nil, 204)
	b.call(giver, "GET", "/"+id, nil, 404)
	if b.news(giver, id) != "" {
		t.Fatal("a deleted task is no news")
	}
	var logged int
	if err := b.Pool.QueryRow(t.Context(), `select count(*) from app.audit_log where target = $1`, "task:"+id).Scan(&logged); err != nil || logged != 6 {
		t.Fatalf("%d log rows, want 6 (%v)", logged, err)
	}
}

// A task for a whole team is anyone's in it to take, and only to take.
func TestTakeATeamTask(t *testing.T) {
	b := board{testutil.Open(t), t}
	_, giver := b.staff("staff", "d2mn")
	aID, a := b.staff("staff", "kt")
	cID, c := b.staff("staff", "kt")
	x := b.call(giver, "POST", "", obj{"title": "SIM карт", "assigneeId": "", "team": "kt"}, 201)
	path := "/" + x["id"].(string)
	b.call(a, "PATCH", path, obj{"status": "done"}, 403)
	b.call(a, "PATCH", path, obj{"assigneeId": cID}, 403)
	b.call(a, "PATCH", path, obj{"assigneeId": aID, "title": "Өөр"}, 403)
	if x := b.call(a, "PATCH", path, obj{"assigneeId": aID, "status": "doing"}, 200); x["assigneeId"] != aID || x["status"] != "doing" {
		t.Fatalf("taken: %v", x)
	}
	b.call(c, "PATCH", path, obj{"assigneeId": cID}, 403) // someone has it now
}

func TestTaskInput(t *testing.T) {
	b := board{testutil.Open(t), t}
	meID, me := b.staff("staff", "d2mn")
	studentID, _ := b.SeedStudent(t, "Bat", "Erdene")
	for name, body := range map[string]obj{
		"no title":      {"assigneeId": meID},
		"blank title":   {"title": " ", "assigneeId": meID},
		"nobody":        {"title": "x"},
		"unknown team":  {"title": "x", "team": "nope"},
		"a student":     {"title": "x", "assigneeId": studentID},
		"bad day":       {"title": "x", "assigneeId": meID, "dueOn": "30/12"},
		"bad status":    {"title": "x", "assigneeId": meID, "status": "later"},
		"half a record": {"title": "x", "assigneeId": meID, "itemId": 5},
	} {
		t.Run(name, func(t *testing.T) { board{b.Env, t}.call(me, "POST", "", body, 400) })
	}
	x := b.call(me, "POST", "", obj{"title": "x", "assigneeId": meID, "dueOn": "2026-12-30"}, 201)
	if x := b.call(me, "PATCH", "/"+x["id"].(string), obj{"dueOn": ""}, 200); x["dueOn"] != nil {
		t.Fatalf("the day is cleared: %v", x)
	}
}

// Linking a student follows the CRM's own rule: a consultant links only a student they can open.
func TestTaskStudent(t *testing.T) {
	b := board{testutil.Open(t, func(c *config.Config) { c.BitrixDemo = true }), t}
	meID, me := b.staff("staff", "d2mn")
	adminID, admin := b.staff("admin")
	list := b.Do(t, "GET", "/admin/v1/crm/records?team=d2mn", admin, nil)
	var recs struct {
		Rows []struct {
			ID           int64 `json:"id"`
			EntityTypeID int   `json:"entityTypeId"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &recs); err != nil || len(recs.Rows) == 0 {
		t.Fatalf("no demo deals: %d %.300s", list.Code, list.Body)
	}
	rec := recs.Rows[0]
	x := b.call(admin, "POST", "", obj{"title": "x", "assigneeId": adminID, "entityTypeId": rec.EntityTypeID, "itemId": rec.ID}, 201)
	if x["student"] == "" || x["team"] != "" {
		t.Fatalf("linked: %v", x)
	}
	b.call(me, "POST", "", obj{"title": "x", "assigneeId": meID, "entityTypeId": rec.EntityTypeID, "itemId": rec.ID}, 404)
}

// The number beside "team" counts what the board lists: not a waiting task about a colleague's student, which a
// consultant's board leaves out.
func TestWaitingCountsWhatTheBoardLists(t *testing.T) {
	b := board{testutil.Open(t, func(c *config.Config) { c.BitrixDemo = true }), t}
	b.Exec(t, `delete from app.staff_tasks`)
	_, consultant := b.staff("staff", "d2mn")
	_, manager := b.staff("manager", "d2mn")
	list := b.Do(t, "GET", "/admin/v1/crm/records?team=d2mn", manager, nil)
	var recs struct {
		Rows []struct {
			ID           int64 `json:"id"`
			EntityTypeID int   `json:"entityTypeId"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &recs); err != nil || len(recs.Rows) == 0 {
		t.Fatalf("no demo deals: %d %.300s", list.Code, list.Body)
	}
	about := b.call(manager, "POST", "", obj{"title": "about a student", "team": "d2mn", "entityTypeId": recs.Rows[0].EntityTypeID, "itemId": recs.Rows[0].ID}, 201)["id"].(string)
	b.call(manager, "POST", "", obj{"title": "for anyone", "team": "d2mn"}, 201)
	if b.has(consultant, "team&team=d2mn", about) {
		t.Fatal("a colleague's student is on the board")
	}
	if n := b.call(consultant, "GET", "/news", nil, 200)["waiting"]; n != 1.0 {
		t.Fatalf("the consultant's number is %v, the board lists 1", n)
	}
	if n := b.call(manager, "GET", "/news", nil, 200)["waiting"]; n != 2.0 {
		t.Fatalf("the manager's number is %v, want 2", n)
	}
}

// An admin viewing the dashboard as someone sees that person's board; the marks of what they have read stay.
func TestTasksViewedAs(t *testing.T) {
	b := board{testutil.Open(t), t}
	admin, _ := b.SeedStaff(t, auth.RoleAdmin)
	personID, person := b.staff("staff", "d2mn")
	b.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id = 88001`)
	b.Exec(t, `update app.staff_members set bitrix_user_id = 88001 where account_id = $1`, personID)
	tok := b.Token(t, admin)
	x := b.call(tok, "POST", "", obj{"title": "x", "assigneeId": personID}, 201)
	id := x["id"].(string)

	set := b.Do(t, "POST", "/admin/v1/crm/admin/view-as", tok, obj{"teams": []string{"d2mn"}, "role": "staff", "bitrixUserId": 88001, "label": "Person"})
	if set.Code != 200 && set.Code != 204 {
		t.Fatalf("view as: %d %s", set.Code, set.Body)
	}
	as := func(method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(t.Context(), method, "/admin/v1/tasks"+path, http.NoBody)
		r.Header.Set("Authorization", "Bearer "+tok)
		for _, c := range set.Result().Cookies() {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		b.Router.ServeHTTP(w, r)
		return w
	}
	var mine struct{ Items []struct{ ID string } }
	if err := json.Unmarshal(as("GET", "?view=mine").Body.Bytes(), &mine); err != nil || len(mine.Items) != 1 || mine.Items[0].ID != id {
		t.Fatalf("their board: %v %v", mine, err)
	}
	if w := as("POST", "/"+id+"/seen"); w.Code != 204 {
		t.Fatalf("seen: %d", w.Code)
	}
	if b.news(person, id) != "created" {
		t.Fatal("still new for the person")
	}
}
