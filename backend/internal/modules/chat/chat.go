// Package chat — Module 10: student ↔ consultant chat. Owner: Myangaa.
//
// Messages are stored in Postgres (source of truth) and fanned out live over a WebSocket.
// Postgres notifications fan out committed messages between API instances.
// Open: whether consultants answer here (admin UI) or in Bitrix Open Lines — this design supports the former;
// a Bitrix imconnector bridge can be added as another publisher later.
package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

type Notifier interface {
	NotifyTx(ctx context.Context, tx pgx.Tx, accountID, source, title, body string, data map[string]any) error
}

type Module struct {
	d           *deps.Deps
	notify      Notifier
	hub         *Hub
	instance    string
	fanoutReady atomic.Bool
	crm         CRM
}

// CRM is our copy of Bitrix24's CRM (internal/crmsync), for who owns a deal. A deal it doesn't hold (Customer
// Center), or a copy that is off or over an hour old, is asked of Bitrix24 itself.
type CRM interface {
	// Copied reports whether these pipelines (entity type, category) are answered from the copy now.
	Copied(ctx context.Context, pipes [][2]int) bool
	// CopiedDeal is a deal as crm.item.get names its fields, when the copy is current and holds it.
	CopiedDeal(ctx context.Context, id int64) (map[string]any, bool)
	Batch(ctx context.Context, cmds map[string]bitrix.Cmd) (bitrix.BatchResult, error)
}

// New builds the module. crm may be nil: every owner is then asked of Bitrix24.
func New(d *deps.Deps, n Notifier, crm CRM) *Module {
	return &Module{d: d, notify: n, hub: NewHub(), instance: uuid.NewString(), crm: crm}
}

// Student side: one conversation per program the student is in, with that program's consultant (programs.go).
func (m *Module) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireKind(auth.KindStudent))
		r.Get("/chat", httpx.H(m.studentConversation))
		r.Post("/chat/read", httpx.H(m.studentRead))
		r.Get("/chat/messages", httpx.H(m.studentMessages))
		r.Post("/chat/messages", httpx.H(m.studentSend))
		r.Post("/chat/attachments", httpx.H(m.studentUpload))
		r.Get("/chat/attachments/{attachmentID}", httpx.H(m.studentDownload))
		r.Get("/chat/ws", m.studentWS)
	})
}

// Staff side.
func (m *Module) AdminRoutes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireStaff(auth.RoleConsultant))
		r.Get("/chat/student", httpx.H(m.staffLinkedStudent))
		r.Get("/chat/conversations", httpx.H(m.staffConversations))
		r.Get("/chat/filters", httpx.H(m.staffChatFilters))
		r.Post("/chat/conversations", httpx.H(m.openStaffConversation))
		r.Get("/chat/conversations/{id}/messages", httpx.H(m.staffMessages))
		r.Post("/chat/conversations/{id}/messages", httpx.H(m.staffSend))
		r.Post("/chat/conversations/{id}/attachments", httpx.H(m.staffUpload))
		r.Get("/chat/conversations/{id}/attachments/{attachmentID}", httpx.H(m.staffDownload))
		r.Post("/chat/conversations/{id}/assign", httpx.NotImplemented("Myangaa"))
		r.Get("/chat/ws", m.staffWS)
	})
	// Editors too: a KT agent may be one, and hears about KT messages here.
	r.With(auth.RequireStaff(auth.RoleConsultant, auth.RoleEditor)).Get("/chat/alerts", httpx.H(m.staffAlerts))
}

type Message struct {
	ID             int64     `json:"id"`
	ConversationID string    `json:"conversationId"`
	FromStudent    bool      `json:"fromStudent"`
	SenderName     *string   `json:"senderName"`
	SenderID       *string   `json:"senderId"`
	Body           string    `json:"body"`
	Attachments    []any     `json:"attachments"`
	CreatedAt      time.Time `json:"createdAt"`
}

// conversationFor returns (and lazily creates) the student's conversation for a program (programs.go).
func (m *Module) conversationFor(ctx context.Context, studentID, program string) (string, error) {
	var id string
	err := m.d.DB.QueryRow(ctx, `
		insert into app.conversations (student_id, program) values ($1, $2)
		on conflict (student_id, program) do update set student_id = excluded.student_id returning id`, studentID, program).Scan(&id)
	return id, err
}

// studentConversation: the student's conversation for ?program= (their main program without it) and how many
// staff messages they haven't read (the chat tab's badge in the app).
func (m *Module) studentConversation(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	id, program, err := m.studentConv(r, p.AccountID)
	if err != nil {
		return err
	}
	var unread int
	if err := m.d.DB.QueryRow(r.Context(), `
		select count(*) from app.messages x
		where x.conversation_id = $1 and x.sender_id is distinct from $2
		  and x.id > coalesce((select last_read_id from app.conversation_reads where conversation_id = $1 and account_id = $2), 0)`,
		id, p.AccountID).Scan(&unread); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"id": id, "unread": unread, "program": program})
}

// studentRead: POST /v1/chat/read. The app calls it while the chat screen is in front (on open, and when a
// message arrives there), so the tab's badge clears. Everything up to the newest message counts as read.
func (m *Module) studentRead(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	conv, program, err := m.studentConv(r, p.AccountID)
	if err != nil {
		return err
	}
	if err := m.studentSaw(r.Context(), conv, program, p.AccountID); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusNoContent, nil)
}

// studentSaw marks the student's chat read. KT messages are also in their inbox (notifyKT), so those rows are read too.
func (m *Module) studentSaw(ctx context.Context, conv, program, account string) error {
	if err := m.markRead(ctx, conv, account); err != nil || program != KTProgram {
		return err
	}
	_, err := m.d.DB.Exec(ctx, `update app.notifications set read_at = now()
		where account_id = $1 and read_at is null and data->>'ktChat' = 'true' and data->>'conversationId' = $2`, account, conv)
	return err
}

// markRead moves account's read marker in conv to the newest message (never backwards).
func (m *Module) markRead(ctx context.Context, conv, account string) error {
	_, err := m.d.DB.Exec(ctx, `
		insert into app.conversation_reads (conversation_id, account_id, last_read_id)
		select $1, $2, max(id) from app.messages where conversation_id = $1 having max(id) is not null
		on conflict (conversation_id, account_id) do update
		set last_read_id = greatest(app.conversation_reads.last_read_id, excluded.last_read_id)`, conv, account)
	return err
}

func (m *Module) studentMessages(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	conv, program, err := m.studentConv(r, p.AccountID)
	if err != nil {
		return err
	}
	page := httpx.PageFrom(r)
	before, _ := strconv.ParseInt(page.Cursor, 10, 64)
	items, err := m.Messages(r.Context(), conv, before, page.Limit)
	if err != nil {
		return err
	}
	if before == 0 { // the newest page is on screen: the student has seen it
		if err := m.studentSaw(r.Context(), conv, program, p.AccountID); err != nil {
			return err
		}
	}
	return httpx.OK(w, map[string]any{"items": items})
}

func (m *Module) studentSend(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var in struct {
		Body            string `json:"body"`
		ClientMessageID string `json:"clientMessageId"`
		Attachments     []any  `json:"attachments"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if len(in.Attachments) != 0 {
		return httpx.BadRequest("upload chat files through /chat/attachments")
	}
	in.Body = strings.TrimSpace(in.Body)
	if in.Body == "" || utf8.RuneCountInString(in.Body) > 4000 {
		return httpx.BadRequest("message must have 1–4000 characters")
	}
	conv, _, err := m.studentConv(r, p.AccountID)
	if err != nil {
		return err
	}
	msg, _, err := m.send(r.Context(), conv, p.AccountID, in.Body, in.ClientMessageID, nil, false)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, msg)
}

// ConversationFor is the student's conversation for a program (made on first use); "" is their main program.
// The staff dashboard uses it too.
func (m *Module) ConversationFor(ctx context.Context, studentID, program string) (string, error) {
	program, err := m.programFor(ctx, studentID, program)
	if err != nil {
		return "", err
	}
	return m.conversationFor(ctx, studentID, program)
}

// Messages: a conversation's messages, newest first, older than before (0 = from the newest).
func (m *Module) Messages(ctx context.Context, conv string, before int64, limit int) ([]Message, error) {
	if before <= 0 {
		before = 1 << 62
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := m.d.DB.Query(ctx, `
		select m.id, m.conversation_id, m.sender_id, m.sender_id is not distinct from c.student_id,
		       coalesce(nullif(trim(s.display_name), ''), nullif(trim(concat_ws(' ', u.last_name, u.first_name)), '')), m.body, m.attachments, m.created_at
		from app.messages m join app.conversations c on c.id = m.conversation_id
		left join app.staff_members s on s.account_id = m.sender_id and m.sender_id <> c.student_id
		left join app.students u on u.account_id = m.sender_id
		where m.conversation_id = $1 and m.id < $2 order by m.id desc limit $3`, conv, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Message{}
	for rows.Next() {
		var msg Message
		if err := rows.Scan(&msg.ID, &msg.ConversationID, &msg.SenderID, &msg.FromStudent, &msg.SenderName, &msg.Body,
			&msg.Attachments, &msg.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, msg)
	}
	return items, rows.Err()
}

// Send stores a message, publishes it live and pushes it to the other side if they are offline. The staff
// dashboard calls it with the staff member's account as sender (its routes check who may write first).
func (m *Module) Send(ctx context.Context, conv, senderID, body, clientMessageID string) (Message, error) {
	msg, _, err := m.send(ctx, conv, senderID, body, clientMessageID, nil, true)
	return msg, err
}

// send stores, publishes live, and queues the push to the other side (notifyJob).
func (m *Module) send(ctx context.Context, conv, senderID, body, clientMessageID string, attachments []any, recordAuthorized bool) (Message, bool, error) {
	if err := validateClientMessageID(clientMessageID); err != nil {
		return Message{}, false, err
	}
	if attachments == nil {
		attachments = []any{}
	}
	msg := Message{ConversationID: conv, SenderID: &senderID, Body: body, Attachments: attachments}
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return msg, false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	// Serialize inserts in this conversation so message IDs also order committed messages.
	if err := tx.QueryRow(ctx, `select c.id, c.student_id = sender.id from app.conversations c
		join app.accounts student on student.id = c.student_id and student.deleted_at is null
		join app.accounts sender on sender.id = $2 and sender.deleted_at is null
		left join app.staff_members staff on staff.account_id = sender.id and staff.active
		where c.id = $1 and ((c.student_id = sender.id and sender.kind = 'student')
			or (sender.kind = 'staff' and (staff.role = 'admin'
				or (staff.role = 'consultant' and c.consultant_id = sender.id)
				or ($3 and staff.role in ('consultant', 'editor')))))
		for update of c`, conv, senderID, recordAuthorized).Scan(&conv, &msg.FromStudent); err != nil {
		if db.IsNoRows(err) {
			err = httpx.ErrNotFound
		}
		return msg, false, err
	}
	if clientMessageID != "" {
		err = tx.QueryRow(ctx, `
			select m.id, m.body, m.attachments, m.created_at,
			       coalesce((select nullif(trim(display_name), '') from app.staff_members where account_id = $2),
			                (select nullif(trim(concat_ws(' ', last_name, first_name)), '') from app.students where account_id = $2))
			from app.messages m where m.conversation_id = $1 and m.sender_id = $2 and m.client_message_id = $3`,
			conv, senderID, clientMessageID).Scan(&msg.ID, &msg.Body, &msg.Attachments, &msg.CreatedAt, &msg.SenderName)
		if err == nil {
			return msg, false, nil
		}
		if !db.IsNoRows(err) {
			return msg, false, err
		}
	}
	err = tx.QueryRow(ctx, `
		with ins as (insert into app.messages (conversation_id, sender_id, body, attachments, client_message_id) values ($1, $2, $3, $4, nullif($5, ''))
		             returning id, created_at)
		update app.conversations c set last_message_at = ins.created_at from ins where c.id = $1
		returning ins.id, ins.created_at,
		          coalesce((select nullif(trim(display_name), '') from app.staff_members where account_id = $2),
		                   (select nullif(trim(concat_ws(' ', last_name, first_name)), '') from app.students where account_id = $2))`, conv, senderID, body, attachments, clientMessageID).Scan(&msg.ID, &msg.CreatedAt, &msg.SenderName)
	if err != nil {
		return msg, false, err
	}
	if _, err := tx.Exec(ctx, `select pg_notify('eduline_chat', $1)`, m.instance+":"+strconv.FormatInt(msg.ID, 10)); err != nil {
		return msg, false, err
	}
	if err := jobs.EnqueueTx(ctx, tx, jobs.KindChatNotify, map[string]int64{"messageId": msg.ID}); err != nil {
		return msg, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return msg, false, err
	}
	m.hub.Publish(conv, msg)

	return msg, true, nil
}

// notifyJob (KindChatNotify) pushes one message to the other side unless they have the chat open. It is queued with
// the message, so a dropped connection or Bitrix24 not answering delays the push instead of losing it. Whether the
// chat is open is known only where the sockets are, so this assumes the API runs its own worker (WORKER_INLINE).
func (m *Module) notifyJob(ctx context.Context, payload json.RawMessage) error {
	var in struct {
		MessageID int64 `json:"messageId"`
	}
	if err := json.Unmarshal(payload, &in); err != nil {
		return err
	}
	var conv, body, recipient, program string
	var fromStudent, attached bool
	var consultantID *string
	err := m.d.DB.QueryRow(ctx, `select c.id, x.body, c.student_id, c.program, x.sender_id is not distinct from c.student_id,
			jsonb_array_length(x.attachments) > 0, c.consultant_id
		from app.messages x join app.conversations c on c.id = x.conversation_id where x.id = $1`, in.MessageID).
		Scan(&conv, &body, &recipient, &program, &fromStudent, &attached, &consultantID)
	if db.IsNoRows(err) {
		return nil // deleted since
	}
	if err != nil {
		return err
	}
	if body == "" && attached {
		body = "Хавсралт илгээсэн"
	}
	if program == KTProgram {
		return m.notifyKT(ctx, conv, recipient, body, in.MessageID, fromStudent)
	}
	data := map[string]any{"route": "/chat", "conversationId": conv, "messageId": in.MessageID}
	if fromStudent {
		check, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		owner, err := m.studentMessageRecipient(check, conv, consultantID)
		if err != nil {
			return fmt.Errorf("chat notification owner: %w", err) // the queue tries again
		}
		if owner == nil {
			return nil
		}
		recipient = *owner
	} else if program != "" {
		data["group"] = program // the app opens this program's chat
	}
	if m.hub.Online(conv, recipient) {
		return nil
	}
	return m.tellOnce(ctx, recipient, "chat", "Шинэ мессеж", truncate(body, 120), in.MessageID, data)
}

// tellOnce notifies one person of a message, once however often the job runs.
func (m *Module) tellOnce(ctx context.Context, recipient, source, title, body string, messageID int64, data map[string]any) error {
	return pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var told bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from app.notifications
			where account_id = $1 and source = $3 and data->>'messageId' = $2)`, recipient, strconv.FormatInt(messageID, 10), source).Scan(&told); err != nil || told {
			return err
		}
		return m.notify.NotifyTx(ctx, tx, recipient, source, title, body, data)
	})
}

func (m *Module) studentWS(w http.ResponseWriter, r *http.Request) {
	p := auth.MustFrom(r.Context())
	conv, _, err := m.studentConv(r, p.AccountID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	m.stream(w, r, conv, p.AccountID, func(ctx context.Context) error {
		var active bool
		err := m.d.DB.QueryRow(ctx, `select exists(select 1 from app.accounts
			where id = $1 and kind = 'student' and deleted_at is null)`, p.AccountID).Scan(&active)
		if err == nil && !active {
			return httpx.ErrForbidden
		}
		return err
	})
}

func (m *Module) stream(w http.ResponseWriter, r *http.Request, conv, account string, authorize func(context.Context) error) {
	ch := m.hub.Subscribe(conv, account)
	defer m.hub.Unsubscribe(conv, account, ch)
	options := &websocket.AcceptOptions{Subprotocols: []string{"eduline-chat"}}
	if r.URL.Path == "/v1/chat/ws" {
		options.OriginPatterns = m.d.Config.CORSOrigins
	}
	c, err := websocket.Accept(w, r, options)
	if err != nil {
		return
	}
	defer c.CloseNow() //nolint:errcheck
	expires := auth.MustFrom(r.Context()).TokenExpiresAt
	deadline := time.Now().Add(14 * time.Minute)
	if !expires.IsZero() && expires.Before(deadline) {
		deadline = expires
	}
	lifetime, cancel := context.WithDeadline(r.Context(), deadline)
	defer cancel()
	ctx := c.CloseRead(lifetime) // clients send over POST; the socket is receive-only
	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			if !canStream(ctx, authorize) {
				_ = c.Close(websocket.StatusPolicyViolation, "conversation inaccessible")
				return
			}
			pingCtx, done := context.WithTimeout(ctx, 5*time.Second)
			err := c.Ping(pingCtx)
			done()
			if err != nil {
				return
			}
		case msg, ok := <-ch:
			if !ok {
				return
			}
			if !canStream(ctx, authorize) {
				_ = c.Close(websocket.StatusPolicyViolation, "conversation inaccessible")
				return
			}
			writeCtx, done := context.WithTimeout(ctx, 5*time.Second)
			err := wsjson.Write(writeCtx, c, map[string]any{"type": "message", "message": msg})
			done()
			if err != nil {
				return
			}
		}
	}
}

func canStream(ctx context.Context, authorize func(context.Context) error) bool {
	check, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return authorize(check) == nil
}

/* ───────────── Hub ───────────── */

type Hub struct {
	mu   sync.RWMutex
	subs map[string]map[chan Message]string // conversation → channel → account
}

func NewHub() *Hub { return &Hub{subs: map[string]map[chan Message]string{}} }

func (h *Hub) Subscribe(conv, account string) chan Message {
	ch := make(chan Message, 16)
	h.mu.Lock()
	if h.subs[conv] == nil {
		h.subs[conv] = map[chan Message]string{}
	}
	h.subs[conv][ch] = account
	h.mu.Unlock()
	return ch
}

func (h *Hub) Unsubscribe(conv, _ string, ch chan Message) {
	h.mu.Lock()
	delete(h.subs[conv], ch)
	if len(h.subs[conv]) == 0 {
		delete(h.subs, conv)
	}
	h.mu.Unlock()
}

// Publish queues the message or disconnects a slow subscriber so it can catch up from history.
func (h *Hub) Publish(conv string, msg Message) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[conv] {
		select {
		case ch <- msg:
		default:
			delete(h.subs[conv], ch)
			close(ch)
		}
	}
}

func (h *Hub) Online(conv, account string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, a := range h.subs[conv] {
		if a == account {
			return true
		}
	}
	return false
}

func validateClientMessageID(id string) error {
	if len(id) > 100 || strings.ContainsFunc(id, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_')
	}) {
		return httpx.BadRequest("invalid clientMessageId")
	}
	return nil
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
