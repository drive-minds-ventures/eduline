// Package changereq keeps changes a consultant suggests until a manager or an admin approves them (app.change_requests).
// The module that owns the data calls Create; modules/settings lists and decides them, and calls the owner's Apply in
// the same transaction as the decision.
package changereq

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
)

// Request is one suggested change.
type Request struct {
	Kind   string
	Target string
	Title  string // what the person deciding reads, in Mongolian
	Team   string // whose managers decide; "" = any consultant team's manager
	Before any
	After  any
	Note   string
}

// Kind is how one sort of change is decided and made.
type Kind struct {
	// AdminOnly: only a dashboard admin approves (e.g. a D4 school's visa type).
	AdminOnly bool
	// Apply makes the change. by is the account that approved it. An *httpx.Error it returns is shown to them, and
	// nothing is saved.
	Apply func(ctx context.Context, tx pgx.Tx, target string, after json.RawMessage, by string) error
}

// Create saves the request in the caller's transaction. A pending one by the same person about the same thing is replaced.
func Create(ctx context.Context, tx pgx.Tx, by string, r Request) (string, error) {
	before, err := json.Marshal(r.Before)
	if err != nil {
		return "", err
	}
	after, err := json.Marshal(r.After)
	if err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `update app.change_requests set status = 'withdrawn', decided_at = now(), decided_by = $1
		where status = 'pending' and requested_by = $1 and kind = $2 and target = $3`, by, r.Kind, r.Target); err != nil {
		return "", err
	}
	var id string
	if err := tx.QueryRow(ctx, `insert into app.change_requests (kind, target, title, team, before, after, note, requested_by)
		values ($1, $2, $3, $4, $5, $6, $7, $8) returning id::text`, r.Kind, r.Target, r.Title, r.Team, before, after, r.Note, by).Scan(&id); err != nil {
		return "", err
	}
	return id, audit.Log(ctx, tx, by, "change.request", "change:"+id, map[string]any{"kind": r.Kind, "target": r.Target, "title": r.Title})
}
