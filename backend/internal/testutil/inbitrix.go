package testutil

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix/demo"
)

// InBitrix changes the demo portal as someone working in Bitrix24 itself would, past our client and its rules
// (bitrix/sensitive.go). result may be nil.
func (e *Env) InBitrix(t *testing.T, method string, params, result any) {
	t.Helper()
	b, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, demo.WebhookURL+method+".json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	res, err := e.Deps.Bitrix.Transport().RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var out struct {
		Result json.RawMessage `json:"result"`
		Error  string          `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || out.Error != "" {
		t.Fatalf("%s in Bitrix24: %v %s", method, err, out.Error)
	}
	if result != nil {
		if err := json.Unmarshal(out.Result, result); err != nil {
			t.Fatal(err)
		}
	}
	e.Deps.Bitrix.Invalidate("")
}
