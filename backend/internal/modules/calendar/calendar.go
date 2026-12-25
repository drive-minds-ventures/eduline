// Package calendar is the staff calendar: each consultant's working hours, the events they add, and the meetings
// students book with their own consultant. Bitrix24 dates (deadlines, interviews, flights) stay in the CRM; the
// dashboard lays them on the same grid. Nothing here goes to Bitrix24.
package calendar

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/notifications"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/workhours"
)

const (
	minNotice = 2 * time.Hour // the earliest a student can book
	bookDays  = 14            // how far ahead a student can book
)

type Module struct {
	d     *deps.Deps
	notif *notifications.Module
	tell  *crm.Activity // tells the consultant a meeting was booked or cancelled

	records Records
}

func New(d *deps.Deps, notif *notifications.Module, tell *crm.Activity, records Records) *Module {
	return &Module{d: d, notif: notif, tell: tell, records: records}
}

func (m *Module) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireKind(auth.KindStudent))
		r.Get("/meetings", httpx.H(m.myMeetings))
		r.Get("/meetings/slots", httpx.H(m.slots))
		r.Post("/meetings", httpx.H(m.book))
		r.Delete("/meetings/{id}", httpx.H(m.cancelMine))
	})
}

func (m *Module) AdminRoutes(r chi.Router) {
	r.Get("/calendar/events", httpx.H(m.events))
	r.Get("/calendar/hours", httpx.H(m.getHours))
	r.Get("/calendar/team-dates", httpx.H(m.teamDates))
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireStaff(auth.RoleConsultant, auth.RoleEditor))
		r.Post("/calendar/events", httpx.H(m.create))
		r.Patch("/calendar/events/{id}", httpx.H(m.update))
		r.Delete("/calendar/events/{id}", httpx.H(m.remove))
		r.Put("/calendar/hours", httpx.H(m.putHours))
		m.teamDateRoutes(r)
	})
}

/* ───────────── Hours and free slots ───────────── */

// officeOf is the office a staff member works in: its clock, hours, lunch, holidays and meeting length (Settings → Rules).
func (m *Module) officeOf(ctx context.Context, staff string) (workhours.Office, error) {
	var teams []string
	if err := m.d.DB.QueryRow(ctx, `select teams from app.staff_members where account_id = $1`, staff).Scan(&teams); err != nil && !db.IsNoRows(err) {
		return workhours.Office{}, err
	}
	return workhours.Load(ctx, m.d.DB, workhours.OfTeams(teams))
}

// day is one date's working hours on the office's clock; StartMin = EndMin = 0 is a day off.
type day struct {
	Date     string `json:"date"` // YYYY-MM-DD
	StartMin int    `json:"startMin"`
	EndMin   int    `json:"endMin"`
	Changed  bool   `json:"changed"` // differs from the office's hours because the consultant changed this date
}

func (d day) off() bool { return d.EndMin == 0 }

// defaultDay is everyone's hours unless they changed that date: the office's.
func defaultDay(o workhours.Office, date time.Time) day {
	d := day{Date: date.In(o.Location()).Format(time.DateOnly)}
	d.StartMin, d.EndMin = o.Hours(date)
	return d
}

// readDays is the staff member's hours for n days from the date from, on the office's clock.
func (m *Module) readDays(ctx context.Context, o workhours.Office, staff string, from time.Time, n int) ([]day, error) {
	zone := o.Location()
	from = from.In(zone)
	from = time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, zone)
	changed := map[string]day{}
	rows, err := m.d.DB.Query(ctx, `
		select to_char(day, 'YYYY-MM-DD'), start_min, end_min, tz from app.staff_days
		where staff_id = $1 and day >= $2::date and day < $2::date + $3::int`, staff, from.Format(time.DateOnly), n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		d := day{Changed: true}
		var tz string
		if err := rows.Scan(&d.Date, &d.StartMin, &d.EndMin, &tz); err != nil {
			return nil, err
		}
		changed[d.Date] = d.onClock(tz, zone)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]day, n)
	for i := range out {
		date := from.AddDate(0, 0, i)
		if d, ok := changed[date.Format(time.DateOnly)]; ok {
			out[i] = d
		} else {
			out[i] = defaultDay(o, date)
		}
	}
	return out, nil
}

// onClock: the same hours on another clock (a Seoul consultant's days were typed in Ulaanbaatar time before offices had
// their own).
func (d day) onClock(tz string, zone *time.Location) day {
	if d.off() || tz == zone.String() {
		return d
	}
	from, err := time.LoadLocation(tz)
	if err != nil {
		return d
	}
	at, err := time.ParseInLocation(time.DateOnly, d.Date, from)
	if err != nil {
		return d
	}
	_, was := at.Zone()
	_, now := at.In(zone).Zone()
	shift := (now - was) / 60
	d.StartMin, d.EndMin = max(0, d.StartMin+shift), min(24*60, d.EndMin+shift)
	return d
}

// freeSlots are the starts of the meetings that fit in the given days, from now+minNotice for bookDays, outside lunch,
// that no meeting or busy block overlaps.
func freeSlots(o workhours.Office, days []day, busy [][2]time.Time, now time.Time) []time.Time {
	earliest, zone := now.Add(minNotice), o.Location()
	out := []time.Time{}
	step := o.MeetingMinutes
	lunchFrom, lunchTo := o.Lunch()
	for _, d := range days {
		date, err := time.ParseInLocation(time.DateOnly, d.Date, zone)
		if err != nil || d.off() {
			continue
		}
		for min := d.StartMin; min+step <= d.EndMin; {
			if lunchTo > 0 && min < lunchTo && min+step > lunchFrom {
				min = lunchTo // the next meeting starts when lunch ends
				continue
			}
			start := time.Date(date.Year(), date.Month(), date.Day(), 0, min, 0, 0, zone)
			min += step
			if start.Before(earliest) || start.After(now.AddDate(0, 0, bookDays)) || overlaps(busy, start, start.Add(time.Duration(step)*time.Minute)) {
				continue
			}
			out = append(out, start.UTC())
		}
	}
	return out
}

func overlaps(busy [][2]time.Time, start, end time.Time) bool {
	for _, b := range busy {
		if start.Before(b[1]) && b[0].Before(end) {
			return true
		}
	}
	return false
}

func (m *Module) busy(ctx context.Context, staff string, from, to time.Time) ([][2]time.Time, error) {
	rows, err := m.d.DB.Query(ctx, `
		select starts_at, ends_at from app.calendar_events
		where staff_id = $1 and status = 'active' and kind <> 'note' and starts_at < $3 and ends_at > $2`, staff, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][2]time.Time
	for rows.Next() {
		var b [2]time.Time
		if err := rows.Scan(&b[0], &b[1]); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (m *Module) openSlots(ctx context.Context, o workhours.Office, staff string, now time.Time) ([]time.Time, error) {
	days, err := m.readDays(ctx, o, staff, now, bookDays+1)
	if err != nil {
		return nil, err
	}
	busy, err := m.busy(ctx, staff, now, now.AddDate(0, 0, bookDays+1))
	if err != nil {
		return nil, err
	}
	return freeSlots(o, days, busy, now), nil
}

/* ───────────── Student: book with my consultant ───────────── */

type person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// consultantOf is the staff member who owns the student's deal (from our CRM copy), else the one on their chat. nil
// also when the deal's consultant has no active dashboard account: they have no calendar here to book in.
func (m *Module) consultantOf(ctx context.Context, student string) (*person, error) {
	var p person
	err := m.d.DB.QueryRow(ctx, `
		select s.account_id::text, coalesce(nullif(s.display_name, ''), '')
		from app.students st
		left join app.crm_records d on d.entity_type_id = 2 and d.id = st.bitrix_deal_id and d.deleted_at is null
		left join app.conversations c on c.student_id = st.account_id and c.program = coalesce(st.group_id, '')
		join app.staff_members s on s.active and s.account_id = coalesce(
		  (select o.account_id from app.staff_members o
		   left join app.crm_bitrix_tokens t on t.account_id = o.account_id
		   where o.active and coalesce(o.bitrix_user_id, t.bitrix_user_id) = nullif(d.fields->>'assignedById', '')::bigint
		   order by o.account_id limit 1),
		  c.consultant_id)
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		where st.account_id = $1`, student).Scan(&p.ID, &p.Name)
	if db.IsNoRows(err) {
		return nil, nil
	}
	return &p, err
}

type meeting struct {
	ID         string    `json:"id"`
	StartsAt   time.Time `json:"startsAt"`
	EndsAt     time.Time `json:"endsAt"`
	Location   string    `json:"location"`
	Note       string    `json:"note"`
	Consultant string    `json:"consultant"`
}

func (m *Module) myMeetings(w http.ResponseWriter, r *http.Request) error {
	rows, err := m.d.DB.Query(r.Context(), `
		select e.id::text, e.starts_at, e.ends_at, e.location, e.note, coalesce(s.display_name, '')
		from app.calendar_events e left join app.staff_members s on s.account_id = e.staff_id
		where e.student_id = $1 and e.kind = 'meeting' and e.status = 'active' and e.ends_at > now()
		order by e.starts_at`, auth.MustFrom(r.Context()).AccountID)
	if err != nil {
		return err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (meeting, error) {
		var x meeting
		return x, row.Scan(&x.ID, &x.StartsAt, &x.EndsAt, &x.Location, &x.Note, &x.Consultant)
	})
	if err != nil {
		return err
	}
	c, err := m.consultantOf(r.Context(), auth.MustFrom(r.Context()).AccountID)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"meetings": out, "canBook": c != nil})
}

func (m *Module) slots(w http.ResponseWriter, r *http.Request) error {
	c, err := m.consultantOf(r.Context(), auth.MustFrom(r.Context()).AccountID)
	if err != nil {
		return err
	}
	slots, staff := []time.Time{}, ""
	if c != nil {
		staff = c.ID
	}
	office, err := m.officeOf(r.Context(), cmp.Or(staff, uuid.Nil.String()))
	if err != nil {
		return err
	}
	if c != nil {
		if slots, err = m.openSlots(r.Context(), office, c.ID, time.Now()); err != nil {
			return err
		}
	}
	return httpx.OK(w, map[string]any{"consultant": c, "slotMinutes": office.MeetingMinutes, "slots": slots})
}

func (m *Module) book(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		StartsAt time.Time `json:"startsAt"`
		Note     string    `json:"note"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 500 {
		return httpx.BadRequest("note is too long")
	}
	ctx := r.Context()
	me := auth.MustFrom(ctx).AccountID
	c, err := m.consultantOf(ctx, me)
	if err != nil {
		return err
	}
	if c == nil {
		return httpx.NewError(http.StatusConflict, "no_consultant", "no consultant yet")
	}
	office, err := m.officeOf(ctx, c.ID)
	if err != nil {
		return err
	}
	slots, err := m.openSlots(ctx, office, c.ID, time.Now())
	if err != nil {
		return err
	}
	if !contains(slots, in.StartsAt) {
		return httpx.NewError(http.StatusConflict, "slot_taken", "that time is not free")
	}
	tellStaff := m.tell.Meeting(ctx, me, c.ID, false)
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a no-op after Commit
	// One upcoming meeting per student; the row lock stops two taps booking two
	if _, err := tx.Exec(ctx, `select 1 from app.students where account_id = $1 for update`, me); err != nil {
		return err
	}
	var upcoming int
	if err := tx.QueryRow(ctx, `
		select count(*) from app.calendar_events where student_id = $1 and kind = 'meeting' and status = 'active' and ends_at > now()`,
		me).Scan(&upcoming); err != nil {
		return err
	}
	if upcoming > 0 {
		return httpx.NewError(http.StatusConflict, "meeting_exists", "cancel your meeting first to pick another time")
	}
	var x meeting
	err = tx.QueryRow(ctx, `
		insert into app.calendar_events (staff_id, kind, note, starts_at, ends_at, student_id, created_by, location)
		values ($1, 'meeting', $2, $3, $4, $5, $5, (select meeting_location from app.staff_members where account_id = $1)) returning id::text, starts_at, ends_at, location, note`,
		c.ID, in.Note, in.StartsAt, in.StartsAt.Add(time.Duration(office.MeetingMinutes)*time.Minute), me).Scan(&x.ID, &x.StartsAt, &x.EndsAt, &x.Location, &x.Note)
	if isPGCode(err, "23P01") {
		return httpx.NewError(http.StatusConflict, "slot_taken", "that time is not free")
	}
	if err != nil {
		return err
	}
	if err := tellStaff(tx, x.ID, x.StartsAt); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	x.Consultant = c.Name
	return httpx.JSON(w, http.StatusCreated, x)
}

func contains(slots []time.Time, t time.Time) bool {
	for _, s := range slots {
		if s.Equal(t) {
			return true
		}
	}
	return false
}

func (m *Module) cancelMine(w http.ResponseWriter, r *http.Request) error {
	ctx, id, me := r.Context(), chi.URLParam(r, "id"), auth.MustFrom(r.Context()).AccountID
	const mine = `id::text = $1 and student_id = $2 and kind = 'meeting' and status = 'active' and starts_at > now()`
	var staff string
	err := m.d.DB.QueryRow(ctx, `select staff_id::text from app.calendar_events where `+mine, id, me).Scan(&staff)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	tellStaff := m.tell.Meeting(ctx, me, staff, true)
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var startsAt time.Time
		if err := tx.QueryRow(ctx, `update app.calendar_events set status = 'cancelled' where `+mine+` returning starts_at`, id, me).Scan(&startsAt); err != nil {
			return err
		}
		return tellStaff(tx, id, startsAt)
	})
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

/* ───────────── Staff: my calendar ───────────── */

type event struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	Title    string    `json:"title"`
	Note     string    `json:"note"`
	Location string    `json:"location"`
	StartsAt time.Time `json:"startsAt"`
	EndsAt   time.Time `json:"endsAt"`
	AllDay   bool      `json:"allDay"`
	Student  *person   `json:"student"`
}

const eventCols = `e.id::text, e.kind, e.title, e.note, e.location, e.starts_at, e.ends_at, e.all_day,
	e.student_id::text, trim(coalesce(st.last_name, '') || ' ' || coalesce(st.first_name, ''))`

func scanEvent(row pgx.Row) (event, error) {
	var x event
	var sid *string
	var sname string
	err := row.Scan(&x.ID, &x.Kind, &x.Title, &x.Note, &x.Location, &x.StartsAt, &x.EndsAt, &x.AllDay, &sid, &sname)
	if sid != nil {
		x.Student = &person{ID: *sid, Name: sname}
	}
	return x, err
}

func (m *Module) events(w http.ResponseWriter, r *http.Request) error {
	from, to := time.Now().AddDate(0, 0, -7), time.Now().AddDate(0, 0, 60)
	q := r.URL.Query()
	for _, p := range []struct {
		name string
		dst  *time.Time
	}{{"from", &from}, {"to", &to}} {
		if v := q.Get(p.name); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return httpx.BadRequest(p.name + " must be an RFC 3339 time")
			}
			*p.dst = t
		}
	}
	if !to.After(from) || to.Sub(from) > 120*24*time.Hour {
		return httpx.BadRequest("from..to must be a range of at most 120 days")
	}
	rows, err := m.d.DB.Query(r.Context(), `select `+eventCols+`
		from app.calendar_events e left join app.students st on st.account_id = e.student_id
		where e.staff_id = $1 and e.status = 'active' and e.starts_at < $3 and e.ends_at > $2
		order by e.starts_at`, auth.MustFrom(r.Context()).AccountID, from, to)
	if err != nil {
		return err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (event, error) { return scanEvent(row) })
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"events": out})
}

type eventInput struct {
	Kind     *string    `json:"kind"`
	Title    *string    `json:"title"`
	Note     *string    `json:"note"`
	Location *string    `json:"location"`
	StartsAt *time.Time `json:"startsAt"`
	EndsAt   *time.Time `json:"endsAt"`
	AllDay   *bool      `json:"allDay"`
}

func (in eventInput) check() error {
	for _, s := range []*string{in.Title, in.Location} {
		if s != nil && utf8.RuneCountInString(*s) > 200 {
			return httpx.BadRequest("title and location are at most 200 characters")
		}
	}
	if in.Note != nil && utf8.RuneCountInString(*in.Note) > 2000 {
		return httpx.BadRequest("note is at most 2000 characters")
	}
	if in.StartsAt != nil && in.EndsAt != nil && (!in.EndsAt.After(*in.StartsAt) || in.EndsAt.Sub(*in.StartsAt) > 31*24*time.Hour) {
		return httpx.BadRequest("endsAt must be after startsAt, at most 31 days later")
	}
	return nil
}

// Staff add busy blocks and notes; meetings come from students.
func (m *Module) create(w http.ResponseWriter, r *http.Request) error {
	var in eventInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Kind == nil || (*in.Kind != "busy" && *in.Kind != "note") {
		return httpx.BadRequest("kind must be busy or note")
	}
	if in.StartsAt == nil || in.EndsAt == nil {
		return httpx.BadRequest("startsAt and endsAt are required")
	}
	if err := in.check(); err != nil {
		return err
	}
	str := func(s *string) string {
		if s == nil {
			return ""
		}
		return strings.TrimSpace(*s)
	}
	me := auth.MustFrom(r.Context()).AccountID
	x, err := scanEvent(m.d.DB.QueryRow(r.Context(), `
		with e as (insert into app.calendar_events (staff_id, kind, title, note, location, starts_at, ends_at, all_day, created_by)
		  values ($1, $2, $3, $4, $5, $6, $7, $8, $1) returning *)
		select `+eventCols+` from e left join app.students st on st.account_id = e.student_id`,
		me, *in.Kind, str(in.Title), str(in.Note), str(in.Location), *in.StartsAt, *in.EndsAt, in.AllDay != nil && *in.AllDay))
	if isPGCode(err, "23P01") {
		return httpx.NewError(http.StatusConflict, "overlap", "it overlaps a meeting or a busy time")
	}
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, x)
}

// update changes one of my events. Moving a student's meeting tells the student.
func (m *Module) update(w http.ResponseWriter, r *http.Request) error {
	var in eventInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Kind != nil {
		return httpx.BadRequest("kind can't change")
	}
	if err := in.check(); err != nil {
		return err
	}
	ctx := r.Context()
	me := auth.MustFrom(ctx).AccountID
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a no-op after Commit
	x, err := scanEvent(tx.QueryRow(ctx, `
		with e as (update app.calendar_events set title = coalesce($3, title), note = coalesce($4, note), location = coalesce($5, location),
		  starts_at = coalesce($6, starts_at), ends_at = coalesce($7, ends_at), all_day = coalesce($8, all_day)
		  where id::text = $1 and staff_id = $2 and status = 'active' returning *)
		select `+eventCols+` from e left join app.students st on st.account_id = e.student_id`,
		chi.URLParam(r, "id"), me, in.Title, in.Note, in.Location, in.StartsAt, in.EndsAt, in.AllDay))
	switch {
	case db.IsNoRows(err):
		return httpx.ErrNotFound
	case isPGCode(err, "23P01"):
		return httpx.NewError(http.StatusConflict, "overlap", "it overlaps a meeting or a busy time")
	case isPGCode(err, "23514"):
		return httpx.BadRequest("endsAt must be after startsAt")
	case err != nil:
		return err
	}
	if x.Student != nil && (in.StartsAt != nil || in.EndsAt != nil || in.Location != nil) {
		if err := m.tellStudent(ctx, tx, me, "calendar.meeting_moved", x, "Уулзалт шинэчлэгдлээ"); err != nil {
			return err
		}
		if err := m.tell.MeetingSettled(ctx, tx, x.ID, me); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return httpx.OK(w, x)
}

// remove cancels one of my events. Cancelling a student's meeting tells the student.
func (m *Module) remove(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	me := auth.MustFrom(ctx).AccountID
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a no-op after Commit
	x, err := scanEvent(tx.QueryRow(ctx, `
		with e as (update app.calendar_events set status = 'cancelled' where id::text = $1 and staff_id = $2 and status = 'active' returning *)
		select `+eventCols+` from e left join app.students st on st.account_id = e.student_id`, chi.URLParam(r, "id"), me))
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if x.Student != nil && x.EndsAt.After(time.Now()) {
		if err := m.tellStudent(ctx, tx, me, "calendar.meeting_cancelled", x, "Уулзалт цуцлагдлаа"); err != nil {
			return err
		}
		if err := m.tell.MeetingSettled(ctx, tx, x.ID, me); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (m *Module) tellStudent(ctx context.Context, tx pgx.Tx, staff, action string, x event, title string) error {
	if err := audit.Log(ctx, tx, staff, action, "meeting:"+x.ID, map[string]any{"student": x.Student.ID, "startsAt": x.StartsAt}); err != nil {
		return err
	}
	office, err := m.officeOf(ctx, staff)
	if err != nil {
		return err
	}
	body := x.StartsAt.In(office.Location()).Format("01/02 15:04")
	if action == "calendar.meeting_cancelled" {
		body += ". Шинэ цаг захиалах боломжтой."
	}
	return m.notif.NotifyTx(ctx, tx, x.Student.ID, "app", title, body, map[string]any{"route": "/meetings"})
}

const maxHoursDays = 42 // what one request may read or change: a month view and a little

type hoursOut struct {
	TimeZone        string `json:"timeZone"`
	Office          []day  `json:"office"` // the office's own hours on the same dates
	MeetingMinutes  int    `json:"meetingMinutes"`
	Days            []day  `json:"days"`
	MeetingLocation string `json:"meetingLocation"`
}

// getHours is my hours for ?from=YYYY-MM-DD and the ?days after it (default 7).
func (m *Module) getHours(w http.ResponseWriter, r *http.Request) error {
	me := auth.MustFrom(r.Context()).AccountID
	office, err := m.officeOf(r.Context(), me)
	if err != nil {
		return err
	}
	from, err := time.ParseInLocation(time.DateOnly, r.URL.Query().Get("from"), office.Location())
	if err != nil {
		return httpx.BadRequest("from must be a date, YYYY-MM-DD")
	}
	n := 7
	if v := r.URL.Query().Get("days"); v != "" {
		if n, err = strconv.Atoi(v); err != nil || n < 1 || n > maxHoursDays {
			return httpx.BadRequest("days must be 1-42")
		}
	}
	days, err := m.readDays(r.Context(), office, me, from, n)
	if err != nil {
		return err
	}
	out := hoursOut{TimeZone: office.Location().String(), Days: days, Office: make([]day, n), MeetingMinutes: office.MeetingMinutes}
	for i := range out.Office {
		out.Office[i] = defaultDay(office, from.AddDate(0, 0, i))
	}
	if err := m.d.DB.QueryRow(r.Context(), `select meeting_location from app.staff_members where account_id = $1`, me).Scan(&out.MeetingLocation); err != nil && !db.IsNoRows(err) {
		return err
	}
	return httpx.OK(w, out)
}

// putHours changes my hours on the dates given, and only those: a date set back to defaultDay loses its row.
// meetingLocation, when sent, is where I meet: new bookings take it, and so do my upcoming meetings that have none.
func (m *Module) putHours(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Days            []day   `json:"days"`
		MeetingLocation *string `json:"meetingLocation"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.MeetingLocation != nil {
		*in.MeetingLocation = strings.TrimSpace(*in.MeetingLocation)
		if utf8.RuneCountInString(*in.MeetingLocation) > 200 {
			return httpx.BadRequest("meetingLocation is at most 200 characters")
		}
	}
	if len(in.Days) == 0 || len(in.Days) > maxHoursDays {
		return httpx.BadRequest("days needs 1-42 dates")
	}
	for _, d := range in.Days {
		if _, err := time.Parse(time.DateOnly, d.Date); err != nil {
			return httpx.BadRequest("each date must be YYYY-MM-DD")
		}
		if !d.off() && (d.StartMin < 0 || d.EndMin > 1440 || d.EndMin <= d.StartMin) {
			return httpx.BadRequest("each day needs 0 <= startMin < endMin <= 1440, or both 0 for a day off")
		}
	}
	ctx := r.Context()
	me := auth.MustFrom(ctx).AccountID
	office, err := m.officeOf(ctx, me)
	if err != nil {
		return err
	}
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a no-op after Commit
	for _, d := range in.Days {
		date, _ := time.ParseInLocation(time.DateOnly, d.Date, office.Location())
		if def := defaultDay(office, date); def.StartMin == d.StartMin && def.EndMin == d.EndMin {
			_, err = tx.Exec(ctx, `delete from app.staff_days where staff_id = $1 and day = $2::date`, me, d.Date)
		} else {
			_, err = tx.Exec(ctx, `
				insert into app.staff_days (staff_id, day, start_min, end_min, tz) values ($1, $2::date, $3, $4, $5)
				on conflict (staff_id, day) do update set start_min = excluded.start_min, end_min = excluded.end_min, tz = excluded.tz`,
				me, d.Date, d.StartMin, d.EndMin, office.Location().String())
		}
		if err != nil {
			return err
		}
	}
	if in.MeetingLocation != nil {
		if _, err := tx.Exec(ctx, `update app.staff_members set meeting_location = $2 where account_id = $1`, me, *in.MeetingLocation); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			update app.calendar_events set location = $2
			where staff_id = $1 and kind = 'meeting' and status = 'active' and location = '' and starts_at > now()`,
			me, *in.MeetingLocation); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func isPGCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}
