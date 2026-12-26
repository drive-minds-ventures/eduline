package crm

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/agencyprice"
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
	notes, err := FeeStates(ctx, m.d.DB, []int64{deal})
	if err != nil {
		return nil, err
	}
	note := bitrix.FeeNote{Deferred: notes[deal].Deferred, Credit: notes[deal].Credit}
	items := map[int64]map[string]any{}
	switch str(d["stageId"]) {
	case "C5:PREPAYMENT_INVOICE", "C7:EXECUTING", "C9:PREPAYMENT_INVOICE":
	case "C9:WON":
		if !note.Deferred {
			return nil, nil
		}
	case "C7:WON", "C5:WON":
		et := 1046
		if str(d["stageId"]) == "C5:WON" {
			et = 1042
		}
		sel := append([]string{"id", "contactId", "stageId", "createdTime"}, AgencyFields(et)...)
		rows, err := m.contactItems(ctx, m.own(ctx, et), et, contact, deal, nil, sel, 100)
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
	prices, err := agencyprice.For(ctx, m.d.DB, deal)
	if err != nil {
		return nil, err
	}
	return bitrix.JourneyFees(d, deal, contact, items, prices, note), nil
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
	it, _, err := m.ownItem(ctx, f.Entity, f.Item)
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
		// An agency fee may be paid at any of several stages: the record says so itself.
		if f.Entity == 2 && str(row["stageId"]) != f.Next {
			return false
		}
		for k, v := range fields {
			if str(row[k]) != str(v) && !(str(v) == day && strings.HasPrefix(str(row[k]), day+"T")) {
				return false
			}
		}
		return true
	}
	if !complete(it) {
		due, err := m.BankFees(ctx, f.Deal, f.Contact)
		if err != nil {
			return err
		}
		at := slices.IndexFunc(due, func(x bitrix.Fee) bool { return bitrix.SameFee(f, x) })
		if at < 0 {
			return errors.New("bank receipt no longer matches CRM")
		}
		f = due[at]
		fields = f.SettlementFields(day)
		delete(fields, "stageId")
		stage := f.Next
		if stage == f.Stage {
			stage = ""
		}
		portal := m.portalNow(ctx, false).Portal
		if ref := refOf(f.Entity, it); stage == "" && !CanEdit(persona, ref) && CanConfirmFeeOn(persona, ref) {
			// The fee is due while the record is with another team. Confirming it is accounting's to do, so the day goes in.
			if !m.systemUpdate(ctx, portal, f.Entity, it, fields, f.Label+": төлсөн") {
				return errors.New("payment not written to the record")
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
	if f.Entity == 2 {
		return m.settleFee(ctx, f.Deal, day, a.Name, a.Email)
	}
	return nil
}

// SettleFee ends the fee note's marks after a payment that didn't come through ApplyBankFee: the demo portal's.
func (m *Module) SettleFee(ctx context.Context, deal int64, day string) error {
	return m.settleFee(ctx, deal, day, "", "")
}

// whereBitrix24Has puts a value the dashboard shows in another field than Bitrix24 where Bitrix24 has it. The demo portal
// takes ours as it is.
func (m *Module) whereBitrix24Has(et int, fields map[string]any) map[string]any {
	if m.d.Config.BitrixDemo {
		return fields
	}
	return bitrix.OptionToBitrix24(et, fields)
}

func (m *Module) queueBankFees(ctx context.Context, tx pgx.Tx, et int, stage string, fields map[string]any, contact int64) error {
	if m.d.Config.QPay.Mode != "bank" || contact <= 0 {
		return nil
	}
	switch stage {
	case "C7:EXECUTING", "C5:PREPAYMENT_INVOICE", "C9:PREPAYMENT_INVOICE", "DT1046_25:UC_1NFBPZ", "DT1046_31:PREPARATION", "DT1042_21:PREPARATION":
	default:
		// Choosing the agency fee's package or adding the school's invitation makes it due without a move.
		if !slices.ContainsFunc([]string{bitrix.AgencyTypeMN, bitrix.AgencyTypeD4, bitrix.AgencyInviteD4}, func(k string) bool { _, ok := fields[k]; return ok }) {
			return nil
		}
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
