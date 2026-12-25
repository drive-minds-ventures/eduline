// Package authn — Module 1 (sign-up, login, password reset): this API is the identity provider.
// Owner: Myangaa.
//
//	POST /v1/auth/signup            {email, password}            → tokens   (creates a student account)
//	POST /v1/auth/login             {email, password}            → tokens
//	POST /v1/auth/refresh           {refreshToken}               → tokens   (rotates; reuse revokes the sign-in)
//	POST /v1/auth/logout            {refreshToken}               → 204
//	POST /v1/auth/password/forgot   {email}                      → 202 by default, optional explicit result
//	POST /v1/auth/password/reset    {email, code, password}      → tokens
//	POST /v1/auth/password          {currentPassword, password}  → 204 (signed in; signs out other devices)
//	POST /v1/auth/staff/login|refresh|logout                    the staff dashboard's cookie sign-in (staffweb.go)
//
// Access token: HS256 JWT, 15 min. Refresh token: 32 random bytes, 30 days, stored hashed, single use.
// Passwords: bcrypt (cost 12), min 8 chars with a digit (same rule as the app).
package authn

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/time/rate"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/guardians"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/appversion"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	mailer "github.com/drive-minds-ventures/eduline/backend/internal/platform/mail"
)

const (
	refreshTTL = 30 * 24 * time.Hour
	codeTTL    = 15 * time.Minute
	maxCodeTry = 5
	bcryptCost = 12
)

type Module struct {
	d             *deps.Deps
	verifier      *auth.Verifier
	mail          mailer.Sender
	limiter       *ipLimiter
	sessions      *ipLimiter // refresh and logout: every open app calls them, and their tokens can't be guessed
	logins        *ipLimiter // one address trying one e-mail's password
	signupCodes   signupCodes
	resetRequests signupCodes // Separate per-email cooldown and hourly budget for password recovery.
	// dummyHash keeps login timing the same whether or not the e-mail exists.
	dummyHash []byte
}

// dummyHash is made once per process: bcrypt is slow on purpose, and every test builds the API again.
var dummyHash = sync.OnceValue(func() []byte {
	h, _ := bcrypt.GenerateFromPassword([]byte("not-a-real-password-1"), bcryptCost)
	return h
})

func New(d *deps.Deps, v *auth.Verifier, m mailer.Sender) *Module {
	return &Module{
		d: d, verifier: v, mail: m, dummyHash: dummyHash(),
		// A school's or office's Wi-Fi is one address for everyone on it: a class signing up together must fit.
		limiter:  newIPLimiter(rate.Every(time.Second), 100),
		sessions: newIPLimiter(rate.Every(100*time.Millisecond), 300),
		logins:   newIPLimiter(rate.Every(10*time.Second), 10),
	}
}

// PublicRoutes need no token. Mounted under /v1.
func (m *Module) PublicRoutes(r chi.Router) {
	r.Route("/auth", func(r chi.Router) {
		r.With(m.sessions.middleware).Post("/refresh", httpx.H(m.refresh))
		r.With(m.sessions.middleware).Post("/logout", httpx.H(m.logout))
		r = r.With(m.limiter.middleware)
		r.Post("/signup", httpx.H(m.signup)) // Keep the original contract for installed builds.
		r.Post("/signup/invite", httpx.H(m.checkSignupInvite))
		r.Post("/signup/code", httpx.H(m.sendSignupCode))
		r.Post("/signup/confirm", httpx.H(m.confirmStudentEmail))
		r.Post("/signup/complete", httpx.H(m.completeStudentSignup))
		r.Post("/signup/verify", httpx.H(m.verifySignup))
		r.Post("/login", httpx.H(m.login))
		r.Post("/password/forgot", httpx.H(m.forgot))
		r.Post("/password/reset", httpx.H(m.reset))
		m.staffRoutes(r)
	})
}

// Routes need a token. Mounted under /v1.
func (m *Module) Routes(r chi.Router) {
	r.Post("/auth/password", httpx.H(m.changePassword))
}

func (m *Module) AdminRoutes(chi.Router) {}

/* ───────────── Handlers ───────────── */

type Tokens struct {
	AccessToken      string    `json:"accessToken"`
	AccessExpiresAt  time.Time `json:"accessExpiresAt"`
	RefreshToken     string    `json:"refreshToken"`
	RefreshExpiresAt time.Time `json:"refreshExpiresAt"`
	AccountID        string    `json:"accountId"`
}

type credentialsIn struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

var (
	errInvalidCredentials = httpx.NewError(http.StatusUnauthorized, "invalid_credentials", "")
	errEmailExists        = httpx.NewError(http.StatusConflict, "email_exists", "")
	errRateLimited        = httpx.NewError(http.StatusTooManyRequests, "rate_limited", "")
	errInvalidCode        = httpx.NewError(http.StatusBadRequest, "invalid_code", "")
)

func (m *Module) signup(w http.ResponseWriter, r *http.Request) error {
	var in credentialsIn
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
	return m.createAccount(w, r, email, in.Password, nil, false) // this old contract has no code
}

func (m *Module) createAccount(w http.ResponseWriter, r *http.Request, email, password string, invite *string, emailProven bool) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return err
	}
	id := uuid.NewString()
	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	kind, linkID := "student", ""
	if invite != nil {
		linkID, _, err = guardians.LockInvite(r.Context(), tx, *invite)
		if err != nil {
			return err
		}
		kind = "guardian"
	}
	// The unique index on lower(email) decides races with another signup after the code was sent.
	tag, err := tx.Exec(r.Context(), `insert into app.accounts (id, kind, email, email_verified_at)
		values ($1, $3, $2, case when $4 then now() end) on conflict do nothing`, id, email, kind, emailProven)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errEmailExists
	}
	if invite != nil {
		if err := guardians.ActivateInvite(r.Context(), tx, linkID, id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(r.Context(), `insert into app.credentials (account_id, password_hash) values ($1, $2)`, id, string(hash)); err != nil {
		return err
	}
	toks, err := m.issue(r.Context(), tx, id, email, uuid.New(), r.UserAgent())
	if err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, toks)
}

func (m *Module) login(w http.ResponseWriter, r *http.Request) error {
	var in credentialsIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	id, email, err := m.checkCredentials(r, in)
	if err != nil {
		return err
	}
	toks, err := m.issue(r.Context(), m.d.DB, id, email, uuid.New(), r.UserAgent())
	if err != nil {
		return err
	}
	return httpx.OK(w, toks)
}

// checkCredentials returns the account for a correct e-mail and password, in the same time either way.
func (m *Module) checkCredentials(r *http.Request, in credentialsIn) (id, email string, err error) {
	ctx := r.Context()
	email = strings.ToLower(strings.TrimSpace(in.Email))
	if !m.logins.allow(httpx.IP(r) + " " + email) {
		return "", "", errRateLimited
	}
	var hash string
	err = m.d.DB.QueryRow(ctx, `
		select a.id, c.password_hash from app.accounts a join app.credentials c on c.account_id = a.id
		where lower(a.email) = $1 and a.deleted_at is null`, email).Scan(&id, &hash)
	if db.IsNoRows(err) {
		_ = bcrypt.CompareHashAndPassword(m.dummyHash, []byte(in.Password))
		return "", "", errInvalidCredentials
	}
	if err != nil {
		return "", "", err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
		return "", "", errInvalidCredentials
	}
	return id, email, nil
}

func (m *Module) refresh(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		RefreshToken string `json:"refreshToken"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	toks, err := m.rotate(r.Context(), in.RefreshToken, r.UserAgent())
	if err != nil {
		return err
	}
	return httpx.OK(w, toks)
}

// refreshReuseGrace: how long a rotated refresh token may come back and still get a new pair. The client only
// learns its new token from the response; when that is lost (a phone on a bad connection, a tab closed mid-way)
// it sends the old one again. Without this the whole sign-in would end, as if the token had been stolen.
const refreshReuseGrace = time.Minute

// rotate spends a refresh token and issues new tokens in the same sign-in (family).
//
// A token that was already spent ends the whole sign-in (it was stolen or replayed), except within
// refreshReuseGrace of its own rotation while the sign-in is still live: then it is a retry and gets a new pair.
func (m *Module) rotate(ctx context.Context, refreshToken, ua string) (Tokens, error) {
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return Tokens{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var (
		tokID, accountID, email string
		family                  uuid.UUID
		revoked, rotated        *time.Time
		expires                 time.Time
	)
	err = tx.QueryRow(ctx, `
		select t.id, t.account_id, t.family, t.revoked_at, t.rotated_at, t.expires_at, coalesce(a.email, '')
		from app.refresh_tokens t join app.accounts a on a.id = t.account_id
		where t.token_hash = $1 and a.deleted_at is null for update of t`, hashToken(refreshToken)).
		Scan(&tokID, &accountID, &family, &revoked, &rotated, &expires, &email)
	if db.IsNoRows(err) {
		return Tokens{}, httpx.ErrUnauthorized
	}
	if err != nil {
		return Tokens{}, err
	}
	if time.Now().After(expires) {
		return Tokens{}, httpx.ErrUnauthorized
	}
	if revoked != nil {
		if rotated != nil && time.Since(*rotated) <= refreshReuseGrace {
			var live bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from app.refresh_tokens
				where family = $1 and revoked_at is null and expires_at > now())`, family).Scan(&live); err != nil {
				return Tokens{}, err
			}
			if live {
				toks, err := m.issue(ctx, tx, accountID, email, family, ua)
				if err != nil {
					return Tokens{}, err
				}
				return toks, tx.Commit(ctx)
			}
		}
		// A used token came back: it was stolen or replayed. End that whole sign-in.
		if _, err := tx.Exec(ctx, `update app.refresh_tokens set revoked_at = now() where family = $1 and revoked_at is null`, family); err != nil {
			return Tokens{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return Tokens{}, err
		}
		return Tokens{}, httpx.ErrUnauthorized
	}
	if _, err := tx.Exec(ctx, `update app.refresh_tokens set revoked_at = now(), rotated_at = now() where id = $1`, tokID); err != nil {
		return Tokens{}, err
	}
	toks, err := m.issue(ctx, tx, accountID, email, family, ua)
	if err != nil {
		return Tokens{}, err
	}
	return toks, tx.Commit(ctx)
}

func (m *Module) logout(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		RefreshToken string `json:"refreshToken"`
		PushToken    string `json:"pushToken"` // this phone stops getting the account's pushes
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.PushToken != "" {
		// Only while it is still this account's: someone else may have signed in on the phone already.
		if _, err := m.d.DB.Exec(r.Context(), `delete from app.devices where token = $1
			and account_id = (select account_id from app.refresh_tokens where token_hash = $2)`, in.PushToken, hashToken(in.RefreshToken)); err != nil {
			return err
		}
	}
	if err := m.endSignIn(r.Context(), in.RefreshToken); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusNoContent, nil)
}

// endSignIn revokes every refresh token in the sign-in the given token belongs to.
func (m *Module) endSignIn(ctx context.Context, refreshToken string) error {
	_, err := m.d.DB.Exec(ctx, `
		update app.refresh_tokens set revoked_at = now()
		where family = (select family from app.refresh_tokens where token_hash = $1) and revoked_at is null`,
		hashToken(refreshToken))
	return err
}

func (m *Module) forgot(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email        string `json:"email"`
		ReportStatus bool   `json:"reportStatus"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	// Installed builds expect sent_if_exists. Only explicit requests expose registration status.
	respond := func(status int, reason string) error {
		if in.ReportStatus {
			if status != 202 {
				return httpx.NewError(status, reason, "")
			}
			return httpx.JSON(w, status, map[string]string{"status": "sent"})
		}
		return httpx.JSON(w, 202, map[string]string{"status": "sent_if_exists"})
	}
	email, err := normalizeEmail(in.Email)
	if err != nil {
		return respond(400, "invalid_email")
	}
	ctx := r.Context()
	var id string
	err = m.d.DB.QueryRow(ctx, `select id from app.accounts where lower(email)=$1 and deleted_at is null`, email).Scan(&id)
	if db.IsNoRows(err) {
		return respond(404, "email_not_registered")
	}
	if err != nil {
		return err
	}
	cfg := m.d.Config
	if cfg.IsProd() && cfg.MailDriver != "resend" || cfg.MailDriver == "resend" && mailer.Undeliverable(email) {
		return respond(503, "email_unavailable")
	}
	if m.resetRequests.reserve(email, time.Now()) == nil {
		return respond(429, "rate_limited")
	}
	code := sixDigits()
	var codeID int64
	if err := m.d.DB.QueryRow(ctx, `
   insert into app.auth_codes (account_id, purpose, code_hash, expires_at)
   values ($1,'password_reset',$2,$3) returning id`,
		id, hashToken(code), time.Now().Add(codeTTL)).Scan(&codeID); err != nil {
		return err
	}
	if err := m.mail.Send(ctx, mailer.Message{
		From: cfg.MailAuthFrom, To: email,
		Subject: "Eduline: нууц үг сэргээх код",
		Text:    fmt.Sprintf("Таны нууц үг сэргээх код: %s\nКод 15 минут хүчинтэй. Кодоо бусдад бүү дамжуулаарай. Хэрэв та хүсэлт гаргаагүй бол энэ имэйлийг үл хэрэгсэнэ үү.", code),
	}); err != nil {
		if _, err := m.d.DB.Exec(ctx, `update app.auth_codes set used_at=now() where id=$1`, codeID); err != nil {
			return err
		}
		slog.WarnContext(ctx, "password reset delivery failed")
		return respond(503, "email_unavailable")
	}
	return respond(202, "sent")
}

func (m *Module) reset(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email    string `json:"email"`
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := checkPassword(in.Password); err != nil {
		return err
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var (
		codeID    int64
		accountID string
		codeHash  []byte
		attempts  int
	)
	err = tx.QueryRow(r.Context(), `
		select c.id, c.account_id, c.code_hash, c.attempts from app.auth_codes c
		join app.accounts a on a.id = c.account_id
		where lower(a.email) = $1 and a.deleted_at is null and c.purpose = 'password_reset'
		  and c.id = (select max(latest.id) from app.auth_codes latest
            where latest.account_id = a.id and latest.purpose = 'password_reset')
          and c.used_at is null and c.expires_at > clock_timestamp()
        for update of c`, email).Scan(&codeID, &accountID, &codeHash, &attempts)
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
		if _, err := tx.Exec(r.Context(), `update app.auth_codes set attempts = attempts + 1 where id = $1`, codeID); err != nil {
			return err
		}
		if err := tx.Commit(r.Context()); err != nil {
			return err
		}
		return errInvalidCode
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcryptCost)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(r.Context(), `update app.auth_codes set used_at = now() where id = $1`, codeID); err != nil {
		return err
	}
	if _, err := tx.Exec(r.Context(), `
		insert into app.credentials (account_id, password_hash) values ($1, $2)
		on conflict (account_id) do update set password_hash = excluded.password_hash, updated_at = now()`,
		accountID, string(hash)); err != nil {
		return err
	}
	// The code came to their e-mail, so it is theirs.
	if _, err := tx.Exec(r.Context(), `update app.accounts set email_verified_at = coalesce(email_verified_at, now()) where id = $1`, accountID); err != nil {
		return err
	}
	// A reset signs out every device.
	if _, err := tx.Exec(r.Context(), `update app.refresh_tokens set revoked_at = now() where account_id = $1 and revoked_at is null`, accountID); err != nil {
		return err
	}
	toks, err := m.issue(r.Context(), tx, accountID, email, uuid.New(), r.UserAgent())
	if err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.OK(w, toks)
}

func (m *Module) changePassword(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var in struct {
		CurrentPassword string `json:"currentPassword"`
		Password        string `json:"password"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := checkPassword(in.Password); err != nil {
		return err
	}
	var hash string
	if err := m.d.DB.QueryRow(r.Context(), `select password_hash from app.credentials where account_id = $1`, p.AccountID).Scan(&hash); err != nil {
		return errInvalidCredentials
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.CurrentPassword)) != nil {
		return errInvalidCredentials
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcryptCost)
	if err != nil {
		return err
	}
	if _, err := m.d.DB.Exec(r.Context(), `update app.credentials set password_hash = $2, updated_at = now() where account_id = $1`, p.AccountID, string(newHash)); err != nil {
		return err
	}
	// Other devices sign in again; this one keeps its tokens until refresh (then it must log in again too).
	if _, err := m.d.DB.Exec(r.Context(), `update app.refresh_tokens set revoked_at = now() where account_id = $1 and revoked_at is null`, p.AccountID); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusNoContent, nil)
}

/* ───────────── Helpers ───────────── */

// rowQuerier is the pool or a pgx.Tx.
type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// issue creates an access token and a new refresh token in the given family.
func (m *Module) issue(ctx context.Context, q rowQuerier, accountID, email string, family uuid.UUID, ua string) (Tokens, error) {
	access, accessExp, err := m.verifier.Issue(accountID, email, auth.AccessTTL)
	if err != nil {
		return Tokens{}, err
	}
	refresh := randomToken()
	refreshExp := time.Now().Add(refreshTTL)
	var id string
	if err := q.QueryRow(ctx, `
		insert into app.refresh_tokens (account_id, family, token_hash, expires_at, user_agent)
		values ($1, $2, $3, $4, left($5, 300)) returning id`, accountID, family, hashToken(refresh), refreshExp, ua).Scan(&id); err != nil {
		return Tokens{}, err
	}
	// Which app build this account uses, for "how many students are still on an old build" and the dashboard's
	// App tab. Written when tokens are issued (sign-in, and every refresh: at most every 15 minutes per phone).
	if app := appversion.From(ctx); app.Known() {
		var one int
		if err := q.QueryRow(ctx, `
			insert into app.app_installs (account_id, platform, version, update_id)
			values ($1, $2, $3, nullif($4, ''))
			on conflict (account_id, platform) do update
			  set version = excluded.version, update_id = excluded.update_id, seen_at = now()
			returning 1`, accountID, app.Platform, app.Version, app.Update).Scan(&one); err != nil {
			return Tokens{}, err
		}
	}
	return Tokens{AccessToken: access, AccessExpiresAt: accessExp, RefreshToken: refresh, RefreshExpiresAt: refreshExp, AccountID: accountID}, nil
}

func normalizeEmail(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s || len(s) > 254 {
		return "", httpx.NewError(http.StatusBadRequest, "invalid_email", "")
	}
	return s, nil
}

func checkPassword(pw string) error {
	hasDigit := strings.IndexFunc(pw, unicode.IsDigit) >= 0
	if len([]rune(pw)) < 8 || !hasDigit || len(pw) > 72 { // bcrypt only uses the first 72 bytes
		return httpx.NewError(http.StatusBadRequest, "weak_password", "8–72 characters with at least one digit")
	}
	return nil
}

func randomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashToken(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
}

func sixDigits() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(1_000_000))
	return fmt.Sprintf("%06d", n.Int64())
}

/* ───────────── Per-IP rate limit for /auth ───────────── */

// ipLimiter: in-memory token bucket per client IP (20 burst, then 1 every 3s). Fine for one instance;
// behind several instances move it to the load balancer or Postgres.
type ipLimiter struct {
	mu    sync.Mutex
	every rate.Limit
	burst int
	ips   map[string]*rate.Limiter
}

func newIPLimiter(every rate.Limit, burst int) *ipLimiter {
	return &ipLimiter{every: every, burst: burst, ips: map[string]*rate.Limiter{}}
}

func (l *ipLimiter) allow(key string) bool {
	l.mu.Lock()
	lim, ok := l.ips[key]
	if !ok {
		if len(l.ips) > 100_000 { // crude memory cap
			l.ips = map[string]*rate.Limiter{}
		}
		lim = rate.NewLimiter(l.every, l.burst)
		l.ips[key] = lim
	}
	l.mu.Unlock()
	return lim.Allow()
}

func (l *ipLimiter) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !l.allow(httpx.IP(r)) {
			httpx.WriteError(w, r, errRateLimited)
			return
		}
		next.ServeHTTP(w, r)
	})
}
