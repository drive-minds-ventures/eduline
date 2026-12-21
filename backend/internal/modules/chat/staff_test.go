package chat_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func TestStaffAndStudentChatSockets(t *testing.T) {
	env := testutil.Open(t)
	peer := testutil.Open(t)
	student, _ := env.SeedStudent(t, "Test", "Chat")
	consultant, _ := env.SeedStaff(t, auth.RoleConsultant)
	other, _ := env.SeedStaff(t, auth.RoleConsultant)
	studentToken, consultantToken := env.Token(t, student), env.Token(t, consultant)
	var conversation string
	if err := env.Pool.QueryRow(context.Background(), `insert into app.conversations (student_id, consultant_id) values ($1, $2) returning id`, student, consultant).Scan(&conversation); err != nil {
		t.Fatal(err)
	}
	history := "/admin/v1/chat/conversations/" + conversation + "/messages"
	if r := env.Do(t, http.MethodGet, history, env.Token(t, other), nil); r.Code != http.StatusNotFound {
		t.Fatalf("unassigned consultant read: status %d", r.Code)
	}

	server := httptest.NewServer(env.Router)
	defer server.Close()
	peerServer := httptest.NewServer(peer.Router)
	defer peerServer.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	go env.App.Chat.RunFanout(ctx)
	go peer.App.Chat.RunFanout(ctx)
	for !env.App.Chat.FanoutReady() || !peer.App.Chat.FanoutReady() {
		select {
		case <-ctx.Done():
			t.Fatal("chat listeners did not start")
		case <-time.After(10 * time.Millisecond):
		}
	}
	connect := func(base, path, token string) *websocket.Conn {
		t.Helper()
		opts := &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + token}}}
		if path == "/v1/chat/ws" {
			opts = &websocket.DialOptions{
				Subprotocols: []string{"eduline-chat", "eduline-auth." + token},
				HTTPHeader:   http.Header{"Cookie": {auth.StaffCookie + "=" + consultantToken}},
			}
		}
		c, _, err := websocket.Dial(ctx, strings.Replace(base, "http", "ws", 1)+path, opts)
		if err != nil {
			t.Fatal(err)
		}
		if path == "/v1/chat/ws" && c.Subprotocol() != "eduline-chat" {
			t.Fatalf("unexpected negotiated chat protocol: %q", c.Subprotocol())
		}
		t.Cleanup(func() { _ = c.CloseNow() })
		return c
	}
	mobile := connect(peerServer.URL, "/v1/chat/ws", studentToken)
	defer mobile.CloseNow() //nolint:errcheck
	dashboard := connect(server.URL, "/admin/v1/chat/ws?conversationId="+conversation, consultantToken)
	defer dashboard.CloseNow() //nolint:errcheck
	assertMessage := func(sender *testutil.Env, path, token, body, senderName string, recipient *websocket.Conn) {
		t.Helper()
		payload := map[string]string{"body": body, "clientMessageId": "retry-test"}
		r := sender.Do(t, http.MethodPost, path, token, payload)
		if r.Code != http.StatusCreated {
			t.Fatalf("send: %d %s", r.Code, r.Body)
		}
		var sent struct{ ID int64 }
		if err := json.Unmarshal(r.Body.Bytes(), &sent); err != nil {
			t.Fatal(err)
		}
		retry := sender.Do(t, http.MethodPost, path, token, payload)
		var repeated struct{ ID int64 }
		if retry.Code != http.StatusCreated || json.Unmarshal(retry.Body.Bytes(), &repeated) != nil || repeated.ID != sent.ID {
			t.Fatalf("retry created a different message: %d %s", retry.Code, retry.Body)
		}
		var event struct {
			Type    string
			Message struct {
				ID         int64
				Body       string
				SenderName string
			}
		}
		if err := wsjson.Read(ctx, recipient, &event); err != nil {
			t.Fatal(err)
		}
		if event.Type != "message" || event.Message.ID != sent.ID || event.Message.Body != body || event.Message.SenderName != senderName {
			t.Fatalf("unexpected event: %+v", event)
		}
	}
	assertMessage(env, history, consultantToken, "Teacher message", "Test consultant", mobile)
	// The dashboard also receives its own committed message.
	var echo any
	if err := wsjson.Read(ctx, dashboard, &echo); err != nil {
		t.Fatal(err)
	}
	assertMessage(peer, "/v1/chat/messages", studentToken, "Student reply", "Test Chat", dashboard)
	var firstPage struct {
		Items      []json.RawMessage
		NextCursor string
	}
	first := env.Do(t, http.MethodGet, history+"?limit=1", consultantToken, nil)
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &firstPage) != nil ||
		len(firstPage.Items) != 1 || firstPage.NextCursor == "" {
		t.Fatalf("first message page: %d %s", first.Code, first.Body)
	}
	before := env.Do(t, http.MethodGet, history+"?cursor="+firstPage.NextCursor, consultantToken, nil)
	if before.Code != http.StatusOK || !strings.Contains(before.Body.String(), "Teacher message") ||
		strings.Contains(before.Body.String(), "Student reply") {
		t.Fatalf("older message page: %d %s", before.Code, before.Body)
	}

	env.Exec(t, `update app.conversations set consultant_id = $2 where id = $1`, conversation, other)
	r := peer.Do(t, http.MethodPost, history, peer.Token(t, other), map[string]string{"body": "After reassignment"})
	if r.Code != http.StatusCreated {
		t.Fatalf("new consultant send: %d %s", r.Code, r.Body)
	}
	var blocked any
	if err := wsjson.Read(ctx, dashboard, &blocked); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("old consultant connection after reassignment: %v", err)
	}

}
