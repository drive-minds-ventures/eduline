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
		if owner.Load() == 0 { // Bitrix24 is down
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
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
	runJobs(t, env)
	var recipient string
	if err := env.Pool.QueryRow(ctx, `select account_id from app.notifications
		where account_id in ($1, $2) and source = 'chat' and body = 'After transfer'`, first, second).Scan(&recipient); err != nil || recipient != second {
		t.Fatalf("notification recipient: %q, %v", recipient, err)
	}

	// Bitrix24 can't say whose deal it is just now: the message is saved, and its owner is told later, once.
	told := func() (n int) {
		t.Helper()
		if err := env.Pool.QueryRow(ctx, `select count(*) from app.notifications where account_id = $1 and body = 'While down'`, second).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	var msg struct{ ID int64 }
	_ = json.Unmarshal(assert("POST", "/v1/chat/messages", env.Token(t, student), map[string]string{"body": "While down"}, 201, "While down").Body.Bytes(), &msg)
	owner.Store(0)
	env.Deps.Bitrix.Invalidate("8100")
	runJobs(t, env)
	if n := told(); n != 0 {
		t.Fatalf("told %d times while the owner was unknown", n)
	}
	owner.Store(72)
	for range 2 { // the retry, then the same job once more (jobs may run twice)
		env.Exec(t, `update app.jobs set run_at = now(), done_at = null where kind = 'chat.notify' and (payload->>'messageId')::bigint = $1`, msg.ID)
		runJobs(t, env)
	}
	if n := told(); n != 1 {
		t.Fatalf("owner told %d times, want once", n)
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
	if cursor == "" || len(first) != 1 || first[0].StudentName != "Newer "+prefix {
		t.Fatalf("first page: %+v %q", first, cursor)
	}
	next, second := readPage(cursor)
	if next != "" || len(second) != 1 || second[0].StudentName != "Older "+prefix {
		t.Fatalf("second page: %+v %q", second, next)
	}
}

// A student in academy and a study-abroad program has one chat per program, each seen and answered only by the
// consultant who owns that program's deal.
func TestChatPerProgram(t *testing.T) {
	deals := map[int64]map[string]any{
		9200: {"id": 9200, "contactId": 9201, "assignedById": int64(92)}, // academy
		9300: {"id": 9300, "contactId": 9201, "assignedById": int64(93)}, // language
	}
	bitrix := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		var result any
		switch strings.TrimSuffix(r.URL.Path, ".json") {
		case "/rest/1/test/crm.item.get":
			id, _ := in["id"].(float64)
			d, ok := deals[int64(id)]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "NOT_FOUND", "error_description": "not found"})
				return
			}
			result = map[string]any{"item": d}
		case "/rest/1/test/crm.item.list":
			filter, _ := in["filter"].(map[string]any)
			owner, _ := filter["assignedById"].(float64)
			items := []any{}
			for _, d := range deals {
				if d["assignedById"].(int64) == int64(owner) {
					items = append(items, d)
				}
			}
			result = map[string]any{"items": items}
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
	academyStaff, _ := env.SeedStaff(t, auth.RoleConsultant)
	languageStaff, _ := env.SeedStaff(t, auth.RoleConsultant)
	env.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where bitrix_contact_id = 9201 or bitrix_deal_id in (9200, 9300)`)
	env.Exec(t, `update app.student_programs set bitrix_deal_id = null where bitrix_deal_id in (9200, 9300)`)
	env.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id in (92, 93)`)
	env.Exec(t, `update app.staff_members set bitrix_user_id = 92 where account_id = $1`, academyStaff)
	env.Exec(t, `update app.staff_members set bitrix_user_id = 93 where account_id = $1`, languageStaff)
	env.AddStudentProgram(t, student, "language")
	env.Exec(t, `update app.students set group_id = 'language', bitrix_contact_id = 9201, bitrix_deal_id = 9300 where account_id = $1`, student)
	env.Exec(t, `update app.student_programs set bitrix_deal_id = 9200 where student_id = $1 and group_id = 'academy'`, student)
	env.Exec(t, `update app.student_programs set bitrix_deal_id = 9300 where student_id = $1 and group_id = 'language'`, student)

	aTok, lTok, sTok := env.Token(t, academyStaff), env.Token(t, languageStaff), env.Token(t, student)
	cursor := func(tok string) string {
		var c struct{ Cursor string }
		_ = json.Unmarshal(env.Do(t, http.MethodGet, "/admin/v1/chat/alerts", tok, nil).Body.Bytes(), &c)
		return c.Cursor
	}
	alerts := func(tok, after string) []struct {
		BitrixDealID *int64 `json:"bitrixDealId"`
		Body         string `json:"body"`
	} {
		var res struct {
			Items []struct {
				BitrixDealID *int64 `json:"bitrixDealId"`
				Body         string `json:"body"`
			}
		}
		r := env.Do(t, http.MethodGet, "/admin/v1/chat/alerts?after="+after, tok, nil)
		if r.Code != http.StatusOK {
			t.Fatalf("alerts: %d %s", r.Code, r.Body)
		}
		_ = json.Unmarshal(r.Body.Bytes(), &res)
		return res.Items
	}
	a0, l0 := cursor(aTok), cursor(lTok)

	// The student writes in each program's chat: two conversations.
	if r := env.Do(t, http.MethodPost, "/v1/chat/messages?program=academy", sTok, map[string]string{"body": "About my class"}); r.Code != http.StatusCreated {
		t.Fatalf("academy send: %d %s", r.Code, r.Body)
	}
	if r := env.Do(t, http.MethodPost, "/v1/chat/messages", sTok, map[string]string{"body": "About my visa"}); r.Code != http.StatusCreated {
		t.Fatalf("main (language) send: %d %s", r.Code, r.Body)
	}
	convOf := func(program string) string {
		var id string
		if err := env.Pool.QueryRow(ctx, `select id from app.conversations where student_id = $1 and program = $2`, student, program).Scan(&id); err != nil {
			t.Fatalf("%s conversation: %v", program, err)
		}
		return id
	}
	academyConv, languageConv := convOf("academy"), convOf("language")
	if academyConv == languageConv {
		t.Fatal("one conversation for two programs")
	}
	var got struct {
		ID      string
		Program string
	}
	_ = json.Unmarshal(env.Do(t, http.MethodGet, "/v1/chat?program=academy", sTok, nil).Body.Bytes(), &got)
	if got.ID != academyConv || got.Program != "academy" {
		t.Fatalf("GET /v1/chat?program=academy = %+v, want %s", got, academyConv)
	}
	if r := env.Do(t, http.MethodGet, "/v1/chat?program=higher", sTok, nil); r.Code != http.StatusNotFound {
		t.Fatalf("chat of a program the student isn't in: %d, want 404", r.Code)
	}
	if r := env.Do(t, http.MethodGet, "/v1/chat?program=nope", sTok, nil); r.Code != http.StatusBadRequest {
		t.Fatalf("unknown program: %d, want 400", r.Code)
	}

	runJobs(t, env)
	// Each consultant hears only about their program's chat, with that program's deal.
	if a := alerts(aTok, a0); len(a) != 1 || a[0].Body != "About my class" || a[0].BitrixDealID == nil || *a[0].BitrixDealID != 9200 {
		t.Fatalf("academy consultant alerts = %+v", a)
	}
	if a := alerts(lTok, l0); len(a) != 1 || a[0].Body != "About my visa" || a[0].BitrixDealID == nil || *a[0].BitrixDealID != 9300 {
		t.Fatalf("language consultant alerts = %+v", a)
	}

	// ...and sees and reads only that one.
	inbox := env.Do(t, http.MethodGet, "/admin/v1/chat/conversations?studentId="+student, aTok, nil)
	if !strings.Contains(inbox.Body.String(), academyConv) || strings.Contains(inbox.Body.String(), languageConv) {
		t.Fatalf("academy consultant inbox: %s", inbox.Body)
	}
	if r := env.Do(t, http.MethodGet, "/admin/v1/chat/conversations/"+languageConv+"/messages", aTok, nil); r.Code != http.StatusNotFound {
		t.Fatalf("academy consultant read the language chat: %d", r.Code)
	}
	if r := env.Do(t, http.MethodGet, "/admin/v1/chat/conversations/"+academyConv+"/messages", lTok, nil); r.Code != http.StatusNotFound {
		t.Fatalf("language consultant read the academy chat: %d", r.Code)
	}
	if r := env.Do(t, http.MethodGet, "/admin/v1/chat/conversations/"+academyConv+"/messages", aTok, nil); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), "About my class") {
		t.Fatalf("academy consultant messages: %d %s", r.Code, r.Body)
	}

	// Opening by deal picks that deal's program; an unverified deal never becomes the routing deal.
	opened := env.Do(t, http.MethodPost, "/admin/v1/chat/conversations", aTok, map[string]any{"studentId": student, "dealId": 9200})
	if opened.Code != http.StatusOK || !strings.Contains(opened.Body.String(), academyConv) {
		t.Fatalf("open by academy deal: %d %s", opened.Code, opened.Body)
	}
	if r := env.Do(t, http.MethodPost, "/admin/v1/chat/conversations", aTok, map[string]any{"studentId": student, "dealId": 999999}); r.Code != http.StatusNotFound {
		t.Fatalf("academy consultant opened the main (language) chat with an unknown deal: %d %s", r.Code, r.Body)
	}
	var routing *int64
	if err := env.Pool.QueryRow(ctx, `select routing_deal_id from app.conversations where id = $1`, languageConv).Scan(&routing); err != nil {
		t.Fatal(err)
	}
	if routing != nil && *routing == 999999 {
		t.Fatal("unverified deal became the routing deal")
	}

	// Non-Bitrix mode: the consultant on a conversation keeps it. An insert without a program gets the main one.
	noBx := testutil.Open(t)
	s2, _ := noBx.SeedStudent(t, "NoBx", "Dual")
	k2, _ := noBx.SeedStaff(t, auth.RoleConsultant)
	noBx.Exec(t, `update app.students set group_id = 'language', bitrix_deal_id = null where account_id = $1`, s2)
	var conv2, program2 string
	if err := noBx.Pool.QueryRow(ctx, `insert into app.conversations (student_id, consultant_id) values ($1, $2) returning id, program`, s2, k2).Scan(&conv2, &program2); err != nil {
		t.Fatal(err)
	}
	if program2 != "language" {
		t.Fatalf("conversation inserted without a program got %q, want the student's main program", program2)
	}
	k2Tok := noBx.Token(t, k2)
	if r := noBx.Do(t, http.MethodGet, "/admin/v1/chat/conversations?studentId="+s2, k2Tok, nil); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), conv2) {
		t.Fatalf("non-Bitrix inbox lost access: %d %s", r.Code, r.Body)
	}
	if r := noBx.Do(t, http.MethodGet, "/admin/v1/chat/conversations/"+conv2+"/messages", k2Tok, nil); r.Code != http.StatusOK {
		t.Fatalf("non-Bitrix messages lost access: %d %s", r.Code, r.Body)
	}
}

// runJobs runs every job that is due.
func runJobs(t *testing.T, env *testutil.Env) {
	t.Helper()
	for {
		worked, err := env.Deps.Jobs.RunOnce(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if !worked {
			return
		}
	}
}
