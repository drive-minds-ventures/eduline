package crm_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

type choiceOut struct {
	ID            string  `json:"id"`
	Rank          int     `json:"rank"`
	PageID        *string `json:"pageId"`
	ProgramName   *string `json:"programName"`
	Status        string  `json:"status"`
	DeclineReason *string `json:"declineReason"`
	Slot          *int    `json:"slot"`
	School        struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
	} `json:"school"`
}

type choicesOut struct {
	Max     int         `json:"max"`
	Choices []choiceOut `json:"choices"`
}

type cardChoicesOut struct {
	Max     int         `json:"max"`
	InApp   bool        `json:"inApp"`
	Blocked string      `json:"blocked"`
	Choices []choiceOut `json:"choices"`
	Slots   []struct {
		N      int    `json:"n"`
		School string `json:"school"`
		Major  string `json:"major"`
	} `json:"slots"`
}

var slotSchools = []string{"UF_CRM_1785406192", "UF_CRM_1785639619", "UF_CRM_1785639651", "UF_CRM_1785639689", "UF_CRM_1785639714"}

// A student picks universities in the app; their consultant approves one (written into the deal's first free school
// slot, or Бусад + the name when the slot's list doesn't have it) and declines another.
func TestSchoolChoices(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	open := []string{"C7:NEW", "C7:PREPARATION", "C7:UC_5TDJ46"}
	deal := e.find(t, admin, "entityTypeId=2&categoryId=7", func(r rowOut) bool { return slices.Contains(open, r.StageID) && r.ContactID != nil })
	e.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id = $1`, *deal.ContactID)
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d", deal.ID)
	clear := map[string]any{}
	for _, f := range slotSchools {
		clear[f] = ""
	}
	clear["UF_CRM_1789722943"], clear["UF_CRM_1789722957"], clear["UF_CRM_1795444427"], clear["UF_CRM_1795444442"] = "", "", "", ""
	if r := e.do(t, "PATCH", path, admin, map[string]any{"fields": clear}); r.Code != 200 {
		t.Fatalf("clear slots: %d %s", r.Code, r.Body)
	}

	sid, _ := e.SeedStudent(t, "Сарнай", "Бат")
	e.Exec(t, `update app.students set bitrix_contact_id = $2, bitrix_deal_id = $3, bitrix_status = 'matched', group_id = 'higher' where account_id = $1`,
		sid, *deal.ContactID, deal.ID)
	stu := e.Token(t, sid)

	// The student's list: empty, then three universities in order; Inha with its first programme.
	if l := decode[choicesOut](t, e.do(t, "GET", "/v1/school-choices", stu, nil), 200); len(l.Choices) != 0 || l.Max != 3 {
		t.Fatalf("start: %+v", l)
	}
	zero := 0
	put := func(want int, choices ...map[string]any) *choicesOut {
		t.Helper()
		rec := e.do(t, "PUT", "/v1/school-choices", stu, map[string]any{"choices": choices})
		if want != 200 {
			if rec.Code != want {
				t.Fatalf("put: %d, want %d: %s", rec.Code, want, rec.Body)
			}
			return nil
		}
		l := decode[choicesOut](t, rec, 200)
		return &l
	}
	l := put(200, map[string]any{"pageId": "u-inha-university", "programIndex": zero},
		map[string]any{"pageId": "u-korea-university"}, map[string]any{"pageId": "u-yonsei-university"})
	if len(l.Choices) != 3 || l.Choices[0].School.Slug != "inha-university" || l.Choices[0].ProgramName == nil || l.Choices[2].Rank != 3 {
		t.Fatalf("three: %+v", l.Choices)
	}
	for _, c := range l.Choices {
		if c.Status != "pending" {
			t.Fatalf("new choices wait: %+v", c)
		}
	}
	inha, korea, yonsei := l.Choices[0], l.Choices[1], l.Choices[2]

	// Bad lists: six, twice the same, an unknown page or programme.
	six := []map[string]any{}
	for _, p := range []string{"u-inha-university", "u-korea-university", "u-yonsei-university", "u-sogang-university", "u-ajou-university", "u-kookmin-university"} {
		six = append(six, map[string]any{"pageId": p})
	}
	put(400, six...)
	put(400, map[string]any{"pageId": "u-korea-university"}, map[string]any{"id": korea.ID})
	put(400, map[string]any{"pageId": "u-nowhere"})
	put(400, map[string]any{"pageId": "u-korea-university", "programIndex": 100000})
	// Staff tokens can't use the student's routes.
	if r := e.do(t, "GET", "/v1/school-choices", admin, nil); r.Code != 403 {
		t.Fatalf("staff on student route: %d", r.Code)
	}

	// The consultant's card shows the list and the deal's free slots.
	card := decode[cardChoicesOut](t, e.do(t, "GET", path+"/school-choices", admin, nil), 200)
	if !card.InApp || card.Max != 3 || card.Blocked != "" || len(card.Choices) != 3 || len(card.Slots) != 5 || card.Slots[0].School != "" {
		t.Fatalf("card: %+v", card)
	}

	// Approve Inha (in the demo list) → slot 1 with the programme as the major; Korea University (not in the list) →
	// slot 2 as Бусад with its name.
	ap := decode[struct {
		Slot int `json:"slot"`
	}](t, e.do(t, "POST", path+"/school-choices/"+inha.ID+"/approve", admin, nil), 200)
	if ap.Slot != 1 {
		t.Fatalf("inha slot: %d", ap.Slot)
	}
	ap = decode[struct {
		Slot int `json:"slot"`
	}](t, e.do(t, "POST", path+"/school-choices/"+korea.ID+"/approve", admin, nil), 200)
	if ap.Slot != 2 {
		t.Fatalf("korea slot: %d", ap.Slot)
	}
	if r := decode[errOut](t, e.do(t, "POST", path+"/school-choices/"+korea.ID+"/approve", admin, nil), 409); r.Error.Code != "already_approved" {
		t.Fatalf("twice: %+v", r)
	}
	c := e.card(t, admin, 2, deal.ID)
	if c.Values["UF_CRM_1789722943"] != *inha.ProgramName || c.Values["UF_CRM_1795444442"] != "Korea University" {
		t.Fatalf("deal after approving: major %v, other %v", c.Values["UF_CRM_1789722943"], c.Values["UF_CRM_1795444442"])
	}
	card = decode[cardChoicesOut](t, e.do(t, "GET", path+"/school-choices", admin, nil), 200)
	if card.Slots[0].School != "Inha University" || card.Slots[1].School != "Korea University" {
		t.Fatalf("slots after approving: %+v", card.Slots)
	}

	// Decline Yonsei with a reason; approved choices can't be declined.
	dec := decode[choicesOut](t, e.do(t, "POST", path+"/school-choices/"+yonsei.ID+"/decline", admin, map[string]any{"reason": "TOPIK 4 хэрэгтэй"}), 200)
	if y := dec.Choices[2]; y.Status != "declined" || y.DeclineReason == nil || *y.DeclineReason != "TOPIK 4 хэрэгтэй" {
		t.Fatalf("declined: %+v", y)
	}
	if r := decode[errOut](t, e.do(t, "POST", path+"/school-choices/"+inha.ID+"/decline", admin, nil), 409); r.Error.Code != "already_approved" {
		t.Fatalf("decline approved: %+v", r)
	}
	// Approvals open the document box (the university's documents are on it), the decline the list.
	var approved, declined int
	if err := e.Pool.QueryRow(t.Context(), `select count(*) filter (where data->>'route' = '/documents'),
		count(*) filter (where data->>'route' = '/my-schools') from app.notifications where account_id = $1`, sid).Scan(&approved, &declined); err != nil {
		t.Fatal(err)
	}
	if approved != 2 || declined != 1 {
		t.Fatalf("alerts: %d to the box, %d to the list", approved, declined)
	}

	// Choosing a programme of a university already in the list changes that entry: the declined Yonsei gets a
	// programme and waits for the consultant again, in the same place and with the same id.
	l = put(200, map[string]any{"id": inha.ID}, map[string]any{"id": korea.ID}, map[string]any{"pageId": "u-yonsei-university", "programIndex": zero})
	if y := l.Choices[2]; len(l.Choices) != 3 || y.ID != yonsei.ID || y.Status != "pending" || y.ProgramName == nil || y.DeclineReason != nil {
		t.Fatalf("yonsei with a programme: %+v", l.Choices)
	}
	// The same university twice in one list; an approved university with another programme.
	put(400, map[string]any{"pageId": "u-sogang-university"}, map[string]any{"pageId": "u-sogang-university", "programIndex": zero})
	one := 1
	put(409, map[string]any{"pageId": "u-inha-university", "programIndex": one}, map[string]any{"id": korea.ID}, map[string]any{"id": yonsei.ID})

	// The student reorders and drops Yonsei; an approved one can't be dropped.
	l = put(200, map[string]any{"id": korea.ID}, map[string]any{"id": inha.ID}, map[string]any{"pageId": "u-sogang-university"})
	if len(l.Choices) != 3 || l.Choices[0].ID != korea.ID || l.Choices[0].Status != "approved" || l.Choices[0].Slot == nil || *l.Choices[0].Slot != 2 ||
		l.Choices[2].Status != "pending" {
		t.Fatalf("reordered: %+v", l.Choices)
	}
	sogang := l.Choices[2]
	put(409, map[string]any{"id": korea.ID})

	// Sogang was chosen as a university; choosing one of its programmes fills in that entry (no second Sogang).
	l = put(200, map[string]any{"id": korea.ID}, map[string]any{"id": inha.ID}, map[string]any{"pageId": "u-sogang-university", "programIndex": zero})
	if len(l.Choices) != 3 || l.Choices[2].ID != sogang.ID || l.Choices[2].ProgramName == nil {
		t.Fatalf("sogang with a programme: %+v", l.Choices)
	}

	// The Mongolia contract is for three. An app that knows only five still saves a fourth, but it can't be approved.
	l = put(200, map[string]any{"id": korea.ID}, map[string]any{"id": inha.ID}, map[string]any{"id": sogang.ID}, map[string]any{"pageId": "u-ajou-university"})
	if len(l.Choices) != 4 || l.Max != 3 {
		t.Fatalf("a fourth: %+v", l)
	}
	decode[map[string]any](t, e.do(t, "POST", path+"/school-choices/"+sogang.ID+"/approve", admin, nil), 200)
	if r := decode[errOut](t, e.do(t, "POST", path+"/school-choices/"+l.Choices[3].ID+"/approve", admin, nil), 409); r.Error.Code != "slots_full" {
		t.Fatalf("approve a fourth: %+v", r)
	}
	e.Exec(t, `update app.students set apply_from = 'kr' where account_id = $1`, sid)
	if l := decode[choicesOut](t, e.do(t, "GET", "/v1/school-choices", stu, nil), 200); l.Max != 5 {
		t.Fatalf("from Korea: %d", l.Max)
	}

	// A deal at 4.1 Гэрээ байгуулах or later: its contract is made from the slots, so nothing more is written to them.
	late := e.find(t, admin, "entityTypeId=2&categoryId=7", func(r rowOut) bool {
		return slices.Contains([]string{"C7:PREPAYMENT_INVOICE", "C7:EXECUTING", "C7:WON"}, r.StageID) && r.ContactID != nil
	})
	e.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id = $1`, *late.ContactID)
	lateStudent, _ := e.SeedStudent(t, "Тэмүүлэн", "Ган")
	e.Exec(t, `update app.students set bitrix_contact_id = $2, bitrix_deal_id = $3, bitrix_status = 'matched' where account_id = $1`,
		lateStudent, *late.ContactID, late.ID)
	var lateChoice string
	if err := e.Pool.QueryRow(t.Context(), `insert into app.student_school_choices (student_id, rank, school_id, page_id)
		select $1, 1, school_id, id from app.school_pages where id = 'u-inha-university' returning id::text`, lateStudent).Scan(&lateChoice); err != nil {
		t.Fatal(err)
	}
	latePath := fmt.Sprintf("/admin/v1/crm/record/2/%d/school-choices", late.ID)
	if card := decode[cardChoicesOut](t, e.do(t, "GET", latePath, admin, nil), 200); card.Blocked != "contract_started" || len(card.Choices) != 1 {
		t.Fatalf("card at %s: %+v", late.StageID, card)
	}
	if r := decode[errOut](t, e.do(t, "POST", latePath+"/"+lateChoice+"/approve", admin, nil), 409); r.Error.Code != "contract_started" {
		t.Fatalf("approve at %s: %+v", late.StageID, r)
	}

	// Someone else's choice can't be reached from this card.
	other, _ := e.SeedStudent(t, "Болд", "Дорж")
	var foreign string
	if err := e.Pool.QueryRow(t.Context(), `insert into app.student_school_choices (student_id, rank, school_id, page_id)
		select $1, 1, school_id, id from app.school_pages where id = 'u-sogang-university' returning id::text`, other).Scan(&foreign); err != nil {
		t.Fatal(err)
	}
	if r := e.do(t, "POST", path+"/school-choices/"+foreign+"/decline", admin, nil); r.Code != 404 {
		t.Fatalf("foreign choice: %d", r.Code)
	}
}
