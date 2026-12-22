package authn

// Staff sign-in with a code sent by e-mail (STAFF_EMAIL_CODES): step 4 of "Running Eduline without Bitrix24". Once
// Bitrix24 goes, it can't tell us who works here, so staff sign in with the e-mail on their staff row instead:
//
//	POST /v1/auth/staff/code        {email}       → 202 always; an active staff member gets a 6-digit code by e-mail
//	POST /v1/auth/staff/code/verify {email, code} → sets the staff cookies, like Bitrix24 sign-in
//
// Only people already on the staff list (Тохиргоо → Ажилтнууд, active) get a code: nobody is added by signing in. A
// code lasts 10 minutes and allows maxCodeTry wrong tries; a new code is sent at most once a minute and five times an
// hour per person. Both routes are under /v1/auth, so the per-IP limit applies too.

import (
	"context"
	"crypto/subtle"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/mail"
)

const (
	staffCodeTTL     = 10 * time.Minute
	staffCodePurpose = "staff_signin"
)

// activeStaff: the account of the active staff member with this e-mail, "" if none.
func (m *Module) activeStaff(ctx context.Context, q rowQuerier, email string) (accountID string, err error) {
	err = q.QueryRow(ctx, `select a.id::text from app.accounts a join app.staff_members s on s.account_id = a.id
		where lower(a.email) = $1 and a.deleted_at is null and a.kind = 'staff' and s.active`, email).Scan(&accountID)
	if db.IsNoRows(err) {
		return "", nil
	}
	return accountID, err
}

func (m *Module) staffCode(w http.ResponseWriter, r *http.Request) error {
	if r.Header.Get("X-Requested-With") != auth.CSRFHeader {
		return errBadOrigin
	}
	var in struct {
		Email string `json:"email"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	email := strings.ToLower(strings.TrimSpace(in.Email))
	id, err := m.activeStaff(ctx, m.d.DB, email)
	if err != nil {
		return err
	}
	if id != "" {
		if err := m.sendStaffCode(ctx, id, email); err != nil {
			return err
		}
	}
	// Same answer whether or not they are staff: the page can't be used to find out who works here.
	return httpx.JSON(w, http.StatusAccepted, map[string]string{"status": "sent_if_staff"})
}

func (m *Module) sendStaffCode(ctx context.Context, accountID, email string) error {
	var lastMinute, lastHour int
	if err := m.d.DB.QueryRow(ctx, `select count(*) filter (where created_at > now() - interval '1 minute'),
			count(*) filter (where created_at > now() - interval '1 hour')
		from app.auth_codes where account_id = $1 and purpose = $2`, accountID, staffCodePurpose).Scan(&lastMinute, &lastHour); err != nil {
		return err
	}
	if lastMinute > 0 || lastHour >= 5 {
		slog.InfoContext(ctx, "staff code: not sent again so soon", "account", accountID)
		return nil // the one sent moments ago still works
	}
	code := sixDigits()
	var codeID int64
	if err := m.d.DB.QueryRow(ctx, `insert into app.auth_codes (account_id, purpose, code_hash, expires_at) values ($1, $2, $3, $4) returning id`,
		accountID, staffCodePurpose, hashToken(code), time.Now().Add(staffCodeTTL)).Scan(&codeID); err != nil {
		return err
	}
	// Sent after the answer: a failing or slow mail service would otherwise tell staff e-mails from others.
	go m.mailStaffCode(context.WithoutCancel(ctx), codeID, accountID, email, code)
	return nil
}

func (m *Module) mailStaffCode(ctx context.Context, codeID int64, accountID, email, code string) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	err := m.mail.Send(ctx, mail.Message{
		From:    m.d.Config.MailAuthFrom,
		To:      email,
		Subject: "Eduline: нэвтрэх код " + code,
		Text: fmt.Sprintf("Eduline-ийн ажилтны хэсэгт нэвтрэх код: %s\n\nКод 10 минутын дараа хүчингүй болно. "+
			"Та нэвтрэхийг оролдоогүй бол энэ захидлыг үл тоомсорлоно уу.", code),
	})
	if err == nil {
		return
	}
	slog.ErrorContext(ctx, "staff code: e-mail not sent", "account", accountID, "err", err)
	// Nobody got this code: without its row, "send again" works at once.
	ctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := m.d.DB.Exec(ctx, `delete from app.auth_codes where id = $1`, codeID); err != nil {
		slog.ErrorContext(ctx, "staff code: unsent code not removed", "account", accountID, "err", err)
	}
}

func (m *Module) staffCodeVerify(w http.ResponseWriter, r *http.Request) error {
	if r.Header.Get("X-Requested-With") != auth.CSRFHeader {
		return errBadOrigin
	}
	var in struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	email := strings.ToLower(strings.TrimSpace(in.Email))
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	accountID, err := m.activeStaff(ctx, tx, email)
	if err != nil {
		return err
	}
	if accountID == "" {
		return errInvalidCode
	}
	var (
		codeID   int64
		codeHash []byte
		attempts int
	)
	err = tx.QueryRow(ctx, `select id, code_hash, attempts from app.auth_codes
		where account_id = $1 and purpose = $2 and used_at is null and expires_at > now()
		order by created_at desc limit 1 for update`, accountID, staffCodePurpose).Scan(&codeID, &codeHash, &attempts)
	if db.IsNoRows(err) {
		return errInvalidCode
	}
	if err != nil {
		return err
	}
	if attempts >= maxCodeTry {
		return errInvalidCode
	}
	if subtle.ConstantTimeCompare(codeHash, hashToken(strings.TrimSpace(in.Code))) != 1 {
		if _, err := tx.Exec(ctx, `update app.auth_codes set attempts = attempts + 1 where id = $1`, codeID); err != nil {
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		return errInvalidCode
	}
	if _, err := tx.Exec(ctx, `update app.auth_codes set used_at = now() where id = $1`, codeID); err != nil {
		return err
	}
	toks, err := m.issue(ctx, tx, accountID, email, uuid.New(), r.UserAgent())
	if err != nil {
		return err
	}
	if err := audit.Log(ctx, tx, accountID, "staff.signin", "staff:"+accountID, map[string]any{"via": "email_code"}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	m.setStaffCookies(w, toks)
	return httpx.OK(w, staffSession{AccountID: toks.AccountID, AccessExpiresAt: toks.AccessExpiresAt})
}
