package chat

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type staffConversation struct {
	ID              string     `json:"id"`
	StudentID       string     `json:"studentId"`
	StudentName     string     `json:"studentName"`
	BitrixContactID *int64     `json:"bitrixContactId"`
	ConsultantID    *string    `json:"consultantId"`
	LastMessageAt   *time.Time `json:"lastMessageAt"`
	LastMessage     *string    `json:"lastMessage"`
	Unread          int        `json:"unread"`
}

// The Worker authenticates dashboard users and sends their identity with its service token.
// A caller with their own staff token cannot use the header to act as another person.
func (m *Module) staffActor(r *http.Request) (auth.Principal, error) {
	p := auth.MustFrom(r.Context())
	email := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Eduline-Actor")))
	if email == "" || strings.EqualFold(email, p.Email) {
		return p, nil
	}
	if p.StaffRole != auth.RoleAdmin || !strings.EqualFold(p.Email, m.d.Config.ChatServiceEmail) {
		return p, httpx.ErrForbidden
	}
	if m.d.Config.Env == "dev" && email == "you@example.com" && p.Email == "dashboard@example.com" {
		return p, nil // local demo identity from compose.yaml
	}
	var actor auth.Principal
	err := m.d.DB.QueryRow(r.Context(), `
		select a.id, a.email, s.role from app.accounts a join app.staff_members s on s.account_id = a.id
		where lower(a.email) = $1 and a.deleted_at is null and s.active`, email).
		Scan(&actor.AccountID, &actor.Email, &actor.StaffRole)
	if db.IsNoRows(err) || err == nil && actor.StaffRole != auth.RoleAdmin && actor.StaffRole != auth.RoleConsultant {
		return p, httpx.ErrForbidden
	}
	return actor, err
}

func (m *Module) staffConversations(w http.ResponseWriter, r *http.Request) error {
	p, err := m.staffActor(r)
	if err != nil {
		return err
	}
	student := r.URL.Query().Get("studentId")
	if student != "" {
		if _, err := uuid.Parse(student); err != nil {
			return httpx.ErrNotFound
		}
	}
	cursor := r.URL.Query().Get("cursor")
	if cursor != "" {
		if _, err := uuid.Parse(cursor); err != nil {
			return httpx.BadRequest("invalid cursor")
		}
	}
	limit := httpx.PageFrom(r).Limit
	rows, err := m.d.DB.Query(r.Context(), `
		select c.id, c.student_id, trim(concat_ws(' ', s.first_name, s.last_name)), s.bitrix_contact_id,
		       c.consultant_id, c.last_message_at,
		       (select x.body from app.messages x where x.conversation_id = c.id order by x.id desc limit 1),
		       (select count(*) from app.messages x where x.conversation_id = c.id and x.sender_id = c.student_id
		         and x.id > coalesce((select last_read_id from app.conversation_reads
		           where conversation_id = c.id and account_id = $1), 0))
		from app.conversations c join app.students s on s.account_id = c.student_id
		join app.accounts student on student.id = s.account_id and student.deleted_at is null
		where ($2 or c.consultant_id = $1)
		  and (nullif($3, '')::uuid is null or c.student_id = nullif($3, '')::uuid)
		  and (nullif($4, '')::uuid is null or (coalesce(c.last_message_at, '-infinity'::timestamptz), c.id) <
		       (select coalesce(k.last_message_at, '-infinity'::timestamptz), k.id from app.conversations k
		         where k.id = nullif($4, '')::uuid and ($2 or k.consultant_id = $1)))
		order by c.last_message_at desc nulls last, c.id desc limit $5`, p.AccountID, p.StaffRole == auth.RoleAdmin, student, cursor, limit+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []staffConversation{}
	for rows.Next() {
		var c staffConversation
		if err := rows.Scan(&c.ID, &c.StudentID, &c.StudentName, &c.BitrixContactID, &c.ConsultantID, &c.LastMessageAt, &c.LastMessage, &c.Unread); err != nil {
			return err
		}
		items = append(items, c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var next *string
	if len(items) > limit {
		items = items[:limit]
		next = &items[limit-1].ID
	}
	return httpx.OK(w, map[string]any{"items": items, "nextCursor": next})
}

func (m *Module) openStaffConversation(w http.ResponseWriter, r *http.Request) error {
	p, err := m.staffActor(r)
	if err != nil {
		return err
	}
	var in struct {
		StudentID string `json:"studentId"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if _, err := uuid.Parse(in.StudentID); err != nil {
		return httpx.ErrNotFound
	}
	var id string
	if p.StaffRole == auth.RoleAdmin {
		err = m.d.DB.QueryRow(r.Context(), `
			insert into app.conversations (student_id)
			select s.account_id from app.students s join app.accounts a on a.id = s.account_id
			where s.account_id = $1 and a.deleted_at is null
			on conflict (student_id) do update set student_id = excluded.student_id returning id`, in.StudentID).Scan(&id)
	} else {
		err = m.d.DB.QueryRow(r.Context(), `select id from app.conversations where student_id = $1 and consultant_id = $2`,
			in.StudentID, p.AccountID).Scan(&id)
	}
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]string{"id": id})
}

func (m *Module) staffStudent(ctx context.Context, p auth.Principal, conv string) (string, error) {
	if _, err := uuid.Parse(conv); err != nil {
		return "", httpx.ErrNotFound
	}
	var student string
	err := m.d.DB.QueryRow(ctx, `
		select c.student_id from app.conversations c join app.accounts a on a.id = c.student_id
		join app.staff_members s on s.account_id = $2 and s.active
		join app.accounts staff on staff.id = s.account_id and staff.deleted_at is null
		where c.id = $1 and a.deleted_at is null and (s.role = 'admin' or (s.role = 'consultant' and c.consultant_id = $2))`,
		conv, p.AccountID).Scan(&student)
	if db.IsNoRows(err) {
		return "", httpx.ErrNotFound
	}
	return student, err
}

func (m *Module) staffMessages(w http.ResponseWriter, r *http.Request) error {
	p, err := m.staffActor(r)
	if err != nil {
		return err
	}
	ctx, conv := r.Context(), chi.URLParam(r, "id")
	if _, err := m.staffStudent(ctx, p, conv); err != nil {
		return err
	}
	page := httpx.PageFrom(r)
	before, _ := strconv.ParseInt(page.Cursor, 10, 64)
	rows, err := m.d.DB.Query(ctx, `
		select x.id, x.conversation_id, x.sender_id, x.body, x.attachments, x.created_at,
		       coalesce(x.sender_id = c.student_id, false), coalesce(nullif(trim(s.display_name), ''), nullif(trim(concat_ws(' ', u.first_name, u.last_name)), ''))
		from app.messages x join app.conversations c on c.id = x.conversation_id
		left join app.staff_members s on s.account_id = x.sender_id
		left join app.students u on u.account_id = x.sender_id
		where x.conversation_id = $1 and ($2 = 0 or x.id < $2) order by x.id desc limit $3`, conv, before, page.Limit)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []Message{}
	var lastRead int64
	for rows.Next() {
		var msg Message
		if err := rows.Scan(&msg.ID, &msg.ConversationID, &msg.SenderID, &msg.Body, &msg.Attachments, &msg.CreatedAt, &msg.FromStudent, &msg.SenderName); err != nil {
			return err
		}
		if msg.FromStudent && before == 0 {
			lastRead = max(lastRead, msg.ID)
		}
		items = append(items, msg)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	if lastRead > 0 {
		if _, err := m.d.DB.Exec(ctx, `
			insert into app.conversation_reads (conversation_id, account_id, last_read_id) values ($1, $2, $3)
			on conflict (conversation_id, account_id) do update
			set last_read_id = greatest(app.conversation_reads.last_read_id, excluded.last_read_id)`, conv, p.AccountID, lastRead); err != nil {
			return err
		}
	}
	var nextCursor string
	if len(items) == page.Limit {
		nextCursor = strconv.FormatInt(items[len(items)-1].ID, 10)
	}
	for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
		items[i], items[j] = items[j], items[i]
	}
	return httpx.OK(w, map[string]any{"items": items, "nextCursor": nextCursor})
}

func (m *Module) staffSend(w http.ResponseWriter, r *http.Request) error {
	p, err := m.staffActor(r)
	if err != nil {
		return err
	}
	ctx, conv := r.Context(), chi.URLParam(r, "id")
	if _, err := m.staffStudent(ctx, p, conv); err != nil {
		return err
	}
	var in struct {
		Body            string `json:"body"`
		ClientMessageID string `json:"clientMessageId"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Body = strings.TrimSpace(in.Body)
	if in.Body == "" || utf8.RuneCountInString(in.Body) > 4000 {
		return httpx.BadRequest("message must have 1–4000 characters")
	}
	if _, err := m.d.DB.Exec(ctx, `update app.conversations set consultant_id = $2 where id = $1 and consultant_id is null`, conv, p.AccountID); err != nil {
		return err
	}
	msg, _, err := m.send(ctx, conv, p.AccountID, in.Body, in.ClientMessageID, nil, false)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, msg)
}

func (m *Module) staffWS(w http.ResponseWriter, r *http.Request) {
	p, err := m.staffActor(r)
	conv := r.URL.Query().Get("conversationId")
	if err == nil {
		_, err = m.staffStudent(r.Context(), p, conv)
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	m.stream(w, r, conv, p.AccountID, func(ctx context.Context) error {
		_, err := m.staffStudent(ctx, p, conv)
		return err
	})
}

// staffLinkedStudent resolves an already linked contact for the dashboard's record card.
func (m *Module) staffLinkedStudent(w http.ResponseWriter, r *http.Request) error {
	p, err := m.staffActor(r)
	if err != nil {
		return err
	}
	contact, err := strconv.ParseInt(r.URL.Query().Get("contactId"), 10, 64)
	if err != nil || contact <= 0 {
		return httpx.BadRequest("invalid contactId")
	}
	var student struct {
		ID           string    `json:"id"`
		BitrixStatus string    `json:"bitrixStatus"`
		CreatedAt    time.Time `json:"createdAt"`
	}
	err = m.d.DB.QueryRow(r.Context(), `
		select s.account_id, s.bitrix_status, a.created_at from app.students s
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		where s.bitrix_contact_id = $1 and ($2 or exists (
			select 1 from app.conversations c where c.student_id = s.account_id and c.consultant_id = $3))`,
		contact, p.StaffRole == auth.RoleAdmin, p.AccountID).Scan(&student.ID, &student.BitrixStatus, &student.CreatedAt)
	if db.IsNoRows(err) {
		return httpx.OK(w, map[string]any{"student": nil})
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"student": student})
}
