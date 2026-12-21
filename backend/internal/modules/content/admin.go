package content

// The staff editor for posts: /admin/v1/posts. Staff write drafts, publish them, and archive them
// (DELETE archives; nothing is ever removed). Every change is audited as "post:<id>".

import (
	"context"
	"log/slog"
	"net/http"
	"path"
	"regexp"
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
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

// AdminPost is the dashboard's AppPost.
type AdminPost struct {
	ID       string  `json:"id"`
	Kind     string  `json:"kind"`
	Title    string  `json:"title"`
	Summary  string  `json:"summary"`
	Body     string  `json:"body"`
	CoverKey *string `json:"coverKey"`
	CoverURL *string `json:"coverUrl"`
	// Files: short-lived links for the images and PDFs in Body (bodyFileRE), by key. The body keeps the keys.
	Files            map[string]string `json:"files"`
	GroupIDs         []string          `json:"groupIds"`
	RequiresContract bool              `json:"requiresContract"`
	ShowTo           string            `json:"showTo"` // all, students or guardians
	Status           string            `json:"status"`
	PublishedAt      *time.Time        `json:"publishedAt"`
	UpdatedAt        time.Time         `json:"updatedAt"`
	// Scheduled: published, but publishedAt is still ahead; it shows in the feed (and pushes) from then.
	Scheduled bool `json:"scheduled"`
	// Notify: push the post to its readers when it goes live; NotifiedAt: when that push went out.
	Notify     bool       `json:"notify"`
	NotifiedAt *time.Time `json:"notifiedAt"`
	// Reads: students and guardians who opened it; Audience: how many see it in their feed now.
	Reads    int `json:"reads"`
	Audience int `json:"audience"`
}

const adminPostCols = `p.id::text, p.kind, p.title, p.summary, p.body, p.cover_key, p.group_ids, p.requires_contract,
	p.show_to, p.status, p.published_at, p.updated_at, p.status = 'published' and p.published_at > now(), p.notify, p.notified_at,
	(select count(*) from app.post_reads r where r.post_id = p.id)::int, case when p.status = 'archived' then 0 else (select count(*) from (` + audienceOf + `) x)::int end`

func scanAdminPost(row pgx.Row) (AdminPost, error) {
	var p AdminPost
	err := row.Scan(&p.ID, &p.Kind, &p.Title, &p.Summary, &p.Body, &p.CoverKey, &p.GroupIDs, &p.RequiresContract,
		&p.ShowTo, &p.Status, &p.PublishedAt, &p.UpdatedAt, &p.Scheduled, &p.Notify, &p.NotifiedAt, &p.Reads, &p.Audience)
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
	ShowTo           *string   `json:"showTo"`   // all (default), students or guardians
	CoverKey         *string   `json:"coverKey"` // from POST /admin/v1/posts/uploads; "" removes the cover
	Status           *string   `json:"status"`   // PATCH only: draft (unpublish) or archived; publishing has its own route
	Notify           *bool     `json:"notify"`   // push it to its readers when it goes live
}

var postKinds = []string{"blog", "news", "kt"}

var showTos = []string{"all", "students", "guardians"}

// coverKeyRE matches the keys POST /admin/v1/posts/uploads hands out (storage.Key("posts", …)).
var coverKeyRE = regexp.MustCompile(`^posts/[0-9a-f-]{36}/[0-9a-f-]{36}\.(jpg|jpeg|png|webp)$`)

var coverExts = []string{".jpg", ".jpeg", ".png", ".webp"}

const maxTitle = 200

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (in *postIn) validate(ctx context.Context, q rowQuerier, creating bool) error {
	if in.Kind != nil && !slices.Contains(postKinds, *in.Kind) {
		return httpx.BadRequest("kind must be blog, news or kt")
	}
	if in.ShowTo != nil && !slices.Contains(showTos, *in.ShowTo) {
		return httpx.BadRequest("showTo must be all, students or guardians")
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
	if in.CoverKey != nil && *in.CoverKey != "" && !coverKeyRE.MatchString(*in.CoverKey) {
		return httpx.BadRequest("coverKey must come from POST /admin/v1/posts/uploads")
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
		items = append(items, m.withCover(r.Context(), p))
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
		insert into app.posts as p (kind, title, summary, body, group_ids, requires_contract, author_id, cover_key, notify, show_to)
		values ($1, $2, coalesce($3, ''), coalesce($4, ''), $5, coalesce($6, false), $7, nullif($8, ''), coalesce($9, false),
		        coalesce($10, 'all'))
		returning `+adminPostCols,
		*in.Kind, *in.Title, in.Summary, in.Body, groups, in.RequiresContract, p.AccountID, in.CoverKey, in.Notify, in.ShowTo))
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
	return httpx.JSON(w, http.StatusCreated, m.withCover(ctx, after))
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
	// Turning the push on for a post planned for later books it, as publishing would (scheduleNotify does nothing
	// for a draft, a post already live without one, or one already sent).
	after, err := m.changePostThen(r, "post.update", `
		kind              = coalesce($2, kind),
		title             = coalesce($3, title),
		summary           = coalesce($4, summary),
		body              = coalesce($5, body),
		group_ids         = coalesce($6, group_ids),
		requires_contract = coalesce($7, requires_contract),
		status            = coalesce($8, status),
		cover_key         = case when $9 then nullif($10, '') else cover_key end,
		notify            = coalesce($11, notify),
		show_to           = coalesce($12, show_to)`,
		func(tx pgx.Tx, p AdminPost) error {
			if in.Notify == nil || !*in.Notify || !p.Scheduled {
				return nil
			}
			return scheduleNotify(r.Context(), tx, p)
		},
		in.Kind, in.Title, in.Summary, in.Body, in.GroupIDs, in.RequiresContract, in.Status, in.CoverKey != nil, in.CoverKey, in.Notify,
		in.ShowTo)
	if err != nil {
		return err
	}
	return httpx.OK(w, m.withCover(ctx, after))
}

// POST /admin/v1/posts/{id}/publish {publishAt?, notify?}: show it in the feed, now or from publishAt (up to 90 days
// ahead; the feed already hides posts until their publishedAt). A post that was live before (then unpublished or
// archived) keeps its first publication date, so it doesn't jump to the top of the feed. With notify, its readers get
// a push when it goes live (once per post). The body may be empty.
func (m *Module) adminPublishPost(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		PublishAt *time.Time `json:"publishAt"`
		Notify    *bool      `json:"notify"`
	}
	if err := httpx.DecodeOptional(r, &in); err != nil {
		return err
	}
	if in.PublishAt != nil {
		switch until := time.Until(*in.PublishAt); {
		case until <= time.Minute:
			in.PublishAt = nil // now, or a moment ago: publish now
		case until > maxSchedule:
			return httpx.BadRequest("publishAt: at most 90 days ahead")
		}
	}
	after, err := m.changePostThen(r, "post.publish", `status = 'published',
		published_at = case when published_at is not null and published_at <= now() then published_at else coalesce($2, now()) end,
		notify = coalesce($3, notify)`,
		func(tx pgx.Tx, p AdminPost) error { return scheduleNotify(r.Context(), tx, p) },
		in.PublishAt, in.Notify)
	if err != nil {
		return err
	}
	return httpx.OK(w, m.withCover(r.Context(), after))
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
	return m.changePostThen(r, action, set, nil, args...)
}

// changePostThen is changePost that runs then (when not nil) inside the same transaction, after the change.
func (m *Module) changePostThen(r *http.Request, action, set string, then func(pgx.Tx, AdminPost) error, args ...any) (AdminPost, error) {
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
	if then != nil {
		if err := then(tx, after); err != nil {
			return AdminPost{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminPost{}, err
	}
	return after, nil
}

// POST /admin/v1/posts/uploads {"filename": "cover.jpg"} → {key, url}: PUT the image to url, then save key
// as the post's coverKey. jpg, png or webp.
func (m *Module) adminUploadCover(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Filename string `json:"filename"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	// Images (cover or body) and PDFs (body only: coverKeyRE keeps them off the cover).
	if ext := strings.ToLower(path.Ext(in.Filename)); !slices.Contains(coverExts, ext) && ext != ".pdf" {
		return httpx.BadRequest("upload a .jpg, .png or .webp image, or a .pdf")
	}
	key := storage.Key("posts", auth.MustFrom(r.Context()).AccountID, in.Filename)
	url, err := m.d.Storage.PresignPut(r.Context(), key, 15*time.Minute)
	if err != nil {
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", err.Error())
	}
	return httpx.OK(w, map[string]string{"key": key, "url": url})
}

// coverURLTTL: how long a cover link in a response works. Apps fetch the feed again long before.
const coverURLTTL = 12 * time.Hour

// coverURL signs a short-lived link to the cover; nil without a cover or when storage is off.
func (m *Module) coverURL(ctx context.Context, key *string) *string {
	if key == nil || *key == "" {
		return nil
	}
	u, err := m.d.Storage.PresignGet(ctx, *key, coverURLTTL)
	if err != nil {
		slog.DebugContext(ctx, "cover url", "key", *key, "err", err)
		return nil
	}
	return &u
}

func (m *Module) withCover(ctx context.Context, p AdminPost) AdminPost {
	p.CoverURL = m.coverURL(ctx, p.CoverKey)
	p.Files = m.bodyFiles(ctx, p.Body)
	return p
}

// bodyFileRE finds uploaded files in a post's markdown: images, ![Хуваарь](posts/<uuid>/<uuid>.png), and PDFs,
// [Гарын авлага](posts/<uuid>/<uuid>.pdf). The body stores keys, not links, because links expire; responses
// carry `files` (key → link) and the apps swap them in.
var bodyFileRE = regexp.MustCompile(`posts/[0-9a-f-]{36}/[0-9a-f-]{36}\.(?:jpg|jpeg|png|webp|pdf)`)

// maxBodyFiles caps the links signed for one post.
const maxBodyFiles = 30

// bodyFiles signs a short-lived link for each file key in the body. Never nil (an empty object in JSON).
func (m *Module) bodyFiles(ctx context.Context, body string) map[string]string {
	out := map[string]string{}
	for _, key := range bodyFileRE.FindAllString(body, -1) {
		if len(out) >= maxBodyFiles {
			break
		}
		if _, ok := out[key]; ok {
			continue
		}
		if u := m.coverURL(ctx, &key); u != nil {
			out[key] = *u
		}
	}
	return out
}
