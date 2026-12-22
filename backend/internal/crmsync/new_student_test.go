package crmsync_test

import (
	encjson "encoding/json"
	"fmt"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

// "New student" on the dashboard (crm/students_new.go): the contact and deal are ours at once, with Bitrix24 down, and
// reach Bitrix24 once each afterwards.

type newStudentAnswer struct {
	Created bool  `json:"created"`
	ID      int64 `json:"id"`
	Matches []struct {
		ContactID  int64  `json:"contactId"`
		Name       string `json:"name"`
		SameName   bool   `json:"sameName"`
		Programmes []struct {
			CategoryID int    `json:"categoryId"`
			Open       bool   `json:"open"`
			DealID     *int64 `json:"dealId"`
		} `json:"programmes"`
	} `json:"matches"`
	Error struct {
		Code string `json:"code"`
	} `json:"error"`
}

func (s saver) addStudent(t *testing.T, tok string, body map[string]any) (int, newStudentAnswer) {
	t.Helper()
	w := s.Do(t, "POST", "/admin/v1/crm/students", tok, body)
	var out newStudentAnswer
	if err := encjson.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	return w.Code, out
}

// person is a staff member who is not an app admin, so their dashboard role and team decide what they may do.
func (s saver) person(t *testing.T, dash string, bitrixUser int64, team string) string {
	t.Helper()
	id, _ := s.SeedStaff(t, auth.RoleConsultant)
	s.Exec(t, `update app.staff_members set dashboard_role = $2, teams = $3, bitrix_user_id = $4 where account_id = $1`, id, dash, []string{team}, bitrixUser)
	return s.Token(t, id)
}

func newStudent(cat int, phone string, consultant int64, more map[string]any) map[string]any {
	b := map[string]any{"categoryId": cat, "firstName": "Newclaude", "lastName": fmt.Sprintf("Test%d", cat), "phoneCountry": "976", "phone": phone, "assignedById": consultant}
	for k, v := range more {
		b[k] = v
	}
	return b
}

func (s saver) mood(m string) {
	s.bx.mu.Lock()
	defer s.bx.mu.Unlock()
	s.bx.mood = m
}

func TestNewStudentWithBitrixDown(t *testing.T) {
	s := openSaver(t, "")
	teams := map[int]string{3: "surgalt", 5: "d4mn", 7: "d2mn", 9: "d2kr"}
	deals := map[int]int64{}
	s.mood("dead")
	for cat, team := range teams {
		user := int64(700 + cat)
		tok := s.person(t, "staff", user, team)
		code, out := s.addStudent(t, tok, newStudent(cat, fmt.Sprintf("9911 220%d", cat), user, nil))
		if code != 201 || !out.Created || out.ID < 90_000_000 {
			t.Fatalf("C%d: %d %+v", cat, code, out)
		}
		deals[cat] = out.ID
		// The card opens and the list shows the student while Bitrix24 is still down.
		if w := s.Do(t, "GET", fmt.Sprintf("/admin/v1/crm/record/2/%d", out.ID), tok, nil); w.Code != 200 {
			t.Fatalf("C%d card: %d %s", cat, w.Code, w.Body)
		}
		w := s.Do(t, "GET", "/admin/v1/crm/records?team="+team, tok, nil)
		var list struct {
			Rows []struct {
				ID      int64 `json:"id"`
				Contact struct {
					Name string `json:"name"`
				} `json:"contact"`
			} `json:"rows"`
		}
		if err := encjson.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list.Rows) != 1 || list.Rows[0].ID != out.ID || list.Rows[0].Contact.Name == "" {
			t.Fatalf("C%d list: %d %s", cat, w.Code, w.Body)
		}
		if st := get[string](t, s.env, `select fields->>'stageId' || ' ' || (fields->>'assignedById') from app.crm_records where entity_type_id = 2 and id = $1`, out.ID); st != fmt.Sprintf("C%d:NEW %d", cat, user) {
			t.Fatalf("C%d deal: %s", cat, st)
		}
		// Pressed again: found, not made twice.
		if code, out := s.addStudent(t, tok, newStudent(cat, fmt.Sprintf("+9769911220%d", cat), user, nil)); code != 200 || out.Created || len(out.Matches) != 1 ||
			!out.Matches[0].SameName || out.Matches[0].Name == "" || len(out.Matches[0].Programmes) != 1 || !out.Matches[0].Programmes[0].Open || out.Matches[0].Programmes[0].DealID == nil {
			t.Fatalf("C%d again: %d %+v", cat, code, out)
		}
	}

	// Bitrix24 takes the changes but its answers are lost, then it is back: still one contact and one deal each.
	s.mood("lost")
	s.due(t)
	s.work(t)
	s.mood("")
	for range 5 {
		s.due(t)
		s.work(t)
	}
	if n := get[int](t, s.env, `select count(*) from app.crm_unsent`); n != 0 {
		t.Fatalf("%d changes still wait: %s", n, get[string](t, s.env, `select string_agg(status || ' ' || error, '; ') from app.crm_unsent`))
	}
	for cat, id := range deals {
		var found struct {
			Items []map[string]any `json:"items"`
		}
		if err := s.Deps.Bitrix.Call(t.Context(), "crm.item.list", map[string]any{"entityTypeId": 2, "filter": map[string]any{"title": fmt.Sprintf("Test%d Newclaude", cat)}}, &found); err != nil {
			t.Fatal(err)
		}
		if len(found.Items) != 1 || fmt.Sprint(found.Items[0]["id"]) != fmt.Sprint(get[int64](t, s.env, `select bitrix_id from app.crm_ids where own_id = $1`, id)) {
			t.Fatalf("C%d in Bitrix24: %v", cat, found.Items)
		}
		var contacts []map[string]any
		if err := s.Deps.Bitrix.Call(t.Context(), "crm.contact.list", map[string]any{"filter": map[string]any{"LAST_NAME": fmt.Sprintf("Test%d", cat)}}, &contacts); err != nil {
			t.Fatal(err)
		}
		if len(contacts) != 1 {
			t.Fatalf("C%d contacts in Bitrix24: %v", cat, contacts)
		}
	}
}

func TestNewStudentRules(t *testing.T) {
	s := openSaver(t, "")
	d2 := s.person(t, "staff", 801, "d2mn")
	d4 := s.person(t, "staff", 802, "d4mn")
	boss := s.person(t, "manager", 803, "d4mn")
	money := s.person(t, "accountant", 804, "acc_mn")

	for _, c := range []struct {
		name, tok string
		body      map[string]any
		code      int
		err       string
	}{
		{"no name", d2, newStudent(7, "99113301", 801, map[string]any{"firstName": " "}), 400, "bad_name"},
		{"bad phone", d2, newStudent(7, "12", 801, nil), 400, "bad_phone"},
		{"bad e-mail", d2, newStudent(7, "99113301", 801, map[string]any{"email": "x"}), 400, "bad_email"},
		{"another programme", d2, newStudent(5, "99113301", 801, nil), 403, "programme_forbidden"},
		{"accounting", money, newStudent(7, "99113301", 804, nil), 403, "programme_forbidden"},
		{"a consultant gives it to someone", d2, newStudent(7, "99113301", 802, nil), 400, "bad_consultant"},
		{"a manager, outside the team", boss, newStudent(5, "99113301", 801, nil), 400, "bad_consultant"},
	} {
		if code, out := s.addStudent(t, c.tok, c.body); code != c.code || out.Error.Code != c.err {
			t.Errorf("%s: %d %q", c.name, code, out.Error.Code)
		}
	}
	code, out := s.addStudent(t, d2, newStudent(7, "99113301", 801, nil))
	if code != 201 {
		t.Fatalf("add: %d %+v", code, out)
	}
	contact := get[int64](t, s.env, `select (fields->>'contactId')::bigint from app.crm_records where entity_type_id = 2 and id = $1`, out.ID)

	// Another team's consultant learns that the phone is taken, not whose it is.
	code, out = s.addStudent(t, d4, newStudent(5, "99113301", 802, nil))
	if code != 200 || len(out.Matches) != 1 || out.Matches[0].ContactID != contact || out.Matches[0].Name != "" || out.Matches[0].Programmes[0].DealID != nil {
		t.Fatalf("other team: %d %+v", code, out)
	}
	if code, out := s.addStudent(t, d4, newStudent(5, "99113399", 802, map[string]any{"contactId": contact})); code != 409 || out.Error.Code != "match_changed" {
		t.Fatalf("a contact without its phone: %d %+v", code, out)
	}
	// The same person joins a second programme (given by the manager to the consultant), but not twice.
	add := newStudent(5, "99113301", 802, map[string]any{"contactId": contact})
	if code, out := s.addStudent(t, boss, add); code != 201 {
		t.Fatalf("second programme: %d %+v", code, out)
	}
	if code, out := s.addStudent(t, boss, add); code != 409 || out.Error.Code != "already_open" {
		t.Fatalf("second programme again: %d %+v", code, out)
	}
	// A sibling on the same phone is a new person.
	if code, out := s.addStudent(t, d2, newStudent(7, "99113301", 801, map[string]any{"firstName": "Sibling", "separate": true})); code != 201 {
		t.Fatalf("sibling: %d %+v", code, out)
	}
	if n := get[int](t, s.env, `select count(distinct fields->>'contactId') from app.crm_records where entity_type_id = 2 and id >= 90000000`); n != 2 {
		t.Fatalf("%d people", n)
	}
	if n := get[int](t, s.env, `select count(*) from app.audit_log where action = 'student.create' and actor_id is not null`); n < 5 {
		t.Fatalf("%d log rows", n)
	}
}

// Someone found by their e-mail gets the new phone staff typed (and the other way round); what they had stays.
func TestNewStudentKeepsANewPhoneOrEmail(t *testing.T) {
	s := openSaver(t, "")
	boss := s.person(t, "manager", 811, "d4mn")
	d2 := s.person(t, "staff", 812, "d2mn")
	code, out := s.addStudent(t, d2, newStudent(7, "99114401", 812, map[string]any{"email": "ways@example.com"}))
	if code != 201 {
		t.Fatalf("add: %d %+v", code, out)
	}
	contact := get[int64](t, s.env, `select (fields->>'contactId')::bigint from app.crm_records where entity_type_id = 2 and id = $1`, out.ID)
	values := func(field string) string {
		return get[string](t, s.env, `select string_agg(x->>'VALUE', ' ' order by n) from app.crm_records, jsonb_array_elements(fields->$2) with ordinality as e(x, n)
			where entity_type_id = 3 and id = $1`, contact, field)
	}
	s.mood("dead")
	if code, out := s.addStudent(t, boss, newStudent(5, "99114402", 811, map[string]any{"email": "ways@example.com", "contactId": contact})); code != 201 {
		t.Fatalf("second programme: %d %+v", code, out)
	}
	if got := values("PHONE"); got != "+97699114401 +97699114402" {
		t.Fatalf("phones: %s", got)
	}
	if got := values("EMAIL"); got != "ways@example.com" {
		t.Fatalf("e-mails: %s", got)
	}
	s.mood("")
	for range 5 {
		s.due(t)
		s.work(t)
	}
	if n := get[int](t, s.env, `select count(*) from app.crm_unsent`); n != 0 {
		t.Fatalf("%d changes still wait", n)
	}
	var c struct {
		PHONE []struct{ VALUE string }
	}
	if err := s.Deps.Bitrix.Call(t.Context(), "crm.contact.get", map[string]any{"id": get[int64](t, s.env, `select bitrix_id from app.crm_ids where own_id = $1`, contact)}, &c); err != nil || len(c.PHONE) != 2 {
		t.Fatalf("Bitrix24 has %+v (%v)", c, err)
	}
}
