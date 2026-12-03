package bitrix

import (
	"crypto/subtle"
	"net/http"
	"strconv"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

// Event is what an outbound Bitrix webhook tells us: only the event name and the record id.
// The job handler (modules/journey) re-fetches the record, invalidates the cache and notifies.
type Event struct {
	Event        string `json:"event"`        // ONCRMDEALUPDATE, ONCRMDYNAMICITEMUPDATE, …
	ID           int64  `json:"id"`           // data[FIELDS][ID]
	EntityTypeID int    `json:"entityTypeId"` // data[FIELDS][ENTITY_TYPE_ID] for dynamic items
	TS           string `json:"ts"`
}

// WebhookHandler receives Bitrix outbound events (application/x-www-form-urlencoded) and robot webhooks.
// It checks auth[application_token], enqueues a job and answers 200 fast (Bitrix doesn't retry well).
func WebhookHandler(appToken string, q *jobs.Queue) http.HandlerFunc {
	return httpx.H(func(w http.ResponseWriter, r *http.Request) error {
		if err := r.ParseForm(); err != nil {
			return httpx.BadRequest("bad form")
		}
		tok := r.Form.Get("auth[application_token]")
		if appToken == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(appToken)) != 1 {
			return httpx.ErrUnauthorized
		}
		ev := Event{Event: r.Form.Get("event"), TS: r.Form.Get("ts")}
		ev.ID, _ = strconv.ParseInt(r.Form.Get("data[FIELDS][ID]"), 10, 64)
		ev.EntityTypeID, _ = strconv.Atoi(r.Form.Get("data[FIELDS][ENTITY_TYPE_ID]"))
		if ev.Event == "" || ev.ID == 0 {
			return httpx.BadRequest("missing event or id")
		}
		if err := q.Enqueue(r.Context(), jobs.KindBitrixEvent, ev); err != nil {
			return err
		}
		return httpx.OK(w, map[string]bool{"ok": true})
	})
}
