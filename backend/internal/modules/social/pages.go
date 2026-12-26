package social

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// quietAfter: a connected page nobody wrote to for this long may have stopped telling us.
const quietAfter = 7 * 24 * time.Hour

var errNoToken = errors.New("social: the page is disconnected")

// token opens a page's key. The key is bound to Meta's number of the page, so it can't be put on another row.
func (m *Module) token(ctx context.Context, page string) (token, pageID string, err error) {
	var sealed []byte
	if err := m.d.DB.QueryRow(ctx, `select token_sealed, page_id from app.social_pages where id = $1`, page).Scan(&sealed, &pageID); err != nil {
		return "", "", err
	}
	if sealed == nil || m.box == nil {
		return "", "", errNoToken
	}
	b, err := m.box.Open(sealed, []byte(pageID))
	return string(b), pageID, err
}

type pageOut struct {
	ID            string     `json:"id"`
	PageID        string     `json:"pageId"`
	Name          string     `json:"name"`
	InstagramName string     `json:"instagramName"`
	Side          string     `json:"side"`
	ChatsFrom     string     `json:"chatsFrom"`
	BitrixSources []string   `json:"bitrixSources"`
	HumanAgent    bool       `json:"humanAgent"`
	Status        string     `json:"status"` // ok, expired, error, off
	Problem       string     `json:"problem"`
	Quiet         bool       `json:"quiet"` // connected, and Meta has told us nothing for a week
	TokenEndsAt   *time.Time `json:"tokenEndsAt"`
	CheckedAt     *time.Time `json:"checkedAt"`
	LastEventAt   *time.Time `json:"lastEventAt"`
}

// GET /admin/v1/social/pages. The pages' keys are never sent, not even in part.
func (m *Module) pages(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if m.Fake != nil {
		if err := m.demoPages(ctx); err != nil {
			return err
		}
	}
	rows, err := m.d.DB.Query(ctx, `select id::text, page_id, name, ig_name, side, chats_from, bitrix_sources, human_agent, status, problem,
			status = 'ok' and coalesce(last_event_at, created_at) < now() - make_interval(secs => $1), token_ends_at, checked_at, last_event_at
		from app.social_pages order by name`, quietAfter.Seconds())
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (x pageOut, err error) {
		return x, row.Scan(&x.ID, &x.PageID, &x.Name, &x.InstagramName, &x.Side, &x.ChatsFrom, &x.BitrixSources, &x.HumanAgent, &x.Status, &x.Problem,
			&x.Quiet, &x.TokenEndsAt, &x.CheckedAt, &x.LastEventAt)
	})
	if err != nil {
		return err
	}
	sources, err := m.crm.SocialSources(ctx)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"pages": list, "sources": sources, "webhook": m.d.Config.PublicURL + "/webhooks/meta", "demo": m.Fake != nil})
}

// metaSays turns Meta's "no" into one of our codes; the admin also reads Meta's own words, which have no secrets in them.
func metaSays(err error) error {
	var no *graphError
	if !errors.As(err, &no) {
		return httpx.NewError(http.StatusBadGateway, "meta_unavailable", "Facebook didn’t answer. Try again in a minute.")
	}
	if no.tokenGone() {
		return httpx.NewError(http.StatusBadRequest, "bad_token", "Facebook doesn’t accept this key.")
	}
	return httpx.NewError(http.StatusBadRequest, "meta_refused", no.Message)
}

// POST /admin/v1/social/pages {token, side}: the key an admin made in Meta's dashboard says itself which page it is for.
// The same page again gets the new key and keeps its chats and settings.
func (m *Module) connectPage(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Token string `json:"token"`
		Side  string `json:"side"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Token = strings.TrimSpace(in.Token)
	if in.Side != "mn" && in.Side != "kr" {
		return httpx.BadRequest("side must be mn or kr")
	}
	if in.Token == "" || len(in.Token) > 2000 || strings.ContainsFunc(in.Token, func(c rune) bool { return c <= ' ' || c > '~' }) {
		return httpx.NewError(http.StatusBadRequest, "bad_token", "Paste the page’s key as it is.")
	}
	ctx := r.Context()
	p, err := m.graph.page(ctx, in.Token)
	if err != nil {
		return metaSays(err)
	}
	if p.ID == "" {
		return httpx.NewError(http.StatusBadRequest, "bad_token", "This key isn’t a page’s.")
	}
	if err := m.graph.subscribe(ctx, p.ID, in.Token); err != nil { // a personal key fails here: a person isn't a page
		return metaSays(err)
	}
	var igID *string
	igName := ""
	if p.Instagram != nil && p.Instagram.ID != "" {
		igID, igName = &p.Instagram.ID, p.Instagram.Username
	}
	var id string
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		me := callerFrom(ctx).actual.AccountID
		if err := tx.QueryRow(ctx, `insert into app.social_pages (page_id, name, ig_id, ig_name, side, token_sealed, token_ends_at, status, checked_at, connected_by)
			values ($1, $2, $3, $4, $5, $6, $7, 'ok', now(), $8)
			on conflict (page_id) do update set name = excluded.name, ig_id = excluded.ig_id, ig_name = excluded.ig_name, side = excluded.side, token_sealed = excluded.token_sealed,
				token_ends_at = excluded.token_ends_at, status = 'ok', problem = '', checked_at = now(), connected_by = excluded.connected_by returning id::text`,
			p.ID, tidy(p.Name), igID, tidy(igName), in.Side, m.box.Seal([]byte(in.Token), []byte(p.ID)), m.graph.tokenEnds(ctx, in.Token), me).Scan(&id); err != nil {
			return err
		}
		return audit.Log(ctx, tx, me, "social.page.connect", "social_page:"+p.ID, map[string]any{"name": p.Name, "side": in.Side})
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, map[string]string{"id": id})
}

func pageParam(r *http.Request) (string, error) {
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		return "", httpx.ErrNotFound
	}
	return id, nil
}

// PATCH /admin/v1/social/pages/{id} {side, chatsFrom, bitrixSources, humanAgent}: what is left out stays.
func (m *Module) patchPage(w http.ResponseWriter, r *http.Request) error {
	id, err := pageParam(r)
	if err != nil {
		return err
	}
	var in struct {
		Side          *string   `json:"side"`
		ChatsFrom     *string   `json:"chatsFrom"`
		BitrixSources *[]string `json:"bitrixSources"`
		HumanAgent    *bool     `json:"humanAgent"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Side != nil && *in.Side != "mn" && *in.Side != "kr" {
		return httpx.BadRequest("side must be mn or kr")
	}
	if in.ChatsFrom != nil && *in.ChatsFrom != "bitrix" && *in.ChatsFrom != "direct" {
		return httpx.BadRequest("chatsFrom must be bitrix or direct")
	}
	if in.BitrixSources != nil && (len(*in.BitrixSources) > 20 || slices.ContainsFunc(*in.BitrixSources, func(s string) bool { return s == "" || len(s) > 100 })) {
		return httpx.BadRequest("bad bitrixSources")
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, `select status from app.social_pages where id = $1 for update`, id).Scan(&status); err != nil {
			if db.IsNoRows(err) {
				return httpx.ErrNotFound
			}
			return err
		}
		if in.ChatsFrom != nil && *in.ChatsFrom == "direct" && status == "off" {
			return httpx.NewError(http.StatusConflict, "page_off", "Connect the page first.")
		}
		if _, err := tx.Exec(ctx, `update app.social_pages set side = coalesce($2, side), chats_from = coalesce($3, chats_from),
				direct_since = case coalesce($3, chats_from) when 'direct' then coalesce(direct_since, now()) end,
				bitrix_sources = coalesce($4, bitrix_sources), human_agent = coalesce($5, human_agent) where id = $1`,
			id, in.Side, in.ChatsFrom, in.BitrixSources, in.HumanAgent); err != nil {
			return err
		}
		return audit.Log(ctx, tx, callerFrom(ctx).actual.AccountID, "social.page.change", "social_page:"+id, in)
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

// check asks Meta whether the page's key still works, and asks it again to tell us about messages.
func (m *Module) check(ctx context.Context, id string) (status string, err error) {
	token, page, err := m.token(ctx, id)
	if db.IsNoRows(err) {
		return "", httpx.ErrNotFound
	}
	if errors.Is(err, errNoToken) {
		return "off", nil
	}
	if err != nil {
		return "", err
	}
	problem := ""
	var ends *time.Time
	_, err = m.graph.page(ctx, token)
	if err == nil {
		err = m.graph.subscribe(ctx, page, token)
	}
	var no *graphError
	switch {
	case err == nil:
		status, ends = "ok", m.graph.tokenEnds(ctx, token)
	case errors.As(err, &no) && no.tokenGone():
		status = "expired"
	case errors.As(err, &no):
		status, problem = "error", no.Message
	default: // Meta didn't answer: that says nothing about the page
		return "", err
	}
	_, err = m.d.DB.Exec(ctx, `update app.social_pages set status = $2, problem = $3, checked_at = now(), token_ends_at = case when $2 = 'ok' then $4 else token_ends_at end
		where id = $1 and status <> 'off'`, id, status, tidy(problem), ends)
	return status, err
}

// POST /admin/v1/social/pages/{id}/check: the "test" button.
func (m *Module) checkPage(w http.ResponseWriter, r *http.Request) error {
	id, err := pageParam(r)
	if err != nil {
		return err
	}
	status, err := m.check(r.Context(), id)
	if err != nil {
		var known *httpx.Error
		if errors.As(err, &known) {
			return err
		}
		slog.WarnContext(r.Context(), "social: page not checked", "err", err)
		return metaSays(err)
	}
	return httpx.OK(w, map[string]string{"status": status})
}

// DELETE /admin/v1/social/pages/{id}: the key goes; the chats we have stay readable. Its people come through Bitrix24
// again.
func (m *Module) disconnectPage(w http.ResponseWriter, r *http.Request) error {
	id, err := pageParam(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	token, page, err := m.token(ctx, id)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err == nil {
		if err := m.graph.unsubscribe(ctx, page, token); err != nil {
			slog.WarnContext(ctx, "social: Meta wasn't told that a page was disconnected", "err", err) // without a key we ignore what comes
		}
	}
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update app.social_pages set token_sealed = null, token_ends_at = null, status = 'off', problem = '', chats_from = 'bitrix', direct_since = null where id = $1`, id); err != nil {
			return err
		}
		return audit.Log(ctx, tx, callerFrom(ctx).actual.AccountID, "social.page.disconnect", "social_page:"+id, nil)
	}); err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}
