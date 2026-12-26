package crm_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

type meMenu struct {
	CustomerSides []string            `json:"customerSides"`
	Menu          map[string][]string `json:"menu"`
}

// Whose menu has the KT section and the customer centre, in which workspace, and that the customer centre's tick is
// what the server goes by.
func TestWhichTeamSeesWhichPage(t *testing.T) {
	e := openDemo(t)
	reset := func() { e.Exec(t, `delete from app.org_settings where key = 'access.pages'`) }
	reset()
	t.Cleanup(reset)
	me := func(tok string) meMenu {
		t.Helper()
		return decode[meMenu](t, e.do(t, "GET", "/admin/v1/crm/me", tok, nil), 200)
	}
	has := func(tok, team, page string, want bool) {
		t.Helper()
		if m := me(tok).Menu; slices.Contains(m[team], page) != want {
			t.Errorf("%s in %s: %v, want %v (%v)", page, team, !want, want, m)
		}
	}
	customers := func(who, tok string, code int) {
		t.Helper()
		if w := e.do(t, "GET", customersPath, tok, nil); w.Code != code {
			t.Errorf("%s reads the customers: %d, want %d", who, w.Code, code)
		}
	}
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	seoul, seoulBoss := e.withUser(t, "staff", 883001, "d2kr"), e.withUser(t, "manager", 883002, "d2kr")
	desk, agent := e.withUser(t, "staff", 883003, "cc"), e.withUser(t, "staff", 883004, "kt")
	books, translator := e.withUser(t, "accountant", 883005, "acc_mn"), e.withUser(t, "staff", 883006, "docs")
	director := e.withUser(t, "manager", 883007, "mgmt")

	// An admin sees in each workspace what that team sees
	for _, c := range []struct {
		team          string
		customers, kt bool
	}{{"cc", true, false}, {"d2kr", true, false}, {"d2mn", false, false}, {"d4mn", false, false}, {"surgalt", false, false}, {"acc_mn", false, false},
		{"docs", false, false}, {"fr", false, false}, {"deposit", false, false}, {"mgmt", false, false}, {"kt", false, true}} {
		has(admin, c.team, "customers", c.customers)
		has(admin, c.team, "kt", c.kt)
	}
	has(seoulBoss, "d2kr", "customers", true)
	has(seoul, "d2kr", "customers", false)
	has(desk, "cc", "customers", true)
	has(agent, "kt", "kt", true)
	has(books, "acc_mn", "kt", false)
	has(translator, "docs", "shipping", true)
	customers("a Seoul consultant", seoul, 403)
	customers("the Seoul manager", seoulBoss, 200)
	if got := me(seoulBoss).CustomerSides; !slices.Equal(got, []string{"kr"}) {
		t.Errorf("the Seoul manager's lists: %v", got)
	}

	put := func(tok string, value any, code int) {
		t.Helper()
		if w := e.do(t, "PUT", "/admin/v1/settings/access.pages", tok, map[string]any{"value": value}); w.Code != code {
			t.Fatalf("save %v: %d %s, want %d", value, w.Code, w.Body, code)
		}
	}
	type pages = map[string]map[string]string
	put(seoulBoss, pages{}, 403)
	put(admin, pages{"customers": {"kt": "all"}}, 400) // never an outsider
	put(admin, pages{"kt": {"d2mn": "all"}}, 400)      // the server would not answer them
	put(admin, pages{"customers": {"cc": ""}}, 400)
	put(admin, pages{"payroll": {"cc": "all"}}, 400)
	put(director, pages{"customers": {"d2kr": "all", "docs": "all"}, "kt": {"acc_mn": "all"}, "shipping": {"docs": "managers"}}, 200)
	has(seoul, "d2kr", "customers", true)
	customers("a Seoul consultant with the tick", seoul, 200)
	has(translator, "docs", "customers", true)
	if got := me(translator).CustomerSides; !slices.Equal(got, []string{"mn"}) {
		t.Errorf("the translator's lists: %v", got)
	}
	has(translator, "docs", "shipping", false)
	has(books, "acc_mn", "kt", true)
	put(admin, pages{"customers": {"d2kr": ""}}, 200)
	customers("a Seoul consultant without the tick", seoul, 403)
	has(seoulBoss, "d2kr", "customers", false)
	if got := me(seoulBoss).CustomerSides; len(got) != 0 {
		t.Errorf("the Seoul manager without the tick: %v", got)
	}
	has(admin, "d2kr", "customers", false)
	customers("an admin", admin, 200)

	// A list given to the person by name wins over the table
	e.Exec(t, `update app.staff_members set cc_side = 'both' where bitrix_user_id in (883001, 883004)`)
	has(seoul, "d2kr", "customers", true)
	customers("a Seoul consultant by name", seoul, 200)
	customers("KT's agent by name", agent, 403)
}

// KT's own person sees of a student's item the number and what is needed for it, not the student's file.
func TestKTSeesOnlyTheNumberOfAStudent(t *testing.T) {
	e := openDemo(t)
	contact := e.contact(t, "test kt fields")
	id := e.addItem(t, 1042, map[string]any{"title": "test kt fields", "categoryId": 47, "contactId": contact, "stageId": "DT1042_47:NEW",
		"UF_CRM_9_KR_NUMBER": "010-1111-2222", "UF_CRM_9_1787549044": "herder", "UF_CRM_9_1788075919": "contract 7"})
	agent := e.withUser(t, "manager", 883010, "kt")
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	path := "/admin/v1/crm/record/1042/" + strconv.FormatInt(id, 10)
	rec := func(tok string) map[string]any {
		t.Helper()
		return decode[struct {
			Values map[string]any `json:"values"`
		}](t, e.do(t, "GET", path, tok, nil), 200).Values
	}
	if v := rec(admin); v["UF_CRM_9_1788075919"] != "contract 7" {
		t.Fatalf("an admin sees the item: %v", v)
	}
	v := rec(agent)
	if v["UF_CRM_9_KR_NUMBER"] != "010-1111-2222" {
		t.Errorf("KT doesn't see the number: %v", v)
	}
	for _, code := range []string{"UF_CRM_9_1787549044", "UF_CRM_9_1788075919"} {
		if x, ok := v[code]; ok {
			t.Errorf("KT sees %s: %v", code, x)
		}
	}
	portal := decode[struct {
		Fields map[string]map[string]json.RawMessage `json:"fields"`
	}](t, e.do(t, "GET", "/admin/v1/crm/portal", agent, nil), 200)
	if n := len(portal.Fields["1042"]); n == 0 || n > 20 {
		t.Errorf("KT's list of the item's fields has %d", n)
	}
	for _, u := range decode[[]struct {
		Email string `json:"email"`
	}](t, e.do(t, "GET", "/admin/v1/crm/users", agent, nil), 200) {
		if u.Email != "" {
			t.Fatalf("KT reads the staff's e-mails: %s", u.Email)
		}
	}
	if w := e.do(t, "GET", "/admin/v1/crm/records?entityTypeId=1056&categoryId=57", agent, nil); w.Code == http.StatusOK && slices.Contains(w.Body.Bytes(), byte('"')) {
		if rows := decode[struct {
			Rows []any `json:"rows"`
		}](t, w, 200).Rows; len(rows) > 0 {
			t.Errorf("KT lists the universities' season records: %d", len(rows))
		}
	}
}
