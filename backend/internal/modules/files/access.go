package files

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type Access int

const (
	AccessNone Access = iota
	AccessView
	AccessEdit
	AccessOwner
)

func (a Access) String() string {
	switch a {
	case AccessOwner:
		return "owner"
	case AccessEdit:
		return "edit"
	case AccessView:
		return "view"
	default:
		return "none"
	}
}

type callerInfo struct {
	AccountID     string
	StaffRole     auth.StaffRole
	DashboardRole string
	Teams         []string
	Reach         []string // Teams for matching shares, with "*" (all staff) for everyone but KT's own people
	ViewAs        bool
	Actual        crm.Actual
	Persona       crm.Persona
}

func (c callerInfo) isAdmin() bool {
	return c.StaffRole == auth.RoleAdmin || c.DashboardRole == "admin"
}
func (c callerInfo) isViewer() bool { return c.StaffRole == auth.RoleViewer }

func (c callerInfo) effective(a Access) Access {
	if c.isViewer() && a > AccessView {
		return AccessView
	}
	return a
}

type callerCtxKey struct{}

func callerFrom(ctx context.Context) callerInfo {
	c, _ := ctx.Value(callerCtxKey{}).(callerInfo)
	return c
}

// shareMatchSQL builds the SQL predicate matching shares granted directly to the user, any of their teams, or all staff
// (teamsParam is callerInfo.Reach).
func shareMatchSQL(alias, acctParam, teamsParam string) string {
	return fmt.Sprintf(`((%s.target_kind = 'user' and %s.target_id = %s::text) or (%s.target_kind = 'team' and %s.target_id = any(%s::text[])) or (%s.target_kind = 'all' and %s.target_id = '*' and '*' = any(%s::text[])))`,
		alias, alias, acctParam, alias, alias, teamsParam, alias, alias, teamsParam)
}

func (m *Module) callerOf(r *http.Request) (callerInfo, error) {
	actual, persona, err := crm.LoadPersona(r.Context(), m.d.DB, r)
	if err != nil {
		return callerInfo{}, err
	}
	teams := actual.Teams
	dashRole := string(actual.Role)
	viewAs := persona.ViewAs != nil
	if viewAs {
		teams = persona.Teams
		dashRole = string(persona.Role)
	}
	if teams == nil {
		teams = []string{}
	}
	reach := slices.Clone(teams)
	if !crm.KTOutsider(persona) { // "all staff" means Eduline's: KT's own people get what is given to them or to KT
		reach = append(reach, "*")
	}
	return callerInfo{
		AccountID:     actual.AccountID,
		StaffRole:     actual.AppRole,
		DashboardRole: dashRole,
		Teams:         teams,
		Reach:         reach,
		ViewAs:        viewAs,
		Actual:        actual,
		Persona:       persona,
	}, nil
}

func (m *Module) withCaller(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := m.callerOf(r)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), callerCtxKey{}, c)))
	})
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

type nodeRow struct {
	ID              string
	ParentID        *string
	Kind            string
	OwnerID         string
	OwnerName       string
	CreatedBy       string
	CreatedByName   string
	Name            string
	ObjectKey       *string
	ContentType     *string
	SizeBytes       *int64
	StudentID       *string
	BitrixContactID *int64
	SchoolKey       *string
	SchoolName      *string
	StageID         *string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Shared          bool
	OwnerActive     bool
}

const nodeSelectCols = `
	n.id::text, n.parent_id::text, n.kind, n.owner_id::text,
	coalesce(nullif(os.display_name, ''), split_part(coalesce(oa.email, ''), '@', 1)),
	n.created_by::text,
	coalesce(nullif(cs.display_name, ''), split_part(coalesce(ca.email, ''), '@', 1)),
	n.name, n.object_key, n.content_type, n.size_bytes,
	n.student_id::text, n.bitrix_contact_id, n.school_key, n.school_name, n.stage_id,
	n.created_at, n.updated_at,
	exists(select 1 from app.fs_shares sh where sh.node_id = n.id),
	coalesce(os.active and oa.deleted_at is null, false)`

const nodeSelectJoins = `
	from app.fs_nodes n
	join app.accounts oa on oa.id = n.owner_id
	left join app.staff_members os on os.account_id = n.owner_id
	join app.accounts ca on ca.id = n.created_by
	left join app.staff_members cs on cs.account_id = n.created_by`

func scanNodeRow(row pgx.Row) (nodeRow, error) {
	var n nodeRow
	err := row.Scan(
		&n.ID, &n.ParentID, &n.Kind, &n.OwnerID, &n.OwnerName,
		&n.CreatedBy, &n.CreatedByName, &n.Name, &n.ObjectKey,
		&n.ContentType, &n.SizeBytes,
		&n.StudentID, &n.BitrixContactID, &n.SchoolKey, &n.SchoolName, &n.StageID,
		&n.CreatedAt, &n.UpdatedAt,
		&n.Shared, &n.OwnerActive,
	)
	return n, err
}

func lockOwnerTree(ctx context.Context, tx pgx.Tx, ownerID string) error {
	_, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('fs_tree'), hashtext($1))`, ownerID)
	return err
}

func accessFromShareLevel(level int) Access {
	switch level {
	case 2:
		return AccessEdit
	case 1:
		return AccessView
	default:
		return AccessNone
	}
}

func computeAccess(caller callerInfo, ownerID string, ownerActive bool, share Access) Access {
	acc := share
	if caller.AccountID == ownerID {
		acc = AccessOwner
	}
	// shortcut: admins can view all files regardless of owner/shares; remove when private isolation is enforced
	if caller.isAdmin() && !caller.ViewAs {
		if !ownerActive && caller.StaffRole == auth.RoleAdmin {
			acc = max(acc, AccessOwner)
		} else {
			acc = max(acc, AccessView)
		}
	}
	return caller.effective(acc)
}

func resolveNode(ctx context.Context, q querier, caller callerInfo, nodeID string) (nodeRow, Access, Access, error) {
	if _, err := uuid.Parse(nodeID); err != nil {
		return nodeRow{}, AccessNone, AccessNone, httpx.ErrNotFound
	}
	n, err := scanNodeRow(q.QueryRow(ctx, `select `+nodeSelectCols+nodeSelectJoins+` where n.id = $1 and n.deleted_at is null`, nodeID))
	if db.IsNoRows(err) {
		return nodeRow{}, AccessNone, AccessNone, httpx.ErrNotFound
	}
	if err != nil {
		return nodeRow{}, AccessNone, AccessNone, err
	}

	var nodeLevel, parentLevel int
	err = q.QueryRow(ctx, `
		with recursive anc(id, parent_id, depth) as (
			select n.id, n.parent_id, 0
			from app.fs_nodes n
			where n.id = $1 and n.deleted_at is null
			union all
			select p.id, p.parent_id, a.depth + 1
			from anc a
			join app.fs_nodes p on p.id = a.parent_id and p.deleted_at is null
			where a.depth < 32
		) cycle id set is_cycle using path
		select
			coalesce(max(case when s.access = 'edit' then 2 when s.access = 'view' then 1 else 0 end), 0),
			coalesce(max(case when a.depth > 0 then (case when s.access = 'edit' then 2 when s.access = 'view' then 1 else 0 end) else 0 end), 0)
		from anc a
		join app.fs_shares s on s.node_id = a.id
		where not a.is_cycle and `+shareMatchSQL("s", "$2", "$3"), n.ID, caller.AccountID, caller.Reach).Scan(&nodeLevel, &parentLevel)
	if err != nil {
		return nodeRow{}, AccessNone, AccessNone, err
	}

	acc := computeAccess(caller, n.OwnerID, n.OwnerActive, accessFromShareLevel(nodeLevel))
	if acc == AccessNone {
		return nodeRow{}, AccessNone, AccessNone, httpx.ErrNotFound
	}
	parentAcc := AccessNone
	if n.ParentID != nil {
		parentAcc = computeAccess(caller, n.OwnerID, n.OwnerActive, accessFromShareLevel(parentLevel))
	}
	return n, acc, parentAcc, nil
}

func canMutateNode(acc, parentAcc Access, hasParent bool) bool {
	return acc == AccessOwner || (hasParent && parentAcc >= AccessEdit)
}

type Breadcrumb struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// breadcrumbsFor returns visible ancestors ordered root -> folder, stopping above the highest
// ancestor the caller can access so private parent folder names are never leaked.
func breadcrumbsFor(ctx context.Context, q querier, caller callerInfo, folderID string) ([]Breadcrumb, error) {
	rows, err := q.Query(ctx, `
		with recursive anc(id, parent_id, name, owner_id, depth) as (
			select n.id, n.parent_id, n.name, n.owner_id, 0
			from app.fs_nodes n
			where n.id = $1 and n.deleted_at is null
			union all
			select p.id, p.parent_id, p.name, p.owner_id, a.depth + 1
			from anc a
			join app.fs_nodes p on p.id = a.parent_id and p.deleted_at is null
			where a.depth < 32
		) cycle id set is_cycle using path
		select a.id::text, a.name, a.owner_id::text,
			coalesce(os.active and oa.deleted_at is null, false),
			coalesce((
				select max(case when s.access = 'edit' then 2 when s.access = 'view' then 1 else 0 end)
				from app.fs_shares s
				where s.node_id = a.id and `+shareMatchSQL("s", "$2", "$3")+`
			), 0)
		from anc a
		join app.accounts oa on oa.id = a.owner_id
		left join app.staff_members os on os.account_id = a.owner_id
		where not a.is_cycle
		order by a.depth desc`, folderID, caller.AccountID, caller.Reach)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type entry struct {
		bc  Breadcrumb
		acc Access
	}
	var all []entry
	for rows.Next() {
		var bc Breadcrumb
		var ownerID string
		var ownerActive bool
		var shareLevel int
		if err := rows.Scan(&bc.ID, &bc.Name, &ownerID, &ownerActive, &shareLevel); err != nil {
			return nil, err
		}
		all = append(all, entry{bc: bc, acc: computeAccess(caller, ownerID, ownerActive, accessFromShareLevel(shareLevel))})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Drop leading inaccessible ancestors; access on an ancestor covers all descendants below it.
	start := len(all)
	for i := range all {
		if all[i].acc != AccessNone {
			start = i
			break
		}
	}
	out := make([]Breadcrumb, 0, len(all)-start)
	for i := start; i < len(all); i++ {
		out = append(out, all[i].bc)
	}
	return out, nil
}
