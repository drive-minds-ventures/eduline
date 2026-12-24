package crmsync_test

import (
	encjson "encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

// Handing a student over between consultants (crm/handovers.go).

type handoverRow struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Status  string `json:"status"`
	Student string `json:"student"`
	Phone   string `json:"phone"`
	Reply   string `json:"reply"`
	Signed  bool   `json:"signed"`
	CanOpen bool   `json:"canOpen"`
}

type handoverAnswer struct {
	ID       string        `json:"id"`
	Incoming []handoverRow `json:"incoming"`
	Outgoing []handoverRow `json:"outgoing"`
	Answers  []handoverRow `json:"answers"`
	History  []handoverRow `json:"history"`
	Matches  []struct {
		DealID     int64  `json:"dealId"`
		Student    string `json:"student"`
		CanOpen    bool   `json:"canOpen"`
		CanRequest bool   `json:"canRequest"`
		Pending    bool   `json:"pending"`
		Consultant struct {
			ID int64 `json:"id"`
		} `json:"consultant"`
	} `json:"matches"`
	Error struct {
		Code string `json:"code"`
	} `json:"error"`
}

func (s saver) hand(t *testing.T, tok, method, path string, body any, want int) handoverAnswer {
	t.Helper()
	w := s.Do(t, method, "/admin/v1/crm/handovers"+path, tok, body)
	if w.Code != want {
		t.Fatalf("%s %s: %d, want %d: %s", method, path, w.Code, want, w.Body)
	}
	var out handoverAnswer
	if w.Body.Len() > 0 {
		if err := encjson.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func (s saver) owner(t *testing.T, et int, id int64) string {
	t.Helper()
	return get[string](t, s.env, `select coalesce(fields->>'assignedById', fields->>'ASSIGNED_BY_ID') from app.crm_records where entity_type_id = $1 and id = $2`, et, id)
}

func (s saver) card2(t *testing.T, tok string, deal int64) int {
	t.Helper()
	return s.Do(t, "GET", fmt.Sprintf("/admin/v1/crm/record/2/%d", deal), tok, nil).Code
}

func openHandovers(t *testing.T, mode string) (s saver, bat, saraa, other, boss string) {
	t.Helper()
	s = openSaver(t, mode)
	s.Exec(t, `truncate app.student_handovers; delete from app.staff_todos; update app.staff_members set active = false where bitrix_user_id between 820 and 829`)
	return s, s.person(t, "staff", 821, "d2mn"), s.person(t, "staff", 822, "d2mn"), s.person(t, "staff", 823, "d4mn"), s.person(t, "manager", 824, "d2mn")
}

func TestHandoverOffer(t *testing.T) {
	for _, mode := range []string{"", "all"} {
		t.Run("save first "+mode, func(t *testing.T) {
			s, bat, saraa, other, _ := openHandovers(t, mode)
			_, made := s.addStudent(t, bat, newStudent(7, "99118801", 821, nil))
			deal := made.ID
			contact := get[int64](t, s.env, `select (fields->>'contactId')::bigint from app.crm_records where entity_type_id = 2 and id = $1`, deal)
			s.Exec(t, `insert into app.staff_todos (bitrix_user_id, entity_type_id, item_id, title, text, source) values (821, 2, $1, 'x', 'y', 'form:test')`, deal)
			// The student uses the app and has written to Bat, who read it.
			student, _ := s.SeedStudent(t, "Newclaude", "Test7")
			batID := get[string](t, s.env, `select account_id::text from app.staff_members where bitrix_user_id = 821 and active`)
			saraaID := get[string](t, s.env, `select account_id::text from app.staff_members where bitrix_user_id = 822 and active`)
			s.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id = $1`, contact)
			s.Exec(t, `update app.students set bitrix_contact_id = $2, bitrix_deal_id = $3 where account_id = $1`, student, contact, deal)
			conv := get[string](t, s.env, `insert into app.conversations (student_id, program, consultant_id, routing_deal_id) values ($1, 'handover', $2, $3) returning id::text`, student, batID, deal)
			s.Exec(t, `insert into app.conversation_reads (conversation_id, account_id, last_read_id) values ($1, $2, 41)`, conv, batID)

			offer := map[string]any{"kind": "offer", "dealId": deal, "toUser": 822, "note": "Танай сурагч уу?"}
			s.hand(t, saraa, "POST", "", offer, 403) // not hers to give
			s.hand(t, bat, "POST", "", map[string]any{"kind": "direct", "dealId": deal, "toUser": 822}, 403)
			s.hand(t, bat, "POST", "", map[string]any{"kind": "offer", "dealId": deal, "toUser": 823}, 400) // another team
			id := s.hand(t, bat, "POST", "", offer, 201).ID
			if e := s.hand(t, bat, "POST", "", offer, 409).Error.Code; e != "already_pending" {
				t.Fatal(e)
			}

			in := s.hand(t, saraa, "GET", "", nil, 200).Incoming
			if len(in) != 1 || in[0].ID != id || in[0].Student != "Test7 Newclaude" || in[0].Phone != "+97699118801" || in[0].CanOpen {
				t.Fatalf("incoming: %+v", in)
			}
			if out := s.hand(t, bat, "GET", "", nil, 200); len(out.Outgoing) != 1 || len(out.Incoming) != 0 {
				t.Fatalf("outgoing: %+v", out)
			}
			if out := s.hand(t, other, "GET", "", nil, 200); len(out.Incoming)+len(out.Outgoing)+len(out.History) != 0 {
				t.Fatalf("another team sees it: %+v", out)
			}
			s.hand(t, other, "POST", "/"+id+"/accept", nil, 404)
			s.hand(t, bat, "POST", "/"+id+"/accept", nil, 404) // the one who asks can't answer
			if s.card2(t, saraa, deal) != 403 {
				t.Fatal("she opens the card before accepting")
			}
			s.hand(t, saraa, "POST", "/"+id+"/accept", nil, 200)
			s.hand(t, saraa, "POST", "/"+id+"/accept", nil, 409)
			s.run(t)

			if s.owner(t, 2, deal) != "822" || s.owner(t, 3, contact) != "822" {
				t.Fatalf("owner: deal %s, contact %s", s.owner(t, 2, deal), s.owner(t, 3, contact))
			}
			if a, b := s.card2(t, saraa, deal), s.card2(t, bat, deal); a != 200 || b != 403 {
				t.Fatalf("cards: %d %d", a, b)
			}
			if n := get[int](t, s.env, `select count(*) from app.staff_todos where bitrix_user_id = 822 and item_id = $1 and done_at is null`, deal); n != 1 {
				t.Fatalf("%d to-dos moved", n)
			}
			if got := get[string](t, s.env, `select c.consultant_id::text || ' ' || r.last_read_id from app.conversations c
				join app.conversation_reads r on r.conversation_id = c.id and r.account_id = c.consultant_id where c.id = $1`, conv); got != saraaID+" 41" {
				t.Fatalf("chat: %s", got)
			}
			out := s.hand(t, bat, "GET", "", nil, 200)
			if len(out.Answers) != 1 || out.Answers[0].Status != "accepted" || len(out.Outgoing) != 0 {
				t.Fatalf("answer: %+v", out)
			}
			s.hand(t, bat, "POST", "/"+id+"/seen", nil, 204)
			if out := s.hand(t, bat, "GET", "", nil, 200); len(out.Answers) != 0 || len(out.History) != 1 {
				t.Fatalf("after reading: %+v", out)
			}
			// Bitrix24 has it too.
			for range 3 {
				s.due(t)
				s.work(t)
			}
			var got struct {
				Item map[string]any `json:"item"`
			}
			bitrixID := get[int64](t, s.env, `select coalesce((select bitrix_id from app.crm_ids where own_id = $1), $1)`, deal)
			if err := s.Deps.Bitrix.Call(t.Context(), "crm.item.get", map[string]any{"entityTypeId": 2, "id": bitrixID}, &got); err != nil || fmt.Sprint(got.Item["assignedById"]) != "822" {
				t.Fatalf("Bitrix24: %v %v", got.Item["assignedById"], err)
			}
		})
	}
}

func TestHandoverRequest(t *testing.T) {
	s, bat, saraa, other, boss := openHandovers(t, "all")
	_, made := s.addStudent(t, bat, newStudent(7, "99118802", 821, nil))
	deal := made.ID

	s.hand(t, saraa, "POST", "/find", map[string]any{"contact": "9911"}, 400)
	if m := s.hand(t, saraa, "POST", "/find", map[string]any{"contact": "99118899"}, 200).Matches; len(m) != 0 {
		t.Fatalf("found nobody's phone: %+v", m)
	}
	m := s.hand(t, saraa, "POST", "/find", map[string]any{"contact": "9911 8802"}, 200).Matches
	if len(m) != 1 || m[0].DealID != deal || m[0].Student != "T…" || m[0].CanOpen || !m[0].CanRequest || m[0].Consultant.ID != 821 {
		t.Fatalf("match: %+v", m)
	}
	if m := s.hand(t, other, "POST", "/find", map[string]any{"contact": "99118802"}, 200).Matches; len(m) != 1 || m[0].CanRequest {
		t.Fatalf("another team: %+v", m)
	}
	ask := map[string]any{"kind": "request", "dealId": deal, "contact": "99118802"}
	s.hand(t, saraa, "POST", "", map[string]any{"kind": "request", "dealId": deal, "contact": "99118899"}, 404) // a guessed deal
	s.hand(t, other, "POST", "", ask, 403)
	id := s.hand(t, saraa, "POST", "", ask, 201).ID
	if in := s.hand(t, bat, "GET", "", nil, 200).Incoming; len(in) != 1 || in[0].Student != "Test7 Newclaude" || !in[0].CanOpen {
		t.Fatalf("Bat: %+v", in)
	}
	s.hand(t, bat, "POST", "/"+id+"/decline", map[string]any{"reply": "Миний сурагч"}, 204)
	a := s.hand(t, saraa, "GET", "", nil, 200).Answers
	if len(a) != 1 || a[0].Status != "declined" || a[0].Reply != "Миний сурагч" || a[0].Student != "T…" {
		t.Fatalf("declined: %+v", a)
	}
	if s.owner(t, 2, deal) != "821" {
		t.Fatal("declined, but moved")
	}

	// Taken back, asked again, and overtaken by the manager.
	id = s.hand(t, saraa, "POST", "", ask, 201).ID
	s.hand(t, saraa, "POST", "/"+id+"/cancel", nil, 204)
	id = s.hand(t, saraa, "POST", "", ask, 201).ID
	s.edit2(t, boss, deal, map[string]any{"ASSIGNED_BY_ID": 824})
	if e := s.hand(t, bat, "POST", "/"+id+"/accept", nil, 409).Error.Code; e != "outdated" {
		t.Fatal(e)
	}
	if s.owner(t, 2, deal) != "824" {
		t.Fatal("an outdated answer moved the student")
	}
	s.hand(t, boss, "POST", "", map[string]any{"kind": "direct", "dealId": deal, "toUser": 822}, 201)
	if s.owner(t, 2, deal) != "822" {
		t.Fatal("the manager's change")
	}
	if out := s.hand(t, boss, "GET", "", nil, 200); len(out.History) != 4 || out.History[0].Kind != "direct" {
		t.Fatalf("the manager's history: %+v", out.History)
	}
}

func (s saver) edit2(t *testing.T, tok string, deal int64, fields map[string]any) {
	t.Helper()
	if w := s.Do(t, "PATCH", fmt.Sprintf("/admin/v1/crm/record/2/%d", deal), tok, map[string]any{"fields": fields}); w.Code != 200 {
		t.Fatalf("edit: %d %s", w.Code, w.Body)
	}
}

// The bonus of a contract signed before the handover stays with the one who had the student, also when finance reads the
// deal only afterwards; one signed after it is the new consultant's.
func TestHandoverBonus(t *testing.T) {
	s, bat, saraa, _, _ := openHandovers(t, "all")
	s.Exec(t, `delete from app.fin_contracts where source = 'bitrix'`)
	accountant, _ := s.SeedStaff(t, auth.RoleAdmin)
	money := s.Token(t, accountant)
	give := func(phone string, before bool) int64 {
		_, made := s.addStudent(t, bat, newStudent(7, phone, 821, nil))
		won := func() {
			s.Exec(t, `update app.crm_records set fields = fields || jsonb_build_object('stageId', 'C7:WON', 'movedTime', $2::text) where entity_type_id = 2 and id = $1`,
				made.ID, time.Now().Format(time.RFC3339))
		}
		if before {
			won()
			s.Exec(t, `update app.crm_records set fields = fields || jsonb_build_object('movedTime', $2::text) where entity_type_id = 2 and id = $1`,
				made.ID, time.Now().Add(-time.Hour).Format(time.RFC3339))
		}
		id := s.hand(t, bat, "POST", "", map[string]any{"kind": "offer", "dealId": made.ID, "toUser": 822}, 201).ID
		s.hand(t, saraa, "POST", "/"+id+"/accept", nil, 200)
		if !before {
			time.Sleep(1100 * time.Millisecond) // movedTime has whole seconds
			won()
		}
		return made.ID
	}
	signed, later := give("99118803", true), give("99118804", false)
	if w := s.Do(t, "POST", "/admin/v1/finance/contracts/sync", money, nil); w.Code != 200 {
		t.Fatalf("sync: %d %s", w.Code, w.Body)
	}
	for deal, want := range map[int64]int64{signed: 821, later: 822} {
		if got := get[int64](t, s.env, `select bitrix_user_id from app.fin_contracts where bitrix_deal_id = $1`, deal); got != want {
			t.Errorf("deal %d counts for %d, want %d", deal, got, want)
		}
	}
	if !get[bool](t, s.env, `select signed from app.student_handovers where deal_id = $1`, signed) {
		t.Error("not marked as signed")
	}
}
