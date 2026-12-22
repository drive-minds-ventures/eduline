package files

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

type deleteObjectJob struct {
	Key string `json:"key"`
}

func (m *Module) RegisterJobs(q *jobs.Queue) {
	q.Handle(jobs.KindFilesObjectDelete, m.handleDeleteObject)
}

func (m *Module) handleDeleteObject(ctx context.Context, payload json.RawMessage) error {
	var in deleteObjectJob
	if err := json.Unmarshal(payload, &in); err != nil {
		return err
	}
	if !strings.HasPrefix(in.Key, "files/") {
		return nil
	}
	var live bool
	if err := m.d.DB.QueryRow(ctx, `select exists(select 1 from app.fs_nodes where object_key = $1 and deleted_at is null)`, in.Key).Scan(&live); err != nil {
		return err
	}
	if live || !storage.Configured(m.d.Storage) {
		return nil
	}
	return m.d.Storage.Delete(ctx, in.Key)
}
