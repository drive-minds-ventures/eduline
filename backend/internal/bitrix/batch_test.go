package bitrix

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEncodeQuery(t *testing.T) {
	got, err := EncodeQuery(map[string]any{
		"entityTypeId": 1050,
		"filter":       map[string]any{"@contactId": []int{1, 2}, "%title": "Бат Эрдэнэ", "active": true},
		"select":       []string{"id", "title"},
		"order":        map[string]any{},
		"empty":        []string{},
		"none":         nil,
		"off":          false,
	})
	if err != nil {
		t.Fatal(err)
	}
	// The same string apps/admin/worker/bitrix/qs.ts makes (keys sorted here).
	want := "empty=&entityTypeId=1050&filter%5B%25title%5D=%D0%91%D0%B0%D1%82%20%D0%AD%D1%80%D0%B4%D1%8D%D0%BD%D1%8D" +
		"&filter%5B%40contactId%5D%5B0%5D=1&filter%5B%40contactId%5D%5B1%5D=2&filter%5Bactive%5D=Y&none=&off=N&order=" +
		"&select%5B0%5D=id&select%5B1%5D=title"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestBatchSplitsAt50AndKeepsErrors(t *testing.T) {
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		var body struct {
			Cmd map[string]string `json:"cmd"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body.Cmd) > 50 {
			t.Errorf("%d commands in one batch", len(body.Cmd))
		}
		res, errs, totals := map[string]any{}, map[string]any{}, map[string]int{}
		for k, c := range body.Cmd {
			if strings.HasPrefix(c, "bad") {
				errs[k] = map[string]string{"error": "ERROR_METHOD_NOT_FOUND", "error_description": "Method not found"}
				continue
			}
			res[k] = c
			totals[k] = 7
		}
		var resultError any = errs
		if len(errs) == 0 {
			resultError = []any{} // Bitrix24 sends [] for an empty map
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"result": res, "result_error": resultError, "result_total": totals}})
	}))
	defer srv.Close()
	c := New(Options{WebhookURL: srv.URL + "/rest/1/x/", RatePerSec: 1000})
	cmds := map[string]Cmd{"bad": {Method: "bad.method", Params: map[string]any{}}}
	for i := range 60 {
		cmds["k"+string(rune('A'+i%26))+string(rune('a'+i/26))] = Cmd{Method: "crm.item.list", Params: map[string]any{"entityTypeId": 2}}
	}
	r, err := c.Batch(t.Context(), cmds)
	if err != nil {
		t.Fatal(err)
	}
	if requests != 2 || len(r.Results) != 60 || r.Errors["bad"] != "Method not found" || r.Totals["kAa"] != 7 {
		t.Fatalf("requests %d, results %d, errors %v", requests, len(r.Results), r.Errors)
	}
	var cmd string
	_ = json.Unmarshal(r.Results["kAa"], &cmd)
	if cmd != "crm.item.list?entityTypeId=2" {
		t.Fatalf("cmd %q", cmd)
	}
}
