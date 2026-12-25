package schools

// The history of a school's pages and required papers, kept in app.audit_log with each change's before and after, so
// any save can be undone; and the export the team's agent compares with the universities' new guides.

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const (
	actionPage         = "school.page.save"
	actionRequirements = "school.requirements.save"
)

// historySQL: the saves of school $1. The page's or list's target follows it after the colon.
const historySQL = `from app.audit_log l
	left join app.accounts a on a.id = l.actor_id
	left join app.staff_members sm on sm.account_id = l.actor_id
	where l.action in ('` + actionPage + `', '` + actionRequirements + `') and (
		l.target in (select 'school_page:' || id from app.school_pages where school_id = $1)
		or l.target in (select 'school_requirements:' || slug || ':' || d from app.schools, unnest(array['ba', 'ma']) d where id = $1))`

type historyEntry struct {
	ID     int64           `json:"id"`
	At     time.Time       `json:"at"`
	By     string          `json:"by"`
	Kind   string          `json:"kind"`   // page | requirements
	Key    string          `json:"key"`    // the page's id, or the list's degree
	Undo   bool            `json:"undo"`   // this save undid another
	Import bool            `json:"import"` // it came from a file (import.go)
	Before json.RawMessage `json:"before"`
	After  json.RawMessage `json:"after"`
}

// GET /admin/v1/schools/{id}/history → {items}: the last 50 saves, newest first.
func (m *Module) adminHistory(w http.ResponseWriter, r *http.Request) error {
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		return httpx.ErrNotFound
	}
	rows, err := m.d.DB.Query(r.Context(), `select l.id, l.created_at, coalesce(nullif(sm.display_name, ''), split_part(coalesce(a.email, ''), '@', 1)),
		l.target, l.data ? 'undo', l.data ? 'import', l.data->'before', l.data->'after' `+historySQL+` order by l.id desc limit 50`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []historyEntry{}
	for rows.Next() {
		var e historyEntry
		var target string
		if err := rows.Scan(&e.ID, &e.At, &e.By, &target, &e.Undo, &e.Import, &e.Before, &e.After); err != nil {
			return err
		}
		e.Kind, e.Key = targetOf(target)
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": out})
}

func targetOf(target string) (kind, key string) {
	if page, ok := strings.CutPrefix(target, "school_page:"); ok {
		return "page", page
	}
	return "requirements", target[strings.LastIndex(target, ":")+1:]
}

// POST /admin/v1/schools/{id}/history/{entry}/undo (editor): puts back what that save changed, as it was before it.
// Later edits to the same parts go too; the undo is a save of its own, so it can be undone as well.
func (m *Module) adminUndo(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	entry, err := strconv.ParseInt(chi.URLParam(r, "entry"), 10, 64)
	if uuid.Validate(id) != nil || err != nil {
		return httpx.ErrNotFound
	}
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var target string
	var before json.RawMessage
	err = tx.QueryRow(ctx, `select l.target, l.data->'before' `+historySQL+` and l.id = $2`, id, entry).Scan(&target, &before)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if kind, key := targetOf(target); kind == "page" {
		var c pageContent
		if err := json.Unmarshal(before, &c); err != nil {
			return err
		}
		_, err = savePage(ctx, tx, id, key, c, nil, entry)
	} else {
		var docs []reqDoc
		if err := json.Unmarshal(before, &docs); err != nil {
			return err
		}
		_, err = saveRequirements(ctx, tx, id, key, docs, nil, entry)
	}
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"ok": true})
}

// GET /admin/v1/schools/export: every school with its pages and required papers, as one JSON file. School data only:
// nothing about students or staff.
func (m *Module) adminExport(w http.ResponseWriter, r *http.Request) error {
	a, p, err := crm.LoadPersona(r.Context(), m.d.DB, r)
	if err != nil {
		return err
	}
	if !crm.CanExport(p, false) {
		return crm.ErrExport
	}
	var schools json.RawMessage
	if err := m.d.DB.QueryRow(r.Context(), `
		select coalesce(jsonb_agg(jsonb_build_object('slug', s.slug, 'name', s.name, 'nameKo', s.name_ko, 'city', s.city, 'kind', s.kind,
			'degrees', s.degrees, 'published', s.published, 'details', s.details,
			'pages', coalesce((select jsonb_agg(jsonb_build_object('id', p.id, 'level', p.level, 'updatedAt', p.updated_at, 'summary', p.summary, 'detail', p.detail)
				order by p.position, p.id) from app.school_pages p where p.school_id = s.id), '[]'),
			'requirements', coalesce((select jsonb_object_agg(rs.degree, coalesce((select jsonb_agg(jsonb_build_object('code', q.code, 'section', q.section,
					'kind', q.kind, 'number', q.number, 'title', q.title, 'conditional', q.conditional, 'lines', q.lines, 'parts', q.parts) order by q.position)
				from app.school_requirements q where q.school_id = rs.school_id and q.degree = rs.degree), '[]'))
				from app.school_requirement_sets rs where rs.school_id = s.id), '{}')) order by s.slug), '[]')
		from app.schools s`).Scan(&schools); err != nil {
		return err
	}
	var list []json.RawMessage
	if err := json.Unmarshal(schools, &list); err != nil {
		return err
	}
	if err := crm.LogExport(r.Context(), m.d.DB, a, p, "Их сургуулиуд", "json", len(list), false); err != nil {
		return err
	}
	now := time.Now().UTC()
	w.Header().Set("Content-Disposition", `attachment; filename="eduline-universities-`+now.Format(time.DateOnly)+`.json"`)
	return httpx.OK(w, map[string]any{"exportedAt": now, "schools": schools})
}
