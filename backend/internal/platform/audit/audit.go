// Package audit writes and reads app.audit_log: who did what, for the staff dashboard's log and
// for admin actions. Rows are never edited.
//
// target names what was touched: "crm:<entityTypeId>:<itemId>" for a Bitrix24 record,
// "staff:<accountId>", "post:<id>", "school:<key>" and so on. data holds the details
// (before/after changes, the view-as label, whether the write went through the person's own Bitrix24 sign-in).
package audit

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Log adds one row. actorID may be empty for system actions.
func Log(ctx context.Context, db execer, actorID, action, target string, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if data == nil {
		raw = []byte("{}")
	}
	var actor any
	if actorID != "" {
		actor = actorID
	}
	_, err = db.Exec(ctx, `insert into app.audit_log (actor_id, action, target, data) values ($1, $2, $3, $4)`,
		actor, action, target, raw)
	return err
}

type Entry struct {
	ID         int64           `json:"id"`
	At         time.Time       `json:"at"`
	ActorID    *string         `json:"actorId"`
	ActorEmail string          `json:"actorEmail"`
	ActorName  string          `json:"actorName"`
	Action     string          `json:"action"`
	Target     string          `json:"target"`
	Data       json.RawMessage `json:"data"`
}

type Filter struct {
	ActorID      string // exact account id
	Target       string // exact target, or a prefix ending in ":" (e.g. "crm:2:")
	ActionPrefix string // e.g. "staff."
	Before       int64  // id cursor: rows older than this
	Limit        int    // 1..500, default 100
}

// List returns the newest rows first.
func List(ctx context.Context, db querier, f Filter) ([]Entry, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	rows, err := db.Query(ctx, `
		select l.id, l.created_at, l.actor_id::text, coalesce(a.email, ''), coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1)),
		       l.action, coalesce(l.target, ''), l.data
		from app.audit_log l
		left join app.accounts a on a.id = l.actor_id
		left join app.staff_members s on s.account_id = l.actor_id
		where ($1 = '' or l.actor_id::text = $1)
		  and ($2 = '' or l.target = $2 or (right($2, 1) = ':' and l.target like $2 || '%'))
		  and ($3 = '' or l.action like $3 || '%')
		  and ($4 = 0 or l.id < $4)
		order by l.id desc
		limit $5`, f.ActorID, f.Target, f.ActionPrefix, f.Before, f.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Entry, error) {
		var e Entry
		err := row.Scan(&e.ID, &e.At, &e.ActorID, &e.ActorEmail, &e.ActorName, &e.Action, &e.Target, &e.Data)
		return e, err
	})
}
