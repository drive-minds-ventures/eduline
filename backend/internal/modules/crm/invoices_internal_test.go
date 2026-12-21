package crm

import (
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
)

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

// Robot 555's flag also skips its rows, contract and e-mail: the C3 invoice is ours only when those are ours too.
func TestAcademyInvoiceOnlyWithOurContractAndEmail(t *testing.T) {
	m := &Module{d: &deps.Deps{Config: config.Config{CRMInvoices: "all"}}}
	it := item{"stageId": "C3:NEW"}
	for _, c := range []struct {
		contract, emails, want bool
	}{{false, false, false}, {true, false, false}, {false, true, false}, {true, true, true}} {
		if got := m.makesInvoice(t.Context(), 2, it, item{}, "C3:UC_OQQN2T", c.contract, c.emails); got != c.want {
			t.Errorf("contract %v, e-mails %v: %v, want %v", c.contract, c.emails, got, c.want)
		}
	}
	if !m.makesInvoice(t.Context(), 2, item{"stageId": "C7:PREPAYMENT_INVOICE"}, item{}, "C7:EXECUTING", false, false) {
		t.Error("C7's invoice doesn't depend on the contract")
	}
}

func TestSafeLinkOnlyOurHosts(t *testing.T) {
	pub, portal := "https://api.eduline.mn", "https://eduline.bitrix24.mn"
	for link, want := range map[string]bool{
		"https://api.eduline.mn/v1/contract/file/x":     true,
		"https://eduline.bitrix24.mn/docs/x.pdf":        true,
		"https://x.bitrix24.mn@evil.com/a":              false,
		"https://eduline.bitrix24.mn.evil.com/a":        false,
		"https://a.bitrix24.evil.com/a":                 false,
		"javascript:alert(1)":                           false,
		"https://api.eduline.mn.evil.com/v1/contract/x": false,
	} {
		if got := safeLink(link, pub, portal) != ""; got != want {
			t.Errorf("%s: %v, want %v", link, got, want)
		}
	}
}
