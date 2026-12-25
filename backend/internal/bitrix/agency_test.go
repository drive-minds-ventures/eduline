package bitrix

import "testing"

var testPrices = AgencyPrices{"2585": 990000, "2589": 0, "1991": 1650000, "1709": 1150000}

func TestAgencyDue(t *testing.T) {
	file := map[string]any{"id": 1}
	for _, c := range []struct {
		name, stage string
		fields      map[string]any
		want        int64
	}{
		{"Mongolia, waiting for the school", "DT1046_25:UC_EP0QW9", map[string]any{AgencyTypeMN: 2585}, 0},
		{"Mongolia, the school said yes", "DT1046_25:UC_1NFBPZ", map[string]any{AgencyTypeMN: 2585}, 990000},
		{"Mongolia, the visa's papers", "DT1046_31:NEW", map[string]any{AgencyTypeMN: 2585}, 990000},
		{"Mongolia, a free package", "DT1046_25:UC_1NFBPZ", map[string]any{AgencyTypeMN: 2589}, 0},
		{"Mongolia, no package yet", "DT1046_25:UC_1NFBPZ", nil, 0},
		{"Mongolia, paid", "DT1046_31:NEW", map[string]any{AgencyTypeMN: 2585, AgencyPaidOnMN: "2026-12-01"}, 0},
		{"Mongolia, the visa was refused", "DT1046_31:PREPARATION", map[string]any{AgencyTypeMN: 2585, AgencyVisaMN: 2607}, 0},
		{"language, before the code", "DT1042_21:NEW", map[string]any{AgencyTypeD4: 1709}, 0},
		{"language, the invitation came", "DT1042_21:NEW", map[string]any{AgencyTypeD4: 1709, AgencyInviteD4: []any{file}}, 1150000},
		{"language, 2.3, the normal price", "DT1042_21:PREPARATION", map[string]any{AgencyTypeD4: 1991}, 1650000},
	} {
		if _, got := AgencyDue(c.stage, c.fields, testPrices); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

// The student pays once, however many schools accept them.
func TestAgencyLead(t *testing.T) {
	yes := func(stage string, more map[string]any) map[string]any {
		m := map[string]any{"stageId": stage, AgencyTypeMN: 2585}
		for k, v := range more {
			m[k] = v
		}
		return m
	}
	a, b, visa := yes("DT1046_25:UC_1NFBPZ", nil), yes("DT1046_25:UC_1NFBPZ", nil), yes("DT1046_31:NEW", nil)
	if got := AgencyLead(map[int64]map[string]any{7: a, 5: b}, testPrices); got != 5 {
		t.Errorf("two schools: got %d", got)
	}
	if got := AgencyLead(map[int64]map[string]any{7: a, 9: visa}, testPrices); got != 9 {
		t.Errorf("a school and the visa: got %d", got)
	}
	paid := yes("DT1046_25:UC_1NFBPZ", map[string]any{AgencyPaidOnMN: "2026-12-01"})
	if got := AgencyLead(map[int64]map[string]any{7: a, 9: paid}, testPrices); got != 0 {
		t.Errorf("paid on the other school: got %d", got)
	}
}

// Bitrix24 keeps the normal D4 price in another field than the packages.
func TestAgencyOptionInBitrix24(t *testing.T) {
	out := OptionToBitrix24(SPALanguage, map[string]any{AgencyTypeD4: "1991"})
	if out[AgencyTypeD4] != "" || out[AgencyNormalD4] != 1991 {
		t.Errorf("normal price: %v", out)
	}
	if out = OptionToBitrix24(SPALanguage, map[string]any{AgencyTypeD4: 1709}); out[AgencyTypeD4] != 1709 || out[AgencyNormalD4] != "" {
		t.Errorf("a package: %v", out)
	}
	in := map[string]any{AgencyTypeD4: "", AgencyNormalD4: float64(1991)}
	if OptionFromBitrix24(SPALanguage, in); in[AgencyTypeD4] != 1991 {
		t.Errorf("read back: %v", in)
	}
	in = map[string]any{AgencyTypeD4: 1709, AgencyNormalD4: 1991}
	if OptionFromBitrix24(SPALanguage, in); in[AgencyTypeD4] != 1709 {
		t.Errorf("a package stays: %v", in)
	}
}
