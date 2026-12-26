package crm

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

/* ───────────── the fee ───────────── */

func (m *Module) krDeal(ctx context.Context, id int64) (item, RecordRef, error) {
	it, ref, err := m.ownItem(ctx, 2, id)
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
// pays; every consultant may on their own student. The deal is confirmed and keeps an unpaid mark, and the team's
// managers and that side's accountants hear of it (fee_state.go).
func (m *Module) deferFee(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	it, ref, err := m.feeDeal(ctx, id)
	if err != nil {
		return err
	}
	if !CanEdit(personaFrom(ctx), ref) {
		return errCantEdit
	}
	at := feeStages[ref.CategoryID]
	if str(it["stageId"]) != at.Fee {
		return httpx.NewError(http.StatusBadRequest, "bad_stage", "Only a deal waiting for the fee can go ahead unpaid.")
	}
	var in struct {
		Note  string `json:"note"`
		Due   string `json:"due"`
		Force bool   `json:"force"` // a manager goes past a check that refused; the note is the reason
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
	a := actualFrom(ctx)
	if err := setFee(ctx, m.d.DB, id, a.Name, map[string]any{"deferred": true, "note": note, "due": due, "amount": amount, "since": today()}); err != nil {
		return err
	}
	if _, err := m.writeRecord(ctx, m.portalNow(ctx, false).Portal, 2, id, nil, at.Won, writeOpts{allowUnpaid: true, saveFirst: true, force: in.Force, reason: note}); err != nil {
		// Still waiting for the fee where it was: no unpaid mark.
		if undo := setFee(context.WithoutCancel(ctx), m.d.DB, id, a.Name, map[string]any{"deferred": nil, "note": nil, "due": nil, "amount": nil, "since": nil}); undo != nil {
			logWarn(ctx, "crm: the unpaid mark not taken back", undo)
		}
		return err
	}
	text := a.Name + ": хураамж төлөгдөөгүй байхад үргэлжлүүлэв. " + note
	if due != nil {
		text += " (төлөх: " + in.Due + ")"
	}
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := m.tellUnpaid(ctx, tx, it, ref.CategoryID, "Хураамж төлөгдөөгүй байхад үргэлжлүүлсэн\n"+text); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "crm.fee.deferred", fmt.Sprintf("deal:%d", id), map[string]any{"note": note, "due": due, "amount": amount})
	}); err != nil {
		return err
	}
	m.timelineComment(ctx, 2, id, text, "")
	return httpx.OK(w, map[string]bool{"ok": true})
}

// paidEmailKey: the robots' "payment confirmed" e-mail of each programme (data/emails). The language programme has none.
var paidEmailKey = map[int]string{7: "deal-355-0", 9: "deal-415-0"}

// sendPaidEmail sends the "payment confirmed" e-mail for a deal that went ahead unpaid and is paid now. Our app sends
// it where it sends this student's e-mails (CRM_EMAILS); otherwise Bitrix24's business process does.
func (m *Module) sendPaidEmail(ctx context.Context, deal item) bool {
	id, key := num(deal["id"]), paidEmailKey[int(num(deal["categoryId"]))]
	if key == "" {
		return true
	}
	ours := m.d.Config.CRMEmails == "all" || (m.d.Config.CRMEmails == "test" && m.isTestStudent(ctx, deal))
	if ours && robotEmailByKey(key) != nil {
		err := m.d.Jobs.Enqueue(ctx, KindCRMEmail, emailJob{MoveID: uuid.NewString(), Key: key, ET: 2, DealID: id})
		if err == nil {
			return true
		}
		logWarn(ctx, "crm: payment e-mail not queued", err)
	}
	return int(num(deal["categoryId"])) == krCat() && m.startPaidEmail(ctx, id)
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
	it, ref, err := m.feeDeal(ctx, id)
	if err != nil {
		return err
	}
	if !CanRead(persona, ref) {
		return errCantOpen
	}
	if !CanConfirmFeeOn(persona, ref) {
		return errFeeConfirm
	}
	states, err := FeeStates(ctx, m.d.DB, []int64{id})
	if err != nil {
		return err
	}
	credit := states[id].Credit
	if m.d.Config.BitrixDemo && m.d.Config.QPay.Mode == "mock" || m.d.Config.QPay.Mode == "bank" {
		var linked bool
		// With a credit a paid invoice was the earlier contract's.
		if err := m.d.DB.QueryRow(ctx, `select exists(select 1 from app.qpay_invoices where mode=$2 and journey->>'Entity'='2' and journey->>'Deal'=$1
			and (paid_at is null or $3))`, strconv.FormatInt(id, 10), m.d.Config.QPay.Mode, credit == 0).Scan(&linked); err != nil {
			return err
		}
		if linked {
			return httpx.NewError(409, "invoice_exists", "Санхүү → Нэхэмжлэх хэсэгт орлогыг баталгаажуулна уу.")
		}
	}
	var in struct {
		goOn
		Date      string   `json:"date"`
		Amount    *float64 `json:"amount"`
		Method    string   `json:"method"`
		Reference string   `json:"reference"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	date := today()
	if in.Date != "" {
		if _, err := time.Parse(time.DateOnly, in.Date); err != nil { // the stage moves before the payment is saved
			return httpx.BadRequest("date must be a real day, like 2026-12-31")
		}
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
	at, korea := feeStages[ref.CategoryID], ref.CategoryID == krCat()
	// A changed contract: the rest was paid under the one before, or was more than the new one costs and goes back.
	total, _ := strconv.ParseFloat(jsString(it["opportunity"]), 64)
	refund := max(0, credit-total)
	if credit > 0 && in.Amount == nil {
		pay.amount = max(0, pay.amount-credit)
	}
	if refund > 0 && pay.amount > 0 {
		return httpx.BadRequest("this student gets money back: there is nothing to receive")
	}
	var fee map[string]any
	if korea {
		fee = map[string]any{rules.KR.FeeDate: date} // the other programmes' deals have no such field
	}
	var emailSent *bool
	switch {
	case str(it["stageId"]) == at.Fee:
		if _, err := m.writeRecord(ctx, portal, 2, id, fee, at.Won, in.ours()); err != nil {
			return err
		}
	case str(it["stageId"]) == at.Won && states[id].Deferred:
		// Accounting may not edit Seoul deals; confirming a payment is theirs to do, so the date goes in either way.
		if len(fee) == 0 {
			// nothing to write in Bitrix24: the note here says it is paid
		} else if CanEdit(persona, ref) {
			if _, err := m.writeRecord(ctx, portal, 2, id, fee, "", ours); err != nil {
				return err
			}
		} else {
			m.systemUpdate(ctx, portal, 2, it, fee, "Хураамж төлсөн өдөр")
		}
		sent := m.sendPaidEmail(ctx, merged(it, fee))
		emailSent = &sent
		if !sent {
			m.timelineComment(ctx, 2, id, a.Name+": хураамж төлөгдсөн ("+date+"). «Төлбөр баталгаажлаа» и-мэйл автоматаар явсангүй. Гараар илгээнэ үү.", "")
		}
	default:
		return httpx.NewError(http.StatusBadRequest, "bad_stage", "This deal is not waiting for a payment.")
	}
	if err := m.settleFee(ctx, id, date, a.Name, a.Email); err != nil {
		return err
	}
	// Seoul's money goes in the finance module's payments, which the cash report reads (none for a free fee). Mongolia's
	// accountants record theirs under Finance → Payments, as for every confirmed fee there.
	if korea && pay.amount+refund > 0 {
		if _, err := m.d.DB.Exec(ctx, `
		insert into app.fin_payments (branch, direction, kind, amount, currency, paid_on, method, reference, description, bitrix_deal_id, created_by)
		values ('kr', case when $9 then 'out' else 'in' end, case when $9 then 'refund' else 'fee' end, $1, $2, app.fin_open_day('kr', $3::date), $4, $5, $6, $7, nullif($8, '')::uuid)`,
			pay.amount+refund, pay.currency, date, pay.method, pay.reference, str(it["title"]), id, a.AccountID, refund > 0); err != nil {
			return httpx.NewError(http.StatusInternalServerError, "payment_not_recorded",
				"The fee is confirmed in Bitrix24, but the payment wasn't recorded. Add it under Finance → Payments.")
		}
	}
	after := "төлсөн " + date
	if refund > 0 {
		after = fmt.Sprintf("зөрүү буцаасан %s (%.0f)", date, refund)
	}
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
