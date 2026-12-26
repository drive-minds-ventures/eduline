package crm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// A Seoul student's schools once the contract is out (Cyberio, 25 Dec 2026):
//
//   - before any online application is submitted they may change schools, and pay or get back the difference;
//   - from the first submitted application the deal is locked: no change and no refund;
//   - a student every school turned down applies again under a separate deal, with its own contract and fee.
//
// A manager can still correct a school that was typed wrong, with a reason (checkSchoolLock).

// schoolRow is one of the deal's schools as the "change school" form shows it.
type schoolRow struct {
	Slot   int    `json:"slot"` // 0: only the school's own card is left of it
	ItemID int64  `json:"itemId"`
	Name   string `json:"name"`
	Sent   bool   `json:"sent"` // its online application is submitted
}

type swapState struct {
	Schools []schoolRow `json:"schools"`
	Locked  bool        `json:"locked"` // an application is submitted: nothing changes any more
	Fee     float64     `json:"fee"`    // the contract's
	Paid    float64     `json:"paid"`   // of it, so far
	deal    item
	portal  *Portal
	kids    []kid
	note    FeeState
}

var errDealLocked = httpx.NewError(http.StatusConflict, "deal_locked",
	"Их сургуульд бүртгэл илгээсэн тул гэрээ түгжигдсэн. Сургууль солих, төлбөр буцаах боломжгүй.")

var errUseSwap = httpx.NewError(http.StatusConflict, "schools_locked",
	"Гэрээ хийгдсэн тул сургуулийг энд солихгүй. «Сургууль солих» товчоор солиход төлбөрийн зөрүүг бодож, шинэ гэрээ хийнэ.")

func (m *Module) swapState(ctx context.Context, id int64, deal item) (*swapState, error) {
	stage := str(deal["stageId"])
	if stage != krDealStage("CONTRACT") && stage != krDealStage("FEE") && stage != krDealStage("WON") {
		return nil, httpx.NewError(http.StatusBadRequest, "bad_stage", "Гэрээ хийгдээгүй байна. Сургуулийг карт дээр шууд солино уу.")
	}
	out := &swapState{Schools: []schoolRow{}, deal: deal, portal: m.portalNow(ctx, false).Portal}
	kids, err := m.studentItems(ctx, deal)
	if err != nil {
		return nil, err
	}
	out.kids = kids
	sent, err := m.applied(ctx, out.portal, deal, kids)
	if err != nil {
		return nil, err
	}
	out.Locked = len(sent) > 0
	isSent := func(id int64) bool { return slices.ContainsFunc(sent, func(k kid) bool { return k.ID == id }) }
	var live []kid
	for _, k := range kids {
		if k.CategoryID == rules.KR.SPA["KR"] && (isOpen27(k.StageID) || k.StageID == itemStage("CHOSEN")) {
			live = append(live, k)
		}
	}
	slots := m.slotsOf(ctx, out.portal, deal, live)
	for _, s := range rules.KR.Slots {
		name := m.slotValue(ctx, out.portal, deal, s)
		if name == "" {
			continue
		}
		if o := strings.TrimSpace(jsString(deal[s.Other])); o != "" {
			name = o
		}
		row := schoolRow{Slot: s.N, Name: name}
		for id, x := range slots {
			if x.N == s.N {
				row.ItemID, row.Sent = id, isSent(id)
			}
		}
		out.Schools = append(out.Schools, row)
	}
	for _, k := range live {
		if _, ok := slots[k.ID]; !ok {
			out.Schools = append(out.Schools, schoolRow{ItemID: k.ID, Name: m.kidSchool(ctx, out.portal, k), Sent: isSent(k.ID)})
		}
	}
	states, err := FeeStates(ctx, m.d.DB, []int64{id})
	if err != nil {
		return nil, err
	}
	out.note = states[id]
	out.Fee, _ = strconv.ParseFloat(jsString(deal["opportunity"]), 64)
	out.Paid = out.note.Credit
	if stage == krDealStage("WON") && !out.note.Deferred {
		out.Paid = max(out.Fee, out.note.Credit)
	}
	return out, nil
}

// applied: the submitted schools, and the ones that answered since: a school's refusal doesn't open the deal again. A
// refusal from an earlier application (no deal on the card, no such school here) isn't this deal's.
func (m *Module) applied(ctx context.Context, p *Portal, deal item, kids []kid) ([]kid, error) {
	out, err := m.submitted(ctx, p, kids)
	if err != nil {
		return nil, err
	}
	var answered []kid
	for _, k := range kids {
		if k.CategoryID == rules.KR.SPA["KR"] && (k.StageID == itemStage("REJECTED") || k.StageID == itemStage("NOT_CHOSEN")) {
			answered = append(answered, k)
		}
	}
	slots := m.slotsOf(ctx, p, deal, answered)
	for _, k := range answered {
		if _, ok := slots[k.ID]; ok || num(k.Values["parentId2"]) == num(deal["id"]) {
			out = append(out, k)
		}
	}
	return out, nil
}

// kidSchool is the school on a university item, as people read it.
func (m *Module) kidSchool(ctx context.Context, p *Portal, k kid) string {
	name := k.Title
	if v := k.Values[rules.KR.SchoolField]; !isEmpty(v, "") {
		name = m.schoolName(ctx, p, spa(), rules.KR.SchoolField, first(v))
	}
	if o := jsString(k.Values[rules.KR.OtherName]); o != "" {
		name += " (" + o + ")"
	}
	return name
}

// GET /admin/v1/crm/flow/deal/{id}/swap: the deal's schools, whether they may still change, and what is paid.
func (m *Module) swapPlan(w http.ResponseWriter, r *http.Request) error {
	id, deal, err := m.editableDeal(r)
	if err != nil {
		return err
	}
	out, err := m.swapState(r.Context(), id, deal)
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

type swapIn struct {
	Slots   []int             `json:"slots"`   // the schools the student drops, by slot
	Items   []json.Number     `json:"items"`   // or by the school's own card
	Schools map[string]string `json:"schools"` // slot → the school that comes instead (an option of the slot's list)
	Reason  string            `json:"reason"`
	Preview bool              `json:"preview"` // only work out the money
}

// swapMoney: the new schools' fee against what is paid already. Difference > 0: the student pays it; < 0: they get it back.
type swapMoney struct {
	Fee        float64 `json:"fee"`
	Paid       float64 `json:"paid"`
	Difference float64 `json:"difference"`
}

// POST /admin/v1/crm/flow/deal/{id}/swap: Сургууль солих. The dropped schools' Seoul items → Сургууль солих, their
// Mongolia twins close, the new schools go into the freed slots and the deal goes back to 3 for a new contract. What is
// paid counts towards it.
func (m *Module) swapSchools(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	var in swapIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if !in.Preview {
		// What is paid is read and carried over here, so a payment isn't confirmed at the same time (feePaid).
		id, err := pathID(r)
		if err != nil {
			return err
		}
		unlock, err := m.lockDeal(ctx, "crm-fee-paid", id)
		if err != nil {
			return err
		}
		defer unlock()
	}
	id, deal, err := m.editableDeal(r)
	if err != nil {
		return err
	}
	st, err := m.swapState(ctx, id, deal)
	if err != nil {
		return err
	}
	if st.Locked {
		return errDealLocked
	}
	items := map[int64]bool{}
	for _, n := range in.Items {
		v, _ := n.Int64()
		items[v] = true
	}
	slots := map[int64]dealSlot{} // clearSlots takes them by any key
	var names []string
	for _, row := range st.Schools {
		if (row.Slot > 0 && slices.Contains(in.Slots, row.Slot)) || (row.ItemID > 0 && items[row.ItemID]) {
			names = append(names, row.Name)
			if row.ItemID > 0 {
				items[row.ItemID] = true
			}
			if row.Slot > 0 {
				slots[int64(row.Slot)] = rules.KR.Slots[row.Slot-1]
			}
		}
	}
	if len(names) == 0 {
		return httpx.NewError(http.StatusBadRequest, "nothing_picked", "Солих сургуулиа сонгоно уу.")
	}
	fields := clearSlots(st.portal, slots)
	for n, school := range in.Schools {
		slot, _ := strconv.Atoi(n)
		s, ok := slots[int64(slot)]
		if !ok || strings.TrimSpace(school) == "" {
			return httpx.BadRequest("schools: only a dropped school's slot takes another one")
		}
		fields[s.School] = school
	}
	fee, err := feeOf(ctx, m.d.DB, krCat(), merged(deal, fields))
	if err != nil {
		return err
	}
	money := swapMoney{Fee: fee.total(), Paid: st.Paid}
	money.Difference = money.Fee - money.Paid
	if in.Preview {
		return httpx.OK(w, money)
	}
	reason := textIn(in.Reason, 1000)
	if reason == "" {
		return httpx.NewError(http.StatusBadRequest, "reason_needed", "Яагаад солих болсныг бичнэ үү.")
	}

	var drop []kid
	for _, k := range st.kids {
		if items[k.ID] && k.CategoryID == rules.KR.SPA["KR"] && isOpen27(k.StageID) {
			drop = append(drop, k)
		}
	}
	twins := m.twinsOf(ctx, st.portal, st.kids, drop)
	if _, err := m.writeRecord(ctx, st.portal, 2, id, fields, krDealStage("POSSIBLE"), writeOpts{saveFirst: true, swap: true}); err != nil {
		return err
	}
	a := actualFrom(ctx)
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		// What is paid counts for the next contract, which starts its own wait for the rest.
		if err := setFee(ctx, tx, id, a.Name, map[string]any{"credit": st.Paid, "saidAt": nil, "saidBy": nil, "saidVia": nil,
			"deferred": nil, "due": nil, "note": nil, "since": nil, "amount": nil, "paidAt": nil, "paidBy": nil}); err != nil {
			return err
		}
		if err := endTodos(ctx, tx, unpaidTodo+strconv.FormatInt(id, 10)+":", a.Email); err != nil {
			return err
		}
		if money.Difference < 0 { // a new contract that costs nothing never waits for accounting, so they hear of it here
			if err := m.tellUnpaid(ctx, tx, deal, krCat(), fmt.Sprintf("Сургууль сольсон: сурагчид %s буцаана\nТөлсөн %s, шинэ сургуулиудын хураамж %s. "+
				"Сурагч шинэ гэрээгээ баталсны дараа картын «Хураамж» хэсгээс буцаалтыг бүртгэнэ. Шинэ гэрээ үнэгүй бол Санхүү → Төлбөр хэсэгт өөрөө бүртгэнэ үү.",
				krw(-money.Difference), krw(money.Paid), krw(money.Fee))); err != nil {
				return err
			}
		}
		// The student signs the new contract in the app; the old one stays on file as replaced.
		var contract string
		rows, err := tx.Query(ctx, `update app.student_contracts set voided_at = now(), voided_by = nullif($2, '')::uuid
			where bitrix_deal_id = $1 and training_class_id is null and voided_at is null returning id::text`, id, a.AccountID)
		if err != nil {
			return err
		}
		var replaced []string
		if _, err := pgx.ForEachRow(rows, []any{&contract}, func() error { replaced = append(replaced, contract); return nil }); err != nil {
			return err
		}
		for _, c := range replaced {
			if err := m.ContractVoided(ctx, tx, c, a.AccountID); err != nil {
				return err
			}
		}
		// The replaced contract's invoice isn't to be paid any more; the new contract gets its own.
		if _, err := tx.Exec(ctx, `delete from app.qpay_invoices where journey->>'Entity' = '2' and journey->>'Deal' = $1::bigint::text and paid_at is null`, id); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "crm.schools.swap", fmt.Sprintf("deal:%d", id),
			map[string]any{"dropped": names, "reason": reason, "paid": money.Paid, "fee": money.Fee, "contracts": replaced})
	})
	if err != nil {
		return err
	}
	why := "сургууль солих. " + reason
	seoul := m.moveKids(ctx, st.portal, drop, func(kid) string { return itemStage("SWAPPED") }, why)
	mn := m.moveKids(ctx, st.portal, twins, func(kid) string { return rules.KR.MNDropped }, why)
	if err := m.putExtra(ctx, 2, id, "replan", map[string]any{"kind": "swap", "reason": reason, "at": today(), "items": len(names), "slots": slotNumbers(slots)}); err != nil {
		return err
	}
	m.timelineComment(ctx, 2, id, fmt.Sprintf("%s: сургууль солих (%s). %s", a.Name, strings.Join(names, ", "), reason), "")
	return httpx.OK(w, map[string]any{"ok": true, "moved": append(seoul.Moved, mn.Moved...), "failed": append(seoul.Failed, mn.Failed...),
		"fee": money.Fee, "paid": money.Paid, "difference": money.Difference})
}

// carriedFields: what the student told us, for a second deal: programme, scores, intake and the like. Not the schools,
// nor anything of the first contract.
var carriedFields = []string{fProgram, "UF_CRM_1795355454", "UF_CRM_1795355675", "UF_CRM_1785636985", "UF_CRM_1785654583", "UF_CRM_1785654620",
	"UF_CRM_1790518341559", "UF_CRM_1779951046", "UF_CRM_1779951119", "UF_CRM_1779951164", "UF_CRM_1779886499", "UF_CRM_1785660288"}

// POST /admin/v1/crm/flow/deal/{id}/new-contract  {reason?}: every school turned the student down (or they turned down
// every offer) and they apply again. That is a separate deal at 3 Бүртгэх боломжтой with its own contract and fee; the
// first deal stays confirmed, with its schools.
func (m *Module) newContract(w http.ResponseWriter, r *http.Request) error {
	id, deal, err := m.editableDeal(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	if str(deal["stageId"]) != krDealStage("WON") {
		return httpx.NewError(http.StatusBadRequest, "bad_stage", "This deal is not confirmed.")
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if m.copy == nil || !m.copy.Holds(ctx, 2) {
		return errNewStudentCopy
	}
	unlock, err := m.lockDeal(ctx, "crm-new-contract", id)
	if err != nil {
		return err
	}
	defer unlock()
	next, err := nextDeals(ctx, m.d.DB, []int64{id})
	if err != nil {
		return err
	}
	if next[id] != 0 {
		return httpx.NewError(http.StatusConflict, "already_open", "Энэ сурагчид шинэ гэрээний карт аль хэдийн нээсэн байна.").With("id", next[id])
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
	a := actualFrom(ctx)
	title := str(deal["title"])
	fields := map[string]any{"title": title, "categoryId": krCat(), "stageId": krDealStage("POSSIBLE"), "contactId": num(deal["contactId"]),
		"assignedById": num(deal["assignedById"]), "currencyId": "KRW", "sourceDescription": "Eduline dashboard"}
	if c := num(deal["companyId"]); c > 0 {
		fields["companyId"] = c
	}
	defs := portal.Fields["2"]
	for _, code := range append(slices.Clone(carriedFields), portal.RequiredAt(2, krCat(), krDealStage("POSSIBLE"))...) {
		slot := slices.ContainsFunc(rules.KR.Slots, func(s dealSlot) bool { return code == s.School || code == s.Major || code == s.Lang || code == s.Other })
		if d := defs[code]; d != nil && d.Type != "file" && !slot && strings.HasPrefix(code, "UF_") && !isEmpty(deal[code], d.Type) {
			fields[code] = deal[code]
		}
	}
	c := Unsent{Via: "webhook", Action: "deal.again", AccountID: a.AccountID, ContactID: num(deal["contactId"])}
	c.Log = LogData{Title: title, Via: c.Via, Reason: reason}
	// The old deal names the new one in the same transaction, so a second press can't open a third.
	made, err := m.copy.Create(ctx, 2, fields, map[string]any{"categoryId": krCat(), "contactId": num(deal["contactId"]), "title": title, "stageId": krDealStage("POSSIBLE")}, c,
		func(tx pgx.Tx, made int64) error {
			if err := putExtraQ(ctx, tx, 2, id, "next", map[string]any{"deal": made, "at": today()}); err != nil {
				return err
			}
			if err := putExtraQ(ctx, tx, 2, made, "replan", map[string]any{"kind": "reapply", "reason": reason, "at": today(), "from": id}); err != nil {
				return err
			}
			// The student's app follows the new deal: its stages, its contract and its fee.
			for _, sql := range []string{`update app.student_programs set bitrix_deal_id = $2, updated_at = now() where bitrix_deal_id = $1`,
				`update app.students set bitrix_deal_id = $2 where bitrix_deal_id = $1`} {
				if _, err := tx.Exec(ctx, sql, id, made); err != nil {
					return err
				}
			}
			return m.logTx(ctx, tx, c.Action, 2, made, c.Log)
		})
	if err != nil {
		return err
	}
	// Items are found by the student's contact, so the first deal's name it from now on: they aren't the new deal's.
	for _, k := range kids {
		it := merged(k.Values, map[string]any{"id": k.ID, "stageId": k.StageID, "categoryId": k.CategoryID, "title": k.Title})
		if num(k.Values["parentId2"]) == 0 && !m.systemUpdate(ctx, portal, spa(), it, map[string]any{"parentId2": id}, "өмнөх гэрээнд холбов") {
			logWarn(ctx, "crm: apply again: a school not tied to its first deal", fmt.Errorf("item %d", k.ID))
		}
	}
	m.timelineComment(ctx, 2, id, a.Name+": өөр сургуульд дахин бүртгүүлнэ. Шинэ гэрээний карт нээв (#"+strconv.FormatInt(made, 10)+"). "+reason, "")
	m.Bump(2)
	m.Bump(spa())
	return httpx.OK(w, map[string]any{"ok": true, "id": made})
}

// nextDeals: the separate deal each of these was followed by, where there is one.
func nextDeals(ctx context.Context, q rowQuerier, deals []int64) (map[int64]int64, error) {
	rows, err := q.Query(ctx, `select item_id, (value->>'deal')::bigint from app.crm_extras where entity_type_id = 2 and key = 'next' and item_id = any($1)`, deals)
	if err != nil {
		return nil, err
	}
	out := map[int64]int64{}
	var id, next int64
	_, err = pgx.ForEachRow(rows, []any{&id, &next}, func() error { out[id] = next; return nil })
	return out, err
}

// checkSchoolLock refuses a plain edit of a Seoul deal's schools once the contract is out, and a move back to before it
// once an application is submitted. The "change school" action works out the money and passes by itself, and a manager
// corrects a mistake with a reason: the returned text is for the change log.
func (m *Module) checkSchoolLock(ctx context.Context, p *Portal, persona Persona, it item, input map[string]any, stageID string, o writeOpts) (string, error) {
	contract, err := m.contractStageOf(ctx, p, krCat())
	if err != nil || contract == "" || contractAhead(p, krCat(), contract, str(it["stageId"])) {
		return "", err
	}
	back := false
	if stageID != "" && stageID != str(it["stageId"]) {
		to := p.PipelineOf(2, krCat()).stage(stageID)
		back = to != nil && to.Semantics == "process" && contractAhead(p, krCat(), contract, stageID)
	}
	changed := slices.ContainsFunc(rules.KR.Slots, func(s dealSlot) bool {
		for _, code := range []string{s.School, s.Other} {
			if v, ok := input[code]; ok && discountText(v) != discountText(it[code]) {
				return true
			}
		}
		return false
	})
	var refusal error
	switch {
	case back:
		kids, err := m.studentItems(ctx, it)
		if err != nil {
			return "", err
		}
		if sent, err := m.applied(ctx, p, it, kids); err != nil {
			return "", err
		} else if len(sent) > 0 {
			refusal = errDealLocked
		} else if str(it["stageId"]) == krDealStage("WON") { // the fee is paid: only the action counts it
			refusal = errUseSwap
		}
	case changed:
		refusal = errUseSwap
	}
	if refusal == nil {
		return "", nil
	}
	if o.overrides(persona) {
		return "Гэрээ хийсний дараа сургуулийг засав", nil
	}
	return "", overridable(persona, refusal)
}

func krw(v float64) string { return "₩" + thousands(int64(v)) }
