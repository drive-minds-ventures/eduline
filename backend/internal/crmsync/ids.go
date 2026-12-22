package crmsync

// Our own numbers for the records our app makes (CRM_OWN_IDS, step 2 of "Running Eduline without Bitrix24").
//
// A record made here (a school item, an invoice: a crm.FieldNewItem change) gets a number from 90,000,000 up when it is
// saved, and exists in our copy under it at once. app.crm_ids maps it to Bitrix24's number once Bitrix24 has made it.
// Everything in our app uses our number; this file translates at the edge with Bitrix24:
//
//   - going out (send.go): the record a change is for, and the fields that point to other records (contactId,
//     companyId, parentId…), get Bitrix24's numbers. A change for a record Bitrix24 hasn't made yet waits.
//   - coming in (read.go): a record Bitrix24 sends back under its number is saved under ours, and so are the
//     references to it in other records.
//   - comparing (ours): our copy is listed by Bitrix24's numbers, so a record of ours Bitrix24 hasn't made yet is
//     never taken for one deleted there.
//
// Records Bitrix24 made keep their Bitrix24 number and have no row in app.crm_ids.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
)

// ownFrom: our numbers start here, far above Bitrix24's (about 40,000 in Dec 2026).
const ownFrom = 90_000_000

func isOwn(id int64) bool { return id >= ownFrom }

const (
	newItemKey  = crm.FieldNewItem
	rowsFromKey = crm.InvoiceRowsFrom
	// ownIDKey, in a new item's spec: our number for it, given when the change was saved.
	ownIDKey = "ownId"
)

// errNotMade: a change waits for Bitrix24 to make the record it is for, or one it points to.
var errNotMade = errors.New("crmsync: the record isn't in Bitrix24 yet; this change waits for it")

// refType: the entity type a field points to (0: not a reference).
func refType(key string) int {
	switch key {
	case "contactId", "contactIds", "CONTACT_ID", "CONTACT_IDS":
		return contact
	case "companyId", "COMPANY_ID":
		return 4
	}
	if n, ok := strings.CutPrefix(key, "parentId"); ok {
		et, _ := strconv.Atoi(n)
		return et
	}
	return 0
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// toBitrix: Bitrix24's number for each of our numbers it has made (the others are left out).
func toBitrix(ctx context.Context, q querier, own []int64) (map[int64]int64, error) {
	out := map[int64]int64{}
	own = slices.DeleteFunc(slices.Clone(own), func(id int64) bool { return !isOwn(id) })
	if len(own) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `select own_id, bitrix_id from app.crm_ids where own_id = any($1) and bitrix_id is not null`, own)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var o, b int64
		if err := rows.Scan(&o, &b); err != nil {
			return nil, err
		}
		out[o] = b
	}
	return out, rows.Err()
}

// toOwn: our number for each of these Bitrix24 numbers of type et that is one of ours.
func toOwn(ctx context.Context, q querier, et int, ids []int64) (map[int64]int64, error) {
	out := map[int64]int64{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `select bitrix_id, own_id from app.crm_ids where entity_type_id = $1 and bitrix_id = any($2)`, et, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var b, o int64
		if err := rows.Scan(&b, &o); err != nil {
			return nil, err
		}
		out[b] = o
	}
	return out, rows.Err()
}

// bitrixSide: these ids as Bitrix24 knows them. Ours it hasn't made yet are left out.
func (s *Sync) bitrixSide(ctx context.Context, ids []int64) ([]int64, error) {
	m, err := toBitrix(ctx, s.d.DB, ids)
	if err != nil {
		return nil, err
	}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !isOwn(id) {
			out = append(out, id)
		} else if b, ok := m[id]; ok {
			out = append(out, b)
		}
	}
	return out, nil
}

// refIDs: the numbers a field's value holds (a number, a numeric string or a list of them).
func refIDs(v any) []int64 {
	switch x := v.(type) {
	case []any:
		var out []int64
		for _, e := range x {
			out = append(out, refIDs(e)...)
		}
		return out
	case nil:
		return nil
	}
	if n := toInt(v); n > 0 {
		return []int64{n}
	}
	return nil
}

// mapRef replaces the numbers in a field's value that m has, keeping its shape.
func mapRef(v any, m map[int64]int64) any {
	switch x := v.(type) {
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = mapRef(e, m)
		}
		return out
	case string:
		if to, ok := m[toInt(x)]; ok && x != "" {
			return strconv.FormatInt(to, 10)
		}
		return x
	case nil:
		return nil
	}
	if to, ok := m[toInt(v)]; ok {
		return to
	}
	return v
}

// outFields: the fields with references to our records as Bitrix24's numbers; errNotMade if one isn't made yet.
func (s *Sync) outFields(ctx context.Context, fields map[string]any) (map[string]any, error) {
	var own []int64
	for k, v := range fields {
		if refType(k) != 0 {
			for _, id := range refIDs(v) {
				if isOwn(id) {
					own = append(own, id)
				}
			}
		}
	}
	if len(own) == 0 {
		return fields, nil
	}
	m, err := toBitrix(ctx, s.d.DB, own)
	if err != nil {
		return nil, err
	}
	if len(m) < len(slices.Compact(slices.Sorted(slices.Values(own)))) {
		return nil, errNotMade
	}
	out := make(map[string]any, len(fields))
	for k, v := range fields {
		if refType(k) != 0 {
			v = mapRef(v, m)
		}
		out[k] = v
	}
	return out, nil
}

// outChange: the change as Bitrix24 must get it: its record and the records its fields (and a new item's fields)
// point to under Bitrix24's numbers.
func (s *Sync) outChange(ctx context.Context, u *unsent) (*unsent, error) {
	out := *u
	if isOwn(u.item) {
		m, err := toBitrix(ctx, s.d.DB, []int64{u.item})
		if err != nil {
			return nil, err
		}
		b, ok := m[u.item]
		switch {
		case ok:
			out.item, out.local = b, u.item
		case makesItself(u.fields, u.item): // the record's own making: nothing in Bitrix24 to point at yet
			out.local = u.item
		default:
			return nil, errNotMade
		}
	}
	fields, err := s.outFields(ctx, u.fields)
	if err != nil {
		return nil, err
	}
	if spec, ok := fields[newItemKey].(map[string]any); ok {
		spec = cloneMap(spec)
		if f, ok := spec["fields"].(map[string]any); ok {
			if spec["fields"], err = s.outFields(ctx, f); err != nil {
				return nil, err
			}
		}
		if from, ok := spec[rowsFromKey].(map[string]any); ok {
			from = cloneMap(from)
			if id := toInt(from["ownerId"]); isOwn(id) {
				m, err := toBitrix(ctx, s.d.DB, []int64{id})
				if err != nil {
					return nil, err
				}
				if m[id] == 0 {
					return nil, errNotMade
				}
				from["ownerId"] = m[id]
			}
			spec[rowsFromKey] = from
		}
		fields = cloneMap(fields)
		fields[newItemKey] = spec
	}
	out.fields = fields
	return &out, nil
}

func cloneMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// anyMapped: whether Bitrix24 has made any record of ours yet. Until then nothing coming in needs translating.
func (s *Sync) anyMapped(ctx context.Context) (bool, error) {
	var yes bool
	err := s.d.DB.QueryRow(ctx, `select exists (select 1 from app.crm_ids where bitrix_id is not null)`).Scan(&yes)
	return yes, err
}

// inRows: records read from Bitrix24, under our numbers where they are ours, with their references to our records
// under our numbers too. missing (Bitrix24's numbers) likewise.
func (s *Sync) inRows(ctx context.Context, et int, rows []row, missing []int64) ([]row, []int64, error) {
	if yes, err := s.anyMapped(ctx); err != nil || !yes {
		return rows, missing, err
	}
	// Every number that may be one of ours, by the type it is of.
	want := map[int][]int64{et: slices.Clone(missing)}
	decoded := make([]map[string]any, len(rows))
	for i, r := range rows {
		want[et] = append(want[et], r.id)
		var f map[string]any
		dec := json.NewDecoder(bytes.NewReader(r.fields))
		dec.UseNumber()
		if err := dec.Decode(&f); err != nil {
			return nil, nil, err
		}
		decoded[i] = f
		for k, v := range f {
			if t := refType(k); t != 0 {
				want[t] = append(want[t], refIDs(v)...)
			}
		}
	}
	maps := map[int]map[int64]int64{}
	for t, ids := range want {
		m, err := toOwn(ctx, s.d.DB, t, ids)
		if err != nil {
			return nil, nil, err
		}
		maps[t] = m
	}
	for i := range rows {
		f, changed := decoded[i], false
		if o, ok := maps[et][rows[i].id]; ok {
			rows[i].id, changed = o, true
			for _, k := range []string{"id", "ID"} {
				if _, has := f[k]; has {
					f[k] = o
				}
			}
		}
		if o, ok := maps[contact][rows[i].contact]; ok {
			rows[i].contact = o
		}
		for k, v := range f {
			if t := refType(k); t != 0 && len(maps[t]) > 0 {
				if nv := mapRef(v, maps[t]); !jsonEqual(nv, v) {
					f[k], changed = nv, true
				}
			}
		}
		if changed {
			b, err := json.Marshal(f)
			if err != nil {
				return nil, nil, err
			}
			rows[i].fields = b
		}
	}
	for i, id := range missing {
		if o, ok := maps[et][id]; ok {
			missing[i] = o
		}
	}
	return rows, missing, nil
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

// mapMade notes Bitrix24's number for a record of ours it has just made. A copy of it that came in under Bitrix24's
// number before this (its event was quicker) is dropped: the record is read again under ours.
func (s *Sync) mapMade(ctx context.Context, et int, own, bitrixID int64) error {
	return pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update app.crm_ids set bitrix_id = $3, mapped_at = now()
			where own_id = $1 and entity_type_id = $2 and bitrix_id is null`, own, et, bitrixID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `delete from app.crm_records where entity_type_id = $1 and id = $2 and id < $3`, et, bitrixID, ownFrom)
		return err
	})
}

// liveParams: a call's parameters as Bitrix24 must get them when it goes to Bitrix24 itself (our copy can't answer, or
// a change made at once): the record it is about and the records its fields and filter point to, under Bitrix24's
// numbers. errNotMade when the record it is about, or one its fields point to, isn't made yet; in a filter such a
// number is left as it is, so it matches nothing there.
func (s *Sync) liveParams(ctx context.Context, method string, params any) (any, error) {
	p := plain(params)
	if p == nil {
		return params, nil
	}
	var own, must []int64
	note := func(v any, required bool) {
		for _, id := range refIDs(v) {
			if isOwn(id) {
				own = append(own, id)
				if required {
					must = append(must, id)
				}
			}
		}
	}
	isRef := func(k string) bool {
		key := strings.TrimLeft(k, "=@!<>%")
		return refType(key) != 0 || key == "id" || key == "ID" || key == "ENTITY_ID"
	}
	note(p["id"], true)
	note(p["ownerId"], true)
	fields, _ := p["fields"].(map[string]any)
	filter, _ := p["filter"].(map[string]any)
	for k, v := range fields {
		if isRef(k) {
			note(v, true)
		}
	}
	for k, v := range filter {
		if isRef(k) {
			note(v, false)
		}
	}
	if len(own) == 0 {
		return params, nil
	}
	m, err := toBitrix(ctx, s.d.DB, own)
	if err != nil {
		return nil, err
	}
	for _, id := range must {
		if _, ok := m[id]; !ok {
			return nil, errNotMade
		}
	}
	out := cloneMap(p)
	for _, k := range []string{"id", "ownerId"} {
		if v, ok := out[k]; ok {
			out[k] = mapRef(v, m)
		}
	}
	for _, name := range []string{"fields", "filter"} {
		src, _ := out[name].(map[string]any)
		if src == nil {
			continue
		}
		dst := cloneMap(src)
		for k, v := range src {
			if isRef(k) {
				dst[k] = mapRef(v, m)
			}
		}
		out[name] = dst
	}
	return out, nil
}

// liveResult: Bitrix24's answer with the records that are ours under our numbers again (crm.item.get, .list, .add,
// .update: the item's id and its references).
func (s *Sync) liveResult(ctx context.Context, method string, params any, raw json.RawMessage) (json.RawMessage, error) {
	if method == "crm.duplicate.findbycomm" {
		return s.ownContacts(ctx, raw)
	}
	if !strings.HasPrefix(method, "crm.item.") || len(raw) == 0 {
		return raw, nil
	}
	if yes, err := s.anyMapped(ctx); err != nil || !yes {
		return raw, err
	}
	et := int(toInt(plain(params)["entityTypeId"]))
	var wrap map[string]json.RawMessage
	if json.Unmarshal(raw, &wrap) != nil {
		return raw, nil //nolint:nilerr // not an object (crm.item.delete's true): nothing in it to translate
	}
	for _, key := range []string{"item", "items"} {
		body, ok := wrap[key]
		if !ok {
			continue
		}
		var items []json.RawMessage
		if key == "item" {
			items = []json.RawMessage{body}
		} else if json.Unmarshal(body, &items) != nil {
			continue
		}
		rows := make([]row, len(items))
		for i, it := range items {
			var head struct {
				ID int64 `json:"id"`
			}
			_ = json.Unmarshal(it, &head)
			rows[i] = row{id: head.ID, fields: it}
		}
		rows, _, err := s.inRows(ctx, et, rows, nil)
		if err != nil {
			return nil, err
		}
		if key == "item" {
			wrap[key] = rows[0].fields
		} else {
			list := make([]json.RawMessage, len(rows))
			for i, r := range rows {
				list[i] = r.fields
			}
			if wrap[key], err = json.Marshal(list); err != nil {
				return nil, err
			}
		}
	}
	return json.Marshal(wrap)
}

// ownContacts: crm.duplicate.findbycomm's contacts with those that are ours under our numbers.
func (s *Sync) ownContacts(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
	var found map[string]any
	if json.Unmarshal(raw, &found) != nil {
		return raw, nil //nolint:nilerr // []: nobody has it
	}
	m, err := toOwn(ctx, s.d.DB, contact, refIDs(found["CONTACT"]))
	if err != nil || len(m) == 0 {
		return raw, err
	}
	found["CONTACT"] = mapRef(found["CONTACT"], m)
	return json.Marshal(found)
}

// LiveReader is Live as a crm.Reader.
func (s *Sync) LiveReader() crm.Reader { return liveReader{s} }

type liveReader struct{ s *Sync }

func (l liveReader) Call(ctx context.Context, method string, params, out any) error {
	res, err := l.s.Live(ctx, method, params)
	if err != nil || out == nil {
		return err
	}
	return json.Unmarshal(res.Result, out)
}

// BitrixID is crm.Bitrix.BitrixID.
func (s *Sync) BitrixID(ctx context.Context, et int, id int64) int64 {
	if !isOwn(id) {
		return id
	}
	m, err := toBitrix(ctx, s.d.DB, []int64{id})
	if err != nil {
		return 0
	}
	return m[id]
}
