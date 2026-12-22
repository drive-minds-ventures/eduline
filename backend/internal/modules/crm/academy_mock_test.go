package crm

import "testing"

func TestAcademyMockTotal(t *testing.T) {
	for _, tc := range []struct {
		name     string
		amount   any
		currency string
		prepared *contractFee
		want     int64
	}{
		{"preserve CRM amount", 330000, "MNT", &contractFee{}, 330000},
		{"contract rows", 0, "MNT", &contractFee{Currency: "MNT", Rows: []feeRow{{Price: 250000}}}, 250000},
		{"missing", 0, "MNT", nil, 0},
		{"wrong currency", 89000, "KRW", nil, 0},
		{"fractional", "12.50", "MNT", nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fields := map[string]any{}
			err := new(Module).priceMockSend(t.Context(), item{"opportunity": tc.amount, "currencyId": tc.currency}, fields, "C3:UC_OQQN2T", tc.prepared)
			if tc.want == 0 {
				if err == nil || fields["UF_CRM_AUTO_INVOICE_RAN"] != nil {
					t.Fatal("invalid invoice marked generated")
				}
			} else if err != nil || fields["opportunity"] != tc.want || fields["currencyId"] != "MNT" {
				t.Fatalf("fields %v, err %v", fields, err)
			}
		})
	}
}
