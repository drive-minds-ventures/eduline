package accounts_test

import (
	"context"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/accounts"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// On the demo portal a new student is linked as on the real one: a contact and an open deal in their programme's
// pipeline are made, and linking again finds that same deal.
func TestLinkOnTheDemoPortal(t *testing.T) {
	e := testutil.Open(t, testutil.WithBitrixDemo())
	// The demo portal hands out the same ids each run, and the test database outlives a run: free earlier links.
	e.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where first_name = 'test' and last_name = 'link'`)
	id, _ := e.SeedStudent(t, "test", "link")
	e.SetStudentGroup(t, id, "higher")
	e.Exec(t, `update app.students set apply_from = 'mn' where account_id = $1`, id)
	m := accounts.New(e.Deps, nil, nil)
	first, err := m.LinkBitrix(context.Background(), id)
	if err != nil || first.ContactID == 0 || first.DealID == 0 {
		t.Fatalf("link: %+v, %v", first, err)
	}
	deal, err := bitrix.ReadDeal(context.Background(), e.Deps.Bitrix, first.DealID)
	if err != nil || deal["contactId"] != first.ContactID || deal["categoryId"] != int64(bitrix.PipelineDegreeMN) {
		t.Fatalf("the new deal: %+v, %v", deal, err)
	}
	again, err := m.LinkBitrix(context.Background(), id)
	if err != nil || again.DealID != first.DealID {
		t.Fatalf("linking again: want deal %d, got %+v, %v", first.DealID, again, err)
	}
}
