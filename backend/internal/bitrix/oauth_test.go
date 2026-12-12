package bitrix

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// oauth.bitrix.info answers with its own name in "domain" and the portal in "client_endpoint" (as it did on the
// first production sign-in); a token for another portal must still be refused.
func TestExchangeChecksThePortal(t *testing.T) {
	answer := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(answer)) //nolint:errcheck
	}))
	defer srv.Close()
	a, err := NewOAuth(OAuthOptions{PortalURL: "https://eduline.bitrix24.com", ClientID: "local.x", ClientSecret: "s",
		SealKey: "0123456789abcdef0123456789abcdef0123456789a", TokenURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, body string
		ok         bool
	}{
		{"real answer", `{"access_token":"a","refresh_token":"r","expires_in":3600,"domain":"oauth.bitrix.info",
			"server_endpoint":"https://oauth.bitrix.info/rest/","client_endpoint":"https://eduline.bitrix24.com/rest/","user_id":7}`, true},
		{"another portal", `{"access_token":"a","domain":"oauth.bitrix.info","client_endpoint":"https://other.bitrix24.com/rest/"}`, false},
		{"domain only, ours", `{"access_token":"a","domain":"eduline.bitrix24.com"}`, true},
		{"domain only, other", `{"access_token":"a","domain":"other.bitrix24.com"}`, false},
		{"error", `{"error":"invalid_grant","error_description":"bad code"}`, false},
	} {
		answer = c.body
		_, err := a.Exchange(context.Background(), "code")
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok=%v", c.name, err, c.ok)
		}
		if !c.ok && strings.Contains(c.name, "other") && (err == nil || !strings.Contains(err.Error(), "other.bitrix24.com")) {
			t.Errorf("%s: err = %v, want it to name the other portal", c.name, err)
		}
	}
}
