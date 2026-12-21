package guardians_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/guardians"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func TestStaffEditGuardian(t *testing.T) {
	env := testutil.Open(t)
	staffID, _ := env.SeedStaff(t, auth.RoleConsultant)
	staff := env.Token(t, staffID)
	studentID, _ := env.SeedStudent(t, "Сарнай", "Edit")
	student := env.Token(t, studentID)

	link := func(phone string) string {
		t.Helper()
		rec := env.Do(t, "POST", "/v1/me/guardians", student, map[string]any{"relation": "mother", "fullName": "Ээж", "phone": phone})
		if rec.Code != http.StatusCreated {
			t.Fatalf("invite: %d %s", rec.Code, rec.Body)
		}
		return decode[guardians.Invite](t, rec.Body.Bytes()).ID
	}
	id, other := link("99001101"), link("99001102")
	_ = other

	rec := env.Do(t, "PATCH", "/admin/v1/guardians/"+id, staff, map[string]any{
		"fullName": " Бат Оюун ", "relation": "father", "phone": "8800 1122", "email": "OYUN@example.com"})
	if rec.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body)
	}
	got := decode[guardians.AdminLink](t, rec.Body.Bytes())
	if got.FullName != "Бат Оюун" || got.Relation != "father" || got.Phone != "+97688001122" || got.Email == nil ||
		*got.Email != "oyun@example.com" || got.Bitrix != "off" {
		t.Fatalf("after patch: %+v", got)
	}
	var audited int
	if err := env.Pool.QueryRow(context.Background(), `select count(*) from app.audit_log where action = 'guardian.update' and target = $1`,
		"guardian_link:"+id).Scan(&audited); err != nil || audited != 1 {
		t.Fatalf("audit rows = %d (%v)", audited, err)
	}

	// The student's own list shows the change.
	mine := decode[struct{ Items []guardians.Link }](t, env.Do(t, "GET", "/v1/me/guardians", student, nil).Body.Bytes())
	found := false
	for _, l := range mine.Items {
		found = found || (l.ID == id && l.FullName == "Бат Оюун")
	}
	if !found {
		t.Fatal("the student's list doesn't show the edit")
	}

	for name, tc := range map[string]struct {
		body map[string]any
		code int
	}{
		"bad phone":      {map[string]any{"phone": "12"}, http.StatusBadRequest},
		"bad relation":   {map[string]any{"relation": "uncle"}, http.StatusBadRequest},
		"empty name":     {map[string]any{"fullName": "  "}, http.StatusBadRequest},
		"phone of other": {map[string]any{"phone": "99001102"}, http.StatusConflict},
		"remove e-mail":  {map[string]any{"email": ""}, http.StatusOK},
	} {
		if rec := env.Do(t, "PATCH", "/admin/v1/guardians/"+id, staff, tc.body); rec.Code != tc.code {
			t.Errorf("%s: want %d, got %d %s", name, tc.code, rec.Code, rec.Body)
		}
	}
	if rec := env.Do(t, "PATCH", "/admin/v1/guardians/00000000-0000-4000-8000-000000000000", staff, map[string]any{"fullName": "x"}); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown id: %d", rec.Code)
	}
	if rec := env.Do(t, "PATCH", "/admin/v1/guardians/nope", staff, map[string]any{"fullName": "x"}); rec.Code != http.StatusNotFound {
		t.Fatalf("bad id: %d", rec.Code)
	}
}

// fakePortal answers the Bitrix24 calls the company sync makes and keeps every crm.company.update it receives.
type fakePortal struct {
	mu          sync.Mutex
	companyType string
	updates     []map[string]any // the "fields" of each crm.company.update
}

func (f *fakePortal) handler(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Fields map[string]any `json:"fields"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.mu.Lock()
	defer f.mu.Unlock()
	var result any = map[string]any{}
	switch {
	case strings.HasSuffix(r.URL.Path, "/crm.deal.get.json"):
		result = map[string]any{"ID": "881", "COMPANY_ID": "900"}
	case strings.HasSuffix(r.URL.Path, "/crm.company.get.json"):
		result = map[string]any{"ID": "900", "COMPANY_TYPE": f.companyType,
			"PHONE": []map[string]any{{"ID": "11", "VALUE": "+97699000000"}},
			"EMAIL": []map[string]any{{"ID": "21", "VALUE": "old@example.com"}}}
	case strings.HasSuffix(r.URL.Path, "/crm.company.update.json"):
		f.updates = append(f.updates, body.Fields)
		result = true
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"result": result})
}

func (f *fakePortal) take() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.updates
	f.updates = nil
	return out
}

func runJobs(t *testing.T, env *testutil.Env) {
	t.Helper()
	for range 200 {
		worked, err := env.Deps.Jobs.RunOnce(context.Background())
		if err != nil {
			t.Fatalf("job: %v", err)
		}
		if !worked {
			return
		}
	}
}

// With writes to Bitrix24 on, an edit reaches the deal's company: name, relation, phone and e-mail replaced by ID,
// the e-mail removed when staff clear it, a finer relation kept, and the company never shared between two guardians.
func TestStaffEditGuardianWritesCompany(t *testing.T) {
	portal := &fakePortal{companyType: "SUPPLIER"}
	fb := httptest.NewServer(http.HandlerFunc(portal.handler))
	t.Cleanup(fb.Close)
	env := testutil.Open(t, func(c *config.Config) {
		c.BitrixWebhookURL = fb.URL + "/rest/1/secret/"
		c.BitrixWriteEnable = true
		c.BitrixCacheTTL = 0
	})
	staffID, _ := env.SeedStaff(t, auth.RoleConsultant)
	staff := env.Token(t, staffID)
	studentID, _ := env.SeedStudent(t, "Сарнай", "Company")
	student := env.Token(t, studentID)
	env.Exec(t, `update app.students set bitrix_deal_id = null where bitrix_deal_id = 881`) // the test database outlives a run
	env.Exec(t, `update app.students set bitrix_deal_id = 881 where account_id = $1`, studentID)
	runJobs(t, env)
	portal.take()

	link := func(relation, phone string) string {
		t.Helper()
		rec := env.Do(t, "POST", "/v1/me/guardians", student, map[string]any{"relation": relation, "fullName": "Ээж", "phone": phone})
		if rec.Code != http.StatusCreated {
			t.Fatalf("invite: %d %s", rec.Code, rec.Body)
		}
		return decode[guardians.Invite](t, rec.Body.Bytes()).ID
	}
	mother, aunt := link("mother", "99002201"), link("other", "99002202")
	patch := func(id string, body map[string]any, code int) {
		t.Helper()
		if rec := env.Do(t, "PATCH", "/admin/v1/guardians/"+id, staff, body); rec.Code != code {
			t.Fatalf("patch %v: want %d, got %d %s", body, code, rec.Code, rec.Body)
		}
		runJobs(t, env)
	}

	patch(mother, map[string]any{"fullName": "Бат Оюун", "email": "oyun@example.com"}, http.StatusOK)
	got := portal.take()
	if len(got) != 1 {
		t.Fatalf("updates: %v", got)
	}
	f := got[0]
	phone, _ := f["PHONE"].([]any)
	email, _ := f["EMAIL"].([]any)
	if f["TITLE"] != "Бат Оюун" || f["COMPANY_TYPE"] != "SUPPLIER" || len(phone) != 1 || phone[0].(map[string]any)["ID"] != "11" ||
		len(email) != 1 || email[0].(map[string]any)["ID"] != "21" || email[0].(map[string]any)["VALUE"] != "oyun@example.com" {
		t.Fatalf("first write: %v", f)
	}

	// The deal's company is the mother's now: the aunt's edit doesn't write over it.
	patch(aunt, map[string]any{"fullName": "Нагац эгч"}, http.StatusOK)
	if got := portal.take(); len(got) != 0 {
		t.Fatalf("another guardian's company was written: %v", got)
	}

	// Clearing the e-mail removes it from the company.
	patch(mother, map[string]any{"email": ""}, http.StatusOK)
	got = portal.take()
	email, _ = got[0]["EMAIL"].([]any)
	if len(email) != 1 || email[0].(map[string]any)["ID"] != "21" || email[0].(map[string]any)["VALUE"] != "" {
		t.Fatalf("clearing the e-mail: %v", got[0])
	}

	// "other" doesn't overwrite a finer relation the company already has (PARTNER = Эгч).
	portal.mu.Lock()
	portal.companyType = "PARTNER"
	portal.mu.Unlock()
	patch(mother, map[string]any{"relation": "other"}, http.StatusOK)
	if got := portal.take(); len(got) != 1 || got[0]["COMPANY_TYPE"] != nil {
		t.Fatalf("relation other: %v", got)
	}

	// A guardian the student removed can't be edited.
	if rec := env.Do(t, "DELETE", "/v1/me/guardians/"+aunt, student, nil); rec.Code >= 300 {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	patch(aunt, map[string]any{"fullName": "x"}, http.StatusConflict)
	if got := portal.take(); len(got) != 0 {
		t.Fatalf("a removed guardian's company was written: %v", got)
	}
}
