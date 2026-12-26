package bitrix

import (
	"fmt"
	"strconv"
	"strings"
)

func feeStr(v any) string {
	if v == nil || v == false {
		return ""
	}
	if f, ok := v.(float64); ok {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}
func feeInt(v any) int64 { n, _ := strconv.ParseInt(feeStr(v), 10, 64); return n }

// Fee is an immutable snapshot of a fee in the CRM. No student input
// supplies the amount, recipient, source record or transition.
type Fee struct {
	Entity, Category           int
	Discount                   string
	Item, Deal, Contact        int64
	Stage, Next, Label, Option string
	Amount                     int64
	Class                      string
}

func feeAmount(v any) int64 {
	s, f, _ := strings.Cut(feeStr(v), ".")
	if strings.Trim(f, "0") != "" {
		return 0
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 1 || n > 999999999999 {
		return 0
	}
	return n
}

// SameFee: b is still what a was issued for. An agency fee's record moves through several stages, and is copied to the
// visa pipeline, while the student has it to pay. A Seoul deal that went on unpaid is at another stage too. The deal's
// discount is in the amount.
func SameFee(a, b Fee) bool {
	if a.Entity != 2 {
		a.Item, a.Stage, a.Next = b.Item, b.Stage, b.Next
	} else if a.Category == 9 {
		a.Stage = b.Stage
	}
	a.Discount = b.Discount
	return a == b
}

// FeeNote is what the deal's fee note (app.crm_extras, key "fee") says about the registration fee: the deal went on
// before it was paid, and what was paid under the contract this one replaces.
type FeeNote struct {
	Deferred bool    `json:"deferred"`
	Credit   float64 `json:"credit"`
}

func JourneyFees(d map[string]any, deal, contact int64, items map[int64]map[string]any, prices AgencyPrices, note FeeNote) []Fee {
	if contact <= 0 || deal <= 0 || feeInt(d["contactId"]) != contact {
		return nil
	}
	waits := map[string]string{"C5:WON": "C5:PREPAYMENT_INVOICE", "C7:WON": "C7:EXECUTING"}[feeStr(d["stageId"])]
	if note.Deferred && waits != "" {
		// Seoul's own case is below: its deals have a fee date.
		before := make(map[string]any, len(d))
		for k, v := range d {
			before[k] = v
		}
		before["stageId"] = waits
		note.Deferred = false
		return append(JourneyFees(before, deal, contact, nil, prices, note), JourneyFees(d, deal, contact, items, prices, note)...)
	}
	f := Fee{Entity: 2, Category: int(feeInt(d["categoryId"])), Item: deal, Deal: deal, Contact: contact, Stage: feeStr(d["stageId"]), Label: "Бүртгэлийн хураамж"}
	switch f.Stage {
	case "C3:UC_OQQN2T":
		if marker := feeStr(d["UF_CRM_AUTO_INVOICE_RAN"]); marker != "Y" && marker != f.Stage {
			return nil
		}
		f.Next = "C3:WON"
		f.Label = "Сургалтын төлбөр"
	case "C5:PREPAYMENT_INVOICE":
		f.Next = "C5:WON"
		f.Discount = feeStr(d["UF_CRM_1795152770637"])
		if f.Discount != "" {
			n, err := strconv.ParseFloat(f.Discount, 64)
			if err != nil || !(n >= 0 && n < 100) {
				return nil
			}
		}
		f.Option = feeStr(d["UF_CRM_1787840057199"])
	case "C7:EXECUTING":
		f.Next = "C7:WON"
		f.Option = feeStr(d["UF_CRM_1789377157591"])
		f.Discount = feeStr(d["UF_CRM_1795152770637"])
	case "C9:EXECUTING":
		if feeStr(d["UF_CRM_AUTO_INVOICE_RAN"]) != f.Stage {
			return nil
		}
		// Keep the invoice valid after the student confirms the contract.
		f.Stage = "C9:PREPAYMENT_INVOICE"
		fallthrough
	case "C9:PREPAYMENT_INVOICE", "C9:WON":
		f.Option = feeStr(d["UF_CRM_1795152318460"])
		if (f.Option != "2751" && f.Option != "2755") || (feeStr(d["UF_CRM_1789181770267"]) != "" && note.Credit == 0) { // with a credit the date is the earlier contract's
			return nil
		}
		f.Next = "C9:WON"
	case "C5:WON", "C7:WON":
		return agencyFees(f, AgencyMine(items, deal, d["createdTime"]), prices)
	default:
		return nil
	}
	currency := "MNT"
	if f.Category == 9 {
		currency = "KRW"
	}
	if feeStr(d["currencyId"]) != currency || feeInt(d["categoryId"]) != feeInt(strings.TrimPrefix(strings.Split(f.Stage, ":")[0], "C")) {
		return nil
	}
	f.Amount = feeAmount(d["opportunity"]) - int64(note.Credit)
	if f.Amount <= 0 {
		return nil
	}
	return []Fee{f}
}

func agencyFees(f Fee, items map[int64]map[string]any, prices AgencyPrices) []Fee {
	f.Label = "Зуучлалын төлбөр"
	f.Entity = 1046
	if f.Stage == "C5:WON" {
		f.Entity = 1042
	}
	mine := map[int64]map[string]any{}
	for id, it := range items {
		if feeInt(it["contactId"]) == f.Contact {
			mine[id] = it
		}
	}
	if f.Item = AgencyLead(mine, prices); f.Item == 0 {
		return nil
	}
	it := mine[f.Item]
	f.Stage = feeStr(it["stageId"])
	f.Option, f.Amount = AgencyDue(f.Stage, it, prices)
	// Only at the visa's own payment stage does paying move the record on.
	switch f.Stage {
	case agencyStageMN:
		f.Next = "DT1046_31:UC_1U747V"
	case agencyStageD4:
		f.Next = "DT1042_21:UC_DKSYXZ"
	default:
		f.Next = f.Stage
	}
	return []Fee{f}
}

func (f Fee) SettlementFields(day string) map[string]any {
	fields := map[string]any{"stageId": f.Next}
	if f.Stage == f.Next {
		delete(fields, "stageId")
	}
	if f.Category == 9 {
		fields["UF_CRM_1789181770267"] = day
	}
	switch f.Entity {
	case 1046:
		fields["UF_CRM_11_1792015603677"] = day
	case 1042:
		fields["UF_CRM_9_1790883872247"] = 2147
	}
	return fields
}
