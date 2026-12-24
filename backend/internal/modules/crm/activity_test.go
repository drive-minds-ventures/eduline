package crm_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

type actRow struct {
	ID, Kind string
	DealID   *int64
	Data     struct {
		Before, After, Labels []string
		Body                  string
		Count                 int
	}
	At     time.Time
	Unread bool
}

// What a student does in the app reaches their consultant: the bell, one to-do per thing to answer, and the card.
func TestStudentActivity(t *testing.T) {
	e := openStops(t, 7, "C7:UC_5TDJ46", "C7:UC_5TDJ46")
	mem := storage.NewMemory()
	e.Deps.Storage = mem
	t.Cleanup(func() { e.Exec(t, `delete from app.jobs where kind in ('document.ocr', 'chat.notify')`) })
	e.Exec(t, `delete from app.staff_todos where item_id = $1 or bitrix_user_id = 1`, e.deal)
	e.Exec(t, `delete from app.staff_activity_seen where bitrix_user_id = 1`)
	e.Exec(t, `update app.student_activity set staff = '{}' where staff @> array[1::bigint]`) // an earlier run's
	e.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id = 1`)
	e.Exec(t, `delete from app.crm_bitrix_tokens where bitrix_user_id = 1`)
	own, _, tok := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	e.Exec(t, `update app.staff_members set bitrix_user_id = 1 where account_id = $1`, own)
	_, _, otherTok := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	decode[map[string]any](t, e.do(t, "PATCH", e.record, e.admin, map[string]any{"fields": map[string]any{"ASSIGNED_BY_ID": 1}}), 200)

	bell := func(tok string) []actRow {
		t.Helper()
		return decode[[]actRow](t, e.do(t, "GET", "/admin/v1/crm/activity", tok, nil), 200)
	}
	todos := func(prefix string) (out []string) {
		t.Helper()
		for _, x := range decode[[]struct{ Text string }](t, e.do(t, "GET", "/admin/v1/crm/todos", tok, nil), 200) {
			if strings.Contains(x.Text, prefix) {
				out = append(out, x.Text)
			}
		}
		return out
	}
	choose := func(pages ...string) choicesOut {
		t.Helper()
		list := []map[string]any{}
		for _, p := range pages {
			list = append(list, map[string]any{"pageId": p})
		}
		return decode[choicesOut](t, e.do(t, "PUT", "/v1/school-choices", e.student, map[string]any{"choices": list}), 200)
	}

	// Universities: changes in a row are one line, from what it was to what it is; undoing them all leaves nothing.
	choose("u-inha-university")
	choose()
	if got := bell(tok); len(got) != 0 || len(todos("Сургууль")) != 0 {
		t.Fatalf("chosen and taken back: %+v %v", got, todos("Сургууль"))
	}
	choose("u-inha-university")
	picked := choose("u-korea-university", "u-yonsei-university")
	got := bell(tok)
	if len(got) != 1 || got[0].Kind != "choices" || !got[0].Unread || len(got[0].Data.Before) != 0 || len(got[0].Data.After) != 2 || got[0].DealID == nil || *got[0].DealID != e.deal {
		t.Fatalf("universities: %+v", got)
	}
	if x := todos("Сургууль"); len(x) != 1 || strings.Contains(x[0], "Инха") {
		t.Fatalf("one to-do with the list as it is now: %v", x)
	}
	if len(bell(otherTok)) != 0 {
		t.Fatal("another consultant hears of it")
	}
	// Answered: the to-do names what is left, then goes.
	for i, c := range picked.Choices {
		decode[map[string]any](t, e.do(t, "POST", e.record+"/school-choices/"+c.ID+"/decline", tok, map[string]any{"reason": "x"}), 200)
		if x := todos("Сургууль"); len(x) != 1-i {
			t.Fatalf("after %d answers: %v", i+1, x)
		}
	}

	// Opening the bell reads it.
	if w := e.do(t, "POST", "/admin/v1/crm/activity/seen", tok, map[string]any{"at": got[0].At}); w.Code != 204 {
		t.Fatalf("seen: %d %s", w.Code, w.Body)
	}
	if got := bell(tok); got[0].Unread {
		t.Fatalf("still unread: %+v", got)
	}

	// Papers: one line and one to-do for several; accepted or taken back ones leave the to-do.
	var ids []string
	for range 3 {
		up := decode[struct{ ID string }](t, e.do(t, "POST", "/v1/documents/uploads", e.student, map[string]any{"requirement": "app:passport", "filename": "p.pdf"}), 200)
		var key string
		if err := e.Pool.QueryRow(t.Context(), `select object_key from app.student_documents where id = $1`, up.ID).Scan(&key); err != nil {
			t.Fatal(err)
		}
		if err := mem.Put(t.Context(), key, strings.NewReader("%PDF"), 4, "application/pdf"); err != nil {
			t.Fatal(err)
		}
		decode[map[string]any](t, e.do(t, "POST", "/v1/documents/"+up.ID+"/complete", e.student, nil), 200)
		ids = append(ids, up.ID)
	}
	got = bell(tok)
	if len(got) != 2 || got[0].Kind != "papers" || len(got[0].Data.Labels) != 3 || !got[0].Unread {
		t.Fatalf("papers: %+v", got)
	}
	if x := todos("баримт"); len(x) != 1 || !strings.HasPrefix(x[0], "3 ") {
		t.Fatalf("one to-do for three papers: %v", x)
	}
	if w := e.do(t, "DELETE", "/v1/documents/"+ids[0], e.student, nil); w.Code != 204 {
		t.Fatalf("take back: %d %s", w.Code, w.Body)
	}
	if x := todos("баримт"); len(x) != 1 || !strings.HasPrefix(x[0], "2 ") {
		t.Fatalf("one taken back: %v", x)
	}
	for _, id := range ids[1:] {
		if w := e.do(t, "POST", e.record+"/documents/"+id+"/verify", tok, nil); w.Code != 204 {
			t.Fatalf("accept: %d %s", w.Code, w.Body)
		}
	}
	if x := todos("баримт"); len(x) != 0 {
		t.Fatalf("all accepted: %v", x)
	}

	// Many papers don't push the universities out of the bell.
	e.Exec(t, `insert into app.student_activity (student_id, kind, data, deal_id, staff, at) select $1, 'papers', '{"labels":["x"]}', $2, '{1}', now()
		from generate_series(1, 60)`, e.sid, e.deal)
	if got := bell(tok); len(got) != 31 || got[30].Kind != "choices" {
		t.Fatalf("%d lines, the last a %s", len(got), got[len(got)-1].Kind)
	}
	e.Exec(t, `delete from app.student_activity where student_id = $1 and data = '{"labels":["x"]}'`, e.sid)

	// The card's history has it all, what the bell leaves out too.
	card := decode[struct{ Activity []actRow }](t, e.do(t, "GET", e.record, tok, nil), 200)
	var kinds []string
	for _, x := range card.Activity {
		kinds = append(kinds, x.Kind)
	}
	if !slices.Equal(kinds, []string{"paper_removed", "papers", "choices"}) {
		t.Fatalf("the card: %v", kinds)
	}

	// A chat with new messages is one line until it is read.
	for _, text := range []string{"Сайн байна уу", "Асуулт байна"} {
		if w := e.do(t, "POST", "/v1/chat/messages", e.student, map[string]any{"body": text}); w.Code >= 300 {
			t.Fatalf("chat: %d %s", w.Code, w.Body)
		}
	}
	// What the chat's own job writes for the consultant it tells
	e.Exec(t, `insert into app.notifications (account_id, source, title, body, data) select $2, 'chat', '', '', jsonb_build_object('conversationId', id)
		from app.conversations where student_id = $1`, e.sid, own)
	got = bell(tok)
	if got[0].Kind != "chat" || got[0].Data.Count != 2 || got[0].Data.Body != "Асуулт байна" {
		t.Fatalf("chat: %+v", got[0])
	}
	e.Exec(t, `insert into app.conversation_reads (conversation_id, account_id, last_read_id) select id, $2, 1000000000 from app.conversations where student_id = $1
		on conflict (conversation_id, account_id) do update set last_read_id = excluded.last_read_id`, e.sid, own)
	if got := bell(tok); got[0].Kind == "chat" {
		t.Fatalf("read: %+v", got[0])
	}

	// A meeting: a to-do until the consultant ticks it, it is cancelled or it is over.
	e.Exec(t, `update app.conversations set consultant_id = $2 where student_id = $1`, e.sid, own)
	days := []map[string]any{}
	for d := range 16 {
		days = append(days, map[string]any{"date": time.Now().AddDate(0, 0, d).Format(time.DateOnly), "startMin": 0, "endMin": 1440})
	}
	if w := e.do(t, "PUT", "/admin/v1/calendar/hours", tok, map[string]any{"days": days}); w.Code != 204 {
		t.Fatalf("hours: %d %s", w.Code, w.Body)
	}
	slots := decode[struct{ Slots []time.Time }](t, e.do(t, "GET", "/v1/meetings/slots", e.student, nil), 200).Slots
	if len(slots) < 2 {
		t.Fatal("no free times")
	}
	book := func(at time.Time) string {
		t.Helper()
		return decode[struct{ ID string }](t, e.do(t, "POST", "/v1/meetings", e.student, map[string]any{"startsAt": at}), 201).ID
	}
	id := book(slots[0])
	if got := bell(tok); got[0].Kind != "meeting_booked" || len(todos("Уулзалт захиаллаа")) != 1 {
		t.Fatalf("booked: %+v %v", got[0], todos("Уулзалт"))
	}
	if w := e.do(t, "DELETE", "/v1/meetings/"+id, e.student, nil); w.Code != 204 {
		t.Fatalf("cancel: %d %s", w.Code, w.Body)
	}
	if got := bell(tok); got[0].Kind != "meeting_cancelled" || len(todos("Уулзалт захиаллаа")) != 0 || len(todos("Уулзалтаа цуцаллаа")) != 1 {
		t.Fatalf("cancelled: %+v %v", got[0], todos("Уулзалт"))
	}
	id = book(slots[1])
	e.Exec(t, `update app.calendar_events set starts_at = now() - interval '2 hours', ends_at = now() - interval '1 hour' where id = $1`, id)
	if x := todos("Уулзалт захиаллаа"); len(x) != 0 {
		t.Fatalf("the meeting is over: %v", x)
	}
}
