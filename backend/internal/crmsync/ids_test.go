package crmsync_test

import (
	"fmt"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
)

// A record our app makes (CRM_OWN_IDS) has our number at once, from 90,000,000 up, even while Bitrix24 is down. Once
// Bitrix24 has made it, the two numbers are mapped: it stays under ours here, its changes reach Bitrix24 under
// Bitrix24's, what Bitrix24 sends back about it lands under ours, and the nightly compare doesn't take it for deleted.
func TestOwnNumbersForRecordsMadeHere(t *testing.T) {
	s := openSaver(t, "", func(c *config.Config) { c.CRMWonItems, c.CRMOwnIDs = "test", "test" })
	s.Exec(t, `truncate app.crm_ids`)
	made := struct {
		ID int64 `json:"id"`
	}{}
	s.json(t, "POST", "/admin/v1/crm/test/records", map[string]any{"categoryId": 7, "email": "own.numbers@example.com", "phone": "99112244"}, &made)
	t.Cleanup(func() { s.Exec(t, `delete from app.crm_test_records where item_id = $1`, made.ID) })
	var fill struct {
		Values map[string]any `json:"values"`
	}
	s.json(t, "POST", fmt.Sprintf("/admin/v1/crm/test/fill/2/%d", made.ID), map[string]any{"stageId": "C7:WON"}, &fill)
	fill.Values["UF_CRM_1785406192"], fill.Values["UF_CRM_1785639619"] = "3701", "3902"
	fill.Values["UF_CRM_1789722943"], fill.Values["UF_CRM_1795355741"] = "Computer science", "Duolingo 120"
	s.json(t, "PATCH", fmt.Sprintf("/admin/v1/crm/record/2/%d", made.ID), map[string]any{"fields": fill.Values}, nil)
	s.contractReady(t, made.ID)
	s.run(t)
	s.id = made.ID
	contact := get[int64](t, s.env, `select (fields->>'contactId')::bigint from app.crm_records where entity_type_id = 2 and id = $1`, s.id)
	ours := func() []int64 {
		rows, err := s.Pool.Query(t.Context(), `select id from app.crm_records where entity_type_id = 1046
			and (fields->>'contactId')::bigint = $1 order by id`, contact)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			out = append(out, id)
		}
		return out
	}

	other := pair{env: s.env}.staff(t, "admin", 99)
	s.bx.set("down")
	if w := s.Do(t, "POST", s.path()+"/stage", other, map[string]any{"stageId": "C7:WON"}); w.Code != 200 {
		t.Fatalf("move with Bitrix24 down: %d %s", w.Code, w.Body)
	}
	items := ours()
	if len(items) != 2 || items[0] < 90_000_000 {
		t.Fatalf("right after the move, the school items in our copy: %v; want 2 numbered from 90,000,000", items)
	}
	// The card opens under our number; Bitrix24 has no number for it yet.
	var card struct {
		ID       int64  `json:"id"`
		BitrixID *int64 `json:"bitrixId"`
	}
	s.json(t, "GET", fmt.Sprintf("/admin/v1/crm/record/1046/%d", items[0]), nil, &card)
	if card.ID != items[0] || card.BitrixID != nil {
		t.Fatalf("card before Bitrix24 made it: id %d, bitrixId %v", card.ID, card.BitrixID)
	}

	s.bx.set("")
	s.due(t)
	s.work(t)
	if n := s.waiting(t); n != 0 {
		t.Fatalf("%d changes still waiting", n)
	}
	mapped := map[int64]int64{}
	for _, own := range items {
		b := get[int64](t, s.env, `select coalesce(bitrix_id, 0) from app.crm_ids where own_id = $1`, own)
		if b == 0 || b >= 90_000_000 {
			t.Fatalf("our %d is mapped to %d", own, b)
		}
		mapped[own] = b
	}
	if got := ours(); fmt.Sprint(got) != fmt.Sprint(items) {
		t.Fatalf("after Bitrix24 made them, our copy has %v; want %v (no copy under Bitrix24's numbers)", got, items)
	}
	s.json(t, "GET", fmt.Sprintf("/admin/v1/crm/record/1046/%d", items[0]), nil, &card)
	if card.BitrixID == nil || *card.BitrixID != mapped[items[0]] {
		t.Fatalf("card's bitrixId %v, want %d", card.BitrixID, mapped[items[0]])
	}

	// A change made here goes to Bitrix24 under its number.
	path := fmt.Sprintf("/admin/v1/crm/record/1046/%d", items[0])
	if w := s.Do(t, "PATCH", path, s.tok, map[string]any{"fields": map[string]any{"UF_CRM_11_1786349816": "test own numbers note"}}); w.Code != 200 {
		t.Fatalf("rename: %d %s", w.Code, w.Body)
	}
	s.work(t)
	var live struct {
		Item map[string]any `json:"item"`
	}
	if err := s.Deps.Bitrix.Call(t.Context(), "crm.item.get", map[string]any{"entityTypeId": 1046, "id": mapped[items[0]], "useOriginalUfNames": "Y"}, &live); err != nil {
		t.Fatal(err)
	}
	if live.Item["UF_CRM_11_1786349816"] != "test own numbers note" {
		t.Fatalf("in Bitrix24: %v", live.Item["UF_CRM_11_1786349816"])
	}

	// A change made in Bitrix24 comes back under our number.
	s.call(t, "crm.item.update", map[string]any{"entityTypeId": 1046, "id": mapped[items[1]], "fields": map[string]any{"title": "test renamed in Bitrix24"}})
	s.webhook(t, "ONCRMDYNAMICITEMUPDATE", mapped[items[1]], 1046)
	if got := get[string](t, s.env, `select fields->>'title' from app.crm_records where entity_type_id = 1046 and id = $1`, items[1]); got != "test renamed in Bitrix24" {
		t.Fatalf("our copy of %d: %q", items[1], got)
	}
	if got := ours(); fmt.Sprint(got) != fmt.Sprint(items) {
		t.Fatalf("after Bitrix24's change, our copy has %v; want %v", got, items)
	}

	// The nightly compare keeps them.
	s.nightly(t)
	if got := ours(); fmt.Sprint(got) != fmt.Sprint(items) {
		t.Fatalf("after the nightly compare, our copy has %v; want %v", got, items)
	}
}

// A change to a record Bitrix24 never made (it refused to, and staff haven't answered yet) looks again less and less
// often, not every 5 seconds for days.
func TestChangeWaitingForItsRecordBacksOff(t *testing.T) {
	s := openSaver(t, "")
	wait := func(age string) int {
		t.Helper()
		s.Exec(t, `truncate app.crm_unsent, app.jobs`)
		s.Exec(t, `insert into app.crm_unsent (entity_type_id, item_id, fields, via, action, log, created_at)
			values (1046, 90999999, '{"title":"test"}', 'webhook', 'update', '{}', now() - $1::text::interval)`, age)
		s.Exec(t, `insert into app.jobs (kind, payload) values ('crm.sync.send', '{}')`)
		if _, err := s.Deps.Jobs.RunOnce(t.Context()); err != nil {
			t.Fatal(err)
		}
		return get[int](t, s.env, `select round(extract(epoch from next_try - now()))::int from app.crm_unsent where status = 'waiting'`)
	}
	if n := wait("1 second"); n < 3 || n > 5 {
		t.Fatalf("a new change looks again in %d s, want 5", n)
	}
	if n := wait("1 day"); n < 290 || n > 300 {
		t.Fatalf("a day-old change looks again in %d s, want 300", n)
	}
}
