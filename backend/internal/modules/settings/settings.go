// Package settings is the dashboard's Settings → Rules (platform/orgset) and Approvals (platform/changereq): what the
// company changes itself, and the changes consultants suggest.
package settings

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/changereq"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/workhours"
)

type Module struct {
	d     *deps.Deps
	kinds map[string]changereq.Kind
}

// New takes how each kind of suggested change is made, from the module that owns the data (server.go).
func New(d *deps.Deps, kinds map[string]changereq.Kind) *Module { return &Module{d: d, kinds: kinds} }

func (m *Module) Routes(chi.Router) {}

func (m *Module) AdminRoutes(r chi.Router) {
	r.Get("/settings", httpx.H(m.list))
	r.Get("/change-requests", httpx.H(m.requests))
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireStaff(auth.RoleConsultant, auth.RoleEditor)) // viewers only read, as everywhere
		r.Put("/settings/{key}", httpx.H(m.put))
		r.Delete("/settings/{key}", httpx.H(m.reset))
		r.Post("/change-requests/{id}/decision", httpx.H(m.decide))
	})
}

/* ───────────── rules ───────────── */

type setting struct {
	Key       string          `json:"key"`
	Group     string          `json:"group"`
	Kind      string          `json:"kind"`
	Unit      string          `json:"unit"`
	Label     orgset.Text     `json:"label"`
	Hint      orgset.Text     `json:"hint"`
	Min       float64         `json:"min"`
	Max       float64         `json:"max"`
	Options   []orgset.Option `json:"options"`
	Team      string          `json:"team"`
	Value     json.RawMessage `json:"value"`
	Default   json.RawMessage `json:"default"`
	UpdatedBy *string         `json:"updatedBy"` // null: never changed
	UpdatedAt *time.Time      `json:"updatedAt"`
	CanEdit   bool            `json:"canEdit"`
}

func canEdit(p crm.Persona, d *orgset.Def) bool {
	switch {
	case crm.IsAdmin(p):
		return true
	case !d.Managers || !crm.IsManager(p):
		return false
	case d.Team != "":
		return slices.Contains(p.Teams, d.Team) || slices.Contains(p.Teams, "mgmt")
	}
	return crm.EditsAll(p)
}

// GET /admin/v1/settings: every staff member reads them (screens go by them); canEdit says who changes which.
func (m *Module) list(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	_, p, err := crm.LoadPersona(ctx, m.d.DB, r)
	if err != nil {
		return err
	}
	type stored struct {
		Key   string
		Value json.RawMessage
		By    *string
		At    time.Time
	}
	rows, err := m.d.DB.Query(ctx, `select s.key, s.value, coalesce(nullif(st.display_name, ''), a.email), s.updated_at
		from app.org_settings s left join app.accounts a on a.id = s.updated_by left join app.staff_members st on st.account_id = s.updated_by`)
	if err != nil {
		return err
	}
	saved, err := pgx.CollectRows(rows, pgx.RowToStructByPos[stored])
	if err != nil {
		return err
	}
	items := []setting{}
	// KT's own people get the office hours: Eduline's prices, refunds and pay are not theirs (KT's settings are /kt/settings)
	groups, outsider := orgset.Groups, crm.KTOutsider(p)
	if outsider {
		groups = slices.DeleteFunc(slices.Clone(groups), func(g orgset.Group) bool { return g.ID != workhours.Setting.Group })
	}
	for _, d := range orgset.All() {
		if outsider && d.Key != workhours.Setting.Key {
			continue
		}
		x := setting{Key: d.Key, Group: d.Group, Kind: d.Kind(), Unit: d.Unit, Label: d.Label, Hint: d.Hint, Min: d.Min, Max: d.Max,
			Options: d.Options, Team: d.Team, Value: d.Default(), Default: d.Default(), CanEdit: canEdit(p, d)}
		if x.Options == nil {
			x.Options = []orgset.Option{}
		}
		if i := slices.IndexFunc(saved, func(s stored) bool { return s.Key == d.Key }); i >= 0 && d.Check(saved[i].Value) == nil {
			x.Value, x.UpdatedBy, x.UpdatedAt = saved[i].Value, saved[i].By, &saved[i].At
		}
		items = append(items, x)
	}
	return httpx.OK(w, map[string]any{"groups": groups, "items": items})
}

func (m *Module) editable(r *http.Request) (*orgset.Def, crm.Actual, error) {
	a, p, err := crm.LoadPersona(r.Context(), m.d.DB, r)
	if err != nil {
		return nil, a, err
	}
	d := orgset.Find(chi.URLParam(r, "key"))
	if d == nil {
		return nil, a, httpx.ErrNotFound
	}
	if !canEdit(p, d) {
		return nil, a, httpx.ErrForbidden
	}
	return d, a, nil
}

// PUT /admin/v1/settings/{key}
func (m *Module) put(w http.ResponseWriter, r *http.Request) error {
	d, a, err := m.editable(r)
	if err != nil {
		return err
	}
	var in struct {
		Value json.RawMessage `json:"value"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := d.Check(in.Value); err != nil {
		return httpx.NewError(http.StatusBadRequest, "bad_value", err.Error())
	}
	return m.save(w, r, d, a, in.Value)
}

// DELETE /admin/v1/settings/{key}: back to the default.
func (m *Module) reset(w http.ResponseWriter, r *http.Request) error {
	d, a, err := m.editable(r)
	if err != nil {
		return err
	}
	return m.save(w, r, d, a, nil)
}

func (m *Module) save(w http.ResponseWriter, r *http.Request, d *orgset.Def, a crm.Actual, value json.RawMessage) error {
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		before := d.Default()
		if err := tx.QueryRow(ctx, `select value from app.org_settings where key = $1 for update`, d.Key).Scan(&before); err != nil && !db.IsNoRows(err) {
			return err
		}
		after := value
		if value == nil {
			after = d.Default()
			if _, err := tx.Exec(ctx, `delete from app.org_settings where key = $1`, d.Key); err != nil {
				return err
			}
		} else if _, err := tx.Exec(ctx, `insert into app.org_settings (key, value, updated_by) values ($1, $2, $3)
			on conflict (key) do update set value = excluded.value, updated_by = excluded.updated_by, updated_at = now()`, d.Key, value, a.AccountID); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "settings.set", "setting:"+d.Key, map[string]any{"label": d.Label.MN, "before": before, "after": after})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

/* ───────────── suggested changes ───────────── */

type request struct {
	ID           string          `json:"id"`
	Kind         string          `json:"kind"`
	Target       string          `json:"target"`
	Title        string          `json:"title"`
	Team         string          `json:"team"`
	Before       json.RawMessage `json:"before"`
	After        json.RawMessage `json:"after"`
	Note         string          `json:"note"`
	Status       string          `json:"status"`
	RequestedBy  *string         `json:"requestedBy"`
	CreatedAt    time.Time       `json:"createdAt"`
	DecidedBy    *string         `json:"decidedBy"`
	DecidedAt    *time.Time      `json:"decidedAt"`
	DecisionNote string          `json:"decisionNote"`
	Mine         bool            `json:"mine"`
	CanDecide    bool            `json:"canDecide"`
}

const requestSelect = `select r.id::text, r.kind, r.target, r.title, r.team, r.before, r.after, r.note, r.status,
	coalesce(nullif(sr.display_name, ''), ar.email), r.created_at, coalesce(nullif(sd.display_name, ''), ad.email), r.decided_at, r.decision_note,
	r.requested_by is not null and r.requested_by = $1, false
	from app.change_requests r
	left join app.accounts ar on ar.id = r.requested_by left join app.staff_members sr on sr.account_id = r.requested_by
	left join app.accounts ad on ad.id = r.decided_by left join app.staff_members sd on sd.account_id = r.decided_by`

// decides: an admin; a consultant team's manager, unless the kind is for admins or another team's.
func (m *Module) decides(p crm.Persona, kind, team string) bool {
	if crm.IsAdmin(p) {
		return true
	}
	if !crm.EditsAll(p) || m.kinds[kind].AdminOnly {
		return false
	}
	return team == "" || slices.Contains(p.Teams, team) || slices.Contains(p.Teams, "mgmt")
}

// GET /admin/v1/change-requests?status=pending: the caller's own, and those they may decide.
func (m *Module) requests(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a, p, err := crm.LoadPersona(ctx, m.d.DB, r)
	if err != nil {
		return err
	}
	where, args := "", []any{a.AccountID}
	if s := r.URL.Query().Get("status"); s != "" {
		where, args = " where r.status = $2", append(args, s)
	}
	rows, err := m.d.DB.Query(ctx, requestSelect+where+` order by r.created_at desc limit 300`, args...)
	if err != nil {
		return err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[request])
	if err != nil {
		return err
	}
	out := []request{}
	for _, x := range all {
		may := m.decides(p, x.Kind, x.Team)
		x.CanDecide = may && x.Status == "pending"
		if may || x.Mine {
			out = append(out, x)
		}
	}
	return httpx.OK(w, out)
}

// POST /admin/v1/change-requests/{id}/decision {decision: approve | decline | withdraw, note}
func (m *Module) decide(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		return httpx.ErrNotFound
	}
	var in struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	status := map[string]string{"approve": "approved", "decline": "declined", "withdraw": "withdrawn"}[in.Decision]
	if status == "" {
		return httpx.BadRequest("decision is approve, decline or withdraw")
	}
	a, p, err := crm.LoadPersona(ctx, m.d.DB, r)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, requestSelect+` where r.id = $2 for update of r`, a.AccountID, id)
		if err != nil {
			return err
		}
		x, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[request])
		if db.IsNoRows(err) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		if status == "withdrawn" && !x.Mine {
			return httpx.ErrForbidden
		}
		if status != "withdrawn" && !m.decides(p, x.Kind, x.Team) {
			if x.Mine {
				return httpx.ErrForbidden
			}
			return httpx.ErrNotFound
		}
		if x.Status != "pending" {
			return httpx.NewError(http.StatusConflict, "already_decided", "This change was already decided.")
		}
		if status == "approved" {
			kind, ok := m.kinds[x.Kind]
			if !ok || kind.Apply == nil {
				return httpx.NewError(http.StatusConflict, "unknown_kind", "This kind of change can't be applied any more.")
			}
			if err := kind.Apply(ctx, tx, x.Target, x.After, a.AccountID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `update app.change_requests set status = $2, decided_by = $3, decided_at = now(), decision_note = $4 where id = $1`,
			id, status, a.AccountID, strings.TrimSpace(in.Note)); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "change."+status, "change:"+id, map[string]any{"kind": x.Kind, "target": x.Target, "title": x.Title, "after": x.After})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}
