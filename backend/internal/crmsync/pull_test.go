package crmsync_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// A change made in Bitrix24 itself shows on the card after "Refresh from Bitrix24", without waiting for the next check.
func TestPullReadsTheStudentNow(t *testing.T) {
	s := openSaver(t, "")
	s.Exec(t, `update app.crm_records set synced_at = now() - interval '1 minute'`) // the import a minute ago
	type card struct {
		Title    string     `json:"title"`
		SyncedAt *time.Time `json:"syncedAt"`
	}
	read := func(method, path string) card {
		t.Helper()
		w := s.Do(t, method, path, s.tok, nil)
		if w.Code != 200 {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		var c card
		if err := json.Unmarshal(w.Body.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	before := read("GET", s.path())
	if before.SyncedAt == nil || time.Since(*before.SyncedAt) < 50*time.Second {
		t.Fatalf("syncedAt before: %v", before.SyncedAt)
	}
	if err := s.Deps.Bitrix.Call(context.Background(), "crm.item.update", map[string]any{"entityTypeId": 2, "id": s.id,
		"fields": map[string]any{"title": "changed in Bitrix24"}}, nil); err != nil {
		t.Fatal(err)
	}
	if c := read("GET", s.path()); c.Title == "changed in Bitrix24" {
		t.Fatal("the copy changed before anyone pulled: the test proves nothing")
	}
	after := read("POST", s.path()+"/pull")
	if after.Title != "changed in Bitrix24" || after.SyncedAt == nil || time.Since(*after.SyncedAt) > 10*time.Second {
		t.Fatalf("after pull: %+v", after)
	}
	if c := read("GET", s.path()); c.Title != "changed in Bitrix24" {
		t.Fatalf("the card after pull: %q", c.Title)
	}
	// A second click within seconds reads nothing again.
	if again := read("POST", s.path()+"/pull"); !again.SyncedAt.Equal(*after.SyncedAt) {
		t.Fatalf("a second pull at once read Bitrix24 again: %v then %v", after.SyncedAt, again.SyncedAt)
	}
}

// The chat asks our copy who owns a deal; one the copy doesn't hold is left to Bitrix24.
func TestCopiedDeal(t *testing.T) {
	s := openSaver(t, "")
	ctx := context.Background()
	got, ok := s.sync.CopiedDeal(ctx, s.id)
	if !ok || toID(got["id"]) != s.id || got["assignedById"] == nil || got["contactId"] == nil {
		t.Fatalf("copied deal %d: %v %v", s.id, ok, got)
	}
	if _, ok := s.sync.CopiedDeal(ctx, 987654321); ok {
		t.Fatal("a deal the copy doesn't hold must be asked of Bitrix24")
	}
	s.Exec(t, `update app.crm_records set deleted_at = now() where entity_type_id = 2 and id = $1`, s.id)
	if _, ok := s.sync.CopiedDeal(ctx, s.id); ok {
		t.Fatal("a deleted deal was answered from the copy")
	}
}

func toID(v any) int64 {
	f, _ := v.(float64)
	return int64(f)
}
