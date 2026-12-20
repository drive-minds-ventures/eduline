package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// call sends a request as an app build (version "" = a caller that doesn't say, like a build made before the
// app sent its version).
func call(t *testing.T, env *testutil.Env, method, path, token, version, platform string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	r := httptest.NewRequest(method, path, &buf)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if version != "" {
		r.Header.Set("X-App-Version", version)
		r.Header.Set("X-App-Platform", platform)
	}
	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, r)
	return w
}

// A build below the minimum is told to update on every app route; every other caller is served as before:
// newer builds, builds that don't say their version, other platforms, and the dashboard.
func TestOldAppBuildIsToldToUpdate(t *testing.T) {
	env := testutil.Open(t, func(c *config.Config) {
		c.AppMinIOS, c.AppLatestIOS, c.AppStoreURLIOS = "1.3.0", "1.4.0", "https://apps.apple.com/app/id6835187061"
	})
	creds := map[string]string{"email": fmt.Sprintf("appv-%s@example.com", uuid.NewString()[:8]), "password": "correct horse 1"}
	if w := call(t, env, "POST", "/v1/auth/signup", "", "", "", creds); w.Code != http.StatusCreated {
		t.Fatalf("signup: %d %s", w.Code, w.Body)
	}

	w := call(t, env, "POST", "/v1/auth/login", "", "1.2.5", "ios", creds)
	if w.Code != http.StatusUpgradeRequired {
		t.Fatalf("old build login: status %d, want 426: %s", w.Code, w.Body)
	}
	var refused struct {
		Error struct{ Code, MinVersion, StoreURL string }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &refused); err != nil || refused.Error.Code != "update_required" ||
		refused.Error.MinVersion != "1.3.0" || refused.Error.StoreURL != "https://apps.apple.com/app/id6835187061" {
		t.Errorf("old build login: body %s", w.Body)
	}

	// It can still ask why.
	w = call(t, env, "GET", "/v1/app/version", "", "1.2.5", "ios", nil)
	var st struct{ UpdateRequired, UpdateAvailable bool }
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil || w.Code != http.StatusOK || !st.UpdateRequired || !st.UpdateAvailable {
		t.Errorf("GET /v1/app/version for an old build: %d %s", w.Code, w.Body)
	}
	w = call(t, env, "GET", "/v1/app/version", "", "1.3.0", "ios", nil)
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil || st.UpdateRequired || !st.UpdateAvailable {
		t.Errorf("GET /v1/app/version for the minimum build: %s", w.Body)
	}

	for _, c := range []struct{ name, version, platform string }{
		{"the minimum build", "1.3.0", "ios"},
		{"a newer build", "1.10.0", "ios"},
		{"a build that doesn't say its version", "", ""},
		{"android, which has no minimum", "1.0.0", "android"},
		{"the web app", "1.0.0", "web"},
	} {
		if w := call(t, env, "POST", "/v1/auth/login", "", c.version, c.platform, creds); w.Code != http.StatusOK {
			t.Errorf("%s: login status %d, want 200: %s", c.name, w.Code, w.Body)
		}
	}

	// The dashboard is not an app build: /admin/v1 never asks for a version.
	staffID, _ := env.SeedStaff(t, auth.RoleViewer)
	if w := call(t, env, "GET", "/admin/v1/me", env.Token(t, staffID), "1.0.0", "ios", nil); w.Code != http.StatusOK {
		t.Errorf("/admin/v1/me with an old app version header: %d, want 200", w.Code)
	}
}

// Signing in and refreshing remember which build the account uses (app.app_installs).
func TestAppBuildIsRememberedPerAccount(t *testing.T) {
	env := testutil.Open(t)
	creds := map[string]string{"email": fmt.Sprintf("appv-%s@example.com", uuid.NewString()[:8]), "password": "correct horse 1"}
	w := call(t, env, "POST", "/v1/auth/signup", "", "1.3.0", "android", creds)
	if w.Code != http.StatusCreated {
		t.Fatalf("signup: %d %s", w.Code, w.Body)
	}
	var toks struct{ AccountID, RefreshToken string }
	if err := json.Unmarshal(w.Body.Bytes(), &toks); err != nil {
		t.Fatal(err)
	}
	installed := func() (version string, rows int) {
		t.Helper()
		if err := env.Pool.QueryRow(t.Context(), `select coalesce(max(version) filter (where platform = 'android'), ''), count(*)
			from app.app_installs where account_id = $1`, toks.AccountID).Scan(&version, &rows); err != nil {
			t.Fatal(err)
		}
		return version, rows
	}
	if v, n := installed(); v != "1.3.0" || n != 1 {
		t.Fatalf("after signup: version %q in %d rows, want 1.3.0 in 1", v, n)
	}

	// The student updates the app; the next refresh says so. Same phone, same row.
	if w := call(t, env, "POST", "/v1/auth/refresh", "", "1.4.0", "android", map[string]string{"refreshToken": toks.RefreshToken}); w.Code != http.StatusOK {
		t.Fatalf("refresh: %d %s", w.Code, w.Body)
	}
	if v, n := installed(); v != "1.4.0" || n != 1 {
		t.Errorf("after refresh: version %q in %d rows, want 1.4.0 in 1", v, n)
	}

	// A sign-in that doesn't say its build leaves the record alone.
	if w := call(t, env, "POST", "/v1/auth/login", "", "", "", creds); w.Code != http.StatusOK {
		t.Fatalf("login: %d %s", w.Code, w.Body)
	}
	if v, n := installed(); v != "1.4.0" || n != 1 {
		t.Errorf("after a login without a version: version %q in %d rows", v, n)
	}
}
