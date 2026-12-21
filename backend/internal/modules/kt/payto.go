package kt

// The pay-to account: where students send KT's money. A wrong account here sends every student's payment to
// someone else, so it changes slowly and in the open:
//   - only an admin can ask for a change, with a reason
//   - it goes live no sooner than 24 hours later
//   - with two or more admins, another admin has to approve it first
//   - every admin and the KT agent are told, and any of them can cancel it while it waits
//   - when it goes live, students with a bill still due are told the account changed (the app shows the date
//     for 30 days); the message never carries the account number
// The sheet import never reads or changes the account.

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/mail"
)

const payToHold = 24 * time.Hour

type payToChange struct {
	ID            string     `json:"id"`
	Old           *PayTo     `json:"old"`
	New           PayTo      `json:"new"`
	Reason        string     `json:"reason"`
	Status        string     `json:"status"` // pending | live | cancelled
	NeedsApproval bool       `json:"needsApproval"`
	RequestedBy   string     `json:"requestedBy"`
	RequestedByID string     `json:"requestedById"`
	RequestedAt   time.Time  `json:"requestedAt"`
	ApprovedBy    *string    `json:"approvedBy"`
	ApprovedAt    *time.Time `json:"approvedAt"`
	EffectiveAt   time.Time  `json:"effectiveAt"`
	LiveAt        *time.Time `json:"liveAt"`
	CancelledBy   *string    `json:"cancelledBy"`
	CancelledAt   *time.Time `json:"cancelledAt"`
}

const staffName = `(select coalesce(nullif(s.display_name, ''), a.email) from app.accounts a left join app.staff_members s on s.account_id = a.id where a.id = %s)`

var payToSelect = `
	select c.id::text, c.old_value, c.new_value, c.reason, c.status, c.needs_approval,
	       ` + fmt.Sprintf(staffName, "c.requested_by") + `, c.requested_by::text, c.requested_at,
	       ` + fmt.Sprintf(staffName, "c.approved_by") + `, c.approved_at, c.effective_at, c.live_at,
	       ` + fmt.Sprintf(staffName, "c.cancelled_by") + `, c.cancelled_at
	from app.kt_pay_to_changes c`

func scanPayTo(row pgx.Row) (payToChange, error) {
	var c payToChange
	var oldRaw, newRaw []byte
	err := row.Scan(&c.ID, &oldRaw, &newRaw, &c.Reason, &c.Status, &c.NeedsApproval, &c.RequestedBy, &c.RequestedByID,
		&c.RequestedAt, &c.ApprovedBy, &c.ApprovedAt, &c.EffectiveAt, &c.LiveAt, &c.CancelledBy, &c.CancelledAt)
	if err != nil {
		return c, err
	}
	if len(oldRaw) > 0 && string(oldRaw) != "null" {
		var p PayTo
		if err := json.Unmarshal(oldRaw, &p); err != nil {
			return c, err
		}
		c.Old = &p
	}
	return c, json.Unmarshal(newRaw, &c.New)
}

// GET /admin/v1/kt/pay-to — the account now, a change waiting, and the changes before.
func (m *Module) getPayTo(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canSeeDeals() {
		return httpx.ErrForbidden
	}
	ctx := r.Context()
	cur, at, err := m.payTo(ctx, m.d.DB)
	if err != nil {
		return err
	}
	rows, err := m.d.DB.Query(ctx, payToSelect+` order by c.requested_at desc limit 20`)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (payToChange, error) { return scanPayTo(r) })
	if err != nil {
		return err
	}
	var pending *payToChange
	history := []payToChange{}
	for i := range list {
		if list[i].Status == "pending" {
			pending = &list[i]
		} else {
			history = append(history, list[i])
		}
	}
	admins, err := m.adminCount(ctx, m.d.DB)
	if err != nil {
		return err
	}
	var current *PayTo
	if !cur.empty() {
		current = &cur
	}
	// Only another admin approves, and only a change that needs it and has not been approved.
	canApprove := pending != nil && a.Admin && !a.ReadOnly && pending.NeedsApproval && pending.ApprovedAt == nil &&
		pending.RequestedByID != a.AccountID
	return httpx.OK(w, map[string]any{"current": current, "changedAt": at, "pending": pending, "history": history,
		"admins": admins, "canRequest": a.Admin && !a.ReadOnly, "canCancel": a.canWork(), "canApprove": canApprove})
}

func (m *Module) adminCount(ctx context.Context, q querier) (int, error) {
	var n int
	err := q.QueryRow(ctx, `select count(*) from app.staff_members s join app.accounts a on a.id = s.account_id
		where s.active and a.deleted_at is null and (s.role = 'admin' or s.dashboard_role = 'admin')`).Scan(&n)
	return n, err
}

// POST /admin/v1/kt/pay-to/changes {bank, accountName, accountNumber, note, reason} — admins only.
func (m *Module) requestPayTo(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.Admin || a.ReadOnly {
		return httpx.ErrForbidden
	}
	var in struct {
		PayTo
		Reason string `json:"reason"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	p := PayTo{Bank: strings.TrimSpace(in.Bank), AccountName: strings.TrimSpace(in.AccountName),
		AccountNumber: strings.TrimSpace(in.AccountNumber), Note: strings.TrimSpace(in.Note)}
	reason := strings.TrimSpace(in.Reason)
	if p.Bank == "" || p.AccountName == "" || p.AccountNumber == "" {
		return httpx.BadRequest("bank, accountName and accountNumber are required")
	}
	if len([]rune(p.Bank)) > 100 || len([]rune(p.AccountName)) > 200 || len([]rune(p.AccountNumber)) > 50 || len([]rune(p.Note)) > 500 {
		return httpx.BadRequest("bank (100), accountName (200), accountNumber (50) or note (500) is too long")
	}
	if reason == "" || len([]rune(reason)) > 500 {
		return httpx.BadRequest("say why the account changes (at most 500 characters)")
	}
	ctx := r.Context()
	var c payToChange
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		cur, _, err := m.payTo(ctx, tx)
		if err != nil {
			return err
		}
		var old *PayTo
		if !cur.empty() {
			if cur == p {
				return httpx.BadRequest("that is already the account")
			}
			old = &cur
		}
		admins, err := m.adminCount(ctx, tx)
		if err != nil {
			return err
		}
		var id string
		err = tx.QueryRow(ctx, `
			insert into app.kt_pay_to_changes (old_value, new_value, reason, needs_approval, requested_by, effective_at)
			values ($1, $2, $3, $4, $5, now() + make_interval(secs => $6)) returning id::text`,
			old, p, reason, admins >= 2, a.AccountID, payToHold.Seconds()).Scan(&id)
		if err != nil {
			if strings.Contains(err.Error(), "kt_pay_to_one_pending") {
				return httpx.NewError(http.StatusConflict, "change_pending", "a change is already waiting: cancel it first")
			}
			return err
		}
		if c, err = scanPayTo(tx.QueryRow(ctx, payToSelect+` where c.id = $1`, id)); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "kt.pay_to.request", id, map[string]any{"old": old, "new": p, "reason": reason,
			"needsApproval": c.NeedsApproval, "effectiveAt": c.EffectiveAt})
	})
	if err != nil {
		return err
	}
	m.tellStaff(ctx, "KT pay-to account change requested",
		fmt.Sprintf("%s asked to change the account students pay KT into, to %s %s (%s). Reason: %s\n\n"+
			"It goes live no sooner than %s (Seoul time)%s. If you didn't expect this, cancel it in the dashboard: KT → Settings.",
			c.RequestedBy, p.Bank, maskAccount(p.AccountNumber), p.AccountName, reason, c.EffectiveAt.In(seoul).Format("2006-01-02 15:04"),
			map[bool]string{true: ", and only after another admin approves it", false: ""}[c.NeedsApproval]))
	return httpx.JSON(w, http.StatusCreated, c)
}

// maskAccount shows the last 4 digits only (for e-mail).
func maskAccount(n string) string {
	r := []rune(n)
	if len(r) <= 4 {
		return "…" + n
	}
	return "…" + string(r[len(r)-4:])
}

// tellStaff e-mails every admin and the KT agent. A failure is logged: the change is in the dashboard anyway.
func (m *Module) tellStaff(ctx context.Context, subject, text string) {
	rows, err := m.d.DB.Query(ctx, `
		select a.email from app.staff_members s join app.accounts a on a.id = s.account_id
		where s.active and a.deleted_at is null and a.email is not null
		  and (s.role = 'admin' or s.dashboard_role = 'admin' or ('kt' = any(s.teams) and s.dashboard_role in ('staff', 'manager')))`)
	if err != nil {
		slog.WarnContext(ctx, "kt: staff not told", "err", err)
		return
	}
	emails, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		slog.WarnContext(ctx, "kt: staff not told", "err", err)
		return
	}
	for _, e := range emails {
		if err := m.d.Mail.Send(ctx, mail.Message{To: e, Subject: subject, Text: text}); err != nil {
			slog.WarnContext(ctx, "kt: staff e-mail failed", "err", err)
		}
	}
}

// POST /admin/v1/kt/pay-to/changes/{id}/approve — another admin.
func (m *Module) approvePayTo(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.Admin || a.ReadOnly {
		return httpx.ErrForbidden
	}
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		return httpx.ErrNotFound
	}
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		c, err := scanPayTo(tx.QueryRow(ctx, payToSelect+` where c.id = $1 for update of c`, id))
		if db.IsNoRows(err) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		if c.Status != "pending" {
			return httpx.NewError(http.StatusConflict, "not_pending", "this change is already "+c.Status)
		}
		if c.RequestedByID == a.AccountID {
			return httpx.NewError(http.StatusForbidden, "own_change", "another admin has to approve your change")
		}
		if c.ApprovedAt != nil {
			return nil
		}
		if _, err := tx.Exec(ctx, `update app.kt_pay_to_changes set approved_by = $2, approved_at = now() where id = $1`, id, a.AccountID); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "kt.pay_to.approve", id, nil)
	})
	if err != nil {
		return err
	}
	if _, err := m.payToGoLive(ctx); err != nil {
		return err
	}
	c, err := scanPayTo(m.d.DB.QueryRow(ctx, payToSelect+` where c.id = $1`, id))
	if err != nil {
		return err
	}
	return httpx.OK(w, c)
}

// POST /admin/v1/kt/pay-to/changes/{id}/cancel — any admin or the KT agent, while it waits.
func (m *Module) cancelPayTo(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canWork() {
		return httpx.ErrForbidden
	}
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		return httpx.ErrNotFound
	}
	var c payToChange
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			update app.kt_pay_to_changes set status = 'cancelled', cancelled_by = $2, cancelled_at = now()
			where id = $1 and status = 'pending'`, id, a.AccountID)
		if err != nil {
			return err
		}
		if c, err = scanPayTo(tx.QueryRow(ctx, payToSelect+` where c.id = $1`, id)); db.IsNoRows(err) {
			return httpx.ErrNotFound
		} else if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.NewError(http.StatusConflict, "not_pending", "this change is already "+c.Status)
		}
		return audit.Log(ctx, tx, a.AccountID, "kt.pay_to.cancel", id, nil)
	})
	if err != nil {
		return err
	}
	m.tellStaff(ctx, "KT pay-to account change cancelled",
		fmt.Sprintf("%s cancelled the change of the KT pay-to account that %s asked for. The account stays as it was.", a.Name, c.RequestedBy))
	return httpx.OK(w, c)
}

// payToGoLive puts a waiting change live once its 24 hours are over and, where needed, it is approved; students
// with a bill still due are told. Run by the hourly job, and right after an approval.
func (m *Module) payToGoLive(ctx context.Context) (bool, error) {
	live := false
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var id string
		var newRaw []byte
		err := tx.QueryRow(ctx, `
			select id::text, new_value from app.kt_pay_to_changes
			where status = 'pending' and effective_at <= now() and (not needs_approval or approved_at is not null)
			for update`).Scan(&id, &newRaw)
		if db.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update app.kt_pay_to_changes set status = 'live', live_at = now() where id = $1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			insert into app.kt_settings (key, value, updated_by, updated_at)
			select 'pay_to', new_value, requested_by, now() from app.kt_pay_to_changes where id = $1
			on conflict (key) do update set value = excluded.value, updated_by = excluded.updated_by, updated_at = now()`, id); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select distinct student_id::text from app.kt_bills where state = 'due' and amount_krw > 0`)
		if err != nil {
			return err
		}
		students, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, s := range students {
			if err := m.notif.NotifyTx(ctx, tx, s, "app", "KT-д төлөх данс өөрчлөгдлөө",
				"KT-д төлбөр төлөх данс өөрчлөгдлөө. Төлөхийн өмнө шинэ дансаа аппаас шалгаарай.", map[string]any{"route": billRoute}); err != nil {
				return err
			}
		}
		live = true
		return audit.Log(ctx, tx, "", "kt.pay_to.live", id, map[string]any{"studentsTold": len(students)})
	})
	if err == nil && live {
		m.tellStaff(ctx, "KT pay-to account changed", "The new account students pay KT into is live now. Students with a bill due were told to check it in the app.")
	}
	return live, err
}
