package crm

// Record lists and one record, read live from Bitrix24. Every row is checked with
// CanRead/CanEdit, and every field the persona may not see (sensitive groups, plus the API's Never fields)
// is left out before it leaves the API.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
)

// Smart processes (apps/admin/shared/teams.ts SP).
const (
	spSurgalt = 1038
	spD4      = 1042
	spD2MN    = 1046
	spD2KR    = 1050
	spSeasons = 1056
	spClasses = 1062
	spAlumni  = 1068
	spRefund  = 1080
)

var baseSelect = []string{"id", "title", "stageId", "categoryId", "assignedById", "updatedTime", "createdTime", "movedTime", "contactId", "parentId2", "opportunity", "currencyId"}

// contactBasic: contact fields a list may ask for besides the contact's own UF_ fields.
var contactBasic = []string{"LAST_NAME", "NAME", "SECOND_NAME", "BIRTHDATE"}

// listSystem: system fields a list may ask for, by entity type (the deal's "Тайлбар").
var listSystem = map[string]struct {
	item  string
	types []int
}{"COMMENTS": {"comments", []int{2}}}

// systemFields are the record card's non-UF fields: code → crm.item key.
var systemFields = map[string]string{
	"TITLE": "title", "ASSIGNED_BY_ID": "assignedById", "COMMENTS": "comments", "OPPORTUNITY": "opportunity",
	"SOURCE_DESCRIPTION": "sourceDescription", "BEGINDATE": "begindate", "CLOSEDATE": "closedate",
}

// item is one Bitrix24 record as crm.item.* returns it; numbers stay json.Number so values pass through.
type item map[string]any

func decodeItems(raw json.RawMessage, key string) []item {
	if len(raw) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if key == "" {
		var list []item
		_ = dec.Decode(&list)
		return list
	}
	var wrap map[string]json.RawMessage
	if dec.Decode(&wrap) != nil {
		return nil
	}
	return decodeItems(wrap[key], "")
}

func decodeItem(raw json.RawMessage, key string) item {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var wrap map[string]json.RawMessage
	if dec.Decode(&wrap) != nil {
		return nil
	}
	if key == "" {
		var it item
		dec = json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		_ = dec.Decode(&it)
		return it
	}
	var it item
	dec = json.NewDecoder(bytes.NewReader(wrap[key]))
	dec.UseNumber()
	if dec.Decode(&it) != nil {
		return nil
	}
	return it
}

// num reads an id-like value (number or numeric string); 0 when missing.
func num(v any) int64 {
	switch x := v.(type) {
	case json.Number:
		n, _ := x.Int64()
		if n == 0 {
			f, _ := x.Float64()
			n = int64(f)
		}
		return n
	case string:
		n, _ := strconv.ParseInt(x, 10, 64)
		return n
	case float64:
		return int64(x)
	case int64:
		return x
	case int:
		return int64(x)
	}
	return 0
}

func nullable(n int64) *int64 {
	if n == 0 {
		return nil
	}
	return &n
}

func str(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func refOf(et int, it item) RecordRef {
	r := RecordRef{EntityTypeID: et, CategoryID: int(num(it["categoryId"])), StageID: str(it["stageId"]), AssignedByID: nullable(num(it["assignedById"]))}
	if fs := whereFields[et]; fs != nil {
		r.Values = map[string]any{}
		for _, f := range fs {
			v, ok := it[f]
			if !ok || v == nil {
				v = it[camelUF(f)]
			}
			r.Values[f] = v
		}
	}
	return r
}

// camelUF: crm.item's camelCase name of a custom field (UF_CRM_23_REFUND_TYPE → ufCrm23RefundType), for reads
// made without useOriginalUfNames.
func camelUF(code string) string {
	parts := strings.Split(strings.ToLower(code), "_")
	for i := 1; i < len(parts); i++ {
		if parts[i] != "" {
			parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
		}
	}
	return strings.Join(parts, "")
}

func bitrixEntity(et int) bitrix.Entity {
	switch et {
	case 2:
		return bitrix.EntityDeal
	case 3:
		return bitrix.EntityContact
	}
	return bitrix.EntitySPA
}

// HiddenFor: fields of an entity type this persona may not see: sensitive groups outside their teams' and
// role's reach, the API's Never fields (for everyone), and most of a student's file for KT's own people (outsider.go).
func HiddenFor(p *Portal, persona Persona, et int) map[string]bool {
	out := HiddenCodes(p, persona, et)
	e, outsider := bitrixEntity(et), KTOutsider(persona)
	for code := range p.Fields[strconv.Itoa(et)] {
		if bitrix.Never(e, code) || (outsider && hiddenFromOutsider(et, code)) {
			out[code] = true
		}
	}
	return out
}

/* ───────────── list cache ───────────── */

// listCache keeps list answers for a minute; Bump (writes, Bitrix24 events) makes the next list refetch.
type listCache struct {
	mu   sync.Mutex
	ver  map[int]int64
	rows map[string]ttlEntry
}

func newListCache() *listCache { return &listCache{ver: map[int]int64{}, rows: map[string]ttlEntry{}} }

// Bump marks an entity type's lists stale.
func (m *Module) Bump(et int) {
	c := m.lists
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ver[et] = time.Now().UnixNano()
	for k, e := range c.rows { // drop expired entries while here
		if time.Now().After(e.expires) {
			delete(c.rows, k)
		}
	}
}

func (c *listCache) versions(types []int) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	parts := make([]string, len(types))
	for i, t := range types {
		parts[i] = strconv.FormatInt(c.ver[t], 10)
	}
	return strings.Join(parts, ".")
}

func (c *listCache) get(key string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.rows[key]
	if !ok || time.Now().After(e.expires) {
		return nil, false
	}
	return e.v, true
}

func (c *listCache) put(key string, v any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rows[key] = ttlEntry{v: v, expires: time.Now().Add(time.Minute)}
}

/* ───────────── lists ───────────── */

// ListQuery is GET /records' query.
type ListQuery struct {
	Team            string   `json:"team,omitempty"`
	Mine            bool     `json:"mine,omitempty"`
	EntityTypeID    *int     `json:"entityTypeId,omitempty"`
	CategoryID      *int     `json:"categoryId,omitempty"`
	Stage           string   `json:"stage,omitempty"`
	Active          bool     `json:"active"`
	Text            string   `json:"text,omitempty"`
	Columns         []string `json:"columns,omitempty"`
	IncludeReadOnly bool     `json:"includeReadOnly,omitempty"`
	AssignedTo      int64    `json:"assignedTo,omitempty"`
	CategoryIDs     []int    `json:"categoryIds,omitempty"`
	ParentColumns   []string `json:"parentColumns,omitempty"`
	ContactColumns  []string `json:"contactColumns,omitempty"`
	Own             bool     `json:"own,omitempty"`        // the teams' own columns (own_values.go)
	MovedSince      string   `json:"movedSince,omitempty"` // RFC 3339: only records that reached their stage since then
	Oldest          bool     `json:"oldest,omitempty"`     // longest in their stage first, so a cut list (maxPerPipe) keeps those
}

func splitList(s string, max int) []string {
	var out []string
	for _, x := range strings.Split(s, ",") {
		if x != "" {
			out = append(out, x)
		}
	}
	if max > 0 && len(out) > max {
		out = out[:max]
	}
	return out
}

func optInt(s string) *int {
	if s == "" {
		return nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return nil
	}
	return &n
}

func listQueryFrom(q url.Values) ListQuery {
	lq := ListQuery{
		Team: q.Get("team"), Mine: q.Get("mine") == "1", EntityTypeID: optInt(q.Get("entityTypeId")), CategoryID: optInt(q.Get("categoryId")),
		Stage: q.Get("stage"), Active: q.Get("active") != "0", Text: q.Get("text"), Columns: splitList(q.Get("columns"), 80),
		IncludeReadOnly: q.Get("readonly") == "1", Own: q.Get("own") == "1", Oldest: q.Get("oldest") == "1", ParentColumns: splitList(q.Get("parentColumns"), 20), ContactColumns: splitList(q.Get("contactColumns"), 20),
	}
	if a := optInt(q.Get("assignedTo")); a != nil {
		lq.AssignedTo = int64(*a)
	}
	if t, err := time.Parse(time.RFC3339, q.Get("movedSince")); err == nil {
		lq.MovedSince = t.UTC().Format(time.RFC3339)
	}
	for _, c := range splitList(q.Get("categoryIds"), 0) {
		if n, err := strconv.Atoi(c); err == nil {
			lq.CategoryIDs = append(lq.CategoryIDs, n)
		}
	}
	return lq
}

// scopesForQuery: which pipelines (and stages) a list reads, merged to one query per pipeline.
func scopesForQuery(p Persona, q ListQuery) []Scope {
	var scopes []Scope
	switch {
	case q.Team != "":
		t := TeamByID(q.Team)
		if t == nil || (p.Role != RoleAdmin && !p.Overview && !slices.Contains(p.Teams, t.ID)) {
			return nil
		}
		scopes = teamScopes(p, t)
	case p.Role == RoleAdmin:
		// Admins: every team's pipelines, whole (no queue stage limits).
		for _, t := range rules.Teams {
			for _, s := range t.Scopes {
				scopes = append(scopes, Scope{EntityTypeID: s.EntityTypeID, CategoryID: s.CategoryID, Access: "edit"})
			}
		}
	default:
		for _, s := range ScopesFor(p) {
			if s.EntityTypeID != -1 && s.EntityTypeID != spSeasons {
				scopes = append(scopes, s)
			}
		}
	}
	scopes = slices.DeleteFunc(scopes, func(s Scope) bool {
		return (q.EntityTypeID != nil && s.EntityTypeID != *q.EntityTypeID) ||
			(q.CategoryID != nil && s.CategoryID != *q.CategoryID) ||
			(len(q.CategoryIDs) > 0 && !slices.Contains(q.CategoryIDs, s.CategoryID)) ||
			(!q.IncludeReadOnly && q.CategoryID == nil && s.Access != "edit")
	})
	var order []string
	merged := map[string]*Scope{}
	for _, s := range scopes {
		// Own-records scopes and field conditions stay separate queries.
		w := ""
		if s.Where != nil {
			b, _ := json.Marshal(s.Where)
			w = string(b)
		}
		k := fmt.Sprintf("%d:%d:%v:%s", s.EntityTypeID, s.CategoryID, s.Own, w)
		prev := merged[k]
		if prev == nil {
			c := s
			c.Stages = slices.Clone(s.Stages)
			merged[k] = &c
			order = append(order, k)
			continue
		}
		if prev.Stages != nil && s.Stages != nil {
			prev.Stages = append(prev.Stages, s.Stages...)
		} else {
			prev.Stages = nil
		}
	}
	out := make([]Scope, len(order))
	for i, k := range order {
		out[i] = *merged[k]
	}
	return out
}

// Row is one record in a list.
type Row struct {
	ReviewCount   int               `json:"reviewCount,omitempty"`
	AccountID     string            `json:"accountId,omitempty"` // the student's app account; with accounts=1
	Key           string            `json:"key"`
	EntityTypeID  int               `json:"entityTypeId"`
	ID            int64             `json:"id"`
	Title         any               `json:"title"`
	StageID       string            `json:"stageId"`
	CategoryID    int               `json:"categoryId"`
	AssignedByID  *int64            `json:"assignedById"`
	UpdatedTime   any               `json:"updatedTime"`
	CreatedTime   any               `json:"createdTime,omitempty"`
	MovedTime     any               `json:"movedTime,omitempty"`
	ContactID     *int64            `json:"contactId"`
	ParentID2     *int64            `json:"parentId2,omitempty"`
	Opportunity   any               `json:"opportunity,omitempty"`
	CurrencyID    string            `json:"currencyId,omitempty"`
	ContractCode  string            `json:"contractCode,omitempty"`  // deals: the number on the newest contract (contract_numbers.go)
	ContractDocNo string            `json:"contractDocNo,omitempty"` // that contract's running number in Bitrix24, when it made it
	Fee           *feeOnList        `json:"fee,omitempty"`           // deals waiting for a fee: said paid, or gone ahead unpaid (fee_state.go)
	Values        map[string]any    `json:"values,omitempty"`
	DealID        int64             `json:"dealId,omitempty"` // the deal the teams' own columns are kept on; with own=1
	Own           map[string]string `json:"own,omitempty"`    // own_values.go; with own=1
	CanEdit       bool              `json:"canEdit"`
	Contact       *RowContact       `json:"contact,omitempty"`
	Parent        *RowParent        `json:"parent,omitempty"`
	*NextStep                       // what comes next (next_step.go); lists only, not search
	work          map[string]any    // the values NextStep is worked out from; never sent
}

type RowContact struct {
	ID     int64          `json:"id"`
	Name   string         `json:"name"`
	Phone  string         `json:"phone"`
	Email  string         `json:"email"`
	Values map[string]any `json:"values,omitempty"`
}

type RowParent struct {
	ID      int64          `json:"id"`
	Title   any            `json:"title"`
	StageID string         `json:"stageId"`
	Values  map[string]any `json:"values"`
}

type ListResult struct {
	Rows      []*Row `json:"rows"`
	Truncated bool   `json:"truncated"`         // a pipeline has more than maxPerPipe
	Partial   bool   `json:"partial,omitempty"` // Bitrix24 refused a part of the list, so rows are missing
}

const maxPerPipe = 1000

func (m *Module) listRecords(ctx context.Context, portal *Portal, p Persona, q ListQuery) (ListResult, error) {
	scopes := scopesForQuery(p, q)
	if len(scopes) == 0 {
		return ListResult{Rows: []*Row{}}, nil
	}
	type query struct {
		scope  Scope
		params map[string]any
		extra  []string
		sys    []string
		work   []string
	}
	order := map[string]string{"updatedTime": "DESC"}
	if q.Oldest {
		order = map[string]string{"movedTime": "ASC"}
	}
	queries := make([]query, len(scopes))
	types := []int{3}
	for i, s := range scopes {
		if !slices.Contains(types, s.EntityTypeID) {
			types = append(types, s.EntityTypeID)
		}
		filter := map[string]any{"categoryId": s.CategoryID}
		stages := s.Stages
		pipe := portal.PipelineOf(s.EntityTypeID, s.CategoryID)
		switch {
		case q.Stage != "":
			if stages == nil {
				stages = []string{q.Stage}
			}
			stages = slices.DeleteFunc(slices.Clone(stages), func(x string) bool { return x != q.Stage })
		case q.Active && stages == nil && pipe != nil:
			stages = []string{}
			for _, st := range pipe.Stages {
				if st.Semantics == "process" {
					stages = append(stages, st.ID)
				}
			}
		}
		if stages != nil {
			if len(stages) == 0 {
				stages = []string{"__none__"}
			}
			filter["@stageId"] = stages
		}
		if q.Mine && p.BitrixUserID != nil {
			filter["assignedById"] = *p.BitrixUserID
		}
		if q.AssignedTo != 0 {
			filter["assignedById"] = q.AssignedTo
		}
		// Consultants see only their own students, as in Bitrix24 (role permission "SELF"). Last, so nothing the
		// request asks for replaces it.
		if s.Own {
			if p.BitrixUserID != nil {
				filter["assignedById"] = *p.BitrixUserID
			} else {
				filter["assignedById"] = -1
			}
		}
		if q.Text != "" {
			filter["%title"] = q.Text
		}
		if q.MovedSince != "" {
			filter[">=movedTime"] = q.MovedSince
		}
		// A team that sees only some types of record (the Seoul accountant: Seoul service-fee refunds).
		if s.Where != nil && s.Where.In != nil {
			filter["@"+s.Where.Field] = s.Where.In
		}
		if s.Where != nil && s.Where.NotIn != nil {
			filter["!@"+s.Where.Field] = s.Where.NotIn
		}
		hidden := HiddenFor(portal, p, s.EntityTypeID)
		defs := portal.Fields[strconv.Itoa(s.EntityTypeID)]
		var extra, sys []string
		for _, c := range q.Columns {
			if strings.HasPrefix(c, "UF_") && defs[c] != nil && !hidden[c] {
				extra = append(extra, c)
			}
			if ls, ok := listSystem[c]; ok && slices.Contains(ls.types, s.EntityTypeID) {
				sys = append(sys, c)
			}
		}
		sel := slices.Clone(baseSelect)
		sel = append(sel, whereFields[s.EntityTypeID]...)
		sel = append(sel, extra...)
		var work []string
		for _, c := range stepColumns(portal, s.EntityTypeID, s.CategoryID) {
			if defs[c] == nil || hidden[c] {
				continue
			}
			work = append(work, c)
			if !slices.Contains(sel, c) {
				sel = append(sel, c)
			}
		}
		for _, c := range sys {
			sel = append(sel, listSystem[c].item)
		}
		queries[i] = query{scope: s, extra: extra, sys: sys, work: work, params: map[string]any{
			"entityTypeId": s.EntityTypeID, "filter": filter, "select": sel, "order": order, "useOriginalUfNames": "Y",
		}}
	}

	keyJSON, _ := json.Marshal(struct {
		P Persona
		Q ListQuery
	}{p, q})
	sum := sha256.Sum256([]byte(m.lists.versions(types) + "|" + string(keyJSON)))
	cacheKey := hex.EncodeToString(sum[:16])
	// Our copy is fast and newer than a minute-old answer; only lists that ask Bitrix24 are kept.
	pipes := make([][2]int, len(scopes))
	for i, s := range scopes {
		pipes[i] = pipeKey(s.EntityTypeID, s.CategoryID)
	}
	keep := !m.copy.Copied(ctx, pipes)
	if v, ok := m.lists.get(cacheKey); ok && keep {
		return v.(ListResult), nil
	}

	withStart := func(params map[string]any, start int) map[string]any {
		out := make(map[string]any, len(params)+1)
		for k, v := range params {
			out[k] = v
		}
		out["start"] = start
		return out
	}
	// Bitrix24 says how many pages there are with the first one. Our copy answers them all with one query.
	firstPages := 50
	if !keep {
		firstPages = maxPerPipe
	}
	pageKey := func(i, start int) string { return fmt.Sprintf("q%d_%d", i, start) }
	firstCmds := map[string]bitrix.Cmd{}
	for i, x := range queries {
		for start := 0; start < firstPages; start += 50 {
			firstCmds[pageKey(i, start)] = bitrix.Cmd{Method: "crm.item.list", Params: withStart(x.params, start)}
		}
	}
	first, err := m.copy.Batch(ctx, firstCmds)
	if err != nil {
		return ListResult{}, err
	}
	more := map[string]bitrix.Cmd{}
	for i, x := range queries {
		total := min(first.Totals[pageKey(i, 0)], maxPerPipe)
		for start := firstPages; start < total; start += 50 {
			more[pageKey(i, start)] = bitrix.Cmd{Method: "crm.item.list", Params: withStart(x.params, start)}
		}
	}
	rest := bitrix.BatchResult{}
	if len(more) > 0 {
		if rest, err = m.copy.Batch(ctx, more); err != nil {
			return ListResult{}, err
		}
	}
	res := ListResult{Rows: []*Row{}}
	// One page failing doesn't fail a batch. The rest of the list is still useful, but never passes for all of it.
	if failed := len(first.Errors) + len(rest.Errors); failed > 0 {
		var why string
		for _, errs := range []map[string]string{rest.Errors, first.Errors} {
			for _, k := range sortedKeys(errs) {
				why = errs[k]
			}
		}
		if len(first.Errors) == len(firstCmds) {
			return ListResult{}, errString(why)
		}
		slog.WarnContext(ctx, "crm: a list is missing pages", "failed", failed, "of", len(firstCmds)+len(more), "err", why)
		res.Partial = true
	}
	seen := map[string]bool{}
	for i, x := range queries {
		if first.Totals[pageKey(i, 0)] > maxPerPipe {
			res.Truncated = true
		}
		var items []item
		for start := 0; start < maxPerPipe; start += 50 {
			from := rest
			if start < firstPages {
				from = first
			}
			items = append(items, decodeItems(from.Results[pageKey(i, start)], "items")...)
		}
		et := x.scope.EntityTypeID
		for _, it := range items {
			id := num(it["id"])
			if id == 0 {
				continue // not a record (an empty answer from Bitrix24)
			}
			key := fmt.Sprintf("%d:%d", et, id)
			ref := refOf(et, it)
			// The filter above already did this; checked again in case it was ignored: a row outside the person's
			// scope never leaves the server.
			if !scopeMatches(x.scope, ref) || !ownOK(x.scope, p, ref) || seen[key] || refundHidden(p, ref) ||
				(x.scope.Stages != nil && !slices.Contains(x.scope.Stages, ref.StageID)) {
				continue
			}
			seen[key] = true
			moved := it["movedTime"]
			if moved == nil || moved == "" {
				moved = it["updatedTime"]
			}
			row := &Row{Key: key, EntityTypeID: et, ID: id, Title: it["title"], StageID: str(it["stageId"]), CategoryID: ref.CategoryID,
				AssignedByID: ref.AssignedByID, UpdatedTime: it["updatedTime"], CreatedTime: it["createdTime"], MovedTime: moved,
				ContactID: nullable(num(it["contactId"])), ParentID2: nullable(num(it["parentId2"])), Opportunity: it["opportunity"], CurrencyID: jsString(it["currencyId"]),
				Values: map[string]any{}, CanEdit: CanEdit(p, ref), work: map[string]any{}}
			for _, c := range x.work {
				row.work[c] = it[c]
			}
			for _, c := range x.extra {
				row.Values[c] = it[c]
			}
			for _, c := range x.sys {
				row.Values[c] = it[listSystem[c].item]
			}
			res.Rows = append(res.Rows, row)
		}
	}
	logins := map[int][]loginsOf{}
	for _, r := range res.Rows {
		x := loginsOf{id: r.ID, values: r.Values}
		if r.ContactID != nil {
			x.contactID = *r.ContactID
		}
		y := x
		y.values = r.work
		logins[r.EntityTypeID] = append(logins[r.EntityTypeID], x, y)
	}
	for et, list := range logins {
		if err := m.showLogins(ctx, portal, et, list); err != nil {
			return ListResult{}, err
		}
	}
	if err := m.addNextSteps(ctx, portal, p, res.Rows); err != nil {
		return ListResult{}, err
	}
	contactHidden := HiddenFor(portal, p, 3)
	contactDefs := portal.Fields["3"]
	var contactCols []string
	for _, c := range q.ContactColumns {
		if slices.Contains(contactBasic, c) || (strings.HasPrefix(c, "UF_") && contactDefs[c] != nil && !contactHidden[c]) {
			contactCols = append(contactCols, c)
		}
	}
	if err := m.attachContacts(ctx, res.Rows, contactCols); err != nil {
		return ListResult{}, err
	}
	if q.Own || len(q.ParentColumns) > 0 {
		if err := m.attachDeals(ctx, res.Rows); err != nil {
			return ListResult{}, err
		}
	}
	if q.Own {
		if err := m.attachOwn(ctx, p, res.Rows); err != nil {
			return ListResult{}, err
		}
	}
	if len(q.ParentColumns) > 0 {
		if err := m.attachParents(ctx, portal, p, res.Rows, q.ParentColumns); err != nil {
			return ListResult{}, err
		}
	}
	if err := m.attachFees(ctx, res.Rows); err != nil {
		return ListResult{}, err
	}
	if err := m.attachContractCodes(ctx, res.Rows); err != nil {
		return ListResult{}, err
	}
	sort.SliceStable(res.Rows, func(a, b int) bool { return str(res.Rows[a].UpdatedTime) > str(res.Rows[b].UpdatedTime) })
	if keep && !res.Partial { // a list with a part missing is asked again next time
		m.lists.put(cacheKey, res)
	}
	return res, nil
}

// attachParents brings the parent deal's title, stage and chosen fields onto smart-process rows (after attachDeals).
func (m *Module) attachParents(ctx context.Context, portal *Portal, p Persona, rows []*Row, cols []string) error {
	hidden := HiddenFor(portal, p, 2)
	defs := portal.Fields["2"]
	var fields []string
	for _, c := range cols {
		if strings.HasPrefix(c, "UF_") && defs[c] != nil && !hidden[c] {
			fields = append(fields, c)
		}
	}
	var ids []int64
	for _, r := range rows {
		if r.EntityTypeID != 2 && r.DealID != 0 && !slices.Contains(ids, r.DealID) {
			ids = append(ids, r.DealID)
		}
	}
	byID, err := m.dealsByID(ctx, ids, fields)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.EntityTypeID == 2 {
			continue
		}
		d := byID[r.DealID]
		if d == nil || !CanRead(p, refOf(2, d)) {
			continue
		}
		vals := map[string]any{}
		for _, c := range fields {
			vals[c] = d[c]
		}
		r.Parent = &RowParent{ID: num(d["id"]), Title: d["title"], StageID: str(d["stageId"]), Values: vals}
	}
	return nil
}

// dealsByID reads deals with these fields besides the ones CanRead needs.
func (m *Module) dealsByID(ctx context.Context, ids []int64, fields []string) (map[int64]item, error) {
	byID := map[int64]item{}
	if len(ids) == 0 {
		return byID, nil
	}
	sel := append([]string{"id", "title", "stageId", "categoryId", "assignedById"}, fields...)
	cmds := map[string]bitrix.Cmd{}
	for i := 0; i < len(ids); i += 50 {
		cmds[fmt.Sprintf("p%d", i)] = bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{
			"entityTypeId": 2, "filter": map[string]any{"@id": ids[i:min(i+50, len(ids))]}, "select": sel, "useOriginalUfNames": "Y"}}
	}
	res, err := m.copy.Batch(ctx, cmds)
	if err != nil {
		return nil, err
	}
	for _, raw := range res.Results {
		for _, d := range decodeItems(raw, "items") {
			byID[num(d["id"])] = d
		}
	}
	return byID, nil
}

// firstValue is the first VALUE of a multi-field (PHONE, EMAIL).
func firstValue(v any) string {
	list, _ := v.([]any)
	if len(list) == 0 {
		return ""
	}
	m, _ := list[0].(map[string]any)
	return str(m["VALUE"])
}

func allValues(v any) []string {
	out := []string{}
	list, _ := v.([]any)
	for _, x := range list {
		if m, ok := x.(map[string]any); ok {
			out = append(out, str(m["VALUE"]))
		}
	}
	return out
}

func joinNonEmpty(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), " ")
}

// attachContacts brings each row's student (contact): name, first phone and e-mail, and asked-for fields.
func (m *Module) attachContacts(ctx context.Context, rows []*Row, extra []string) error {
	var ids []int64
	for _, r := range rows {
		if r.ContactID != nil && !slices.Contains(ids, *r.ContactID) {
			ids = append(ids, *r.ContactID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	sel := []string{"ID", "NAME", "LAST_NAME", "PHONE", "EMAIL"}
	for _, c := range extra {
		if !slices.Contains(sel, c) {
			sel = append(sel, c)
		}
	}
	cmds := map[string]bitrix.Cmd{}
	for i := 0; i < len(ids); i += 50 {
		cmds[fmt.Sprintf("c%d", i)] = bitrix.Cmd{Method: "crm.contact.list", Params: map[string]any{
			"filter": map[string]any{"@ID": ids[i:min(i+50, len(ids))]}, "select": sel}}
	}
	res, err := m.copy.Batch(ctx, cmds)
	if err != nil {
		return err
	}
	byID := map[int64]item{}
	for _, raw := range res.Results {
		for _, c := range decodeItems(raw, "") {
			byID[num(c["ID"])] = c
		}
	}
	for _, r := range rows {
		if r.ContactID == nil {
			continue
		}
		c := byID[*r.ContactID]
		if c == nil {
			continue
		}
		rc := &RowContact{ID: num(c["ID"]), Name: joinNonEmpty(str(c["LAST_NAME"]), str(c["NAME"])), Phone: firstValue(c["PHONE"]), Email: firstValue(c["EMAIL"])}
		if len(extra) > 0 {
			rc.Values = map[string]any{}
			for _, k := range extra {
				rc.Values[k] = c[k]
			}
		}
		r.Contact = rc
	}
	return nil
}
