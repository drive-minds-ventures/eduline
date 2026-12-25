package journey_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/journey"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// fakeDeals is a Bitrix24 portal with deals in memory: crm.item.get (the event handler) and crm.deal.get +
// crm.status.list (Status). A deal that isn't there answers NOT_FOUND; failing makes every call fail.
type fakeDeals struct {
	srv     *httptest.Server
	mu      sync.Mutex
	deals   map[int64]map[string]any
	gets    atomic.Int64
	failing atomic.Bool
}

func newFakeDeals(t *testing.T) *fakeDeals {
	f := &fakeDeals{deals: map[int64]map[string]any{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, ok := strings.CutPrefix(r.URL.Path, "/rest/1/secret/")
		if !ok {
			http.NotFound(w, r)
			return
		}
		method = strings.TrimSuffix(method, ".json")
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if f.failing.Load() {
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "ACCESS_DENIED", "error_description": "no"})
			return
		}
		id, _ := strconv.ParseInt(strings.TrimSpace(jsonString(body["id"])), 10, 64)
		f.mu.Lock()
		d, found := f.deals[id]
		f.mu.Unlock()
		switch method {
		case "crm.item.get":
			f.gets.Add(1)
			if !found {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "NOT_FOUND", "error_description": "Element not found"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"item": d}})
		case "crm.deal.get":
			if !found {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "NOT_FOUND"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{
				"ID": strconv.FormatInt(id, 10), "STAGE_ID": d["stageId"], "CATEGORY_ID": "0", "CONTACT_ID": jsonString(d["contactId"]),
				"MOVED_TIME": d["movedTime"]}})
		case "crm.status.list":
			_ = json.NewEncoder(w).Encode(map[string]any{"result": []map[string]any{
				{"STATUS_ID": "NEW", "NAME": "Шинэ", "SORT": "10"}, {"STATUS_ID": "PREPARATION", "NAME": "Бэлтгэл", "SORT": "20"}}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"result": []any{}})
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func jsonString(v any) string {
	switch x := v.(type) {
	case float64:
		return strconv.FormatInt(int64(x), 10)
	case int64:
		return strconv.FormatInt(x, 10)
	case string:
		return x
	}
	return ""
}

// set puts a deal on the portal: its stage, contact, and when it was created and last moved.
func (f *fakeDeals) set(id, contact int64, stage string, created, moved time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deals[id] = map[string]any{"id": id, "stageId": stage, "categoryId": 0, "contactId": contact,
		"createdTime": created.Format(time.RFC3339), "movedTime": moved.Format(time.RFC3339),
		"updatedTime": time.Now().Format(time.RFC3339)}
}

func (f *fakeDeals) remove(id int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.deals, id)
}

type stageEnv struct {
	*testutil.Env
	f *fakeDeals
	j *journey.Module
}

func openStages(t *testing.T) stageEnv {
	f := newFakeDeals(t)
	e := testutil.Open(t, func(c *config.Config) {
		c.BitrixWebhookURL = f.srv.URL + "/rest/1/secret/"
		c.BitrixAppToken = "app-token"
	})
	return stageEnv{e, f, e.App.Journey}
}

// ids that no other test run uses (the test database is shared and never cleaned).
func freshIDs() (deal, contact int64) {
	return 900_000_000 + rand.Int64N(99_000_000), 800_000_000 + rand.Int64N(99_000_000)
}

func (e stageEnv) student(t *testing.T, deal, contact int64) string {
	id, _ := e.SeedStudent(t, "Bat", "Erdene")
	e.SetStudentGroup(t, id, "language")
	e.Exec(t, `update app.students set bitrix_deal_id = $2, bitrix_contact_id = $3 where account_id = $1`, id, deal, contact)
	e.Exec(t, `update app.student_programs set bitrix_deal_id = $2 where student_id = $1 and group_id = 'language'`, id, deal)
	return id
}

func (e stageEnv) pushes(t *testing.T, account string) int {
	var n int
	if err := e.Pool.QueryRow(context.Background(), `select count(*) from app.notifications where account_id = $1 and source = 'bitrix'`,
		account).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e stageEnv) saved(t *testing.T, deal int64) string {
	var s string
	err := e.Pool.QueryRow(context.Background(), `select stage_id from app.bitrix_stages where entity_type_id = 2 and item_id = $1`, deal).Scan(&s)
	if err != nil && !strings.Contains(err.Error(), "no rows") {
		t.Fatal(err)
	}
	return s
}

func (e stageEnv) event(t *testing.T, name string, deal int64) {
	t.Helper()
	ev := bitrix.Event{Event: name, ID: deal, TS: strconv.FormatInt(time.Now().Unix(), 10)}
	if err := e.j.OnBitrixEvent(context.Background(), ev); err != nil {
		t.Fatalf("%s %d: %v", name, deal, err)
	}
}

func TestStageChangeOnlyPushesRealMoves(t *testing.T) {
	e := openStages(t)
	deal, contact := freshIDs()
	stu := e.student(t, deal, contact)
	created := time.Now().Add(-time.Hour)
	e.f.set(deal, contact, "C5:UC_8O3XVR", created, created)

	// A new deal is not a move.
	e.event(t, "ONCRMDEALADD", deal)
	if n := e.pushes(t, stu); n != 0 || e.saved(t, deal) != "C5:UC_8O3XVR" {
		t.Fatalf("add: %d pushes, saved %q", n, e.saved(t, deal))
	}
	// Another field changed: same stage, nothing.
	e.event(t, "ONCRMDEALUPDATE", deal)
	if n := e.pushes(t, stu); n != 0 {
		t.Fatalf("field edit pushed %d", n)
	}
	// A real move: one push.
	moved := time.Now().Add(-10 * time.Second)
	e.f.set(deal, contact, "C5:PREPARATION", created, moved)
	e.event(t, "ONCRMDEALUPDATE", deal)
	if n := e.pushes(t, stu); n != 1 || e.saved(t, deal) != "C5:PREPARATION" {
		t.Fatalf("move: %d pushes, saved %q", n, e.saved(t, deal))
	}
	// Bitrix24 sends the same event again (or the job retries): nothing more.
	e.event(t, "ONCRMDEALUPDATE", deal)
	if n := e.pushes(t, stu); n != 1 {
		t.Fatalf("duplicate pushed again: %d", n)
	}
	// A read older than the saved one (events handled out of order) changes nothing.
	e.f.set(deal, contact, "C5:UC_8O3XVR", created, moved.Add(-time.Minute))
	e.event(t, "ONCRMDEALUPDATE", deal)
	if n := e.pushes(t, stu); n != 1 || e.saved(t, deal) != "C5:PREPARATION" {
		t.Fatalf("stale read: %d pushes, saved %q", n, e.saved(t, deal))
	}
	// Moving back is a real move too.
	e.f.set(deal, contact, "C5:UC_8O3XVR", created, time.Now())
	e.event(t, "ONCRMDEALUPDATE", deal)
	if n := e.pushes(t, stu); n != 2 {
		t.Fatalf("move back: %d pushes", n)
	}
}

func TestStageChangeFirstEventWithoutSavedStage(t *testing.T) {
	e := openStages(t)
	created := time.Now().Add(-48 * time.Hour)
	cases := []struct {
		name   string
		event  string
		moved  time.Time
		create time.Time
		want   int
	}{
		{"moved just now", "ONCRMDEALUPDATE", time.Now().Add(-time.Minute), created, 1},
		{"field edit, moved last week", "ONCRMDEALUPDATE", time.Now().Add(-7 * 24 * time.Hour), created.Add(-7 * 24 * time.Hour), 0},
		{"robot moved a brand-new deal", "ONCRMDEALUPDATE", time.Now(), time.Now().Add(-30 * time.Second), 0},
		{"created event", "ONCRMDEALADD", time.Now(), created, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			deal, contact := freshIDs()
			stu := e.student(t, deal, contact)
			e.f.set(deal, contact, "C5:PREPARATION", c.create, c.moved)
			e.event(t, c.event, deal)
			if n := e.pushes(t, stu); n != c.want {
				t.Fatalf("pushes %d, want %d", n, c.want)
			}
			if e.saved(t, deal) != "C5:PREPARATION" {
				t.Fatalf("stage not saved: %q", e.saved(t, deal))
			}
		})
	}
}

func TestStageChangeStudentsAndContacts(t *testing.T) {
	e := openStages(t)
	deal, contact := freshIDs()
	// A contact belongs to one app student; a deal can still be linked to several (an old link left behind).
	a := e.student(t, deal, contact)
	other := e.student(t, deal, contact+1) // linked to the deal, but the deal belongs to another contact
	noContact, _ := e.SeedStudent(t, "No", "Contact")
	e.Exec(t, `update app.students set bitrix_deal_id = $2 where account_id = $1`, noContact, deal)
	created := time.Now().Add(-time.Hour)
	e.f.set(deal, contact, "C5:UC_8O3XVR", created, created)
	e.event(t, "ONCRMDEALADD", deal)
	e.f.set(deal, contact, "C5:PREPARATION", created, time.Now())
	e.event(t, "ONCRMDEALUPDATE", deal)
	for _, s := range []struct {
		id   string
		want int
	}{{a, 1}, {other, 0}, {noContact, 0}} {
		if n := e.pushes(t, s.id); n != s.want {
			t.Fatalf("%s: %d pushes, want %d", s.id, n, s.want)
		}
	}
}

func TestStageChangeDealsWithoutStudentsAndDeletes(t *testing.T) {
	e := openStages(t)
	created := time.Now().Add(-time.Hour)

	// No app student on the deal: Bitrix24 isn't asked and nothing is saved.
	lone, contact := freshIDs()
	e.f.set(lone, contact, "C5:UC_8O3XVR", created, time.Now())
	before := e.f.gets.Load()
	e.event(t, "ONCRMDEALUPDATE", lone)
	if e.f.gets.Load() != before || e.saved(t, lone) != "" {
		t.Fatalf("deal with no student: %d calls, saved %q", e.f.gets.Load()-before, e.saved(t, lone))
	}

	// Deleted in Bitrix24 before the event was handled: no error (no retries), saved stage dropped.
	deal, contact := freshIDs()
	stu := e.student(t, deal, contact)
	e.f.set(deal, contact, "C5:UC_8O3XVR", created, created)
	e.event(t, "ONCRMDEALADD", deal)
	e.f.remove(deal)
	e.event(t, "ONCRMDEALUPDATE", deal)
	if e.saved(t, deal) != "" || e.pushes(t, stu) != 0 {
		t.Fatalf("deleted: saved %q", e.saved(t, deal))
	}

	// The delete event drops it too.
	e.f.set(deal, contact, "C5:UC_8O3XVR", created, created)
	e.event(t, "ONCRMDEALADD", deal)
	e.event(t, "ONCRMDEALDELETE", deal)
	if e.saved(t, deal) != "" {
		t.Fatalf("delete event left %q", e.saved(t, deal))
	}

	// Smart-process items send nothing (yet) and don't touch deal stages.
	e.event(t, "ONCRMDYNAMICITEMUPDATE", deal)
	if e.pushes(t, stu) != 0 {
		t.Fatal("smart-process item pushed")
	}
}

func TestStageChangeBitrixDownIsRetried(t *testing.T) {
	e := openStages(t)
	deal, contact := freshIDs()
	stu := e.student(t, deal, contact)
	created := time.Now().Add(-time.Hour)
	e.f.set(deal, contact, "C5:UC_8O3XVR", created, created)
	e.event(t, "ONCRMDEALADD", deal)

	e.f.set(deal, contact, "C5:PREPARATION", created, time.Now())
	e.f.failing.Store(true)
	ev := bitrix.Event{Event: "ONCRMDEALUPDATE", ID: deal, TS: strconv.FormatInt(time.Now().Unix(), 10)}
	if err := e.j.OnBitrixEvent(context.Background(), ev); err == nil {
		t.Fatal("want an error so the job is retried")
	}
	if e.saved(t, deal) != "C5:UC_8O3XVR" || e.pushes(t, stu) != 0 {
		t.Fatalf("failed read changed things: saved %q", e.saved(t, deal))
	}
	// The retry, once Bitrix24 answers, sends the push.
	e.f.failing.Store(false)
	e.event(t, "ONCRMDEALUPDATE", deal)
	if e.pushes(t, stu) != 1 {
		t.Fatalf("retry: %d pushes", e.pushes(t, stu))
	}
}

func TestStageChangeConcurrentEventsPushOnce(t *testing.T) {
	e := openStages(t)
	deal, contact := freshIDs()
	stu := e.student(t, deal, contact)
	created := time.Now().Add(-time.Hour)
	e.f.set(deal, contact, "C5:UC_8O3XVR", created, created)
	e.event(t, "ONCRMDEALADD", deal)

	// One move, several events at once (Bitrix24 fires one per robot step; the queue runs jobs side by side).
	e.f.set(deal, contact, "C5:PREPARATION", created, time.Now())
	var wg sync.WaitGroup
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ev := bitrix.Event{Event: "ONCRMDEALUPDATE", ID: deal, TS: strconv.FormatInt(time.Now().Unix(), 10)}
			if err := e.j.OnBitrixEvent(context.Background(), ev); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := e.pushes(t, stu); n != 1 {
		t.Fatalf("%d pushes, want 1", n)
	}
}

func TestStatusRemembersTheStageShown(t *testing.T) {
	e := openStages(t)
	deal, contact := freshIDs()
	stu := e.student(t, deal, contact)
	created := time.Now().Add(-48 * time.Hour)
	e.f.set(deal, contact, "C5:UC_8O3XVR", created, created.Add(time.Hour))
	if _, err := e.j.Status(context.Background(), stu); err != nil {
		t.Fatal(err)
	}
	if e.saved(t, deal) != "C5:UC_8O3XVR" {
		t.Fatalf("status didn't save the stage: %q", e.saved(t, deal))
	}
	// Moved long after anything that would count as fresh: still pushed, because the stage the student saw is known.
	e.f.set(deal, contact, "C5:PREPARATION", created, time.Now().Add(-time.Hour))
	e.event(t, "ONCRMDEALUPDATE", deal)
	if n := e.pushes(t, stu); n != 1 {
		t.Fatalf("%d pushes, want 1", n)
	}
	// Status never replaces a saved stage.
	if _, err := e.j.Status(context.Background(), stu); err != nil {
		t.Fatal(err)
	}
	if e.saved(t, deal) != "C5:PREPARATION" {
		t.Fatalf("saved %q", e.saved(t, deal))
	}
}

// The stage saved when a student opens the app carries the deal's movedTime, so a read taken just before a move
// but handled after the student opened the app is still seen as older: no push, and the newer stage stays.
// The phone is on another card: until staff say whether it is the same person, the app can tell the student so.
func TestStatusSaysDetailsAreChecked(t *testing.T) {
	e := openStages(t)
	deal, contact := freshIDs()
	stu := e.student(t, deal, contact)
	e.Exec(t, `update app.students set bitrix_deal_id = null, bitrix_contact_id = null, match_contact_id = $2 where account_id = $1`, stu, contact)
	if res, err := e.j.Status(context.Background(), stu); err != nil || res["linked"] != false || res["checkingDetails"] != true {
		t.Fatalf("waiting for staff: %v, %v", res, err)
	}
	e.Exec(t, `update app.students set match_contact_id = null where account_id = $1`, stu)
	if res, err := e.j.Status(context.Background(), stu); err != nil || res["checkingDetails"] != nil {
		t.Fatalf("nothing to check: %v, %v", res, err)
	}
}

func TestStatusSeedKeepsMovedTime(t *testing.T) {
	e := openStages(t)
	deal, contact := freshIDs()
	stu := e.student(t, deal, contact)
	created := time.Now().Add(-48 * time.Hour)
	moved := time.Now().Add(-time.Minute)
	e.f.set(deal, contact, "C5:PREPARATION", created, moved)
	if _, err := e.j.Status(context.Background(), stu); err != nil {
		t.Fatal(err)
	}
	var savedMoved *time.Time
	if err := e.Pool.QueryRow(context.Background(), `select moved_at from app.bitrix_stages where entity_type_id = 2 and item_id = $1`, deal).Scan(&savedMoved); err != nil {
		t.Fatal(err)
	}
	if savedMoved == nil || !savedMoved.Equal(moved.Truncate(time.Second)) {
		t.Fatalf("seed moved_at %v, want %v", savedMoved, moved.Truncate(time.Second))
	}
	// The older read: the deal as it was an hour ago.
	e.f.set(deal, contact, "C5:UC_8O3XVR", created, time.Now().Add(-time.Hour))
	e.event(t, "ONCRMDEALUPDATE", deal)
	if n := e.pushes(t, stu); n != 0 || e.saved(t, deal) != "C5:PREPARATION" {
		t.Fatalf("older read after the seed: %d pushes, saved %q", n, e.saved(t, deal))
	}
	// The move's own event finds the stage the student already saw.
	e.f.set(deal, contact, "C5:PREPARATION", created, moved)
	e.event(t, "ONCRMDEALUPDATE", deal)
	if n := e.pushes(t, stu); n != 0 {
		t.Fatalf("seen stage pushed: %d", n)
	}
}

// After the contract the student's smart-process items move: a push that says what happened, for the students on
// the item's contact. "Another school was chosen" and hidden pipelines send nothing.
func TestSPAStageChangePushes(t *testing.T) {
	e := openStages(t)
	item, contact := freshIDs()
	stu := e.student(t, item+1, contact) // linked to a deal; the item is found by contact
	e.Exec(t, `update app.students set group_id = 'higher' where account_id = $1`, stu)
	e.Exec(t, `update app.student_programs set group_id = 'higher' where student_id = $1`, stu)
	created := time.Now().Add(-48 * time.Hour)
	spaEvent := func(stage string, moved time.Time) {
		t.Helper()
		e.f.set(item, contact, stage, created, moved)
		ev := bitrix.Event{Event: "ONCRMDYNAMICITEMUPDATE", ID: item, EntityTypeID: 1046, TS: strconv.FormatInt(time.Now().Unix(), 10)}
		if err := e.j.OnBitrixEvent(context.Background(), ev); err != nil {
			t.Fatal(err)
		}
	}
	pushes := func() map[string]string {
		rows, err := e.Pool.Query(context.Background(), `select title, body from app.notifications where account_id = $1 and source = 'bitrix'`, stu)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string]string{}
		for rows.Next() {
			var title, body string
			if err := rows.Scan(&title, &body); err != nil {
				t.Fatal(err)
			}
			out[body] = title
		}
		return out
	}

	spaEvent("DT1046_25:UC_EP0QW9", time.Now().Add(-time.Minute))          // first event, moved just now
	spaEvent("DT1046_25:UC_1NFBPZ", time.Now())                            // accepted
	spaEvent("DT1046_25:UC_N5RWDO", time.Now().Add(time.Second))           // pay
	spaEvent("DT1046_25:UC_3V444Z", time.Now().Add(1500*time.Millisecond)) // dorm registration, Eduline's work: no push
	spaEvent("DT1046_25:UC_4RXEOX", time.Now().Add(2*time.Second))         // another school chosen: no push
	spaEvent("DT1046_37:NEW", time.Now().Add(3*time.Second))               // phone pipeline: not shown
	got := pushes()
	want := map[string]string{
		"Сургуулийн хариу хүлээж байна": journey.SPAMovedTitle,
		"Сургуульд тэнцлээ":             journey.SPAGoodNewsTitle,
		"Сургалтын төлбөр төлөх":        journey.SPAYourTurnTitle,
	}
	if len(got) != len(want) {
		t.Fatalf("pushes %v", got)
	}
	for body, title := range want {
		if got[body] != title {
			t.Errorf("%q: title %q, want %q", body, got[body], title)
		}
	}

	// A new school record says nothing. The visa record a robot makes asks for papers, so it is told, once.
	appeared := func(item int64, stage string, at time.Time) {
		t.Helper()
		e.f.set(item, contact, stage, at, at)
		for range 2 { // Bitrix24 may send an event twice
			ev := bitrix.Event{Event: "ONCRMDYNAMICITEMADD", ID: item, EntityTypeID: 1046, TS: strconv.FormatInt(time.Now().Unix(), 10)}
			if err := e.j.OnBitrixEvent(context.Background(), ev); err != nil {
				t.Fatal(err)
			}
		}
	}
	school, _ := freshIDs()
	visa, _ := freshIDs()
	old, _ := freshIDs()
	appeared(school, "DT1046_25:UC_DGBEVJ", time.Now())
	appeared(old, "DT1046_31:NEW", time.Now().Add(-time.Hour))
	if n := e.pushes(t, stu); n != len(want) {
		t.Fatalf("%d pushes after a new school record and an old visa record, want %d", n, len(want))
	}
	appeared(visa, "DT1046_31:NEW", time.Now())
	if n := e.pushes(t, stu); n != len(want)+1 || pushes()["Визийн бичиг баримт бүрдүүлэх"] != journey.SPAYourTurnTitle {
		t.Fatalf("%d pushes after the visa record was made: %v", n, pushes())
	}

	// Another contact's student hears nothing.
	other, otherContact := freshIDs()
	stranger := e.student(t, other, otherContact)
	spaEvent("DT1046_25:UC_DGBEVJ", time.Now().Add(4*time.Second))
	var n int
	if err := e.Pool.QueryRow(context.Background(), `select count(*) from app.notifications where account_id = $1`, stranger).Scan(&n); err != nil || n != 0 {
		t.Fatalf("stranger got %d pushes (%v)", n, err)
	}
}

// A staff-only deal stage sends nothing but is remembered: a duplicate event stays silent, and the next real stage pushes.
func TestInternalDealStageIsSilent(t *testing.T) {
	e := openStages(t)
	deal, contact := freshIDs()
	stu := e.student(t, deal, contact)
	created := time.Now().Add(-time.Hour)
	e.f.set(deal, contact, "C5:UC_8O3XVR", created, created)
	e.event(t, "ONCRMDEALADD", deal)
	for i, s := range []struct {
		stage string
		want  int
	}{{"C5:UC_ACIQ3T", 0}, {"C5:PREPARATION", 1}, {"C5:LOSE", 1}, {"C5:UC_ADDED_LATER", 1}} {
		e.f.set(deal, contact, s.stage, created, time.Now().Add(time.Duration(i)*time.Second))
		e.event(t, "ONCRMDEALUPDATE", deal)
		e.event(t, "ONCRMDEALUPDATE", deal)
		if n := e.pushes(t, stu); n != s.want || e.saved(t, deal) != s.stage {
			t.Fatalf("%s: %d pushes (want %d), saved %q", s.stage, n, s.want, e.saved(t, deal))
		}
	}
}

// A stage picked in Settings → Stages as the contract one tells the student, like the stage it replaced.
func TestPickedContractStagePushes(t *testing.T) {
	e := openStages(t)
	clean := func() { e.Exec(t, `delete from app.stage_maps`) }
	clean()
	t.Cleanup(clean)
	e.Exec(t, `insert into app.stage_maps (category_id, consult_stage, contract_stage, updated_by) values (5, 'C5:UC_8O3XVR', 'C5:UC_NEW_CONTRACT', 'x@example.com')`)
	deal, contact := freshIDs()
	stu := e.student(t, deal, contact)
	created := time.Now().Add(-time.Hour)
	e.f.set(deal, contact, "C5:UC_8O3XVR", created, created)
	e.event(t, "ONCRMDEALADD", deal)
	e.f.set(deal, contact, "C5:UC_NEW_CONTRACT", created, time.Now())
	e.event(t, "ONCRMDEALUPDATE", deal)
	if n := e.pushes(t, stu); n != 1 {
		t.Fatalf("%d pushes, want 1", n)
	}
}

func TestDualEnrolledDealAndSPAPushes(t *testing.T) {
	e := openStages(t)
	ctx := context.Background()
	langDeal, contact := freshIDs()
	acDeal, _ := freshIDs()
	stu := e.student(t, langDeal, contact) // group_id='language', student_programs('language').bitrix_deal_id=langDeal
	e.AddStudentProgram(t, stu, "academy")
	e.Exec(t, `update app.student_programs set bitrix_deal_id = $2 where student_id = $1 and group_id = 'academy'`, stu, acDeal)
	created := time.Now().Add(-48 * time.Hour)

	allBitrixPushes := func() int {
		var n int
		if err := e.Pool.QueryRow(ctx, `select count(*) from app.notifications where account_id = $1 and source = 'bitrix'`, stu).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	lastGroup := func() string {
		var g string
		if err := e.Pool.QueryRow(ctx, `select coalesce(data->>'group', '') from app.notifications where account_id = $1 and source = 'bitrix' order by id desc limit 1`, stu).Scan(&g); err != nil {
			t.Fatal(err)
		}
		return g
	}

	// 1. Academy SPA 1038 move reaches the student (as on an academy-only account), tagged academy so the app switches view.
	spa1038, _ := freshIDs()
	e.f.set(spa1038, contact, "DT1038_15:UC_4N0719", created, time.Now())
	if err := e.j.OnBitrixEvent(ctx, bitrix.Event{Event: "ONCRMDYNAMICITEMUPDATE", ID: spa1038, EntityTypeID: 1038, TS: strconv.FormatInt(time.Now().Unix(), 10)}); err != nil {
		t.Fatal(err)
	}
	if n := allBitrixPushes(); n != 1 || lastGroup() != "academy" {
		t.Fatalf("SPA 1038: pushes=%d group=%q, want 1 academy", n, lastGroup())
	}

	// 2. Academy (C3) deal move reaches the student too, tagged academy.
	e.f.set(acDeal, contact, "C3:NEW", created, created)
	e.event(t, "ONCRMDEALADD", acDeal)
	e.f.set(acDeal, contact, "C3:UC_OQQN2T", created, time.Now())
	e.event(t, "ONCRMDEALUPDATE", acDeal)
	if n := allBitrixPushes(); n != 2 || lastGroup() != "academy" {
		t.Fatalf("academy deal: pushes=%d group=%q, want 2 academy", n, lastGroup())
	}

	// 3. Language deal move pushes with data.group='language'.
	e.f.set(langDeal, contact, "C5:NEW", created, created)
	e.event(t, "ONCRMDEALADD", langDeal)
	e.f.set(langDeal, contact, "C5:PREPARATION", created, time.Now())
	e.event(t, "ONCRMDEALUPDATE", langDeal)
	var dealGroup string
	if err := e.Pool.QueryRow(ctx, `select coalesce(data->>'group', '') from app.notifications where account_id = $1 and source = 'bitrix' order by id desc limit 1`, stu).Scan(&dealGroup); err != nil {
		t.Fatalf("missing language deal push: %v", err)
	}
	if dealGroup != "language" {
		t.Fatalf("language deal push data.group = %q, want language", dealGroup)
	}

	// 4. Language SPA 1042 move pushes with data.group='language' while language is active, and suppresses after withdrawal.
	spa1042, _ := freshIDs()
	e.f.set(spa1042, contact, "DT1042_19:UC_RSS1BZ", created, time.Now())
	if err := e.j.OnBitrixEvent(ctx, bitrix.Event{Event: "ONCRMDYNAMICITEMUPDATE", ID: spa1042, EntityTypeID: 1042, TS: strconv.FormatInt(time.Now().Unix(), 10)}); err != nil {
		t.Fatal(err)
	}
	if n := allBitrixPushes(); n != 4 {
		t.Fatalf("after active SPA 1042 move: pushes=%d, want 4", n)
	}
	e.Exec(t, `update app.student_programs set status = 'withdrawn' where student_id = $1 and group_id = 'language'`, stu)
	e.AddStudentProgram(t, stu, "higher")
	e.Exec(t, `update app.students set group_id = 'higher' where account_id = $1`, stu)
	spa1042Old, _ := freshIDs()
	e.f.set(spa1042Old, contact, "DT1042_19:UC_RSS1BZ", created, time.Now())
	if err := e.j.OnBitrixEvent(ctx, bitrix.Event{Event: "ONCRMDYNAMICITEMUPDATE", ID: spa1042Old, EntityTypeID: 1042, TS: strconv.FormatInt(time.Now().Unix(), 10)}); err != nil {
		t.Fatal(err)
	}
	if n := allBitrixPushes(); n != 4 {
		t.Fatalf("withdrawn language SPA 1042 leaked push under higher: pushes=%d, want 4", n)
	}
}

// A move made in Bitrix24 ends the deal's signed-contract to-do, but a read older than the signature doesn't: Bitrix24
// may not know yet that the deal reached its contract stage.
func TestMoveEndsSignedContractTodo(t *testing.T) {
	e := openStages(t)
	deal, contact := freshIDs()
	e.student(t, deal, contact)
	now := time.Now()
	e.Exec(t, `insert into app.staff_todos (bitrix_user_id, entity_type_id, item_id, title, text, source, created_at)
		values (7, 2, $1, 'Bat', 'signed', $3, $2)`, deal, now.Add(-time.Hour), fmt.Sprintf("signed:test-%d", deal))
	open := func() (n int) {
		t.Helper()
		if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.staff_todos where item_id = $1 and done_at is null`, deal).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, x := range []struct {
		stage string
		moved time.Time
		want  int
	}{
		{"C5:UC_ACIQ3T", now.Add(-2 * time.Hour), 1},
		{"C5:PREPARATION", now.Add(-90 * time.Minute), 1},
		{"C5:PREPAYMENT_INVOICE", now, 0},
	} {
		e.f.set(deal, contact, x.stage, now.Add(-48*time.Hour), x.moved)
		e.event(t, "ONCRMDEALUPDATE", deal)
		if got := open(); got != x.want {
			t.Fatalf("at %s: %d open, want %d", x.stage, got, x.want)
		}
	}
}

// A deal and contact made here first have our own numbers in the app, and Bitrix24's in its events: the student still
// hears of the move.
func TestStageChangeReachesStudentsWithOurOwnNumbers(t *testing.T) {
	e := openStages(t)
	deal, contact := freshIDs()
	ownDeal, ownContact := deal+1_000_000_000, contact+1_000_000_000
	e.Exec(t, `insert into app.crm_ids (own_id, entity_type_id, bitrix_id) values ($1, 2, $2), ($3, 3, $4)`, ownDeal, deal, ownContact, contact)
	stu := e.student(t, ownDeal, ownContact)
	created := time.Now().Add(-time.Hour)
	e.f.set(deal, contact, "C5:UC_8O3XVR", created, created)
	e.event(t, "ONCRMDEALADD", deal)
	e.f.set(deal, contact, "C5:PREPARATION", created, time.Now())
	e.event(t, "ONCRMDEALUPDATE", deal)
	if n := e.pushes(t, stu); n != 1 {
		t.Fatalf("%d pushes, want 1", n)
	}
}
