package social

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// chat is a thread with its page and what the customer centre knows of the person.
type chat struct {
	ID         int64
	Channel    string
	PersonID   string
	Name       string
	Username   string
	ContactID  int64
	DealID     int64
	Waiting    *time.Time
	LastIn     *time.Time
	PageRow    string // our id of the page
	PageID     string // Meta's
	PageName   string
	PageStatus string
	From       string // chats_from
	HumanAgent bool
	Side       string
	TakenBy    string
	TakenName  string

	read, write bool
}

func (m *Module) loadChat(ctx context.Context, q querier, id int64) (c chat, err error) {
	err = q.QueryRow(ctx, `select t.id, t.channel, t.person_id, t.name, t.username, coalesce(t.contact_id, 0), coalesce(t.deal_id, 0), t.waiting_since, t.last_in_at,
			p.id::text, p.page_id, case when t.channel = 'instagram' and p.ig_name <> '' then p.ig_name else p.name end, p.status, p.chats_from, p.human_agent,
			coalesce(i.side, p.side), coalesce(i.taken_by::text, ''), coalesce(nullif(s.display_name, ''), a.email, '')
		from app.social_threads t join app.social_pages p on p.id = t.page
		left join app.customer_intakes i on i.deal_id = -t.id and i.closed_at is null
		left join app.accounts a on a.id = i.taken_by left join app.staff_members s on s.account_id = i.taken_by
		where t.id = $1`, id).Scan(&c.ID, &c.Channel, &c.PersonID, &c.Name, &c.Username, &c.ContactID, &c.DealID, &c.Waiting, &c.LastIn,
		&c.PageRow, &c.PageID, &c.PageName, &c.PageStatus, &c.From, &c.HumanAgent, &c.Side, &c.TakenBy, &c.TakenName)
	return c, err
}

// openChat is the request's thread, when this person may read it: the customer centre of its side until the person is
// handed over, then whoever may open their card (the consultant, their managers). Someone else gets "not found".
func (m *Module) openChat(r *http.Request) (chat, error) {
	ctx := r.Context()
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		return chat{}, httpx.ErrNotFound
	}
	c, err := m.loadChat(ctx, m.d.DB, id)
	if db.IsNoRows(err) {
		return chat{}, httpx.ErrNotFound
	}
	if err != nil {
		return chat{}, err
	}
	c.read, c.write, err = m.crm.SocialAccess(ctx, callerFrom(ctx).persona, c.Side, c.Waiting != nil || c.ContactID == 0, c.ContactID)
	if err == nil && !c.read {
		err = httpx.ErrNotFound
	}
	return c, err
}

const (
	usualWindow = 24 * time.Hour     // Meta: a page may answer within 24 hours of the person's last message
	humanWindow = 7 * 24 * time.Hour // with the "Human Agent" approval, a person may within 7 days
)

type replyState struct {
	Can bool `json:"can"`
	// Why not: window (too late), take_first, taken (a colleague has them), read_only, page (disconnected or its key ended),
	// bitrix (this page is answered in Bitrix24).
	Why     string     `json:"why"`
	Until   *time.Time `json:"until"`
	Late    bool       `json:"late"`    // past 24 hours, within the 7 days
	MaxText int        `json:"maxText"` // Instagram counts bytes: a Mongolian letter is two
	InBytes bool       `json:"inBytes"`
}

func (c chat) reply(me string, now time.Time) replyState {
	out := replyState{MaxText: 1999}
	if c.Channel == instagram {
		out.MaxText, out.InBytes = 1000, true
	}
	if c.LastIn != nil {
		window := usualWindow
		if c.HumanAgent {
			window = humanWindow
		}
		until := c.LastIn.Add(window)
		out.Until, out.Late = &until, now.Sub(*c.LastIn) >= usualWindow
	}
	switch {
	case !c.write:
		out.Why = "read_only"
	case c.From != "direct":
		out.Why = "bitrix"
	case c.PageStatus == "off" || c.PageStatus == "expired":
		out.Why = "page"
	case c.Waiting != nil && c.TakenBy == "":
		out.Why = "take_first"
	case c.Waiting != nil && c.TakenBy != me:
		out.Why = "taken"
	case out.Until == nil || !now.Before(*out.Until):
		out.Why = "window"
	default:
		out.Can = true
	}
	return out
}

type messageOut struct {
	ID          int64        `json:"id"`
	FromPerson  bool         `json:"fromPerson"`
	Elsewhere   bool         `json:"elsewhere"` // sent by the page, not from here
	Sender      string       `json:"sender"`
	Body        string       `json:"body"`
	Attachments []attachment `json:"attachments"`
	Status      string       `json:"status"`
	Problem     string       `json:"problem"`
	Deleted     bool         `json:"deleted"`
	SentAt      time.Time    `json:"sentAt"`
}

const messageCols = `m.id, m.from_person, m.origin = 'elsewhere', coalesce(nullif(s.display_name, ''), a.email, ''), m.body, m.attachments,
	case when m.status = 'sending' and m.created_at < now() - interval '2 minutes' then 'unknown' else m.status end, m.problem, m.deleted, m.sent_at`

const messageFrom = ` from app.social_messages m left join app.accounts a on a.id = m.sender_id left join app.staff_members s on s.account_id = m.sender_id `

func scanMessage(row pgx.CollectableRow) (x messageOut, err error) {
	err = row.Scan(&x.ID, &x.FromPerson, &x.Elsewhere, &x.Sender, &x.Body, &x.Attachments, &x.Status, &x.Problem, &x.Deleted, &x.SentAt)
	if x.Attachments == nil {
		x.Attachments = []attachment{}
	}
	for i := range x.Attachments {
		x.Attachments[i].URL = "" // Meta's address stays here
	}
	return x, err
}

const threadPage = 50

// GET /admin/v1/social/threads/{id}?before=: the latest messages, oldest first. Opening it marks it read for the person
// it is with.
func (m *Module) thread(w http.ResponseWriter, r *http.Request) error {
	c, err := m.openChat(r)
	if err != nil {
		return err
	}
	ctx, me := r.Context(), callerFrom(r.Context())
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	rows, err := m.d.DB.Query(ctx, `select `+messageCols+messageFrom+`where m.thread_id = $1
		and ($2 = 0 or (m.sent_at, m.id) < (select sent_at, id from app.social_messages where id = $2)) order by m.sent_at desc, m.id desc limit $3`, c.ID, before, threadPage+1)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, scanMessage)
	if err != nil {
		return err
	}
	var older *int64
	if len(items) > threadPage {
		items = items[:threadPage]
		older = &items[threadPage-1].ID
	}
	slices.Reverse(items)
	// Someone viewing as a colleague, or only looking, leaves it unread.
	if before == 0 && me.persona.ViewAs == nil && c.write && (c.Waiting == nil || c.TakenBy == me.actual.AccountID) {
		if _, err := m.d.DB.Exec(ctx, `update app.social_threads set seen_at = now() where id = $1 and last_in_at > coalesce(seen_at, '-infinity')`, c.ID); err != nil {
			return err
		}
	}
	phones := []crm.PhoneFound{}
	if c.Waiting != nil {
		var said []string
		if err := m.d.DB.QueryRow(ctx, `select coalesce(array_agg(body order by id desc), '{}') from (select body, id from app.social_messages
			where thread_id = $1 and from_person and body ~ '[0-9]{4}' order by id desc limit 30) x`, c.ID).Scan(&said); err != nil {
			return err
		}
		phones = crm.PhonesIn(said)
	}
	return httpx.OK(w, map[string]any{
		"thread": map[string]any{"id": c.ID, "channel": c.Channel, "page": c.PageName, "name": c.Name, "username": c.Username, "dealId": nullable(c.DealID),
			"inCentre": c.Waiting != nil, "takenBy": c.TakenName},
		"messages": items, "older": older, "reply": c.reply(me.actual.AccountID, time.Now()), "phones": phones,
		"demo": m.Fake != nil, "canDelete": me.actual.IsAdmin() && me.persona.ViewAs == nil,
	})
}

func nullable(n int64) *int64 {
	if n == 0 {
		return nil
	}
	return &n
}

// GET /admin/v1/social/threads?contact= | (nothing): a card's chats, or those of the person's own students, the unread
// first. For the customer centre's people there is GET /admin/v1/crm/customers.
func (m *Module) threads(w http.ResponseWriter, r *http.Request) error {
	ctx, p := r.Context(), callerFrom(r.Context()).persona
	contact, _ := strconv.ParseInt(r.URL.Query().Get("contact"), 10, 64)
	var mine int64
	if contact != 0 {
		read, _, err := m.crm.SocialAccess(ctx, p, "", false, contact)
		if err != nil {
			return err
		}
		if !read {
			return httpx.ErrNotFound
		}
	} else if p.BitrixUserID != nil {
		mine = *p.BitrixUserID
	}
	rows, err := m.d.DB.Query(ctx, `select t.id, t.channel, t.name, t.last_text, t.last_at, t.last_in_at > coalesce(t.seen_at, '-infinity'), t.contact_id, t.deal_id
		from app.social_threads t where t.contact_id is not null and case when $1 <> 0 then t.contact_id = $1
			else exists (select 1 from app.crm_records r where r.entity_type_id = 2 and r.deleted_at is null and r.id = t.deal_id and r.fields->>'assignedById' = $2::text) end
		order by 6 desc nulls last, t.last_at desc limit 50`, contact, strconv.FormatInt(mine, 10))
	if err != nil {
		return err
	}
	type line struct {
		ID        int64     `json:"id"`
		Channel   string    `json:"channel"`
		Name      string    `json:"name"`
		LastText  string    `json:"lastText"`
		LastAt    time.Time `json:"lastAt"`
		Unread    bool      `json:"unread"`
		ContactID int64     `json:"contactId"`
		DealID    *int64    `json:"dealId"`
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (x line, err error) {
		var unread *bool
		err = row.Scan(&x.ID, &x.Channel, &x.Name, &x.LastText, &x.LastAt, &unread, &x.ContactID, &x.DealID)
		x.Unread = unread != nil && *unread
		return x, err
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items})
}

// GET /admin/v1/social/threads/{id}/files/{fileID}: to the file in our storage, for whoever may read the chat.
func (m *Module) file(w http.ResponseWriter, r *http.Request) error {
	c, err := m.openChat(r)
	if err != nil {
		return err
	}
	id := chi.URLParam(r, "fileID")
	if _, err := uuid.Parse(id); err != nil {
		return httpx.ErrNotFound
	}
	a := attachment{ID: id}
	err = m.d.DB.QueryRow(r.Context(), `select f->>'mime' from app.social_messages m cross join lateral jsonb_array_elements(m.attachments) f
		where m.thread_id = $1 and f->>'id' = $2 and f->>'state' = 'ready' limit 1`, c.ID, id).Scan(&a.MIME)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	link, err := m.d.Storage.PresignGet(r.Context(), a.key(c.ID), 2*time.Minute)
	if err != nil {
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "")
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, link, http.StatusFound) //nolint:gosec // G710: our own storage's presigned link
	return nil
}

// DELETE /admin/v1/social/threads/{id}: everything the person wrote to us, when they ask for it (Meta's rule). The card
// they may have stays; it is deleted as any card is.
func (m *Module) deleteThread(w http.ResponseWriter, r *http.Request) error {
	c, err := m.openChat(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := forget(ctx, tx, []int64{c.ID}); err != nil {
			return err
		}
		return audit.Log(ctx, tx, callerFrom(ctx).actual.AccountID, "social.delete", target(c.ID), map[string]any{"channel": c.Channel})
	}); err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

func target(thread int64) string { return "social:" + strconv.FormatInt(thread, 10) }

// forget deletes threads with their messages, files and the customer centre's notes about them.
func forget(ctx context.Context, tx pgx.Tx, ids []int64) error {
	rows, err := tx.Query(ctx, `select thread_id, attachments from app.social_messages where thread_id = any($1) and attachments <> '[]'`, ids)
	if err != nil {
		return err
	}
	var thread int64
	var atts []attachment
	all := map[int64][]attachment{}
	if _, err := pgx.ForEachRow(rows, []any{&thread, &atts}, func() error {
		all[thread] = append(all[thread], atts...)
		atts = nil
		return nil
	}); err != nil {
		return err
	}
	for t, list := range all {
		if err := dropFiles(ctx, tx, t, list); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `delete from app.customer_intakes where deal_id = any(select -x from unnest($1::bigint[]) x)`, ids); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `delete from app.social_threads where id = any($1)`, ids)
	return err
}

func validClientID(id string) bool {
	return id != "" && len(id) <= 100 && strings.Trim(id, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_") == ""
}
