package server_test

import (
	"bufio"
	"bytes"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/api"
	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// Routes that aren't part of the API contract: probes, the contract itself, and pages for people.
var notInContract = map[string]bool{
	"GET /readyz":       true,
	"GET /openapi.yaml": true,
	"GET /docs":         true,
	"GET /dev/bitrix":   true, // an HTML page (dev tools only)
}

var (
	specPath   = regexp.MustCompile(`^  (/\S*):\s*$`)
	specMethod = regexp.MustCompile(`^    (get|post|put|patch|delete):`)
	pathParam  = regexp.MustCompile(`\{[^}]+\}`)
)

// specOperations reads "METHOD /path" for every operation in api/openapi.yaml. Path parameters become {}, so a
// route and its documentation match whatever the parameters are called.
func specOperations(t *testing.T) map[string]bool {
	t.Helper()
	ops := map[string]bool{}
	var path string
	sc := bufio.NewScanner(bytes.NewReader(api.OpenAPI))
	inPaths := false
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, " ") && line != "" {
			inPaths = line == "paths:"
			path = ""
			continue
		}
		if !inPaths {
			continue
		}
		if m := specPath.FindStringSubmatch(line); m != nil {
			path = pathParam.ReplaceAllString(m[1], "{}")
			continue
		}
		if m := specMethod.FindStringSubmatch(line); m != nil && path != "" {
			ops[strings.ToUpper(m[1])+" "+path] = true
		}
	}
	if len(ops) < 100 {
		t.Fatalf("read only %d operations from openapi.yaml: has its layout changed?", len(ops))
	}
	return ops
}

// The contract and the router must list the same routes: the apps' types are generated from openapi.yaml
// (packages/api), so a route missing there has no types, and a documented route that doesn't exist is a lie.
// When this fails, document the route in api/openapi.yaml (then `npm run api:generate` at the repo root), or
// remove the stale operation.
func TestOpenAPIMatchesRouter(t *testing.T) {
	env := testutil.Open(t, testutil.WithDevTools(), func(c *config.Config) { c.StaffPasswordLogin, c.StaffEmailCodes = true, true })
	spec := specOperations(t)

	routes := map[string]bool{}
	err := chi.Walk(env.Router.(chi.Routes), func(method, pattern string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if method == http.MethodOptions || method == http.MethodHead {
			return nil
		}
		pattern = strings.TrimSuffix(strings.TrimSuffix(pattern, "/*"), "/")
		if pattern == "" {
			pattern = "/"
		}
		key := method + " " + pathParam.ReplaceAllString(pattern, "{}")
		if !notInContract[key] {
			routes[key] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	var undocumented, stale []string
	for k := range routes {
		if !spec[k] {
			undocumented = append(undocumented, k)
		}
	}
	for k := range spec {
		if !routes[k] {
			stale = append(stale, k)
		}
	}
	sort.Strings(undocumented)
	sort.Strings(stale)
	if len(undocumented) > 0 {
		t.Errorf("routes missing from api/openapi.yaml:\n  %s", strings.Join(undocumented, "\n  "))
	}
	if len(stale) > 0 {
		t.Errorf("operations in api/openapi.yaml the router doesn't have:\n  %s", strings.Join(stale, "\n  "))
	}
}
