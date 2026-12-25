package crm_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type payOut struct {
	To, BankName, AccountNumber, Note, Deadline, Receipt string
	Amount                                               int64
}

type applicationsOut struct {
	Tracks []struct {
		Applications []struct {
			Key       string  `json:"key"`
			Step      string  `json:"step"`
			WaitingOn *string `json:"waitingOn"`
			Payment   *payOut `json:"payment"`
		} `json:"applications"`
	} `json:"tracks"`
	Notices []struct{ Key, Title, Text string } `json:"notices"`
}

func (a applicationsOut) payment(receipt string) *payOut {
	for _, t := range a.Tracks {
		for _, x := range t.Applications {
			if x.Payment != nil && x.Payment.Receipt == receipt {
				return x.Payment
			}
		}
	}
	return nil
}

type boxOut struct {
	Groups []struct {
		ID    string `json:"id"`
		Past  bool   `json:"past"`
		Items []struct {
			ID       string `json:"id"`
			Optional bool   `json:"optional"`
			Received bool   `json:"received"`
		} `json:"items"`
	} `json:"groups"`
}

// line finds a line of the box: its group's id, and whether the group's time is over.
func (b boxOut) line(id string) (group string, past, optional bool) {
	for _, g := range b.Groups {
		for _, l := range g.Items {
			if l.ID == id {
				return g.ID, g.Past, l.Optional
			}
		}
	}
	return "", false, false
}

// payStudent links a new student to the contact of an item of the pipeline, and puts the item at stage.
func (e env) payStudent(t *testing.T, et, category int, stage string, fields map[string]any) (student, tok string, item int64) {
	t.Helper()
	values := map[string]any{"stageId": stage}
	for k, v := range fields {
		values[k] = v
	}
	item = e.itemForEmail(t, et, category, "step.payment@example.com", values)
	var got struct {
		Item map[string]any `json:"item"`
	}
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.get", map[string]any{"entityTypeId": et, "id": item, "useOriginalUfNames": "Y"}, &got); err != nil {
		t.Fatal(err)
	}
	if got.Item["stageId"] != stage {
		t.Fatalf("the demo item stayed at %v", got.Item["stageId"])
	}
	contact := int64(got.Item["contactId"].(float64))
	var deals struct {
		Items []map[string]any `json:"items"`
	}
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.list", map[string]any{"entityTypeId": 2, "filter": map[string]any{"contactId": contact}}, &deals); err != nil || len(deals.Items) == 0 {
		t.Fatalf("no deal for contact %d (%v)", contact, err)
	}
	deal := int64(deals.Items[0]["id"].(float64))
	student, _ = e.SeedStudent(t, "Сарнай", "Бат")
	e.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where bitrix_contact_id = $1 or bitrix_deal_id = $2`, contact, deal)
	e.Exec(t, `update app.students set bitrix_contact_id = $2, bitrix_deal_id = $3, bitrix_status = 'matched' where account_id = $1`, student, contact, deal)
	return student, e.Token(t, student), item
}

// 1.5 Сургалтын төлбөр: the school's fee. The app gives the deadline and a line for the receipt; when staff accept the
// receipt it is in the record's own field, which is what Bitrix24's trigger waits for.
func TestSchoolFeeReceipt(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo())}
	mem := storage.NewMemory()
	e.Deps.Storage = mem
	const field = "UF_CRM_9_1787827741481"
	student, tok, item := e.payStudent(t, 1042, 19, "DT1042_19:UC_SA20MK", map[string]any{"UF_CRM_9_1789396642927": "2027-02-10T03:00:00+03:00", field: ""})
	receipt := fmt.Sprintf("1042:%d:%s", item, field)

	p := decode[applicationsOut](t, e.do(t, "GET", "/v1/applications", tok, nil), 200).payment(receipt)
	if p == nil || p.To != "school" || p.Deadline != "2027-02-10" || p.AccountNumber != "" || p.Amount != 0 {
		t.Fatalf("want the school's fee with its deadline and no account of ours, got %+v", p)
	}
	group, past, optional := decode[boxOut](t, e.do(t, "GET", "/v1/documents", tok, nil), 200).line(receipt)
	if group != fmt.Sprintf("1042:%d:receipt", item) || past || optional {
		t.Fatalf("document box: want the receipt's line, got group %q past %v optional %v", group, past, optional)
	}

	key := "students/" + student + "/receipt.pdf"
	pdf := "%PDF-1.4 receipt"
	if err := mem.Put(t.Context(), key, strings.NewReader(pdf), int64(len(pdf)), "application/pdf"); err != nil {
		t.Fatal(err)
	}
	var doc string
	if err := e.Pool.QueryRow(t.Context(), `insert into app.student_documents (student_id, requirement, label, object_key, filename, status, size_bytes, uploaded_at)
		values ($1, $2, 'Баримт', $3, 'receipt.pdf', 'uploaded', 16, now()) returning id::text`, student, receipt, key).Scan(&doc); err != nil {
		t.Fatal(err)
	}
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	verify := fmt.Sprintf("/admin/v1/crm/record/1042/%d/documents/%s/verify", item, doc)
	for range 2 { // pressing twice changes nothing more
		if res := e.do(t, "POST", verify, admin, nil); res.Code != 204 {
			t.Fatalf("accept the receipt: %d %s", res.Code, res.Body)
		}
	}
	var files int
	if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.crm_files where entity_type_id = 1042 and item_id = $1 and field = $2`, item, field).Scan(&files); err != nil || files != 1 {
		t.Fatalf("want one file on the record, got %d (%v)", files, err)
	}
	var got struct {
		Item map[string]any `json:"item"`
	}
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.get", map[string]any{"entityTypeId": 1042, "id": item, "useOriginalUfNames": "Y"}, &got); err != nil {
		t.Fatal(err)
	}
	if f, _ := got.Item[field].(map[string]any); f == nil {
		t.Fatalf("the record has no receipt: %v", got.Item[field])
	}
}

// A receipt that can't be read from storage isn't accepted.
func TestReceiptNotAcceptedWithoutItsFile(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo())}
	e.Deps.Storage = storage.NewMemory()
	student, _, item := e.payStudent(t, 1042, 19, "DT1042_19:UC_C8L9ZE", map[string]any{"UF_CRM_9_DORM_RECEIPT": ""})
	var doc string
	if err := e.Pool.QueryRow(t.Context(), `insert into app.student_documents (student_id, requirement, label, object_key, filename, status, size_bytes, uploaded_at)
		values ($1::uuid, $2, 'Баримт', 'nowhere/' || $1::text, 'receipt.pdf', 'uploaded', 16, now()) returning id::text`,
		student, fmt.Sprintf("1042:%d:UF_CRM_9_DORM_RECEIPT", item)).Scan(&doc); err != nil {
		t.Fatal(err)
	}
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	if res := e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/1042/%d/documents/%s/verify", item, doc), admin, nil); res.Code != 503 {
		t.Fatalf("want 503, got %d %s", res.Code, res.Body)
	}
	var verified bool
	if err := e.Pool.QueryRow(t.Context(), `select verified_at is not null from app.student_documents where id::text = $1`, doc).Scan(&verified); err != nil || verified {
		t.Fatalf("the receipt counts as accepted (%v)", err)
	}
}

// 2.3 Зуучлалын хөлс: our own fee, with the amount, the programme's account and the contract's number to write. Without
// a fee type there is nothing to ask for.
func TestAgencyFeeStep(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo())}
	_, tok, item := e.payStudent(t, 1042, 21, "DT1042_21:PREPARATION", map[string]any{"UF_CRM_9_1787908663068": 1705, "UF_CRM_9_1790883872247": ""})
	receipt := fmt.Sprintf("1042:%d:RECEIPT", item)
	p := decode[applicationsOut](t, e.do(t, "GET", "/v1/applications", tok, nil), 200).payment(receipt)
	if p == nil || p.To != "eduline" || p.Amount != 1150000 || p.AccountNumber == "" || p.BankName == "" ||
		strings.Contains(p.Note, "@") || !strings.HasPrefix(p.Note, "20") || !strings.HasSuffix(p.Note, " Бат Сарнай") {
		t.Fatalf("want the agency fee with account and note, got %+v", p)
	}
	if _, _, optional := decode[boxOut](t, e.do(t, "GET", "/v1/documents", tok, nil), 200).line(receipt); !optional {
		t.Fatal("want an optional receipt line")
	}

	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.update", map[string]any{"entityTypeId": 1042, "id": item, "fields": map[string]any{"UF_CRM_9_1787908663068": ""}}, nil); err != nil {
		t.Fatal(err)
	}
	apps := decode[applicationsOut](t, e.do(t, "GET", "/v1/applications", tok, nil), 200)
	if apps.payment(receipt) != nil {
		t.Fatal("no fee type: want no payment")
	}
	for _, tr := range apps.Tracks {
		for _, a := range tr.Applications {
			if a.Key == fmt.Sprintf("1042:%d", item) && (a.WaitingOn == nil || *a.WaitingOn != "us") {
				t.Fatalf("no fee type: want it to wait on us, got %+v", a)
			}
		}
	}
}

// The Korean number's fee isn't a step of the journey, but the student hears that it is owed.
func TestKoreanNumberFeeNotice(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo())}
	_, tok, item := e.payStudent(t, 1042, 19, "DT1042_19:UC_SA20MK", nil)
	if n := decode[applicationsOut](t, e.do(t, "GET", "/v1/applications", tok, nil), 200).Notices; len(n) != 0 {
		t.Fatalf("want no notice yet, got %+v", n)
	}
	var got struct {
		Item map[string]any `json:"item"`
	}
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.get", map[string]any{"entityTypeId": 1042, "id": item}, &got); err != nil {
		t.Fatal(err)
	}
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.add", map[string]any{"entityTypeId": 1042, "fields": map[string]any{
		"title": "test number", "categoryId": 47, "stageId": "DT1042_47:NEW", "contactId": got.Item["contactId"]}}, nil); err != nil {
		t.Fatal(err)
	}
	notices := decode[applicationsOut](t, e.do(t, "GET", "/v1/applications", tok, nil), 200).Notices
	if !slices.ContainsFunc(notices, func(n struct{ Key, Title, Text string }) bool { return n.Key == "kr_number_fee" && n.Text != "" }) || len(notices) != 1 {
		t.Fatalf("want one notice about the number's fee, got %+v", notices)
	}
}
