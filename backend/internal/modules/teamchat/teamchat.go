// Package teamchat is the staff's own chat in the dashboard (/admin/v1/team-chat): groups staff make and name, a chat
// per team, and one-to-one chats, with files.
//
// It has nothing in common with the student chat (modules/chat): its own tables, its own files and its own socket, and
// no route under /v1. Who is in a chat is one definition, the view app.team_chat_people. Only the people in a chat can
// read it, admins included: an admin who isn't in a group doesn't see it.
//
// What may be done:
//   - any member writes, sends files, adds people and renames a group; a person changes or deletes only their own messages
//   - taking someone else out and closing the group are for its owner, and for managers and admins who are in it
//   - a team's chat follows the staff list, so nobody is added to it or taken out here
//   - viewers (auth.RoleViewer) read the chats they are in, as everywhere in the dashboard
package teamchat

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const (
	titleMax  = 80
	peopleMax = 300
)

type Module struct {
	d   *deps.Deps
	hub *hub
}

func New(d *deps.Deps) *Module { return &Module{d: d, hub: newHub()} }

func (m *Module) Routes(chi.Router) {}

func (m *Module) AdminRoutes(r chi.Router) {
	r.Get("/team-chat/chats", httpx.H(m.listChats))
	r.Get("/team-chat/people", httpx.H(m.listPeople))
	r.Get("/team-chat/chats/{id}/messages", httpx.H(m.listMessages))
	r.Get("/team-chat/chats/{id}/files/{fileID}", httpx.H(m.openFile))
	r.Get("/team-chat/ws", m.socket)
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireStaff(auth.RoleConsultant, auth.RoleEditor))
		r.Post("/team-chat/chats", httpx.H(m.createChat))
		r.Patch("/team-chat/chats/{id}", httpx.H(m.renameChat))
		r.Delete("/team-chat/chats/{id}", httpx.H(m.closeChat))
		r.Put("/team-chat/chats/{id}/prefs", httpx.H(m.putPrefs))
		r.Post("/team-chat/chats/{id}/people", httpx.H(m.addPeople))
		r.Delete("/team-chat/chats/{id}/people/{accountID}", httpx.H(m.removePerson))
		r.Post("/team-chat/chats/{id}/messages", httpx.H(m.sendMessage))
		r.Post("/team-chat/chats/{id}/files", httpx.H(m.sendFile))
		r.Patch("/team-chat/chats/{id}/messages/{messageID}", httpx.H(m.editMessage))
		r.Delete("/team-chat/chats/{id}/messages/{messageID}", httpx.H(m.deleteMessage))
	})
}

/* ───────────── Chats ───────────── */

// Chat is a chat as one of its people sees it.
type Chat struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`  // group, team, direct
	Title string `json:"title"` // a group's name, or the other person's in a direct chat; empty for a team chat
	Team  string `json:"team"`  // a team chat's team id (apps/admin/shared/teams.ts)
	// People counts who is in it now, the caller included.
	People        int        `json:"people"`
	OwnerID       *string    `json:"ownerId"`
	CanManage     bool       `json:"canManage"` // take people out, close the group
	Muted         bool       `json:"muted"`
	Pinned        bool       `json:"pinned"`
	Unread        int        `json:"unread"`
	LastMessageAt *time.Time `json:"lastMessageAt"`
	LastMessage   *Preview   `json:"lastMessage"`
}

// Preview is a message in short: a chat's last one, or the one a reply answers.
type Preview struct {
	ID         int64  `json:"id"`
	SenderID   string `json:"senderId"`
	SenderName string `json:"senderName"`
	Body       string `json:"body"` // at most 120 characters
	FileName   string `json:"fileName"`
	Deleted    bool   `json:"deleted"`
	Event      *Event `json:"event"`
}

// nameOf is how a staff account is shown, given the alias of its left-joined app.staff_members and app.accounts rows.
func nameOf(s, a string) string {
	return `coalesce(nullif(trim(` + s + `.display_name), ''), split_part(` + a + `.email, '@', 1), '')`
}

// chatSelect lists the chats $1 is in. Unread leaves out their own messages and the chat's own lines, except the one
// that brought them in. A person who joined a team sees its older messages, but not as unread.
var chatSelect = `
	select c.id::text, c.kind,
	       case c.kind when 'group' then c.title when 'direct' then coalesce((
	           select ` + nameOf("os", "oa") + ` from app.team_chat_members o
	           join app.accounts oa on oa.id = o.account_id left join app.staff_members os on os.account_id = o.account_id
	           where o.chat_id = c.id and o.account_id <> $1), '') else '' end,
	       coalesce(c.team, ''),
	       (select count(*) from app.team_chat_people n where n.chat_id = c.id) as people,
	       c.owner_id::text,
	       c.kind = 'group' and (c.owner_id = $1 or me.role = 'admin' or me.dashboard_role in ('manager', 'admin')),
	       coalesce(f.muted, false), coalesce(f.pinned, false) as pinned,
	       (select count(*) from app.team_chat_messages x where x.chat_id = c.id and x.id > coalesce(f.last_read_id, 0)
	           and x.sender_id is distinct from $1 and x.deleted_at is null and x.created_at >= me.created_at
	           and (x.event is null or x.event->'ids' @> to_jsonb($1::text))),
	       c.last_message_at,
	       l.id, l.sender_id::text, ` + nameOf("ls", "la") + `, left(l.body, 120), l.file->>'name', l.deleted_at is not null, l.event
	from app.team_chat_people p
	join app.team_chats c on c.id = p.chat_id
	join app.staff_members me on me.account_id = p.account_id
	left join app.team_chat_prefs f on f.chat_id = c.id and f.account_id = p.account_id
	left join lateral (select * from app.team_chat_messages x where x.chat_id = c.id order by x.id desc limit 1) l on true
	left join app.staff_members ls on ls.account_id = l.sender_id
	left join app.accounts la on la.id = l.sender_id
	where p.account_id = $1`

func scanChat(row pgx.CollectableRow) (Chat, error) {
	var c Chat
	var id *int64
	var sender, file *string
	var name string
	var body *string
	var deleted bool
	var event *Event
	err := row.Scan(&c.ID, &c.Kind, &c.Title, &c.Team, &c.People, &c.OwnerID, &c.CanManage, &c.Muted, &c.Pinned, &c.Unread,
		&c.LastMessageAt, &id, &sender, &name, &body, &file, &deleted, &event)
	if err == nil && id != nil {
		c.LastMessage = &Preview{ID: *id, SenderID: str(sender), SenderName: name, Body: str(body), FileName: str(file), Deleted: deleted, Event: event}
	}
	return c, err
}

func str(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// GET /admin/v1/team-chat/chats → {me, canWrite, items}: the caller's chats, pinned first, then newest. Their teams' chats are made
// here on first use. A direct chat nobody has written in yet shows only to the person who opened it.
func (m *Module) listChats(w http.ResponseWriter, r *http.Request) error {
	me := auth.MustFrom(r.Context()).AccountID
	ctx := r.Context()
	// A team of one has nobody to talk to.
	if _, err := m.d.DB.Exec(ctx, `
		insert into app.team_chats (kind, team)
		select 'team', t from app.staff_members s cross join unnest(s.teams) as t
		where s.account_id = $1 and (select count(*) from app.staff_members o join app.accounts a on a.id = o.account_id
			where o.active and a.deleted_at is null and t = any (o.teams)) > 1
		  and not exists (select 1 from app.team_chats c where c.team = t)
		on conflict (team) do nothing`, me); err != nil {
		return err
	}
	rows, err := m.d.DB.Query(ctx, chatSelect+`
		  and case c.kind when 'group' then true when 'direct' then c.last_message_at is not null or c.owner_id = $1
		      else c.last_message_at is not null or (select count(*) from app.team_chat_people n where n.chat_id = c.id) > 1 end
		order by pinned desc, coalesce(c.last_message_at, c.created_at) desc, c.id`, me)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, scanChat)
	if err != nil {
		return err
	}
	if items == nil {
		items = []Chat{}
	}
	return httpx.OK(w, map[string]any{"me": me, "canWrite": auth.MustFrom(ctx).StaffRole != auth.RoleViewer, "items": items})
}

// chat is one chat as me sees it; a chat they aren't in is a 404, whoever they are.
func (m *Module) chat(ctx context.Context, me, id string) (Chat, error) {
	if uuid.Validate(id) != nil {
		return Chat{}, httpx.ErrNotFound
	}
	rows, err := m.d.DB.Query(ctx, chatSelect+` and c.id = $2`, me, id)
	if err != nil {
		return Chat{}, err
	}
	c, err := pgx.CollectExactlyOneRow(rows, scanChat)
	if db.IsNoRows(err) {
		return c, httpx.ErrNotFound
	}
	return c, err
}

// Person is a member of staff in the people picker and in a chat's list of people.
type Person struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Teams []string `json:"teams"`
	// LastReadID is how far they have read, in a chat's list of people ("Seen by"); 0 in the picker.
	LastReadID int64 `json:"lastReadId"`
}

func scanPerson(row pgx.CollectableRow) (Person, error) {
	var p Person
	err := row.Scan(&p.ID, &p.Name, &p.Teams, &p.LastReadID)
	if p.Teams == nil {
		p.Teams = []string{}
	}
	return p, err
}

// GET /admin/v1/team-chat/people → {items}: everyone who can be added to a chat.
func (m *Module) listPeople(w http.ResponseWriter, r *http.Request) error {
	rows, err := m.d.DB.Query(r.Context(), `
		select a.id::text, `+nameOf("s", "a")+`, s.teams, 0::bigint
		from app.staff_members s join app.accounts a on a.id = s.account_id
		where s.active and a.kind = 'staff' and a.deleted_at is null order by 2, 1`)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, scanPerson)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items})
}

func (m *Module) peopleIn(ctx context.Context, chat string) ([]Person, error) {
	rows, err := m.d.DB.Query(ctx, `
		select a.id::text, `+nameOf("s", "a")+`, s.teams, coalesce(f.last_read_id, 0)
		from app.team_chat_people p
		join app.staff_members s on s.account_id = p.account_id join app.accounts a on a.id = p.account_id
		left join app.team_chat_prefs f on f.chat_id = p.chat_id and f.account_id = p.account_id
		where p.chat_id = $1 order by 2, 1`, chat)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanPerson)
}

func cleanTitle(raw string) (string, error) {
	t := strings.Join(strings.Fields(raw), " ")
	if t == "" || utf8.RuneCountInString(t) > titleMax {
		return "", httpx.BadRequest("a group needs a name of 1–80 characters")
	}
	return t, nil
}

// staffAmong answers which of ids are active staff, with their names; the caller left out.
func staffAmong(ctx context.Context, tx pgx.Tx, me string, ids []string) (accounts, names []string, err error) {
	if len(ids) > peopleMax {
		return nil, nil, httpx.BadRequest("too many people")
	}
	for _, id := range ids {
		if uuid.Validate(id) != nil {
			return nil, nil, httpx.BadRequest("unknown person")
		}
	}
	rows, err := tx.Query(ctx, `select a.id::text, `+nameOf("s", "a")+` from app.staff_members s join app.accounts a on a.id = s.account_id
		where s.active and a.kind = 'staff' and a.deleted_at is null and a.id = any ($1::uuid[]) and a.id <> $2 order by 2, 1`, ids, me)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, nil, err
		}
		accounts, names = append(accounts, id), append(names, name)
	}
	return accounts, names, rows.Err()
}

// POST /admin/v1/team-chat/chats {kind, title, people} → the chat. A direct chat with someone is the same one every time.
func (m *Module) createChat(w http.ResponseWriter, r *http.Request) error {
	ctx, me := r.Context(), auth.MustFrom(r.Context()).AccountID
	var in struct {
		Kind   string   `json:"kind"`
		Title  string   `json:"title"`
		People []string `json:"people"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	var id string
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		people, names, err := staffAmong(ctx, tx, me, in.People)
		if err != nil {
			return err
		}
		switch in.Kind {
		case "direct":
			if len(people) != 1 {
				return httpx.BadRequest("pick one person")
			}
			pair := []string{me, people[0]}
			slices.Sort(pair)
			if err := tx.QueryRow(ctx, `insert into app.team_chats (kind, direct_key, owner_id) values ('direct', $1, $2)
				on conflict (direct_key) do update set owner_id = case when app.team_chats.last_message_at is null
					then excluded.owner_id else app.team_chats.owner_id end
				returning id::text`, strings.Join(pair, ":"), me).Scan(&id); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `insert into app.team_chat_members (chat_id, account_id, added_by)
				select $1, unnest($2::uuid[]), $3 on conflict do nothing`, id, pair, me)
			return err
		case "group":
			title, err := cleanTitle(in.Title)
			if err != nil {
				return err
			}
			if len(people) == 0 {
				return httpx.BadRequest("add at least one person")
			}
			if err := tx.QueryRow(ctx, `insert into app.team_chats (kind, title, owner_id) values ('group', $1, $2) returning id::text`,
				title, me).Scan(&id); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `insert into app.team_chat_members (chat_id, account_id, added_by)
				select $1, unnest($2::uuid[]), $3`, id, append(people, me), me); err != nil {
				return err
			}
			if err := audit.Log(ctx, tx, me, "teamchat.create", "teamchat:"+id, map[string]any{"title": title, "people": names}); err != nil {
				return err
			}
			return m.addEvent(ctx, tx, id, me, Event{Type: "created", Title: title, IDs: people, Names: names})
		}
		return httpx.BadRequest("kind must be group or direct")
	})
	if err != nil {
		return err
	}
	return m.answerChat(w, r, http.StatusCreated, me, id)
}

func (m *Module) answerChat(w http.ResponseWriter, r *http.Request, status int, me, id string) error {
	c, err := m.chat(r.Context(), me, id)
	if err != nil {
		return err
	}
	return httpx.JSON(w, status, c)
}

// changeGroup runs fn on a group the caller is in, with the group locked.
func (m *Module) changeGroup(r *http.Request, fn func(ctx context.Context, tx pgx.Tx, me string, c Chat) error) error {
	ctx, me := r.Context(), auth.MustFrom(r.Context()).AccountID
	c, err := m.chat(ctx, me, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if c.Kind != "group" {
		return httpx.NewError(http.StatusConflict, "not_a_group", "Only a group's name and people can be changed.")
	}
	return pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := lockChat(ctx, tx, c.ID, me); err != nil {
			return err
		}
		return fn(ctx, tx, me, c)
	})
}

// lockChat makes writes in one chat wait for each other, so message ids follow the order people see, and checks again
// that the person is still in it.
func lockChat(ctx context.Context, tx pgx.Tx, chat, me string) error {
	if _, err := tx.Exec(ctx, `select 1 from app.team_chats where id = $1 for update`, chat); err != nil {
		return err
	}
	var in bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from app.team_chat_people where chat_id = $1 and account_id = $2)`, chat, me).Scan(&in); err != nil {
		return err
	}
	if !in {
		return httpx.ErrNotFound
	}
	return nil
}

// PATCH /admin/v1/team-chat/chats/{id} {title}
func (m *Module) renameChat(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Title string `json:"title"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	title, err := cleanTitle(in.Title)
	if err != nil {
		return err
	}
	if err := m.changeGroup(r, func(ctx context.Context, tx pgx.Tx, me string, c Chat) error {
		if title == c.Title {
			return nil
		}
		if _, err := tx.Exec(ctx, `update app.team_chats set title = $2 where id = $1`, c.ID, title); err != nil {
			return err
		}
		if err := audit.Log(ctx, tx, me, "teamchat.rename", "teamchat:"+c.ID, map[string]any{"from": c.Title, "to": title}); err != nil {
			return err
		}
		return m.addEvent(ctx, tx, c.ID, me, Event{Type: "renamed", Title: title})
	}); err != nil {
		return err
	}
	return m.answerChat(w, r, http.StatusOK, auth.MustFrom(r.Context()).AccountID, chi.URLParam(r, "id"))
}

// DELETE /admin/v1/team-chat/chats/{id}: closes the group for everyone. Its messages stay in the database.
func (m *Module) closeChat(w http.ResponseWriter, r *http.Request) error {
	if err := m.changeGroup(r, func(ctx context.Context, tx pgx.Tx, me string, c Chat) error {
		if !c.CanManage {
			return httpx.ErrForbidden
		}
		people, err := memberIDs(ctx, tx, c.ID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update app.team_chats set closed_at = now() where id = $1`, c.ID); err != nil {
			return err
		}
		if err := audit.Log(ctx, tx, me, "teamchat.close", "teamchat:"+c.ID, map[string]any{"title": c.Title}); err != nil {
			return err
		}
		return announce(ctx, tx, notice{ChatID: c.ID, Also: people})
	}); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusNoContent, nil)
}

func memberIDs(ctx context.Context, tx pgx.Tx, chat string) ([]string, error) {
	rows, err := tx.Query(ctx, `select account_id::text from app.team_chat_people where chat_id = $1`, chat)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// PUT /admin/v1/team-chat/chats/{id}/prefs {muted, pinned}: the caller's own settings for the chat.
func (m *Module) putPrefs(w http.ResponseWriter, r *http.Request) error {
	ctx, me := r.Context(), auth.MustFrom(r.Context()).AccountID
	var in struct {
		Muted  *bool `json:"muted"`
		Pinned *bool `json:"pinned"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	c, err := m.chat(ctx, me, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if _, err := m.d.DB.Exec(ctx, `insert into app.team_chat_prefs (chat_id, account_id, muted, pinned)
		values ($1, $2, coalesce($3, false), coalesce($4, false))
		on conflict (chat_id, account_id) do update set muted = coalesce($3, app.team_chat_prefs.muted),
			pinned = coalesce($4, app.team_chat_prefs.pinned)`, c.ID, me, in.Muted, in.Pinned); err != nil {
		return err
	}
	return m.answerChat(w, r, http.StatusOK, me, c.ID)
}

// POST /admin/v1/team-chat/chats/{id}/people {people}: anyone in the group may add colleagues. They see the older
// messages too, but only what comes from now on counts as unread.
func (m *Module) addPeople(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		People []string `json:"people"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := m.changeGroup(r, func(ctx context.Context, tx pgx.Tx, me string, c Chat) error {
		already, err := memberIDs(ctx, tx, c.ID)
		if err != nil {
			return err
		}
		fresh := slices.DeleteFunc(slices.Clone(in.People), func(id string) bool { return slices.Contains(already, id) })
		people, names, err := staffAmong(ctx, tx, me, fresh)
		if err != nil || len(people) == 0 {
			return err
		}
		if len(already)+len(people) > peopleMax {
			return httpx.BadRequest("too many people")
		}
		if _, err := tx.Exec(ctx, `insert into app.team_chat_members (chat_id, account_id, added_by)
			select $1, unnest($2::uuid[]), $3 on conflict do nothing`, c.ID, people, me); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into app.team_chat_prefs (chat_id, account_id, last_read_id)
			select $1, unnest($2::uuid[]), coalesce((select max(id) from app.team_chat_messages where chat_id = $1), 0)
			on conflict (chat_id, account_id) do update set last_read_id = excluded.last_read_id`, c.ID, people); err != nil {
			return err
		}
		if err := audit.Log(ctx, tx, me, "teamchat.add", "teamchat:"+c.ID, map[string]any{"title": c.Title, "people": names}); err != nil {
			return err
		}
		return m.addEvent(ctx, tx, c.ID, me, Event{Type: "added", IDs: people, Names: names})
	}); err != nil {
		return err
	}
	return m.answerChat(w, r, http.StatusOK, auth.MustFrom(r.Context()).AccountID, chi.URLParam(r, "id"))
}

// DELETE /admin/v1/team-chat/chats/{id}/people/{accountID}: leave (your own id), or take someone out. When the owner
// goes, the group passes to whoever has been in it longest.
func (m *Module) removePerson(w http.ResponseWriter, r *http.Request) error {
	who := chi.URLParam(r, "accountID")
	if uuid.Validate(who) != nil {
		return httpx.ErrNotFound
	}
	if err := m.changeGroup(r, func(ctx context.Context, tx pgx.Tx, me string, c Chat) error {
		if who != me && !c.CanManage {
			return httpx.ErrForbidden
		}
		tag, err := tx.Exec(ctx, `delete from app.team_chat_members where chat_id = $1 and account_id = $2`, c.ID, who)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		if _, err := tx.Exec(ctx, `delete from app.team_chat_prefs where chat_id = $1 and account_id = $2`, c.ID, who); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update app.team_chats set owner_id = (
				select g.account_id from app.team_chat_members g join app.team_chat_people p on p.chat_id = g.chat_id and p.account_id = g.account_id
				where g.chat_id = $1 order by g.created_at, g.account_id limit 1)
			where id = $1 and owner_id = $2`, c.ID, who); err != nil {
			return err
		}
		var name string
		if err := tx.QueryRow(ctx, `select `+nameOf("s", "a")+` from app.accounts a left join app.staff_members s on s.account_id = a.id
			where a.id = $1`, who).Scan(&name); err != nil {
			return err
		}
		action, ev := "teamchat.remove", Event{Type: "removed", IDs: []string{who}, Names: []string{name}}
		if who == me {
			action, ev = "teamchat.leave", Event{Type: "left"}
		}
		if err := audit.Log(ctx, tx, me, action, "teamchat:"+c.ID, map[string]any{"title": c.Title, "person": name}); err != nil {
			return err
		}
		return m.addEvent(ctx, tx, c.ID, me, ev, who)
	}); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusNoContent, nil)
}

// Event is a line the chat writes itself: who made the group, came, left or renamed it. The dashboard words it.
type Event struct {
	Type  string   `json:"type"` // created, renamed, added, removed, left
	Title string   `json:"title,omitempty"`
	IDs   []string `json:"ids,omitempty"`
	Names []string `json:"names,omitempty"`
}

// addEvent writes the line and tells the chat's people, and also (someone who is no longer in it).
func (m *Module) addEvent(ctx context.Context, tx pgx.Tx, chat, me string, ev Event, also ...string) error {
	raw, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	var id int64
	if err := tx.QueryRow(ctx, `with ins as (insert into app.team_chat_messages (chat_id, sender_id, event) values ($1, $2, $3) returning id, created_at)
		update app.team_chats c set last_message_at = ins.created_at from ins where c.id = $1 returning ins.id`, chat, me, raw).Scan(&id); err != nil {
		return err
	}
	return announce(ctx, tx, notice{ChatID: chat, MessageID: id, Also: also})
}
