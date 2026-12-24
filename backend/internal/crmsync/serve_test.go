package crmsync_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix/demo"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/server"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// counted is the demo portal, noting every request it gets.
type counted struct {
	mu     sync.Mutex
	portal http.RoundTripper
	asked  []string
}

func (c *counted) RoundTrip(r *http.Request) (*http.Response, error) {
	c.mu.Lock()
	c.asked = append(c.asked, r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
	c.mu.Unlock()
	return c.portal.RoundTrip(r)
}

// requests says how many reached the portal since the last call.
func (c *counted) requests() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := len(c.asked)
	c.asked = nil
	return n
}

// pair is the dashboard twice on one portal and one database: reading Bitrix24, and reading our copy.
type pair struct {
	env
	portal *counted
	live   *testutil.Env
}

func openPair(t *testing.T) pair {
	t.Helper()
	e := open(t)
	portal := &counted{portal: demo.New()}
	bx := bitrix.New(bitrix.Options{WebhookURL: demo.WebhookURL, RatePerSec: 1000, WriteEnabled: true, Transport: portal})
	d := *e.Deps
	d.Bitrix = bx
	copied := *e.Env
	copied.Deps, copied.App = &d, server.New(&d, e.Verifier)
	copied.Router = copied.App.Router
	off := d
	off.Config.CRMMirror = false
	live := *e.Env
	live.Deps, live.App = &off, server.New(&off, e.Verifier)
	live.Router = live.App.Router
	x := env{&copied, e.sync}
	e.Exec(t, `truncate app.crm_records, app.crm_stage_moves, app.crm_reference, app.crm_sync_state, app.crm_record_changes, app.jobs`)
	e.Deps.Bitrix = bx // e.sync reads the portal through it
	x.run(t)
	portal.requests()
	return pair{x, portal, &live}
}

func (p pair) staff(t *testing.T, dash string, bitrixUser int64, teams ...string) string {
	t.Helper()
	id, _ := p.SeedStaff(t, auth.RoleAdmin)
	if teams == nil {
		teams = []string{}
	}
	p.Exec(t, `update app.staff_members set dashboard_role = $2, teams = $3, bitrix_user_id = $4 where account_id = $1`, id, dash, teams, bitrixUser)
	return p.Token(t, id)
}

// sorted is a JSON answer with every list in a fixed order: records with the same time have no order of their own.
func sorted(t *testing.T, body []byte) string {
	t.Helper()
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("not JSON: %s", body)
	}
	var fix func(v any) any
	fix = func(v any) any {
		switch x := v.(type) {
		case map[string]any:
			delete(x, "syncedAt") // the card says where it came from: null from Bitrix24, a time from our copy
			for k := range x {
				x[k] = fix(x[k])
			}
		case []any:
			keys := make([]string, len(x))
			for i := range x {
				b, _ := json.Marshal(fix(x[i]))
				keys[i] = string(b)
			}
			slices.Sort(keys)
			return keys
		}
		return v
	}
	b, _ := json.Marshal(fix(v))
	return string(b)
}

func TestPagesFromTheCopyAreTheSame(t *testing.T) {
	p := openPair(t)
	admin := p.staff(t, "admin", 1)
	same := func(name, path, tok string, local bool) string {
		t.Helper()
		want := p.live.Do(t, "GET", "/admin/v1/crm"+path, tok, nil)
		p.portal.requests()
		got := p.Do(t, "GET", "/admin/v1/crm"+path, tok, nil)
		asked := p.portal.requests()
		if want.Code != 200 || got.Code != 200 {
			t.Fatalf("%s %s: %d from Bitrix24, %d from the copy: %s", name, path, want.Code, got.Code, got.Body)
		}
		if sorted(t, want.Body.Bytes()) != sorted(t, got.Body.Bytes()) {
			t.Errorf("%s %s differs\nBitrix24: %.600s\ncopy:     %.600s", name, path, want.Body, got.Body)
		}
		if local && asked != 0 {
			t.Errorf("%s %s asked Bitrix24 %d times", name, path, asked)
		}
		return got.Body.String()
	}
	p.portal.requests()
	same("admin", "/users", admin, true)
	rows := 0
	for _, tm := range crm.Teams() {
		team := tm.ID
		// Not copied: the Customer Center, and invoices (type 31, the accountants' list).
		local := !slices.ContainsFunc(tm.Scopes, func(s crm.Scope) bool {
			return (s.EntityTypeID == 2 && s.CategoryID == 1) || !slices.Contains(crm.MirrorTypes, s.EntityTypeID)
		})
		for _, q := range []string{"", "&active=0", "&text=a", "&contactColumns=BIRTHDATE,UF_CRM_1788404690"} {
			rows += strings.Count(same("admin", "/records?team="+team+q, admin, local), `"key"`)
		}
		for _, role := range []string{"manager", "staff"} {
			user := get[int64](t, p.env, `select coalesce((select (fields->>'assignedById')::bigint from app.crm_records where entity_type_id = 2
				and fields->>'stageId' not like '%:WON' order by random() limit 1), 1)`)
			tok := p.staff(t, role, user, team)
			same(role, "/records?team="+team, tok, local)
			same(role, "/mywork", tok, false)
			same(role, "/cheer?team="+team, tok, false)
		}
	}
	if rows == 0 {
		t.Fatal("no list had a row: nothing was compared")
	}
	same("admin", "/cheer", admin, false)
	same("admin", "/flow/kr/followups", admin, false)
	// Search, in each way people type: a name, an e-mail, and a phone with and without its country code.
	found := 0
	for _, q := range get[[]string](t, p.env, `select array(select v from (
		select fields->>'NAME' || '|' || (fields->'PHONE'->0->>'VALUE') || '|' || coalesce(fields->'EMAIL'->0->>'VALUE', '') as v
		from app.crm_records where entity_type_id = 3 and deleted_at is null and fields->'PHONE'->0->>'VALUE' <> '' order by md5(id::text) limit 8) x)`) {
		f := strings.Split(q, "|")
		for _, text := range append(f[1:], strings.TrimPrefix(strings.ReplaceAll(f[1], " ", ""), "+976")) {
			if text != "" {
				found += strings.Count(same("admin", "/search?q="+url.QueryEscape(text), admin, true), `"key"`)
			}
		}
		body := p.Do(t, "GET", "/admin/v1/crm/search?q="+url.QueryEscape(f[0]), admin, nil).Body.String()
		if !strings.Contains(body, f[0]) || p.portal.requests() != 0 {
			t.Errorf("searching the name %q found nobody or asked Bitrix24: %.200s", f[0], body)
		}
	}
	if found == 0 {
		t.Error("no search found anyone")
	}
	same("cc", "/search?q=bat", p.staff(t, "staff", 1, "cc"), false)
	for et, n := range map[int]int{2: 12, 1038: 3, 1042: 3, 1046: 3, 1050: 6, 1062: 2} {
		ids := get[[]int64](t, p.env, `select array(select id from app.crm_records where entity_type_id = $1 and deleted_at is null order by md5(id::text) limit $2)`, et, n)
		for _, id := range ids {
			same("admin", fmt.Sprintf("/record/%d/%d", et, id), admin, false)
		}
	}
	// A Customer Center deal isn't in the copy: the card still opens.
	var list struct {
		Items []struct{ ID int64 } `json:"items"`
	}
	if err := p.Deps.Bitrix.Call(context.Background(), "crm.item.list", map[string]any{"entityTypeId": 2, "filter": map[string]any{"categoryId": 1}}, &list); err != nil || len(list.Items) == 0 {
		t.Fatalf("no Customer Center deal: %v", err)
	}
	same("admin", fmt.Sprintf("/record/2/%d", list.Items[0].ID), admin, false)
}

// People search by part of a phone or by a full name in any order. Our copy answers both, and a consultant still finds
// only their own students.
func TestSearchByPartOfAPhoneOrName(t *testing.T) {
	p := openPair(t)
	admin := p.staff(t, "admin", 1)
	// A student whose number and full name are nobody else's, with a deal outside the Customer Center.
	var name, last, phone string
	var contactID, assigned int64
	if err := p.Pool.QueryRow(t.Context(), `select c.id, c.fields->>'NAME', c.fields->>'LAST_NAME',
			regexp_replace(c.fields->'PHONE'->0->>'VALUE', '\D', '', 'g'), (d.fields->>'assignedById')::bigint
		from app.crm_records c join app.crm_records d on d.entity_type_id = 2 and d.deleted_at is null and d.fields->>'contactId' = c.id::text
			and d.fields->>'categoryId' = '7'
		where c.entity_type_id = 3 and c.deleted_at is null and c.fields->>'NAME' <> '' and c.fields->>'LAST_NAME' <> ''
			and length(regexp_replace(c.fields->'PHONE'->0->>'VALUE', '\D', '', 'g')) >= 8
		order by c.id, d.id limit 1`).Scan(&contactID, &name, &last, &phone, &assigned); err != nil {
		t.Fatal(err)
	}
	type rows struct {
		Rows []struct {
			ContactID    int64  `json:"contactId"`
			AssignedByID *int64 `json:"assignedById"`
		} `json:"rows"`
	}
	find := func(q, tok string) (rows, bool) {
		t.Helper()
		p.portal.requests()
		rec := p.Do(t, "GET", "/admin/v1/crm/search?q="+url.QueryEscape(q), tok, nil)
		var out rows
		if err := json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != 200 || err != nil {
			t.Fatalf("%q: %d %s", q, rec.Code, rec.Body)
		}
		if n := p.portal.requests(); n != 0 {
			t.Errorf("%q asked Bitrix24 %d times", q, n)
		}
		for _, r := range out.Rows {
			if r.ContactID == contactID {
				return out, true
			}
		}
		return out, false
	}
	local := phone[len(phone)-8:]
	queries := []string{phone[len(phone)-4:], local[:5], local[:4] + " " + local[4:], "+976 " + local[:4],
		name + " " + last, last + " " + name, strings.ToUpper(last) + "  " + name, name + " " + local[4:]}
	consultant := func(bitrixUser int64) string {
		id, _ := p.SeedStaff(t, auth.RoleConsultant)
		p.Exec(t, `update app.staff_members set dashboard_role = 'staff', teams = '{d2mn}', bitrix_user_id = $2 where account_id = $1`, id, bitrixUser)
		return p.Token(t, id)
	}
	mine, other := consultant(assigned), consultant(999_999)
	for _, q := range queries {
		if out, ok := find(q, admin); !ok {
			t.Errorf("%q didn't find %s %s (%s): %+v", q, last, name, phone, out)
		}
		out, ok := find(q, mine)
		if !ok {
			t.Errorf("%q: their own consultant didn't find them", q)
		}
		for _, r := range out.Rows {
			if r.AssignedByID == nil || *r.AssignedByID != assigned {
				t.Errorf("%q shows a consultant someone else's student: %+v", q, r)
			}
		}
		if out, _ := find(q, other); len(out.Rows) != 0 {
			t.Errorf("%q: a consultant with no students found %+v", q, out)
		}
	}
	if out, ok := find(name+" zzzz", admin); ok {
		t.Errorf("a word that isn't theirs found them: %+v", out)
	}
}

// The director's overview loads lists for each consultant team. None of them may wait for Bitrix24.
func TestOverviewIsAnsweredFromTheCopy(t *testing.T) {
	p := openPair(t)
	tok := p.staff(t, "admin", 1)
	// Between the demo portal's signed deals, so the filter keeps some and drops some.
	since := get[string](t, p.env, `select to_char(percentile_disc(0.5) within group (order by (fields->>'movedTime')::timestamptz + interval '1 hour') at time zone 'utc', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
		from app.crm_records where entity_type_id = 2 and fields->>'stageId' like '%:WON'`)
	rows, signed, recent := 0, 0, 0
	for _, team := range []string{"d2mn", "d2kr", "d4mn", "surgalt"} {
		cat := slices.IndexFunc(crm.TeamByID(team).Scopes, func(s crm.Scope) bool { return s.EntityTypeID == 2 })
		won := fmt.Sprintf("C%d:WON", crm.TeamByID(team).Scopes[cat].CategoryID)
		for _, q := range []string{"&columns=UF_CRM_1788404690", "&stage=" + won, "&contactColumns=BIRTHDATE",
			"&stage=" + won + "&movedSince=" + since} {
			path := "/admin/v1/crm/records?team=" + team + q
			want := p.live.Do(t, "GET", path, tok, nil)
			p.portal.requests()
			got := p.Do(t, "GET", path, tok, nil)
			if n := p.portal.requests(); n != 0 {
				t.Errorf("%s asked Bitrix24 %d times", path, n)
			}
			if got.Code != 200 || sorted(t, want.Body.Bytes()) != sorted(t, got.Body.Bytes()) {
				t.Errorf("%s differs (%d)\nBitrix24: %.600s\ncopy:     %.600s", path, got.Code, want.Body, got.Body)
			}
			n := strings.Count(got.Body.String(), `"key"`)
			rows += n
			if strings.Contains(q, "movedSince") {
				recent += n
			} else if strings.Contains(q, "stage=") {
				signed += n
			}
		}
	}
	if rows == 0 || recent == 0 || recent >= signed {
		t.Fatalf("%d rows; movedSince kept %d of %d signed deals, want some but not all", rows, recent, signed)
	}
}

// Records asked for by id are read together, but each command gets its own, and one our copy can't answer doesn't
// send the others to Bitrix24.
func TestLookupsByIDShareOneQuery(t *testing.T) {
	p := openPair(t)
	ids := get[[]int64](t, p.env, `select array(select id from app.crm_records where entity_type_id = 2 and deleted_at is null order by id limit 4)`)
	byID := func(ids ...int64) bitrix.Cmd {
		return bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{"entityTypeId": 2, "filter": map[string]any{"@id": ids},
			"select": []string{"id", "title"}, "useOriginalUfNames": "Y"}}
	}
	res, err := p.sync.Batch(context.Background(), map[string]bitrix.Cmd{
		"a": byID(ids[1], ids[0]), "b": byID(ids[2]), "unknown": byID(ids[3], 99999999)})
	if err != nil || len(res.Errors) != 0 {
		t.Fatalf("errors %v, err %v", res.Errors, err)
	}
	if n := p.portal.requests(); n != 1 {
		t.Errorf("asked Bitrix24 %d times, want once (for the unknown deal)", n)
	}
	for k, want := range map[string][]int64{"a": ids[:2], "b": ids[2:3], "unknown": ids[3:4]} {
		var page struct {
			Items []map[string]any `json:"items"`
		}
		if err := json.Unmarshal(res.Results[k], &page); err != nil {
			t.Fatal(err)
		}
		var got []int64
		for _, x := range page.Items {
			got = append(got, int64(x["id"].(float64)))
			if k != "unknown" && len(x) != 2 {
				t.Errorf("%s: want only id and title, got %v", k, x)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: deals %v, want %v", k, got, want)
		}
	}
}

func TestOwnChangeShowsAtOnce(t *testing.T) {
	p := openPair(t)
	p.Deps.Config.BitrixDemo = true
	tok := p.staff(t, "admin", 1)
	id := p.deal(t)
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d", id)
	if w := p.Do(t, "PATCH", path, tok, map[string]any{"fields": map[string]any{"TITLE": "saved just now"}}); w.Code != 200 {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	if body := p.Do(t, "GET", path, tok, nil).Body.String(); !strings.Contains(body, `"title":"saved just now"`) {
		t.Fatalf("the card shows the old title: %.300s", body)
	}
	if w := p.Do(t, "POST", path+"/note", tok, map[string]any{"text": "a note just now"}); w.Code != 200 {
		t.Fatalf("note: %d %s", w.Code, w.Body)
	}
	if body := p.Do(t, "GET", path, tok, nil).Body.String(); !strings.Contains(body, "a note just now") {
		t.Fatal("the card doesn't show the note")
	}
	if p.portal.requests() == 0 {
		t.Fatal("nothing reached Bitrix24")
	}
}

// Our database is the main record: a copy Bitrix24 hasn't refreshed for hours still answers. What Bitrix24 changed
// meanwhile comes in when the sync catches up.
func TestOldCopyStillAnswers(t *testing.T) {
	p := openPair(t)
	tok := p.staff(t, "admin", 1)
	id := p.deal(t)
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d", id)
	p.rename(t, id, "changed in Bitrix24")
	p.Exec(t, `update app.crm_sync_state set checked_at = now() - interval '2 hours' where entity_type_id = 2`)
	w := p.Do(t, "GET", path, tok, nil)
	if w.Code != 200 || strings.Contains(w.Body.String(), "changed in Bitrix24") {
		t.Fatalf("a copy two hours old wasn't used: %d %.300s", w.Code, w.Body)
	}
}

// noScopeFor answers one method the way Bitrix24 does when the webhook may not use it.
type noScopeFor struct {
	portal http.RoundTripper
	method string
	asked  int
}

func (n *noScopeFor) RoundTrip(r *http.Request) (*http.Response, error) {
	b, _ := io.ReadAll(r.Body)
	if !strings.Contains(r.URL.Path+string(b), n.method) {
		r.Body = io.NopCloser(bytes.NewReader(b))
		return n.portal.RoundTrip(r)
	}
	n.asked++
	body := `{"result":{"result":[],"result_error":{"chat":{"error":"insufficient_scope","error_description":""}}}}`
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func TestForbiddenMethodIsAskedOnce(t *testing.T) {
	e := open(t)
	n := &noScopeFor{portal: demo.New(), method: "imopenlines.crm.chat.getLastId"}
	e.Deps.Bitrix = bitrix.New(bitrix.Options{WebhookURL: demo.WebhookURL, RatePerSec: 1000, Transport: n})
	for range 3 {
		res, err := e.sync.Batch(context.Background(), map[string]bitrix.Cmd{"chat": {Method: n.method, Params: map[string]any{"CRM_ENTITY": 1}}})
		if err != nil || res.Errors["chat"] != "insufficient_scope" {
			t.Fatalf("errors %v, err %v", res.Errors, err)
		}
	}
	if n.asked != 1 {
		t.Fatalf("asked %d times, want once", n.asked)
	}
}
