package crmsync_test

import (
	"strconv"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/accounts"
)

// With our own numbers on (CRM_OWN_IDS), a student who signs up in the app gets their contact and deal made in our
// copy first: Bitrix24 is asked whether it knows them, but when it can't answer they are made here anyway, and sent
// to Bitrix24 once it is back.
func TestSignUpMakesTheStudentHereFirst(t *testing.T) {
	s := openSaver(t, "", func(c *config.Config) { c.CRMOwnIDs = "all" })
	m := accounts.New(s.Deps, s.sync, nil)
	s.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where last_name = 'Ownfirst'`)
	s.Exec(t, `delete from app.audit_log where action like 'student.crm_%'`)

	id, _ := s.SeedStudent(t, "test", "Ownfirst")
	s.SetStudentGroup(t, id, "language")
	s.Exec(t, `update app.accounts set phone = '+976' || (10000000 + floor(random() * 80000000))::bigint where id = $1`, id)

	s.bx.set("dead") // Bitrix24 can't be reached at all
	res, err := m.LinkBitrix(t.Context(), id)
	if err != nil || res.Status != "created" || res.ContactID < 90_000_000 || res.DealID < 90_000_000 {
		t.Fatalf("got %+v, %v; want a contact and deal with our own numbers", res, err)
	}
	if got := get[string](t, s.env, `select fields->>'stageId' || ' ' || (fields->>'closed') || ' ' || (fields->>'contactId')
		from app.crm_records where entity_type_id = 2 and id = $1`, res.DealID); got != "C5:NEW N "+strconv.FormatInt(res.ContactID, 10) {
		t.Fatalf("deal in our copy: %q", got)
	}
	if got := get[int64](t, s.env, `select coalesce(bitrix_contact_id, 0) from app.students where account_id = $1`, id); got != res.ContactID {
		t.Fatalf("student linked to contact %d, want %d", got, res.ContactID)
	}
	if n := get[int](t, s.env, `select count(*) from app.audit_log where target = 'student:' || $1 and action like 'student.crm_%'`, id); n != 2 {
		t.Fatalf("%d audit rows, want 2", n)
	}

	// Linking again finds the same contact and deal in our copy: nothing new is made.
	again, err := m.LinkBitrix(t.Context(), id)
	if err != nil || again.ContactID != res.ContactID || again.DealID != res.DealID {
		t.Fatalf("again: %+v, %v; want %+v", again, err, res)
	}
	if n := get[int](t, s.env, `select count(*) from app.crm_unsent`); n != 2 {
		t.Fatalf("%d changes wait, want the contact and the deal", n)
	}

	// Bitrix24 is back: both are made there, under its own numbers, mapped to ours.
	s.bx.set("")
	s.work(t)
	if n := get[int](t, s.env, `select count(*) from app.crm_unsent`); n != 0 {
		t.Fatalf("%d changes still wait: %s", n, get[string](t, s.env, `select string_agg(status || ' ' || error, '; ') from app.crm_unsent`))
	}
	if n := get[int](t, s.env, `select count(*) from app.crm_ids where own_id in ($1, $2) and bitrix_id is not null`, res.ContactID, res.DealID); n != 2 {
		t.Fatalf("%d of 2 mapped to Bitrix24's numbers", n)
	}
	if got := get[string](t, s.env, `select fields->>'sourceDescription' from app.crm_records where entity_type_id = 2 and id = $1`, res.DealID); got != "Eduline student app" {
		t.Fatalf("deal read back from Bitrix24: %q", got)
	}
}

// Without CRM_OWN_IDS, sign-up still makes the student in Bitrix24 first (TestSignUpLinkReadsTheCopy).
func TestSignUpOwnFirstNeedsTheSwitch(t *testing.T) {
	s := openSaver(t, "", func(c *config.Config) { c.CRMOwnIDs = "test" })
	m := accounts.New(s.Deps, s.sync, nil)
	// The demo portal's numbers start again each run: unlink earlier runs' students from the ones it will hand out.
	s.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null
		where last_name = 'Realmail' or bitrix_contact_id between (select max(id) from app.crm_records where entity_type_id = 3) and 89999999`)
	id, _ := s.SeedStudent(t, "test", "Realmail")
	s.Exec(t, `update app.accounts set email = 'realmail.' || substr(md5(random()::text), 1, 8) || '@gmail.test',
		phone = '+976' || (10000000 + floor(random() * 80000000))::bigint where id = $1`, id)
	res, err := m.LinkBitrix(t.Context(), id)
	if err != nil || res.Status != "created" || res.ContactID == 0 || res.ContactID >= 90_000_000 || res.DealID >= 90_000_000 {
		t.Fatalf("got %+v, %v; want Bitrix24's own numbers (not a test e-mail)", res, err)
	}
}

// Two students with the same name sign up while Bitrix24 is down, and both have been tried before it is back: each gets
// their own contact there. A try that arrived without an answer is still found again, by name and phone.
func TestSameNameStudentsStayApart(t *testing.T) {
	s := openSaver(t, "", func(c *config.Config) { c.CRMOwnIDs = "all" })
	m := accounts.New(s.Deps, s.sync, nil)
	s.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where last_name = 'Samename'`)
	s.bx.set("dead")
	var own [2]int64
	for i := range own {
		id, _ := s.SeedStudent(t, "test", "Samename")
		s.SetStudentGroup(t, id, "language")
		s.Exec(t, `update app.accounts set phone = '+976' || (10000000 + floor(random() * 80000000))::bigint where id = $1`, id)
		res, err := m.LinkBitrix(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		own[i] = res.ContactID
	}
	s.Exec(t, `update app.crm_unsent set attempts = 3 where entity_type_id = 3`) // a long outage: both were tried
	s.bx.set("lost")                                                             // arrives, but we see no answer
	s.work(t)
	s.bx.set("")
	for range 4 {
		s.Exec(t, `update app.crm_unsent set next_try = now(), claimed_until = null`)
		s.work(t)
	}
	if n := get[int](t, s.env, `select count(*) from app.crm_unsent`); n != 0 {
		t.Fatalf("%d changes still wait: %s", n, get[string](t, s.env, `select string_agg(status || ' ' || error, '; ') from app.crm_unsent`))
	}
	if n := get[int](t, s.env, `select count(distinct bitrix_id) from app.crm_ids where own_id in ($1, $2)`, own[0], own[1]); n != 2 {
		t.Fatalf("%d contacts in Bitrix24 for 2 students", n)
	}
	var list []map[string]any
	if err := s.Deps.Bitrix.Call(t.Context(), "crm.contact.list", map[string]any{"filter": map[string]any{"LAST_NAME": "Samename"}}, &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("Bitrix24 has %d contacts, want 2 (a retry made one twice)", len(list))
	}
}
