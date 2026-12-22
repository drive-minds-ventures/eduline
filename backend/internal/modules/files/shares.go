package files

import (
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/staff"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type Share struct {
	TargetKind string  `json:"targetKind"`
	TargetID   string  `json:"targetId"`
	TargetName *string `json:"targetName"`
	Access     string  `json:"access"`
}

type shareInput struct {
	TargetKind string `json:"targetKind"`
	TargetID   string `json:"targetId"`
	Access     string `json:"access"`
}

func queryShares(r *http.Request, q querier, nodeID string) ([]Share, error) {
	rows, err := q.Query(r.Context(), `
		select sh.target_kind, sh.target_id,
			case
				when sh.target_kind = 'user' then coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1))
				else null
			end,
			sh.access
		from app.fs_shares sh
		left join app.accounts a on sh.target_kind = 'user' and a.id::text = sh.target_id
		left join app.staff_members s on sh.target_kind = 'user' and s.account_id = a.id
		where sh.node_id = $1
		order by sh.target_kind, sh.target_id`, nodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Share{}
	for rows.Next() {
		var s Share
		if err := rows.Scan(&s.TargetKind, &s.TargetID, &s.TargetName, &s.Access); err != nil {
			return nil, err
		}
		items = append(items, s)
	}
	return items, rows.Err()
}

func (m *Module) getShares(w http.ResponseWriter, r *http.Request) error {
	caller := callerFrom(r.Context())
	node, acc, _, err := resolveNode(r.Context(), m.d.DB, caller, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if acc != AccessOwner && !(caller.isAdmin() && !caller.ViewAs) {
		return httpx.ErrForbidden
	}
	items, err := queryShares(r, m.d.DB, node.ID)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items})
}

func (m *Module) putShares(w http.ResponseWriter, r *http.Request) error {
	caller := callerFrom(r.Context())
	node, acc, _, err := resolveNode(r.Context(), m.d.DB, caller, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if acc != AccessOwner {
		return httpx.ErrForbidden
	}
	var in struct {
		Items []shareInput `json:"items"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Items == nil {
		return httpx.BadRequest("items is required")
	}

	seen := map[string]bool{}
	var userIDs []string
	for i := range in.Items {
		s := &in.Items[i]
		if s.Access != "view" && s.Access != "edit" {
			return httpx.BadRequest("access must be view or edit")
		}
		switch s.TargetKind {
		case "all":
			if s.TargetID != "*" {
				return httpx.BadRequest("targetId for all must be *")
			}
		case "team":
			if !slices.Contains(staff.Teams, s.TargetID) {
				return httpx.BadRequest("unknown team: " + s.TargetID)
			}
		case "user":
			u, err := uuid.Parse(s.TargetID)
			if err != nil {
				return httpx.BadRequest("invalid user targetId")
			}
			s.TargetID = u.String()
			if s.TargetID == node.OwnerID {
				return httpx.BadRequest("cannot share a node with its own owner")
			}
			userIDs = append(userIDs, s.TargetID)
		default:
			return httpx.BadRequest("targetKind must be team, user, or all")
		}
		dupKey := s.TargetKind + ":" + s.TargetID
		if seen[dupKey] {
			return httpx.BadRequest("duplicate share target: " + dupKey)
		}
		seen[dupKey] = true
	}

	ctx := r.Context()
	if len(userIDs) > 0 {
		var validCount int
		if err := m.d.DB.QueryRow(ctx, `
			select count(*)
			from app.staff_members s
			join app.accounts a on a.id = s.account_id
			where s.account_id = any($1::uuid[]) and s.active = true and a.deleted_at is null`, userIDs).Scan(&validCount); err != nil {
			return err
		}
		if validCount != len(userIDs) {
			return httpx.BadRequest("one or more target users are not active staff")
		}
	}

	var items []Share
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := lockOwnerTree(ctx, tx, node.OwnerID); err != nil {
			return err
		}
		var live bool
		if err := tx.QueryRow(ctx, `select exists(select 1 from app.fs_nodes where id = $1 and deleted_at is null)`, node.ID).Scan(&live); err != nil {
			return err
		}
		if !live {
			return httpx.ErrNotFound
		}
		if _, err := tx.Exec(ctx, `delete from app.fs_shares where node_id = $1`, node.ID); err != nil {
			return err
		}
		for _, s := range in.Items {
			if _, err := tx.Exec(ctx, `
				insert into app.fs_shares (node_id, target_kind, target_id, access, granted_by)
				values ($1, $2, $3, $4, $5)`, node.ID, s.TargetKind, s.TargetID, s.Access, caller.AccountID); err != nil {
				return err
			}
		}
		if err := audit.Log(ctx, tx, caller.AccountID, "fs.node.share", "fs:"+node.ID, map[string]any{"count": len(in.Items)}); err != nil {
			return err
		}
		var err error
		items, err = queryShares(r, tx, node.ID)
		return err
	}); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items})
}
