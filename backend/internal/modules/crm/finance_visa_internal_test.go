package crm

import (
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/finance"
)

func TestD4VisaCame(t *testing.T) {
	const moved = "2026-11-20T10:00:00+08:00"
	for name, c := range map[string]struct {
		it  item
		day string
	}{
		"the answer is yes, with its day":      {item{"stageId": "DT1042_21:PREPARATION", d4VisaAnswer: "2139", d4VisaDate: "2026-11-12"}, "2026-11-12"},
		"at the step for approved visas":       {item{"stageId": "DT1042_21:SUCCESS"}, "2026-11-20"},
		"already travelling":                   {item{"stageId": "DT1042_41:PREPARATION"}, "2026-11-20"},
		"refused":                              {item{"stageId": "DT1042_21:FAIL"}, ""},
		"refused, the step not moved":          {item{"stageId": "DT1042_21:UC_PPYECO", d4VisaAnswer: "2141"}, ""},
		"still waiting":                        {item{"stageId": "DT1042_21:UC_PPYECO"}, ""},
		"the contract was cancelled meanwhile": {item{"stageId": "DT1042_21:UC_8LXOR3", d4VisaAnswer: "2139"}, ""},
	} {
		c.it["movedTime"] = moved
		at, ok := d4VisaCame(c.it)
		if got := at.In(time.FixedZone("", 8*3600)).Format("2006-01-02"); ok != (c.day != "") || (ok && got != c.day) {
			t.Errorf("%s: %s %v, want %q", name, got, ok, c.day)
		}
	}
}

func TestMediationFee(t *testing.T) {
	prices := bitrix.AgencyPrices{"2585": 990000, "2587": 495000, "2589": 0, "1707": 850000, "1991": 1650000}
	for name, c := range map[string]struct {
		et     int
		it     item
		amount int64
		paid   bool
	}{
		"D2, due":                        {spD2MN, item{"stageId": "DT1046_31:PREPARATION", mnFeeType: "2585"}, 990000, false},
		"D2, paid":                       {spD2MN, item{"stageId": "DT1046_31:UC_1U747V", mnFeeType: "2587", mnFeePaidOn: "2026-11-12"}, 495000, true},
		"D2, free":                       {spD2MN, item{"stageId": "DT1046_31:PREPARATION", mnFeeType: "2589"}, 0, false},
		"D2, a school accepted":          {spD2MN, item{"stageId": "DT1046_25:UC_1NFBPZ", mnFeeType: "2585"}, 990000, false},
		"D2, before a school's answer":   {spD2MN, item{"stageId": "DT1046_25:NEW", mnFeeType: "2585"}, 0, false},
		"D4, the normal price":           {1042, item{"stageId": "DT1042_21:PREPARATION", bitrix.AgencyNormalD4: "1991"}, 1650000, false},
		"D4, due":                        {1042, item{"stageId": "DT1042_21:PREPARATION", d4FeeType: "1707", d4FeePaid: "2149"}, 850000, false},
		"D4, paid and then refused":      {1042, item{"stageId": "DT1042_21:FAIL", d4FeeType: "1707", d4FeePaid: "2147"}, 850000, true},
		"D4, refused before it was paid": {1042, item{"stageId": "DT1042_21:FAIL", d4FeeType: "1707"}, 0, false},
		"D4, the type isn't chosen yet":  {1042, item{"stageId": "DT1042_21:PREPARATION"}, 0, false},
	} {
		c.it["dealId"], c.it["movedTime"] = int64(7), "2026-11-20T10:00:00+08:00"
		f, ok := mediationFee(c.et, c.it, prices)
		if ok != (c.amount > 0) || (ok && (f.Amount != c.amount || (f.PaidAt != nil) != c.paid)) {
			t.Errorf("%s: %+v %v", name, f, ok)
		}
	}
}

func TestOneFeePerContract(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 11, d, 12, 0, 0, 0, time.UTC) }
	paidOn := day(12)
	paid := finance.MediationFee{ItemID: 1, AgreedAt: day(12), PaidAt: &paidOn}
	visa := finance.MediationFee{ItemID: 9, AgreedAt: day(20)}
	school := finance.MediationFee{ItemID: 5, AgreedAt: day(8)}
	if got := oneFee(visa, paid); got.ItemID != 1 {
		t.Errorf("the paid record counts: %+v", got)
	}
	if got := oneFee(school, visa); got.ItemID != 9 || !got.AgreedAt.Equal(day(8)) {
		t.Errorf("the newest record, from the first day: %+v", got)
	}
}
