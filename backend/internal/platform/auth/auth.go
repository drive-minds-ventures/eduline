// Package auth verifies bearer tokens and puts the caller (Principal) on the request context.
//
// Identity provider today: Supabase Auth (email/password, OTP, password reset all stay there).
// This API only verifies its JWTs, so swapping the provider later means replacing Verifier, nothing else.
// Roles never come from the token: they come from our own tables (accounts.kind, staff_members.role).
package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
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

// Principal is the verified caller. AccountID == the identity provider's subject (Supabase user id).
type Principal struct {
	AccountID string
	Email     string
	Kind      Kind
	StaffRole StaffRole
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

/* ───────────── Token verification ───────────── */

type Verifier struct {
	keyfunc  jwt.Keyfunc
	issuer   string
	audience string
}

type Options struct {
	JWKSURL, Secret, Issuer, Audience string
}

func NewVerifier(ctx context.Context, o Options) (*Verifier, error) {
	v := &Verifier{issuer: o.Issuer, audience: o.Audience}
	switch {
	case o.JWKSURL != "":
		kf, err := keyfunc.NewDefaultCtx(ctx, []string{o.JWKSURL})
		if err != nil {
			return nil, fmt.Errorf("jwks: %w", err)
		}
		v.keyfunc = kf.Keyfunc
	case o.Secret != "":
		secret := []byte(o.Secret)
		v.keyfunc = func(t *jwt.Token) (any, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, errors.New("unexpected signing method")
			}
			return secret, nil
		}
	default:
		return nil, errors.New("no JWKS URL or secret")
	}
	return v, nil
}

type claims struct {
	Email string `json:"email"`
	jwt.RegisteredClaims
}

func (v *Verifier) Verify(token string) (sub, email string, err error) {
	opts := []jwt.ParserOption{jwt.WithExpirationRequired(), jwt.WithLeeway(30 * time.Second)}
	if v.issuer != "" {
		opts = append(opts, jwt.WithIssuer(v.issuer))
	}
	if v.audience != "" {
		opts = append(opts, jwt.WithAudience(v.audience))
	}
	var c claims
	if _, err := jwt.ParseWithClaims(token, &c, v.keyfunc, opts...); err != nil {
		return "", "", err
	}
	if c.Subject == "" {
		return "", "", errors.New("token has no subject")
	}
	return c.Subject, c.Email, nil
}

// DevToken mints an HS256 token for local testing (`eduline devtoken <sub> <email>`).
func DevToken(secret, sub, email, audience string, ttl time.Duration) (string, error) {
	c := claims{Email: email, RegisteredClaims: jwt.RegisteredClaims{
		Subject:   sub,
		Audience:  jwt.ClaimStrings{audience},
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl)),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
	}}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString([]byte(secret))
}

/* ───────────── Middleware ───────────── */

// Middleware verifies the bearer token and loads kind/role from the database.
func Middleware(v *Verifier, pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || raw == "" {
				// WebSocket clients can't set headers in every runtime: allow ?access_token= there only.
				raw = r.URL.Query().Get("access_token")
				if raw == "" || r.Header.Get("Upgrade") != "websocket" {
					httpx.WriteError(w, r, httpx.ErrUnauthorized)
					return
				}
			}
			sub, email, err := v.Verify(raw)
			if err != nil {
				httpx.WriteError(w, r, httpx.ErrUnauthorized)
				return
			}
			p := Principal{AccountID: sub, Email: email}
			var kind, role *string
			err = pool.QueryRow(r.Context(), `
				select a.kind, s.role
				from app.accounts a left join app.staff_members s on s.account_id = a.id and s.active
				where a.id = $1 and a.deleted_at is null`, sub).Scan(&kind, &role)
			if err == nil {
				if kind != nil {
					p.Kind = Kind(*kind)
				}
				if role != nil {
					p.StaffRole = StaffRole(*role)
				}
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
