package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

func (m *Module) RegisterJobs(q *jobs.Queue) {
	q.Handle(jobs.KindChatNotify, m.notifyJob)
	q.Handle(jobs.KindChatAttachmentDelete, func(ctx context.Context, payload json.RawMessage) error {
		var in struct {
			attachment
			ConversationID string `json:"conversationId"`
		}
		if err := json.Unmarshal(payload, &in); err != nil {
			return err
		}
		if _, err := uuid.Parse(in.ConversationID); err != nil {
			return fmt.Errorf("invalid chat attachment conversation: %w", err)
		}
		if _, err := uuid.Parse(in.ID); err != nil {
			return fmt.Errorf("invalid chat attachment ID: %w", err)
		}
		if _, ok := attachmentExtensions[in.MIME]; !ok {
			return fmt.Errorf("unknown chat attachment type")
		}
		return m.d.Storage.Delete(ctx, in.key(in.ConversationID))
	})
}

// RunRetention is worker-owned. Multiple workers can safely claim different rows.
func (m *Module) RunRetention(ctx context.Context) {
	days := m.d.Config.ChatRetentionDays
	if days == 0 {
		return
	}
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for ctx.Err() == nil {
		cutoff := time.Now().UTC().AddDate(0, 0, -days)
		for ctx.Err() == nil {
			batch, cancel := context.WithTimeout(ctx, 15*time.Second)
			tag, err := m.d.DB.Exec(batch, `
				with expired as (
					select id from app.messages where created_at < $1
					order by created_at, id limit 250 for update skip locked
				)
				delete from app.messages m using expired where m.id = expired.id`, cutoff)
			cancel()
			if err != nil {
				if ctx.Err() == nil {
					slog.ErrorContext(ctx, "chat retention failed", "err", err)
				}
				break
			}
			if tag.RowsAffected() < 250 {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
