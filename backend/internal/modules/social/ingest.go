package social

// Reading what Meta sent. The same thing may come twice, late or in another order, so every step can run again:
// a message is known by Meta's number (mid), times are Meta's and only ever move forward.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

type hook struct {
	Object string `json:"object"` // page | instagram
	Entry  []struct {
		ID        string  `json:"id"` // the page's number, or the Instagram account's
		Messaging []event `json:"messaging"`
		Standby   []event `json:"standby"` // while another app holds the chat
	} `json:"entry"`
}

type party struct {
	ID string `json:"id"`
}

type event struct {
	Sender    party `json:"sender"`
	Recipient party `json:"recipient"`
	Timestamp int64 `json:"timestamp"` // milliseconds
	Message   *struct {
		MID           string `json:"mid"`
		Text          string `json:"text"`
		IsEcho        bool   `json:"is_echo"`
		IsDeleted     bool   `json:"is_deleted"`
		IsUnsupported bool   `json:"is_unsupported"`
		Attachments   []struct {
			Type    string `json:"type"`
			Payload struct {
				URL string `json:"url"`
			} `json:"payload"`
		} `json:"attachments"`
	} `json:"message"`
	Postback *struct {
		MID   string `json:"mid"`
		Title string `json:"title"`
	} `json:"postback"`
}

// attachment states: pending (being copied), ready, refused (a kind or size we don't take), lost (Meta no longer has it),
// other (a shared post, a story: nothing to copy).
type attachment struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"` // Meta's word: image, audio, video, file, share, story_mention…
	Name  string `json:"name"`
	MIME  string `json:"mime"`
	Size  int    `json:"size"`
	State string `json:"state"`
	URL   string `json:"url,omitempty"` // only until it is copied; never sent to a browser
}

func (a attachment) key(thread int64) string { return fmt.Sprintf("social/%d/%s", thread, a.ID) }

var errSending = errors.New("social: a reply is on its way; the echo waits for it")

const sendingFor = 2 * time.Minute // a reply still "sending" after this was cut off: nobody knows whether it went

func (m *Module) eventJob(ctx context.Context, payload json.RawMessage) error {
	var in struct {
		EventID int64 `json:"eventId"`
	}
	if err := json.Unmarshal(payload, &in); err != nil {
		return err
	}
	var body string
	err := m.d.DB.QueryRow(ctx, `select body from app.social_events where id = $1`, in.EventID).Scan(&body)
	if db.IsNoRows(err) {
		return nil // read already
	}
	if err != nil {
		return err
	}
	var h hook
	if err := json.Unmarshal([]byte(body), &h); err != nil {
		slog.WarnContext(ctx, "social: Meta sent an event of an unknown shape") // no content in the log
		_, err := m.d.DB.Exec(ctx, `delete from app.social_events where id = $1`, in.EventID)
		return err
	}
	var errs []error
	for _, e := range h.Entry {
		for _, ev := range append(e.Messaging, e.Standby...) {
			if err := m.take(ctx, h.Object, e.ID, ev); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	_, err = m.d.DB.Exec(ctx, `delete from app.social_events where id = $1`, in.EventID)
	return err
}

// tidy: Postgres takes no zero bytes, and no message is this long.
func tidy(s string) string {
	s = strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "")
	if utf8.RuneCountInString(s) > 20000 {
		s = string([]rune(s)[:20000])
	}
	return s
}

func (m *Module) take(ctx context.Context, object, account string, ev event) error {
	channel := facebook
	if object == "instagram" {
		channel = instagram
	}
	var mid, text string
	var atts []attachment
	echo, gone := false, false
	switch {
	case ev.Message != nil:
		mid, text, echo, gone = ev.Message.MID, tidy(ev.Message.Text), ev.Message.IsEcho, ev.Message.IsDeleted
		for _, a := range ev.Message.Attachments {
			x := attachment{ID: uuid.NewString(), Kind: cmp.Or(tidy(a.Type), "other"), State: "other"}
			if a.Payload.URL != "" && (a.Type == "image" || a.Type == "audio" || a.Type == "video" || a.Type == "file") {
				x.State, x.URL = "pending", a.Payload.URL
			}
			atts = append(atts, x)
		}
		if ev.Message.IsUnsupported {
			atts = append(atts, attachment{ID: uuid.NewString(), Kind: "unsupported", State: "other"})
		}
	case ev.Postback != nil: // a button ("Get started") counts as writing to us
		mid, text = ev.Postback.MID, tidy(ev.Postback.Title)
		if mid == "" {
			mid = fmt.Sprintf("postback:%s:%d", ev.Sender.ID, ev.Timestamp)
		}
	default:
		return m.heard(ctx, channel, account) // read marks and the like
	}
	person := ev.Sender.ID
	if echo {
		person = ev.Recipient.ID
	}
	if mid == "" || person == "" || person == account || (text == "" && atts == nil && !gone) {
		return m.heard(ctx, channel, account)
	}
	at := time.UnixMilli(ev.Timestamp)
	if now := time.Now(); ev.Timestamp <= 0 || at.After(now) {
		at = now
	}

	return pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var page, from string
		err := tx.QueryRow(ctx, `update app.social_pages set last_event_at = now() where case when $1 = 'facebook' then page_id else ig_id end = $2 and status <> 'off'
			returning id::text, chats_from`, channel, account).Scan(&page, &from)
		if db.IsNoRows(err) || (err == nil && from != "direct") {
			return nil // not ours, or Bitrix24 still brings this page's chats: we only note that Meta talks to us
		}
		if err != nil {
			return err
		}
		// Locks the thread: two messages of one person are read one after the other.
		var thread int64
		var contact *int64
		var fresh bool
		err = tx.QueryRow(ctx, `insert into app.social_threads (page, channel, person_id, last_at) values ($1, $2, $3, $4)
			on conflict (page, channel, person_id) do update set person_id = excluded.person_id
			returning id, contact_id, name = '' and coalesce(name_checked_at < now() - interval '1 day', true)`, page, channel, person, at).Scan(&thread, &contact, &fresh)
		if err != nil {
			return err
		}
		switch {
		case gone:
			return m.takenBack(ctx, tx, thread, mid, at)
		case echo:
			if known, err := m.ownEcho(ctx, tx, thread, mid, text); known || err != nil {
				return err
			}
		}
		origin := "person"
		if echo {
			origin = "elsewhere"
		}
		if atts == nil {
			atts = []attachment{}
		}
		var id int64
		err = tx.QueryRow(ctx, `insert into app.social_messages (thread_id, mid, from_person, origin, body, attachments, status, sent_at)
			values ($1, $2, $3, $4, $5, $6, case when $3 then 'received' else 'sent' end, $7) on conflict (mid) do nothing returning id`,
			thread, mid, !echo, origin, text, atts, at).Scan(&id)
		if db.IsNoRows(err) {
			return nil // seen before
		}
		if err != nil {
			return err
		}
		if err := touchThread(ctx, tx, thread, preview(text, atts), !echo, at); err != nil {
			return err
		}
		for _, a := range atts {
			if a.State == "pending" {
				if err := jobs.EnqueueTx(ctx, tx, kindMedia, map[string]int64{"messageId": id}); err != nil {
					return err
				}
				break
			}
		}
		if fresh {
			if err := jobs.EnqueueTx(ctx, tx, kindProfile, map[string]int64{"threadId": thread}); err != nil {
				return err
			}
		}
		if echo {
			return nil
		}
		return m.letIn(ctx, tx, thread, contact, at)
	})
}

func (m *Module) heard(ctx context.Context, channel, account string) error {
	_, err := m.d.DB.Exec(ctx, `update app.social_pages set last_event_at = now() where case when $1 = 'facebook' then page_id else ig_id end = $2 and status <> 'off'`, channel, account)
	return err
}

func preview(text string, atts []attachment) string {
	if text == "" && len(atts) > 0 {
		return "📎"
	}
	if r := []rune(text); len(r) > 200 {
		return string(r[:200]) + "…"
	}
	return text
}

func touchThread(ctx context.Context, tx pgx.Tx, thread int64, text string, in bool, at time.Time) error {
	_, err := tx.Exec(ctx, `update app.social_threads set
			last_text = case when $4 >= last_at or last_text = '' then $2 else last_text end,
			last_at = greatest(last_at, $4),
			last_in_at = case when $3 then greatest(last_in_at, $4) else last_in_at end,
			last_out_at = case when $3 then last_out_at else greatest(last_out_at, $4) end
		where id = $1`, thread, text, in, at)
	return err
}

// letIn puts who wrote where they belong:
//   - with a consultant (their card has a deal under way): it is the consultant's to answer, the centre's list stays as it is;
//   - being talked to in the centre: they stay with whoever picked them up;
//   - new, or an earlier talk is over: in the list, waiting since this message. One that was written before that talk
//     ended and only arrives now doesn't bring them back.
func (m *Module) letIn(ctx context.Context, tx pgx.Tx, thread int64, contact *int64, at time.Time) error {
	if contact != nil {
		returns, err := m.crm.SocialReturns(ctx, *contact)
		if err != nil || !returns {
			return err
		}
	}
	_, err := tx.Exec(ctx, `update app.social_threads t set waiting_since = least(t.waiting_since, $2::timestamptz) where t.id = $1
		and not exists (select 1 from app.customer_intakes i where i.deal_id = -t.id and i.closed_at >= $2)`, thread, at)
	return err
}

// ownEcho: Meta tells us about our own replies too. One we know is done; one whose answer never came is found by its
// words. While a reply is on its way we can't tell yet, so the job comes back.
func (m *Module) ownEcho(ctx context.Context, tx pgx.Tx, thread int64, mid, text string) (bool, error) {
	var known, sending bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from app.social_messages where mid = $2),
			exists (select 1 from app.social_messages where thread_id = $1 and status = 'sending' and created_at > now() - make_interval(secs => $3))`,
		thread, mid, sendingFor.Seconds()).Scan(&known, &sending); err != nil || known {
		return known, err
	}
	if sending {
		return false, errSending
	}
	tag, err := tx.Exec(ctx, `update app.social_messages set mid = $2, status = 'sent', problem = '' where id = (
			select id from app.social_messages where thread_id = $1 and mid is null and status in ('unknown', 'sending') and body = $3
				and created_at > now() - interval '1 day' order by id limit 1)`, thread, mid, text)
	return err == nil && tag.RowsAffected() > 0, err
}

// takenBack: the person deleted their message, so its words and files go here too. When that arrives before the message
// itself, the empty row keeps the message from being written.
func (m *Module) takenBack(ctx context.Context, tx pgx.Tx, thread int64, mid string, at time.Time) error {
	var atts []attachment
	err := tx.QueryRow(ctx, `select attachments from app.social_messages where mid = $1 for update`, mid).Scan(&atts)
	if err != nil && !db.IsNoRows(err) {
		return err
	}
	if err := dropFiles(ctx, tx, thread, atts); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `insert into app.social_messages (thread_id, mid, from_person, deleted, sent_at) values ($1, $2, true, true, $3)
		on conflict (mid) do update set body = '', attachments = '[]', deleted = true`, thread, mid, at); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `update app.social_threads t set last_text = '' where id = $1
		and not exists (select 1 from app.social_messages m where m.thread_id = t.id and not m.deleted and m.sent_at >= $2)`, thread, at)
	return err
}

func dropFiles(ctx context.Context, tx pgx.Tx, thread int64, atts []attachment) error {
	for _, a := range atts {
		if a.State == "other" {
			continue
		}
		if err := jobs.EnqueueTx(ctx, tx, kindFileDelete, map[string]string{"key": a.key(thread)}); err != nil {
			return err
		}
	}
	return nil
}

/* ───────────── names ───────────── */

// profileJob asks Meta who it is. Without an answer (no permission yet, a private account) they stay without a name.
func (m *Module) profileJob(ctx context.Context, payload json.RawMessage) error {
	var in struct {
		ThreadID int64 `json:"threadId"`
	}
	if err := json.Unmarshal(payload, &in); err != nil {
		return err
	}
	var channel, person, page string
	err := m.d.DB.QueryRow(ctx, `select channel, person_id, page::text from app.social_threads where id = $1`, in.ThreadID).Scan(&channel, &person, &page)
	if db.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	token, _, err := m.token(ctx, page)
	if err != nil {
		return nil //nolint:nilerr // the page was disconnected
	}
	p, err := m.graph.profile(ctx, channel, person, token)
	var no *graphError
	if err != nil && !errors.As(err, &no) {
		return err
	}
	name := tidy(strings.TrimSpace(cmp.Or(strings.TrimSpace(p.LastName+" "+p.FirstName), p.Name, p.Username)))
	_, err = m.d.DB.Exec(ctx, `update app.social_threads set name = coalesce(nullif($2, ''), name), username = coalesce(nullif($3, ''), username), name_checked_at = now() where id = $1`,
		in.ThreadID, name, tidy(p.Username))
	return err
}
