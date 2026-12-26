package social

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

const maxHook = 2 << 20

// GET /webhooks/meta: Meta asks once, when the address is typed in its form, whether it is ours.
func (m *Module) webhookVerify(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	challenge := q.Get("hub.challenge")
	digits := challenge != "" && len(challenge) <= 64 && strings.Trim(challenge, "0123456789") == ""
	if q.Get("hub.mode") != "subscribe" || !digits || subtle.ConstantTimeCompare([]byte(q.Get("hub.verify_token")), []byte(m.verify)) != 1 {
		return httpx.ErrForbidden
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, err := io.WriteString(w, challenge) //nolint:gosec // G705: digits only, as plain text
	return err
}

func sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// POST /webhooks/meta: kept and answered at once (Meta wants an answer within 5 seconds, and stops calling after an hour
// of failures); a job reads it. Only what Meta signed with our app secret gets in.
func (m *Module) webhookReceive(w http.ResponseWriter, r *http.Request) error {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxHook))
	if err != nil {
		return httpx.NewError(http.StatusRequestEntityTooLarge, "too_large", "")
	}
	if !hmac.Equal([]byte(r.Header.Get("X-Hub-Signature-256")), []byte(sign(m.graph.secret, body))) {
		return httpx.ErrForbidden
	}
	if !json.Valid(body) || strings.ContainsRune(string(body), 0) {
		slog.WarnContext(r.Context(), "social: Meta sent something that isn't JSON") // sending it again wouldn't help
		return httpx.OK(w, map[string]bool{"ok": true})
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx, `insert into app.social_events (body) values ($1) returning id`, strings.ToValidUTF8(string(body), "�")).Scan(&id); err != nil {
			return err
		}
		return jobs.EnqueueTx(ctx, tx, kindEvent, map[string]int64{"eventId": id})
	})
	if err != nil {
		return err // Meta sends it again
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}
