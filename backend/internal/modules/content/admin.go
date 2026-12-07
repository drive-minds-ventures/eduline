package content

// The staff editor for posts: /admin/v1/posts. Staff write drafts, publish them, and archive them
// (DELETE archives; nothing is ever removed). Every change is audited as "post:<id>".

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// AdminPost is the dashboard's AppPost.
type AdminPost struct {
	ID               string     `json:"id"`
	Kind             string     `json:"kind"`
	Title            string     `json:"title"`
	Summary          string     `json:"summary"`
	Body             string     `json:"body"`
	CoverKey         *string    `json:"coverKey"`
	GroupIDs         []string   `json:"groupIds"`
	RequiresContract bool       `json:"requiresContract"`
	Status           string     `json:"status"`
	PublishedAt      *time.Time `json:"publishedAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
}

const adminPostCols = `p.id::text, p.kind, p.title, p.summary, p.body, p.cover_key, p.group_ids, p.requires_contract,
	p.status, p.published_at, p.updated_at`

func scanAdminPost(row pgx.Row) (AdminPost, error) {
	var p AdminPost
	err := row.Scan(&p.ID, &p.Kind, &p.Title, &p.Summary, &p.Body, &p.CoverKey, &p.GroupIDs, &p.RequiresContract,
		&p.Status, &p.PublishedAt, &p.UpdatedAt)
	if p.GroupIDs == nil {
		p.GroupIDs = []string{}
	}
	return p, err
}

// postIn is the body of POST and PATCH. Absent fields are left as they are (PATCH) or take defaults (POST).
type postIn struct {
	Kind             *string   `json:"kind"`
	Title            *string   `json:"title"`
	Summary          *string   `json:"summary"`
	Body             *string   `json:"body"`
	GroupIDs         *[]string `json:"groupIds"`
	RequiresContract *bool     `json:"requiresContract"`
	Status           *string   `json:"status"` // PATCH only: draft (unpublish) or archived; publishing has its own route
}

var postKinds = []string{"blog", "news", "kt"}

const maxTitle = 200

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (in *postIn) validate(ctx context.Context, q rowQuerier, creating bool) error {
	if in.Kind != nil && !slices.Contains(postKinds, *in.Kind) {
		return httpx.BadRequest("kind must be blog, news or kt")
	}
	if creating && in.Kind == nil {
		return httpx.BadRequest("kind is required")
	}
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		in.Title = &t
		if t == "" {
			return httpx.BadRequest("Give the post a title.")
		}
		if len([]rune(t)) > maxTitle {
			return httpx.BadRequest("the title is longer than " + strconv.Itoa(maxTitle) + " characters")
		}
	} else if creating {
		return httpx.BadRequest("Give the post a title.")
	}
	if in.Status != nil {
		if creating {
			return httpx.BadRequest("a new post is a draft; publish it with POST /admin/v1/posts/{id}/publish")
		}
		if *in.Status != "draft" && *in.Status != "archived" {
			return httpx.BadRequest("status can be set to draft or archived; publish with POST /admin/v1/posts/{id}/publish")
		}
	}
	if in.GroupIDs != nil {
		// Never nil: an empty list means "every group", and a nil slice would be sent as NULL (= unchanged).
		ids := append([]string{}, slices.Compact(slices.Sorted(slices.Values(*in.GroupIDs)))...)
		in.GroupIDs = &ids
		if len(ids) > 0 {
			var known int
			if err := q.QueryRow(ctx, `select count(*) from app.groups where id = any($1)`, ids).Scan(&known); err != nil {
				return err
			}
			if known != len(ids) {
				return httpx.BadRequest("unknown group in groupIds")
			}
		}
	}
	return nil
}

// actorData adds the dashboard user (X-Eduline-Actor, sent by the dashboard's service account) to audit data.
func actorData(r *http.Request, data map[string]any) map[string]any {
	if a := strings.TrimSpace(r.Header.Get("X-Eduline-Actor")); a != "" {
		data["onBehalfOf"] = a
	}
	return data
}

// GET /admin/v1/posts?status=&kind=&limit=&cursor= : every post, newest change first.
// cursor is the id of the last post of the previous page.
func (m *Module) adminListPosts(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	status, kind := q.Get("status"), q.Get("kind")
	if status != "" && status != "draft" && status != "published" && status != "archived" {
		return httpx.BadRequest("status must be draft, published or archived")
	}
	if kind != "" && !slices.Contains(postKinds, kind) {
		return httpx.BadRequest("kind must be blog, news or kt")
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := m.d.DB.Query(r.Context(), `
		select `+adminPostCols+` from app.posts p
		where ($1 = '' or p.status = $1) and ($2 = '' or p.kind = $2)
		  and ($3 = '' or (p.updated_at, p.id) < (select c.updated_at, c.id from app.posts c where c.id::text = $3))
		order by p.updated_at desc, p.id desc limit $4`, status, kind, q.Get("cursor"), limit+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []AdminPost{}
	for rows.Next() {
		p, err := scanAdminPost(rows)
		if err != nil {
			return err
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var next *string
	if len(items) > limit {
		items = items[:limit]
		next = &items[limit-1].ID
	}
	return httpx.OK(w, map[string]any{"items": items, "nextCursor": next})
}

// POST /admin/v1/posts: a new draft.
func (m *Module) adminCreatePost(w http.ResponseWriter, r *http.Request) error {
	var in postIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	if err := in.validate(ctx, m.d.DB, true); err != nil {
		return err
	}
	groups := []string{}
	if in.GroupIDs != nil {
		groups = *in.GroupIDs
	}
	p := auth.MustFrom(ctx)
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	after, err := scanAdminPost(tx.QueryRow(ctx, `
		insert into app.posts as p (kind, title, summary, body, group_ids, requires_contract, author_id)
		values ($1, $2, coalesce($3, ''), coalesce($4, ''), $5, coalesce($6, false), $7)
		returning `+adminPostCols,
		*in.Kind, *in.Title, in.Summary, in.Body, groups, in.RequiresContract, p.AccountID))
	if err != nil {
		return err
	}
	if err := audit.Log(ctx, tx, p.AccountID, "post.create", "post:"+after.ID,
		actorData(r, map[string]any{"after": after})); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, after)
}

// PATCH /admin/v1/posts/{id}: change some fields. Editing a published post changes it live.
func (m *Module) adminPatchPost(w http.ResponseWriter, r *http.Request) error {
	var in postIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	if err := in.validate(ctx, m.d.DB, false); err != nil {
		return err
	}
	after, err := m.changePost(r, "post.update", `
		kind              = coalesce($2, kind),
		title             = coalesce($3, title),
		summary           = coalesce($4, summary),
		body              = coalesce($5, body),
		group_ids         = coalesce($6, group_ids),
		requires_contract = coalesce($7, requires_contract),
		status            = coalesce($8, status)`,
		in.Kind, in.Title, in.Summary, in.Body, in.GroupIDs, in.RequiresContract, in.Status)
	if err != nil {
		return err
	}
	return httpx.OK(w, after)
}

// POST /admin/v1/posts/{id}/publish: show it in the feed. A post published before (then unpublished or
// archived) keeps its first publication date, so it doesn't jump to the top of the feed.
func (m *Module) adminPublishPost(w http.ResponseWriter, r *http.Request) error {
	after, err := m.changePost(r, "post.publish", `status = 'published', published_at = coalesce(published_at, now())`)
	if err != nil {
		return err
	}
	return httpx.OK(w, after)
}

// DELETE /admin/v1/posts/{id}: archive it (hidden from the feed, kept for the record). 204.
func (m *Module) adminArchivePost(w http.ResponseWriter, r *http.Request) error {
	if _, err := m.changePost(r, "post.archive", `status = 'archived'`); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// changePost locks the post, applies set (args start at $2; $1 is the id), audits before/after and returns
// the post as it is now.
func (m *Module) changePost(r *http.Request, action, set string, args ...any) (AdminPost, error) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return AdminPost{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	before, err := scanAdminPost(tx.QueryRow(ctx, `select `+adminPostCols+` from app.posts p where p.id::text = $1 for update`, id))
	if db.IsNoRows(err) {
		return AdminPost{}, httpx.ErrNotFound
	}
	if err != nil {
		return AdminPost{}, err
	}
	after, err := scanAdminPost(tx.QueryRow(ctx, `update app.posts p set `+set+` where p.id = $1 returning `+adminPostCols,
		append([]any{before.ID}, args...)...))
	if err != nil {
		return AdminPost{}, err
	}
	if err := audit.Log(ctx, tx, auth.MustFrom(ctx).AccountID, action, "post:"+before.ID,
		actorData(r, map[string]any{"before": before, "after": after})); err != nil {
		return AdminPost{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminPost{}, err
	}
	return after, nil
}
