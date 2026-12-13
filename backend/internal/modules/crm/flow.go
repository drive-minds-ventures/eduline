package crm

// The D2 Korea student card's actions (worker/routes/flow.ts): what the dashboard keeps beside Bitrix24 (exam step,
// material ticks, admissions details, university settings), and the moves that need more than a plain stage change:
// going ahead before the fee is paid, confirming the fee, "contact later" and Revive, and the "plans changed"
// actions that move a student's university items together (cancel the contract, swap schools, apply again, turn
// down every offer). Spec: /mnt/project-files/kr-student-journey.md §4 and §6. Bitrix24's robots do the rest.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

var (
	itemKeys = []string{"exam", "materials", "admissions"} // on a university item (1050)
	dealKeys = []string{"later"}                           // on a deal
	dateRe   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	matIDRe  = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,40}$`)
	notIDRe  = regexp.MustCompile(`[^a-zA-Z0-9_-]`)
	// paidEmailBP: the Bitrix24 business process that sends the "payment confirmed" e-mail, found by name.
	paidEmailBP = regexp.MustCompile(`(?i)хураамж\s+баталгаажсан`)
	otherWordRe = regexp.MustCompile(`(?i)(^|[\s/(])бусад`)
)

func krDealStage(key string) string { s, _ := rules.KR.Deal[key].(string); return s }
func krCat() int                    { f, _ := rules.KR.Deal["CAT"].(float64); return int(f) }
func itemStage(key string) string   { return rules.KR.Item[key] }
func spa() int                      { return rules.KR.SPA["ET"] }

func today() string { return time.Now().UTC().Format("2006-01-02") }

func isDate(v string) bool { return dateRe.MatchString(v) }

// textIn: a trimmed text from the body, cut to n characters (JS slice).
func textIn(s string, n int) string { return utf16Cut(strings.TrimFunc(s, isJSSpace), n) }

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
	return out, rows.Err()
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
	if value == nil {
		_, err := m.d.DB.Exec(ctx, `delete from app.crm_extras where entity_type_id = $1 and item_id = $2 and key = $3`, et, id, key)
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
	_, err = m.d.DB.Exec(ctx, `insert into app.crm_extras (entity_type_id, item_id, key, value, updated_by) values ($1, $2, $3, $4, $5)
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
	}
	if !slices.Contains(allowed, key) {
		return httpx.NewError(http.StatusBadRequest, "bad_key", "This can’t be saved here.")
	}
	ctx := r.Context()
	persona := personaFrom(ctx)
	it, ref, err := m.loadItem(ctx, et, id)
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
	if in.Value != nil {
		switch key {
		case "admissions":
			// Merge: fields the person can't see stay as they were.
			merged := map[string]any{}
			for k, v := range stripMeta(before["admissions"]) {
				merged[k] = v
			}
			for k, v := range cleanAdmissions(obj, SensitiveGroupsFor(persona)) {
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
	if err := m.putExtra(ctx, et, id, key, value); err != nil {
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
	it, ref, err := m.loadItem(ctx, spa(), id)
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
		t, tref, err := m.loadItem(ctx, spa(), target)
		if err != nil {
			return err
		}
		// Only the same student's items.
		if num(t["parentId2"]) != num(it["parentId2"]) || !CanEdit(persona, tref) {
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
		if err := m.putExtra(ctx, spa(), target, "admissions", next); err != nil {
			return err
		}
		m.logAction(ctx, "extra", spa(), target, LogData{Title: str(t["title"]), Via: "person",
			Changes: []Change{{Code: "ADM.copy", Label: "Элсэлтийн мэдээлэл хуулсан", After: fmt.Sprintf("#%d", id)}}})
		done = append(done, target)
	}
	return httpx.OK(w, map[string]any{"ok": true, "copied": done})
}

/* ───────────── per university: step order and extra materials ───────────── */

func canWorkOnItems(p Persona) bool {
	for _, s := range ScopesFor(p) {
		if s.Access == "edit" && (s.EntityTypeID == -1 || (s.EntityTypeID == spa() && (s.CategoryID == rules.KR.SPA["KR"] || s.CategoryID == rules.KR.SPA["MN"]))) {
			return true
		}
	}
	return false
}

// PUT /admin/v1/crm/flow/school/{key}  {steps?, materials?}
func (m *Module) putSchoolPrefs(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if !canWorkOnItems(personaFrom(ctx)) {
		return httpx.NewError(http.StatusForbidden, "forbidden", "You can’t change university settings.")
	}
	key := cut(chi.URLParam(r, "key"), 120)
	if key == "" {
		return httpx.NewError(http.StatusBadRequest, "bad_key", "No university.")
	}
	var in struct {
		Steps     json.RawMessage `json:"steps"`
		Materials json.RawMessage `json:"materials"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	var curSteps, curMats []byte
	err := m.d.DB.QueryRow(ctx, `select steps, materials from app.crm_school_prefs where school_key = $1`, key).Scan(&curSteps, &curMats)
	exists := err == nil
	if err != nil && !db.IsNoRows(err) {
		return err
	}
	steps, mats := curSteps, curMats
	if in.Steps != nil {
		steps, _ = json.Marshal(cleanPrefs(in.Steps))
	}
	if in.Materials != nil {
		var list []map[string]any
		_ = json.Unmarshal(in.Materials, &list) // not a list: no materials
		clean := []map[string]string{}
		for i, x := range list {
			if i >= 30 {
				break
			}
			id := cut(notIDRe.ReplaceAllString(jsString(x["id"]), ""), 40)
			label := utf16Cut(strings.TrimFunc(jsString(x["label"]), isJSSpace), 200)
			if id != "" && label != "" {
				clean = append(clean, map[string]string{"id": id, "label": label})
			}
		}
		mats, _ = json.Marshal(clean)
	}
	a := actualFrom(ctx)
	by := a.Name
	if by == "" {
		by = a.Email
	}
	if _, err := m.d.DB.Exec(ctx, `insert into app.crm_school_prefs (school_key, steps, materials, updated_by) values ($1, $2, $3, $4)
		on conflict (school_key) do update set steps = excluded.steps, materials = excluded.materials, updated_by = excluded.updated_by, updated_at = now()`,
		key, nullJSON(steps), nullJSON(mats), by); err != nil {
		return err
	}
	var before any
	if exists {
		before = map[string]any{"steps": rawOrNil(curSteps), "materials": rawOrNil(curMats)}
	}
	m.logAction(ctx, "school.prefs", 0, 0, LogData{Title: key, Via: "person", Changes: []Change{{Code: "SCHOOL", Label: "Сургуулийн тохиргоо",
		Before: before, After: map[string]any{"steps": rawOrNil(steps), "materials": rawOrNil(mats)}}}})
	return httpx.OK(w, map[string]bool{"ok": true})
}

func nullJSON(b []byte) any {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	return b
}

func rawOrNil(b []byte) any {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	return json.RawMessage(b)
}

/* ───────────── the fee ───────────── */

func (m *Module) krDeal(ctx context.Context, id int64) (item, RecordRef, error) {
	it, ref, err := m.loadItem(ctx, 2, id)
	if err != nil {
		return nil, ref, err
	}
	if ref.CategoryID != krCat() {
		return nil, ref, httpx.NewError(http.StatusBadRequest, "bad_deal", "This is not a D2 Korea deal.")
	}
	return it, ref, nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, httpx.BadRequest("id must be a number")
	}
	return id, nil
}

// POST /admin/v1/crm/flow/deal/{id}/defer-fee  {note, due?}: go ahead with the applications before the student
// pays. The deal is confirmed, and a reminder stays on it.
func (m *Module) deferFee(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	it, ref, err := m.krDeal(ctx, id)
	if err != nil {
		return err
	}
	if !CanEdit(personaFrom(ctx), ref) {
		return errCantEdit
	}
	if str(it["stageId"]) != krDealStage("FEE") {
		return httpx.NewError(http.StatusBadRequest, "bad_stage", "Only a deal waiting for the fee can go ahead unpaid.")
	}
	var in struct {
		Note string `json:"note"`
		Due  string `json:"due"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	note := textIn(in.Note, 1000)
	if note == "" {
		return httpx.NewError(http.StatusBadRequest, "note_needed", "Write why the student goes ahead before paying.")
	}
	var due any
	if isDate(in.Due) {
		due = in.Due
	}
	if !m.d.Bitrix.WriteEnabled() {
		return errWritesOff
	}
	amount, _ := strconv.ParseFloat(jsString(it["opportunity"]), 64)
	if err := m.putExtra(ctx, 2, id, "fee", map[string]any{"deferred": true, "note": note, "due": due, "amount": amount, "since": today()}); err != nil {
		return err
	}
	if _, err := m.writeRecord(ctx, m.portalNow(ctx, false).Portal, 2, id, nil, krDealStage("WON"), writeOpts{allowUnpaid: true}); err != nil {
		return err
	}
	text := actualFrom(ctx).Name + ": хураамж төлөгдөөгүй байхад үргэлжлүүлэв. " + note
	if due != nil {
		text += " (төлөх: " + in.Due + ")"
	}
	m.timelineComment(ctx, 2, id, text, "")
	return httpx.OK(w, map[string]bool{"ok": true})
}

// startPaidEmail starts the business process that sends the "payment confirmed" e-mail. The stage robot sends it
// only when a deal enters БАТАЛГААЖСАН with the fee date filled; a deal that went ahead unpaid is already there.
func (m *Module) startPaidEmail(ctx context.Context, dealID int64) bool {
	var list []map[string]any
	if err := m.d.Bitrix.Call(ctx, "bizproc.workflow.template.list", map[string]any{"select": []string{"ID", "NAME", "DOCUMENT_TYPE"},
		"filter": map[string]any{"DOCUMENT_TYPE": []string{"crm", "CCrmDocumentDeal", "DEAL"}}}, &list); err != nil {
		return false
	}
	var tpl int64
	for _, t := range list {
		if paidEmailBP.MatchString(jsString(t["NAME"])) {
			tpl = num(t["ID"])
			break
		}
	}
	if tpl == 0 {
		return false
	}
	return m.d.Bitrix.Call(ctx, "bizproc.workflow.start", map[string]any{"TEMPLATE_ID": tpl,
		"DOCUMENT_ID": []string{"crm", "CCrmDocumentDeal", fmt.Sprintf("DEAL_%d", dealID)}}, nil) == nil
}

// POST /admin/v1/crm/flow/deal/{id}/fee-paid  {date?}: accounting or a manager (not on their own student) confirms the fee. A deal waiting at
// 4.2 is confirmed (the stage robot sends the e-mail); a deal that went ahead unpaid gets the fee date and the
// "payment confirmed" e-mail, and loses its reminder.
func (m *Module) feePaid(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	persona, a := personaFrom(ctx), actualFrom(ctx)
	if !CanConfirmFee(persona) {
		return httpx.NewError(http.StatusForbidden, "forbidden", "Only accounting or a manager can confirm a payment.")
	}
	// One confirmation per deal at a time: a second press (or a second person) waits for nothing and is told so,
	// and the deal is read only once the first has finished, so the fee is never recorded twice.
	unlock, err := m.lockDeal(ctx, "crm-fee-paid", id)
	if err != nil {
		return err
	}
	defer unlock()
	it, ref, err := m.krDeal(ctx, id)
	if err != nil {
		return err
	}
	if !CanRead(persona, ref) {
		return errCantOpen
	}
	if !CanConfirmFeeOn(persona, ref) {
		return errFeeConfirm
	}
	var in struct {
		Date      string   `json:"date"`
		Amount    *float64 `json:"amount"`
		Method    string   `json:"method"`
		Reference string   `json:"reference"`
	}
	_ = decodeLoose(r, &in)
	date := today()
	if isDate(in.Date) {
		date = in.Date
	}
	pay, err := feePayment(it, in.Amount, in.Method, in.Reference)
	if err != nil {
		return err
	}
	if !m.d.Bitrix.WriteEnabled() {
		return errWritesOff
	}
	portal := m.portalNow(ctx, false).Portal
	ex, err := m.readExtras(ctx, 2, id)
	if err != nil {
		return err
	}
	fee := map[string]any{rules.KR.FeeDate: date}
	var emailSent *bool
	switch {
	case str(it["stageId"]) == krDealStage("FEE"):
		if _, err := m.writeRecord(ctx, portal, 2, id, fee, krDealStage("WON"), writeOpts{}); err != nil {
			return err
		}
	case str(it["stageId"]) == krDealStage("WON") && ex["fee"] != nil && truthyJS(ex["fee"]["deferred"]):
		// Accounting may not edit Seoul deals; confirming a payment is theirs to do, so the date goes in either way.
		if CanEdit(persona, ref) {
			if _, err := m.writeRecord(ctx, portal, 2, id, fee, "", writeOpts{}); err != nil {
				return err
			}
		} else {
			m.systemUpdate(ctx, portal, 2, it, fee, "Хураамж төлсөн өдөр")
		}
		sent := m.startPaidEmail(ctx, id)
		emailSent = &sent
		if !sent {
			m.timelineComment(ctx, 2, id, a.Name+": хураамж төлөгдсөн ("+date+"). «Төлбөр баталгаажлаа» и-мэйл автоматаар явсангүй — гараар илгээнэ үү.", "")
		}
	default:
		return httpx.NewError(http.StatusBadRequest, "bad_stage", "This deal is not waiting for a payment.")
	}
	if ex["fee"] != nil {
		next := stripMeta(ex["fee"])
		next["deferred"], next["paidAt"], next["paidBy"] = false, date, a.Name
		if err := m.putExtra(ctx, 2, id, "fee", next); err != nil {
			return err
		}
	}
	// The money received goes in the finance module's payments, which the cash report reads (none for a free fee).
	if pay.amount > 0 {
		if _, err := m.d.DB.Exec(ctx, `
		insert into app.fin_payments (branch, direction, kind, amount, currency, paid_on, method, reference, description, bitrix_deal_id, created_by)
		values ('kr', 'in', 'fee', $1, $2, app.fin_open_day('kr', $3::date), $4, $5, $6, $7, nullif($8, '')::uuid)`,
			pay.amount, pay.currency, date, pay.method, pay.reference, str(it["title"]), id, a.AccountID); err != nil {
			return httpx.NewError(http.StatusInternalServerError, "payment_not_recorded",
				"The fee is confirmed in Bitrix24, but the payment wasn't recorded. Add it under Finance → Payments.")
		}
	}
	after := "төлсөн " + date
	if emailSent != nil && !*emailSent {
		after += " (и-мэйл явсангүй)"
	}
	m.logAction(ctx, "fee.paid", 2, id, LogData{Title: str(it["title"]), Via: "person",
		Changes: []Change{{Code: "FEE", Label: "Хураамж", Before: "хүлээгдэж буй", After: after}}})
	m.Bump(2)
	return httpx.OK(w, map[string]any{"ok": true, "emailSent": emailSent})
}

// lockDeal takes a session lock for one deal, held on its own connection until unlock is called. It refuses at once
// when someone else holds it.
func (m *Module) lockDeal(ctx context.Context, scope string, id int64) (func(), error) {
	conn, err := m.d.DB.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	key := strconv.FormatInt(id, 10)
	var got bool
	if err := conn.QueryRow(ctx, `select pg_try_advisory_lock(hashtext($1), hashtext($2))`, scope, key).Scan(&got); err != nil {
		conn.Release()
		return nil, err
	}
	if !got {
		conn.Release()
		return nil, httpx.NewError(http.StatusConflict, "in_progress", "This payment is already being confirmed. Refresh in a moment.")
	}
	return func() {
		bg := context.WithoutCancel(ctx)
		if _, err := conn.Exec(bg, `select pg_advisory_unlock(hashtext($1), hashtext($2))`, scope, key); err != nil {
			// A connection that may still hold the lock isn't given back to the pool.
			_ = conn.Conn().Close(bg)
		}
		conn.Release()
	}, nil
}

type feePay struct {
	amount           float64
	currency, method string
	reference        string
}

// feePayment: what "Төлсөн" records as received. The amount is the deal's unless the person typed what arrived.
func feePayment(it item, amount *float64, method, reference string) (feePay, error) {
	p := feePay{currency: str(it["currencyId"]), method: strings.TrimSpace(method), reference: strings.TrimSpace(reference)}
	if p.currency == "" {
		p.currency = "KRW"
	}
	if amount != nil {
		p.amount = *amount
	} else {
		fmt.Sscan(jsString(it["opportunity"]), &p.amount) //nolint:errcheck
	}
	if p.amount < 0 || p.amount > 1e11 {
		return p, httpx.BadRequest("write the amount received")
	}
	if !slices.Contains([]string{"", "bank", "cash", "card", "qpay", "other"}, p.method) {
		return p, httpx.BadRequest("method must be bank, cash, card, qpay or other")
	}
	if len([]rune(p.reference)) > 120 {
		p.reference = string([]rune(p.reference)[:120])
	}
	return p, nil
}

/* ───────────── contact later and revive ───────────── */

// recontactFields: the two ЭРГЭН ХОЛБОГДОХ fields, when the portal has them.
func recontactFields(p *Portal, reason string, date string) map[string]any {
	defs := p.Fields["2"]
	out := map[string]any{}
	if defs[rules.KR.RecontactReason] != nil {
		out[rules.KR.RecontactReason] = reason
	}
	if defs[rules.KR.RecontactDate] != nil {
		out[rules.KR.RecontactDate] = date
	}
	return out
}

// toLater moves the deal to ЭРГЭН ХОЛБОГДОХ. A deal already there goes out and back in, because the robot that
// notifies the owner sets its wait when the deal enters the stage.
func (m *Module) toLater(ctx context.Context, p *Portal, deal item, fields map[string]any) error {
	id := num(deal["id"])
	if str(deal["stageId"]) == krDealStage("LATER") {
		if _, err := m.writeRecord(ctx, p, 2, id, fields, krDealStage("FAILED"), writeOpts{}); err != nil {
			return err
		}
		_, err := m.writeRecord(ctx, p, 2, id, nil, krDealStage("LATER"), writeOpts{})
		return err
	}
	_, err := m.writeRecord(ctx, p, 2, id, fields, krDealStage("LATER"), writeOpts{})
	return err
}

func withFields(base map[string]any, more map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range more {
		out[k] = v
	}
	return out
}

// POST /admin/v1/crm/flow/deal/{id}/later  {reason, date?, fields?}: "not now". Bitrix24 notifies the owner at
// 09:00 on the date (it reads the two deal fields).
func (m *Module) later(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	it, ref, err := m.krDeal(ctx, id)
	if err != nil {
		return err
	}
	if !CanEdit(personaFrom(ctx), ref) {
		return errCantEdit
	}
	var in struct {
		Reason string         `json:"reason"`
		Date   string         `json:"date"`
		Fields map[string]any `json:"fields"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	reason := textIn(in.Reason, 1000)
	if reason == "" {
		return httpx.NewError(http.StatusBadRequest, "reason_needed", "Write why the student can’t go ahead now.")
	}
	date := ""
	if isDate(in.Date) {
		date = in.Date
	}
	portal := m.portalNow(ctx, false).Portal
	if err := m.toLater(ctx, portal, it, withFields(in.Fields, recontactFields(portal, reason, date))); err != nil {
		return err
	}
	if err := m.putExtra(ctx, 2, id, "later", map[string]any{"reason": reason, "date": nilIfEmpty(date)}); err != nil {
		return err
	}
	text := actualFrom(ctx).Name + ": эргэн холбогдох"
	if date != "" {
		text += " (" + date + ")"
	}
	m.timelineComment(ctx, 2, id, text+" — "+reason, "")
	return httpx.OK(w, map[string]bool{"ok": true})
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// POST /admin/v1/crm/flow/deal/{id}/revive  {to?: "consult"}: the student is ready again. Back to 3 Бүртгэх
// боломжтой (or to the consultation), the date cleared.
func (m *Module) revive(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	it, ref, err := m.krDeal(ctx, id)
	if err != nil {
		return err
	}
	if !CanEdit(personaFrom(ctx), ref) {
		return errCantEdit
	}
	if st := str(it["stageId"]); st != krDealStage("LATER") && st != krDealStage("FAILED") {
		return httpx.NewError(http.StatusBadRequest, "bad_stage", "Only a student on the contact-later list can be revived.")
	}
	var in struct {
		To string `json:"to"`
	}
	_ = decodeLoose(r, &in)
	to := krDealStage("POSSIBLE")
	if in.To == "consult" {
		to = krDealStage("CONSULT")
	}
	portal := m.portalNow(ctx, false).Portal
	fields := map[string]any{}
	if portal.Fields["2"][rules.KR.RecontactDate] != nil {
		fields[rules.KR.RecontactDate] = ""
	}
	if _, err := m.writeRecord(ctx, portal, 2, id, fields, to, writeOpts{}); err != nil {
		return err
	}
	ex, err := m.readExtras(ctx, 2, id)
	if err != nil {
		return err
	}
	if ex["later"] != nil {
		next := stripMeta(ex["later"])
		next["revivedAt"] = today()
		if err := m.putExtra(ctx, 2, id, "later", next); err != nil {
			return err
		}
	}
	where := "«Зөвлөгөө»"
	if to == krDealStage("POSSIBLE") {
		where = "«Бүртгэх боломжтой»"
	}
	m.timelineComment(ctx, 2, id, actualFrom(ctx).Name+": эргэн холбогдсон, "+where+" руу буцаав.", "")
	return httpx.OK(w, map[string]any{"ok": true, "stageId": to})
}

/* ───────────── when plans change ───────────── */
// Every case keeps the one deal and, unless the student stops, moves it back to 3 Бүртгэх боломжтой, so 4.1 makes a
// new contract with the new schools' prices. Before a school's online application is submitted it can be dropped;
// after it, it can't.

type kid struct {
	ID         int64
	CategoryID int
	StageID    string
	Title      string
	Values     item
}

func (m *Module) studentItems(ctx context.Context, dealID int64) ([]kid, error) {
	sel := append(slices.Clone(baseSelect), rules.KR.SchoolField, rules.KR.OtherName, rules.KR.OnlineDone)
	items, err := m.listItems(ctx, spa(), map[string]any{"parentId2": dealID}, sel, nil, 100)
	if err != nil {
		return nil, bitrixUnavailable(err)
	}
	var out []kid
	for _, x := range items {
		k := kid{ID: num(x["id"]), CategoryID: int(num(x["categoryId"])), StageID: str(x["stageId"]), Title: str(x["title"]), Values: x}
		if k.CategoryID == rules.KR.SPA["KR"] || k.CategoryID == rules.KR.SPA["MN"] {
			out = append(out, k)
		}
	}
	return out, nil
}

func isOpen27(stageID string) bool {
	for _, k := range []string{"CHOSEN", "REJECTED", "NOT_CHOSEN", "SWAPPED", "CANCELLED"} {
		if itemStage(k) == stageID {
			return false
		}
	}
	return true
}

// beforeSubmit: can this school still be dropped? Only before its online application was submitted. The old
// dashboard-only exam step counts as submitted.
func beforeSubmit(k kid, onlineDoneYes string, exam bool) bool {
	if exam || (k.StageID != itemStage("MATERIALS") && k.StageID != itemStage("INFO") && k.StageID != itemStage("ONLINE")) {
		return false
	}
	v := k.Values[rules.KR.OnlineDone]
	return !(onlineDoneYes != "" && v != nil && jsString(v) == onlineDoneYes)
}

// enumID: the id of an enumeration option, found by its label.
func enumID(p *Portal, et int, code string, label *regexp.Regexp) string {
	if d := p.Fields[strconv.Itoa(et)][code]; d != nil {
		for _, it := range d.Items {
			if label.MatchString(it.Value) {
				return it.ID
			}
		}
	}
	return ""
}

var yesRe = regexp.MustCompile(`(?i)^тийм`)

// submitted: the university items past the point of no return (still open, or chosen).
func (m *Module) submitted(ctx context.Context, p *Portal, kids []kid) ([]kid, error) {
	yes := enumID(p, spa(), rules.KR.OnlineDone, yesRe)
	exam := map[int64]string{}
	if len(kids) > 0 {
		ids := make([]int64, len(kids))
		for i, k := range kids {
			ids[i] = k.ID
		}
		rows, err := m.d.DB.Query(ctx, `select item_id, value->>'fromStage' from app.crm_extras where entity_type_id = $1 and key = 'exam' and item_id = any($2)`, spa(), ids)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id int64
			var from *string
			if err := rows.Scan(&id, &from); err != nil {
				rows.Close()
				return nil, err
			}
			if from != nil {
				exam[id] = *from
			}
		}
		rows.Close()
	}
	var out []kid
	for _, k := range kids {
		if k.CategoryID == rules.KR.SPA["KR"] && (isOpen27(k.StageID) || k.StageID == itemStage("CHOSEN")) &&
			!beforeSubmit(k, yes, exam[k.ID] != "" && exam[k.ID] == k.StageID) {
			out = append(out, k)
		}
	}
	return out, nil
}

// schoolMatchKey matches a university item to the deal slot it came from: by school name (lists differ per slot),
// or by the typed name when the school is "Бусад".
func schoolMatchKey(name string, other any) string {
	norm := func(s string) string { return strings.ToLower(strings.Join(strings.FieldsFunc(s, isJSSpace), " ")) }
	n, o := norm(name), ""
	if other != nil {
		o = norm(jsString(other))
	}
	if otherWordRe.MatchString(n) || (o != "" && n == "") {
		return "other:" + o
	}
	return n
}

// schoolName: a school's name for matching, from the list the field uses (each deal slot has its own list).
func (m *Module) schoolName(ctx context.Context, p *Portal, et int, code string, value any) string {
	d := p.Fields[strconv.Itoa(et)][code]
	if d == nil || d.IblockID == 0 {
		return jsString(value)
	}
	opts, _ := m.listOptions(ctx, d.IblockID)
	for _, o := range opts {
		if o.ID == jsString(value) {
			return o.Value
		}
	}
	return "#" + jsString(value)
}

func first(v any) any {
	if l, ok := v.([]any); ok {
		if len(l) == 0 {
			return nil
		}
		return l[0]
	}
	return v
}

func (m *Module) itemKey(ctx context.Context, p *Portal, k kid) string {
	v := k.Values[rules.KR.SchoolField]
	name := ""
	if !isEmpty(v, "") {
		name = m.schoolName(ctx, p, spa(), rules.KR.SchoolField, first(v))
	}
	return schoolMatchKey(name, k.Values[rules.KR.OtherName])
}

// slotsOf: the deal slot each university item came from.
func (m *Module) slotsOf(ctx context.Context, p *Portal, deal item, kids []kid) map[int64]dealSlot {
	type keyed struct {
		slot dealSlot
		key  string
	}
	var slots []keyed
	for _, s := range rules.KR.Slots {
		v := deal[s.School]
		if v == nil || v == "" {
			continue
		}
		slots = append(slots, keyed{s, schoolMatchKey(m.schoolName(ctx, p, 2, s.School, first(v)), deal[s.Other])})
	}
	used := map[int]bool{}
	out := map[int64]dealSlot{}
	for _, k := range kids {
		key := m.itemKey(ctx, p, k)
		for _, s := range slots {
			if s.key == key && !used[s.slot.N] {
				used[s.slot.N] = true
				out[k.ID] = s.slot
				break
			}
		}
	}
	return out
}

func slotNumbers(slots map[int64]dealSlot) []int {
	out := []int{}
	for _, s := range slots {
		out = append(out, s.N)
	}
	slices.Sort(out)
	return out
}

// clearSlots: deal fields that empty these slots, their "item created" flags included.
func clearSlots(p *Portal, slots map[int64]dealSlot) map[string]any {
	defs := p.Fields["2"]
	out := map[string]any{}
	for _, s := range slots {
		for _, code := range []string{s.School, s.Major, s.Lang, s.Other} {
			if defs[code] != nil {
				out[code] = ""
			}
		}
		if d := defs[s.Flag]; d != nil {
			if d.Type == "boolean" {
				out[s.Flag] = "N"
			} else {
				out[s.Flag] = ""
			}
		}
	}
	return out
}

// systemUpdate is a change the dashboard makes as part of an action the person may take on the deal (closing their
// student's items, writing the fee date for accounting). Made as the person when they can edit the record,
// otherwise through the webhook (pipeline 33 belongs to the documents team); logged in the person's name either way.
func (m *Module) systemUpdate(ctx context.Context, p *Portal, et int, it item, fields map[string]any, why string) bool {
	a, persona := actualFrom(ctx), personaFrom(ctx)
	mine := CanEdit(persona, refOf(et, it))
	token, via := "", "webhook"
	if mine {
		token, via = m.via(ctx, a)
	}
	id := num(it["id"])
	changes := []Change{}
	for _, code := range sortedKeys(fields) {
		v := fields[code]
		if code == "stageId" {
			changes = append(changes, Change{Code: "STAGE", Label: "Үе шат", Before: stageName(p, str(it["stageId"])), After: stageName(p, jsString(v))})
			continue
		}
		label := code
		if d := p.Fields[strconv.Itoa(et)][code]; d != nil && d.Label != "" {
			label = d.Label
		}
		changes = append(changes, Change{Code: code, Label: label, Before: it[code], After: v})
	}
	action := "update"
	if fields["stageId"] != nil {
		action = "stage"
	}
	err := m.d.Bitrix.CallAs(ctx, token, "crm.item.update", map[string]any{"entityTypeId": et, "id": id, "fields": fields, "useOriginalUfNames": "Y"}, nil)
	if err != nil {
		m.logAction(ctx, "stage", et, id, LogData{Title: str(it["title"]), Changes: changes, Via: via, OK: falsePtr(), Error: err.Error()})
		return false
	}
	m.logAction(ctx, action, et, id, LogData{Title: str(it["title"]), Changes: changes, Via: via})
	if via == "webhook" {
		m.timelineComment(ctx, et, id, a.Name+" via dashboard: "+why, "")
	}
	return true
}

type moved struct {
	Moved  []int64 `json:"moved"`
	Failed []int64 `json:"failed"`
}

func (m *Module) moveKids(ctx context.Context, p *Portal, kids []kid, stageFor func(kid) string, why string) moved {
	out := moved{Moved: []int64{}, Failed: []int64{}}
	for _, k := range kids {
		to := stageFor(k)
		if to == "" || to == k.StageID {
			continue
		}
		it := merged(k.Values, map[string]any{"id": k.ID, "stageId": k.StageID, "categoryId": k.CategoryID, "title": k.Title})
		if m.systemUpdate(ctx, p, spa(), it, map[string]any{"stageId": to}, why) {
			out.Moved = append(out.Moved, k.ID)
		} else {
			out.Failed = append(out.Failed, k.ID)
		}
	}
	if len(out.Moved) > 0 {
		m.Bump(spa())
	}
	return out
}

// twinsOf: the Mongolia-side twins (pipeline 33) of these Seoul items: the same student, the same school. Open only.
func (m *Module) twinsOf(ctx context.Context, p *Portal, kids, of []kid) []kid {
	keys := map[string]bool{}
	for _, k := range of {
		keys[m.itemKey(ctx, p, k)] = true
	}
	var out []kid
	for _, k := range kids {
		if k.CategoryID == rules.KR.SPA["MN"] && k.StageID != rules.KR.MNDone && k.StageID != rules.KR.MNDropped && keys[m.itemKey(ctx, p, k)] {
			out = append(out, k)
		}
	}
	return out
}

func (m *Module) editableDeal(r *http.Request) (int64, item, error) {
	id, err := pathID(r)
	if err != nil {
		return 0, nil, err
	}
	it, ref, err := m.krDeal(r.Context(), id)
	if err != nil {
		return 0, nil, err
	}
	if !CanEdit(personaFrom(r.Context()), ref) {
		return 0, nil, errCantEdit
	}
	if !m.d.Bitrix.WriteEnabled() {
		return 0, nil, errWritesOff
	}
	return id, it, nil
}

func tooLate(kids []kid) error {
	names := make([]string, len(kids))
	for i, k := range kids {
		names[i] = k.Title
	}
	return httpx.NewError(http.StatusConflict, "too_late", "The online application was already submitted for some schools, so they can’t be dropped.").With("items", names)
}

type reasonIn struct {
	Reason  string         `json:"reason"`
	Outcome string         `json:"outcome"`
	Date    string         `json:"date"`
	Fields  map[string]any `json:"fields"`
	Items   []json.Number  `json:"items"`
}

// POST /admin/v1/crm/flow/deal/{id}/cancel  {reason, outcome?: "later", date?, fields?}: Гэрээ цуцлах. The student
// stops before any application is submitted. Every open Seoul item → Гэрээ цуцлалт, every open Mongolia item →
// Явуулахаа больсон, the deal → АМЖИЛТГҮЙ (or ЭРГЭН ХОЛБОГДОХ if they may come back).
func (m *Module) cancelContract(w http.ResponseWriter, r *http.Request) error {
	id, deal, err := m.editableDeal(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	if st := str(deal["stageId"]); st != krDealStage("CONTRACT") && st != krDealStage("FEE") && st != krDealStage("WON") {
		return httpx.NewError(http.StatusBadRequest, "bad_stage", "Only a student with a contract can cancel it.")
	}
	var in reasonIn
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	reason := textIn(in.Reason, 1000)
	if reason == "" {
		return httpx.NewError(http.StatusBadRequest, "reason_needed", "Write why the student cancels.")
	}
	later := in.Outcome == "later"
	date := ""
	if isDate(in.Date) {
		date = in.Date
	}
	portal := m.portalNow(ctx, false).Portal
	kids, err := m.studentItems(ctx, id)
	if err != nil {
		return err
	}
	late, err := m.submitted(ctx, portal, kids)
	if err != nil {
		return err
	}
	if len(late) > 0 {
		return tooLate(late)
	}
	if later {
		if err := m.toLater(ctx, portal, deal, withFields(in.Fields, recontactFields(portal, reason, date))); err != nil {
			return err
		}
		if err := m.putExtra(ctx, 2, id, "later", map[string]any{"reason": reason, "date": nilIfEmpty(date)}); err != nil {
			return err
		}
	} else if _, err := m.writeRecord(ctx, portal, 2, id, in.Fields, krDealStage("FAILED"), writeOpts{}); err != nil {
		return err
	}
	res := m.moveKids(ctx, portal, kids, func(k kid) string {
		if k.CategoryID == rules.KR.SPA["KR"] {
			if isOpen27(k.StageID) {
				return itemStage("CANCELLED")
			}
			return ""
		}
		if k.StageID != rules.KR.MNDone {
			return rules.KR.MNDropped
		}
		return ""
	}, "гэрээ цуцалсан — "+reason)
	if err := m.putExtra(ctx, 2, id, "replan", map[string]any{"kind": "cancel", "reason": reason, "at": today(), "items": len(res.Moved)}); err != nil {
		return err
	}
	outcome := "амжилтгүй"
	if later {
		outcome = "эргэн холбогдох"
	}
	m.timelineComment(ctx, 2, id, actualFrom(ctx).Name+": гэрээ цуцлав ("+outcome+"). "+reason, "")
	return httpx.OK(w, map[string]any{"ok": true, "moved": res.Moved, "failed": res.Failed})
}

// POST /admin/v1/crm/flow/deal/{id}/swap  {items, reason}: Сургууль солих. Drop the ticked schools (none submitted
// yet). Their Seoul items → Сургууль солих, their Mongolia twins close, their deal slots and "item created" flags are
// cleared, and the deal goes back to 3 for a new contract. The schools the student keeps are not touched.
func (m *Module) swapSchools(w http.ResponseWriter, r *http.Request) error {
	id, deal, err := m.editableDeal(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	if str(deal["stageId"]) != krDealStage("WON") {
		return httpx.NewError(http.StatusBadRequest, "bad_stage", "Schools can be swapped once the contract is confirmed.")
	}
	var in reasonIn
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	reason := textIn(in.Reason, 1000)
	if reason == "" {
		return httpx.NewError(http.StatusBadRequest, "reason_needed", "Write why the schools change.")
	}
	portal := m.portalNow(ctx, false).Portal
	kids, err := m.studentItems(ctx, id)
	if err != nil {
		return err
	}
	want := map[int64]bool{}
	for _, n := range in.Items {
		v, _ := n.Int64()
		want[v] = true
	}
	var drop []kid
	for _, k := range kids {
		if want[k.ID] && k.CategoryID == rules.KR.SPA["KR"] && isOpen27(k.StageID) {
			drop = append(drop, k)
		}
	}
	if len(drop) == 0 {
		return httpx.NewError(http.StatusBadRequest, "nothing_picked", "Tick the schools the student drops.")
	}
	late, err := m.submitted(ctx, portal, drop)
	if err != nil {
		return err
	}
	if len(late) > 0 {
		return tooLate(late)
	}
	slots := m.slotsOf(ctx, portal, deal, drop)
	twins := m.twinsOf(ctx, portal, kids, drop)
	if _, err := m.writeRecord(ctx, portal, 2, id, clearSlots(portal, slots), krDealStage("POSSIBLE"), writeOpts{}); err != nil {
		return err
	}
	why := "сургууль солих — " + reason
	a := m.moveKids(ctx, portal, drop, func(kid) string { return itemStage("SWAPPED") }, why)
	t := m.moveKids(ctx, portal, twins, func(kid) string { return rules.KR.MNDropped }, why)
	unmatched := []string{}
	for _, k := range drop {
		if _, ok := slots[k.ID]; ok {
			continue
		}
		name := k.Title
		if v := k.Values[rules.KR.SchoolField]; !isEmpty(v, "") {
			name = m.schoolName(ctx, portal, spa(), rules.KR.SchoolField, first(v))
		}
		if o := jsString(k.Values[rules.KR.OtherName]); o != "" {
			name += " (" + o + ")"
		}
		unmatched = append(unmatched, name)
	}
	if err := m.putExtra(ctx, 2, id, "replan", map[string]any{"kind": "swap", "reason": reason, "at": today(), "items": len(drop), "slots": slotNumbers(slots)}); err != nil {
		return err
	}
	text := fmt.Sprintf("%s: сургууль солих (%d). %s", actualFrom(ctx).Name, len(drop), reason)
	if len(unmatched) > 0 {
		text += " · Гэрээнээс гараар хасах: " + strings.Join(unmatched, ", ")
	}
	m.timelineComment(ctx, 2, id, text, "")
	return httpx.OK(w, map[string]any{"ok": true, "moved": append(a.Moved, t.Moved...), "failed": append(a.Failed, t.Failed...),
		"slots": slotNumbers(slots), "unmatched": unmatched})
}

func kidStages(kids []kid) []krItem {
	out := make([]krItem, len(kids))
	for i, k := range kids {
		out[i] = krItem{CategoryID: k.CategoryID, StageID: k.StageID}
	}
	return out
}

// POST /admin/v1/crm/flow/deal/{id}/reapply  {reason?}: "apply again" for a student every school turned down (or who
// turned down every offer). Their slots are cleared and the deal goes back to 3, as in a swap.
func (m *Module) reapply(w http.ResponseWriter, r *http.Request) error {
	id, deal, err := m.editableDeal(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	if str(deal["stageId"]) != krDealStage("WON") {
		return httpx.NewError(http.StatusBadRequest, "bad_stage", "This deal is not confirmed.")
	}
	var in reasonIn
	_ = decodeLoose(r, &in)
	reason := textIn(in.Reason, 1000)
	portal := m.portalNow(ctx, false).Portal
	kids, err := m.studentItems(ctx, id)
	if err != nil {
		return err
	}
	if needsDecision(kidStages(kids)) == "" {
		return httpx.NewError(http.StatusConflict, "not_finished", "Some applications are still going.")
	}
	var done []kid
	for _, k := range kids {
		if k.CategoryID == rules.KR.SPA["KR"] && (k.StageID == itemStage("REJECTED") || k.StageID == itemStage("NOT_CHOSEN")) {
			done = append(done, k)
		}
	}
	slots := m.slotsOf(ctx, portal, deal, done)
	twins := m.twinsOf(ctx, portal, kids, done)
	if _, err := m.writeRecord(ctx, portal, 2, id, clearSlots(portal, slots), krDealStage("POSSIBLE"), writeOpts{}); err != nil {
		return err
	}
	why := "дахин бүртгүүлэх"
	if reason != "" {
		why += " — " + reason
	}
	t := m.moveKids(ctx, portal, twins, func(kid) string { return rules.KR.MNDropped }, why)
	if err := m.putExtra(ctx, 2, id, "replan", map[string]any{"kind": "reapply", "reason": reason, "at": today(), "items": len(done), "slots": slotNumbers(slots)}); err != nil {
		return err
	}
	text := actualFrom(ctx).Name + ": энэ улиралд дахин бүртгүүлнэ."
	if reason != "" {
		text += " " + reason
	}
	m.timelineComment(ctx, 2, id, text, "")
	return httpx.OK(w, map[string]any{"ok": true, "slots": slotNumbers(slots), "moved": t.Moved, "failed": t.Failed})
}

// POST /admin/v1/crm/flow/deal/{id}/decline-offers  {reason}: the student was accepted but goes to none of these
// schools. Every offer → Сонгоогүй; once nothing is still going, the student shows in "Needs a decision".
func (m *Module) declineOffers(w http.ResponseWriter, r *http.Request) error {
	id, _, err := m.editableDeal(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var in reasonIn
	_ = decodeLoose(r, &in)
	reason := textIn(in.Reason, 1000)
	if reason == "" {
		return httpx.NewError(http.StatusBadRequest, "reason_needed", "Write why the student turns the offers down.")
	}
	portal := m.portalNow(ctx, false).Portal
	kids, err := m.studentItems(ctx, id)
	if err != nil {
		return err
	}
	var offers []kid
	for _, k := range kids {
		if k.CategoryID != rules.KR.SPA["KR"] {
			continue
		}
		if k.StageID == itemStage("CHOSEN") {
			return httpx.NewError(http.StatusConflict, "chosen", "The student already chose a school.")
		}
		if k.StageID == itemStage("PASSED") {
			offers = append(offers, k)
		}
	}
	if len(offers) == 0 {
		return httpx.NewError(http.StatusBadRequest, "no_offers", "There are no offers to turn down.")
	}
	res := m.moveKids(ctx, portal, offers, func(kid) string { return itemStage("NOT_CHOSEN") }, "санал болгосон сургуулиудаас татгалзсан — "+reason)
	m.timelineComment(ctx, 2, id, actualFrom(ctx).Name+": тэнцсэн сургуулиудад явахгүй. "+reason, "")
	kids, err = m.studentItems(ctx, id)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"ok": true, "moved": res.Moved, "failed": res.Failed, "decision": nilIfEmpty(needsDecision(kidStages(kids)))})
}

// POST /admin/v1/crm/flow/item/{id}/choose: the student picks this school. It becomes Сонгосон сургууль and their
// other offers move to Сонгоогүй.
func (m *Module) choose(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	it, ref, err := m.loadItem(ctx, spa(), id)
	if err != nil {
		return err
	}
	if ref.CategoryID != rules.KR.SPA["KR"] {
		return httpx.NewError(http.StatusBadRequest, "bad_item", "Only a Seoul application can be chosen.")
	}
	if !CanEdit(personaFrom(ctx), ref) {
		return errCantEdit
	}
	portal := m.portalNow(ctx, false).Portal
	if _, err := m.writeRecord(ctx, portal, spa(), id, nil, itemStage("CHOSEN"), writeOpts{}); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"ok": true, "notChosen": m.afterChosen(ctx, portal, it)})
}

// afterChosen: the student picked this Seoul school, so their other offers become "Сонгоогүй".
func (m *Module) afterChosen(ctx context.Context, p *Portal, it item) []int64 {
	if int(num(it["categoryId"])) != rules.KR.SPA["KR"] || num(it["parentId2"]) == 0 {
		return []int64{}
	}
	kids, err := m.studentItems(ctx, num(it["parentId2"]))
	if err != nil {
		logWarn(ctx, "crm: other offers not closed", err)
		return []int64{}
	}
	var others []kid
	for _, k := range kids {
		if k.ID != num(it["id"]) && k.CategoryID == rules.KR.SPA["KR"] && k.StageID == itemStage("PASSED") {
			others = append(others, k)
		}
	}
	return m.moveKids(ctx, p, others, func(kid) string { return itemStage("NOT_CHOSEN") }, fmt.Sprintf("өөр сургууль сонгосон (#%d)", num(it["id"]))).Moved
}
