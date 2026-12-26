package social_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/crmsync"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/social/fakemeta"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// Everything runs on the made-up Meta (fakemeta) and the made-up Bitrix24 portal: nothing here can reach a real one.

const (
	seoul, llc     = "9000000001", "9000000002"
	seoulIG        = "9100000001"
	customers      = "/admin/v1/crm/customers"
	threads        = "/admin/v1/social/threads"
	pages          = "/admin/v1/social/pages"
	cons, consMate = 893001, 893002
)

type env struct {
	*testutil.Env
	meta                                 *fakemeta.Server
	files                                *storage.Memory
	admin, deskMN, deskKR, mate          string
	consultant, colleague, boss, another string
}

func open(t *testing.T) env {
	t.Helper()
	base := testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMMirror = true })
	files := storage.NewMemory()
	base.Deps.Storage = files
	base.Exec(t, `truncate app.crm_records, app.crm_stage_moves, app.crm_reference, app.crm_sync_state, app.crm_record_changes, app.crm_unsent, app.jobs, app.crm_ids,
		app.customer_intakes, app.social_pages, app.social_threads, app.social_messages, app.social_events`)
	if done, err := crmsync.New(base.Deps).Run(t.Context(), time.Minute); err != nil || !done {
		t.Fatalf("copy: %v %v", done, err)
	}
	e := env{Env: base, meta: base.App.Social.Fake, files: files}
	e.admin = e.person(t, auth.RoleAdmin, "admin", 0)
	e.deskMN, e.deskKR, e.mate = e.person(t, auth.RoleConsultant, "staff", 0, "cc"), e.person(t, auth.RoleConsultant, "staff", 0, "cc", "d2kr"), e.person(t, auth.RoleConsultant, "staff", 0, "cc")
	e.consultant, e.colleague = e.person(t, auth.RoleConsultant, "staff", cons, "d2mn"), e.person(t, auth.RoleConsultant, "staff", consMate, "d2mn")
	e.boss, e.another = e.person(t, auth.RoleConsultant, "manager", 893003, "d2mn"), e.person(t, auth.RoleConsultant, "staff", 893004, "docs")
	e.ok(t, "GET", pages, e.admin, nil) // connects the demo's two pages
	return e
}

func (e env) person(t *testing.T, app auth.StaffRole, dash string, user int64, teams ...string) string {
	t.Helper()
	id, _ := e.SeedStaff(t, app)
	e.SetDashboard(t, id, dash, teams...)
	if user != 0 {
		e.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id = $1`, user)
		e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, id, user)
	}
	return e.Token(t, id)
}

func (e env) ok(t *testing.T, method, path, tok string, body any) map[string]any {
	t.Helper()
	w := e.Do(t, method, path, tok, body)
	if w.Code/100 != 2 {
		t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
	}
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (e env) refused(t *testing.T, want int, code, method, path, tok string, body any) {
	t.Helper()
	w := e.Do(t, method, path, tok, body)
	if w.Code != want || !strings.Contains(w.Body.String(), `"`+code+`"`) {
		t.Errorf("%s %s: %d %s, want %d %s", method, path, w.Code, w.Body, want, code)
	}
}

func (e env) jobs(t *testing.T) {
	t.Helper()
	for range 200 {
		ran, err := e.Deps.Jobs.RunOnce(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if !ran {
			return
		}
	}
}

func one[T any](t *testing.T, e env, sql string, args ...any) (v T) {
	t.Helper()
	if err := e.Pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return v
}

func sign(body []byte) string {
	mac := hmac.New(sha256.New, []byte("demo"))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func (e env) post(t *testing.T, body []byte, signature string) int {
	t.Helper()
	req := httptest.NewRequest("POST", "/webhooks/meta", bytes.NewReader(body))
	req.Header.Set("X-Hub-Signature-256", signature)
	rec := httptest.NewRecorder()
	e.Router.ServeHTTP(rec, req)
	return rec.Code
}

type m = map[string]any

// hook is an event as Meta sends it, signed.
func (e env) hook(t *testing.T, account, sender, recipient string, at time.Time, message m) {
	t.Helper()
	object := "page"
	if account == seoulIG {
		object = "instagram"
	}
	body, _ := json.Marshal(m{"object": object, "entry": []any{m{"id": account, "time": at.UnixMilli(),
		"messaging": []any{m{"sender": m{"id": sender}, "recipient": m{"id": recipient}, "timestamp": at.UnixMilli(), "message": message}}}}})
	if code := e.post(t, body, sign(body)); code != 200 {
		t.Fatalf("webhook: %d", code)
	}
	e.jobs(t)
}

func (e env) writes(t *testing.T, page, person, mid, text string, at time.Time) int64 {
	t.Helper()
	e.hook(t, page, person, page, at, m{"mid": mid, "text": text})
	return one[int64](t, e, `select id from app.social_threads where person_id = $1`, person)
}

type listed struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	TakenBy string `json:"takenBy"`
	Twin    bool   `json:"twin"`
	Social  *struct {
		ThreadID int64  `json:"threadId"`
		Channel  string `json:"channel"`
		LastText string `json:"lastText"`
		HasCard  bool   `json:"hasCard"`
		Unread   bool   `json:"unread"`
	} `json:"social"`
}

func (e env) list(t *testing.T, tok, side string) (all, direct []listed) {
	t.Helper()
	w := e.Do(t, "GET", customers+"?side="+side, tok, nil)
	var out struct {
		Items []listed `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 {
		t.Fatalf("list: %d %s", w.Code, w.Body)
	}
	for _, x := range out.Items {
		if x.Social != nil {
			direct = append(direct, x)
		}
	}
	return out.Items, direct
}

func path(base string, id int64, rest string) string { return fmt.Sprintf("%s/%d%s", base, id, rest) }

func say(text string) m { return m{"body": text, "clientMessageId": uuid.NewString()} }

func who(t *testing.T) string {
	t.Helper()
	return "p" + strings.ReplaceAll(uuid.NewString(), "-", "")[:14]
}

func TestWebhookOnlyBelievesMeta(t *testing.T) {
	e := open(t)
	get := func(q string) (int, string) {
		w := e.Do(t, "GET", "/webhooks/meta?"+q, "", nil)
		return w.Code, w.Body.String()
	}
	if c, b := get("hub.mode=subscribe&hub.verify_token=demo&hub.challenge=1158201444"); c != 200 || b != "1158201444" {
		t.Errorf("verify: %d %q", c, b)
	}
	for _, q := range []string{"hub.mode=subscribe&hub.verify_token=wrong&hub.challenge=1", "hub.mode=subscribe&hub.challenge=1", "hub.mode=subscribe&hub.verify_token=demo&hub.challenge=<script>", ""} {
		if c, _ := get(q); c != 403 {
			t.Errorf("verify %q: %d, want 403", q, c)
		}
	}
	body := []byte(`{"object":"page","entry":[]}`)
	for name, s := range map[string]string{"none": "", "another body's": sign([]byte("{}")), "not a signature": "sha256=zz", "sha1": "sha1=" + sign(body)[7:]} {
		if c := e.post(t, body, s); c != 403 {
			t.Errorf("signature %s: %d, want 403", name, c)
		}
	}
	if n := one[int](t, e, `select count(*) from app.social_events`); n != 0 {
		t.Errorf("%d unsigned events kept", n)
	}
	if c := e.post(t, body, sign(body)); c != 200 {
		t.Errorf("signed: %d", c)
	}
	if c := e.post(t, []byte("not json"), sign([]byte("not json"))); c != 200 {
		t.Errorf("signed nonsense: %d, want 200 so Meta doesn't repeat it", c)
	}
	e.jobs(t)
	if n := one[int](t, e, `select count(*) from app.social_events`); n != 0 {
		t.Errorf("%d events left after they were read", n)
	}
}

func TestEventsTwiceLateAndTakenBack(t *testing.T) {
	e := open(t)
	p, now := who(t), time.Now()
	e.meta.Person(p, "Болор", "Бат", "")
	id := e.writes(t, llc, p, p+"-2", "second", now.Add(-time.Minute))
	e.writes(t, llc, p, p+"-2", "second", now.Add(-time.Minute)) // Meta repeats
	e.writes(t, llc, p, p+"-1", "first", now.Add(-time.Hour))    // and mixes the order
	if got := one[string](t, e, `select string_agg(body, ',' order by sent_at) from app.social_messages where thread_id = $1`, id); got != "first,second" {
		t.Errorf("messages %q", got)
	}
	_, direct := e.list(t, e.deskMN, "mn")
	if len(direct) != 1 || direct[0].Name != "Бат Болор" || direct[0].Social.LastText != "second" || direct[0].ID != -id || direct[0].Social.Channel != "facebook" {
		t.Fatalf("list: %+v", direct)
	}

	// Answered in the page's own inbox, or by Bitrix24: shown as sent by the page.
	e.hook(t, llc, llc, p, now, m{"mid": p + "-3", "text": "from the inbox", "is_echo": true, "app_id": 1})
	e.ok(t, "POST", path(customers, -id, "/take"), e.deskMN, m{})
	got := e.ok(t, "GET", path(threads, id, ""), e.deskMN, nil)["messages"].([]any)
	last := got[len(got)-1].(m)
	if len(got) != 3 || last["elsewhere"] != true || last["fromPerson"] != false {
		t.Errorf("echo: %+v", last)
	}

	// Taken back: the words go, whichever comes first.
	e.hook(t, llc, p, llc, now, m{"mid": p + "-2", "is_deleted": true})
	e.hook(t, llc, p, llc, now, m{"mid": p + "-9", "is_deleted": true})
	e.writes(t, llc, p, p+"-9", "secret", now)
	if n := one[int](t, e, `select count(*) from app.social_messages where thread_id = $1 and body in ('second', 'secret')`, id); n != 0 {
		t.Error("a message that was taken back is still here")
	}
	// Someone else's page: nothing is kept.
	e.hook(t, "123", p, "123", now, m{"mid": "other-page-" + p, "text": "x"})
	if n := one[int](t, e, `select count(*) from app.social_messages where mid = $1`, "other-page-"+p); n != 0 {
		t.Error("a message of a page that isn't ours was kept")
	}
}

func TestAnswering(t *testing.T) {
	e := open(t)
	p := who(t)
	id := e.writes(t, llc, p, p+"-1", "Сайн байна уу", time.Now())
	to := path(threads, id, "/messages")
	e.refused(t, 409, "reply_take_first", "POST", to, e.deskMN, say("x"))
	e.ok(t, "POST", path(customers, -id, "/take"), e.deskMN, m{})
	e.refused(t, 409, "reply_taken", "POST", to, e.mate, say("x"))

	msg := say("Сайн, танд яаж туслах вэ?")
	wg, codes := sync.WaitGroup{}, make([]int, 6)
	for i := range codes {
		wg.Go(func() { codes[i] = e.Do(t, "POST", to, e.deskMN, msg).Code })
	}
	wg.Wait()
	if n := len(e.meta.Sent()); n != 1 {
		t.Errorf("pressed six times: sent %d times, want 1 (%v)", n, codes)
	}
	sent := e.meta.Sent()[0]
	if sent.Page != llc || sent.To != p || sent.Tag != "" {
		t.Errorf("sent %+v", sent)
	}
	// Meta tells us about our own reply: still one message.
	e.hook(t, llc, llc, p, time.Now(), m{"mid": sent.MID, "text": sent.Text, "is_echo": true})
	if n := one[int](t, e, `select count(*) from app.social_messages where thread_id = $1`, id); n != 2 {
		t.Errorf("%d messages, want 2", n)
	}

	// No answer from Meta: not sent again by itself; when Meta's echo comes it turns out it went.
	e.meta.Fail(func(r *http.Request) (int, string) { return 502, "bad gateway" })
	if x := e.ok(t, "POST", to, e.deskMN, say("lost?")); x["status"] != "unknown" {
		t.Errorf("no answer: %v", x)
	}
	for code, want := range map[string]string{`{"code":10,"error_subcode":2534022,"message":"m"}`: "window", `{"code":551,"message":"m"}`: "unavailable",
		`{"code":10,"error_subcode":2018300,"message":"m"}`: "other_app", `{"code":613,"message":"m"}`: "busy", `{"code":100,"message":"m"}`: "refused"} {
		e.meta.Fail(func(r *http.Request) (int, string) { return 400, `{"error":` + code + `}` })
		if x := e.ok(t, "POST", to, e.deskMN, say("no")); x["status"] != "failed" || x["problem"] != want {
			t.Errorf("%s: %v, want %s", code, x, want)
		}
	}
	e.meta.Fail(nil)
	e.hook(t, llc, llc, p, time.Now(), m{"mid": "late-" + p, "text": "lost?", "is_echo": true})
	if s := one[string](t, e, `select status from app.social_messages where thread_id = $1 and body = 'lost?'`, id); s != "sent" {
		t.Errorf("the echo of a reply without an answer: %s", s)
	}
	e.refused(t, 400, "too_long", "POST", to, e.deskMN, say(strings.Repeat("я", 2000)))
	e.refused(t, 400, "too_long", "POST", to, e.deskMN, say("  "))

	// The page's key ended: said on the page, and the box closes.
	e.meta.Fail(func(r *http.Request) (int, string) { return 400, `{"error":{"code":190,"message":"expired"}}` })
	if x := e.ok(t, "POST", to, e.deskMN, say("no key")); x["problem"] != "page" {
		t.Errorf("ended key: %v", x)
	}
	e.meta.Fail(nil)
	e.refused(t, 409, "reply_page", "POST", to, e.deskMN, say("x"))
}

func TestReplyWindow(t *testing.T) {
	e := open(t)
	p := who(t)
	id := e.writes(t, seoulIG, p, p+"-1", "안녕하세요", time.Now().Add(-25*time.Hour))
	e.ok(t, "POST", path(customers, -id, "/take"), e.deskKR, m{})
	to := path(threads, id, "/messages")
	e.refused(t, 409, "reply_window", "POST", to, e.deskKR, say("late"))
	page := one[string](t, e, `select id::text from app.social_pages where page_id = $1`, seoul)
	e.ok(t, "PATCH", pages+"/"+page, e.admin, m{"humanAgent": true})
	e.ok(t, "POST", to, e.deskKR, say("within 7 days"))
	if s := e.meta.Sent(); len(s) != 1 || s[0].Tag != "HUMAN_AGENT" || s[0].Page != seoul {
		t.Errorf("sent %+v", s)
	}
	e.refused(t, 400, "too_long", "POST", to, e.deskKR, say(strings.Repeat("я", 501))) // Instagram: 1000 bytes
	e.Exec(t, `update app.social_threads set last_in_at = now() - interval '8 days' where id = $1`, id)
	e.refused(t, 409, "reply_window", "POST", to, e.deskKR, say("too late"))
}

func (e env) upload(t *testing.T, tok string, thread int64, name string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("clientMessageId", uuid.NewString())
	f, _ := w.CreateFormFile("file", name)
	_, _ = f.Write(content)
	_ = w.Close()
	req := httptest.NewRequest("POST", path(threads, thread, "/messages"), &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	e.Router.ServeHTTP(rec, req)
	return rec
}

var png = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 64)...)

func TestFiles(t *testing.T) {
	e := open(t)
	p := who(t)
	file := func(name string, b []byte) m {
		return m{"type": "image", "payload": m{"url": e.meta.PutFile(name, b)}}
	}
	e.hook(t, llc, p, llc, time.Now(), m{"mid": p + "-1", "attachments": []any{file("a.png", png), file("b.html", []byte("<html><script>x</script>")),
		m{"type": "image", "payload": m{"url": "http://169.254.169.254/latest"}}}})
	id := one[int64](t, e, `select id from app.social_threads where person_id = $1`, p)
	got := e.ok(t, "GET", path(threads, id, ""), e.deskMN, nil)["messages"].([]any)[0].(m)["attachments"].([]any)
	states := []any{}
	for _, a := range got {
		states = append(states, a.(m)["state"])
		if a.(m)["url"] != nil {
			t.Error("Meta's address reached the browser")
		}
	}
	if fmt.Sprint(states) != "[ready refused refused]" {
		t.Fatalf("files %v", states)
	}
	link := path(threads, id, "/files/") + got[0].(m)["id"].(string)
	if w := e.Do(t, "GET", link, e.deskMN, nil); w.Code != 302 {
		t.Errorf("file: %d %s", w.Code, w.Body)
	}
	for _, tok := range []string{e.consultant, e.another, e.deskKR} {
		if w := e.Do(t, "GET", link, tok, nil); w.Code != 404 {
			t.Errorf("someone else's file: %d", w.Code)
		}
	}
	e.ok(t, "POST", path(customers, -id, "/take"), e.deskMN, m{})
	if w := e.upload(t, e.deskMN, id, "үнэ.png", png); w.Code != 201 || !strings.Contains(w.Body.String(), "үнэ.png") {
		t.Errorf("sending a picture: %d %s", w.Code, w.Body)
	}
	if s := e.meta.Sent(); len(s) != 1 || s[0].FileType != "image" || !bytes.Equal(s[0].File, png) {
		t.Errorf("sent %+v", s)
	}
	if w := e.upload(t, e.deskMN, id, "x.pdf", []byte("MZ not a pdf")); w.Code != 415 {
		t.Errorf("a program called .pdf: %d", w.Code)
	}
}

// The whole way: in the right side's list, taken, handed over; then the consultant answers and the centre no longer reads.
func TestHandOver(t *testing.T) {
	e := open(t)
	p := who(t)
	id := e.writes(t, llc, p, p+"-1", "Миний дугаар 9911-2233, D2 сонирхож байна", time.Now())
	if _, kr := e.list(t, e.deskKR, "kr"); len(kr) != 0 {
		t.Error("Mongolia's chat is in Seoul's list")
	}
	for name, tok := range map[string]string{"another side": e.deskKR, "a consultant": e.consultant, "another team": e.another} {
		if w := e.Do(t, "GET", path(threads, id, ""), tok, nil); w.Code != 404 {
			t.Errorf("%s reads a chat in the centre: %d", name, w.Code)
		}
	}
	x := e.ok(t, "GET", path(threads, id, ""), e.deskMN, nil)
	if fmt.Sprint(x["phones"]) != "[map[country:976 phone:99112233]]" {
		t.Errorf("phones %v", x["phones"])
	}
	e.ok(t, "GET", path(threads, id, ""), e.boss, nil) // a manager is never shut out
	e.ok(t, "POST", path(customers, -id, "/take"), e.deskMN, m{})
	finish := m{"service": "d2mn", "note": "9-р сар", "outcome": "consult", "team": "d2mn", "consultantId": cons, "firstName": "Болор", "phoneCountry": "976", "phone": "99112233"}
	e.refused(t, 409, "already_taken", "POST", path(customers, -id, "/finish"), e.mate, finish)
	if out := e.ok(t, "POST", path(customers, -id, "/finish"), e.deskMN, finish); out["ok"] != true {
		t.Fatalf("finish: %v", out)
	}
	e.refused(t, 409, "already_done", "POST", path(customers, -id, "/finish"), e.deskMN, finish)
	if _, mn := e.list(t, e.deskMN, "mn"); len(mn) != 0 {
		t.Error("still in the list after the hand-over")
	}
	deal := one[int64](t, e, `select deal_id from app.social_threads where id = $1`, id)
	contact := one[int64](t, e, `select contact_id from app.social_threads where id = $1`, id)
	if got := one[string](t, e, `select concat_ws('|', fields->>'assignedById', fields->>'categoryId', fields->>'ufCrm_1779886499', fields->>'sourceDescription') from app.crm_records where entity_type_id = 2 and id = $1`, deal); got != fmt.Sprintf("%d|7|91|Facebook: Eduline LLC", cons) {
		t.Errorf("deal %s", got)
	}

	for name, tok := range map[string]string{"the centre": e.deskMN, "a colleague": e.colleague, "the documents team": e.another} {
		if w := e.Do(t, "GET", path(threads, id, ""), tok, nil); w.Code != 404 {
			t.Errorf("%s still reads: %d", name, w.Code)
		}
	}
	list := func(tok, q string) string { return fmt.Sprint(e.ok(t, "GET", threads+q, tok, nil)["items"]) }
	if s := list(e.consultant, ""); !strings.Contains(s, "unread:true") {
		t.Errorf("the consultant's chats: %s", s)
	}
	if s := list(e.colleague, ""); s != "[]" {
		t.Errorf("a colleague's chats: %s", s)
	}
	list(e.boss, fmt.Sprintf("?contact=%d", contact))
	e.refused(t, 404, "not_found", "GET", fmt.Sprintf("%s?contact=%d", threads, contact), e.colleague, nil)
	e.ok(t, "POST", path(threads, id, "/messages"), e.consultant, say("Сайн уу, би таны зөвлөх"))
	e.ok(t, "POST", path(threads, id, "/messages"), e.boss, say("Менежер байна"))

	// Writing again goes to the consultant, not to the centre.
	e.writes(t, llc, p, p+"-2", "Баярлалаа", time.Now())
	if _, mn := e.list(t, e.deskMN, "mn"); len(mn) != 0 {
		t.Error("a consultant's student is in the centre's list")
	}
	// The programme ended without success: the next message is the centre's again, with their card.
	e.Exec(t, `update app.crm_records set fields = jsonb_set(fields, '{stageId}', '"C7:LOSE"') where entity_type_id = 2 and id = $1`, deal)
	e.writes(t, llc, p, p+"-3", "Дахиад сонирхож байна", time.Now())
	_, mn := e.list(t, e.deskMN, "mn")
	if len(mn) != 1 || mn[0].ID != -id || !mn[0].Social.HasCard || mn[0].TakenBy != "" || mn[0].Name != "Болор" {
		t.Fatalf("came back: %+v", mn)
	}
	e.refused(t, 409, "reply_read_only", "POST", path(threads, id, "/messages"), e.consultant, say("x"))
	e.ok(t, "POST", path(customers, -id, "/take"), e.mate, m{})
	delete(finish, "phone")
	e.ok(t, "POST", path(customers, -id, "/finish"), e.mate, finish)
	if c := one[int64](t, e, `select contact_id from app.social_threads where id = $1`, id); c != contact {
		t.Errorf("a second card: %d, was %d", c, contact)
	}
}

func TestQuestionThenBackAndWhoAlreadyHasACard(t *testing.T) {
	e := open(t)
	p := who(t)
	id := e.writes(t, llc, p, p+"-1", "Хаана байрладаг вэ", time.Now())
	e.ok(t, "POST", path(customers, -id, "/take"), e.deskMN, m{})
	e.ok(t, "POST", path(customers, -id, "/finish"), e.deskMN, m{"outcome": "question", "reason": "Мэдээлэл аваад дууссан"})
	e.writes(t, llc, p, p+"-0", "late one", time.Now().Add(-time.Hour)) // written before the talk ended
	if _, mn := e.list(t, e.deskMN, "mn"); len(mn) != 0 {
		t.Error("an old message brought them back")
	}
	e.writes(t, llc, p, p+"-2", "Дахиад асуух юм байна", time.Now().Add(time.Second))
	_, mn := e.list(t, e.deskMN, "mn")
	if len(mn) != 1 || mn[0].TakenBy != "" {
		t.Fatalf("back: %+v", mn)
	}

	// Already somebody's student: found by the phone, shown, joined only when a person says so.
	add := e.ok(t, "POST", "/admin/v1/crm/students", e.consultant, m{"categoryId": 7, "firstName": "Туяа", "phoneCountry": "976", "phone": "88776655", "assignedById": cons})
	e.ok(t, "POST", path(customers, -id, "/take"), e.deskMN, m{})
	out := e.ok(t, "POST", path(customers, -id, "/finish"), e.deskMN, m{"outcome": "consult", "team": "d2mn", "consultantId": consMate, "firstName": "Туяа", "phoneCountry": "976", "phone": "88776655"})
	matches := out["matches"].([]any)
	if out["ok"] != false || len(matches) != 1 {
		t.Fatalf("finish with a known phone: %v", out)
	}
	link := m{"phoneCountry": "976", "phone": "88776655", "contactId": matches[0].(m)["contactId"], "categoryId": 7}
	e.refused(t, 409, "match_changed", "POST", path(customers, -id, "/link"), e.deskMN, m{"phoneCountry": "976", "phone": "88776654", "contactId": link["contactId"], "categoryId": 7})
	e.refused(t, 409, "no_open_programme", "POST", path(customers, -id, "/link"), e.deskMN, m{"phoneCountry": "976", "phone": "88776655", "contactId": link["contactId"], "categoryId": 5})
	e.ok(t, "POST", path(customers, -id, "/link"), e.deskMN, link)
	if d := one[int64](t, e, `select deal_id from app.social_threads where id = $1`, id); float64(d) != add["id"].(float64) {
		t.Errorf("linked to %d, want %v", d, add["id"])
	}
	e.ok(t, "GET", path(threads, id, ""), e.consultant, nil)
	if n := one[int](t, e, `select count(*) from app.crm_records where entity_type_id = 2 and fields->>'title' like '%Туяа%'`); n != 1 {
		t.Errorf("%d deals, want 1", n)
	}
}

// Bitrix24's open line makes a deal of the same message: the person is in the list once, and never lost.
func TestNobodyTwice(t *testing.T) {
	e := open(t)
	add := func(title string) int64 {
		var out struct {
			Item struct {
				ID int64 `json:"id"`
			} `json:"item"`
		}
		e.InBitrix(t, "crm.item.add", m{"entityTypeId": 2, "fields": m{"title": title, "categoryId": 1, "stageId": "C1:PREPARATION", "sourceId": "REPEAT_SALE"}}, &out)
		e.App.CRM.Bump(2)
		return out.Item.ID
	}
	has := func(id int64) (listed, bool) {
		e.App.CRM.Bump(2)
		all, _ := e.list(t, e.deskMN, "mn")
		for _, x := range all {
			if x.ID == id {
				return x, true
			}
		}
		return listed{}, false
	}
	page := one[string](t, e, `select id::text from app.social_pages where page_id = $1`, llc)
	e.Exec(t, `update app.social_pages set direct_since = now() - interval '1 hour' where id = $1`, page)
	twin := add("Дорж")
	if _, ok := has(twin); ok {
		t.Error("the same person from Bitrix24 is in the list")
	}
	e.Exec(t, `update app.social_pages set status = 'expired' where id = $1`, page)
	if _, ok := has(twin); !ok {
		t.Error("the page stopped working and its people from Bitrix24 stay hidden")
	}
	e.Exec(t, `update app.social_pages set status = 'ok', direct_since = now() + interval '1 hour' where id = $1`, page)
	p := who(t)
	e.meta.Person(p, "Дорж", "", "")
	e.writes(t, llc, p, p+"-1", "x", time.Now())
	if x, ok := has(twin); !ok || !x.Twin {
		t.Error("a deal from before the switch: shown, with the hint that it may be the same person")
	}
	e.ok(t, "PATCH", pages+"/"+page, e.admin, m{"chatsFrom": "bitrix"})
	e.writes(t, llc, p, p+"-2", "y", time.Now())
	if n := one[int](t, e, `select count(*) from app.social_messages where mid = $1`, p+"-2"); n != 0 {
		t.Error("the page's chats come from Bitrix24, and a message was kept here too")
	}
	if x, _ := has(twin); x.ID == 0 {
		t.Error("back to Bitrix24: its people are missing")
	}
}

func TestPages(t *testing.T) {
	e := open(t)
	for _, tok := range []string{e.deskMN, e.boss, e.consultant} {
		e.refused(t, 403, "forbidden", "GET", pages, tok, nil)
		e.refused(t, 403, "forbidden", "POST", pages, tok, m{"token": "demo-llc", "side": "mn"})
	}
	e.refused(t, 400, "bad_token", "POST", pages, e.admin, m{"token": "nonsense", "side": "mn"})
	e.Exec(t, `truncate app.social_pages, app.social_threads, app.social_messages`)
	out := e.ok(t, "POST", pages, e.admin, m{"token": " demo-llc ", "side": "mn"})
	if !strings.Contains(e.meta.Subscribed(llc), "message_echoes") {
		t.Error("the page wasn't asked to tell us about messages")
	}
	if one[string](t, e, `select chats_from from app.social_pages where page_id = $1`, llc) != "bitrix" {
		t.Error("connecting must not change where chats come from by itself")
	}
	w := e.Do(t, "GET", pages, e.admin, nil)
	if strings.Contains(w.Body.String(), "demo-llc") || strings.Contains(strings.ToLower(w.Body.String()), "sealed") {
		t.Errorf("the key is in the answer: %s", w.Body)
	}
	if n := one[int](t, e, `select count(*) from app.social_pages where position('demo-llc'::bytea in token_sealed) > 0`); n != 0 {
		t.Error("the key is stored as it is")
	}
	if n := one[int](t, e, `select count(*) from app.audit_log where data::text like '%demo-llc%'`); n != 0 {
		t.Error("the key is in the log")
	}
	id := out["id"].(string)
	e.meta.Fail(func(r *http.Request) (int, string) { return 400, `{"error":{"code":190,"message":"x"}}` })
	if x := e.ok(t, "POST", pages+"/"+id+"/check", e.admin, m{}); x["status"] != "expired" {
		t.Errorf("check: %v", x)
	}
	e.meta.Fail(func(r *http.Request) (int, string) { return 503, "" })
	e.refused(t, 502, "meta_unavailable", "POST", pages+"/"+id+"/check", e.admin, m{})
	e.meta.Fail(nil)
	if x := e.ok(t, "POST", pages+"/"+id+"/check", e.admin, m{}); x["status"] != "ok" {
		t.Errorf("check: %v", x)
	}
	e.ok(t, "DELETE", pages+"/"+id, e.admin, nil)
	if one[bool](t, e, `select token_sealed is not null or status <> 'off' or chats_from <> 'bitrix' from app.social_pages where id::text = $1`, id) {
		t.Error("disconnected, and the key is still here")
	}
	e.refused(t, 409, "page_off", "PATCH", pages+"/"+id, e.admin, m{"chatsFrom": "direct"})
}

func TestForgetting(t *testing.T) {
	e := open(t)
	old, fresh := who(t), who(t)
	e.hook(t, llc, old, llc, time.Now(), m{"mid": old, "attachments": []any{m{"type": "image", "payload": m{"url": e.meta.PutFile("x.png", png)}}}})
	oldID := one[int64](t, e, `select id from app.social_threads where person_id = $1`, old)
	freshID := e.writes(t, llc, fresh, fresh, "hi", time.Now())
	e.Exec(t, `update app.social_threads set last_at = now() - interval '13 months' where id = $1`, oldID)
	if n, err := e.App.Social.RunRetention(t.Context()); n != 0 || err != nil {
		t.Errorf("without a setting nothing goes: %d %v", n, err)
	}
	e.Exec(t, `insert into app.org_settings (key, value) values ('privacy.social_months', '12') on conflict (key) do update set value = excluded.value`)
	t.Cleanup(func() { e.Exec(t, `delete from app.org_settings where key = 'privacy.social_months'`) })
	key := one[string](t, e, `select 'social/' || thread_id || '/' || (attachments->0->>'id') from app.social_messages where thread_id = $1`, oldID)
	if _, err := e.files.Get(t.Context(), key, 1<<20); err != nil {
		t.Fatal(err)
	}
	if n, err := e.App.Social.RunRetention(t.Context()); n != 1 || err != nil {
		t.Errorf("deleted %d %v, want 1", n, err)
	}
	e.jobs(t)
	if _, err := e.files.Get(t.Context(), key, 1<<20); err == nil {
		t.Error("the file outlived its chat")
	}
	e.refused(t, 403, "forbidden", "DELETE", path(threads, freshID, ""), e.deskMN, nil)
	e.ok(t, "POST", path(customers, -freshID, "/take"), e.deskMN, m{})
	e.ok(t, "DELETE", path(threads, freshID, ""), e.admin, nil)
	if n := one[int](t, e, `select (select count(*) from app.social_threads) + (select count(*) from app.social_messages) + (select count(*) from app.customer_intakes where deal_id < 0)`); n != 0 {
		t.Errorf("%d rows left", n)
	}
}

func TestDemoMessageAndOff(t *testing.T) {
	e := open(t)
	e.ok(t, "POST", "/admin/v1/social/demo", e.deskKR, m{"side": "kr", "channel": "instagram", "name": "Сараа", "text": "Сайн уу"})
	e.jobs(t)
	_, kr := e.list(t, e.deskKR, "kr")
	if len(kr) != 1 || kr[0].Name != "Сараа" || kr[0].Social.Channel != "instagram" {
		t.Fatalf("made-up message: %+v", kr)
	}
	e.refused(t, 403, "forbidden", "POST", "/admin/v1/social/demo", e.person(t, auth.RoleViewer, "staff", 0, "cc"), m{"side": "kr", "channel": "instagram", "text": "x"})

	// Without the demo portal and without Meta's settings there is nothing at all.
	off := testutil.Open(t)
	id, _ := off.SeedStaff(t, auth.RoleAdmin)
	off.SetDashboard(t, id, "admin")
	for _, x := range [][2]string{{"GET", pages}, {"GET", threads}, {"POST", "/admin/v1/social/demo"}, {"GET", "/webhooks/meta?hub.mode=subscribe&hub.verify_token=&hub.challenge=1"}, {"POST", "/webhooks/meta"}} {
		if w := off.Do(t, x[0], x[1], off.Token(t, id), m{"side": "kr", "channel": "facebook", "text": "x"}); w.Code != 404 {
			t.Errorf("%s %s without settings: %d, want 404", x[0], x[1], w.Code)
		}
	}
	// With real settings (production) the made-up message is refused, and Meta is the real one.
	on := testutil.Open(t, func(c *config.Config) { c.MetaAppSecret, c.MetaVerifyToken = "s", "v" })
	id, _ = on.SeedStaff(t, auth.RoleAdmin)
	on.SetDashboard(t, id, "admin")
	if w := on.Do(t, "POST", "/admin/v1/social/demo", on.Token(t, id), m{"side": "kr", "channel": "facebook", "text": "x"}); w.Code != 404 || on.App.Social.Fake != nil {
		t.Errorf("a made-up message outside the demo: %d", w.Code)
	}
}
