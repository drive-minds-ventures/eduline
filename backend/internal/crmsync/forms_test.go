package crmsync_test

import (
	"context"
	encjson "encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
)

// The registration forms (crm/forms.go) save a new student here first, with our own numbers, and Bitrix24 gets them
// after; a second form from the same phone fills the same deal.

func d4Answers(phone string) map[string]any {
	return map[string]any{
		"lastName": "Testclaude", "firstName": "Forms", "birthdate": "2005-03-04", "gender": "female",
		"phone": map[string]any{"cc": "976", "number": phone}, "email": "test.forms@example.com",
		"eduStatus": "hs_student", "gradYear": "2027", "visaHistory": "never", "parentsIllegal": "no", "parentsG1": "no",
		"source": "tiktok", "consent": true,
	}
}

func (s saver) submit(t *testing.T, slug string, body map[string]any) (int, map[string]any) {
	t.Helper()
	w := s.Do(t, "POST", "/v1/forms/"+slug+"/submit", "", body)
	var out map[string]any
	_ = encjson.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestFormMakesTheStudentHereFirst(t *testing.T) {
	s := openSaver(t, "", func(c *config.Config) {
		c.FormsEnabled, c.FormsIssueKey, c.FormsMinFillSeconds = true, "issue-key-for-tests", 8
	})
	s.Exec(t, `truncate app.form_links, app.form_submissions`)

	if w := s.Do(t, "GET", "/v1/forms/d4", "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Хэлний бэлтгэл — бүртгэл") {
		t.Fatalf("page: %d", w.Code)
	}
	if w := s.Do(t, "GET", "/v1/forms/assets/form.js", "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "createEngine") {
		t.Fatalf("form.js: %d", w.Code)
	}
	if w := s.Do(t, "GET", "/v1/forms/nope", "", nil); w.Code != 404 {
		t.Fatalf("unknown form: %d", w.Code)
	}

	if code, out := s.submit(t, "d4", map[string]any{"answers": d4Answers("99887766"), "elapsed": 1000}); code != 429 || out["error"] != "too_fast" {
		t.Fatalf("too fast: %d %v", code, out)
	}
	bad := d4Answers("12")
	bad["lastName"] = "T."
	code, out := s.submit(t, "d4", map[string]any{"answers": bad, "elapsed": 20000})
	if errs, _ := out["errors"].(map[string]any); code != 422 || errs["phone"] == nil || errs["lastName"] == nil {
		t.Fatalf("invalid: %d %v", code, out)
	}
	if code, out := s.submit(t, "d4", map[string]any{"answers": bad, "elapsed": 20000, "hp": "http://spam"}); code != 200 || out["ok"] != true {
		t.Fatalf("honeypot: %d %v", code, out)
	}
	if n := get[int](t, s.env, `select count(*) from app.crm_unsent`); n != 0 {
		t.Fatalf("rejected forms saved %d changes", n)
	}

	// Saved here at once, with our own numbers.
	if code, out := s.submit(t, "d4", map[string]any{"answers": d4Answers("99887766"), "elapsed": 20000}); code != 200 || out["action"] != "created" {
		t.Fatalf("submit: %d %v", code, out)
	}
	contact := get[int64](t, s.env, `select id from app.crm_records where entity_type_id = 3 and fields->>'LAST_NAME' = 'Testclaude'`)
	deal := get[int64](t, s.env, `select id from app.crm_records where entity_type_id = 2 and fields->>'contactId' = $1`, fmt.Sprint(contact))
	if contact < 90_000_000 || deal < 90_000_000 {
		t.Fatalf("own numbers: contact %d deal %d", contact, deal)
	}
	if st := get[string](t, s.env, `select fields->>'stageId' || ' ' || (fields->>'assignedById') || ' ' || (fields->>'UF_CRM_1779886499') from app.crm_records
		where entity_type_id = 2 and id = $1`, deal); st != "C5:NEW 11 95" {
		t.Fatalf("deal: %s", st)
	}

	// Then in Bitrix24: the contact, then the deal pointing at it, and the answers on its timeline.
	s.work(t)
	if n := get[int](t, s.env, `select count(*) from app.crm_unsent`); n != 0 {
		t.Fatalf("%d changes still wait: %s", n, get[string](t, s.env, `select string_agg(status || ' ' || error, '; ') from app.crm_unsent`))
	}
	bContact := get[int64](t, s.env, `select bitrix_id from app.crm_ids where own_id = $1`, contact)
	bDeal := get[int64](t, s.env, `select bitrix_id from app.crm_ids where own_id = $1`, deal)
	var item struct {
		Item map[string]any `json:"item"`
	}
	if err := s.Deps.Bitrix.Call(context.Background(), "crm.item.get", map[string]any{"entityTypeId": 2, "id": bDeal}, &item); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(item.Item["contactId"]) != fmt.Sprint(bContact) || item.Item["stageId"] != "C5:NEW" || !strings.HasPrefix(fmt.Sprint(item.Item["title"]), "Testclaude Forms - ") {
		t.Fatalf("Bitrix24's deal: %v (contact %d)", item.Item, bContact)
	}
	var comments []map[string]any
	if err := s.Deps.Bitrix.Call(context.Background(), "crm.timeline.comment.list", map[string]any{"filter": map[string]any{"ENTITY_ID": bDeal, "ENTITY_TYPE": "deal"}}, &comments); err != nil {
		t.Fatal(err)
	}
	if len(comments) != 1 || !strings.Contains(fmt.Sprint(comments[0]["COMMENT"]), "Бүртгэлийн форм: Хэлний бэлтгэл") {
		t.Fatalf("comments: %v", comments)
	}

	// A personal link for the deal (Bitrix24's robot asks), then a form sent with it.
	if w := s.Do(t, "GET", fmt.Sprintf("/v1/forms/issue?deal=%d&form=d4&key=wrong", deal), "", nil); w.Code != 403 {
		t.Fatalf("wrong key: %d", w.Code)
	}
	if w := s.Do(t, "GET", fmt.Sprintf("/v1/forms/issue?deal=%d&form=d4&key=issue-key-for-tests", deal), "", nil); w.Code != 200 {
		t.Fatalf("issue: %d %s", w.Code, w.Body)
	}
	link := get[string](t, s.env, `select fields->>'UF_CRM_1795011715' from app.crm_records where entity_type_id = 2 and id = $1`, deal)
	token := link[strings.Index(link, "?t=")+3:]
	if w := s.Do(t, "GET", "/v1/forms/d4?t="+token, "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"lastName":"Testclaude"`) {
		t.Fatalf("personal page isn't pre-filled: %d", w.Code)
	}
	other := d4Answers("88776655") // a new phone: the link still says whose deal it is
	if code, out := s.submit(t, "d4", map[string]any{"answers": other, "elapsed": 20000, "token": token}); code != 200 || out["action"] != "updated" {
		t.Fatalf("with link: %d %v", code, out)
	}
	if n := get[int](t, s.env, `select count(*) from app.crm_records where entity_type_id = 3 and fields->>'LAST_NAME' = 'Testclaude'`); n != 1 {
		t.Fatalf("%d contacts", n)
	}
	if phones := get[string](t, s.env, `select fields->>'PHONE' from app.crm_records where entity_type_id = 3 and id = $1`, contact); !strings.Contains(phones, "+97688776655") || !strings.Contains(phones, "+97699887766") {
		t.Fatalf("phones: %s", phones)
	}
	// The same phone again, without the link: the same contact and deal; parents staying illegally now → БҮРТГЭХ БОЛОМЖГҮЙ.
	again := d4Answers("9988 7766")
	again["parentsIllegal"] = "now"
	if code, out := s.submit(t, "d4", map[string]any{"answers": again, "elapsed": 20000}); code != 200 || out["action"] != "updated" {
		t.Fatalf("again: %d %v", code, out)
	}
	if n := get[int](t, s.env, `select count(*) from app.crm_records where entity_type_id = 2 and fields->>'contactId' = $1`, fmt.Sprint(contact)); n != 1 {
		t.Fatalf("%d deals", n)
	}
	if st := get[string](t, s.env, `select fields->>'stageId' from app.crm_records where entity_type_id = 2 and id = $1`, deal); st != "C5:UC_41CK1S" {
		t.Fatalf("stage after the second form: %s", st)
	}

	s.work(t)
	if n := get[int](t, s.env, `select count(*) from app.crm_unsent`); n != 0 {
		t.Fatalf("%d changes still wait", n)
	}
}

func TestConsultantFormLinks(t *testing.T) {
	s := openSaver(t, "", formsOn)
	s.Exec(t, `delete from app.form_consultants where code like 'test-%' or bitrix_user_id = 12`)
	var made struct {
		Code  string            `json:"code"`
		Links map[string]string `json:"links"`
	}
	s.json(t, "GET", "/admin/v1/crm/form-links", nil, nil)
	w := s.Do(t, "POST", "/admin/v1/crm/form-links", s.tok, map[string]any{"userId": 12, "forms": []string{"undsen"}, "name": "Test Зөвлөх"})
	if w.Code != 201 {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	_ = encjson.Unmarshal(w.Body.Bytes(), &made)
	link := made.Links["undsen"]
	path := link[strings.Index(link, "/v1/"):]
	if w := s.Do(t, "GET", path, "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Таны зөвлөх: <strong>Test Зөвлөх</strong>") {
		t.Fatalf("consultant page: %d", w.Code)
	}
	ref := path[strings.LastIndex(path, "/")+1:]
	answers := map[string]any{
		"livingIn": "mn", "lastName": "Testclaude", "firstName": "Consultant", "birthdate": "2004-01-02", "gender": "male",
		"phone": map[string]any{"cc": "976", "number": "95554433"}, "email": "test.consultant@example.com",
		"parentPhone": map[string]any{"cc": "976", "number": "88001122"}, "program": "ba", "eduStatus": "hs_student", "gradYear": "2027",
		"langTests": []string{"NONE"}, "noScorePlan": "placement", "studiedKorean": "no",
		"visaHistory": "never", "parentsIllegal": "no", "parentsG1": "no", "source": "friend", "consent": true,
	}
	if code, out := s.submit(t, "undsen", map[string]any{"answers": answers, "elapsed": 20000, "consultant": ref}); code != 200 || out["action"] != "created" {
		t.Fatalf("submit: %d %v", code, out)
	}
	deal := get[string](t, s.env, `select fields->>'assignedById' || ' ' || (fields->>'categoryId') || ' ' || coalesce(fields->>'companyId', '-')
		from app.crm_records where entity_type_id = 2 and fields->>'title' like 'Testclaude Consultant%'`)
	if !strings.HasPrefix(deal, "12 7 9") { // the consultant's, ҮНДСЭН АНГИ mn, with the parent's company (our number)
		t.Fatalf("deal: %s", deal)
	}

	// A new link retires the old one: the form still works, nobody is assigned.
	s.json(t, "PATCH", "/admin/v1/crm/form-links/"+made.Code, map[string]any{"rotate": true}, nil)
	if w := s.Do(t, "GET", path, "", nil); w.Code != 200 || strings.Contains(w.Body.String(), "Таны зөвлөх") {
		t.Fatalf("old link after rotate: %d", w.Code)
	}
	s.work(t)
	if n := get[int](t, s.env, `select count(*) from app.crm_unsent`); n != 0 {
		t.Fatalf("%d changes still wait: %s", n, get[string](t, s.env, `select string_agg(status || ' ' || error, '; ') from app.crm_unsent`))
	}
	if n := get[int](t, s.env, `select count(*) from app.crm_ids where entity_type_id = 4 and bitrix_id is not null`); n != 1 {
		t.Fatalf("company not made in Bitrix24: %d", n)
	}
}

func formsOn(c *config.Config) { c.FormsEnabled, c.FormsIssueKey = true, "issue-key-for-tests" }

// Until FORMS_ENABLED=1 every form address answers 404, and nothing is saved.
func TestFormsOffUntilSwitchedOn(t *testing.T) {
	s := openSaver(t, "")
	for _, p := range []string{"/v1/forms", "/v1/forms/d4", "/v1/forms/assets/form.js", "/v1/forms/issue?deal=1&form=d4&key=x"} {
		if w := s.Do(t, "GET", p, "", nil); w.Code != 404 {
			t.Fatalf("%s with the forms off: %d", p, w.Code)
		}
	}
	if code, _ := s.submit(t, "d4", map[string]any{"answers": d4Answers("99887766"), "elapsed": 20000}); code != 404 {
		t.Fatalf("submit with the forms off: %d", code)
	}
	if n := get[int](t, s.env, `select count(*) from app.crm_unsent`); n != 0 {
		t.Fatalf("%d changes saved", n)
	}
	var links struct {
		Enabled bool `json:"enabled"`
	}
	if s.json(t, "GET", "/admin/v1/crm/form-links", nil, &links); links.Enabled {
		t.Fatal("Settings says the forms are open")
	}
}

// lead makes a person who only wrote to the Customer Center: a contact and a C1 deal, neither in our copy.
func (s saver) lead(t *testing.T, phone string) (contact, deal int64) {
	t.Helper()
	ctx := context.Background()
	if err := s.Deps.Bitrix.Call(ctx, "crm.contact.add", map[string]any{"fields": map[string]any{"NAME": "Lead",
		"PHONE": []any{map[string]any{"ID": "1", "VALUE": phone, "VALUE_TYPE": "MOBILE"}}}}, &contact); err != nil {
		t.Fatal(err)
	}
	var made struct {
		Item struct {
			ID int64 `json:"id"`
		} `json:"item"`
	}
	if err := s.Deps.Bitrix.Call(ctx, "crm.item.add", map[string]any{"entityTypeId": 2, "fields": map[string]any{
		"title": "Chat", "categoryId": 1, "stageId": "C1:PREPARATION", "contactId": contact}}, &made); err != nil {
		t.Fatal(err)
	}
	s.run(t)
	if n := get[int](t, s.env, `select count(*) from app.crm_records where (entity_type_id, id) in ((3, $1), (2, $2))`, contact, made.Item.ID); n != 0 {
		t.Fatalf("%d of the lead's records are copied; this test needs them only in Bitrix24", n)
	}
	return contact, made.Item.ID
}

func (s saver) newDealContact(t *testing.T) string {
	t.Helper()
	return get[string](t, s.env, `select fields->>'contactId' from app.crm_records where entity_type_id = 2 and id >= 90000000`)
}

// A Customer Center lead (robot 237's personal link) is only in Bitrix24: the form fills their contact, no second one.
func TestFormFromCustomerCenterLinkKeepsTheContact(t *testing.T) {
	s := openSaver(t, "", formsOn)
	contact, chat := s.lead(t, "+97699001122")
	if w := s.Do(t, "GET", fmt.Sprintf("/v1/forms/issue?deal=%d&form=d4&key=issue-key-for-tests", chat), "", nil); w.Code != 200 {
		t.Fatalf("issue: %d %s", w.Code, w.Body)
	}
	token := get[string](t, s.env, `select token from app.form_links`)
	// Another phone than the chat's: only the link says who they are.
	if code, out := s.submit(t, "d4", map[string]any{"answers": d4Answers("99887766"), "elapsed": 20000, "token": token}); code != 200 || out["action"] != "created" {
		t.Fatalf("submit: %d %v", code, out)
	}
	if got := s.newDealContact(t); got != fmt.Sprint(contact) {
		t.Fatalf("the deal is contact %s's, want the link's %d", got, contact)
	}
	if n := get[int](t, s.env, `select count(*) from app.crm_ids where entity_type_id = 3`); n != 0 {
		t.Fatalf("%d new contacts", n)
	}
	var c map[string]any
	if err := s.Deps.Bitrix.Call(context.Background(), "crm.contact.get", map[string]any{"id": contact}, &c); err != nil {
		t.Fatal(err)
	}
	if phones := fmt.Sprint(c["PHONE"]); c["LAST_NAME"] != "Testclaude" || !strings.Contains(phones, "+97699001122") || !strings.Contains(phones, "+97699887766") {
		t.Fatalf("Bitrix24's contact not filled in: %v", c)
	}
	s.work(t)
	if n := get[int](t, s.env, `select count(*) from app.crm_unsent`); n != 0 {
		t.Fatalf("%d changes still wait", n)
	}
}

// The general form from someone who only called: found in Bitrix24 by phone. When Bitrix24 can't be asked, the form is
// saved all the same, and a note says to check for a duplicate.
func TestFormAsksBitrixForAnUnknownPhone(t *testing.T) {
	s := openSaver(t, "", formsOn)
	contact, _ := s.lead(t, "+97699887766")
	if code, out := s.submit(t, "d4", map[string]any{"answers": d4Answers("99887766"), "elapsed": 20000}); code != 200 {
		t.Fatalf("submit: %d %v", code, out)
	}
	if got := s.newDealContact(t); got != fmt.Sprint(contact) {
		t.Fatalf("the deal is contact %s's, want %d", got, contact)
	}
	s.work(t)

	s.bx.set("dead")
	if code, out := s.submit(t, "d4", map[string]any{"answers": func() map[string]any {
		a := d4Answers("88112233")
		a["email"] = "other.forms@example.com"
		return a
	}(), "elapsed": 20000}); code != 200 || out["action"] != "created" {
		t.Fatalf("Bitrix24 down: %d %v", code, out)
	}
	if n := get[int](t, s.env, `select count(*) from app.crm_unsent where comment like '%Давхардсан эсэхийг%'`); n != 1 {
		t.Fatalf("%d notes about a possible duplicate, want 1", n)
	}
}

// A personal link still leads to its contact when Bitrix24 is down.
func TestFormLinkWhileBitrixIsDown(t *testing.T) {
	s := openSaver(t, "", formsOn)
	contact, chat := s.lead(t, "+97699001122")
	s.Do(t, "GET", fmt.Sprintf("/v1/forms/issue?deal=%d&form=d4&key=issue-key-for-tests", chat), "", nil)
	token := get[string](t, s.env, `select token from app.form_links`)
	s.bx.set("dead")
	if code, out := s.submit(t, "d4", map[string]any{"answers": d4Answers("99887766"), "elapsed": 20000, "token": token}); code != 200 {
		t.Fatalf("submit: %d %v", code, out)
	}
	if got := s.newDealContact(t); got != fmt.Sprint(contact) {
		t.Fatalf("the deal is contact %s's, want the link's %d", got, contact)
	}
	if n := get[int](t, s.env, `select count(*) from app.crm_unsent where comment like '%гараар оруулна уу%'`); n != 1 {
		t.Fatalf("%d notes that the contact wasn't updated, want 1", n)
	}
}
