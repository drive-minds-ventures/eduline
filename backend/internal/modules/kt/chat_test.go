package kt_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

// tell runs the push job of the newest message, twice: the queue may deliver it more than once.
func (f *fixture) tell(t *testing.T) {
	t.Helper()
	f.env.Exec(t, `insert into app.jobs (kind, payload) select $1, payload from app.jobs where kind = $1 order by id desc limit 1`, jobs.KindChatNotify)
	for range 200 {
		worked, err := f.env.Deps.Jobs.RunOnce(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if !worked {
			return
		}
	}
}

func items(m map[string]any) []any { l, _ := m["items"].([]any); return l }

func TestKTChat(t *testing.T) {
	f := setup(t)
	last := "Chatov" + uuid.NewString()[:8] // the test database is kept
	s := f.student(t, "Чимэг", last)
	other := f.student(t, "Болор", "Өөр")
	second := f.staff(t, auth.RoleEditor, "staff", "kt")

	// The student writes to KT: a chat of its own, apart from the consultant's.
	f.call(t, s, "POST", "/v1/chat/messages", map[string]any{"body": "Зөвлөхдөө"}, 201)
	f.call(t, s, "POST", "/v1/chat/messages?program=kt", map[string]any{"body": "SIM ажиллахгүй байна"}, 201)
	f.tell(t)
	if l := items(f.call(t, s, "GET", "/v1/chat/messages", nil, 200)); len(l) != 1 {
		t.Fatalf("consultant chat has %d messages, want 1", len(l))
	}
	f.call(t, s, "GET", "/v1/chat?program=nope", nil, 400)

	// Every KT agent hears about it once, and sees it in the shared inbox.
	for _, a := range []who{f.agent, second} {
		if n := f.count(t, `select count(*) from app.notifications where account_id = $1 and source = 'chat' and data->>'ktChat' = 'true'`, a.id); n != 1 {
			t.Fatalf("agent told %d times, want 1", n)
		}
		al := items(f.call(t, a, "GET", "/admin/v1/chat/alerts?after=n:0", nil, 200))
		if len(al) != 1 || al[0].(map[string]any)["program"] != "kt" {
			t.Fatalf("alerts = %v", al)
		}
	}
	list := items(f.call(t, f.agent, "GET", "/admin/v1/kt/chats?q="+last, nil, 200))
	if len(list) != 1 {
		t.Fatalf("inbox = %v", list)
	}
	c := list[0].(map[string]any)
	if c["unread"] != float64(1) || c["studentId"] != s.id || c["lastMessage"] != "SIM ажиллахгүй байна" {
		t.Fatalf("chat = %v", c)
	}
	path := "/admin/v1/kt/chats/" + c["id"].(string)

	// Nobody else: other staff, accounting, students. A viewer reads and can't write.
	f.call(t, f.other, "GET", path+"/messages", nil, 403)
	f.call(t, f.acct, "GET", "/admin/v1/kt/chats", nil, 403)
	f.call(t, f.acct, "GET", path+"/messages", nil, 403)
	f.call(t, other, "GET", path+"/messages", nil, 403)
	f.call(t, f.view, "GET", path+"/messages", nil, 200)
	f.call(t, f.view, "POST", path+"/messages", map[string]any{"body": "x"}, 403)
	// The consultants' routes don't reach KT chats, and the KT routes don't reach a consultant's.
	f.call(t, f.admin, "GET", "/admin/v1/chat/conversations/"+c["id"].(string)+"/messages", nil, 404)
	f.call(t, f.admin, "POST", "/admin/v1/chat/conversations", map[string]any{"studentId": s.id, "program": "kt"}, 404)
	for _, x := range items(f.call(t, f.admin, "GET", "/admin/v1/chat/conversations?studentId="+s.id, nil, 200)) {
		if x.(map[string]any)["program"] == "kt" {
			t.Fatal("the consultants' inbox lists a KT chat")
		}
	}
	main := f.call(t, s, "GET", "/v1/chat", nil, 200)["id"].(string)
	f.call(t, f.agent, "GET", "/admin/v1/kt/chats/"+main+"/messages", nil, 404)
	f.call(t, f.agent, "POST", "/admin/v1/kt/chats/"+main+"/messages", map[string]any{"body": "x"}, 404)

	// Reading isn't answering: it stops being new for the reader but stays in the unanswered list.
	f.call(t, f.agent, "GET", path+"/messages", nil, 200)
	l := items(f.call(t, f.agent, "GET", "/admin/v1/kt/chats?unanswered=1&q="+last, nil, 200))
	if len(l) != 1 || l[0].(map[string]any)["unread"] != float64(0) || l[0].(map[string]any)["unanswered"] != true {
		t.Fatalf("read but unanswered = %v", l)
	}

	// One agent answers: it stops being new for the other, who never opened it.
	f.call(t, f.agent, "POST", path+"/messages", map[string]any{"body": "Утсаа унтрааж асаагаарай"}, 201)
	f.tell(t)
	if l := items(f.call(t, second, "GET", "/admin/v1/kt/chats?unanswered=1&q="+last, nil, 200)); len(l) != 0 {
		t.Fatalf("answered chat still new: %v", l)
	}
	// The student: one inbox message that opens the KT screen, an unread count there, none on the consultant's tab.
	inbox := items(f.call(t, s, "GET", "/v1/notifications", nil, 200))
	if len(inbox) != 1 {
		t.Fatalf("student inbox = %v", inbox)
	}
	n := inbox[0].(map[string]any)
	if n["body"] != "Утсаа унтрааж асаагаарай" || n["data"].(map[string]any)["route"] != "/partners/kt" || n["data"].(map[string]any)["ktChat"] != true {
		t.Fatalf("notification = %v", n)
	}
	if h := f.call(t, s, "GET", "/v1/kt", nil, 200); h["chatUnread"] != float64(1) {
		t.Fatalf("chatUnread = %v", h["chatUnread"])
	}
	if m := f.call(t, s, "GET", "/v1/chat", nil, 200); m["unread"] != float64(0) {
		t.Fatalf("consultant chat unread = %v", m["unread"])
	}
	// Reading the chat clears both.
	f.call(t, s, "GET", "/v1/chat/messages?program=kt", nil, 200)
	if h := f.call(t, s, "GET", "/v1/kt", nil, 200); h["chatUnread"] != float64(0) {
		t.Fatalf("chatUnread after reading = %v", h["chatUnread"])
	}
	if u := f.call(t, s, "GET", "/v1/notifications/unread", nil, 200); u["count"] != float64(0) {
		t.Fatalf("bell after reading = %v", u["count"])
	}

	// An amount or an account number stays off the lock screen.
	f.call(t, f.agent, "POST", path+"/messages", map[string]any{"body": "Таны төлбөр 45,000 вон"}, 201)
	f.tell(t)
	n = items(f.call(t, s, "GET", "/v1/notifications", nil, 200))[0].(map[string]any)
	if n["body"] != "Танд шинэ мессеж ирлээ. Аппаас харна уу." {
		t.Fatalf("push shows the amount: %v", n["body"])
	}

	// The agent can write first.
	o := f.call(t, f.agent, "POST", "/admin/v1/kt/chats", map[string]any{"studentId": other.id}, 200)
	f.call(t, f.agent, "POST", "/admin/v1/kt/chats/"+o["id"].(string)+"/messages", map[string]any{"body": "Сайн байна уу"}, 201)
	f.call(t, f.agent, "POST", "/admin/v1/kt/chats", map[string]any{"studentId": f.agent.id}, 404)

	// Someone taken off the KT team loses the chats at once.
	f.env.Exec(t, `update app.staff_members set teams = '{}' where account_id = $1`, second.id)
	f.call(t, second, http.MethodGet, path+"/messages", nil, 403)
}

func TestRemindBills(t *testing.T) {
	f := setup(t)
	month := f.now.Format("2006-01")
	bill := func(s who, amount int) string {
		b := f.call(t, f.agent, "POST", "/admin/v1/kt/bills", map[string]any{"studentId": s.id, "month": month,
			"amountKrw": amount, "dueOn": f.now.AddDate(0, 0, 10).Format("2006-01-02"), "reason": "test"}, 201)
		return b["id"].(string)
	}
	// Bills of other tests in this database would be reminded too.
	f.env.Exec(t, `delete from app.kt_bills where bill_month = ($1 || '-01')::date`, month)
	a, b, paid, free := f.student(t, "Нэг", "А"), f.student(t, "Хоёр", "Б"), f.student(t, "Гурав", "В"), f.student(t, "Дөрөв", "Г")
	for i, s := range []who{a, b, paid, free} {
		f.deal(t, s, "010-7171-000"+string(rune('1'+i)))
	}
	idA, idB, idPaid := bill(a, 45000), bill(b, 30000), bill(paid, 20000)
	bill(free, 0)
	f.call(t, paid, "POST", "/v1/kt/bills/"+idPaid+"/paid", nil, 200)
	remind := func(u who, body map[string]any, want int) map[string]any {
		return f.call(t, u, "POST", "/admin/v1/kt/bills/remind", body, want)
	}
	remind(f.acct, map[string]any{"month": month}, 403)
	remind(f.view, map[string]any{"month": month}, 403)
	remind(f.agent, map[string]any{"month": "x"}, 400)
	remind(f.agent, map[string]any{"month": month, "billIds": []string{}}, 400)

	// They heard about the bill today already.
	if r := remind(f.agent, map[string]any{"month": month}, 200); r["sent"] != float64(0) || r["skipped"] != float64(2) {
		t.Fatalf("same day = %v", r)
	}
	f.setClock(f.now.AddDate(0, 0, 1))
	before := f.ktMessages(t, a)
	if r := remind(f.agent, map[string]any{"month": month, "billIds": []string{idA, idPaid}}, 200); r["sent"] != float64(1) || r["skipped"] != float64(0) || r["notDue"] != float64(1) {
		t.Fatalf("one bill = %v", r)
	}
	if n := f.ktMessages(t, a); n != before+1 {
		t.Fatalf("student got %d messages, want 1", n-before)
	}
	if l := items(f.call(t, f.agent, "GET", "/admin/v1/kt/bills?month="+month+"&q=010-7171-0001", nil, 200)); len(l) != 1 {
		t.Fatalf("bills by the number as shown = %v", l)
	}
	// Everyone unpaid: only the one not reminded today.
	if r := remind(f.agent, map[string]any{"month": month}, 200); r["sent"] != float64(1) || r["skipped"] != float64(1) {
		t.Fatalf("the month = %v", r)
	}
	if f.count(t, `select count(*) from app.kt_bills where id = $1 and reminded_at is not null`, idB) != 1 {
		t.Fatal("remindedAt not saved")
	}
	// Overdue: its own words, and never the amount.
	f.setClock(f.now.AddDate(0, 0, 20))
	if r := remind(f.agent, map[string]any{"month": month}, 200); r["sent"] != float64(2) {
		t.Fatalf("overdue = %v", r)
	}
	if n := f.count(t, `select count(*) from app.notifications where account_id = $1 and body like '%хугацаа өнгөрсөн%' and body not like '%45%'`, a.id); n != 1 {
		t.Fatalf("overdue message = %d", n)
	}
}

// A payment never disappears: after a new amount the student owes the difference, an earlier unpaid month stays
// payable, and the student is told when the money didn't arrive.
func TestPaymentsKept(t *testing.T) {
	f := setup(t)
	s := f.student(t, "Нэг", "Төлөгч")
	f.deal(t, s, "010-6161-0001")
	add := func(month string, amount int, due string) string {
		return f.call(t, f.agent, "POST", "/admin/v1/kt/bills", map[string]any{"studentId": s.id, "month": month,
			"amountKrw": amount, "dueOn": due, "reason": "test"}, 201)["id"].(string)
	}
	last := func() string {
		return items(f.call(t, s, "GET", "/v1/notifications", nil, 200))[0].(map[string]any)["title"].(string)
	}
	nov, dec := add("2026-11", 33000, "2026-11-25"), add("2026-12", 41000, "2026-12-25")

	home := f.call(t, s, "GET", "/v1/kt", nil, 200)
	early := home["earlierUnpaid"].([]any)
	if len(early) != 1 || early[0].(map[string]any)["id"] != nov || early[0].(map[string]any)["editReason"] != "" {
		t.Fatalf("November can't be paid, or shows staff words: %v", early)
	}
	f.call(t, s, "POST", "/v1/kt/bills/"+dec+"/paid", nil, 200)

	// KT's first sheet for December says 44,000: the review warns, then only the difference is owed.
	rev := f.upload(t, f.agent, "/admin/v1/kt/imports", map[string]string{"month": "2026-12"}, "dec.xlsx",
		sheet(t, []any{"NEG", "010-6161-0001", 44000, "2026-12-25"}), 201)
	ch := rev["changes"].([]any)
	if len(ch) != 1 || ch[0].(map[string]any)["losesPaidMark"] != true || ch[0].(map[string]any)["paidKrw"] != float64(41000) {
		t.Fatalf("the review doesn't warn about a hand-made paid bill: %v", ch)
	}
	f.call(t, f.agent, "POST", "/admin/v1/kt/imports/"+rev["import"].(map[string]any)["id"].(string)+"/publish", nil, 200)
	b := billOf(t, f.call(t, s, "GET", "/v1/kt", nil, 200))
	if b["state"] != "due" || b["amountKrw"] != float64(44000) || b["paidBeforeKrw"] != float64(41000) {
		t.Fatalf("after a higher amount = %v", b)
	}
	if tot := f.call(t, f.agent, "GET", "/admin/v1/kt/bills?month=2026-12", nil, 200)["totals"].(map[string]any); tot["due"] != float64(3000) {
		t.Fatalf("still to pay = %v", tot)
	}

	// Lower than what they paid: nothing more to pay, and the agent sees what was paid.
	patch := func(id string, body map[string]any) map[string]any {
		body["reason"] = "test"
		return f.call(t, f.agent, "PATCH", "/admin/v1/kt/bills/"+id, body, 200)
	}
	if b = patch(dec, map[string]any{"amountKrw": 40000}); b["state"] != "marked_paid" || b["paidBeforeKrw"] != float64(41000) {
		t.Fatalf("after a lower amount = %v", b)
	}

	// Undone as a mistake: they paid nothing, so the whole new amount is owed.
	b = billOf(t, f.call(t, s, "DELETE", "/v1/kt/bills/"+dec+"/paid", nil, 200))
	if b["state"] != "due" || b["paidBeforeKrw"] != nil {
		t.Fatalf("undo on an overpaid bill = %v", b)
	}
	f.call(t, s, "POST", "/v1/kt/bills/"+dec+"/paid", nil, 200)

	// The money didn't arrive: the whole amount is owed, and the student hears it.
	if b = patch(dec, map[string]any{"state": "due"}); b["state"] != "due" || b["paidBeforeKrw"] != nil || b["notReceived"] != true {
		t.Fatalf("not received = %v", b)
	}
	if last() != "KT-ийн төлбөр орж ирээгүй байна" {
		t.Fatalf("told %q", last())
	}
	patch(dec, map[string]any{"dueOn": "2026-12-28"})
	if last() != "KT-ийн төлбөр төлөх өдөр өөрчлөгдлөө" {
		t.Fatalf("told %q", last())
	}
	patch(dec, map[string]any{"state": "withdrawn"})
	if last() != "KT-ийн төлбөр хүчингүй боллоо" {
		t.Fatalf("told %q", last())
	}
	// A new amount doesn't bring a withdrawn bill back, and nobody is told.
	was := f.ktMessages(t, s)
	if b = patch(dec, map[string]any{"amountKrw": 40500}); b["state"] != "withdrawn" || f.ktMessages(t, s) != was {
		t.Fatalf("a withdrawn bill after a new amount = %v", b)
	}
	patch(dec, map[string]any{"state": "due"})

	// Withdrawn after it was paid: the student still sees it among the earlier ones.
	oct := add("2026-10", 30000, "2026-10-25")
	f.call(t, s, "POST", "/v1/kt/bills/"+oct+"/paid", nil, 200)
	patch(oct, map[string]any{"state": "withdrawn"})
	home = f.call(t, s, "GET", "/v1/kt", nil, 200)
	list := home["earlier"].([]any)
	if gone := list[len(list)-1].(map[string]any); gone["id"] != oct || gone["state"] != "withdrawn" || billOf(t, home)["id"] != dec {
		t.Fatalf("a paid bill vanished: %v", list)
	}

	// One reminder three days after the due day; none for a month KT's newer sheet already carries.
	runHourly := func() {
		f.env.Exec(t, `insert into app.jobs (kind) values ('kt.hourly')`)
		for range 50 {
			if worked, err := f.env.Deps.Jobs.RunOnce(context.Background()); err != nil {
				t.Fatal(err)
			} else if !worked {
				return
			}
		}
	}
	f.setClock(f.now.AddDate(0, 0, 21)) // 31 December
	before := f.ktMessages(t, s)
	runHourly()
	runHourly()
	if n := f.ktMessages(t, s) - before; n != 1 {
		t.Fatalf("overdue reminders = %d, want 1", n)
	}
	f.call(t, f.admin, "PUT", "/admin/v1/kt/settings", map[string]any{"bills": map[string]any{"earlierUnpaid": "hide", "markPaidUndoHours": 0}}, 200)
	if r := f.call(t, f.agent, "POST", "/admin/v1/kt/bills/remind", map[string]any{"month": "2026-11", "billIds": []string{nov}}, 200); r["notDue"] != float64(1) {
		t.Fatalf("reminded of a bill the student can't pay: %v", r)
	}
}
