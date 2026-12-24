package contracts_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-pdf/fpdf"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/contractdoc"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// runJobs runs the queue until nothing is due.
func runJobs(t *testing.T, e *testutil.Env) {
	t.Helper()
	for range 50 {
		worked, err := e.Deps.Jobs.RunOnce(context.Background())
		if err != nil {
			t.Fatalf("jobs: %v", err)
		}
		if !worked {
			return
		}
	}
	t.Fatal("jobs: still running after 50")
}

func signedURL(t *testing.T, e *testutil.Env, path, tok string) string {
	t.Helper()
	res := e.Do(t, "GET", path, tok, nil)
	var s struct {
		SignedDocumentURL string `json:"signedDocumentUrl"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &s); err != nil || res.Code != http.StatusOK {
		t.Fatalf("GET %s: %d %s", path, res.Code, res.Body)
	}
	return s.SignedDocumentURL
}

// open follows a signed-copy link to the stored object and reads it.
func open(t *testing.T, e *testutil.Env, mem *storage.Memory, link string) (key string, pdf []byte) {
	t.Helper()
	res := e.Do(t, "GET", link, "", nil)
	loc := res.Header().Get("Location")
	if res.Code != http.StatusFound || !strings.HasPrefix(loc, "memory://") {
		t.Fatalf("signed link: want a redirect to storage, got %d %q", res.Code, loc)
	}
	key = strings.TrimPrefix(loc, "memory://")
	pdf, err := mem.Get(context.Background(), key, 50<<20)
	if err != nil {
		t.Fatal(err)
	}
	return key, pdf
}

// fakeWord stands in for LibreOffice: a PDF of n pages, and a note of what it was given.
func fakeWord(t *testing.T, n int, got *[][]byte) func(context.Context, []byte) ([]byte, error) {
	return func(_ context.Context, docx []byte) ([]byte, error) {
		*got = append(*got, docx)
		pdf := fpdf.New("P", "mm", "A4", "")
		for range n {
			pdf.AddPage()
		}
		var b bytes.Buffer
		if err := pdf.Output(&b); err != nil {
			t.Error(err)
		}
		return b.Bytes(), nil
	}
}

// With the Word converter, the signed copy of the app's own contract is the company's Word file, filled in as the
// student read it, and the parent's copy is the same one: it isn't made again.
func TestSignedCopyIsTheWordFile(t *testing.T) {
	e := testutil.Open(t)
	mem := storage.NewMemory()
	var given [][]byte
	e.Deps.Storage, e.Deps.ToPDF = mem, fakeWord(t, 7, &given)
	student, _ := e.SeedStudent(t, "Болд", "Бат")
	e.Exec(t, `update app.students set group_id = 'language', birth_date = $2 where account_id = $1`, student, time.Now().AddDate(-16, 0, 0))
	stok := e.Token(t, student)
	guardian, _ := e.SeedGuardian(t)
	e.LinkGuardian(t, guardian, student)

	c := decode(t, e.Do(t, "GET", "/v1/contract", stok, nil))
	if res := e.Do(t, "POST", "/v1/contract/sign", stok, signBody(c.Contract.Version, c.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("sign: %d %s", res.Code, res.Body)
	}
	runJobs(t, e)
	if _, pdf := open(t, e, mem, signedURL(t, e, "/v1/contract", stok)); pageCount(t, pdf) != 9 {
		t.Fatalf("want the 7 pages of the Word file, a signature and an audit page, got %d", pageCount(t, pdf))
	}
	// The queue may hold other tests' contracts too: ours is among what was converted.
	ours := slices.ContainsFunc(given, func(docx []byte) bool {
		paras, err := contractdoc.Parse(docx)
		if err != nil {
			t.Fatal(err)
		}
		var all string
		for _, p := range paras {
			all += p.Text + "\n"
		}
		return strings.Contains(all, "хэлний бэлтгэлийн") && strings.Contains(all, "Овог: Бат\nНэр: Болд\n") && !strings.Contains(all, "{")
	})
	if !ours {
		t.Fatalf("no Word file filled in for the student among %d", len(given))
	}
	given = nil

	path := "/v1/guardian/children/" + student + "/contract/sign"
	if res := e.Do(t, "POST", path, e.Token(t, guardian), signBody(c.Contract.Version, c.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("guardian: %d %s", res.Code, res.Body)
	}
	runJobs(t, e)
	key, pdf := open(t, e, mem, signedURL(t, e, "/v1/contract", stok))
	if !strings.HasSuffix(key, "-signed-2.pdf") || pageCount(t, pdf) < 9 || len(given) != 0 {
		t.Fatalf("parent's copy: %s, %d pages, converted %d times", key, pageCount(t, pdf), len(given))
	}
}

// The app's own text: the student signs, then a guardian; each signature gets its own signed copy.
func TestSignedCopyWithGuardian(t *testing.T) {
	e := testutil.Open(t)
	mem := storage.NewMemory()
	e.Deps.Storage = mem
	student, _ := e.SeedStudent(t, "Болд", "Бат")
	e.Exec(t, `update app.students set group_id = 'higher', birth_date = $2 where account_id = $1`, student, time.Now().AddDate(-16, 0, 0))
	stok := e.Token(t, student)
	guardian, _ := e.SeedGuardian(t)
	e.LinkGuardian(t, guardian, student)
	gtok := e.Token(t, guardian)
	gpath := "/v1/guardian/children/" + student + "/contract"

	c := decode(t, e.Do(t, "GET", "/v1/contract", stok, nil))
	if res := e.Do(t, "POST", "/v1/contract/sign", stok, signBody(c.Contract.Version, c.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("sign: %d %s", res.Code, res.Body)
	}
	if u := signedURL(t, e, "/v1/contract", stok); u != "" {
		t.Fatalf("before the job runs there is no signed copy, got %q", u)
	}
	runJobs(t, e)

	link := signedURL(t, e, "/v1/contract", stok)
	key1, pdf1 := open(t, e, mem, link)
	if !strings.HasSuffix(key1, "-signed-1.pdf") || !strings.HasPrefix(key1, "contracts/"+student+"/") {
		t.Fatalf("student's copy key: %q", key1)
	}
	if n := pageCount(t, pdf1); n < 3 {
		t.Fatalf("text + signature + audit pages, got %d", n)
	}
	if signedURL(t, e, gpath, gtok) == "" {
		t.Fatal("the guardian should see the signed copy too")
	}
	// A tampered link opens nothing. Change one whole character of the signature: its last character carries only 4
	// bits (unpadded base64), so overwriting the end with fixed text matched the real signature about 1 run in 1,024.
	i := len(link) - 3
	swap := byte('A')
	if link[i] == swap {
		swap = 'B'
	}
	if res := e.Do(t, "GET", link[:i]+string(swap)+link[i+1:], "", nil); res.Code != http.StatusNotFound {
		t.Fatalf("tampered link: want 404, got %d", res.Code)
	}

	// The guardian co-signs: a second copy with both signatures; the first stays in storage.
	if res := e.Do(t, "POST", gpath+"/sign", gtok, signBody(c.Contract.Version, c.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("co-sign: %d %s", res.Code, res.Body)
	}
	runJobs(t, e)
	key2, pdf2 := open(t, e, mem, signedURL(t, e, "/v1/contract", stok))
	if !strings.HasSuffix(key2, "-signed-2.pdf") || bytes.Equal(pdf1, pdf2) {
		t.Fatalf("co-signed copy: key %q", key2)
	}
	if _, err := mem.Get(context.Background(), key1, 50<<20); err != nil {
		t.Fatalf("the student's copy should stay: %v", err)
	}

	// Running the job again changes nothing (jobs are delivered at least once).
	var id, sha string
	if err := e.Pool.QueryRow(context.Background(), `select id, signed_pdf_sha256 from app.student_contracts
		where student_id = $1 and voided_at is null`, student).Scan(&id, &sha); err != nil {
		t.Fatal(err)
	}
	if err := e.Deps.Jobs.Enqueue(context.Background(), "contract.finalize", map[string]string{"contractId": id}); err != nil {
		t.Fatal(err)
	}
	runJobs(t, e)
	var again string
	_ = e.Pool.QueryRow(context.Background(), `select signed_pdf_sha256 from app.student_contracts where id = $1`, id).Scan(&again)
	if again != sha {
		t.Fatal("a repeated job rebuilt the signed copy")
	}

	// Staff see it too; after a void the student has no signed copy until they sign again.
	editor, _ := e.SeedStaff(t, auth.RoleEditor)
	e.SetDashboard(t, editor, "admin")
	if u := signedURL(t, e, "/admin/v1/students/"+student+"/contract", e.Token(t, editor)); u == "" {
		t.Fatal("staff should get the signed copy")
	}
	if res := e.Do(t, "POST", "/admin/v1/students/"+student+"/contract/void", e.Token(t, editor), nil); res.Code != http.StatusNoContent {
		t.Fatalf("void: %d", res.Code)
	}
	if res := e.Do(t, "GET", link, "", nil); res.Code != http.StatusNotFound {
		t.Fatalf("link to a voided copy: want 404, got %d", res.Code)
	}
}

// Without storage (local dev) the job does nothing and doesn't fail.
func TestSignedCopyWithoutStorage(t *testing.T) {
	e := testutil.Open(t)
	student, _ := e.SeedStudent(t, "Болд", "Бат")
	e.Exec(t, `update app.students set group_id = 'higher', birth_date = $2 where account_id = $1`, student, time.Now().AddDate(-20, 0, 0))
	tok := e.Token(t, student)
	c := decode(t, e.Do(t, "GET", "/v1/contract", tok, nil))
	if res := e.Do(t, "POST", "/v1/contract/sign", tok, signBody(c.Contract.Version, c.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("sign: %d %s", res.Code, res.Body)
	}
	runJobs(t, e)
	var failed int
	_ = e.Pool.QueryRow(context.Background(), `select count(*) from app.jobs where kind = 'contract.finalize'
		and payload->>'contractId' in (select id::text from app.student_contracts where student_id = $1)
		and (failed_at is not null or last_error is not null)`, student).Scan(&failed)
	if failed != 0 || signedURL(t, e, "/v1/contract", tok) != "" {
		t.Fatalf("without storage: %d failed jobs", failed)
	}
}

// A Bitrix24 contract: the signed copy is the PDF the student read with the two pages after it, built from the copy
// kept in storage, or from Bitrix24 if keeping it had failed.
func TestSignedCopyOfBitrixPDF(t *testing.T) {
	orig := fpdf.New("P", "mm", "A4", "")
	for range 2 {
		orig.AddPage()
		orig.SetFont("Helvetica", "", 12)
		orig.Cell(40, 10, "Bitrix24 contract")
	}
	var b bytes.Buffer
	if err := orig.Output(&b); err != nil {
		t.Fatal(err)
	}
	pdf := b.Bytes()

	var pdfURL string
	fb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d := map[string]any{"id": "91", "templateId": "53", "title": "Сөүл салбарын гэрээ 91", "updateTime": "t1", "publicUrl": "", "pdfUrlMachine": pdfURL}
		switch {
		case strings.HasSuffix(r.URL.Path, "/crm.item.get.json"):
			_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"item": map[string]any{"id": 531, "contactId": 7302, "stageId": "C9:EXECUTING", "categoryId": 9}}})
		case strings.HasSuffix(r.URL.Path, "/crm.status.list.json"):
			c9Stages(w)
		case strings.HasSuffix(r.URL.Path, "/crm.documentgenerator.document.list.json"):
			_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"documents": []any{d}}})
		case strings.HasSuffix(r.URL.Path, "/crm.documentgenerator.document.get.json"):
			_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"document": d}})
		case strings.HasSuffix(r.URL.Path, "/crm.documentgenerator.document.getPdf/"):
			_, _ = w.Write(pdf)
		default:
			http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
		}
	}))
	t.Cleanup(fb.Close)
	pdfURL = fb.URL + "/rest/1/secret/crm.documentgenerator.document.getPdf/?token=x"
	e := testutil.Open(t, func(c *config.Config) {
		c.BitrixWebhookURL = fb.URL + "/rest/1/secret/"
		c.BitrixCacheTTL = 0
	})
	mem := storage.NewMemory()
	e.Deps.Storage = mem
	e.Exec(t, `delete from app.contract_bitrix_documents where deal_id = 531`) // the test database outlives a run

	student, _ := e.SeedStudent(t, "test", "signed-copy")
	e.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where bitrix_contact_id = 7302`)
	e.Exec(t, `update app.students set bitrix_contact_id = 7302, bitrix_deal_id = 531, group_id = 'higher', apply_from = 'kr', birth_date = $2
		where account_id = $1`, student, time.Now().AddDate(-20, 0, 0))
	tok := e.Token(t, student)
	t.Cleanup(func() { e.Exec(t, `delete from app.student_contracts where student_id = $1`, student) })

	c := decode(t, e.Do(t, "GET", "/v1/contract", tok, nil))
	if c.Status != "ready" || c.Contract.Version != "bitrix-91" {
		t.Fatalf("want the Bitrix24 contract, got %+v", c)
	}
	if res := e.Do(t, "POST", "/v1/contract/sign", tok, signBody(c.Contract.Version, c.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("sign: %d %s", res.Code, res.Body)
	}
	// Keeping the PDF failed: the job takes it from Bitrix24 (still the same PDF) and keeps it then.
	var id string
	if err := e.Pool.QueryRow(context.Background(), `select id from app.student_contracts where student_id = $1 and voided_at is null`, student).Scan(&id); err != nil {
		t.Fatal(err)
	}
	_ = mem.Delete(context.Background(), fmt.Sprintf("contracts/%s/%s.pdf", student, id))
	e.Exec(t, `update app.student_contracts set pdf_key = null where id = $1`, id)

	runJobs(t, e)
	_, out := open(t, e, mem, signedURL(t, e, "/v1/contract", tok))
	if n := pageCount(t, out); n != 4 {
		t.Fatalf("2 contract pages + signature + audit: want 4, got %d", n)
	}
	var kept *string
	_ = e.Pool.QueryRow(context.Background(), `select pdf_key from app.student_contracts where id = $1`, id).Scan(&kept)
	if kept == nil || *kept == "" {
		t.Fatal("the original PDF should be kept now")
	}
}
