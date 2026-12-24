package crmsync_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
)

// Where our app makes the Seoul contract and sends its e-mails, it issues the confirmation link itself (in place of
// eduline-forms and workflow 727): the move carries the link, 727's e-mail is ours, and the student's answer is kept
// here first and reaches Bitrix24 once it answers.
func TestSeoulContractConfirmationIsOurs(t *testing.T) {
	s := openSaver(t, "", func(c *config.Config) { c.CRMContracts, c.CRMEmails = "test", "test" })
	made := struct {
		ID int64 `json:"id"`
	}{}
	s.json(t, "POST", "/admin/v1/crm/test/records", map[string]any{"categoryId": 9, "email": "confirm.first@example.com", "phone": "99112233"}, &made)
	t.Cleanup(func() { s.Exec(t, `delete from app.crm_test_records where item_id = $1`, made.ID) })
	var fill struct {
		Values map[string]any `json:"values"`
	}
	s.json(t, "POST", fmt.Sprintf("/admin/v1/crm/test/fill/2/%d", made.ID), map[string]any{"stageId": "C9:EXECUTING"}, &fill)
	fill.Values["UF_CRM_1785657202"], fill.Values["UF_CRM_1785406192"], fill.Values["UF_CRM_1785639619"] = "719", "149", "263"
	fill.Values["UF_CRM_1795152770637"] = ""
	s.json(t, "PATCH", fmt.Sprintf("/admin/v1/crm/record/2/%d", made.ID), map[string]any{"fields": fill.Values}, nil)
	s.contractReady(t, made.ID)
	s.run(t)
	s.id = made.ID
	s.Exec(t, `delete from app.contract_app_documents where deal_id = $1`, s.id)

	if w := s.Do(t, "POST", s.path()+"/stage", s.tok, map[string]any{"stageId": "C9:EXECUTING"}); w.Code != 200 {
		t.Fatalf("move: %d %s", w.Code, w.Body)
	}
	link := get[string](t, s.env, `select fields->>'UF_CRM_1795160647816' from app.crm_records where entity_type_id = 2 and id = $1`, s.id)
	i := strings.Index(link, "/v1/contract/confirm/")
	if i < 0 {
		t.Fatalf("the move didn't carry our confirmation link: %q", link)
	}
	page := link[i:]
	if n := get[int](t, s.env, `select count(*) from app.jobs where kind = 'crm.email' and payload->>'key' = 'deal-727-0' and payload->>'dealId' = $1`, fmt.Sprint(s.id)); n != 1 {
		t.Fatalf("727's contract e-mail queued %d times", n)
	}
	s.work(t)
	if it := s.inBitrix(t); it["UF_CRM_1795160647816"] != link || it["UF_CRM_1795160679776"] != it["UF_CRM_CONTRACT_PDF_URL"] {
		t.Fatalf("in Bitrix24: link %v, contract %v", it["UF_CRM_1795160647816"], it["UF_CRM_1795160679776"])
	}

	form := func(v url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", page, strings.NewReader(v.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		s.Router.ServeHTTP(w, req)
		return w
	}
	// The contract number's year is the year the contract was made, in Ulaanbaatar.
	s.Exec(t, `update app.contract_app_documents set made_at = '2027-12-31 17:00+00' where deal_id = $1`, s.id)
	if w := s.Do(t, "GET", page, "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Гэрээг баталгаажуулах") || !strings.Contains(w.Body.String(), fmt.Sprintf("2028 / %d", s.id)) {
		t.Fatalf("the page: %d %s", w.Code, w.Body)
	}
	if w := s.Do(t, "GET", "/v1/contract/confirm/"+strings.Repeat("x", 43), "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("an unknown link: %d", w.Code)
	}
	if w := form(url.Values{"action": {"confirm"}}); w.Code != http.StatusBadRequest {
		t.Fatalf("confirm without agreeing: %d", w.Code)
	}
	// The answer is taken with Bitrix24 down, and reaches it after.
	s.bx.set("down")
	if w := form(url.Values{"action": {"confirm"}, "agree": {"yes"}}); w.Code != 200 || !strings.Contains(w.Body.String(), "Гэрээ баталгаажлаа") {
		t.Fatalf("confirm: %d %s", w.Code, w.Body)
	}
	if w := s.Do(t, "GET", page, "", nil); !strings.Contains(w.Body.String(), "Аль хэдийн баталгаажсан") {
		t.Fatalf("after confirming: %s", w.Body)
	}
	s.bx.set("")
	s.due(t)
	s.work(t)
	if it := s.inBitrix(t); fmt.Sprint(it["UF_CRM_1795160621745"]) != "2757" || it["UF_CRM_1795160668496"] == "" || s.waiting(t) != 0 {
		t.Fatalf("in Bitrix24: %v at %v, %d waiting", it["UF_CRM_1795160621745"], it["UF_CRM_1795160668496"], s.waiting(t))
	}
}
