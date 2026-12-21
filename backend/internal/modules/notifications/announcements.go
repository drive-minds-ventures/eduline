package notifications

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

/* ───────────── Announcements: staff → students ───────────── */

// Limits match the dashboard's composer (apps/admin/web/screens/MobileApp.tsx).
const (
	announcementTitleMax    = 120
	announcementBodyMax     = 1000
	announcementStudentsMax = 500 // picked by name; more than that is a group
)

// routeRE is a screen of the student app ("/journey", "/partners/kt"). The app opens its inbox for a route it
// doesn't know, so a new dashboard option can't strand anyone.
var routeRE = regexp.MustCompile(`^/[a-z0-9][a-z0-9/_-]{0,79}$`)

type announcement struct {
	ID         string         `json:"id"`
	Title      string         `json:"title"`
	Body       string         `json:"body"`
	GroupIDs   []string       `json:"groupIds"`
	StudentIDs []string       `json:"studentIds"`
	Students   []studentRef   `json:"students"` // the picked students' names, for the dashboard's list
	Data       map[string]any `json:"data"`
	// KTPlanIDs: set on a KT plan offer (sent from the KT workspace): every student with a KT number when empty,
	// else those on these plans. Null on every other announcement.
	KTPlanIDs  []string  `json:"ktPlanIds"`
	Recipients int       `json:"recipients"`
	Read       int       `json:"read"`
	SentBy     *string   `json:"sentBy"` // display name, else email
	CreatedAt  time.Time `json:"createdAt"`
}

type studentRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// studentsOf names an announcement's picked students (empty for a group or everyone).
const studentsOf = `coalesce((select jsonb_agg(jsonb_build_object('id', s.account_id,
	'name', trim(concat_ws(' ', s.last_name, s.first_name))) order by s.last_name, s.first_name)
	from app.students s where s.account_id = any(a.student_ids)), '[]')`

// sendAnnouncement puts one row in the inbox of every recipient and queues one push per row, all in one
// transaction: either everyone gets it or nobody does. Recipients are the students picked by name (studentIds),
// else every student of the chosen groups, else every student; not both lists.
// Students only: guardians and staff are not recipients.
func (m *Module) sendAnnouncement(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var in struct {
		Title      string   `json:"title"`
		Body       string   `json:"body"`
		GroupIDs   []string `json:"groupIds"`
		StudentIDs []string `json:"studentIds"`
		Route      string   `json:"route"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Title, in.Body, in.Route = strings.TrimSpace(in.Title), strings.TrimSpace(in.Body), strings.TrimSpace(in.Route)
	if in.Title == "" || utf8.RuneCountInString(in.Title) > announcementTitleMax {
		return httpx.BadRequest("title: 1–120 characters")
	}
	if in.Body == "" || utf8.RuneCountInString(in.Body) > announcementBodyMax {
		return httpx.BadRequest("body: 1–1000 characters")
	}
	if in.Route != "" && !routeRE.MatchString(in.Route) {
		return httpx.BadRequest("route: a screen of the app, like /journey")
	}
	groups := []string{}
	for _, g := range in.GroupIDs {
		if g = strings.TrimSpace(g); g != "" && !slices.Contains(groups, g) {
			groups = append(groups, g)
		}
	}
	if len(groups) > 0 {
		var known int
		if err := m.d.DB.QueryRow(r.Context(), `select count(*) from app.groups where id = any($1)`, groups).Scan(&known); err != nil {
			return err
		}
		if known != len(groups) {
			return httpx.BadRequest("groupIds: unknown group")
		}
	}
	students := []string{}
	for _, id := range in.StudentIDs {
		id = strings.TrimSpace(id)
		if err := uuid.Validate(id); err != nil {
			return httpx.BadRequest("studentIds: unknown student")
		}
		if !slices.Contains(students, id) {
			students = append(students, id)
		}
	}
	if len(students) > 0 && len(groups) > 0 {
		return httpx.BadRequest("send to groups or to students, not both")
	}
	if len(students) > announcementStudentsMax {
		return httpx.BadRequest("studentIds: at most 500; pick a group instead")
	}
	if len(students) > 0 {
		var known int
		if err := m.d.DB.QueryRow(r.Context(), `
			select count(*) from app.students s join app.accounts a on a.id = s.account_id
			where s.account_id = any($1::uuid[]) and a.kind = 'student' and a.deleted_at is null`, students).Scan(&known); err != nil {
			return err
		}
		if known != len(students) {
			return httpx.BadRequest("studentIds: unknown student")
		}
	}
	data := map[string]any{}
	if in.Route != "" {
		data["route"] = in.Route
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck // no-op after commit

	a := announcement{Title: in.Title, Body: in.Body, GroupIDs: groups, StudentIDs: students, Data: data}
	if err := tx.QueryRow(r.Context(), `
		insert into app.announcements as a (title, body, group_ids, student_ids, data, sent_by) values ($1, $2, $3, $4::uuid[], $5, $6)
		returning a.id, a.created_at, `+studentsOf, a.Title, a.Body, groups, students, data, p.AccountID).Scan(&a.ID, &a.CreatedAt, &a.Students); err != nil {
		return err
	}
	// The push opens the chosen screen; with none, the inbox. announcementId lets the app mark it read.
	rowData := map[string]any{"announcementId": a.ID}
	if in.Route != "" {
		rowData["route"] = in.Route
	}
	if len(groups) == 1 {
		rowData["group"] = groups[0]
	}
	tag, err := tx.Exec(r.Context(), `
		with n as (
			insert into app.notifications (account_id, source, title, body, data, announcement_id)
			select s.account_id, 'admin', $1, $2, $3, $4
			from app.students s join app.accounts a on a.id = s.account_id
			where a.kind = 'student' and a.deleted_at is null
			  and (cardinality($5::text[]) = 0 or exists (
			        select 1 from app.student_programs sp
			        where sp.student_id = s.account_id and sp.status = 'active' and sp.group_id = any($5)))
			  and (cardinality($7::uuid[]) = 0 or s.account_id = any($7))
			returning id
		)
		insert into app.jobs (kind, payload) select $6, jsonb_build_object('notificationId', id) from n`,
		a.Title, a.Body, rowData, a.ID, groups, jobs.KindPushSend, students)
	if err != nil {
		return err
	}
	a.Recipients = int(tag.RowsAffected())
	if _, err := tx.Exec(r.Context(), `update app.announcements set recipients = $2 where id = $1`, a.ID, a.Recipients); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	if err := m.d.DB.QueryRow(r.Context(), `
		select coalesce(nullif(s.display_name, ''), a.email) from app.accounts a
		left join app.staff_members s on s.account_id = a.id where a.id = $1`, p.AccountID).Scan(&a.SentBy); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, a)
}

// listAnnouncements: newest first, with how many recipients have opened each one. Cursor: the last item's id.
func (m *Module) listAnnouncements(w http.ResponseWriter, r *http.Request) error {
	page := httpx.PageFrom(r)
	rows, err := m.d.DB.Query(r.Context(), `
		select a.id, a.title, a.body, a.group_ids, a.student_ids::text[], `+studentsOf+`, a.data, a.kt_plan_ids::text[], a.recipients,
		       (select count(*) from app.notifications n where n.announcement_id = a.id and n.read_at is not null),
		       coalesce(nullif(s.display_name, ''), acc.email), a.created_at
		from app.announcements a
		left join app.staff_members s on s.account_id = a.sent_by
		left join app.accounts acc on acc.id = a.sent_by
		where $1 = '' or (a.created_at, a.id) < (select created_at, id from app.announcements where id::text = $1)
		order by a.created_at desc, a.id desc limit $2`, page.Cursor, page.Limit)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []announcement{}
	for rows.Next() {
		var a announcement
		if err := rows.Scan(&a.ID, &a.Title, &a.Body, &a.GroupIDs, &a.StudentIDs, &a.Students, &a.Data, &a.KTPlanIDs, &a.Recipients, &a.Read, &a.SentBy, &a.CreatedAt); err != nil {
			return err
		}
		items = append(items, a)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	next := ""
	if len(items) == page.Limit {
		next = items[len(items)-1].ID
	}
	return httpx.OK(w, map[string]any{"items": items, "nextCursor": next})
}
