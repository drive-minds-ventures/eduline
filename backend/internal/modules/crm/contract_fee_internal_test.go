package crm

import "testing"

func i32(v int32) *int32 { return &v }

// Robot 413's prices as rows of app.contract_prices: Hanyang (149 in slot 1's list, 269 in slot 2's) is free for a
// bachelor and 300k for a master; Jangan (209/1227) 100k; Kyung Hee-like 153/227 300k for any program; 205 free.
var krRules = []priceRule{
	{ID: 1, Program: "717", SchoolIDs: []int32{149, 269, 327, 385, 443}, ProductID: 973, Price: 0},
	{ID: 2, Program: "719", SchoolIDs: []int32{149, 269, 327, 385, 443}, ProductID: 981, Price: 300000},
	{ID: 3, Program: "717", SchoolIDs: []int32{209, 1227, 1229, 1231, 1233}, ProductID: 977, Price: 100000},
	{ID: 4, Program: "*", SchoolIDs: []int32{153, 227, 285, 343, 401}, ProductID: 981, Price: 300000},
	{ID: 5, Program: "*", SchoolIDs: []int32{205, 511, 513, 515, 517}, ProductID: 973, Price: 0},
}

func TestKoreaFee(t *testing.T) {
	cases := []struct {
		name    string
		deal    item
		amounts []float64
		feeType int
	}{
		{"one paid school", item{fProgram: "719", "UF_CRM_1785406192": "149"}, []float64{300000}, feeTypePaid},
		{"free for a bachelor", item{fProgram: "717", "UF_CRM_1785406192": "149"}, []float64{0}, feeTypeFree},
		// The first paid school in full, later paid ones half; a free one between them changes nothing.
		{"second paid school at half", item{fProgram: "717", "UF_CRM_1785406192": "153", "UF_CRM_1785639619": "511", "UF_CRM_1785639651": "1229"},
			[]float64{300000, 0, 50000}, feeTypePaid},
		{"100k first, then 300k at half", item{fProgram: "717", "UF_CRM_1785406192": "209", "UF_CRM_1785639619": "227"},
			[]float64{100000, 150000}, feeTypePaid},
		{"discount on every row", item{fProgram: "717", "UF_CRM_1785406192": "153", "UF_CRM_1785639619": "1227", fDiscount: "50"},
			[]float64{150000, 25000}, feeTypeDiscount},
		{"slot 2 none is skipped", item{fProgram: "719", "UF_CRM_1785406192": "149", "UF_CRM_1785639619": "987"}, []float64{300000}, feeTypePaid},
		{"no price for the program", item{fProgram: "723", "UF_CRM_1785406192": "149"}, nil, feeTypeFree},
	}
	for _, c := range cases {
		fee := feeFor(9, c.deal, krRules)
		var got []float64
		for _, r := range fee.Rows {
			got = append(got, r.amount())
		}
		if len(got) != len(c.amounts) {
			t.Fatalf("%s: rows %v, want %v", c.name, got, c.amounts)
		}
		for i := range got {
			if got[i] != c.amounts[i] {
				t.Fatalf("%s: rows %v, want %v", c.name, got, c.amounts)
			}
		}
		if unpriced := len(fee.Unpriced) > 0; unpriced != (c.name == "no price for the program") {
			t.Fatalf("%s: unpriced %v", c.name, fee.Unpriced)
		}
		if fee.Currency != "KRW" || fee.Fields[fFeeTypeKR] != c.feeType {
			t.Fatalf("%s: %s %v", c.name, fee.Currency, fee.Fields)
		}
	}
}

func TestMongoliaFee(t *testing.T) {
	rules := []priceRule{
		{ID: 1, FeeType: i32(1837), ProductID: 25, Price: 770000, Discount: 100},
		{ID: 2, FeeType: i32(1839), ProductID: 25, Price: 770000, Discount: 50},
		{ID: 3, FeeType: i32(2875), ProductID: 25, Price: 330000},
	}
	for typ, want := range map[string]float64{"1837": 0, "1839": 385000, "2875": 330000} {
		fee := feeFor(7, item{fFeeTypeMN: typ}, rules)
		if len(fee.Rows) != 1 || fee.Rows[0].amount() != want || fee.Rows[0].ProductID != 25 || fee.Currency != "MNT" {
			t.Fatalf("fee type %s: %+v", typ, fee)
		}
	}
	if fee := feeFor(7, item{fFeeTypeMN: "9999"}, rules); len(fee.Rows) != 0 || len(fee.Unpriced) != 1 {
		t.Fatalf("a fee type without a price: %+v", fee)
	}
	if fee := feeFor(7, item{}, rules); len(fee.Rows) != 0 {
		t.Fatalf("no fee type: %+v", fee)
	}
}

// Robot 261 (C5, ХЭЛНИЙ БЭЛТГЭЛ): 330,000₮ less the deal's discount for "Үндсэн", 0 for the two free types, and the
// "fee added" flag robot 263 checks at 4.2.
func TestLanguageCourseFee(t *testing.T) {
	rules := []priceRule{
		{ID: 1, FeeType: i32(1683), ProductID: 7, Price: 330000},
		{ID: 2, FeeType: i32(1685), ProductID: 7, Price: 0},
		{ID: 3, FeeType: i32(1687), ProductID: 7, Price: 0},
	}
	for _, c := range []struct {
		typ, discount string
		want          float64
	}{{"1683", "", 330000}, {"1683", "10", 297000}, {"1685", "10", 0}, {"1687", "", 0}} {
		fee := feeFor(5, item{fFeeTypeD4: c.typ, fDiscount: c.discount}, rules)
		if len(fee.Rows) != 1 || fee.Rows[0].amount() != c.want || fee.Rows[0].ProductID != 7 || fee.Currency != "MNT" || fee.Fields[fFeeAddedD4] != 1 {
			t.Fatalf("fee type %s, discount %q: %+v", c.typ, c.discount, fee)
		}
	}
}
