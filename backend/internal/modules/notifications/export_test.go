package notifications

import (
	"context"
	"encoding/json"
)

// The push jobs, for tests that run them by hand with a fake push.Sender.
func (m *Module) RunSendJob(ctx context.Context, notificationID int64) error {
	b, _ := json.Marshal(sendJob{NotificationID: notificationID})
	return m.sendJob(ctx, b)
}

func (m *Module) RunSendJobs(ctx context.Context, ids []int64) error {
	b, _ := json.Marshal(sendJob{NotificationIDs: ids})
	return m.sendJob(ctx, b)
}

func (m *Module) RunReceiptsJob(ctx context.Context, payload json.RawMessage) error {
	return m.receiptsJob(ctx, payload)
}
