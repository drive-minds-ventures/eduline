package crm

// KTItems feeds the KT module's one-time copy of existing numbers (kt.Feed). Read only: every item in the two
// "Korean number" pipelines, D4 (smart process 1042, pipeline 47 "5. СОЛОНГОС ДУГААР") and D2 Mongolia (1046,
// pipeline 37 "3. СОЛОНГОС ДУГААР"), with its stage reduced to new, paid (Төлсөн) or not_paid (Төлөөгүй).

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/kt"
)

type ktPipeline struct {
	entityType, category  int
	number, carrier, date string
}

var ktPipelines = []ktPipeline{
	{spD4, 47, "UF_CRM_9_KR_NUMBER", "UF_CRM_9_KR_CARRIER", "UF_CRM_9_KR_NUM_DATE"},
	{spD2MN, 37, "UF_CRM_11_KR_NUMBER", "UF_CRM_11_KR_CARRIER", "UF_CRM_11_KR_NUM_DATE"},
}

// ktMaxItems: far above the number of students who ever took a KT number; a cap only against a runaway read.
const ktMaxItems = 5000

func (m *Module) KTItems(ctx context.Context) ([]kt.Item, error) {
	return m.ktItems(ctx, nil)
}

// KTItemsOf: one contact's KT items (the request queue links a deal to the one Bitrix24's robots made).
func (m *Module) KTItemsOf(ctx context.Context, contactID int64) ([]kt.Item, error) {
	if contactID <= 0 {
		return nil, nil
	}
	return m.ktItems(ctx, map[string]any{"contactId": contactID})
}

// KTAsked: see KTStudents.
func (m *Module) KTAsked(ctx context.Context, studentID string) (bool, error) {
	return AskedForKT(ctx, m.d.DB, studentID)
}

func (m *Module) ktItems(ctx context.Context, extra map[string]any) ([]kt.Item, error) {
	var out []kt.Item
	for _, p := range ktPipelines {
		filter := map[string]any{"categoryId": p.category}
		for k, v := range extra {
			filter[k] = v
		}
		items, err := m.listItems(ctx, p.entityType, filter,
			[]string{"id", "title", "stageId", "contactId", "createdTime", p.number, p.carrier, p.date},
			map[string]string{"id": "ASC"}, ktMaxItems)
		if err != nil {
			return nil, fmt.Errorf("bitrix24 KT items (%d): %w", p.entityType, err)
		}
		for _, it := range items {
			created, _ := time.Parse(time.RFC3339, str(it["createdTime"]))
			out = append(out, kt.Item{
				EntityType: p.entityType,
				ID:         num(it["id"]),
				ContactID:  num(it["contactId"]),
				Title:      str(it["title"]),
				Stage:      ktStage(str(it["stageId"])),
				Number:     str(it[p.number]),
				Carrier:    str(it[p.carrier]),
				Connected:  str(it[p.date]),
				Created:    created,
			})
		}
	}
	return out, nil
}

// ktStage: DT1042_47:SUCCESS → paid, …:FAIL → not_paid, anything else (NEW and any process stage added later) → new.
func ktStage(stageID string) string {
	switch {
	case strings.HasSuffix(stageID, ":SUCCESS"):
		return "paid"
	case strings.HasSuffix(stageID, ":FAIL"):
		return "not_paid"
	}
	return "new"
}
