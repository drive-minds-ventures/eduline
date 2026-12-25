package crm

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

/* ───────────── extras ───────────── */

type extras map[string]map[string]any

func (m *Module) readExtras(ctx context.Context, et int, id int64) (extras, error) {
	rows, err := m.d.DB.Query(ctx, `select key, value, updated_by, updated_at from app.crm_extras where entity_type_id = $1 and item_id = $2`, et, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := extras{}
	for rows.Next() {
		var key, by string
		var raw []byte
		var at time.Time
		if err := rows.Scan(&key, &raw, &by, &at); err != nil {
			return nil, err
		}
		var v map[string]any
		if jsonDecode(strings.NewReader(string(raw)), &v) != nil || v == nil {
			continue
		}
		v["_by"], v["_at"] = by, at.UTC().Format(d1Time)
		out[key] = v
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, m.withSealedAdmissions(ctx, et, id, out["admissions"])
}

// stripMeta drops _by and _at.
func stripMeta(x map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range x {
		if k != "_by" && k != "_at" {
			out[k] = v
		}
	}
	return out
}

// putExtra saves one extra (nil deletes it).
func (m *Module) putExtra(ctx context.Context, et int, id int64, key string, value any) error {
	return putExtraQ(ctx, m.d.DB, et, id, key, value)
}

// execer: the pool or a transaction.
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func putExtraQ(ctx context.Context, q execer, et int, id int64, key string, value any) error {
	if value == nil {
		_, err := q.Exec(ctx, `delete from app.crm_extras where entity_type_id = $1 and item_id = $2 and key = $3`, et, id, key)
		return err
	}
	a := actualFrom(ctx)
	by := a.Name
	if by == "" {
		by = a.Email
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `insert into app.crm_extras (entity_type_id, item_id, key, value, updated_by) values ($1, $2, $3, $4, $5)
		on conflict (entity_type_id, item_id, key) do update set value = excluded.value, updated_by = excluded.updated_by, updated_at = now()`,
		et, id, key, raw, by)
	return err
}

func admissionsDef(key string) *admissionsField {
	i := slices.IndexFunc(rules.Admissions, func(a admissionsField) bool { return a.Key == key })
	if i < 0 {
		return nil
	}
	return &rules.Admissions[i]
}

// PUT /admin/v1/crm/flow/extras/{et}/{id}/{key}  {value}
func (m *Module) putExtraRoute(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	key := chi.URLParam(r, "key")
	allowed := []string{}
	if et == spa() {
		allowed = itemKeys
	} else if et == 2 {
		allowed = dealKeys
	} else if et == spD2MN {
		allowed = []string{"admissions"} // the school's registration only (registration.go)
	}
	if !slices.Contains(allowed, key) {
		return httpx.NewError(http.StatusBadRequest, "bad_key", "This can’t be saved here.")
	}
	ctx := r.Context()
	persona := personaFrom(ctx)
	it, ref, err := m.ownItem(ctx, et, id)
	if err != nil {
		return err
	}
	if !CanEdit(persona, ref) {
		return errCantEdit
	}
	var in struct {
		Value any `json:"value"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	before, err := m.readExtras(ctx, et, id)
	if err != nil {
		return err
	}
	var value any
	obj, _ := in.Value.(map[string]any)
	if et == spD2MN {
		maps.DeleteFunc(obj, func(k string, _ any) bool { return !slices.Contains(registrationKeys, k) })
	}
	if in.Value != nil {
		switch key {
		case "admissions":
			// Merge: fields the person can't see stay as they were.
			merged := map[string]any{}
			for k, v := range stripMeta(before["admissions"]) {
				merged[k] = v
			}
			for k, v := range cleanAdmissions(obj, SensitiveGroupsFor(persona)) {
				if d := admissionsDef(k); d.PerItem && (d.Type == "date" || d.Type == "datetime") && v != "" {
					if _, _, ok := readDate(v); !ok { // the student reads it
						return httpx.NewError(http.StatusBadRequest, "bad_value", d.Label+": check the date.")
					}
				}
				merged[k] = v
			}
			value = merged
		case "exam":
			from := jsString(obj["fromStage"])
			if from == "" {
				from = str(it["stageId"])
			}
			value = map[string]any{"fromStage": from}
		case "materials":
			mats := map[string]any{}
			for k, v := range obj {
				if matIDRe.MatchString(k) {
					mats[k] = truthyJS(v)
				}
			}
			value = mats
		case "later":
			value = map[string]any{"reason": utf16Cut(jsString(obj["reason"]), 1000)}
		}
	}
	if raw, _ := json.Marshal(value); len(raw) > 20000 {
		return httpx.NewError(http.StatusBadRequest, "too_big", "That is too much text to save.")
	}
	// The register and passport numbers typed here are also the student's own (the contact's Never fields): they go
	// sealed into app.crm_secrets for the contracts, and on to Bitrix24 (secret_writes.go), in the same transaction.
	var never, anket map[string]string
	var student *appStudent
	if key == "admissions" {
		typed := cleanAdmissions(obj, SensitiveGroupsFor(persona))
		never = neverFromAdmissions(before["admissions"], typed)
		// The shared fields are the student's anket in the app too (anket_sync.go).
		if anket = anketChangedByStaff(before["admissions"], typed); len(anket) > 0 {
			if student, err = m.studentByContact(ctx, num(it["contactId"])); err != nil {
				return err
			}
		}
	}
	if err := m.saveWithNever(ctx, num(it["contactId"]), never, func(tx pgx.Tx) error {
		if key == "admissions" {
			adm, _ := value.(map[string]any)
			if err := m.putAdmissions(ctx, tx, et, id, adm); err != nil {
				return err
			}
			if student != nil {
				return m.anketToForms(ctx, tx, student.ID, id, anket)
			}
			return nil
		}
		return putExtraQ(ctx, tx, et, id, key, value)
	}); err != nil {
		return err
	}
	labels := map[string]string{"exam": "Шалгалтын шат", "materials": "Нэмэлт материал", "admissions": "Элсэлтийн мэдээлэл", "later": "Эргэн холбогдох шалтгаан"}
	var changes []Change
	if key == "admissions" {
		old := before["admissions"]
		for _, k := range sortedKeys(value.(map[string]any)) {
			v := value.(map[string]any)[k]
			if old[k] == v {
				continue
			}
			d := admissionsDef(k)
			c := Change{Code: "ADM." + k, Label: k, Before: old[k], After: v}
			if d != nil {
				if d.Label != "" {
					c.Label = d.Label
				}
				if d.Sensitive != "" {
					c.Before, c.After = "•••", "•••"
				}
			}
			changes = append(changes, c)
		}
	} else {
		var b any
		if before[key] != nil {
			b = stripMeta(before[key])
		}
		changes = []Change{{Code: "EXTRA." + key, Label: labels[key], Before: b, After: value}}
	}
	m.logAction(ctx, "extra", et, id, LogData{Title: str(it["title"]), Changes: changes, Via: "person"})
	return httpx.OK(w, map[string]bool{"ok": true})
}

// truthyJS is JavaScript's !!v.
func truthyJS(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case json.Number:
		f, _ := x.Float64()
		return f != 0
	case float64:
		return x != 0
	}
	return true
}

// POST /admin/v1/crm/flow/admissions/{id}/copy  {to: [ids]}: copy the admissions details to the student's other
// university items (not the per-university fields).
func (m *Module) copyAdmissions(w http.ResponseWriter, r *http.Request) error {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		return httpx.BadRequest("id must be a number")
	}
	ctx := r.Context()
	persona := personaFrom(ctx)
	it, ref, err := m.ownItem(ctx, spa(), id)
	if err != nil {
		return err
	}
	if !CanRead(persona, ref) {
		return errCantOpen
	}
	var in struct {
		To []json.Number `json:"to"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	ex, err := m.readExtras(ctx, spa(), id)
	if err != nil {
		return err
	}
	shared := map[string]any{}
	for k, v := range stripMeta(ex["admissions"]) {
		if d := admissionsDef(k); d == nil || !d.PerItem {
			shared[k] = v
		}
	}
	done := []int64{}
	seen := map[int64]bool{}
	for _, n := range in.To {
		target, _ := n.Int64()
		if target == 0 || target == id || seen[target] || len(seen) >= 10 {
			continue
		}
		seen[target] = true
		t, tref, err := m.ownItem(ctx, spa(), target)
		if err != nil {
			return err
		}
		// Only the same student's items.
		if c := num(t["contactId"]); c == 0 || c != num(it["contactId"]) || !ofDeal(t, num(it["parentId2"])) || !CanEdit(persona, tref) {
			continue
		}
		cur, err := m.readExtras(ctx, spa(), target)
		if err != nil {
			return err
		}
		next := stripMeta(cur["admissions"])
		for k, v := range shared {
			next[k] = v
		}
		if err := m.putAdmissions(ctx, m.d.DB, spa(), target, next); err != nil {
			return err
		}
		m.logAction(ctx, "extra", spa(), target, LogData{Title: str(t["title"]), Via: "person",
			Changes: []Change{{Code: "ADM.copy", Label: "Элсэлтийн мэдээлэл хуулсан", After: fmt.Sprintf("#%d", id)}}})
		done = append(done, target)
	}
	return httpx.OK(w, map[string]any{"ok": true, "copied": done})
}
