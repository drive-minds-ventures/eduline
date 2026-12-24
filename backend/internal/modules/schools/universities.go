package schools

// The student app's university pages (F11–F13), from app.school_pages: one page per university and programme level,
// in the shape the app reads (apps/student/src/data/types.ts: University, UniversityDetail, UniField). Only pages of
// published schools go out.

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// GET /v1/universities: every page's summary, in the guide's order, and when the pages last changed.
func (m *Module) universities(w http.ResponseWriter, r *http.Request) error {
	var list json.RawMessage
	var updated *time.Time
	err := m.d.DB.QueryRow(r.Context(), `
		select coalesce(jsonb_agg(p.summary order by p.position, p.id), '[]'), max(p.updated_at)
		from app.school_pages p join app.schools s on s.id = p.school_id
		where s.published`).Scan(&list, &updated)
	if err != nil {
		return err
	}
	out := map[string]any{"universities": list, "updated": nil}
	if updated != nil {
		out["updated"] = updated.UTC().Format(time.DateOnly)
	}
	return httpx.OK(w, out)
}

// GET /v1/universities/{id}: one page: overview, programmes, tuition, scholarships, dorms.
func (m *Module) university(w http.ResponseWriter, r *http.Request) error {
	var detail json.RawMessage
	err := m.d.DB.QueryRow(r.Context(), `
		select p.detail from app.school_pages p join app.schools s on s.id = p.school_id
		where p.id = $1 and s.published`, chi.URLParam(r, "id")).Scan(&detail)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, markRemoved(detail))
}

// markRemoved: a programme staff removed keeps its place in the list, because students' choices and the app point at
// programmes by their place. App builds that don't know "removed" still list it, so its name says it.
func markRemoved(detail json.RawMessage) json.RawMessage {
	var d map[string]json.RawMessage
	var programs []map[string]any
	if json.Unmarshal(detail, &d) != nil || json.Unmarshal(d["programs"], &programs) != nil {
		return detail
	}
	found := false
	for _, p := range programs {
		if p["removed"] != true {
			continue
		}
		found = true
		name, _ := p["nameMn"].(string)
		if name == "" {
			name, _ = p["name"].(string)
		}
		p["nameMn"] = name + " (элсэлт авахгүй)"
	}
	if !found {
		return detail
	}
	var err error
	if d["programs"], err = json.Marshal(programs); err != nil {
		return detail
	}
	out, err := json.Marshal(d)
	if err != nil {
		return detail
	}
	return out
}

// GET /v1/study-fields: the fields of study the programmes point at, by key.
func (m *Module) studyFields(w http.ResponseWriter, r *http.Request) error {
	var fields json.RawMessage
	if err := m.d.DB.QueryRow(r.Context(), `select coalesce(jsonb_object_agg(key, data), '{}') from app.study_fields`).Scan(&fields); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"fields": fields})
}
