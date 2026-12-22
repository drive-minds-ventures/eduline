package finance_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func TestExternalTransferProof(t *testing.T) {
	for _, mode := range []string{"mock", "bank"} {
		t.Run(mode, func(t *testing.T) { testExternalTransferProof(t, mode) })
	}
}
func testExternalTransferProof(t *testing.T, mode string) {

	e := testutil.Open(t, func(c *config.Config) { c.QPay.Mode = mode })
	e.Deps.Storage = storage.NewMemory()
	clean(t, e)
	student, _ := e.SeedStudent(t, "Proof", "Student")
	other, _ := e.SeedStudent(t, "Other", "Student")
	tok := e.Token(t, student)
	mn := seed(t, e, auth.RoleConsultant, "accountant", "acc_mn")
	kr := seed(t, e, auth.RoleConsultant, "accountant", "acc_kr")
	send := func(purpose, content string, want int) string {
		t.Helper()
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		_ = mw.WriteField("purpose", purpose)
		_ = mw.WriteField("amount", "85000")
		file, err := mw.CreateFormFile("file", "receipt.pdf")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = file.Write([]byte(content))
		_ = mw.Close()
		req := httptest.NewRequest("POST", "/v1/payments/proofs", &b)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		e.Router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		var result struct{ ID string }
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.ID
	}
	send("tuition", "bad file", 400)
	for purpose, status := range map[string]string{"dorm": "approved", "tuition": "rejected"} {
		id := send(purpose, "%PDF-1.4 mock", 201)
		path := "/qpay/proofs/" + id
		call(t, e, mn, "GET", path, nil, 403)
		call(t, e, kr, "GET", path, nil, 200)
		if strings.Contains(e.Do(t, "GET", "/v1/payments", e.Token(t, other), nil).Body.String(), id) {
			t.Fatal("proof visible to another student")
		}
		review := map[string]string{"status": status}
		call(t, e, mn, "POST", path, review, 403)
		call(t, e, kr, "POST", path, review, 200)
		call(t, e, kr, "POST", path, review, 409)
		if res := e.Do(t, "GET", "/v1/payments", tok, nil); !strings.Contains(res.Body.String(), status) {
			t.Fatal(res.Body.String())
		}
	}
	var n int
	if err := e.Pool.QueryRow(t.Context(), "select count(*) from app.fin_payments").Scan(&n); err != nil || n != 0 {
		t.Fatal(err, n)
	}
}
