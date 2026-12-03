// Package chat — Module 10: student ↔ consultant chat. Owner: Myangaa.
//
// Messages are stored in Postgres (source of truth) and fanned out live over a WebSocket.
// The Hub is in-process; with more than one API instance, publish through Postgres LISTEN/NOTIFY
// (TODO in Hub.Publish). Offline recipients get a push via notifications.Notify.
// Open: whether consultants answer here (admin UI) or in Bitrix Open Lines — this design supports the former;
// a Bitrix imconnector bridge can be added as another publisher later.
package chat

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type Notifier interface {
	Notify(ctx context.Context, accountID, source, title, body string, data map[string]any) error
}

type Module struct {
	d      *deps.Deps
	notify Notifier
	hub    *Hub
}

func New(d *deps.Deps, n Notifier) *Module { return &Module{d: d, notify: n, hub: NewHub()} }

// Student side: one conversation per student, with their consultant.
func (m *Module) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireKind(auth.KindStudent))
		r.Get("/chat", httpx.H(m.studentConversation))
		r.Get("/chat/messages", httpx.H(m.studentMessages))
		r.Post("/chat/messages", httpx.H(m.studentSend))
		r.Get("/chat/ws", m.studentWS)
	})
}

// Staff side.
func (m *Module) AdminRoutes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireStaff(auth.RoleConsultant))
		r.Get("/chat/conversations", httpx.NotImplemented("Myangaa"))                 // mine / unassigned, unread counts
		r.Get("/chat/conversations/{id}/messages", httpx.NotImplemented("Myangaa"))
		r.Post("/chat/conversations/{id}/messages", httpx.NotImplemented("Myangaa"))   // use m.send
		r.Post("/chat/conversations/{id}/assign", httpx.NotImplemented("Myangaa"))
		r.Get("/chat/ws", httpx.NotImplemented("Myangaa"))                             // all my conversations
	})
}

type Message struct {
	ID             int64     `json:"id"`
	ConversationID string    `json:"conversationId"`
	SenderID       *string   `json:"senderId"`
	Body           string    `json:"body"`
	Attachments    []any     `json:"attachments"`
	CreatedAt      time.Time `json:"createdAt"`
}

// conversationFor returns (and lazily creates) the student's conversation.
func (m *Module) conversationFor(ctx context.Context, studentID string) (string, error) {
	var id string
	err := m.d.DB.QueryRow(ctx, `
		insert into app.conversations (student_id) values ($1)
		on conflict (student_id) do update set student_id = excluded.student_id returning id`, studentID).Scan(&id)
	return id, err
}

func (m *Module) studentConversation(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	id, err := m.conversationFor(r.Context(), p.AccountID)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"id": id})
}

func (m *Module) studentMessages(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	conv, err := m.conversationFor(r.Context(), p.AccountID)
	if err != nil {
		return err
	}
	page := httpx.PageFrom(r)
	before, _ := strconv.ParseInt(page.Cursor, 10, 64)
	if before == 0 {
		before = 1 << 62
	}
	rows, err := m.d.DB.Query(r.Context(), `
		select id, conversation_id, sender_id, body, attachments, created_at from app.messages
		where conversation_id = $1 and id < $2 order by id desc limit $3`, conv, before, page.Limit)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []Message{}
	for rows.Next() {
		var msg Message
		if err := rows.Scan(&msg.ID, &msg.ConversationID, &msg.SenderID, &msg.Body, &msg.Attachments, &msg.CreatedAt); err != nil {
			return err
		}
		items = append(items, msg)
	}
	return httpx.OK(w, map[string]any{"items": items})
}

func (m *Module) studentSend(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var in struct {
		Body        string `json:"body"`
		Attachments []any  `json:"attachments"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Body == "" && len(in.Attachments) == 0 {
		return httpx.BadRequest("empty message")
	}
	conv, err := m.conversationFor(r.Context(), p.AccountID)
	if err != nil {
		return err
	}
	msg, err := m.send(r.Context(), conv, p.AccountID, in.Body, in.Attachments)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, msg)
}

// send stores, publishes live, and pushes to the other side if they are offline.
func (m *Module) send(ctx context.Context, conv, senderID, body string, attachments []any) (Message, error) {
	if attachments == nil {
		attachments = []any{}
	}
	msg := Message{ConversationID: conv, SenderID: &senderID, Body: body, Attachments: attachments}
	err := m.d.DB.QueryRow(ctx, `
		with ins as (insert into app.messages (conversation_id, sender_id, body, attachments) values ($1, $2, $3, $4)
		             returning id, created_at)
		update app.conversations c set last_message_at = ins.created_at from ins where c.id = $1
		returning ins.id, ins.created_at`, conv, senderID, body, attachments).Scan(&msg.ID, &msg.CreatedAt)
	if err != nil {
		return msg, err
	}
	m.hub.Publish(conv, msg)

	var studentID string
	var consultantID *string
	if err := m.d.DB.QueryRow(ctx, `select student_id, consultant_id from app.conversations where id = $1`, conv).
		Scan(&studentID, &consultantID); err != nil && !db.IsNoRows(err) {
		return msg, err
	}
	recipient := studentID
	if senderID == studentID {
		if consultantID == nil {
			return msg, nil // unassigned: shows in the staff queue
		}
		recipient = *consultantID
	}
	if !m.hub.Online(conv, recipient) {
		_ = m.notify.Notify(ctx, recipient, "chat", "Шинэ мессеж", truncate(body, 120), map[string]any{"route": "/chat"})
	}
	return msg, nil
}

func (m *Module) studentWS(w http.ResponseWriter, r *http.Request) {
	p := auth.MustFrom(r.Context())
	conv, err := m.conversationFor(r.Context(), p.AccountID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: m.d.Config.CORSOrigins})
	if err != nil {
		return
	}
	defer c.CloseNow() //nolint:errcheck
	ch := m.hub.Subscribe(conv, p.AccountID)
	defer m.hub.Unsubscribe(conv, p.AccountID, ch)

	ctx := c.CloseRead(r.Context()) // clients send over POST; the socket is receive-only
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-ch:
			if err := wsjson.Write(ctx, c, map[string]any{"type": "message", "message": msg}); err != nil {
				return
			}
		}
	}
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
	h.mu.Unlock()
}

// Publish — TODO(Myangaa): for multiple instances, `pg_notify('chat', …)` here and LISTEN in each instance.
func (h *Hub) Publish(conv string, msg Message) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.subs[conv] {
		select {
		case ch <- msg:
		default: // slow client: it will catch up via GET /chat/messages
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

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
