package crm

// Robot steps that reach past the record they run for: a copy of it in another pipeline, reading and changing other
// items (found in our copy of the CRM), and the responsible person's head.

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// copyKeep: the standard fields a copy takes along, as Bitrix24's copy robots do (every UF_ field is copied too,
// except files, which would have to be uploaded again).
var copyKeep = map[string]bool{
	"assignedById": true, "opened": true, "companyId": true, "contactId": true, "contactIds": true, "opportunity": true,
	"isManualOpportunity": true, "currencyId": true, "mycompanyId": true, "sourceId": true, "sourceDescription": true,
	"comments": true, "typeId": true, "probability": true, "begindate": true, "closedate": true, "observers": true,
}

// copyFields: the record's fields for its copy.
func (r *bpRun) copyFields() map[string]any {
	if r.portal == nil {
		r.portal = r.m.portalNow(r.ctx, false).Portal
	}
	defs := r.portal.Fields[strconv.Itoa(r.e.ET)]
	out := map[string]any{}
	for k, v := range r.e.Item {
		keep := copyKeep[k] || strings.HasPrefix(k, "parentId") || strings.HasPrefix(k, "utm")
		if strings.HasPrefix(k, "UF_") {
			d := defs[k]
			keep = d == nil || d.Type != "file"
		}
		if keep && !bxEmpty(v) {
			out[k] = v
		}
	}
	r.m.noteLogins(r.ctx, r.portal, r.e.ET, r.e.ID, out)
	return out
}

// readResult: a read step's result, also one done before a pause (kept in its row's note).
func (r *bpRun) readResult(step string) (map[string]any, bool) {
	if got, ok := r.reads[step]; ok {
		return got, true
	}
	s, ok := r.steps[fmt.Sprintf("%d:%s", r.t.ID, step)]
	if !ok || s.Status == "failed" {
		return nil, false
	}
	got := map[string]any{}
	if err := json.Unmarshal([]byte(s.Note), &got); err != nil {
		got = map[string]any{}
	}
	if r.reads == nil {
		r.reads = map[string]map[string]any{}
	}
	r.reads[step] = got
	return got, true
}

// read finds the first other item that matches and keeps the fields later steps read, in the step's row (also in
// preview: it changes nothing). None found: the fields read as empty, as in Bitrix24. Our copy behind: the run stops
// here and the next sweep tries again, as an answer we couldn't get is not an empty one.
func (r *bpRun) read(n bpNode) error {
	found, err := r.findItems(n.EntityTypeID, n.Filter, 1)
	if errors.Is(err, errCopyBehind) {
		return err
	}
	if err != nil {
		return r.mark(r.m.d.DB, n, "failed", nil, err.Error())
	}
	got := map[string]any{}
	if len(found) > 0 {
		if r.portal == nil {
			r.portal = r.m.portalNow(r.ctx, false).Portal
		}
		for _, code := range n.Read {
			if c, ok := strings.CutSuffix(code, "_PRINTABLE"); ok {
				got[code] = r.m.printableIn(r.ctx, r.portal, n.EntityTypeID, c, docField(found[0].fields, c))
				continue
			}
			got[code] = docField(found[0].fields, code)
		}
	}
	raw, err := json.Marshal(got)
	if err != nil {
		return err
	}
	if r.reads == nil {
		r.reads = map[string]map[string]any{}
	}
	r.reads[n.ID] = got
	status := "done"
	if len(found) == 0 {
		status = "skipped"
	}
	return r.mark(r.m.d.DB, n, status, nil, string(raw))
}

// update changes other items: the one named, or every one that matches. Each is saved here first and sent to
// Bitrix24 like any change; the step's row goes with the last one. A run stopped halfway sets the same values again.
func (r *bpRun) update(n bpNode) error {
	fields := map[string]any{}
	for _, code := range sortedKeys(n.Fields) {
		v, err := bpValue(n.Fields[code], r.ref)
		if err != nil {
			return r.mark(r.m.d.DB, n, "failed", nil, fmt.Sprintf("%s: %v", code, err))
		}
		fields[writeCode(code)] = bpFieldFor(code, v)
	}
	var targets []foundItem
	if n.ItemID != "" {
		v, err := bpValue(n.ItemID, r.ref)
		if err != nil {
			return r.mark(r.m.d.DB, n, "failed", nil, err.Error())
		}
		if id := num(v); id > 0 {
			targets = append(targets, foundItem{id: id})
		}
	} else {
		var err error
		if targets, err = r.findItems(n.EntityTypeID, n.Filter, 50); errors.Is(err, errCopyBehind) {
			return err
		} else if err != nil {
			return r.mark(r.m.d.DB, n, "failed", nil, err.Error())
		}
	}
	note := fmt.Sprintf("change %d item(s) of %d: %s", len(targets), n.EntityTypeID, describe(fields))
	if len(targets) == 0 {
		return r.mark(r.m.d.DB, n, "skipped", nil, "no item matches")
	}
	if r.e.Preview {
		return r.mark(r.m.d.DB, n, "would", nil, note)
	}
	action := "robot:" + r.key(n)
	for i, t := range targets {
		last := i == len(targets)-1
		changes := []Change{}
		for _, k := range sortedKeys(fields) {
			changes = append(changes, Change{Code: k, Label: k, Before: t.fields[k], After: fields[k]})
		}
		d := LogData{Title: str(t.fields["title"]), Changes: changes, Via: "webhook"}
		saved, err := r.m.copy.Save(r.ctx, []Unsent{{EntityTypeID: n.EntityTypeID, ItemID: t.id, ContactID: num(t.fields["contactId"]),
			Fields: fields, Via: "webhook", Action: action, Log: d}}, func(tx pgx.Tx) error {
			if last {
				if err := r.mark(tx, n, "done", nil, note); err != nil {
					return err
				}
			}
			return r.m.logTx(r.ctx, tx, action, n.EntityTypeID, t.id, d)
		})
		if err != nil {
			return err
		}
		if !saved && last {
			return r.mark(r.m.d.DB, n, "failed", nil, "not in our copy")
		}
	}
	r.m.Bump(n.EntityTypeID)
	return nil
}

// errCopyBehind: our copy of a type isn't complete yet (its first full read hasn't finished), so a lookup in it
// can't be answered: the run waits for the next sweep.
var errCopyBehind = errors.New("our copy of these items is behind")

type foundItem struct {
	id     int64
	fields item
}

// findItems: items of a type in our copy that match the filter (values worked out for the record the robot runs
// for), oldest first. One "=" condition narrows the query; the rest are checked here. A group asking for "= the
// record's field" when that field is empty matches nothing: an empty key is no key (a student with no UNIVERSITY ID
// must not get the row that has none either).
func (r *bpRun) findItems(et int, groups [][]emailCond, limit int) ([]foundItem, error) {
	if !r.m.copy.Holds(r.ctx, et) {
		return nil, errCopyBehind
	}
	worked := make([][]emailCond, 0, len(groups))
	for _, g := range groups {
		var conds []emailCond
		keyless := false
		for _, c := range g {
			if strings.Contains(c.Value, "{=") {
				v, err := bpValue(c.Value, r.ref)
				if err != nil {
					return nil, err
				}
				c.Value = bpText(first(v))
				keyless = keyless || (c.Op == "=" && c.Value == "")
			}
			conds = append(conds, c)
		}
		if !keyless {
			worked = append(worked, conds)
		}
	}
	if len(worked) == 0 && len(groups) > 0 {
		return nil, nil
	}
	key, value := "", ""
	if len(worked) == 1 {
		for _, c := range worked[0] {
			if c.Op == "=" && c.Value != "" && (key == "" || strings.HasPrefix(c.Field, "UF_")) {
				key, value = writeCode(c.Field), c.Value
			}
		}
	}
	rows, err := r.m.d.DB.Query(r.ctx, `select id, fields from app.crm_records
		where entity_type_id = $1 and deleted_at is null and ($2 = '' or fields->>$2 = $3 or (jsonb_typeof(fields->$2) = 'array'
			and exists (select 1 from jsonb_array_elements_text(fields->$2) x where x = $3)))
		order by id`, et, key, value)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []foundItem
	for rows.Next() {
		var f foundItem
		var raw []byte
		if err := rows.Scan(&f.id, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &f.fields); err != nil {
			return nil, err
		}
		if matches(f.fields, worked) {
			out = append(out, f)
			if len(out) == limit {
				break
			}
		}
	}
	return out, rows.Err()
}

// matches: any group's conditions all hold for the item.
func matches(it item, groups [][]emailCond) bool {
	for _, g := range groups {
		all := true
		for _, c := range g {
			all = all && emailCond{Field: "v", Op: c.Op, Value: c.Value}.holds(item{"v": docField(it, c.Field)})
		}
		if all {
			return true
		}
	}
	return len(groups) == 0
}

// head: the head of the responsible person's department (Bitrix24's "notify the head" robots); the person
// themselves when they head it or it has none.
func (r *bpRun) head() []int64 {
	who := num(first(r.e.Item["assignedById"]))
	if who <= 0 {
		return nil
	}
	var users []struct {
		Departments []any `json:"UF_DEPARTMENT"`
	}
	if err := r.m.copy.Call(r.ctx, "user.get", map[string]any{"ID": who}, &users); err != nil || len(users) == 0 || len(users[0].Departments) == 0 {
		return []int64{who}
	}
	var deps []struct {
		Head any `json:"UF_HEAD"`
	}
	if err := r.m.copy.Call(r.ctx, "department.get", map[string]any{"ID": num(users[0].Departments[0])}, &deps); err != nil || len(deps) == 0 {
		return []int64{who}
	}
	if h := num(deps[0].Head); h > 0 && h != who {
		return []int64{h}
	}
	return []int64{who}
}
