package crm_test

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// A person's Bitrix24 sign-in is forgotten only when Bitrix24 refuses it, not when Bitrix24 is briefly down; and two
// changes at once refresh it once (a refresh token works only once).
func TestUserTokenRefresh(t *testing.T) {
	var status, calls atomic.Int64
	var answer atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		time.Sleep(50 * time.Millisecond) // so the callers overlap
		w.WriteHeader(int(status.Load()))
		fmt.Fprint(w, answer.Load())
	}))
	defer srv.Close()
	e := testutil.Open(t)
	o, err := bitrix.NewOAuth(bitrix.OAuthOptions{PortalURL: "https://x.bitrix24.com", ClientID: "a", ClientSecret: "b", TokenURL: srv.URL,
		SealKey: base64.RawURLEncoding.EncodeToString(make([]byte, 32))})
	if err != nil {
		t.Fatal(err)
	}
	e.Deps.BitrixOAuth = o
	id, _ := e.SeedStaff(t, auth.RoleConsultant)
	access, _ := o.Seal("old")
	refresh, _ := o.Seal("refresh-1")
	e.Exec(t, `insert into app.crm_bitrix_tokens (account_id, bitrix_user_id, access_sealed, refresh_sealed, expires_at)
		values ($1, 1, $2, $3, now() - interval '1 minute')`, id, access, refresh)
	kept := func() bool {
		var ok bool
		if err := e.Pool.QueryRow(t.Context(), `select exists (select 1 from app.crm_bitrix_tokens where account_id = $1)`, id).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}

	status.Store(503)
	answer.Store("busy")
	if got := crm.UserToken(t.Context(), e.Deps, id); got != "" || !kept() {
		t.Fatalf("after a 503: token %q, kept %v; want none, kept", got, kept())
	}

	status.Store(200)
	answer.Store(`{"access_token":"new","refresh_token":"refresh-2","expires_in":3600}`)
	calls.Store(0)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if got := crm.UserToken(t.Context(), e.Deps, id); got != "new" {
				t.Errorf("token %q, want the new one", got)
			}
		})
	}
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Fatalf("%d refreshes for four changes at once, want 1", n)
	}

	e.Exec(t, `update app.crm_bitrix_tokens set expires_at = now() where account_id = $1`, id)
	status.Store(400)
	answer.Store(`{"error":"invalid_grant"}`)
	if got := crm.UserToken(t.Context(), e.Deps, id); got != "" || kept() {
		t.Fatalf("after a refusal: token %q, kept %v; want none, gone", got, kept())
	}
}
