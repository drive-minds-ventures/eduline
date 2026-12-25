package crmsync_test

import (
	encjson "encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

// The customer centre (crm/customers.go) on the made-up portal, whose chats and calls are deals of pipeline 1.

type customerOut struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Phone         string `json:"phone"`
	Kind          string `json:"kind"`
	UnknownSource string `json:"unknownSource"`
	StageID       string `json:"stageId"`
	WaitedMinutes int    `json:"waitedMinutes"`
	Late          bool   `json:"late"`
	TakenBy       string `json:"takenBy"`
	Mine          bool   `json:"mine"`
	Answers       struct {
		Service string `json:"service"`
	} `json:"answers"`
}

type customersOut struct {
	Side  string        `json:"side"`
	Items []customerOut `json:"items"`
	Old   int           `json:"old"`
}

func openCustomers(t *testing.T) saver {
	t.Helper()
	s := openSaver(t, "")
	t.Cleanup(func() { s.Exec(t, `delete from app.crm_application_facets where record_id >= 90000000`) }) // of students made here
	s.Exec(t, `truncate app.customer_intakes`)                                                            // the portal starts over with each test, its deals with the same numbers
	return s
}

func parsed[T any](t *testing.T, w *httptest.ResponseRecorder, code int) T {
	t.Helper()
	var out T
	if w.Code != code {
		t.Fatalf("%d %s, want %d", w.Code, w.Body, code)
	}
	if err := encjson.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (s saver) customers(t *testing.T, tok, side string) customersOut {
	t.Helper()
	return parsed[customersOut](t, s.Do(t, "GET", "/admin/v1/crm/customers?side="+side, tok, nil), 200)
}

func (s saver) deal(t *testing.T, id int64) map[string]any {
	t.Helper()
	var out struct {
		Item map[string]any `json:"item"`
	}
	if err := s.Deps.Bitrix.Call(t.Context(), "crm.item.get", map[string]any{"entityTypeId": 2, "id": id}, &out); err != nil {
		t.Fatal(err)
	}
	return out.Item
}

func (s saver) dealsIn(t *testing.T, category int, contact any) []map[string]any {
	t.Helper()
	var out struct {
		Items []map[string]any `json:"items"`
	}
	if err := s.Deps.Bitrix.Call(t.Context(), "crm.item.list", map[string]any{"entityTypeId": 2, "filter": map[string]any{"categoryId": category, "contactId": contact}}, &out); err != nil {
		t.Fatal(err)
	}
	return out.Items
}

func TestCustomersSides(t *testing.T) {
	s := openCustomers(t)
	mn := s.person(t, "staff", 901, "cc")
	seoul := s.person(t, "manager", 902, "d2kr")
	for tok, side := range map[string]string{mn: "mn", seoul: "kr"} {
		if l := s.customers(t, tok, ""); l.Side != side || len(l.Items) == 0 {
			t.Fatalf("own side: %+v, want %s", l, side)
		}
	}
	seen := map[int64]string{}
	unknown := 0
	old := 0
	for _, side := range []string{"mn", "kr"} {
		l := s.customers(t, mn, side)
		old += l.Old
		for _, c := range l.Items {
			if seen[c.ID] != "" {
				t.Errorf("%d is in both lists", c.ID)
			}
			seen[c.ID] = side
			if c.UnknownSource != "" {
				unknown++
				if side != "mn" {
					t.Errorf("an unknown source shows in %s, want mn", side)
				}
			}
		}
	}
	if unknown != 1 || old != 2 || len(seen) != 6 {
		t.Fatalf("unknown %d, old %d, now %d; want 1, 2, 6", unknown, old, len(seen))
	}
	// The old ones can be found, by name.
	type oldOut struct {
		Items []customerOut `json:"items"`
		Total int           `json:"total"`
	}
	all := parsed[oldOut](t, s.Do(t, "GET", "/admin/v1/crm/customers/old?side=mn", mn, nil), 200)
	if all.Total != 2 {
		t.Fatalf("old: %+v", all)
	}
	first, _, _ := strings.Cut(strings.TrimSpace(all.Items[0].Name), " ")
	if found := parsed[oldOut](t, s.Do(t, "GET", "/admin/v1/crm/customers/old?side=mn&q="+strings.ToLower(first), mn, nil), 200); found.Total < 1 || found.Total > 2 {
		t.Fatalf("search old %q: %+v", first, found)
	}
	if none := parsed[oldOut](t, s.Do(t, "GET", "/admin/v1/crm/customers/old?side=mn&q=zzzz", mn, nil), 200); none.Total != 0 {
		t.Fatalf("search old: %+v", none)
	}
	// A consultant has no customer list.
	if w := s.Do(t, "GET", "/admin/v1/crm/customers", s.person(t, "staff", 903, "d2mn"), nil); w.Code != 403 {
		t.Fatalf("a consultant: %d", w.Code)
	}
}

func TestCustomerHandedOver(t *testing.T) {
	s := openCustomers(t)
	tok, other := s.person(t, "staff", 911, "cc"), s.person(t, "staff", 912, "cc")
	s.person(t, "staff", 913, "d2mn")
	s.person(t, "staff", 914, "surgalt")
	at := func(id int64, action string) string { return fmt.Sprintf("/admin/v1/crm/customers/%d/%s", id, action) }
	list := s.customers(t, tok, "mn").Items
	if len(list) < 3 {
		t.Fatalf("%d waiting", len(list))
	}
	c := list[0]
	parsed[any](t, s.Do(t, "POST", at(c.ID, "take"), tok, map[string]any{}), 200)
	if w := s.Do(t, "POST", at(c.ID, "take"), other, map[string]any{}); w.Code != 409 || !strings.Contains(w.Body.String(), "already_taken") {
		t.Fatalf("two at once: %d %s", w.Code, w.Body)
	}
	parsed[any](t, s.Do(t, "PUT", at(c.ID, "answers"), tok, map[string]any{"service": "d2mn", "goal": "school", "byWhen": "2027 он", "note": "TOPIK 3"}), 200)
	if got := s.customers(t, tok, "mn").Items; !got[0].Mine || got[0].Answers.Service != "d2mn" {
		t.Fatalf("after the answers: %+v", got[0])
	}
	end := map[string]any{"service": "d2mn", "goal": "school", "byWhen": "2027 он", "note": "TOPIK 3", "outcome": "consult", "team": "d2mn", "consultantId": 914}
	if w := s.Do(t, "POST", at(c.ID, "finish"), tok, end); w.Code != 400 {
		t.Fatalf("another team's consultant: %d %s", w.Code, w.Body)
	}
	contact := s.deal(t, c.ID)["contactId"]
	before := len(s.dealsIn(t, 7, contact))
	end["consultantId"] = 913
	parsed[any](t, s.Do(t, "POST", at(c.ID, "finish"), tok, end), 200)
	s.due(t)
	s.work(t)
	if d := s.deal(t, c.ID); d["stageId"] != "C1:UC_FIUPZ1" {
		t.Fatalf("the chat is at %v", d["stageId"])
	}
	got := s.dealsIn(t, 7, contact)
	if len(got) != before+1 {
		t.Fatalf("%d deals in D2 Mongolia, want %d", len(got), before+1)
	}
	d := got[len(got)-1]
	if fmt.Sprint(d["assignedById"]) != "913" || !strings.Contains(fmt.Sprint(d["comments"]), "TOPIK 3") {
		t.Fatalf("the consultant's deal: %v %v", d["assignedById"], d["comments"])
	}
	if w := s.Do(t, "POST", at(c.ID, "finish"), tok, end); w.Code != 409 {
		t.Fatalf("finished twice: %d %s", w.Code, w.Body)
	}

	// Сургалт has no hand-over stage: the deal is made here, once.
	c = list[1]
	contact = s.deal(t, c.ID)["contactId"]
	before = len(s.dealsIn(t, 3, contact))
	parsed[any](t, s.Do(t, "POST", at(c.ID, "finish"), tok, map[string]any{"service": "surgalt", "outcome": "consult", "team": "surgalt", "consultantId": 914}), 200)
	for range 3 {
		s.due(t)
		s.work(t)
	}
	if d := s.deal(t, c.ID); d["stageId"] != "C1:WON" {
		t.Fatalf("the caller is at %v", d["stageId"])
	}
	if n := len(s.dealsIn(t, 3, contact)); n != before+1 {
		t.Fatalf("%d deals in Сургалт, want %d", n, before+1)
	}

	// Only a question.
	c = list[2]
	if w := s.Do(t, "POST", at(c.ID, "finish"), tok, map[string]any{"outcome": "question", "reason": "шалтгаангүй"}); w.Code != 400 {
		t.Fatalf("a made-up reason: %d", w.Code)
	}
	parsed[any](t, s.Do(t, "POST", at(c.ID, "finish"), tok, map[string]any{"outcome": "question", "reason": "Хариу өгөөгүй"}), 200)
	s.due(t)
	s.work(t)
	if d := s.deal(t, c.ID); d["stageId"] != "C1:LOSE" {
		t.Fatalf("no reply: %v", d["stageId"])
	}
	for _, x := range s.customers(t, tok, "mn").Items {
		if x.ID == list[0].ID || x.ID == list[1].ID || x.ID == list[2].ID {
			t.Errorf("%d is still listed", x.ID)
		}
	}
}

func TestCustomerMovedToOtherSide(t *testing.T) {
	s := openCustomers(t)
	tok := s.person(t, "staff", 921, "cc")
	for _, c := range s.customers(t, tok, "mn").Items {
		if c.UnknownSource == "" {
			continue
		}
		parsed[any](t, s.Do(t, "POST", fmt.Sprintf("/admin/v1/crm/customers/%d/side", c.ID), tok, map[string]any{"side": "kr"}), 200)
		for _, k := range s.customers(t, tok, "kr").Items {
			if k.ID == c.ID {
				return
			}
		}
	}
	t.Fatal("the person did not move to Seoul’s list")
}

func TestRegisterCustomer(t *testing.T) {
	s := openCustomers(t)
	tok := s.person(t, "staff", 931, "cc")
	s.person(t, "staff", 932, "d4mn")
	s.person(t, "staff", 933, "d2kr")
	body := func(more map[string]any) map[string]any {
		b := map[string]any{"side": "mn", "channel": "call", "firstName": "Customerclaude", "lastName": "Test", "phoneCountry": "976", "phone": "9911 7701",
			"service": "d4mn", "goal": "any", "note": "Хавар явна", "outcome": "consult", "team": "d4mn", "consultantId": 932}
		for k, v := range more {
			b[k] = v
		}
		return b
	}
	const path = "/admin/v1/crm/customers"
	if w := s.Do(t, "POST", path, tok, body(map[string]any{"team": "d2kr", "consultantId": 933})); w.Code != 400 {
		t.Fatalf("Mongolia to Seoul's team: %d", w.Code)
	}
	parsed[any](t, s.Do(t, "POST", path, tok, body(nil)), 201)
	if n := get[int](t, s.env, `select count(*) from app.crm_records where entity_type_id = 2 and fields->>'categoryId' = '5'
		and fields->>'assignedById' = '932' and fields->>'comments' like '%Хавар явна%'`); n != 1 {
		t.Fatalf("%d deals for the consultant, want 1", n)
	}
	// The same phone again: they are told who it is, and nothing is made.
	type answer struct {
		Created bool `json:"created"`
		Matches []struct {
			Programmes []struct {
				Consultant string `json:"consultant"`
			} `json:"programmes"`
		} `json:"matches"`
	}
	if out := parsed[answer](t, s.Do(t, "POST", path, tok, body(nil)), 200); out.Created || len(out.Matches) != 1 {
		t.Fatalf("again: %+v", out)
	}
	if out := parsed[answer](t, s.Do(t, "GET", path+"/lookup?phoneCountry=976&phone=99117701", tok, nil), 200); len(out.Matches) != 1 || len(out.Matches[0].Programmes) != 1 {
		t.Fatalf("lookup: %+v", out)
	}
	// Only a question: kept here, no student made.
	records := get[int](t, s.env, `select count(*) from app.crm_records`)
	parsed[any](t, s.Do(t, "POST", path, tok, body(map[string]any{"phone": "99117702", "firstName": "", "lastName": "", "outcome": "question", "team": "", "consultantId": 0, "reason": "Мэдээлэл аваад дууссан"})), 201)
	if n := get[int](t, s.env, `select count(*) from app.crm_records`); n != records {
		t.Fatalf("a question made %d records", n-records)
	}
	if n := get[int](t, s.env, `select count(*) from app.customer_intakes where phone = '+97699117702' and outcome = 'question' and closed_at is not null`); n != 1 {
		t.Fatalf("%d visits kept", n)
	}
	if w := s.Do(t, "GET", path+"/lookup?phoneCountry=976&phone=99117701", s.viewer(t), nil); w.Code != 403 {
		t.Fatalf("a viewer: %d", w.Code)
	}
}

func (s saver) viewer(t *testing.T) string {
	t.Helper()
	id, _ := s.SeedStaff(t, auth.RoleViewer)
	return s.Token(t, id)
}
