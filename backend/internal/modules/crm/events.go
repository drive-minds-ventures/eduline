package crm

import (
	"context"
	"log/slog"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
)

// OnBitrixEvent runs for every Bitrix24 outbound event: the dashboard's lists of that type refetch, and the
// record's last change is kept (Admin → Health shows the latest; phase 3's live updates read it).
func (m *Module) OnBitrixEvent(ctx context.Context, ev bitrix.Event) {
	et := ev.EntityType()
	if et == 0 {
		return
	}
	m.Bump(et)
	if _, err := m.d.DB.Exec(ctx, `insert into app.crm_record_changes (entity_type_id, item_id, event) values ($1, $2, $3)
		on conflict (entity_type_id, item_id) do update set event = excluded.event, at = now()`, et, ev.ID, ev.Event); err != nil {
		slog.WarnContext(ctx, "crm: record change not saved", "err", err)
	}
}
