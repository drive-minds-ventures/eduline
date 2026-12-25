// Package content — Module 6: blog/news/KT feed with visibility rules, admin editor. Owner: Murun.
// Visibility: posts.group_ids (empty = all groups); posts.requires_contract (KT) only for students with
// students.contract_signed_at set; posts.show_to: students, guardians or both. News from before the reader registered
// isn't listed (sinceJoined).
package content

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type Module struct {
	d      *deps.Deps
	notify Notifier // sends a post's push when it goes live (push.go); nil sends none
}

func New(d *deps.Deps, n Notifier) *Module { return &Module{d: d, notify: n} }

func (m *Module) Routes(r chi.Router) {
	r.Get("/feed", httpx.H(m.feed)) // ?kind=blog|news|kt
	r.Get("/posts/{id}", httpx.H(m.post))
}

func (m *Module) AdminRoutes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(crm.PostsAccess(m.d.DB)) // editors and managers
		r.Get("/posts", httpx.H(m.adminListPosts))
		r.Post("/posts", httpx.H(m.adminCreatePost))
		r.Post("/posts/uploads", httpx.H(m.adminUploadCover))
		r.Patch("/posts/{id}", httpx.H(m.adminPatchPost))
		r.Post("/posts/{id}/publish", httpx.H(m.adminPublishPost))
		r.Delete("/posts/{id}", httpx.H(m.adminArchivePost))
	})
}

// visible is the one visibility rule; $1 = account id. A post for every group without the contract rule is
// for everyone signed in. Otherwise the reader must be a student who fits it (their group; a signed contract
// for KT content), or the active guardian of one: a guardian sees what any of their children sees. show_to narrows it
// to students or to guardians.
const visible = `
	p.status = 'published' and p.published_at <= now()
	and (p.show_to = 'all' or p.show_to = (
	      select case a.kind when 'student' then 'students' when 'guardian' then 'guardians' end
	      from app.accounts a where a.id = $1))
	and ((cardinality(p.group_ids) = 0 and not p.requires_contract) or exists (
	      select 1 from app.students s
	      where (s.account_id = $1 or s.account_id in (
	              select g.student_id from app.guardian_links g where g.guardian_id = $1 and g.status = 'active'))
	        and (cardinality(p.group_ids) = 0 or exists (
	              select 1 from app.student_programs sp
	              where sp.student_id = s.account_id and sp.status = 'active' and sp.group_id = any(p.group_ids)))
	        and (not p.requires_contract or s.contract_signed_at is not null)))`

// sinceJoined keeps old news out of a new account's feed: an announcement from before the reader registered was never
// meant for them. Blog and KT posts are guides, useful to a new reader whatever their date, so they always show. News
// the reader opened anyway (from a link) stays. It refers to the post as p and the reader's account as a. It is about
// the list only: GET /v1/posts/{id} still opens an older post, so links to it work.
const sinceJoined = `(p.kind <> 'news' or p.published_at is null or p.published_at >= a.created_at
	or exists (select 1 from app.post_reads pr where pr.post_id = p.id and pr.account_id = a.id))`

func (m *Module) feed(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	kind := r.URL.Query().Get("kind")
	page := httpx.PageFrom(r)
	rows, err := m.d.DB.Query(r.Context(), `
		select p.id, p.kind, p.title, p.summary, p.cover_key, p.published_at from app.posts p
		where `+visible+` and ($2 = '' or p.kind = $2)
		  and exists (select 1 from app.accounts a where a.id = $1 and `+sinceJoined+`)
		order by p.published_at desc limit $3`, p.AccountID, kind, page.Limit)
	if err != nil {
		return err
	}
	defer rows.Close()
	type item struct {
		ID          string  `json:"id"`
		Kind        string  `json:"kind"`
		Title       string  `json:"title"`
		Summary     string  `json:"summary"`
		CoverKey    *string `json:"coverKey"`
		CoverURL    *string `json:"coverUrl"` // short-lived link to the image; null without a cover
		PublishedAt any     `json:"publishedAt"`
	}
	items := []item{}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ID, &it.Kind, &it.Title, &it.Summary, &it.CoverKey, &it.PublishedAt); err != nil {
			return err
		}
		it.CoverURL = m.coverURL(r.Context(), it.CoverKey)
		items = append(items, it)
	}
	return httpx.OK(w, map[string]any{"items": items})
}

func (m *Module) post(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var out map[string]any
	err := m.d.DB.QueryRow(r.Context(), `
		select jsonb_build_object('id', p.id, 'kind', p.kind, 'title', p.title, 'summary', p.summary, 'body', p.body,
		  'coverKey', p.cover_key, 'publishedAt', p.published_at)
		from app.posts p where p.id::text = $2 and `+visible, p.AccountID, chi.URLParam(r, "id")).Scan(&out)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	// The first time a student or guardian opens it counts as a read (the dashboard shows how many opened it).
	if p.Kind == auth.KindStudent || p.Kind == auth.KindGuardian {
		if _, err := m.d.DB.Exec(r.Context(), `insert into app.post_reads (post_id, account_id) values ($1, $2)
			on conflict do nothing`, out["id"], p.AccountID); err != nil {
			return err
		}
	}
	key, _ := out["coverKey"].(string)
	out["coverUrl"] = m.coverURL(r.Context(), &key)
	body, _ := out["body"].(string)
	out["files"] = m.bodyFiles(r.Context(), body)
	return httpx.OK(w, out)
}
