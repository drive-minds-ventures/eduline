// Package auth verifies bearer tokens and puts the caller (Principal) on the request context.
//
// Tokens are issued by modules/authn (sign-up, login, refresh): short-lived HS256 access tokens signed
// with AUTH_JWT_SECRET. Roles never come from the token: they come from our own tables
// (accounts.kind, staff_members.role), read on every request.
package auth

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type Kind string

const (
	KindNone     Kind = "" // token is valid but no profile yet (mid sign-up)
	KindStudent  Kind = "student"
	KindGuardian Kind = "guardian"
	KindStaff    Kind = "staff"
)

type StaffRole string

const (
	RoleAdmin      StaffRole = "admin"      // everything, incl. staff management
	RoleConsultant StaffRole = "consultant" // students, chat, guardians
	RoleEditor     StaffRole = "editor"     // content, schools, groups
	RoleViewer     StaffRole = "viewer"     // read-only
)

// Principal is the verified caller. AccountID == app.accounts.id (the token subject).
type Principal struct {
	AccountID      string
	Email          string
	Kind           Kind
	StaffRole      StaffRole
	TokenExpiresAt time.Time
}

type ctxKey struct{}

func From(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

// MustFrom is for handlers behind Middleware.
func MustFrom(ctx context.Context) Principal {
	p, _ := From(ctx)
	return p
}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

/* ───────────── Tokens ───────────── */

// AccessTTL is short on purpose: role changes and deletions take effect within it even without a lookup.
const AccessTTL = 15 * time.Minute

type Verifier struct {
	secret   []byte
	issuer   string
	audience string
}

type Options struct {
	Secret, Issuer, Audience string
}

func NewVerifier(o Options) (*Verifier, error) {
	if len(o.Secret) < 32 {
		return nil, errors.New("AUTH_JWT_SECRET must be at least 32 characters")
	}
	return &Verifier{secret: []byte(o.Secret), issuer: o.Issuer, audience: o.Audience}, nil
}

type claims struct {
	Email string `json:"email"`
	jwt.RegisteredClaims
}

// Issue signs an access token for the account.
func (v *Verifier) Issue(sub, email string, ttl time.Duration) (string, time.Time, error) {
	exp := time.Now().Add(ttl)
	c := claims{Email: email, RegisteredClaims: jwt.RegisteredClaims{
		Subject:   sub,
		Issuer:    v.issuer,
		Audience:  jwt.ClaimStrings{v.audience},
		ExpiresAt: jwt.NewNumericDate(exp),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
	}}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(v.secret)
	return tok, exp, err
}

func (v *Verifier) Verify(token string) (sub, email string, expiresAt time.Time, err error) {
	opts := []jwt.ParserOption{
		jwt.WithExpirationRequired(), jwt.WithLeeway(30 * time.Second),
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
	}
	if v.issuer != "" {
		opts = append(opts, jwt.WithIssuer(v.issuer))
	}
	if v.audience != "" {
		opts = append(opts, jwt.WithAudience(v.audience))
	}
	var c claims
	if _, err := jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return v.secret, nil }, opts...); err != nil {
		return "", "", time.Time{}, err
	}
	if c.Subject == "" {
		return "", "", time.Time{}, errors.New("token has no subject")
	}
	return c.Subject, c.Email, c.ExpiresAt.Time, nil
}

/* ───────────── Middleware ───────────── */

// The staff dashboard (a web page) keeps its access token in this httpOnly cookie instead of a header.
const (
	StaffCookie        = "eduline_staff"
	StaffRefreshCookie = "eduline_staff_refresh"
	// CSRFHeader is the X-Requested-With value every cookie-signed write must carry.
	CSRFHeader = "eduline-admin"
)

var errBadOrigin = httpx.NewError(http.StatusForbidden, "bad_origin", "")

// SafeMethod: requests that never change anything.
func SafeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// Middleware verifies the bearer token (or the staff cookie) and loads kind/role from the database.
func Middleware(v *Verifier, pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || raw == "" {
				raw = ""
				// A browser running both apps can send the dashboard cookie on the
				// student socket. That route uses its explicit student credentials.
				studentSocket := r.URL.Path == "/v1/chat/ws" && strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
				if c, err := r.Cookie(StaffCookie); !studentSocket && err == nil && c.Value != "" {
					// The staff dashboard signs in with a cookie. A write must also carry CSRFHeader, which
					// another site can't send without CORS (and we never allow credentials cross-site).
					if !SafeMethod(r.Method) && r.Header.Get("X-Requested-With") != CSRFHeader {
						httpx.WriteError(w, r, errBadOrigin)
						return
					}
					raw = c.Value
				} else if studentSocket {
					for _, value := range r.Header.Values("Sec-WebSocket-Protocol") {
						for protocol := range strings.SplitSeq(value, ",") {
							if token, ok := strings.CutPrefix(strings.TrimSpace(protocol), "eduline-auth."); ok {
								raw = token
								break
							}
						}
					}
					// Older student builds still send a query token during rollout.
					if raw == "" {
						raw = r.URL.Query().Get("access_token")
					}
				}
				if raw == "" {
					httpx.WriteError(w, r, httpx.ErrUnauthorized)
					return
				}
			}
			sub, email, expiresAt, err := v.Verify(raw)
			if err != nil {
				httpx.WriteError(w, r, httpx.ErrUnauthorized)
				return
			}
			p := Principal{AccountID: sub, Email: email, TokenExpiresAt: expiresAt}
			var kind, role *string
			err = pool.QueryRow(r.Context(), `
				select a.kind, s.role
				from app.accounts a left join app.staff_members s on s.account_id = a.id and s.active
				where a.id = $1 and a.deleted_at is null`, sub).Scan(&kind, &role)
			if errors.Is(err, pgx.ErrNoRows) {
				// Deleted (or never existed): the token is valid, the account isn't.
				httpx.WriteError(w, r, httpx.ErrUnauthorized)
				return
			}
			if err != nil {
				httpx.WriteError(w, r, err) // 500; never let a request through without knowing who it is
				return
			}
			if kind != nil {
				p.Kind = Kind(*kind)
			}
			if role != nil {
				p.StaffRole = StaffRole(*role)
			}
			next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
		})
	}
}

// RequireKind lets only the given account kinds through (e.g. students only).
func RequireKind(kinds ...Kind) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := From(r.Context())
			if !ok || !slices.Contains(kinds, p.Kind) {
				httpx.WriteError(w, r, httpx.ErrForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireStaff lets staff with one of the roles through. Admin always passes.
func RequireStaff(roles ...StaffRole) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := From(r.Context())
			if !ok || p.StaffRole == "" || (p.StaffRole != RoleAdmin && len(roles) > 0 && !slices.Contains(roles, p.StaffRole)) {
				httpx.WriteError(w, r, httpx.ErrForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
