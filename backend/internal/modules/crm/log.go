package crm

// The dashboard's change log lives in app.audit_log. A change to a Bitrix24 record has target
// "crm:<entityTypeId>:<itemId>"; its data holds title, changes, via, ok, error and viewAs (see LogData).
// GET /log answers in the Worker's row shape, so the web app reads it unchanged.

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// Change is one field before and after.
type Change struct {
	Code   string `json:"code"`
	Label  string `json:"label"`
	Before any    `json:"before"`
	After  any    `json:"after"`
}

// LogData is what a dashboard action stores in audit_log.data.
type LogData struct {
	Title   string   `json:"title,omitempty"`
	Changes []Change `json:"changes,omitempty"`
	Via     string   `json:"via,omitempty"` // person | webhook
	OK      *bool    `json:"ok,omitempty"`  // nil = true
	Error   string   `json:"error,omitempty"`
	ViewAs  string   `json:"viewAs,omitempty"`
	Reason  string   `json:"reason,omitempty"` // why a locked field was changed (the Seoul contract amount)
}

// RecordTarget names a Bitrix24 record in the audit log.
func RecordTarget(et int, id int64) string {
	return "crm:" + strconv.Itoa(et) + ":" + strconv.FormatInt(id, 10)
}

type logRow struct {
	ID           int64           `json:"id"`
	At           string          `json:"at"` // "2006-01-02 15:04:05", UTC (the Worker's format)
	ActorEmail   string          `json:"actor_email"`
	ActorName    string          `json:"actor_name"`
	ViewAs       *string         `json:"view_as"`
	Action       string          `json:"action"`
	EntityTypeID *int            `json:"entity_type_id"`
	ItemID       *int64          `json:"item_id"`
	Title        *string         `json:"title"`
	Changes      json.RawMessage `json:"changes"`
	Via          *string         `json:"via"`
	OK           int             `json:"ok"`
	Error        *string         `json:"error"`
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func toLogRow(e audit.Entry) logRow {
	row := logRow{ID: e.ID, At: e.At.UTC().Format("2006-01-02 15:04:05"), ActorEmail: e.ActorEmail, ActorName: e.ActorName,
		Action: e.Action, Changes: json.RawMessage("[]"), OK: 1}
	var d struct {
		Title   string          `json:"title"`
		Changes json.RawMessage `json:"changes"`
		Via     string          `json:"via"`
		OK      *bool           `json:"ok"`
		Error   string          `json:"error"`
		ViewAs  string          `json:"viewAs"`
	}
	_ = json.Unmarshal(e.Data, &d)
	if len(d.Changes) > 0 && d.Changes[0] == '[' {
		row.Changes = d.Changes
	}
	row.Title, row.Via, row.Error, row.ViewAs = strPtr(d.Title), strPtr(d.Via), strPtr(d.Error), strPtr(d.ViewAs)
	if d.OK != nil && !*d.OK {
		row.OK = 0
	}
	if parts := strings.Split(e.Target, ":"); len(parts) == 3 && parts[0] == "crm" {
		if et, err := strconv.Atoi(parts[1]); err == nil {
			row.EntityTypeID = &et
		}
		if id, err := strconv.ParseInt(parts[2], 10, 64); err == nil {
			row.ItemID = &id
		}
	}
	return row
}

func (m *Module) readLog(ctx context.Context, f audit.Filter) ([]logRow, error) {
	entries, err := audit.List(ctx, m.d.DB, f)
	if err != nil {
		return nil, err
	}
	out := make([]logRow, len(entries))
	for i, e := range entries {
		out[i] = toLogRow(e)
	}
	return out, nil
}

// GET /admin/v1/crm/log?entityTypeId=&itemId=  one record's history (anyone who can open the record).
// GET /admin/v1/crm/log?actor=<email>         managers: the latest 300 actions of their teams' people; admins: everyone's.
func (m *Module) log(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	p := personaFrom(r.Context())
	et, _ := strconv.Atoi(q.Get("entityTypeId"))
	id, _ := strconv.ParseInt(q.Get("itemId"), 10, 64)
	if et != 0 && id != 0 {
		rows, err := m.readLog(r.Context(), audit.Filter{Target: RecordTarget(et, id), Limit: 100})
		if err != nil {
			return err
		}
		return httpx.OK(w, rows)
	}
	if !IsManager(p) {
		return httpx.ErrForbidden
	}
	f := audit.Filter{Limit: 300}
	if actor := strings.ToLower(strings.TrimSpace(q.Get("actor"))); actor != "" {
		err := m.d.DB.QueryRow(r.Context(), `select id::text from app.accounts where lower(email) = $1`, actor).Scan(&f.ActorID)
		if db.IsNoRows(err) {
			return httpx.OK(w, []logRow{})
		}
		if err != nil {
			return err
		}
	}
	rows, err := m.readLog(r.Context(), f)
	if err != nil {
		return err
	}
	if p.Role == RoleAdmin {
		return httpx.OK(w, rows)
	}
	// Managers see the people who share a team with them.
	people, err := m.d.DB.Query(r.Context(), `select lower(coalesce(a.email, '')) from app.staff_members s
		join app.accounts a on a.id = s.account_id where s.teams && $1`, p.Teams)
	if err != nil {
		return err
	}
	mine := map[string]bool{}
	for people.Next() {
		var e string
		if err := people.Scan(&e); err != nil {
			people.Close()
			return err
		}
		mine[e] = true
	}
	people.Close()
	if err := people.Err(); err != nil {
		return err
	}
	out := []logRow{}
	for _, row := range rows {
		if mine[strings.ToLower(row.ActorEmail)] {
			out = append(out, row)
		}
	}
	return httpx.OK(w, out)
}
