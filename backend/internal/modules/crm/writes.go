package crm

// Changing students: field edits, stage moves and notes
// from the record card. Every change checks the person's rights (perms.go) and, for a stage move, the fields
// Bitrix24 requires there and the automation trigger's guards (process.go). It is made with the person's own
// Bitrix24 token when they signed in with Bitrix24, otherwise through the webhook, and logged either way.
// Nothing is written unless BITRIX_WRITE_ENABLED is on.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/finance"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// systemWritable: the non-UF fields the record card may change.
var systemWritable = []string{"TITLE", "ASSIGNED_BY_ID", "COMMENTS", "OPPORTUNITY"}

// contactWritable: the student's own (contact) fields besides UF ones.
var contactWritable = []string{"LAST_NAME", "NAME", "SECOND_NAME", "BIRTHDATE"}

// contactWays: the phone and e-mail, which Bitrix24 keeps as lists. The one the dashboard shows is changed, the rest stay
// (putWays), and a wrong one can only be replaced here, not emptied.
var contactWays = map[string]struct {
	kind, label string
	same        func(string) func(string) bool
}{"PHONE": {"MOBILE", "Утас", samePhone}, "EMAIL": {"HOME", "И-мэйл", sameText}}

var (
	errCantEdit   = httpx.NewError(http.StatusForbidden, "forbidden", "You can view this record but not change it.")
	errCantOpen   = httpx.NewError(http.StatusForbidden, "forbidden", "You can’t open this record.")
	errWritesOff  = httpx.NewError(http.StatusServiceUnavailable, "writes_off", "Changes to Bitrix24 are switched off on this server.")
	errFeeConfirm = httpx.NewError(http.StatusForbidden, "fee_confirm",
		"Only accounting or a manager can confirm the fee, and never for their own student. In Seoul, use “Continue unpaid” to go ahead before the student pays.")
	errFeeLocked = httpx.NewError(http.StatusForbidden, "fee_locked",
		"Only accounting or a manager can change the contract amount of a Seoul deal. Bitrix24 works it out from the program and discount.")
	errFormsOwned = httpx.NewError(http.StatusConflict, "forms_owned",
		"The student gives this answer themselves when they confirm the contract. Say why you correct it.")
	errFeeReason = httpx.NewError(http.StatusBadRequest, "reason_required", "Say why the contract amount changes.")
)

// errStageChanged: the record is not at the stage the person was looking at; stageId says where it is now.
func errStageChanged(now string) error {
	return httpx.NewError(http.StatusConflict, "stage_changed", "This student has already been moved to another stage. Nothing was changed. Check the current stage.").With("stageId", now)
}

type writeOpts struct {
	saveFirst   bool   // a plain edit or move: saved in our database first where CRM_SAVE_FIRST says so
	allowUnpaid bool   // the "continue unpaid" flow may move a Seoul deal on before the fee (finance holds it out until paid)
	fromStage   string // the stage the person saw when they moved the record; "" = not said. Elsewhere by now: 409, nothing changes
	reason      string // why the person changes a locked field (the Seoul contract amount); logged and put on the timeline
	refund      bool   // the amount comes from the refund working (refunds.go), which keeps why
	force       bool   // a manager goes past a check that would refuse (missing fields, contract stops), with a reason; logged
	swap        bool   // the "change school" action, which works out the money itself: it passes checkSchoolLock
}

// overrides: whether a manager's written reason lets this change past a check. The checks are there to catch mistakes, not
// to stop the work: a manager always has the last word (Cyberio, 24 Dec 2026).
func (o writeOpts) overrides(p Persona) bool {
	return o.force && IsManager(p) && strings.TrimSpace(o.reason) != ""
}

// overridable tells the dashboard that this person may go on in spite of the refusal, by sending the change again with
// force and a reason. Anyone else gets the refusal as it is.
func overridable(p Persona, err error) error {
	var e *httpx.Error
	if IsManager(p) && errors.As(err, &e) {
		return e.With("override", true)
	}
	return err
}

type writeResult struct {
	Item    item
	Changes []Change
	Via     string // person | webhook
}

// loadItem reads one record from Bitrix24 itself (crm.item.get, original UF names), for a change that depends on it.
func (m *Module) loadItem(ctx context.Context, et int, id int64) (item, RecordRef, error) {
	return loadItemFrom(ctx, m.live(), et, id)
}

// ownItem is the record an action decides on: our copy when it holds this kind of record (it shows every change
// saved here, sent to Bitrix24 or not), else Bitrix24 itself once it has every earlier change. Our database is the
// main record, so an action never waits for Bitrix24 just to look at a student.
func (m *Module) ownItem(ctx context.Context, et int, id int64) (item, RecordRef, error) {
	return m.itemToChange(ctx, et, id, m.copy.Holds(ctx, et))
}

// own is where an action lists records of this kind from: our copy when it holds them, else Bitrix24 itself.
func (m *Module) own(ctx context.Context, et int) lister {
	if m.copy.Holds(ctx, et) {
		return m.copy
	}
	return m.live()
}

// ours: an action's own changes are saved in our database first and sent to Bitrix24 after, like a plain edit.
var ours = writeOpts{saveFirst: true}

// goOn is what the dashboard adds when a manager goes on in spite of a refusal (Override.tsx): an action that moves a
// stage reads it too, else the manager gives a reason and is refused again.
type goOn struct {
	Force  bool   `json:"force"`
	Reason string `json:"reason"`
}

func (g goOn) ours() writeOpts { return writeOpts{saveFirst: true, force: g.Force, reason: g.Reason} }

// pageItem is loadItem for pages that only show the record: from our copy when it can be.
func (m *Module) pageItem(ctx context.Context, et int, id int64) (item, RecordRef, error) {
	return loadItemFrom(ctx, m.copy, et, id)
}

func loadItemFrom(ctx context.Context, bx lister, et int, id int64) (item, RecordRef, error) {
	res, err := bx.CallFull(ctx, "crm.item.get", map[string]any{"entityTypeId": et, "id": id, "useOriginalUfNames": "Y"})
	if err != nil {
		return nil, RecordRef{}, bitrixErr(err)
	}
	it := decodeItem(res.Result, "item")
	if it == nil {
		return nil, RecordRef{}, httpx.ErrNotFound
	}
	return it, refOf(et, it), nil
}

// via says how a change is made: with the person's token, or through the webhook. In demo mode a person
// with a Bitrix24 user counts as signed in.
func (m *Module) via(ctx context.Context, a Actual) (token, via string) {
	token = m.userToken(ctx, a.AccountID)
	if token != "" || (m.d.Config.BitrixDemo && a.BitrixUserID != nil) {
		return token, "person"
	}
	return "", "webhook"
}

// logAction writes one row of the dashboard's change log (app.audit_log).
func (m *Module) logAction(ctx context.Context, action string, et int, id int64, d LogData) {
	a, p := actualFrom(ctx), personaFrom(ctx)
	if p.ViewAs != nil {
		d.ViewAs = p.ViewAs.Label
	}
	target := "crm"
	if et != 0 {
		target = RecordTarget(et, id)
	}
	if err := audit.Log(ctx, m.d.DB, a.AccountID, action, target, d); err != nil {
		// The change itself happened in Bitrix24; a lost log row must not turn it into an error.
		logWarn(ctx, "crm: change not logged", err)
	}
}

func falsePtr() *bool { f := false; return &f }

// timelineComment adds a comment to a record's Bitrix24 timeline; a missing comment never blocks the change. Where the
// record's changes are saved here first, the comment waits in the same queue, behind them: it reaches Bitrix24 in
// order, and is not lost when Bitrix24 can't be reached. A comment in the person's own name (token) is sent now.
func (m *Module) timelineComment(ctx context.Context, et int, id int64, text, token string) bool {
	if token == "" && m.copy.SavesFirst(ctx, et, id, false) {
		if it, _, err := m.pageItem(ctx, et, id); err == nil {
			saved, err := m.copy.Save(ctx, []Unsent{{EntityTypeID: et, ItemID: id, ContactID: num(it["contactId"]), Comment: text,
				Via: "webhook", Action: "note", Log: LogData{Title: str(it["title"]), Via: "webhook",
					Changes: []Change{{Code: "NOTE", Label: "Тэмдэглэл", After: text}}}}}, func(pgx.Tx) error { return nil })
			if err == nil && saved {
				return true
			}
		}
	}
	err := m.copy.CallAs(ctx, token, "crm.timeline.comment.add", map[string]any{
		"fields": map[string]any{"ENTITY_ID": id, "ENTITY_TYPE": TimelineType(et), "COMMENT": text}}, nil)
	return err == nil
}

// toItemFields keeps the fields this person may change and names the rest.
func toItemFields(p *Portal, persona Persona, et int, input map[string]any) (fields map[string]any, bad []string) {
	defs := p.Fields[strconv.Itoa(et)]
	hidden := HiddenFor(p, persona, et)
	fields = map[string]any{}
	for _, code := range sortedKeys(input) {
		v := input[code]
		if slices.Contains(systemWritable, code) {
			fields[systemFields[code]] = v
			continue
		}
		d := defs[code]
		_, _, upload := appFileOf(v)
		if d == nil || (d.Readonly != nil && *d.Readonly) || hidden[code] || (d.Type == "file") != upload {
			bad = append(bad, code)
			continue
		}
		fields[code] = v
	}
	return fields, bad
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func isTestTitle(title any) bool { return strings.HasPrefix(str(title), "[ТЕСТ]") }

// testDomain: the e-mail domain of test students (Cyberio, 19 Dec). It is reserved (RFC 2606): nothing is ever
// delivered there.
const testDomain = "@example.com"

// isTestStudent: the record's contact has an e-mail address at example.com. The CRM_* switches' "test" mode acts
// only on these students.
func (m *Module) isTestStudent(ctx context.Context, it item) bool {
	id := num(it["contactId"])
	if id <= 0 {
		return false
	}
	var contact map[string]any
	if err := m.copy.Call(ctx, "crm.contact.get", map[string]any{"id": id}, &contact); err != nil {
		return false
	}
	list, _ := contact["EMAIL"].([]any)
	for _, x := range list {
		if e, _ := x.(map[string]any); e != nil && strings.HasSuffix(strings.ToLower(strings.TrimSpace(str(e["VALUE"]))), testDomain) {
			return true
		}
	}
	return false
}

// writeRecord changes fields and, with stageID, moves the record; a move also ends the deal's signed-contract to-do.
func (m *Module) writeRecord(ctx context.Context, portal *Portal, et int, id int64, input map[string]any, stageID string, o writeOpts) (*writeResult, error) {
	res, err := m.changeRecord(ctx, portal, et, id, input, stageID, o)
	if err != nil || et != 2 || stageID == "" {
		return res, err
	}
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		return CloseSignedTodos(ctx, tx, id, stageID, time.Now(), actualFrom(ctx).Email)
	}); err != nil {
		logWarn(ctx, "crm: signed-contract to-do not closed", err) // the move is made; Bitrix24's event closes it
	}
	return res, nil
}

func (m *Module) changeRecord(ctx context.Context, portal *Portal, et int, id int64, input map[string]any, stageID string, o writeOpts) (*writeResult, error) {
	if !m.d.Bitrix.WriteEnabled() {
		return nil, errWritesOff
	}
	a, persona := actualFrom(ctx), personaFrom(ctx)
	// A move that makes school items (CRM_WON_ITEMS).
	wonMove := m.d.Config.CRMWonItems != "" && wonItemsStage(et, stageID)
	// So does a move to the contract stage when we make the contract (CRM_CONTRACTS).
	contractMove := m.d.Config.CRMContracts != "" && et == 2 && contractStageID(stageID)
	// And a move whose student e-mails we send (CRM_EMAILS): they go out once Bitrix24 has the move.
	emailMove := m.d.Config.CRMEmails != "" && emailStage(et, stageID)
	// And a move where a robot makes a smart invoice, when we make it (CRM_INVOICES).
	invoiceMove := m.d.Config.CRMInvoices != "" && invoiceStageOf(et, stageID)
	// Our database first: a plain change where CRM_SAVE_FIRST says so, and a move whose contract or e-mails we make
	// whenever the copy holds the record. Bitrix24 hears of it afterwards (crmsync/send.go); it never blocks the move.
	ours := contractMove || emailMove || wonMove || invoiceMove
	first := o.saveFirst && mayWait(et, input) &&
		((ours && m.copy.Holds(ctx, et)) || (!ours && m.copy.SavesFirst(ctx, et, id, stageID != "")))
	// The mock ledger reads the in-memory portal, so a fee send must reach it synchronously.
	mockSend := finance.MockFeeStage(m.d, et, stageID)
	if mockSend {
		first = false
	}
	it, ref, err := m.itemToChange(ctx, et, id, first)
	if err != nil {
		return nil, err
	}
	if o.fromStage != "" && ref.StageID != o.fromStage && CanRead(persona, ref) {
		return nil, errStageChanged(ref.StageID)
	}
	if !CanEdit(persona, ref) {
		return nil, errCantEdit
	}
	// A consultant pipeline's success stage means the fee was paid, and finance counts it for bonus and income, so
	// only accounting or a manager moves a deal there, never on their own student. A Seoul consultant going ahead
	// before the student pays uses /flow/deal/{id}/defer-fee instead, which leaves a reminder on the deal.
	if stageID != "" && isFeePipeline(et, ref.CategoryID) && !o.allowUnpaid && str(it["stageId"]) != stageID {
		if pipe := portal.PipelineOf(et, ref.CategoryID); pipe != nil {
			if st := pipe.stage(stageID); st != nil && st.Semantics == "success" {
				if !CanConfirmFeeOn(persona, ref) {
					return nil, errFeeConfirm
				}
				if et == 2 && (ref.CategoryID == 5 || ref.CategoryID == 7 || ref.CategoryID == 9) && (m.d.Config.BitrixDemo && m.d.Config.QPay.Mode == "mock" || m.d.Config.QPay.Mode == "bank") {
					var unpaid bool
					if err := m.d.DB.QueryRow(ctx, `select exists(select 1 from app.qpay_invoices where mode=$3 and paid_at is null and journey->>'Entity'='2' and journey->>'Deal'=$1 and journey->>'Contact'=$2)`, strconv.FormatInt(id, 10), str(it["contactId"]), m.d.Config.QPay.Mode).Scan(&unpaid); err != nil {
						return nil, err
					}
					if unpaid {
						return nil, httpx.NewError(409, "invoice_pending", "Санхүү → Нэхэмжлэх хэсэгт төлбөрөө баталгаажуулна уу.")
					}
				}
			}
		}
	}

	// The Seoul contract amount is what finance counts for bonus and income, and Bitrix24 works it out (robot 413
	// from the program's price, the 300k and the discount). Only accounting or a manager overrides it, with a reason.
	feeChange := false
	if v, ok := input["OPPORTUNITY"]; ok && isSeoulDeal(et, ref.CategoryID) && !sameAmount(v, it["opportunity"]) {
		if !CanChangeFee(persona) {
			return nil, errFeeLocked
		}
		if strings.TrimSpace(o.reason) == "" {
			return nil, errFeeReason
		}
		feeChange = true
	}

	schoolsPassed := ""
	if isSeoulDeal(et, ref.CategoryID) && !o.swap {
		if schoolsPassed, err = m.checkSchoolLock(ctx, portal, persona, it, input, stageID, o); err != nil {
			return nil, err
		}
	}
	schoolsOver := false
	if et == 2 && tooManySchools(ref.CategoryID, it, input) {
		if !o.overrides(persona) {
			return nil, overridable(persona, httpx.NewError(http.StatusConflict, "too_many_schools",
				fmt.Sprintf("Энэ гэрээгээр %d хүртэлх сургуульд бүртгүүлнэ.", schoolLimit(ref.CategoryID))))
		}
		schoolsOver = true
	}
	lateDiscount := false
	if v, ok := input[fDiscount]; ok && et == 2 && discountText(v) != discountText(it[fDiscount]) {
		if lateDiscount, err = m.checkDiscount(ctx, portal, persona, it, v, o); err != nil {
			return nil, err
		}
	}
	// A refund's amount is worked out from the contract's rule, or typed with a reason, and the working is kept beside it.
	if v, ok := input[f1080RefundAmount]; ok && et == spRefund && !o.refund && !sameAmount(v, it[f1080RefundAmount]) {
		return nil, errRefundAmount
	}

	// A school site's login and password stay here, sealed: from here on the change only holds the note Bitrix24 gets
	// in their place (kept.go).
	logins, input, err := m.takeLogins(portal, et, id, input)
	if err != nil {
		return nil, err
	}

	fields, bad := toItemFields(portal, persona, et, input)
	defs := portal.Fields[strconv.Itoa(et)]
	passed := []string{} // the checks a manager went past, for the change log
	if schoolsOver {
		passed = append(passed, "Гэрээнд заасан тооноос олон сургууль")
	}
	if schoolsPassed != "" {
		passed = append(passed, schoolsPassed)
	}
	if lateDiscount {
		passed = append(passed, "Гэрээ хийсний дараа хөнгөлөлтийг засав")
	}
	// The contract confirmation is the student's own answer, so nobody types it in by accident: outside demo mode and
	// [ТЕСТ] students only a manager corrects it, saying why. Robots act on these fields like on the student's answer.
	if !m.d.Config.BitrixDemo && !isTestTitle(it["title"]) {
		var forms []string
		for _, code := range sortedKeys(input) {
			if isFormsOwned(code) && !slices.Contains(bad, code) {
				forms = append(forms, code)
			}
		}
		switch {
		case len(forms) == 0:
		case o.overrides(persona):
			passed = append(passed, "Сурагчийн гэрээний баталгаажуулалтыг гараар засав")
		case IsManager(persona) && len(bad) == 0:
			return nil, overridable(persona, errFormsOwned)
		default:
			bad = append(bad, forms...)
		}
	}
	if len(bad) > 0 {
		return nil, httpx.NewError(http.StatusBadRequest, "bad_fields", "These fields can't be changed here: "+strings.Join(bad, ", "))
	}

	riskReason := "" // why a manager went on in spite of a check (contract_stops.go)
	if stageID != "" {
		pipe := portal.PipelineOf(et, ref.CategoryID)
		if pipe == nil || pipe.stage(stageID) == nil {
			return nil, httpx.NewError(http.StatusBadRequest, "bad_stage", "That stage is not in this pipeline.")
		}
		after := merged(it, fields)
		contract := ""
		if et == 2 {
			if contract, err = m.contractStageOf(ctx, portal, ref.CategoryID); err != nil {
				return nil, err
			}
		}
		// Before anything a manager may pass: nobody registers this student.
		if registers(portal, et, it, contract, stageID) {
			if never := neverRegistered(portal, after); len(never) > 0 {
				return nil, contractStop{stopNever, never}.err()
			}
		}
		missing := stageGaps(portal, et, it, after, contract, stageID)
		isOther := m.otherChecker(ctx, portal, []int{et})
		for _, code := range otherNamesMissing(et, after, isOther) {
			if defs[code] != nil && !slices.Contains(missing, code) {
				missing = append(missing, code)
			}
		}
		// The contract's details, also when a move skips past the contract stage (contract_info.go).
		if entersContract(portal, et, it, contract, stageID) {
			details, err := m.contractMissing(ctx, portal, after)
			if err != nil {
				return nil, err
			}
			missing = append(missing, details...)
		}
		if len(missing) > 0 {
			refusal := httpx.NewError(http.StatusUnprocessableEntity, "missing_fields", "Fill the required fields first.").With("missing", missing)
			// A contract we make here prints these, so they are filled in first whoever asks; a manager may on the same card.
			if contractMove && m.makesContract(ctx, et, it, stageID) {
				return nil, refusal
			}
			if !o.overrides(persona) {
				return nil, overridable(persona, refusal)
			}
			names := make([]string, len(missing))
			for i, code := range missing {
				names[i] = code
				if d := defs[code]; d != nil && d.Label != "" {
					names[i] = d.Label
				}
			}
			passed = append(passed, "Дутуу: "+strings.Join(names, ", "))
		}
		if entersContract(portal, et, it, contract, stageID) {
			var over []string
			if riskReason, over, err = m.checkContractStops(ctx, portal, after, persona, o); err != nil {
				return nil, err
			}
			passed = append(passed, over...)
		}
		// Bitrix24's own trigger would never move this student there (e.g. stage 3 is closed when the parents stayed
		// illegally in the past). A manager can still decide to.
		if persona.Role == RoleStaff && len(guardsBroken(entryRule(portal, et, stageID, str(it["stageId"])), after)) > 0 {
			return nil, httpx.NewError(http.StatusForbidden, "not_eligible", "Bitrix24 would not move this student to that stage. Ask your manager.")
		}
		fields["stageId"] = stageID
	}
	if len(fields) == 0 {
		return &writeResult{Item: it, Changes: []Change{}, Via: "person"}, nil
	}

	token, via := m.via(ctx, a)
	if et == spRefund && persona.Role == RoleStaff {
		// Bitrix24's consultant role can't move a refund past step 3, though they may approve their own student's (Cyberio,
		// 25 Dec 2026): it goes through the webhook, with their name on the timeline.
		token, via = "", "webhook"
	}
	changes := make([]Change, 0, len(input)+1)
	for _, code := range sortedKeys(input) {
		label := code
		if d := defs[code]; d != nil && d.Label != "" {
			label = d.Label
		} else if l, ok := systemLabels[code]; ok {
			label = l
		}
		if _, name, ok := appFileOf(input[code]); ok {
			// A file: its name, never Bitrix24's links (they hold a token).
			changes = append(changes, Change{Code: code, Label: label, After: name})
			continue
		}
		before := fieldValue(it, code)
		if _, ok := logins[code]; ok && !isEmpty(before, "string") {
			before = loginNote(id) // typed in Bitrix24 before: the log doesn't repeat it
		}
		changes = append(changes, Change{Code: code, Label: label, Before: before, After: input[code]})
	}
	if stageID != "" {
		changes = append(changes, Change{Code: "STAGE", Label: "Үе шат", Before: stageName(portal, str(it["stageId"])), After: stageName(portal, stageID)})
	}
	if len(passed) > 0 {
		changes = append(changes, Change{Code: "OVERRIDE", Label: "Менежер шалгалтыг алгасав", After: strings.Join(passed, "; ")})
		riskReason = strings.TrimSpace(o.reason)
	}
	action := "update"
	if stageID != "" {
		action = "stage"
	}
	madeContract := contractMove && m.makesContract(ctx, et, it, stageID)
	makesItems := wonMove && m.makesWonItems(ctx, et, it, stageID)
	var fee *contractFee
	if madeContract {
		// The contract PDF and the fee are ours: made here, from our prices and template, before anything is sent.
		f, err := m.prepareContract(ctx, portal, merged(it, fields), fields)
		if err != nil {
			m.logAction(ctx, action, et, id, LogData{Title: str(it["title"]), Changes: changes, Via: via, OK: falsePtr(), Error: "contract: " + err.Error()})
			return nil, err
		}
		fee = &f
	}
	if mockSend && et == 2 {
		if err := m.priceMockSend(ctx, it, fields, stageID, fee); err != nil {
			return nil, err
		}
	}
	sendsEmails := emailMove && m.emailsTakenOver(ctx, et, it, stageID, madeContract)
	if sendsEmails {
		fields[emailByApp[et]] = stageID
	}
	// Seoul's contract: its confirmation link is ours too, in place of eduline-forms (confirm.go).
	if issuesConfirmation(stageID, madeContract, sendsEmails) {
		if err := m.issueConfirmation(ctx, id, fields); err != nil {
			m.logAction(ctx, action, et, id, LogData{Title: str(it["title"]), Changes: changes, Via: via, OK: falsePtr(), Error: "contract link: " + err.Error()})
			return nil, err
		}
	}
	// The smart invoice: ours, made in Bitrix24 before the move, which carries the robot's own "invoice made" flag.
	makesInv := invoiceMove && m.makesInvoice(ctx, et, it, merged(it, fields), stageID, madeContract, sendsEmails)
	if makesInv {
		flag, value := invoiceFlag(et, stageID)
		fields[flag] = value
	}
	if first {
		data := LogData{Title: str(it["title"]), Changes: changes, Via: via, Reason: riskReason}
		if feeChange {
			data.Reason = strings.TrimSpace(o.reason)
		}
		change := Unsent{EntityTypeID: et, ItemID: id, ContactID: num(it["contactId"]), Fields: fields, AccountID: a.AccountID, Via: via, Action: action, Log: data}
		var list []Unsent
		if fee != nil {
			// The fee's product rows go to Bitrix24 before the move, so whatever the move starts there sees the amount.
			rows := change
			rows.Fields = map[string]any{FieldProductRows: fee.productRows(), "opportunity": fee.total()}
			rows.Log = LogData{Title: data.Title, Changes: []Change{{Code: "OPPORTUNITY", Label: "Гэрээний дүн", Before: it["opportunity"], After: fee.total()}}, Via: via}
			list = append(list, rows)
		}
		if makesItems {
			// The school items are made in Bitrix24 before the move, which carries their slots' "made" flags so the
			// robots skip them. They need Bitrix24's ids, so they wait for it like the move does.
			items, slots, err := m.wonItemChanges(ctx, portal, merged(it, fields), stageID, change)
			if err != nil {
				return nil, err
			}
			list = append(list, items...)
			change.Fields = clone(fields)
			for k, v := range slots {
				change.Fields[k] = v
			}
		}
		if makesInv {
			// After the fee's rows, so the invoice copies them.
			list = append(list, invoiceChange(et, id, merged(it, fields), change))
		}
		list = append(list, change)
		if feeChange {
			// Everyone who opens the deal in Bitrix24 sees that the amount was set by hand, by whom and why.
			note := change
			note.Fields, note.Comment = nil, fmt.Sprintf("%s via dashboard: contract amount %s → %s. Reason: %s",
				a.Name, fmtValue(it["opportunity"]), fmtValue(input["OPPORTUNITY"]), data.Reason)
			list = append(list, note)
		}
		if via == "webhook" && stageID != "" {
			change.Fields, change.Comment = nil, viaDashboard(a.Name, changes)
			list = append(list, change)
		}
		// Checked again with the record locked: someone may have moved it since it was read above.
		list[0].IfStage = o.fromStage
		saved, err := m.copy.Save(ctx, list, func(tx pgx.Tx) error {
			if err := m.keepLogins(ctx, tx, et, id, logins); err != nil {
				return err
			}
			if err := m.queueBankFees(ctx, tx, et, stageID, fields, num(it["contactId"])); err != nil {
				return err
			}
			return m.logTx(ctx, tx, action, et, id, data)
		})
		if errors.Is(err, ErrLeftStage) {
			now := ""
			if _, ref, err := m.pageItem(ctx, et, id); err == nil {
				now = ref.StageID
			}
			return nil, errStageChanged(now)
		}
		if err != nil {
			return nil, err
		}
		if saved {
			m.Bump(et)
			if sendsEmails {
				m.queueEmails(ctx, et, withFee(merged(it, fields), fee), stageID)
			}
			return &writeResult{Item: merged(it, fields), Changes: changes, Via: via}, nil
		}
	}
	if fee != nil {
		if err := m.putContractFee(ctx, token, id, *fee); err != nil {
			m.logAction(ctx, action, et, id, LogData{Title: str(it["title"]), Changes: changes, Via: via, OK: falsePtr(), Error: "contract: " + err.Error()})
			return nil, bitrixErr(err)
		}
		m.Bump(2)
	}
	emailView := withFee(merged(it, fields), fee) // before the robots' "ran" flag, which robot 255's e-mail condition reads
	if makesItems {
		flags, err := m.makeWonItems(ctx, portal, merged(it, fields), stageID, token)
		if err != nil {
			// The deal stays where it was. The flags of the items already made still go to Bitrix24, so moving it
			// again (or the robot) doesn't make them twice.
			m.sendWonFlags(ctx, token, et, id, flags)
			m.logAction(ctx, action, et, id, LogData{Title: str(it["title"]), Changes: changes, Via: via, OK: falsePtr(), Error: "school items: " + err.Error()})
			return nil, bitrixErr(err)
		}
		for k, v := range flags {
			fields[k] = v
		}
	}
	if makesInv {
		if err := m.makeInvoice(ctx, token, et, id, merged(it, fields)); err != nil {
			m.logAction(ctx, action, et, id, LogData{Title: str(it["title"]), Changes: changes, Via: via, OK: falsePtr(), Error: "invoice: " + err.Error()})
			return nil, bitrixErr(err)
		}
	}
	var out struct {
		Item item `json:"item"`
	}
	send, err := ResolveAppFiles(ctx, m.d, m.live(), et, id, fields)
	if err == nil {
		err = m.copy.CallAs(ctx, token, "crm.item.update", map[string]any{"entityTypeId": et, "id": id, "fields": m.whereBitrix24Has(et, send), "useOriginalUfNames": "Y"}, &out)
	}
	if err == nil {
		NoteFilesSent(ctx, m.d, et, id, fields, out.Item)
	}
	if err != nil {
		if wonMove {
			// The items are made: their flags must reach the deal even though the move didn't.
			m.sendWonFlags(ctx, token, et, id, fields)
		}
		if makesInv {
			// So does the invoice's, or the robot makes a second one when the record moves after all.
			flag, _ := invoiceFlag(et, stageID)
			if err := m.copy.CallAs(ctx, token, "crm.item.update", map[string]any{"entityTypeId": et, "id": id,
				"fields": map[string]any{flag: fields[flag]}, "useOriginalUfNames": "Y"}, nil); err != nil {
				logWarn(ctx, "crm: invoice flag not saved", err)
			}
		}
		m.logAction(ctx, action, et, id, LogData{Title: str(it["title"]), Changes: changes, Via: via, OK: falsePtr(), Error: err.Error(), Reason: strings.TrimSpace(o.reason)})
		return nil, bitrixErr(err)
	}
	if err := m.keepLogins(ctx, m.d.DB, et, id, logins); err != nil {
		return nil, err
	}
	reason := riskReason
	if feeChange {
		reason = strings.TrimSpace(o.reason)
	}
	m.logAction(ctx, action, et, id, LogData{Title: str(it["title"]), Changes: changes, Via: via, Reason: reason})
	if feeChange {
		// Everyone who opens the deal in Bitrix24 sees that the amount was set by hand, by whom and why.
		m.timelineComment(ctx, et, id, fmt.Sprintf("%s via dashboard: contract amount %s → %s. Reason: %s",
			a.Name, fmtValue(it["opportunity"]), fmtValue(input["OPPORTUNITY"]), reason), token)
	}
	if via == "webhook" && stageID != "" {
		m.timelineComment(ctx, et, id, viaDashboard(a.Name, changes), "")
	}
	m.Bump(et)
	if sendsEmails {
		m.queueEmails(ctx, et, emailView, stageID)
	}
	if out.Item == nil {
		out.Item = merged(it, fields)
	}
	if m.d.Config.QPay.Mode == "bank" {
		if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
			return m.queueBankFees(ctx, tx, et, stageID, fields, num(out.Item["contactId"]))
		}); err != nil {
			return nil, err
		}
	}
	if mockSend {
		if err := finance.IssueStageFee(ctx, m.d, a.AccountID, et, id, num(out.Item["contactId"])); err != nil {
			return nil, err
		}
	}
	return &writeResult{Item: out.Item, Changes: changes, Via: via}, nil
}

// viaDashboard is the timeline comment for a change made through the webhook: Bitrix24 can't show who made it.
func viaDashboard(name string, changes []Change) string {
	parts := make([]string, len(changes))
	for i, c := range changes {
		parts[i] = c.Label + " → " + fmtValue(c.After)
	}
	return name + " via dashboard: " + strings.Join(parts, "; ")
}

// mayWait: these fields can be saved here before Bitrix24 has them. Never fields aren't kept in our database, so they
// still wait for Bitrix24.
func mayWait(et int, input map[string]any) bool {
	for code := range input {
		if bitrix.Never(bitrixEntity(et), code) {
			return false
		}
	}
	return true
}

// itemToChange is the record a change starts from: our copy when the change is saved there first, else Bitrix24
// itself, once it has every earlier change.
func (m *Module) itemToChange(ctx context.Context, et int, id int64, first bool) (item, RecordRef, error) {
	if first {
		return m.pageItem(ctx, et, id)
	}
	if err := m.copy.Settle(ctx, et, id); err != nil {
		return nil, RecordRef{}, err
	}
	return m.loadItem(ctx, et, id)
}

func merged(it item, fields map[string]any) item {
	out := item{}
	for k, v := range it {
		out[k] = v
	}
	for k, v := range fields {
		out[k] = v
	}
	return out
}

func stageName(p *Portal, id string) any {
	if s := p.StageOf(id); s != nil && s.Name != "" {
		return s.Name
	}
	return id
}

func fmtValue(v any) string {
	switch x := v.(type) {
	case nil:
		return "-"
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = jsString(e)
		}
		return strings.Join(parts, ", ")
	}
	return jsString(v)
}

// addNote puts a note on the record's Bitrix24 timeline, in the person's name when they signed in with Bitrix24.
func (m *Module) addNote(ctx context.Context, et int, id int64, text string) (string, error) {
	if !m.d.Bitrix.WriteEnabled() {
		return "", errWritesOff
	}
	a, persona := actualFrom(ctx), personaFrom(ctx)
	first := m.copy.SavesFirst(ctx, et, id, false)
	it, ref, err := m.itemToChange(ctx, et, id, first)
	if err != nil {
		return "", err
	}
	if !CanRead(persona, ref) {
		return "", errCantOpen
	}
	clean := utf16Cut(strings.TrimFunc(text, isJSSpace), 4000)
	if clean == "" {
		return "", httpx.NewError(http.StatusBadRequest, "empty", "Write something first.")
	}
	if bitrix.HasPersonalNumber(clean) {
		return "", httpx.NewError(http.StatusBadRequest, "personal_number", "Тэмдэглэл Bitrix24 руу очдог тул регистр, паспорт, үнэмлэхний дугаарыг энд бичихгүй. Дугаарыг авч хаяад хадгална уу; дугаарыг «Гэрээний мэдээлэл» эсвэл «Элсэлтийн мэдээлэл» хэсэгт бичнэ.")
	}
	token, via := m.via(ctx, a)
	body := clean
	if token == "" {
		body = a.Name + " (dashboard): " + clean
	}
	d := LogData{Title: str(it["title"]), Changes: []Change{{Code: "NOTE", Label: "Тэмдэглэл", After: clean}}, Via: via}
	if first {
		saved, err := m.copy.Save(ctx, []Unsent{{EntityTypeID: et, ItemID: id, ContactID: num(it["contactId"]), Comment: body,
			AccountID: a.AccountID, Via: via, Action: "note", Log: d}}, func(tx pgx.Tx) error { return m.logTx(ctx, tx, "note", et, id, d) })
		if err != nil || saved {
			return via, err
		}
	}
	ok := m.timelineComment(ctx, et, id, body, token)
	if !ok {
		d.OK, d.Error = falsePtr(), "Bitrix24 did not accept the comment"
	}
	m.logAction(ctx, "note", et, id, d)
	if !ok {
		return "", httpx.NewError(http.StatusBadGateway, "note_failed", "Bitrix24 did not accept the note. Try again.")
	}
	return via, nil
}

// writeContact changes the student's own (contact) fields from a record they belong to.
func (m *Module) writeContact(ctx context.Context, portal *Portal, et int, id int64, input map[string]any) ([]Change, string, error) {
	if !m.d.Bitrix.WriteEnabled() {
		return nil, "", errWritesOff
	}
	a, persona := actualFrom(ctx), personaFrom(ctx)
	first := mayWait(3, input) && m.copy.SavesFirst(ctx, et, id, false)
	it, ref, err := m.itemToChange(ctx, et, id, first)
	if err != nil {
		return nil, "", err
	}
	if !CanEdit(persona, ref) {
		return nil, "", errCantEdit
	}
	contactID := num(it["contactId"])
	if contactID == 0 {
		return nil, "", httpx.NewError(http.StatusBadRequest, "no_contact", "This record has no student contact.")
	}
	defs := portal.Fields["3"]
	hidden := HiddenFor(portal, persona, 3)
	fields := map[string]any{}
	ways, numbers := map[string]string{}, map[string]string{}
	for _, k := range sortedKeys(input) {
		d := defs[k]
		if bitrix.Never(bitrix.EntityContact, k) && slices.Contains(SensitiveGroupsFor(persona), "identity") {
			numbers[k] = strings.TrimSpace(jsString(input[k])) // stays here (secret_writes.go)
			continue
		}
		if _, ok := contactWays[k]; ok {
			v := strings.TrimSpace(jsString(input[k]))
			if v == "" || len(v) > 200 || (k == "EMAIL" && !strings.Contains(v, "@")) || (k == "PHONE" && len(nonDigits.ReplaceAllString(v, "")) < 6) {
				return nil, "", httpx.NewError(http.StatusBadRequest, "bad_value", contactWays[k].label+": check what you typed.")
			}
			ways[k] = v
			continue
		}
		if slices.Contains(contactWritable, k) || (strings.HasPrefix(k, "UF_") && d != nil && (d.Readonly == nil || !*d.Readonly) && !hidden[k]) {
			fields[k] = input[k]
			continue
		}
		return nil, "", httpx.NewError(http.StatusBadRequest, "bad_fields", "This field can't be changed here: "+k)
	}
	var before map[string]any
	read := m.live().Call
	if first {
		read = m.copy.Call
	}
	if err := read(ctx, "crm.contact.get", map[string]any{"id": contactID}, &before); err != nil {
		return nil, "", bitrixErr(err)
	}
	token, via := m.via(ctx, a)
	changes := []Change{}
	for _, k := range sortedKeys(fields) {
		label := k
		if d := defs[k]; d != nil && d.Label != "" {
			label = d.Label
		}
		changes = append(changes, Change{Code: "CONTACT." + k, Label: label, Before: before[k], After: fields[k]})
	}
	for _, k := range sortedKeys(ways) {
		way := contactWays[k]
		old := ""
		if list := allValues(before[k]); len(list) > 0 {
			old = list[0]
		}
		putWays(fields, before, k, way.kind, way.same, ways[k])
		if _, changed := fields[k]; changed {
			changes = append(changes, Change{Code: "CONTACT." + k, Label: way.label, Before: nilIfBlank(old), After: ways[k]})
		}
	}
	if len(numbers) > 0 {
		var hiddenChanges []Change
		for _, k := range sortedKeys(numbers) {
			hiddenChanges = append(hiddenChanges, Change{Code: "CONTACT." + k, Label: k, Before: "•••", After: "•••"})
		}
		if err := m.saveWithNever(ctx, contactID, numbers, func(tx pgx.Tx) error {
			return m.logTx(ctx, tx, "update", et, id, LogData{Title: str(it["title"]), Changes: hiddenChanges, Via: via})
		}); err != nil {
			return nil, "", err
		}
	}
	if len(fields) == 0 {
		return changes, via, nil
	}
	if first {
		d := LogData{Title: str(it["title"]), Changes: changes, Via: via}
		saved, err := m.copy.Save(ctx, []Unsent{{EntityTypeID: 3, ItemID: contactID, ContactID: contactID, Fields: fields,
			AccountID: a.AccountID, Via: via, Action: "update", Log: d}}, func(tx pgx.Tx) error { return m.logTx(ctx, tx, "update", et, id, d) })
		if err != nil {
			return nil, "", err
		}
		if saved {
			m.Bump(et)
			return changes, via, nil
		}
	}
	if err := m.copy.CallAs(ctx, token, "crm.contact.update", map[string]any{"id": contactID, "fields": fields}, nil); err != nil {
		m.logAction(ctx, "update", et, id, LogData{Title: str(it["title"]), Changes: changes, Via: via, OK: falsePtr(), Error: err.Error()})
		return nil, "", bitrixErr(err)
	}
	m.logAction(ctx, "update", et, id, LogData{Title: str(it["title"]), Changes: changes, Via: via})
	m.Bump(et)
	return changes, via, nil
}

/* ───────────── routes ───────────── */

func etID(r *http.Request) (int, int64, error) {
	et, err1 := strconv.Atoi(chi.URLParam(r, "et"))
	id, err2 := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err1 != nil || err2 != nil || et <= 0 || id <= 0 {
		return 0, 0, httpx.BadRequest("et and id must be numbers")
	}
	return et, id, nil
}

type writeOut struct {
	OK      bool     `json:"ok"`
	Changes []Change `json:"changes"`
	Via     string   `json:"via"`
}

// PATCH /admin/v1/crm/record/{et}/{id}  {fields, reason?, force?}
func (m *Module) patchRecord(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	var in struct {
		Fields map[string]any `json:"fields"`
		Reason string         `json:"reason"`
		Force  bool           `json:"force"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	res, err := m.writeRecord(r.Context(), m.portalNow(r.Context(), false).Portal, et, id, in.Fields, "", writeOpts{reason: in.Reason, force: in.Force, saveFirst: true})
	if err != nil {
		return err
	}
	return httpx.OK(w, writeOut{OK: true, Changes: res.Changes, Via: res.Via})
}

// PATCH /admin/v1/crm/record/{et}/{id}/contact  {fields}
func (m *Module) patchContact(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	var in struct {
		Fields map[string]any `json:"fields"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	changes, via, err := m.writeContact(r.Context(), m.portalNow(r.Context(), false).Portal, et, id, in.Fields)
	if err != nil {
		return err
	}
	return httpx.OK(w, writeOut{OK: true, Changes: changes, Via: via})
}

// POST /admin/v1/crm/record/{et}/{id}/stage  {stageId, fromStageId?, fields?, reason?, force?}
func (m *Module) moveStage(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	var in struct {
		StageID     string         `json:"stageId"`
		FromStageID string         `json:"fromStageId"` // where the person saw the record
		Fields      map[string]any `json:"fields"`
		Reason      string         `json:"reason"`
		Force       bool           `json:"force"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	if in.StageID == "" {
		return httpx.NewError(http.StatusBadRequest, "bad_stage", "That stage is not in this pipeline.")
	}
	ctx := r.Context()
	portal := m.portalNow(ctx, false).Portal
	chosen := et == rules.KR.SPA["ET"] && in.StageID == rules.KR.Item["CHOSEN"]
	res, err := m.writeRecord(ctx, portal, et, id, in.Fields, in.StageID, writeOpts{reason: in.Reason, force: in.Force, fromStage: in.FromStageID, saveFirst: true})
	if err != nil {
		return err
	}
	// A Seoul student picked this school: their other offers become "Сонгоогүй".
	if chosen {
		m.afterChosen(ctx, portal, res.Item)
	}
	m.translationFollows(ctx, et, res.Item, in.StageID)
	return httpx.OK(w, writeOut{OK: true, Changes: res.Changes, Via: res.Via})
}

// POST /admin/v1/crm/record/{et}/{id}/note  {text}
func (m *Module) note(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	var in struct {
		Text string `json:"text"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	via, err := m.addNote(r.Context(), et, id, in.Text)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"ok": true, "via": via})
}

// decodeLoose reads a JSON body (max 1 MB); unknown keys are ignored, as the Worker did.
func decodeLoose(r *http.Request, dst any) error {
	if r.Body == nil || r.ContentLength == 0 {
		return nil
	}
	if err := jsonDecode(http.MaxBytesReader(nil, r.Body, 1<<20), dst); err != nil {
		return httpx.BadRequest("invalid JSON body")
	}
	return nil
}

func jsonDecode(r io.Reader, dst any) error {
	dec := json.NewDecoder(r)
	dec.UseNumber()
	return dec.Decode(dst)
}

func logWarn(ctx context.Context, msg string, err error) { slog.WarnContext(ctx, msg, "err", err) }

// isSeoulDeal: a deal in the Seoul (D2 → KR) pipeline, whose amount Bitrix24 works out.
func isSeoulDeal(et, category int) bool { return et == 2 && category == 9 }

// sameAmount compares two money values as Bitrix24 sends them ("1500000", "1500000.00", 1.5e6).
func sameAmount(a, b any) bool {
	x, errA := strconv.ParseFloat(strings.TrimSpace(jsString(a)), 64)
	y, errB := strconv.ParseFloat(strings.TrimSpace(jsString(b)), 64)
	if errA != nil || errB != nil {
		return jsString(a) == jsString(b)
	}
	return math.Abs(x-y) < 0.005
}

// withFee: the record with the contract's amount, which Bitrix24 works out from the fee's rows (727's e-mails depend on it).
func withFee(it item, fee *contractFee) item {
	if fee != nil {
		it["opportunity"] = fee.total()
	}
	return it
}
