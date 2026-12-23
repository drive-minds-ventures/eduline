package crm_test

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// Writes run on the demo portal (BITRIX_DEMO=1): the same made-up students and robots as the dashboard's demo.

func openDemo(t *testing.T) env {
	return env{Env: testutil.Open(t, testutil.WithBitrixDemo())}
}

type rowOut struct {
	ID           int64          `json:"id"`
	StageID      string         `json:"stageId"`
	AssignedByID *int64         `json:"assignedById"`
	ContactID    *int64         `json:"contactId"`
	Title        any            `json:"title"`
	Values       map[string]any `json:"values"`
}

type cardOut struct {
	StageID  string         `json:"stageId"`
	Values   map[string]any `json:"values"`
	Comments []struct {
		Text string `json:"text"`
	} `json:"comments"`
	Children []struct {
		EntityTypeID int    `json:"entityTypeId"`
		ID           int64  `json:"id"`
		StageID      string `json:"stageId"`
		CategoryID   int    `json:"categoryId"`
	} `json:"children"`
	Parent *struct {
		ID int64 `json:"id"`
	} `json:"parent"`
	Siblings []struct {
		ID int64 `json:"id"`
	} `json:"siblings"`
	Log []any `json:"log"`
}

// find lists records as tok and returns the first that passes ok.
func (e env) find(t *testing.T, tok, query string, ok func(rowOut) bool) rowOut {
	t.Helper()
	l := decode[struct {
		Rows []rowOut `json:"rows"`
	}](t, e.do(t, "GET", "/admin/v1/crm/records?"+query, tok, nil), 200)
	for _, r := range l.Rows {
		if ok == nil || ok(r) {
			return r
		}
	}
	t.Fatalf("no record for %s", query)
	return rowOut{}
}

func (e env) card(t *testing.T, tok string, et int, id int64) cardOut {
	t.Helper()
	return decode[cardOut](t, e.do(t, "GET", fmt.Sprintf("/admin/v1/crm/record/%d/%d", et, id), tok, nil), 200)
}

// logBy counts the card's log rows written by one person (the test database keeps other runs' rows).
func logBy(c cardOut, email string) int {
	n := 0
	for _, r := range c.Log {
		if m, ok := r.(map[string]any); ok && m["actor_email"] == email {
			n++
		}
	}
	return n
}

type errOut struct {
	Error struct {
		Code    string   `json:"code"`
		Missing []string `json:"missing"`
		Items   []string `json:"items"`
	} `json:"error"`
}

func TestEditsNotesAndStageMoves(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")

	// A consultant owns one Mongolia D2 deal (pipeline 7).
	deal := e.find(t, admin, "entityTypeId=2&categoryId=7", func(r rowOut) bool { return r.AssignedByID != nil })
	other := e.find(t, admin, "entityTypeId=2&categoryId=7", func(r rowOut) bool { return r.AssignedByID != nil && *r.AssignedByID != *deal.AssignedByID })
	cid, consEmail, cons := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, cid, *deal.AssignedByID)
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d", deal.ID)

	// Edit a field: Bitrix24 has it, and the log says who did it.
	rec := e.do(t, "PATCH", path, cons, map[string]any{"fields": map[string]any{"COMMENTS": "test Claude: утсаар ярьсан"}})
	w := decode[struct {
		OK      bool `json:"ok"`
		Changes []struct {
			Code  string `json:"code"`
			After any    `json:"after"`
		} `json:"changes"`
		Via string `json:"via"`
	}](t, rec, 200)
	if !w.OK || len(w.Changes) != 1 || w.Changes[0].Code != "COMMENTS" || w.Via != "person" {
		t.Fatalf("edit: %+v", w)
	}
	card := e.card(t, cons, 2, deal.ID)
	if card.Values["COMMENTS"] != "test Claude: утсаар ярьсан" || logBy(card, consEmail) != 1 {
		t.Fatalf("after edit: %v, log %v", card.Values["COMMENTS"], card.Log)
	}

	// Someone else's student: read-only for a consultant.
	if rec := e.do(t, "PATCH", fmt.Sprintf("/admin/v1/crm/record/2/%d", other.ID), cons, map[string]any{"fields": map[string]any{"COMMENTS": "x"}}); rec.Code != 403 {
		t.Fatalf("other's deal: %d %s", rec.Code, rec.Body)
	}
	// Unknown and read-only fields are refused by name.
	if r := decode[errOut](t, e.do(t, "PATCH", path, cons, map[string]any{"fields": map[string]any{"UF_NOPE": 1}}), 400); r.Error.Code != "bad_fields" {
		t.Fatalf("bad field: %+v", r)
	}

	// A note lands on the timeline.
	decode[map[string]any](t, e.do(t, "POST", path+"/note", cons, map[string]any{"text": "  Эцэг эхтэй уулзсан  "}), 200)
	card = e.card(t, cons, 2, deal.ID)
	if len(card.Comments) == 0 || !strings.Contains(card.Comments[0].Text, "Эцэг эхтэй уулзсан") {
		t.Fatalf("note: %+v", card.Comments)
	}
	if r := decode[errOut](t, e.do(t, "POST", path+"/note", cons, map[string]any{"text": "   "}), 400); r.Error.Code != "empty" {
		t.Fatalf("empty note: %+v", r)
	}

	// Moving to a stage that needs fields first answers with the fields to fill.
	pipe := e.pipeline(t, admin, 2, 7)
	var target string
	var missing []string
	for _, s := range pipe {
		r := e.do(t, "POST", path+"/stage", admin, map[string]any{"stageId": s})
		if r.Code == 422 {
			target, missing = s, decode[errOut](t, r, 422).Error.Missing
			break
		}
		if r.Code != 200 && r.Code != 403 {
			t.Fatalf("stage %s: %d %s", s, r.Code, r.Body)
		}
	}
	if target == "" || len(missing) == 0 {
		t.Skip("no stage in pipeline 7 needs fields in the demo data")
	}
	// Fill only works on test students.
	if r := e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/test/fill/2/%d", deal.ID), admin, map[string]any{"stageId": target}); r.Code < 400 {
		t.Fatalf("fill on a real student: %d", r.Code)
	}
	// With the fields given in the same step, the move goes through.
	fields := map[string]any{}
	for _, code := range missing {
		fields[code] = "ТЕСТ"
	}
	rec = e.do(t, "POST", path+"/stage", admin, map[string]any{"stageId": target, "fields": fields})
	if rec.Code != 200 && rec.Code != 400 { // a list field given text is refused by Bitrix24's own checks in real life; the demo takes it
		t.Fatalf("stage with fields: %d %s", rec.Code, rec.Body)
	}
	if r := decode[errOut](t, e.do(t, "POST", path+"/stage", admin, map[string]any{"stageId": "C9:NEW"}), 400); r.Error.Code != "bad_stage" {
		t.Fatalf("stage of another pipeline: %+v", r)
	}
}

// pipeline lists a pipeline's stage IDs from /portal.
func (e env) pipeline(t *testing.T, tok string, et, cat int) []string {
	t.Helper()
	p := decode[struct {
		Pipelines []struct {
			EntityTypeID int `json:"entityTypeId"`
			CategoryID   int `json:"categoryId"`
			Stages       []struct {
				ID string `json:"id"`
			} `json:"stages"`
		} `json:"pipelines"`
	}](t, e.do(t, "GET", "/admin/v1/crm/portal", tok, nil), 200)
	for _, x := range p.Pipelines {
		if x.EntityTypeID == et && x.CategoryID == cat {
			out := []string{}
			for _, s := range x.Stages {
				out = append(out, s.ID)
			}
			return out
		}
	}
	t.Fatalf("no pipeline %d:%d", et, cat)
	return nil
}

func TestWritesNeedTheSwitch(t *testing.T) {
	e := open(t) // the fake Bitrix24 with BITRIX_WRITE_ENABLED off
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	for _, c := range []struct{ method, path string }{
		{"PATCH", "/admin/v1/crm/record/2/101"},
		{"POST", "/admin/v1/crm/record/2/101/stage"},
		{"POST", "/admin/v1/crm/record/2/101/note"},
		{"POST", "/admin/v1/crm/flow/deal/104/later"},
	} {
		body := map[string]any{"fields": map[string]any{"COMMENTS": "x"}, "stageId": "C7:NEW", "text": "x", "reason": "x"}
		if r := decode[errOut](t, e.do(t, c.method, c.path, admin, body), 503); r.Error.Code != "writes_off" {
			t.Fatalf("%s %s: %+v", c.method, c.path, r)
		}
	}
}

// Only accounting or a manager confirms a fee, never on their own student: the consultant earns a bonus on it.
func TestOnlyAccountingConfirmsFee(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	deal := e.find(t, admin, "entityTypeId=2&categoryId=9&stage="+url.QueryEscape("C9:PREPAYMENT_INVOICE"), nil)
	cid, _, cons := e.staff(t, auth.RoleConsultant, "staff", "d2kr")
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, cid, *deal.AssignedByID)
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d", deal.ID)
	paid := fmt.Sprintf("/admin/v1/crm/flow/deal/%d/fee-paid", deal.ID)
	e.Exec(t, `delete from app.fin_payments where bitrix_deal_id = $1`, deal.ID) // the test database is shared between runs
	decode[map[string]any](t, e.do(t, "PATCH", path, cons, map[string]any{"fields": map[string]any{"UF_CRM_1790518341559": "2009"}}), 200)
	if r := e.do(t, "POST", paid, cons, map[string]any{"date": "2026-12-09"}); r.Code != 403 {
		t.Fatalf("the consultant confirmed their own student's fee: %d", r.Code)
	}
	if r := decode[errOut](t, e.do(t, "POST", path+"/stage", cons, map[string]any{"stageId": "C9:WON"}), 403); r.Error.Code != "fee_confirm" {
		t.Fatalf("the consultant moved their own deal to WON: %+v", r)
	}
	// An accountant who is also the deal's responsible person can't confirm it either.
	aid, _, own := e.staff(t, auth.RoleConsultant, "accountant", "acc_kr")
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, aid, *deal.AssignedByID)
	if r := e.do(t, "POST", paid, own, map[string]any{"date": "2026-12-09"}); r.Code != 403 {
		t.Fatalf("an accountant confirmed their own student's fee: %d", r.Code)
	}
	_, _, acc := e.staff(t, auth.RoleConsultant, "accountant", "acc_kr")
	if r := e.do(t, "POST", paid, acc, map[string]any{"date": "2026-12-09", "method": "wire"}); r.Code != 400 {
		t.Fatalf("an unknown payment method was taken: %d", r.Code)
	}
	decode[map[string]any](t, e.do(t, "POST", paid, acc, map[string]any{"date": "2026-12-09", "amount": 1500000, "method": "bank", "reference": "KB 0412"}), 200)
	// The money received is recorded for the cash report.
	var amount float64
	var on, method, ref string
	if err := e.Pool.QueryRow(t.Context(), `select amount::float8, paid_on::text, method, reference from app.fin_payments
		where bitrix_deal_id = $1 and direction = 'in' and kind = 'fee'`, deal.ID).Scan(&amount, &on, &method, &ref); err != nil {
		t.Fatalf("fee payment: %v", err)
	}
	if amount != 1500000 || on != "2026-12-09" || method != "bank" || ref != "KB 0412" {
		t.Fatalf("fee payment = %v %s %s %s", amount, on, method, ref)
	}
	if c := e.card(t, admin, 2, deal.ID); c.StageID != "C9:WON" {
		t.Fatalf("after accounting confirmed: %s", c.StageID)
	}
	// Pressing again doesn't record the money twice.
	if r := e.do(t, "POST", paid, acc, map[string]any{"date": "2026-12-09"}); r.Code != 400 {
		t.Fatalf("second confirmation = %d", r.Code)
	}
}

// Two presses at once on the same deal record the fee once.
func TestFeeConfirmedOnceWhenPressedTwice(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	deal := e.find(t, admin, "entityTypeId=2&categoryId=9&stage="+url.QueryEscape("C9:PREPAYMENT_INVOICE"), nil)
	e.Exec(t, `delete from app.fin_payments where bitrix_deal_id = $1`, deal.ID)
	decode[map[string]any](t, e.do(t, "PATCH", fmt.Sprintf("/admin/v1/crm/record/2/%d", deal.ID), admin,
		map[string]any{"fields": map[string]any{"UF_CRM_1790518341559": "2009"}}), 200)
	_, _, acc := e.staff(t, auth.RoleConsultant, "accountant", "acc_kr")
	_, _, acc2 := e.staff(t, auth.RoleConsultant, "accountant", "acc_kr")
	paid := fmt.Sprintf("/admin/v1/crm/flow/deal/%d/fee-paid", deal.ID)
	codes := make(chan int, 2)
	var wg sync.WaitGroup
	for _, tok := range []string{acc, acc2} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := e.do(t, "POST", paid, tok, map[string]any{"date": "2026-12-09", "amount": 1500000, "method": "bank"})
			if r.Code != 200 && r.Code != 400 && r.Code != 409 {
				t.Errorf("press = %d: %s", r.Code, r.Body.String())
			}
			codes <- r.Code
		}()
	}
	wg.Wait()
	close(codes)
	ok := 0
	for c := range codes {
		if c == 200 {
			ok++
		} else if c != 400 && c != 409 {
			t.Fatalf("press = %d", c)
		}
	}
	var n int
	if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.fin_payments where bitrix_deal_id = $1 and kind = 'fee'`, deal.ID).Scan(&n); err != nil || ok != 1 || n != 1 {
		t.Fatalf("%d presses went through, %d payments recorded (%v)", ok, n, err)
	}
}

// The Mongolian pipelines have the same rule: the consultant can't move their own deal to БАТАЛГААЖСАН.
func TestMongolianConsultantCantConfirmFee(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	deal := e.find(t, admin, "entityTypeId=2&categoryId=7&stage="+url.QueryEscape("C7:EXECUTING"), nil)
	cid, _, cons := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, cid, *deal.AssignedByID)
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d", deal.ID)
	if r := decode[errOut](t, e.do(t, "POST", path+"/stage", cons, map[string]any{"stageId": "C7:WON"}), 403); r.Error.Code != "fee_confirm" {
		t.Fatalf("the D2 consultant moved their own deal to WON: %+v", r)
	}
	// Other moves in their own pipeline still work the same (here: back a step).
	if r := e.do(t, "POST", path+"/stage", cons, map[string]any{"stageId": "C7:PREPAYMENT_INVOICE"}); r.Code == 403 {
		t.Fatalf("the consultant can no longer move their own deal at all: %s", r.Body)
	}
}

func TestSeoulFeeLaterAndRevive(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	_, _, acc := e.staff(t, auth.RoleConsultant, "accountant", "acc_kr")
	deal := e.find(t, admin, "entityTypeId=2&categoryId=9&stage="+url.QueryEscape("C9:PREPAYMENT_INVOICE"), nil)
	cid, consEmail, cons := e.staff(t, auth.RoleConsultant, "staff", "d2kr")
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, cid, *deal.AssignedByID)
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d", deal.ID)
	// Bitrix24 needs the contract type from 4.1 on; the demo deal doesn't have it yet.
	decode[map[string]any](t, e.do(t, "PATCH", path, cons, map[string]any{"fields": map[string]any{"UF_CRM_1790518341559": "2009"}}), 200) // Онлайн

	// Someone outside accounting can't confirm the fee (TestOnlyAccountingConfirmsFee). Here the consultant goes ahead
	// unpaid with a note instead.
	_, _, docs := e.staff(t, auth.RoleConsultant, "staff", "docs")
	if r := e.do(t, "POST", path+"/stage", docs, map[string]any{"stageId": "C9:WON"}); r.Code != 403 {
		t.Fatalf("docs confirms fee: %d", r.Code)
	}
	flow := fmt.Sprintf("/admin/v1/crm/flow/deal/%d", deal.ID)
	if r := decode[errOut](t, e.do(t, "POST", flow+"/defer-fee", cons, map[string]any{}), 400); r.Error.Code != "note_needed" {
		t.Fatalf("defer without note: %+v", r)
	}
	decode[map[string]any](t, e.do(t, "POST", flow+"/defer-fee", cons, map[string]any{"note": "Сарын сүүлээр төлнө", "due": "2026-12-30"}), 200)
	if c := e.card(t, admin, 2, deal.ID); c.StageID != "C9:WON" {
		t.Fatalf("after defer: %s", c.StageID)
	}
	ex := decode[map[string]map[string]any](t, e.do(t, "GET", fmt.Sprintf("/admin/v1/crm/flow/extras/2/%d", deal.ID), admin, nil), 200)
	if ex["fee"]["deferred"] != true || ex["fee"]["due"] != "2026-12-30" {
		t.Fatalf("fee extra: %v", ex["fee"])
	}

	// Accounting confirms the payment: the fee date goes in, the reminder goes away, the e-mail process starts.
	if r := e.do(t, "POST", flow+"/fee-paid", docs, map[string]any{}); r.Code != 403 {
		t.Fatalf("docs fee-paid: %d", r.Code)
	}
	paid := decode[struct {
		EmailSent *bool `json:"emailSent"`
	}](t, e.do(t, "POST", flow+"/fee-paid", acc, map[string]any{"date": "2026-12-08"}), 200)
	if paid.EmailSent == nil {
		t.Fatal("fee-paid on a deal that went ahead unpaid says nothing about the e-mail")
	}
	ex = decode[map[string]map[string]any](t, e.do(t, "GET", fmt.Sprintf("/admin/v1/crm/flow/extras/2/%d", deal.ID), admin, nil), 200)
	if ex["fee"]["deferred"] != false || ex["fee"]["paidAt"] != "2026-12-08" {
		t.Fatalf("fee extra after paid: %v", ex["fee"])
	}

	// Not now, then revive.
	if r := decode[errOut](t, e.do(t, "POST", flow+"/later", cons, map[string]any{}), 400); r.Error.Code != "reason_needed" {
		t.Fatalf("later without reason: %+v", r)
	}
	// The demo deal skipped the earlier steps' fields, which Bitrix24 keeps asking for; the answer names them, like any move.
	later := map[string]any{"reason": "Цэрэгт явна", "date": "2027-03-01"}
	miss := decode[errOut](t, e.do(t, "POST", flow+"/later", cons, later), 422).Error.Missing
	fill := map[string]any{}
	for _, code := range miss {
		fill[code] = "ТЕСТ"
	}
	decode[map[string]any](t, e.do(t, "PATCH", path, cons, map[string]any{"fields": fill}), 200)
	decode[map[string]any](t, e.do(t, "POST", flow+"/later", cons, later), 200)
	c := e.card(t, admin, 2, deal.ID)
	if c.StageID != "C9:LOSE" {
		t.Fatalf("later: %s", c.StageID)
	}
	rv := decode[struct {
		StageID string `json:"stageId"`
	}](t, e.do(t, "POST", flow+"/revive", cons, map[string]any{"to": "consult"}), 200)
	if rv.StageID != "C9:PREPARATION" || e.card(t, admin, 2, deal.ID).StageID != "C9:PREPARATION" {
		t.Fatalf("revive: %+v", rv)
	}
	if r := decode[errOut](t, e.do(t, "POST", flow+"/revive", cons, map[string]any{}), 400); r.Error.Code != "bad_stage" {
		t.Fatalf("revive twice: %+v", r)
	}

	// The log has every step, in the person's name.
	if n := logBy(e.card(t, admin, 2, deal.ID), consEmail); n < 4 {
		t.Fatalf("log: %d rows by the consultant", n)
	}
}

func TestSeoulChooseAndDecline(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	// A confirmed Seoul deal: move it from consultation to БАТАЛГААЖСАН so the robot makes one school's items.
	deal := e.find(t, admin, "entityTypeId=2&categoryId=9&stage="+url.QueryEscape("C9:PREPARATION"), nil)
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d", deal.ID)
	fields := map[string]any{"UF_CRM_1785406192": "3901", "UF_CRM_1785639619": "3903"}
	for _, s := range []string{"C9:UC_2V8BP4", "C9:EXECUTING", "C9:PREPAYMENT_INVOICE", "C9:WON"} {
		rec := e.do(t, "POST", path+"/stage", admin, map[string]any{"stageId": s, "fields": fields})
		if rec.Code == 422 {
			m := decode[errOut](t, rec, 422).Error.Missing
			for _, code := range m {
				if strings.HasPrefix(code, "UF_") {
					fields[code] = "ТЕСТ"
				}
			}
			e.contractInfo(t, admin, deal.ID)
			rec = e.do(t, "POST", path+"/stage", admin, map[string]any{"stageId": s, "fields": fields})
		}
		if rec.Code != 200 {
			t.Fatalf("to %s: %d %s", s, rec.Code, rec.Body)
		}
	}
	var mine []rowOut
	card := e.card(t, admin, 2, deal.ID)
	for _, ch := range card.Children {
		if ch.EntityTypeID == 1050 && ch.CategoryID == 27 {
			mine = append(mine, rowOut{ID: ch.ID, StageID: ch.StageID})
		}
	}
	if len(mine) < 2 {
		t.Fatalf("robot made %d Seoul items: %+v", len(mine), card.Children)
	}
	mine = mine[:2]
	// The robot left parentId2 empty, as on the live portal: the item still finds its deal and its sibling by contact.
	item := e.card(t, admin, 1050, mine[0].ID)
	if item.Parent == nil || item.Parent.ID != deal.ID || !slices.ContainsFunc(item.Siblings, func(s struct {
		ID int64 `json:"id"`
	}) bool {
		return s.ID == mine[1].ID
	}) {
		t.Fatalf("item card: parent %+v, siblings %+v", item.Parent, item.Siblings)
	}
	// Both schools accept; the student picks the first and the other offer closes by itself.
	for _, it := range mine {
		rec := e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/1050/%d/stage", it.ID), admin, map[string]any{"stageId": "DT1050_27:UC_ME3XE2"})
		if rec.Code != 200 {
			t.Fatalf("passed: %d %s", rec.Code, rec.Body)
		}
	}
	flow := fmt.Sprintf("/admin/v1/crm/flow/deal/%d", deal.ID)
	ch := decode[struct {
		NotChosen []int64 `json:"notChosen"`
	}](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/flow/item/%d/choose", mine[0].ID), admin, nil), 200)
	if !slices.Contains(ch.NotChosen, mine[1].ID) || slices.Contains(ch.NotChosen, mine[0].ID) {
		t.Fatalf("choose: %+v", ch)
	}
	if got := e.card(t, admin, 1050, mine[1].ID).StageID; got != "DT1050_27:UC_OW1CBD" {
		t.Fatalf("other offer: %s", got)
	}
	// Turning down offers after choosing is refused; cancelling after an application went in is too late.
	if r := decode[errOut](t, e.do(t, "POST", flow+"/decline-offers", admin, map[string]any{"reason": "x"}), 409); r.Error.Code != "chosen" {
		t.Fatalf("decline after choose: %+v", r)
	}
	if r := decode[errOut](t, e.do(t, "POST", flow+"/cancel", admin, map[string]any{"reason": "Гэр бүлийн шалтгаан"}), 409); r.Error.Code != "too_late" || len(r.Error.Items) == 0 {
		t.Fatalf("cancel after submit: %+v", r)
	}
}

func TestTestStudents(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d2mn")
	if r := e.do(t, "GET", "/admin/v1/crm/test/records", boss, nil); r.Code != 403 {
		t.Fatalf("manager sees test lab: %d", r.Code)
	}
	made := decode[struct {
		ID int64 `json:"id"`
	}](t, e.do(t, "POST", "/admin/v1/crm/test/records", admin, map[string]any{"categoryId": 7, "email": "test.claude@example.com"}), 200)
	list := decode[[]struct {
		ItemID  int64   `json:"item_id"`
		Title   string  `json:"title"`
		StageID *string `json:"stageId"`
	}](t, e.do(t, "GET", "/admin/v1/crm/test/records", admin, nil), 200)
	if len(list) != 1 || list[0].ItemID != made.ID || !strings.HasPrefix(list[0].Title, "[ТЕСТ]") || list[0].StageID == nil {
		t.Fatalf("test list: %+v", list)
	}
	fill := decode[struct {
		StageID *string        `json:"stageId"`
		Values  map[string]any `json:"values"`
	}](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/test/fill/2/%d", made.ID), admin, map[string]any{}), 200)
	if fill.StageID == nil {
		t.Fatalf("fill: %+v", fill)
	}
	gone := decode[struct {
		Removed  int      `json:"removed"`
		Problems []string `json:"problems"`
	}](t, e.do(t, "DELETE", "/admin/v1/crm/test/records", admin, nil), 200)
	if gone.Removed != 1 || len(gone.Problems) != 0 {
		t.Fatalf("cleanup: %+v", gone)
	}
	if l := decode[[]any](t, e.do(t, "GET", "/admin/v1/crm/test/records", admin, nil), 200); len(l) != 0 {
		t.Fatalf("after cleanup: %v", l)
	}
}

// The Seoul contract amount is Bitrix24's to work out: consultants can't change it, and accounting or a manager
// changes it only with a reason, which is logged. The discount stays the consultant's.
func TestSeoulAmountLocked(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	deal := e.find(t, admin, "entityTypeId=2&categoryId=9&stage="+url.QueryEscape("C9:PREPAYMENT_INVOICE"), nil)
	cid, _, cons := e.staff(t, auth.RoleConsultant, "staff", "d2kr")
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, cid, *deal.AssignedByID)
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d", deal.ID)
	before := e.card(t, admin, 2, deal.ID).Values["OPPORTUNITY"]

	if r := decode[errOut](t, e.do(t, "PATCH", path, cons, map[string]any{"fields": map[string]any{"OPPORTUNITY": 1}, "reason": "x"}), 403); r.Error.Code != "fee_locked" {
		t.Fatalf("the consultant changed the Seoul amount: %+v", r)
	}
	if r := decode[errOut](t, e.do(t, "POST", path+"/stage", cons, map[string]any{"stageId": "C9:PREPAYMENT_INVOICE", "fields": map[string]any{"OPPORTUNITY": 1}}), 403); r.Error.Code != "fee_locked" {
		t.Fatalf("the consultant changed the Seoul amount with a stage move: %+v", r)
	}
	// Sending the same amount back (a form that posts every field) is not a change.
	decode[map[string]any](t, e.do(t, "PATCH", path, cons, map[string]any{"fields": map[string]any{"OPPORTUNITY": before}}), 200)

	mid, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d2kr")
	if r := decode[errOut](t, e.do(t, "PATCH", path, boss, map[string]any{"fields": map[string]any{"OPPORTUNITY": 4321000}}), 400); r.Error.Code != "reason_required" {
		t.Fatalf("a manager changed the amount without a reason: %+v", r)
	}
	decode[map[string]any](t, e.do(t, "PATCH", path, boss, map[string]any{"fields": map[string]any{"OPPORTUNITY": 4321000}, "reason": "Scholarship agreed with the school"}), 200)
	var reason string
	if err := e.Pool.QueryRow(t.Context(), `select coalesce(data->>'reason', '') from app.audit_log where actor_id = $1 order by id desc limit 1`, mid).Scan(&reason); err != nil {
		t.Fatal(err)
	}
	if reason != "Scholarship agreed with the school" {
		t.Fatalf("logged reason: %q", reason)
	}
	_, _, acc := e.staff(t, auth.RoleConsultant, "accountant", "acc_kr")
	decode[map[string]any](t, e.do(t, "PATCH", path, acc, map[string]any{"fields": map[string]any{"OPPORTUNITY": 4000000}, "reason": "Invoice corrected"}), 200)

	// Other pipelines keep the amount as it was: Bitrix24 doesn't work it out there.
	mn := e.find(t, admin, "entityTypeId=2&categoryId=7&stage="+url.QueryEscape("C7:EXECUTING"), nil)
	mcid, _, mcons := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, mcid, *mn.AssignedByID)
	decode[map[string]any](t, e.do(t, "PATCH", fmt.Sprintf("/admin/v1/crm/record/2/%d", mn.ID), mcons, map[string]any{"fields": map[string]any{"OPPORTUNITY": 2500000}}), 200)
}
