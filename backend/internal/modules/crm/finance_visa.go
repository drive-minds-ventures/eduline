package crm

// What finance reads from the visa records (D4: 1042, D2 Mongolia: 1046): when the visa came (the bonus), and the
// mediation fee. University lists cover D2's visa answers (uniBonus).

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/finance"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/agencyprice"
)

const (
	d4VisaDate   = "UF_CRM_9_1790885173167"  // Виз гарсан өдөр
	d4VisaAnswer = "UF_CRM_9_1790878470090"  // 2139 yes, 2141 no
	d4FeeType    = "UF_CRM_9_1787908663068"  // Зуучлалын төлбөрийн төрөл
	d4FeePaid    = "UF_CRM_9_1790883872247"  // 2147 yes, 2149 no
	mnFeeType    = "UF_CRM_11_1792015589588" // Зуучлалын төлбөрийн төрөл
	mnFeePaidOn  = "UF_CRM_11_1792015603677" // Зуучлалын төлбөр төлсөн өдөр
)

// visaRecords: the visa items (and, for D4, the pipelines after the visa) with the deal each belongs to.
func (m *Module) visaRecords(ctx context.Context, et int, cats []int, extra ...string) ([]item, error) {
	sel := append([]string{"id", "contactId", "parentId2", "categoryId", "stageId", "movedTime", "createdTime"}, extra...)
	items, err := m.listItems(ctx, et, map[string]any{"@categoryId": cats}, sel, map[string]string{"id": "ASC"}, uniMax)
	if err != nil {
		return nil, err
	}
	rows := make([]*Row, 0, len(items))
	for _, it := range items {
		rows = append(rows, &Row{EntityTypeID: et, ID: num(it["id"]), ContactID: nullable(num(it["contactId"])), ParentID2: nullable(num(it["parentId2"]))})
	}
	if err := m.attachDeals(ctx, rows); err != nil {
		return nil, err
	}
	for i := range items {
		items[i]["dealId"] = rows[i].DealID
	}
	return items, nil
}

// noonOn: a Bitrix24 date field as noon that day in Ulaanbaatar, so it lands on the same day in every report.
func noonOn(v any) (time.Time, bool) {
	s := str(v)
	if len(s) < 10 {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("2006-01-02", s[:10], finance.Zone("mn"))
	return t.Add(12 * time.Hour), err == nil
}

func movedAt(it item) time.Time {
	t, err := time.Parse(time.RFC3339, str(it["movedTime"]))
	if err != nil {
		return time.Time{}
	}
	return t
}

// d4VisaCame: when a D4 student's visa came, from one of their visa records.
func d4VisaCame(it item) (time.Time, bool) {
	stage := str(it["stageId"])
	if stage == "DT1042_21:FAIL" || stage == "DT1042_21:UC_8LXOR3" || jsString(first(it[d4VisaAnswer])) == "2141" {
		return time.Time{}, false
	}
	// The records for travelling (41) and for students already in Korea (43) are only made once the visa is there.
	if jsString(first(it[d4VisaAnswer])) != "2139" && stage != "DT1042_21:SUCCESS" && !strings.HasPrefix(stage, "DT1042_41:") && !strings.HasPrefix(stage, "DT1042_43:") {
		return time.Time{}, false
	}
	if at, ok := noonOn(it[d4VisaDate]); ok {
		return at, true
	}
	at := movedAt(it)
	return at, !at.IsZero()
}

// mediationFee reads one record's fee; false while it isn't agreed, or is free. It is agreed once the student is asked for
// it (bitrix.AgencyAsked): D2 Mongolia when a school accepts, D4 when the visa code comes.
func mediationFee(et int, it item, prices bitrix.AgencyPrices) (finance.MediationFee, bool) {
	stage := str(it["stageId"])
	fee := finance.MediationFee{DealID: num(it["dealId"]), ItemID: num(it["id"]), Team: "d2mn", Currency: "MNT",
		Amount: prices[bitrix.AgencyOption(stage, it)], AgreedAt: movedAt(it)}
	due := bitrix.AgencyAsked(stage, it) || slices.Contains([]string{"DT1046_31:UC_1U747V", "DT1046_31:SUCCESS",
		"DT1042_21:UC_DKSYXZ", "DT1042_21:UC_PPYECO", "DT1042_21:SUCCESS"}, stage)
	paid := bitrix.AgencyPaid(it)
	if et != spD2MN {
		fee.Team = "d4mn"
	}
	if paid {
		// D4 keeps a yes, not the day. Finance prefers the day of the payment it recorded itself.
		at, ok := noonOn(it[mnFeePaidOn])
		if !ok {
			at = movedAt(it)
		}
		fee.PaidAt = &at
		if at.Before(fee.AgreedAt) {
			fee.AgreedAt = at
		}
	}
	// A paid fee stays one when the visa is refused afterwards.
	return fee, (due || paid) && fee.Amount > 0 && fee.DealID != 0 && !fee.AgreedAt.IsZero()
}

// oneFee: a student pays once, however many schools accepted them. The paid record counts first, then the newest one
// (the visa record is made after the school ones); the fee is agreed on the first of their days.
func oneFee(a, b finance.MediationFee) finance.MediationFee {
	keep, other := a, b
	if (b.PaidAt != nil) != (a.PaidAt != nil) {
		if b.PaidAt != nil {
			keep, other = b, a
		}
	} else if b.ItemID > a.ItemID {
		keep, other = b, a
	}
	if other.AgreedAt.Before(keep.AgreedAt) {
		keep.AgreedAt = other.AgreedAt
	}
	return keep
}

// MediationFees lists Mongolia's mediation fees that are agreed, one per contract, paid or not.
func (m *Module) MediationFees(ctx context.Context) ([]finance.MediationFee, error) {
	out := []finance.MediationFee{}
	at := map[int64]int{}
	prices := map[int64]bitrix.AgencyPrices{}
	for _, src := range []struct {
		et     int
		cats   []int
		fields []string
	}{{spD2MN, []int{25, 31}, []string{mnFeeType, mnFeePaidOn, bitrix.AgencyVisaMN}},
		{1042, []int{21}, []string{d4FeeType, d4FeePaid, bitrix.AgencyNormalD4, bitrix.AgencyInviteD4}}} {
		items, err := m.visaRecords(ctx, src.et, src.cats, src.fields...)
		if err != nil {
			return nil, fmt.Errorf("mediation fees (%d): %w", src.et, err)
		}
		for _, it := range items {
			deal := num(it["dealId"])
			if deal == 0 || bitrix.AgencyOption(str(it["stageId"]), it) == "" {
				continue
			}
			if prices[deal] == nil {
				if prices[deal], err = agencyprice.For(ctx, m.d.DB, deal); err != nil {
					return nil, fmt.Errorf("mediation fee prices: %w", err)
				}
			}
			f, ok := mediationFee(src.et, it, prices[deal])
			if !ok {
				continue
			}
			if i, seen := at[deal]; seen {
				out[i] = oneFee(out[i], f)
				continue
			}
			at[deal] = len(out)
			out = append(out, f)
		}
	}
	return out, nil
}

// d4Visas: deal → when the visa came, for the wanted deals.
func (m *Module) d4Visas(ctx context.Context, want map[int64]bool) (map[int64]time.Time, error) {
	items, err := m.visaRecords(ctx, 1042, []int{21, 41, 43}, d4VisaDate, d4VisaAnswer)
	if err != nil {
		return nil, err
	}
	out := map[int64]time.Time{}
	for _, it := range items {
		deal := num(it["dealId"])
		if at, ok := d4VisaCame(it); ok && want[deal] && (out[deal].IsZero() || at.Before(out[deal])) {
			out[deal] = at
		}
	}
	return out, nil
}
