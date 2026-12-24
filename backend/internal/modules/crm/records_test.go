package crm_test

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

const (
	bankAccount = "UF_CRM_1782113268" // deal field "Данс": financial
	nationalID  = "UF_CRM_1779882720" // contact field "Регистрийн дугаар": Never
)

// hoursAgo gives the fake deals times relative to now: "my work" marks a deal untouched for a week as stale and
// "cheer" counts the last 7 days, so fixed dates would start failing a week after they were written.
// What Bitrix24's document generator lists for the deals: 101's contract made twice, another paper of 101's, and an
// older template's contract for 102.
var fakeContracts = []map[string]any{
	{"id": 7001, "templateId": "61", "title": "Үндсэн ангийн гэрээ 2026/1301", "number": "2026/1301", "entityId": "101", "createTime": "2026-12-01T10:00:00+08:00"},
	{"id": 7002, "templateId": "61", "title": "Үндсэн ангийн гэрээ 2026/1302", "number": "2026/1302", "entityId": "101", "createTime": "2026-12-02T10:00:00+08:00"},
	{"id": 7003, "templateId": "99", "title": "Хаяг 2026/1303", "number": "2026/1303", "entityId": "101", "createTime": "2026-12-03T10:00:00+08:00"},
	{"id": 7004, "templateId": "98", "title": "Хуучин гэрээ 2026/1304", "number": "2026/1304", "entityId": "102", "createTime": "2026-12-04T10:00:00+08:00"},
}

func hoursAgo(h int) string {
	return time.Now().Add(-time.Duration(h) * time.Hour).Format(time.RFC3339)
}

var fakeDeals = []map[string]any{
	{"id": 101, "title": "test Claude A", "stageId": "C7:NEW", "categoryId": 7, "assignedById": 10, "contactId": 501, "updatedTime": hoursAgo(2)},
	{"id": 102, "title": "test Claude B", "stageId": "C7:NEW", "categoryId": 7, "assignedById": 11, "contactId": 502, "updatedTime": hoursAgo(1)},
	{"id": 104, "title": "test win", "stageId": "C9:WON", "categoryId": 9, "assignedById": 30, "contactId": 502, "movedTime": hoursAgo(3), "updatedTime": hoursAgo(50)},
	{"id": 105, "title": "test later", "stageId": "C9:LOSE", "categoryId": 9, "assignedById": 30, "contactId": 502, "updatedTime": hoursAgo(74), "UF_CRM_RECONTACT_REASON": "Шалгалт"},
	{"id": 103, "title": "[ТЕСТ] Claude C", "stageId": "C1:NEW", "categoryId": 1, "assignedById": 20, "contactId": 501, "updatedTime": hoursAgo(26), bankAccount: "123"},
}

// One Seoul university item of deal 104 (found by its contact; robots leave parentId2 empty), rejected: 104 needs a decision.
var fakeSeoulItems = []map[string]any{
	{"id": 301, "title": "Gachon", "stageId": "DT1050_27:FAIL", "categoryId": 27, "assignedById": 30, "contactId": 502},
}

// Refunds at the accountants' stage: a Seoul service fee (2913), a D2 mediation fee (2915) and one with no type.
// The fake returns them only to queries that carry the type filter, but ignores its values, so these also check
// the rows are filtered again after Bitrix24.
var fakeRefunds = []map[string]any{
	{"id": 401, "title": "Seoul fee", "stageId": "DT1080_71:UC_ACCOUNT", "categoryId": 71, "assignedById": 30, "UF_CRM_23_REFUND_TYPE": "2913"},
	{"id": 402, "title": "D2 fee", "stageId": "DT1080_71:UC_ACCOUNT", "categoryId": 71, "assignedById": 10, "UF_CRM_23_REFUND_TYPE": "2915"},
	{"id": 403, "title": "No type", "stageId": "DT1080_71:UC_ACCOUNT", "categoryId": 71, "assignedById": 10},
}

var fakeContacts = []map[string]any{
	{"ID": "501", "NAME": "Бат", "LAST_NAME": "Дорж", "PHONE": []map[string]string{{"VALUE": "+97699112233"}}, "EMAIL": []map[string]string{{"VALUE": "bat@test.mn"}},
		nationalID: "УБ99010101", "UF_CRM_1788404690": "M", "IM": []map[string]string{{"VALUE": "imol|telegram|5|1|7"}}},
	{"ID": "502", "NAME": "Сараа", "LAST_NAME": "Бат", "PHONE": []any{}, "EMAIL": []any{}},
}

// matches applies the crm.item.list filters the routes send (PHP-style keys from the batch query).
func matches(d map[string]any, q url.Values) bool {
	val := func(k string) string { return strconv.Itoa(toInt(d[k])) }
	for key, vs := range q {
		name, ok := strings.CutPrefix(key, "filter[")
		if !ok {
			continue
		}
		name, _, _ = strings.Cut(name, "]")
		switch name {
		case "stageId":
			if d["stageId"] != vs[0] {
				return false
			}
		case "parentId2", "@parentId2":
			return false // the live portal refuses it: "field 'PARENT_ID_2' is not allowed in filter"
		case "categoryId", "assignedById", "contactId":
			if val(name) != vs[0] {
				return false
			}
		case "%title":
			if !strings.Contains(d["title"].(string), vs[0]) {
				return false
			}
		case "@stageId", "@contactId", "@id", "@categoryId":
			field := strings.TrimPrefix(name, "@")
			var all []string
			for k2, v2 := range q {
				if strings.HasPrefix(k2, "filter["+name+"]") {
					all = append(all, v2...)
				}
			}
			got := val(field)
			if field == "stageId" {
				got, _ = d["stageId"].(string)
			}
			if !slices.Contains(all, got) {
				return false
			}
		}
	}
	return true
}

func toInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case string:
		n, _ := strconv.Atoi(x)
		return n
	}
	return 0
}

func answerRecords(method string, q url.Values) (any, string) {
	switch method {
	case "crm.documentgenerator.document.list":
		after, _ := strconv.Atoi(q.Get("filter[>id]"))
		docs := []map[string]any{}
		for _, d := range fakeContracts { // two a page
			if d["id"].(int) > after && len(docs) < 2 {
				docs = append(docs, d)
			}
		}
		return map[string]any{"documents": docs}, ""
	case "crm.item.list":
		items := []map[string]any{}
		src := fakeDeals
		if q.Get("entityTypeId") == "1050" {
			src = fakeSeoulItems
		} else if q.Get("entityTypeId") == "1080" {
			// Only the accountants' queries, which must carry the refund-type filter (its values are ignored here).
			src = nil
			for k := range q {
				if strings.HasPrefix(k, "filter[@UF_CRM_23_REFUND_TYPE]") || strings.HasPrefix(k, "filter[!@UF_CRM_23_REFUND_TYPE]") {
					src = fakeRefunds
				}
			}
		} else if q.Get("entityTypeId") != "2" {
			src = nil
		}
		for _, d := range src {
			if matches(d, q) {
				items = append(items, d)
			}
		}
		return map[string]any{"items": items}, ""
	case "crm.item.get":
		for _, d := range fakeDeals {
			if q.Get("entityTypeId") == "2" && strconv.Itoa(d["id"].(int)) == q.Get("id") {
				return map[string]any{"item": d}, ""
			}
		}
		return nil, "Not found"
	case "crm.contact.list":
		out := []map[string]any{}
		var wantIDs []string
		for k, vs := range q {
			if strings.HasPrefix(k, "filter[@ID]") {
				wantIDs = append(wantIDs, vs...)
			}
		}
		for _, c := range fakeContacts {
			name, last := c["NAME"].(string), c["LAST_NAME"].(string)
			if (wantIDs != nil && !slices.Contains(wantIDs, c["ID"].(string))) ||
				(q.Has("filter[%NAME]") && !strings.Contains(name, q.Get("filter[%NAME]"))) ||
				(q.Has("filter[%LAST_NAME]") && !strings.Contains(last, q.Get("filter[%LAST_NAME]"))) {
				continue
			}
			out = append(out, c)
		}
		return out, ""
	case "crm.contact.get":
		for _, c := range fakeContacts {
			if c["ID"] == q.Get("id") {
				return c, ""
			}
		}
		return nil, "Not found"
	case "crm.duplicate.findbycomm":
		// The card keeps the number in its international form, as Bitrix24 does for most contacts.
		for i := 0; q.Has(fmt.Sprintf("values[%d]", i)); i++ {
			if q.Get(fmt.Sprintf("values[%d]", i)) == "97699112233" {
				return map[string]any{"CONTACT": []int{501}}, ""
			}
		}
		return []any{}, ""
	case "crm.timeline.comment.list":
		return []map[string]any{{"ID": "9", "CREATED": "2026-12-08T09:00:00+08:00", "AUTHOR_ID": "10", "COMMENT": "Утсаар ярьсан"}}, ""
	case "imopenlines.crm.chat.getLastId":
		return 0, ""
	case "tasks.task.list":
		return map[string]any{"tasks": []map[string]any{{"id": "77", "title": "Бат руу залгах", "deadline": "2026-12-09T10:00:00+08:00", "ufCrmTask": []string{"D_101"}}}}, ""
	}
	return nil, "unknown"
}

type listOut struct {
	Rows []struct {
		Key           string            `json:"key"`
		ID            int64             `json:"id"`
		Values        map[string]any    `json:"values"`
		CanEdit       bool              `json:"canEdit"`
		ContractCode  string            `json:"contractCode"`
		ContractDocNo string            `json:"contractDocNo"`
		DealID        int64             `json:"dealId"`
		Own           map[string]string `json:"own"`
		Contact       *struct {
			Name  string `json:"name"`
			Phone string `json:"phone"`
		} `json:"contact"`
	} `json:"rows"`
	Truncated bool `json:"truncated"`
	Partial   bool `json:"partial"`
}

func ids(l listOut) []int64 {
	out := []int64{}
	for _, r := range l.Rows {
		out = append(out, r.ID)
	}
	return out
}

func TestRecordsListOnlyWhatThePersonMaySee(t *testing.T) {
	e := open(t)
	id, _, tok := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	e.Exec(t, `update app.staff_members set bitrix_user_id = 10 where account_id = $1`, id)
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d2mn")
	_, _, ccTok := e.staff(t, auth.RoleConsultant, "manager", "cc")

	// A consultant sees only their own students (Bitrix24's "SELF" permission).
	l := decode[listOut](t, e.do(t, "GET", "/admin/v1/crm/records?team=d2mn", tok, nil), 200)
	if !slices.Equal(ids(l), []int64{101}) || !l.Rows[0].CanEdit || l.Rows[0].Contact == nil || l.Rows[0].Contact.Name != "Дорж Бат" || l.Rows[0].Contact.Phone != "+97699112233" {
		t.Fatalf("consultant list: %+v", l)
	}
	// Asking for a colleague's students changes nothing, on any list that takes assignedTo; nor does an answer from
	// Bitrix24 that ignored the filter.
	for _, q := range []string{"team=d2mn&assignedTo=11", "assignedTo=11", "team=d2mn&assignedTo=11&mine=1", "entityTypeId=2&categoryId=7&active=0&assignedTo=11"} {
		if l := decode[listOut](t, e.do(t, "GET", "/admin/v1/crm/records?"+q, tok, nil), 200); !slices.Equal(ids(l), []int64{101}) {
			t.Fatalf("%s: a consultant lists %v", q, ids(l))
		}
	}
	e.fb.deaf.Store(true)
	if l := decode[listOut](t, e.do(t, "GET", "/admin/v1/crm/records?team=d2mn&active=0", tok, nil), 200); !slices.Equal(ids(l), []int64{101}) {
		t.Fatalf("unfiltered answer: a consultant lists %v", ids(l))
	}
	e.fb.deaf.Store(false)
	if l := decode[listOut](t, e.do(t, "GET", "/admin/v1/crm/records?team=d2mn&assignedTo=11", boss, nil), 200); !slices.Equal(ids(l), []int64{102}) {
		t.Fatalf("a manager picks one consultant: %v", ids(l))
	}
	// The manager sees the whole team, newest first.
	l = decode[listOut](t, e.do(t, "GET", "/admin/v1/crm/records?team=d2mn", boss, nil), 200)
	if !slices.Equal(ids(l), []int64{102, 101}) {
		t.Fatalf("manager list: %v", ids(l))
	}
	// A team the person isn't in gives nothing.
	l = decode[listOut](t, e.do(t, "GET", "/admin/v1/crm/records?team=cc", boss, nil), 200)
	if len(l.Rows) != 0 {
		t.Fatalf("other team: %v", ids(l))
	}
	// Customer Center can't see the bank account (financial) even when it asks for the column.
	l = decode[listOut](t, e.do(t, "GET", "/admin/v1/crm/records?team=cc&columns="+bankAccount, ccTok, nil), 200)
	if !slices.Equal(ids(l), []int64{103}) {
		t.Fatalf("cc list: %v", ids(l))
	}
	if _, ok := l.Rows[0].Values[bankAccount]; ok {
		t.Fatalf("cc sees the bank account: %v", l.Rows[0].Values)
	}
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	l = decode[listOut](t, e.do(t, "GET", "/admin/v1/crm/records?team=cc&columns="+bankAccount, admin, nil), 200)
	if l.Rows[0].Values[bankAccount] != "123" {
		t.Fatalf("admin bank account: %v", l.Rows[0].Values)
	}
}

// Bitrix24 answers a batch command by command. A page it refuses leaves the list marked as partial (and asked again
// next time, not kept); when it refuses every page there is no list to show.
func TestRecordsListSaysWhenAPartIsMissing(t *testing.T) {
	e := open(t)
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d2mn")
	const path = "/admin/v1/crm/records?team=d2mn"

	e.fb.onList = func(q url.Values) string {
		if q.Get("entityTypeId") == "2" && q.Get("filter[categoryId]") == "7" {
			return "Too many requests"
		}
		return ""
	}
	if l := decode[listOut](t, e.do(t, "GET", path, boss, nil), 200); !l.Partial || len(l.Rows) != 0 {
		t.Fatalf("with the deals refused: %+v", l)
	}
	e.fb.onList = nil
	if l := decode[listOut](t, e.do(t, "GET", path, boss, nil), 200); l.Partial || len(l.Rows) != 2 {
		t.Fatalf("once Bitrix24 answers: %+v", l)
	}
	e.fb.onList = func(url.Values) string { return "Too many requests" }
	if w := e.do(t, "GET", path+"&text=test", boss, nil); w.Code != 502 || !strings.Contains(w.Body.String(), "bitrix_unavailable") {
		t.Fatalf("with everything refused: %d %s", w.Code, w.Body)
	}
}

// A list over the limit keeps the newest changes, or, for the page that shows who has waited longest, those.
func TestRecordsListOrder(t *testing.T) {
	e := open(t)
	_, _, cc := e.staff(t, auth.RoleConsultant, "manager", "cc")
	var orders []string
	e.fb.onList = func(q url.Values) string {
		orders = append(orders, q.Get("order[updatedTime]")+"/"+q.Get("order[movedTime]"))
		return ""
	}
	decode[listOut](t, e.do(t, "GET", "/admin/v1/crm/records?team=cc", cc, nil), 200)
	decode[listOut](t, e.do(t, "GET", "/admin/v1/crm/records?team=cc&oldest=1", cc, nil), 200)
	if len(orders) < 2 || orders[0] != "DESC/" || orders[len(orders)-1] != "/ASC" {
		t.Fatalf("orders: %v", orders)
	}
}

func TestRefundsSplitBetweenAccountants(t *testing.T) {
	e := open(t)
	_, _, kr := e.staff(t, auth.RoleConsultant, "accountant", "acc_kr")
	_, _, mn := e.staff(t, auth.RoleConsultant, "accountant", "acc_mn")
	l := decode[listOut](t, e.do(t, "GET", "/admin/v1/crm/records?team=acc_kr&entityTypeId=1080", kr, nil), 200)
	if !slices.Equal(ids(l), []int64{401}) || !l.Rows[0].CanEdit {
		t.Fatalf("Korean accountant: %+v", l)
	}
	l = decode[listOut](t, e.do(t, "GET", "/admin/v1/crm/records?team=acc_mn&entityTypeId=1080", mn, nil), 200)
	if got := ids(l); len(got) != 2 || !slices.Contains(got, 402) || !slices.Contains(got, 403) {
		t.Fatalf("Mongolian accountant: %v", got)
	}
}

type recordOut struct {
	ID       int64          `json:"id"`
	Values   map[string]any `json:"values"`
	Hidden   []string       `json:"hidden"`
	CanEdit  bool           `json:"canEdit"`
	IsTest   bool           `json:"isTest"`
	Comments []struct {
		Text string `json:"text"`
	} `json:"comments"`
	Contact *struct {
		Name   string         `json:"name"`
		Phones []string       `json:"phones"`
		Values map[string]any `json:"values"`
	} `json:"contact"`
	Chat *struct {
		URL string `json:"url"`
	} `json:"chat"`
	Required map[string][]string `json:"required"`
	Log      []any               `json:"log"`
}

// A deal's row carries the number of the newest contract our app made; a deal without one, or whose contract was made
// before numbers were given, has none.
func TestRecordsCarryTheContractNumber(t *testing.T) {
	e := open(t)
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d2mn")
	clean := func() { e.Exec(t, `delete from app.contract_app_documents where deal_id in (101, 102)`) }
	clean()
	t.Cleanup(clean)
	for i, x := range []struct {
		deal int
		code any
	}{{101, "TESTROW-000001"}, {101, "TESTROW-000002"}, {102, nil}} {
		e.Exec(t, `insert into app.contract_app_documents (deal_id, template_id, title, pdf_key, pdf_sha256, token, code)
			values ($1, 61, 'Гэрээ', 'k', 'h', $2, $3)`, x.deal, fmt.Sprintf("testrow-token-%d", i), x.code)
	}
	l := decode[listOut](t, e.do(t, "GET", "/admin/v1/crm/records?team=d2mn", boss, nil), 200)
	got := map[int64]string{}
	for _, r := range l.Rows {
		got[r.ID] = r.ContractCode
	}
	if len(got) != 2 || got[101] != "TESTROW-000002" || got[102] != "" {
		t.Fatalf("contract numbers: %v", got)
	}
}

func TestContractNumbersComeFromBitrix24(t *testing.T) {
	e := open(t)
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d2mn")
	clean := func() {
		e.Exec(t, `delete from app.contract_bitrix_numbers`)
		e.Exec(t, `delete from app.contract_app_documents where deal_id in (101, 102)`)
		e.Exec(t, `delete from app.jobs where kind = $1`, crm.KindContractNumbers)
	}
	clean()
	t.Cleanup(clean)
	run := func() {
		t.Helper()
		e.Exec(t, `delete from app.jobs where kind = $1`, crm.KindContractNumbers)
		if err := e.Deps.Jobs.EnqueueAt(t.Context(), crm.KindContractNumbers, struct{}{}, time.Now().Add(-24*time.Hour)); err != nil {
			t.Fatal(err)
		}
		if ran, err := e.Deps.Jobs.RunOnce(t.Context()); err != nil || !ran {
			t.Fatalf("job: %v %v", ran, err)
		}
	}
	numbers := func() map[int64][2]string {
		t.Helper()
		out := map[int64][2]string{}
		for _, r := range decode[listOut](t, e.do(t, "GET", "/admin/v1/crm/records?team=d2mn", boss, nil), 200).Rows {
			out[r.ID] = [2]string{r.ContractCode, r.ContractDocNo}
		}
		return out
	}
	run()
	// The newest contract's: the number printed on it (year and deal) and Bitrix24's running one. The address paper isn't one.
	if got := numbers(); got[101] != [2]string{"2026/101", "2026/1302"} || got[102] != [2]string{"2026/102", "2026/1304"} {
		t.Fatalf("copied: %v", got)
	}

	// A later run brings only what is new; a contract our app made after it wins.
	before := fakeContracts
	fakeContracts = append(slices.Clone(before), map[string]any{"id": 7005, "templateId": "61", "title": "x", "number": "2026/1305", "entityId": "102", "createTime": "2026-12-05T10:00:00+08:00"})
	t.Cleanup(func() { fakeContracts = before })
	e.Exec(t, `insert into app.contract_app_documents (deal_id, template_id, title, pdf_key, pdf_sha256, token, code)
		values (101, 61, 'Гэрээ', 'k', 'h', 'testnum-token', 'TESTNUM-000001')`)
	run()
	if got := numbers(); got[101] != [2]string{"TESTNUM-000001", ""} || got[102] != [2]string{"2026/102", "2026/1305"} {
		t.Fatalf("second run: %v", got)
	}
}

func TestRecordCard(t *testing.T) {
	e := open(t)
	id, _, tok := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	e.Exec(t, `update app.staff_members set bitrix_user_id = 10 where account_id = $1`, id)
	_, _, ccTok := e.staff(t, auth.RoleConsultant, "manager", "cc")

	r := decode[recordOut](t, e.do(t, "GET", "/admin/v1/crm/record/2/101", tok, nil), 200)
	if r.ID != 101 || !r.CanEdit || r.IsTest || len(r.Comments) != 1 || r.Contact == nil || r.Contact.Name != "Дорж Бат" ||
		r.Values["TITLE"] != "test Claude A" || r.Log == nil || len(r.Required) == 0 {
		t.Fatalf("record: %+v", r)
	}
	// Never fields stay out for everyone, even a team that may see identity fields.
	if _, ok := r.Contact.Values[nationalID]; ok || r.Contact.Values["UF_CRM_1788404690"] != "M" {
		t.Fatalf("contact values: %v", r.Contact.Values)
	}
	if r.Chat == nil || r.Chat.URL != "https://eduline.bitrix24.com/online/?IM_DIALOG=imol%7Ctelegram%7C5%7C1%7C7" {
		t.Fatalf("chat: %+v", r.Chat)
	}
	// Someone else's student, and a record that doesn't exist.
	if rec := e.do(t, "GET", "/admin/v1/crm/record/2/102", tok, nil); rec.Code != 403 {
		t.Fatalf("other's record: %d", rec.Code)
	}
	if rec := e.do(t, "GET", "/admin/v1/crm/record/2/999", tok, nil); rec.Code != 502 && rec.Code != 404 {
		t.Fatalf("missing record: %d", rec.Code)
	}
	r = decode[recordOut](t, e.do(t, "GET", "/admin/v1/crm/record/2/103", ccTok, nil), 200)
	if _, ok := r.Values[bankAccount]; ok || !slices.Contains(r.Hidden, bankAccount) || !r.IsTest {
		t.Fatalf("cc record: hidden %v", r.Hidden)
	}
}

// The Students page (records) and My work must tell the same next step for the same student.
func TestRecordsAndMyWorkAgreeOnTheNextStep(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo())}
	type step struct {
		Key     string         `json:"key"`
		Values  map[string]any `json:"values"`
		CanEdit bool           `json:"canEdit"`
		Next    *struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"next"`
		Missing *[]string `json:"missing"`
	}
	type out struct {
		Rows []step `json:"rows"`
	}
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	portal := decode[crm.Portal](t, e.do(t, "GET", "/admin/v1/crm/portal", admin, nil), 200)
	compared, withNext, withMissing := 0, 0, 0
	for _, team := range []string{"d2mn", "d2kr", "d4mn", "surgalt", "docs"} {
		all := decode[struct {
			Rows []struct {
				AssignedByID *int64 `json:"assignedById"`
			} `json:"rows"`
		}](t, e.do(t, "GET", "/admin/v1/crm/records?team="+team, admin, nil), 200)
		if len(all.Rows) == 0 || all.Rows[0].AssignedByID == nil {
			continue
		}
		id, _, tok := e.staff(t, auth.RoleConsultant, "staff", team)
		e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, id, *all.Rows[0].AssignedByID)
		listed := map[string]step{}
		for _, r := range decode[out](t, e.do(t, "GET", "/admin/v1/crm/records?team="+team, tok, nil), 200).Rows {
			if len(r.Values) != 0 {
				t.Fatalf("%s %s: records sent values nobody asked for: %v", team, r.Key, r.Values)
			}
			listed[r.Key] = r
		}
		for _, w := range decode[out](t, e.do(t, "GET", "/admin/v1/crm/mywork", tok, nil), 200).Rows {
			r, ok := listed[w.Key]
			if !ok {
				t.Fatalf("%s: %s is in my work but not in records", team, w.Key)
			}
			if r.Missing == nil || w.Missing == nil || !reflect.DeepEqual(r.Next, w.Next) || !slices.Equal(*r.Missing, *w.Missing) {
				t.Errorf("%s %s: records say %+v %v, my work says %+v %v", team, w.Key, r.Next, r.Missing, w.Next, w.Missing)
				continue
			}
			compared++
			if r.Next != nil {
				withNext++
			}
			if len(*r.Missing) > 0 {
				withMissing++
			}
			et, _, _ := strings.Cut(r.Key, ":")
			n, _ := strconv.Atoi(et)
			hidden := crm.HiddenFor(&portal, crm.Persona{Role: "staff", Teams: []string{team}}, n)
			for _, code := range *r.Missing {
				if hidden[code] {
					t.Errorf("%s %s: names %s, which this person may not see", team, r.Key, code)
				}
			}
		}
	}
	if compared == 0 || withNext == 0 || withMissing == 0 {
		t.Fatalf("nothing to compare: %d students, %d with a next step, %d with missing fields", compared, withNext, withMissing)
	}
}

func TestSearchAndEvents(t *testing.T) {
	e := open(t)
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d2mn")
	id, _, mine := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	e.Exec(t, `update app.staff_members set bitrix_user_id = 10 where account_id = $1`, id)
	type searchOut struct {
		Rows []struct {
			ID int64 `json:"id"`
		} `json:"rows"`
	}
	got := func(q string, tok ...string) []int64 {
		who := boss
		if len(tok) > 0 {
			who = tok[0]
		}
		s := decode[searchOut](t, e.do(t, "GET", "/admin/v1/crm/search?q="+url.QueryEscape(q), who, nil), 200)
		out := []int64{}
		for _, r := range s.Rows {
			out = append(out, r.ID)
		}
		return out
	}
	// By phone: the contact's deals (a manager may also read the other consultant teams', like 103).
	// The local number finds the card saved as +976…, and so does the international one.
	for _, q := range []string{"9911 2233", "+976 9911-2233", "97699112233"} {
		if ids := got(q); !slices.Equal(ids, []int64{101, 103}) {
			t.Fatalf("phone search %q: %v", q, ids)
		}
	}
	// Without our copy, Bitrix24 is asked for first and last name, in either order.
	for _, q := range []string{"Дорж Бат", "Бат  Дорж"} {
		if ids := got(q); !slices.Equal(ids, []int64{101, 103}) {
			t.Fatalf("name search %q: %v", q, ids)
		}
	}
	if ids := got("Claude"); !slices.Equal(ids, []int64{102, 101, 103}) {
		t.Fatalf("title search: %v", ids)
	}
	// A consultant finds only their own students.
	if ids := got("Claude", mine); !slices.Equal(ids, []int64{101}) {
		t.Fatalf("consultant search: %v", ids)
	}
	if ids := got("x"); len(ids) != 0 {
		t.Fatalf("short query: %v", ids)
	}

	// A Bitrix24 event marks the lists stale and is recorded for Health.
	form := url.Values{"event": {"ONCRMDYNAMICITEMUPDATE"}, "data[FIELDS][ID]": {"777001"}, "data[FIELDS][ENTITY_TYPE_ID]": {"1050"},
		"auth[application_token]": {"app-token"}}
	req := httptest.NewRequest("POST", "/webhooks/bitrix", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	e.Router.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("event: %d %s", rec.Code, rec.Body.String())
	}
	var event string
	if err := e.Pool.QueryRow(t.Context(), `select event from app.crm_record_changes where entity_type_id = 1050 and item_id = 777001`).Scan(&event); err != nil || event != "ONCRMDYNAMICITEMUPDATE" {
		t.Fatalf("record change: %q %v", event, err)
	}
}

// With accounts=1 a row says which app account its student has, so the Сургалт students page can show the rest too.
func TestRecordsSayWhoHasAnAppAccount(t *testing.T) {
	e := open(t)
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d2mn")
	sid, _ := e.SeedStudent(t, "Bat", "Dorj")
	e.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id in (501, 502)`)
	e.Exec(t, `update app.students set bitrix_contact_id = 501 where account_id = $1`, sid)
	t.Cleanup(func() { e.Exec(t, `update app.students set bitrix_contact_id = null where account_id = $1`, sid) })

	accounts := func(query string) map[int64]string {
		l := decode[struct {
			Rows []struct {
				ID        int64  `json:"id"`
				AccountID string `json:"accountId"`
			} `json:"rows"`
		}](t, e.do(t, "GET", "/admin/v1/crm/records?team=d2mn"+query, boss, nil), 200)
		out := map[int64]string{}
		for _, r := range l.Rows {
			out[r.ID] = r.AccountID
		}
		return out
	}
	if got := accounts("&accounts=1"); len(got) != 2 || got[101] != sid || got[102] != "" {
		t.Fatalf("accounts: %v, want 101 = %s and 102 without one", got, sid)
	}
	if got := accounts(""); got[101] != "" {
		t.Fatalf("accounts not asked for: %v", got)
	}
}
