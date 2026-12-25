package crm

// Pick-up in Korea: a student may ask for it, and a car goes when enough of them land close together. The card holds who
// wants it, the flight and the landing (student_services, kind pickup); this page groups the landings, and a
// director or foreign relations decides "машин явна / явахгүй" and who drives (process map CP-015).

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const (
	d4FlightNo  = "UF_CRM_9_1788082690" // Нислэгийн дугаар
	d4Pickup    = "UF_CRM_9_1788082718" // Тосох үйлчилгээнд хамрагдах эсэх
	d4PickupYes = "1737"
	d4PickupNo  = "1739"
)

// pickupToBitrix keeps the D4 card's own two fields in step. The flight's day there is the departure, so it isn't touched.
func (m *Module) pickupToBitrix(ctx context.Context, s studentService, it item, ref RecordRef) {
	if s.Kind != "pickup" || ref.EntityTypeID != spD4 || !m.d.Bitrix.WriteEnabled() {
		return
	}
	p := m.portalNow(ctx, false).Portal
	want := map[string]any{d4Pickup: d4PickupYes}
	if s.Status == "cancelled" {
		want[d4Pickup] = d4PickupNo
	}
	if s.FlightNo != "" {
		want[d4FlightNo] = s.FlightNo
	}
	for code, v := range want {
		if p.Fields[strconv.Itoa(spD4)][code] == nil || jsString(first(it[code])) == v {
			delete(want, code)
		}
	}
	if len(want) > 0 {
		m.systemUpdate(ctx, p, spD4, it, want, "тосох үйлчилгээ")
		m.Bump(spD4)
	}
}

// seesArrivals: the student teams, foreign relations and the directors.
func seesArrivals(p Persona) bool {
	return EditsAll(p) || slices.ContainsFunc(p.Teams, func(t string) bool { return slices.Contains([]string{"d2mn", "d4mn", "d2kr", "fr"}, t) })
}

func decidesPickup(p Persona) bool { return EditsAll(p) || slices.Contains(p.Teams, "fr") }

type pickupRun struct {
	ID          string    `json:"id" db:"id"`
	Going       bool      `json:"going" db:"going"`
	Driver      string    `json:"driver" db:"driver"`
	DriverPhone string    `json:"driverPhone" db:"driver_phone"`
	Cost        *float64  `json:"cost" db:"cost"`
	Currency    string    `json:"currency" db:"currency"`
	Note        string    `json:"note" db:"note"`
	DecidedBy   string    `json:"decidedBy" db:"decided_by"`
	DecidedAt   time.Time `json:"decidedAt" db:"decided_at"`
}

const pickupRunSQL = `select r.id::text, r.going, r.driver, r.driver_phone, r.cost::float8 as cost, r.currency, r.note,
	coalesce(s.display_name, '') as decided_by, r.decided_at from app.pickup_runs r left join app.staff_members s on s.account_id = r.decided_by `

type arrivalGroup struct {
	Run      *pickupRun       `json:"run"`
	Students []studentService `json:"students"`
}

// groupArrivals: undecided landings in groups that fit in one car's wait (hours from the first of the group), then what
// is decided stays with its car. By landing time.
func groupArrivals(list []studentService, runs map[string]pickupRun, hours float64) []arrivalGroup {
	groups := []arrivalGroup{}
	byRun := map[string]int{}
	open := -1
	for _, s := range list {
		if s.RunID != nil {
			i, ok := byRun[*s.RunID]
			if !ok {
				run := runs[*s.RunID]
				i = len(groups)
				byRun[*s.RunID] = i
				groups = append(groups, arrivalGroup{Run: &run})
			}
			groups[i].Students = append(groups[i].Students, s)
			continue
		}
		if open < 0 || s.ArrivesAt.Sub(*groups[open].Students[0].ArrivesAt).Hours() > hours {
			groups = append(groups, arrivalGroup{})
			open = len(groups) - 1
		}
		groups[open].Students = append(groups[open].Students, s)
	}
	return groups
}

// GET /admin/v1/crm/arrivals: the landings from yesterday on, grouped; and who wants a pick-up without a flight yet.
func (m *Module) arrivals(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := personaFrom(ctx)
	if !seesArrivals(p) {
		return httpx.ErrForbidden
	}
	hours, err := pickupHours.Get(ctx, m.d.DB)
	if err != nil {
		return err
	}
	enough, err := pickupMin.Get(ctx, m.d.DB)
	if err != nil {
		return err
	}
	list, err := m.services(ctx, m.d.DB, `where s.kind = 'pickup' and s.status in ('wanted', 'doing') and (s.arrives_at is null or s.arrives_at > now() - interval '1 day')
		order by s.arrives_at, s.created_at`)
	if err != nil {
		return err
	}
	if err := m.nameServices(ctx, list); err != nil {
		return err
	}
	rows, err := m.d.DB.Query(ctx, pickupRunSQL+`where r.id in (select run_id from app.student_services where run_id is not null)`)
	if err != nil {
		return err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByName[pickupRun])
	if err != nil {
		return err
	}
	runs := map[string]pickupRun{}
	for _, x := range all {
		if !decidesPickup(p) {
			x.Cost = nil // what a driver costs is for the people who decide
		}
		runs[x.ID] = x
	}
	dated, undated := []studentService{}, []studentService{}
	for _, s := range list {
		if s.ArrivesAt == nil {
			undated = append(undated, s)
		} else {
			dated = append(dated, s)
		}
	}
	return httpx.OK(w, map[string]any{"groups": groupArrivals(dated, runs, hours), "noFlight": undated, "canDecide": decidesPickup(p), "enough": enough, "hours": hours})
}

// POST /admin/v1/crm/arrivals/runs  {id?, services, going, driver, driverPhone, cost, currency, note}: a car goes for these
// students, or it doesn't. With id the decision is changed.
func (m *Module) putPickupRun(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if !decidesPickup(personaFrom(ctx)) {
		return httpx.NewError(http.StatusForbidden, "forbidden", "Машин явах эсэхийг захирал, ахлах эсвэл гадаад харилцаа шийднэ.")
	}
	var in struct {
		ID          string   `json:"id"`
		Services    []string `json:"services"`
		Going       bool     `json:"going"`
		Driver      string   `json:"driver"`
		DriverPhone string   `json:"driverPhone"`
		Cost        *float64 `json:"cost"`
		Currency    string   `json:"currency"`
		Note        string   `json:"note"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	if in.Currency == "" {
		in.Currency = "KRW"
	}
	if len(in.Services) == 0 || len(in.Services) > 200 || slices.ContainsFunc(in.Services, func(s string) bool { return uuid.Validate(s) != nil }) ||
		(in.ID != "" && uuid.Validate(in.ID) != nil) || (in.Currency != "KRW" && in.Currency != "MNT") || (in.Cost != nil && (*in.Cost < 0 || *in.Cost > 1e11)) {
		return httpx.BadRequest("services, currency or cost is not right")
	}
	id := in.ID
	if id == "" {
		id = uuid.NewString()
	}
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `insert into app.pickup_runs (id, going, driver, driver_phone, cost, currency, note, decided_by)
			values ($1, $2, $3, $4, $5, $6, $7, nullif($8, '')::uuid)
			on conflict (id) do update set going = excluded.going, driver = excluded.driver, driver_phone = excluded.driver_phone, cost = excluded.cost,
				currency = excluded.currency, note = excluded.note, decided_by = excluded.decided_by, decided_at = now()`,
			id, in.Going, textIn(in.Driver, 100), textIn(in.DriverPhone, 40), in.Cost, in.Currency, textIn(in.Note, 500), actualFrom(ctx).AccountID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		if _, err := tx.Exec(ctx, `update app.student_services set run_id = null, updated_at = now() where run_id = $1 and id <> all($2::uuid[])`, id, in.Services); err != nil {
			return err
		}
		tag, err = tx.Exec(ctx, `update app.student_services set run_id = $1, status = case when $3 then 'doing' else 'wanted' end, updated_at = now()
			where id = any($2::uuid[]) and kind = 'pickup' and status in ('wanted', 'doing') and (run_id is null or run_id = $1)`, id, in.Services, in.Going)
		if err != nil {
			return err
		}
		if int(tag.RowsAffected()) != len(in.Services) {
			return httpx.NewError(http.StatusConflict, "changed", "Жагсаалт өөрчлөгдсөн байна. Хуудсаа шинэчлээд дахин үзнэ үү.")
		}
		return audit.Log(ctx, tx, actualFrom(ctx).AccountID, "pickup.decide", "pickup:"+id, map[string]any{"going": in.Going, "driver": in.Driver, "services": in.Services})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"ok": true, "id": id})
}

// DELETE /admin/v1/crm/arrivals/runs/{sid}: back to undecided.
func (m *Module) dropPickupRun(w http.ResponseWriter, r *http.Request) error {
	ctx, id := r.Context(), chi.URLParam(r, "sid")
	if !decidesPickup(personaFrom(ctx)) {
		return httpx.ErrForbidden
	}
	if uuid.Validate(id) != nil {
		return httpx.ErrNotFound
	}
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update app.student_services set status = 'wanted', updated_at = now() where run_id = $1 and status = 'doing'`, id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `delete from app.pickup_runs where id = $1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		return audit.Log(ctx, tx, actualFrom(ctx).AccountID, "pickup.undo", "pickup:"+id, nil)
	}); err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}
