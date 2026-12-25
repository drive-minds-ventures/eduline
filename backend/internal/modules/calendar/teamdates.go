package calendar

// The dates a team shares: an interview, an exam, a result or a tuition deadline, for one student or for a whole
// school. Any consultant of the team adds one, from the calendar or the student's card. Students never see them: what a
// student sees comes from their own card's fields (crm/key_dates.go).
//
//   GET    /admin/v1/calendar/team-dates?from=&to=[&team=]        a team's dates
//   GET    /admin/v1/calendar/team-dates?entityTypeId=&itemId=    one student's
//   POST   /admin/v1/calendar/team-dates
//   PATCH  /admin/v1/calendar/team-dates/{id}
//   DELETE /admin/v1/calendar/team-dates/{id}
//
// The whole team sees a school's date. A date about a student shows the name only to who may open that student: a
// colleague sees that there is an interview, and at which school.

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// Records says whose student a card is (the crm module): the name, or 404 for who may not open it.
type Records interface {
	TaskRecord(ctx context.Context, p crm.Persona, et int, id int64) (string, error)
}

var teamDateKinds = []string{"interview", "exam", "result", "tuition", "other"}

type teamDate struct {
	ID           string `json:"id"`
	Team         string `json:"team"`
	Kind         string `json:"kind"`
	Day          string `json:"day"`   // YYYY-MM-DD
	AtMin        *int   `json:"atMin"` // minutes after midnight on the team's clock; null = all day
	School       string `json:"school"`
	Title        string `json:"title"`
	Note         string `json:"note"`
	EntityTypeID *int   `json:"entityTypeId"`
	ItemID       *int64 `json:"itemId"`
	Student      string `json:"student"`
	Hidden       bool   `json:"hidden"` // a colleague's student: who it is stays out
	AddedBy      string `json:"addedBy"`
	CanEdit      bool   `json:"canEdit"`

	author string
}

func (m *Module) teamDateRoutes(r chi.Router) {
	r.Post("/calendar/team-dates", httpx.H(m.addTeamDate))
	r.Patch("/calendar/team-dates/{id}", httpx.H(m.patchTeamDate))
	r.Delete("/calendar/team-dates/{id}", httpx.H(m.removeTeamDate))
}

// dateTeams: the teams whose shared calendar the person sees, theirs first.
func dateTeams(p crm.Persona) []string {
	out := slices.Clone(p.Teams)
	if !crm.EditsAll(p) && !p.Overview {
		return out
	}
	for _, t := range crm.Teams() {
		if t.Workspace == "consultant" && !slices.Contains(out, t.ID) {
			out = append(out, t.ID)
		}
	}
	return out
}

const teamDateCols = `d.id::text, d.team, d.kind, to_char(d.day, 'YYYY-MM-DD'), d.at_min, d.school, d.title, d.note, d.entity_type_id, d.item_id, d.student,
	coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1), ''), coalesce(d.created_by::text, '')`

const teamDateFrom = ` from app.team_dates d left join app.accounts a on a.id = d.created_by left join app.staff_members s on s.account_id = d.created_by
	where d.removed_at is null `

func (m *Module) readTeamDates(ctx context.Context, a crm.Actual, p crm.Persona, where string, args ...any) ([]teamDate, error) {
	rows, err := m.d.DB.Query(ctx, `select `+teamDateCols+teamDateFrom+where+` order by d.day, d.at_min nulls first, d.created_at limit 500`, args...)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (x teamDate, err error) {
		return x, row.Scan(&x.ID, &x.Team, &x.Kind, &x.Day, &x.AtMin, &x.School, &x.Title, &x.Note, &x.EntityTypeID, &x.ItemID, &x.Student, &x.AddedBy, &x.author)
	})
	if err != nil {
		return nil, err
	}
	opens := map[[2]int64]bool{}
	for i := range list {
		x := &list[i]
		x.CanEdit = crm.EditsAll(p) || (x.author == a.AccountID && p.ViewAs == nil)
		if x.ItemID == nil || crm.EditsAll(p) {
			continue
		}
		key := [2]int64{int64(*x.EntityTypeID), *x.ItemID}
		open, asked := opens[key]
		if !asked {
			_, err := m.records.TaskRecord(ctx, p, *x.EntityTypeID, *x.ItemID)
			open = err == nil
			opens[key] = open
		}
		if open {
			x.CanEdit = true // whoever has the student now
			continue
		}
		x.Hidden, x.CanEdit = true, false
		x.Student, x.Title, x.Note, x.EntityTypeID, x.ItemID = "", "", "", nil, nil
	}
	return list, nil
}

func (m *Module) teamDates(w http.ResponseWriter, r *http.Request) error {
	ctx, q := r.Context(), r.URL.Query()
	a, p, err := crm.LoadPersona(ctx, m.d.DB, r)
	if err != nil {
		return err
	}
	var list []teamDate
	if q.Get("itemId") != "" {
		et, err1 := strconv.Atoi(q.Get("entityTypeId"))
		id, err2 := strconv.ParseInt(q.Get("itemId"), 10, 64)
		if err1 != nil || err2 != nil {
			return httpx.BadRequest("entityTypeId and itemId must be numbers")
		}
		if _, err := m.records.TaskRecord(ctx, p, et, id); err != nil {
			return err
		}
		if list, err = m.readTeamDates(ctx, a, p, `and d.entity_type_id = $1 and d.item_id = $2`, et, id); err != nil {
			return err
		}
	} else {
		from, err1 := time.Parse(time.DateOnly, q.Get("from"))
		to, err2 := time.Parse(time.DateOnly, q.Get("to"))
		if err1 != nil || err2 != nil || to.Before(from) || to.Sub(from) > 400*24*time.Hour {
			return httpx.BadRequest("from and to must be dates, at most 400 days apart")
		}
		teams := dateTeams(p)
		if t := q.Get("team"); t != "" {
			if !slices.Contains(teams, t) {
				return httpx.ErrForbidden
			}
			teams = []string{t}
		}
		if list, err = m.readTeamDates(ctx, a, p, `and d.team = any($1) and d.day between $2 and $3`, teams, from, to); err != nil {
			return err
		}
	}
	return httpx.OK(w, map[string]any{"items": append([]teamDate{}, list...), "teams": dateTeams(p)})
}

type teamDateIn struct {
	Team         string  `json:"team"`
	Kind         *string `json:"kind"`
	Day          *string `json:"day"`
	AtMin        *int    `json:"atMin"` // -1 = all day
	School       *string `json:"school"`
	Title        *string `json:"title"`
	Note         *string `json:"note"`
	EntityTypeID *int    `json:"entityTypeId"`
	ItemID       *int64  `json:"itemId"`
}

func (in *teamDateIn) check() error {
	if in.Kind != nil && !slices.Contains(teamDateKinds, *in.Kind) {
		return httpx.BadRequest("kind must be interview, exam, result, tuition or other")
	}
	if in.Day != nil {
		if _, err := time.Parse(time.DateOnly, *in.Day); err != nil {
			return httpx.NewError(http.StatusBadRequest, "bad_day", "Өдрөө сонгоно уу.")
		}
	}
	if in.AtMin != nil && (*in.AtMin < -1 || *in.AtMin > 1439) {
		return httpx.BadRequest("atMin must be 0-1439, or -1 for all day")
	}
	for s, n := range map[*string]int{in.School: 200, in.Title: 200, in.Note: 2000} {
		if s == nil {
			continue
		}
		if *s = strings.TrimSpace(*s); utf8.RuneCountInString(*s) > n {
			return httpx.BadRequest("too long")
		}
	}
	return nil
}

func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

var errDateAbout = httpx.NewError(http.StatusBadRequest, "nothing_named", "Сургууль, оюутан эсвэл гарчгийн аль нэгийг бөглөнө үү.")

func (m *Module) addTeamDate(w http.ResponseWriter, r *http.Request) error {
	var in teamDateIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	a, p, err := crm.LoadPersona(ctx, m.d.DB, r)
	if err != nil {
		return err
	}
	if in.Kind == nil || in.Day == nil || (in.EntityTypeID == nil) != (in.ItemID == nil) {
		return httpx.BadRequest("kind and day are required, entityTypeId and itemId go together")
	}
	if err := in.check(); err != nil {
		return err
	}
	teams := dateTeams(p)
	if in.Team = cmp.Or(in.Team, append(teams, "")[0]); in.Team == "" || !slices.Contains(teams, in.Team) {
		return httpx.ErrForbidden
	}
	student := ""
	if in.ItemID != nil {
		if student, err = m.records.TaskRecord(ctx, p, *in.EntityTypeID, *in.ItemID); err != nil {
			return err
		}
	}
	if text(in.School) == "" && text(in.Title) == "" && in.ItemID == nil {
		return errDateAbout
	}
	if in.AtMin != nil && *in.AtMin < 0 {
		in.AtMin = nil
	}
	var id string
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `insert into app.team_dates (team, kind, day, at_min, school, title, note, entity_type_id, item_id, student, created_by)
				values ($1, $2, $3::date, $4, $5, $6, $7, $8, $9, $10, $11) returning id::text`,
			in.Team, *in.Kind, *in.Day, in.AtMin, text(in.School), text(in.Title), text(in.Note), in.EntityTypeID, in.ItemID, student, a.AccountID).Scan(&id); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "team_date.add", "team_date:"+id, map[string]any{"team": in.Team, "kind": *in.Kind, "day": *in.Day})
	}); err != nil {
		return err
	}
	return m.answerTeamDate(w, r, a, p, id, http.StatusCreated)
}

func (m *Module) oneTeamDate(ctx context.Context, a crm.Actual, p crm.Persona, id string) (teamDate, error) {
	if uuid.Validate(id) != nil {
		return teamDate{}, httpx.ErrNotFound
	}
	list, err := m.readTeamDates(ctx, a, p, `and d.id = $1`, id)
	if err != nil {
		return teamDate{}, err
	}
	if len(list) == 0 || !slices.Contains(dateTeams(p), list[0].Team) {
		return teamDate{}, httpx.ErrNotFound
	}
	return list[0], nil
}

func (m *Module) answerTeamDate(w http.ResponseWriter, r *http.Request, a crm.Actual, p crm.Persona, id string, status int) error {
	x, err := m.oneTeamDate(r.Context(), a, p, id)
	if err != nil {
		return err
	}
	return httpx.JSON(w, status, x)
}

// changeTeamDate: one the person may change, inside a transaction with its audit row.
func (m *Module) changeTeamDate(r *http.Request, action, set string, args ...any) (crm.Actual, crm.Persona, string, error) {
	ctx, id := r.Context(), chi.URLParam(r, "id")
	a, p, err := crm.LoadPersona(ctx, m.d.DB, r)
	if err != nil {
		return a, p, id, err
	}
	before, err := m.oneTeamDate(ctx, a, p, id)
	if err != nil {
		return a, p, id, err
	}
	if !before.CanEdit {
		return a, p, id, httpx.ErrForbidden
	}
	return a, p, id, pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update app.team_dates set `+set+` where id = $1 and removed_at is null`, append([]any{id}, args...)...)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		return audit.Log(ctx, tx, a.AccountID, "team_date."+action, "team_date:"+id, map[string]any{"before": before})
	})
}

func (m *Module) patchTeamDate(w http.ResponseWriter, r *http.Request) error {
	var in teamDateIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Team != "" || in.ItemID != nil || in.EntityTypeID != nil {
		return httpx.BadRequest("the team and the student can't change: remove it and add another")
	}
	if err := in.check(); err != nil {
		return err
	}
	a, p, id, err := m.changeTeamDate(r, "update", `kind = coalesce($2, kind), day = coalesce($3::date, day), school = coalesce($4, school),
		title = coalesce($5, title), note = coalesce($6, note), at_min = case when $7::int is null then at_min when $7 < 0 then null else $7 end`,
		in.Kind, in.Day, in.School, in.Title, in.Note, in.AtMin)
	if isPGCode(err, "23514") {
		return errDateAbout
	}
	if err != nil {
		return err
	}
	return m.answerTeamDate(w, r, a, p, id, http.StatusOK)
}

func (m *Module) removeTeamDate(w http.ResponseWriter, r *http.Request) error {
	if _, _, _, err := m.changeTeamDate(r, "remove", `removed_at = now()`); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
