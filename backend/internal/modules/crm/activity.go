package crm

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// What students do in the app (app.student_activity): the bell in the dashboard for whoever is responsible for them,
// and the history on their card. What needs an answer is a to-do as well (staff_todos.go). The dashboard words each
// line from kind and data (apps/admin/web/activity.ts).
const (
	actChoices           = "choices"            // {before, after}: the universities, in order
	actPapers            = "papers"             // {labels}: one per file
	actPaperRemoved      = "paper_removed"      // {labels}; history only
	actMeetingBooked     = "meeting_booked"     // {startsAt}
	actMeetingCancelled  = "meeting_cancelled"  // {startsAt}
	actForm              = "form"               // {title}
	actSigned            = "signed"             // {withParent}
	actPlacementTest     = "placement_test"     // {level, score, maxScore}
	actPlacementBeginner = "placement_beginner" // {level}
	// A student of an app before 1.4.0 asks for a placement meeting (or, cancelled, takes it back): staff set its time.
	actPlacementMeeting          = "placement_meeting"           // {}
	actPlacementMeetingCancelled = "placement_meeting_cancelled" // {}
	actChat                      = "chat"                        // {body, count}; from app.notifications, never stored here
)

// activityJoin: an action of the same kind this soon after the last one joins its row.
const activityJoin = 30 * time.Minute

const (
	choicesTodo = "choices:"
	papersTodo  = "papers:"
	meetingTodo = "meeting:"
	matchTodo   = "match:"
)

type activityData struct {
	Before     []string   `json:"before,omitempty"`
	After      []string   `json:"after,omitempty"`
	Labels     []string   `json:"labels,omitempty"`
	StartsAt   *time.Time `json:"startsAt,omitempty"`
	Title      string     `json:"title,omitempty"`
	WithParent bool       `json:"withParent,omitempty"`
	Body       string     `json:"body,omitempty"`
	Count      int        `json:"count,omitempty"`
	Level      string     `json:"level,omitempty"`
	Score      *int       `json:"score,omitempty"`
	MaxScore   *int       `json:"maxScore,omitempty"`
}

// studentDeal is the deal an action is about and who hears of it. id 0: the student has no deal we can read, so the
// action is only in their history.
type studentDeal struct {
	id    int64
	title string
	who   []int64
}

func (s studentDeal) idOrNil() *int64 {
	if s.id == 0 {
		return nil
	}
	return &s.id
}

// dealOf: the deal named, else the student's main one, else their newest. It never fails: what the student does must
// not wait for Bitrix24.
func (m *Module) dealOf(ctx context.Context, student string, wanted int64) studentDeal {
	var contact, main int64
	if err := m.d.DB.QueryRow(ctx, `select coalesce(bitrix_contact_id, 0), coalesce(bitrix_deal_id, 0) from app.students
		where account_id = $1`, student).Scan(&contact, &main); err != nil || contact == 0 {
		return studentDeal{}
	}
	if wanted != 0 {
		main = wanted
	}
	return m.dealOfContact(ctx, contact, main)
}

// dealOfContact: the contact's deal main, else their newest.
func (m *Module) dealOfContact(ctx context.Context, contact, main int64) studentDeal {
	deals, err := m.contactItems(ctx, m.own(ctx, 2), 2, contact, 0, outsideCC, []string{"id", "title", "assignedById", "categoryId"}, 50)
	if err != nil {
		logWarn(ctx, "crm: a student's consultant not read", err)
		return studentDeal{}
	}
	if len(deals) == 0 {
		return studentDeal{}
	}
	i := slices.IndexFunc(deals, func(d item) bool { return num(d["id"]) == main })
	if i < 0 { // no deal is linked: the newest
		i = 0
		for n := range deals {
			if num(deals[n]["id"]) > num(deals[i]["id"]) {
				i = n
			}
		}
	}
	who, err := m.todoFor(ctx, num(deals[i]["assignedById"]), int(num(deals[i]["categoryId"])))
	if err != nil {
		logWarn(ctx, "crm: a student's consultant not found", err)
	}
	return studentDeal{id: num(deals[i]["id"]), title: str(deals[i]["title"]), who: who}
}

func addActivity(ctx context.Context, tx pgx.Tx, student, kind string, deal studentDeal, data activityData) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	who := deal.who
	if who == nil {
		who = []int64{}
	}
	_, err = tx.Exec(ctx, `insert into app.student_activity (student_id, kind, data, deal_id, staff) values ($1, $2, $3, $4, $5)`,
		student, kind, raw, deal.idOrNil(), who)
	return err
}

// joinActivity adds to the student's last row of this kind when it is recent, else writes a new one. join gives the
// two together; false drops the row (the student undid it).
func joinActivity(ctx context.Context, tx pgx.Tx, student, kind string, deal studentDeal, data activityData, join func(old, now activityData) (activityData, bool)) error {
	var id int64
	var raw []byte
	err := tx.QueryRow(ctx, `select id, data from app.student_activity where student_id = $1 and kind = $2
		and at > now() - make_interval(secs => $3) and deal_id is not distinct from $4 order by at desc limit 1 for update`,
		student, kind, activityJoin.Seconds(), deal.idOrNil()).Scan(&id, &raw)
	if db.IsNoRows(err) {
		return addActivity(ctx, tx, student, kind, deal, data)
	}
	if err != nil {
		return err
	}
	var old activityData
	if err := json.Unmarshal(raw, &old); err != nil {
		return err
	}
	data, keep := join(old, data)
	if !keep {
		_, err := tx.Exec(ctx, `delete from app.student_activity where id = $1`, id)
		return err
	}
	if raw, err = json.Marshal(data); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `update app.student_activity set data = $2, at = now() where id = $1`, id, raw)
	return err
}

/* ───────────── universities ───────────── */

func choiceNames(list []schoolChoice) (all, pending []string) {
	for _, c := range list {
		name := c.School.Name
		if c.ProgramName != nil && strings.TrimSpace(*c.ProgramName) != "" {
			name += " · " + strings.TrimSpace(*c.ProgramName)
		}
		all = append(all, name)
		if c.Status == "pending" {
			pending = append(pending, name)
		}
	}
	return all, pending
}

// choicesChanged records a change of the student's universities, and keeps the consultant's to-do at what still waits
// for them.
func choicesChanged(ctx context.Context, tx pgx.Tx, student string, deal studentDeal, before, after []schoolChoice) error {
	was, _ := choiceNames(before)
	now, _ := choiceNames(after)
	if slices.Equal(was, now) {
		return nil
	}
	if err := joinActivity(ctx, tx, student, actChoices, deal, activityData{Before: was, After: now}, func(old, x activityData) (activityData, bool) {
		x.Before = old.Before
		return x, !slices.Equal(x.Before, x.After)
	}); err != nil {
		return err
	}
	return choicesTodoNow(ctx, tx, student, deal, after, student)
}

// choicesTodoNow: the to-do names the universities that wait for an answer, and is done when none do. deal with
// nobody in it only updates a to-do that is there (staff answered one).
func choicesTodoNow(ctx context.Context, tx pgx.Tx, student string, deal studentDeal, list []schoolChoice, by string) error {
	_, pending := choiceNames(list)
	if len(pending) == 0 {
		return todoDoneBySource(ctx, tx, choicesTodo+student, by)
	}
	return putTodo(ctx, tx, deal, "Сургууль сонголоо, шалгана уу: "+strings.Join(pending, ", "), choicesTodo+student)
}

// choiceDecided saves a consultant's answer to a choice (sql) and updates the to-do with it.
func (m *Module) choiceDecided(ctx context.Context, student, by, sql string, args ...any) ([]schoolChoice, error) {
	var list []schoolChoice
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			return err
		}
		var err error
		if list, err = schoolChoicesOf(ctx, tx, student, false); err != nil {
			return err
		}
		return choicesTodoNow(ctx, tx, student, studentDeal{}, list, by)
	})
	return list, err
}

/* ───────────── papers ───────────── */

// papersTodoNow: one to-do for all the papers that came since it was given and that nobody has accepted. It is done
// when none are left.
func papersTodoNow(ctx context.Context, tx pgx.Tx, student string, deal studentDeal, by string) error {
	rows, err := tx.Query(ctx, `select label from app.student_documents d where student_id = $1 and status = 'uploaded' and deleted_at is null
		and verified_at is null and uploaded_at >= coalesce((select min(created_at) from app.staff_todos where source = $2 and done_at is null), now())
		order by uploaded_at, id`, student, papersTodo+student)
	if err != nil {
		return err
	}
	labels, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	if len(labels) == 0 {
		return todoDoneBySource(ctx, tx, papersTodo+student, by)
	}
	return putTodo(ctx, tx, deal, strconv.Itoa(len(labels))+" шинэ баримт ирлээ, шалгана уу: "+strings.Join(labels, ", "), papersTodo+student)
}

/* ───────────── for the other modules ───────────── */

// PhoneMatch tells whoever is responsible for a CRM contact that someone signed up in the app with its phone or e-mail,
// and must be confirmed as the same person before the app shows them anything (accounts/bitrixlink.go). It returns the
// step to run in the caller's transaction. A contact with no deal has nobody: the app's user list shows it to managers.
func (a *Activity) PhoneMatch(ctx context.Context, student, name string, contact int64) func(tx pgx.Tx) error {
	deal := a.m.dealOfContact(ctx, contact, 0)
	return func(tx pgx.Tx) error {
		return putTodo(ctx, tx, deal, "Аппад «"+name+"» нэрээр бүртгүүлсэн хүний холбоо барих мэдээлэл энэ сурагчийнхтай таарлаа. "+
			"Мөн эсэхийг «Апп» хэсгээс баталгаажуулна уу.", matchTodo+student)
	}
}

// PhoneMatchSettled ticks off that to-do: staff answered.
func PhoneMatchSettled(ctx context.Context, tx pgx.Tx, student, by string) error {
	return todoDoneBySource(ctx, tx, matchTodo+student, by)
}

// Activity is how the modules that crm can't import (they import it) say what a student did.
type Activity struct{ m *Module }

func NewActivity(d *deps.Deps, copy Bitrix) *Activity {
	return &Activity{m: New(d, copy, nil, nil, nil)}
}

// PaperSent reads who hears of a sent paper and returns the step to run in the upload's transaction.
func (a *Activity) PaperSent(ctx context.Context, student, label string) func(pgx.Tx) error {
	deal := a.m.dealOf(ctx, student, 0)
	return func(tx pgx.Tx) error {
		if err := joinActivity(ctx, tx, student, actPapers, deal, activityData{Labels: []string{label}}, joinLabels); err != nil {
			return err
		}
		return papersTodoNow(ctx, tx, student, deal, student)
	}
}

// PaperRemoved: the student took a file back.
func (a *Activity) PaperRemoved(ctx context.Context, tx pgx.Tx, student, label string) error {
	if err := joinActivity(ctx, tx, student, actPaperRemoved, studentDeal{}, activityData{Labels: []string{label}}, joinLabels); err != nil {
		return err
	}
	return papersTodoNow(ctx, tx, student, studentDeal{}, student)
}

func joinLabels(old, now activityData) (activityData, bool) {
	now.Labels = append(old.Labels, now.Labels...)
	return now, true
}

// Meeting: the student booked a meeting (or, cancelled, took it back) with this staff account, who hears of it: the
// meeting is in their calendar, whoever has the deal.
func (a *Activity) Meeting(ctx context.Context, student, staffAccount string, cancelled bool) func(tx pgx.Tx, meeting string, startsAt time.Time) error {
	deal := a.m.dealOf(ctx, student, 0)
	var user int64
	if err := a.m.d.DB.QueryRow(ctx, `select coalesce(s.bitrix_user_id, t.bitrix_user_id, 0) from app.staff_members s
		left join app.crm_bitrix_tokens t on t.account_id = s.account_id where s.account_id = $1`, staffAccount).Scan(&user); err != nil {
		logWarn(ctx, "crm: a meeting's consultant not read", err)
	}
	if user != 0 {
		deal.who = []int64{user}
	}
	return func(tx pgx.Tx, meeting string, startsAt time.Time) error {
		kind, text, source := actMeetingBooked, "Уулзалт захиаллаа: ", meetingTodo+meeting
		if cancelled {
			if err := todoDoneBySource(ctx, tx, source, student); err != nil {
				return err
			}
			kind, text, source = actMeetingCancelled, "Уулзалтаа цуцаллаа: ", source+":cancelled"
		}
		if err := addActivity(ctx, tx, student, kind, deal, activityData{StartsAt: &startsAt}); err != nil {
			return err
		}
		return putTodo(ctx, tx, deal, text+startsAt.In(ulaanbaatar).Format("01/02 15:04")+" (Улаанбаатарын цаг)", source)
	}
}

// PrepareTrainingActivity resolves the student's deal (best-effort) and active surgalt managers
// (falling back to admins if no surgalt manager has a Bitrix user ID) before a DB transaction begins.
// The returned recorder writes the row inside the placement transaction without holding locks during CRM I/O.
func (a *Activity) PrepareTrainingActivity(ctx context.Context, student string) func(pgx.Tx, string, string, *int, *int) error {
	deal := a.m.dealOf(ctx, student, 0)
	queryIDs := func(sql string) []int64 {
		rows, err := a.m.d.DB.Query(ctx, sql)
		if err != nil {
			logWarn(ctx, "crm: training activity recipients not read", err)
			return nil
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			logWarn(ctx, "crm: training activity recipients not scanned", err)
			return nil
		}
		return ids
	}
	recipients := queryIDs(`
		select distinct coalesce(s.bitrix_user_id, t.bitrix_user_id) as id
		from app.staff_members s
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		left join app.crm_bitrix_tokens t on t.account_id = s.account_id
		where s.active
		  and s.dashboard_role = 'manager'
		  and s.teams && array['surgalt']::text[]
		  and coalesce(s.bitrix_user_id, t.bitrix_user_id, 0) > 0`)
	if len(recipients) == 0 {
		recipients = queryIDs(`
			select distinct coalesce(s.bitrix_user_id, t.bitrix_user_id) as id
			from app.staff_members s
			join app.accounts a on a.id = s.account_id and a.deleted_at is null
			left join app.crm_bitrix_tokens t on t.account_id = s.account_id
			where s.active
			  and (s.role = 'admin' or s.dashboard_role = 'admin')
			  and coalesce(s.bitrix_user_id, t.bitrix_user_id, 0) > 0`)
	}
	for _, id := range recipients {
		if id > 0 && !slices.Contains(deal.who, id) {
			deal.who = append(deal.who, id)
		}
	}
	return func(tx pgx.Tx, method, level string, score, maxScore *int) error {
		kind := actPlacementTest
		switch method {
		case "self_beginner":
			kind = actPlacementBeginner
		case "meeting":
			kind = actPlacementMeeting
		case "meeting_cancelled":
			kind = actPlacementMeetingCancelled
		}
		return addActivity(ctx, tx, student, kind, deal, activityData{
			Level:    level,
			Score:    score,
			MaxScore: maxScore,
		})
	}
}

// MeetingSettled ticks off a booking's to-do: its consultant moved or cancelled the meeting, so they know of it.
func (a *Activity) MeetingSettled(ctx context.Context, tx pgx.Tx, meeting, by string) error {
	return todoDoneBySource(ctx, tx, meetingTodo+meeting, by)
}

/* ───────────── the dashboard: /admin/v1/crm/activity ───────────── */

const activityMax = 50

// bellKinds: what the bell lists. It takes the newest bellPerKind of each, so a tab of the bell with rare lines (a signed
// contract) isn't emptied by many papers.
var bellKinds = []string{actChoices, actPapers, actForm, actSigned, actMeetingBooked, actMeetingCancelled, actPlacementTest, actPlacementBeginner,
	actPlacementMeeting, actPlacementMeetingCancelled}

const bellPerKind = 30

type activityRow struct {
	ID          string       `json:"id"` // "a…" an action, "c…" a chat's new messages
	Kind        string       `json:"kind"`
	StudentID   string       `json:"studentId,omitempty"`
	StudentName string       `json:"studentName"`
	DealID      *int64       `json:"dealId"`
	Data        activityData `json:"data"`
	At          time.Time    `json:"at"`
	Unread      bool         `json:"unread"`
}

func scanActivity(row pgx.CollectableRow) (activityRow, error) {
	var x activityRow
	var raw []byte
	if err := row.Scan(&x.ID, &x.Kind, &x.StudentID, &x.StudentName, &x.DealID, &raw, &x.At, &x.Unread); err != nil {
		return x, err
	}
	return x, json.Unmarshal(raw, &x.Data)
}

// activity: GET /admin/v1/crm/activity → what the person's students did (as viewed), newest first, with a line for
// each chat that has new messages for them.
func (m *Module) activity(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := personaFrom(ctx)
	if p.BitrixUserID == nil {
		return httpx.OK(w, []activityRow{})
	}
	rows, err := m.d.DB.Query(ctx, `
		with seen as (select coalesce((select seen_at from app.staff_activity_seen where bitrix_user_id = $1), '-infinity') as at),
		me as (
			select s.account_id from app.staff_members s left join app.crm_bitrix_tokens t on t.account_id = s.account_id
			where s.active and coalesce(s.bitrix_user_id, t.bitrix_user_id) = $1
		), acts as (
			select 'a' || x.id as id, x.kind, x.student_id, x.deal_id, x.data, x.at from unnest($3::text[]) as k(kind)
			cross join lateral (select * from app.student_activity a where a.kind = k.kind and a.staff @> array[$1::bigint]
			                    order by a.at desc limit $2) x
		), chats as (
			select distinct on (c.id) 'c' || c.id as id, 'chat' as kind, c.student_id,
			       coalesce(c.routing_deal_id, s.bitrix_deal_id) as deal_id,
			       jsonb_build_object('body', left(msg.body, 120), 'count', count(*) over (partition by c.id)) as data, msg.created_at as at
			from (select distinct n.account_id, n.data->>'conversationId' as conv from app.notifications n join me on me.account_id = n.account_id
			      where n.source = 'chat') n
			join app.conversations c on c.id::text = n.conv
			join app.students s on s.account_id = c.student_id
			left join app.conversation_reads cr on cr.conversation_id = c.id and cr.account_id = n.account_id
			join app.messages msg on msg.conversation_id = c.id and msg.sender_id = c.student_id and msg.id > coalesce(cr.last_read_id, 0)
			order by c.id, msg.id desc
		)
		select x.id, x.kind, x.student_id::text, trim(concat_ws(' ', s.last_name, s.first_name)), x.deal_id, x.data, x.at, x.at > seen.at
		from (select * from acts union all (select * from chats order by at desc limit $2)) x
		cross join seen join app.students s on s.account_id = x.student_id
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		order by x.at desc`, *p.BitrixUserID, bellPerKind, bellKinds)
	if err != nil {
		return err
	}
	out, err := pgx.CollectRows(rows, scanActivity)
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

// activitySeen: POST /admin/v1/crm/activity/seen {at}: the person opened the bell; at is the newest line they saw.
// Not while viewing as someone else: that person hasn't seen them.
func (m *Module) activitySeen(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		At time.Time `json:"at"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	p := personaFrom(r.Context())
	if p.BitrixUserID != nil && p.ViewAs == nil {
		if _, err := m.d.DB.Exec(r.Context(), `insert into app.staff_activity_seen (bitrix_user_id, seen_at) values ($1, least($2, now()))
			on conflict (bitrix_user_id) do update set seen_at = greatest(app.staff_activity_seen.seen_at, excluded.seen_at)`,
			*p.BitrixUserID, in.At); err != nil {
			return err
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// contactActivity: what the student did, for the history on their card.
func (m *Module) contactActivity(ctx context.Context, contact int64) ([]activityRow, error) {
	if contact == 0 {
		return []activityRow{}, nil
	}
	rows, err := m.d.DB.Query(ctx, `select 'a' || x.id, x.kind, x.student_id::text, trim(concat_ws(' ', s.last_name, s.first_name)), x.deal_id, x.data, x.at, false
		from app.student_activity x join app.students s on s.account_id = x.student_id
		where s.bitrix_contact_id = $1 order by x.at desc limit $2`, contact, activityMax)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanActivity)
}

// ParentTodo: the student's consultant is asked to reach a parent (modules/consent); source is ticked off once one has
// agreed. A student with no deal has nobody to ask: the dashboard's list of those who wait still shows them.
func (a *Activity) ParentTodo(ctx context.Context, student, text, source string) func(pgx.Tx) error {
	deal := a.m.dealOf(ctx, student, 0)
	return func(tx pgx.Tx) error {
		if deal.id == 0 || len(deal.who) == 0 {
			return nil
		}
		return putTodo(ctx, tx, deal, text, source)
	}
}
