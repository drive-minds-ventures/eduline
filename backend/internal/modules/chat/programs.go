package chat

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// A student in two programs (academy and a study-abroad one) has one conversation per program, each with that
// program's consultant: app.conversations is unique on (student_id, program). program is the student's group
// ('academy', 'language', 'higher'), or '' for a conversation made before the student had one.

// convDeal is the SQL for the Bitrix24 deal a conversation is about, with c = app.conversations and s =
// app.students of its student: the program's own deal, else the deal the dashboard routed it through, else the
// student's main deal when the conversation is for their main program. It never borrows another program's deal.
func convDeal(c, s string) string {
	return fmt.Sprintf(`coalesce(
		(select sp.bitrix_deal_id from app.student_programs sp
		 where sp.student_id = %[1]s.student_id and sp.group_id = %[1]s.program and sp.status = 'active'),
		%[1]s.routing_deal_id,
		case when %[1]s.program = coalesce(%[2]s.group_id, '') then %[2]s.bitrix_deal_id end)`, c, s)
}

// KTProgram is the student's chat with the KT agent (the phone partner). It is not a program they study in: every
// student has it, next to their consultant chats, and only the KT section reads and answers it (kt/chat.go). The
// consultants' inbox and routes leave it out, and it has no consultant or deal.
const KTProgram = "kt"

func validProgram(p string) bool {
	return p == "academy" || p == "language" || p == "higher"
}

// programFor resolves the program a request means. Empty: the student's main program (app.students.group_id),
// which is what app builds without the program switcher and the older dashboard routes get. Otherwise it must be
// one of the student's active programs (or their main one).
func (m *Module) programFor(ctx context.Context, studentID, asked string) (string, error) {
	asked = strings.TrimSpace(asked)
	if asked != "" && asked != KTProgram && !validProgram(asked) {
		return "", httpx.BadRequest("program must be academy, language, higher or kt")
	}
	var main string
	var enrolled bool
	err := m.d.DB.QueryRow(ctx, `
		select coalesce(s.group_id, ''),
		       exists (select 1 from app.student_programs sp where sp.student_id = s.account_id and sp.group_id = $2 and sp.status = 'active')
		from app.students s where s.account_id = $1`, studentID, asked).Scan(&main, &enrolled)
	if db.IsNoRows(err) {
		return "", httpx.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if asked == "" || asked == main {
		return main, nil
	}
	if asked == KTProgram {
		return KTProgram, nil
	}
	if !enrolled {
		return "", httpx.ErrNotFound
	}
	return asked, nil
}

// programOfDeal is the program whose deal this is for the student, or "" when none of their programs holds it.
func (m *Module) programOfDeal(ctx context.Context, studentID string, deal int64) (string, error) {
	if deal <= 0 {
		return "", nil
	}
	var program string
	err := m.d.DB.QueryRow(ctx, `
		select group_id from app.student_programs where student_id = $1 and bitrix_deal_id = $2 and status = 'active'
		union all
		select coalesce(group_id, '') from app.students where account_id = $1 and bitrix_deal_id = $2
		limit 1`, studentID, deal).Scan(&program)
	if db.IsNoRows(err) {
		return "", nil
	}
	return program, err
}

// studentConv is the signed-in student's conversation for the program in ?program= (made on first use).
func (m *Module) studentConv(r *http.Request, studentID string) (string, string, error) {
	program, err := m.programFor(r.Context(), studentID, r.URL.Query().Get("program"))
	if err != nil {
		return "", "", err
	}
	conv, err := m.conversationFor(r.Context(), studentID, program)
	return conv, program, err
}
