package kt

// The KT chat: a student and the KT agents, apart from the student's chat with their consultant. The messages are
// the chat module's (a conversation with program "kt"), so sending, files, live updates and pushes are the same
// code; this file is who may read and answer it. Every KT agent shares one inbox, and any of them can answer.
// Students use /v1/chat with ?program=kt.

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/chat"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// Chat is the part of the chat module the KT section uses.
type Chat interface {
	ConversationFor(ctx context.Context, studentID, program string) (string, error)
	Messages(ctx context.Context, conv string, before int64, limit int) ([]chat.Message, error)
	Send(ctx context.Context, conv, senderID, body, clientMessageID string) (chat.Message, error)
	RecordUpload(w http.ResponseWriter, r *http.Request, conv, sender string, authorize func(context.Context) error) error
	RecordDownload(w http.ResponseWriter, r *http.Request, conv string) error
	RecordSocket(w http.ResponseWriter, r *http.Request, conv, account string, authorize func(context.Context) error)
}

const (
	chatBodyMax  = 4000
	chatPageSize = 100
)

// conversation is one student's KT chat in the agents' inbox, with their KT number in short.
type conversation struct {
	ID            string     `json:"id"`
	StudentID     string     `json:"studentId"`
	StudentName   string     `json:"studentName"`
	KoreanNumber  *string    `json:"koreanNumber"`
	DealStatus    *string    `json:"dealStatus"`
	LastMessageAt *time.Time `json:"lastMessageAt"`
	LastMessage   *string    `json:"lastMessage"`
	Unread        int        `json:"unread"`
	Unanswered    bool       `json:"unanswered"`
}

// chatUnread counts the student's messages nobody has dealt with, for conversation c and reader $1: after the
// reader's own last read and after the last staff answer, so a chat a colleague answered isn't new to the others.
const chatUnread = `(select count(*) from app.messages x where x.conversation_id = c.id and x.sender_id = c.student_id
	and x.id > greatest(
		coalesce((select last_read_id from app.conversation_reads r where r.conversation_id = c.id and r.account_id = $1), 0),
		coalesce((select max(id) from app.messages y where y.conversation_id = c.id and y.sender_id is distinct from c.student_id), 0)))`

// chatUnanswered: the last message is the student's, whoever has read it. Opening a chat doesn't answer it.
const chatUnanswered = `coalesce((select x.sender_id = c.student_id from app.messages x where x.conversation_id = c.id order by x.id desc limit 1), false)`

const chatSelect = `
	select c.id::text, c.student_id::text, trim(concat_ws(' ', s.last_name, s.first_name)) as student_name,
	       d.korean_number, d.status, c.last_message_at,
	       (select case when x.body = '' and jsonb_array_length(x.attachments) > 0 then 'Хавсралт илгээсэн' else x.body end
	        from app.messages x where x.conversation_id = c.id order by x.id desc limit 1) as last_message,
	       ` + chatUnread + ` as unread, ` + chatUnanswered + ` as unanswered
	from app.conversations c
	join app.students s on s.account_id = c.student_id
	join app.accounts a on a.id = c.student_id and a.deleted_at is null
	left join lateral (
		select korean_number, status from app.kt_deals where student_id = c.student_id
		order by (status not in ('cancelled', 'ended')) desc, created_at desc limit 1) d on true
	where c.program = '` + chat.KTProgram + `'`

func scanChat(row pgx.CollectableRow) (conversation, error) {
	var c conversation
	return c, row.Scan(&c.ID, &c.StudentID, &c.StudentName, &c.KoreanNumber, &c.DealStatus, &c.LastMessageAt, &c.LastMessage, &c.Unread, &c.Unanswered)
}

// GET /admin/v1/kt/chats?q=&unanswered=1&cursor= → {items, nextCursor}: the chats with a message, newest first.
func (m *Module) listChats(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canSeeDeals() {
		return httpx.ErrForbidden
	}
	q := r.URL.Query()
	cursor := q.Get("cursor")
	if cursor != "" && uuid.Validate(cursor) != nil {
		return httpx.BadRequest("invalid cursor")
	}
	limit := httpx.PageFrom(r).Limit
	text := strings.TrimSpace(q.Get("q"))
	rows, err := m.d.DB.Query(r.Context(), `with chats as (`+chatSelect+` and c.last_message_at is not null
		  and (nullif($2, '')::uuid is null or (c.last_message_at, c.id) <
		       (select k.last_message_at, k.id from app.conversations k where k.id = nullif($2, '')::uuid)))
		select * from chats
		where (not $3 or unanswered) and ($4 = '' or strpos(lower(student_name), lower($4)) > 0
		       or coalesce(korean_number, '') like $6 or strpos(lower(coalesce(last_message, '')), lower($4)) > 0)
		order by last_message_at desc, id::uuid desc limit $5`,
		a.AccountID, cursor, q.Get("unanswered") == "1", text, limit+1, numberPattern(text))
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, scanChat)
	if err != nil {
		return err
	}
	if items == nil {
		items = []conversation{}
	}
	var next *string
	if len(items) > limit {
		items = items[:limit]
		next = &items[limit-1].ID
	}
	return httpx.OK(w, map[string]any{"items": items, "nextCursor": next})
}

// chatByID is a KT chat as the caller sees it; any other conversation (a consultant's) is a 404.
func (m *Module) chatByID(ctx context.Context, reader, id string) (conversation, error) {
	if uuid.Validate(id) != nil {
		return conversation{}, httpx.ErrNotFound
	}
	rows, err := m.d.DB.Query(ctx, chatSelect+` and c.id = $2`, reader, id)
	if err != nil {
		return conversation{}, err
	}
	c, err := pgx.CollectExactlyOneRow(rows, scanChat)
	if db.IsNoRows(err) {
		return c, httpx.ErrNotFound
	}
	return c, err
}

// POST /admin/v1/kt/chats {studentId} → the student's KT chat, made on first use, so the agent can write first.
func (m *Module) openChat(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canWork() {
		return httpx.ErrForbidden
	}
	var in struct {
		StudentID string `json:"studentId"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if uuid.Validate(in.StudentID) != nil {
		return httpx.ErrNotFound
	}
	if err := m.mayReach(r.Context(), a, in.StudentID); err != nil {
		return err
	}
	id, err := m.chat.ConversationFor(r.Context(), in.StudentID, chat.KTProgram)
	if err != nil {
		return err
	}
	c, err := m.chatByID(r.Context(), a.AccountID, id)
	if err != nil {
		return err
	}
	return httpx.OK(w, c)
}

// GET /admin/v1/kt/chats/{id}/messages?cursor= → {conversation, items, nextCursor}: oldest first, the latest 100 or
// the 100 before cursor. Reading the latest marks them read for the caller.
func (m *Module) chatMessages(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canSeeDeals() {
		return httpx.ErrForbidden
	}
	ctx := r.Context()
	c, err := m.chatByID(ctx, a.AccountID, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	before, _ := strconv.ParseInt(r.URL.Query().Get("cursor"), 10, 64)
	items, err := m.chat.Messages(ctx, c.ID, before, chatPageSize)
	if err != nil {
		return err
	}
	slices.Reverse(items)
	if before == 0 && len(items) > 0 {
		if _, err := m.d.DB.Exec(ctx, `
			insert into app.conversation_reads (conversation_id, account_id, last_read_id) values ($1, $2, $3)
			on conflict (conversation_id, account_id) do update
			set last_read_id = greatest(app.conversation_reads.last_read_id, excluded.last_read_id)`,
			c.ID, a.AccountID, items[len(items)-1].ID); err != nil {
			return err
		}
	}
	next := ""
	if len(items) == chatPageSize {
		next = strconv.FormatInt(items[0].ID, 10)
	}
	return httpx.OK(w, map[string]any{"conversation": c, "items": items, "nextCursor": next})
}

// writableChat: the chat in the path, for someone who may answer it.
func (m *Module) writableChat(r *http.Request) (access, string, error) {
	a := accessFrom(r.Context())
	if !a.canWork() {
		return a, "", httpx.ErrForbidden
	}
	c, err := m.chatByID(r.Context(), a.AccountID, chi.URLParam(r, "id"))
	return a, c.ID, err
}

// POST /admin/v1/kt/chats/{id}/messages {body, clientMessageId} → the message. The student gets a push unless they
// have the chat open.
func (m *Module) chatSend(w http.ResponseWriter, r *http.Request) error {
	a, conv, err := m.writableChat(r)
	if err != nil {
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
	if in.Body == "" || utf8.RuneCountInString(in.Body) > chatBodyMax {
		return httpx.BadRequest("message must have 1–4000 characters")
	}
	msg, err := m.chat.Send(r.Context(), conv, a.AccountID, in.Body, in.ClientMessageID)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, msg)
}

// POST /admin/v1/kt/chats/{id}/attachments (multipart: file, body, clientMessageId)
func (m *Module) chatUpload(w http.ResponseWriter, r *http.Request) error {
	a, conv, err := m.writableChat(r)
	if err != nil {
		return err
	}
	return m.chat.RecordUpload(w, r, conv, a.AccountID, m.stillAllowed(r, access.canWork))
}

// GET /admin/v1/kt/chats/{id}/attachments/{attachmentID} → redirects to the private file.
func (m *Module) chatDownload(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canSeeDeals() {
		return httpx.ErrForbidden
	}
	c, err := m.chatByID(r.Context(), a.AccountID, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	return m.chat.RecordDownload(w, r, c.ID)
}

// GET /admin/v1/kt/chats/{id}/ws: live messages of one chat.
func (m *Module) chatWS(w http.ResponseWriter, r *http.Request) {
	a := accessFrom(r.Context())
	if !a.canSeeDeals() {
		httpx.WriteError(w, r, httpx.ErrForbidden)
		return
	}
	c, err := m.chatByID(r.Context(), a.AccountID, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	m.chat.RecordSocket(w, r, c.ID, a.AccountID, m.stillAllowed(r, access.canSeeDeals))
}

// stillAllowed re-reads the caller's access, for a socket that stays open or a slow upload.
func (m *Module) stillAllowed(r *http.Request, can func(access) bool) func(context.Context) error {
	p := auth.MustFrom(r.Context())
	return func(ctx context.Context) error {
		a, err := m.loadAccess(ctx, p)
		if err != nil {
			return err
		}
		if !can(a) {
			return httpx.ErrForbidden
		}
		return nil
	}
}

// unreadChats: how many KT chats wait for an answer the caller hasn't seen (the tab's and the menu's count).
func (m *Module) unreadChats(ctx context.Context, reader string) (int, error) {
	var n int
	err := m.d.DB.QueryRow(ctx, `select count(*) from app.conversations c
		join app.accounts a on a.id = c.student_id and a.deleted_at is null
		where c.program = '`+chat.KTProgram+`' and c.last_message_at is not null and `+chatUnread+` > 0`, reader).Scan(&n)
	return n, err
}

// studentChatUnread: the agent's messages the student hasn't read. It never makes the chat.
func (m *Module) studentChatUnread(ctx context.Context, student string) (int, error) {
	var n int
	err := m.d.DB.QueryRow(ctx, `
		select count(*) from app.conversations c join app.messages x on x.conversation_id = c.id
		where c.student_id = $1 and c.program = '`+chat.KTProgram+`' and x.sender_id is distinct from c.student_id
		  and x.id > coalesce((select last_read_id from app.conversation_reads r where r.conversation_id = c.id and r.account_id = $1), 0)`,
		student).Scan(&n)
	return n, err
}
