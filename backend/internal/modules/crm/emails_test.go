package crm_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/mail"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type mailBox struct {
	mu   sync.Mutex
	sent []mail.Message
}

func (b *mailBox) Send(_ context.Context, m mail.Message) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sent = append(b.sent, m)
	return nil
}

func (b *mailBox) to(addr string) []mail.Message {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []mail.Message
	for _, m := range b.sent {
		if m.To == addr {
			out = append(out, m)
		}
	}
	return out
}

func (e env) runJobs(t *testing.T) {
	t.Helper()
	for range 500 {
		ran, err := e.Deps.Jobs.RunOnce(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if !ran {
			return
		}
	}
}

// With CRM_EMAILS a dashboard move sends the student the robot's e-mail from our app, with its placeholders filled,
// marks the deal so the robot's e-mail step skips it, and sends it once however often the job runs.
func TestDealEmailsSentHere(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMEmails = "test" })}
	box := &mailBox{}
	e.Deps.Mail = box
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")

	mn := e.wonDeal(t, admin, 7)
	// The test database is shared and the demo portal's ids start again each run.
	e.Exec(t, `delete from app.crm_emails where deal_id = $1`, mn)
	e.Exec(t, `delete from app.jobs where kind = 'crm.email'`)
	// Its contract was made on 1 January 2028 in Ulaanbaatar (still 2027 in UTC): the number in the e-mail says 2028.
	e.Exec(t, `delete from app.contract_app_documents where deal_id = $1`, mn)
	e.Exec(t, `insert into app.contract_app_documents (deal_id, template_id, title, pdf_key, pdf_sha256, token, made_at)
		values ($1, '61', 'x', 'x', 'x', 'year-test-' || gen_random_uuid(), '2027-12-31 17:00+00')`, mn)
	t.Cleanup(func() { e.Exec(t, `delete from app.contract_app_documents where token like 'year-test-%'`) })
	decode[map[string]any](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/2/%d/stage", mn), admin, map[string]any{"stageId": "C7:WON"}), 200)
	e.runJobs(t)
	got := box.to("won.items@example.com")
	if len(got) != 1 {
		t.Fatalf("C7:WON e-mails: %+v", got)
	}
	m := got[0]
	if m.Subject != "Эдүлайн - Бүртгэлийн төлбөр баталгаажлаа" && m.Subject != "Эдүлайн - Бүртгэл баталгаажлаа" {
		t.Fatalf("subject %q", m.Subject)
	}
	if strings.Contains(m.HTML, "{=") || !strings.Contains(m.HTML, fmt.Sprintf("2028 / %d", mn)) || !strings.Contains(m.HTML, "Gachon University") || m.ReplyTo == "" {
		t.Fatalf("placeholders not filled: %s", m.HTML)
	}
	if m.Text == "" || strings.Contains(m.Text, "<p>") || m.IdempotencyKey == "" {
		t.Fatalf("text part / key: %q %q", m.Text, m.IdempotencyKey)
	}
	var deal map[string]any
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.get", map[string]any{"entityTypeId": 2, "id": mn, "useOriginalUfNames": "Y"}, &deal); err != nil {
		t.Fatal(err)
	}
	if it, _ := deal["item"].(map[string]any); it["UF_CRM_EMAIL_BY_APP"] != "C7:WON" {
		t.Fatalf("robot skip flag: %v", it["UF_CRM_EMAIL_BY_APP"])
	}
	var rows int
	if err := e.Deps.DB.QueryRow(t.Context(), `select count(*) from app.crm_emails where deal_id = $1 and status = 'sent'`, mn).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("log rows %d %v", rows, err)
	}
	// The job running again (at-least-once delivery) sends nothing more.
	e.Exec(t, `update app.jobs set done_at = null, run_at = now() where kind = 'crm.email' and payload->>'dealId' = $1`, fmt.Sprint(mn))
	e.runJobs(t)
	if n := len(box.to("won.items@example.com")); n != 1 {
		t.Fatalf("sent %d times", n)
	}

	// C9 4.1 without our contract: the e-mails (and eduline-forms' link) stay with the robots.
	plain := e.contractDeal(t, admin, 9, "C9:EXECUTING", nil)
	before := len(box.to("contract@example.com"))
	decode[map[string]any](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/2/%d/stage", plain), admin, map[string]any{"stageId": "C9:EXECUTING"}), 200)
	e.runJobs(t)
	if n := len(box.to("contract@example.com")); n != before {
		t.Fatalf("a C9 4.1 e-mail went out without our contract")
	}

	// With it, 727's contract e-mail (with our confirmation link) goes at once and robot 413's reminder waits 3 days.
	e.Deps.Config.CRMContracts = "test"
	e.Deps.Storage = storage.NewMemory()
	kr := e.contractDeal(t, admin, 9, "C9:EXECUTING", map[string]any{"UF_CRM_1785657202": "719", "UF_CRM_1785406192": "149",
		"UF_CRM_1785639619": "263", "UF_CRM_1795152770637": ""})
	e.Exec(t, `delete from app.contract_app_documents where deal_id = $1`, kr)
	decode[map[string]any](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/2/%d/stage", kr), admin, map[string]any{"stageId": "C9:EXECUTING"}), 200)
	e.runJobs(t)
	sent := box.to("contract@example.com")
	if len(sent) != before+1 || !strings.Contains(sent[len(sent)-1].HTML, "/v1/contract/confirm/") || strings.Contains(sent[len(sent)-1].HTML, "{=") {
		t.Fatalf("727's e-mail: %d sent", len(sent)-before)
	}
	var later bool
	if err := e.Deps.DB.QueryRow(t.Context(), `select exists (select 1 from app.jobs where kind = 'crm.email' and payload->>'dealId' = $1
		and payload->>'key' = 'deal-413-2' and run_at > now() + interval '71 hours')`, fmt.Sprint(kr)).Scan(&later); err != nil || !later {
		t.Fatalf("reminder not scheduled: %v", err)
	}
}

// The academy's contract e-mail (robot 555) is ours when we made the contract, and links it.
func TestAcademyContractEmail(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMEmails, c.CRMContracts = "test", "test" })}
	box := &mailBox{}
	e.Deps.Mail = box
	e.Deps.Storage = storage.NewMemory()
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	e.Exec(t, `insert into app.contract_prices (category_id, fee_type, product_id, price, updated_by) values (3, 6901, 29, 330000, 'academy-mail-test')`)
	t.Cleanup(func() { e.Exec(t, `delete from app.contract_prices where updated_by = 'academy-mail-test'`) })
	deal := e.contractDeal(t, admin, 3, "C3:UC_OQQN2T", map[string]any{"UF_CRM_1791775656": "6901"})
	e.Exec(t, `delete from app.crm_emails where deal_id = $1`, deal)
	e.Exec(t, `delete from app.jobs where kind = 'crm.email'`)
	before := len(box.to("contract@example.com"))
	decode[map[string]any](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/2/%d/stage", deal), admin, map[string]any{"stageId": "C3:UC_OQQN2T"}), 200)
	e.runJobs(t)
	got := box.to("contract@example.com")
	if len(got) != before+1 {
		t.Fatalf("academy contract e-mails: %d, want %d", len(got), before+1)
	}
	m := got[len(got)-1]
	if m.Subject != "ЭДҮЛАЙН СУРГАЛТЫН ТӨВИЙН БҮРТГЭЛ БАТАЛГААЖУУЛАХ" || strings.Contains(m.HTML, "{=") || !strings.Contains(m.HTML, "/v1/contract/file/") {
		t.Fatalf("subject %q, body: %s", m.Subject, m.HTML)
	}
}

// CRM_EMAILS=test picks students by an @example.com contact e-mail: a [ТЕСТ] deal with a real address keeps the robot's
// e-mail.
func TestDealEmailsTestNeedsExampleAddress(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMEmails = "test" })}
	box := &mailBox{}
	e.Deps.Mail = box
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	mn := e.wonDealFor(t, admin, 7, "real.student@eduline.mn")
	decode[map[string]any](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/2/%d/stage", mn), admin, map[string]any{"stageId": "C7:WON"}), 200)
	e.runJobs(t)
	if n := len(box.to("real.student@eduline.mn")); n != 0 {
		t.Fatalf("sent %d to a student who isn't a test student", n)
	}
	if c := e.card(t, admin, 2, mn); c.Values["UF_CRM_EMAIL_BY_APP"] != nil && c.Values["UF_CRM_EMAIL_BY_APP"] != "" {
		t.Fatalf("flag set: %v", c.Values["UF_CRM_EMAIL_BY_APP"])
	}
}

// Off: the robot keeps its e-mail.
func TestDealEmailsOff(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo())}
	box := &mailBox{}
	e.Deps.Mail = box
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	mn := e.wonDeal(t, admin, 7)
	decode[map[string]any](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/2/%d/stage", mn), admin, map[string]any{"stageId": "C7:WON"}), 200)
	e.runJobs(t)
	if n := len(box.to("won.items@example.com")); n != 0 {
		t.Fatalf("sent %d with CRM_EMAILS off", n)
	}
	if c := e.card(t, admin, 2, mn); c.Values["UF_CRM_EMAIL_BY_APP"] != nil && c.Values["UF_CRM_EMAIL_BY_APP"] != "" {
		t.Fatalf("flag set while off: %v", c.Values["UF_CRM_EMAIL_BY_APP"])
	}
}

// An e-mail on a school item (1046 "1.5.1 ТЭНЦСЭН" is not in the demo; "АМЖИЛТГҮЙ" sends robot 387's): moved from
// the dashboard, sent from our app with the item's own skip field.
func TestItemEmailsSentHere(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMEmails = "all" })}
	box := &mailBox{}
	e.Deps.Mail = box
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	var list struct {
		Items []map[string]any `json:"items"`
	}
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.list", map[string]any{"entityTypeId": 1046, "filter": map[string]any{"categoryId": 25}}, &list); err != nil {
		t.Fatal(err)
	}
	var id, contact int64
	for _, it := range list.Items {
		if c, _ := it["contactId"].(float64); c > 0 && it["stageId"] != "DT1046_25:FAIL" {
			id, contact = int64(it["id"].(float64)), int64(c)
			break
		}
	}
	if id == 0 {
		t.Skip("no 1046 item with a contact in the demo portal")
	}
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.contact.update", map[string]any{"id": contact, "fields": map[string]any{"EMAIL": []any{map[string]any{"VALUE": "item.mail@example.com", "VALUE_TYPE": "WORK"}}}}, nil); err != nil {
		t.Fatal(err)
	}
	e.Exec(t, `delete from app.jobs where kind = 'crm.email'`)
	res := e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/1046/%d/stage", id), admin, map[string]any{"stageId": "DT1046_25:FAIL"})
	if res.Code == 422 {
		t.Skipf("demo item needs fields first: %s", res.Body)
	}
	decode[map[string]any](t, res, 200)
	e.runJobs(t)
	e.talkFirst(t, admin, id, contact, func() int { return len(box.to("item.mail@example.com")) })
	e.runJobs(t)
	got := box.to("item.mail@example.com")
	if len(got) != 1 || got[0].Subject != "СУРГУУЛИЙН ХАРИУ ГАРЛАА" || strings.Contains(got[0].HTML, "{=") {
		t.Fatalf("1046 e-mail: %+v", got)
	}
	var item map[string]any
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.get", map[string]any{"entityTypeId": 1046, "id": id, "useOriginalUfNames": "Y"}, &item); err != nil {
		t.Fatal(err)
	}
	if it, _ := item["item"].(map[string]any); it["UF_CRM_11_EMAIL_BY_APP"] != "DT1046_25:FAIL" {
		t.Fatalf("skip field: %v", it["UF_CRM_11_EMAIL_BY_APP"])
	}
}

type brokenMail struct{}

func (brokenMail) Send(context.Context, mail.Message) error {
	return &mail.Error{Status: 503, Name: "unavailable", Message: "down"}
}

// An e-mail that can't be sent is tried for hours. When the last try fails the person responsible gets a to-do and the
// timeline a note, once however often the job runs, and the e-mail isn't sent behind their back later.
func TestDealEmailGivenUp(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMEmails = "test" })}
	e.Deps.Mail = brokenMail{}
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	deal := e.wonDeal(t, admin, 7)
	e.Exec(t, `delete from app.crm_emails where deal_id = $1`, deal)
	e.Exec(t, `delete from app.jobs where kind = 'crm.email'`)
	e.Exec(t, `delete from app.staff_todos where source like 'email:%'`)
	decode[map[string]any](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/2/%d/stage", deal), admin, map[string]any{"stageId": "C7:WON"}), 200)
	count := func(q string, args ...any) (n int) {
		t.Helper()
		if err := e.Deps.DB.QueryRow(t.Context(), q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// The 9th try, when other jobs have long been given up: still waiting for another, and nobody is asked yet.
	e.Exec(t, `update app.jobs set attempts = 8, run_at = now() where kind = 'crm.email'`)
	e.runJobs(t)
	if n := count(`select count(*) from app.jobs where kind = 'crm.email' and failed_at is null and run_at > now()`); n != 1 {
		t.Fatalf("%d e-mails waiting for another try, want 1", n)
	}
	if n := count(`select count(*) from app.staff_todos where source like 'email:%'`); n != 0 {
		t.Fatalf("%d to-dos before the last try", n)
	}
	e.Exec(t, `update app.jobs set attempts = 29, run_at = now() where kind = 'crm.email'`)
	e.runJobs(t)
	if n := count(`select count(*) from app.jobs where kind = 'crm.email' and failed_at is not null`); n != 1 {
		t.Fatalf("%d failed jobs, want 1", n)
	}
	todos := func() int {
		return count(`select count(distinct source) from app.staff_todos where source like 'email:%' and item_id = $1 and entity_type_id = 2 and text like '%имэйл илгээж чадсангүй%'`, deal)
	}
	if n := todos(); n != 1 {
		t.Fatalf("%d to-dos, want 1", n)
	}
	// Ticked off, and the job comes back (its worker died before it wrote the outcome), with the mail service up.
	box := &mailBox{}
	e.Deps.Mail = box
	e.Exec(t, `update app.staff_todos set done_at = now() where source like 'email:%'`)
	e.Exec(t, `update app.jobs set failed_at = null, attempts = 29, run_at = now() where kind = 'crm.email'`)
	e.runJobs(t)
	if n := todos(); n != 1 || len(box.sent) != 0 {
		t.Fatalf("after running again: %d to-dos, %d e-mails sent", n, len(box.sent))
	}
}
