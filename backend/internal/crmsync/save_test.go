package crmsync_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix/demo"
	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/crmsync"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/server"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// moody is the demo portal on a bad day, for the methods that change something.
type moody struct {
	mu     sync.Mutex
	portal http.RoundTripper
	mood   string // "" | down: never arrives | lost: arrives, but the answer doesn't | refuse | dead: reads fail too
	calls  int    // changes that arrived
	// meanwhile runs once, just before the next batch that asks for this method (a read in progress).
	meanwhile struct {
		method string
		do     func()
	}
}

func (m *moody) set(mood string) { m.mu.Lock(); m.mood = mood; m.mu.Unlock() }

func (m *moody) arrived() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.calls
	m.calls = 0
	return n
}

func (m *moody) RoundTrip(r *http.Request) (*http.Response, error) {
	method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	m.mu.Lock()
	dead := m.mood == "dead"
	var meanwhile func()
	if m.meanwhile.do != nil && strings.HasPrefix(method, "batch") && r.Body != nil {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		if strings.Contains(string(body), m.meanwhile.method) {
			meanwhile, m.meanwhile.do = m.meanwhile.do, nil
		}
	}
	m.mu.Unlock()
	if meanwhile != nil {
		meanwhile()
	}
	if dead {
		return nil, errors.New("connection refused")
	}
	if !strings.Contains(method, ".update") && !strings.Contains(method, ".add") && !strings.HasSuffix(method, "productrow.set") {
		return m.portal.RoundTrip(r)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	switch m.mood {
	case "down":
		return nil, errors.New("connection refused")
	case "refuse":
		return &http.Response{StatusCode: 400, Header: http.Header{}, Request: r,
			Body: io.NopCloser(strings.NewReader(`{"error":"ACCESS_DENIED","error_description":"Access denied."}`))}, nil
	}
	m.calls++
	res, err := m.portal.RoundTrip(r)
	if m.mood == "lost" && err == nil {
		_ = res.Body.Close()
		return nil, errors.New("connection reset")
	}
	return res, err
}

type saver struct {
	env
	bx  *moody
	tok string
	id  int64 // a deal in pipeline 7
}

func openSaver(t *testing.T, mode string, more ...func(*config.Config)) saver {
	t.Helper()
	base := testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) {
		c.CRMMirror, c.CRMSaveFirst, c.BitrixAppToken = true, mode, "app-token"
		for _, f := range more {
			f(c)
		}
	})
	// app.crm_ids too: a fresh demo portal hands out the same Bitrix24 numbers again.
	base.Exec(t, `truncate app.crm_records, app.crm_stage_moves, app.crm_reference, app.crm_sync_state, app.crm_record_changes, app.crm_unsent, app.jobs, app.crm_ids, app.form_links, app.form_submissions`)
	base.Exec(t, `delete from app.audit_log where target like 'crm:%'`) // earlier runs on this database
	bx := &moody{portal: demo.New()}
	base.Deps.Bitrix = bitrix.New(bitrix.Options{WebhookURL: demo.WebhookURL, RatePerSec: 1000, WriteEnabled: true, Transport: bx})
	base.Deps.Storage = storage.NewMemory() // contracts made here keep their PDF
	base.App = server.New(base.Deps, base.Verifier)
	base.Router = base.App.Router
	x := env{base, crmsync.New(base.Deps)}
	x.run(t)
	p := pair{env: x}
	s := saver{env: x, bx: bx, tok: p.staff(t, "admin", 1)}
	s.id = get[int64](t, x, `select min(id) from app.crm_records where entity_type_id = 2 and fields->>'stageId' = 'C7:NEW'`)
	return s
}

func (s saver) path() string { return fmt.Sprintf("/admin/v1/crm/record/2/%d", s.id) }

func (s saver) edit(t *testing.T, field, value string) {
	t.Helper()
	if w := s.Do(t, "PATCH", s.path(), s.tok, map[string]any{"fields": map[string]any{field: value}}); w.Code != 200 {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
}

type cardView struct {
	Title    string         `json:"title"`
	StageID  string         `json:"stageId"`
	Values   map[string]any `json:"values"`
	Comments []struct {
		ID   int64  `json:"id"`
		Text string `json:"text"`
	} `json:"comments"`
	Unsent []struct {
		ID     int64          `json:"id"`
		Status string         `json:"status"`
		Error  string         `json:"error"`
		Theirs map[string]any `json:"theirs"`
	} `json:"unsent"`
}

func (s saver) card(t *testing.T) (c cardView) {
	t.Helper()
	w := s.Do(t, "GET", s.path(), s.tok, nil)
	if w.Code != 200 {
		t.Fatalf("card: %d %s", w.Code, w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// work runs every job, as if their time had come, until only failing sends are left.
func (s saver) work(t *testing.T) {
	t.Helper()
	for range 30 {
		s.Exec(t, `update app.jobs set run_at = now() where kind in ('crm.sync.pending', 'crm.sync.send') and done_at is null`)
		s.Exec(t, `delete from app.jobs where kind = 'crm.sync'`)
		worked, err := s.Deps.Jobs.RunOnce(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if !worked || s.waiting(t) > 0 && s.failing() {
			return
		}
	}
}

func (s saver) failing() bool {
	s.bx.mu.Lock()
	defer s.bx.mu.Unlock()
	return s.bx.mood == "down" || s.bx.mood == "lost" || s.bx.mood == "dead"
}

// due makes the waiting changes due now.
func (s saver) due(t *testing.T) {
	s.Exec(t, `update app.crm_unsent set next_try = now() where status = 'waiting'`)
}

func (s saver) waiting(t *testing.T) int {
	return get[int](t, s.env, `select count(*) from app.crm_unsent where status = 'waiting'`)
}

// inBitrix is the deal as the portal has it.
func (s saver) inBitrix(t *testing.T) map[string]any {
	t.Helper()
	var out struct {
		Item map[string]any `json:"item"`
	}
	if err := s.Deps.Bitrix.Call(context.Background(), "crm.item.get", map[string]any{"entityTypeId": 2, "id": s.id, "useOriginalUfNames": "Y"}, &out); err != nil {
		t.Fatal(err)
	}
	return out.Item
}

func TestSaveShowsAtOnceAndIsSentLater(t *testing.T) {
	s := openSaver(t, "fields")
	s.bx.set("down")
	s.edit(t, "TITLE", "ours")
	if c := s.card(t); c.Title != "ours" || len(c.Unsent) != 1 || c.Unsent[0].Status != "waiting" {
		t.Fatalf("right after saving: %+v", c)
	}
	s.work(t)
	if s.waiting(t) != 1 || s.inBitrix(t)["title"] == "ours" {
		t.Fatal("Bitrix24 is down: the change must still wait")
	}
	// Meanwhile someone changes the same field and another one in Bitrix24, and the sync reads both.
	s.bx.set("")
	s.call(t, "crm.item.update", map[string]any{"entityTypeId": 2, "id": s.id, "fields": map[string]any{"title": "theirs", "comments": "from Bitrix24"}})
	s.nightly(t)
	if c := s.card(t); c.Title != "ours" || c.Values["COMMENTS"] != "from Bitrix24" {
		t.Fatalf("after the sync: title %q, comments %v; want ours and theirs", c.Title, c.Values["COMMENTS"])
	}
	// The same field was changed on both sides: Bitrix24's value isn't overwritten; the person chooses on the card.
	s.due(t)
	s.work(t)
	if it := s.inBitrix(t); it["title"] != "theirs" || it["comments"] != "from Bitrix24" {
		t.Fatalf("in Bitrix24: %v, %v; want theirs kept", it["title"], it["comments"])
	}
	c := s.card(t)
	if c.Title != "theirs" || len(c.Unsent) != 1 || c.Unsent[0].Status != "refused" || c.Unsent[0].Theirs["title"] != "theirs" {
		t.Fatalf("after sending: %+v; want Bitrix24's title and our change waiting for a choice", c)
	}
	// "Keep mine": sent again, now over Bitrix24's value.
	if w := s.Do(t, "POST", fmt.Sprintf("/admin/v1/crm/unsent/%d/retry", c.Unsent[0].ID), s.tok, nil); w.Code != 200 {
		t.Fatalf("retry: %d %s", w.Code, w.Body)
	}
	s.work(t)
	if it := s.inBitrix(t); it["title"] != "ours" || it["comments"] != "from Bitrix24" {
		t.Fatalf("in Bitrix24 after keeping ours: %v, %v", it["title"], it["comments"])
	}
	if c := s.card(t); c.Title != "ours" || len(c.Unsent) != 0 {
		t.Fatalf("after sending: %+v", c)
	}
}

// A change saved while nobody touched the field in Bitrix24 goes through, and another field changed there is kept.
func TestSaveKeepsOtherFieldsChangedInBitrix(t *testing.T) {
	s := openSaver(t, "fields")
	s.bx.set("down")
	s.edit(t, "TITLE", "ours")
	s.bx.set("")
	s.call(t, "crm.item.update", map[string]any{"entityTypeId": 2, "id": s.id, "fields": map[string]any{"comments": "from Bitrix24"}})
	s.due(t)
	s.work(t)
	if it := s.inBitrix(t); it["title"] != "ours" || it["comments"] != "from Bitrix24" {
		t.Fatalf("in Bitrix24: %v, %v", it["title"], it["comments"])
	}
	if c := s.card(t); len(c.Unsent) != 0 {
		t.Fatalf("still unsent: %+v", c.Unsent)
	}
	if n := get[int](t, s.env, `select count(*) from app.audit_log where target = $1 and action = 'update' and data->'changes'->0->>'after' = 'ours'`, fmt.Sprintf("crm:2:%d", s.id)); n != 1 {
		t.Errorf("%d log rows for one change", n)
	}
}

// The dashboard reads the card's lists without checking for null.
func TestCardListsAreNeverNull(t *testing.T) {
	s := openSaver(t, "")
	s.Exec(t, `update app.crm_records set comments = '[]' where entity_type_id = 2 and id = $1`, s.id)
	for _, unsent := range []bool{false, true} {
		if unsent {
			s.Exec(t, `insert into app.crm_unsent (entity_type_id, item_id, via, action, log) values (2, $1, 'webhook', 'update', '{"title": "x"}')`, s.id)
		}
		b := s.Do(t, "GET", s.path(), s.tok, nil).Body.String()
		for _, list := range []string{"comments", "unsent", "changes", "log"} {
			if strings.Contains(b, `"`+list+`":null`) {
				t.Errorf("with unsent changes %v: %s is null", unsent, list)
			}
		}
	}
}

func TestChangesAreSentInOrder(t *testing.T) {
	s := openSaver(t, "fields")
	for i := range 5 {
		s.edit(t, "TITLE", fmt.Sprintf("version %d", i))
	}
	s.work(t)
	if got := s.inBitrix(t)["title"]; got != "version 4" || s.waiting(t) != 0 {
		t.Fatalf("in Bitrix24: %v, %d waiting", got, s.waiting(t))
	}
}

func TestRefusedChangeIsShown(t *testing.T) {
	s := openSaver(t, "fields")
	before := s.card(t).Title
	s.bx.set("refuse")
	s.edit(t, "TITLE", "not allowed")
	s.work(t)
	c := s.card(t)
	if c.Title != before || len(c.Unsent) != 1 || c.Unsent[0].Status != "refused" || c.Unsent[0].Error != "Access denied." {
		t.Fatalf("after the refusal: %+v", c)
	}
	if n := get[int](t, s.env, `select count(*) from app.audit_log where target = $1 and data->>'error' = 'Access denied.'`, fmt.Sprintf("crm:2:%d", s.id)); n != 1 {
		t.Errorf("%d failed log rows, want 1", n)
	}
	if b := s.Do(t, "GET", "/admin/v1/crm/unsent", s.tok, nil).Body.String(); !strings.Contains(b, "Access denied.") {
		t.Errorf("the banner doesn't have it: %s", b)
	}
	change := fmt.Sprintf("/admin/v1/crm/unsent/%d", c.Unsent[0].ID)

	// Another consultant, who can't change this student, may not decide about it, and doesn't see it in the banner.
	id, _ := s.SeedStaff(t, auth.RoleConsultant)
	s.Exec(t, `update app.staff_members set dashboard_role = 'staff', teams = '{surgalt}', bitrix_user_id = 999999 where account_id = $1`, id)
	other := s.Token(t, id)
	if w := s.Do(t, "DELETE", change, other, nil); w.Code != 403 {
		t.Errorf("someone else dropped it: %d %s", w.Code, w.Body)
	}
	if b := s.Do(t, "GET", "/admin/v1/crm/unsent", other, nil).Body.String(); strings.Contains(b, "Access denied.") {
		t.Errorf("someone else sees it: %s", b)
	}

	// Send again: it shows again at once, and Bitrix24 takes it now.
	s.bx.set("")
	if w := s.Do(t, "POST", change+"/retry", s.tok, nil); w.Code != 200 {
		t.Fatalf("retry: %d %s", w.Code, w.Body)
	}
	if c := s.card(t); c.Title != "not allowed" {
		t.Errorf("after sending again the card shows %q", c.Title)
	}
	s.work(t)
	if got := s.inBitrix(t)["title"]; got != "not allowed" {
		t.Fatalf("in Bitrix24: %v", got)
	}

	// A newer save replaces a refused one, and a refused one can be dropped.
	s.bx.set("refuse")
	s.edit(t, "TITLE", "refused once")
	s.work(t)
	s.edit(t, "TITLE", "refused twice")
	s.work(t)
	if c = s.card(t); len(c.Unsent) != 1 {
		t.Fatalf("want only the newer refused change: %+v", c.Unsent)
	}
	if w := s.Do(t, "DELETE", fmt.Sprintf("/admin/v1/crm/unsent/%d", c.Unsent[0].ID), s.tok, nil); w.Code != 200 {
		t.Fatalf("drop: %d %s", w.Code, w.Body)
	}
	if c = s.card(t); len(c.Unsent) != 0 || c.Title != "not allowed" {
		t.Fatalf("after dropping: %+v", c)
	}
}

func TestLostAnswersChangeNothingTwice(t *testing.T) {
	s := openSaver(t, "all")
	s.bx.set("lost")
	if w := s.Do(t, "POST", s.path()+"/note", s.tok, map[string]any{"text": "called the parents"}); w.Code != 200 {
		t.Fatalf("note: %d %s", w.Code, w.Body)
	}
	if c := s.card(t); len(c.Comments) == 0 || !strings.Contains(c.Comments[0].Text, "called the parents") {
		t.Fatalf("the note isn't shown at once: %+v", c.Comments)
	}
	s.work(t)
	if n := s.bx.arrived(); n != 1 || s.waiting(t) != 1 {
		t.Fatalf("%d notes arrived, %d waiting; want 1 and 1", n, s.waiting(t))
	}
	s.bx.set("")
	s.due(t)
	s.work(t)
	if n := s.bx.arrived(); n != 0 || s.waiting(t) != 0 {
		t.Fatalf("the note was sent %d more times, %d waiting", n, s.waiting(t))
	}
	n := 0
	for _, c := range s.card(t).Comments {
		if strings.Contains(c.Text, "called the parents") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("the card shows the note %d times", n)
	}
}

// move asks for the first stage the deal may go to without filling in fields.
func (s saver) move(t *testing.T) string {
	t.Helper()
	for _, to := range []string{"C7:LOSE", "C7:APOLOGY"} {
		if w := s.Do(t, "POST", s.path()+"/stage", s.tok, map[string]any{"stageId": to}); w.Code == 200 {
			return to
		}
	}
	for _, to := range get[[]string](t, s.env, `select array(select x->>'STATUS_ID' from app.crm_reference, jsonb_array_elements(data) x where key = 'stages:DEAL_STAGE_7')`) {
		if to == "C7:NEW" {
			continue
		}
		if w := s.Do(t, "POST", s.path()+"/stage", s.tok, map[string]any{"stageId": to}); w.Code == 200 {
			return to
		}
	}
	t.Fatal("no stage to move to")
	return ""
}

func TestStageMoveIsNotRepeated(t *testing.T) {
	s := openSaver(t, "all")
	s.bx.set("lost")
	to := s.move(t)
	if c := s.card(t); c.StageID != to {
		t.Fatalf("the card shows %s, want %s at once", c.StageID, to)
	}
	s.work(t)
	if n := s.bx.arrived(); n != 1 || s.waiting(t) == 0 {
		t.Fatalf("%d moves arrived, %d waiting", n, s.waiting(t))
	}
	// It did arrive, and a robot moved the student on. Sending the stage again would pull them back and e-mail them twice.
	s.bx.set("")
	s.call(t, "crm.item.update", map[string]any{"entityTypeId": 2, "id": s.id, "fields": map[string]any{"stageId": "C7:WON"}})
	s.bx.arrived()
	s.due(t)
	s.work(t)
	if got := s.inBitrix(t)["stageId"]; got != "C7:WON" {
		t.Fatalf("the move was sent again: the deal is at %v", got)
	}
	c := s.card(t)
	if c.StageID != "C7:WON" || len(c.Unsent) != 1 || c.Unsent[0].Status != "refused" {
		t.Fatalf("a person has to decide: %+v", c)
	}
}

func TestModes(t *testing.T) {
	s := openSaver(t, "test")
	s.edit(t, "TITLE", "a real student")
	if s.waiting(t) != 0 || s.bx.arrived() != 1 {
		t.Fatal("test mode: a real student's save must wait for Bitrix24")
	}
	s.edit(t, "TITLE", "[ТЕСТ] a test student")
	s.bx.arrived()
	to := s.move(t)
	if s.waiting(t) == 0 || s.bx.arrived() != 0 {
		t.Fatal("test mode: a test student's move must be saved here first")
	}
	s.work(t)
	if got := s.inBitrix(t)["stageId"]; got != to {
		t.Fatalf("in Bitrix24: %v, want %s", got, to)
	}

	// A test student's school item: robots leave parentId2 empty, so it is a test item through its contact.
	contact := get[int64](t, s.env, `select (fields->>'contactId')::bigint from app.crm_records where entity_type_id = 2 and id = $1`, s.id)
	s.Exec(t, `insert into app.crm_records (entity_type_id, id, fields, updated_at) values
		(1050, 990001, jsonb_build_object('title', 'school', 'contactId', $1::bigint, 'categoryId', 27), now()),
		(1050, 990002, jsonb_build_object('title', 'school', 'contactId', 0, 'categoryId', 27), now())`, contact)
	ctx := context.Background()
	if !s.sync.SavesFirst(ctx, 1050, 990001, true) {
		t.Fatal("test mode: a test student's item, found by contact, must be saved here first")
	}
	if s.sync.SavesFirst(ctx, 1050, 990002, true) {
		t.Fatal("test mode: an item with no contact is not a test student's")
	}

	f := openSaver(t, "fields")
	f.bx.set("down")
	f.edit(t, "COMMENTS", "waits")
	// A stage move waits for Bitrix24 in this mode, and for the change before it.
	if w := f.Do(t, "POST", f.path()+"/stage", f.tok, map[string]any{"stageId": "C7:LOSE"}); w.Code != 503 {
		t.Fatalf("move while an earlier change can't be sent: %d %s", w.Code, w.Body)
	}
	f.bx.set("")
	f.move(t)
	if it := f.inBitrix(t); it["comments"] != "waits" || it["stageId"] == "C7:NEW" || f.waiting(t) != 0 {
		t.Fatalf("the earlier change must go first: %v %v, %d waiting", it["comments"], it["stageId"], f.waiting(t))
	}
	// Money is saved here first like any other field.
	f.bx.arrived()
	f.edit(t, "OPPORTUNITY", "1234")
	if f.waiting(t) != 1 || f.bx.arrived() != 0 {
		t.Fatal("the amount waited for Bitrix24")
	}
	f.work(t)
	if got := fmt.Sprint(f.inBitrix(t)["opportunity"]); got != "1234" || f.waiting(t) != 0 {
		t.Fatalf("the amount in Bitrix24: %s, %d waiting", got, f.waiting(t))
	}
}

func TestContactIsSavedFirst(t *testing.T) {
	s := openSaver(t, "fields")
	s.bx.set("down")
	if w := s.Do(t, "PATCH", s.path()+"/contact", s.tok, map[string]any{"fields": map[string]any{"NAME": "Шинэ нэр"}}); w.Code != 200 {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	if b := s.Do(t, "GET", s.path(), s.tok, nil).Body.String(); !strings.Contains(b, "Шинэ нэр") || len(s.card(t).Unsent) != 1 {
		t.Fatal("the card doesn't show the new name and that it waits")
	}
	s.bx.set("")
	s.due(t)
	s.work(t)
	var c map[string]any
	contactID := get[int64](t, s.env, `select (fields->>'contactId')::bigint from app.crm_records where entity_type_id = 2 and id = $1`, s.id)
	if err := s.Deps.Bitrix.Call(context.Background(), "crm.contact.get", map[string]any{"id": contactID}, &c); err != nil || c["NAME"] != "Шинэ нэр" {
		t.Fatalf("in Bitrix24: %v, %v", c["NAME"], err)
	}
}
