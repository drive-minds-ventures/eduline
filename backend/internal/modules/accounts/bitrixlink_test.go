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
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/accounts"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type portalDeal struct {
	id         int64
	contactID  int64
	categoryID int64
	stageID    string
	closed     bool
}

// linkPortal is a Bitrix24 portal for the link: contacts found by exact phone or e-mail (as staff typed them),
// deals listed by contact/category/closed (crm.item.list), crm.item.get for WON checks, and new contacts and deals.
type linkPortal struct {
	mu          sync.Mutex
	seq         int64
	phones      map[string]int64 // value as typed in Bitrix24 → contact id
	emails      map[string]int64
	deals       map[int64]portalDeal // deal id → deal
	contacts    int                  // contacts added
	dealAdds    int                  // deals added
	addDelay    time.Duration
	calls       int
	catDealAdds map[int64]int
	failItemGet bool
	lastTitle   string // title of the last deal added
}

func newLinkPortal(t *testing.T) (*linkPortal, string) {
	p := &linkPortal{seq: 700_000_000 + rand.Int64N(1_000_000)*100, // the test database is shared and never cleaned
		phones: map[string]int64{}, emails: map[string]int64{}, deals: map[int64]portalDeal{}, catDealAdds: map[int64]int{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/rest/1/secret/"), ".json")
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		p.mu.Lock()
		p.calls++
		delay := p.addDelay
		p.mu.Unlock()
		if method == "crm.contact.add" && delay > 0 {
			time.Sleep(delay)
		}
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
		case "crm.item.list":
			filter := in["filter"].(map[string]any)
			contact, _ := strconv.ParseInt(jsonStr(filter["contactId"]), 10, 64)
			catFilter, hasCat := filter["categoryId"]
			wantCat, _ := strconv.ParseInt(jsonStr(catFilter), 10, 64)
			closedFilter, hasClosed := filter["closed"]
			ids := []map[string]int64{}
			for _, d := range p.deals {
				if d.contactID != contact {
					continue
				}
				if hasCat && d.categoryID != wantCat {
					continue
				}
				if hasClosed && ((closedFilter == "N" && d.closed) || (closedFilter == "Y" && !d.closed)) {
					continue
				}
				ids = append(ids, map[string]int64{"id": d.id})
			}
			out = map[string]any{"items": ids}
		case "crm.item.get":
			if p.failItemGet {
				w.WriteHeader(http.StatusServiceUnavailable)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "UNAVAILABLE", "error_description": "temporary error"})
				return
			}
			id, _ := strconv.ParseInt(jsonStr(in["id"]), 10, 64)
			d, ok := p.deals[id]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "NOT_FOUND", "error_description": "not found"})
				return
			}
			out = map[string]any{"item": map[string]any{
				"id": d.id, "contactId": d.contactID, "categoryId": d.categoryID, "stageId": d.stageID,
			}}
		case "crm.item.add":
			p.seq++
			p.dealAdds++
			fields := in["fields"].(map[string]any)
			contact, _ := strconv.ParseInt(jsonStr(fields["contactId"]), 10, 64)
			cat, _ := strconv.ParseInt(jsonStr(fields["categoryId"]), 10, 64)
			p.catDealAdds[cat]++
			p.lastTitle, _ = fields["title"].(string)
			p.deals[p.seq] = portalDeal{id: p.seq, contactID: contact, categoryID: cat, stageID: "NEW", closed: false}
			out = map[string]any{"item": map[string]any{"id": p.seq}}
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
		p.deals[deal] = portalDeal{id: deal, contactID: p.seq, categoryID: int64(bitrix.PipelineCourse), stageID: "C3:NEW", closed: false}
	}
	return p.seq
}

func (p *linkPortal) addDeal(id, contactID, categoryID int64, stageID string, closed bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.deals[id] = portalDeal{id: id, contactID: contactID, categoryID: categoryID, stageID: stageID, closed: closed}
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
	m := accounts.New(e.Deps, nil, nil)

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
		// The number may be anyone's: staff are asked, and nothing of that contact reaches the account.
		res, err := m.LinkBitrix(t.Context(), id)
		if err != nil || res != (accounts.LinkResult{Status: "pending"}) {
			t.Fatalf("got %+v, %v; want pending, linked to nobody", res, err)
		}
		var match, contact *int64
		var status string
		if err := e.Pool.QueryRow(t.Context(), `select match_contact_id, bitrix_contact_id, bitrix_status from app.students where account_id = $1`, id).
			Scan(&match, &contact, &status); err != nil {
			t.Fatal(err)
		}
		if match == nil || *match != want || contact != nil || status != "pending" {
			t.Fatalf("match %v contact %v status %q; want match %d waiting", match, contact, status, want)
		}
		// Staff said it is them (staff.relinkStudent): their open deal is found.
		e.Exec(t, `update app.students set bitrix_contact_id = match_contact_id, match_contact_id = null where account_id = $1`, id)
		if res, err := m.LinkBitrix(t.Context(), id); err != nil || res.Status != "matched" || res.ContactID != want || res.DealID != 42 {
			t.Fatalf("confirmed: got %+v, %v; want contact %d with its open deal 42", res, err, want)
		}
	})

	t.Run("staff said it is someone else: a contact of their own", func(t *testing.T) {
		local := unique()
		other := portal.contact(local, "", 0)
		id, _ := student("+976" + local)
		e.Exec(t, `update app.students set match_refused_at = now() where account_id = $1`, id)
		res, err := m.LinkBitrix(t.Context(), id)
		if err != nil || res.Status != "created" || res.ContactID == 0 || res.ContactID == other {
			t.Fatalf("got %+v, %v; want a new contact, not %d", res, err, other)
		}
	})

	t.Run("an e-mail nobody proved is only a question for staff", func(t *testing.T) {
		id, email := student("+976" + unique())
		portal.contact("", email, 0)
		res, err := m.LinkBitrix(t.Context(), id)
		if err != nil || res != (accounts.LinkResult{Status: "pending"}) {
			t.Fatalf("got %+v, %v; want pending", res, err)
		}
	})

	t.Run("the proven e-mail decides, not the phone", func(t *testing.T) {
		local := unique()
		portal.contact(local, "", 0)
		id, email := student("+976" + local)
		want := portal.contact("", email, 0)
		e.Exec(t, `update app.accounts set email_verified_at = now() where id = $1`, id)
		res, err := m.LinkBitrix(t.Context(), id)
		if err != nil || res.Status != "matched" || res.ContactID != want {
			t.Fatalf("got %+v, %v; want matched contact %d", res, err, want)
		}
	})

	t.Run("the e-mail they proved with a code", func(t *testing.T) {
		id, email := student("+976" + unique())
		want := portal.contact("", email, 0)
		e.Exec(t, `update app.accounts set email_verified_at = now() where id = $1`, id)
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

// A test account's deal is titled [ТЕСТ]; a real student's never is.
func TestLinkBitrixTestTitle(t *testing.T) {
	portal, url := newLinkPortal(t)
	e := testutil.Open(t, func(c *config.Config) { c.BitrixWebhookURL = url; c.BitrixWriteEnable = true })
	m := accounts.New(e.Deps, nil, nil)
	for domain, want := range map[string]string{
		"Example.com": "[ТЕСТ] Апп бүртгэл: Title Bat", "gmail.test": "Апп бүртгэл: Title Bat", "notexample.com": "Апп бүртгэл: Title Bat",
	} {
		id, _ := e.SeedStudent(t, "Bat", "Title")
		e.Exec(t, `update app.accounts set email = $2 where id = $1`, id, uuid.NewString()+"@"+domain)
		if _, err := m.LinkBitrix(t.Context(), id); err != nil {
			t.Fatal(err)
		}
		if portal.lastTitle != want {
			t.Errorf("%s: deal title %q, want %q", domain, portal.lastTitle, want)
		}
	}
}

func TestLinkBitrixConcurrentProgramsCreateSingleContact(t *testing.T) {
	portal, url := newLinkPortal(t)
	portal.addDelay = 80 * time.Millisecond
	e := testutil.Open(t, func(c *config.Config) { c.BitrixWebhookURL = url; c.BitrixWriteEnable = true })
	m := accounts.New(e.Deps, nil, nil)

	id, _ := e.SeedStudent(t, "test", "Concurrent")
	e.Exec(t, `update app.accounts set phone = $2 where id = $1`, id, "+976"+strconv.FormatUint(uint64(uuid.New().ID())%90_000_000+10_000_000, 10))
	e.AddStudentProgram(t, id, "language")
	e.Exec(t, `update app.students set group_id = 'language' where account_id = $1`, id)

	before := portal.contacts
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, g := range []string{"academy", "language"} {
		wg.Add(1)
		go func(idx int, group string) {
			defer wg.Done()
			_, errs[idx] = m.LinkBitrixGroup(t.Context(), id, group)
		}(i, g)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("goroutine %d failed: %v", i, err)
		}
	}
	if portal.contacts != before+1 {
		t.Fatalf("concurrent links created %d contacts, want 1", portal.contacts-before)
	}

	var langDeal, acDeal, primaryDeal *int64
	if err := e.Pool.QueryRow(t.Context(), `select bitrix_deal_id from app.student_programs where student_id = $1 and group_id = 'language'`, id).Scan(&langDeal); err != nil {
		t.Fatal(err)
	}
	if err := e.Pool.QueryRow(t.Context(), `select bitrix_deal_id from app.student_programs where student_id = $1 and group_id = 'academy'`, id).Scan(&acDeal); err != nil {
		t.Fatal(err)
	}
	if err := e.Pool.QueryRow(t.Context(), `select bitrix_deal_id from app.students where account_id = $1`, id).Scan(&primaryDeal); err != nil {
		t.Fatal(err)
	}
	if langDeal == nil || acDeal == nil || *langDeal == *acDeal {
		t.Fatalf("expected distinct deals: language=%v academy=%v", langDeal, acDeal)
	}
	if primaryDeal == nil || *primaryDeal != *langDeal {
		t.Fatalf("app.students.bitrix_deal_id = %v, want primary language deal %d", primaryDeal, *langDeal)
	}
}

func TestRelinkRepairsLostDealAndPreservesWonDeal(t *testing.T) {
	portal, url := newLinkPortal(t)
	e := testutil.Open(t, func(c *config.Config) { c.BitrixWebhookURL = url; c.BitrixWriteEnable = true })
	m := accounts.New(e.Deps, nil, nil)

	id, email := e.SeedStudent(t, "test", "RelinkWon")
	contactID := portal.contact("", email, 0)
	wonAcDeal := int64(830001)
	lostLangDeal := int64(830002)
	portal.addDeal(wonAcDeal, contactID, int64(bitrix.PipelineCourse), "C3:WON", true)
	portal.addDeal(lostLangDeal, contactID, int64(bitrix.PipelineLanguage), "C5:LOSE", true)

	e.Exec(t, `update app.students set group_id = 'language', bitrix_contact_id = $2, bitrix_deal_id = $3 where account_id = $1`, id, contactID, lostLangDeal)
	e.Exec(t, `update app.student_programs set bitrix_deal_id = $2 where student_id = $1 and group_id = 'academy'`, id, wonAcDeal)
	e.AddStudentProgram(t, id, "language")
	e.Exec(t, `update app.student_programs set bitrix_deal_id = $2 where student_id = $1 and group_id = 'language'`, id, lostLangDeal)

	c3Before := portal.catDealAdds[int64(bitrix.PipelineCourse)]
	c5Before := portal.catDealAdds[int64(bitrix.PipelineLanguage)]

	res, err := m.LinkBitrix(t.Context(), id)
	if err != nil {
		t.Fatalf("LinkBitrix: %v", err)
	}
	if portal.catDealAdds[int64(bitrix.PipelineCourse)] != c3Before {
		t.Fatalf("relink created a duplicate academy deal over C3:WON")
	}
	if portal.catDealAdds[int64(bitrix.PipelineLanguage)] != c5Before+1 {
		t.Fatalf("relink did not replace closed C5:LOSE deal: added %d", portal.catDealAdds[int64(bitrix.PipelineLanguage)]-c5Before)
	}
	var acAfter, langAfter int64
	if err := e.Pool.QueryRow(t.Context(), `select bitrix_deal_id from app.student_programs where student_id = $1 and group_id = 'academy'`, id).Scan(&acAfter); err != nil {
		t.Fatal(err)
	}
	if err := e.Pool.QueryRow(t.Context(), `select bitrix_deal_id from app.student_programs where student_id = $1 and group_id = 'language'`, id).Scan(&langAfter); err != nil {
		t.Fatal(err)
	}
	if acAfter != wonAcDeal {
		t.Fatalf("academy C3:WON deal overwritten: got %d, want %d", acAfter, wonAcDeal)
	}
	if langAfter == lostLangDeal || res.DealID != langAfter {
		t.Fatalf("language deal not repaired or LinkResult.DealID clobbered: res=%+v langAfter=%d", res, langAfter)
	}
}

func TestLinkBitrixEdgeCases(t *testing.T) {
	portal, url := newLinkPortal(t)
	e := testutil.Open(t, func(c *config.Config) { c.BitrixWebhookURL = url; c.BitrixWriteEnable = true })
	m := accounts.New(e.Deps, nil, nil)

	t.Run("deleted account makes zero Bitrix calls", func(t *testing.T) {
		id, _ := e.SeedStudent(t, "test", "Deleted")
		e.Exec(t, `update app.accounts set deleted_at = now() where id = $1`, id)
		callsBefore := portal.calls
		if _, err := m.LinkBitrix(t.Context(), id); err != nil {
			t.Fatalf("unexpected error on deleted account: %v", err)
		}
		if portal.calls != callsBefore {
			t.Fatalf("made %d Bitrix calls for deleted account", portal.calls-callsBefore)
		}
	})

	t.Run("withdrawn program skipped before Bitrix call", func(t *testing.T) {
		id, email := e.SeedStudent(t, "test", "WithdrawnSkip")
		cID := portal.contact("", email, 0)
		e.Exec(t, `update app.students set bitrix_contact_id = $2, bitrix_status = 'pending' where account_id = $1`, id, cID)
		e.Exec(t, `insert into app.student_programs (student_id, group_id, status) values ($1, 'language', 'withdrawn')`, id)
		addsBefore := portal.dealAdds
		if _, err := m.LinkBitrixGroup(t.Context(), id, "language"); err != nil {
			t.Fatalf("unexpected error on withdrawn program: %v", err)
		}
		if portal.dealAdds != addsBefore {
			t.Fatalf("created orphan deal for withdrawn program")
		}
	})

	t.Run("no active programs and null group skips deal creation", func(t *testing.T) {
		id, email := e.SeedStudent(t, "test", "EmptyGroup")
		cID := portal.contact("", email, 0)
		e.Exec(t, `delete from app.student_programs where student_id = $1`, id)
		e.Exec(t, `update app.students set group_id = null, bitrix_contact_id = $2 where account_id = $1`, id, cID)
		addsBefore := portal.dealAdds
		if _, err := m.LinkBitrix(t.Context(), id); err != nil {
			t.Fatalf("unexpected error on empty group: %v", err)
		}
		if portal.dealAdds != addsBefore {
			t.Fatalf("empty group fell through to create a deal")
		}
	})

	t.Run("contact unique collision records error status", func(t *testing.T) {
		other, _ := e.SeedStudent(t, "test", "ExistingHolder")
		id, email := e.SeedStudent(t, "test", "Colliding")
		clashContact := portal.contact("", email, 0)
		e.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id = $1`, clashContact)
		e.Exec(t, `update app.students set bitrix_contact_id = $2 where account_id = $1`, other, clashContact)
		e.Exec(t, `update app.accounts set email_verified_at = now() where id = $1`, id)
		e.Exec(t, `update app.students set bitrix_status = 'pending' where account_id = $1`, id)
		if _, err := m.LinkBitrix(t.Context(), id); err == nil {
			t.Fatalf("expected error on duplicate bitrix_contact_id")
		}
		var status string
		var bErr *string
		if err := e.Pool.QueryRow(t.Context(), `select bitrix_status, bitrix_error from app.students where account_id = $1`, id).Scan(&status, &bErr); err != nil {
			t.Fatal(err)
		}
		if status != "error" || bErr == nil || *bErr == "" {
			t.Fatalf("want bitrix_status=error with message, got status=%q err=%v", status, bErr)
		}
	})

	t.Run("transient crm.item.get error does not duplicate WON deal", func(t *testing.T) {
		id, email := e.SeedStudent(t, "test", "WonTransient")
		cID := portal.contact("", email, 0)
		wonDeal := int64(830101)
		portal.addDeal(wonDeal, cID, int64(bitrix.PipelineCourse), "C3:WON", true)
		e.Exec(t, `update app.students set group_id = 'academy', bitrix_contact_id = $2, bitrix_deal_id = $3, bitrix_status = 'matched' where account_id = $1`, id, cID, wonDeal)
		e.Exec(t, `update app.student_programs set bitrix_deal_id = $2 where student_id = $1 and group_id = 'academy'`, id, wonDeal)

		c3Before := portal.catDealAdds[int64(bitrix.PipelineCourse)]
		portal.mu.Lock()
		portal.failItemGet = true
		portal.mu.Unlock()
		defer func() {
			portal.mu.Lock()
			portal.failItemGet = false
			portal.mu.Unlock()
		}()

		if _, err := m.LinkBitrix(t.Context(), id); err == nil {
			t.Fatalf("expected transient error when crm.item.get returns 503")
		}
		if portal.catDealAdds[int64(bitrix.PipelineCourse)] != c3Before {
			t.Fatalf("created duplicate deal over C3:WON during transient crm.item.get failure")
		}
		var savedDeal int64
		if err := e.Pool.QueryRow(t.Context(), `select bitrix_deal_id from app.student_programs where student_id = $1 and group_id = 'academy'`, id).Scan(&savedDeal); err != nil {
			t.Fatal(err)
		}
		if savedDeal != wonDeal {
			t.Fatalf("saved deal = %d, want preserved WON deal %d", savedDeal, wonDeal)
		}
	})

	t.Run("writes disabled resolves pending status even when primary deal exists", func(t *testing.T) {
		noWrite := testutil.Open(t)
		mw := accounts.New(noWrite.Deps, nil, nil)
		id, _ := noWrite.SeedStudent(t, "test", "PendingSkip")
		noWrite.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where bitrix_contact_id = 830201 or bitrix_deal_id = 830202`)
		noWrite.Exec(t, `update app.students set group_id = 'language', bitrix_contact_id = 830201, bitrix_deal_id = 830202, bitrix_status = 'pending' where account_id = $1`, id)
		if _, err := mw.LinkBitrixGroup(t.Context(), id, "academy"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		var status string
		if err := noWrite.Pool.QueryRow(t.Context(), `select bitrix_status from app.students where account_id = $1`, id).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if status != "skipped" {
			t.Fatalf("bitrix_status stuck at %q, want skipped when writes disabled", status)
		}
	})
}
