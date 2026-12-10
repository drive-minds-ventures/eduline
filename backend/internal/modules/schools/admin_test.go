package schools_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func TestAdminSchools(t *testing.T) {
	env := testutil.Open(t)
	editor, _ := env.SeedStaff(t, auth.RoleEditor)
	tok := env.Token(t, editor)
	tag := uuid.NewString()[:8]
	var id string
	if err := env.Pool.QueryRow(t.Context(), `insert into app.schools (slug, name, city) values ($1, $2, 'Seoul') returning id`,
		"hidden-"+tag, "Hidden "+tag).Scan(&id); err != nil {
		t.Fatal(err)
	}
	type page struct {
		Items []struct {
			ID        string `json:"id"`
			Published bool   `json:"published"`
		} `json:"items"`
	}
	list := func(path string) page {
		t.Helper()
		rec := env.Do(t, "GET", path, tok, nil)
		if rec.Code != 200 {
			t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body.String())
		}
		var p page
		_ = json.Unmarshal(rec.Body.Bytes(), &p)
		return p
	}
	if p := list("/admin/v1/schools?q=" + tag); len(p.Items) != 1 || p.Items[0].Published {
		t.Fatalf("admin list should include the hidden school: %+v", p.Items)
	}
	if p := list("/v1/schools?q=" + tag); len(p.Items) != 0 {
		t.Fatalf("the app's list must not show a hidden school: %+v", p.Items)
	}
	if rec := env.Do(t, "PATCH", "/admin/v1/schools/"+id, tok, map[string]any{"published": true}); rec.Code != 200 {
		t.Fatalf("publish: %d %s", rec.Code, rec.Body.String())
	}
	if p := list("/v1/schools?q=" + tag); len(p.Items) != 1 {
		t.Fatalf("published school should be in the app's list: %+v", p.Items)
	}
	viewer, _ := env.SeedStaff(t, auth.RoleViewer)
	if rec := env.Do(t, "PATCH", "/admin/v1/schools/"+id, env.Token(t, viewer), map[string]any{"published": false}); rec.Code != 403 {
		t.Fatalf("viewer may not change schools: %d", rec.Code)
	}
}
