package chat_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// The dashboard's desktop alerts: the first call only sets the cursor; then a consultant hears about their own
// student's messages (not another consultant's, not their own replies), an admin about every student's, and a
// viewer is refused.
func TestStaffChatAlerts(t *testing.T) {
	e := testutil.Open(t)
	ctx := context.Background()
	mine, _ := e.SeedStudent(t, "Alert", "Mine")
	theirs, _ := e.SeedStudent(t, "Alert", "Theirs")
	consultant, _ := e.SeedStaff(t, auth.RoleConsultant)
	other, _ := e.SeedStaff(t, auth.RoleConsultant)
	admin, _ := e.SeedStaff(t, auth.RoleAdmin)
	viewer, _ := e.SeedStaff(t, auth.RoleViewer)
	conv := func(student, staff string) string {
		var id string
		if err := e.Pool.QueryRow(ctx, `insert into app.conversations (student_id, consultant_id) values ($1, $2) returning id`, student, staff).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	mineConv := conv(mine, consultant)
	conv(theirs, other)

	type page struct {
		Items []struct {
			ID, ConversationID, StudentID, StudentName, Body string
		}
		Cursor string
	}
	poll := func(tok, after string) page {
		t.Helper()
		res := e.Do(t, http.MethodGet, "/admin/v1/chat/alerts?after="+after, tok, nil)
		if res.Code != http.StatusOK {
			t.Fatalf("alerts: %d %s", res.Code, res.Body)
		}
		var p page
		_ = json.Unmarshal(res.Body.Bytes(), &p)
		return p
	}
	say := func(student, body string) {
		t.Helper()
		if res := e.Do(t, http.MethodPost, "/v1/chat/messages", e.Token(t, student), map[string]any{"body": body}); res.Code >= 300 {
			t.Fatalf("student send: %d %s", res.Code, res.Body)
		}
		runJobs(t, e)
	}

	if res := e.Do(t, http.MethodGet, "/admin/v1/chat/alerts", e.Token(t, viewer), nil); res.Code != http.StatusForbidden {
		t.Fatalf("viewer: %d, want 403", res.Code)
	}

	say(mine, "before the dashboard opened")
	cTok, aTok := e.Token(t, consultant), e.Token(t, admin)
	c0, a0 := poll(cTok, ""), poll(aTok, "")
	if len(c0.Items) != 0 || len(a0.Items) != 0 || c0.Cursor == "" || a0.Cursor == "" {
		t.Fatalf("first call should only set the cursor: %+v %+v", c0, a0)
	}

	say(mine, "Сайн байна уу, визний асуулт байна")
	say(theirs, "someone else's student")
	if res := e.Do(t, http.MethodPost, "/admin/v1/chat/conversations/"+mineConv+"/messages", cTok, map[string]any{"body": "my own reply"}); res.Code >= 300 {
		t.Fatalf("staff reply: %d %s", res.Code, res.Body)
	}

	c1 := poll(cTok, c0.Cursor)
	if len(c1.Items) != 1 || c1.Items[0].Body != "Сайн байна уу, визний асуулт байна" || c1.Items[0].ConversationID != mineConv || c1.Items[0].StudentName == "" {
		t.Fatalf("consultant alerts = %+v, want only their student's new message", c1.Items)
	}
	if again := poll(cTok, c1.Cursor); len(again.Items) != 0 {
		t.Fatalf("same alert twice: %+v", again.Items)
	}
	a1 := poll(aTok, a0.Cursor)
	if len(a1.Items) != 2 {
		t.Fatalf("admin alerts = %+v, want both students' messages", a1.Items)
	}
	// A cursor of the other kind (the role changed) starts over instead of replaying.
	if p := poll(cTok, a1.Cursor); len(p.Items) != 0 || p.Cursor[:2] != "n:" {
		t.Fatalf("foreign cursor: %+v", p)
	}
}

// The student app's chat tab: staff replies count as unread until the student reads them (opening the chat or
// POST /v1/chat/read); their own messages never count; chat stays out of the notifications inbox and the bell.
func TestStudentChatUnread(t *testing.T) {
	e := testutil.Open(t)
	ctx := context.Background()
	student, _ := e.SeedStudent(t, "Badge", "Student")
	consultant, _ := e.SeedStaff(t, auth.RoleConsultant)
	var conv string
	if err := e.Pool.QueryRow(ctx, `insert into app.conversations (student_id, consultant_id) values ($1, $2) returning id`, student, consultant).Scan(&conv); err != nil {
		t.Fatal(err)
	}
	sTok, cTok := e.Token(t, student), e.Token(t, consultant)
	unread := func() int {
		t.Helper()
		var c struct {
			ID     string
			Unread int
		}
		res := e.Do(t, http.MethodGet, "/v1/chat", sTok, nil)
		_ = json.Unmarshal(res.Body.Bytes(), &c)
		if res.Code != http.StatusOK || c.ID != conv {
			t.Fatalf("GET /v1/chat: %d %s", res.Code, res.Body)
		}
		return c.Unread
	}
	staffSays := func(body string) {
		t.Helper()
		if res := e.Do(t, http.MethodPost, "/admin/v1/chat/conversations/"+conv+"/messages", cTok, map[string]any{"body": body}); res.Code >= 300 {
			t.Fatalf("staff send: %d %s", res.Code, res.Body)
		}
	}

	e.Do(t, http.MethodPost, "/v1/chat/messages", sTok, map[string]any{"body": "my own question"})
	if n := unread(); n != 0 {
		t.Fatalf("own message counted: %d", n)
	}
	staffSays("first answer")
	staffSays("second answer")
	if n := unread(); n != 2 {
		t.Fatalf("unread = %d, want 2", n)
	}
	runJobs(t, e)
	// Pushed (a notification row exists) but not in the inbox or the bell.
	var rows int
	_ = e.Pool.QueryRow(ctx, `select count(*) from app.notifications where account_id = $1 and source = 'chat'`, student).Scan(&rows)
	if rows != 2 {
		t.Fatalf("chat notifications = %d, want 2 (one push each)", rows)
	}
	var box struct{ Items []struct{ Source string } }
	_ = json.Unmarshal(e.Do(t, http.MethodGet, "/v1/notifications", sTok, nil).Body.Bytes(), &box)
	var bell struct{ Count int }
	_ = json.Unmarshal(e.Do(t, http.MethodGet, "/v1/notifications/unread", sTok, nil).Body.Bytes(), &bell)
	if len(box.Items) != 0 || bell.Count != 0 {
		t.Fatalf("chat in the inbox: %+v, bell %d", box.Items, bell.Count)
	}

	if res := e.Do(t, http.MethodPost, "/v1/chat/read", sTok, nil); res.Code != http.StatusNoContent {
		t.Fatalf("read: %d", res.Code)
	}
	if n := unread(); n != 0 {
		t.Fatalf("after read: %d", n)
	}
	staffSays("third answer")
	if n := unread(); n != 1 {
		t.Fatalf("new reply: %d, want 1", n)
	}
	e.Do(t, http.MethodGet, "/v1/chat/messages", sTok, nil) // opening the chat reads it too
	if n := unread(); n != 0 {
		t.Fatalf("after opening the chat: %d", n)
	}
}
