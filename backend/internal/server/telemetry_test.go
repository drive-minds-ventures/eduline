package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func TestMetricsArePrivateAndUseRouteTemplates(t *testing.T) {
	env := testutil.Open(t, func(c *config.Config) { c.MetricsAddr = "127.0.0.1:0" })
	if rec := env.Do(t, "GET", "/metrics", "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("public API /metrics returned %d", rec.Code)
	}
	id, _ := env.SeedStudent(t, "Demo", "Student")
	const privateSlug = "private-school-slug"
	const privateQuery = "private-query-value"
	rec := env.Do(t, "GET", "/v1/schools/"+privateSlug+"?q="+privateQuery, env.Token(t, id), nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("school lookup returned %d: %s", rec.Code, rec.Body)
	}

	rec = httptest.NewRecorder()
	env.App.Metrics.ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("private metrics returned %d: %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	for _, expected := range []string{
		`eduline_http_request_duration_seconds_count{area="applications",method="GET",route="/v1/schools/{slug}",status="404"} 1`,
		"eduline_database_up 1",
		"go_goroutines ",
	} {
		if !strings.Contains(body, expected) {
			t.Errorf("metrics missing %q", expected)
		}
	}
	if strings.Contains(body, privateSlug) || strings.Contains(body, privateQuery) {
		t.Error("metrics include raw request data")
	}
}

func TestDiagnosticsConsentIsScopedToEligibleAccounts(t *testing.T) {
	env := testutil.Open(t)
	student, _ := env.SeedStudent(t, "Demo", "Student")
	env.Exec(t, `update app.students set birth_date = null where account_id = $1`, student) // "unknown age" first
	guardian, _ := env.SeedGuardian(t)
	studentToken := env.Token(t, student)
	guardianToken := env.Token(t, guardian)
	grant := map[string]any{"kind": "diagnostics", "version": "1", "granted": true}
	setAge := func(age int) {
		t.Helper()
		env.Exec(t, `update app.students set birth_date = current_date - make_interval(years => $1) where account_id = $2`, age, student)
	}
	for _, check := range []struct {
		name, token string
		age         int
		status      int
	}{
		{"unknown age", studentToken, 0, http.StatusForbidden},
		{"minor", studentToken, 16, http.StatusForbidden},
		{"adult", studentToken, 20, http.StatusCreated},
		{"guardian", guardianToken, 0, http.StatusCreated},
	} {
		t.Run(check.name, func(t *testing.T) {
			if check.age != 0 {
				setAge(check.age)
			}
			if rec := env.Do(t, "POST", "/v1/me/consents", check.token, grant); rec.Code != check.status {
				t.Fatalf("consent returned %d, want %d: %s", rec.Code, check.status, rec.Body)
			}
		})
	}
	setAge(16)
	rec := env.Do(t, "GET", "/v1/me/consents", studentToken, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"granted":false`) {
		t.Fatalf("previous consent remained active after age correction: %d %s", rec.Code, rec.Body)
	}
}

func TestClientFailureCountingRequiresConsentAndFixedLabels(t *testing.T) {
	env := testutil.Open(t, func(c *config.Config) { c.MetricsAddr = "127.0.0.1:0" })
	guardian, _ := env.SeedGuardian(t)
	tok := env.Token(t, guardian)
	report := map[string]string{"operation": "guardian_reload", "platform": "ios"}
	send := func(body map[string]string, status int) {
		t.Helper()
		if rec := env.Do(t, "POST", "/v1/me/diagnostics", tok, body); rec.Code != status {
			t.Fatalf("diagnostics: got %d, want %d: %s", rec.Code, status, rec.Body)
		}
	}
	consent := func(granted bool) {
		t.Helper()
		body := map[string]any{"kind": "diagnostics", "version": "1", "granted": granted}
		if rec := env.Do(t, "POST", "/v1/me/consents", tok, body); rec.Code != http.StatusCreated {
			t.Fatalf("consent: got %d: %s", rec.Code, rec.Body)
		}
	}

	send(report, http.StatusForbidden)
	consent(true)
	send(map[string]string{"operation": "private-data", "platform": "ios"}, http.StatusBadRequest)
	send(map[string]string{"operation": "guardian_reload", "platform": "ios", "details": "private-data"}, http.StatusBadRequest)
	send(report, http.StatusNoContent)
	consent(false)
	send(report, http.StatusForbidden)

	rec := httptest.NewRecorder()
	env.App.Metrics.ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	metrics := rec.Body.String()
	if !strings.Contains(metrics, `eduline_client_failures_total{operation="guardian_reload",platform="ios"} 1`) ||
		strings.Contains(metrics, "private-data") {
		t.Fatal("metrics counted a denied request or exported an unapproved label")
	}
}
