package crm

// The table columns the teams kept in their own spreadsheets and a deal has no field for: admission round and exam
// fee per school, new or transfer, the parent's phone, the payments received. The list is apps/admin/shared/ownFields.ts
// (rules.json). They live here only (app.crm_own_values) and never go to Bitrix24. The payments are the team's
// notes of what arrived; the finance module's own payments stay what accounting confirmed.

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const (
	ownParentPhone = "OWN_PARENT_PHONE"
	ownPayOK       = "OWN_PAY_OK"
	ownCode        = "OWN_CODE"
	ownContractNo  = "OWN_CONTRACT_NO"
)

type ownField struct {
	Code    string `json:"code"`
	Type    string `json:"type"` // string | enumeration | money | date | boolean
	Label   string `json:"label"`
	Options []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"options"`
	Manager bool `json:"manager"` // only a manager fills it in
	// A payment figure: changing one takes this check of the manager's off ("" for the other columns). Seoul checks each
	// school's line by itself; the other teams check the student once (OWN_PAY_OK).
	Check string `json:"check"`
}

func ownFieldOf(code string) *ownField {
	i := slices.IndexFunc(rules.OwnFields, func(f ownField) bool { return f.Code == code })
	if i < 0 {
		return nil
	}
	return &rules.OwnFields[i]
}

// clean is a typed value as it is kept; "" empties the cell.
func (f *ownField) clean(v any) (string, error) {
	s := strings.TrimSpace(jsString(v))
	bad := httpx.NewError(http.StatusBadRequest, "bad_value", f.Label+": check what you typed.")
	switch f.Type {
	case "enumeration":
		if s != "" && !slices.ContainsFunc(f.Options, func(o struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}) bool {
			return o.ID == s
		}) {
			return "", bad
		}
	case "money":
		if s == "" {
			return "", nil
		}
		s, _, _ = strings.Cut(s, "|")
		n, err := strconv.ParseFloat(strings.NewReplacer(",", "", " ", "", "₩", "", "₮", "").Replace(s), 64)
		// Below zero is money given back, as the teams write it in their sheets
		if err != nil || math.IsNaN(n) || math.Abs(n) > 1e11 {
			return "", bad
		}
		return strconv.FormatFloat(math.Round(n*100)/100, 'f', -1, 64), nil
	case "date":
		if s != "" && !isDate(s) {
			return "", bad
		}
	case "boolean":
		if s == "Y" || s == "true" {
			return "Y", nil
		}
		return "", nil
	default:
		return textIn(s, 500), nil
	}
	return s, nil
}

// shown is a kept value as the log reads it: an option by its name.
func (f *ownField) shown(v string) any {
	if v == "" {
		return nil
	}
	for _, o := range f.Options {
		if o.ID == v {
			return o.Name
		}
	}
	return v
}

type rowsQuery interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func ownValues(ctx context.Context, q rowsQuery, deals []int64) (map[int64]map[string]string, error) {
	out := map[int64]map[string]string{}
	rows, err := q.Query(ctx, `select deal_id, field, value from app.crm_own_values where deal_id = any($1)`, deals)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var field, value string
		if err := rows.Scan(&id, &field, &value); err != nil {
			return nil, err
		}
		if out[id] == nil {
			out[id] = map[string]string{}
		}
		out[id][field] = value
	}
	return out, rows.Err()
}

// guardianPhones: the phone of the parent each student invited in the app, by the student's contact.
func (m *Module) guardianPhones(ctx context.Context, contacts []int64) (map[int64]string, error) {
	out := map[int64]string{}
	rows, err := m.d.DB.Query(ctx, `select distinct on (s.bitrix_contact_id) s.bitrix_contact_id, g.phone
		from app.guardian_links g join app.students s on s.account_id = g.student_id
		where s.bitrix_contact_id = any($1) and g.status <> 'revoked' and g.phone <> ''
		order by s.bitrix_contact_id, g.status = 'active' desc, g.id`, contacts)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var phone string
		if err := rows.Scan(&id, &phone); err != nil {
			return nil, err
		}
		out[id] = phone
	}
	return out, rows.Err()
}

// attachDeals names each row's deal (Row.DealID): a deal is its own, an item's is its parentId2 or, as robots leave
// that empty, the contact's newest deal in the pipeline that makes such items (itemDealID, for a whole list).
func (m *Module) attachDeals(ctx context.Context, rows []*Row) error {
	type key struct {
		et      int
		contact int64
	}
	need := map[int][]int64{}
	for _, r := range rows {
		switch {
		case r.EntityTypeID == 2:
			r.DealID = r.ID
		case r.ParentID2 != nil:
			r.DealID = *r.ParentID2
		case r.ContactID != nil && !slices.Contains(need[r.EntityTypeID], *r.ContactID):
			need[r.EntityTypeID] = append(need[r.EntityTypeID], *r.ContactID)
		}
	}
	const chunk, pages = 25, 2 // a student has few deals in one pipeline: two pages of 50 hold 25 students' deals
	cmds := map[string]bitrix.Cmd{}
	for et, contacts := range need {
		for i := 0; i < len(contacts); i += chunk {
			for p := range pages {
				cmds[fmt.Sprintf("d%d_%d_%d", et, i, p)] = bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{"entityTypeId": 2,
					"filter": map[string]any{"@contactId": contacts[i:min(i+chunk, len(contacts))], "@categoryId": dealPipelines(et)},
					"select": []string{"id", "contactId"}, "order": map[string]string{"id": "DESC"}, "start": p * 50}}
			}
		}
	}
	if len(cmds) == 0 {
		return nil
	}
	res, err := m.copy.Batch(ctx, cmds)
	if err != nil {
		return err
	}
	newest := map[key]int64{}
	for name, raw := range res.Results {
		var et int
		if _, err := fmt.Sscanf(name, "d%d_", &et); err != nil {
			return err
		}
		for _, d := range decodeItems(raw, "items") {
			k := key{et, num(d["contactId"])}
			newest[k] = max(newest[k], num(d["id"]))
		}
	}
	for _, r := range rows {
		if r.DealID == 0 && r.ContactID != nil {
			r.DealID = newest[key{r.EntityTypeID, *r.ContactID}]
		}
	}
	return nil
}

// attachOwn brings the teams' own columns onto rows whose deal is known. A parent's phone nobody wrote is the one the
// student gave when inviting the parent in the app. Rows whose deal this person may not open lose their DealID.
func (m *Module) attachOwn(ctx context.Context, p Persona, rows []*Row) error {
	var others []int64
	for _, r := range rows {
		if r.EntityTypeID != 2 && r.DealID != 0 && !slices.Contains(others, r.DealID) {
			others = append(others, r.DealID)
		}
	}
	byID, err := m.dealsByID(ctx, others, nil)
	if err != nil {
		return err
	}
	var deals, contacts []int64
	for _, r := range rows {
		// Someone who sees the item but may not open its deal (documents, KT) gets nothing of the deal here either
		if d := byID[r.DealID]; r.EntityTypeID != 2 && (d == nil || !CanRead(p, refOf(2, d))) {
			r.DealID = 0
		}
		if r.DealID == 0 {
			continue
		}
		deals = append(deals, r.DealID)
		if r.ContactID != nil {
			contacts = append(contacts, *r.ContactID)
		}
	}
	if len(deals) == 0 {
		return nil
	}
	vals, err := ownValues(ctx, m.d.DB, deals)
	if err != nil {
		return err
	}
	parents, err := m.guardianPhones(ctx, contacts)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.DealID == 0 {
			continue
		}
		r.Own = map[string]string{}
		for k, v := range vals[r.DealID] {
			r.Own[k] = v
		}
		if r.ContactID != nil && r.Own[ownParentPhone] == "" && parents[*r.ContactID] != "" {
			r.Own[ownParentPhone] = parents[*r.ContactID]
		}
	}
	return nil
}

func setOwn(ctx context.Context, tx pgx.Tx, deal int64, field, value, by string) error {
	if value == "" {
		_, err := tx.Exec(ctx, `delete from app.crm_own_values where deal_id = $1 and field = $2`, deal, field)
		return err
	}
	_, err := tx.Exec(ctx, `insert into app.crm_own_values (deal_id, field, value, updated_by) values ($1, $2, $3, nullif($4, '')::uuid)
		on conflict (deal_id, field) do update set value = excluded.value, updated_by = excluded.updated_by, updated_at = now()`,
		deal, field, value, by)
	return err
}

// ownCodeNew typed as a student's code asks for the next free one.
const ownCodeNew = "new"

// nextOwnCode is the code after the highest one given ("S0826" → "S0827"), one writer at a time.
func nextOwnCode(ctx context.Context, tx pgx.Tx) (string, error) {
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('crm-own-code'))`); err != nil {
		return "", err
	}
	var n int
	err := tx.QueryRow(ctx, `select coalesce(max(substring(value from '^S([0-9]{1,8})$')::int), 0) + 1 from app.crm_own_values where field = $1`, ownCode).Scan(&n)
	return fmt.Sprintf("S%04d", n), err
}

// PATCH /admin/v1/crm/own/{id}  {fields}: write the teams' own columns of a deal; "" empties one.
func (m *Module) patchOwn(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Fields map[string]any `json:"fields"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	if len(in.Fields) == 0 {
		return httpx.BadRequest("fields is empty")
	}
	ctx := r.Context()
	persona := personaFrom(ctx)
	next, checks := map[string]string{}, map[string]bool{}
	for code, v := range in.Fields {
		f := ownFieldOf(code)
		if f == nil {
			return httpx.NewError(http.StatusBadRequest, "bad_field", "This can’t be saved here.")
		}
		if f.Manager && !IsManager(persona) {
			return httpx.NewError(http.StatusForbidden, "forbidden", "Only a manager can check this.")
		}
		if next[code], err = f.clean(v); err != nil {
			return err
		}
		if f.Check != "" {
			checks[f.Check] = true
		}
	}
	it, ref, err := m.ownItem(ctx, 2, id)
	if err != nil {
		return err
	}
	if !CanEdit(persona, ref) {
		return errCantEdit
	}
	if ref.CategoryID != bitrix.PipelineDegreeKR && len(checks) > 0 {
		checks = map[string]bool{ownPayOK: true}
	}
	own, trWas := map[string]string{}, ""
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		// One writer per deal at a time, so a figure changed while the manager checks can't keep the check
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('crm-own'), hashtext($1))`, strconv.FormatInt(id, 10)); err != nil {
			return err
		}
		all, err := ownValues(ctx, tx, []int64{id})
		if err != nil {
			return err
		}
		if all[id] != nil {
			own = all[id]
		}
		// A translation status means the student was handed over (translations.go reads the two together).
		if _, sent := next[ownTranslate]; next[ownTrStatus] != "" && !sent {
			next[ownTranslate] = "Y"
		}
		trWas = own[ownTrStatus]
		var changes []Change
		set := func(code, v string) error {
			if own[code] == v {
				return nil
			}
			f := ownFieldOf(code)
			changes = append(changes, Change{Code: code, Label: f.Label, Before: f.shown(own[code]), After: f.shown(v)})
			own[code] = v
			if v == "" {
				delete(own, code)
			}
			return setOwn(ctx, tx, id, code, v, actualFrom(ctx).AccountID)
		}
		if next[ownCode] == ownCodeNew {
			if next[ownCode], err = nextOwnCode(ctx, tx); err != nil {
				return err
			}
		}
		for _, code := range sortedKeys(next) {
			if err := set(code, next[code]); err != nil {
				return err
			}
		}
		if len(changes) == 0 {
			return nil
		}
		for _, check := range sortedKeys(checks) {
			if _, checked := next[check]; !checked {
				if err := set(check, ""); err != nil {
					return err
				}
			}
		}
		return m.logTx(ctx, tx, "update", 2, id, LogData{Title: str(it["title"]), Via: "person", Changes: changes})
	})
	if err != nil {
		return err
	}
	m.bumpOwn()
	if own[ownTrStatus] != trWas && ref.CategoryID == bitrix.PipelineDegreeKR {
		m.moveMongoliaCards(ctx, it, own[ownTrStatus])
	}
	return httpx.OK(w, map[string]any{"ok": true, "own": own})
}
