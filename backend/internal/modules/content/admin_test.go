package content_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/content"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func decode[T any](t *testing.T, body []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return v
}

// feedHas reports whether the post is in the student's feed.
func feedHas(t *testing.T, env *testutil.Env, tok, id string) bool {
	t.Helper()
	rec := env.Do(t, "GET", "/v1/feed", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("feed: %d %s", rec.Code, rec.Body)
	}
	feed := decode[struct{ Items []struct{ ID string } }](t, rec.Body.Bytes())
	for _, it := range feed.Items {
		if it.ID == id {
			return true
		}
	}
	return false
}

func TestAdminPostLifecycle(t *testing.T) {
	env := testutil.Open(t)
	editorID, _ := env.SeedStaff(t, auth.RoleEditor)
	editor := env.Token(t, editorID)
	studentID, _ := env.SeedStudent(t, "Bat", "Erdene") // academy group
	student := env.Token(t, studentID)

	// Create: a draft, not in the feed.
	rec := env.Do(t, "POST", "/admin/v1/posts", editor, map[string]any{
		"kind": "news", "title": "  Шинэ мэдээ  ", "summary": "s", "body": "# b", "groupIds": []string{"academy", "academy"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	p := decode[content.AdminPost](t, rec.Body.Bytes())
	if p.Status != "draft" || p.Title != "Шинэ мэдээ" || p.PublishedAt != nil || len(p.GroupIDs) != 1 {
		t.Fatalf("created post: %+v", p)
	}
	if feedHas(t, env, student, p.ID) {
		t.Fatal("a draft is in the feed")
	}

	// Publish: in the feed for the academy student.
	rec = env.Do(t, "POST", "/admin/v1/posts/"+p.ID+"/publish", editor, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("publish: %d %s", rec.Code, rec.Body)
	}
	pub := decode[content.AdminPost](t, rec.Body.Bytes())
	if pub.Status != "published" || pub.PublishedAt == nil {
		t.Fatalf("published post: %+v", pub)
	}
	if !feedHas(t, env, student, p.ID) {
		t.Fatal("published post is not in the feed")
	}

	// Patch to another group: gone from this student's feed. Fields left out stay.
	rec = env.Do(t, "PATCH", "/admin/v1/posts/"+p.ID, editor, map[string]any{"groupIds": []string{"higher"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body)
	}
	if got := decode[content.AdminPost](t, rec.Body.Bytes()); got.Title != "Шинэ мэдээ" || got.Body != "# b" || got.GroupIDs[0] != "higher" {
		t.Fatalf("patched post: %+v", got)
	}
	if feedHas(t, env, student, p.ID) {
		t.Fatal("post for another group is in the feed")
	}

	// KT content needs a signed contract.
	env.Do(t, "PATCH", "/admin/v1/posts/"+p.ID, editor, map[string]any{"groupIds": []string{}, "requiresContract": true})
	if feedHas(t, env, student, p.ID) {
		t.Fatal("contract-only post shown to a student without a contract")
	}
	env.Exec(t, `update app.students set contract_signed_at = now() where account_id = $1`, studentID)
	if !feedHas(t, env, student, p.ID) {
		t.Fatal("contract-only post hidden from a student with a contract")
	}

	// Unpublish then publish again keeps the first publication date.
	env.Do(t, "PATCH", "/admin/v1/posts/"+p.ID, editor, map[string]any{"status": "draft"})
	rec = env.Do(t, "POST", "/admin/v1/posts/"+p.ID+"/publish", editor, nil)
	if again := decode[content.AdminPost](t, rec.Body.Bytes()); !again.PublishedAt.Equal(*pub.PublishedAt) {
		t.Fatalf("republish moved publishedAt: %v → %v", pub.PublishedAt, again.PublishedAt)
	}

	// Archive: 204, out of the feed, still listed for staff.
	rec = env.Do(t, "DELETE", "/admin/v1/posts/"+p.ID, editor, nil)
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("archive: %d %q", rec.Code, rec.Body)
	}
	if feedHas(t, env, student, p.ID) {
		t.Fatal("archived post is in the feed")
	}
	rec = env.Do(t, "GET", "/admin/v1/posts?status=archived&kind=news&limit=200", editor, nil)
	list := decode[struct{ Items []content.AdminPost }](t, rec.Body.Bytes())
	found := false
	for _, it := range list.Items {
		found = found || it.ID == p.ID
		if it.Status != "archived" || it.Kind != "news" {
			t.Fatalf("filter let through %+v", it)
		}
	}
	if !found {
		t.Fatal("archived post missing from ?status=archived")
	}

	// Every change is audited against the post.
	var n int
	if err := env.Pool.QueryRow(context.Background(),
		`select count(*) from app.audit_log where target = $1 and actor_id = $2`, "post:"+p.ID, editorID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 7 { // create, publish, 3 patches (group, KT, unpublish), publish, archive
		t.Fatalf("audit rows: %d, want 7", n)
	}
}

func TestAdminPostValidation(t *testing.T) {
	env := testutil.Open(t)
	editorID, _ := env.SeedStaff(t, auth.RoleEditor)
	editor := env.Token(t, editorID)

	for name, body := range map[string]map[string]any{
		"no kind":       {"title": "t"},
		"bad kind":      {"kind": "ad", "title": "t"},
		"no title":      {"kind": "blog"},
		"blank title":   {"kind": "blog", "title": "   "},
		"unknown group": {"kind": "blog", "title": "t", "groupIds": []string{"nope"}},
		"status":        {"kind": "blog", "title": "t", "status": "published"},
	} {
		if rec := env.Do(t, "POST", "/admin/v1/posts", editor, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", name, rec.Code)
		}
	}

	rec := env.Do(t, "POST", "/admin/v1/posts", editor, map[string]any{"kind": "blog", "title": "t"})
	id := decode[content.AdminPost](t, rec.Body.Bytes()).ID
	if rec := env.Do(t, "PATCH", "/admin/v1/posts/"+id, editor, map[string]any{"status": "published"}); rec.Code != http.StatusBadRequest {
		t.Errorf("patch status=published: got %d, want 400", rec.Code)
	}
	for _, path := range []string{"/admin/v1/posts/not-a-uuid/publish", "/admin/v1/posts/00000000-0000-0000-0000-000000000000/publish"} {
		if rec := env.Do(t, "POST", path, editor, nil); rec.Code != http.StatusNotFound {
			t.Errorf("%s: got %d, want 404", path, rec.Code)
		}
	}
	if rec := env.Do(t, "GET", "/admin/v1/posts?status=gone", editor, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("bad status filter: got %d, want 400", rec.Code)
	}
}

func TestAdminPostPaging(t *testing.T) {
	env := testutil.Open(t)
	editorID, _ := env.SeedStaff(t, auth.RoleEditor)
	editor := env.Token(t, editorID)
	for range 3 {
		env.Do(t, "POST", "/admin/v1/posts", editor, map[string]any{"kind": "kt", "title": "page"})
	}
	seen := map[string]bool{}
	cursor := ""
	for page := 0; page < 1000; page++ {
		rec := env.Do(t, "GET", "/admin/v1/posts?limit=2&cursor="+cursor, editor, nil)
		res := decode[struct {
			Items      []content.AdminPost
			NextCursor *string
		}](t, rec.Body.Bytes())
		for _, it := range res.Items {
			if seen[it.ID] {
				t.Fatalf("post %s on two pages", it.ID)
			}
			seen[it.ID] = true
		}
		if res.NextCursor == nil {
			break
		}
		cursor = *res.NextCursor
	}
	if len(seen) < 3 {
		t.Fatalf("paged through %d posts, want at least 3", len(seen))
	}
}

func TestAdminPostAccess(t *testing.T) {
	env := testutil.Open(t)
	viewerID, _ := env.SeedStaff(t, auth.RoleViewer)
	studentID, _ := env.SeedStudent(t, "Bold", "Bat")
	for name, id := range map[string]string{"viewer": viewerID, "student": studentID} {
		tok := env.Token(t, id)
		if rec := env.Do(t, "POST", "/admin/v1/posts", tok, map[string]any{"kind": "blog", "title": "t"}); rec.Code != http.StatusForbidden {
			t.Errorf("%s create: got %d, want 403", name, rec.Code)
		}
	}
}

func TestAdminPostCover(t *testing.T) {
	env := testutil.Open(t) // storage is off in tests
	editorID, _ := env.SeedStaff(t, auth.RoleEditor)
	editor := env.Token(t, editorID)

	if rec := env.Do(t, "POST", "/admin/v1/posts/uploads", editor, map[string]any{"filename": "virus.exe"}); rec.Code != http.StatusBadRequest {
		t.Errorf("upload .exe: got %d, want 400", rec.Code)
	}
	if rec := env.Do(t, "POST", "/admin/v1/posts/uploads", editor, map[string]any{"filename": "cover.JPG"}); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("upload without storage: got %d, want 503", rec.Code)
	}
	// PDFs may be uploaded for the body (past the type check: 503 here only because storage is off)...
	if rec := env.Do(t, "POST", "/admin/v1/posts/uploads", editor, map[string]any{"filename": "Гарын авлага.PDF"}); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("upload pdf: got %d, want 503", rec.Code)
	}
	// ...but never as the cover.
	pdfKey := "posts/" + editorID + "/0b9f1c2e-1111-4222-8333-944455556666.pdf"
	if rec := env.Do(t, "POST", "/admin/v1/posts", editor, map[string]any{"kind": "news", "title": "t", "coverKey": pdfKey}); rec.Code != http.StatusBadRequest {
		t.Errorf("pdf cover: got %d, want 400", rec.Code)
	}

	key := "posts/" + editorID + "/" + "0b9f1c2e-1111-4222-8333-944455556666.jpg"
	for _, bad := range []string{"students/" + editorID + "/x.jpg", "posts/../secret.jpg", key + ".exe"} {
		if rec := env.Do(t, "POST", "/admin/v1/posts", editor, map[string]any{"kind": "news", "title": "t", "coverKey": bad}); rec.Code != http.StatusBadRequest {
			t.Errorf("coverKey %q: got %d, want 400", bad, rec.Code)
		}
	}

	rec := env.Do(t, "POST", "/admin/v1/posts", editor, map[string]any{"kind": "news", "title": "with cover", "coverKey": key})
	p := decode[content.AdminPost](t, rec.Body.Bytes())
	if rec.Code != http.StatusCreated || p.CoverKey == nil || *p.CoverKey != key || p.CoverURL != nil || p.Files == nil {
		t.Fatalf("create with cover: %d %+v", rec.Code, p)
	}
	// Leaving coverKey out keeps it; "" removes it.
	rec = env.Do(t, "PATCH", "/admin/v1/posts/"+p.ID, editor, map[string]any{"title": "renamed"})
	if got := decode[content.AdminPost](t, rec.Body.Bytes()); got.CoverKey == nil || *got.CoverKey != key {
		t.Fatalf("patch without coverKey dropped it: %+v", got)
	}
	rec = env.Do(t, "PATCH", "/admin/v1/posts/"+p.ID, editor, map[string]any{"coverKey": ""})
	if got := decode[content.AdminPost](t, rec.Body.Bytes()); got.CoverKey != nil {
		t.Fatalf(`patch coverKey "" kept it: %+v`, got)
	}
}
