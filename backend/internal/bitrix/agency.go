package bitrix

import (
	"slices"
	"strings"
	"time"
)

// The agency fee (зуучлалын төлбөр, the contracts' "суралцуулах гэрээний төлбөр"). When it is asked for follows the
// contracts: D2 Mongolia within 3 working days after the school accepts the student (61, 2.3), D4 within 3 working days
// after the visa code or invitation comes (55, 3.2). What each package costs is in app.agency_prices (Settings → Prices).

// AgencyPrices is what each fee type (list option) costs the student.
type AgencyPrices map[string]int64

// Fields of the agency fee.
const (
	AgencyTypeMN    = "UF_CRM_11_1792015589588" // 1046 Зуучлалын төлбөрийн төрөл
	AgencyPaidOnMN  = "UF_CRM_11_1792015603677" // 1046 Зуучлалын төлбөр төлсөн өдөр
	AgencyVisaMN    = "UF_CRM_11_1792017834774" // 1046 ⭐ Виз гарсан эсэх (2605 yes, 2607 no)
	AgencyTypeD4    = "UF_CRM_9_1787908663068"  // 1042 ⭐ Зуучлалын төлбөрийн төрөл
	AgencyNormalD4  = "UF_CRM_9_1789671498060"  // 1042 Зуучлалын төлбөрийн тэтгэлгийн төрөл: has the normal price
	AgencyPaidD4    = "UF_CRM_9_1790883872247"  // 1042 Зуучлалын төлбөр төлсөн эсэх (2147 yes, 2149 no)
	AgencyInviteD4  = "UF_CRM_9_1787829180581"  // 1042 Сургуулийн урилга (file): the code or invitation has come
	OptionNormalD4  = "1991"                    // Үндсэн, 1,650,000₮
	agencyStageMN   = "DT1046_31:PREPARATION"   // 2.3. ВИЗ ГАРСАН: ЗУУЧЛАЛЫН ТӨЛБӨР
	agencyStageD4   = "DT1042_21:PREPARATION"   // 2.3. ЗУУЧЛАЛЫН ХӨЛС
	agencyVisaPipMN = "DT1046_31:"
)

var (
	agencyAskedMN = []string{"DT1046_25:UC_1NFBPZ", "DT1046_25:UC_N5RWDO", "DT1046_25:UC_BKCXGD", "DT1046_25:UC_3V444Z",
		"DT1046_31:NEW", "DT1046_31:UC_N7DNTQ", agencyStageMN}
	agencyInvitedD4 = []string{"DT1042_21:NEW", "DT1042_21:UC_41LF8J", "DT1042_21:CLIENT"}
)

func hasValue(v any) bool {
	if list, ok := v.([]any); ok {
		return len(list) > 0
	}
	if m, ok := v.(map[string]any); ok {
		return len(m) > 0
	}
	s := feeStr(v)
	return s != "" && s != "0"
}

// AgencyAsked: the contract's moment to pay has come for this record. Migration 00107 has the same rule in SQL
// for when it starts.
func AgencyAsked(stage string, fields map[string]any) bool {
	if feeStr(first(fields[AgencyVisaMN])) == "2607" {
		return false // refused: nobody is asked for the fee any more
	}
	return slices.Contains(agencyAskedMN, stage) || stage == agencyStageD4 ||
		slices.Contains(agencyInvitedD4, stage) && hasValue(fields[AgencyInviteD4])
}

// AgencyPaid: the record says the fee is paid. A copy the robots made and its original may differ, so a caller looks at
// all of the student's records.
func AgencyPaid(fields map[string]any) bool {
	paid := feeStr(fields[AgencyPaidD4])
	return hasValue(fields[AgencyPaidOnMN]) || (paid != "" && paid != "2149")
}

// AgencyOption is the package staff chose, "" when they haven't.
func AgencyOption(stage string, fields map[string]any) string {
	if strings.HasPrefix(stage, "DT1046_") {
		return feeStr(first(fields[AgencyTypeMN]))
	}
	if o := feeStr(first(fields[AgencyTypeD4])); o != "" && o != "0" {
		return o
	}
	if feeStr(first(fields[AgencyNormalD4])) == OptionNormalD4 {
		return OptionNormalD4
	}
	return ""
}

func first(v any) any {
	if list, ok := v.([]any); ok {
		if len(list) == 0 {
			return nil
		}
		return list[0]
	}
	return v
}

// AgencyDue is the package and what the student owes on this record now. 0: not asked for yet, paid, free, or staff
// haven't chosen a package.
func AgencyDue(stage string, fields map[string]any, prices AgencyPrices) (string, int64) {
	if !AgencyAsked(stage, fields) || AgencyPaid(fields) {
		return "", 0
	}
	option := AgencyOption(stage, fields)
	return option, prices[option]
}

// AgencyMine are the records of one contract: a student who signs again later has the earlier contract's records too, and
// Bitrix24 doesn't always link a record to its deal. Those were made before this deal was.
func AgencyMine(items map[int64]map[string]any, deal int64, dealMade any) map[int64]map[string]any {
	from, dated := time.Parse(time.RFC3339, feeStr(dealMade))
	out := map[int64]map[string]any{}
	for id, it := range items {
		if parent := feeInt(it["parentId2"]); parent != 0 && deal != 0 && parent != deal {
			continue
		}
		if at, err := time.Parse(time.RFC3339, feeStr(it["createdTime"])); err == nil && dated == nil && at.Before(from) {
			continue
		}
		out[id] = it
	}
	return out
}

// AgencyLead picks the one record that carries a student's fee: they pay once, however many schools accepted them. The
// visa record comes before the school ones, then the oldest. 0: nothing is due.
func AgencyLead(items map[int64]map[string]any, prices AgencyPrices) int64 {
	var lead int64
	for id, it := range items {
		if AgencyPaid(it) {
			return 0
		}
		if _, amount := AgencyDue(feeStr(it["stageId"]), it, prices); amount == 0 {
			continue
		}
		visa := func(id int64) bool { return strings.HasPrefix(feeStr(items[id]["stageId"]), agencyVisaPipMN) }
		if lead == 0 || visa(id) && !visa(lead) || visa(id) == visa(lead) && id < lead {
			lead = id
		}
	}
	return lead
}

// OptionToBitrix24 and OptionFromBitrix24: the normal 1,650,000₮ is not in the fee list staff choose from; Bitrix24 keeps
// it in another field. The dashboard offers it in the one list (the owner's decision, 25 Dec 2026), and it is put where
// Bitrix24 has it on the way out, and back on the way in.
func OptionToBitrix24(et int, fields map[string]any) map[string]any {
	v, ok := fields[AgencyTypeD4]
	if et != SPALanguage || !ok {
		return fields
	}
	out := make(map[string]any, len(fields)+1)
	for k, x := range fields {
		out[k] = x
	}
	if feeStr(first(v)) == OptionNormalD4 {
		out[AgencyTypeD4], out[AgencyNormalD4] = "", 1991
	} else if _, set := fields[AgencyNormalD4]; !set {
		out[AgencyNormalD4] = ""
	}
	return out
}

func OptionFromBitrix24(et int, fields map[string]any) {
	if et == SPALanguage && !hasValue(fields[AgencyTypeD4]) && feeStr(first(fields[AgencyNormalD4])) == OptionNormalD4 {
		fields[AgencyTypeD4] = 1991
	}
}
