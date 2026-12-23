package finance

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
)

type bank struct {
	Name string `json:"name"`
	Link string `json:"link"`
}
type checkout struct {
	ID    string `json:"invoice_id"`
	QR    string `json:"qr_image"`
	Links []bank `json:"urls"`
}
type receipt struct {
	Invoice    string      `json:"object_id"`
	ObjectType string      `json:"object_type"`
	ID         json.Number `json:"payment_id"`
	Status     string      `json:"payment_status"`
	Currency   string      `json:"payment_currency"`
	Amount     json.Number `json:"payment_amount"`
	Date       string      `json:"payment_date"`
}
type checkResult struct {
	Count int       `json:"count"`
	Rows  []receipt `json:"rows"`
}

type merchant struct {
	config.QPay
	base   string
	client *http.Client
}

func provider(q config.QPay) merchant {
	base := "https://merchant-sandbox.qpay.mn/v2"
	if q.Mode == "live" {
		base = "https://merchant.qpay.mn/v2"
	}
	return merchant{q, base, &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

var errUnavailable = errors.New("QPay request failed")

func (m merchant) post(ctx context.Context, path, token string, body, out any) error {
	var data bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&data).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.base+path, &data)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if path == "/auth/token" {
		req.SetBasicAuth(m.ClientID, m.Secret)
	} else {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := m.client.Do(req)
	if err != nil {
		return errUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return errUnavailable
	}
	if err = json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(out); err != nil {
		return errUnavailable
	}
	return nil
}

func (m merchant) request(ctx context.Context, path string, body, out any) error {
	var auth struct {
		Token string `json:"access_token"`
	}
	if err := m.post(ctx, "/auth/token", "", nil, &auth); err != nil || auth.Token == "" {
		return errUnavailable
	}
	return m.post(ctx, path, auth.Token, body, out)
}

func (m merchant) create(ctx context.Context, id, key string, amount int64) (checkout, error) {
	if m.Mode == "mock" {
		return checkout{ID: "mock-" + id, Links: []bank{}}, nil
	}
	var out checkout
	number := strings.ReplaceAll(id, "-", "")
	err := m.request(ctx, "/invoice", map[string]any{
		"invoice_code": m.Code, "sender_invoice_no": number, "invoice_receiver_code": number,
		"invoice_description": "Eduline " + number, "amount": amount, "allow_partial": false, "allow_exceed": false,
		"callback_url": m.CallbackOrigin + "/webhooks/qpay/" + key,
	}, &out)
	if err != nil || out.ID == "" || out.QR == "" {
		return checkout{}, errUnavailable
	}
	if out.Links == nil {
		out.Links = []bank{}
	}
	out.Links = slices.DeleteFunc(out.Links, func(b bank) bool {
		u, err := url.Parse(b.Link)
		return err != nil || b.Name == "" || u.Hostname() == "" || u.User != nil ||
			slices.Contains([]string{"", "javascript", "data", "file", "intent", "http", "content", "blob", "vbscript"}, u.Scheme)
	})
	return out, nil
}

func (m merchant) check(ctx context.Context, id string) (checkResult, error) {
	out := checkResult{Count: -1} // Missing count cannot prove an unpaid invoice.
	err := m.request(ctx, "/payment/check", map[string]any{"object_type": "INVOICE", "object_id": id, "offset": map[string]int{"page_number": 1, "page_limit": 100}}, &out)
	for _, p := range out.Rows {
		if (p.Invoice != "" && p.Invoice != id) || (p.ObjectType != "" && p.ObjectType != "INVOICE") {
			return checkResult{}, errUnavailable
		}
	}
	return out, err
}
