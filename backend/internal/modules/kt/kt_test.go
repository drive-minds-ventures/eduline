package kt_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/kt"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

var seoul = time.FixedZone("KST", 9*3600)

type who struct{ id, tok string }

type fixture struct {
	env   *testutil.Env
	store *storage.Memory
	admin who // the only admin: pay-to changes need no second approval
	agent who // team kt, dashboard role staff
	acct  who // accountant: reads bills only
	view  who // team kt but app role viewer: reads only
	other who // a consultant with no KT access
	now   time.Time
	feed  *fakeFeed // Bitrix24, made up: every test starts with none of its items
}

// setup: the KT tables start empty and every earlier staff member is switched off, so the admin count (which
// decides whether a pay-to change needs a second admin) is this test's own.
func setup(t *testing.T) *fixture {
	t.Helper()
	env := testutil.Open(t)
	env.Exec(t, `truncate app.kt_sent, app.kt_pay_to_changes, app.kt_settings, app.kt_bills, app.kt_import_rows, app.kt_imports,
		app.kt_numbers, app.kt_deals, app.kt_plans, app.kt_offer_mutes cascade`)
	env.Exec(t, `delete from app.announcements where kt_plan_ids is not null`)
	env.Exec(t, `update app.staff_members set active = false`)
	env.Exec(t, `delete from app.jobs where kind = any($1)`, []string{kt.KindHourly, kt.KindBitrix})
	f := &fixture{env: env, store: storage.NewMemory()}
	env.Deps.Storage = f.store
	f.feed = &fakeFeed{flights: map[int64]time.Time{}}
	env.App.KT.SetFeed(f.feed)
	f.setClock(time.Date(2026, 12, 10, 10, 0, 0, 0, seoul))
	f.admin = f.staff(t, auth.RoleAdmin, "admin")
	f.agent = f.staff(t, auth.RoleConsultant, "staff", "kt")
	f.acct = f.staff(t, auth.RoleConsultant, "accountant", "acc_kr")
	f.view = f.staff(t, auth.RoleViewer, "staff", "kt")
	f.other = f.staff(t, auth.RoleConsultant, "staff", "d2kr")
	return f
}

func (f *fixture) setClock(at time.Time) {
	f.now = at
	f.env.App.KT.SetClock(func() time.Time { return f.now })
}

func (f *fixture) staff(t *testing.T, role auth.StaffRole, dash string, teams ...string) who {
	t.Helper()
	id, _ := f.env.SeedStaff(t, role)
	if teams == nil {
		teams = []string{}
	}
	f.env.Exec(t, `update app.staff_members set dashboard_role = $2, teams = $3 where account_id = $1`, id, dash, teams)
	return who{id, f.env.Token(t, id)}
}

func (f *fixture) student(t *testing.T, first, last string) who {
	t.Helper()
	id, _ := f.env.SeedStudent(t, first, last)
	return who{id, f.env.Token(t, id)}
}

func (f *fixture) call(t *testing.T, u who, method, path string, body any, want int) map[string]any {
	t.Helper()
	rec := f.env.Do(t, method, path, u.tok, body)
	if rec.Code != want {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, rec.Code, want, rec.Body.String())
	}
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func (f *fixture) upload(t *testing.T, u who, path string, fields map[string]string, fileName string, file []byte, want int) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, err := mw.CreateFormFile("file", fileName)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(file)
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+u.tok)
	rec := httptest.NewRecorder()
	f.env.Router.ServeHTTP(rec, req)
	if rec.Code != want {
		t.Fatalf("upload %s = %d, want %d: %s", path, rec.Code, want, rec.Body.String())
	}
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func (f *fixture) deal(t *testing.T, s who, number string) string {
	t.Helper()
	d := f.call(t, f.agent, "POST", "/admin/v1/kt/deals", map[string]any{"studentId": s.id, "koreanNumber": number, "simHandedOn": "2026-09-01"}, 201)
	return d["id"].(string)
}

func (f *fixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.env.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func (f *fixture) ktMessages(t *testing.T, s who) int {
	return f.count(t, `select count(*) from app.notifications where account_id = $1 and data->>'route' = '/partners/kt'`, s.id)
}

// runHourly runs the KT hourly job now (and whatever else the queue has due, such as push sends).
func (f *fixture) runHourly(t *testing.T) {
	t.Helper()
	f.env.Exec(t, `insert into app.jobs (kind) values ($1)`, kt.KindHourly)
	for range 200 {
		worked, err := f.env.Deps.Jobs.RunOnce(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if !worked {
			break
		}
	}
	var lastErr *string
	_ = f.env.Pool.QueryRow(context.Background(), `select last_error from app.jobs where kind = $1 and (done_at is not null or failed_at is not null or attempts > 0)
		order by id desc limit 1`, kt.KindHourly).Scan(&lastErr)
	if lastErr != nil {
		t.Fatalf("kt hourly job failed: %s", *lastErr)
	}
}

// sheet builds a KT sheet the way Korean Excel saves it: a heading row and one row per number.
func sheet(t *testing.T, rows ...[]any) []byte {
	t.Helper()
	all := append([][]any{{"고객명", "개통번호", "청구금액", "납부기한"}}, rows...)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	var shared []string
	str := func(s string) int { shared = append(shared, s); return len(shared) - 1 }
	var ws strings.Builder
	ws.WriteString(`<worksheet><sheetData>`)
	for r, row := range all {
		fmt.Fprintf(&ws, `<row r="%d">`, r+1)
		for c, v := range row {
			ref := string(rune('A'+c)) + fmt.Sprint(r+1)
			switch x := v.(type) {
			case string:
				fmt.Fprintf(&ws, `<c r="%s" t="s"><v>%d</v></c>`, ref, str(x))
			default:
				fmt.Fprintf(&ws, `<c r="%s"><v>%v</v></c>`, ref, x)
			}
		}
		ws.WriteString(`</row>`)
	}
	ws.WriteString(`</sheetData></worksheet>`)
	var ss strings.Builder
	ss.WriteString(`<sst>`)
	for _, s := range shared {
		fmt.Fprintf(&ss, `<si><t>%s</t></si>`, s)
	}
	ss.WriteString(`</sst>`)
	for name, body := range map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="청구" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml":   ws.String(),
		"xl/sharedStrings.xml":       ss.String(),
	} {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(body))
	}
	_ = zw.Close()
	return buf.Bytes()
}

func rowsOf(review map[string]any) map[int]map[string]any {
	out := map[int]map[string]any{}
	for _, r := range review["rows"].([]any) {
		row := r.(map[string]any)
		out[int(row["rowNo"].(float64))] = row
	}
	return out
}

func billOf(t *testing.T, home map[string]any) map[string]any {
	t.Helper()
	b, _ := home["bill"].(map[string]any)
	if b == nil {
		t.Fatalf("no bill on the KT screen: %v", home)
	}
	return b
}

/* ───────────── Access ───────────── */

func TestKTAccess(t *testing.T) {
	f := setup(t)
	s := f.student(t, "Батбаяр", "Ганболд")

	f.call(t, f.other, "GET", "/admin/v1/kt/me", nil, 403)
	f.call(t, s, "GET", "/admin/v1/kt/me", nil, 403)
	me := f.call(t, f.agent, "GET", "/admin/v1/kt/me", nil, 200)
	if me["canWork"] != true || me["canSeeDeals"] != true || me["canEditSettings"] != false {
		t.Fatalf("agent = %v", me)
	}
	me = f.call(t, f.acct, "GET", "/admin/v1/kt/me", nil, 200)
	if me["canWork"] != false || me["canSeeDeals"] != false {
		t.Fatalf("accountant = %v", me)
	}
	me = f.call(t, f.view, "GET", "/admin/v1/kt/me", nil, 200)
	if me["canWork"] != false || me["canSeeDeals"] != true {
		t.Fatalf("viewer = %v", me)
	}

	// Accounting reads bills, never the number list or the sheets.
	f.call(t, f.acct, "GET", "/admin/v1/kt/bills?month=2026-12", nil, 200)
	f.call(t, f.acct, "GET", "/admin/v1/kt/deals", nil, 403)
	f.call(t, f.acct, "GET", "/admin/v1/kt/imports", nil, 403)
	f.call(t, f.acct, "POST", "/admin/v1/kt/deals", map[string]any{"studentId": s.id}, 403)
	// The viewer reads, writes nothing.
	f.call(t, f.view, "GET", "/admin/v1/kt/deals", nil, 200)
	f.call(t, f.view, "POST", "/admin/v1/kt/deals", map[string]any{"studentId": s.id}, 403)
	// Settings are the admin's to change.
	f.call(t, f.agent, "PUT", "/admin/v1/kt/settings", map[string]any{"help": map[string]any{"agentName": "x"}}, 403)
	set := f.call(t, f.admin, "PUT", "/admin/v1/kt/settings", map[string]any{"help": map[string]any{"agentName": "Сараа", "phone": "010-1111-2222"},
		"reminders": map[string]any{"daysBefore": 3, "onDueDay": true, "hour": 9}}, 200)
	if set["help"].(map[string]any)["agentName"] != "Сараа" || set["bills"].(map[string]any)["earlierUnpaid"] != "show" {
		t.Fatalf("settings = %v", set)
	}
	f.call(t, f.admin, "PUT", "/admin/v1/kt/settings", map[string]any{"reminders": map[string]any{"daysBefore": 3, "onDueDay": true, "hour": 23}}, 400)
	// The pay-to account changes only through a request, and only an admin asks.
	f.call(t, f.agent, "POST", "/admin/v1/kt/pay-to/changes", map[string]any{"bank": "KB", "accountName": "KT", "accountNumber": "123", "reason": "new"}, 403)
	f.call(t, f.admin, "PUT", "/admin/v1/kt/settings", map[string]any{"payTo": map[string]any{"bank": "KB"}}, 400)
}

/* ───────────── Numbers ───────────── */

func TestDeals(t *testing.T) {
	f := setup(t)
	a := f.student(t, "Батбаяр", "Ганболд")
	b := f.student(t, "Ану", "Бат")
	id := f.deal(t, a, "010-1111-1111")
	f.call(t, f.agent, "POST", "/admin/v1/kt/deals", map[string]any{"studentId": a.id, "koreanNumber": "010-2222-2222"}, 409)    // one open number each
	f.call(t, f.agent, "POST", "/admin/v1/kt/deals", map[string]any{"studentId": b.id, "koreanNumber": "+82 10 1111 1111"}, 409) // taken
	f.call(t, f.agent, "POST", "/admin/v1/kt/deals", map[string]any{"studentId": b.id, "koreanNumber": "02-123-4567"}, 400)

	d := f.call(t, f.agent, "GET", "/admin/v1/kt/deals/"+id, nil, 200)
	if d["koreanNumber"] != "+821011111111" || d["status"] != "sim_handed" {
		t.Fatalf("deal = %v", d)
	}
	// A changed number keeps the old one, which still matches a sheet.
	d = f.call(t, f.agent, "PATCH", "/admin/v1/kt/deals/"+id, map[string]any{"version": d["version"], "koreanNumber": "010-3333-3333"}, 200)
	if d["koreanNumber"] != "+821033333333" || len(d["pastNumbers"].([]any)) != 1 {
		t.Fatalf("deal after number change = %v", d)
	}
	f.call(t, f.agent, "PATCH", "/admin/v1/kt/deals/"+id, map[string]any{"version": 1, "note": "stale"}, 409)
	// The agent enters the commission but doesn't read it back; the admin does.
	d = f.call(t, f.agent, "PATCH", "/admin/v1/kt/deals/"+id, map[string]any{"version": d["version"], "commissionAmount": 10000, "commissionCurrency": "KRW"}, 200)
	if d["commissionAmount"] != nil || d["hasCommission"] != true {
		t.Fatalf("agent's answer shows the commission: %v", d)
	}
	f.call(t, f.view, "PATCH", "/admin/v1/kt/deals/"+id, map[string]any{"version": d["version"], "commissionAmount": 1}, 403)
	if ad := f.call(t, f.admin, "GET", "/admin/v1/kt/deals/"+id, nil, 200); ad["commissionAmount"] != float64(10000) {
		t.Fatalf("admin sees no commission: %v", ad)
	}
	if ag := f.call(t, f.agent, "GET", "/admin/v1/kt/deals/"+id, nil, 200); ag["commissionAmount"] != nil || ag["hasCommission"] != true {
		t.Fatalf("agent sees the commission: %v", ag)
	}
	// Cancelling needs a reason, and frees the student for a new number.
	f.call(t, f.agent, "PATCH", "/admin/v1/kt/deals/"+id, map[string]any{"version": d["version"], "status": "cancelled"}, 400)
	f.call(t, f.agent, "PATCH", "/admin/v1/kt/deals/"+id, map[string]any{"version": d["version"], "status": "cancelled", "cancelReason": "left Korea"}, 200)
	f.deal(t, a, "010-4444-4444")
	list := f.call(t, f.agent, "GET", "/admin/v1/kt/deals?status=open&q=0104444", nil, 200)
	if n := len(list["items"].([]any)); n != 1 {
		t.Fatalf("search by number found %d", n)
	}
}

// fakeFeed stands in for Bitrix24: KT items to read, flight dates by contact, and a record of every write.
type fakeFeed struct {
	notAsked   []string
	items      []kt.Item
	flights    map[int64]time.Time
	requested  []int64     // contacts KTRequest was called for
	recorded   []kt.Record // what KTRecord wrote
	recordedOn []int64     // …to which item
	fail       error       // every write fails with this while set
	noItem     bool        // KTRequest finds no Bitrix24 item
}

func (f *fakeFeed) KTItems(context.Context) ([]kt.Item, error) { return f.items, nil }

func (f *fakeFeed) KTItemsOf(_ context.Context, contact int64) ([]kt.Item, error) {
	var out []kt.Item
	for _, it := range f.items {
		if it.ContactID == contact {
			out = append(out, it)
		}
	}
	return out, nil
}

// KTAsked: everyone but notAsked has asked for a KT number.
func (f *fakeFeed) KTAsked(_ context.Context, student string) (bool, error) {
	return !slices.Contains(f.notAsked, student), nil
}

func (f *fakeFeed) KTFlight(_ context.Context, contact int64) (*time.Time, error) {
	if at, ok := f.flights[contact]; ok {
		return &at, nil
	}
	return nil, nil
}

func (f *fakeFeed) KTRequest(_ context.Context, contact int64) (string, error) {
	if f.fail != nil {
		return "", f.fail
	}
	if f.noItem {
		return "", kt.ErrNotInBitrix
	}
	f.requested = append(f.requested, contact)
	return "d4", nil
}

func (f *fakeFeed) KTRecord(_ context.Context, _ int, item int64, r kt.Record) error {
	if f.fail != nil {
		return f.fail
	}
	f.recorded, f.recordedOn = append(f.recorded, r), append(f.recordedOn, item)
	return nil
}

func TestBackfill(t *testing.T) {
	f := setup(t)
	a := f.student(t, "Батбаяр", "Ганболд")
	b := f.student(t, "Ану", "Бат")
	c := f.student(t, "Хулан", "Цогт")
	d := f.student(t, "Сарнай", "Болд")
	// Contact ids from earlier runs stay in the shared test database, so this run picks fresh ones.
	f.env.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id between 900000 and 900003`)
	for i, s := range []who{a, b, c, d} {
		f.env.Exec(t, `update app.students set bitrix_contact_id = $2 where account_id = $1`, s.id, 900000+i)
	}
	f.deal(t, c, "010-3333-3333") // already typed in by hand: linked, not copied twice
	created := time.Date(2026, 8, 20, 3, 0, 0, 0, time.UTC)
	f.env.App.KT.SetFeed(&fakeFeed{items: []kt.Item{
		{EntityType: 1042, ID: 1, ContactID: 900000, Stage: "paid", Number: "010-1111-1111", Connected: "2026-08-25T00:00:00+09:00", Created: created},
		{EntityType: 1046, ID: 2, ContactID: 900001, Stage: "new", Number: "+82 10 2222 2222", Created: created},
		{EntityType: 1046, ID: 3, ContactID: 900002, Stage: "paid", Number: "01033333333", Created: created},
		{EntityType: 1042, ID: 4, ContactID: 900003, Stage: "paid", Number: "010-123", Created: created},           // bad number
		{EntityType: 1042, ID: 5, ContactID: 123, Stage: "paid", Number: "010-5555-5555", Created: created},        // no student
		{EntityType: 1042, ID: 6, ContactID: 900003, Stage: "not_paid", Number: "010-6666-6666", Created: created}, // not paid
		{EntityType: 1042, ID: 7, ContactID: 900003, Stage: "paid", Number: "010-7777-7777", Carrier: "SKT"},       // another carrier
	}})
	res := f.call(t, f.agent, "POST", "/admin/v1/kt/deals/backfill", nil, 200)
	if res["created"] != float64(2) || res["linked"] != float64(1) || res["noStudent"] != float64(1) || res["notPaid"] != float64(1) ||
		len(res["problems"].([]any)) != 2 {
		t.Fatalf("backfill = %v", res)
	}
	var handed string
	if err := f.env.Pool.QueryRow(context.Background(), `select sim_handed_on::text from app.kt_deals where bitrix_item_id = 1`).Scan(&handed); err != nil || handed != "2026-08-25" {
		t.Fatalf("sim handed on = %q, %v (the connected date)", handed, err)
	}
	// Running it again copies nothing twice.
	res = f.call(t, f.agent, "POST", "/admin/v1/kt/deals/backfill", nil, 200)
	if res["created"] != float64(0) || res["existing"] != float64(3) {
		t.Fatalf("second backfill = %v", res)
	}
}

/* ───────────── The monthly sheet ───────────── */

func TestMonthlySheetFlow(t *testing.T) {
	f := setup(t)
	bat := f.student(t, "Батбаяр", "Ганболд")
	anu := f.student(t, "Ану", "Бат")
	hul := f.student(t, "Хулан", "Цогт")
	sar := f.student(t, "Сарнай", "Болд") // has a number, missing from the sheet
	f.deal(t, bat, "010-1111-1111")
	f.deal(t, anu, "010-2222-2222")
	hulDeal := f.deal(t, hul, "010-3333-3333")
	f.deal(t, sar, "010-4444-4444")

	file := sheet(t,
		[]any{"BATBAYAR", 1011111111, 45000, "2026-12-25"},       // Excel dropped the 0
		[]any{"ANU", "+82 10 2222 2222", "₩55,000", 46016 + 365}, // a date cell: 2026-12-25
		[]any{"HULAN", "010-9999-9999", 30000, "12/25"},          // Хулан's number isn't on file
		[]any{"NOBODY", "010-8888-8888", 1000, "2026-12-25"},     // nobody's
	)
	f.upload(t, f.acct, "/admin/v1/kt/imports", map[string]string{"month": "2026-12"}, "kt-12.xlsx", file, 403)
	rev := f.upload(t, f.agent, "/admin/v1/kt/imports", map[string]string{"month": "2026-12"}, "kt-12.xlsx", file, 201)
	imp := rev["import"].(map[string]any)
	id := imp["id"].(string)
	cm := imp["columnMap"].(map[string]any)
	if cm["phone"] != float64(1) || cm["amount"] != float64(2) || cm["dueDate"] != float64(3) || cm["headerRow"] != float64(1) {
		t.Fatalf("column guess = %v", cm)
	}
	rows := rowsOf(rev)
	if rows[2]["match"] != "matched" || rows[3]["match"] != "matched" || rows[3]["dueOn"] != "2026-12-25" || rows[4]["match"] != "unmatched" {
		t.Fatalf("rows = %v", rows)
	}
	if n := len(rev["needsDecision"].([]any)); n != 2 {
		t.Fatalf("needs decision = %v", rev["needsDecision"])
	}
	if miss := rev["missing"].([]any); len(miss) != 2 { // Хулан (her row didn't match) and Сарнай
		t.Fatalf("missing = %v", miss)
	}
	// Nothing goes out while rows wait.
	f.call(t, f.agent, "POST", "/admin/v1/kt/imports/"+id+"/publish", nil, 409)
	// Row 4 is Хулан's new number: linking it moves her number. Row 5 is nobody's: ignored, with a note.
	f.call(t, f.agent, "POST", "/admin/v1/kt/imports/"+id+"/rows/5/decision", map[string]any{"action": "ignore"}, 400)
	f.call(t, f.agent, "POST", "/admin/v1/kt/imports/"+id+"/rows/4/decision", map[string]any{"action": "link", "dealId": hulDeal}, 200)
	rev = f.call(t, f.agent, "POST", "/admin/v1/kt/imports/"+id+"/rows/5/decision", map[string]any{"action": "ignore", "note": "not ours"}, 200)
	if n := len(rev["needsDecision"].([]any)); n != 0 {
		t.Fatalf("still needs decision: %v", rev["needsDecision"])
	}
	f.call(t, f.agent, "POST", "/admin/v1/kt/imports/"+id+"/publish", nil, 200)
	if f.ktMessages(t, bat) != 1 || f.ktMessages(t, anu) != 1 || f.ktMessages(t, hul) != 1 || f.ktMessages(t, sar) != 0 {
		t.Fatal("each student with a bill gets one message, and only they")
	}
	var hulNumber string
	_ = f.env.Pool.QueryRow(context.Background(), `select korean_number from app.kt_deals where id = $1`, hulDeal).Scan(&hulNumber)
	if hulNumber != "+821099999999" {
		t.Fatalf("Хулан's number after linking = %s", hulNumber)
	}
	// No push carries the amount or an account.
	if n := f.count(t, `select count(*) from app.notifications where data->>'route' = '/partners/kt' and (body ~ '[0-9]{4,}' or title ~ '[0-9]{4,}')`); n != 0 {
		t.Fatalf("%d KT messages carry an amount", n)
	}

	// The students see their own bill; the account shows once it exists.
	home := f.call(t, bat, "GET", "/v1/kt", nil, 200)
	b := billOf(t, home)
	if b["amountKrw"] != float64(45000) || b["dueOn"] != "2026-12-25" || b["state"] != "due" || home["payTo"] != nil {
		t.Fatalf("Батбаяр's KT screen = %v", home)
	}
	if b["editReason"] != nil && b["editReason"] != "" {
		t.Fatalf("the student sees staff notes: %v", b)
	}
	batBill := b["id"].(string)
	anuBill := billOf(t, f.call(t, anu, "GET", "/v1/kt", nil, 200))["id"].(string)
	f.call(t, anu, "POST", "/v1/kt/bills/"+batBill+"/paid", nil, 404) // not hers
	f.call(t, f.agent, "POST", "/v1/kt/bills/"+batBill+"/paid", nil, 403)
	home = f.call(t, bat, "POST", "/v1/kt/bills/"+batBill+"/paid", nil, 200)
	if billOf(t, home)["state"] != "marked_paid" || home["canUndoPaid"] != true {
		t.Fatalf("after I paid = %v", home)
	}
	f.call(t, anu, "POST", "/v1/kt/bills/"+anuBill+"/paid", nil, 200)
	// The undo closes at midnight Seoul time.
	f.setClock(time.Date(2026, 12, 11, 0, 30, 0, 0, seoul))
	f.call(t, anu, "DELETE", "/v1/kt/bills/"+anuBill+"/paid", nil, 409)
	f.setClock(time.Date(2026, 12, 10, 10, 0, 0, 0, seoul))

	list := f.call(t, f.acct, "GET", "/admin/v1/kt/bills?month=2026-12", nil, 200)
	if n := len(list["items"].([]any)); n != 3 {
		t.Fatalf("bills = %d", n)
	}
	if tot := list["totals"].(map[string]any); tot["marked_paid"] != float64(100000) || tot["due"] != float64(30000) {
		t.Fatalf("totals = %v", tot)
	}

	// The same month again: Батбаяр's amount is the same (his paid mark stays), Ану's changed (hers goes, and she
	// is told), Хулан is no longer on it (her bill is withdrawn).
	file2 := sheet(t,
		[]any{"BATBAYAR", "010-1111-1111", 45000, "2026-12-25"},
		[]any{"ANU", "010-2222-2222", 60000, "2026-12-25"},
	)
	rev = f.upload(t, f.agent, "/admin/v1/kt/imports", map[string]string{"month": "2026-12"}, "kt-12-fixed.xlsx", file2, 201)
	id2 := rev["import"].(map[string]any)["id"].(string)
	changes := map[string]map[string]any{}
	for _, c := range rev["changes"].([]any) {
		ch := c.(map[string]any)
		changes[ch["studentId"].(string)] = ch
	}
	if changes[anu.id]["kind"] != "amount" || changes[anu.id]["losesPaidMark"] != true || changes[hul.id]["kind"] != "removed" || changes[bat.id] != nil {
		t.Fatalf("changes = %v", changes)
	}
	f.call(t, f.agent, "POST", "/admin/v1/kt/imports/"+id2+"/publish", nil, 200)
	if s := billOf(t, f.call(t, bat, "GET", "/v1/kt", nil, 200)); s["state"] != "marked_paid" || s["id"] != batBill {
		t.Fatalf("Батбаяр's bill after the second sheet = %v", s)
	}
	if s := billOf(t, f.call(t, anu, "GET", "/v1/kt", nil, 200)); s["state"] != "due" || s["amountKrw"] != float64(60000) {
		t.Fatalf("Ану's bill after the second sheet = %v", s)
	}
	if f.ktMessages(t, anu) != 2 || f.ktMessages(t, bat) != 1 {
		t.Fatal("Ану is told her bill changed; Батбаяр hears nothing new")
	}
	if h := f.call(t, hul, "GET", "/v1/kt", nil, 200); h["bill"] != nil {
		t.Fatalf("Хулан still sees a bill: %v", h["bill"])
	}
	first := f.call(t, f.agent, "GET", "/admin/v1/kt/imports/"+id, nil, 200)
	if first["import"].(map[string]any)["status"] != "replaced" {
		t.Fatalf("first sheet = %v", first["import"])
	}

	// The very same file a third time: the agent confirms it's on purpose.
	rev = f.upload(t, f.agent, "/admin/v1/kt/imports", map[string]string{"month": "2026-12"}, "again.xlsx", file2, 201)
	id3 := rev["import"].(map[string]any)["id"].(string)
	if rev["sameFileAs"] == nil {
		t.Fatal("the same file isn't flagged")
	}
	f.call(t, f.agent, "POST", "/admin/v1/kt/imports/"+id3+"/publish", nil, 409)
	f.call(t, f.agent, "POST", "/admin/v1/kt/imports/"+id3+"/publish", map[string]any{"confirmSameFile": true}, 200)
	if f.ktMessages(t, anu) != 2 || f.ktMessages(t, bat) != 1 {
		t.Fatal("publishing the same sheet again messaged someone")
	}

	// Withdrawn: bills hidden, and the students told.
	f.call(t, f.agent, "POST", "/admin/v1/kt/imports/"+id3+"/withdraw", map[string]any{}, 400)
	f.call(t, f.agent, "POST", "/admin/v1/kt/imports/"+id3+"/withdraw", map[string]any{"reason": "KT sent the wrong month"}, 200)
	if h := f.call(t, anu, "GET", "/v1/kt", nil, 200); h["bill"] != nil {
		t.Fatalf("a withdrawn bill still shows: %v", h["bill"])
	}
	f.call(t, f.agent, "POST", "/admin/v1/kt/imports/"+id3+"/withdraw", map[string]any{"reason": "again"}, 409)

	// The corrected sheet, same amounts: Батбаяр's paid mark comes back and he hears he needn't pay again; Ану hadn't paid.
	file4 := sheet(t,
		[]any{"BATBAYAR", "010-1111-1111", 45000, "2026-12-28"},
		[]any{"ANU", "010-2222-2222", 60000, "2026-12-28"},
	)
	rev = f.upload(t, f.agent, "/admin/v1/kt/imports", map[string]string{"month": "2026-12"}, "corrected.xlsx", file4, 201)
	f.call(t, f.agent, "POST", "/admin/v1/kt/imports/"+rev["import"].(map[string]any)["id"].(string)+"/publish", nil, 200)
	if s := billOf(t, f.call(t, bat, "GET", "/v1/kt", nil, 200)); s["state"] != "marked_paid" || s["dueOn"] != "2026-12-28" {
		t.Fatalf("Батбаяр's bill after the corrected sheet = %v", s)
	}
	if s := billOf(t, f.call(t, anu, "GET", "/v1/kt", nil, 200)); s["state"] != "due" {
		t.Fatalf("Ану's bill after the corrected sheet = %v", s)
	}
	if f.ktMessages(t, bat) != 3 || f.ktMessages(t, anu) != 4 {
		t.Fatal("both are told the bill was withdrawn, then that it is back")
	}
}

func TestSheetProblems(t *testing.T) {
	f := setup(t)
	f.upload(t, f.agent, "/admin/v1/kt/imports", map[string]string{"month": "2026-12"}, "photo.jpg", []byte{0xFF, 0xD8, 0xFF, 0xE0}, 422)
	f.upload(t, f.agent, "/admin/v1/kt/imports", map[string]string{"month": "December"}, "kt.csv", []byte("a,b\n"), 400)
	// A sheet without recognisable headings: the agent picks the columns.
	csv := "x,y,z,w\nBATBAYAR,010-1111-1111,45000,2026-12-25\n"
	a := f.student(t, "Батбаяр", "Ганболд")
	f.deal(t, a, "010-1111-1111")
	rev := f.upload(t, f.agent, "/admin/v1/kt/imports", map[string]string{"month": "2026-12"}, "kt.csv", []byte(csv), 201)
	id := rev["import"].(map[string]any)["id"].(string)
	rev = f.call(t, f.agent, "PUT", "/admin/v1/kt/imports/"+id+"/columns",
		map[string]any{"sheet": "CSV", "headerRow": 1, "phone": 1, "amount": 2, "dueDate": 3, "name": 0}, 200)
	if r := rowsOf(rev)[2]; r["match"] != "matched" || r["amountKrw"] != float64(45000) {
		t.Fatalf("row after choosing columns = %v", r)
	}
	f.call(t, f.agent, "POST", "/admin/v1/kt/imports/"+id+"/publish", nil, 200)
	f.call(t, f.agent, "PUT", "/admin/v1/kt/imports/"+id+"/columns",
		map[string]any{"sheet": "CSV", "headerRow": 1, "phone": 1, "amount": 2, "dueDate": 3, "name": 0}, 409) // published
	// The next upload starts from the columns used last time.
	set := f.call(t, f.agent, "GET", "/admin/v1/kt/settings", nil, 200)
	if set["sheet"].(map[string]any)["phone"] != float64(1) {
		t.Fatalf("remembered columns = %v", set["sheet"])
	}
}

/* ───────────── Receipts ───────────── */

func TestReceipt(t *testing.T) {
	f := setup(t)
	s := f.student(t, "Батбаяр", "Ганболд")
	other := f.student(t, "Ану", "Бат")
	f.deal(t, s, "010-1111-1111")
	rev := f.upload(t, f.agent, "/admin/v1/kt/imports", map[string]string{"month": "2026-12"}, "kt.xlsx",
		sheet(t, []any{"BATBAYAR", "010-1111-1111", 45000, "2026-12-25"}), 201)
	f.call(t, f.agent, "POST", "/admin/v1/kt/imports/"+rev["import"].(map[string]any)["id"].(string)+"/publish", nil, 200)
	bill := billOf(t, f.call(t, s, "GET", "/v1/kt", nil, 200))["id"].(string)

	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 100)...)
	f.upload(t, other, "/v1/kt/bills/"+bill+"/receipt", nil, "r.png", png, 404)
	f.upload(t, s, "/v1/kt/bills/"+bill+"/receipt", nil, "r.exe", []byte("MZ\x90\x00not an image"), 415)
	heic := append([]byte("\x00\x00\x00\x18ftypheic"), make([]byte, 100)...)
	home := f.upload(t, s, "/v1/kt/bills/"+bill+"/receipt", nil, "IMG_0001.HEIC", heic, 200)
	if b := billOf(t, home); b["state"] != "marked_paid" || b["hasReceipt"] != true {
		t.Fatalf("after a receipt = %v", b)
	}
	home = f.upload(t, s, "/v1/kt/bills/"+bill+"/receipt", nil, "r.png", png, 200)
	if n := len(f.store.Keys()); n != 2 { // the sheet and the second receipt; the first receipt was replaced
		t.Fatalf("stored files = %v", f.store.Keys())
	}
	// Receipts are for admins and the KT agent (the design's roles table); accounting reads bills, not receipts.
	f.call(t, f.agent, "GET", "/admin/v1/kt/bills/"+bill+"/receipt", nil, 200)
	f.call(t, f.acct, "GET", "/admin/v1/kt/bills/"+bill+"/receipt", nil, 403)
	_ = home
}

/* ───────────── Reminders ───────────── */

func TestReminders(t *testing.T) {
	f := setup(t)
	s := f.student(t, "Батбаяр", "Ганболд")
	paid := f.student(t, "Ану", "Бат")
	zero := f.student(t, "Хулан", "Цогт")
	f.deal(t, s, "010-1111-1111")
	f.deal(t, paid, "010-2222-2222")
	f.deal(t, zero, "010-3333-3333")
	rev := f.upload(t, f.agent, "/admin/v1/kt/imports", map[string]string{"month": "2026-12"}, "kt.xlsx", sheet(t,
		[]any{"BATBAYAR", "010-1111-1111", 45000, "2026-12-25"},
		[]any{"ANU", "010-2222-2222", 45000, "2026-12-25"},
		[]any{"HULAN", "010-3333-3333", 0, "2026-12-25"},
	), 201)
	f.call(t, f.agent, "POST", "/admin/v1/kt/imports/"+rev["import"].(map[string]any)["id"].(string)+"/publish", nil, 200)
	f.call(t, paid, "POST", "/v1/kt/bills/"+billOf(t, f.call(t, paid, "GET", "/v1/kt", nil, 200))["id"].(string)+"/paid", nil, 200)
	base := f.ktMessages(t, s)

	// 3 days before, but before 9:00 Seoul: nothing yet.
	f.setClock(time.Date(2026, 12, 22, 8, 0, 0, 0, seoul))
	f.runHourly(t)
	if f.ktMessages(t, s) != base {
		t.Fatal("a reminder went out before 9:00")
	}
	f.setClock(time.Date(2026, 12, 22, 9, 5, 0, 0, seoul))
	f.runHourly(t)
	f.runHourly(t) // twice in the hour: still one reminder
	if f.ktMessages(t, s) != base+1 {
		t.Fatalf("3-day reminders = %d", f.ktMessages(t, s)-base)
	}
	if f.ktMessages(t, paid) != 1 || f.ktMessages(t, zero) != 0 {
		t.Fatal("a reminder reached a student who marked it paid, or one with nothing to pay")
	}
	// The due day.
	f.setClock(time.Date(2026, 12, 25, 11, 0, 0, 0, seoul))
	f.runHourly(t)
	if f.ktMessages(t, s) != base+2 {
		t.Fatal("no due-day reminder")
	}
	// Overdue shows on the bill.
	f.setClock(time.Date(2026, 12, 26, 9, 0, 0, 0, seoul))
	if b := billOf(t, f.call(t, s, "GET", "/v1/kt", nil, 200)); b["overdue"] != true {
		t.Fatalf("not overdue: %v", b)
	}
	// A fix to the amount starts the reminders over, and tells the student.
	f.setClock(time.Date(2026, 12, 22, 10, 0, 0, 0, seoul))
	b := billOf(t, f.call(t, s, "GET", "/v1/kt", nil, 200))
	f.call(t, f.agent, "PATCH", "/admin/v1/kt/bills/"+b["id"].(string), map[string]any{"amountKrw": 50000}, 400) // reason
	f.call(t, f.agent, "PATCH", "/admin/v1/kt/bills/"+b["id"].(string), map[string]any{"amountKrw": 50000, "reason": "KT corrected it"}, 200)
	if f.ktMessages(t, s) != base+3 {
		t.Fatal("the student isn't told of the new amount")
	}
}

/* ───────────── The pay-to account ───────────── */

func TestPayToAccount(t *testing.T) {
	f := setup(t)
	s := f.student(t, "Батбаяр", "Ганболд")
	f.deal(t, s, "010-1111-1111")
	rev := f.upload(t, f.agent, "/admin/v1/kt/imports", map[string]string{"month": "2026-12"}, "kt.xlsx",
		sheet(t, []any{"BATBAYAR", "010-1111-1111", 45000, "2026-12-25"}), 201)
	f.call(t, f.agent, "POST", "/admin/v1/kt/imports/"+rev["import"].(map[string]any)["id"].(string)+"/publish", nil, 200)
	before := f.ktMessages(t, s)

	acct := map[string]any{"bank": "KB국민은행", "accountName": "KT Corp", "accountNumber": "123-456-789012", "note": "Write your phone number", "reason": "KT's account"}
	c := f.call(t, f.admin, "POST", "/admin/v1/kt/pay-to/changes", acct, 201)
	if c["needsApproval"] != false || c["status"] != "pending" {
		t.Fatalf("change = %v (one admin: no second approval)", c)
	}
	f.call(t, f.admin, "POST", "/admin/v1/kt/pay-to/changes", acct, 409) // one at a time
	f.runHourly(t)
	if h := f.call(t, s, "GET", "/v1/kt", nil, 200); h["payTo"] != nil {
		t.Fatal("the account went live before its 24 hours")
	}
	f.env.Exec(t, `update app.kt_pay_to_changes set effective_at = now() - interval '1 minute' where id = $1`, c["id"])
	f.runHourly(t)
	h := f.call(t, s, "GET", "/v1/kt", nil, 200)
	pt, _ := h["payTo"].(map[string]any)
	if pt == nil || pt["accountNumber"] != "123-456-789012" || h["payToChangedOn"] == nil {
		t.Fatalf("after going live = %v", h)
	}
	if f.ktMessages(t, s) != before+1 {
		t.Fatal("the student isn't told the account changed")
	}
	if n := f.count(t, `select count(*) from app.notifications where account_id = $1 and body like '%789012%'`, s.id); n != 0 {
		t.Fatal("a message carries the account number")
	}

	// With two admins, the other one approves; the one who asked can't.
	admin2 := f.staff(t, auth.RoleConsultant, "admin")
	acct["accountNumber"] = "999-999"
	c = f.call(t, admin2, "POST", "/admin/v1/kt/pay-to/changes", acct, 201)
	if c["needsApproval"] != true {
		t.Fatalf("change = %v (two admins)", c)
	}
	id := c["id"].(string)
	f.env.Exec(t, `update app.kt_pay_to_changes set effective_at = now() - interval '1 minute' where id = $1`, id)
	f.runHourly(t)
	if h := f.call(t, s, "GET", "/v1/kt", nil, 200); h["payTo"].(map[string]any)["accountNumber"] != "123-456-789012" {
		t.Fatal("an unapproved change went live")
	}
	// Only the other admin is offered Approve.
	for _, c := range []struct {
		u    who
		want bool
	}{{f.admin, true}, {admin2, false}, {f.agent, false}} {
		if got := f.call(t, c.u, "GET", "/admin/v1/kt/pay-to", nil, 200); got["canApprove"] != c.want {
			t.Fatalf("canApprove = %v, want %v", got["canApprove"], c.want)
		}
	}
	f.call(t, admin2, "POST", "/admin/v1/kt/pay-to/changes/"+id+"/approve", nil, 403)
	f.call(t, f.agent, "POST", "/admin/v1/kt/pay-to/changes/"+id+"/approve", nil, 403)
	// The agent may cancel it instead.
	f.call(t, f.agent, "POST", "/admin/v1/kt/pay-to/changes/"+id+"/cancel", nil, 200)
	f.call(t, f.admin, "POST", "/admin/v1/kt/pay-to/changes/"+id+"/approve", nil, 409)
	// Asked again and approved: it goes live at once, since its time has passed.
	c = f.call(t, admin2, "POST", "/admin/v1/kt/pay-to/changes", acct, 201)
	f.env.Exec(t, `update app.kt_pay_to_changes set effective_at = now() - interval '1 minute' where id = $1`, c["id"])
	f.call(t, f.admin, "POST", "/admin/v1/kt/pay-to/changes/"+c["id"].(string)+"/approve", nil, 200)
	if h := f.call(t, s, "GET", "/v1/kt", nil, 200); h["payTo"].(map[string]any)["accountNumber"] != "999-999" {
		t.Fatal("the approved change isn't live")
	}
	got := f.call(t, f.agent, "GET", "/admin/v1/kt/pay-to", nil, 200)
	if len(got["history"].([]any)) != 3 || got["pending"] != nil {
		t.Fatalf("pay-to history = %v", got)
	}
	f.call(t, f.acct, "GET", "/admin/v1/kt/pay-to", nil, 403)
}
