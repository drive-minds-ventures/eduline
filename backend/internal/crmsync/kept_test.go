package crmsync_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix/demo"
	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/crmsync"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/server"
)

const (
	loginCode     = "UF_CRM_9_1788074866"       // 1042 Нэвтрэх нэр, нууц үг
	materialsCode = "UF_CRM_9_1787547073"       // 1042 Оюутны илгээсэн материал: stays here
	invoiceCode   = "UF_CRM_9_1787827666520"    // 1042 tuition invoice: goes to Bitrix24
	loginText     = "dormschool / Secret-Pa55"  //nolint:gosec // made up
	scanText      = "%PDF-1.4 passport scan 77" // the scan's bytes
)

// wire keeps everything sent to the demo portal.
type wire struct {
	mu     sync.Mutex
	portal http.RoundTripper
	sent   strings.Builder
}

func (w *wire) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		r.Body = io.NopCloser(bytes.NewReader(b))
		w.mu.Lock()
		w.sent.WriteString(r.URL.String() + "\n")
		w.sent.Write(b)
		w.mu.Unlock()
	}
	return w.portal.RoundTrip(r)
}

func (w *wire) has(s string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	// Bodies are JSON: non-ASCII and slashes may be escaped, so only plain ASCII parts are looked for.
	return strings.Contains(w.sent.String(), s)
}

func keyed(c *config.Config) {
	c.CRMTokenKey = base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
}

func openKept(t *testing.T, mode string, opts ...func(*config.Config)) (saver, *wire, int64) {
	t.Helper()
	s := openSaver(t, mode, opts...)
	w := &wire{portal: demo.New()}
	s.Deps.Bitrix = bitrix.New(bitrix.Options{WebhookURL: demo.WebhookURL, RatePerSec: 1000, WriteEnabled: true, Transport: w})
	s.App = server.New(s.Deps, s.Verifier)
	s.Router = s.App.Router
	s.sync = crmsync.New(s.Deps)
	s.Exec(t, `delete from app.crm_secrets where entity_type_id = 1042`)
	id := get[int64](t, s.env, `select min(id) from app.crm_records where entity_type_id = 1042 and deleted_at is null and fields->>'categoryId' = '19'
		and coalesce(fields->>'contactId', '0') <> '0'`)
	s.Exec(t, `delete from app.crm_files where entity_type_id = 1042 and item_id = $1`, id) // the test database is shared
	return s, w, id
}

func (s saver) upload(t *testing.T, id int64, field, name, content string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write([]byte(content))
	_ = mw.Close()
	req := httptest.NewRequest("POST", fmt.Sprintf("/admin/v1/crm/record/1042/%d/file/%s", id, field), &buf)
	req.Header.Set("Authorization", "Bearer "+s.tok)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	s.Router.ServeHTTP(rec, req)
	return rec
}

func (s saver) itemCard(t *testing.T, id int64) map[string]any {
	t.Helper()
	w := s.Do(t, "GET", fmt.Sprintf("/admin/v1/crm/record/1042/%d", id), s.tok, nil)
	var out struct {
		Values map[string]any `json:"values"`
	}
	if w.Code != 200 {
		t.Fatalf("card: %d %s", w.Code, w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.Values
}

func (s saver) portalValue(t *testing.T, id int64, field string) any {
	t.Helper()
	var got struct {
		Item map[string]any `json:"item"`
	}
	if err := s.Deps.Bitrix.Call(context.Background(), "crm.item.get", map[string]any{"entityTypeId": 1042, "id": id, "useOriginalUfNames": "Y"}, &got); err != nil {
		t.Fatal(err)
	}
	return got.Item[field]
}

// reread makes the sync read the record from Bitrix24 again.
func (s saver) reread(t *testing.T, id int64) {
	t.Helper()
	s.Exec(t, `update app.crm_records set updated_at = 'epoch' where entity_type_id = 1042 and id = $1`, id)
	s.Exec(t, `update app.crm_sync_state set full_at = null where entity_type_id = 1042`)
	s.run(t)
}

// A scan added to the student's materials stays here, whether or not records save here first; paperwork still goes.
func TestScansStayHere(t *testing.T) {
	for _, mode := range []string{"", "all"} {
		t.Run("save first "+mode, func(t *testing.T) {
			s, w, id := openKept(t, mode, keyed)
			scan64 := base64.StdEncoding.EncodeToString([]byte(scanText))
			if r := s.upload(t, id, materialsCode, "passport.pdf", scanText); r.Code != 200 || !strings.Contains(r.Body.String(), `"kept":true`) {
				t.Fatalf("scan: %d %s", r.Code, r.Body)
			}
			if r := s.upload(t, id, invoiceCode, "invoice.pdf", "%PDF-1.4 the invoice"); r.Code != 200 {
				t.Fatalf("invoice: %d %s", r.Code, r.Body)
			}
			s.work(t)
			s.reread(t, id)
			if w.has(scan64) || w.has("passport.pdf") {
				t.Fatal("the scan was sent to Bitrix24")
			}
			if !w.has(base64.StdEncoding.EncodeToString([]byte("%PDF-1.4 the invoice"))) {
				t.Fatal("the invoice was not sent to Bitrix24")
			}
			files, _ := s.itemCard(t, id)[materialsCode].([]any)
			if len(files) != 1 {
				t.Fatalf("card: %v", files)
			}
			f := files[0].(map[string]any)
			if f["name"] != "passport.pdf" || f["kept"] != true || f["pending"] != nil {
				t.Fatalf("card file: %v", f)
			}
			open := s.Do(t, "GET", fmt.Sprintf("/admin/v1/crm/record/1042/%d/file/%s/%s", id, materialsCode, f["id"]), s.tok, nil)
			if open.Code != 200 || open.Body.String() != scanText {
				t.Fatalf("open: %d", open.Code)
			}
			if n := get[int](t, s.env, `select count(*) from app.audit_log where target = $1 and action = 'update' and data::text like '%passport.pdf%'`, crm.RecordTarget(1042, id)); n != 1 {
				t.Fatalf("%d log rows for the scan", n)
			}
		})
	}
}

// A school's login is sealed here; Bitrix24, our copy, the queue and the log only hold the note.
func TestSchoolLoginStaysHere(t *testing.T) {
	for _, mode := range []string{"", "all"} {
		t.Run("save first "+mode, func(t *testing.T) {
			s, w, id := openKept(t, mode, keyed)
			path := fmt.Sprintf("/admin/v1/crm/record/1042/%d", id)
			save := func(v any) {
				t.Helper()
				if r := s.Do(t, "PATCH", path, s.tok, map[string]any{"fields": map[string]any{loginCode: v}}); r.Code != 200 || strings.Contains(r.Body.String(), "Pa55") {
					t.Fatalf("save: %d %s", r.Code, r.Body)
				}
			}
			save(loginText)
			if n := get[int](t, s.env, `select count(*) from app.crm_unsent where fields::text || log::text || coalesce(was::text, '') like '%Pa55%'`); n != 0 {
				t.Fatal("the login waits in the queue as text")
			}
			s.work(t)
			s.reread(t, id)
			if w.has("Pa55") {
				t.Fatal("the login was sent to Bitrix24")
			}
			note := fmt.Sprintf("Вэб самбарт хадгалсан (№%d)", id)
			if got := s.portalValue(t, id, loginCode); got != note {
				t.Fatalf("Bitrix24 has %v", got)
			}
			if got := s.itemCard(t, id)[loginCode]; got != loginText {
				t.Fatalf("card: %v", got)
			}
			list := s.Do(t, "GET", "/admin/v1/crm/records?entityTypeId=1042&columns="+loginCode, s.tok, nil)
			if !strings.Contains(list.Body.String(), "Pa55") {
				t.Fatalf("list without the login: %d", list.Code)
			}
			if n := get[int](t, s.env, `select (select count(*) from app.crm_records where fields::text like '%Pa55%')
				+ (select count(*) from app.audit_log where data::text like '%Pa55%')`); n != 0 {
				t.Fatal("the login is kept as text")
			}

			// Sending the note back changes nothing, also another record's.
			save(note)
			save("Вэб самбарт хадгалсан (№1)")
			if got := s.itemCard(t, id)[loginCode]; got != loginText {
				t.Fatalf("after a note: %v", got)
			}

			// A copied item shows it for the same student only.
			contact := get[int64](t, s.env, `select (fields->>'contactId')::bigint from app.crm_records where entity_type_id = 1042 and id = $1`, id)
			other := get[int64](t, s.env, `select min(id) from app.crm_records where entity_type_id = 1042 and deleted_at is null and (fields->>'contactId')::bigint <> $1`, contact)
			s.Exec(t, `update app.crm_records set fields = fields || jsonb_build_object($2::text, $3::text) where entity_type_id = 1042 and id = $1`, other, loginCode, note)
			if got := s.itemCard(t, other)[loginCode]; got != "" {
				t.Fatalf("another student's card shows %v", got)
			}
			s.Exec(t, `update app.crm_records set fields = fields || jsonb_build_object('contactId', $2::bigint) where entity_type_id = 1042 and id = $1`, other, contact)
			if got := s.itemCard(t, other)[loginCode]; got != loginText {
				t.Fatalf("the copied item shows %v", got)
			}

			save("")
			s.work(t)
			if got := s.itemCard(t, id)[loginCode]; got != "" && got != nil {
				t.Fatalf("cleared: %v", got)
			}
			if n := get[int](t, s.env, `select count(*) from app.crm_secrets where entity_type_id = 1042 and id = $1`, id); n != 0 {
				t.Fatal("the cleared login is still kept")
			}
		})
	}
}

// Without the key the login can't be kept safely: it is refused, never sent instead.
func TestSchoolLoginNeedsKey(t *testing.T) {
	s, w, id := openKept(t, "")
	r := s.Do(t, "PATCH", fmt.Sprintf("/admin/v1/crm/record/1042/%d", id), s.tok, map[string]any{"fields": map[string]any{loginCode: loginText}})
	if r.Code != http.StatusServiceUnavailable || w.has("Pa55") {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
}

// Changes queued before this rule are cleaned when they are sent.
func TestQueuedSecretsCleaned(t *testing.T) {
	s, w, id := openKept(t, "all", keyed)
	fields := map[string]any{loginCode: loginText, materialsCode: map[string]any{"appFile": "00000000-0000-0000-0000-000000000001", "name": "passport.pdf"}}
	s.Exec(t, `insert into app.crm_unsent (entity_type_id, item_id, fields, comment, via, action, log) values (1042, $1, $2, '', 'webhook', 'update', '{}')`, id, fields)
	s.Exec(t, `insert into app.jobs (kind, payload) values ('crm.sync.send', '{}')`)
	s.work(t)
	if n := get[int](t, s.env, `select count(*) from app.crm_unsent where item_id = $1`, id); n != 0 {
		t.Fatalf("%d changes still wait", n)
	}
	if w.has("Pa55") || w.has("passport.pdf") {
		t.Fatal("a queued secret was sent")
	}
	s.reread(t, id)
	if got := s.itemCard(t, id)[loginCode]; got != loginText {
		t.Fatalf("card: %v", got)
	}
}

// A login typed in Bitrix24 isn't sent again when a robot copies the item (D4 school → visa): the copy gets the note,
// and its card still shows the login.
func TestCopiedItemGetsTheNote(t *testing.T) {
	s, w, id := openKept(t, "", keyed, func(c *config.Config) { c.CRMRules = "all" })
	s.Exec(t, `truncate app.crm_rule_entries, app.crm_rule_runs, app.crm_rule_state, app.crm_rule_pipelines, app.crm_bizproc_steps, app.staff_todos`)
	s.rules(t)
	s.json(t, "PUT", "/admin/v1/crm/automation/1042-19", map[string]any{"mode": "on"}, nil)
	if err := s.Deps.Bitrix.Call(t.Context(), "demo.copyRobots.off", map[string]any{}, nil); err != nil {
		t.Fatal(err)
	}
	s.call(t, "crm.item.update", map[string]any{"entityTypeId": 1042, "id": id, "useOriginalUfNames": "Y", "fields": map[string]any{loginCode: loginText}})
	s.Exec(t, `update app.crm_rule_pipelines set since = since - interval '2 seconds'`)
	last := get[int64](t, s.env, `select max(id) from app.crm_records where entity_type_id = 1042`)
	w.mu.Lock()
	w.sent.Reset() // what staff typed in Bitrix24, above
	w.mu.Unlock()
	s.call(t, "crm.item.update", map[string]any{"entityTypeId": 1042, "id": id, "fields": map[string]any{"stageId": "DT1042_19:SUCCESS"}})
	s.run(t)
	s.rules(t)
	s.work(t)
	s.run(t)
	if w.has("Pa55") {
		t.Fatal("the copy sent the login to Bitrix24")
	}
	made := get[int64](t, s.env, `select coalesce(max(id), 0) from app.crm_records where entity_type_id = 1042 and id > $1 and fields->>'categoryId' = '21'`, last)
	if made == 0 {
		t.Fatal("no copy was made")
	}
	if got, note := s.portalValue(t, made, loginCode), fmt.Sprintf("Вэб самбарт хадгалсан (№%d)", id); got != note {
		t.Fatalf("the copy in Bitrix24 has %v", got)
	}
	if got := s.itemCard(t, made)[loginCode]; got != loginText {
		t.Fatalf("the copy's card shows %v", got)
	}
}
