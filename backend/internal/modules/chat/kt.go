package chat

import (
	"context"
	"regexp"

	"github.com/jackc/pgx/v5"
)

// The KT chat's notifications. The rest of it is the ordinary chat with program KTProgram.

// ktAgents: every KT agent who can answer, the same rule as kt.accessOf and canWork.
const ktAgents = `
	select s.account_id::text from app.staff_members s
	join app.accounts a on a.id = s.account_id and a.deleted_at is null
	where s.active and s.role <> 'viewer' and 'kt' = any(s.teams) and s.dashboard_role in ('staff', 'manager')`

// longNumber: four digits or more, however they are grouped: an amount, a phone or an account number.
var longNumber = regexp.MustCompile(`\d(?:[ ,.\-]?\d){3,}`)

// ktPushText is what a KT message says outside the chat. KT pushes never carry an amount or an account number (they
// show on a locked screen), so a message with one only says that it is there.
func ktPushText(body string) string {
	if longNumber.MatchString(body) {
		return "Танд шинэ мессеж ирлээ. Аппаас харна уу."
	}
	return truncate(body, 120)
}

// notifyKT: a student's message goes to every KT agent who doesn't have the chat open (they share the inbox); an
// agent's message goes to the student. The student's is an inbox message that opens the KT screen, not a "chat"
// one: app builds from before the KT chat have no other place that shows it, and the chat tab's badge is the
// consultant's.
func (m *Module) notifyKT(ctx context.Context, conv, student, body string, messageID int64, fromStudent bool) error {
	data := map[string]any{"route": "/partners/kt", "ktChat": true, "conversationId": conv, "messageId": messageID}
	if !fromStudent {
		if m.hub.Online(conv, student) {
			return nil
		}
		return m.tellOnce(ctx, student, "app", "KT-ийн агентаас мессеж", ktPushText(body), messageID, data)
	}
	rows, err := m.d.DB.Query(ctx, ktAgents)
	if err != nil {
		return err
	}
	agents, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, agent := range agents {
		if m.hub.Online(conv, agent) {
			continue
		}
		if err := m.tellOnce(ctx, agent, "chat", "KT: шинэ мессеж", truncate(body, 120), messageID, data); err != nil {
			return err
		}
	}
	return nil
}
