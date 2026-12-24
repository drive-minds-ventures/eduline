package teamchat

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

// Live updates. Each open dashboard has one socket for all of its person's chats. A change is announced with Postgres
// NOTIFY in its own transaction; every API instance hears it (RunLive), looks up who is in the chat at that moment and
// tells those who are connected here. Someone taken out of a chat hears nothing more of it. If the listener is down the
// dashboard still polls.

const channel = "eduline_team_chat"

// notice is what is announced: ids only.
type notice struct {
	ChatID    string   `json:"c"`
	MessageID int64    `json:"m,omitempty"` // a new message
	Read      bool     `json:"r,omitempty"` // someone read the chat
	Also      []string `json:"a,omitempty"` // people to tell who are no longer in the chat
}

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// announce: at most peopleMax ids of 39 bytes would pass NOTIFY's 8000-byte limit, so a long list goes in parts.
func announce(ctx context.Context, x execer, n notice) error {
	const part = 150
	rest := n.Also
	for {
		n.Also = rest[:min(part, len(rest))]
		rest = rest[len(n.Also):]
		raw, err := json.Marshal(n)
		if err != nil {
			return err
		}
		if _, err := x.Exec(ctx, `select pg_notify($1, $2)`, channel, string(raw)); err != nil || len(rest) == 0 {
			return err
		}
		n = notice{ChatID: n.ChatID}
	}
}

// LiveEvent is what a dashboard hears: which chat changed, and for a new message what to show in a notification.
type LiveEvent struct {
	Type   string `json:"type"` // message, changed, read
	ChatID string `json:"chatId"`
	// Alert is set for a message to show: written by someone else, or the line that brought this person in, in a chat they haven't muted.
	Alert *Alert `json:"alert,omitempty"`
}

type Alert struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Team  string `json:"team"`
	Preview
}

// RunLive listens until ctx ends. cmd/eduline starts it with the API.
func (m *Module) RunLive(ctx context.Context) {
	for ctx.Err() == nil {
		err := m.listen(ctx)
		if ctx.Err() != nil {
			return
		}
		slog.WarnContext(ctx, "team chat: live updates disconnected", "error", err)
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}

func (m *Module) listen(ctx context.Context) error {
	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(startup, m.d.DB.Config().ConnConfig)
	if err != nil {
		return err
	}
	defer func() {
		closing, done := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer done()
		_ = conn.Close(closing)
	}()
	if _, err := conn.Exec(startup, "listen "+channel); err != nil {
		return err
	}
	m.hub.closeAll() // anything announced while nobody listened was missed: dashboards reconnect and read again
	for {
		got, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		var n notice
		if err := json.Unmarshal([]byte(got.Payload), &n); err != nil {
			slog.WarnContext(ctx, "team chat: unreadable notice", "error", err)
			continue
		}
		if err := m.deliver(ctx, n); err != nil {
			return err // the dashboards reconnect with the listener and read again
		}
	}
}

// deliver tells the connected people of the chat.
func (m *Module) deliver(ctx context.Context, n notice) error {
	online := m.hub.online()
	if len(online) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for _, id := range n.Also {
		m.hub.send(id, LiveEvent{Type: "changed", ChatID: n.ChatID})
	}
	rows, err := m.d.DB.Query(ctx, `select account_id::text from app.team_chat_people where chat_id = $1 and account_id = any ($2::uuid[])`, n.ChatID, online)
	if err != nil {
		return err
	}
	people, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, id := range people {
		ev := LiveEvent{Type: "changed", ChatID: n.ChatID}
		switch {
		case n.Read:
			ev.Type = "read"
		case n.MessageID > 0:
			ev.Type = "message"
			c, err := m.chat(ctx, id, n.ChatID)
			if err != nil {
				continue // taken out this moment
			}
			// The last message is the new one unless another followed at once; that one brings its own notice.
			l := c.LastMessage
			forThem := l != nil && l.ID == n.MessageID && l.SenderID != id && !l.Deleted && (l.Event == nil || slices.Contains(l.Event.IDs, id))
			if forThem && !c.Muted {
				ev.Alert = &Alert{Kind: c.Kind, Title: c.Title, Team: c.Team, Preview: *l}
			}
		}
		m.hub.send(id, ev)
	}
	return nil
}

// GET /admin/v1/team-chat/ws
func (m *Module) socket(w http.ResponseWriter, r *http.Request) {
	p := auth.MustFrom(r.Context())
	ch := m.hub.join(p.AccountID)
	defer m.hub.leave(p.AccountID, ch)
	conn, err := websocket.Accept(w, r, nil) // same origin only: the sign-in is a cookie
	if err != nil {
		return
	}
	defer conn.CloseNow() //nolint:errcheck
	// A socket ends with the sign-in that opened it; the dashboard opens a new one.
	until := time.Now().Add(14 * time.Minute)
	if !p.TokenExpiresAt.IsZero() && p.TokenExpiresAt.Before(until) {
		until = p.TokenExpiresAt
	}
	life, cancel := context.WithDeadline(r.Context(), until)
	defer cancel()
	ctx := conn.CloseRead(life) // clients write over POST
	beat := time.NewTicker(25 * time.Second)
	defer beat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-beat.C:
			if !m.stillStaff(ctx, p.AccountID) {
				_ = conn.Close(websocket.StatusPolicyViolation, "no longer staff")
				return
			}
			ping, done := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Ping(ping)
			done()
			if err != nil {
				return
			}
		case ev, ok := <-ch:
			if !ok {
				return
			}
			write, done := context.WithTimeout(ctx, 5*time.Second)
			err := wsjson.Write(write, conn, ev)
			done()
			if err != nil {
				return
			}
		}
	}
}

func (m *Module) stillStaff(ctx context.Context, account string) bool {
	check, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var ok bool
	err := m.d.DB.QueryRow(check, `select exists (select 1 from app.staff_members s join app.accounts a on a.id = s.account_id
		where s.account_id = $1 and s.active and a.deleted_at is null)`, account).Scan(&ok)
	return err == nil && ok
}

/* ───────────── Who is connected to this instance ───────────── */

type hub struct {
	mu   sync.Mutex
	subs map[string]map[chan LiveEvent]struct{} // account → its open dashboards
}

func newHub() *hub { return &hub{subs: map[string]map[chan LiveEvent]struct{}{}} }

func (h *hub) join(account string) chan LiveEvent {
	ch := make(chan LiveEvent, 32)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs[account] == nil {
		h.subs[account] = map[chan LiveEvent]struct{}{}
	}
	h.subs[account][ch] = struct{}{}
	return ch
}

func (h *hub) leave(account string, ch chan LiveEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.subs[account], ch)
	if len(h.subs[account]) == 0 {
		delete(h.subs, account)
	}
}

func (h *hub) online() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]string, 0, len(h.subs))
	for id := range h.subs {
		out = append(out, id)
	}
	return out
}

// send queues the event; a dashboard too slow to take it is disconnected, and reads everything again when it is back.
func (h *hub) send(account string, ev LiveEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[account] {
		select {
		case ch <- ev:
		default:
			delete(h.subs[account], ch)
			close(ch)
		}
	}
}

func (h *hub) closeAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, chans := range h.subs {
		for ch := range chans {
			close(ch)
		}
	}
	clear(h.subs)
}
