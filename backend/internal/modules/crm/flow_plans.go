package crm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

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

// studentItems: the deal's Seoul and Mongolia school items, found by the deal's contact (student_link.go), in our copy
// where it holds them.
func (m *Module) studentItems(ctx context.Context, deal item) ([]kid, error) {
	sel := append(slices.Clone(baseSelect), rules.KR.SchoolField, rules.KR.OtherName, rules.KR.OnlineDone)
	items, err := m.contactItems(ctx, m.own(ctx, spa()), spa(), num(deal["contactId"]), num(deal["id"]), nil, sel, 100)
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
	// Saved here first, like a plain edit: Bitrix24 is told after, in the order the action made its changes.
	if mayWait(et, fields) && m.copy.SavesFirst(ctx, et, id, fields["stageId"] != nil) {
		d := LogData{Title: str(it["title"]), Changes: changes, Via: via}
		change := Unsent{EntityTypeID: et, ItemID: id, ContactID: num(it["contactId"]), Fields: fields, AccountID: a.AccountID, Via: via, Action: action, Log: d}
		list := []Unsent{change}
		if via == "webhook" {
			note := change
			note.Fields, note.Comment = nil, a.Name+" via dashboard: "+why
			list = append(list, note)
		}
		saved, err := m.copy.Save(ctx, list, func(tx pgx.Tx) error { return m.logTx(ctx, tx, action, et, id, d) })
		if err != nil {
			logWarn(ctx, "crm: change not saved", err)
			return false
		}
		if saved {
			return true
		}
	}
	// Bitrix24 first: after everything of this student's that still waits, so it arrives in order.
	err := m.copy.Settle(ctx, et, id)
	if err == nil {
		err = m.copy.CallAs(ctx, token, "crm.item.update", map[string]any{"entityTypeId": et, "id": id, "fields": fields, "useOriginalUfNames": "Y"}, nil)
	}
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
	kids, err := m.studentItems(ctx, deal)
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
	} else if _, err := m.writeRecord(ctx, portal, 2, id, in.Fields, krDealStage("FAILED"), ours); err != nil {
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
	kids, err := m.studentItems(ctx, deal)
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
	if _, err := m.writeRecord(ctx, portal, 2, id, clearSlots(portal, slots), krDealStage("POSSIBLE"), ours); err != nil {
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
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	reason := textIn(in.Reason, 1000)
	portal := m.portalNow(ctx, false).Portal
	kids, err := m.studentItems(ctx, deal)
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
	if _, err := m.writeRecord(ctx, portal, 2, id, clearSlots(portal, slots), krDealStage("POSSIBLE"), ours); err != nil {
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
	id, deal, err := m.editableDeal(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var in reasonIn
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	reason := textIn(in.Reason, 1000)
	if reason == "" {
		return httpx.NewError(http.StatusBadRequest, "reason_needed", "Write why the student turns the offers down.")
	}
	portal := m.portalNow(ctx, false).Portal
	kids, err := m.studentItems(ctx, deal)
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
	kids, err = m.studentItems(ctx, deal)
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
	it, ref, err := m.ownItem(ctx, spa(), id)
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
	if _, err := m.writeRecord(ctx, portal, spa(), id, nil, itemStage("CHOSEN"), ours); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"ok": true, "notChosen": m.afterChosen(ctx, portal, it)})
}

// afterChosen: the student picked this Seoul school, so their other offers become "Сонгоогүй".
func (m *Module) afterChosen(ctx context.Context, p *Portal, it item) []int64 {
	if int(num(it["categoryId"])) != rules.KR.SPA["KR"] || num(it["contactId"]) == 0 {
		return []int64{}
	}
	dealID, err := m.itemDealID(ctx, spa(), it)
	if err != nil {
		logWarn(ctx, "crm: other offers not closed", err)
		return []int64{}
	}
	kids, err := m.studentItems(ctx, item{"id": dealID, "contactId": it["contactId"]})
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
