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
	e.Exec(t, `truncate app.crm_records, app.crm_reference, app.crm_sync_state, app.crm_record_changes, app.jobs`)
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

func TestOldCopyIsNotUsed(t *testing.T) {
	p := openPair(t)
	tok := p.staff(t, "admin", 1)
	id := p.deal(t)
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d", id)
	p.rename(t, id, "changed in Bitrix24")
	p.Exec(t, `update app.crm_sync_state set checked_at = now() - interval '2 hours' where entity_type_id = 2`)
	if body := p.Do(t, "GET", path, tok, nil).Body.String(); !strings.Contains(body, "changed in Bitrix24") {
		t.Fatalf("a copy two hours old was used: %.300s", body)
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
