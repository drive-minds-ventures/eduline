package httpx

import (
	"net/http/httptest"
	"testing"
)

// The dashboard's routes, its sign-in under /v1 included, refuse a field they don't know; the app's don't.
func TestStrictBody(t *testing.T) {
	for path, want := range map[string]bool{
		"/admin/v1/schools/1":     true,
		"/v1/auth/staff/login":    true,
		"/v1/auth/login":          false,
		"/v1/me/profile":          false,
		"/v1/documents/uploads":   false,
		"/v1/auth/staffing":       false,
		"/v1/administration/test": false,
	} {
		if got := StrictBody(httptest.NewRequest("POST", path, nil)); got != want {
			t.Errorf("%s: strict %v, want %v", path, got, want)
		}
	}
}
