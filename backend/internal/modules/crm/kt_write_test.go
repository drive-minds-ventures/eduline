package crm_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/crmsync"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/kt"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// ktBitrix answers crm.item.list from a fixed set of items and keeps every crm.item.update.
type ktBitrix struct {
	mu      sync.Mutex
	items   map[int][]map[string]any // by entity type
	updates []map[string]any
}

func (b *ktBitrix) serve(w http.ResponseWriter, r *http.Request) {
	method := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/rest/1/secret/"), ".json")
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	b.mu.Lock()
	defer b.mu.Unlock()
	switch method {
	case "crm.item.list":
		et := int(body["entityTypeId"].(float64))
		filter, _ := body["filter"].(map[string]any)
		var out []map[string]any
		for _, it := range b.items[et] {
			if c, ok := filter["categoryId"]; ok && it["categoryId"] != c {
				continue
			}
			if c, ok := filter["contactId"]; ok && it["contactId"] != c {
				continue
			}
			out = append(out, it)
		}
		if out == nil {
			out = []map[string]any{}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"items": out}, "total": len(out)})
	case "crm.item.update":
		b.updates = append(b.updates, body)
		_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"item": map[string]any{"id": body["id"]}}})
	default:
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "ERR", "error_description": "unknown method " + method})
	}
}

func ktCRM(t *testing.T, write bool, b *ktBitrix) *crm.Module {
	srv := httptest.NewServer(http.HandlerFunc(b.serve))
	t.Cleanup(srv.Close)
	e := testutil.Open(t, func(c *config.Config) {
		c.BitrixWebhookURL = srv.URL + "/rest/1/secret/"
		c.BitrixPortalURL = "https://eduline.bitrix24.com"
		c.BitrixWriteEnable = write
	})
	return crm.New(e.Deps, crmsync.New(e.Deps), nil, nil, nil)
}

func TestKTWrites(t *testing.T) {
	ctx := context.Background()
	b := &ktBitrix{items: map[int][]map[string]any{
		1042: {
			// Contact 10: two travel items (the newest is written to) and a KT item.
			{"id": 3, "categoryId": float64(41), "contactId": float64(10), "stageId": "DT1042_41:NEW", "UF_CRM_9_1788082672": "2027-02-20T09:30:00+03:00"},
			{"id": 1, "categoryId": float64(41), "contactId": float64(10), "stageId": "DT1042_41:NEW"},
			{"id": 7, "categoryId": float64(47), "contactId": float64(10), "stageId": "DT1042_47:SUCCESS", "createdTime": "2026-08-01T10:00:00+03:00"},
			// Contact 12: the field is already ТИЙМ.
			{"id": 4, "categoryId": float64(41), "contactId": float64(12), "stageId": "DT1042_41:NEW", "UF_CRM_9_1790891565250": float64(2151)},
		},
		1046: {
			// Contact 11: a D2 Mongolia main item and its KT item (never the one written to).
			{"id": 9, "categoryId": float64(37), "contactId": float64(11), "stageId": "DT1046_37:NEW"},
			{"id": 8, "categoryId": float64(25), "contactId": float64(11), "stageId": "DT1046_25:NEW"},
		},
	}}

	off := ktCRM(t, false, b)
	if _, err := off.KTRequest(ctx, 10); err == nil {
		t.Fatal("wrote while Bitrix24 writes are off on this server")
	}

	m := ktCRM(t, true, b)
	if got, err := m.KTRequest(ctx, 10); err != nil || got != "d4" {
		t.Fatalf("D4 request = %q, %v", got, err)
	}
	if got, err := m.KTRequest(ctx, 11); err != nil || got != "d2mn" {
		t.Fatalf("D2 request = %q, %v", got, err)
	}
	if got, err := m.KTRequest(ctx, 12); err != nil || got != "d4" {
		t.Fatalf("already-yes request = %q, %v", got, err)
	}
	if _, err := m.KTRequest(ctx, 99); !errors.Is(err, kt.ErrNotInBitrix) {
		t.Fatalf("no item: %v", err)
	}
	fee := 25000.0
	if err := m.KTRecord(ctx, 1046, 9, kt.Record{Number: "+821012345678", Fee: &fee, FeeCurrency: "MNT", On: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)}); err != nil {
		t.Fatal(err)
	}
	if err := m.KTRecord(ctx, 2, 9, kt.Record{Number: "+821012345678"}); err == nil {
		t.Fatal("wrote to an item that isn't a KT item")
	}

	if len(b.updates) != 3 {
		t.Fatalf("updates = %v", b.updates)
	}
	want := []struct {
		et     float64
		id     float64
		fields map[string]any
	}{
		{1042, 3, map[string]any{"UF_CRM_9_1790891565250": float64(2151)}},
		{1046, 8, map[string]any{"UF_CRM_11_KR_NUM_WANT": "Y"}},
		{1046, 9, map[string]any{"UF_CRM_11_KR_NUMBER": "+821012345678", "UF_CRM_11_KR_CARRIER": "KT",
			"UF_CRM_11_KR_NUM_FEE": "25000|MNT", "UF_CRM_11_KR_NUM_DATE": "2026-12-10"}},
	}
	for i, w := range want {
		u := b.updates[i]
		got, _ := json.Marshal(u["fields"])
		exp, _ := json.Marshal(w.fields)
		if u["entityTypeId"] != w.et || u["id"] != w.id || string(got) != string(exp) || u["useOriginalUfNames"] != "Y" {
			t.Errorf("update %d = %v, want %v/%v %s", i, u, w.et, w.id, exp)
		}
	}

	at, err := m.KTFlight(ctx, 10)
	if err != nil || at == nil || !at.Equal(time.Date(2027, 2, 20, 6, 30, 0, 0, time.UTC)) {
		t.Fatalf("flight = %v, %v", at, err)
	}
	if at, err := m.KTFlight(ctx, 11); err != nil || at != nil {
		t.Fatalf("flight with no travel item = %v, %v", at, err)
	}
	items, err := m.KTItemsOf(ctx, 10)
	if err != nil || len(items) != 1 || items[0].ID != 7 || items[0].Stage != "paid" {
		t.Fatalf("items of contact 10 = %v, %v", items, err)
	}
}
