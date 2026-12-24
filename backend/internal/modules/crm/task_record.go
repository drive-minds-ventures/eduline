package crm

import (
	"context"
	"strings"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// TaskRecord is the student's name, from the title of a record a staff task is linked to (modules/tasks); 404 when the persona can't read it.
func (m *Module) TaskRecord(ctx context.Context, p Persona, et int, id int64) (string, error) {
	it, ref, err := m.pageItem(ctx, et, id)
	if err != nil {
		return "", err
	}
	if !CanRead(p, ref) {
		return "", httpx.ErrNotFound
	}
	name, _, _ := strings.Cut(str(it["title"]), " — ") // "Н. Болд — ҮНДСЭН АНГИ (mn)"
	return name, nil
}
