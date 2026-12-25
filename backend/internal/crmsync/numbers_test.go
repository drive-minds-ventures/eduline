package crmsync_test

import (
	"fmt"
	"strings"
	"testing"
)

const (
	dealAccount = "UF_CRM_1782113268" // deal: Данс
	regNumber   = "УБ99887766"
	accountText = "Хаан 5001234567"
)

// Nothing that identifies a person or their account reaches Bitrix24, by any way a change can take (row 98): the
// deal's bank account and the contact's numbers typed on the card, a note, an older change still in the queue, and a
// call that forgot the rule altogether.
func TestNumbersNeverReachBitrix(t *testing.T) {
	for _, mode := range []string{"", "all"} {
		t.Run("save first "+mode, func(t *testing.T) {
			s, w, item := openKept(t, mode, keyed)
			s.Exec(t, `delete from app.crm_unsent`)
			path := fmt.Sprintf("/admin/v1/crm/record/2/%d", s.id)
			if r := s.Do(t, "PATCH", path, s.tok, map[string]any{"fields": map[string]any{dealAccount: accountText}}); r.Code != 200 || strings.Contains(r.Body.String(), "5001234567") {
				t.Fatalf("account: %d %s", r.Code, r.Body)
			}
			card := s.Do(t, "GET", path, s.tok, nil)
			if !strings.Contains(card.Body.String(), accountText) {
				t.Fatalf("the card doesn't show the account: %s", card.Body)
			}
			r := s.Do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/2/%d/note", s.id), s.tok, map[string]any{"text": "Регистр: " + regNumber})
			if r.Code != 400 || !strings.Contains(r.Body.String(), "personal_number") {
				t.Fatalf("a note with a register number: %d %s", r.Code, r.Body)
			}
			// Queued by an older server.
			s.Exec(t, `insert into app.crm_unsent (entity_type_id, item_id, fields, comment, via, action, log)
				values (2, $1, $2, '', 'webhook', 'update', '{}'), (2, $1, '{}', $3, 'webhook', 'note', '{}')`,
				s.id, map[string]any{dealAccount: "Голомт 7770001112"}, "Паспорт E7654321, регистр "+regNumber)
			if err := s.sync.Settle(t.Context(), 2, s.id); err != nil {
				t.Fatal(err)
			}
			s.work(t)
			// Straight through the client.
			for _, c := range []struct {
				method string
				params map[string]any
			}{
				{"crm.contact.update", map[string]any{"id": 1, "fields": map[string]any{"UF_CRM_1779882720": regNumber, "UF_CRM_1779882735": "E7654321", "NAME": "Bat"}}},
				{"crm.contact.add", map[string]any{"fields": map[string]any{"UF_CRM_1779882735": "E7654321", "NAME": "Bat"}}},
				{"crm.item.update", map[string]any{"entityTypeId": 2, "id": s.id, "fields": map[string]any{"ufCrm_1782113268": accountText, "comments": "RD " + regNumber}}},
				{"crm.item.add", map[string]any{"entityTypeId": 1042, "fields": map[string]any{loginCode: loginText, "contactId": 1, "categoryId": 19}, "useOriginalUfNames": "Y"}},
			} {
				_ = s.Deps.Bitrix.Call(t.Context(), c.method, c.params, nil)
				_ = s.Deps.Bitrix.CallAs(t.Context(), "someone's token", c.method, c.params, nil)
			}
			_ = item
			for _, secret := range []string{regNumber, "99887766", "7654321", "5001234567", "7770001112", "Pa55"} {
				if w.has(secret) {
					t.Errorf("%q was sent to Bitrix24", secret)
				}
			}
			if !w.has("Bat") {
				t.Error("the rest of the change was not sent")
			}
		})
	}
}
