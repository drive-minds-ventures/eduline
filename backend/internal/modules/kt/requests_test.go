package kt_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/kt"
)

/* ───────────── Helpers ───────────── */

// plan adds a plan as the KT agent and returns its id.
func (f *fixture) plan(t *testing.T, body map[string]any) string {
	t.Helper()
	in := map[string]any{"nameMn": "Сар бүр 33", "kind": "sim", "monthlyKrw": 33000, "connectionFee": 20000, "contractMonths": 12}
	for k, v := range body {
		in[k] = v
	}
	return f.call(t, f.agent, "POST", "/admin/v1/kt/plans", in, 201)["id"].(string)
}

// signed: a student whose Eduline contract is signed (requests need it by default).
func (f *fixture) signed(t *testing.T, first, last string) who {
	t.Helper()
	s := f.student(t, first, last)
	f.env.Exec(t, `update app.students set contract_signed_at = now() where account_id = $1`, s.id)
	return s
}

// request: the student asks for the plan; returns the new deal's id.
func (f *fixture) request(t *testing.T, s who, planID string) string {
	t.Helper()
	home := f.call(t, s, "POST", "/v1/kt/requests", map[string]any{"planId": planID, "consent": true}, 200)
	return home["deal"].(map[string]any)["id"].(string)
}

func (f *fixture) dealOf(t *testing.T, id string) map[string]any {
	t.Helper()
	return f.call(t, f.agent, "GET", "/admin/v1/kt/deals/"+id, nil, 200)
}

// act runs a queue step with the deal's current version.
func (f *fixture) act(t *testing.T, id, step string, body map[string]any, want int) map[string]any {
	t.Helper()
	in := map[string]any{"version": f.dealOf(t, id)["version"]}
	for k, v := range body {
		in[k] = v
	}
	return f.call(t, f.agent, "POST", "/admin/v1/kt/deals/"+id+"/"+step, in, want)
}

// runJobs runs whatever the job queue has due (the Bitrix24 writes).
func (f *fixture) runJobs(t *testing.T) {
	t.Helper()
	for range 50 {
		worked, err := f.env.Deps.Jobs.RunOnce(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if !worked {
			return
		}
	}
}

func (f *fixture) lastMessage(t *testing.T, s who) string {
	t.Helper()
	var title string
	if err := f.env.Pool.QueryRow(context.Background(), `select title from app.notifications
		where account_id = $1 and data->>'route' = '/partners/kt' order by created_at desc, id desc limit 1`, s.id).Scan(&title); err != nil {
		t.Fatalf("no KT message: %v", err)
	}
	return title
}

func requestOf(home map[string]any) map[string]any { return home["request"].(map[string]any) }

/* ───────────── Plans ───────────── */

func TestPlans(t *testing.T) {
	f := setup(t)
	id := f.plan(t, nil)
	off := f.plan(t, map[string]any{"nameMn": "Түрээс", "kind": "rental", "active": false})
	old := f.plan(t, map[string]any{"nameMn": "Хуучин", "availableUntil": "2026-12-09"})

	// Checks.
	f.call(t, f.agent, "POST", "/admin/v1/kt/plans", map[string]any{"nameMn": "x"}, 400)                 // kind required
	f.call(t, f.agent, "POST", "/admin/v1/kt/plans", map[string]any{"nameMn": "x", "kind": "data"}, 400) // unknown kind
	f.call(t, f.agent, "POST", "/admin/v1/kt/plans", map[string]any{"nameMn": " ", "kind": "sim"}, 400)  // no name
	f.call(t, f.agent, "POST", "/admin/v1/kt/plans", map[string]any{"nameMn": "x", "kind": "sim", "monthlyKrw": -1}, 400)
	f.call(t, f.agent, "POST", "/admin/v1/kt/plans", map[string]any{"nameMn": "x", "kind": "sim", "contractMonths": 0}, 400)
	f.call(t, f.agent, "POST", "/admin/v1/kt/plans", map[string]any{"nameMn": "x", "kind": "sim", "price": 1}, 400) // unknown field
	f.call(t, f.agent, "POST", "/admin/v1/kt/plans", map[string]any{"nameMn": "x", "kind": "sim", "availableUntil": "12/31"}, 400)
	// Who: the agent edits, the viewer reads, accounting and other staff don't see plans in the dashboard.
	f.call(t, f.view, "POST", "/admin/v1/kt/plans", map[string]any{"nameMn": "x", "kind": "sim"}, 403)
	f.call(t, f.view, "GET", "/admin/v1/kt/plans", nil, 200)
	f.call(t, f.acct, "GET", "/admin/v1/kt/plans", nil, 403)
	f.call(t, f.other, "GET", "/admin/v1/kt/plans", nil, 403)

	// PATCH changes only what is sent; null clears.
	p := f.call(t, f.agent, "PATCH", "/admin/v1/kt/plans/"+id, map[string]any{"monthlyKrw": 35000, "contractMonths": nil}, 200)
	if p["monthlyKrw"] != float64(35000) || p["contractMonths"] != nil || p["connectionFee"] != float64(20000) || p["nameMn"] != "Сар бүр 33" {
		t.Fatalf("patched plan = %v", p)
	}
	f.call(t, f.agent, "PATCH", "/admin/v1/kt/plans/"+id, map[string]any{"nameMn": ""}, 400)
	f.call(t, f.agent, "PATCH", "/admin/v1/kt/plans/not-a-plan", map[string]any{"sort": 1}, 404)
	list := f.call(t, f.agent, "GET", "/admin/v1/kt/plans", nil, 200)["items"].([]any)
	if len(list) != 3 || list[0].(map[string]any)["updatedBy"] == "" {
		t.Fatalf("staff plan list = %v", list)
	}

	// Students see only what is on sale today, without who edited it.
	s := f.signed(t, "Батбаяр", "Ганболд")
	plans := f.call(t, s, "GET", "/v1/kt", nil, 200)["plans"].([]any)
	if len(plans) != 1 || plans[0].(map[string]any)["id"] != id || plans[0].(map[string]any)["updatedBy"] != nil {
		t.Fatalf("student plans = %v", plans)
	}
	f.call(t, s, "GET", "/v1/kt/plans/"+id, nil, 200)
	f.call(t, s, "GET", "/v1/kt/plans/"+off, nil, 404)
	f.call(t, s, "GET", "/v1/kt/plans/"+old, nil, 404)
	f.call(t, f.agent, "GET", "/v1/kt", nil, 403) // students only
}

/* ───────────── The contract rule ───────────── */

// The Eduline contract a student signs in the app opens the KT section to them: not a training class's contract,
// not a voided one, and for a student under 18 only once a guardian has co-signed.
func TestContractOpensRequests(t *testing.T) {
	f := setup(t)
	f.plan(t, nil)
	can := func(s who) bool {
		t.Helper()
		r := requestOf(f.call(t, s, "GET", "/v1/kt", nil, 200))
		if r["canRequest"] != true && r["reason"] != "no_contract" {
			t.Fatalf("request info = %v", r)
		}
		return r["canRequest"] == true
	}
	sign := func(s who, class any) string {
		t.Helper()
		var id string
		if err := f.env.Pool.QueryRow(context.Background(), `insert into app.student_contracts
			(student_id, template_version, title, body, body_sha256, signer_name, signature_svg, training_class_id)
			values ($1, 'test', 'Гэрээ', '[]', 'x', 'Signer', '<svg/>', $2) returning id`, s.id, class).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}

	adult := f.student(t, "Насанд", "Хүрсэн")
	if can(adult) {
		t.Fatal("a student without a contract can ask")
	}
	id := sign(adult, nil)
	if !can(adult) {
		t.Fatal("a student who signed the contract in the app can't ask")
	}
	f.env.Exec(t, `update app.student_contracts set voided_at = now() where id = $1`, id)
	if can(adult) {
		t.Fatal("a voided contract still opens requests")
	}

	// A training class's contract is the academy's, not the Eduline contract.
	var class string
	if err := f.env.Pool.QueryRow(context.Background(), `with c as (
			insert into app.courses (title) values ('KT test course') returning id)
		insert into app.course_classes (course_id, name) select id, 'KT test class' from c returning id`).Scan(&class); err != nil {
		t.Fatal(err)
	}
	learner := f.student(t, "Сургалтын", "Сурагч")
	sign(learner, class)
	if can(learner) {
		t.Fatal("a training contract opens requests")
	}

	// Under 18 when signing: the guardian's co-signature completes it.
	minor := f.student(t, "Насанд", "Хүрээгүй")
	f.env.Exec(t, `update app.students set birth_date = (now() - interval '16 years')::date where account_id = $1`, minor.id)
	mid := sign(minor, nil)
	if can(minor) {
		t.Fatal("a minor's contract opens requests before the guardian signs")
	}
	f.env.Exec(t, `insert into app.guardian_contract_signatures (contract_id, guardian_id, relation, signer_name, signature_svg, body_sha256)
		values ($1, $2, 'mother', 'Guardian', '<svg/>', 'x')`, mid, f.admin.id)
	if !can(minor) {
		t.Fatal("a minor's co-signed contract doesn't open requests")
	}
}

/* ───────────── Requests ───────────── */

func TestRequests(t *testing.T) {
	f := setup(t)
	id := f.plan(t, nil)
	off := f.plan(t, map[string]any{"nameMn": "Хаагдсан", "active": false})
	esim := f.plan(t, map[string]any{"nameMn": "eSIM", "kind": "esim"})

	// No signed contract: no Request button, and the API says the same.
	s := f.student(t, "Батбаяр", "Ганболд")
	if r := requestOf(f.call(t, s, "GET", "/v1/kt", nil, 200)); r["canRequest"] != false || r["reason"] != "no_contract" || r["consentText"] == "" {
		t.Fatalf("request info before the contract = %v", r)
	}
	f.call(t, s, "POST", "/v1/kt/requests", map[string]any{"planId": id, "consent": true}, 409)
	f.env.Exec(t, `update app.students set contract_signed_at = now() where account_id = $1`, s.id)

	// The consent tick is the student's own, and the plan has to be on sale and fit the SIM type.
	f.call(t, s, "POST", "/v1/kt/requests", map[string]any{"planId": id}, 400)
	f.call(t, s, "POST", "/v1/kt/requests", map[string]any{"planId": off, "consent": true}, 400)
	f.call(t, s, "POST", "/v1/kt/requests", map[string]any{"planId": "nope", "consent": true}, 400)
	f.call(t, s, "POST", "/v1/kt/requests", map[string]any{"planId": esim, "simType": "sim", "consent": true}, 400)
	f.call(t, s, "POST", "/v1/kt/requests", map[string]any{"planId": id, "simType": "nano", "consent": true}, 400)

	home := f.call(t, s, "POST", "/v1/kt/requests", map[string]any{"planId": id, "note": " Орой залгаарай ", "consent": true}, 200)
	d := home["deal"].(map[string]any)
	if d["status"] != "requested" || d["simType"] != "sim" || d["requestNote"] != "Орой залгаарай" || d["canCancel"] != true ||
		d["plan"].(map[string]any)["monthlyKrw"] != float64(33000) || requestOf(home)["reason"] != "open_request" {
		t.Fatalf("after the request = %v", home)
	}
	if f.ktMessages(t, s) != 1 {
		t.Fatal("no message that the request came in")
	}
	staff := f.dealOf(t, d["id"].(string))
	if staff["consentAt"] == nil || staff["source"] != "app" || staff["bitrixSync"] != "none" {
		t.Fatalf("staff view of the request = %v", staff)
	}
	if n := f.count(t, `select count(*) from app.kt_deals where id = $1 and consent_text <> ''`, d["id"]); n != 1 {
		t.Fatal("the consent words aren't saved with the request")
	}
	f.call(t, s, "POST", "/v1/kt/requests", map[string]any{"planId": id, "consent": true}, 409) // one at a time
	if me := f.call(t, f.agent, "GET", "/admin/v1/kt/me", nil, 200); me["newRequests"] != float64(1) {
		t.Fatalf("agent badge = %v", me["newRequests"])
	}

	// A later price change doesn't touch the price the student saw; the queue shows both.
	f.call(t, f.agent, "PATCH", "/admin/v1/kt/plans/"+id, map[string]any{"monthlyKrw": 39000}, 200)
	if p := f.call(t, s, "GET", "/v1/kt", nil, 200)["deal"].(map[string]any)["plan"].(map[string]any); p["monthlyKrw"] != float64(33000) {
		t.Fatalf("the student's plan changed with the edit: %v", p)
	}
	row := f.call(t, f.agent, "GET", "/admin/v1/kt/queue", nil, 200)["items"].([]any)[0].(map[string]any)
	if row["planNow"].(map[string]any)["monthlyKrw"] != float64(39000) {
		t.Fatalf("queue row = %v", row)
	}
	// The plan, switched off now, can still be opened by the student who asked for it.
	f.call(t, f.agent, "PATCH", "/admin/v1/kt/plans/"+id, map[string]any{"active": false}, 200)
	f.call(t, s, "GET", "/v1/kt/plans/"+id, nil, 200)
	f.call(t, f.agent, "PATCH", "/admin/v1/kt/plans/"+id, map[string]any{"active": true}, 200)

	// Cancel while only requested; ask again once; after a second cancel the agent helps.
	home = f.call(t, s, "DELETE", "/v1/kt/requests/current", nil, 200)
	if d := home["deal"].(map[string]any); d["status"] != "cancelled" || d["cancelledBy"] != "student" || !requestOf(home)["canRequest"].(bool) {
		t.Fatalf("after cancelling = %v", home)
	}
	f.call(t, s, "DELETE", "/v1/kt/requests/current", nil, 409)
	f.request(t, s, id)
	f.call(t, s, "DELETE", "/v1/kt/requests/current", nil, 200)
	if r := requestOf(f.call(t, s, "GET", "/v1/kt", nil, 200)); r["canRequest"] != false || r["reason"] != "ask_agent" {
		t.Fatalf("after a second cancel = %v", r)
	}

	// Settings: closed, from Korea, a Bitrix24 stage.
	k := f.signed(t, "Ану", "Бат")
	f.env.Exec(t, `update app.students set apply_from = 'kr' where account_id = $1`, k.id)
	if r := requestOf(f.call(t, k, "GET", "/v1/kt", nil, 200)); r["canRequest"] != true {
		t.Fatalf("from Korea = %v", r)
	}
	f.call(t, f.agent, "PUT", "/admin/v1/kt/settings", map[string]any{"requests": map[string]any{"open": false}}, 403)
	f.call(t, f.admin, "PUT", "/admin/v1/kt/settings", map[string]any{"requests": map[string]any{"open": true, "requireContract": true,
		"fromKorea": true, "stageIds": []string{"DT1042_41:VISA"}, "consentText": "", "cancelReasons": []string{"Бусад"}, "flightWarnDays": 7}}, 400)
	f.call(t, f.admin, "PUT", "/admin/v1/kt/settings", map[string]any{"requests": map[string]any{"open": true, "requireContract": true,
		"fromKorea": false, "stageIds": []string{"C25:VISA"}, "consentText": "Зөвшөөрч байна.", "cancelReasons": []string{"Бусад"}, "flightWarnDays": 7}}, 200)
	if r := requestOf(f.call(t, k, "GET", "/v1/kt", nil, 200)); r["reason"] != "from_korea" || r["consentText"] != "Зөвшөөрч байна." {
		t.Fatalf("stage rule = %v", r)
	}
	// The stage rule is about students who are about to fly.
	f.env.Exec(t, `update app.students set apply_from = 'mn' where account_id = $1`, k.id)
	if r := requestOf(f.call(t, k, "GET", "/v1/kt", nil, 200)); r["reason"] != "stage" {
		t.Fatalf("stage rule = %v", r)
	}
	f.env.Exec(t, `delete from app.bitrix_stages where entity_type_id = 2 and item_id = 777001`)
	f.env.Exec(t, `insert into app.bitrix_stages (entity_type_id, item_id, stage_id) values (2, 777001, 'C25:VISA')`)
	f.env.Exec(t, `update app.students set bitrix_deal_id = 777001 where account_id = $1`, k.id)
	if r := requestOf(f.call(t, k, "GET", "/v1/kt", nil, 200)); r["canRequest"] != true {
		t.Fatalf("at the right stage = %v", r)
	}
	f.call(t, f.admin, "PUT", "/admin/v1/kt/settings", map[string]any{"requests": map[string]any{"open": false, "requireContract": true,
		"fromKorea": true, "stageIds": []string{}, "consentText": "Зөвшөөрч байна.", "cancelReasons": []string{"Бусад"}, "flightWarnDays": 7}}, 200)
	if r := requestOf(f.call(t, k, "GET", "/v1/kt", nil, 200)); r["reason"] != "closed" {
		t.Fatalf("closed = %v", r)
	}
}

// A student who applies from Korea has lived there more than 6 months: their request is marked so, and nothing about a
// flight or a Bitrix24 item of an arriving student is done for it. KT's agent can't start with who never asked.
func TestResidentRequest(t *testing.T) {
	f := setup(t)
	f.env.Exec(t, `insert into app.kt_settings (key, value) values ('bitrix', '{"write": true}')`)
	id := f.plan(t, nil)
	k, mn := f.signed(t, "Ану", "Бат"), f.signed(t, "Болд", "Бат")
	contact := 500_000_000 + int64(f.count(t, `select (random() * 90000000)::int`))
	f.env.Exec(t, `update app.students set apply_from = 'kr', bitrix_contact_id = $2 where account_id = $1`, k.id, contact)
	f.feed.flights[contact] = f.now.Add(48 * time.Hour)
	f.request(t, k, id)
	f.request(t, mn, id)
	rows := map[string]map[string]any{}
	for _, x := range items(f.call(t, f.agent, "GET", "/admin/v1/kt/queue", nil, 200)) {
		rows[x.(map[string]any)["studentId"].(string)] = x.(map[string]any)
	}
	if rows[k.id]["process"] != "resident" || rows[k.id]["bitrixSync"] != "none" || rows[mn.id]["process"] != "arrival" || rows[mn.id]["bitrixSync"] != "pending" {
		t.Fatalf("queue = %v", rows)
	}
	before := f.ktMessages(t, k)
	f.runHourly(t)
	if n := f.ktMessages(t, k); n != before {
		t.Fatal("a student living in Korea was told about a flight")
	}

	f.feed.notAsked = []string{k.id}
	f.call(t, f.agent, "POST", "/admin/v1/kt/deals", map[string]any{"studentId": k.id, "koreanNumber": "010-7777-1212"}, 403)
	f.call(t, f.agent, "POST", "/admin/v1/kt/chats", map[string]any{"studentId": k.id}, 403)
	f.call(t, f.admin, "POST", "/admin/v1/kt/chats", map[string]any{"studentId": k.id}, 200)
}

/* ───────────── The queue ───────────── */

func TestQueueSteps(t *testing.T) {
	f := setup(t)
	pid := f.plan(t, nil)
	a := f.signed(t, "Батбаяр", "Ганболд")
	b := f.signed(t, "Ану", "Бат")
	id := f.request(t, a, pid)
	taken := f.deal(t, b, "010-5555-5555")

	q := f.call(t, f.agent, "GET", "/admin/v1/kt/queue", nil, 200)
	if c := q["counts"].(map[string]any); c["requested"] != float64(1) || c["sim_handed"] != float64(1) || c["ending_soon"] != float64(0) {
		t.Fatalf("counts = %v", c)
	}
	f.call(t, f.agent, "GET", "/admin/v1/kt/queue?tab=nope", nil, 400)
	f.call(t, f.acct, "GET", "/admin/v1/kt/queue", nil, 403)
	if items := f.call(t, f.view, "GET", "/admin/v1/kt/queue?q=Ганболд", nil, 200)["items"].([]any); len(items) != 1 {
		t.Fatalf("search by name found %d", len(items))
	}

	// Visit: not in the past, not with an old version, not by the viewer.
	f.call(t, f.view, "POST", "/admin/v1/kt/deals/"+id+"/visit", map[string]any{"version": 1, "visitAt": "2026-12-12T14:00:00+08:00", "place": "KT"}, 403)
	f.act(t, id, "visit", map[string]any{"visitAt": "2026-12-01T14:00:00+08:00", "place": "KT"}, 400)
	f.act(t, id, "visit", map[string]any{"visitAt": "2026-12-12T14:00:00+08:00"}, 400) // place
	f.call(t, f.agent, "POST", "/admin/v1/kt/deals/"+id+"/visit", map[string]any{"version": 99, "visitAt": "2026-12-12T14:00:00+08:00", "place": "KT"}, 409)
	f.call(t, f.agent, "POST", "/admin/v1/kt/deals/"+id+"/visit", map[string]any{"visitAt": "2026-12-12T14:00:00+08:00", "place": "KT"}, 400) // no version
	d := f.act(t, id, "visit", map[string]any{"visitAt": "2026-12-12T14:00:00+08:00", "place": "Eduline, Сүхбаатар дүүрэг"}, 200)
	if d["status"] != "visit_booked" || f.lastMessage(t, a) != "KT-д очих цаг товлогдлоо" {
		t.Fatalf("after booking = %v", d)
	}
	f.act(t, id, "visit", map[string]any{"visitAt": "2026-12-13T10:00:00+08:00", "place": "Eduline"}, 200)
	if f.lastMessage(t, a) != "KT-д очих цаг өөрчлөгдлөө" {
		t.Fatal("no message for the moved visit")
	}
	f.call(t, a, "DELETE", "/v1/kt/requests/current", nil, 409)     // booked: the agent cancels now
	f.act(t, id, "handover", map[string]any{"simType": "sim"}, 409) // not signed yet

	// Signing: a fee or "waived"; the number can't be another student's.
	f.act(t, id, "sign", map[string]any{"koreanNumber": "010-1234-5678"}, 400)
	f.act(t, id, "sign", map[string]any{"koreanNumber": "010-12", "feeWaived": true}, 400)
	clash := f.act(t, id, "sign", map[string]any{"koreanNumber": "010-5555-5555", "feeWaived": true}, 409)
	if e := clash["error"].(map[string]any); e["code"] != "number_taken" || e["student"] != "Бат Ану" {
		t.Fatalf("clash = %v", clash)
	}
	// Signed and handed over in one form; an eSIM's handover is the day it was sent.
	d = f.act(t, id, "sign", map[string]any{"koreanNumber": "010-1234-5678", "connectionFee": 20000, "handOver": true, "simType": "esim"}, 200)
	if d["status"] != "sim_handed" || d["signedOn"] != "2026-12-10" || d["esimSentOn"] != "2026-12-10" || d["contractMonths"] != float64(12) ||
		d["contractEndsOn"] != "2027-12-10" || d["connectionFeeCurrency"] != "KRW" || d["simType"] != "esim" {
		t.Fatalf("after signing = %v", d)
	}
	if f.lastMessage(t, a) != "Таны KT дугаар бэлэн боллоо" {
		t.Fatal("no 'number ready' message")
	}
	home := f.call(t, a, "GET", "/v1/kt", nil, 200)
	if hd := home["deal"].(map[string]any); hd["koreanNumber"] != "+821012345678" || hd["canCancel"] != false {
		t.Fatalf("student's view = %v", hd)
	}
	f.act(t, id, "cancel", map[string]any{"reason": "Бусад"}, 409) // handed over: not a queue cancel

	// Two visits: signed now, SIM later; the contract runs from the handover.
	c := f.signed(t, "Хулан", "Цогт")
	cid := f.request(t, c, pid)
	f.act(t, cid, "sign", map[string]any{"koreanNumber": "010-2222-3333", "feeWaived": true, "signedOn": "2026-12-08"}, 200)
	if n := f.count(t, `select count(*) from app.kt_deals where id = $1 and status = 'signed' and contract_ends_on = '2027-12-08'`, cid); n != 1 {
		t.Fatal("signed-only deal isn't at signed with the contract from the signing day")
	}
	f.act(t, cid, "handover", map[string]any{"simType": "nano"}, 400)
	d = f.act(t, cid, "handover", map[string]any{"simType": "sim", "handedOn": "2026-12-11"}, 200)
	if d["status"] != "sim_handed" || d["simHandedOn"] != "2026-12-11" || d["contractEndsOn"] != "2027-12-11" || d["esimSentOn"] != nil {
		t.Fatalf("after the handover = %v", d)
	}

	// Cancel: a reason from the list, the student is told why.
	e := f.signed(t, "Сарнай", "Болд")
	eid := f.request(t, e, pid)
	f.act(t, eid, "cancel", map[string]any{"reason": "Because"}, 400)
	d = f.act(t, eid, "cancel", map[string]any{"reason": "Холбогдох боломжгүй", "note": "3 удаа залгасан"}, 200)
	if d["status"] != "cancelled" || d["cancelReason"] != "Холбогдох боломжгүй" || d["note"] != "3 удаа залгасан" || d["cancelledBy"] != "staff" ||
		f.lastMessage(t, e) != "Таны KT хүсэлт цуцлагдлаа" {
		t.Fatalf("after cancelling = %v", d)
	}

	// Ending soon: contracts ending within 30 days.
	f.env.Exec(t, `update app.kt_deals set contract_ends_on = '2026-12-30' where id = $1`, taken)
	q = f.call(t, f.agent, "GET", "/admin/v1/kt/queue?tab=ending_soon", nil, 200)
	if items := q["items"].([]any); len(items) != 1 || items[0].(map[string]any)["id"] != taken {
		t.Fatalf("ending soon = %v", items)
	}
	if c := q["counts"].(map[string]any); c["cancelled"] != float64(1) || c["sim_handed"] != float64(3) || c["requested"] != float64(0) {
		t.Fatalf("counts at the end = %v", c)
	}
}

/* ───────────── Bitrix24, flights, reminders ───────────── */

func TestBitrixSync(t *testing.T) {
	f := setup(t)
	pid := f.plan(t, nil)
	f.env.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id between 910000 and 910009`)
	contact := func(s who, n int64) {
		f.env.Exec(t, `update app.students set bitrix_contact_id = $2 where account_id = $1`, s.id, n)
	}

	// Writing is off by default: nothing goes to Bitrix24, and the retry button says why.
	a := f.signed(t, "Батбаяр", "Ганболд")
	contact(a, 910000)
	id := f.request(t, a, pid)
	f.runJobs(t)
	if len(f.feed.requested) != 0 || f.dealOf(t, id)["bitrixSync"] != "none" {
		t.Fatal("wrote to Bitrix24 while writing is off")
	}
	if r := f.act(t, id, "bitrix", nil, 409); r["error"].(map[string]any)["code"] != "bitrix_write_off" {
		t.Fatalf("retry with writing off = %v", r)
	}
	f.call(t, f.agent, "PUT", "/admin/v1/kt/settings", map[string]any{"bitrix": map[string]any{"write": true}}, 403)
	f.call(t, f.admin, "PUT", "/admin/v1/kt/settings", map[string]any{"bitrix": map[string]any{"write": true}}, 200)

	// On: the request is written for the student's contact.
	b := f.signed(t, "Ану", "Бат")
	contact(b, 910001)
	bid := f.request(t, b, pid)
	if f.dealOf(t, bid)["bitrixSync"] != "pending" {
		t.Fatal("request not queued for Bitrix24")
	}
	f.runJobs(t)
	if len(f.feed.requested) != 1 || f.feed.requested[0] != 910001 || f.dealOf(t, bid)["bitrixSync"] != "done" {
		t.Fatalf("requested = %v, deal = %v", f.feed.requested, f.dealOf(t, bid))
	}
	// Bitrix24's robot makes the KT item; the hourly run links it.
	f.feed.items = append(f.feed.items, kt.Item{EntityType: 1042, ID: 501, ContactID: 910001, Stage: "new", Created: f.now})
	f.runHourly(t)
	if d := f.dealOf(t, bid); d["bitrixItemId"] != float64(501) || d["bitrixEntityType"] != float64(1042) {
		t.Fatalf("not linked: %v", d)
	}
	// The number goes to that item when it is recorded.
	f.act(t, bid, "sign", map[string]any{"koreanNumber": "010-7777-8888", "connectionFee": 30000, "connectionFeeCurrency": "MNT"}, 200)
	f.runJobs(t)
	if len(f.feed.recorded) != 1 || f.feed.recordedOn[0] != 501 {
		t.Fatalf("recorded = %v on %v", f.feed.recorded, f.feed.recordedOn)
	}
	rec := f.feed.recorded[0]
	if rec.Number != "+821077778888" || rec.Fee == nil || *rec.Fee != 30000 || rec.FeeCurrency != "MNT" || rec.On.Format(time.DateOnly) != "2026-12-10" {
		t.Fatalf("record = %+v", rec)
	}

	// A consultant had started the KT item by hand: linked, not requested twice.
	c := f.signed(t, "Хулан", "Цогт")
	contact(c, 910002)
	f.feed.items = append(f.feed.items, kt.Item{EntityType: 1046, ID: 502, ContactID: 910002, Stage: "new", Created: f.now})
	cid := f.request(t, c, pid)
	f.runJobs(t)
	if d := f.dealOf(t, cid); d["bitrixItemId"] != float64(502) || d["bitrixSync"] != "done" || len(f.feed.requested) != 1 {
		t.Fatalf("hand-made item: %v, requested %v", d, f.feed.requested)
	}

	// Failures stay on the deal for the agent; a retry writes again.
	e := f.signed(t, "Сарнай", "Болд")
	eid := f.request(t, e, pid) // no Bitrix24 contact
	f.runJobs(t)
	if d := f.dealOf(t, eid); d["bitrixSync"] != "failed" || d["bitrixError"] == "" {
		t.Fatalf("no contact: %v", d)
	}
	g := f.signed(t, "Төгс", "Дорж")
	contact(g, 910003)
	f.feed.fail = errors.New("QUERY_LIMIT_EXCEEDED")
	gid := f.request(t, g, pid)
	f.runJobs(t)
	if d := f.dealOf(t, gid); d["bitrixSync"] != "failed" || d["bitrixError"] != "Bitrix24: QUERY_LIMIT_EXCEEDED" {
		t.Fatalf("failed write: %v", d)
	}
	f.feed.fail = nil
	f.act(t, gid, "bitrix", nil, 200)
	f.runJobs(t)
	if d := f.dealOf(t, gid); d["bitrixSync"] != "done" || d["bitrixError"] != "" {
		t.Fatalf("after retry: %v", d)
	}
	h := f.signed(t, "Оюун", "Сүх")
	contact(h, 910004)
	f.feed.noItem = true
	hid := f.request(t, h, pid)
	f.runJobs(t)
	if d := f.dealOf(t, hid); d["bitrixSync"] != "failed" {
		t.Fatalf("no item to write to: %v", d)
	}
	// Linking by hand: an item can be on one deal only.
	f.act(t, hid, "bitrix-item", map[string]any{"entityType": 1042, "itemId": 501}, 409)
	f.act(t, hid, "bitrix-item", map[string]any{"entityType": 1, "itemId": 503}, 400)
	if d := f.act(t, hid, "bitrix-item", map[string]any{"entityType": 1042, "itemId": 503}, 200); d["bitrixItemId"] != float64(503) {
		t.Fatalf("linked by hand: %v", d)
	}
}

func TestQueueReminders(t *testing.T) {
	f := setup(t)
	pid := f.plan(t, nil)
	f.env.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id between 920000 and 920009`)
	a := f.signed(t, "Батбаяр", "Ганболд")
	f.env.Exec(t, `update app.students set bitrix_contact_id = 920000 where account_id = $1`, a.id)
	id := f.request(t, a, pid)

	// The flight is read from Bitrix24; within 7 days and no visit: flagged, and the student told once.
	f.feed.flights[920000] = f.now.Add(3 * 24 * time.Hour)
	before := f.ktMessages(t, a)
	f.runHourly(t)
	f.runHourly(t)
	if f.ktMessages(t, a) != before+1 || f.lastMessage(t, a) != "Нислэгээсээ өмнө KT-д очих цагаа товлоорой" {
		t.Fatalf("flight warning sent %d times", f.ktMessages(t, a)-before)
	}
	row := f.call(t, f.agent, "GET", "/admin/v1/kt/queue", nil, 200)["items"].([]any)[0].(map[string]any)
	if row["flightSoon"] != true || row["flightAt"] == nil {
		t.Fatalf("queue row = %v", row)
	}
	if d := f.call(t, a, "GET", "/v1/kt", nil, 200)["deal"].(map[string]any); d["flightSoon"] != true {
		t.Fatalf("student view = %v", d)
	}

	// Visit tomorrow at 14:00 Ulaanbaatar time: reminded once, from 9:00 the day before.
	f.act(t, id, "visit", map[string]any{"visitAt": "2026-12-12T14:00:00+08:00", "place": "Eduline"}, 200)
	if row := f.call(t, f.agent, "GET", "/admin/v1/kt/queue?tab=visit_booked", nil, 200)["items"].([]any)[0].(map[string]any); row["flightSoon"] != false {
		t.Fatal("still flagged after the visit is booked")
	}
	f.setClock(time.Date(2026, 12, 11, 8, 30, 0, 0, time.FixedZone("ULAT", 8*3600)))
	before = f.ktMessages(t, a)
	f.runHourly(t)
	if f.ktMessages(t, a) != before {
		t.Fatal("reminded before 9:00")
	}
	f.setClock(time.Date(2026, 12, 11, 9, 30, 0, 0, time.FixedZone("ULAT", 8*3600)))
	f.runHourly(t)
	f.runHourly(t)
	if f.ktMessages(t, a) != before+1 || f.lastMessage(t, a) != "Маргааш KT-д очих цагтай" {
		t.Fatalf("visit reminders sent: %d", f.ktMessages(t, a)-before)
	}
}
