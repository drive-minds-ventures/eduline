package authn

import (
	"crypto/subtle"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/guardians"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/mail"
)

// No account exists before verification. Like the IP limiter, this cache is for
// one API instance. After a restart the user can request a fresh code.
type signupCodes struct {
	mu      sync.Mutex
	entries map[string]*signupChallenge
	sweep   time.Time
}

type signupChallenge struct {
	sent    []time.Time
	digest  []byte
	tries   int
	expires time.Time
}

func (c *signupCodes) reserve(email string, now time.Time) *signupChallenge {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]*signupChallenge)
	}
	cutoff := now.Add(-time.Hour)
	if !now.Before(c.sweep) {
		for k, v := range c.entries {
			if !v.sent[len(v.sent)-1].After(cutoff) {
				delete(c.entries, k)
			}
		}
		c.sweep = now.Add(time.Minute)
	}
	var sent []time.Time
	if prev := c.entries[email]; prev != nil {
		sent = prev.sent
		if now.Sub(sent[len(sent)-1]) < time.Minute {
			return nil
		}
		for len(sent) > 0 && !sent[0].After(cutoff) {
			sent = sent[1:]
		}
		if len(sent) >= 5 {
			return nil
		}
	} else if len(c.entries) >= 10000 {
		return nil
	}
	next := &signupChallenge{sent: append(sent, now)}
	c.entries[email] = next
	return next
}

func (c *signupCodes) activate(email string, ch *signupChallenge, code string, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries[email] == ch {
		ch.digest = hashToken(code)
		ch.expires = now.Add(10 * time.Minute)
	}
}

func (c *signupCodes) consume(email, code string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.consumeLocked(email, code, now)
}

func (c *signupCodes) consumeLocked(email, code string, now time.Time) bool {
	ch := c.entries[email]
	if ch == nil || ch.digest == nil || !now.Before(ch.expires) {
		return false
	}
	ch.tries++
	valid := subtle.ConstantTimeCompare(ch.digest, hashToken(code)) == 1
	if valid || ch.tries >= maxCodeTry {
		ch.digest = nil
	}
	return valid
}

// Check without disclosing the student's identity or consuming their invitation.
func (m *Module) checkSignupInvite(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		GuardianInvite string `json:"guardianInvite"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := guardians.CheckInvite(r.Context(), m.d.DB, in.GuardianInvite); err != nil {
		return err
	}
	return httpx.OK(w, map[string]string{"status": "valid"})
}

func (m *Module) sendSignupCode(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		GuardianInvite *string `json:"guardianInvite"`
		Email          string  `json:"email"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	email, err := normalizeEmail(in.Email)
	if err != nil {
		return err
	}
	// Reject existing accounts before reserving a code or contacting the mail provider.
	var exists bool
	if err := m.d.DB.QueryRow(r.Context(), "select exists(select 1 from app.accounts where lower(email)=$1 and deleted_at is null)", email).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return errEmailExists
	}
	if in.GuardianInvite != nil {
		if err := guardians.CheckInvite(r.Context(), m.d.DB, *in.GuardianInvite); err != nil {
			return err
		}
	}
	cfg := m.d.Config
	if cfg.IsProd() && cfg.MailDriver != "resend" {
		return httpx.NewError(503, "email_unavailable", "")
	}
	if cfg.MailDriver == "resend" && mail.Undeliverable(email) {
		return httpx.NewError(400, "invalid_email", "")
	}
	ch := m.signupCodes.reserve(email, time.Now())
	if ch == nil {
		return httpx.NewError(429, "rate_limited", "")
	}
	code := sixDigits()
	if err := m.mail.Send(r.Context(), mail.Message{
		From: m.d.Config.MailAuthFrom,
		To:   email, Subject: "Eduline бүртгэлийн код",
		Text: fmt.Sprintf("Таны Eduline бүртгэлийн баталгаажуулах код: %s\nКод 10 минут хүчинтэй. Кодоо бусдад бүү дамжуулаарай. Та бүртгүүлээгүй бол энэ имэйлийг үл хэрэгсэнэ үү.", code),
	}); err != nil {
		return httpx.NewError(503, "email_unavailable", "")
	}
	m.signupCodes.activate(email, ch, signupProof(code, in.GuardianInvite), time.Now())
	return httpx.JSON(w, http.StatusAccepted, map[string]string{"status": "sent"})
}

func (m *Module) verifySignup(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		GuardianInvite *string `json:"guardianInvite"`
		Email          string  `json:"email"`
		Password       string  `json:"password"`
		Code           string  `json:"code"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	email, err := normalizeEmail(in.Email)
	if err != nil {
		return err
	}
	if err := checkPassword(in.Password); err != nil {
		return err
	}
	if !m.signupCodes.consume(email, signupProof(strings.TrimSpace(in.Code), in.GuardianInvite), time.Now()) {
		return errInvalidCode
	}
	return m.createAccount(w, r, email, in.Password, in.GuardianInvite, true)
}

// Bind the OTP to the original signup type and invitation, even if verification omits it.
func signupProof(code string, invite *string) string {
	if invite == nil {
		return "student:" + code
	}
	return "guardian:" + guardians.NormalizeCode(*invite) + ":" + code
}

// Exchange under one lock so a concurrent resend cannot be overwritten. Only
// the digest survives, in a separate namespace from student and guardian OTPs.
func (c *signupCodes) exchange(email, code string, now time.Time) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.consumeLocked(email, signupProof(code, nil), now) {
		return ""
	}
	token := randomToken()
	ch := c.entries[email]
	ch.digest = hashToken("verified:" + token)
	ch.expires = now.Add(30 * time.Minute)
	ch.tries = 0
	return token
}

func (m *Module) confirmStudentEmail(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Email, Code string }
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	email, err := normalizeEmail(in.Email)
	if err != nil {
		return err
	}
	token := m.signupCodes.exchange(email, strings.TrimSpace(in.Code), time.Now())
	if token == "" {
		return errInvalidCode
	}
	w.Header().Set("Cache-Control", "no-store")
	return httpx.OK(w, map[string]string{"signupToken": token})
}

func (m *Module) completeStudentSignup(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Email, Password, SignupToken string }
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	email, err := normalizeEmail(in.Email)
	if err != nil {
		return err
	}
	if err = checkPassword(in.Password); err != nil {
		return err
	}
	if len(in.SignupToken) != 43 || !m.signupCodes.consume(email, "verified:"+in.SignupToken, time.Now()) {
		return httpx.NewError(400, "verification_expired", "")
	}
	return m.createAccount(w, r, email, in.Password, nil, true)
}
