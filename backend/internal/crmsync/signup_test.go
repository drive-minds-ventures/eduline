package crmsync_test

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix/demo"
	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/crmsync"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/accounts"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// asked counts the methods that reach Bitrix24.
type asked struct {
	mu      sync.Mutex
	portal  http.RoundTripper
	methods []string
}

func (a *asked) RoundTrip(r *http.Request) (*http.Response, error) {
	a.mu.Lock()
	a.methods = append(a.methods, strings.TrimSuffix(r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:], ".json"))
	a.mu.Unlock()
	return a.portal.RoundTrip(r)
}

func (a *asked) take() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := a.methods
	a.methods = nil
	return out
}

// Sign-up linking finds the student's contact and open deal in our copy. Bitrix24 is asked only for what the copy
// can't know (a contact with no deal outside the Customer Center) and to make what is new, which is then copied.
func TestSignUpLinkReadsTheCopy(t *testing.T) {
	e := testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMMirror, c.BitrixAppToken = true, "app-token" })
	e.Exec(t, `truncate app.crm_records, app.crm_stage_moves, app.crm_reference, app.crm_sync_state, app.crm_record_changes, app.jobs, app.crm_ids`)
	bx := &asked{portal: demo.New()}
	e.Deps.Bitrix = bitrix.New(bitrix.Options{WebhookURL: demo.WebhookURL, RatePerSec: 1000, WriteEnabled: true, Transport: bx})
	x := env{e, crmsync.New(e.Deps)}
	x.run(t)
	m := accounts.New(e.Deps, x.sync, nil)
	// The test database is shared and the demo portal's ids start again each run: unlink earlier runs' students.
	e.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where last_name in ('Copy', 'New') and first_name = 'test'`)

	// A copied contact with an open academy deal (pipeline 3).
	contact := get[int64](t, x, `select (d.fields->>'contactId')::bigint from app.crm_records d
		join app.crm_records c on c.entity_type_id = 3 and c.id = (d.fields->>'contactId')::bigint and c.fields->'PHONE'->0->>'VALUE' <> ''
		where d.entity_type_id = 2 and d.fields->>'categoryId' = '3' and d.fields->>'closed' = 'N' order by d.id desc limit 1`)
	deal := get[int64](t, x, `select max(id) from app.crm_records where entity_type_id = 2 and fields->>'categoryId' = '3'
		and fields->>'closed' = 'N' and (fields->>'contactId')::bigint = $1`, contact)
	phone := get[string](t, x, `select fields->'PHONE'->0->>'VALUE' from app.crm_records where entity_type_id = 3 and id = $1`, contact)

	id, _ := e.SeedStudent(t, "test", "Copy")
	e.Exec(t, `update app.accounts set phone = '+976' || right(regexp_replace($2, '\D', '', 'g'), 8) where id = $1`, id, phone)
	bx.take()
	res, err := m.LinkBitrix(t.Context(), id)
	if match := get[int64](t, x, `select coalesce(match_contact_id, 0) from app.students where account_id = $1`, id); err != nil || res.Status != "pending" || match != contact {
		t.Fatalf("got %+v, %v, match %d; want staff asked about contact %d", res, err, match, contact)
	}
	e.Exec(t, `update app.students set bitrix_contact_id = match_contact_id, match_contact_id = null where account_id = $1`, id) // they said yes
	res, err = m.LinkBitrix(t.Context(), id)
	if err != nil || res.Status != "matched" || res.ContactID != contact || res.DealID != deal {
		t.Fatalf("got %+v, %v; want contact %d with its open deal %d", res, err, contact, deal)
	}
	if live := bx.take(); len(live) != 0 {
		t.Fatalf("asked Bitrix24 %v; the copy knew", live)
	}

	// Nobody we copy: Bitrix24 is asked (contact, then open deal), then both are made there and read into the copy.
	id2, _ := e.SeedStudent(t, "test", "New")
	e.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id > (select max(id) from app.crm_records)`) // the next new ids
	e.Exec(t, `update app.accounts set phone = '+976' || (10000000 + floor(random() * 80000000))::bigint where id = $1`, id2)
	res, err = m.LinkBitrix(t.Context(), id2)
	if err != nil || res.Status != "created" || res.ContactID == 0 || res.DealID == 0 {
		t.Fatalf("got %+v, %v; want a new contact and deal", res, err)
	}
	live := strings.Join(bx.take(), " ")
	for _, want := range []string{"crm.duplicate.findbycomm", "crm.contact.add", "crm.item.add"} {
		if !strings.Contains(live, want) {
			t.Fatalf("Bitrix24 was asked %s; want %s among them", live, want)
		}
	}
	var out any
	if err := x.sync.Call(t.Context(), "crm.item.get", map[string]any{"entityTypeId": 2, "id": res.DealID, "useOriginalUfNames": "Y"}, &out); err != nil {
		t.Fatal(err)
	}
	if n := get[int](t, x, `select count(*) from app.crm_records where (entity_type_id, id) in ((2, $1), (3, $2))`, res.DealID, res.ContactID); n != 2 {
		t.Fatalf("%d of the new deal and contact are in our copy", n)
	}
}
