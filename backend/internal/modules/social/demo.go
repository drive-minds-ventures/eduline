package social

// Trying it without Facebook: with the local demo portal (BITRIX_DEMO) Meta is made up (fakemeta), and this route sends
// a message "from" a made-up person through the same door as a real one, signature and all. In production the demo portal
// is refused at start, and this route answers 404.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/social/fakemeta"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// demoPages connects the two made-up pages, answered here.
func (m *Module) demoPages(ctx context.Context) error {
	for i, p := range fakemeta.Pages {
		side, source := "kr", "1|FACEBOOK"
		if i == 1 {
			side, source = "mn", "REPEAT_SALE"
		}
		if _, err := m.d.DB.Exec(ctx, `insert into app.social_pages (page_id, name, ig_id, ig_name, side, chats_from, direct_since, bitrix_sources, token_sealed, checked_at)
			values ($1, $2, $3, $4, $5, 'direct', now(), array[$6], $7, now()) on conflict do nothing`,
			p.ID, p.Name, p.InstagramID, p.InstagramName, side, source, m.box.Seal([]byte(p.Token), []byte(p.ID))); err != nil {
			return err
		}
	}
	return nil
}

// POST /admin/v1/social/demo {side, channel, name, text} or {threadId, text}: writes as a made-up person, new or the
// one of that chat.
func (m *Module) demoMessage(w http.ResponseWriter, r *http.Request) error {
	if m.Fake == nil || m.d.Config.IsProd() {
		return httpx.ErrNotFound
	}
	var in struct {
		Side     string `json:"side"`
		Channel  string `json:"channel"`
		Name     string `json:"name"`
		Text     string `json:"text"`
		ThreadID int64  `json:"threadId"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Text = strings.TrimSpace(in.Text); in.Text == "" || len(in.Text) > 4000 {
		return httpx.BadRequest("text is required")
	}
	ctx := r.Context()
	if err := m.demoPages(ctx); err != nil {
		return err
	}
	var person, account string
	if in.ThreadID != 0 {
		c, err := m.loadChat(ctx, m.d.DB, in.ThreadID)
		if err != nil {
			return httpx.ErrNotFound
		}
		person, in.Channel, account = c.PersonID, c.Channel, c.PageID
	} else {
		if (in.Side != "mn" && in.Side != "kr") || (in.Channel != facebook && in.Channel != instagram) {
			return httpx.BadRequest("side must be mn or kr, channel facebook or instagram")
		}
		person, account = "demo"+strings.ReplaceAll(uuid.NewString(), "-", "")[:12], fakemeta.Pages[0].ID
		if in.Side == "mn" {
			account = fakemeta.Pages[1].ID
		}
		m.Fake.Person(person, strings.TrimSpace(in.Name), "", "demo_student")
	}
	object := "page"
	if in.Channel == instagram {
		object = "instagram"
		for _, p := range fakemeta.Pages {
			if p.ID == account {
				account = p.InstagramID
			}
		}
	}
	now := time.Now().UnixMilli()
	body, err := json.Marshal(map[string]any{"object": object, "entry": []any{map[string]any{"id": account, "time": now, "messaging": []any{map[string]any{
		"sender": map[string]string{"id": person}, "recipient": map[string]string{"id": account}, "timestamp": now,
		"message": map[string]string{"mid": fmt.Sprintf("demo-%s", uuid.NewString()), "text": in.Text}}}}}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "/webhooks/meta", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("X-Hub-Signature-256", sign(m.graph.secret, body))
	return m.webhookReceive(w, req)
}
