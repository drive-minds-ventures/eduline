package crmsync

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
)

// The contacts copied before we kept their Never fields (app.crm_secrets) get them once, read alone (ID and the two
// numbers, 2,500 contacts a request); the progress is kept in app.crm_reference under secretsKey so a run that stops
// goes on where it was. Contacts read since then have them already (read.go).

const secretsKey = "secrets:backfill" // {"after": <last contact id done>, "done": true}

var neverContact = []string{"UF_CRM_1779882720", "UF_CRM_1779882735"}

func (s *Sync) backfillSecrets(ctx context.Context, deadline time.Time) error {
	if s.secrets == nil {
		return nil
	}
	var progress struct {
		After int64 `json:"after"`
		Done  bool  `json:"done"`
	}
	var raw []byte
	err := s.d.DB.QueryRow(ctx, `select data from app.crm_reference where key = $1`, secretsKey).Scan(&raw)
	if err != nil && !db.IsNoRows(err) {
		return err
	}
	if raw != nil {
		if err := json.Unmarshal(raw, &progress); err != nil {
			return err
		}
	}
	if progress.Done {
		return nil
	}
	for !time.Now().After(deadline) {
		var ids []int64
		rows, err := s.d.DB.Query(ctx, `select id from app.crm_records where entity_type_id = $1 and id > $2 and deleted_at is null
			order by id limit 2500`, contact, progress.After)
		if err != nil {
			return err
		}
		ids, err = pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			progress.Done = true
		} else if err := s.readSecrets(ctx, ids); err != nil {
			return err
		} else {
			progress.After = ids[len(ids)-1]
		}
		b, _ := json.Marshal(progress)
		if _, err := s.d.DB.Exec(ctx, `insert into app.crm_reference (key, data) values ($1, $2)
			on conflict (key) do update set data = excluded.data, synced_at = now()`, secretsKey, b); err != nil {
			return err
		}
		if progress.Done {
			return nil
		}
	}
	return nil
}

// readSecrets reads these contacts' Never fields and keeps them sealed. A contact that has none loses what we had.
func (s *Sync) readSecrets(ctx context.Context, ids []int64) error {
	cmds := map[string]bitrix.Cmd{}
	for part := range slices.Chunk(ids, 50) {
		cmds[fmt.Sprintf("s%d", part[0])] = bitrix.Cmd{Method: "crm.contact.list", Params: map[string]any{
			"filter": map[string]any{"@ID": part}, "select": append([]string{"ID"}, neverContact...)}}
	}
	res, err := s.d.Bitrix.Batch(ctx, cmds)
	if err != nil {
		return err
	}
	var gotIDs, sealedIDs []int64
	var codes []string
	var sealed [][]byte
	for k := range cmds {
		if msg := res.Errors[k]; msg != "" {
			return fmt.Errorf("secrets: %s", msg)
		}
		var list []map[string]json.RawMessage
		if err := json.Unmarshal(res.Results[k], &list); err != nil {
			return err
		}
		for _, c := range list {
			id, err := strconv.ParseInt(string(trimQuotes(c["ID"])), 10, 64)
			if err != nil {
				continue
			}
			gotIDs = append(gotIDs, id)
			for _, code := range neverContact {
				if v := c[code]; keepSecret(v) {
					sealedIDs, codes = append(sealedIDs, id), append(codes, code)
					sealed = append(sealed, s.secrets.Seal(v, crm.SecretAD(contact, id, code)))
				}
			}
		}
	}
	slices.Sort(gotIDs)
	return pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from app.crm_secrets where entity_type_id = $1 and id = any($2) and not ours`, contact, gotIDs); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into app.crm_secrets (entity_type_id, id, field, sealed)
			select $1, r.id, r.field, r.sealed from unnest($2::bigint[], $3::text[], $4::bytea[]) as r (id, field, sealed)
			on conflict (entity_type_id, id, field) do update set sealed = excluded.sealed, updated_at = now() where not app.crm_secrets.ours`,
			contact, sealedIDs, codes, sealed)
		return err
	})
}

// keepSecret: a Never field's value worth keeping (not empty).
func keepSecret(v json.RawMessage) bool {
	switch string(v) {
	case "", "null", `""`, "[]", "false":
		return false
	}
	return true
}

func trimQuotes(b json.RawMessage) []byte {
	if len(b) >= 2 && b[0] == '"' && b[len(b)-1] == '"' {
		return b[1 : len(b)-1]
	}
	return b
}
