package crmsync_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix/demo"
	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/crmsync"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type env struct {
	*testutil.Env
	sync *crmsync.Sync
}

// newPortal is a client of a made-up portal. It retries at once: when the portal is "down", a test would only sit
// through the real waits (internal/bitrix/retry_test.go checks those).
func newPortal(tr http.RoundTripper, more ...func(*bitrix.Options)) *bitrix.Client {
	o := bitrix.Options{WebhookURL: demo.WebhookURL, RatePerSec: 1000, RetryWait: time.Millisecond, WriteEnabled: true, Transport: tr}
	for _, f := range more {
		f(&o)
	}
	return bitrix.New(o)
}

// open runs the API on the demo portal with an empty copy, and imports it.
func open(t *testing.T) env {
	t.Helper()
	e := testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMMirror, c.BitrixAppToken = true, "app-token" })
	e.Exec(t, `truncate app.crm_records, app.crm_stage_moves, app.crm_reference, app.crm_sync_state, app.crm_record_changes, app.jobs`)
	x := env{e, crmsync.New(e.Deps)}
	x.run(t)
	return x
}

func (e env) run(t *testing.T) {
	t.Helper()
	done, err := e.sync.Run(context.Background(), time.Minute)
	if err != nil || !done {
		t.Fatalf("run: done %v, err %v", done, err)
	}
}

// nightly makes the next run compare everything.
func (e env) nightly(t *testing.T) {
	t.Helper()
	e.Exec(t, `update app.crm_sync_state set full_at = now() - interval '2 days'`)
	e.run(t)
}

func (e env) call(t *testing.T, method string, params map[string]any) {
	t.Helper()
	if err := e.Deps.Bitrix.Call(context.Background(), method, params, nil); err != nil {
		t.Fatal(err)
	}
}

func get[T any](t *testing.T, e env, sql string, args ...any) T {
	t.Helper()
	var v T
	if err := e.Pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return v
}

const title = `select fields->>'title' from app.crm_records where entity_type_id = 2 and id = $1`

func (e env) deal(t *testing.T) int64 {
	return get[int64](t, e, `select min(id) from app.crm_records where entity_type_id = 2`)
}

func (e env) rename(t *testing.T, id int64, to string) {
	e.call(t, "crm.item.update", map[string]any{"entityTypeId": 2, "id": id, "fields": map[string]any{"title": to}})
}

// webhook posts an event the way Bitrix24 does, then runs the jobs that are due.
func (e env) webhook(t *testing.T, event string, id int64, et int) {
	t.Helper()
	f := url.Values{"event": {event}, "auth[application_token]": {"app-token"}, "data[FIELDS][ID]": {strconv.FormatInt(id, 10)},
		"data[FIELDS][ENTITY_TYPE_ID]": {strconv.Itoa(et)}}
	req := httptest.NewRequest("POST", "/webhooks/bitrix", strings.NewReader(f.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	e.Router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("webhook: %d %s", rec.Code, rec.Body)
	}
	for {
		e.Exec(t, `update app.jobs set run_at = now() where kind in ('crm.sync.pending', 'crm.sync.comment') and done_at is null`)
		worked, err := e.Deps.Jobs.RunOnce(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if !worked {
			return
		}
	}
}

func TestImport(t *testing.T) {
	e := open(t)
	for et, want := range map[int]int{2: 293, 3: 287, 1038: 72, 1042: 225, 1046: 93, 1050: 141, 1062: 8, 1080: 10} {
		if got := get[int](t, e, `select count(*) from app.crm_records where entity_type_id = $1`, et); got != want {
			t.Errorf("type %d: %d records, want %d", et, got, want)
		}
	}
	if n := get[int](t, e, `select count(*) from app.crm_records where entity_type_id = 2 and fields->>'categoryId' = '1'`); n != 0 {
		t.Errorf("%d Customer Center deals copied", n)
	}
	if n := get[int](t, e, `select count(*) from app.crm_records r where entity_type_id <> 3 and coalesce(fields->>'contactId', '0') <> '0'
		and not exists (select 1 from app.crm_records c where c.entity_type_id = 3 and c.id = (r.fields->>'contactId')::bigint)`); n != 0 {
		t.Errorf("%d records without their contact", n)
	}
	if n := get[int](t, e, `select count(*) from app.crm_records where fields ?| array['UF_CRM_1779882720', 'UF_CRM_1779882735']`); n != 0 {
		t.Errorf("%d contacts kept a passport or registration number", n)
	}
	for _, prefix := range []string{"stages:", "fields:", "list:", "users"} {
		if n := get[int](t, e, `select count(*) from app.crm_reference where starts_with(key, $1)`, prefix); n == 0 {
			t.Errorf("no reference rows for %s", prefix)
		}
	}
	e.nightly(t)
	if n := get[int](t, e, `select sum(differences)::int from app.crm_sync_state`); n != 0 {
		t.Errorf("a second comparison found %d differences, want none", n)
	}
}

func TestImportContinuesWhereItStopped(t *testing.T) {
	e := open(t)
	e.Exec(t, `truncate app.crm_records, app.crm_stage_moves, app.crm_sync_state`)
	ctx := context.Background()
	if done, err := e.sync.Run(ctx, 0); err != nil || done {
		t.Fatalf("out of time: done %v, err %v; want to go on later", done, err)
	}
	e.run(t)
	if n := get[int](t, e, `select count(*) from app.crm_records where entity_type_id = 2`); n != 293 {
		t.Fatalf("%d deals after going on, want 293", n)
	}
}

func TestEvents(t *testing.T) {
	e := open(t)
	id := e.deal(t)

	e.rename(t, id, "from an event")
	e.webhook(t, "ONCRMDEALUPDATE", id, 0)
	if got := get[string](t, e, title, id); got != "from an event" {
		t.Fatalf("after the event the copy says %q", got)
	}
	if n := get[int](t, e, `select count(*) from app.crm_record_changes where pending`); n != 0 {
		t.Fatalf("%d records still waiting", n)
	}

	e.call(t, "crm.timeline.comment.add", map[string]any{"fields": map[string]any{"ENTITY_ID": id, "ENTITY_TYPE": "deal", "COMMENT": "a note"}})
	var list []struct{ ID string }
	if err := e.Deps.Bitrix.Call(context.Background(), "crm.timeline.comment.list",
		map[string]any{"filter": map[string]any{"ENTITY_ID": id, "ENTITY_TYPE": "deal"}}, &list); err != nil {
		t.Fatal(err)
	}
	comment, _ := strconv.ParseInt(list[0].ID, 10, 64)
	e.webhook(t, "ONCRMTIMELINECOMMENTADD", comment, 0)
	if got := get[string](t, e, `select comments->0->>'COMMENT' from app.crm_records where entity_type_id = 2 and id = $1`, id); got != "a note" {
		t.Fatalf("newest comment %q", got)
	}

	e.call(t, "crm.item.delete", map[string]any{"entityTypeId": 2, "id": id})
	e.webhook(t, "ONCRMDEALDELETE", id, 0)
	if !get[bool](t, e, `select deleted_at is not null from app.crm_records where entity_type_id = 2 and id = $1`, id) {
		t.Fatal("a deleted deal still looks live")
	}
}

func TestLostEvents(t *testing.T) {
	e := open(t)
	id := e.deal(t)
	contact := get[int64](t, e, `select min(id) from app.crm_records where entity_type_id = 3`)
	e.rename(t, id, "no event came")
	e.call(t, "crm.contact.update", map[string]any{"id": contact, "fields": map[string]any{"NAME": "Renamed"}})
	e.run(t) // the 15-minute check
	if got := get[string](t, e, title, id); got != "no event came" {
		t.Fatalf("the copy says %q", got)
	}
	if got := get[string](t, e, `select fields->>'NAME' from app.crm_records where entity_type_id = 3 and id = $1`, contact); got != "Renamed" {
		t.Fatalf("the contact is %q", got)
	}

	e.call(t, "crm.item.delete", map[string]any{"entityTypeId": 2, "id": id})
	e.nightly(t) // only comparing everything finds a deletion
	if !get[bool](t, e, `select deleted_at is not null from app.crm_records where entity_type_id = 2 and id = $1`, id) {
		t.Fatal("a deleted deal still looks live")
	}
	if n := get[int](t, e, `select differences from app.crm_sync_state where entity_type_id = 2`); n != 1 {
		t.Fatalf("%d differences, want 1", n)
	}
}

func TestCustomerCenterIsLeftOut(t *testing.T) {
	e := open(t)
	ctx := context.Background()
	var person int64
	if err := e.Deps.Bitrix.Call(ctx, "crm.contact.add", map[string]any{"fields": map[string]any{"NAME": "Caller"}}, &person); err != nil {
		t.Fatal(err)
	}
	var added struct{ Item struct{ ID int64 } }
	if err := e.Deps.Bitrix.Call(ctx, "crm.item.add", map[string]any{"entityTypeId": 2, "fields": map[string]any{
		"title": "a call", "categoryId": 1, "stageId": "C1:NEW", "contactId": person}}, &added); err != nil {
		t.Fatal(err)
	}
	id := added.Item.ID
	copies := func(when string, want int) {
		t.Helper()
		if n := get[int](t, e, `select count(*) from app.crm_records where deleted_at is null and (entity_type_id, id) in ((2, $1), (3, $2))`, id, person); n != want {
			t.Fatalf("%s: %d of the deal and its contact copied, want %d", when, n, want)
		}
	}
	e.webhook(t, "ONCRMDEALADD", id, 0)
	e.webhook(t, "ONCRMCONTACTADD", person, 0)
	copies("after the events", 0)
	e.run(t)
	copies("after the 15-minute check", 0)
	e.nightly(t)
	copies("after the nightly comparison", 0)

	move := func(category int, stage string) {
		e.call(t, "crm.item.update", map[string]any{"entityTypeId": 2, "id": id, "fields": map[string]any{"categoryId": category, "stageId": stage}})
		e.webhook(t, "ONCRMDEALUPDATE", id, 0)
	}
	move(3, "C3:NEW")
	copies("moved to another pipeline", 2)
	move(1, "C1:NEW")
	copies("moved back", 1) // the contact stays: harmless, and the next move needs it
}

func TestOlderCopyNeverWins(t *testing.T) {
	e := open(t)
	id := e.deal(t)
	e.Exec(t, `update app.crm_records set updated_at = now() + interval '1 day', fields = '{"title":"newer"}' where entity_type_id = 2 and id = $1`, id)
	e.webhook(t, "ONCRMDEALUPDATE", id, 0)
	if got := get[string](t, e, title, id); got != "newer" {
		t.Fatalf("an older read replaced it: %q", got)
	}
}

func TestEmptyCRMIsNotAMassDeletion(t *testing.T) {
	e := open(t)
	e.Exec(t, `insert into app.crm_records (entity_type_id, id, fields, updated_at) select 2, 900000 + n, '{}', now() from generate_series(1, 200) n`)
	e.Exec(t, `update app.crm_sync_state set full_at = now() - interval '2 days'`)
	if _, err := e.sync.Run(context.Background(), time.Minute); err == nil {
		t.Fatal("200 of 1,163 deals vanished and nothing was said")
	}
	if n := get[int](t, e, `select count(*) from app.crm_records where deleted_at is not null`); n != 0 {
		t.Fatalf("%d records marked deleted", n)
	}

	staff, _ := e.SeedStaff(t, auth.RoleAdmin)
	e.Exec(t, `update app.staff_members set dashboard_role = 'admin' where account_id = $1`, staff)
	body := e.Do(t, "GET", "/admin/v1/crm/admin/health", e.Token(t, staff), nil).Body.String()
	if !strings.Contains(body, `"id":"mirror","ok":false`) || !strings.Contains(body, "missing from Bitrix24") {
		t.Fatalf("health doesn't show it: %s", body)
	}
}

func TestScheduledOnce(t *testing.T) {
	e := open(t)
	for range 2 {
		crmsync.New(e.Deps).RegisterJobs(e.Deps.Jobs)
	}
	if n := get[int](t, e, `select count(*) from app.jobs where kind = 'crm.sync'`); n != 1 {
		t.Fatalf("%d runs scheduled, want 1", n)
	}
	if _, err := e.Deps.Jobs.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	wait := get[float64](t, e, `select extract(epoch from run_at - now())::float8 from app.jobs where kind = 'crm.sync' and done_at is null`)
	if wait < 800 || wait > 900 {
		t.Fatalf("the next run is in %.0f s, want 15 minutes", wait)
	}
}
