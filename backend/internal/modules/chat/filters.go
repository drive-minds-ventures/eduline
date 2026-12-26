package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

/* ───────────── Where each student is, for the staff inbox's filters ───────────── */

// The inbox can be narrowed by the student's stage, their half of the journey (before or after the contract), whether
// they have picked a school, and which one. All of it is read from our copy of the CRM
// (app.crm_application_facets, kept by internal/crmsync), so it costs one query and never asks Bitrix24. What each
// word means is written down in apps/admin/docs/app-backend-api.md, "In-app chat"; keep the two the same.

const (
	phaseDeal = "deal" // before the contract
	phaseSPA  = "spa"  // after it
)

// journeyPipe is one pipeline of a program, in the order students go through them (the teams' scopes in
// apps/admin/shared/teams.ts).
type journeyPipe struct {
	program       string
	et, category  int
	aside         bool // the Korean phone number: it runs next to the journey, so it is "where they are" only when nothing else is open
	statusEntity  string
	stagePosition int
}

var journeyPipes = func() []journeyPipe {
	var out []journeyPipe
	add := func(program string, et int, categories ...int) {
		for _, c := range categories {
			p := journeyPipe{program: program, et: et, category: c, statusEntity: fmt.Sprintf("DYNAMIC_%d_STAGE_%d", et, c)}
			if et == dealType {
				p.statusEntity = fmt.Sprintf("DEAL_STAGE_%d", c)
			}
			p.aside = et == bitrix.SPALanguage && c == 47 || et == bitrix.SPADegreeMN && c == 37
			p.stagePosition = len(out) * 1000
			out = append(out, p)
		}
	}
	add("academy", dealType, bitrix.PipelineCourse)
	add("academy", bitrix.SPACourse, 15, 29, 49, 51, 53, 55)
	add("language", dealType, bitrix.PipelineLanguage)
	add("language", bitrix.SPALanguage, 19, 21, 41, 43, 47)
	add("higher", dealType, bitrix.PipelineDegreeMN, bitrix.PipelineDegreeKR)
	add("higher", bitrix.SPADegreeMN, 25, 31, 37)
	add("higher", bitrix.SPADegreeKR, 33, 27, 35)
	return out
}()

const dealType = 2

// inboxFilter is what the person asked the inbox for.
type inboxFilter struct {
	student, search string
	unread          bool
	program         string
	stages          []string
	phase, picked   string
	school          string
}

// journey: the filter needs the copy of the CRM.
func (f inboxFilter) journey() bool {
	return len(f.stages) > 0 || f.phase != "" || f.picked != "" || f.school != ""
}

func inboxFilterFrom(q url.Values) (inboxFilter, error) {
	f := inboxFilter{student: q.Get("studentId"), search: strings.TrimSpace(q.Get("q")), unread: q.Get("unread") == "1",
		program: q.Get("program"), phase: q.Get("phase"), picked: q.Get("picked"), school: q.Get("school")}
	if f.student != "" {
		if _, err := uuid.Parse(f.student); err != nil {
			return f, httpx.ErrNotFound
		}
	}
	for _, s := range q["stage"] {
		if s != "" && !slices.Contains(f.stages, s) {
			f.stages = append(f.stages, s)
		}
	}
	switch {
	case f.program != "" && !validProgram(f.program):
		return f, httpx.BadRequest("program must be academy, language or higher")
	case f.phase != "" && f.phase != phaseDeal && f.phase != phaseSPA:
		return f, httpx.BadRequest("phase must be deal or spa")
	case f.picked != "" && f.picked != "yes" && f.picked != "no":
		return f, httpx.BadRequest("picked must be yes or no")
	case len(f.stages) > 200:
		return f, httpx.BadRequest("too many stages")
	}
	return f, nil
}

// A page ends at a place in the list (last message time, id), not at a conversation: that chat may get a message, or be
// read, before the next page is asked for. A bare conversation id, the older form, still works.
func inboxCursor(at *time.Time, id string) string {
	if at == nil {
		return "-_" + id
	}
	return strconv.FormatInt(at.UnixMicro(), 10) + "_" + id
}

type inboxPlace struct {
	id    string // "" = the first page
	known bool   // at is the place's time (nil: no messages yet); otherwise it is read from the conversation
	at    *time.Time
}

func parseInboxCursor(s string) (inboxPlace, error) {
	bad := httpx.BadRequest("invalid cursor")
	if s == "" {
		return inboxPlace{}, nil
	}
	when, id, placed := strings.Cut(s, "_")
	if !placed {
		id = s
	}
	if _, err := uuid.Parse(id); err != nil {
		return inboxPlace{}, bad
	}
	p := inboxPlace{id: id, known: placed}
	if placed && when != "-" {
		n, err := strconv.ParseInt(when, 10, 64)
		if err != nil {
			return inboxPlace{}, bad
		}
		t := time.UnixMicro(n)
		p.at = &t
	}
	return p, nil
}

/* ── the stages ── */

type journeyStage struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Phase   string `json:"phase"`
	Program string `json:"program"`
	Count   int    `json:"count"` // chats of students who are there now
	open    bool
	won     bool // the last stage of a deal: contract signed and fee paid
	rank    int  // how far along the journey: the furthest record is where the student is
}

// statusRow is a stage as crm.status.list returns it (app.crm_reference).
type statusRow struct {
	ID        string          `json:"STATUS_ID"`
	Name      string          `json:"NAME"`
	Sort      json.RawMessage `json:"SORT"` // "10" or 10
	Semantics *string         `json:"SEMANTICS"`
}

func (s statusRow) order() int {
	n, _ := strconv.Atoi(strings.Trim(string(s.Sort), `"`))
	return n
}

// journeyStages are the stages of every program in order, under Bitrix24's names as the dashboard shows them.
// ready is false when our copy of the CRM is off or not filled yet: the inbox then lists without these filters.
func (m *Module) journeyStages(ctx context.Context) (stages []journeyStage, ready bool, err error) {
	if m.crm == nil {
		return nil, false, nil
	}
	pipes, keys := make([][2]int, 0, len(journeyPipes)), make([]string, 0, len(journeyPipes))
	for _, p := range journeyPipes {
		pipes, keys = append(pipes, [2]int{p.et, p.category}), append(keys, "stages:"+p.statusEntity)
	}
	if !m.crm.Copied(ctx, pipes) {
		return nil, false, nil
	}
	rows, err := m.d.DB.Query(ctx, `select key, data from app.crm_reference where key = any($1)`, keys)
	if err != nil {
		return nil, false, err
	}
	lists := map[string][]byte{}
	var key string
	var data []byte
	if _, err := pgx.ForEachRow(rows, []any{&key, &data}, func() error { lists[key] = slices.Clone(data); return nil }); err != nil {
		return nil, false, err
	}
	for _, p := range journeyPipes {
		var list []statusRow
		if raw := lists["stages:"+p.statusEntity]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &list); err != nil {
				return nil, false, fmt.Errorf("chat: stages of %s: %w", p.statusEntity, err)
			}
		}
		slices.SortStableFunc(list, func(a, b statusRow) int { return a.order() - b.order() })
		phase := phaseSPA
		if p.et == dealType {
			phase = phaseDeal
		}
		for i, s := range list {
			st := journeyStage{ID: s.ID, Name: s.Name, Phase: phase, Program: p.program, rank: p.stagePosition + i,
				open: s.Semantics == nil || *s.Semantics != "S" && *s.Semantics != "F"}
			if p.et == dealType && !st.open && *s.Semantics == "S" {
				st.won, st.Phase = true, phaseSPA
			}
			if p.aside {
				st.rank = i - 1000
			}
			stages = append(stages, st)
		}
	}
	return stages, len(stages) > 0, nil // none: the reference data hasn't been read yet
}

/* ── the queries ── */

// sqlArgs numbers a query's arguments as they are added.
type sqlArgs []any

func (a *sqlArgs) add(v any) string {
	*a = append(*a, v)
	return "$" + strconv.Itoa(len(*a))
}

// visibleChats is the select of the student chats this person may see: admins all of them, everyone else the ones whose
// deal is theirs now. KT chats are the KT section's (kt/chat.go) and never here.
func (m *Module) visibleChats(ctx context.Context, p auth.Principal, args *sqlArgs) (string, error) {
	const from = `
		select c.id, c.student_id, trim(concat_ws(' ', s.last_name, s.first_name)) as student_name, c.program,
		       s.bitrix_contact_id as contact_id, c.consultant_id, c.last_message_at, d.id as deal_id
		from app.conversations c join app.students s on s.account_id = c.student_id
		join app.accounts student on student.id = s.account_id and student.deleted_at is null
		cross join lateral (select `
	sql := from + convDeal("c", "s") + ` as id) d where c.program <> '` + KTProgram + `'`
	if p.StaffRole == auth.RoleAdmin {
		return sql, nil
	}
	me := args.add(p.AccountID)
	if !m.d.Bitrix.Configured() {
		return sql + ` and c.consultant_id = ` + me, nil
	}
	deals, contacts, err := m.assignedDeals(ctx, p.AccountID)
	if err != nil {
		return "", err
	}
	return sql + ` and case when d.id is null then c.consultant_id = ` + me + ` and s.bitrix_contact_id is null
		else (d.id, s.bitrix_contact_id) in (select * from unnest(` + args.add(deals) + `::bigint[], ` + args.add(contacts) + `::bigint[])) end`, nil
}

// journeySQL is the CTEs that say where the student of each chat in `of` is:
//
//   - recs: their records in the chat's program: the chat's deal, and the applications made from it after the contract;
//   - half: whether they are after the contract. An open deal is before it; a won one, or having an application, is after;
//   - cur: where they are now. The deal while there is no application or it is open again; otherwise every open
//     application (one per university), or the furthest one when none is open. n = 1 is the one shown on the chat;
//   - picks: the universities. After the contract the applications'; before it, or when they have none, the deal's
//     school fields and what the student chose in the app and wasn't declined.
func journeySQL(of string, stages []journeyStage, args *sqlArgs) string {
	ids, open, won, rank := make([]string, len(stages)), make([]bool, len(stages)), make([]bool, len(stages)), make([]int, len(stages))
	for i, s := range stages {
		ids[i], open[i], won[i], rank[i] = s.ID, s.open, s.won, s.rank
	}
	const f = `, f.record_id, f.stage_id, f.school_keys, f.school_names, coalesce(st.open, true) as open, coalesce(st.won, false) as won, coalesce(st.rank, 0) as rank, f.source_updated_at as at`
	return `
	st as (select * from unnest(` + args.add(ids) + `::text[], ` + args.add(open) + `::bool[], ` + args.add(won) + `::bool[], ` + args.add(rank) + `::int[]) as t(id, open, won, rank)),
	recs as materialized (
		select v.id as conv, true as deal` + f + `
		from ` + of + ` v join app.crm_application_facets f on f.entity_type_id = 2 and f.record_id = v.deal_id and (f.contact_id = v.contact_id) is true
		left join st on st.id = f.stage_id
		union all
		select v.id, false` + f + `
		from ` + of + ` v join app.crm_application_facets f on f.contact_id = v.contact_id and f.entity_type_id <> 2
			and (v.program = '' or v.program = case f.entity_type_id when ` + strconv.Itoa(bitrix.SPACourse) + ` then 'academy' when ` + strconv.Itoa(bitrix.SPALanguage) + ` then 'language' else 'higher' end)
			and (f.parent_deal_id is null or v.deal_id is null or f.parent_deal_id = v.deal_id)
		left join st on st.id = f.stage_id
	),
	half as materialized (
		select conv, bool_or(not deal or won) and not bool_or(deal and open) as after, bool_or(not deal) as applied,
		       bool_or(not deal and school_keys <> '{}') as named
		from recs group by conv
	),
	cur as materialized (
		select * from (
			select r.*, h.after, row_number() over (partition by r.conv order by r.open desc, r.rank desc, r.at desc, r.record_id desc) as n
			from recs r join half h on h.conv = r.conv and r.deal = not (h.after and h.applied)
		) x where n = 1 or open
	),
	picks as materialized (
		select conv, key, min(name) as name, min(place) as place from (
			select r.conv, k.key, k.name, k.place
			from recs r join half h on h.conv = r.conv and r.deal = not (h.after and h.named)
			cross join lateral unnest(r.school_keys, r.school_names) with ordinality as k(key, name, place)
			union all
			select v.id, s.slug, s.name, 100 + c.rank
			from ` + of + ` v join app.student_school_choices c on c.student_id = v.student_id and c.status <> 'declined'
			join app.schools s on s.id = c.school_id
			where v.program in ('higher', '') and not exists (select 1 from half h where h.conv = v.id and h.after and h.named)
			union all
			select v.id, s.slug, s.name, 200
			from ` + of + ` v join app.student_language_schools c on c.student_id = v.student_id
			join app.schools s on s.id = c.school_id
			where v.program in ('language', '') and not exists (select 1 from half h where h.conv = v.id and h.after and h.named)
		) x where key <> '' group by conv, key
	)`
}

// journeyWhere is the filter over journeySQL's CTEs, for a chat aliased v. "is true" keeps Postgres to one hashed set per
// condition: it can't tell how many rows a CTE has, and otherwise scans it again for every chat.
func journeyWhere(f inboxFilter, args *sqlArgs) string {
	var where strings.Builder
	switch f.phase {
	case phaseDeal:
		where.WriteString(` and v.id not in (select conv from half where after)`)
	case phaseSPA:
		where.WriteString(` and (v.id in (select conv from half where after)) is true`)
	}
	switch f.picked {
	case "yes":
		where.WriteString(` and v.program <> 'academy' and (v.id in (select conv from picks)) is true`)
	case "no":
		where.WriteString(` and v.program <> 'academy' and v.id not in (select conv from picks)`)
	}
	school := ""
	if f.school != "" {
		school = args.add(f.school)
		where.WriteString(` and (v.id in (select conv from picks where key = ` + school + `)) is true`)
	}
	if len(f.stages) > 0 {
		where.WriteString(` and (v.id in (select conv from cur where stage_id = any(` + args.add(f.stages) + `::text[])`)
		if school != "" { // "Soongsil, at the interview": the same application, not another one of theirs
			where.WriteString(` and (deal or ` + school + ` = any(school_keys))`)
		}
		where.WriteString(`)) is true`)
	}
	return where.String()
}

type chatContext struct {
	Phase      string  `json:"phase"`
	StageID    string  `json:"stageId"`
	StageName  string  `json:"stageName"`
	SchoolID   *string `json:"schoolId"`
	SchoolName *string `json:"schoolName"`
	Picked     *bool   `json:"picked"` // null: the academy has no school to pick
	DealID     *int64  `json:"dealId"`
}

// inbox is one page of the person's chats, newest message first. It is one query: the filters run before the page is
// cut, and the last message, unread count and context are read only for the chats on it.
func (m *Module) inbox(ctx context.Context, p auth.Principal, f inboxFilter, after inboxPlace, limit int) (items []staffConversation, filtered bool, err error) {
	stages, ready, err := m.journeyStages(ctx)
	if err != nil {
		return nil, false, err
	}
	args := sqlArgs{}
	visible, err := m.visibleChats(ctx, p, &args)
	if err != nil {
		return nil, false, err
	}
	me := args.add(p.AccountID)
	with := `visible as (` + visible
	if f.student != "" {
		with += ` and c.student_id = ` + args.add(f.student)
	}
	if f.program != "" {
		with += ` and c.program = ` + args.add(f.program)
	}
	with += `)`
	where := ` where true`
	if ready && f.journey() {
		with += `, ` + journeySQL("visible", stages, &args)
		where += journeyWhere(f, &args)
	}
	const lastRead = `coalesce((select r.last_read_id from app.conversation_reads r where r.conversation_id = v.id and r.account_id = `
	if f.unread {
		where += ` and exists (select 1 from app.messages x where x.conversation_id = v.id and x.sender_id = v.student_id and x.id > ` + lastRead + me + `), 0))`
	}
	if f.search != "" {
		q := args.add(f.search)
		where += ` and (strpos(lower(v.student_name), lower(` + q + `)) > 0 or strpos(lower(coalesce((select x.body from app.messages x
			where x.conversation_id = v.id order by x.id desc limit 1), '')), lower(` + q + `)) > 0)`
	}
	if after.id != "" {
		id := args.add(after.id)
		at := `(select k.last_message_at from app.conversations k where k.id = ` + id + `::uuid)`
		if after.known {
			at = args.add(after.at) + `::timestamptz`
		}
		where += ` and (coalesce(v.last_message_at, '-infinity'::timestamptz), v.id) < (coalesce(` + at + `, '-infinity'::timestamptz), ` + id + `::uuid)`
	}
	// The page first, then where the students on it are: the filter's CTEs hold everybody.
	page := `with page as materialized (with ` + with + ` select v.* from visible v` + where + ` order by v.last_message_at desc nulls last, v.id desc limit ` + args.add(limit) + `)`
	cols, joins := `false, '', null::text, null::text, false`, ``
	if ready {
		page += `, ` + journeySQL("page", stages, &args)
		cols = `coalesce(cur.after, false), coalesce(cur.stage_id, ''), coalesce(nullif(cur.school_keys[1], ''), pick.key), coalesce(nullif(cur.school_names[1], ''), pick.name), pick.key is not null`
		joins = ` left join cur on cur.conv = v.id and cur.n = 1
			left join lateral (select key, name from picks where conv = v.id order by place, key limit 1) pick on true`
	}
	rows, err := m.d.DB.Query(ctx, page+`
		select v.id, v.student_id, v.student_name, v.program, v.contact_id, v.consultant_id, v.last_message_at, v.deal_id,
		       (select x.body from app.messages x where x.conversation_id = v.id order by x.id desc limit 1),
		       (select count(*) from app.messages x where x.conversation_id = v.id and x.sender_id = v.student_id and x.id > `+lastRead+me+`), 0)),
		       `+cols+`
		from page v`+joins+` order by v.last_message_at desc nulls last, v.id desc`, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	names := map[string]string{}
	for _, s := range stages {
		names[s.ID] = s.Name
	}
	items = []staffConversation{}
	for rows.Next() {
		var c staffConversation
		var x chatContext
		var after, picked bool
		if err := rows.Scan(&c.ID, &c.StudentID, &c.StudentName, &c.Program, &c.BitrixContactID, &c.ConsultantID, &c.LastMessageAt, &x.DealID,
			&c.LastMessage, &c.Unread, &after, &x.StageID, &x.SchoolID, &x.SchoolName, &picked); err != nil {
			return nil, false, err
		}
		if ready {
			x.Phase, x.StageName = phaseDeal, x.StageID
			if after {
				x.Phase = phaseSPA
			}
			if n := names[x.StageID]; n != "" {
				x.StageName = n
			}
			if c.Program != "academy" {
				x.Picked = &picked
			}
			c.Context = &x
		}
		items = append(items, c)
	}
	return items, ready, rows.Err()
}

type countedName struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type chatFilters struct {
	// Available is false while our copy of the CRM is off or not filled yet: stages, schools and picked are then empty
	// and the inbox ignores those filters.
	Available bool           `json:"available"`
	Total     int            `json:"total"`
	Unread    int            `json:"unread"` // chats with something unread
	Phases    map[string]int `json:"phases"`
	Stages    []journeyStage `json:"stages"`
	Schools   []countedName  `json:"schools"`
	Picked    map[string]int `json:"picked"`
	Programs  []countedName  `json:"programs"`
}

// staffChatFilters: GET /admin/v1/chat/filters → what the person can narrow their inbox by, each with the number of
// their chats it leaves. Only chats they may see are counted.
func (m *Module) staffChatFilters(w http.ResponseWriter, r *http.Request) error {
	p, err := m.staffActor(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	stages, ready, err := m.journeyStages(ctx)
	if err != nil {
		return err
	}
	args := sqlArgs{}
	visible, err := m.visibleChats(ctx, p, &args)
	if err != nil {
		return err
	}
	me := args.add(p.AccountID)
	sql := `with visible as materialized (` + visible + `)`
	if ready {
		sql += `, ` + journeySQL("visible", stages, &args)
	}
	sql += `
		select 'total', '', '', count(*) from visible
		union all select 'unread', '', '', count(*) from visible v where exists (select 1 from app.messages x
			where x.conversation_id = v.id and x.sender_id = v.student_id
			  and x.id > coalesce((select r.last_read_id from app.conversation_reads r where r.conversation_id = v.id and r.account_id = ` + me + `), 0))
		union all (select 'program', v.program, coalesce(g.name, v.program), count(*) from visible v left join app.groups g on g.id = v.program
			where v.program <> '' group by v.program, g.name, g.sort order by g.sort)`
	if ready {
		sql += `
		union all select 'spa', '', '', count(*) from half where after
		union all select 'stage', stage_id, '', count(distinct conv) from cur group by stage_id
		union all select 'pickable', '', '', count(*) from visible where program <> 'academy'
		union all select 'picked', '', '', count(distinct p.conv) from picks p join visible v on v.id = p.conv and v.program <> 'academy'
		union all (select 'school', p.key, coalesce(s.name, min(p.name)), count(*) from picks p left join app.schools s on s.slug = p.key
			group by p.key, s.name order by 4 desc, 3)`
	}
	rows, err := m.d.DB.Query(ctx, sql, args...)
	if err != nil {
		return err
	}
	out := chatFilters{Available: ready, Phases: map[string]int{phaseDeal: 0, phaseSPA: 0}, Picked: map[string]int{"yes": 0, "no": 0},
		Stages: []journeyStage{}, Schools: []countedName{}, Programs: []countedName{}}
	var kind, id, name string
	var n, pickable int
	at := map[string]int{}
	if _, err := pgx.ForEachRow(rows, []any{&kind, &id, &name, &n}, func() error {
		switch kind {
		case "total":
			out.Total = n
		case "unread":
			out.Unread = n
		case "program":
			out.Programs = append(out.Programs, countedName{id, name, n})
		case "spa":
			out.Phases[phaseSPA] = n
		case "stage":
			at[id] = n
		case "pickable":
			pickable = n
		case "picked":
			out.Picked["yes"] = n
		case "school":
			out.Schools = append(out.Schools, countedName{id, name, n})
		}
		return nil
	}); err != nil {
		return err
	}
	if ready {
		out.Phases[phaseDeal], out.Picked["no"] = out.Total-out.Phases[phaseSPA], pickable-out.Picked["yes"]
		// Only stages someone is at: a hundred empty ones would hide them.
		for _, s := range stages {
			if s.Count = at[s.ID]; s.Count > 0 {
				out.Stages = append(out.Stages, s)
			}
		}
	}
	return httpx.OK(w, out)
}

func (m *Module) staffConversations(w http.ResponseWriter, r *http.Request) error {
	p, err := m.staffActor(r)
	if err != nil {
		return err
	}
	f, err := inboxFilterFrom(r.URL.Query())
	if err != nil {
		return err
	}
	after, err := parseInboxCursor(r.URL.Query().Get("cursor"))
	if err != nil {
		return err
	}
	limit := httpx.PageFrom(r).Limit
	items, available, err := m.inbox(r.Context(), p, f, after, limit+1)
	if err != nil {
		return err
	}
	var next *string
	if len(items) > limit {
		items = items[:limit]
		c := inboxCursor(items[limit-1].LastMessageAt, items[limit-1].ID)
		next = &c
	}
	return httpx.OK(w, map[string]any{"items": items, "nextCursor": next, "filtersAvailable": available})
}
