package crm

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
)

func i32(v int32) *int32 { return &v }

// Every case of testdata/seoul_fees.json, which the dashboard's sheet is tested with too.
func TestKoreaFee(t *testing.T) {
	raw, err := os.ReadFile("testdata/seoul_fees.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Rules  seoulRules
		Prices []priceRule
		Cases  []struct {
			Name, Program, Discount string
			Schools, Others         []string
			Rules                   *seoulRules
			Want                    []*float64 // what each slot adds; null: no row
		}
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	for _, c := range file.Cases {
		deal := item{fProgram: c.Program, fDiscount: c.Discount}
		for i, s := range wonSlots {
			deal[s.school] = c.Schools[i]
			if i < len(c.Others) {
				deal[s.other] = c.Others[i]
			}
		}
		rules := file.Rules
		if c.Rules != nil {
			rules = *c.Rules
		}
		fee := feeFor(9, deal, file.Prices, rules)
		var got, want []string
		var total float64
		for _, r := range fee.Rows {
			got = append(got, fmt.Sprint(r.School, " ", r.amount()))
			total += r.amount()
		}
		for i, w := range c.Want {
			if w != nil {
				want = append(want, fmt.Sprint(c.Schools[i], " ", *w))
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", c.Name, got, want)
		}
		typ := feeTypeFree
		if c.Discount != "" {
			typ = feeTypeDiscount
		} else if total > 0 {
			typ = feeTypePaid
		}
		if fee.Currency != "KRW" || fee.Fields[fFeeTypeKR] != typ {
			t.Errorf("%s: %s %v", c.Name, fee.Currency, fee.Fields)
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
		fee := feeFor(7, item{fFeeTypeMN: typ}, rules, seoulRules{})
		if len(fee.Rows) != 1 || fee.Rows[0].amount() != want || fee.Rows[0].ProductID != 25 || fee.Currency != "MNT" {
			t.Fatalf("fee type %s: %+v", typ, fee)
		}
	}
	if fee := feeFor(7, item{}, rules, seoulRules{}); len(fee.Rows) != 0 {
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
		fee := feeFor(5, item{fFeeTypeD4: c.typ, fDiscount: c.discount}, rules, seoulRules{})
		if len(fee.Rows) != 1 || fee.Rows[0].amount() != c.want || fee.Rows[0].ProductID != 7 || fee.Currency != "MNT" || fee.Fields[fFeeAddedD4] != 1 {
			t.Fatalf("fee type %s, discount %q: %+v", c.typ, c.discount, fee)
		}
	}
}
