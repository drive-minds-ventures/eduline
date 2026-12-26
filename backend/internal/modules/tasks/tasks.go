// Package tasks is the staff's own task board in the dashboard ("Даалгавар"): a task has a title, one person (or a whole
// team, until someone takes it), a day it is due, and one of three states. What robots and the app ask of a person is
// app.staff_todos (crm/staff_todos.go); the dashboard shows both on one board.
//
// Who sees a task: the person it is for, whoever gave it, everyone in its team, and dashboard admins.
// Who changes it: the first two, the team's managers and admins. Anyone in the team can take a task nobody has.
// An admin viewing the dashboard as someone sees and does what that person may; the history names the admin.
package tasks

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const (
	maxTitle  = 200
	maxText   = 4000
	listLimit = 500
	doneDays  = 14 // how long a finished task stays on the board
)

// Records reads the student record a task is linked to (the crm module).
type Records interface {
	TaskRecord(ctx context.Context, p crm.Persona, et int, id int64) (string, error)
}

type Module struct {
	d       *deps.Deps
	records Records
}

func New(d *deps.Deps, records Records) *Module { return &Module{d: d, records: records} }

func (m *Module) Routes(chi.Router) {}

func (m *Module) AdminRoutes(r chi.Router) {
	r.Get("/tasks", httpx.H(m.list))
	r.Get("/tasks/news", httpx.H(m.news))
	r.Get("/tasks/people", httpx.H(m.people))
	r.Get("/tasks/{id}", httpx.H(m.get))
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireStaff(auth.RoleConsultant, auth.RoleEditor)) // viewers only read, as everywhere
		r.Post("/tasks", httpx.H(m.create))
		r.Patch("/tasks/{id}", httpx.H(m.patch))
		r.Delete("/tasks/{id}", httpx.H(m.remove))
		r.Post("/tasks/{id}/comments", httpx.H(m.comment))
		r.Post("/tasks/{id}/seen", httpx.H(m.seen))
	})
}

/* ───────────── who is asking ───────────── */

type caller struct {
	persona crm.Persona
	actual  string  // the signed-in account: the history and the log name it
	me      *string // the account the board is for: the persona's; nil when an admin views as a role, not a person
}

func (m *Module) caller(r *http.Request) (caller, error) {
	a, p, err := crm.LoadPersona(r.Context(), m.d.DB, r)
	c := caller{persona: p, actual: a.AccountID, me: &a.AccountID}
	if err != nil || p.ViewAs == nil {
		return c, err
	}
	c.me = nil
	if p.BitrixUserID != nil {
		var id string
		err = m.d.DB.QueryRow(r.Context(), `select s.account_id::text from app.staff_members s
			left join app.crm_bitrix_tokens t on t.account_id = s.account_id
			where s.active and coalesce(s.bitrix_user_id, t.bitrix_user_id) = $1 limit 1`, *p.BitrixUserID).Scan(&id)
		if db.IsNoRows(err) {
			return c, nil
		}
		c.me = &id
	}
	return c, err
}

func (c caller) is(id *string) bool { return id != nil && c.me != nil && *id == *c.me }

func (c caller) inTeam(team string) bool { return team != "" && slices.Contains(c.persona.Teams, team) }

func (c caller) sees(t task) bool {
	return crm.IsAdmin(c.persona) || c.is(t.AssigneeID) || c.is(t.CreatedBy) || c.inTeam(t.Team)
}

// hidesStudent: a consultant's board has their whole team's tasks, but not one about a colleague's student
// (consultants see only their own students).
func (m *Module) hidesStudent(ctx context.Context, c caller, t task, opens map[[2]int64]bool) bool {
	if t.EntityTypeID == nil || t.ItemID == nil || crm.IsManager(c.persona) || c.is(t.AssigneeID) || c.is(t.CreatedBy) {
		return false
	}
	if team := crm.TeamByID(t.Team); team == nil || team.Workspace != "consultant" {
		return false
	}
	key := [2]int64{int64(*t.EntityTypeID), *t.ItemID}
	open, asked := opens[key]
	if !asked {
		_, err := m.records.TaskRecord(ctx, c.persona, *t.EntityTypeID, *t.ItemID)
		open = err == nil
		opens[key] = open
	}
	return !open
}

func (c caller) manages(t task) bool {
	return crm.IsAdmin(c.persona) || (crm.IsManager(c.persona) && c.inTeam(t.Team))
}

func (c caller) edits(t task) bool {
	return c.manages(t) || c.is(t.AssigneeID) || c.is(t.CreatedBy)
}

/* ───────────── reading ───────────── */

type task struct {
	ID           string     `json:"id"`
	Title        string     `json:"title"`
	Note         string     `json:"note"`
	Status       string     `json:"status"`
	Urgent       bool       `json:"urgent"`
	DueOn        *string    `json:"dueOn"`
	Team         string     `json:"team"`
	AssigneeID   *string    `json:"assigneeId"`
	AssigneeName string     `json:"assigneeName"`
	CreatedBy    *string    `json:"createdBy"`
	CreatorName  string     `json:"creatorName"`
	EntityTypeID *int       `json:"entityTypeId"`
	ItemID       *int64     `json:"itemId"`
	Student      string     `json:"student"`
	Comments     int        `json:"comments"`
	CreatedAt    time.Time  `json:"createdAt"`
	DoneAt       *time.Time `json:"doneAt"`
	Unread       bool       `json:"unread"`
	CanEdit      bool       `json:"canEdit"`
	CanTake      bool       `json:"canTake"`
	CanDelete    bool       `json:"canDelete"`
}

const nameSQL = `coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1))`

// taskSQL: $1 is the account "unread" is for (null: nobody).
const taskSQL = `select t.id::text, t.title, t.note, t.status, t.urgent, to_char(t.due_on, 'YYYY-MM-DD'), t.team,
	t.assignee_id::text, coalesce((select ` + nameSQL + ` from app.staff_members s join app.accounts a on a.id = s.account_id where s.account_id = t.assignee_id), ''),
	t.created_by::text, coalesce((select ` + nameSQL + ` from app.staff_members s join app.accounts a on a.id = s.account_id where s.account_id = t.created_by), ''),
	t.entity_type_id, t.item_id, t.student,
	(select count(*) from app.staff_task_events e where e.task_id = t.id and e.kind = 'comment'),
	t.created_at, t.done_at,
	coalesce($1::uuid in (t.assignee_id, t.created_by), false) and exists (` + newEventSQL + `)
	from app.staff_tasks t where t.deleted_at is null `

// newEventSQL: an event of task t by someone else that $1 hasn't seen. A changed detail is not news.
const newEventSQL = `select 1 from app.staff_task_events e where e.task_id = t.id and e.by_id is distinct from $1::uuid and e.kind <> 'edited'
	and e.id > coalesce((select n.event_id from app.staff_task_seen n where n.task_id = t.id and n.account_id = $1::uuid), 0)`

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (c caller) read(ctx context.Context, q querier, where string, args ...any) ([]task, error) {
	rows, err := q.Query(ctx, taskSQL+where, append([]any{c.me}, args...)...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (task, error) {
		var t task
		err := row.Scan(&t.ID, &t.Title, &t.Note, &t.Status, &t.Urgent, &t.DueOn, &t.Team, &t.AssigneeID, &t.AssigneeName,
			&t.CreatedBy, &t.CreatorName, &t.EntityTypeID, &t.ItemID, &t.Student, &t.Comments, &t.CreatedAt, &t.DoneAt, &t.Unread)
		t.CanEdit = c.edits(t)
		t.CanTake = !t.CanEdit && t.AssigneeID == nil && c.inTeam(t.Team)
		t.CanDelete = c.manages(t) || c.is(t.CreatedBy)
		return t, err
	})
}

// one reads a task the caller may see; anything else is a 404.
func (m *Module) one(ctx context.Context, c caller, q querier, id, lock string) (task, error) {
	if uuid.Validate(id) != nil {
		return task{}, httpx.ErrNotFound
	}
	list, err := c.read(ctx, q, `and t.id = $2`+lock, id)
	if err != nil {
		return task{}, err
	}
	if len(list) == 0 || !c.sees(list[0]) || m.hidesStudent(ctx, c, list[0], map[[2]int64]bool{}) {
		return task{}, httpx.ErrNotFound
	}
	return list[0], nil
}

// list: GET /admin/v1/tasks?view=mine|given|team|student. team: one team (?team=, one of the person's; an admin's can
// be any, and without it they get every task). student: the tasks about one record that the person may see.
func (m *Module) list(w http.ResponseWriter, r *http.Request) error {
	c, err := m.caller(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	var where string
	var arg any
	switch q.Get("view") {
	case "", "mine":
		where, arg = `and t.assignee_id = $2::uuid`, c.me
	case "given":
		where, arg = `and t.created_by = $2::uuid and t.assignee_id is distinct from $2::uuid`, c.me
	case "team":
		team := q.Get("team")
		switch {
		case team == "" && crm.IsAdmin(c.persona):
			where, arg = `and $2::text is null`, nil
		case crm.IsAdmin(c.persona) || c.inTeam(team):
			where, arg = `and t.team = $2::text`, team
		default:
			return httpx.ErrForbidden
		}
	case "student":
		where, arg = `and t.entity_type_id::text || ':' || t.item_id::text = $2::text`, q.Get("record")
	default:
		return httpx.BadRequest("view must be mine, given, team or student")
	}
	if q.Get("done") != "all" {
		where += ` and (t.status <> 'done' or t.done_at > now() - make_interval(days => $3))`
	} else {
		where += ` and $3::int is not null`
	}
	list, err := c.read(r.Context(), m.d.DB, where+`
		order by t.status = 'done', case when t.status = 'done' then t.done_at end desc, t.urgent desc, t.due_on nulls last, t.created_at limit $4`,
		arg, doneDays, listLimit)
	if err != nil {
		return err
	}
	out := []task{}
	opens := map[[2]int64]bool{}
	for _, t := range list {
		if c.sees(t) && !m.hidesStudent(r.Context(), c, t, opens) {
			out = append(out, t)
		}
	}
	return httpx.OK(w, map[string]any{"items": out, "truncated": len(list) == listLimit})
}

type event struct {
	ID   int64     `json:"id"`
	At   time.Time `json:"at"`
	By   string    `json:"by"`
	Kind string    `json:"kind"`
	Body string    `json:"body"`
}

func (m *Module) get(w http.ResponseWriter, r *http.Request) error {
	c, err := m.caller(r)
	if err != nil {
		return err
	}
	t, err := m.one(r.Context(), c, m.d.DB, chi.URLParam(r, "id"), "")
	if err != nil {
		return err
	}
	rows, err := m.d.DB.Query(r.Context(), `select e.id, e.at, coalesce(`+nameSQL+`, ''), e.kind, e.body
		from app.staff_task_events e left join app.staff_members s on s.account_id = e.by_id left join app.accounts a on a.id = e.by_id
		where e.task_id = $1 order by e.id`, t.ID)
	if err != nil {
		return err
	}
	events, err := pgx.CollectRows(rows, pgx.RowToStructByPos[event])
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"task": t, "events": events})
}

type newsItem struct {
	EventID int64  `json:"eventId"`
	TaskID  string `json:"taskId"`
	Title   string `json:"title"`
	By      string `json:"by"`
	Kind    string `json:"kind"`
	Body    string `json:"body"`
}

// news: what changed on the person's tasks since they last opened them, one line a task: the menu's number and the pop-ups.
// waiting: the tasks of their teams that nobody has taken, as the board lists them.
func (m *Module) news(w http.ResponseWriter, r *http.Request) error {
	c, err := m.caller(r)
	if err != nil {
		return err
	}
	rows, err := m.d.DB.Query(r.Context(), `select e.id, t.id::text, t.title, coalesce(`+nameSQL+`, ''), e.kind, e.body
		from app.staff_tasks t join lateral (`+strings.Replace(newEventSQL, "select 1", "select e.*", 1)+` order by e.id desc limit 1) e on true
		left join app.staff_members s on s.account_id = e.by_id left join app.accounts a on a.id = e.by_id
		where t.deleted_at is null and $1::uuid in (t.assignee_id, t.created_by) order by e.id desc limit 50`, c.me)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[newsItem])
	if err != nil {
		return err
	}
	open, err := c.read(r.Context(), m.d.DB, `and t.assignee_id is null and t.status <> 'done' and t.team = any($2)`, c.persona.Teams)
	if err != nil {
		return err
	}
	waiting, opens := 0, map[[2]int64]bool{}
	for _, t := range open {
		if !m.hidesStudent(r.Context(), c, t, opens) {
			waiting++
		}
	}
	return httpx.OK(w, map[string]any{"items": append([]newsItem{}, items...), "waiting": waiting})
}

type person struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Teams []string `json:"teams"`
	Me    bool     `json:"me"`
}

// peopleSQL: who can be given a task. A viewer can't work on one.
const peopleSQL = `select s.account_id::text, ` + nameSQL + ` as name, s.teams, coalesce(s.account_id = $1::uuid, false)
	from app.staff_members s join app.accounts a on a.id = s.account_id and a.deleted_at is null
	where s.active and s.role <> 'viewer'`

func (m *Module) people(w http.ResponseWriter, r *http.Request) error {
	c, err := m.caller(r)
	if err != nil {
		return err
	}
	rows, err := m.d.DB.Query(r.Context(), peopleSQL+` order by name`, c.me)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[person])
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"people": append([]person{}, list...)})
}

/* ───────────── changing ───────────── */

// input: a field left out stays as it is. assigneeId "" = the whole team; dueOn "" = no day; itemId 0 = no student.
type input struct {
	Title        *string `json:"title"`
	Note         *string `json:"note"`
	Status       *string `json:"status"`
	Urgent       *bool   `json:"urgent"`
	DueOn        *string `json:"dueOn"`
	Team         *string `json:"team"`
	AssigneeID   *string `json:"assigneeId"`
	EntityTypeID *int    `json:"entityTypeId"`
	ItemID       *int64  `json:"itemId"`
}

// apply puts the input on the task and says which parts changed.
func (m *Module) apply(ctx context.Context, tx pgx.Tx, c caller, t *task, in input) (details, assigned, status bool, err error) {
	if in.Title != nil {
		title := strings.TrimSpace(*in.Title)
		if title == "" || utf8.RuneCountInString(title) > maxTitle {
			return false, false, false, httpx.BadRequest("title must be 1 to 200 characters")
		}
		details = details || title != t.Title
		t.Title = title
	}
	if in.Note != nil {
		note := strings.TrimSpace(*in.Note)
		if utf8.RuneCountInString(note) > maxText {
			return false, false, false, httpx.BadRequest("note is too long")
		}
		details = details || note != t.Note
		t.Note = note
	}
	if in.Urgent != nil {
		details = details || *in.Urgent != t.Urgent
		t.Urgent = *in.Urgent
	}
	if in.DueOn != nil {
		was := t.DueOn
		t.DueOn = nil
		if *in.DueOn != "" {
			if _, err := time.Parse(time.DateOnly, *in.DueOn); err != nil {
				return false, false, false, httpx.BadRequest("dueOn must be a date, YYYY-MM-DD")
			}
			t.DueOn = in.DueOn
		}
		details = details || (was == nil) != (t.DueOn == nil) || (was != nil && *was != *t.DueOn)
	}
	if in.ItemID != nil {
		wasET, was := t.EntityTypeID, t.ItemID
		switch {
		case *in.ItemID == 0:
			t.EntityTypeID, t.ItemID, t.Student = nil, nil, ""
		case in.EntityTypeID == nil:
			return false, false, false, httpx.BadRequest("entityTypeId goes with itemId")
		case was == nil || *was != *in.ItemID || *wasET != *in.EntityTypeID:
			title, err := m.records.TaskRecord(ctx, c.persona, *in.EntityTypeID, *in.ItemID)
			if err != nil {
				return false, false, false, err
			}
			t.EntityTypeID, t.ItemID, t.Student = in.EntityTypeID, in.ItemID, title
		}
		details = details || (was == nil) != (t.ItemID == nil) || (was != nil && (*was != *t.ItemID || *wasET != *t.EntityTypeID))
	}
	if in.AssigneeID != nil || in.Team != nil {
		was, wasTeam := t.AssigneeID, t.Team
		if err := m.assign(ctx, tx, t, in); err != nil {
			return false, false, false, err
		}
		assigned = wasTeam != t.Team || (was == nil) != (t.AssigneeID == nil) || (was != nil && *was != *t.AssigneeID)
	}
	if in.Status != nil {
		if !slices.Contains([]string{"todo", "doing", "done"}, *in.Status) {
			return false, false, false, httpx.BadRequest("status must be todo, doing or done")
		}
		status = *in.Status != t.Status
		t.Status = *in.Status
	}
	return details, assigned, status, nil
}

// assign settles who a task is for and whose board it is on: a person's task is on the board of the team named when they
// are in it, else of their first team; a task for nobody in particular needs a team.
func (m *Module) assign(ctx context.Context, tx pgx.Tx, t *task, in input) error {
	if in.Team != nil {
		t.Team = *in.Team
	}
	if in.AssigneeID != nil {
		t.AssigneeID, t.AssigneeName = nil, ""
		if *in.AssigneeID != "" {
			t.AssigneeID = in.AssigneeID
		}
	}
	if t.AssigneeID == nil {
		if crm.TeamByID(t.Team) == nil {
			return httpx.BadRequest("pick a person or a team")
		}
		return nil
	}
	if uuid.Validate(*t.AssigneeID) != nil {
		return httpx.BadRequest("no such colleague")
	}
	var p person
	err := tx.QueryRow(ctx, peopleSQL+` and s.account_id = $1::uuid`, *t.AssigneeID).Scan(&p.ID, &p.Name, &p.Teams, &p.Me)
	if db.IsNoRows(err) {
		return httpx.BadRequest("no such colleague")
	}
	if err != nil {
		return err
	}
	t.AssigneeName = p.Name
	if !slices.Contains(p.Teams, t.Team) {
		t.Team = ""
		if len(p.Teams) > 0 {
			t.Team = p.Teams[0]
		}
	}
	return nil
}

func (m *Module) create(w http.ResponseWriter, r *http.Request) error {
	var in input
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Title == nil {
		return httpx.BadRequest("title is required")
	}
	if in.AssigneeID == nil && in.Team == nil {
		return httpx.BadRequest("pick a person or a team")
	}
	c, err := m.caller(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var out task
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		t := task{Status: "todo"}
		if _, _, _, err := m.apply(ctx, tx, c, &t, in); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `insert into app.staff_tasks (title, note, status, urgent, due_on, team, assignee_id, created_by, entity_type_id, item_id, student, done_at)
			values ($1, $2, $3, $4, $5::date, $6, $7, $8, $9, $10, $11, case when $3 = 'done' then now() end) returning id::text`,
			t.Title, t.Note, t.Status, t.Urgent, t.DueOn, t.Team, t.AssigneeID, c.actual, t.EntityTypeID, t.ItemID, t.Student).Scan(&t.ID); err != nil {
			return err
		}
		if err := addEvent(ctx, tx, t.ID, c, "created", t.AssigneeName); err != nil {
			return err
		}
		if err := audit.Log(ctx, tx, c.actual, "task.create", "task:"+t.ID, logData(c, t)); err != nil {
			return err
		}
		list, err := c.read(ctx, tx, `and t.id = $2`, t.ID)
		if err == nil {
			out = list[0]
		}
		return err
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, out)
}

func (m *Module) patch(w http.ResponseWriter, r *http.Request) error {
	var in input
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	c, err := m.caller(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var out task
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		t, err := m.one(ctx, c, tx, chi.URLParam(r, "id"), ` for update of t`)
		if err != nil {
			return err
		}
		if !t.CanEdit && (!t.CanTake || !c.takes(in)) {
			return httpx.ErrForbidden
		}
		details, assigned, status, err := m.apply(ctx, tx, c, &t, in)
		if err != nil {
			return err
		}
		if details || assigned || status {
			if _, err := tx.Exec(ctx, `update app.staff_tasks set title = $2, note = $3, status = $4, urgent = $5, due_on = $6::date, team = $7,
				assignee_id = $8, entity_type_id = $9, item_id = $10, student = $11,
				done_at = case when $4 <> 'done' then null else coalesce(done_at, now()) end where id = $1`,
				t.ID, t.Title, t.Note, t.Status, t.Urgent, t.DueOn, t.Team, t.AssigneeID, t.EntityTypeID, t.ItemID, t.Student); err != nil {
				return err
			}
			for _, e := range []struct {
				is         bool
				kind, body string
			}{{details, "edited", ""}, {assigned, "assigned", t.AssigneeName}, {status, "status", t.Status}} {
				if !e.is {
					continue
				}
				if err := addEvent(ctx, tx, t.ID, c, e.kind, e.body); err != nil {
					return err
				}
			}
			if err := audit.Log(ctx, tx, c.actual, "task.update", "task:"+t.ID, logData(c, t)); err != nil {
				return err
			}
		}
		list, err := c.read(ctx, tx, `and t.id = $2`, t.ID)
		if err == nil {
			out = list[0]
		}
		return err
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

// takes: the change only puts the person's own name on a task nobody has (and may start it).
func (c caller) takes(in input) bool {
	return c.is(in.AssigneeID) && in.Title == nil && in.Note == nil && in.Urgent == nil && in.DueOn == nil && in.Team == nil &&
		in.EntityTypeID == nil && in.ItemID == nil
}

func (m *Module) remove(w http.ResponseWriter, r *http.Request) error {
	return m.change(w, r, func(ctx context.Context, tx pgx.Tx, c caller, t task) error {
		if !t.CanDelete {
			return httpx.ErrForbidden
		}
		if _, err := tx.Exec(ctx, `update app.staff_tasks set deleted_at = now() where id = $1`, t.ID); err != nil {
			return err
		}
		return audit.Log(ctx, tx, c.actual, "task.delete", "task:"+t.ID, logData(c, t))
	})
}

func (m *Module) comment(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Text string `json:"text"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	text := strings.TrimSpace(in.Text)
	if text == "" || utf8.RuneCountInString(text) > maxText {
		return httpx.BadRequest("text must be 1 to 4000 characters")
	}
	return m.change(w, r, func(ctx context.Context, tx pgx.Tx, c caller, t task) error {
		if err := addEvent(ctx, tx, t.ID, c, "comment", text); err != nil {
			return err
		}
		return audit.Log(ctx, tx, c.actual, "task.comment", "task:"+t.ID, logData(c, t))
	})
}

// seen marks the task read for the person. An admin looking as someone else leaves that person's marks alone.
func (m *Module) seen(w http.ResponseWriter, r *http.Request) error {
	return m.change(w, r, func(ctx context.Context, tx pgx.Tx, c caller, t task) error {
		if c.persona.ViewAs != nil {
			return nil
		}
		_, err := tx.Exec(ctx, `insert into app.staff_task_seen (task_id, account_id, event_id)
			select $1, $2, max(id) from app.staff_task_events where task_id = $1 having max(id) is not null
			on conflict (task_id, account_id) do update set event_id = greatest(excluded.event_id, staff_task_seen.event_id)`, t.ID, c.actual)
		return err
	})
}

// change runs do on a task the caller may see, in one transaction, and answers 204.
func (m *Module) change(w http.ResponseWriter, r *http.Request, do func(context.Context, pgx.Tx, caller, task) error) error {
	c, err := m.caller(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		t, err := m.one(ctx, c, tx, chi.URLParam(r, "id"), ` for update of t`)
		if err != nil {
			return err
		}
		return do(ctx, tx, c, t)
	}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func addEvent(ctx context.Context, tx pgx.Tx, task string, c caller, kind, body string) error {
	_, err := tx.Exec(ctx, `insert into app.staff_task_events (task_id, by_id, kind, body) values ($1, $2, $3, $4)`, task, c.actual, kind, body)
	return err
}

func logData(c caller, t task) map[string]any {
	d := map[string]any{"title": t.Title, "status": t.Status, "assignee": t.AssigneeName, "team": t.Team}
	if c.persona.ViewAs != nil {
		d["viewAs"] = c.persona.ViewAs.Label
	}
	return d
}
