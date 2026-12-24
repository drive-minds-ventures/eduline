package finance

// Clock in and clock out, under /admin/v1/timeclock. The browser sends the person's location only when they press
// the button; the server compares it with the places the admins set and keeps the result (which place, how far, how
// exact), never the coordinates.
//
// Nobody is locked out by it: when the location is missing, vague or somewhere else, the person writes why and is
// clocked in anyway, and those hours count once someone else confirms them. Their team's manager, the branch's
// approver or accountant, the director or an admin can correct any time, never their own. Every correction keeps who
// made it and the times before (app.clock_changes, and app.audit_log).
//
// The hours reach the payroll when the accountant fills the month's hours from here (GET /timeclock/hours); a month
// whose payroll is approved can't be corrected any more.

import (
	"context"
	"errors"
	"math"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

func (m *Module) clockRoutes(r chi.Router) {
	write := auth.RequireStaff(auth.RoleConsultant, auth.RoleEditor)
	r.Route("/timeclock", func(r chi.Router) {
		r.Use(m.withAccess)
		r.Get("/me", httpx.H(m.clockMe))
		r.With(write).Post("/in", httpx.H(m.clockIn))
		r.With(write).Post("/out", httpx.H(m.clockOut))
		r.With(write).Post("/forgotten", httpx.H(m.clockForgotten))
		r.Get("/shifts", httpx.H(m.listShifts))
		r.With(write).Post("/shifts", httpx.H(m.addShift))
		r.With(write).Patch("/shifts/{id}", httpx.H(m.editShift))
		r.With(write).Post("/shifts/{id}/remove", httpx.H(m.removeShift))
		r.With(write).Post("/confirm", httpx.H(m.confirmShifts))
		r.Get("/people", httpx.H(m.clockPeople))
		r.Get("/hours", httpx.H(m.clockHours))
		r.Get("/places", httpx.H(m.listPlaces))
		r.With(write).Post("/places", httpx.H(m.addPlace))
		r.With(write).Patch("/places/{id}", httpx.H(m.patchPlace))
	})
}

/* ───────────── Where someone is ───────────── */

type ClockPlace struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`
	RadiusM int     `json:"radiusM"`
	Active  bool    `json:"active"`
}

// clockLocation is what the browser sent with a press of the button; no lat and lng = it had no location to give.
type clockLocation struct {
	Lat      *float64 `json:"lat"`
	Lng      *float64 `json:"lng"`
	Accuracy *float64 `json:"accuracy"` // metres
	Reason   string   `json:"reason"`
}

// ClockMark is the outcome of comparing a location with the places.
type ClockMark struct {
	Status    string  `json:"status"` // ok | outside | unsure | no_location | manual
	Place     *string `json:"place"`
	DistanceM *int    `json:"distanceM"`
	AccuracyM *int    `json:"accuracyM"`
	Reason    string  `json:"reason"`
	placeID   *string
}

// vagueM: a location less exact than this proves nothing. A computer without Wi-Fi is placed by its internet address,
// often kilometres off.
const vagueM = 1000

func metres(lat1, lng1, lat2, lng2 float64) float64 {
	const earth, rad = 6371000, math.Pi / 180
	dLat, dLng := (lat2-lat1)*rad, (lng2-lng1)*rad
	h := math.Pow(math.Sin(dLat/2), 2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Pow(math.Sin(dLng/2), 2)
	return 2 * earth * math.Asin(math.Min(1, math.Sqrt(h)))
}

// judge: ok inside a place's allowed distance; unsure when the location is too vague, or the person may be inside
// given how exact it is; else outside.
func judge(places []ClockPlace, l clockLocation) ClockMark {
	k := ClockMark{Status: "no_location", Reason: textIn(l.Reason, 300)}
	if l.Lat == nil || l.Lng == nil || len(places) == 0 {
		return k
	}
	best, over := 0, math.Inf(1)
	for i, p := range places {
		if d := metres(*l.Lat, *l.Lng, p.Lat, p.Lng) - float64(p.RadiusM); d < over {
			best, over = i, d
		}
	}
	p := places[best]
	dist, acc := over+float64(p.RadiusM), 0.0
	if l.Accuracy != nil {
		acc = *l.Accuracy
	}
	d, ac := int(math.Round(dist)), int(math.Round(math.Min(acc, 1e8)))
	k.placeID, k.Place, k.DistanceM, k.AccuracyM = &p.ID, &p.Name, &d, &ac
	switch {
	case over <= 0 && acc <= vagueM:
		k.Status = "ok"
	case over-acc <= 0:
		k.Status = "unsure"
	default:
		k.Status = "outside"
	}
	return k
}

func (l clockLocation) valid() error {
	bad := func(v *float64, limit float64) bool { return v != nil && (math.IsNaN(*v) || math.Abs(*v) > limit) }
	if (l.Lat == nil) != (l.Lng == nil) || bad(l.Lat, 90) || bad(l.Lng, 180) || (l.Accuracy != nil && *l.Accuracy < 0) {
		return httpx.BadRequest("that location is not valid")
	}
	return nil
}

func (m *Module) places(ctx context.Context, onlyActive bool) ([]ClockPlace, error) {
	rows, err := m.d.DB.Query(ctx, `select id::text, name, lat, lng, radius_m, active from app.clock_places
		where active or not $1 order by active desc, name`, onlyActive)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ClockPlace, error) {
		var p ClockPlace
		err := r.Scan(&p.ID, &p.Name, &p.Lat, &p.Lng, &p.RadiusM, &p.Active)
		return p, err
	})
	if out == nil {
		out = []ClockPlace{}
	}
	return out, err
}

/* ───────────── People and shifts ───────────── */

type clockPerson struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Branch string   `json:"branch"`
	Teams  []string `json:"-"`
}

// clockPerson: an active staff member, in the branch that pays them (their pay record's), else their teams' branch.
func (m *Module) clockPerson(ctx context.Context, accountID string) (clockPerson, error) {
	ps, err := m.clockStaff(ctx, accountID)
	if err != nil {
		return clockPerson{}, err
	}
	if len(ps) == 0 {
		return clockPerson{}, httpx.ErrNotFound
	}
	return ps[0], nil
}

// clockStaff: every active staff member, or only accountID.
func (m *Module) clockStaff(ctx context.Context, accountID string) ([]clockPerson, error) {
	rows, err := m.d.DB.Query(ctx, `
		select a.id::text, coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1)), s.teams, coalesce(e.branch, '')
		from app.staff_members s join app.accounts a on a.id = s.account_id left join app.fin_employees e on e.account_id = a.id
		where s.active and a.deleted_at is null and ($1 = '' or a.id::text = $1) order by 2`, accountID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (clockPerson, error) {
		var p clockPerson
		if err := r.Scan(&p.ID, &p.Name, &p.Teams, &p.Branch); err != nil {
			return p, err
		}
		if p.Branch == "" {
			p.Branch = "mn"
			for _, t := range p.Teams {
				if BranchOfTeam(t) == "kr" {
					p.Branch = "kr"
				}
			}
		}
		return p, nil
	})
}

// looksAfter: a may see and correct this person's hours. Nobody corrects their own.
func (a access) looksAfter(accountID, branch string, teams []string) bool {
	if accountID == a.AccountID {
		return false
	}
	return a.seesBranch(branch) || (a.Manager && slices.ContainsFunc(teams, func(t string) bool { return slices.Contains(a.Teams, t) }))
}

func (a access) looksAfterAnyone() bool { return a.anyFinance() || (a.Manager && len(a.Teams) > 0) }

type ClockChange struct {
	Action     string     `json:"action"`
	By         string     `json:"by"`
	At         time.Time  `json:"at"`
	Reason     string     `json:"reason"`
	OldStarted *time.Time `json:"oldStarted"`
	OldEnded   *time.Time `json:"oldEnded"`
}

type ClockShift struct {
	ID         int64         `json:"id"`
	AccountID  string        `json:"accountId"`
	Name       string        `json:"name"`
	Branch     string        `json:"branch"`
	WorkDate   string        `json:"workDate"`
	StartedAt  time.Time     `json:"startedAt"`
	EndedAt    *time.Time    `json:"endedAt"`
	Minutes    int           `json:"minutes"`
	Start      ClockMark     `json:"start"`
	End        *ClockMark    `json:"end"`
	NeedsCheck bool          `json:"needsCheck"`
	Forgotten  bool          `json:"forgotten"` // still open since an earlier day
	Removed    bool          `json:"removed"`
	Locked     bool          `json:"locked"`  // its month's payroll is approved
	CanEdit    bool          `json:"canEdit"` // by the caller
	Changes    []ClockChange `json:"changes"`
	teams      []string
}

// Hours are counted between the minutes shown on screen, so the total is what anyone adding them up gets.
func shiftMinutes(start time.Time, end *time.Time) int {
	if end == nil {
		return 0
	}
	return int(end.Truncate(time.Minute).Sub(start.Truncate(time.Minute)) / time.Minute)
}

// forgotten: open for over 12 hours and since an earlier day in the branch, so a late evening isn't one.
func (s ClockShift) forgottenAt(now time.Time) bool {
	return s.EndedAt == nil && !s.Removed && now.Sub(s.StartedAt) > 12*time.Hour && now.In(Zone(s.Branch)).Format(time.DateOnly) != s.WorkDate
}

const shiftSelect = `
	select s.id, s.account_id::text, coalesce(nullif(st.display_name, ''), split_part(coalesce(a.email, ''), '@', 1)), coalesce(st.teams, '{}'),
	       s.branch, to_char(s.work_date, 'YYYY-MM-DD'), s.started_at, s.ended_at,
	       s.start_status, sp.name, s.start_distance_m, s.start_accuracy_m, s.start_reason,
	       s.end_status, ep.name, s.end_distance_m, s.end_accuracy_m, s.end_reason,
	       s.needs_check, s.removed_at is not null,
	       exists(select 1 from app.fin_payroll_runs r where r.branch = s.branch and r.month = date_trunc('month', s.work_date)::date and r.status <> 'draft')
	from app.clock_shifts s join app.accounts a on a.id = s.account_id left join app.staff_members st on st.account_id = s.account_id
	left join app.clock_places sp on sp.id = s.start_place_id left join app.clock_places ep on ep.id = s.end_place_id `

func (m *Module) shifts(ctx context.Context, a access, where string, args ...any) ([]ClockShift, error) {
	rows, err := m.d.DB.Query(ctx, shiftSelect+where, args...)
	if err != nil {
		return nil, err
	}
	now := m.now()
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ClockShift, error) {
		var s ClockShift
		var e ClockMark
		var endStatus *string
		err := r.Scan(&s.ID, &s.AccountID, &s.Name, &s.teams, &s.Branch, &s.WorkDate, &s.StartedAt, &s.EndedAt,
			&s.Start.Status, &s.Start.Place, &s.Start.DistanceM, &s.Start.AccuracyM, &s.Start.Reason,
			&endStatus, &e.Place, &e.DistanceM, &e.AccuracyM, &e.Reason, &s.NeedsCheck, &s.Removed, &s.Locked)
		if endStatus != nil {
			e.Status = *endStatus
			s.End = &e
		}
		s.Minutes = shiftMinutes(s.StartedAt, s.EndedAt)
		s.Forgotten = s.forgottenAt(now)
		s.CanEdit = !a.ReadOnly && !s.Removed && !s.Locked && a.looksAfter(s.AccountID, s.Branch, s.teams)
		s.Changes = []ClockChange{}
		return s, err
	})
	if err != nil || len(out) == 0 {
		return []ClockShift{}, err
	}
	at := map[int64]int{}
	ids := make([]int64, len(out))
	for i, s := range out {
		at[s.ID], ids[i] = i, s.ID
	}
	rows, err = m.d.DB.Query(ctx, `
		select c.shift_id, c.action, coalesce(nullif(st.display_name, ''), split_part(coalesce(a.email, ''), '@', 1), ''), c.at, c.reason, c.old_started, c.old_ended
		from app.clock_changes c left join app.accounts a on a.id = c.by_account left join app.staff_members st on st.account_id = c.by_account
		where c.shift_id = any($1) order by c.id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var c ClockChange
		if err := rows.Scan(&id, &c.Action, &c.By, &c.At, &c.Reason, &c.OldStarted, &c.OldEnded); err != nil {
			return nil, err
		}
		out[at[id]].Changes = append(out[at[id]].Changes, c)
	}
	return out, rows.Err()
}

func (m *Module) openShift(ctx context.Context, a access) (*ClockShift, error) {
	l, err := m.shifts(ctx, a, `where s.account_id::text = $1 and s.ended_at is null and s.removed_at is null`, a.AccountID)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	return &l[0], nil
}

// toCheck: entries the caller has to look at, newest first: a location that wasn't confirmed, an end typed in later, or
// a day nobody finished. In a month whose payroll is approved nothing can change, so nothing waits.
func (m *Module) toCheck(ctx context.Context, a access) ([]ClockShift, error) {
	l, err := m.shifts(ctx, a, `where s.removed_at is null and (s.needs_check or s.ended_at is null) order by s.work_date desc, s.started_at desc`)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(l, func(s ClockShift) bool { return !s.CanEdit || (!s.NeedsCheck && !s.Forgotten) }), nil
}

/* ───────────── The button ───────────── */

// GET /timeclock/me: what the button shows, and what waits for the caller to check.
func (m *Module) clockMe(w http.ResponseWriter, r *http.Request) error { return m.writeClockMe(w, r) }

func (m *Module) writeClockMe(w http.ResponseWriter, r *http.Request) error {
	a, ctx := accessFrom(r.Context()), r.Context()
	p, err := m.clockPerson(ctx, a.AccountID)
	if err != nil {
		return err
	}
	places, err := m.places(ctx, true)
	if err != nil {
		return err
	}
	open, err := m.openShift(ctx, a)
	if err != nil {
		return err
	}
	today := m.now().In(Zone(p.Branch)).Format(time.DateOnly)
	mine, err := m.shifts(ctx, a, `where s.account_id::text = $1 and s.work_date = $2::date and s.removed_at is null`, a.AccountID, today)
	if err != nil {
		return err
	}
	minutes := 0
	for _, s := range mine {
		minutes += s.Minutes
	}
	waiting := []ClockShift{}
	if a.looksAfterAnyone() {
		if waiting, err = m.toCheck(ctx, a); err != nil {
			return err
		}
	}
	return httpx.OK(w, map[string]any{
		"on": len(places) > 0, "canClock": !a.ReadOnly, "branch": p.Branch, "today": today, "open": open, "todayMinutes": minutes,
		"team": a.looksAfterAnyone(), "admin": a.Admin && !a.ReadOnly, "toCheck": len(waiting),
	})
}

// located reads the location and compares it; without a clear yes the person has to say why first (422 reason_needed).
func (m *Module) located(r *http.Request) (ClockMark, error) {
	var in clockLocation
	if err := httpx.Decode(r, &in); err != nil {
		return ClockMark{}, err
	}
	if err := in.valid(); err != nil {
		return ClockMark{}, err
	}
	places, err := m.places(r.Context(), true)
	if err != nil {
		return ClockMark{}, err
	}
	k := judge(places, in)
	if k.Status == "ok" {
		k.Reason = ""
	} else if k.Reason == "" {
		return k, httpx.NewError(http.StatusUnprocessableEntity, "reason_needed", "Your location could not be confirmed. Write why, and your manager will check it.").
			With("status", k.Status).With("place", k.Place).With("distanceM", k.DistanceM).With("accuracyM", k.AccuracyM)
	}
	return k, nil
}

var errClockForgotten = conflict("forgotten", "You did not clock out last time. Enter when you finished first.")

// POST /timeclock/in {lat, lng, accuracy, reason}
func (m *Module) clockIn(w http.ResponseWriter, r *http.Request) error {
	a, ctx := accessFrom(r.Context()), r.Context()
	p, err := m.clockPerson(ctx, a.AccountID)
	if err != nil {
		return err
	}
	places, err := m.places(ctx, true)
	if err != nil {
		return err
	}
	if len(places) == 0 {
		return conflict("clock_off", "An admin has not set where people clock in yet.")
	}
	open, err := m.openShift(ctx, a)
	if err != nil {
		return err
	}
	if open != nil && open.Forgotten {
		return errClockForgotten
	}
	if open != nil {
		return conflict("already_in", "You are already clocked in.")
	}
	k, err := m.located(r)
	if err != nil {
		return err
	}
	now := m.now()
	err = m.inTx(ctx, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, `
			insert into app.clock_shifts (account_id, branch, work_date, started_at, start_status, start_place_id, start_distance_m, start_accuracy_m, start_reason, needs_check)
			values ($1, $2, $3::date, $4, $5, $6, $7, $8, $9, $10) returning id`,
			a.AccountID, p.Branch, now.In(Zone(p.Branch)).Format(time.DateOnly), now, k.Status, k.placeID, k.DistanceM, k.AccuracyM, k.Reason, k.Status != "ok").Scan(&id)
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" { // pressed twice
			return conflict("already_in", "You are already clocked in.")
		}
		if err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "timeclock.in", target("clock", id), k)
	})
	if err != nil {
		return err
	}
	return m.writeClockMe(w, r)
}

// POST /timeclock/out {lat, lng, accuracy, reason}
func (m *Module) clockOut(w http.ResponseWriter, r *http.Request) error {
	a, ctx := accessFrom(r.Context()), r.Context()
	open, err := m.openShift(ctx, a)
	if err != nil {
		return err
	}
	if open == nil {
		return conflict("not_in", "You are not clocked in.")
	}
	if open.Forgotten {
		return errClockForgotten
	}
	k, err := m.located(r)
	if err != nil {
		return err
	}
	err = m.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			update app.clock_shifts set ended_at = greatest($2, started_at + interval '1 second'), end_status = $3, end_place_id = $4, end_distance_m = $5, end_accuracy_m = $6,
			  end_reason = $7, needs_check = needs_check or $3 <> 'ok'
			where id = $1 and ended_at is null and removed_at is null`, open.ID, m.now(), k.Status, k.placeID, k.DistanceM, k.AccuracyM, k.Reason)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return conflict("not_in", "You are not clocked in.")
		}
		return audit.Log(ctx, tx, a.AccountID, "timeclock.out", target("clock", open.ID), k)
	})
	if err != nil {
		return err
	}
	return m.writeClockMe(w, r)
}

// POST /timeclock/forgotten {end: "2026-12-23T18:00", reason}: the person says when they finished; someone else checks it.
func (m *Module) clockForgotten(w http.ResponseWriter, r *http.Request) error {
	a, ctx := accessFrom(r.Context()), r.Context()
	var in struct {
		End    string `json:"end"`
		Reason string `json:"reason"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	open, err := m.openShift(ctx, a)
	if err != nil {
		return err
	}
	if open == nil || !open.Forgotten {
		return conflict("not_forgotten", "There is no earlier day to finish.")
	}
	end, err := localTime(in.End, open.Branch)
	if err != nil {
		return err
	}
	if err := m.checkTimes(open.StartedAt, &end); err != nil {
		return err
	}
	err = m.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update app.clock_shifts set ended_at = $2, end_status = 'manual', end_reason = $3, needs_check = true
			where id = $1 and ended_at is null and removed_at is null`, open.ID, end, textIn(in.Reason, 300))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return conflict("not_forgotten", "There is no earlier day to finish.")
		}
		return logClock(ctx, tx, a, open.ID, "forgotten", in.Reason, nil)
	})
	if err != nil {
		return err
	}
	return m.writeClockMe(w, r)
}

/* ───────────── Lists and corrections ───────────── */

// GET /timeclock/shifts?month=2026-12&view=mine|team, or view=check: what waits for the caller, from any month
func (m *Module) listShifts(w http.ResponseWriter, r *http.Request) error {
	a, ctx := accessFrom(r.Context()), r.Context()
	view := r.URL.Query().Get("view")
	if view != "" && view != "mine" && !a.looksAfterAnyone() {
		return httpx.ErrForbidden
	}
	if view == "check" {
		out, err := m.toCheck(ctx, a)
		if err != nil {
			return err
		}
		return httpx.OK(w, map[string]any{"month": "", "shifts": out})
	}
	month, err := parseMonth(r.URL.Query().Get("month"))
	if err != nil {
		return err
	}
	const inMonth = `where s.work_date >= $1 and s.work_date < $2 `
	const order = ` order by s.work_date desc, s.started_at desc`
	var out []ClockShift
	if view == "team" {
		all, err := m.shifts(ctx, a, inMonth+order, month, month.AddDate(0, 1, 0))
		if err != nil {
			return err
		}
		out = slices.DeleteFunc(all, func(s ClockShift) bool { return !a.looksAfter(s.AccountID, s.Branch, s.teams) })
	} else if out, err = m.shifts(ctx, a, inMonth+`and s.account_id::text = $3`+order, month, month.AddDate(0, 1, 0), a.AccountID); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"month": monthKey(month), "shifts": out})
}

// GET /timeclock/people: whose hours the caller may add.
func (m *Module) clockPeople(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.looksAfterAnyone() {
		return httpx.ErrForbidden
	}
	all, err := m.clockStaff(r.Context(), "")
	if err != nil {
		return err
	}
	out := []clockPerson{}
	for _, p := range all {
		if a.looksAfter(p.ID, p.Branch, p.Teams) {
			out = append(out, p)
		}
	}
	return httpx.OK(w, map[string]any{"people": out})
}

// localTime reads "2026-12-24T18:00" as a time in the branch, whatever the reader's computer is set to.
func localTime(s, branch string) (time.Time, error) {
	t, err := time.ParseInLocation("2006-01-02T15:04", s, Zone(branch))
	if err != nil {
		return t, httpx.BadRequest("times must look like 2026-12-24T18:00")
	}
	return t, nil
}

func (m *Module) checkTimes(start time.Time, end *time.Time) error {
	bad := func(msg string) error { return httpx.NewError(http.StatusBadRequest, "bad_times", msg) }
	switch {
	case start.After(m.now()) || (end != nil && end.After(m.now())):
		return bad("A time can't be in the future.")
	case end != nil && !end.After(start):
		return bad("The end has to be after the start.")
	case end != nil && end.Sub(start) > 24*time.Hour:
		return bad("One entry can't be longer than 24 hours.")
	}
	return nil
}

// checkOverlap refuses times that another entry of the person already covers, so no hour is paid twice. It holds the
// person's entries until the transaction ends.
func checkOverlap(ctx context.Context, tx pgx.Tx, accountID string, except int64, start time.Time, end *time.Time) error {
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('clock:' || $1, 0))`, accountID); err != nil {
		return err
	}
	var hit bool
	err := tx.QueryRow(ctx, `
		select exists(select 1 from app.clock_shifts where account_id::text = $1 and id <> $2 and removed_at is null
		  and date_trunc('minute', started_at) < coalesce(date_trunc('minute', $4::timestamptz), 'infinity')
		  and coalesce(date_trunc('minute', ended_at), 'infinity') > date_trunc('minute', $3::timestamptz))`, accountID, except, start, end).Scan(&hit)
	if err != nil {
		return err
	}
	if hit {
		return conflict("overlap", "This person already has hours at that time. Correct that entry instead.")
	}
	return nil
}

// logClock records who changed a shift, next to the shift (for the people reading it) and in the audit log.
func logClock(ctx context.Context, tx pgx.Tx, a access, id int64, action, reason string, before *ClockShift) error {
	var oldStart, oldEnd *time.Time
	if before != nil {
		oldStart, oldEnd = &before.StartedAt, before.EndedAt
	}
	reason = textIn(reason, 300)
	if _, err := tx.Exec(ctx, `insert into app.clock_changes (shift_id, action, by_account, reason, old_started, old_ended) values ($1, $2, $3, $4, $5, $6)`,
		id, action, a.AccountID, reason, oldStart, oldEnd); err != nil {
		return err
	}
	return audit.Log(ctx, tx, a.AccountID, "timeclock."+action, target("clock", id), map[string]any{"reason": reason, "oldStarted": oldStart, "oldEnded": oldEnd})
}

type shiftIn struct {
	AccountID string `json:"accountId"`
	Start     string `json:"start"`
	End       string `json:"end"`
	Reason    string `json:"reason"`
}

var errClockReason = httpx.BadRequest("write why the hours are changed")

// POST /timeclock/shifts {accountId, start, end, reason}: hours someone couldn't clock themselves.
func (m *Module) addShift(w http.ResponseWriter, r *http.Request) error {
	a, ctx := accessFrom(r.Context()), r.Context()
	var in shiftIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.AccountID == "" {
		return httpx.BadRequest("choose a person")
	}
	p, err := m.clockPerson(ctx, in.AccountID)
	if err != nil {
		return err
	}
	if p.ID == a.AccountID {
		return errOwnRecord
	}
	if !a.looksAfter(p.ID, p.Branch, p.Teams) {
		return httpx.ErrForbidden
	}
	if textIn(in.Reason, 300) == "" {
		return errClockReason
	}
	start, err := localTime(in.Start, p.Branch)
	if err != nil {
		return err
	}
	end, err := localTime(in.End, p.Branch)
	if err != nil {
		return err
	}
	if err := m.checkTimes(start, &end); err != nil {
		return err
	}
	if err := m.checkPayrollOpen(ctx, p.Branch, firstOfThisMonth(start)); err != nil {
		return err
	}
	var id int64
	err = m.inTx(ctx, func(tx pgx.Tx) error {
		if err := checkOverlap(ctx, tx, p.ID, 0, start, &end); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `insert into app.clock_shifts (account_id, branch, work_date, started_at, ended_at, start_status, end_status)
			values ($1::uuid, $2, $3::date, $4, $5, 'manual', 'manual') returning id`, p.ID, p.Branch, start.Format(time.DateOnly), start, end).Scan(&id); err != nil {
			return err
		}
		return logClock(ctx, tx, a, id, "add", in.Reason, nil)
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, map[string]any{"id": id})
}

// editable: the shift, when the caller may correct it.
func (m *Module) editable(ctx context.Context, a access, id string) (*ClockShift, error) {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return nil, httpx.ErrNotFound
	}
	l, err := m.shifts(ctx, a, `where s.id = $1`, n)
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, httpx.ErrNotFound
	}
	s := l[0]
	switch {
	case s.AccountID == a.AccountID:
		return nil, errOwnRecord
	case !a.looksAfter(s.AccountID, s.Branch, s.teams):
		return nil, httpx.ErrNotFound
	case s.Removed:
		return nil, conflict("removed", "These hours were removed.")
	case s.Locked:
		return nil, conflict("month_locked", "This month's payroll is already approved.")
	}
	return &s, nil
}

// PATCH /timeclock/shifts/{id} {start, end, reason}: correcting also confirms. An open shift may stay open (no end).
func (m *Module) editShift(w http.ResponseWriter, r *http.Request) error {
	a, ctx := accessFrom(r.Context()), r.Context()
	s, err := m.editable(ctx, a, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	var in shiftIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if textIn(in.Reason, 300) == "" {
		return errClockReason
	}
	start, err := localTime(in.Start, s.Branch)
	if err != nil {
		return err
	}
	var end *time.Time
	if in.End != "" {
		t, err := localTime(in.End, s.Branch)
		if err != nil {
			return err
		}
		end = &t
	} else if s.EndedAt != nil {
		return httpx.BadRequest("enter when the work ended")
	}
	if err := m.checkTimes(start, end); err != nil {
		return err
	}
	if err := m.checkPayrollOpen(ctx, s.Branch, firstOfThisMonth(start)); err != nil {
		return err
	}
	err = m.inTx(ctx, func(tx pgx.Tx) error {
		if err := checkOverlap(ctx, tx, s.AccountID, s.ID, start, end); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			update app.clock_shifts set started_at = $2, ended_at = $3, work_date = $4::date, needs_check = false,
			  end_status = case when $3::timestamptz is null then null else coalesce(end_status, 'manual') end
			where id = $1 and removed_at is null and ended_at is not distinct from $5`, s.ID, start, end, start.Format(time.DateOnly), s.EndedAt)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return conflict("changed", "These hours just changed. Look at them again.")
		}
		return logClock(ctx, tx, a, s.ID, "edit", in.Reason, s)
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"id": s.ID})
}

// POST /timeclock/shifts/{id}/remove {reason}: it stays in the list, crossed out, and counts for nothing.
func (m *Module) removeShift(w http.ResponseWriter, r *http.Request) error {
	a, ctx := accessFrom(r.Context()), r.Context()
	s, err := m.editable(ctx, a, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if textIn(in.Reason, 300) == "" {
		return errClockReason
	}
	err = m.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update app.clock_shifts set removed_at = now(), needs_check = false where id = $1 and removed_at is null`, s.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return conflict("removed", "These hours were removed.")
		}
		return logClock(ctx, tx, a, s.ID, "remove", in.Reason, s)
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"id": s.ID})
}

// POST /timeclock/confirm {ids}: the hours are right as they are.
func (m *Module) confirmShifts(w http.ResponseWriter, r *http.Request) error {
	a, ctx := accessFrom(r.Context()), r.Context()
	var in struct {
		IDs []int64 `json:"ids"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if len(in.IDs) == 0 || len(in.IDs) > 200 {
		return httpx.BadRequest("choose 1 to 200 entries")
	}
	for _, id := range in.IDs {
		if _, err := m.editable(ctx, a, strconv.FormatInt(id, 10)); err != nil {
			return err
		}
	}
	n := 0
	err := m.inTx(ctx, func(tx pgx.Tx) error {
		for _, id := range in.IDs {
			tag, err := tx.Exec(ctx, `update app.clock_shifts set needs_check = false where id = $1 and needs_check and removed_at is null`, id)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				continue
			}
			n++
			if err := logClock(ctx, tx, a, id, "confirm", "", nil); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"confirmed": n})
}

/* ───────────── Hours for the payroll ───────────── */

type ClockHours struct {
	EmployeeID string  `json:"employeeId"`
	Hours      float64 `json:"hours"`   // confirmed and finished
	Waiting    int     `json:"waiting"` // entries still to check or still open, not in hours
	Own        bool    `json:"own"`     // the caller's own record: someone else saves those hours
}

// GET /timeclock/hours?branch=&month=: each employee's clocked hours, for the payroll's hours. People who never
// clocked that month are left out, so typed-in hours are not replaced by nothing.
func (m *Module) clockHours(w http.ResponseWriter, r *http.Request) error {
	a, ctx := accessFrom(r.Context()), r.Context()
	branch := r.URL.Query().Get("branch")
	if err := validBranch(branch); err != nil {
		return err
	}
	if !a.seesBranch(branch) {
		return httpx.ErrForbidden
	}
	month, err := parseMonth(r.URL.Query().Get("month"))
	if err != nil {
		return err
	}
	rows, err := m.d.DB.Query(ctx, `
		select e.id::text, e.account_id::text, e.bitrix_user_id,
		       coalesce(round(sum(extract(epoch from date_trunc('minute', s.ended_at) - date_trunc('minute', s.started_at))) filter (where s.ended_at is not null and not s.needs_check) / 3600, 2), 0)::float8,
		       count(*) filter (where s.needs_check or s.ended_at is null)
		from app.fin_employees e join app.clock_shifts s on s.account_id = e.account_id
		where e.branch = $1 and s.work_date >= $2 and s.work_date < $3 and s.removed_at is null
		group by e.id order by e.name`, branch, month, month.AddDate(0, 1, 0))
	if err != nil {
		return err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ClockHours, error) {
		var h ClockHours
		var account *string
		var bitrix *int64
		err := r.Scan(&h.EmployeeID, &account, &bitrix, &h.Hours, &h.Waiting)
		h.Own = ownRecord(a, account, bitrix)
		return h, err
	})
	if err != nil {
		return err
	}
	if out == nil {
		out = []ClockHours{}
	}
	return httpx.OK(w, map[string]any{"month": monthKey(month), "rows": out})
}

/* ───────────── Places (admins) ───────────── */

// GET /timeclock/places
func (m *Module) listPlaces(w http.ResponseWriter, r *http.Request) error {
	if !accessFrom(r.Context()).Admin {
		return httpx.ErrForbidden
	}
	ps, err := m.places(r.Context(), false)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"places": ps})
}

type placeIn struct {
	Name    *string  `json:"name"`
	Lat     *float64 `json:"lat"`
	Lng     *float64 `json:"lng"`
	RadiusM *int     `json:"radiusM"`
	Active  *bool    `json:"active"`
}

func (in placeIn) onto(p *ClockPlace) error {
	if in.Name != nil {
		p.Name = textIn(*in.Name, 80)
	}
	if in.Lat != nil {
		p.Lat = *in.Lat
	}
	if in.Lng != nil {
		p.Lng = *in.Lng
	}
	if in.RadiusM != nil {
		p.RadiusM = *in.RadiusM
	}
	if in.Active != nil {
		p.Active = *in.Active
	}
	if p.Name == "" {
		return httpx.BadRequest("the place needs a name")
	}
	if math.Abs(p.Lat) > 90 || math.Abs(p.Lng) > 180 {
		return httpx.BadRequest("that location is not valid")
	}
	if p.RadiusM < 20 || p.RadiusM > 5000 {
		return httpx.BadRequest("the allowed distance must be 20 to 5000 metres")
	}
	return nil
}

// POST /timeclock/places {name, lat, lng, radiusM}
func (m *Module) addPlace(w http.ResponseWriter, r *http.Request) error {
	a, ctx := accessFrom(r.Context()), r.Context()
	if !a.Admin {
		return httpx.ErrForbidden
	}
	var in placeIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Lat == nil || in.Lng == nil {
		return httpx.BadRequest("the place needs a location")
	}
	p := ClockPlace{Active: true}
	if err := in.onto(&p); err != nil {
		return err
	}
	err := m.inTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `insert into app.clock_places (name, lat, lng, radius_m, active, updated_by) values ($1, $2, $3, $4, $5, $6) returning id::text`,
			p.Name, p.Lat, p.Lng, p.RadiusM, p.Active, a.AccountID).Scan(&p.ID); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "timeclock.place.add", target("clock-place", p.ID), p)
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, p)
}

// PATCH /timeclock/places/{id}: active false stops it being used; hours already clocked there keep its name.
func (m *Module) patchPlace(w http.ResponseWriter, r *http.Request) error {
	a, ctx := accessFrom(r.Context()), r.Context()
	if !a.Admin {
		return httpx.ErrForbidden
	}
	var p ClockPlace
	err := m.d.DB.QueryRow(ctx, `select id::text, name, lat, lng, radius_m, active from app.clock_places where id::text = $1`, chi.URLParam(r, "id")).
		Scan(&p.ID, &p.Name, &p.Lat, &p.Lng, &p.RadiusM, &p.Active)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	before := p
	var in placeIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := in.onto(&p); err != nil {
		return err
	}
	err = m.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update app.clock_places set name = $2, lat = $3, lng = $4, radius_m = $5, active = $6, updated_by = $7 where id::text = $1`,
			p.ID, p.Name, p.Lat, p.Lng, p.RadiusM, p.Active, a.AccountID); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "timeclock.place.edit", target("clock-place", p.ID), map[string]any{"before": before, "after": p})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, p)
}
