package crm

// My work: the person's open records, what each needs before its next stage, and their Bitrix24 tasks.

import (
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// zeroIsEmpty: the types whose value is a record's number, so Bitrix24 sends 0 for none (a school nobody picked).
var zeroIsEmpty = []string{"boolean", "iblock_element", "enumeration", "employee", "crm", "crm_status"}

// isEmpty: Bitrix24's idea of an unfilled field (shared/portal.ts isEmpty).
func isEmpty(v any, typ string) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == "" || (typ == "boolean" && x == "N") || (x == "0" && slices.Contains(zeroIsEmpty, typ))
	case bool:
		return !x
	case []any:
		for _, e := range x {
			if !isEmpty(e, typ) {
				return false
			}
		}
		return true
	case json.Number:
		return x.String() == "0" && slices.Contains(zeroIsEmpty, typ)
	case float64:
		return x == 0 && slices.Contains(zeroIsEmpty, typ)
	}
	return false
}

type workRow struct {
	*Row
	Stale bool `json:"stale"`
}

// GET /admin/v1/crm/mywork
func (m *Module) mywork(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := personaFrom(ctx)
	if p.BitrixUserID == nil {
		return httpx.OK(w, map[string]any{"needsUser": true, "rows": []any{}, "tasks": []any{}})
	}
	portal := m.portalNow(ctx, false).Portal
	scopes := scopesForQuery(p, ListQuery{Active: true})
	// The page shows the university and the missing fields from these.
	var cols []string
	for _, s := range scopes {
		for _, c := range stepColumns(portal, s.EntityTypeID, s.CategoryID) {
			if !slices.Contains(cols, c) {
				cols = append(cols, c)
			}
		}
	}
	list, err := m.listRecords(ctx, portal, p, ListQuery{Mine: true, Active: true, Columns: cols})
	if err != nil {
		return bitrixUnavailable(err)
	}
	days, err := stageDaysSetting.Get(ctx, m.d.DB)
	if err != nil {
		return err
	}
	out := make([]workRow, 0, len(list.Rows))
	for _, r := range list.Rows {
		wr := workRow{Row: r}
		if t, err := time.Parse(time.RFC3339, str(r.UpdatedTime)); err == nil {
			limit := days.of(r.StageID)
			wr.Stale = limit > 0 && time.Since(t) > time.Duration(limit)*24*time.Hour
		}
		out = append(out, wr)
	}

	tasks := []map[string]any{}
	var t struct {
		Tasks []map[string]any `json:"tasks"`
	}
	if err := m.copy.Call(ctx, "tasks.task.list", map[string]any{
		"filter": map[string]any{"RESPONSIBLE_ID": *p.BitrixUserID, "!REAL_STATUS": []int{4, 5}},
		"select": []string{"ID", "TITLE", "DEADLINE", "STATUS", "UF_CRM_TASK"}, "order": map[string]string{"DEADLINE": "ASC"}}, &t); err == nil {
		for _, x := range t.Tasks {
			pick := func(a, b string) any {
				if v, ok := x[a]; ok && v != nil {
					return v
				}
				return x[b]
			}
			crm := pick("ufCrmTask", "UF_CRM_TASK")
			if crm == nil {
				crm = []any{}
			}
			tasks = append(tasks, map[string]any{"id": num(pick("id", "ID")), "title": pick("title", "TITLE"), "deadline": pick("deadline", "DEADLINE"), "crm": crm})
		}
	} // the tasks scope may be missing from the webhook: that's fine
	return httpx.OK(w, map[string]any{"rows": out, "tasks": tasks, "truncated": list.Truncated, "partial": list.Partial})
}
