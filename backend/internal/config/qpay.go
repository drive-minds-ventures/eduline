package config

import (
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strings"
)

type Transfer struct {
	Bank        string `json:"bank"`
	Beneficiary string `json:"beneficiary"`
	Account     string `json:"account"`
}

type QPay struct {
	Transfer, KRWTransfer                        *Transfer
	Mode, ClientID, Secret, Code, CallbackOrigin string
	MockAddr, MockListen                         string
}

func readQPay(env string) (QPay, error) {
	q := QPay{
		Mode:           get("QPAY_MODE", "off"),
		ClientID:       os.Getenv("QPAY_CLIENT_ID"),
		Secret:         os.Getenv("QPAY_CLIENT_SECRET"),
		Code:           os.Getenv("QPAY_INVOICE_CODE"),
		CallbackOrigin: os.Getenv("QPAY_CALLBACK_ORIGIN"),
	}
	if q.Mode == "live" {
		t := Transfer{strings.TrimSpace(os.Getenv("TRANSFER_BANK")), strings.TrimSpace(os.Getenv("TRANSFER_BENEFICIARY")), strings.TrimSpace(os.Getenv("TRANSFER_ACCOUNT"))}
		if t != (Transfer{}) {
			if t.Bank == "" || t.Beneficiary == "" || t.Account == "" {
				return q, fmt.Errorf("incomplete bank transfer destination")
			}
			q.Transfer = &t
		}
	}
	switch q.Mode {
	case "bank":
		if os.Getenv("BITRIX_WRITE_ENABLED") != "true" || (env == "prod" && os.Getenv("BITRIX_DEMO") == "1") {
			return q, fmt.Errorf("bank invoices require writable CRM")
		}
		for prefix, dst := range map[string]**Transfer{"PAYMENT_": &q.Transfer, "PAYMENT_KRW_": &q.KRWTransfer} {
			t := Transfer{strings.TrimSpace(os.Getenv(prefix + "BANK_NAME")), strings.TrimSpace(os.Getenv(prefix + "ACCOUNT_NAME")), strings.TrimSpace(os.Getenv(prefix + "ACCOUNT_NUMBER"))}
			if t.Bank == "" || t.Beneficiary == "" || t.Account == "" || t.Beneficiary == "PLACEHOLDER" {
				return q, fmt.Errorf("complete %s bank details required", prefix)
			}
			*dst = &t
		}
	case "off":
		return q, nil
	case "mock":
		if env != "dev" && env != "test" {
			return q, fmt.Errorf("mock QPay requires dev or test")
		}
		q.Transfer = &Transfer{"Туршилтын банк", "Eduline DEMO", "DEMO-ONLY"}
		q.MockAddr = get("QPAY_MOCK_ADDR", "127.0.0.1:55811")
		addr, err := netip.ParseAddrPort(q.MockAddr)
		if err != nil || !addr.Addr().Is4() || addr.Port() == 0 || !(addr.Addr().IsLoopback() || addr.Addr().IsPrivate()) {
			return q, fmt.Errorf("QPAY_MOCK_ADDR must be a private or loopback IPv4 address and port")
		}
		q.MockListen = q.MockAddr
		if os.Getenv("QPAY_MOCK_CONTAINER") == "1" {
			q.MockListen = "0.0.0.0:55811"
		}
	case "sandbox", "live":
		if env == "prod" && q.Mode != "live" || q.Mode == "live" && env != "prod" {
			return q, fmt.Errorf("live QPay requires prod and sandbox requires non-production")
		}
		u, err := url.Parse(q.CallbackOrigin)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" ||
			u.ForceQuery || u.RawQuery != "" || u.Fragment != "" || q.ClientID == "" || q.Secret == "" || q.Code == "" {
			return q, fmt.Errorf("QPay requires client credentials, invoice code and HTTPS callback origin without path")
		}
	default:
		return q, fmt.Errorf("invalid QPAY_MODE")
	}
	return q, nil
}
