package crm_test

import (
	"fmt"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

type chatMsg struct {
	ID          int64   `json:"id"`
	Body        string  `json:"body"`
	FromStudent bool    `json:"fromStudent"`
	SenderName  *string `json:"senderName"`
}

// A consultant answers their own student's app chat from the student card, on the demo portal.
func TestAppChat(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	deal := e.find(t, admin, "entityTypeId=2&categoryId=5", func(r rowOut) bool { return r.AssignedByID != nil && r.ContactID != nil })
	other := e.find(t, admin, "entityTypeId=2&categoryId=5", func(r rowOut) bool {
		return r.AssignedByID != nil && *r.AssignedByID != *deal.AssignedByID && r.ContactID != nil && *r.ContactID != *deal.ContactID
	})
	cid, _, cons := e.staff(t, auth.RoleConsultant, "staff", "d4mn")
	// An earlier run's consultant may still stand for the same Bitrix24 user in the shared test database.
	e.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id = $1`, *deal.AssignedByID)
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2, display_name = 'Чат Зөвлөх' where account_id = $1`, cid, *deal.AssignedByID)
	_, _, reader := e.staff(t, auth.RoleViewer, "staff", "d4mn")
	e.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id = any($1)`, []int64{*deal.ContactID, *other.ContactID})

	card := fmt.Sprintf("/admin/v1/crm/app/record/2/%d", deal.ID)
	msgs := card + "/messages"

	// Not in the app yet: nothing to read, and nobody to write to.
	if l := decode[struct{ Items []chatMsg }](t, e.do(t, "GET", msgs, cons, nil), 200); len(l.Items) != 0 {
		t.Fatalf("before sign-up: %+v", l)
	}
	if r := decode[errOut](t, e.do(t, "POST", msgs, cons, map[string]string{"body": "Сайн уу"}), 409); r.Error.Code != "not_in_app" {
		t.Fatalf("not in app: %+v", r)
	}

	// The student signs up, is linked to the deal's contact, and writes first from the app.
	sid, _ := e.SeedStudent(t, "Тэмүүжин", "Бат")
	e.Exec(t, `update app.students set bitrix_contact_id = $2, bitrix_status = 'matched' where account_id = $1`, sid, *deal.ContactID)
	stu := e.Token(t, sid)
	if r := e.Do(t, "POST", "/v1/chat/messages", stu, map[string]string{"body": "Визний материал илгээлээ"}); r.Code != 201 {
		t.Fatalf("student send: %d %s", r.Code, r.Body)
	}
	type cardOut struct {
		CanWrite     bool `json:"canWrite"`
		Conversation *struct {
			Unread       int     `json:"unread"`
			ConsultantID *string `json:"consultantId"`
			LastMessage  *string `json:"lastMessage"`
		} `json:"conversation"`
	}
	c := decode[cardOut](t, e.do(t, "GET", card, cons, nil), 200)
	if !c.CanWrite || c.Conversation == nil || c.Conversation.Unread != 1 || c.Conversation.ConsultantID != nil {
		t.Fatalf("card before reading: %+v", c)
	}

	// The consultant reads (which marks it read) and answers.
	l := decode[struct{ Items []chatMsg }](t, e.do(t, "GET", msgs, cons, nil), 200)
	if len(l.Items) != 1 || !l.Items[0].FromStudent || l.Items[0].SenderName == nil || *l.Items[0].SenderName != "Бат Тэмүүжин" {
		t.Fatalf("messages: %+v", l)
	}
	sent := decode[chatMsg](t, e.do(t, "POST", msgs, cons, map[string]string{"body": "Хүлээж авлаа, баярлалаа!"}), 201)
	if sent.FromStudent || sent.SenderName == nil || *sent.SenderName != "Чат Зөвлөх" {
		t.Fatalf("sent: %+v", sent)
	}
	c = decode[cardOut](t, e.do(t, "GET", card, cons, nil), 200)
	if c.Conversation.Unread != 0 || c.Conversation.ConsultantID == nil || *c.Conversation.ConsultantID != cid ||
		*c.Conversation.LastMessage != "Хүлээж авлаа, баярлалаа!" {
		t.Fatalf("card after answering: %+v", c)
	}
	l = decode[struct{ Items []chatMsg }](t, e.do(t, "GET", msgs, cons, nil), 200)
	if len(l.Items) != 2 || l.Items[1].ID != sent.ID { // oldest first
		t.Fatalf("thread: %+v", l)
	}

	// The student sees the answer in the app, with who wrote it.
	app := decode[struct{ Items []chatMsg }](t, e.Do(t, "GET", "/v1/chat/messages", stu, nil), 200)
	if len(app.Items) != 2 || app.Items[0].Body != "Хүлээж авлаа, баярлалаа!" || app.Items[0].FromStudent || *app.Items[0].SenderName != "Чат Зөвлөх" {
		t.Fatalf("app side: %+v", app)
	}

	// Who may not write: an empty message, a viewer, and a consultant on someone else's student.
	if r := e.do(t, "POST", msgs, cons, map[string]string{"body": "  "}); r.Code != 400 {
		t.Fatalf("empty: %d", r.Code)
	}
	if r := e.do(t, "POST", msgs, reader, map[string]string{"body": "hi"}); r.Code != 403 {
		t.Fatalf("viewer: %d", r.Code)
	}
	if r := e.do(t, "POST", card+"/attachments", reader, nil); r.Code != 403 {
		t.Fatalf("viewer attachment upload: %d", r.Code)
	}
	if r := e.do(t, "GET", card+"/attachments/bae2b539-2178-4733-9897-a8fb1d58e03a", cons, nil); r.Code != 404 {
		t.Fatalf("unrelated attachment download: %d", r.Code)
	}
	otherMsgs := fmt.Sprintf("/admin/v1/crm/app/record/2/%d/messages", other.ID)
	for _, m := range []string{"GET", "POST"} {
		if r := e.do(t, m, otherMsgs, cons, map[string]string{"body": "hi"}); r.Code != 403 {
			t.Fatalf("%s other's student: %d", m, r.Code)
		}
	}
	// The log says who wrote to which record, not what.
	var n int
	if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.audit_log where actor_id = $1 and action = 'app.chat'
		and not data::text like '%баярлалаа%'`, cid).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("log rows: %d", n)
	}
}

// A student in academy and a study-abroad program has a chat per program: a language (C5) deal's card shows the
// language chat, not the academy one.
func TestAppChatPerProgram(t *testing.T) {
	e := openDemo(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	deal := e.find(t, admin, "entityTypeId=2&categoryId=5", func(r rowOut) bool { return r.AssignedByID != nil && r.ContactID != nil })
	e.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id = $1`, *deal.ContactID)

	sid, _ := e.SeedStudent(t, "Хоёр", "Хөтөлбөр") // academy
	e.AddStudentProgram(t, sid, "language")
	e.Exec(t, `update app.students set bitrix_contact_id = $2, bitrix_status = 'matched' where account_id = $1`, sid, *deal.ContactID)
	stu := e.Token(t, sid)
	for program, body := range map[string]string{"academy": "Ангийн тухай", "language": "Визний тухай"} {
		if r := e.Do(t, "POST", "/v1/chat/messages?program="+program, stu, map[string]string{"body": body}); r.Code != 201 {
			t.Fatalf("%s send: %d %s", program, r.Code, r.Body)
		}
	}
	l := decode[struct{ Items []chatMsg }](t, e.do(t, "GET", fmt.Sprintf("/admin/v1/crm/app/record/2/%d/messages", deal.ID), admin, nil), 200)
	if len(l.Items) != 1 || l.Items[0].Body != "Визний тухай" {
		t.Fatalf("language card's chat: %+v", l.Items)
	}
}
