package accounts_test

import (
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/accounts"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// linkPortal is a Bitrix24 portal for the link: contacts found by exact phone or e-mail (as staff typed them),
// deals listed by contact, and new contacts and deals.
type linkPortal struct {
	mu       sync.Mutex
	seq      int64
	phones   map[string]int64 // value as typed in Bitrix24 → contact id
	emails   map[string]int64
	deals    map[int64]int64 // contact id → its open deal
	contacts int             // contacts added
}

func newLinkPortal(t *testing.T) (*linkPortal, string) {
	p := &linkPortal{seq: 700_000_000 + rand.Int64N(1_000_000)*100, // the test database is shared and never cleaned
		phones: map[string]int64{}, emails: map[string]int64{}, deals: map[int64]int64{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/rest/1/secret/"), ".json")
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		p.mu.Lock()
		defer p.mu.Unlock()
		var out any = []any{}
		switch method {
		case "crm.duplicate.findbycomm":
			book := p.emails
			if in["type"] == "PHONE" {
				book = p.phones
			}
			var ids []int64
			for _, v := range in["values"].([]any) {
				if id, ok := book[v.(string)]; ok {
					ids = append(ids, id)
				}
			}
			if len(ids) > 0 {
				out = map[string]any{"CONTACT": ids}
			}
		case "crm.contact.add":
			p.seq++
			p.contacts++
			out = p.seq
		case "crm.deal.list":
			contact, _ := strconv.ParseInt(jsonStr(in["filter"].(map[string]any)["CONTACT_ID"]), 10, 64)
			if id, ok := p.deals[contact]; ok {
				out = []map[string]string{{"ID": strconv.FormatInt(id, 10)}}
			}
		case "crm.deal.add":
			p.seq++
			contact, _ := strconv.ParseInt(jsonStr(in["fields"].(map[string]any)["CONTACT_ID"]), 10, 64)
			p.deals[contact] = p.seq
			out = p.seq
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": out})
	}))
	t.Cleanup(srv.Close)
	return p, srv.URL + "/rest/1/secret/"
}

func (p *linkPortal) contact(phone, email string, deal int64) int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.seq++
	if phone != "" {
		p.phones[phone] = p.seq
	}
	if email != "" {
		p.emails[email] = p.seq
	}
	if deal != 0 {
		p.deals[p.seq] = deal
	}
	return p.seq
}

func jsonStr(v any) string {
	if f, ok := v.(float64); ok {
		return strconv.FormatInt(int64(f), 10)
	}
	s, _ := v.(string)
	return s
}

// TestLinkBitrix: which Bitrix24 contact and deal an app account is linked to.
func TestLinkBitrix(t *testing.T) {
	portal, url := newLinkPortal(t)
	e := testutil.Open(t, func(c *config.Config) { c.BitrixWebhookURL = url; c.BitrixWriteEnable = true })
	m := accounts.New(e.Deps)

	student := func(phone string) (id, email string) {
		id, email = e.SeedStudent(t, "test", "Link")
		e.Exec(t, `update app.accounts set phone = nullif($2, '') where id = $1`, id, phone)
		return id, email
	}
	unique := func() string { return strconv.FormatUint(uint64(uuid.New().ID())%90_000_000+10_000_000, 10) } // 8 digits

	t.Run("phone staff typed without the country code", func(t *testing.T) {
		local := unique()
		want := portal.contact(local, "", 42)
		id, _ := student("+976" + local)
		res, err := m.LinkBitrix(t.Context(), id)
		if err != nil || res.Status != "matched" || res.ContactID != want || res.DealID != 42 {
			t.Fatalf("got %+v, %v; want matched contact %d with its open deal 42", res, err, want)
		}
	})

	t.Run("e-mail when no phone matches", func(t *testing.T) {
		id, email := student("+976" + unique())
		want := portal.contact("", email, 0)
		res, err := m.LinkBitrix(t.Context(), id)
		if err != nil || res.Status != "matched" || res.ContactID != want || res.DealID == 0 {
			t.Fatalf("got %+v, %v; want matched contact %d and a new deal", res, err, want)
		}
	})

	t.Run("nobody matches: a new contact and deal", func(t *testing.T) {
		before := portal.contacts
		id, _ := student("+976" + unique())
		res, err := m.LinkBitrix(t.Context(), id)
		if err != nil || res.Status != "created" || res.ContactID == 0 || res.DealID == 0 || portal.contacts != before+1 {
			t.Fatalf("got %+v, %v; want one created contact with a deal", res, err)
		}
		var contact int64
		var status string
		if err := e.Pool.QueryRow(t.Context(), `select bitrix_contact_id, bitrix_status from app.students where account_id = $1`, id).
			Scan(&contact, &status); err != nil {
			t.Fatal(err)
		}
		if contact != res.ContactID || status != "created" {
			t.Fatalf("saved contact %d status %q, want %d created", contact, status, res.ContactID)
		}
		// Run again (the job is at least once): the same contact and deal, nothing new in Bitrix24.
		again, err := m.LinkBitrix(t.Context(), id)
		if err != nil || again.ContactID != res.ContactID || again.DealID != res.DealID || portal.contacts != before+1 {
			t.Fatalf("second run got %+v, %v; want %+v and no new contact", again, err, res)
		}
	})
}
