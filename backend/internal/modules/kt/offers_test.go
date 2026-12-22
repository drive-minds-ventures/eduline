package kt_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/kt"
)

// numberOn: a student with a KT number on a plan (SIM handed over).
func (f *fixture) numberOn(t *testing.T, first, number, planID string) who {
	t.Helper()
	s := f.student(t, first, "Оффер")
	id := f.deal(t, s, number)
	if planID != "" {
		f.env.Exec(t, `update app.kt_deals set plan_id = $2 where id = $1`, id, planID)
	}
	return s
}

func TestOffers(t *testing.T) {
	f := setup(t)
	a := f.plan(t, map[string]any{"nameMn": "А багц"})
	b := f.plan(t, map[string]any{"nameMn": "Б багц"})
	off := f.plan(t, map[string]any{"nameMn": "Хаалттай", "active": false})
	s1 := f.numberOn(t, "Нэг", "010-1111-0001", a)
	s2 := f.numberOn(t, "Хоёр", "010-1111-0002", b)
	s4 := f.numberOn(t, "Дөрөв", "010-1111-0004", "") // copied from Bitrix24: no plan
	s5 := f.numberOn(t, "Тав", "010-1111-0005", a)
	s3 := f.signed(t, "Гурав", "Оффер") // only asked: no number yet, so no offers
	f.request(t, s3, a)
	gone := f.numberOn(t, "Зургаа", "010-1111-0006", a) // the account was deleted
	f.env.Exec(t, `update app.accounts set deleted_at = now() where id = $1`, gone.id)

	// s5 turns offers off; the KT screen says so. Staff can't use the student route.
	f.call(t, s5, "PUT", "/v1/kt/preferences", map[string]any{}, 400)
	f.call(t, s5, "PUT", "/v1/kt/preferences", map[string]any{"offersMuted": true}, 200)
	f.call(t, s5, "PUT", "/v1/kt/preferences", map[string]any{"offersMuted": true}, 200) // twice is fine
	if f.call(t, s5, "GET", "/v1/kt", nil, 200)["offersMuted"] != true {
		t.Fatal("offersMuted not shown")
	}
	f.call(t, f.agent, "PUT", "/v1/kt/preferences", map[string]any{"offersMuted": true}, 403)

	// The count before Send: all KT students, or those on the chosen plans; muted ones counted apart.
	p := f.call(t, f.agent, "POST", "/admin/v1/kt/offers/preview", map[string]any{}, 200)
	if p["recipients"] != float64(3) || p["muted"] != float64(1) {
		t.Fatalf("preview all = %v", p)
	}
	p = f.call(t, f.agent, "POST", "/admin/v1/kt/offers/preview", map[string]any{"planIds": []string{a, a}}, 200)
	if p["recipients"] != float64(1) || p["muted"] != float64(1) {
		t.Fatalf("preview plan A = %v", p)
	}
	f.call(t, f.agent, "POST", "/admin/v1/kt/offers/preview", map[string]any{"planIds": []string{"not-a-plan"}}, 400)
	f.call(t, f.agent, "POST", "/admin/v1/kt/offers/preview", map[string]any{"planIds": []string{"00000000-0000-0000-0000-000000000000"}}, 400)
	f.call(t, f.acct, "POST", "/admin/v1/kt/offers/preview", map[string]any{}, 403)
	f.call(t, f.view, "POST", "/admin/v1/kt/offers/preview", map[string]any{}, 403)

	ok := map[string]any{"title": "Шинэ багц", "body": "Б багц 10% хямд.", "planIds": []string{a}, "planId": b, "showUntil": "2026-12-20"}
	with := func(k string, v any) map[string]any {
		out := map[string]any{}
		for kk, vv := range ok {
			out[kk] = vv
		}
		out[k] = v
		return out
	}
	f.call(t, f.agent, "POST", "/admin/v1/kt/offers", with("title", " "), 400)
	f.call(t, f.agent, "POST", "/admin/v1/kt/offers", with("body", string(make([]rune, 1001))), 400)
	f.call(t, f.agent, "POST", "/admin/v1/kt/offers", with("showUntil", "2026-12-09"), 400) // yesterday
	f.call(t, f.agent, "POST", "/admin/v1/kt/offers", with("showUntil", "2028-01-01"), 400) // over a year
	f.call(t, f.agent, "POST", "/admin/v1/kt/offers", with("showUntil", "20/12"), 400)
	f.call(t, f.agent, "POST", "/admin/v1/kt/offers", with("planId", off), 409)            // links to a plan students can't pick
	f.call(t, f.agent, "POST", "/admin/v1/kt/offers", with("planIds", []string{off}), 409) // nobody on it
	f.call(t, f.agent, "POST", "/admin/v1/kt/offers", with("planIds", []string{"x"}), 400)
	f.call(t, f.view, "POST", "/admin/v1/kt/offers", ok, 403)
	f.call(t, f.acct, "POST", "/admin/v1/kt/offers", ok, 403)
	f.call(t, f.other, "POST", "/admin/v1/kt/offers", ok, 403)
	if n := f.count(t, `select count(*) from app.announcements where kt_plan_ids is not null`); n != 0 {
		t.Fatalf("refused sends left %d offers", n)
	}

	before := f.ktMessages(t, s5)
	sent := f.call(t, f.agent, "POST", "/admin/v1/kt/offers", ok, 201)
	if sent["recipients"] != float64(1) || sent["muted"] != float64(1) {
		t.Fatalf("sent = %v", sent)
	}
	if f.lastMessage(t, s1) != "Шинэ багц" || f.ktMessages(t, s5) != before {
		t.Fatal("wrong students got the offer")
	}
	if n := f.count(t, `select count(*) from app.jobs j join app.notifications n on j.payload->'notificationIds' @> to_jsonb(n.id)
		where n.announcement_id = $1`, sent["id"]); n != 1 {
		t.Fatalf("%d pushes queued", n)
	}
	if n := f.count(t, `select count(*) from app.audit_log where action = 'kt.offer.send' and target = $1`, sent["id"]); n != 1 {
		t.Fatal("offer not logged")
	}

	// An offer to every KT student reaches s1, s2 and s4.
	all := f.call(t, f.agent, "POST", "/admin/v1/kt/offers", map[string]any{"title": "Бүгдэд", "body": "Мэдээ", "showUntil": "2026-12-10"}, 201)
	if all["recipients"] != float64(3) {
		t.Fatalf("all = %v", all)
	}
	for _, s := range []who{s2, s4} {
		if f.lastMessage(t, s) != "Бүгдэд" {
			t.Fatal("an offer to all missed a KT student")
		}
	}
	if f.ktMessages(t, s3) != f.count(t, `select count(*) from app.notifications where account_id = $1 and announcement_id is null and data->>'route' = '/partners/kt'`, s3.id) {
		t.Fatal("a student with no number got an offer")
	}

	// The KT screen lists offers the student got that still show, newest first.
	home := f.call(t, s1, "GET", "/v1/kt", nil, 200)
	offers := home["offers"].([]any)
	if len(offers) != 2 || offers[0].(map[string]any)["title"] != "Бүгдэд" || offers[1].(map[string]any)["planId"] != b {
		t.Fatalf("s1 offers = %v", offers)
	}
	if n := len(f.call(t, s5, "GET", "/v1/kt", nil, 200)["offers"].([]any)); n != 0 {
		t.Fatalf("a muted student sees %d offers", n)
	}
	f.setClock(time.Date(2026, 12, 11, 10, 0, 0, 0, seoul))
	if offers := f.call(t, s1, "GET", "/v1/kt", nil, 200)["offers"].([]any); len(offers) != 1 || offers[0].(map[string]any)["title"] != "Шинэ багц" {
		t.Fatalf("after the first offer's last day: %v", offers)
	}

	// History: the agent and admins; accounting doesn't see it.
	list := f.call(t, f.agent, "GET", "/admin/v1/kt/offers", nil, 200)["items"].([]any)
	first := list[1].(map[string]any)
	if len(list) != 2 || first["planName"] != "Б багц" || first["plans"].([]any)[0] != "А багц" || first["recipients"] != float64(1) || first["sentBy"] == nil {
		t.Fatalf("offers = %v", list)
	}
	f.call(t, f.acct, "GET", "/admin/v1/kt/offers", nil, 403)
	// The app's announcement list shows them as KT offers, not as messages to everyone.
	var kind string
	if err := f.env.Pool.QueryRow(context.Background(), `select coalesce(array_to_string(kt_plan_ids, ','), 'null')
		from app.announcements where id = $1`, all["id"]).Scan(&kind); err != nil || kind != "" {
		t.Fatalf("offer to all stored as %q (%v)", kind, err)
	}
	anns := f.call(t, f.admin, "GET", "/admin/v1/announcements", nil, 200)["items"].([]any)
	seen := 0
	for _, x := range anns {
		if ids, ok := x.(map[string]any)["ktPlanIds"].([]any); ok {
			seen++
			_ = ids
		}
	}
	if seen != 2 {
		t.Fatalf("announcement list shows %d KT offers", seen)
	}

	// Turning offers back on: the next offer reaches s5.
	f.call(t, s5, "PUT", "/v1/kt/preferences", map[string]any{"offersMuted": false}, 200)
	if r := f.call(t, f.agent, "POST", "/admin/v1/kt/offers", with("showUntil", "2026-12-31"), 201); r["recipients"] != float64(2) || r["muted"] != float64(0) {
		t.Fatalf("after unmuting = %v", r)
	}
}

func TestRenewals(t *testing.T) {
	f := setup(t)
	soon := f.student(t, "Удахгүй", "Дуусна")
	later := f.student(t, "Хожим", "Дуусна")
	unknown := f.student(t, "Мэдэгдэхгүй", "Дуусна")
	ds := f.deal(t, soon, "010-2222-0001")
	dl := f.deal(t, later, "010-2222-0002")
	f.deal(t, unknown, "010-2222-0003")
	f.env.Exec(t, `update app.kt_deals set contract_ends_on = '2027-01-05' where id = $1`, ds) // 26 days
	f.env.Exec(t, `update app.kt_deals set contract_ends_on = '2027-02-05' where id = $1`, dl) // 57 days

	f.call(t, f.admin, "PUT", "/admin/v1/kt/settings", map[string]any{"reminders": map[string]any{"daysBefore": 3, "onDueDay": true, "hour": 9, "renewalDays": 121}}, 400)
	if s := f.call(t, f.agent, "GET", "/admin/v1/kt/settings", nil, 200)["reminders"].(map[string]any); s["renewalDays"] != float64(30) {
		t.Fatalf("default renewal days = %v", s)
	}

	// Before the reminder hour: nothing. From 9:00 Seoul: once, to the contract ending within 30 days.
	f.setClock(time.Date(2026, 12, 10, 8, 0, 0, 0, seoul))
	f.runHourly(t)
	if f.ktMessages(t, soon) != 0 {
		t.Fatal("renewal message before the hour")
	}
	f.setClock(time.Date(2026, 12, 10, 9, 5, 0, 0, seoul))
	f.runHourly(t)
	f.runHourly(t)
	if f.ktMessages(t, soon) != 1 || f.lastMessage(t, soon) != "KT-ийн гэрээ тань дуусах гэж байна" || f.ktMessages(t, later) != 0 || f.ktMessages(t, unknown) != 0 {
		t.Fatalf("renewal messages: soon %d, later %d, unknown %d", f.ktMessages(t, soon), f.ktMessages(t, later), f.ktMessages(t, unknown))
	}
	if n := f.count(t, `select count(*) from app.notifications where account_id = $1 and body like '%1-р сарын 5-нд%'`, soon.id); n != 1 {
		t.Fatal("renewal message doesn't give the end day")
	}
	q := f.call(t, f.agent, "GET", "/admin/v1/kt/queue?tab=ending_soon", nil, 200)
	if items := q["items"].([]any); len(items) != 1 || q["counts"].(map[string]any)["ending_soon"] != float64(1) {
		t.Fatalf("ending soon = %v", q)
	}

	// A longer window: "later" now gets its message and shows in Ending soon. A moved end day starts over.
	f.call(t, f.admin, "PUT", "/admin/v1/kt/settings", map[string]any{"reminders": map[string]any{"daysBefore": 3, "onDueDay": true, "hour": 9, "renewalDays": 60}}, 200)
	f.runHourly(t)
	if f.ktMessages(t, later) != 1 {
		t.Fatal("no renewal message with 60 days")
	}
	if n := len(f.call(t, f.agent, "GET", "/admin/v1/kt/queue?tab=ending_soon", nil, 200)["items"].([]any)); n != 2 {
		t.Fatalf("ending soon with 60 days = %d", n)
	}
	f.env.Exec(t, `update app.kt_deals set contract_ends_on = '2027-01-06' where id = $1`, ds)
	f.runHourly(t)
	if f.ktMessages(t, soon) != 2 {
		t.Fatal("a moved end day got no new message")
	}

	// 0 turns the message off; Ending soon still lists 30 days. A deal no longer handed over gets none.
	f.call(t, f.admin, "PUT", "/admin/v1/kt/settings", map[string]any{"reminders": map[string]any{"daysBefore": 3, "onDueDay": true, "hour": 9, "renewalDays": 0}}, 200)
	f.env.Exec(t, `update app.kt_deals set contract_ends_on = '2027-01-07' where id = $1`, ds)
	f.runHourly(t)
	if f.ktMessages(t, soon) != 2 {
		t.Fatal("renewal message with renewalDays 0")
	}
	if n := len(f.call(t, f.agent, "GET", "/admin/v1/kt/queue?tab=ending_soon", nil, 200)["items"].([]any)); n != 1 {
		t.Fatalf("ending soon with renewal off = %d", n)
	}
}

func TestCommission(t *testing.T) {
	f := setup(t)
	pid := f.plan(t, map[string]any{"nameMn": "Комисстой"})
	s1 := f.signed(t, "Нэг", "Комисс")
	s2 := f.signed(t, "Хоёр", "Комисс")
	s3 := f.signed(t, "Гурав", "Комисс")
	d1 := f.request(t, s1, pid)
	d2 := f.request(t, s2, pid)
	d3 := f.request(t, s3, pid)
	f.act(t, d1, "sign", map[string]any{"koreanNumber": "010-3333-0001", "connectionFee": 20000}, 200)
	f.act(t, d2, "sign", map[string]any{"koreanNumber": "010-3333-0002", "connectionFee": 20000, "signedOn": "2026-12-02"}, 200)
	f.act(t, d3, "sign", map[string]any{"koreanNumber": "010-3333-0003", "connectionFee": 20000, "signedOn": "2026-11-30"}, 200)

	// The agent enters commission but doesn't read it back, on the deal or in the report.
	patch := func(id string, body map[string]any) {
		in := map[string]any{"version": f.dealOf(t, id)["version"]}
		for k, v := range body {
			in[k] = v
		}
		f.call(t, f.agent, "PATCH", "/admin/v1/kt/deals/"+id, in, 200)
	}
	patch(d1, map[string]any{"commissionAmount": 10000.1, "commissionCurrency": "KRW"})
	patch(d3, map[string]any{"commissionAmount": 5, "commissionCurrency": "USD"})
	if d := f.dealOf(t, d1); d["commissionAmount"] != nil || d["hasCommission"] != true {
		t.Fatalf("agent reads commission: %v", d)
	}
	f.call(t, f.agent, "GET", "/admin/v1/kt/commission", nil, 403)
	f.call(t, f.other, "GET", "/admin/v1/kt/commission", nil, 403)

	// This month by default: d1 (today) and d2 (no commission yet).
	r := f.call(t, f.acct, "GET", "/admin/v1/kt/commission", nil, 200)
	if r["from"] != "2026-12-01" || r["to"] != "2026-12-31" || len(r["items"].([]any)) != 2 || r["missing"] != float64(1) {
		t.Fatalf("this month = %v", r)
	}
	totals := r["totals"].([]any)
	if len(totals) != 1 || totals[0].(map[string]any)["amount"] != 10000.1 || totals[0].(map[string]any)["deals"] != float64(1) {
		t.Fatalf("totals = %v", totals)
	}
	item := r["items"].([]any)[0].(map[string]any)
	if item["dealId"] != d2 || item["plan"] != "Комисстой" || item["koreanNumber"] != "+821033330002" {
		t.Fatalf("first row = %v", item)
	}

	// Sums in cents; a cancelled deal counts only with commission entered; totals per currency.
	f.env.Exec(t, `update app.kt_deals set commission_amount = 0.2, commission_currency = 'KRW' where id = $1`, d2)
	r = f.call(t, f.admin, "GET", "/admin/v1/kt/commission?from=2026-11-01&to=2026-12-31", nil, 200)
	if len(r["items"].([]any)) != 3 || r["missing"] != float64(0) || len(r["totals"].([]any)) != 2 ||
		r["totals"].([]any)[1].(map[string]any)["amount"] != 10000.3 {
		t.Fatalf("two months = %v", r)
	}
	f.env.Exec(t, `update app.kt_deals set status = 'cancelled', commission_amount = null where id = $1`, d3)
	if r = f.call(t, f.admin, "GET", "/admin/v1/kt/commission?from=2026-11-01&to=2026-12-31", nil, 200); len(r["items"].([]any)) != 2 {
		t.Fatalf("cancelled deal with no commission listed: %v", r)
	}

	f.call(t, f.acct, "GET", "/admin/v1/kt/commission?from=2026-12-31&to=2026-12-01", nil, 400)
	f.call(t, f.acct, "GET", "/admin/v1/kt/commission?from=2025-01-01&to=2026-12-31", nil, 400)
	f.call(t, f.acct, "GET", "/admin/v1/kt/commission?from=12/01", nil, 400)
}

func TestStudentLine(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	none := f.student(t, "Байхгүй", "Мөр")
	if l, err := kt.StudentLine(ctx, f.env.Pool, none.id); err != nil || l != nil {
		t.Fatalf("no KT = %v, %v", l, err)
	}
	pid := f.plan(t, map[string]any{"nameMn": "Мөрийн багц"})
	s := f.signed(t, "Мөр", "Оюутан")
	id := f.request(t, s, pid)
	l, err := kt.StudentLine(ctx, f.env.Pool, s.id)
	if err != nil || l == nil || l.Status != "requested" || l.Plan == nil || *l.Plan != "Мөрийн багц" || l.KoreanNumber != nil || l.Bill != nil {
		t.Fatalf("requested = %+v, %v", l, err)
	}
	f.act(t, id, "sign", map[string]any{"koreanNumber": "010-4444-0001", "connectionFee": 20000, "simType": "sim", "handOver": true}, 200)
	f.env.Exec(t, `insert into app.kt_bills (student_id, deal_id, bill_month, amount_krw, due_on) values ($1, $2, '2026-11-01', 45000, '2026-11-25'),
		($1, $2, '2026-12-01', 45000, '2026-12-25')`, s.id, id)
	f.env.Exec(t, `update app.kt_bills set state = 'withdrawn' where student_id = $1 and bill_month = '2026-12-01'`, s.id)
	l, err = kt.StudentLine(ctx, f.env.Pool, s.id)
	if err != nil || l.Status != "sim_handed" || l.KoreanNumber == nil || *l.KoreanNumber != "+821044440001" || l.SimHandedOn == nil ||
		l.Bill == nil || l.Bill.Month != "2026-11" || l.Bill.State != "due" {
		t.Fatalf("handed over = %+v %+v, %v", l, l.Bill, err)
	}
	// The line never carries an amount or the pay-to account.
	b, _ := json.Marshal(l)
	if strings.Contains(string(b), "45000") || strings.Contains(string(b), "amount") {
		t.Fatalf("line shows money: %s", b)
	}
}
