package chat

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
)

func (m *Module) FanoutReady() bool { return m.fanoutReady.Load() }

// RunFanout uses a dedicated session because LISTEN is connection-local.
func (m *Module) RunFanout(ctx context.Context) {
	for ctx.Err() == nil {
		err := m.listen(ctx)
		m.fanoutReady.Store(false)
		m.hub.disconnectAll()
		if ctx.Err() != nil {
			return
		}
		slog.WarnContext(ctx, "chat fanout disconnected", "error", err)
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}

func (m *Module) listen(ctx context.Context) error {
	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	conn, err := pgx.ConnectConfig(startup, m.d.DB.Config().ConnConfig)
	if err == nil {
		_, err = conn.Exec(startup, "listen eduline_chat")
	}
	cancel()
	if conn != nil {
		defer func() {
			closeCtx, done := context.WithTimeout(context.Background(), time.Second)
			defer done()
			_ = conn.Close(closeCtx)
		}()
	}
	if err != nil {
		return err
	}
	// Subscribers may have opened while LISTEN was disconnected.
	m.hub.disconnectAll()
	m.fanoutReady.Store(true)
	for {
		event, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		origin, rawID, ok := strings.Cut(event.Payload, ":")
		if !ok || origin == m.instance {
			continue
		}
		id, err := strconv.ParseInt(rawID, 10, 64)
		if err != nil {
			continue
		}
		var msg Message
		read, done := context.WithTimeout(ctx, 5*time.Second)
		err = m.d.DB.QueryRow(read, `
			select m.id, m.conversation_id, m.sender_id, m.body, m.attachments, m.created_at,
			       coalesce(nullif(trim(s.display_name), ''), nullif(trim(concat_ws(' ', u.first_name, u.last_name)), ''))
			from app.messages m
			left join app.staff_members s on s.account_id = m.sender_id
			left join app.students u on u.account_id = m.sender_id
			where m.id = $1`, id).Scan(&msg.ID, &msg.ConversationID, &msg.SenderID, &msg.Body, &msg.Attachments, &msg.CreatedAt, &msg.SenderName)
		done()
		if db.IsNoRows(err) {
			continue
		}
		if err != nil {
			return err
		}
		m.hub.Publish(msg.ConversationID, msg)
	}
}

func (h *Hub) disconnectAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, subscribers := range h.subs {
		for ch := range subscribers {
			close(ch)
		}
	}
	clear(h.subs)
}
