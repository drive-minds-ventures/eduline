package crm_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/contractdoc"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// contractDeal makes a [ТЕСТ] deal ready for the contract stage, with the given fields on top.
func (e env) contractDeal(t *testing.T, admin string, cat int, stage string, extra map[string]any) int64 {
	t.Helper()
	made := decode[struct {
		ID int64 `json:"id"`
	}](t, e.do(t, "POST", "/admin/v1/crm/test/records", admin, map[string]any{"categoryId": cat, "email": "contract@example.com", "phone": "99112233"}), 200)
	t.Cleanup(func() { e.Exec(t, `delete from app.crm_test_records where item_id = $1`, made.ID) })
	fill := decode[struct {
		Values map[string]any `json:"values"`
	}](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/test/fill/2/%d", made.ID), admin, map[string]any{"stageId": stage}), 200)
	fields := map[string]any{}
	for k, v := range fill.Values {
		fields[k] = v
	}
	for k, v := range extra {
		fields[k] = v
	}
	decode[map[string]any](t, e.do(t, "PATCH", fmt.Sprintf("/admin/v1/crm/record/2/%d", made.ID), admin, map[string]any{"fields": fields}), 200)
	e.contractReady(t, admin, made.ID, cat)
	return made.ID
}

// contractReady fills in everything the deal's contract needs, for tests that go straight past it.
func (e env) contractReady(t *testing.T, admin string, deal int64, cat int) {
	t.Helper()
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d", deal)
	stage := map[int]string{3: "C3:UC_OQQN2T", 5: "C5:PREPARATION", 7: "C7:PREPAYMENT_INVOICE", 9: "C9:EXECUTING"}[cat]
	fill := decode[struct{ Values map[string]any }](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/test/fill/2/%d", deal), admin, map[string]any{"stageId": stage}), 200)
	fill.Values[map[int]string{3: "UF_CRM_1782108767", 5: "UF_CRM_1785660288", 7: "UF_CRM_1785660288", 9: "UF_CRM_1785660288"}[cat]] = "1" // the teacher or consultant: the test lab fills people only for staff with a Bitrix24 user
	decode[map[string]any](t, e.do(t, "PATCH", path, admin, map[string]any{"fields": fill.Values}), 200)
	e.contractInfo(t, admin, deal)
}

// contractInfo fills in the student's and parents' details the deal's contract needs.
func (e env) contractInfo(t *testing.T, tok string, deal int64) {
	t.Helper()
	path := fmt.Sprintf("/admin/v1/crm/record/2/%d/contract-info", deal)
	info := decode[contractInfoOut](t, e.do(t, "GET", path, tok, nil), 200)
	all, answers := map[string]string{"lastName": "Бат", "firstName": "Номин", "registrationNo": "УБ99112233", "passportNo": "E1234567",
		"phone": "99112233", "phone2": "88112233", "email": "contract@example.com", "facebook": "fb.com/test", "address": "УБ, СБД",
		"parentPhone": "99001122", "parentPhone2": "99001133", "parentFacebook": "fb.com/parent"}, map[string]string{}
	for _, f := range info.Fields {
		if !f.Filled {
			answers[f.Key] = all[f.Key]
		}
	}
	if left := decode[contractInfoOut](t, e.do(t, "PUT", path, tok, map[string]any{"answers": answers}), 200).missing(); len(left) > 0 {
		t.Fatalf("still missing: %v", left)
	}
}

type contractInfoOut struct {
	FormKey string
	Fields  []struct {
		Key    string
		Filled bool
	}
}

func (c contractInfoOut) missing() (out []string) {
	for _, f := range c.Fields {
		if !f.Filled {
			out = append(out, f.Key)
		}
	}
	return out
}

// contractCode: program and branch, intake year and month, then the number in that intake.
var contractCode = regexp.MustCompile(`^(D2KR|D2MN|D4MN|ACMN)\d{4}-\d{6}$`)

// checkContract moves the deal to its contract stage and checks the app made the contract: the robot's skip flag,
// the stored PDF and its public link.
func (e env) checkContract(t *testing.T, admin string, deal int64, stage string) cardOut {
	t.Helper()
	decode[map[string]any](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/2/%d/stage", deal), admin, map[string]any{"stageId": stage}), 200)
	// The two new fields aren't in the portal schema the card shows yet: read them from the demo portal.
	var got struct {
		Item map[string]any `json:"item"`
	}
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.get", map[string]any{"entityTypeId": 2, "id": deal}, &got); err != nil {
		t.Fatal(err)
	}
	c := e.card(t, admin, 2, deal)
	if c.StageID != stage || got.Item["UF_CRM_CONTRACT_BY_APP"] != "Y" {
		t.Fatalf("after the move: %s %v", c.StageID, got.Item["UF_CRM_CONTRACT_BY_APP"])
	}
	link, _ := got.Item["UF_CRM_CONTRACT_PDF_URL"].(string)
	i := strings.Index(link, "/v1/contract/file/")
	if i < 0 {
		t.Fatalf("contract link: %q", link)
	}
	if r := e.do(t, "GET", link[i:], "", nil); r.Code != 302 {
		t.Fatalf("contract link answered %d", r.Code)
	}
	if r := e.do(t, "GET", "/v1/contract/file/"+strings.Repeat("x", 32), "", nil); r.Code != 404 {
		t.Fatalf("unknown contract link answered %d", r.Code)
	}
	var title, code string
	if err := e.Pool.QueryRow(t.Context(), `select title, coalesce(code, '') from app.contract_app_documents where deal_id = $1 order by id desc limit 1`, deal).
		Scan(&title, &code); err != nil || !contractCode.MatchString(code) || title != "Гэрээ "+code {
		t.Fatalf("stored contract: %q %q %v", title, code, err)
	}
	return c
}

// With CRM_CONTRACTS the move to 4.1 puts the fee and the contract on a [ТЕСТ] deal in place of robots 349/413.
func TestContractMadeHere(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMContracts = "test" })}
	e.Deps.Storage = storage.NewMemory()
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")

	t.Run("Korea", func(t *testing.T) {
		// A master's student with two 300k schools: the first in full, the second halved.
		deal := e.contractDeal(t, admin, 9, "C9:EXECUTING", map[string]any{
			"UF_CRM_1785657202": "719", "UF_CRM_1785406192": "149", "UF_CRM_1785639619": "263", "UF_CRM_1795152770637": ""})
		c := e.checkContract(t, admin, deal, "C9:EXECUTING")
		if fmt.Sprint(c.Values["UF_CRM_1795152318460"]) != "2751" {
			t.Fatalf("KR fee type: %v", c.Values["UF_CRM_1795152318460"])
		}
		if got := fmt.Sprint(c.Values["OPPORTUNITY"]); got != "450000" {
			t.Fatalf("fee: %s, want 450000", got)
		}
		if s, _ := c.Values["UF_CRM_1795359989"].(string); !strings.Contains(s, " болон ") {
			t.Fatalf("contract schools: %q", s)
		}
	})
	t.Run("Korea program price", func(t *testing.T) {
		// School 153/227 costs 300k for any program; a master's price added later wins, once, though it is chosen twice.
		e.Exec(t, `insert into app.contract_prices (category_id, program, school_ids, product_id, price, updated_by)
			values (9, '719', '{153,227,285,343,401}', 977, 100000, 'program-price-test')`)
		t.Cleanup(func() { e.Exec(t, `delete from app.contract_prices where updated_by = 'program-price-test'`) })
		deal := e.contractDeal(t, admin, 9, "C9:EXECUTING", map[string]any{
			"UF_CRM_1785657202": "719", "UF_CRM_1785406192": "153", "UF_CRM_1785639619": "227", "UF_CRM_1795152770637": ""})
		c := e.checkContract(t, admin, deal, "C9:EXECUTING")
		if got := fmt.Sprint(c.Values["OPPORTUNITY"]); got != "100000" {
			t.Fatalf("fee: %s, want 100000", got)
		}
	})
	t.Run("Mongolia", func(t *testing.T) {
		deal := e.contractDeal(t, admin, 7, "C7:PREPAYMENT_INVOICE", map[string]any{"UF_CRM_1789377157591": "1839"})
		c := e.checkContract(t, admin, deal, "C7:PREPAYMENT_INVOICE")
		if got := fmt.Sprint(c.Values["OPPORTUNITY"]); got != "385000" {
			t.Fatalf("fee: %s, want 385000 (770000 at 50%%)", got)
		}
		var rows struct {
			ProductRows []map[string]any `json:"productRows"`
		}
		if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.productrow.list", map[string]any{"filter": map[string]any{"=ownerType": "D", "=ownerId": deal}}, &rows); err != nil || len(rows.ProductRows) != 1 {
			t.Fatalf("rows %v %v", rows, err)
		}
		// As the robots' rows: the price the student pays, the list price and the discount as a rate and a sum.
		if r := rows.ProductRows[0]; fmt.Sprint(r["price"], r["priceNetto"], r["discountRate"], r["discountSum"]) != "385000 770000 50 385000" {
			t.Fatalf("row %v", r)
		}
	})
	t.Run("Mongolia free", func(t *testing.T) {
		// "1 сургууль - 0₮": 100% off, which Bitrix24 only takes with the discount sum.
		deal := e.contractDeal(t, admin, 7, "C7:PREPAYMENT_INVOICE", map[string]any{"UF_CRM_1789377157591": "1837"})
		c := e.checkContract(t, admin, deal, "C7:PREPAYMENT_INVOICE")
		if got := fmt.Sprint(c.Values["OPPORTUNITY"]); got != "0" {
			t.Fatalf("fee: %s, want 0", got)
		}
	})
	t.Run("Language course", func(t *testing.T) {
		// Robot 261: "Үндсэн" 330,000₮ less the deal's 10%, template 55, and the "fee added" flag for robot 263.
		deal := e.contractDeal(t, admin, 5, "C5:PREPARATION", map[string]any{"UF_CRM_1787840057199": "1683", "UF_CRM_1795152770637": "10", "UF_CRM_1785660288": "1"})
		c := e.checkContract(t, admin, deal, "C5:PREPARATION")
		if got := fmt.Sprint(c.Values["OPPORTUNITY"]); got != "297000" {
			t.Fatalf("fee: %s, want 297000", got)
		}
		var got struct {
			Item map[string]any `json:"item"`
		}
		if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.get", map[string]any{"entityTypeId": 2, "id": deal, "useOriginalUfNames": "Y"}, &got); err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(got.Item["UF_CRM_1795349329275"]) != "1" {
			t.Fatalf("fee added flag: %v", got.Item["UF_CRM_1795349329275"])
		}
	})
	t.Run("Academy", func(t *testing.T) {
		// Robot 555: the class type's fee for a month, template 63. The demo portal's list 69 has its own ids.
		e.Exec(t, `insert into app.contract_prices (category_id, fee_type, product_id, price, updated_by) values (3, 6901, 29, 330000, 'academy-test')`)
		t.Cleanup(func() { e.Exec(t, `delete from app.contract_prices where updated_by = 'academy-test'`) })
		deal := e.contractDeal(t, admin, 3, "C3:UC_OQQN2T", map[string]any{"UF_CRM_1791775656": "6901"})
		c := e.checkContract(t, admin, deal, "C3:UC_OQQN2T")
		if got := fmt.Sprint(c.Values["OPPORTUNITY"]); got != "330000" {
			t.Fatalf("fee: %s, want 330000", got)
		}
	})
}

// Settings → Prices: dashboard admins read and change the fee table; everyone else is refused; each change is logged.
// The contract is the Word file, converted. While the converter is down the move is refused and nothing is made: no
// student gets a contract in our simple layout instead.
func TestContractIsTheWordFile(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMContracts = "test" })}
	mem := storage.NewMemory()
	e.Deps.Storage = mem
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	const stage = "C7:PREPAYMENT_INVOICE"
	deal := e.contractDeal(t, admin, 7, stage, map[string]any{"UF_CRM_1789377157591": "1839"})
	before := e.card(t, admin, 2, deal).StageID
	contracts := func() (n int) { // the demo portal gives other tests' deals the same id
		if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.contract_app_documents where deal_id = $1`, deal).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	had := contracts()

	e.Deps.ToPDF = func(context.Context, []byte) ([]byte, error) { return nil, errors.New("down") }
	r := e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/2/%d/stage", deal), admin, map[string]any{"stageId": stage})
	if r.Code != 503 || !strings.Contains(r.Body.String(), "contract_pdf_unavailable") {
		t.Fatalf("converter down: %d %s", r.Code, r.Body)
	}
	if got := e.card(t, admin, 2, deal).StageID; got != before {
		t.Fatalf("the deal moved without a contract: %s", got)
	}
	if n := contracts(); n != had {
		t.Fatalf("a contract was kept: %d, had %d", n, had)
	}

	var given []byte
	e.Deps.ToPDF = func(_ context.Context, docx []byte) ([]byte, error) { given = docx; return []byte("%PDF-word"), nil }
	e.checkContract(t, admin, deal, stage)
	var key string
	if err := e.Pool.QueryRow(t.Context(), `select pdf_key from app.contract_app_documents where deal_id = $1 order by id desc limit 1`, deal).Scan(&key); err != nil {
		t.Fatal(err)
	}
	if pdf, err := mem.Get(t.Context(), key, 1<<20); err != nil || string(pdf) != "%PDF-word" {
		t.Fatalf("kept contract: %q %v", pdf, err)
	}
	paras, err := contractdoc.Parse(given)
	if err != nil {
		t.Fatal(err)
	}
	if left := contractdoc.Placeholders(paras); len(left) > 0 {
		t.Fatalf("not filled in: %v", left)
	}
}

// contractMail is the newest e-mail to the contract's student.
func contractMail(t *testing.T, e env, box *mailBox) string {
	t.Helper()
	e.runJobs(t)
	got := box.to("contract@example.com")
	if len(got) == 0 {
		t.Fatal("no contract e-mail")
	}
	return got[len(got)-1].HTML
}

// A discount is in the fee the contract names, not only in the transfer's amount: it never says two amounts.
func TestContractNamesTheDiscountedFee(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMContracts, c.CRMEmails = "test", "test" })}
	e.Deps.Storage = storage.NewMemory()
	box := &mailBox{}
	e.Deps.Mail = box
	var given []byte
	e.Deps.ToPDF = func(_ context.Context, docx []byte) ([]byte, error) { given = docx; return []byte("%PDF-word"), nil }
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	for _, tc := range []struct {
		cat                  int
		stage, field, option string
		discount             int
		want, wrong          string
	}{
		{7, "C7:PREPAYMENT_INVOICE", "UF_CRM_1789377157591", "2109", 20, "616,000₮", "770,000₮"},
		{5, "C5:PREPARATION", "UF_CRM_1787840057199", "1683", 50, "Үндсэн - 165,000₮", "Үндсэн - 330,000₮"},
		{7, "C7:PREPAYMENT_INVOICE", "UF_CRM_1789377157591", "2109", 0, "770,000₮", "616,000₮"},
	} {
		deal := e.contractDeal(t, admin, tc.cat, tc.stage, map[string]any{tc.field: tc.option, "UF_CRM_1795152770637": tc.discount})
		e.checkContract(t, admin, deal, tc.stage)
		paras, err := contractdoc.Parse(given)
		if err != nil {
			t.Fatal(err)
		}
		text := fmt.Sprint(paras)
		if tc.cat == 7 { // the e-mail it goes with
			if mail := contractMail(t, e, box); !strings.Contains(mail, tc.want) || strings.Contains(mail, tc.wrong) {
				t.Errorf("%d%% off: want %s and not %s in the e-mail", tc.discount, tc.want, tc.wrong)
			}
		}
		if !strings.Contains(text, tc.want) || strings.Contains(text, tc.wrong) {
			t.Errorf("pipeline %d with %d%% off: want %s and not %s in the contract", tc.cat, tc.discount, tc.want, tc.wrong)
		}
	}
}

func TestPrices(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo())}
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	_, _, consultant := e.staff(t, auth.RoleConsultant, "staff")
	type table struct {
		Currency string `json:"currency"`
		Rows     []struct {
			ID        int64   `json:"id"`
			Program   string  `json:"program"`
			SchoolIDs []int32 `json:"schoolIds"`
			Price     float64 `json:"price"`
			Discount  float64 `json:"discount"`
		} `json:"rows"`
		Schools []struct {
			ID string `json:"id"`
		} `json:"schools"`
		Programs []struct {
			ID string `json:"id"`
		} `json:"programs"`
	}
	if r := e.do(t, "GET", "/admin/v1/crm/prices", consultant, nil); r.Code != 403 {
		t.Fatalf("a consultant read the prices: %d", r.Code)
	}
	kr := decode[table](t, e.do(t, "GET", "/admin/v1/crm/prices?categoryId=9", admin, nil), 200)
	if kr.Currency != "KRW" || len(kr.Rows) < 84 || len(kr.Schools) == 0 {
		t.Fatalf("Korea table: %s, %d rows, %d schools", kr.Currency, len(kr.Rows), len(kr.Schools))
	}
	mn := decode[table](t, e.do(t, "GET", "/admin/v1/crm/prices?categoryId=7", admin, nil), 200)
	if mn.Currency != "MNT" || len(mn.Rows) != 5 {
		t.Fatalf("Mongolia table: %s, %d rows", mn.Currency, len(mn.Rows))
	}

	// Change a Mongolia row and put it back.
	row := mn.Rows[0]
	t.Cleanup(func() {
		e.Exec(t, `update app.contract_prices set price = $2, discount = $3 where id = $1`, row.ID, row.Price, row.Discount)
	})
	decode[map[string]any](t, e.do(t, "PATCH", fmt.Sprintf("/admin/v1/crm/prices/%d", row.ID), admin, map[string]any{"price": 800000, "discount": 25}), 200)
	var price, discount float64
	if err := e.Pool.QueryRow(t.Context(), `select price::float8, discount::float8 from app.contract_prices where id = $1`, row.ID).Scan(&price, &discount); err != nil || price != 800000 || discount != 25 {
		t.Fatalf("after the change: %v %v %v", price, discount, err)
	}
	var logged int
	if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.audit_log where action = 'price.update' and target = $1`,
		fmt.Sprintf("contract_price:%d", row.ID)).Scan(&logged); err != nil || logged == 0 {
		t.Fatalf("change not logged: %d %v", logged, err)
	}
	if r := e.do(t, "PATCH", fmt.Sprintf("/admin/v1/crm/prices/%d", row.ID), admin, map[string]any{"discount": 120}); r.Code != 400 {
		t.Fatalf("a 120%% discount answered %d", r.Code)
	}
	if r := e.do(t, "DELETE", fmt.Sprintf("/admin/v1/crm/prices/%d", row.ID), admin, nil); r.Code != 400 {
		t.Fatalf("removing a Mongolia row answered %d", r.Code)
	}

	// Add a Korea school for one program, refuse it twice, then remove it.
	if len(kr.Programs) == 0 {
		t.Fatal("no programs")
	}
	school, program := kr.Schools[0].ID, kr.Programs[len(kr.Programs)-1].ID
	e.Exec(t, `delete from app.contract_prices where category_id = 9 and program = $1 and updated_by is not null`, program)
	added := decode[struct {
		ID int64 `json:"id"`
	}](t, e.do(t, "POST", "/admin/v1/crm/prices", admin, map[string]any{"categoryId": 9, "schoolId": school, "program": program, "price": 100000}), 201)
	t.Cleanup(func() { e.Exec(t, `delete from app.contract_prices where id = $1`, added.ID) })
	var product int
	var ids []int32
	if err := e.Pool.QueryRow(t.Context(), `select product_id, school_ids from app.contract_prices where id = $1`, added.ID).Scan(&product, &ids); err != nil || product != 977 || len(ids) == 0 {
		t.Fatalf("added row: product %d, schools %v, %v", product, ids, err)
	}
	if r := e.do(t, "POST", "/admin/v1/crm/prices", admin, map[string]any{"categoryId": 9, "schoolId": school, "program": program, "price": 300000}); r.Code != 409 {
		t.Fatalf("the same school and program twice answered %d", r.Code)
	}
	decode[map[string]any](t, e.do(t, "DELETE", fmt.Sprintf("/admin/v1/crm/prices/%d", added.ID), admin, nil), 200)
	if r := e.do(t, "DELETE", fmt.Sprintf("/admin/v1/crm/prices/%d", added.ID), admin, nil); r.Code != 404 {
		t.Fatalf("removing twice answered %d", r.Code)
	}
}

// The normal student-card stage submit must issue the invoice before the phone polls.
func TestMockContractInvoice(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.QPay.Mode = "mock"; c.QPay.MockAddr = "127.0.0.1:55811" })}
	adminID, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	for _, tc := range []struct {
		name         string
		cat          int
		ready, stage string
		fields       map[string]any
		want         int
	}{
		{"D2 MN", 7, "C7:UC_5TDJ46", "C7:PREPAYMENT_INVOICE", map[string]any{"UF_CRM_1789377157591": "1839"}, 385000},
		{"D2 MN payment stage", 7, "C7:UC_5TDJ46", "C7:EXECUTING", map[string]any{"UF_CRM_1789377157591": "2109"}, 770000},
		{"D2 MN waived", 7, "C7:UC_5TDJ46", "C7:PREPAYMENT_INVOICE", map[string]any{"UF_CRM_1789377157591": "1837"}, 0},
		{"D4", 5, "C5:UC_ACIQ3T", "C5:PREPARATION", map[string]any{"UF_CRM_1787840057199": "1683", "UF_CRM_1795152770637": "10", "UF_CRM_1785660288": "1"}, 297000},
		{"D2 KR", 9, "C9:UC_2V8BP4", "C9:EXECUTING", map[string]any{"UF_CRM_1785657202": "719", "UF_CRM_1785406192": "149", "UF_CRM_1785639619": "263", "UF_CRM_1795152770637": ""}, 450000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deal := e.contractDeal(t, admin, tc.cat, tc.stage, tc.fields)
			// The demo portal restarts its ID sequence on each run. The test DB persists.
			e.Exec(t, `delete from app.qpay_invoices where mode='mock' and journey->>'Entity'='2' and journey->>'Item'=$1`, fmt.Sprint(deal))
			student, _ := e.SeedStudent(t, "Invoice", "Student")
			var got struct {
				Item struct {
					ContactID int64 `json:"contactId"`
				} `json:"item"`
			}
			if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.get", map[string]any{"entityTypeId": 2, "id": deal}, &got); err != nil {
				t.Fatal(err)
			}
			e.Exec(t, `update app.students set bitrix_deal_id=$1,bitrix_contact_id=$3 where account_id=$2`, deal, student, got.Item.ContactID)
			t.Cleanup(func() {
				e.Exec(t, `update app.students set bitrix_deal_id=null,bitrix_contact_id=null where account_id=$1`, student)
			})
			send := func(stage string, fields map[string]any) {
				t.Helper()
				decode[map[string]any](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/2/%d/stage", deal), admin, map[string]any{"stageId": stage, "fields": fields}), 200)
			}
			check := func(amount int) {
				t.Helper()
				var count, total, notices int
				err := e.Pool.QueryRow(t.Context(), `select count(*),coalesce(sum(amount),0),
 (select count(*) from app.notifications where account_id=$1 and data->>'route'='/payments')
 from app.qpay_invoices where student_id=$1 and issued_by=$2`, student, adminID).Scan(&count, &total, &notices)
				if err != nil || total != amount || count != notices || count > 1 {
					t.Fatalf("amount %d want %d, invoices %d notifications %d: %v", total, amount, count, notices, err)
				}
			}
			send(tc.ready, nil)
			check(0)
			send(tc.stage, tc.fields)
			check(tc.want)
			e.Exec(t, `update app.notifications set read_at=now() where account_id=$1`, student)
			send(tc.stage, tc.fields)
			check(tc.want)
			if tc.want > 0 {
				list := decode[struct{ Invoices []struct{ Amount int } }](t, e.do(t, "POST", "/v1/payments/refresh?summary=1", e.Token(t, student), nil), 200)
				if len(list.Invoices) != 1 || list.Invoices[0].Amount != tc.want {
					t.Fatalf("student invoices: %+v", list)
				}
				tok := e.Token(t, student)
				type invoice struct {
					ID, QR          string
					Transfer        *struct{ Account string }
					ContractPending bool
				}
				get := func() invoice {
					got := decode[struct{ Invoices []invoice }](t, e.do(t, "GET", "/v1/payments", tok, nil), 200)
					if len(got.Invoices) != 1 {
						t.Fatal("expected one invoice")
					}
					return got.Invoices[0]
				}
				current := get()
				if tc.cat == 9 {
					if !current.ContractPending || current.QR != "" {
						t.Fatal("premature checkout")
					}
					decode[map[string]any](t, e.do(t, "POST", "/v1/payments/"+current.ID+"/simulate", tok, nil), 404)
					send("C9:PREPAYMENT_INVOICE", nil)
					current = get()
					if current.ContractPending || current.QR != "" || current.Transfer == nil || current.Transfer.Account == "" {
						t.Fatal("Seoul must be bank only")
					}
				} else if current.ContractPending || !strings.HasPrefix(current.QR, "iVBOR") {
					t.Fatal("missing payment QR")
				}
				decode[map[string]any](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/2/%d/stage", deal), admin, map[string]any{"stageId": fmt.Sprintf("C%d:WON", tc.cat)}), 409)
				check(tc.want)
			}
		})
	}
}
