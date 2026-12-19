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
