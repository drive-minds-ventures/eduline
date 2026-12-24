package journey

import "testing"

func TestPaymentStep(t *testing.T) {
	for stage, want := range map[string]string{"C3:UC_OQQN2T": "training", "C7:EXECUTING": "registration", "C5:PREPAYMENT_INVOICE": "registration", "C9:PREPAYMENT_INVOICE": "registration", "C7:WON": "", "C9:EXECUTING": "", "C3:NEW": ""} {
		if got := paymentStep(stage, map[string]any{"opportunity": "15000.00"}); got != want {
			t.Errorf("%s got %s", stage, got)
		}
		if paymentStep(stage, map[string]any{"opportunity": 0}) != "" {
			t.Error("free", stage)
		}
	}
	if paymentStep("C9:PREPAYMENT_INVOICE", map[string]any{"ufCrm_1789181770267": "2026-12-01"}) != "" {
		t.Error("already paid")
	}
}
