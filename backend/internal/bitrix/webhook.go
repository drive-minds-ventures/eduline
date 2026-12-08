package bitrix

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strconv"
	"strings"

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

// EntityType is the CRM entity type the event is about (2 deal, 3 contact, the smart process's id); 0 = other.
func (e Event) EntityType() int {
	switch {
	case strings.HasPrefix(e.Event, "ONCRMDEAL"):
		return 2
	case strings.HasPrefix(e.Event, "ONCRMCONTACT"):
		return 3
	case strings.HasPrefix(e.Event, "ONCRMDYNAMICITEM"):
		return e.EntityTypeID
	}
	return 0
}

// WebhookHandler receives Bitrix outbound events (application/x-www-form-urlencoded) and robot webhooks.
// It checks auth[application_token], enqueues a job and answers 200 fast (Bitrix doesn't retry well).
// onEvent hooks run first, in the request: keep them quick (the dashboard marks its lists stale there).
func WebhookHandler(appToken string, q *jobs.Queue, onEvent ...func(context.Context, Event)) http.HandlerFunc {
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
		for _, h := range onEvent {
			h(r.Context(), ev)
		}
		if err := q.Enqueue(r.Context(), jobs.KindBitrixEvent, ev); err != nil {
			return err
		}
		return httpx.OK(w, map[string]bool{"ok": true})
	})
}
