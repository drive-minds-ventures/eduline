// Package files serves the internal admin file system (/admin/v1/files) backed by Postgres
// metadata and S3-compatible object storage (Cloud.mn in prod, SeaweedFS locally).
package files

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/staff"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type Module struct{ d *deps.Deps }

func New(d *deps.Deps) *Module { return &Module{d: d} }

func (m *Module) Routes(chi.Router) {}

func (m *Module) AdminRoutes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(m.withCaller)
		r.Get("/files", httpx.H(m.list))
		r.Get("/files/recipients", httpx.H(m.recipients))
		r.Get("/files/index", httpx.H(m.listIndex))
		r.Get("/files/index/filters", httpx.H(m.indexFilters))
		r.Get("/files/students", httpx.H(m.searchStudents))
		r.Get("/files/student-documents/{id}/content", httpx.H(m.studentDocContent))
		r.Get("/files/contracts/{id}/content", httpx.H(m.contractContent))
		r.Get("/files/nodes/{id}/shares", httpx.H(m.getShares))
		r.Get("/files/nodes/{id}/content", httpx.H(m.content))
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireStaff(auth.RoleConsultant, auth.RoleEditor))
			r.Post("/files/folders", httpx.H(m.createFolder))
			r.Post("/files/upload", httpx.H(m.upload))
			r.Patch("/files/nodes/{id}", httpx.H(m.updateNode))
			r.Delete("/files/nodes/{id}", httpx.H(m.deleteNode))
			r.Put("/files/nodes/{id}/shares", httpx.H(m.putShares))
		})
	})
}

type FsNode struct {
	ID              string    `json:"id"`
	ParentID        *string   `json:"parentId"`
	Kind            string    `json:"kind"`
	Name            string    `json:"name"`
	OwnerID         string    `json:"ownerId"`
	OwnerName       string    `json:"ownerName"`
	CreatedBy       string    `json:"createdBy"`
	CreatedByName   string    `json:"createdByName"`
	ContentType     *string   `json:"contentType"`
	SizeBytes       *int64    `json:"sizeBytes"`
	PreviewKind     string    `json:"previewKind"`
	Access          string    `json:"access"`
	Shared          bool      `json:"shared"`
	StudentID       *string   `json:"studentId"`
	BitrixContactID *int64    `json:"bitrixContactId"`
	SchoolKey       *string   `json:"schoolKey"`
	SchoolName      *string   `json:"schoolName"`
	StageID         *string   `json:"stageId"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

func toFsNode(n nodeRow, acc Access) FsNode {
	pk := "none"
	if n.Kind == "file" && n.ContentType != nil {
		pk = previewKindFor(*n.ContentType)
	}
	return FsNode{
		ID:              n.ID,
		ParentID:        n.ParentID,
		Kind:            n.Kind,
		Name:            n.Name,
		OwnerID:         n.OwnerID,
		OwnerName:       n.OwnerName,
		CreatedBy:       n.CreatedBy,
		CreatedByName:   n.CreatedByName,
		ContentType:     n.ContentType,
		SizeBytes:       n.SizeBytes,
		PreviewKind:     pk,
		Access:          acc.String(),
		Shared:          n.Shared,
		StudentID:       n.StudentID,
		BitrixContactID: n.BitrixContactID,
		SchoolKey:       n.SchoolKey,
		SchoolName:      n.SchoolName,
		StageID:         n.StageID,
		CreatedAt:       n.CreatedAt,
		UpdatedAt:       n.UpdatedAt,
	}
}

type listCursor struct {
	K  int    `json:"k"`
	N  string `json:"n"`
	ID string `json:"id"`
}

func parseCursor(raw string) (*listCursor, error) {
	if raw == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, httpx.BadRequest("invalid cursor")
	}
	var c listCursor
	if err := json.Unmarshal(b, &c); err != nil || (c.K != 0 && c.K != 1) {
		return nil, httpx.BadRequest("invalid cursor")
	}
	if _, err := uuid.Parse(c.ID); err != nil {
		return nil, httpx.BadRequest("invalid cursor")
	}
	return &c, nil
}

func encodeCursor(k int, lowerName, id string) string {
	b, _ := json.Marshal(listCursor{K: k, N: lowerName, ID: id})
	return base64.RawURLEncoding.EncodeToString(b)
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(s) + "%"
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (m *Module) list(w http.ResponseWriter, r *http.Request) error {
	caller := callerFrom(r.Context())
	q := r.URL.Query()
	scope := q.Get("scope")
	if scope == "" {
		scope = "mine"
	}
	if scope != "mine" && scope != "shared" && scope != "all" {
		return httpx.BadRequest("scope must be mine, shared, or all")
	}
	folderID := q.Get("folderId")
	search := strings.TrimSpace(q.Get("q"))
	limit := 100
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return httpx.BadRequest("limit must be a positive integer")
		}
		limit = min(n, 200)
	}
	cur, err := parseCursor(q.Get("cursor"))
	if err != nil {
		return err
	}

	ctx := r.Context()
	if folderID != "" {
		return m.listFolder(w, ctx, caller, folderID, search, limit, cur)
	}
	switch scope {
	case "all":
		if !(caller.isAdmin() && !caller.ViewAs) {
			return httpx.ErrForbidden
		}
		return m.listAll(w, ctx, caller, search, limit, cur)
	case "shared":
		return m.listShared(w, ctx, caller, search, limit, cur)
	default:
		return m.listMine(w, ctx, caller, search, limit, cur)
	}
}

func (m *Module) listFolder(w http.ResponseWriter, ctx context.Context, caller callerInfo, folderID, search string, limit int, cur *listCursor) error {
	folder, folderAcc, _, err := resolveNode(ctx, m.d.DB, caller, folderID)
	if err != nil {
		return err
	}
	if folder.Kind != "folder" {
		return httpx.BadRequest("folderId must refer to a folder")
	}
	bcs, err := breadcrumbsFor(ctx, m.d.DB, caller, folder.ID)
	if err != nil {
		return err
	}
	if bcs == nil {
		bcs = []Breadcrumb{}
	}

	var args []any
	args = append(args, folder.ID, caller.AccountID, caller.Reach)
	var cte, where string
	if search != "" {
		args = append(args, escapeLike(search))
		cte = `with recursive sub(id, depth) as (
			select id, 1 from app.fs_nodes where parent_id = $1 and deleted_at is null
			union all
			select c.id, s.depth + 1 from sub s join app.fs_nodes c on c.parent_id = s.id and c.deleted_at is null where s.depth < 32
		) cycle id set is_cycle using path `
		where = `n.id in (select id from sub where not is_cycle) and n.name ilike $4 escape '\'`
	} else {
		where = `n.parent_id = $1 and n.deleted_at is null`
	}
	if cur != nil {
		args = append(args, cur.K, cur.N, cur.ID)
		where += cursorCond(len(args) - 2)
	}
	args = append(args, limit+1)
	limP := len(args)

	query := cte + `select ` + nodeSelectCols + `,
		coalesce((
			select max(case when s.access = 'edit' then 2 when s.access = 'view' then 1 else 0 end)
			from app.fs_shares s
			where s.node_id = n.id and ` + shareMatchSQL("s", "$2", "$3") + `
		), 0) as direct_lvl` + nodeSelectJoins + `
		where ` + where + `
		order by (case when n.kind = 'folder' then 0 else 1 end), lower(n.name), n.id
		limit $` + strconv.Itoa(limP)

	items, next, err := m.collectListing(ctx, query, args, limit, func(n nodeRow, directLvl int) Access {
		acc := max(folderAcc, computeAccess(caller, n.OwnerID, n.OwnerActive, accessFromShareLevel(directLvl)))
		return caller.effective(acc)
	})
	if err != nil {
		return err
	}
	fNode := toFsNode(folder, folderAcc)
	return httpx.OK(w, map[string]any{
		"folder":      &fNode,
		"breadcrumbs": bcs,
		"items":       items,
		"nextCursor":  next,
		"access":      folderAcc.String(),
	})
}

func (m *Module) listMine(w http.ResponseWriter, ctx context.Context, caller callerInfo, search string, limit int, cur *listCursor) error {
	args := []any{caller.AccountID}
	where := `n.owner_id = $1 and n.deleted_at is null`
	if search != "" {
		args = append(args, escapeLike(search))
		where += ` and n.name ilike $2 escape '\'`
	} else {
		where += ` and n.parent_id is null`
	}
	if cur != nil {
		args = append(args, cur.K, cur.N, cur.ID)
		where += cursorCond(len(args) - 2)
	}
	args = append(args, limit+1)
	query := `select ` + nodeSelectCols + `, 0 as direct_lvl` + nodeSelectJoins + `
		where ` + where + `
		order by (case when n.kind = 'folder' then 0 else 1 end), lower(n.name), n.id
		limit $` + strconv.Itoa(len(args))

	items, next, err := m.collectListing(ctx, query, args, limit, func(_ nodeRow, _ int) Access {
		return caller.effective(AccessOwner)
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{
		"folder":      nil,
		"breadcrumbs": []Breadcrumb{},
		"items":       items,
		"nextCursor":  next,
		"access":      caller.effective(AccessOwner).String(),
	})
}

func (m *Module) listAll(w http.ResponseWriter, ctx context.Context, caller callerInfo, search string, limit int, cur *listCursor) error {
	args := []any{caller.AccountID, caller.Reach}
	where := `n.deleted_at is null`
	if search != "" {
		args = append(args, escapeLike(search))
		where += ` and n.name ilike $3 escape '\'`
	} else {
		where += ` and n.parent_id is null`
	}
	if cur != nil {
		args = append(args, cur.K, cur.N, cur.ID)
		where += cursorCond(len(args) - 2)
	}
	args = append(args, limit+1)
	query := `select ` + nodeSelectCols + `,
		coalesce((
			select max(case when s.access = 'edit' then 2 when s.access = 'view' then 1 else 0 end)
			from app.fs_shares s
			where s.node_id = n.id and ` + shareMatchSQL("s", "$1", "$2") + `
		), 0) as direct_lvl` + nodeSelectJoins + `
		where ` + where + `
		order by (case when n.kind = 'folder' then 0 else 1 end), lower(n.name), n.id
		limit $` + strconv.Itoa(len(args))

	items, next, err := m.collectListing(ctx, query, args, limit, func(n nodeRow, directLvl int) Access {
		return computeAccess(caller, n.OwnerID, n.OwnerActive, accessFromShareLevel(directLvl))
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{
		"folder":      nil,
		"breadcrumbs": []Breadcrumb{},
		"items":       items,
		"nextCursor":  next,
		"access":      caller.effective(AccessOwner).String(),
	})
}

func (m *Module) listShared(w http.ResponseWriter, ctx context.Context, caller callerInfo, search string, limit int, cur *listCursor) error {
	args := []any{caller.AccountID, caller.Reach}
	var cte, where string
	if search != "" {
		args = append(args, escapeLike(search))
		cte = `with recursive matched(id, lvl) as (
			select n.id, max(case when s.access = 'edit' then 2 else 1 end)
			from app.fs_nodes n
			join app.fs_shares s on s.node_id = n.id
			where n.deleted_at is null and n.owner_id <> $1::uuid and ` + shareMatchSQL("s", "$1", "$2") + `
			group by n.id
		),
		vis(id, lvl, depth) as (
			select id, lvl, 0 from matched
			union all
			select c.id, v.lvl, v.depth + 1
			from vis v
			join app.fs_nodes c on c.parent_id = v.id and c.deleted_at is null
			where v.depth < 32
		) cycle id set is_cycle using path,
		best as (
			select id, max(lvl) as lvl from vis where not is_cycle group by id
		) `
		where = `n.deleted_at is null and n.name ilike $3 escape '\'`
	} else {
		cte = `with recursive matched(id, parent_id, lvl) as (
			select n.id, n.parent_id, max(case when s.access = 'edit' then 2 else 1 end)
			from app.fs_nodes n
			join app.fs_shares s on s.node_id = n.id
			where n.deleted_at is null and n.owner_id <> $1::uuid and ` + shareMatchSQL("s", "$1", "$2") + `
			group by n.id, n.parent_id
		),
		anc(start_id, id, parent_id, depth) as (
			select m.id, p.id, p.parent_id, 1
			from matched m
			join app.fs_nodes p on p.id = m.parent_id and p.deleted_at is null
			union all
			select a.start_id, p.id, p.parent_id, a.depth + 1
			from anc a
			join app.fs_nodes p on p.id = a.parent_id and p.deleted_at is null
			where a.depth < 32
		) cycle start_id, id set is_cycle using path,
		best as (
			select m.id, m.lvl
			from matched m
			where not exists (
				select 1 from anc a
				where a.start_id = m.id and not a.is_cycle
					and exists (select 1 from matched pm where pm.id = a.id)
			)
		) `
		where = `n.deleted_at is null`
	}
	if cur != nil {
		args = append(args, cur.K, cur.N, cur.ID)
		where += cursorCond(len(args) - 2)
	}
	args = append(args, limit+1)
	query := cte + `select ` + nodeSelectCols + `, b.lvl as direct_lvl` + nodeSelectJoins + `
		join best b on b.id = n.id
		where ` + where + `
		order by (case when n.kind = 'folder' then 0 else 1 end), lower(n.name), n.id
		limit $` + strconv.Itoa(len(args))

	items, next, err := m.collectListing(ctx, query, args, limit, func(n nodeRow, lvl int) Access {
		return computeAccess(caller, n.OwnerID, n.OwnerActive, accessFromShareLevel(lvl))
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{
		"folder":      nil,
		"breadcrumbs": []Breadcrumb{},
		"items":       items,
		"nextCursor":  next,
		"access":      AccessView.String(),
	})
}

func cursorCond(startParam int) string {
	k := "$" + strconv.Itoa(startParam)
	nm := "$" + strconv.Itoa(startParam+1)
	id := "$" + strconv.Itoa(startParam+2)
	return ` and ((case when n.kind = 'folder' then 0 else 1 end), lower(n.name), n.id) > (` + k + `, ` + nm + `, ` + id + `::uuid)`
}

func (m *Module) collectListing(ctx context.Context, query string, args []any, limit int, accessFn func(nodeRow, int) Access) ([]FsNode, string, error) {
	rows, err := m.d.DB.Query(ctx, query, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()

	items := []FsNode{}
	for rows.Next() {
		var n nodeRow
		var lvl int
		if err := rows.Scan(
			&n.ID, &n.ParentID, &n.Kind, &n.OwnerID, &n.OwnerName,
			&n.CreatedBy, &n.CreatedByName, &n.Name, &n.ObjectKey,
			&n.ContentType, &n.SizeBytes,
			&n.StudentID, &n.BitrixContactID, &n.SchoolKey, &n.SchoolName, &n.StageID,
			&n.CreatedAt, &n.UpdatedAt,
			&n.Shared, &n.OwnerActive, &lvl,
		); err != nil {
			return nil, "", err
		}
		items = append(items, toFsNode(n, accessFn(n, lvl)))
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(items) > limit {
		last := items[limit-1]
		k := 1
		if last.Kind == "folder" {
			k = 0
		}
		next = encodeCursor(k, strings.ToLower(last.Name), last.ID)
		items = items[:limit]
	}
	return items, next, nil
}

func (m *Module) recipients(w http.ResponseWriter, r *http.Request) error {
	rows, err := m.d.DB.Query(r.Context(), `
		select a.id::text,
			coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1)),
			coalesce(a.email, ''),
			s.teams
		from app.staff_members s
		join app.accounts a on a.id = s.account_id
		where s.active = true and a.deleted_at is null
		order by 2, 3`)
	if err != nil {
		return err
	}
	defer rows.Close()

	type user struct {
		ID    string   `json:"id"`
		Name  string   `json:"name"`
		Email string   `json:"email"`
		Teams []string `json:"teams"`
	}
	users := []user{}
	outsider := crm.KTOutsider(callerFrom(r.Context()).Persona)
	for rows.Next() {
		var u user
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.Teams); err != nil {
			return err
		}
		if outsider {
			u.Email = "" // names are enough to give an Eduline person a file
		}
		if u.Teams == nil {
			u.Teams = []string{}
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"users": users, "teams": staff.Teams})
}
