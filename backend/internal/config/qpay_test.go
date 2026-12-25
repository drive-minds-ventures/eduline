package config

import "testing"

func TestQPayModes(t *testing.T) {
	for _, key := range []string{"QPAY_CLIENT_ID", "QPAY_CLIENT_SECRET", "QPAY_INVOICE_CODE", "QPAY_CALLBACK_ORIGIN"} {
		t.Setenv(key, "")
	}
	for _, pair := range [][2]string{{"prod", "mock"}, {"prod", "sandbox"}, {"staging", "mock"}, {"prod", "live"}, {"dev", "unknown"}} {
		t.Setenv("QPAY_MODE", pair[1])
		if _, err := readQPay(pair[0]); err == nil {
			t.Errorf("accepted %v", pair)
		}
	}
	t.Setenv("QPAY_MODE", "mock")
	if _, err := readQPay("dev"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QPAY_CLIENT_ID", "client")
	t.Setenv("QPAY_CLIENT_SECRET", "secret")
	t.Setenv("QPAY_INVOICE_CODE", "invoice")
	t.Setenv("QPAY_MODE", "live")
	t.Setenv("QPAY_CALLBACK_ORIGIN", "http://example.test")
	if _, err := readQPay("prod"); err == nil {
		t.Fatal("allowed insecure callback")
	}
	t.Setenv("QPAY_CALLBACK_ORIGIN", "https://example.test")
	if _, err := readQPay("prod"); err != nil {
		t.Fatal(err)
	}
}

func TestBankBillingConfig(t *testing.T) {
	t.Setenv("QPAY_MODE", "bank")
	t.Setenv("BITRIX_DEMO", "0")
	t.Setenv("BITRIX_WRITE_ENABLED", "true")
	q, err := readQPay("prod")
	if err != nil || q.Mode != "bank" || q.MockListen != "" {
		t.Fatalf("bank configuration: %v", err)
	}
	t.Setenv("BITRIX_WRITE_ENABLED", "false")
	if _, err = readQPay("prod"); err == nil {
		t.Fatal("accepted read-only CRM")
	}
}
