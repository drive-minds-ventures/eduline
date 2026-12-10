package chat_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func TestBitrixChatAssignmentFollowsCurrentOwner(t *testing.T) {
	var owner atomic.Int64
	owner.Store(71)
	bitrix := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		deal := map[string]any{"id": 8100, "contactId": 8101, "assignedById": owner.Load()}
		var result any
		switch strings.TrimSuffix(r.URL.Path, ".json") {
		case "/rest/1/test/crm.item.get":
			result = map[string]any{"item": deal}
		case "/rest/1/test/crm.item.list":
			result = map[string]any{"items": []any{deal}}
		default:
			t.Errorf("unexpected Bitrix call: %s", r.URL.Path)
			w.WriteHeader(404)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": result})
	}))
	defer bitrix.Close()
	env := testutil.Open(t, func(c *config.Config) { c.BitrixWebhookURL = bitrix.URL + "/rest/1/test" })
	student, _ := env.SeedStudent(t, "Chat", "Owner")
	first, _ := env.SeedStaff(t, auth.RoleConsultant)
	second, _ := env.SeedStaff(t, auth.RoleConsultant)
	env.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id = 8101`)
	env.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id in (71, 72)`)
	env.Exec(t, `update app.students set bitrix_contact_id = 8101 where account_id = $1`, student)
	env.Exec(t, `update app.staff_members set bitrix_user_id = 71 where account_id = $1`, first)
	env.Exec(t, `update app.staff_members set bitrix_user_id = 72 where account_id = $1`, second)
	firstToken, secondToken := env.Token(t, first), env.Token(t, second)
	const root = "/admin/v1/chat/conversations"
	const lookup = "/admin/v1/chat/student?contactId=8101&dealId=8100"
	assert := func(method, path, token string, body any, status int, contains string) *httptest.ResponseRecorder {
		t.Helper()
		r := env.Do(t, method, path, token, body)
		if r.Code != status || !strings.Contains(r.Body.String(), contains) {
			t.Fatalf("%s %s: %d %s", method, path, r.Code, r.Body)
		}
		return r
	}
	assert("GET", lookup, firstToken, nil, 200, student)
	assert("GET", lookup, secondToken, nil, 200, `"student":null`)
	request := map[string]any{"studentId": student, "dealId": 8100}
	assert("POST", root, secondToken, request, 404, "not_found")
	opened := assert("POST", root, firstToken, request, 200, `"id"`)
	var conv struct{ ID string }
	if err := json.Unmarshal(opened.Body.Bytes(), &conv); err != nil || conv.ID == "" {
		t.Fatalf("opening conversation: %v %s", err, opened.Body)
	}
	messages := root + "/" + conv.ID + "/messages"
	assert("POST", messages, firstToken, map[string]string{"body": "First contact"}, 201, "First contact")
	assert("GET", root+"?studentId="+student, firstToken, nil, 200, conv.ID)

	server := httptest.NewServer(env.Router)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"/admin/v1/chat/ws?conversationId="+conv.ID,
		&websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + firstToken}}})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow() //nolint:errcheck
	owner.Store(72)     // Change only Bitrix, leaving the database assignment as it was.
	assert("GET", root+"?studentId="+student, firstToken, nil, 200, `"items":[]`)
	assert("GET", messages, firstToken, nil, 404, "not_found")
	assert("GET", root+"?studentId="+student, secondToken, nil, 200, conv.ID)
	assert("GET", lookup, secondToken, nil, 200, student)
	assert("POST", "/v1/chat/messages", env.Token(t, student), map[string]string{"body": "After transfer"}, 201, "After transfer")
	if _, _, err := ws.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("old owner's socket still had access: %v", err)
	}
	assert("GET", messages, secondToken, nil, 200, "After transfer")
	var recipient string
	if err := env.Pool.QueryRow(ctx, `select account_id from app.notifications
		where account_id in ($1, $2) and source = 'chat' and body = 'After transfer'`, first, second).Scan(&recipient); err != nil || recipient != second {
		t.Fatalf("notification recipient: %q, %v", recipient, err)
	}
}

func TestInboxFiltersBeforePagination(t *testing.T) {
	env := testutil.Open(t)
	admin, _ := env.SeedStaff(t, auth.RoleAdmin)
	token := env.Token(t, admin)
	prefix := "InboxPage" + strconv.FormatInt(time.Now().UnixNano(), 10)
	for _, name := range []string{"Older", "Newer", "Read"} {
		id, _ := env.SeedStudent(t, prefix, name)
		r := env.Do(t, "POST", "/v1/chat/messages", env.Token(t, id), map[string]string{"body": name})
		if r.Code != 201 {
			t.Fatalf("seed message: %d %s", r.Code, r.Body)
		}
		if name == "Read" {
			var msg struct{ ConversationID string }
			if err := json.Unmarshal(r.Body.Bytes(), &msg); err != nil {
				t.Fatal(err)
			}
			r = env.Do(t, "GET", "/admin/v1/chat/conversations/"+msg.ConversationID+"/messages", token, nil)
			if r.Code != 200 {
				t.Fatalf("read message: %d %s", r.Code, r.Body)
			}
		}
	}
	readPage := func(cursor string) (string, []struct{ StudentName string }) {
		t.Helper()
		path := "/admin/v1/chat/conversations?q=" + prefix + "&unread=1&limit=1"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		r := env.Do(t, "GET", path, token, nil)
		var page struct {
			Items      []struct{ StudentName string }
			NextCursor string
		}
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &page) != nil {
			t.Fatalf("inbox: %d %s", r.Code, r.Body)
		}
		return page.NextCursor, page.Items
	}
	cursor, first := readPage("")
	if cursor == "" || len(first) != 1 || first[0].StudentName != prefix+" Newer" {
		t.Fatalf("first page: %+v %q", first, cursor)
	}
	next, second := readPage(cursor)
	if next != "" || len(second) != 1 || second[0].StudentName != prefix+" Older" {
		t.Fatalf("second page: %+v %q", second, next)
	}
}
