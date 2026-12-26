package crm_test

import (
	"fmt"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

// addItem makes a card on the demo portal.
func (e env) addItem(t *testing.T, et int, fields map[string]any) int64 {
	t.Helper()
	var out struct {
		Item struct {
			ID int64 `json:"id"`
		} `json:"item"`
	}
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.add", map[string]any{"entityTypeId": et, "fields": fields}, &out); err != nil {
		t.Fatal(err)
	}
	e.forget(t, out.Item.ID)
	t.Cleanup(func() { e.forget(t, out.Item.ID) })
	return out.Item.ID
}

// forget: the demo portal starts over with each test and gives the same ids again; the test database keeps what it had.
func (e env) forget(t *testing.T, id int64) {
	for _, q := range []string{`delete from app.crm_own_values where deal_id = $1`, `delete from app.korea_terms where item_id = $1`,
		`delete from app.student_services where item_id = $1`, `delete from app.paper_batches b using app.paper_batch_items i where i.batch_id = b.id and i.item_id = $1`} {
		e.Exec(t, q, id)
	}
}

func (e env) contact(t *testing.T, name string) int64 {
	t.Helper()
	var id int64
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.contact.add", map[string]any{"fields": map[string]any{"NAME": name, "LAST_NAME": "Тест"}}, &id); err != nil {
		t.Fatal(err)
	}
	e.Exec(t, `delete from app.student_services where contact_id = $1`, id)
	t.Cleanup(func() { e.Exec(t, `delete from app.student_services where contact_id = $1`, id) })
	return id
}

func (e env) stageOf(t *testing.T, et int, id int64) string {
	t.Helper()
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	return e.card(t, admin, et, id).StageID
}

type serviceOut struct {
	ID, Kind, Status, Currency string
	Amount                     *float64
	ConfirmedAt                *time.Time
	PaidOutOn                  *string
	Free                       bool
	Student                    string
}

type translationsOut struct {
	Rows, NotGiven []struct {
		DealID  int64 `json:"dealId"`
		Status  string
		Student string
		CanEdit bool `json:"canEdit"`
		Opens   *struct {
			EntityTypeID int `json:"entityTypeId"`
		}
	}
}

func refused(t *testing.T, r *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if got := decode[errOut](t, r, status).Error.Code; got != code {
		t.Fatalf("refused with %q, want %q", got, code)
	}
}

// The documents team's page, the Seoul sheet's column and the 1050/33 card say the same thing.
func TestTranslationStatusAndStageAgree(t *testing.T) {
	e := openDemo(t)
	contact := e.contact(t, "Орчуулга")
	deal := e.addItem(t, 2, map[string]any{"title": "translation", "categoryId": 9, "stageId": "C9:WON", "contactId": contact})
	card := e.addItem(t, 1050, map[string]any{"title": "translation", "categoryId": 33, "stageId": "DT1050_33:NEW", "contactId": contact, "parentId2": deal})
	_, _, docs := e.staff(t, auth.RoleConsultant, "staff", "docs")
	_, _, other := e.staff(t, auth.RoleConsultant, "staff", "surgalt")
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d2kr")
	path := fmt.Sprintf("/admin/v1/crm/translations/%d", deal)
	status := func(tok string) (string, bool) {
		l := decode[translationsOut](t, e.do(t, "GET", "/admin/v1/crm/translations", tok, nil), 200)
		waiting := false
		for _, x := range l.NotGiven {
			waiting = waiting || x.DealID == deal
		}
		for _, x := range l.Rows {
			if x.DealID == deal {
				if x.Opens == nil || x.Opens.EntityTypeID != 1050 {
					t.Fatalf("the documents team opens the card, not the deal: %+v", x.Opens)
				}
				return x.Status, waiting
			}
		}
		return "", waiting
	}
	if s, waiting := status(docs); s != "" || !waiting {
		t.Fatalf("a student gathering papers: status %q, not handed over %v", s, waiting)
	}
	if r := e.do(t, "PATCH", path, other, map[string]any{"status": "met"}); r.Code != 403 {
		t.Fatalf("the training team set a status: %d", r.Code)
	}
	refused(t, e.do(t, "PATCH", path, docs, map[string]any{"status": "lost"}), 400, "bad_value")
	decode[map[string]any](t, e.do(t, "PATCH", path, docs, map[string]any{"status": "waiting", "note": "диплом"}), 200)
	if s, waiting := status(docs); s != "waiting" || waiting {
		t.Fatalf("handed over: status %q, not handed over %v", s, waiting)
	}
	if s := e.stageOf(t, 1050, card); s != "DT1050_33:NEW" {
		t.Fatalf("waiting moved the card to %s", s)
	}
	decode[map[string]any](t, e.do(t, "PATCH", path, docs, map[string]any{"status": "doing"}), 200)
	if s := e.stageOf(t, 1050, card); s != "DT1050_33:UC_T0Q802" {
		t.Fatalf("translating: card at %s", s)
	}
	// Typed in the Seoul team's sheet.
	decode[map[string]any](t, e.do(t, "PATCH", fmt.Sprintf("/admin/v1/crm/own/%d", deal), boss, map[string]any{"fields": map[string]any{"OWN_TR_STATUS": "ready"}}), 200)
	if s, _ := status(docs); s != "ready" || e.stageOf(t, 1050, card) != "DT1050_33:UC_XU3GY2" {
		t.Fatalf("ready in the sheet: page %q, card %s", s, e.stageOf(t, 1050, card))
	}
	// A status set back is a correction of the page; the card stays.
	decode[map[string]any](t, e.do(t, "PATCH", path, docs, map[string]any{"status": "waiting"}), 200)
	if s := e.stageOf(t, 1050, card); s != "DT1050_33:UC_XU3GY2" {
		t.Fatalf("set back: card at %s", s)
	}
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	decode[map[string]any](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/1050/%d/stage", card), admin, map[string]any{"stageId": "DT1050_33:SUCCESS", "force": true, "reason": "test"}), 200)
	if s, _ := status(docs); s != "sent" {
		t.Fatalf("the card moved to sent; the page says %q", s)
	}
	decode[map[string]any](t, e.do(t, "PATCH", path, docs, map[string]any{"status": ""}), 200)
	if s, _ := status(docs); s != "" {
		t.Fatalf("taken off the list: %q", s)
	}
}

type parcelsOut struct {
	Open []struct {
		ItemID int64 `json:"itemId"`
		School string
		Ready  bool
	}
	Batches []struct {
		ID, Tracking string
		ReceivedOn   *string `json:"receivedOn"`
		Items        []struct {
			ItemID      int64 `json:"itemId"`
			School      string
			ForwardedOn *string `json:"forwardedOn"`
		}
	}
	CanSend, CanReceive bool
}

func TestPapersGoToSeoulInOneParcel(t *testing.T) {
	e := openDemo(t)
	contact := e.contact(t, "Илгээмж")
	deal := e.addItem(t, 2, map[string]any{"title": "parcel", "categoryId": 7, "stageId": "C7:WON", "contactId": contact})
	one := e.addItem(t, 1046, map[string]any{"title": "parcel 1", "categoryId": 25, "stageId": "DT1046_25:UC_67QD00", "contactId": contact, "parentId2": deal, "UF_CRM_11_1785406270": 3701})
	two := e.addItem(t, 1046, map[string]any{"title": "parcel 2", "categoryId": 25, "stageId": "DT1046_25:UC_67QD00", "contactId": contact, "parentId2": deal, "UF_CRM_11_1785406270": 3902})
	_, _, docs := e.staff(t, auth.RoleConsultant, "staff", "docs")
	_, _, seoul := e.staff(t, auth.RoleConsultant, "staff", "d2kr")
	_, _, cc := e.staff(t, auth.RoleConsultant, "staff", "cc")
	const base = "/admin/v1/crm/paper-batches"
	list := func(tok string) parcelsOut { return decode[parcelsOut](t, e.do(t, "GET", base, tok, nil), 200) }
	if r := e.do(t, "GET", base, cc, nil); r.Code != 403 {
		t.Fatalf("customer center reads the parcels: %d", r.Code)
	}
	open := list(docs)
	if n := slices.IndexFunc(open.Open, func(x struct {
		ItemID int64 `json:"itemId"`
		School string
		Ready  bool
	}) bool {
		return x.ItemID == one
	}); n < 0 || !open.Open[n].Ready || !open.CanSend || open.CanReceive {
		t.Fatalf("ready to send: %+v", open)
	}
	body := map[string]any{"items": []any{map[string]any{"entityTypeId": 1046, "itemId": one}, map[string]any{"entityTypeId": 1046, "itemId": two}}, "carrier": "EMS", "tracking": "TEST-1", "sentOn": "2026-12-20"}
	if r := e.do(t, "POST", base, seoul, body); r.Code != 403 {
		t.Fatalf("Seoul sends: %d", r.Code)
	}
	sent := decode[struct {
		ID       string   `json:"id"`
		NotMoved []string `json:"notMoved"`
	}](t, e.do(t, "POST", base, docs, body), 200)
	if len(sent.NotMoved) != 0 {
		t.Fatalf("cards left behind: %v", sent.NotMoved)
	}
	if s := e.stageOf(t, 1046, one); s == "DT1046_25:UC_67QD00" {
		t.Fatal("the card didn't move on")
	}
	refused(t, e.do(t, "POST", base, docs, body), 409, "changed")

	path := base + "/" + sent.ID
	at := func() (received *string, forwarded map[int64]bool, schools map[int64]string) {
		forwarded, schools = map[int64]bool{}, map[int64]string{}
		for _, b := range list(seoul).Batches {
			if b.ID == sent.ID {
				received = b.ReceivedOn
				for _, x := range b.Items {
					forwarded[x.ItemID], schools[x.ItemID] = x.ForwardedOn != nil, x.School
				}
			}
		}
		return
	}
	_, _, schools := at()
	if len(schools) != 2 || schools[one] == schools[two] {
		t.Fatalf("schools: %v", schools)
	}
	forward := map[string]any{"school": schools[one], "date": "2026-12-24"}
	refused(t, e.do(t, "POST", path+"/forward", seoul, forward), 409, "changed") // not received yet
	if r := e.do(t, "POST", path+"/received", docs, map[string]any{"date": "2026-12-23"}); r.Code != 403 {
		t.Fatalf("Ulaanbaatar marks it received: %d", r.Code)
	}
	decode[map[string]any](t, e.do(t, "POST", path+"/received", seoul, map[string]any{"date": "2026-12-23"}), 200)
	decode[map[string]any](t, e.do(t, "POST", path+"/forward", seoul, forward), 200)
	received, forwarded, _ := at()
	if received == nil || *received != "2026-12-23" || !forwarded[one] || forwarded[two] {
		t.Fatalf("after sending one school's: received %v, forwarded %v", received, forwarded)
	}
	refused(t, e.do(t, "POST", path+"/received", seoul, map[string]any{"date": ""}), 409, "changed") // some papers left already
}

func TestServiceMoney(t *testing.T) {
	e := openDemo(t)
	contact := e.contact(t, "Үйлчилгээ")
	meBx := int64(7311)
	card := e.addItem(t, 1046, map[string]any{"title": "service", "categoryId": 25, "stageId": "DT1046_25:UC_67QD00", "contactId": contact, "assignedById": meBx})
	consID, _, cons := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, consID, meBx)
	_, _, accMN := e.staff(t, auth.RoleConsultant, "accountant", "acc_mn")
	_, _, accKR := e.staff(t, auth.RoleConsultant, "accountant", "acc_kr")
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "mgmt")
	_, _, docs := e.staff(t, auth.RoleConsultant, "staff", "docs")
	const base = "/admin/v1/crm/services"
	add := func(tok string, body map[string]any) *httptest.ResponseRecorder {
		body["entityTypeId"], body["itemId"] = 1046, card
		return e.do(t, "POST", base, tok, body)
	}
	if r := add(docs, map[string]any{"kind": "course"}); r.Code != 403 {
		t.Fatalf("documents added a service: %d", r.Code)
	}
	fee := decode[serviceOut](t, add(cons, map[string]any{"kind": "app_fee", "amount": 80000}), 200)
	if fee.Currency != "KRW" || *fee.Amount != 80000 || fee.Status != "wanted" {
		t.Fatalf("application fee: %+v", fee)
	}
	refused(t, add(cons, map[string]any{"kind": "app_fee"}), 409, "exists")
	visa := decode[serviceOut](t, add(cons, map[string]any{"kind": "visa_seoul"}), 200)
	if visa.Amount == nil || *visa.Amount != 100000 || visa.Currency != "KRW" {
		t.Fatalf("visa through Seoul: %+v", visa)
	}
	path := base + "/" + fee.ID
	yes := map[string]any{"confirmed": true}
	refused(t, e.do(t, "POST", path+"/confirm", cons, yes), 403, "forbidden")
	refused(t, e.do(t, "POST", path+"/confirm", accMN, yes), 403, "forbidden") // won is Seoul's
	refused(t, e.do(t, "POST", path+"/paid-out", accKR, map[string]any{"date": "2026-12-24"}), 403, "forbidden")
	waiting := func(tok string) (confirm, pay bool) {
		l := decode[map[string][]serviceOut](t, e.do(t, "GET", base, tok, nil), 200)
		is := func(s serviceOut) bool { return s.ID == fee.ID }
		return slices.ContainsFunc(l["confirm"], is), slices.ContainsFunc(l["pay"], is)
	}
	if c, _ := waiting(accKR); !c {
		t.Fatal("the Seoul accountant doesn't see it")
	}
	if c, _ := waiting(accMN); c {
		t.Fatal("the Mongolian accountant sees won")
	}
	if c, p := waiting(cons); c || p {
		t.Fatal("a consultant is asked for money")
	}
	if s := decode[serviceOut](t, e.do(t, "POST", path+"/confirm", accKR, yes), 200); s.ConfirmedAt == nil {
		t.Fatal("not confirmed")
	}
	refused(t, e.do(t, "PATCH", path, cons, map[string]any{"amount": 1}), 409, "confirmed")
	refused(t, e.do(t, "PATCH", path, cons, map[string]any{"status": "cancelled"}), 409, "confirmed")
	refused(t, e.do(t, "POST", path+"/confirm", accKR, map[string]any{"confirmed": false}), 400, "reason_required")
	if c, p := waiting(boss); c || !p {
		t.Fatalf("director: confirm %v, pay %v", c, p)
	}
	if s := decode[serviceOut](t, e.do(t, "POST", path+"/paid-out", boss, map[string]any{"date": "2026-12-24"}), 200); s.PaidOutOn == nil || s.Status != "done" {
		t.Fatalf("paid to the university: %+v", s)
	}
	refused(t, e.do(t, "POST", path+"/confirm", accKR, map[string]any{"confirmed": false, "reason": "алдаа"}), 409, "paid_out")

	type journeyOut struct {
		CanEdit  bool `json:"canEdit"`
		Money    bool `json:"money"`
		Services []serviceOut
	}
	if j := decode[journeyOut](t, e.do(t, "GET", fmt.Sprintf("/admin/v1/crm/journey/1046/%d", card), cons, nil), 200); !j.CanEdit || !j.Money || len(j.Services) != 2 {
		t.Fatalf("the card: %+v", j)
	}
	// The documents team reads the card at this step, without its money.
	if j := decode[journeyOut](t, e.do(t, "GET", fmt.Sprintf("/admin/v1/crm/journey/1046/%d", card), docs, nil), 200); j.CanEdit || j.Money || slices.ContainsFunc(j.Services, func(s serviceOut) bool { return s.Amount != nil }) {
		t.Fatalf("documents see money: %+v", j)
	}
}

func TestPickupsAreGroupedByLanding(t *testing.T) {
	e := openDemo(t)
	e.Exec(t, `delete from app.student_services where kind = 'pickup'`)
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d4mn")
	_, _, fr := e.staff(t, auth.RoleConsultant, "staff", "fr")
	_, _, cons := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	first := time.Now().Add(72 * time.Hour).Truncate(time.Hour)
	ids := []string{}
	for i, after := range []time.Duration{0, 2 * time.Hour, 9 * time.Hour, -1} {
		contact := e.contact(t, fmt.Sprintf("Нислэг%d", i))
		card := e.addItem(t, 1042, map[string]any{"title": "flight", "categoryId": 41, "stageId": "DT1042_41:NEW", "contactId": contact})
		body := map[string]any{"entityTypeId": 1042, "itemId": card, "kind": "pickup", "area": "seoul", "flightNo": "OM301"}
		if after >= 0 {
			body["arrivesAt"] = first.Add(after).Format(time.RFC3339)
		}
		s := decode[serviceOut](t, e.do(t, "POST", "/admin/v1/crm/services", boss, body), 200)
		if !s.Free {
			t.Fatal("the D4 contract includes a pick-up in Seoul")
		}
		ids = append(ids, s.ID)
		if i == 0 { // the card's own fields say so too
			_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
			if v := e.card(t, admin, 1042, card).Values; fmt.Sprint(v["UF_CRM_9_1788082718"]) != "1737" || v["UF_CRM_9_1788082690"] != "OM301" {
				t.Fatalf("card: %v %v", v["UF_CRM_9_1788082718"], v["UF_CRM_9_1788082690"])
			}
		}
	}
	type arrivalsOut struct {
		Groups []struct {
			Run *struct {
				ID, Driver string
				Going      bool
			}
			Students []serviceOut
		}
		NoFlight  []serviceOut `json:"noFlight"`
		CanDecide bool         `json:"canDecide"`
	}
	get := func(tok string) arrivalsOut {
		return decode[arrivalsOut](t, e.do(t, "GET", "/admin/v1/crm/arrivals", tok, nil), 200)
	}
	a := get(cons)
	if len(a.Groups) != 2 || len(a.Groups[0].Students) != 2 || len(a.Groups[1].Students) != 1 || len(a.NoFlight) != 1 || a.CanDecide {
		t.Fatalf("groups: %+v", a)
	}
	run := map[string]any{"services": ids[:2], "going": true, "driver": "Жолооч", "driverPhone": "010", "cost": 90000}
	if r := e.do(t, "POST", "/admin/v1/crm/arrivals/runs", cons, run); r.Code != 403 {
		t.Fatalf("a consultant decides: %d", r.Code)
	}
	decode[map[string]any](t, e.do(t, "POST", "/admin/v1/crm/arrivals/runs", fr, run), 200)
	refused(t, e.do(t, "POST", "/admin/v1/crm/arrivals/runs", boss, run), 409, "changed") // decided by someone else meanwhile
	a = get(fr)
	if a.Groups[0].Run == nil || !a.Groups[0].Run.Going || a.Groups[0].Run.Driver != "Жолооч" || a.Groups[0].Students[0].Status != "doing" {
		t.Fatalf("decided: %+v", a.Groups)
	}
	decode[map[string]any](t, e.do(t, "DELETE", "/admin/v1/crm/arrivals/runs/"+a.Groups[0].Run.ID, fr, nil), 200)
	if a = get(fr); a.Groups[0].Run != nil || a.Groups[0].Students[0].Status != "wanted" {
		t.Fatalf("undone: %+v", a.Groups)
	}
}

func TestTermsWarnBeforeTheLegalLimit(t *testing.T) {
	e := openDemo(t)
	contact := e.contact(t, "Улирал")
	card := e.addItem(t, 1042, map[string]any{"title": "terms", "categoryId": 43, "stageId": "DT1042_43:UC_F7CJBG", "contactId": contact})
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d4mn")
	type alert struct {
		Kind, Level string
		ID          int64
		Term        int
	}
	mine := func() *alert {
		for _, a := range decode[[]alert](t, e.do(t, "GET", "/admin/v1/crm/journey-alerts?team=d4mn", boss, nil), 200) {
			if a.ID == card && a.Kind == "attendance" {
				return &a
			}
		}
		return nil
	}
	term := func(n int) string { return fmt.Sprintf("/admin/v1/crm/terms/%d/%d", card, n) }
	for _, x := range []struct {
		attendance float64
		level      string
	}{{85, ""}, {79, "warn"}, {74, "urgent"}, {69, "legal"}} {
		decode[map[string]any](t, e.do(t, "PUT", term(5), boss, map[string]any{"attendance": x.attendance}), 200)
		a := mine()
		if (a == nil) != (x.level == "") || (a != nil && (a.Level != x.level || a.Term != 5)) {
			t.Fatalf("%v%%: %+v, want %q", x.attendance, a, x.level)
		}
	}
	decode[map[string]any](t, e.do(t, "POST", term(5)+"/contacted", boss, map[string]any{"note": "ээжтэй ярьсан"}), 200)
	if a := mine(); a != nil {
		t.Fatalf("still asked after the family was told: %+v", a)
	}
	// A lower figure later asks again; term 5 has no Bitrix24 fields, and the card still goes on to term 6.
	decode[map[string]any](t, e.do(t, "PUT", term(5), boss, map[string]any{"attendance": 60, "passed": true}), 200)
	if a := mine(); a == nil {
		t.Fatal("a new attendance must ask again")
	}
	if s := e.stageOf(t, 1042, card); s != "DT1042_43:UC_HV72R8" {
		t.Fatalf("after term 5: %s", s)
	}
	refused(t, e.do(t, "PUT", term(5), boss, map[string]any{"attendance": 160}), 400, "bad_value")
	if r := e.do(t, "PUT", term(9), boss, map[string]any{}); r.Code != 400 {
		t.Fatalf("term 9: %d", r.Code)
	}
}

func TestLanguageStudentGoesOnToADegreeOnce(t *testing.T) {
	e := openDemo(t)
	contact := e.contact(t, "Шилжих")
	card := e.addItem(t, 1042, map[string]any{"title": "to degree", "categoryId": 43, "stageId": "DT1042_43:NEW", "contactId": contact})
	e.Exec(t, `delete from app.crm_extras where entity_type_id = 1042 and item_id = $1`, card)
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d4mn")
	_, _, docs := e.staff(t, auth.RoleConsultant, "staff", "docs")
	path := fmt.Sprintf("/admin/v1/crm/flow/d4/%d/to-d2", card)
	type out struct {
		DealID   int64 `json:"dealId"`
		Existing bool  `json:"existing"`
	}
	if r := e.do(t, "POST", path, docs, map[string]any{}); r.Code != 403 {
		t.Fatalf("documents: %d", r.Code)
	}
	a := decode[out](t, e.do(t, "POST", path, boss, map[string]any{}), 200)
	b := decode[out](t, e.do(t, "POST", path, boss, map[string]any{}), 200)
	if a.DealID == 0 || a.Existing || b.DealID != a.DealID || !b.Existing {
		t.Fatalf("first %+v, again %+v", a, b)
	}
	if s := e.stageOf(t, 2, a.DealID); s != "C9:UC_GUHVWY" {
		t.Fatalf("the degree deal is at %s", s)
	}
	if s := e.stageOf(t, 1042, card); s != "DT1042_43:NEW" {
		t.Fatalf("the language card moved to %s", s)
	}
	// The university deal came to nothing and was closed; a term later the student decides again.
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.update", map[string]any{"entityTypeId": 2, "id": a.DealID, "fields": map[string]any{"stageId": "C9:UC_3PNRTD"}}, nil); err != nil {
		t.Fatal(err)
	}
	c := decode[out](t, e.do(t, "POST", path, boss, map[string]any{}), 200)
	if c.DealID == a.DealID || c.Existing {
		t.Fatalf("a closed deal is given back: %+v", c)
	}
}

// The Mongolian pipelines have the contact-later list Seoul has.
func TestCallBackLaterInMongolia(t *testing.T) {
	e := openDemo(t)
	for _, x := range []struct {
		team              string
		cat               int
		from, later, back string
	}{{"d2mn", 7, "C7:PREPARATION", "C7:UC_V03C74", "C7:PREPARATION"}, {"d4mn", 5, "C5:UC_8O3XVR", "C5:LOSE", "C5:UC_8O3XVR"}} {
		deal := e.addItem(t, 2, map[string]any{"title": "later", "categoryId": x.cat, "stageId": x.from, "contactId": e.contact(t, "Дараа")})
		_, _, boss := e.staff(t, auth.RoleConsultant, "manager", x.team)
		path := fmt.Sprintf("/admin/v1/crm/flow/deal/%d", deal)
		body := map[string]any{"reason": "Цэрэгт явна", "date": "2027-03-01"}
		if r := e.do(t, "POST", path+"/later", boss, body); r.Code == 422 {
			fill := map[string]any{}
			for _, code := range decode[errOut](t, r, 422).Error.Missing {
				fill[code] = "ТЕСТ"
			}
			fill["UF_CRM_1785660288"] = 1 // Хариуцсан зөвлөх: a person
			body["fields"] = fill
			decode[map[string]any](t, e.do(t, "POST", path+"/later", boss, body), 200)
		} else {
			decode[map[string]any](t, r, 200)
		}
		if s := e.stageOf(t, 2, deal); s != x.later {
			t.Fatalf("%s: at %s", x.team, s)
		}
		l := decode[struct {
			Later []struct {
				ID   int64
				Date *string
			}
		}](t, e.do(t, "GET", fmt.Sprintf("/admin/v1/crm/flow/kr/followups?pipeline=%d", x.cat), boss, nil), 200)
		if !slices.ContainsFunc(l.Later, func(d struct {
			ID   int64
			Date *string
		}) bool {
			return d.ID == deal && d.Date != nil && *d.Date == "2027-03-01"
		}) {
			t.Fatalf("%s: not on the list: %+v", x.team, l.Later)
		}
		decode[map[string]any](t, e.do(t, "POST", path+"/revive", boss, map[string]any{"to": "consult"}), 200)
		if s := e.stageOf(t, 2, deal); s != x.back {
			t.Fatalf("%s: revived to %s", x.team, s)
		}
	}
}

// The registration fee is good for a year: the consultant hears of it before it runs out, while the student is on the way.
func TestRegistrationFeeYear(t *testing.T) {
	e := openDemo(t)
	contact := e.contact(t, "Хураамж")
	deal := e.addItem(t, 2, map[string]any{"title": "fee year", "categoryId": 7, "stageId": "C7:WON", "contactId": contact})
	card := e.addItem(t, 1046, map[string]any{"title": "fee year", "categoryId": 25, "stageId": "DT1046_25:UC_DGBEVJ", "contactId": contact, "parentId2": deal})
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d2mn")
	type fee struct {
		DaysLeft int  `json:"daysLeft"`
		Warn     bool `json:"warn"`
	}
	for _, x := range []struct {
		ago  int
		warn bool
	}{{100, false}, {340, true}} {
		on := time.Now().AddDate(0, 0, -x.ago).Format(time.DateOnly)
		decode[map[string]any](t, e.do(t, "PATCH", fmt.Sprintf("/admin/v1/crm/own/%d", deal), boss, map[string]any{"fields": map[string]any{"OWN_SIGNED": on}}), 200)
		j := decode[struct{ Fee *fee }](t, e.do(t, "GET", fmt.Sprintf("/admin/v1/crm/journey/1046/%d", card), boss, nil), 200)
		if j.Fee == nil || j.Fee.Warn != x.warn {
			t.Fatalf("%d days ago: %+v", x.ago, j.Fee)
		}
		alerts := decode[[]struct {
			Kind string
			ID   int64
		}](t, e.do(t, "GET", "/admin/v1/crm/journey-alerts?team=d2mn", boss, nil), 200)
		if got := slices.ContainsFunc(alerts, func(a struct {
			Kind string
			ID   int64
		}) bool {
			return a.ID == deal && a.Kind == "fee_year"
		}); got != x.warn {
			t.Fatalf("%d days ago: on the home page %v", x.ago, got)
		}
	}
}

// A manager who gives a reason is let past the missing fields in the actions too, not only in a plain stage move:
// taking a student back from the contact-later list, and confirming the fee. A consultant still fills them in first.
func TestManagerGoesOnInTheActions(t *testing.T) {
	e := openDemo(t)
	why := map[string]any{"force": true, "reason": "Цэргээс ирсэн"}
	for _, x := range []struct {
		name, team    string
		cat           int
		from, action  string
		to            string
		consultantToo bool
	}{
		{"back from the list", "d2mn", 7, "C7:UC_V03C74", "revive", "C7:UC_5TDJ46", true},
		{"back from the list, D4", "d4mn", 5, "C5:LOSE", "revive", "C5:UC_ACIQ3T", true},
		{"fee paid", "d2mn", 7, "C7:EXECUTING", "fee-paid", "C7:WON", false},
	} {
		deal := e.addItem(t, 2, map[string]any{"title": x.name, "categoryId": x.cat, "stageId": x.from, "opportunity": 100000, "currencyId": "MNT", "contactId": e.contact(t, "Буцаж"), "assignedById": 31})
		path := fmt.Sprintf("/admin/v1/crm/flow/deal/%d/%s", deal, x.action)
		_, _, boss := e.staff(t, auth.RoleConsultant, "manager", x.team)
		if x.consultantToo {
			own, _, tok := e.staff(t, auth.RoleConsultant, "staff", x.team)
			e.Exec(t, `update app.staff_members set bitrix_user_id = 31 where account_id = $1`, own)
			refused(t, e.do(t, "POST", path, tok, why), 422, "missing_fields")
			e.Exec(t, `update app.staff_members set bitrix_user_id = null where account_id = $1`, own)
		}
		refused(t, e.do(t, "POST", path, boss, map[string]any{}), 422, "missing_fields")
		decode[map[string]any](t, e.do(t, "POST", path, boss, why), 200)
		if s := e.stageOf(t, 2, deal); s != x.to {
			t.Fatalf("%s: at %s", x.name, s)
		}
	}
}
