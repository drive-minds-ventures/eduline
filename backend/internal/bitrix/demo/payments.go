package demo

import (
	"fmt"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
)

type Fee = bitrix.Fee

// Fees returns only Eduline charges. Universities use their own settlement paths.
func (p *Portal) Fees(deal, contact int64, prices bitrix.AgencyPrices, note bitrix.FeeNote) []Fee {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.fees(deal, contact, prices, note)
}

func (p *Portal) fees(deal, contact int64, prices bitrix.AgencyPrices, note bitrix.FeeNote) []Fee {
	d := p.table(2)[deal]
	et := 1046
	if d["stageId"] == "C5:WON" {
		et = 1042
	}
	items := map[int64]map[string]any{}
	for id, it := range p.table(et) {
		items[id] = it
	}
	return bitrix.JourneyFees(d, deal, contact, items, prices, note)
}

// AwaitingContract prevents confirming a receipt in place of accepting a Seoul contract.
func (p *Portal) AwaitingContract(deal int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.table(2)[deal]["stageId"] == "C9:EXECUTING"
}

// ApplyFee is a compare-and-set under the portal lock. Replayed jobs cannot run the won robots twice.
func (p *Portal) ApplyFee(f Fee, day string, prices bitrix.AgencyPrices, note bitrix.FeeNote) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	f.Class = ""
	if f.Category == 9 && p.table(2)[f.Deal]["stageId"] == "C9:EXECUTING" {
		return fmt.Errorf("contract pending")
	}
	it := p.table(f.Entity)[f.Item]
	if toInt(it["contactId"]) == f.Contact && jsStr(it["stageId"]) == f.Next && (f.Category != 9 || jsStrOrEmpty(it["UF_CRM_1789181770267"]) != "") &&
		(f.Entity == 2 || bitrix.AgencyPaid(it)) {
		return nil
	}
	for _, current := range p.fees(f.Deal, f.Contact, prices, note) {
		if !bitrix.SameFee(f, current) {
			continue
		}
		f = current
		fields := f.SettlementFields(day)
		_, err := p.dispatch("crm.item.update", map[string]any{"entityTypeId": f.Entity, "id": f.Item, "fields": fields})
		return err
	}
	return fmt.Errorf("demo payment no longer matches the student or stage")
}
