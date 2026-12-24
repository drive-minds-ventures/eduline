package crm_test

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// fakeBitrix answers the few methods these routes call. Its webhook path is /rest/1/secret/.
type fakeBitrix struct {
	deaf  atomic.Bool // answers lists without looking at who is responsible
	srv   *httptest.Server
	calls atomic.Int64
	// onList, when set, sees every crm.item.list; a text refuses it.
	onList func(q url.Values) string
}

func newFakeBitrix(t *testing.T) *fakeBitrix {
	fb := &fakeBitrix{}
	fb.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fb.calls.Add(1)
		method, ok := strings.CutPrefix(r.URL.Path, "/rest/1/secret/")
		if !ok {
			http.NotFound(w, r)
			return
		}
		method = strings.TrimSuffix(method, ".json")
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if method == "batch" {
			res, errs := map[string]any{}, map[string]any{}
			for k, c := range body["cmd"].(map[string]any) {
				m, q, _ := strings.Cut(c.(string), "?")
				vals, _ := url.ParseQuery(q)
				out, err := fb.answer(m, vals)
				if err != "" {
					errs[k] = map[string]string{"error": "ERR", "error_description": err}
					continue
				}
				res[k] = out
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"result": res, "result_error": errs}})
			return
		}
		enc, _ := bitrix.EncodeQuery(body)
		vals, _ := url.ParseQuery(enc)
		out, err := fb.answer(method, vals)
		if err != "" {
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "ERR", "error_description": err})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": out})
	}))
	t.Cleanup(fb.srv.Close)
	return fb
}

func (fb *fakeBitrix) answer(method string, q url.Values) (any, string) {
	if fb.deaf.Load() {
		q.Del("filter[assignedById]")
	}
	if fb.onList != nil && method == "crm.item.list" {
		if refusal := fb.onList(q); refusal != "" {
			return nil, refusal
		}
	}
	switch method {
	case "crm.status.list":
		switch q.Get("filter[ENTITY_ID]") {
		case "DEAL_STAGE_1": // Customer center: renamed live, sorted out of order
			return []map[string]any{
				{"STATUS_ID": "C1:PREPARATION", "NAME": "Шинэ чат", "SORT": "20", "COLOR": "#0070bf", "SEMANTICS": ""},
				{"STATUS_ID": "C1:NEW", "NAME": "Шинэ дуудлага (live)", "SORT": "10", "COLOR": "", "SEMANTICS": ""},
				{"STATUS_ID": "C1:WON", "NAME": "Амжилттай", "SORT": "30", "SEMANTICS": "S"},
			}, ""
		}
		return []any{}, ""
	case "crm.item.fields":
		if q.Get("entityTypeId") == "2" {
			return map[string]any{"fields": map[string]any{
				"ufCrm_1791774372": map[string]any{"upperName": "UF_CRM_1791774372", "type": "iblock_element", "title": "UF_CRM_1791774372",
					"formLabel": "Сургалтын анги", "isMultiple": false, "isRequired": true, "isReadOnly": false, "settings": map[string]any{"IBLOCK_ID": "67"}},
				"ufCrmNew": map[string]any{"upperName": "UF_CRM_NEW", "type": "enumeration", "title": "Шинэ талбар",
					"items": []map[string]any{{"ID": "11", "VALUE": "Тийм"}}, "settings": []any{}},
				"title": map[string]any{"type": "string", "title": "Нэр"},
			}}, ""
		}
		return nil, "no fields here"
	case "user.get":
		start, _ := strconv.Atoi(q.Get("start"))
		if q.Get("FILTER[USER_TYPE]") != "employee" || q.Get("FILTER[ACTIVE]") != "Y" {
			return nil, "no filter"
		}
		var page []map[string]any
		for i := start; i < min(start+50, 60); i++ {
			page = append(page, map[string]any{"ID": strconv.Itoa(i + 1), "NAME": "User", "LAST_NAME": strconv.Itoa(i + 1), "EMAIL": "U" + strconv.Itoa(i+1) + "@Eduline.mn", "ACTIVE": true})
		}
		return page, ""
	case "lists.element.get":
		if q.Get("IBLOCK_ID") != "67" {
			return []any{}, ""
		}
		return []map[string]any{{"ID": "3", "NAME": "Өглөө"}, {"ID": "1", "NAME": "Бусад"}, {"ID": "2", "NAME": "Анги А"}}, ""
	case "crm.item.list", "crm.item.get", "crm.contact.list", "crm.contact.get", "crm.duplicate.findbycomm", "tasks.task.list",
		"crm.timeline.comment.list", "imopenlines.crm.chat.getLastId", "crm.documentgenerator.document.list":
		return answerRecords(method, q)
	case "server.time":
		return "2026-12-08T10:00:00+08:00", ""
	}
	return nil, "unknown method " + method
}

type env struct {
	*testutil.Env
	fb *fakeBitrix
}

func open(t *testing.T) env {
	fb := newFakeBitrix(t)
	e := testutil.Open(t, func(c *config.Config) {
		c.BitrixWebhookURL = fb.srv.URL + "/rest/1/secret/"
		c.BitrixPortalURL = "https://eduline.bitrix24.com"
		c.BitrixAppToken = "app-token"
	})
	return env{e, fb}
}

// staff seeds a staff member with an app role, a dashboard role and teams, and returns a token.
func (e env) staff(t *testing.T, app auth.StaffRole, dash string, teams ...string) (id, email, tok string) {
	id, email = e.SeedStaff(t, app)
	if teams == nil {
		teams = []string{}
	}
	e.Exec(t, `update app.staff_members set dashboard_role = $2, teams = $3 where account_id = $1`, id, dash, teams)
	return id, email, e.Token(t, id)
}

func (e env) do(t *testing.T, method, path, tok string, body any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.Router.ServeHTTP(rec, req)
	return rec
}

func compact(raw json.RawMessage) string {
	var b bytes.Buffer
	_ = json.Compact(&b, raw)
	return b.String()
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, want int) T {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status %d, want %d: %s", rec.Code, want, rec.Body.String())
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode: %v: %s", err, rec.Body.String())
	}
	return v
}

type meOut struct {
	Persona crm.Persona `json:"persona"`
	Actual  struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	} `json:"actual"`
	Bitrix struct {
		Connected bool `json:"connected"`
	} `json:"bitrix"`
	Teams []struct {
		ID string `json:"id"`
	} `json:"teams"`
	Config struct {
		PortalURL string `json:"portalUrl"`
	} `json:"config"`
}

func TestMeAndViewAs(t *testing.T) {
	e := open(t)
	_, email, tok := e.staff(t, auth.RoleConsultant, "staff", "d2mn", "nope")
	me := decode[meOut](t, e.do(t, "GET", "/admin/v1/crm/me", tok, nil), 200)
	if me.Persona.Email != email || me.Persona.Role != crm.RoleStaff || len(me.Teams) != 1 || me.Teams[0].ID != "d2mn" ||
		me.Persona.ViewAs != nil || me.Bitrix.Connected || me.Config.PortalURL != "https://eduline.bitrix24.com" {
		t.Fatalf("me: %+v", me)
	}

	// An admin with no teams sees every team, and can look at the dashboard as someone else.
	_, _, admin := e.staff(t, auth.RoleAdmin, "staff")
	me = decode[meOut](t, e.do(t, "GET", "/admin/v1/crm/me", admin, nil), 200)
	if me.Persona.Role != crm.RoleAdmin || me.Actual.Role != "admin" || len(me.Teams) != len(crm.Teams()) {
		t.Fatalf("admin me: %+v", me)
	}
	rec := e.do(t, "POST", "/admin/v1/crm/admin/view-as", admin, map[string]any{"teams": []string{"kt", "zzz"}, "role": "manager", "bitrixUserId": 7, "label": "KT manager"})
	decode[map[string]bool](t, rec, 200)
	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == crm.ViewAsCookie {
			cookie = c
		}
	}
	if cookie == nil || !cookie.HttpOnly || cookie.MaxAge != 8*3600 {
		t.Fatalf("view-as cookie: %+v", cookie)
	}
	me = decode[meOut](t, e.do(t, "GET", "/admin/v1/crm/me", admin, nil, cookie), 200)
	if me.Persona.Role != crm.RoleManager || len(me.Persona.Teams) != 1 || me.Persona.Teams[0] != "kt" || me.Persona.ViewAs == nil ||
		me.Persona.ViewAs.Label != "KT manager" || *me.Persona.BitrixUserID != 7 || me.Actual.Role != "admin" {
		t.Fatalf("viewing as: %+v", me)
	}
	// Still an admin underneath: the admin tools stay open while viewing as a manager.
	if rec := e.do(t, "GET", "/admin/v1/crm/admin/health", admin, nil, cookie); rec.Code != 200 {
		t.Fatalf("health while viewing as: %d", rec.Code)
	}
	if rec := e.do(t, "POST", "/admin/v1/crm/admin/view-as", admin, map[string]any{"role": "boss"}); rec.Code != 400 {
		t.Fatalf("bad role: %d", rec.Code)
	}

	// Anyone else's view-as cookie is ignored, and the admin tools are closed to them.
	me = decode[meOut](t, e.do(t, "GET", "/admin/v1/crm/me", tok, nil, cookie), 200)
	if me.Persona.Role != crm.RoleStaff || me.Persona.ViewAs != nil {
		t.Fatalf("non-admin cookie honoured: %+v", me)
	}
	if rec := e.do(t, "POST", "/admin/v1/crm/admin/view-as", tok, map[string]any{"role": "admin"}); rec.Code != 403 {
		t.Fatalf("consultant view-as: %d", rec.Code)
	}
	// A dashboard admin is an admin here even if their app role isn't.
	_, _, dashAdmin := e.staff(t, auth.RoleConsultant, "admin")
	if rec := e.do(t, "GET", "/admin/v1/crm/admin/health", dashAdmin, nil); rec.Code != 200 {
		t.Fatalf("dashboard admin health: %d", rec.Code)
	}
}

type portalOut struct {
	Live      bool     `json:"live"`
	Warnings  []string `json:"warnings"`
	Pipelines []struct {
		EntityTypeID int         `json:"entityTypeId"`
		CategoryID   int         `json:"categoryId"`
		Stages       []crm.Stage `json:"stages"`
	} `json:"pipelines"`
	Fields map[string]map[string]crm.FieldDef `json:"fields"`
}

func TestPortalIsRefreshedLive(t *testing.T) {
	e := open(t)
	_, _, tok := e.staff(t, auth.RoleConsultant, "staff", "cc")
	p := decode[portalOut](t, e.do(t, "GET", "/admin/v1/crm/portal", tok, nil), 200)
	if !p.Live || len(p.Warnings) != 0 {
		t.Fatalf("live %v, warnings %v", p.Live, p.Warnings)
	}
	for _, pipe := range p.Pipelines {
		if pipe.EntityTypeID == 2 && pipe.CategoryID == 1 {
			if len(pipe.Stages) != 3 || pipe.Stages[0].ID != "C1:NEW" || pipe.Stages[0].Name != "Шинэ дуудлага (live)" ||
				pipe.Stages[0].Color != nil || pipe.Stages[2].Semantics != "success" {
				t.Fatalf("live stages: %+v", pipe.Stages)
			}
		}
	}
	f := p.Fields["2"]["UF_CRM_1791774372"]
	if f.Label != "Сургалтын анги" || !f.Mandatory || f.IblockID != 67 || f.Type != "iblock_element" || f.Readonly == nil {
		t.Fatalf("merged field: %+v", f)
	}
	if n := p.Fields["2"]["UF_CRM_NEW"]; n.Label != "Шинэ талбар" || len(n.Items) != 1 || n.Items[0].ID != "11" {
		t.Fatalf("new field: %+v", n)
	}
	if _, ok := p.Fields["2"]["title"]; ok {
		t.Fatal("system fields must not be merged")
	}

	// Admins see the warnings (other types answered "no fields"); everyone else gets none.
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	before := e.fb.calls.Load()
	r := decode[map[string]any](t, e.do(t, "POST", "/admin/v1/crm/admin/refresh-portal", admin, nil), 200)
	if e.fb.calls.Load() == before || r["live"] != true {
		t.Fatalf("refresh: %v", r)
	}
	if w := r["warnings"].([]any); len(w) == 0 || !strings.Contains(w[0].(string), "No live") {
		t.Fatalf("admin warnings: %v", w)
	}
	before = e.fb.calls.Load()
	p = decode[portalOut](t, e.do(t, "GET", "/admin/v1/crm/portal", tok, nil), 200)
	if len(p.Warnings) != 0 || e.fb.calls.Load() != before {
		t.Fatalf("cached portal: warnings %v, calls %d", p.Warnings, e.fb.calls.Load()-before)
	}
}

func TestUsersAndListOptions(t *testing.T) {
	e := open(t)
	_, _, tok := e.staff(t, auth.RoleViewer, "staff", "cc")
	users := decode[[]crm.User](t, e.do(t, "GET", "/admin/v1/crm/users", tok, nil), 200)
	if len(users) != 60 || users[0].Name != "User 1" || users[0].Email != "u1@eduline.mn" || !users[0].Active {
		t.Fatalf("users: %d %+v", len(users), users[0])
	}
	opts := decode[[]crm.Option](t, e.do(t, "GET", "/admin/v1/crm/list-options/67", tok, nil), 200)
	if len(opts) != 3 || opts[0].Value != "Анги А" || opts[1].Value != "Бусад" || opts[2].ID != "3" {
		t.Fatalf("options: %+v", opts)
	}
	if rec := e.do(t, "GET", "/admin/v1/crm/list-options/abc", tok, nil); rec.Code != 400 {
		t.Fatalf("bad iblock: %d", rec.Code)
	}
}

type viewOut struct {
	ID       int64           `json:"id"`
	Owner    string          `json:"owner_email"`
	Team     string          `json:"team"`
	Name     string          `json:"name"`
	Config   json.RawMessage `json:"config"`
	Shared   bool            `json:"shared"`
	Audience []string        `json:"audience"`
	FromTeam *string         `json:"fromTeam"`
	Mine     bool            `json:"mine"`
	CanEdit  bool            `json:"canEdit"`
}

func TestSavedViews(t *testing.T) {
	e := open(t)
	team := "d4mn"
	// Rows stay between runs (testutil never cleans up); only this test writes views for these teams.
	e.Exec(t, `delete from app.crm_views where team in ('d4mn', 'cc') or 'd4mn' = any(audience)`)
	_, alice, aliceTok := e.staff(t, auth.RoleConsultant, "staff", team)
	_, _, bobTok := e.staff(t, auth.RoleConsultant, "staff", team)
	_, _, bossTok := e.staff(t, auth.RoleConsultant, "manager", team)
	_, _, ccTok := e.staff(t, auth.RoleConsultant, "staff", "cc")
	_, _, viewerTok := e.staff(t, auth.RoleViewer, "manager", team)

	// A consultant can't share: the view stays personal.
	r := decode[map[string]any](t, e.do(t, "POST", "/admin/v1/crm/views", aliceTok,
		map[string]any{"team": team, "name": "  Миний жагсаалт  ", "config": map[string]any{"cols": []string{"a"}}, "shared": true}), 200)
	mineID := int64(r["id"].(float64))
	if rec := e.do(t, "POST", "/admin/v1/crm/views", aliceTok, map[string]any{"team": team, "name": " "}); rec.Code != 400 {
		t.Fatalf("empty name: %d", rec.Code)
	}
	if rec := e.do(t, "POST", "/admin/v1/crm/views", aliceTok, map[string]any{"team": team, "name": "big", "config": strings.Repeat("x", 20001)}); rec.Code != 400 {
		t.Fatalf("big config: %d", rec.Code)
	}
	// Viewers only read, as everywhere under /admin/v1.
	if rec := e.do(t, "POST", "/admin/v1/crm/views", viewerTok, map[string]any{"team": team, "name": "v"}); rec.Code != 403 {
		t.Fatalf("viewer save: %d", rec.Code)
	}

	// The manager shares one with the team and with cc (unknown and own team ids are dropped).
	r = decode[map[string]any](t, e.do(t, "POST", "/admin/v1/crm/views", bossTok,
		map[string]any{"team": team, "name": "Багийн", "shared": true, "audience": []string{"cc", team, "zzz", "cc"}}), 200)
	sharedID := int64(r["id"].(float64))

	views := decode[[]viewOut](t, e.do(t, "GET", "/admin/v1/crm/views?team="+team, aliceTok, nil), 200)
	if len(views) != 2 || views[0].ID != sharedID || !views[0].Shared || views[0].CanEdit || views[0].Mine ||
		views[1].ID != mineID || views[1].Shared || !views[1].Mine || !views[1].CanEdit || views[1].Name != "Миний жагсаалт" ||
		views[1].Owner != alice || views[1].FromTeam != nil || compact(views[1].Config) != `{"cols":["a"]}` {
		t.Fatalf("alice's views: %+v", views)
	}
	if views[0].Audience[0] != "cc" || len(views[0].Audience) != 1 {
		t.Fatalf("audience: %v", views[0].Audience)
	}
	views = decode[[]viewOut](t, e.do(t, "GET", "/admin/v1/crm/views?team="+team, bobTok, nil), 200)
	if len(views) != 1 || views[0].ID != sharedID {
		t.Fatalf("bob sees someone's personal view: %+v", views)
	}
	views = decode[[]viewOut](t, e.do(t, "GET", "/admin/v1/crm/views?team=cc", ccTok, nil), 200)
	if len(views) != 1 || views[0].ID != sharedID || views[0].FromTeam == nil || *views[0].FromTeam != team {
		t.Fatalf("cc's views: %+v", views)
	}
	views = decode[[]viewOut](t, e.do(t, "GET", "/admin/v1/crm/views?team=", aliceTok, nil), 200)
	if len(views) != 1 || views[0].ID != mineID {
		t.Fatalf("all of mine: %+v", views)
	}

	// Only the owner, the team's manager or an admin may change a view.
	path := "/admin/v1/crm/views/" + strconv.FormatInt(mineID, 10)
	if rec := e.do(t, "PATCH", path, bobTok, map[string]any{"name": "x"}); rec.Code != 403 {
		t.Fatalf("bob patch: %d", rec.Code)
	}
	if rec := e.do(t, "PATCH", path, bossTok, map[string]any{"name": "x"}); rec.Code != 403 {
		t.Fatalf("manager patch of a personal view: %d", rec.Code)
	}
	decode[map[string]bool](t, e.do(t, "PATCH", path, aliceTok, map[string]any{"name": "Шинэ нэр", "shared": true}), 200)
	sharedPath := "/admin/v1/crm/views/" + strconv.FormatInt(sharedID, 10)
	decode[map[string]bool](t, e.do(t, "PATCH", sharedPath, bossTok, map[string]any{"config": map[string]any{"v": 2}}), 200)
	views = decode[[]viewOut](t, e.do(t, "GET", "/admin/v1/crm/views?team="+team, aliceTok, nil), 200)
	if views[1].Name != "Шинэ нэр" || views[1].Shared || compact(views[0].Config) != `{"v":2}` || len(views[0].Audience) != 1 {
		t.Fatalf("after patch: %+v", views)
	}
	if rec := e.do(t, "DELETE", sharedPath, aliceTok, nil); rec.Code != 403 {
		t.Fatalf("alice delete shared: %d", rec.Code)
	}
	decode[map[string]bool](t, e.do(t, "DELETE", sharedPath, bossTok, nil), 200)
	if rec := e.do(t, "DELETE", sharedPath, bossTok, nil); rec.Code != 403 {
		t.Fatalf("delete twice: %d", rec.Code)
	}
}

type logOut struct {
	ID           int64   `json:"id"`
	At           string  `json:"at"`
	ActorEmail   string  `json:"actor_email"`
	ViewAs       *string `json:"view_as"`
	Action       string  `json:"action"`
	EntityTypeID *int    `json:"entity_type_id"`
	ItemID       *int64  `json:"item_id"`
	Title        *string `json:"title"`
	Changes      []crm.Change
	OK           int `json:"ok"`
}

func TestLog(t *testing.T) {
	e := open(t)
	aliceID, alice, aliceTok := e.staff(t, auth.RoleConsultant, "staff", "d2kr")
	otherID, _, _ := e.staff(t, auth.RoleConsultant, "staff", "kt")
	_, _, bossTok := e.staff(t, auth.RoleConsultant, "manager", "d2kr")
	_, _, adminTok := e.staff(t, auth.RoleAdmin, "admin")
	ctx := t.Context()
	item := 900000000 + rand.Int64N(1e9) // a fresh record id per run: rows stay between runs
	no := false
	if err := audit.Log(ctx, e.Pool, aliceID, "record.update", crm.RecordTarget(1050, item), crm.LogData{
		Title: "test Claude", Changes: []crm.Change{{Code: "UF_X", Label: "X", Before: nil, After: "1"}}, Via: "person", ViewAs: "KT"}); err != nil {
		t.Fatal(err)
	}
	if err := audit.Log(ctx, e.Pool, otherID, "record.stage", crm.RecordTarget(1050, item), crm.LogData{OK: &no, Error: "boom"}); err != nil {
		t.Fatal(err)
	}

	// Bitrix24 has no such record: only an admin still gets its history, not even the person who changed it.
	history := "/admin/v1/crm/log?entityTypeId=1050&itemId=" + strconv.FormatInt(item, 10)
	for who, tok := range map[string]string{"consultant": aliceTok, "manager": bossTok} {
		if rec := e.do(t, "GET", history, tok, nil); rec.Code == 200 {
			t.Fatalf("a %s reads the history of a record nobody can open: %s", who, rec.Body)
		}
	}
	rows := decode[[]logOut](t, e.do(t, "GET", history, adminTok, nil), 200)
	if len(rows) != 2 || rows[1].Action != "record.update" || *rows[1].EntityTypeID != 1050 || *rows[1].ItemID != item ||
		*rows[1].Title != "test Claude" || *rows[1].ViewAs != "KT" || len(rows[1].Changes) != 1 || rows[1].OK != 1 ||
		rows[0].OK != 0 || rows[0].Changes == nil || len(rows[1].At) != 19 {
		t.Fatalf("record log: %+v", rows)
	}
	if rec := e.do(t, "GET", "/admin/v1/crm/log", aliceTok, nil); rec.Code != 403 {
		t.Fatalf("consultant full log: %d", rec.Code)
	}
	// The d2kr manager sees alice's action but not the KT consultant's.
	rows = decode[[]logOut](t, e.do(t, "GET", "/admin/v1/crm/log", bossTok, nil), 200)
	for _, r := range rows {
		if r.ItemID != nil && *r.ItemID == item && r.ActorEmail != alice {
			t.Fatalf("manager sees another team's action: %+v", r)
		}
	}
	rows = decode[[]logOut](t, e.do(t, "GET", "/admin/v1/crm/log?actor="+url.QueryEscape(strings.ToUpper(alice)), adminTok, nil), 200)
	if len(rows) != 1 || rows[0].ActorEmail != alice {
		t.Fatalf("admin by actor: %+v", rows)
	}
	rows = decode[[]logOut](t, e.do(t, "GET", "/admin/v1/crm/log?actor=nobody@x.mn", adminTok, nil), 200)
	if len(rows) != 0 {
		t.Fatalf("unknown actor: %+v", rows)
	}
}

func TestHealth(t *testing.T) {
	e := open(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	out := decode[struct {
		Checks []struct {
			ID     string `json:"id"`
			OK     *bool  `json:"ok"`
			Detail string `json:"detail"`
		} `json:"checks"`
	}](t, e.do(t, "GET", "/admin/v1/crm/admin/health", admin, nil), 200)
	got := map[string]string{}
	for _, c := range out.Checks {
		ok := "nil"
		if c.OK != nil {
			ok = strconv.FormatBool(*c.OK)
		}
		got[c.ID] = ok
		if strings.Contains(c.Detail, "secret") {
			t.Fatalf("health leaks the webhook: %q", c.Detail)
		}
	}
	if got["webhook"] != "true" || got["bitrix"] != "true" || got["db"] != "true" || got["oauth"] != "false" || got["writes"] != "false" {
		t.Fatalf("checks: %v", got)
	}
}
