package crm

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

// BankFees reads the same authoritative records as the dashboard. Resolve visa
// records by the same explicit parent or contact and pipeline as the card.
func (m *Module) BankFees(ctx context.Context, deal, contact int64) ([]bitrix.Fee, error) {
	d, _, err := m.ownItem(ctx, 2, deal)
	if err != nil {
		return nil, err
	}
	if num(d["contactId"]) != contact {
		return nil, nil
	}
	items := map[int64]map[string]any{}
	switch str(d["stageId"]) {
	case "C5:PREPAYMENT_INVOICE", "C7:EXECUTING", "C9:PREPAYMENT_INVOICE":
	case "C9:WON":
		ex, err := m.readExtras(ctx, 2, deal)
		if err != nil || !truthyJS(ex["fee"]["deferred"]) {
			return nil, err
		}
	case "C7:WON", "C5:WON":
		et, stage := 1046, "DT1046_31:PREPARATION"
		if str(d["stageId"]) == "C5:WON" {
			et, stage = 1042, "DT1042_21:PREPARATION"
		}
		sel := []string{"id", "contactId", "stageId", "UF_CRM_11_1792017834774", "UF_CRM_11_1792015603677", "UF_CRM_11_1792015589588"}
		if et == 1042 {
			sel = []string{"id", "contactId", "stageId", "UF_CRM_9_1790883872247", "UF_CRM_9_1787908663068", "UF_CRM_9_1789671498060"}
		}
		rows, err := m.contactItems(ctx, m.own(ctx, et), et, contact, deal, map[string]any{"stageId": stage}, sel, 100)
		if err != nil || len(rows) >= 100 {
			return nil, err
		}
		for _, it := range rows {
			linked, err := m.itemDealID(ctx, et, it)
			if err != nil {
				return nil, err
			}
			if linked == deal && num(it["id"]) > 0 {
				items[num(it["id"])] = it
			}
		}
	default:
		return nil, nil
	}
	return bitrix.JourneyFees(d, deal, contact, items), nil
}

// ApplyBankFee uses the original bookkeeper's current permissions and normal
// stage machinery (including school items). The ledger is already committed.
func (m *Module) ApplyBankFee(ctx context.Context, f bitrix.Fee, day, actor string) error {
	unlock, err := m.lockDeal(ctx, "crm-fee-paid", f.Deal)
	if err != nil {
		return err
	}
	defer unlock()
	p := auth.Principal{AccountID: actor, Kind: auth.KindStaff}
	if err = m.d.DB.QueryRow(ctx, `select role from app.staff_members where account_id=$1 and active`, actor).Scan(&p.StaffRole); err != nil {
		return err
	}
	ctx = auth.WithPrincipal(ctx, p)
	a, persona, err := LoadPersona(ctx, m.d.DB, (&http.Request{}).WithContext(ctx))
	if err != nil {
		return err
	}
	ctx = context.WithValue(ctx, ctxKey{}, who{actual: a, persona: persona})
	it, ref, err := m.ownItem(ctx, f.Entity, f.Item)
	if err != nil {
		return err
	}
	linked, err := m.itemDealID(ctx, f.Entity, it)
	if err != nil {
		return err
	}
	if num(it["contactId"]) != f.Contact || linked != f.Deal {
		return errors.New("invoice ownership changed")
	}
	fields := f.SettlementFields(day)
	delete(fields, "stageId")
	complete := func(row item) bool {
		if str(row["stageId"]) != f.Next {
			return false
		}
		for k, v := range fields {
			if str(row[k]) != str(v) && !(str(v) == day && strings.HasPrefix(str(row[k]), day+"T")) {
				return false
			}
		}
		return true
	}
	deferred := f.Entity == 2 && f.Category == 9 && f.Stage == "C9:WON" && f.Next == f.Stage
	if deferred && (!CanRead(persona, ref) || !CanConfirmFeeOn(persona, ref)) {
		return errFeeConfirm
	}
	if !complete(it) {
		due, err := m.BankFees(ctx, f.Deal, f.Contact)
		if err != nil {
			return err
		}
		if !slices.Contains(due, f) {
			return errors.New("bank receipt no longer matches CRM")
		}
		stage := f.Next
		if stage == f.Stage {
			stage = ""
		}
		portal := m.portalNow(ctx, false).Portal
		if deferred && !CanEdit(persona, ref) {
			// Match feePaid: accounting may confirm the date without general deal edit rights.
			if !m.d.Bitrix.WriteEnabled() {
				return errWritesOff
			}
			if !m.systemUpdate(ctx, portal, 2, it, map[string]any{rules.KR.FeeDate: day}, "Хураамж төлсөн өдөр") {
				return errors.New("deferred receipt update failed")
			}
		} else if _, err = m.writeRecord(ctx, portal, f.Entity, f.Item, fields, stage, writeOpts{}); err != nil {
			return err
		}
		it, _, err = m.ownItem(ctx, f.Entity, f.Item)
		if err != nil {
			return err
		}
		if !complete(it) {
			return errors.New("CRM payment transition not confirmed")
		}
	}
	if f.Category == 9 {
		ex, err := m.readExtras(ctx, 2, f.Deal)
		if err != nil {
			return err
		}
		if truthyJS(ex["fee"]["deferred"]) {
			next := stripMeta(ex["fee"])
			next["deferred"], next["paidAt"], next["paidBy"] = false, day, a.Name
			if err := m.putExtra(ctx, 2, f.Deal, "fee", next); err != nil {
				return err
			}
			if deferred && !m.sendPaidEmail(ctx, it) {
				m.timelineComment(ctx, 2, f.Deal, a.Name+": хураамж төлөгдсөн ("+day+"). «Төлбөр баталгаажлаа» и-мэйл автоматаар явсангүй. Гараар илгээнэ үү.", "")
			}
		}
	}
	return nil
}

func (m *Module) queueBankFees(ctx context.Context, tx pgx.Tx, et int, stage string, contact int64) error {
	if m.d.Config.QPay.Mode != "bank" || contact <= 0 {
		return nil
	}
	switch stage {
	case "C7:EXECUTING", "C5:PREPAYMENT_INVOICE", "C9:PREPAYMENT_INVOICE", "DT1046_31:PREPARATION", "DT1042_21:PREPARATION":
	default:
		return nil
	}
	var ids []string
	if err := tx.QueryRow(ctx, `select array(select s.account_id::text from app.students s join app.accounts a on a.id=s.account_id where s.bitrix_contact_id=$1 and a.deleted_at is null)`, contact).Scan(&ids); err != nil {
		return err
	}
	if len(ids) != 1 {
		return nil
	}
	return jobs.EnqueueTx(ctx, tx, jobs.KindBankFeeSync, ids[0])
}
