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
	s := openSaver(t, "", func(c *config.Config) { c.FormsIssueKey, c.FormsMinFillSeconds = "issue-key-for-tests", 8 })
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
	s := openSaver(t, "")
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
