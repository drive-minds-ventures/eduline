package crm

// Changes "as the person": staff who signed in with Bitrix24 have their OAuth tokens sealed in
// app.crm_bitrix_tokens (authn saves them). A change made with their token shows their name in Bitrix24's
// history and follows their own Bitrix24 permissions; without one it goes through the webhook and the
// dashboard adds "<name> via dashboard" to the timeline.

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/contractdoc"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

// KindTokenKeepAlive refreshes tokens nobody used for 3 weeks, so they don't expire while someone is on
// holiday (Bitrix24 refresh tokens last about 4 weeks). It runs daily and schedules its next run.
const KindTokenKeepAlive = "crm.tokens.keepalive" //nolint:gosec // G101: a job kind, not a credential

// UserToken is userToken for the job that sends saved changes (internal/crmsync).
func UserToken(ctx context.Context, d *deps.Deps, accountID string) string {
	return (&Module{d: d}).userToken(ctx, accountID)
}

// userToken is a valid access token for this person, refreshed if needed; "" when they haven't connected
// Bitrix24 (or sign-in with Bitrix24 isn't set up).
func (m *Module) userToken(ctx context.Context, accountID string) string {
	o := m.d.BitrixOAuth
	if o == nil || accountID == "" {
		return ""
	}
	var access, refresh string
	var expires time.Time
	err := m.d.DB.QueryRow(ctx, `select access_sealed, refresh_sealed, expires_at from app.crm_bitrix_tokens where account_id = $1`,
		accountID).Scan(&access, &refresh, &expires)
	if err != nil {
		if !db.IsNoRows(err) {
			slog.WarnContext(ctx, "crm: token lookup failed", "err", err)
		}
		return ""
	}
	if time.Until(expires) > 2*time.Minute {
		tok, err := o.Open(access)
		if err == nil {
			return tok
		}
	}
	return m.refreshToken(ctx, accountID, refresh)
}

// refreshToken trades the sealed refresh token for new tokens. When Bitrix24 refuses it (unused for weeks) the row
// goes: the person must sign in with Bitrix24 again. After any other failure the row stays for the next try, and this
// change goes through the webhook.
//
// A refresh token works once, so the row stays locked meanwhile: a second caller waits and uses the new tokens. For
// the same reason it finishes even when the request that asked is cancelled.
func (m *Module) refreshToken(ctx context.Context, accountID, refreshSealed string) string {
	o := m.d.BitrixOAuth
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	var token string
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var access, refresh string
		err := tx.QueryRow(ctx, `select access_sealed, refresh_sealed from app.crm_bitrix_tokens where account_id = $1 for update`,
			accountID).Scan(&access, &refresh)
		if db.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if refresh != refreshSealed { // refreshed by someone else meanwhile
			token, err = o.Open(access)
			return err
		}
		rt, err := o.Open(refresh)
		if err != nil { // sealed with another key: it can never be opened
			return m.dropToken(ctx, tx, accountID, err)
		}
		t, err := o.Refresh(ctx, rt)
		if errors.Is(err, bitrix.ErrTokenRefused) {
			return m.dropToken(ctx, tx, accountID, err)
		}
		if err != nil {
			return err
		}
		a, err := o.Seal(t.Access)
		if err != nil {
			return err
		}
		r, err := o.Seal(t.Refresh)
		if err != nil {
			return err
		}
		token = t.Access
		_, err = tx.Exec(ctx, `update app.crm_bitrix_tokens set access_sealed = $2, refresh_sealed = $3, expires_at = $4,
			refreshed_at = now() where account_id = $1`, accountID, a, r, t.ExpiresAt)
		return err
	})
	if err != nil {
		slog.WarnContext(ctx, "crm: Bitrix24 token not refreshed, will try again", "account", accountID, "err", err)
		return ""
	}
	return token
}

func (m *Module) dropToken(ctx context.Context, tx pgx.Tx, accountID string, why error) error {
	slog.WarnContext(ctx, "crm: Bitrix24 token refused, the person must sign in again", "account", accountID, "err", why)
	_, err := tx.Exec(ctx, `delete from app.crm_bitrix_tokens where account_id = $1`, accountID)
	return err
}

// POST /admin/v1/crm/bitrix/disconnect: forget the person's Bitrix24 tokens; changes go through the webhook.
func (m *Module) disconnect(w http.ResponseWriter, r *http.Request) error {
	if _, err := m.d.DB.Exec(r.Context(), `delete from app.crm_bitrix_tokens where account_id = $1`, actualFrom(r.Context()).AccountID); err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

// RegisterJobs: the student e-mails (emails.go), register and passport numbers for Bitrix24 (secret_writes.go), the robot
// rules (stage_rules.go) and the daily token keep-alive. The first run is scheduled when none is pending.
func (m *Module) RegisterJobs(q *jobs.Queue) {
	q.HandleWithRetry(KindCRMEmail, m.sendDealEmail, jobs.Retry{Attempts: emailAttempts, MaxWait: emailMaxWait, GiveUp: m.emailGivenUp})
	q.Handle(KindCRMSecret, m.sendSecret)
	q.Handle(KindSealBacklog, m.sealBacklog)
	q.Handle(KindAnketToItems, m.anketToItems)
	m.queueSealBacklog(q)
	q.Handle(KindContractTemplates, m.loadTemplates)
	q.Handle(KindContractSigned, m.confirmSigned)
	m.queueTemplates(q)
	m.registerContractNumbers(q)
	q.Handle(KindStageRules, func(ctx context.Context, _ json.RawMessage) error {
		// Never retried: the next run is the retry (queueRules counts only runs not yet started).
		// One sweep at a time: during a deploy the old server's run and the new one's can overlap.
		if unlock, ok := m.lockSweep(ctx); ok {
			if err := m.runRules(ctx); err != nil {
				slog.WarnContext(ctx, "crm: rules", "err", err)
			}
			unlock()
		}
		// The handler's own time limit may have run out during a long sweep: the next run is queued regardless.
		m.queueRules(context.WithoutCancel(ctx), q, time.Now().Add(ruleSweepEvery))
		return nil
	})
	m.startRules(q)
	q.Handle(KindDateReminders, func(ctx context.Context, _ json.RawMessage) error {
		// Never retried, like the rules: the next run is the retry.
		if n, err := m.SendReminders(ctx, time.Now()); err != nil {
			slog.WarnContext(ctx, "crm: reminders", "sent", n, "err", err)
		}
		m.queueReminders(context.WithoutCancel(ctx), q, time.Now().Add(reminderEvery))
		return nil
	})
	m.queueReminders(context.Background(), q, time.Now().Add(reminderEvery))
	m.registerRetention(q)
	q.Handle(KindTokenKeepAlive, func(ctx context.Context, _ json.RawMessage) error {
		n, err := m.keepAlive(ctx)
		if err != nil {
			return err
		}
		if n > 0 {
			slog.InfoContext(ctx, "crm: refreshed idle Bitrix24 tokens", "count", n)
		}
		return q.EnqueueAt(ctx, KindTokenKeepAlive, struct{}{}, time.Now().Add(24*time.Hour))
	})
	if m.d.BitrixOAuth == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var pending bool
	if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.jobs where kind = $1 and done_at is null and failed_at is null)`,
		KindTokenKeepAlive).Scan(&pending); err != nil {
		slog.Warn("crm: token keep-alive not scheduled", "err", err)
		return
	}
	if !pending {
		if err := q.EnqueueAt(ctx, KindTokenKeepAlive, struct{}{}, time.Now().Add(time.Hour)); err != nil {
			slog.Warn("crm: token keep-alive not scheduled", "err", err)
		}
	}
}

// queueTemplates books the copy of the templates we have no file of our own for (contractdoc/templates: today only the
// robots' 33) when it isn't in our database yet.
func (m *Module) queueTemplates(q *jobs.Queue) {
	if (m.d.Config.CRMContracts == "" && m.d.Config.CRMRules == "") || !m.d.Bitrix.Configured() {
		return
	}
	var want []string
	for _, id := range slices.Concat(slices.Collect(maps.Values(contractTemplate)), robotDocuments) {
		if _, ours, _ := contractdoc.Template(id); !ours {
			want = append(want, id)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var missing bool
	if err := m.d.DB.QueryRow(ctx, `select (select count(*) from app.contract_templates where template_id = any($1)) < cardinality($1)
		and not exists (select 1 from app.jobs where kind = $2 and done_at is null and failed_at is null)`,
		want, KindContractTemplates).Scan(&missing); err != nil || !missing {
		return
	}
	if err := q.Enqueue(ctx, KindContractTemplates, struct{}{}); err != nil {
		slog.Warn("crm: contract templates not queued", "err", err)
	}
}

// keepAlive refreshes the tokens not refreshed for 3 weeks.
func (m *Module) keepAlive(ctx context.Context) (int, error) {
	if m.d.BitrixOAuth == nil {
		return 0, nil
	}
	rows, err := m.d.DB.Query(ctx, `select account_id::text, refresh_sealed from app.crm_bitrix_tokens where refreshed_at < now() - interval '21 days'`)
	if err != nil {
		return 0, err
	}
	type row struct{ id, refresh string }
	var stale []row
	for rows.Next() {
		var x row
		if err := rows.Scan(&x.id, &x.refresh); err != nil {
			rows.Close()
			return 0, err
		}
		stale = append(stale, x)
	}
	rows.Close()
	for _, x := range stale {
		m.refreshToken(ctx, x.id, x.refresh)
	}
	return len(stale), rows.Err()
}
