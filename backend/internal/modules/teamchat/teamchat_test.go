package teamchat_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/teamchat"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

const base = "/admin/v1/team-chat"

type person struct{ id, tok string }

func staff(t *testing.T, env *testutil.Env, name, dash string, teams ...string) person {
	t.Helper()
	id, _ := env.SeedStaff(t, auth.RoleConsultant)
	env.SetDashboard(t, id, dash, teams...)
	env.Exec(t, `update app.staff_members set display_name = $2 where account_id = $1`, id, name)
	return person{id, env.Token(t, id)}
}

func call[T any](t *testing.T, env *testutil.Env, method, path string, p person, body any, want int) T {
	t.Helper()
	rec := env.Do(t, method, base+path, p.tok, body)
	if rec.Code != want {
		t.Fatalf("%s %s: got %d, want %d: %s", method, path, rec.Code, want, rec.Body)
	}
	var out T
	if rec.Body.Len() > 0 && want < 300 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

type m = map[string]any

type thread struct {
	Chat   teamchat.Chat
	People []teamchat.Person
	Items  []teamchat.Message
}

func group(t *testing.T, env *testutil.Env, by person, title string, with ...person) teamchat.Chat {
	t.Helper()
	ids := []string{}
	for _, p := range with {
		ids = append(ids, p.id)
	}
	return call[teamchat.Chat](t, env, "POST", "/chats", by, m{"kind": "group", "title": title, "people": ids}, 201)
}

func find(t *testing.T, env *testutil.Env, p person, id string) *teamchat.Chat {
	t.Helper()
	list := call[struct{ Items []teamchat.Chat }](t, env, "GET", "/chats", p, nil, 200)
	for _, c := range list.Items {
		if c.ID == id {
			return &c
		}
	}
	return nil
}

func TestGroupChat(t *testing.T) {
	env := testutil.Open(t)
	bat, bold, manager, outsider := staff(t, env, "Bat", "staff"), staff(t, env, "Bold", "staff"), staff(t, env, "Manager", "manager"), staff(t, env, "Out", "manager")
	adminID, _ := env.SeedStaff(t, auth.RoleAdmin)
	admin := person{adminID, env.Token(t, adminID)}
	student, _ := env.SeedStudent(t, "A", "Student")

	call[any](t, env, "POST", "/chats", bat, m{"kind": "group", "title": " ", "people": []string{bold.id}}, 400)
	call[any](t, env, "POST", "/chats", bat, m{"kind": "group", "title": "No one", "people": []string{student}}, 400) // a student is nobody here
	g := group(t, env, bat, "  Visa   March ", bold, person{id: student})
	if g.Title != "Visa March" || g.People != 2 || !g.CanManage {
		t.Fatalf("new group: %+v", g)
	}
	path := "/chats/" + g.ID

	// Being brought in counts as unread, the maker's own line does not.
	if c := find(t, env, bold, g.ID); c == nil || c.Unread != 1 || c.CanManage {
		t.Fatalf("Bold's list: %+v", c)
	}
	first := call[teamchat.Message](t, env, "POST", path+"/messages", bat, m{"body": "hello", "clientMessageId": "x1"}, 201)
	again := call[teamchat.Message](t, env, "POST", path+"/messages", bat, m{"body": "hello", "clientMessageId": "x1"}, 201)
	if first.ID != again.ID {
		t.Fatal("a retry wrote the message twice")
	}
	if c := find(t, env, bat, g.ID); c.Unread != 0 || c.LastMessage.Body != "hello" {
		t.Fatalf("Bat's list: %+v", c)
	}
	// Reading without seen leaves it unread.
	call[thread](t, env, "GET", path+"/messages", bold, nil, 200)
	if c := find(t, env, bold, g.ID); c.Unread != 2 {
		t.Fatalf("unread = %d, want 2", c.Unread)
	}
	call[thread](t, env, "GET", path+"/messages?seen=1", bold, nil, 200)
	if c := find(t, env, bold, g.ID); c.Unread != 0 {
		t.Fatalf("unread after reading = %d", c.Unread)
	}
	reply := call[teamchat.Message](t, env, "POST", path+"/messages", bold, m{"body": "hi", "replyTo": first.ID}, 201)
	if reply.ReplyTo == nil || reply.ReplyTo.Body != "hello" || reply.ReplyTo.SenderName != "Bat" {
		t.Fatalf("reply: %+v", reply.ReplyTo)
	}

	// Nobody outside the group gets in, managers and admins included.
	for _, p := range []person{outsider, admin} {
		if find(t, env, p, g.ID) != nil {
			t.Error("someone outside the group sees it")
		}
		call[any](t, env, "GET", path+"/messages", p, nil, 404)
		call[any](t, env, "POST", path+"/messages", p, m{"body": "x"}, 404)
		call[any](t, env, "POST", path+"/people", p, m{"people": []string{p.id}}, 404)
		call[any](t, env, "PATCH", path, p, m{"title": "x"}, 404)
		call[any](t, env, "DELETE", path, p, nil, 404)
	}
	// A reply can't quote another chat's message.
	other := group(t, env, outsider, "Other", admin)
	if msg := call[teamchat.Message](t, env, "POST", "/chats/"+other.ID+"/messages", outsider, m{"body": "x", "replyTo": first.ID}, 201); msg.ReplyTo != nil {
		t.Error("quoted a message of another chat")
	}

	// Own messages only.
	own := path + "/messages/" + strconv.FormatInt(first.ID, 10)
	call[any](t, env, "PATCH", own, bold, m{"body": "changed"}, 403)
	call[any](t, env, "DELETE", own, bold, nil, 403)
	if e := call[teamchat.Message](t, env, "PATCH", own, bat, m{"body": "hello all"}, 200); e.EditedAt == nil || e.Body != "hello all" {
		t.Fatalf("edit: %+v", e)
	}
	call[any](t, env, "DELETE", own, bat, nil, 200)
	th := call[thread](t, env, "GET", path+"/messages", bold, nil, 200)
	for _, x := range th.Items {
		if x.ID == first.ID && (!x.Deleted || x.Body != "") || x.ReplyTo != nil && (x.ReplyTo.Body != "" || !x.ReplyTo.Deleted) {
			t.Fatalf("deleted text is still there: %+v", x)
		}
	}

	// Anyone adds; only the owner or a manager in the group takes out or closes.
	call[teamchat.Chat](t, env, "POST", path+"/people", bold, m{"people": []string{manager.id, bold.id}}, 200)
	if c := find(t, env, manager, g.ID); c == nil || c.Unread != 1 || !c.CanManage {
		t.Fatalf("added manager's list: %+v", c)
	}
	call[any](t, env, "DELETE", path+"/people/"+manager.id, bold, nil, 403)
	call[any](t, env, "DELETE", path, bold, nil, 403)
	// The owner leaves: the group passes on, and they can't read it any more.
	call[any](t, env, "DELETE", path+"/people/"+bat.id, bat, nil, 204)
	call[any](t, env, "GET", path+"/messages", bat, nil, 404)
	if c := find(t, env, bold, g.ID); c.OwnerID == nil || *c.OwnerID != bold.id || !c.CanManage {
		t.Fatalf("owner after leaving: %+v", c)
	}
	// A deactivated colleague is out at once.
	env.Exec(t, `update app.staff_members set active = false where account_id = $1`, bold.id)
	call[any](t, env, "GET", path+"/messages", bold, nil, 403)
	if c := find(t, env, manager, g.ID); c.People != 1 {
		t.Fatalf("people = %d", c.People)
	}
	call[any](t, env, "DELETE", path, manager, nil, 204)
	if find(t, env, manager, g.ID) != nil {
		t.Error("closed group is still listed")
	}
}

func TestTeamAndDirectChats(t *testing.T) {
	env := testutil.Open(t)
	env.Exec(t, `update app.staff_members set teams = '{}'`) // other tests' people
	a, b := staff(t, env, "Aya", "staff", "docs"), staff(t, env, "Bek", "manager", "docs")
	alone := staff(t, env, "Solo", "staff", "fr")

	team := func(p person) *teamchat.Chat {
		for _, c := range call[struct{ Items []teamchat.Chat }](t, env, "GET", "/chats", p, nil, 200).Items {
			if c.Kind == "team" {
				return &c
			}
		}
		return nil
	}
	c := team(a)
	if c == nil || c.Team != "docs" || c.People != 2 {
		t.Fatalf("team chat: %+v", c)
	}
	if team(alone) != nil {
		t.Error("a team of one got a chat")
	}
	call[teamchat.Message](t, env, "POST", "/chats/"+c.ID+"/messages", a, m{"body": "team"}, 201)
	if x := team(b); x.ID != c.ID || x.Unread != 1 || x.CanManage {
		t.Fatalf("colleague's team chat: %+v", x)
	}
	call[any](t, env, "PATCH", "/chats/"+c.ID, b, m{"title": "x"}, 409)
	call[any](t, env, "DELETE", "/chats/"+c.ID+"/people/"+a.id, b, nil, 409)
	call[any](t, env, "GET", "/chats/"+c.ID+"/messages", alone, nil, 404)
	// Changing team changes chat.
	env.SetDashboard(t, a.id, "staff", "fr")
	call[any](t, env, "GET", "/chats/"+c.ID+"/messages", a, nil, 404)

	d := call[teamchat.Chat](t, env, "POST", "/chats", a, m{"kind": "direct", "people": []string{b.id}}, 201)
	if d.Title != "Bek" {
		t.Fatalf("direct chat title %q", d.Title)
	}
	if find(t, env, b, d.ID) != nil {
		t.Error("an empty direct chat shows to the other person")
	}
	call[teamchat.Message](t, env, "POST", "/chats/"+d.ID+"/messages", a, m{"body": "psst"}, 201)
	if x := find(t, env, b, d.ID); x == nil || x.Title != "Aya" || x.Unread != 1 {
		t.Fatalf("direct chat for the other: %+v", x)
	}
	if same := call[teamchat.Chat](t, env, "POST", "/chats", b, m{"kind": "direct", "people": []string{a.id}}, 201); same.ID != d.ID {
		t.Error("two direct chats for one pair")
	}
	call[any](t, env, "POST", "/chats", a, m{"kind": "direct", "people": []string{a.id}}, 400)

	// Muting and pinning are the person's own.
	call[teamchat.Chat](t, env, "PUT", "/chats/"+d.ID+"/prefs", b, m{"muted": true, "pinned": true}, 200)
	if x := call[teamchat.Chat](t, env, "PUT", "/chats/"+d.ID+"/prefs", b, m{"muted": false}, 200); x.Muted || !x.Pinned || x.Unread != 1 {
		t.Fatalf("prefs: %+v", x)
	}
	if x := find(t, env, a, d.ID); x.Pinned {
		t.Error("one person's pin shows to another")
	}
}

func TestFiles(t *testing.T) {
	env := testutil.Open(t)
	store := storage.NewMemory()
	env.Deps.Storage = store
	a, b, out := staff(t, env, "A", "staff"), staff(t, env, "B", "staff"), staff(t, env, "C", "admin")
	g := group(t, env, a, "Files", b)
	upload := func(p person, name, content string, want int) teamchat.Message {
		t.Helper()
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		part, _ := w.CreateFormFile("file", name)
		part.Write([]byte(content))           //nolint:errcheck
		w.WriteField("clientMessageId", name) //nolint:errcheck
		w.Close()
		req := httptest.NewRequest("POST", base+"/chats/"+g.ID+"/files", &buf)
		req.Header.Set("Authorization", "Bearer "+p.tok)
		req.Header.Set("Content-Type", w.FormDataContentType())
		rec := httptest.NewRecorder()
		env.Router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("upload: %d %s", rec.Code, rec.Body)
		}
		var msg teamchat.Message
		json.Unmarshal(rec.Body.Bytes(), &msg) //nolint:errcheck
		return msg
	}
	upload(out, "x.txt", "x", 404)
	upload(a, "empty.txt", "", 400)
	msg := upload(a, "Гэрээ.hwp", "\x01\x02hwp", 201)
	if msg.File == nil || msg.File.Name != "Гэрээ.hwp" || msg.File.Preview != "none" {
		t.Fatalf("file: %+v", msg.File)
	}
	open := "/chats/" + g.ID + "/files/" + msg.File.ID
	rec := env.Do(t, "GET", base+open, b.tok, nil)
	if rec.Code != 200 || rec.Body.String() != "\x01\x02hwp" || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("open: %d %v", rec.Code, rec.Header())
	}
	call[any](t, env, "GET", open, out, nil, 404)
	// A page can't run in the dashboard's address.
	page := upload(a, "p.html", "<html><script>alert(1)</script>", 201)
	rec = env.Do(t, "GET", base+"/chats/"+g.ID+"/files/"+page.File.ID, b.tok, nil)
	if ct := rec.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Errorf("html is served as %s", ct)
	}

	call[any](t, env, "DELETE", "/chats/"+g.ID+"/messages/"+strconv.FormatInt(msg.ID, 10), a, nil, 200)
	call[any](t, env, "GET", open, b, nil, 404)
	var n int
	if err := env.Pool.QueryRow(context.Background(), `select count(*) from app.jobs where kind = 'teamchat.file.delete' and payload->>'fileId' = $1`, msg.File.ID).Scan(&n); err != nil || n != 1 {
		t.Errorf("file removal queued %d times (%v)", n, err)
	}
}

func TestLive(t *testing.T) {
	env := testutil.Open(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	go env.App.TeamChat.RunLive(ctx)
	a, b, out := staff(t, env, "A", "staff"), staff(t, env, "B", "staff"), staff(t, env, "C", "admin")
	g := group(t, env, a, "Live", b)
	srv := httptest.NewServer(env.Router)
	defer srv.Close()
	dial := func(p person) *websocket.Conn {
		// The listener starting closes sockets once; dial after it is up.
		conn, _, err := websocket.Dial(ctx, srv.URL+base+"/ws", &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + p.tok}}}) //nolint:bodyclose
		if err != nil {
			t.Fatal(err)
		}
		return conn
	}
	for { // until LISTEN is running
		var n int
		if err := env.Pool.QueryRow(ctx, `select count(*) from pg_stat_activity where datname = current_database() and query = 'listen eduline_team_chat'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	bs, cs := dial(b), dial(out)
	defer bs.CloseNow() //nolint:errcheck
	defer cs.CloseNow() //nolint:errcheck
	time.Sleep(100 * time.Millisecond)

	next := func() teamchat.LiveEvent {
		t.Helper()
		var ev teamchat.LiveEvent
		if err := wsjson.Read(ctx, bs, &ev); err != nil {
			t.Fatal(err)
		}
		return ev
	}
	call[any](t, env, "POST", "/chats/"+g.ID+"/messages", a, m{"body": "live"}, 201)
	if ev := next(); ev.Type != "message" || ev.ChatID != g.ID || ev.Alert == nil || ev.Alert.Body != "live" || ev.Alert.Title != "Live" {
		t.Fatalf("event: %+v", ev)
	}
	call[any](t, env, "PUT", "/chats/"+g.ID+"/prefs", b, m{"muted": true}, 200)
	call[any](t, env, "POST", "/chats/"+g.ID+"/messages", a, m{"body": "quiet"}, 201)
	if ev := next(); ev.Type != "message" || ev.Alert != nil {
		t.Fatalf("muted chat still alerts: %+v", ev)
	}
	call[any](t, env, "DELETE", "/chats/"+g.ID+"/people/"+b.id, a, nil, 204)
	if ev := next(); ev.Type != "changed" || ev.ChatID != g.ID {
		t.Fatalf("taken out: %+v", ev)
	}
	call[any](t, env, "POST", "/chats/"+g.ID+"/messages", a, m{"body": "secret"}, 201)
	for who, conn := range map[string]*websocket.Conn{"someone taken out": bs, "an outsider": cs} {
		quiet, done := context.WithTimeout(ctx, 300*time.Millisecond)
		var ev teamchat.LiveEvent
		if err := wsjson.Read(quiet, conn, &ev); err == nil {
			t.Errorf("%s still hears the chat: %+v", who, ev)
		}
		done()
	}
}
