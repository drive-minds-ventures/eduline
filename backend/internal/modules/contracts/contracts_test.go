package contracts_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/contracts"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type state struct {
	Needs            string  `json:"needs"`
	Status           string  `json:"status"`
	ClassID          *string `json:"classId"`
	GuardianRequired bool    `json:"guardianRequired"`
	Contract         *struct {
		Version  string `json:"version"`
		Draft    bool   `json:"draft"`
		Hash     string `json:"hash"`
		Title    string `json:"title"`
		Sections []struct {
			Heading    string   `json:"heading"`
			Paragraphs []string `json:"paragraphs"`
		} `json:"sections"`
		DocumentURL string `json:"documentUrl"`
		PartyName   string `json:"partyName"`
	} `json:"contract"`
	Confirmed bool `json:"confirmed"`
	Signature *struct {
		SignerName string `json:"signerName"`
	} `json:"signature"`
	Payment *struct {
		AccountNumber string  `json:"accountNumber"`
		Reference     string  `json:"reference"`
		Note          string  `json:"note"`
		Currency      string  `json:"currency"`
		Amount        float64 `json:"amount"`
		ReportedAt    *string `json:"reportedAt"`
	} `json:"payment"`
}

func decode(t *testing.T, res *httptest.ResponseRecorder) state {
	t.Helper()
	var s state
	if err := json.Unmarshal(res.Body.Bytes(), &s); err != nil {
		t.Fatalf("decode %s: %v", res.Body, err)
	}
	return s
}

// c9Stages answers crm.status.list for DEAL_STAGE_9 as the portal does (docs/bitrix-architecture/stages.csv).
func c9Stages(w http.ResponseWriter) {
	var list []map[string]any
	for _, s := range [][2]string{{"NEW", ""}, {"UC_GUHVWY", ""}, {"PREPARATION", ""}, {"UC_2V8BP4", ""}, {"EXECUTING", ""},
		{"PREPAYMENT_INVOICE", ""}, {"WON", "S"}, {"LOSE", "F"}, {"UC_3PNRTD", "F"}} {
		list = append(list, map[string]any{"STATUS_ID": "C9:" + s[0], "NAME": s[0], "EXTRA": map[string]any{"SEMANTICS": s[1]}})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"result": list})
}

func signBody(version, hash string) map[string]any {
	return map[string]any{
		"version": version, "hash": hash, "signerName": "  Бат   Болд ", "agreed": true,
		"signature": map[string]any{"path": "M10 20 L12.5 21 L14 23 M40 8 L41 9", "width": 320, "height": 160},
	}
}

// Without Bitrix24 (tests, local dev) the contract is always open.
func TestSignContract(t *testing.T) {
	e := testutil.Open(t)
	student, _ := e.SeedStudent(t, "Болд", "Бат")
	e.Exec(t, `update app.students set group_id = 'higher', birth_date = $2 where account_id = $1`, student, time.Now().AddDate(-17, 0, 0))
	tok := e.Token(t, student)

	res := e.Do(t, "GET", "/v1/contract", tok, nil)
	if res.Code != http.StatusOK {
		t.Fatalf("get: %d %s", res.Code, res.Body)
	}
	got := decode(t, res)
	if got.Status != "ready" || got.Contract == nil || !got.GuardianRequired || got.Contract.Version != contracts.TemplateVersion {
		t.Fatalf("want a ready contract for a minor, got %+v", got)
	}
	if parties := strings.Join(got.Contract.Sections[0].Paragraphs, "\n"); got.Contract.Draft || !strings.Contains(parties, "Овог: Бат") || !strings.Contains(parties, "Нэр: Болд") {
		t.Fatalf("want the company's contract with the student's name in the parties section, draft %v: %q", got.Contract.Draft, parties)
	}

	if got.Contract.PartyName != "Бат Болд" {
		t.Fatalf("the name on the contract: %q", got.Contract.PartyName)
	}

	// The under-18 rule (MU-1): without a birth date, then under 18 with nobody invited, the contract says what is
	// missing and signing is refused; inviting a parent (accepted or not) is enough to sign.
	signNow := func() *httptest.ResponseRecorder {
		return e.Do(t, "POST", "/v1/contract/sign", tok, signBody(contracts.TemplateVersion, got.Contract.Hash))
	}
	e.Exec(t, `update app.students set birth_date = null where account_id = $1`, student)
	if s := decode(t, e.Do(t, "GET", "/v1/contract", tok, nil)); s.Needs != "birth_date" {
		t.Fatalf("no birth date: needs %q", s.Needs)
	}
	if res := signNow(); res.Code != http.StatusConflict || !strings.Contains(res.Body.String(), "birth_date_required") {
		t.Fatalf("sign without a birth date: %d %s", res.Code, res.Body)
	}
	e.Exec(t, `update app.students set birth_date = $2 where account_id = $1`, student, time.Now().AddDate(-17, 0, 0))
	if s := decode(t, e.Do(t, "GET", "/v1/contract", tok, nil)); s.Needs != "guardian" {
		t.Fatalf("minor, nobody invited: needs %q", s.Needs)
	}
	if res := signNow(); res.Code != http.StatusConflict || !strings.Contains(res.Body.String(), "guardian_required") {
		t.Fatalf("minor signing alone: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "POST", "/v1/me/guardians", tok, map[string]any{"relation": "mother", "fullName": "Ээж", "phone": "99117701"}); res.Code != http.StatusCreated {
		t.Fatalf("invite a parent: %d %s", res.Code, res.Body)
	}
	if s := decode(t, e.Do(t, "GET", "/v1/contract", tok, nil)); s.Needs != "" {
		t.Fatalf("parent invited: needs %q", s.Needs)
	}

	// A hash of some other text is refused: the student must sign what they read.
	if res := e.Do(t, "POST", "/v1/contract/sign", tok, signBody(contracts.TemplateVersion, "deadbeef")); res.Code != http.StatusConflict {
		t.Fatalf("stale hash: want 409, got %d %s", res.Code, res.Body)
	}
	// No drawing, no signature.
	bad := signBody(contracts.TemplateVersion, got.Contract.Hash)
	bad["signature"] = map[string]any{"path": `M0 0"/><script>`, "width": 320, "height": 160}
	if res := e.Do(t, "POST", "/v1/contract/sign", tok, bad); res.Code != http.StatusBadRequest {
		t.Fatalf("bad path: want 400, got %d %s", res.Code, res.Body)
	}

	res = e.Do(t, "POST", "/v1/contract/sign", tok, signBody(contracts.TemplateVersion, got.Contract.Hash))
	if res.Code != http.StatusOK {
		t.Fatalf("sign: %d %s", res.Code, res.Body)
	}
	// Under 18: signed by the student, waiting for a parent's co-signature (guardian_test.go).
	if s := decode(t, res); s.Status != "pending_guardian" || s.Signature == nil || s.Signature.SignerName != "Бат Болд" {
		t.Fatalf("after sign: %+v", s)
	}
	if res := e.Do(t, "POST", "/v1/contract/sign", tok, signBody(contracts.TemplateVersion, got.Contract.Hash)); res.Code != http.StatusConflict {
		t.Fatalf("second sign: want 409, got %d", res.Code)
	}
	if s := decode(t, e.Do(t, "GET", "/v1/contract", tok, nil)); s.Status != "pending_guardian" || s.Contract.Hash != got.Contract.Hash {
		t.Fatalf("get after sign: %+v", s)
	}

	// Staff read the signed copy; a viewer can't void it, an editor can, and the student signs again.
	viewer, _ := e.SeedStaff(t, auth.RoleViewer)
	editor, _ := e.SeedStaff(t, auth.RoleEditor)
	// Staff who don't look after the student get neither.
	for _, id := range []string{viewer, editor} {
		if res := e.Do(t, "GET", "/admin/v1/students/"+student+"/contract", e.Token(t, id), nil); res.Code != http.StatusForbidden {
			t.Fatalf("a stranger's read: want 403, got %d", res.Code)
		}
	}
	if res := e.Do(t, "POST", "/admin/v1/students/"+student+"/contract/void", e.Token(t, editor), nil); res.Code != http.StatusForbidden {
		t.Fatalf("a stranger's void: want 403, got %d", res.Code)
	}
	e.SetDashboard(t, viewer, "admin")
	e.SetDashboard(t, editor, "admin")
	res = e.Do(t, "GET", "/admin/v1/students/"+student+"/contract", e.Token(t, viewer), nil)
	var signedCopy struct {
		SignatureSVG string `json:"signatureSvg"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &signedCopy)
	if res.Code != http.StatusOK || !strings.HasPrefix(signedCopy.SignatureSVG, "<svg") {
		t.Fatalf("admin get: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "POST", "/admin/v1/students/"+student+"/contract/void", e.Token(t, viewer), nil); res.Code != http.StatusForbidden {
		t.Fatalf("viewer void: want 403, got %d", res.Code)
	}
	if res := e.Do(t, "POST", "/admin/v1/students/"+student+"/contract/void", e.Token(t, editor), nil); res.Code != http.StatusNoContent {
		t.Fatalf("void: %d %s", res.Code, res.Body)
	}
	if s := decode(t, e.Do(t, "GET", "/v1/contract", tok, nil)); s.Status != "ready" {
		t.Fatalf("after void: want ready, got %s", s.Status)
	}
	if res := e.Do(t, "GET", "/admin/v1/students/not-a-uuid/contract", e.Token(t, viewer), nil); res.Code != http.StatusNotFound {
		t.Fatalf("bad id: want 404, got %d", res.Code)
	}
}

// With Bitrix24 the contract opens at stage 4.1 (or later) of the student's own deal.
func TestContractFollowsDealStage(t *testing.T) {
	stage := "C9:UC_2V8BP4" // 3. БҮРТГЭХ БОЛОМЖТОЙ
	currency, amount := "MNT", 385000
	// The deal's generated documents, as crm.documentgenerator.document.get returns them.
	var docs []map[string]any
	pdf := "%PDF-1.4 first version"
	var docCalls atomic.Int64 // requests for the deal's documents
	var down atomic.Bool      // Bitrix24's documents can't be reached (the deal is read from our copy in production)
	fb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID any `json:"id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if strings.Contains(r.URL.Path, "documentgenerator") {
			docCalls.Add(1)
			if down.Load() {
				http.Error(w, `{"error":"unavailable"}`, http.StatusServiceUnavailable)
				return
			}
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/crm.item.get.json"):
			_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"item": map[string]any{"id": 530, "contactId": 7301, "stageId": stage, "categoryId": 9, "currencyId": currency, "opportunity": amount, "createdTime": "2026-11-05T10:00:00+03:00"}}})
		case strings.HasSuffix(r.URL.Path, "/crm.status.list.json"):
			c9Stages(w)
		case strings.HasSuffix(r.URL.Path, "/crm.documentgenerator.document.list.json"):
			_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"documents": docs}})
		case strings.HasSuffix(r.URL.Path, "/crm.documentgenerator.document.get.json"):
			for _, d := range docs {
				if fmt.Sprint(d["id"]) == fmt.Sprint(body.ID) {
					_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"document": d}})
					return
				}
			}
			http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
		case strings.HasSuffix(r.URL.Path, "/crm.documentgenerator.document.getPdf/"):
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write([]byte(pdf))
		default:
			http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
		}
	}))
	t.Cleanup(fb.Close)
	e := testutil.Open(t, func(c *config.Config) {
		c.BitrixWebhookURL = fb.URL + "/rest/1/secret/"
		c.BitrixCacheTTL = 0
	})
	mem := storage.NewMemory()
	e.Deps.Storage = mem
	e.Exec(t, `delete from app.contract_bitrix_documents where deal_id = 530`) // the test database outlives a run
	e.Exec(t, `delete from app.crm_extras where entity_type_id = 2 and item_id = 530`)
	doc := func(id, template, public, pdfURL string) map[string]any {
		return map[string]any{"id": id, "templateId": template, "title": "Сөүл салбарын гэрээ " + id, "updateTime": "t1",
			"publicUrl": public, "pdfUrlMachine": pdfURL}
	}
	pdfURL := fb.URL + "/rest/1/secret/crm.documentgenerator.document.getPdf/?token=x"

	unlinked, _ := e.SeedStudent(t, "test", "unlinked")
	if s := decode(t, e.Do(t, "GET", "/v1/contract", e.Token(t, unlinked), nil)); s.Status != "not_ready" || s.Contract != nil {
		t.Fatalf("no deal: %+v", s)
	}

	// A seed-demo test account at step 5 has no deal but gets the company's contract, the Seoul one when applying from Korea.
	e.Exec(t, `update app.students set demo_journey_step = 5, group_id = 'higher', apply_from = 'kr' where account_id = $1`, unlinked)
	s := decode(t, e.Do(t, "GET", "/v1/contract", e.Token(t, unlinked), nil))
	if s.Status != "ready" || s.Contract.Version != contracts.TemplateVersion {
		t.Fatalf("demo step 5: want the contract, got %+v", s)
	}
	if first := s.Contract.Sections[0].Paragraphs[0]; !strings.Contains(first, "Сөүл хот") {
		t.Fatalf("applying from Korea: want the Seoul contract, got %q", first)
	}

	student, _ := e.SeedStudent(t, "test", "contract")
	// The test database outlives a run: free the contact id an earlier run linked.
	e.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where bitrix_contact_id = 7301`)
	e.Exec(t, `update app.students set bitrix_contact_id = 7301, bitrix_deal_id = 530, group_id = 'higher', apply_from = 'kr' where account_id = $1`, student)
	tok := e.Token(t, student)
	if s := decode(t, e.Do(t, "GET", "/v1/contract", tok, nil)); s.Status != "not_ready" {
		t.Fatalf("stage 3: want not_ready, got %s", s.Status)
	}
	if res := e.Do(t, "POST", "/v1/contract/sign", tok, signBody(contracts.TemplateVersion, "x")); res.Code != http.StatusUnprocessableEntity {
		t.Fatalf("sign before 4.1: want 422, got %d %s", res.Code, res.Body)
	}

	// At 4.1 the contract is the one Bitrix24 generates: nothing to sign until the robot has made it.
	stage = "C9:EXECUTING" // 4.1. ГЭРЭЭ БАЙГУУЛАХ ШАТ
	if s := decode(t, e.Do(t, "GET", "/v1/contract", tok, nil)); s.Status != "not_ready" {
		t.Fatalf("4.1 without a document: want not_ready, got %s", s.Status)
	}
	// An invoice (template 63) isn't the contract.
	docs = []map[string]any{doc("70", "63", fb.URL+"/~inv", pdfURL)}
	if s := decode(t, e.Do(t, "GET", "/v1/contract", tok, nil)); s.Status != "not_ready" {
		t.Fatalf("4.1, only an invoice: want not_ready, got %s", s.Status)
	}
	// A PDF link off the portal is never followed.
	docs = []map[string]any{doc("75", "53", fb.URL+"/~abc12", "https://example.com/x.pdf")}
	if res := e.Do(t, "GET", "/v1/contract", tok, nil); res.Code != http.StatusBadGateway {
		t.Fatalf("foreign PDF link: want 502, got %d %s", res.Code, res.Body)
	}

	// Two generated contracts: the newer one counts, shared in Bitrix24 or not (C5 and C7 contracts aren't).
	docs = []map[string]any{doc("76", "53", fb.URL+"/~old", pdfURL), doc("77", "53", "", pdfURL)}
	s = decode(t, e.Do(t, "GET", "/v1/contract", tok, nil))
	if s.Status != "ready" || s.Contract.Version != "bitrix-77" || !strings.HasPrefix(s.Contract.DocumentURL, "/v1/contract/document/") ||
		s.Contract.Title != "Сөүл салбарын гэрээ 77" || len(s.Contract.Sections) != 0 || s.Contract.Draft {
		t.Fatalf("4.1 with a shared contract: want document 77, got %+v", s.Contract)
	}
	first := s.Contract.Hash
	link := s.Contract.DocumentURL

	// The link opens the PDF without a token (the in-app browser can't send one), from our storage; a tampered
	// one opens nothing.
	if _, got := open(t, e, mem, link); string(got) != pdf {
		t.Fatalf("document link: want the PDF, got %q", got)
	}
	// The PDF is ours now: opening the contract again doesn't ask Bitrix24, and still works while it is down.
	docCalls.Store(0)
	if s := decode(t, e.Do(t, "GET", "/v1/contract", tok, nil)); s.Contract == nil || s.Contract.Hash != first || docCalls.Load() != 0 {
		t.Fatalf("stored contract: want it without asking Bitrix24, asked %d times, got %+v", docCalls.Load(), s.Contract)
	}
	e.Exec(t, `update app.contract_bitrix_documents set checked_at = now() - interval '1 hour' where deal_id = 530`)
	down.Store(true)
	if _, got := open(t, e, mem, link); string(got) != pdf || docCalls.Load() == 0 {
		t.Fatalf("document link while Bitrix24 is down: want the stored PDF after asking, got %q", got)
	}
	down.Store(false)
	if res := e.Do(t, "GET", link[:len(link)-2]+"xx", "", nil); res.Code != http.StatusNotFound {
		t.Fatalf("tampered link: want 404, got %d", res.Code)
	}

	// Staff regenerate the PDF: the copy the student read is no longer the one on offer.
	pdf = "%PDF-1.4 second version"
	docs[1]["updateTime"] = "t2"
	if res := e.Do(t, "POST", "/v1/contract/sign", tok, signBody("bitrix-77", first)); res.Code != http.StatusConflict {
		t.Fatalf("sign a replaced PDF: want 409, got %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "GET", link, "", nil); res.Code != http.StatusGone {
		t.Fatalf("link to a replaced PDF: want 410, got %d", res.Code)
	}
	s = decode(t, e.Do(t, "GET", "/v1/contract", tok, nil))
	if s.Contract.Hash == first {
		t.Fatal("after a refused sign the screen still offers the old PDF")
	}
	// Bitrix24 says there is a newer document but its PDF can't be had: the old one can't be signed.
	docs = append(docs, doc("78", "53", "", "https://example.com/x.pdf"))
	if res := e.Do(t, "POST", "/v1/contract/sign", tok, signBody("bitrix-77", s.Contract.Hash)); res.Code != http.StatusBadGateway {
		t.Fatalf("sign with a newer document unread: want 502, got %d %s", res.Code, res.Body)
	}
	// Nor when Bitrix24 goes down after that. It can be read meanwhile.
	down.Store(true)
	if res := e.Do(t, "POST", "/v1/contract/sign", tok, signBody("bitrix-77", s.Contract.Hash)); res.Code != http.StatusBadGateway {
		t.Fatalf("sign while down, after a newer document was seen: want 502, got %d %s", res.Code, res.Body)
	}
	if s := decode(t, e.Do(t, "GET", "/v1/contract", tok, nil)); s.Contract == nil || s.Contract.Version != "bitrix-77" {
		t.Fatalf("read while down: want document 77, got %+v", s.Contract)
	}
	// Staff delete the newer document: once Bitrix24 says so, 77 is the contract again.
	down.Store(false)
	docs = docs[:2]
	if s := decode(t, e.Do(t, "GET", "/v1/contract", tok, nil)); s.Contract == nil || s.Contract.Version != "bitrix-77" {
		t.Fatalf("after the newer document is deleted: want document 77, got %+v", s.Contract)
	}
	// Bitrix24 down: the copy we hold is signed, but only the one the student read.
	down.Store(true)
	if res := e.Do(t, "POST", "/v1/contract/sign", tok, signBody("bitrix-77", first)); res.Code != http.StatusConflict {
		t.Fatalf("sign the replaced PDF while Bitrix24 is down: want 409, got %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "POST", "/v1/contract/sign", tok, signBody("bitrix-77", s.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("sign while Bitrix24 is down: want 200, got %d %s", res.Code, res.Body)
	}
	down.Store(false)
	s = decode(t, e.Do(t, "GET", "/v1/contract", tok, nil))
	if s.Status != "signed" || s.Contract.DocumentURL == "" || s.Contract.Version != "bitrix-77" {
		t.Fatalf("after signing: want the signed Bitrix24 copy, got %+v", s)
	}

	// The fee to transfer shows until staff confirm the deal, to the account of the deal's programme, and only when something is owed.
	currency = "KRW"
	s = decode(t, e.Do(t, "GET", "/v1/contract", tok, nil))
	if !s.Confirmed {
		t.Fatal("signed, unpaid: the contract is valid")
	}
	if s.Payment == nil || s.Payment.Amount != 385000 || s.Payment.Currency != "KRW" || s.Payment.AccountNumber != "3333-09-5694508" {
		t.Fatalf("signed, unpaid: want the transfer details, got %+v", s.Payment)
	}
	// The contract's number and the student's name, last name first.
	if s.Payment.Note != "2026/530 contract test" || s.Payment.Reference != s.Payment.Note {
		t.Fatalf("want the contract's number and the student's name, got %q", s.Payment.Note)
	}
	// "I've paid" tells the consultant once, in the student's chat, and leaves the payment open for staff to confirm.
	for range 2 {
		if res := e.Do(t, "POST", "/v1/contract/payment-reported", tok, nil); res.Code != http.StatusOK || decode(t, res).Payment.ReportedAt == nil {
			t.Fatalf("report payment: %d %s", res.Code, res.Body)
		}
	}
	var messages int
	if err := e.Deps.DB.QueryRow(t.Context(), `select count(*) from app.messages where sender_id = $1 and body like '%385000 KRW%'`, student).Scan(&messages); err != nil || messages != 1 {
		t.Fatalf("want one chat message about the payment, got %d (%v)", messages, err)
	}
	// Accounting didn't find the money: the student says it again, and the consultant hears of it again.
	e.Exec(t, `update app.student_contracts set payment_reported_at = null where student_id = $1`, student)
	e.Exec(t, `delete from app.crm_extras where entity_type_id = 2 and key = 'fee' and item_id = (select bitrix_deal_id from app.students where account_id = $1)`, student)
	for range 2 {
		if res := e.Do(t, "POST", "/v1/contract/payment-reported", tok, nil); res.Code != http.StatusOK {
			t.Fatalf("report again: %d %s", res.Code, res.Body)
		}
	}
	if err := e.Deps.DB.QueryRow(t.Context(), `select count(*) from app.messages where sender_id = $1 and body like '%385000 KRW%'`, student).Scan(&messages); err != nil || messages != 2 {
		t.Fatalf("want a second chat message, got %d (%v)", messages, err)
	}
	// A fee in another currency than the programme's account is not shown an account it can't be sent to.
	for _, c := range []struct {
		stage, currency string
		amount          int
	}{{"C9:PREPAYMENT_INVOICE", "MNT", 385000}, {"C9:PREPAYMENT_INVOICE", "KRW", 0}, {"C9:WON", "KRW", 385000}, {"C9:LOSE", "KRW", 385000}} {
		stage, currency, amount = c.stage, c.currency, c.amount
		if s := decode(t, e.Do(t, "GET", "/v1/contract", tok, nil)); s.Status != "signed" || s.Payment != nil || s.Confirmed != (stage != "C9:LOSE") {
			t.Fatalf("%+v: want no payment, valid unless cancelled, got %s %+v %v", c, s.Status, s.Payment, s.Confirmed)
		}
		if res := e.Do(t, "POST", "/v1/contract/payment-reported", tok, nil); res.Code != http.StatusConflict {
			t.Fatalf("%+v: report with nothing due: want 409, got %d", c, res.Code)
		}
	}
	e.Exec(t, `delete from app.student_contracts where student_id = $1`, student)
}
