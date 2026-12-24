package crmsync

// The dashboard asks for CRM data in Bitrix24's own terms. Sync answers from our copy what the copy can answer and
// passes everything else on to Bitrix24: Customer Center deals, people who only called or wrote, a copy that isn't
// current, a filter it doesn't know. So a page is never wrong because of the copy, only slower without it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
)

const (
	noScope = "insufficient_scope" // Bitrix24's error when the webhook may not use a method
)

// fresh says which types (0 = reference data) our copy can answer for now.
func (s *Sync) fresh(ctx context.Context) map[int]bool {
	if !s.on {
		return nil
	}
	states, err := s.states(ctx)
	if err != nil {
		slog.WarnContext(ctx, "crmsync: state not read, asking Bitrix24", "err", err)
		return nil
	}
	// Our database is the main record (step 3 of "Running Eduline without Bitrix24"): once a type has been copied in
	// full, the copy answers for it however long Bitrix24 has been away or behind. What Bitrix24 changed meanwhile comes
	// in when it is back (the pending and nightly reads); Health shows how far behind it is.
	out := map[int]bool{}
	for et, st := range states {
		if et == 0 {
			out[et] = !st.checked.IsZero()
		} else {
			out[et] = !st.full.IsZero()
		}
	}
	return out
}

// Copied reports whether all these pipelines (entity type, category) are answered from our copy now.
func (s *Sync) Copied(ctx context.Context, pipes [][2]int) bool {
	fresh := s.fresh(ctx)
	return !slices.ContainsFunc(pipes, func(p [2]int) bool {
		return !fresh[p[0]] || (p[0] == deal && p[1] == bitrix.PipelineCustomerCenter)
	})
}

// RefreshReference reads the stages, fields, staff and lists again now.
func (s *Sync) RefreshReference(ctx context.Context) error {
	if !s.on {
		return nil
	}
	return s.record(ctx, 0, s.reference(ctx, time.Now()))
}

// Batch is bitrix.Client.Batch, answered from our copy where it can be.
func (s *Sync) Batch(ctx context.Context, cmds map[string]bitrix.Cmd) (bitrix.BatchResult, error) {
	if !s.on {
		return s.d.Bitrix.Batch(ctx, cmds)
	}
	s.readOwnWrites(ctx)
	fresh := s.fresh(ctx)
	out := bitrix.BatchResult{Results: map[string]json.RawMessage{}, Totals: map[string]int{}, Errors: map[string]string{}}
	live := map[string]bitrix.Cmd{}
	lists := map[string]*listQuery{} // the pages of one list are one query
	lookups := map[string]*lookup{}  // and so are the records asked for by id, 50 a command
	for k, c := range cmds {
		if s.refused(c.Method) {
			out.Errors[k] = noScope
			continue
		}
		if q := parseList(c, fresh); q != nil {
			if ids := q.onlyIDs(); ids != nil {
				id := q.lookupKey()
				if lookups[id] == nil {
					lookups[id] = &lookup{et: q.et, sel: q.sel, all: q.ids != nil, cmds: map[string][]int64{}}
				}
				lookups[id].cmds[k] = ids
				continue
			}
			id := q.key()
			if lists[id] == nil {
				lists[id] = q
				q.pages = map[string]int{}
			}
			lists[id].pages[k] = q.start
			continue
		}
		raw, ok, err := s.one(ctx, c, fresh)
		if err != nil {
			return out, err
		}
		if ok {
			out.Results[k] = raw
		} else {
			live[k] = c
		}
	}
	for _, l := range lookups {
		unknown, err := s.lookup(ctx, l, &out)
		if err != nil {
			return out, err
		}
		for _, k := range unknown {
			live[k] = cmds[k]
		}
	}
	for _, q := range lists {
		ok, err := s.list50(ctx, q, &out)
		if err != nil {
			return out, err
		}
		if !ok {
			for k := range q.pages {
				live[k] = cmds[k]
			}
		}
	}
	if len(live) == 0 {
		return out, nil
	}
	for k, c := range live {
		p, err := s.liveParams(ctx, c.Method, c.Params)
		if errors.Is(err, errNotMade) {
			out.Errors[k] = "Not found"
			delete(live, k)
			continue
		}
		if err != nil {
			return out, err
		}
		live[k] = bitrix.Cmd{Method: c.Method, Params: p}
	}
	if len(live) == 0 {
		return out, nil
	}
	res, err := s.d.Bitrix.Batch(ctx, live)
	for k, raw := range res.Results {
		var terr error
		if res.Results[k], terr = s.liveResult(ctx, live[k].Method, live[k].Params, raw); terr != nil {
			return out, terr
		}
	}
	maps.Copy(out.Results, res.Results)
	maps.Copy(out.Totals, res.Totals)
	maps.Copy(out.Errors, res.Errors)
	for k, msg := range res.Errors {
		if msg == noScope {
			s.refuse(live[k].Method)
		}
	}
	return out, err
}

// CallFull is bitrix.Client.CallFull, answered from our copy where it can be.
func (s *Sync) CallFull(ctx context.Context, method string, params any) (bitrix.Response, error) {
	if !s.on {
		return s.d.Bitrix.CallFull(ctx, method, params)
	}
	s.readOwnWrites(ctx)
	fresh := s.fresh(ctx)
	c := bitrix.Cmd{Method: method, Params: params}
	if q := parseList(c, fresh); q != nil {
		q.pages = map[string]int{"": q.start}
		out := bitrix.BatchResult{Results: map[string]json.RawMessage{}, Totals: map[string]int{}}
		ok, err := s.list50(ctx, q, &out)
		if err != nil {
			return bitrix.Response{}, err
		}
		if ok {
			total := out.Totals[""]
			return bitrix.Response{Result: out.Results[""], Total: &total}, nil
		}
	} else if raw, ok, err := s.one(ctx, c, fresh); err != nil || ok {
		return bitrix.Response{Result: raw}, err
	}
	return s.Live(ctx, method, params)
}

// Live asks Bitrix24 itself, never our copy: our numbers in the call become Bitrix24's, and the records in its answer
// that are ours come back under our numbers. A record of ours Bitrix24 hasn't made yet is "Not found" there.
func (s *Sync) Live(ctx context.Context, method string, params any) (bitrix.Response, error) {
	p, err := s.liveParams(ctx, method, params)
	if errors.Is(err, errNotMade) {
		return bitrix.Response{}, &bitrix.APIError{Method: method, Code: "NOT_FOUND", Status: http.StatusNotFound, Description: "Not found"}
	}
	if err != nil {
		return bitrix.Response{}, err
	}
	res, err := s.d.Bitrix.CallFull(ctx, method, p)
	if err != nil {
		return res, err
	}
	res.Result, err = s.liveResult(ctx, method, p, res.Result)
	return res, err
}

// Call is bitrix.Client.Call: reads from our copy where it can, and a change is read back (see CallAs).
func (s *Sync) Call(ctx context.Context, method string, params, out any) error {
	if !s.on {
		return s.d.Bitrix.Call(ctx, method, params, out)
	}
	if s.refused(method) {
		return &bitrix.APIError{Method: method, Code: noScope}
	}
	if _, _, changes := changed(method, params, nil); changes {
		return s.CallAs(ctx, "", method, params, out)
	}
	res, err := s.CallFull(ctx, method, params)
	if err != nil {
		var api *bitrix.APIError
		if errors.As(err, &api) && api.Code == noScope {
			s.refuse(method)
		}
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(res.Result, out)
}

// Read is bitrix.Client.Read (a cached read), answered from our copy where it can be.
func (s *Sync) Read(ctx context.Context, method string, params, out any) error {
	if !s.on || s.refused(method) {
		return s.d.Bitrix.Read(ctx, method, params, out)
	}
	s.readOwnWrites(ctx)
	raw, ok, err := s.one(ctx, bitrix.Cmd{Method: method, Params: params}, s.fresh(ctx))
	if err != nil {
		return err
	}
	if !ok {
		return s.d.Bitrix.Read(ctx, method, params, out)
	}
	return json.Unmarshal(raw, out)
}

// user is user.get for one person, from the staff we copy (active employees); anyone else is Bitrix24's to answer.
func (s *Sync) user(ctx context.Context, id string, fresh map[int]bool) (json.RawMessage, bool, error) {
	if !fresh[0] {
		return nil, false, nil
	}
	var b []byte
	err := s.d.DB.QueryRow(ctx, `select coalesce(jsonb_agg(u), '[]') from app.crm_reference r, jsonb_array_elements(r.data) u
		where r.key = 'users' and u->>'ID' = $1`, id).Scan(&b)
	if err != nil || string(b) == "[]" {
		return nil, false, err
	}
	return b, true, nil
}

func (s *Sync) refused(method string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Now().Before(s.noScope[method])
}

// refuse: the webhook may not use this method. Asking on every page costs a request each time and never works.
func (s *Sync) refuse(method string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.noScope[method] = time.Now().Add(time.Hour)
}

/* ───────────── changes made in the dashboard ───────────── */

// CallAs changes Bitrix24 as a person, like bitrix.Client.CallAs. The record is read again before the next page is
// answered, so people see what they just saved without waiting for Bitrix24's event.
func (s *Sync) CallAs(ctx context.Context, token, method string, params, out any) error {
	if !s.on {
		return s.d.Bitrix.CallAs(ctx, token, method, params, out)
	}
	params, err := s.liveParams(ctx, method, params)
	if err != nil {
		return err
	}
	var raw json.RawMessage
	if err := s.d.Bitrix.CallAs(ctx, token, method, params, &raw); err != nil {
		return err
	}
	if et, id, ok := changed(method, params, raw); ok && id != 0 && slices.Contains(types, et) {
		s.mu.Lock()
		s.own[[2]int64{int64(et), id}] = true
		s.mu.Unlock()
		if err := s.mark(context.WithoutCancel(ctx), et, id, method); err != nil { // in case no page follows
			slog.WarnContext(ctx, "crmsync: change not marked", "et", et, "id", id, "err", err)
		}
	}
	if out == nil {
		return nil
	}
	if raw, err = s.liveResult(ctx, method, params, raw); err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

// changed names the record a call changes; result is Bitrix24's answer, which has a new item's id.
func changed(method string, params any, result json.RawMessage) (et int, id int64, ok bool) {
	p := plain(params)
	switch method {
	case "crm.item.update", "crm.item.delete":
		return int(toInt(p["entityTypeId"])), toInt(p["id"]), true
	case "crm.item.add":
		var r struct {
			Item struct {
				ID int64 `json:"id"`
			} `json:"item"`
		}
		_ = json.Unmarshal(result, &r)
		return int(toInt(p["entityTypeId"])), r.Item.ID, true
	case "crm.contact.update":
		return contact, toInt(p["id"]), true
	case "crm.contact.add": // sign-up linking: the new contact's id is the whole answer
		var id json.Number
		_ = json.Unmarshal(result, &id)
		n, _ := id.Int64()
		if n == 0 {
			var s string
			_ = json.Unmarshal(result, &s)
			n, _ = strconv.ParseInt(s, 10, 64)
		}
		return contact, n, true
	case "crm.timeline.comment.add":
		f, _ := p["fields"].(map[string]any)
		return timelineEntity(fmt.Sprint(f["ENTITY_TYPE"])), toInt(f["ENTITY_ID"]), true
	}
	return 0, 0, false
}

// readOwnWrites reads the records changed here since the last page. If that fails the pending job still does it.
func (s *Sync) readOwnWrites(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock() // a page asked for meanwhile waits: it may be the one that has to show the change
	if len(s.own) == 0 {
		return
	}
	ids := map[int][]int64{}
	for k := range s.own {
		ids[int(k[0])] = append(ids[int(k[0])], k[1])
	}
	clear(s.own)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	for et, part := range ids {
		if err := s.readKnown(ctx, et, part); err != nil {
			slog.WarnContext(ctx, "crmsync: own change not read yet", "et", et, "err", err)
		}
	}
}

/* ───────────── one record, its comments, reference data ───────────── */

func (s *Sync) one(ctx context.Context, c bitrix.Cmd, fresh map[int]bool) (raw json.RawMessage, ok bool, err error) {
	p := plain(c.Params)
	filter, _ := p["filter"].(map[string]any)
	record := func(col string, et int, id int64) (json.RawMessage, bool, error) {
		if !fresh[et] || id == 0 {
			return nil, false, nil
		}
		var b []byte
		err := s.d.DB.QueryRow(ctx, `select `+col+` from app.crm_records where entity_type_id = $1 and id = $2 and deleted_at is null`, et, id).Scan(&b)
		if db.IsNoRows(err) {
			return nil, false, nil // new, gone, or one we don't copy: Bitrix24 knows
		}
		return b, err == nil, err
	}
	reference := func(key string) (json.RawMessage, bool, error) {
		if !fresh[0] {
			return nil, false, nil
		}
		var b []byte
		err := s.d.DB.QueryRow(ctx, `select data from app.crm_reference where key = $1`, key).Scan(&b)
		if db.IsNoRows(err) {
			return nil, false, nil
		}
		return b, err == nil, err
	}
	switch c.Method {
	case "crm.item.get":
		if p["useOriginalUfNames"] != "Y" {
			return nil, false, nil
		}
		return record(`jsonb_build_object('item', fields)`, int(toInt(p["entityTypeId"])), toInt(p["id"]))
	case "crm.contact.get":
		return record(`fields`, contact, toInt(p["id"]))
	case "crm.timeline.comment.list":
		et := timelineEntity(fmt.Sprint(filter["ENTITY_TYPE"]))
		if et == contact {
			return nil, false, nil // not copied
		}
		return record(`comments`, et, toInt(filter["ENTITY_ID"]))
	case "crm.duplicate.findbycomm":
		if p["entity_type"] != "CONTACT" || !fresh[contact] {
			return nil, false, nil
		}
		return s.findByComm(ctx, fmt.Sprint(p["type"]), p["values"])
	case "crm.status.list":
		return reference("stages:" + fmt.Sprint(filter["ENTITY_ID"]))
	case "crm.item.fields":
		return reference(fmt.Sprintf("fields:%d", toInt(p["entityTypeId"])))
	case "user.get":
		if id, one := p["ID"]; one && len(p) == 1 {
			return s.user(ctx, fmt.Sprint(id), fresh)
		}
		f, _ := p["FILTER"].(map[string]any)
		if len(f) != 2 || f["ACTIVE"] != true || f["USER_TYPE"] != "employee" {
			return nil, false, nil
		}
		raw, ok, err = reference("users")
	case "lists.element.get":
		raw, ok, err = reference(fmt.Sprintf("list:%d", toInt(p["IBLOCK_ID"])))
	default:
		return nil, false, nil
	}
	if err != nil || !ok {
		return nil, false, err
	}
	var all []json.RawMessage
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, false, err
	}
	start := min(int(toInt(p["start"])), len(all))
	raw, err = json.Marshal(all[start:min(start+pageSize, len(all))])
	return raw, err == nil, err
}

// findByComm finds people by phone or e-mail among those we copy. Phones match by their digits, as in Bitrix24.
func (s *Sync) findByComm(ctx context.Context, kind string, values any) (json.RawMessage, bool, error) {
	vals, ok := texts(values)
	norm := map[string]string{"PHONE": `regexp_replace(x->>'VALUE', '\D', '', 'g')`, "EMAIL": `lower(x->>'VALUE')`}[kind]
	if !ok || norm == "" {
		return nil, false, nil
	}
	for i, v := range vals {
		vals[i] = strings.ToLower(strings.TrimPrefix(v, "+"))
	}
	var ids []int64
	err := s.d.DB.QueryRow(ctx, `select array(select id from app.crm_records where entity_type_id = 3 and deleted_at is null and exists (
		select 1 from jsonb_path_query(fields, ('$.' || $1::text || '[*]')::jsonpath) x where `+norm+` = any($2)) order by id)`, kind, vals).Scan(&ids)
	if err != nil {
		return nil, false, err
	}
	raw, err := json.Marshal(map[string]any{"CONTACT": ids})
	return raw, err == nil, err
}

// FindContacts is crm.Bitrix.FindContacts. Every word must be in the person's name (last, first or second), or be
// digits of a phone; with phones, one of them must be part of a phone. Numbers ending in the digits come first, as
// people often search by the last four.
func (s *Sync) FindContacts(ctx context.Context, words, phones []string, limit int) (ids []int64, ok bool, err error) {
	if len(words)+len(phones) == 0 {
		return nil, true, nil
	}
	if !s.on {
		return nil, false, nil
	}
	s.readOwnWrites(ctx)
	if !s.fresh(ctx)[contact] {
		return nil, false, nil
	}
	patterns := make([]string, len(words))
	for i, w := range words {
		patterns[i] = likePart(w)
	}
	err = s.d.DB.QueryRow(ctx, `select array(
		select r.id from app.crm_records r
		cross join lateral (select concat_ws(' ', r.fields->>'LAST_NAME', r.fields->>'NAME', r.fields->>'SECOND_NAME') as name,
			array(select regexp_replace(x->>'VALUE', '\D', '', 'g') from jsonb_path_query(r.fields, '$.PHONE[*]') x) as phones) c
		where r.entity_type_id = 3 and r.deleted_at is null
			and not exists (select 1 from unnest($1::text[], $2::text[]) w(word, pattern) where not (c.name ilike w.pattern
				or (w.word ~ '^[0-9]{4,}$' and exists (select 1 from unnest(c.phones) h where strpos(h, w.word) > 0))))
			and (cardinality($3::text[]) = 0 or exists (select 1 from unnest(c.phones) h, unnest($3::text[]) q where strpos(h, q) > 0))
		order by exists (select 1 from unnest(c.phones) h, unnest($3::text[]) q where right(h, length(q)) = q) desc, r.id
		limit $4)`, nonNil(words), patterns, nonNil(phones), limit).Scan(&ids)
	return ids, err == nil, err
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// likePart is the LIKE pattern for text that contains v.
func likePart(v string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(v) + "%"
}

// timelineEntity is crm.TimelineType read backwards.
func timelineEntity(kind string) int {
	switch kind = strings.ToLower(kind); kind {
	case "deal":
		return deal
	case "contact":
		return contact
	}
	n, _ := strconv.Atoi(strings.TrimPrefix(kind, "dynamic_"))
	return n
}

/* ───────────── lists ───────────── */

type listQuery struct {
	et     int
	filter map[string]any
	sel    []string
	order  string // SQL
	start  int
	ids    []int64        // records asked for by id that must all be in our copy, or Bitrix24 is asked
	pages  map[string]int // command → its start
}

func (q *listQuery) key() string {
	b, _ := json.Marshal([]any{q.et, q.filter, q.sel, q.order})
	return string(b)
}

// onlyIDs: the ids when q asks for one page of records by id and nothing else, or nil.
func (q *listQuery) onlyIDs() []int64 {
	if len(q.filter) != 1 || q.start != 0 || q.order != "id asc" {
		return nil
	}
	ids := idList(q.filter["@id"])
	if len(ids) > pageSize {
		return nil
	}
	return ids
}

func (q *listQuery) lookupKey() string {
	b, _ := json.Marshal([]any{q.et, q.sel, q.ids != nil})
	return string(b)
}

// lookup is records asked for by id, in any number of commands.
type lookup struct {
	et   int
	sel  []string
	all  bool               // every id must be in our copy, or Bitrix24 is asked (listQuery.ids)
	cmds map[string][]int64 // command → its ids
}

// lookup answers the commands with one query. unknown are the ones Bitrix24 has to answer.
func (s *Sync) lookup(ctx context.Context, l *lookup, out *bitrix.BatchResult) (unknown []string, err error) {
	var ids []int64
	for _, part := range l.cmds {
		ids = append(ids, part...)
	}
	rows, err := s.d.DB.Query(ctx, `select r.id, r.deleted_at is not null, case when r.deleted_at is null then `+selected+` end
		from app.crm_records r where r.entity_type_id = $1 and r.id = any($3)`, l.et, l.sel, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[int64]json.RawMessage{} // nil = deleted
	for rows.Next() {
		var id int64
		var deleted bool
		var b []byte
		if err := rows.Scan(&id, &deleted, &b); err != nil {
			return nil, err
		}
		// A contact we saw deleted counts as known. A deal doesn't: it may have moved to the Customer Center.
		if !deleted || l.et == contact {
			found[id] = b
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for k, part := range l.cmds {
		items, known := []json.RawMessage{}, true
		for _, id := range part { // sorted, as Bitrix24 answers them
			b, ok := found[id]
			known = known && ok
			if b != nil {
				items = append(items, b)
			}
		}
		if l.all && !known {
			unknown = append(unknown, k)
			continue
		}
		if err := putPage(out, k, l.et, items, len(items)); err != nil {
			return nil, err
		}
	}
	return unknown, nil
}

// selected is the SQL for the fields of record r that $2 (a command's select) asks for. No select, or "*", means all
// but the custom fields ("UF_*" adds those): a deal has 139 of them, and a list needs a handful.
const selected = `(select jsonb_object_agg(e.key, e.value) from jsonb_each(r.fields) e
	where e.key = any($2) or (starts_with(e.key, 'UF_') and 'UF_*' = any($2))
		or (not starts_with(e.key, 'UF_') and (coalesce(cardinality($2::text[]), 0) = 0 or '*' = any($2))))`

// putPage is one list command's answer.
func putPage(out *bitrix.BatchResult, k string, et int, items []json.RawMessage, total int) (err error) {
	var page any = items
	if et != contact {
		page = map[string]any{"items": items}
	}
	out.Results[k], err = json.Marshal(page)
	out.Totals[k] = total
	return err
}

var (
	reFilter = regexp.MustCompile(`^(!@|>=|<=|[@!%<>])?([A-Za-z][A-Za-z0-9_]*)$`)
	// Time fields, which are compared as times. Everything else is compared as text.
	timeFields = map[string]string{"updatedTime": "updated_at", "createdTime": "nullif(fields->>'createdTime', '')::timestamptz", "movedTime": "nullif(fields->>'movedTime', '')::timestamptz"}
)

// parseList reads a list command, or returns nil if our copy can't answer it.
func parseList(c bitrix.Cmd, fresh map[int]bool) *listQuery {
	p := plain(c.Params)
	q := &listQuery{start: int(toInt(p["start"]))}
	q.filter, _ = p["filter"].(map[string]any)
	sel, _ := p["select"].([]any)
	for _, x := range sel {
		q.sel = append(q.sel, fmt.Sprint(x))
	}
	slices.Sort(q.sel)
	switch c.Method {
	case "crm.contact.list":
		q.et = contact
		if v, byID := q.filter["@ID"]; byID && len(q.filter) == 1 {
			if q.ids = idList(v); q.ids == nil {
				return nil
			}
			q.filter = map[string]any{"@id": v}
		} // else a search by name, which is only for the people we copy
	case "crm.item.list":
		q.et = int(toInt(p["entityTypeId"]))
		if p["useOriginalUfNames"] != "Y" || q.et == contact {
			return nil
		}
		if q.et == deal && !outsideCustomerCenter(q.filter) {
			if q.ids = idList(q.filter["@id"]); q.ids == nil {
				return nil
			}
		}
	default:
		return nil
	}
	if !fresh[q.et] {
		return nil
	}
	order, _ := p["order"].(map[string]any)
	switch len(order) {
	case 0:
		q.order = "id asc"
	case 1:
		for f, dir := range order {
			col := timeFields[f]
			if f == "id" {
				col = "id"
			}
			d := strings.ToLower(fmt.Sprint(dir))
			if col == "" || (d != "asc" && d != "desc") {
				return nil
			}
			q.order = col + map[string]string{"asc": " asc nulls first", "desc": " desc nulls last"}[d] // as MySQL sorts them
		}
	default:
		return nil
	}
	if _, _, ok := where(q, 2); !ok {
		return nil
	}
	return q
}

// outsideCustomerCenter: the filter can't match a Customer Center deal, which our copy doesn't have.
func outsideCustomerCenter(filter map[string]any) bool {
	cc := strconv.Itoa(bitrix.PipelineCustomerCenter)
	if not, ok := texts(filter["!categoryId"]); ok && slices.Contains(not, cc) {
		return true
	}
	for _, k := range []string{"categoryId", "@categoryId", "stageId", "@stageId"} {
		vals, ok := texts(filter[k])
		if ok && len(vals) > 0 && !slices.ContainsFunc(vals, func(v string) bool { return v == cc || strings.HasPrefix(v, "C"+cc+":") }) {
			return true
		}
	}
	return false
}

// where turns the filter into SQL, with its arguments numbered from $from. ok is false for anything it doesn't know.
func where(q *listQuery, from int) (sql string, args []any, ok bool) {
	parts := []string{}
	for _, k := range slices.Sorted(maps.Keys(q.filter)) {
		m := reFilter.FindStringSubmatch(k)
		vals, plainValues := texts(q.filter[k])
		if m == nil || !plainValues {
			return "", nil, false
		}
		op, field := m[1], m[2]
		n := from + len(args)
		if col := timeFields[field]; col != "" {
			if len(vals) != 1 || !slices.Contains([]string{">", ">=", "<", "<="}, op) {
				return "", nil, false
			}
			at, err := time.Parse(time.RFC3339, vals[0])
			if err != nil {
				return "", nil, false
			}
			parts, args = append(parts, fmt.Sprintf("%s %s $%d", col, op, n)), append(args, at)
			continue
		}
		col := "fields->>'" + field + "'" // reFilter allows only letters, digits and _
		if field == "id" {
			col = "id::text"
			if ids := idList(q.filter[k]); (op == "@" || op == "") && ids != nil {
				parts, args = append(parts, fmt.Sprintf("id = any($%d::bigint[])", n)), append(args, ids)
				continue
			}
		}
		// shortcut: a field with several values is compared as one text, so it never matches; nothing filters on one today.
		switch op {
		case "", "@":
			parts, args = append(parts, fmt.Sprintf("%s = any($%d::text[])", col, n)), append(args, vals)
		case "!", "!@":
			parts, args = append(parts, fmt.Sprintf("not coalesce(%s, '') = any($%d::text[])", col, n)), append(args, vals)
		case "%":
			if len(vals) != 1 {
				return "", nil, false
			}
			parts, args = append(parts, fmt.Sprintf("%s ilike $%d", col, n)), append(args, likePart(vals[0]))
		default:
			return "", nil, false
		}
	}
	if len(parts) == 0 {
		return "true", nil, true
	}
	return strings.Join(parts, " and "), args, true
}

// list50 answers every page of q with one query. ok is false when a record asked for by id isn't in our copy.
func (s *Sync) list50(ctx context.Context, q *listQuery, out *bitrix.BatchResult) (ok bool, err error) {
	if q.ids != nil {
		// A contact we saw deleted counts as known. A deal doesn't: it may have moved to the Customer Center.
		var known int
		if err := s.d.DB.QueryRow(ctx, `select count(*) from app.crm_records where entity_type_id = $1 and id = any($2) and (deleted_at is null or $1 = 3)`,
			q.et, q.ids).Scan(&known); err != nil || known < len(q.ids) {
			return false, err
		}
	}
	first, last := -1, 0
	for _, start := range q.pages {
		if first < 0 || start < first {
			first = start
		}
		last = max(last, start+pageSize)
	}
	cond, args, _ := where(q, 5)
	rows, err := s.d.DB.Query(ctx, `select m.total, `+selected+`
		from (select id, row_number() over (order by `+q.order+`, id) as n, count(*) over () as total
			from app.crm_records where entity_type_id = $1 and deleted_at is null and `+cond+`) m
		join app.crm_records r on r.entity_type_id = $1 and r.id = m.id
		where m.n > $3 and m.n <= $4 order by m.n`, append([]any{q.et, q.sel, first, last}, args...)...)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	total, items := 0, []json.RawMessage{}
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&total, &b); err != nil {
			return false, err
		}
		items = append(items, b)
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	for k, start := range q.pages {
		lo := min(start-first, len(items))
		if err := putPage(out, k, q.et, items[lo:min(lo+pageSize, len(items))], total); err != nil {
			return false, err
		}
	}
	return true, nil
}

/* ───────────── params ───────────── */

// plain is params as Bitrix24 would read them.
func plain(params any) map[string]any {
	b, err := json.Marshal(params)
	if err != nil {
		return nil
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.UseNumber()
	var out map[string]any
	_ = dec.Decode(&out)
	return out
}

func toInt(v any) int64 {
	n, _ := strconv.ParseInt(fmt.Sprint(v), 10, 64)
	return n
}

// texts: a filter value (one or a list) as text. ok is false for anything but text and numbers.
func texts(v any) (out []string, ok bool) {
	list, isList := v.([]any)
	if !isList {
		list = []any{v}
	}
	for _, x := range list {
		switch x := x.(type) {
		case string:
			if x == "" {
				return nil, false // Bitrix24 reads an empty value as "not filled in"
			}
			out = append(out, x)
		case json.Number:
			out = append(out, x.String())
		default:
			return nil, false
		}
	}
	return out, true
}

// idList is v as distinct ids, or nil if it isn't a list of them.
func idList(v any) []int64 {
	vals, ok := texts(v)
	if !ok || len(vals) == 0 {
		return nil
	}
	out := make([]int64, 0, len(vals))
	for _, x := range vals {
		n, err := strconv.ParseInt(x, 10, 64)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	slices.Sort(out)
	return slices.Compact(out)
}
