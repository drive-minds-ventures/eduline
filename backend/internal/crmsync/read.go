package crmsync

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
)

// listCmd lists ids and update times. Contacts too: crm.contact.list's own DATE_MODIFY filter reads the time zone
// differently and misses changes.
func listCmd(et int, filter map[string]any, start int) bitrix.Cmd {
	p := map[string]any{"entityTypeId": et, "select": []string{"id", "updatedTime"}, "order": map[string]string{"id": "ASC"}, "start": start}
	if f := copied(et, filter); len(f) > 0 { // Bitrix24 refuses an empty one
		p["filter"] = f
	}
	return bitrix.Cmd{Method: "crm.item.list", Params: p}
}

// copied narrows a filter to the records we copy: no Customer Center deals.
func copied(et int, filter map[string]any) map[string]any {
	out := map[string]any{}
	maps.Copy(out, filter)
	if et == deal {
		out["!categoryId"] = bitrix.PipelineCustomerCenter
	}
	return out
}

func addPage(res bitrix.BatchResult, key string, into map[int64]time.Time) error {
	if msg := res.Errors[key]; msg != "" {
		return errors.New(msg)
	}
	var page struct {
		Items []struct {
			ID          int64     `json:"id"`
			UpdatedTime time.Time `json:"updatedTime"`
		} `json:"items"`
	}
	if err := json.Unmarshal(res.Results[key], &page); err != nil {
		return fmt.Errorf("list: %w", err)
	}
	for _, x := range page.Items {
		into[x.ID] = x.UpdatedTime
	}
	return nil
}

// list is the id and update time of every matching record (2,500 per request).
func (s *Sync) list(ctx context.Context, et int, filter map[string]any) (map[int64]time.Time, error) {
	out := map[int64]time.Time{}
	total := 1 // the first answer says how many there are
	for start := 0; start < total; {
		cmds := map[string]bitrix.Cmd{}
		for n := 0; n < 50 && start < total; n++ {
			cmds[fmt.Sprintf("p%d", start)] = listCmd(et, filter, start)
			start += pageSize
		}
		res, err := s.d.Bitrix.Batch(ctx, cmds)
		if err != nil {
			return nil, err
		}
		for k := range cmds {
			if err := addPage(res, k, out); err != nil {
				return nil, err
			}
			total = max(total, res.Totals[k])
		}
	}
	return out, nil
}

// read copies these records (at most readSize) as they are in Bitrix24 now. One it doesn't return is gone, or is a
// deal that moved to the Customer Center.
func (s *Sync) read(ctx context.Context, et int, ids []int64) error {
	started := time.Now()
	// Bitrix24 knows our records by its own numbers; ours it hasn't made yet aren't asked for.
	ids, err := s.bitrixSide(ctx, ids)
	if err != nil || len(ids) == 0 {
		return err
	}
	cmds := map[string]bitrix.Cmd{}
	for part := range slices.Chunk(ids, pageSize) {
		c := bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{"entityTypeId": et, "filter": copied(et, map[string]any{"@id": part}),
			"select": []string{"*", "UF_*"}, "useOriginalUfNames": "Y"}}
		if et == contact { // the shape the dashboard reads contacts in
			c = bitrix.Cmd{Method: "crm.contact.list", Params: map[string]any{"filter": map[string]any{"@ID": part},
				"select": []string{"*", "UF_*", "PHONE", "EMAIL", "IM"}}}
		}
		cmds[fmt.Sprintf("r%d", part[0])] = c
	}
	res, err := s.d.Bitrix.Batch(ctx, cmds)
	if err != nil {
		return err
	}
	var rows []row
	missing := slices.Clone(ids)
	for k := range cmds {
		if msg := res.Errors[k]; msg != "" {
			return errors.New(msg)
		}
		part, err := decodeRows(et, res.Results[k])
		if err != nil {
			return err
		}
		rows = append(rows, part...)
	}
	for _, r := range rows {
		missing = slices.DeleteFunc(missing, func(id int64) bool { return id == r.id })
	}
	if err := s.readComments(ctx, et, rows); err != nil {
		return err
	}
	// Before the records themselves: if this fails they still count as different, and the next run tries both again.
	if err := s.readContacts(ctx, et, rows); err != nil {
		return err
	}
	if rows, missing, err = s.inRows(ctx, et, rows, missing); err != nil {
		return err
	}
	return s.save(ctx, et, rows, missing, started)
}

// readContacts copies the contacts these records point to, if we don't have them yet.
func (s *Sync) readContacts(ctx context.Context, et int, rows []row) error {
	if et == contact {
		return nil
	}
	var ids []int64
	for _, r := range rows {
		if r.contact != 0 {
			ids = append(ids, r.contact)
		}
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	ours, err := s.ours(ctx, contact, ids)
	if err != nil {
		return err
	}
	ids = slices.DeleteFunc(ids, func(id int64) bool { _, ok := ours[id]; return ok })
	if len(ids) == 0 {
		return nil
	}
	return s.read(ctx, contact, ids)
}

type row struct {
	id       int64
	contact  int64 // 0 = none
	updated  time.Time
	fields   []byte
	comments []byte
	secrets  map[string][]byte // the Never fields' values (JSON), kept sealed apart (app.crm_secrets)
}

func decodeRows(et int, raw json.RawMessage) ([]row, error) {
	var items []map[string]json.RawMessage
	idKey, timeKey, entity := "id", "updatedTime", bitrix.EntitySPA
	var err error
	if et == contact {
		idKey, timeKey, entity = "ID", "DATE_MODIFY", bitrix.EntityContact
		err = json.Unmarshal(raw, &items)
	} else {
		if et == deal {
			entity = bitrix.EntityDeal
		}
		var page struct {
			Items []map[string]json.RawMessage `json:"items"`
		}
		err = json.Unmarshal(raw, &page)
		items = page.Items
	}
	if err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}
	out := make([]row, 0, len(items))
	for _, it := range items {
		var r row
		if r.id, err = strconv.ParseInt(strings.Trim(string(it[idKey]), `"`), 10, 64); err != nil {
			return nil, fmt.Errorf("read: a record without an id")
		}
		if err := json.Unmarshal(it[timeKey], &r.updated); err != nil {
			return nil, fmt.Errorf("read %d: update time: %w", r.id, err)
		}
		if raw := it["contactId"]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &r.contact); err != nil {
				return nil, fmt.Errorf("read %d: contact: %w", r.id, err)
			}
		}
		// Passport and registration numbers never leave the API: they aren't in the copy, only sealed apart for the
		// contracts we make.
		for k, v := range it {
			if bitrix.Never(entity, k) {
				if keepSecret(v) {
					if r.secrets == nil {
						r.secrets = map[string][]byte{}
					}
					r.secrets[k] = v
				}
				delete(it, k)
			}
		}
		if et == bitrix.SPALanguage {
			if err := optionHome(et, it); err != nil {
				return nil, fmt.Errorf("read %d: %w", r.id, err)
			}
		}
		b, err := json.Marshal(it)
		if err != nil {
			return nil, err
		}
		r.fields, r.comments = withoutNUL(b), []byte("[]")
		out = append(out, r)
	}
	return out, nil
}

// optionHome puts an option Bitrix24 keeps in another field where the dashboard has it (bitrix.OptionFromBitrix24).
func optionHome(et int, it map[string]json.RawMessage) error {
	vals := map[string]any{}
	for _, k := range []string{bitrix.AgencyTypeD4, bitrix.AgencyNormalD4} {
		if raw := it[k]; len(raw) > 0 {
			var v any
			if err := json.Unmarshal(raw, &v); err != nil {
				return err
			}
			vals[k] = v
		}
	}
	had := fmt.Sprint(vals[bitrix.AgencyTypeD4])
	bitrix.OptionFromBitrix24(et, vals)
	if now := fmt.Sprint(vals[bitrix.AgencyTypeD4]); now != had {
		it[bitrix.AgencyTypeD4] = json.RawMessage(now)
	}
	return nil
}

// withoutNUL drops escaped NUL characters: Postgres refuses them in jsonb, and one would block its whole batch.
func withoutNUL(b []byte) []byte {
	if c := bytes.ReplaceAll(b, []byte(`\u0000`), nil); len(c) != len(b) && json.Valid(c) {
		return c
	}
	return b
}

// readComments fills in each record's newest comments. The dashboard shows none on contacts.
// shortcut: a new comment may not change the record's update time, so one whose event was lost shows up only when
// the record next changes; compare comments at night too if that turns out to matter.
func (s *Sync) readComments(ctx context.Context, et int, rows []row) error {
	if et == contact || len(rows) == 0 {
		return nil
	}
	cmds := map[string]bitrix.Cmd{}
	for _, r := range rows {
		cmds[fmt.Sprintf("c%d", r.id)] = bitrix.Cmd{Method: "crm.timeline.comment.list", Params: map[string]any{
			"filter": map[string]any{"ENTITY_ID": r.id, "ENTITY_TYPE": crm.TimelineType(et)},
			"select": []string{"ID", "CREATED", "AUTHOR_ID", "COMMENT"}, "order": map[string]string{"CREATED": "DESC"}}}
	}
	res, err := s.d.Bitrix.Batch(ctx, cmds)
	if err != nil {
		return err
	}
	for i, r := range rows {
		k := fmt.Sprintf("c%d", r.id)
		if msg := res.Errors[k]; msg != "" {
			return fmt.Errorf("comments of %d: %s", r.id, msg)
		}
		if raw := res.Results[k]; len(raw) > 0 && raw[0] == '[' {
			rows[i].comments = withoutNUL(raw)
		}
	}
	return nil
}

// save writes what a read started at started found. A record one of our changes reached since then keeps our copy:
// the read may have fetched it before the change arrived (its updatedTime is only to the second), and the read the
// send asks for brings the new one.
func (s *Sync) save(ctx context.Context, et int, rows []row, missing []int64, started time.Time) error {
	slices.SortFunc(rows, func(a, b row) int { return cmp.Compare(a.id, b.id) }) // the same lock order in every save
	ids, at := make([]int64, len(rows)), make([]time.Time, len(rows))
	fields, comments := make([]string, len(rows)), make([]string, len(rows))
	for i, r := range rows {
		ids[i], at[i], fields[i], comments[i] = r.id, r.updated, string(r.fields), string(r.comments)
	}
	// Together with what waits to be sent, so a page never shows the value from before someone's save.
	return pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error {
		var saved []int64 // the rows this read changed: an older read loses to a newer one, its secrets too
		if len(rows) > 0 {
			if err := tx.QueryRow(ctx, `with up as (insert into app.crm_records (entity_type_id, id, fields, comments, updated_at)
			select $1, r.id, r.fields::jsonb, r.comments::jsonb, r.at
			from unnest($2::bigint[], $3::text[], $4::text[], $5::timestamptz[]) as r (id, fields, comments, at)
			on conflict (entity_type_id, id) do update set fields = excluded.fields, comments = excluded.comments,
			  updated_at = excluded.updated_at, deleted_at = null, synced_at = now()
			where excluded.updated_at >= app.crm_records.updated_at and (app.crm_records.sent_at is null or app.crm_records.sent_at < $6)
			returning id) select coalesce(array_agg(id), '{}') from up`, et, ids, fields, comments, at, started).Scan(&saved); err != nil {
				return err
			}
		}
		slices.Sort(saved)
		kept := slices.DeleteFunc(slices.Clone(rows), func(r row) bool { _, found := slices.BinarySearch(saved, r.id); return !found })
		if err := s.saveSecrets(ctx, tx, et, kept, missing); err != nil {
			return err
		}
		if len(rows) > 0 {
			if err := overlay(ctx, tx, et, ids); err != nil {
				return err
			}
		}
		if et == contact {
			// Remember one we never had too: a list of deals that point to it needn't ask Bitrix24 about it every time.
			if len(missing) > 0 {
				if _, err := tx.Exec(ctx, `insert into app.crm_records (entity_type_id, id, fields, updated_at, deleted_at)
					select $1, id, '{}', 'epoch', now() from unnest($2::bigint[]) id
					on conflict (entity_type_id, id) do update set deleted_at = now(), synced_at = now() where app.crm_records.deleted_at is null`, et, missing); err != nil {
					return err
				}
			}
			return nil
		}
		if len(missing) > 0 {
			if _, err := tx.Exec(ctx, `update app.crm_records set deleted_at = now(), synced_at = now()
				where entity_type_id = $1 and id = any($2) and deleted_at is null`, et, missing); err != nil {
				return err
			}
		}
		if isFacetType(et) && (len(saved) > 0 || len(missing) > 0) {
			var won []savedRow
			if len(saved) > 0 {
				resRows, err := tx.Query(ctx, `select id, fields, updated_at from app.crm_records
					where entity_type_id = $1 and id = any($2) and deleted_at is null`, et, saved)
				if err != nil {
					return err
				}
				for resRows.Next() {
					var sr savedRow
					if err := resRows.Scan(&sr.id, &sr.fields, &sr.updatedAt); err != nil {
						resRows.Close()
						return err
					}
					won = append(won, sr)
				}
				resRows.Close()
				if err := resRows.Err(); err != nil {
					return err
				}
			}
			refs, err := loadRefMaps(ctx, tx)
			if err != nil {
				return err
			}
			dir, err := loadSchoolDir(ctx, tx)
			if err != nil {
				return err
			}
			return projectRowsTx(ctx, tx, et, won, missing, refs, dir)
		}
		return nil
	})
}

// reference copies the stages, field definitions, staff and list options. A part that fails keeps its last copy.
func (s *Sync) reference(ctx context.Context, start time.Time) error {
	p := crm.Snapshot()
	cmds := map[string]bitrix.Cmd{}
	paged := map[string]func(start int) bitrix.Cmd{"users": func(start int) bitrix.Cmd {
		return bitrix.Cmd{Method: "user.get", Params: map[string]any{"FILTER": map[string]any{"ACTIVE": true, "USER_TYPE": "employee"}, "start": start}}
	}}
	for _, pipe := range p.Pipelines {
		id := crm.StageEntityID(pipe.EntityTypeID, pipe.CategoryID)
		cmds["stages:"+id] = bitrix.Cmd{Method: "crm.status.list", Params: map[string]any{
			"filter": map[string]any{"ENTITY_ID": id}, "order": map[string]any{"SORT": "ASC"}}}
	}
	for _, et := range types {
		cmds[fmt.Sprintf("fields:%d", et)] = bitrix.Cmd{Method: "crm.item.fields", Params: map[string]any{"entityTypeId": et, "useOriginalUfNames": "Y"}}
	}
	for _, defs := range p.Fields {
		for _, f := range defs {
			if id := f.IblockID; id != 0 {
				paged[fmt.Sprintf("list:%d", id)] = func(start int) bitrix.Cmd {
					return bitrix.Cmd{Method: "lists.element.get", Params: map[string]any{"IBLOCK_TYPE_ID": "lists", "IBLOCK_ID": id, "start": start}}
				}
			}
		}
	}
	for k, page := range paged {
		cmds[k] = page(0)
	}
	first, err := s.batch(ctx, cmds)
	if err != nil {
		return err
	}
	more := map[string]bitrix.Cmd{}
	for k, page := range paged {
		for start := pageSize; start < first.Totals[k]; start += pageSize {
			more[fmt.Sprintf("%s@%d", k, start)] = page(start)
		}
	}
	rest, err := s.batch(ctx, more)
	if err != nil {
		return err
	}
	var errs []error
	for k := range cmds {
		data, err := first.Results[k], error(nil)
		if msg := first.Errors[k]; strings.Contains(msg, "Iblock not found") {
			// A field can point at a list that was deleted in Bitrix24. That isn't a sync failure.
			slog.WarnContext(ctx, "crmsync: list is not in Bitrix24", "key", k)
			continue
		} else if msg != "" {
			err = errors.New(msg)
		} else if paged[k] != nil {
			data, err = joinPages(k, first, rest)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", k, err))
			continue
		}
		if _, err := s.d.DB.Exec(ctx, `insert into app.crm_reference (key, data) values ($1, $2)
			on conflict (key) do update set data = excluded.data, synced_at = now()`, k, withoutNUL(data)); err != nil {
			return err
		}
	}
	if err := s.reprojectAllFacets(ctx, schoolFacetTypes); err != nil {
		errs = append(errs, fmt.Errorf("facets: %w", err))
	}
	return errors.Join(append(errs, s.setChecked(ctx, 0, start))...)
}

// batch names each command without ":" or "@", which Bitrix24 may not keep in a key.
func (s *Sync) batch(ctx context.Context, cmds map[string]bitrix.Cmd) (bitrix.BatchResult, error) {
	plain, names := map[string]bitrix.Cmd{}, map[string]string{}
	for k, c := range cmds {
		n := fmt.Sprintf("k%d", len(plain))
		plain[n], names[n] = c, k
	}
	out := bitrix.BatchResult{Results: map[string]json.RawMessage{}, Totals: map[string]int{}, Errors: map[string]string{}}
	if len(plain) == 0 {
		return out, nil
	}
	res, err := s.d.Bitrix.Batch(ctx, plain)
	for n, k := range names {
		if v, ok := res.Results[n]; ok {
			out.Results[k] = v
		}
		if v, ok := res.Errors[n]; ok {
			out.Errors[k] = v
		}
		out.Totals[k] = res.Totals[n]
	}
	return out, err
}

func joinPages(key string, first, rest bitrix.BatchResult) (json.RawMessage, error) {
	all := []json.RawMessage{}
	add := func(raw json.RawMessage) error {
		var page []json.RawMessage
		if err := json.Unmarshal(raw, &page); err != nil {
			return err
		}
		all = append(all, page...)
		return nil
	}
	if err := add(first.Results[key]); err != nil {
		return nil, err
	}
	for start := pageSize; start < first.Totals[key]; start += pageSize {
		k := fmt.Sprintf("%s@%d", key, start)
		if msg := rest.Errors[k]; msg != "" {
			return nil, errors.New(msg)
		}
		if err := add(rest.Results[k]); err != nil {
			return nil, err
		}
	}
	return json.Marshal(all)
}

// saveSecrets keeps the records' Never fields sealed (app.crm_secrets): what Bitrix24 has now replaces what we had from
// it, and a record that's gone takes its own along. A number typed on our side (ours) never goes to Bitrix24, so what
// Bitrix24 has is older: ours stays. The school logins kept there (crm/kept.go) are only ours: they stay.
func (s *Sync) saveSecrets(ctx context.Context, tx pgx.Tx, et int, rows []row, missing []int64) error {
	var ids, sealedIDs []int64
	var codes []string
	var sealed [][]byte
	for _, r := range rows {
		ids = append(ids, r.id)
		if s.secrets == nil {
			continue
		}
		for code, v := range r.secrets {
			sealedIDs, codes = append(sealedIDs, r.id), append(codes, code)
			sealed = append(sealed, s.secrets.Seal(v, crm.SecretAD(et, r.id, code)))
		}
	}
	ids = append(ids, missing...)
	if _, err := tx.Exec(ctx, `delete from app.crm_secrets where entity_type_id = $1 and id = any($2) and field = any($3) and not ours`, et, ids, neverContact); err != nil {
		return err
	}
	if len(sealed) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `insert into app.crm_secrets (entity_type_id, id, field, sealed)
		select $1, r.id, r.field, r.sealed from unnest($2::bigint[], $3::text[], $4::bytea[]) as r (id, field, sealed)
		on conflict (entity_type_id, id, field) do update set sealed = excluded.sealed, updated_at = now() where not app.crm_secrets.ours`,
		et, sealedIDs, codes, sealed)
	return err
}
