package crm

// Taking a list out of the dashboard as a file. Only managers and admins may; accountants may take their own finance
// reports. Every download is written to the audit log: who, what, how many rows (Cyberio, 25 Dec 2026).
//
// Most files are made in the browser from rows it already has, so it asks here first and makes the file only after a
// yes: POST /admin/v1/crm/exports {what, format, rows, finance}. A file the server makes calls LogExport itself.
//
//   GET /admin/v1/crm/exports   the last downloads, for admins

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const exportAction = "export"

// ErrExport is the answer to anyone else.
var ErrExport = httpx.NewError(http.StatusForbidden, "export_forbidden", "Only managers and admins can download lists.")

// CanExport mirrors canExport in apps/admin/shared/perms.ts.
func CanExport(p Persona, finance bool) bool {
	return IsManager(p) || (finance && p.Role == RoleAccountant)
}

// LogExport refuses or records a download; what is the list's name as the person saw it.
func LogExport(ctx context.Context, db *pgxpool.Pool, a Actual, p Persona, what, format string, rows int, finance bool) error {
	if !CanExport(p, finance) {
		return ErrExport
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		return audit.Log(ctx, tx, a.AccountID, exportAction, "export:"+format, map[string]any{"what": cut(what, 200), "format": format, "rows": rows})
	})
}

func (m *Module) exportRoutes(r chi.Router) {
	r.Get("/exports", httpx.H(m.exports))
	r.Post("/exports", httpx.H(m.recordExport)) // a viewer is refused by CanExport, like everyone who isn't a manager
}

var exportFormats = []string{"xlsx", "csv", "copy", "json"}

func (m *Module) recordExport(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		What    string `json:"what"`
		Format  string `json:"format"`
		Rows    int    `json:"rows"`
		Finance bool   `json:"finance"`
	}
	if !CanExport(personaFrom(r.Context()), true) {
		return ErrExport
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.What = strings.TrimSpace(in.What); in.What == "" || in.Rows < 0 || !slices.Contains(exportFormats, in.Format) {
		return httpx.BadRequest("what, format and rows are required")
	}
	if err := LogExport(r.Context(), m.d.DB, actualFrom(r.Context()), personaFrom(r.Context()), in.What, in.Format, in.Rows, in.Finance); err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

type exportRow struct {
	At     time.Time `json:"at"`
	By     string    `json:"by"`
	What   string    `json:"what"`
	Format string    `json:"format"`
	Rows   int       `json:"rows"`
}

func (m *Module) exports(w http.ResponseWriter, r *http.Request) error {
	if !IsAdmin(personaFrom(r.Context())) {
		return httpx.ErrForbidden
	}
	rows, err := m.d.DB.Query(r.Context(), `select l.created_at, coalesce(nullif(s.display_name, ''), a.email, ''), coalesce(l.data->>'what', ''),
			coalesce(l.data->>'format', ''), coalesce((l.data->>'rows')::int, 0)
		from app.audit_log l left join app.accounts a on a.id = l.actor_id left join app.staff_members s on s.account_id = l.actor_id
		where l.action = $1 order by l.id desc limit 200`, exportAction)
	if err != nil {
		return err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[exportRow])
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": append([]exportRow{}, out...)})
}
