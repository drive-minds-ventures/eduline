package chat_test

import (
	"context"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func TestChatRetentionQueuesAttachmentDeletion(t *testing.T) {
	env := testutil.Open(t, func(c *config.Config) { c.ChatRetentionDays = 30 })
	student, _ := env.SeedStudent(t, "Test", "Retention")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var conv string
	if err := env.Pool.QueryRow(ctx, `insert into app.conversations (student_id) values ($1) returning id`, student).Scan(&conv); err != nil {
		t.Fatal(err)
	}
	const attachmentID = "bae2b539-2178-4733-9897-a8fb1d58e03a"
	env.Exec(t, `insert into app.messages (conversation_id, sender_id, body, created_at, attachments)
		values ($1, $2, 'expired', now() - interval '31 days',
		        jsonb_build_array(jsonb_build_object('id', $3::text, 'mime', 'application/pdf'))),
		       ($1, $2, 'fresh', now(), '[]')`, conv, student, attachmentID)
	go env.App.Chat.RunRetention(ctx)
	for {
		var queued, expired, fresh bool
		err := env.Pool.QueryRow(ctx, `select
			exists(select 1 from app.jobs where kind = 'chat.attachment.delete' and payload->>'conversationId' = $1::text and payload->>'id' = $2),
			exists(select 1 from app.messages where conversation_id = $1::uuid and body = 'expired'),
			exists(select 1 from app.messages where conversation_id = $1::uuid and body = 'fresh')`, conv, attachmentID).Scan(&queued, &expired, &fresh)
		if err != nil {
			t.Fatal(err)
		}
		if queued {
			if expired || !fresh {
				t.Fatalf("unexpected remaining messages: expired=%t fresh=%t", expired, fresh)
			}
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("retention did not queue attachment deletion")
		case <-time.After(10 * time.Millisecond):
		}
	}
}
