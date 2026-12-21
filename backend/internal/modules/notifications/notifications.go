// Package notifications — Module 8: device tokens, the inbox, and ONE send path for all sources
// (in-app events, Bitrix webhooks, admin announcements, chat). Owner: Bel.
//
// Notify() writes an app.notifications row (inbox + log) and enqueues a push job; the job sends to every
// device of the account and records push_status. Nothing else in the codebase calls push.Sender.
package notifications

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/push"
)

type Module struct{ d *deps.Deps }

func New(d *deps.Deps) *Module { return &Module{d: d} }

func (m *Module) Routes(r chi.Router) {
	r.Put("/devices", httpx.H(m.putDevice))
	r.Delete("/devices/{token}", httpx.H(m.deleteDevice))
	r.Get("/notifications", httpx.H(m.inbox))
	r.Get("/notifications/unread", httpx.H(m.unread))
	r.Post("/notifications/read-all", httpx.H(m.markAllRead))
	r.Post("/notifications/{id}/read", httpx.H(m.markRead))
}

func (m *Module) AdminRoutes(r chi.Router) {
	r.With(auth.RequireStaff(auth.RoleEditor, auth.RoleConsultant)).Post("/announcements", httpx.H(m.sendAnnouncement))
	r.Get("/announcements", httpx.H(m.listAnnouncements))
	r.Get("/notifications/log", httpx.NotImplemented("Bel")) // app.notifications with push_status, filter by account
}

func (m *Module) RegisterJobs(q *jobs.Queue) {
	q.Handle(jobs.KindPushSend, m.sendJob)
	q.Handle(jobs.KindPushReceipts, m.receiptsJob)
}

/* ───────────── Send service ───────────── */

// Notify is the only way to notify a user. source: app | bitrix | admin | chat.
// data["route"] tells the app which screen to open when the alert is tapped.
func (m *Module) Notify(ctx context.Context, accountID, source, title, body string, data map[string]any) error {
	if data == nil {
		data = map[string]any{}
	}
	var id int64
	if err := m.d.DB.QueryRow(ctx, `
		insert into app.notifications (account_id, source, title, body, data) values ($1, $2, $3, $4, $5) returning id`,
		accountID, source, title, body, data).Scan(&id); err != nil {
		return err
	}
	return m.d.Jobs.Enqueue(ctx, jobs.KindPushSend, sendJob{NotificationID: id})
}

// NotifyTx is Notify inside the caller's transaction: the inbox row and the push exist only if it commits.
func (m *Module) NotifyTx(ctx context.Context, tx pgx.Tx, accountID, source, title, body string, data map[string]any) error {
	if data == nil {
		data = map[string]any{}
	}
	var id int64
	if err := tx.QueryRow(ctx, `
		insert into app.notifications (account_id, source, title, body, data) values ($1, $2, $3, $4, $5) returning id`,
		accountID, source, title, body, data).Scan(&id); err != nil {
		return err
	}
	return jobs.EnqueueTx(ctx, tx, jobs.KindPushSend, sendJob{NotificationID: id})
}

// NotifyManyTx is NotifyTx for every account a select returns (one column of account ids; its own parameters in
// args, $1 on), written with one statement however many there are.
func (m *Module) NotifyManyTx(ctx context.Context, tx pgx.Tx, accounts string, args []any, source, title, body string, data map[string]any) error {
	if data == nil {
		data = map[string]any{}
	}
	n := len(args)
	_, err := tx.Exec(ctx, `
		with n as (
			insert into app.notifications (account_id, source, title, body, data)
			select x.account_id, $`+strconv.Itoa(n+1)+`, $`+strconv.Itoa(n+2)+`, $`+strconv.Itoa(n+3)+`, $`+strconv.Itoa(n+4)+`
			from (`+accounts+`) x(account_id)
			returning id
		)
		insert into app.jobs (kind, payload) select $`+strconv.Itoa(n+5)+`, jsonb_build_object('notificationId', id) from n`,
		append(args, source, title, body, data, jobs.KindPushSend)...)
	return err
}

type sendJob struct {
	NotificationID int64 `json:"notificationId"`
}

func (m *Module) sendJob(ctx context.Context, payload json.RawMessage) error {
	var j sendJob
	if err := json.Unmarshal(payload, &j); err != nil {
		return err
	}
	var (
		accountID, title, body string
		data                   map[string]any
	)
	if err := m.d.DB.QueryRow(ctx, `select account_id, title, body, data from app.notifications where id = $1`, j.NotificationID).
		Scan(&accountID, &title, &body, &data); err != nil {
		return err
	}
	rows, err := m.d.DB.Query(ctx, `select token from app.devices where account_id = $1`, accountID)
	if err != nil {
		return err
	}
	var tokens []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			rows.Close()
			return err
		}
		tokens = append(tokens, t)
	}
	rows.Close()
	if len(tokens) == 0 {
		_, err := m.d.DB.Exec(ctx, `update app.notifications set push_status = 'skipped' where id = $1`, j.NotificationID)
		return err
	}
	data["notificationId"] = j.NotificationID
	results, err := m.d.Push.Send(ctx, tokens, push.Message{Title: title, Body: body, Data: data})
	if err != nil {
		return err // retried by the queue
	}
	// "sent" means Expo queued it for at least one phone; "failed" means no phone could get it. The receipts
	// job later turns "sent" into "failed" when Apple or Google refused every one.
	rj := receiptsJob{NotificationID: j.NotificationID, Total: len(results)}
	for _, r := range results {
		if r.Invalid {
			_, _ = m.d.DB.Exec(ctx, `delete from app.devices where token = $1`, r.Token)
		}
		if r.Err != nil {
			rj.Failed++
			rj.LastError = r.Err.Error()
		} else if r.TicketID != "" {
			rj.Tickets = append(rj.Tickets, ticket{Token: r.Token, ID: r.TicketID})
		}
	}
	// The push has gone out: from here on a failure is logged, never returned. Returning it would make the queue
	// run this job again and send every phone the same push a second time.
	if err := m.setPushStatus(ctx, rj); err != nil {
		slog.Error("push: record status", "notification", j.NotificationID, "err", err)
	}
	if len(rj.Tickets) == 0 {
		return nil
	}
	if err := m.d.Jobs.EnqueueAt(ctx, jobs.KindPushReceipts, rj, time.Now().Add(receiptDelay(0))); err != nil {
		slog.Error("push: queue receipt check", "notification", j.NotificationID, "err", err)
	}
	return nil
}

/* ───────────── Push receipts ───────────── */

type ticket struct {
	Token string `json:"token"`
	ID    string `json:"id"`
}

// receiptsJob checks what APNs/FCM did with the tickets of one notification. Total counts every phone the push
// went to, Failed those that already failed, and Tickets those still waiting for a receipt.
type receiptsJob struct {
	NotificationID int64    `json:"notificationId"`
	Tickets        []ticket `json:"tickets"`
	Total          int      `json:"total"`
	Failed         int      `json:"failed"`
	LastError      string   `json:"lastError,omitempty"`
	Round          int      `json:"round"`
}

// maxReceiptRounds: Expo keeps receipts for 24 hours, and nearly all are ready by the first look.
const maxReceiptRounds = 3

// receiptDelay waits 15 minutes before the first look (Expo's advice), then 30, then 60.
func receiptDelay(round int) time.Duration { return 15 * time.Minute << round }

func (m *Module) receiptsJob(ctx context.Context, payload json.RawMessage) error {
	var j receiptsJob
	if err := json.Unmarshal(payload, &j); err != nil {
		return err
	}
	ids := make([]string, len(j.Tickets))
	for i, t := range j.Tickets {
		ids[i] = t.ID
	}
	receipts, err := m.d.Push.Receipts(ctx, ids)
	if err != nil {
		return err // retried by the queue
	}
	var waiting []ticket
	for _, t := range j.Tickets {
		r, ok := receipts[t.ID]
		switch {
		case !ok:
			waiting = append(waiting, t)
		case r.Err != nil:
			j.Failed++
			j.LastError = r.Err.Error()
			if r.Invalid {
				_, _ = m.d.DB.Exec(ctx, `delete from app.devices where token = $1`, t.Token)
			}
		}
	}
	if err := m.setPushStatus(ctx, j); err != nil {
		return err
	}
	j.Round++
	if len(waiting) == 0 || j.Round >= maxReceiptRounds {
		return nil
	}
	j.Tickets = waiting
	return m.d.Jobs.EnqueueAt(ctx, jobs.KindPushReceipts, j, time.Now().Add(receiptDelay(j.Round)))
}

// setPushStatus records "failed" when every phone failed, otherwise "sent", with the last error seen (a phone
// that failed while another got it still leaves its error, so a partly failed push can be found).
func (m *Module) setPushStatus(ctx context.Context, j receiptsJob) error {
	status := "sent"
	if j.Failed >= j.Total {
		status = "failed"
	}
	_, err := m.d.DB.Exec(ctx, `update app.notifications set push_status = $2, push_error = nullif($3, '') where id = $1`,
		j.NotificationID, status, j.LastError)
	return err
}

/* ───────────── Devices & inbox ───────────── */

func (m *Module) putDevice(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var in struct {
		Token    string `json:"token"`
		Platform string `json:"platform"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Token == "" || (in.Platform != "ios" && in.Platform != "android" && in.Platform != "web") {
		return httpx.BadRequest("token and platform (ios|android|web) are required")
	}
	// A token moves to whoever signed in last on that device.
	_, err := m.d.DB.Exec(r.Context(), `
		insert into app.devices (token, account_id, platform) values ($1, $2, $3)
		on conflict (token) do update set account_id = excluded.account_id, platform = excluded.platform, updated_at = now()`,
		in.Token, p.AccountID, in.Platform)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusNoContent, nil)
}

func (m *Module) deleteDevice(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	_, err := m.d.DB.Exec(r.Context(), `delete from app.devices where token = $1 and account_id = $2`, chi.URLParam(r, "token"), p.AccountID)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusNoContent, nil)
}

func (m *Module) inbox(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	page := httpx.PageFrom(r)
	before, _ := strconv.ParseInt(page.Cursor, 10, 64)
	if before == 0 {
		before = 1 << 62
	}
	rows, err := m.d.DB.Query(r.Context(), `
		select id, source, title, body, data, read_at is not null, created_at from app.notifications
		where account_id = $1 and id < $2 and source <> 'chat' order by id desc limit $3`, p.AccountID, before, page.Limit)
	if err != nil {
		return err
	}
	defer rows.Close()
	type item struct {
		ID        int64          `json:"id"`
		Source    string         `json:"source"`
		Title     string         `json:"title"`
		Body      string         `json:"body"`
		Data      map[string]any `json:"data"`
		Read      bool           `json:"read"`
		CreatedAt any            `json:"createdAt"`
	}
	items := []item{}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ID, &it.Source, &it.Title, &it.Body, &it.Data, &it.Read, &it.CreatedAt); err != nil {
			return err
		}
		items = append(items, it)
	}
	next := ""
	if len(items) == page.Limit {
		next = strconv.FormatInt(items[len(items)-1].ID, 10)
	}
	return httpx.OK(w, map[string]any{"items": items, "nextCursor": next})
}

// Chat messages are pushed like everything else but stay out of the inbox and the bell: the app's chat tab has its own
// unread badge (GET /v1/chat).

// unread is the bell's dot: how many notifications the caller hasn't opened.
func (m *Module) unread(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var n int
	if err := m.d.DB.QueryRow(r.Context(), `select count(*) from app.notifications where account_id = $1 and read_at is null and source <> 'chat'`,
		p.AccountID).Scan(&n); err != nil {
		return err
	}
	return httpx.OK(w, map[string]int{"count": n})
}

func (m *Module) markAllRead(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	if _, err := m.d.DB.Exec(r.Context(), `update app.notifications set read_at = now() where account_id = $1 and read_at is null and source <> 'chat'`,
		p.AccountID); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusNoContent, nil)
}

func (m *Module) markRead(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		return httpx.BadRequest("id")
	}
	_, err = m.d.DB.Exec(r.Context(), `update app.notifications set read_at = coalesce(read_at, now()) where id = $1 and account_id = $2`,
		id, p.AccountID)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusNoContent, nil)
}
