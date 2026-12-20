package chat

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

/* ───────────── Desktop alerts for staff ───────────── */

// alert is a new student message the dashboard shows as a browser notification (apps/admin/web/useChatAlerts.ts).
type alert struct {
	ID             string    `json:"id"` // unique per alert, for the browser's notification tag
	ConversationID string    `json:"conversationId"`
	StudentID      string    `json:"studentId"`
	StudentName    string    `json:"studentName"`
	BitrixDealID   *int64    `json:"bitrixDealId"`
	Body           string    `json:"body"`
	CreatedAt      time.Time `json:"createdAt"`
}

const alertsMax = 20

// staffAlerts: GET /admin/v1/chat/alerts?after=<cursor> → {items, cursor}. The dashboard polls it every few seconds,
// so it never calls Bitrix24:
//   - admins see every student's new messages (their inbox shows every chat), except in chats they have open;
//   - everyone else sees the messages the chat already decided to notify them about: send() writes an
//     app.notifications row for the student's assigned consultant when that chat isn't open.
//
// Without a cursor (the first call after the page loads) it returns no items, only where "now" is, so opening the
// dashboard doesn't replay old messages. The cursor is "m:<message id>" for admins and "n:<notification id>"
// otherwise; one of the other kind (the role changed) starts over the same way.
func (m *Module) staffAlerts(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	admin := p.StaffRole == auth.RoleAdmin
	kind := "n:"
	if admin {
		kind = "m:"
	}
	after, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Query().Get("after"), kind), 10, 64)
	if err != nil || !strings.HasPrefix(r.URL.Query().Get("after"), kind) || after < 0 {
		after = -1
	}
	ctx := r.Context()
	if after < 0 { // baseline: where "now" is
		q := `select coalesce(max(id), 0) from app.notifications where account_id = $1 and source = 'chat'`
		args := []any{p.AccountID}
		if admin {
			q, args = `select coalesce(max(id), 0) from app.messages`, nil
		}
		var last int64
		if err := m.d.DB.QueryRow(ctx, q, args...).Scan(&last); err != nil {
			return err
		}
		return httpx.OK(w, map[string]any{"items": []alert{}, "cursor": kind + strconv.FormatInt(last, 10)})
	}

	var q string
	args := []any{after, alertsMax, p.AccountID}
	if admin {
		q = `
		select x.id, c.id, c.student_id, trim(concat_ws(' ', s.last_name, s.first_name)),
		       coalesce(s.bitrix_deal_id, c.routing_deal_id,
		         (select sp.bitrix_deal_id from app.student_programs sp
		          where sp.student_id = s.account_id and sp.status = 'active' and sp.bitrix_deal_id is not null
		          order by case when sp.group_id in ('language', 'higher') then 0 else 1 end, sp.enrolled_at asc
		          limit 1)),
		       case when x.body = '' and jsonb_array_length(x.attachments) > 0 then 'Хавсралт илгээсэн' else x.body end, x.created_at
		from app.messages x
		join app.conversations c on c.id = x.conversation_id
		join app.students s on s.account_id = c.student_id
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		where x.id > $1 and x.sender_id = c.student_id
		order by x.id limit $2`
		args = args[:2]
	} else {
		q = `
		select n.id, c.id, c.student_id, trim(concat_ws(' ', s.last_name, s.first_name)),
		       coalesce(s.bitrix_deal_id,
		         (select sp.bitrix_deal_id from app.student_programs sp
		          where sp.student_id = s.account_id and sp.status = 'active' and sp.bitrix_deal_id is not null
		          order by case when sp.group_id in ('language', 'higher') then 0 else 1 end, sp.enrolled_at asc
		          limit 1),
		         c.routing_deal_id),
		       n.body, n.created_at
		from app.notifications n
		join app.conversations c on c.id::text = n.data->>'conversationId'
		join app.students s on s.account_id = c.student_id
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		where n.id > $1 and n.account_id = $3 and n.source = 'chat'
		order by n.id limit $2`
	}
	rows, err := m.d.DB.Query(ctx, q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	items, last := []alert{}, after
	for rows.Next() {
		var a alert
		var id int64
		if err := rows.Scan(&id, &a.ConversationID, &a.StudentID, &a.StudentName, &a.BitrixDealID, &a.Body, &a.CreatedAt); err != nil {
			return err
		}
		last = id
		if admin && m.hub.Online(a.ConversationID, p.AccountID) {
			continue // reading it right now
		}
		a.ID = kind + strconv.FormatInt(id, 10)
		a.Body = truncate(a.Body, 120)
		items = append(items, a)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items, "cursor": kind + strconv.FormatInt(last, 10)})
}
