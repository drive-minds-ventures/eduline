package notifications_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// An announcement reaches every student of the chosen group (and nobody else) as an inbox row with a queued push;
// the student reads it, the unread count drops, and the dashboard's list counts the read.
func TestAnnouncement(t *testing.T) {
	e := testutil.Open(t)
	ctx := context.Background()

	// A group of our own, hidden from the app's picker, so the dev database's students aren't sent anything.
	group := "test-ann-" + uuid.NewString()[:8]
	e.Exec(t, `insert into app.groups (id, name, active) values ($1, 'Test announcements', false)`, group)
	inA, _ := e.SeedStudent(t, "Ann", "One")
	inB, _ := e.SeedStudent(t, "Ann", "Two")
	out, _ := e.SeedStudent(t, "Ann", "Other") // stays in academy
	e.SetStudentGroup(t, inA, group)
	e.SetStudentGroup(t, inB, group)
	guardian, _ := e.SeedGuardian(t)
	e.LinkGuardian(t, guardian, inA)

	consultant, _ := e.SeedStaff(t, auth.RoleConsultant)
	if res := e.Do(t, http.MethodPost, "/admin/v1/announcements", e.Token(t, consultant), map[string]any{"title": "x", "body": "x"}); res.Code != http.StatusForbidden {
		t.Fatalf("a consultant who is no manager: %d, want 403", res.Code)
	}
	e.SetDashboard(t, consultant, "manager", "d2mn")
	viewer, _ := e.SeedStaff(t, auth.RoleViewer)
	staffTok, viewerTok := e.Token(t, consultant), e.Token(t, viewer)

	body := map[string]any{"title": "  Visa interview  ", "body": "Bring your passport on Friday.", "groupIds": []string{group}, "route": "/journey"}

	if res := e.Do(t, http.MethodPost, "/admin/v1/announcements", viewerTok, body); res.Code != http.StatusForbidden {
		t.Fatalf("viewer send: %d, want 403", res.Code)
	}
	for _, bad := range []map[string]any{
		{"title": "", "body": "x"},
		{"title": "x", "body": strings.Repeat("я", 1001)},
		{"title": "x", "body": "x", "groupIds": []string{"no-such-group"}},
		{"title": "x", "body": "x", "route": "https://evil.example"},
	} {
		if res := e.Do(t, http.MethodPost, "/admin/v1/announcements", staffTok, bad); res.Code != http.StatusBadRequest {
			t.Fatalf("%v: %d, want 400", bad, res.Code)
		}
	}

	res := e.Do(t, http.MethodPost, "/admin/v1/announcements", staffTok, body)
	if res.Code != http.StatusCreated {
		t.Fatalf("send: %d %s", res.Code, res.Body)
	}
	var sent struct {
		ID         string            `json:"id"`
		Title      string            `json:"title"`
		Recipients int               `json:"recipients"`
		GroupIDs   []string          `json:"groupIds"`
		Data       map[string]string `json:"data"`
		SentBy     *string           `json:"sentBy"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &sent)
	if sent.Recipients != 2 || sent.Title != "Visa interview" || sent.Data["route"] != "/journey" || sent.SentBy == nil {
		t.Fatalf("sent = %+v, want 2 recipients, trimmed title, route, sender", sent)
	}

	// The pushes are queued together, each recipient by their own row.
	var jobsQueued int
	if err := e.Pool.QueryRow(ctx, `
		select count(*) from app.jobs j join app.notifications n on j.payload->'notificationIds' @> to_jsonb(n.id)
		where j.kind = 'push.send' and n.announcement_id = $1`, sent.ID).Scan(&jobsQueued); err != nil {
		t.Fatal(err)
	}
	if jobsQueued != 2 {
		t.Fatalf("pushes queued = %d, want 2", jobsQueued)
	}

	type inbox struct {
		Items []struct {
			ID     int64          `json:"id"`
			Source string         `json:"source"`
			Title  string         `json:"title"`
			Read   bool           `json:"read"`
			Data   map[string]any `json:"data"`
		} `json:"items"`
	}
	unread := func(tok string) int {
		var u struct{ Count int }
		_ = json.Unmarshal(e.Do(t, http.MethodGet, "/v1/notifications/unread", tok, nil).Body.Bytes(), &u)
		return u.Count
	}
	tokA := e.Token(t, inA)
	var box inbox
	_ = json.Unmarshal(e.Do(t, http.MethodGet, "/v1/notifications", tokA, nil).Body.Bytes(), &box)
	if len(box.Items) != 1 || box.Items[0].Source != "admin" || box.Items[0].Data["announcementId"] != sent.ID || box.Items[0].Read {
		t.Fatalf("A's inbox = %+v", box.Items)
	}
	if n := unread(tokA); n != 1 {
		t.Fatalf("A unread = %d, want 1", n)
	}
	for who, id := range map[string]string{"other group": out, "guardian": guardian} {
		var b inbox
		_ = json.Unmarshal(e.Do(t, http.MethodGet, "/v1/notifications", e.Token(t, id), nil).Body.Bytes(), &b)
		if len(b.Items) != 0 {
			t.Fatalf("%s got %d notifications, want none", who, len(b.Items))
		}
	}

	// Reading: someone else can't mark A's row; A can.
	path := "/v1/notifications/" + jsonNum(box.Items[0].ID) + "/read"
	e.Do(t, http.MethodPost, path, e.Token(t, inB), nil)
	if n := unread(tokA); n != 1 {
		t.Fatalf("B marked A's notification read")
	}
	if res := e.Do(t, http.MethodPost, path, tokA, nil); res.Code != http.StatusNoContent {
		t.Fatalf("read: %d", res.Code)
	}
	if n := unread(tokA); n != 0 {
		t.Fatalf("A unread after read = %d", n)
	}
	tokB := e.Token(t, inB)
	if res := e.Do(t, http.MethodPost, "/v1/notifications/read-all", tokB, nil); res.Code != http.StatusNoContent || unread(tokB) != 0 {
		t.Fatalf("read-all: %d, unread %d", res.Code, unread(tokB))
	}

	var list struct {
		Items []struct {
			ID         string `json:"id"`
			Recipients int    `json:"recipients"`
			Read       int    `json:"read"`
		} `json:"items"`
	}
	_ = json.Unmarshal(e.Do(t, http.MethodGet, "/admin/v1/announcements?limit=100", viewerTok, nil).Body.Bytes(), &list)
	found := false
	for _, it := range list.Items {
		if it.ID == sent.ID {
			found = true
			if it.Recipients != 2 || it.Read != 2 {
				t.Fatalf("listed %+v, want 2 recipients, 2 read", it)
			}
		}
	}
	if !found {
		t.Fatal("announcement missing from the dashboard list")
	}
}

func jsonNum(n int64) string { b, _ := json.Marshal(n); return string(b) }

// Picked by name: only those students get it, not the rest of their group; the list names them.
func TestAnnouncementToStudents(t *testing.T) {
	e := testutil.Open(t)
	ctx := context.Background()

	group := "test-ann-" + uuid.NewString()[:8]
	e.Exec(t, `insert into app.groups (id, name, active) values ($1, 'Test announcements', false)`, group)
	picked, _ := e.SeedStudent(t, "Pick", "Ed")
	classmate, _ := e.SeedStudent(t, "Not", "Picked")
	e.SetStudentGroup(t, picked, group)
	e.SetStudentGroup(t, classmate, group)
	guardian, _ := e.SeedGuardian(t)
	consultant, _ := e.SeedStaff(t, auth.RoleConsultant)
	e.SetDashboard(t, consultant, "manager", "d2mn")
	tok := e.Token(t, consultant)

	for name, bad := range map[string]map[string]any{
		"not a uuid":   {"title": "x", "body": "x", "studentIds": []string{"abc"}},
		"unknown":      {"title": "x", "body": "x", "studentIds": []string{uuid.NewString()}},
		"guardian":     {"title": "x", "body": "x", "studentIds": []string{guardian}},
		"staff":        {"title": "x", "body": "x", "studentIds": []string{consultant}},
		"group + kids": {"title": "x", "body": "x", "studentIds": []string{picked}, "groupIds": []string{group}},
	} {
		if res := e.Do(t, http.MethodPost, "/admin/v1/announcements", tok, bad); res.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d, want 400", name, res.Code)
		}
	}

	res := e.Do(t, http.MethodPost, "/admin/v1/announcements", tok,
		map[string]any{"title": "Your visa is ready", "body": "Come pick it up.", "studentIds": []string{picked, " " + picked}})
	if res.Code != http.StatusCreated {
		t.Fatalf("send: %d %s", res.Code, res.Body)
	}
	type ref struct{ ID, Name string }
	var sent struct {
		ID         string   `json:"id"`
		Recipients int      `json:"recipients"`
		StudentIDs []string `json:"studentIds"`
		Students   []ref    `json:"students"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &sent)
	if sent.Recipients != 1 || len(sent.StudentIDs) != 1 || len(sent.Students) != 1 || sent.Students[0].ID != picked || sent.Students[0].Name == "" {
		t.Fatalf("sent = %+v, want one named recipient", sent)
	}
	got := map[string]int{}
	rows, err := e.Pool.Query(ctx, `select account_id::text, count(*) from app.notifications where announcement_id = $1 group by 1`, sent.ID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id string
		var n int
		_ = rows.Scan(&id, &n)
		got[id] = n
	}
	rows.Close()
	if len(got) != 1 || got[picked] != 1 {
		t.Fatalf("inbox rows = %v, want only the picked student", got)
	}

	var list struct {
		Items []struct {
			ID       string `json:"id"`
			Students []ref  `json:"students"`
		} `json:"items"`
	}
	_ = json.Unmarshal(e.Do(t, http.MethodGet, "/admin/v1/announcements?limit=100", tok, nil).Body.Bytes(), &list)
	for _, it := range list.Items {
		if it.ID == sent.ID {
			if len(it.Students) != 1 || it.Students[0].ID != picked {
				t.Fatalf("listed students = %+v", it.Students)
			}
			return
		}
	}
	t.Fatal("announcement missing from the dashboard list")
}
