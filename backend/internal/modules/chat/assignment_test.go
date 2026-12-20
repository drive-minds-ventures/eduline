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

func TestMultiDealChatFallbackAndVerifiedRoutingDeal(t *testing.T) {
	bitrix := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		academyDeal := map[string]any{"id": 9200, "contactId": 9201, "assignedById": int64(92)}
		var result any
		switch strings.TrimSuffix(r.URL.Path, ".json") {
		case "/rest/1/test/crm.item.get":
			if id, ok := in["id"].(float64); ok && int64(id) == 9200 {
				result = map[string]any{"item": academyDeal}
			} else {
				w.WriteHeader(http.StatusNotFound)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "NOT_FOUND", "error_description": "not found"})
				return
			}
		case "/rest/1/test/crm.item.list":
			result = map[string]any{"items": []any{academyDeal}}
		default:
			t.Errorf("unexpected Bitrix call: %s", r.URL.Path)
			w.WriteHeader(404)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": result})
	}))
	defer bitrix.Close()

	env := testutil.Open(t, func(c *config.Config) { c.BitrixWebhookURL = bitrix.URL + "/rest/1/test" })
	ctx := t.Context()

	student, _ := env.SeedStudent(t, "Dual", "Chat")
	consultant, _ := env.SeedStaff(t, auth.RoleConsultant)
	env.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where bitrix_contact_id = 9201 or bitrix_deal_id = 9200`)
	env.Exec(t, `update app.student_programs set bitrix_deal_id = null where bitrix_deal_id = 9200`)
	env.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id = 92`)
	env.Exec(t, `update app.staff_members set bitrix_user_id = 92 where account_id = $1`, consultant)
	env.Exec(t, `update app.students set group_id = 'language', bitrix_contact_id = 9201, bitrix_deal_id = null where account_id = $1`, student)
	env.Exec(t, `update app.student_programs set bitrix_deal_id = 9200 where student_id = $1 and group_id = 'academy'`, student)
	env.AddStudentProgram(t, student, "language")

	cTok, sTok := env.Token(t, consultant), env.Token(t, student)

	// Alerts cursor before message.
	var c0 struct{ Cursor string }
	_ = json.Unmarshal(env.Do(t, http.MethodGet, "/admin/v1/chat/alerts", cTok, nil).Body.Bytes(), &c0)

	// Opening conversation with an unverified dealId MUST NOT poison routing_deal_id with 999999.
	opened := env.Do(t, http.MethodPost, "/admin/v1/chat/conversations", cTok, map[string]any{"studentId": student, "dealId": 999999})
	if opened.Code != http.StatusOK {
		t.Fatalf("open conv with secondary academy deal fallback: %d %s", opened.Code, opened.Body)
	}
	var conv struct{ ID string }
	_ = json.Unmarshal(opened.Body.Bytes(), &conv)
	var routingDeal *int64
	if err := env.Pool.QueryRow(ctx, `select routing_deal_id from app.conversations where id = $1`, conv.ID).Scan(&routingDeal); err != nil {
		t.Fatal(err)
	}
	if routingDeal == nil || *routingDeal != 9200 {
		t.Fatalf("routing_deal_id = %v, want verified 9200 (not unverified 999999)", routingDeal)
	}

	// Poison routing_deal_id to a stale deal and confirm studentMessageRecipient falls back to active student_programs.
	env.Exec(t, `update app.conversations set routing_deal_id = 888888 where id = $1`, conv.ID)
	if r := env.Do(t, http.MethodGet, "/admin/v1/chat/conversations?studentId="+student, cTok, nil); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), conv.ID) {
		t.Fatalf("inbox missing dual-enrolled student while primary deal is null: %d %s", r.Code, r.Body)
	}
	if r := env.Do(t, http.MethodGet, "/admin/v1/chat/conversations/"+conv.ID+"/messages", cTok, nil); r.Code != http.StatusOK {
		t.Fatalf("read messages failed: %d %s", r.Code, r.Body)
	}
	if r := env.Do(t, http.MethodGet, "/admin/v1/chat/student?contactId=9201&dealId=999999", cTok, nil); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), student) {
		t.Fatalf("contact lookup failed: %d %s", r.Code, r.Body)
	}
	var afterLookup *int64
	if err := env.Pool.QueryRow(ctx, `select routing_deal_id from app.conversations where id = $1`, conv.ID).Scan(&afterLookup); err != nil {
		t.Fatal(err)
	}
	if afterLookup != nil && *afterLookup == 999999 {
		t.Fatalf("contact lookup poisoned routing_deal_id with unverified 999999")
	}

	// Student sends message -> consultant notified despite stale routing_deal_id, alert carries bitrixDealId=9200.
	if r := env.Do(t, http.MethodPost, "/v1/chat/messages", sTok, map[string]string{"body": "Need academy help"}); r.Code != http.StatusCreated {
		t.Fatalf("student send: %d %s", r.Code, r.Body)
	}
	var alertRes struct {
		Items []struct {
			BitrixDealID *int64 `json:"bitrixDealId"`
			Body         string `json:"body"`
		}
	}
	ar := env.Do(t, http.MethodGet, "/admin/v1/chat/alerts?after="+c0.Cursor, cTok, nil)
	if ar.Code != http.StatusOK {
		t.Fatalf("alerts: %d %s", ar.Code, ar.Body)
	}
	_ = json.Unmarshal(ar.Body.Bytes(), &alertRes)
	if len(alertRes.Items) != 1 || alertRes.Items[0].BitrixDealID == nil || *alertRes.Items[0].BitrixDealID != 9200 {
		t.Fatalf("alerts = %+v, want 1 alert with bitrixDealId=9200", alertRes.Items)
	}

	// Admin alerts must also prefer active student_programs (9200) over stale routing_deal_id (888888).
	admin, _ := env.SeedStaff(t, auth.RoleAdmin)
	adminTok := env.Token(t, admin)
	var a0 struct{ Cursor string }
	_ = json.Unmarshal(env.Do(t, http.MethodGet, "/admin/v1/chat/alerts", adminTok, nil).Body.Bytes(), &a0)
	if r := env.Do(t, http.MethodPost, "/v1/chat/messages", sTok, map[string]string{"body": "Admin alert check"}); r.Code != http.StatusCreated {
		t.Fatalf("student send for admin alert: %d %s", r.Code, r.Body)
	}
	var adminAlerts struct {
		Items []struct {
			BitrixDealID *int64 `json:"bitrixDealId"`
			Body         string `json:"body"`
		}
	}
	aar := env.Do(t, http.MethodGet, "/admin/v1/chat/alerts?after="+a0.Cursor, adminTok, nil)
	if aar.Code != http.StatusOK {
		t.Fatalf("admin alerts: %d %s", aar.Code, aar.Body)
	}
	_ = json.Unmarshal(aar.Body.Bytes(), &adminAlerts)
	if len(adminAlerts.Items) != 1 || adminAlerts.Items[0].BitrixDealID == nil || *adminAlerts.Items[0].BitrixDealID != 9200 {
		t.Fatalf("admin alerts = %+v, want 1 alert with bitrixDealId=9200 (not stale 888888)", adminAlerts.Items)
	}

	// Non-Bitrix mode: consultant assigned via c.consultant_id keeps inbox & message access even when student_programs has a deal.
	noBx := testutil.Open(t)
	s2, _ := noBx.SeedStudent(t, "NoBx", "Dual")
	k2, _ := noBx.SeedStaff(t, auth.RoleConsultant)
	noBx.Exec(t, `update app.students set group_id = 'language', bitrix_deal_id = null where account_id = $1`, s2)
	noBx.Exec(t, `update app.student_programs set bitrix_deal_id = 9205 where student_id = $1 and group_id = 'academy'`, s2)
	var conv2 string
	if err := noBx.Pool.QueryRow(ctx, `insert into app.conversations (student_id, consultant_id) values ($1, $2) returning id`, s2, k2).Scan(&conv2); err != nil {
		t.Fatal(err)
	}
	k2Tok := noBx.Token(t, k2)
	if r := noBx.Do(t, http.MethodGet, "/admin/v1/chat/conversations?studentId="+s2, k2Tok, nil); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), conv2) {
		t.Fatalf("non-Bitrix inbox lost access: %d %s", r.Code, r.Body)
	}
	if r := noBx.Do(t, http.MethodGet, "/admin/v1/chat/conversations/"+conv2+"/messages", k2Tok, nil); r.Code != http.StatusOK {
		t.Fatalf("non-Bitrix messages lost access: %d %s", r.Code, r.Body)
	}
}
