package accounts_test

import (
	"net/http"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// The profile save right after sign-up: the account exists, the student row doesn't yet. It read
// app.accounts.phone_verified_at before any migration made it, so every new account got a 500 here.
func TestPutProfileAfterSignup(t *testing.T) {
	e := testutil.Open(t)
	id, _ := e.SeedAccount(t, "student")
	tok := e.Token(t, id)

	body := map[string]any{"firstName": "test", "lastName": "Profile", "phone": "+97699112233", "group": "academy"}
	if rec := e.Do(t, http.MethodPut, "/v1/me/profile", tok, body); rec.Code != http.StatusOK {
		t.Fatalf("first save: %d %s", rec.Code, rec.Body)
	}

	// A verified phone is kept; an unverified one is replaced.
	e.Exec(t, `update app.accounts set phone_verified_at = now() where id = $1`, id)
	body["phone"] = "+97688001122"
	if rec := e.Do(t, http.MethodPut, "/v1/me/profile", tok, body); rec.Code != http.StatusOK {
		t.Fatalf("second save: %d %s", rec.Code, rec.Body)
	}
	var phone string
	if err := e.Pool.QueryRow(t.Context(), `select phone from app.accounts where id = $1`, id).Scan(&phone); err != nil {
		t.Fatal(err)
	}
	if phone != "+97699112233" {
		t.Fatalf("verified phone was overwritten: %s", phone)
	}
}
