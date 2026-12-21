package crm

import "testing"

func TestNeedsInvoice(t *testing.T) {
	for _, c := range []struct {
		name  string
		et    int
		after item
		stage string
		want  bool
	}{
		{"C7 4.2", 2, item{}, "C7:EXECUTING", true},
		{"C7 4.2, robot already ran", 2, item{fInvoiceRan: "C7:EXECUTING"}, "C7:EXECUTING", false},
		{"C7 4.2, ran at another stage", 2, item{fInvoiceRan: "C3:UC_OQQN2T"}, "C7:EXECUTING", true},
		{"C3 academy", 2, item{}, "C3:UC_OQQN2T", true},
		{"C5 4.2 without the fee", 2, item{}, "C5:PREPAYMENT_INVOICE", false},
		{"C5 4.2 with the fee", 2, item{fFeeAddedD4: "1"}, "C5:PREPAYMENT_INVOICE", true},
		{"C9 has none", 2, item{}, "C9:PREPAYMENT_INVOICE", false},
		{"1042 mediation", 1042, item{}, "DT1042_21:PREPARATION", true},
		{"1042 mediation, made", 1042, item{fMediationInvoiceRan: "Y"}, "DT1042_21:PREPARATION", false},
	} {
		if got := needsInvoice(c.et, c.after, c.stage); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if s := invoiceSpec(1042, 5, item{"contactId": 9, "companyId": 3}); s[InvoiceRowsFrom] != nil || s["fields"].(map[string]any)["parentId2"] != nil {
		t.Errorf("robot 479's invoice is the contact's alone: %v", s)
	}
	if s := invoiceSpec(2, 5, item{"contactId": 9, "assignedById": 4, "currencyId": "MNT"}); s["fields"].(map[string]any)["parentId2"] != int64(5) || s[InvoiceRowsFrom] == nil {
		t.Errorf("a deal's invoice is linked to it and copies its rows: %v", s)
	}
}
