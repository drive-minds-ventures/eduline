package files_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/text/unicode/norm"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/files"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type testEnv struct {
	*testutil.Env
	mem *storage.Memory
}

func openEnv(t *testing.T) *testEnv {
	t.Helper()
	mem := storage.NewMemory()
	env := testutil.Open(t)
	env.Deps.Storage = mem
	return &testEnv{Env: env, mem: mem}
}

func (e *testEnv) seedStaffMember(t *testing.T, role auth.StaffRole, dashRole string, teams ...string) (id, tok string) {
	t.Helper()
	id, _ = e.SeedStaff(t, role)
	e.Exec(t, `update app.staff_members set dashboard_role = $2, teams = $3 where account_id = $1`, id, dashRole, teams)
	return id, e.Token(t, id)
}

func uploadMultipart(t *testing.T, e *testEnv, tok, folderID, filename string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if folderID != "" {
		if err := mw.WriteField("folderId", folderID); err != nil {
			t.Fatal(err)
		}
	}
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/v1/files/upload", &buf)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	e.Router.ServeHTTP(rec, req)
	return rec
}

func decodeJSON[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return v
}

func TestFolderCRUDAndNormalization(t *testing.T) {
	e := openEnv(t)
	_, aliceTok := e.seedStaffMember(t, auth.RoleConsultant, "staff", "d2mn")

	rec := e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, map[string]any{"name": "Docs"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create folder: %d %s", rec.Code, rec.Body.String())
	}
	root := decodeJSON[files.FsNode](t, rec)

	// Duplicate case-insensitive sibling -> 409.
	if rec := e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, map[string]any{"name": "docs"}); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate folder: got %d, want 409 (%s)", rec.Code, rec.Body.String())
	}

	// Korean NFD vs NFC duplicate detection inside folder -> 409.
	nfc := norm.NFC.String("서류")
	nfd := norm.NFD.String("서류")
	if rec := e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, map[string]any{"parentId": root.ID, "name": nfc}); rec.Code != http.StatusCreated {
		t.Fatalf("create NFC folder: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, map[string]any{"parentId": root.ID, "name": nfd}); rec.Code != http.StatusConflict {
		t.Fatalf("create NFD duplicate folder: got %d, want 409 (%s)", rec.Code, rec.Body.String())
	}

	// Rename nested folder without moving it to root (omitted parentId).
	rec = e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, map[string]any{"parentId": root.ID, "name": "Old"})
	child := decodeJSON[files.FsNode](t, rec)
	rec = e.Do(t, http.MethodPatch, "/admin/v1/files/nodes/"+child.ID, aliceTok, map[string]any{"name": "New"})
	if rec.Code != http.StatusOK {
		t.Fatalf("rename child: %d %s", rec.Code, rec.Body.String())
	}
	renamed := decodeJSON[files.FsNode](t, rec)
	if renamed.ParentID == nil || *renamed.ParentID != root.ID || renamed.Name != "New" {
		t.Fatalf("rename moved node unexpectedly: %+v", renamed)
	}

	// Explicitly pass parentId: null to move to root.
	rec = e.Do(t, http.MethodPatch, "/admin/v1/files/nodes/"+child.ID, aliceTok, map[string]any{"parentId": nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("move to root: %d %s", rec.Code, rec.Body.String())
	}
	moved := decodeJSON[files.FsNode](t, rec)
	if moved.ParentID != nil {
		t.Fatalf("expected parentId=nil, got %v", *moved.ParentID)
	}

	// Cycle check: cannot move root into its own child.
	rec = e.Do(t, http.MethodPatch, "/admin/v1/files/nodes/"+moved.ID, aliceTok, map[string]any{"parentId": root.ID})
	if rec.Code != http.StatusOK {
		t.Fatalf("move back under root: %d", rec.Code)
	}
	rec = e.Do(t, http.MethodPatch, "/admin/v1/files/nodes/"+root.ID, aliceTok, map[string]any{"parentId": moved.ID})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("cycle move: got %d, want 400 (%s)", rec.Code, rec.Body.String())
	}

	// Invalid names.
	for _, bad := range []string{"", " ", ".", "..", "a/b", "a\\b", "bad\x00name"} {
		if rec := e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, map[string]any{"name": bad}); rec.Code != http.StatusBadRequest {
			t.Errorf("bad name %q: got %d, want 400", bad, rec.Code)
		}
	}
}

func TestSharingPermissionsAndAdminRules(t *testing.T) {
	e := openEnv(t)
	aliceID, aliceTok := e.seedStaffMember(t, auth.RoleConsultant, "staff", "d2mn")
	bobID, bobTok := e.seedStaffMember(t, auth.RoleConsultant, "staff", "d2kr")
	_, adminTok := e.seedStaffMember(t, auth.RoleAdmin, "admin", "mgmt")
	_, viewerTok := e.seedStaffMember(t, auth.RoleViewer, "staff", "d2kr")

	// Alice builds: /Private/TeamRoot/Nested/Deep/note.txt and /AliceOnly
	priv := decodeJSON[files.FsNode](t, e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, map[string]any{"name": "Private"}))
	aliceOnly := decodeJSON[files.FsNode](t, e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, map[string]any{"name": "AliceOnly"}))
	sharedRoot := decodeJSON[files.FsNode](t, e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, map[string]any{"parentId": priv.ID, "name": "TeamRoot"}))
	nested := decodeJSON[files.FsNode](t, e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, map[string]any{"parentId": sharedRoot.ID, "name": "Nested"}))
	deep := decodeJSON[files.FsNode](t, e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, map[string]any{"parentId": nested.ID, "name": "Deep"}))

	rec := uploadMultipart(t, e, aliceTok, deep.ID, "note.txt", []byte("hello team"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	note := decodeJSON[files.FsNode](t, rec)

	// Private isolation: Bob cannot read Alice's private folder or file; scope=all is 403 for non-admin.
	if rec := e.Do(t, http.MethodGet, "/admin/v1/files?folderId="+priv.ID, bobTok, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("bob read private folder: got %d, want 404", rec.Code)
	}
	if rec := e.Do(t, http.MethodGet, "/admin/v1/files?scope=all", bobTok, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("bob scope=all: got %d, want 403", rec.Code)
	}

	// Admin can see Alice's private folder (temporary shortcut) as view.
	rec = e.Do(t, http.MethodGet, "/admin/v1/files?scope=all", adminTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin scope=all: %d %s", rec.Code, rec.Body.String())
	}
	rec = e.Do(t, http.MethodGet, "/admin/v1/files?folderId="+priv.ID, adminTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin read private folder: %d %s", rec.Code, rec.Body.String())
	}
	var adminList struct {
		Access string `json:"access"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &adminList)
	if adminList.Access != "view" {
		t.Fatalf("admin private access = %q, want view", adminList.Access)
	}

	// Share TeamRoot with team d2kr (edit), nested with bob (view) — check dedup in scope=shared.
	rec = e.Do(t, http.MethodPut, "/admin/v1/files/nodes/"+sharedRoot.ID+"/shares", aliceTok, map[string]any{
		"items": []map[string]any{
			{"targetKind": "team", "targetId": "d2kr", "access": "edit"},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("share TeamRoot: %d %s", rec.Code, rec.Body.String())
	}
	e.Do(t, http.MethodPut, "/admin/v1/files/nodes/"+nested.ID+"/shares", aliceTok, map[string]any{
		"items": []map[string]any{
			{"targetKind": "user", "targetId": bobID, "access": "view"},
		},
	})

	// Shared listing should include TeamRoot and must NOT include duplicate Nested.
	rec = e.Do(t, http.MethodGet, "/admin/v1/files?scope=shared", bobTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("bob shared: %d %s", rec.Code, rec.Body.String())
	}
	var sharedListing struct {
		Items []files.FsNode `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &sharedListing)
	var sawRoot, sawNested bool
	for _, it := range sharedListing.Items {
		if it.ID == sharedRoot.ID {
			sawRoot = true
		}
		if it.ID == nested.ID {
			sawNested = true
		}
	}
	if !sawRoot || sawNested {
		t.Fatalf("shared dedup failed: sawRoot=%v sawNested=%v items=%+v", sawRoot, sawNested, sharedListing.Items)
	}

	// Breadcrumb truncation: Bob browsing Deep must NOT see "Private".
	rec = e.Do(t, http.MethodGet, "/admin/v1/files?folderId="+deep.ID, bobTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("bob list deep: %d %s", rec.Code, rec.Body.String())
	}
	var deepListing struct {
		Breadcrumbs []files.Breadcrumb `json:"breadcrumbs"`
		Access      string             `json:"access"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &deepListing)
	if deepListing.Access != "edit" {
		t.Fatalf("bob deep access = %q, want edit", deepListing.Access)
	}
	for _, bc := range deepListing.Breadcrumbs {
		if bc.Name == "Private" {
			t.Fatalf("private ancestor leaked in breadcrumbs: %+v", deepListing.Breadcrumbs)
		}
	}
	if len(deepListing.Breadcrumbs) != 3 || deepListing.Breadcrumbs[0].Name != "TeamRoot" {
		t.Fatalf("unexpected breadcrumbs: %+v", deepListing.Breadcrumbs)
	}

	// Upload inside shared folder inherits tree owner_id (Alice), not uploader (Bob).
	rec = uploadMultipart(t, e, bobTok, deep.ID, "bob-upload.txt", []byte("from bob"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("bob upload to shared folder: %d %s", rec.Code, rec.Body.String())
	}
	bobFile := decodeJSON[files.FsNode](t, rec)
	if bobFile.OwnerID != aliceID || bobFile.CreatedBy != bobID {
		t.Fatalf("owner/createdBy mismatch: owner=%s createdBy=%s", bobFile.OwnerID, bobFile.CreatedBy)
	}
	var key string
	if err := e.Pool.QueryRow(context.Background(), `select object_key from app.fs_nodes where id = $1`, bobFile.ID).Scan(&key); err != nil {
		t.Fatal(err)
	}
	if got := e.mem.Meta(key)["owner-id"]; got != aliceID {
		t.Fatalf("s3 meta owner-id = %q, want %q", got, aliceID)
	}

	// Editor privilege escalation checks: Bob CANNOT move note to AliceOnly or root, or rename/delete sharedRoot.
	if rec := e.Do(t, http.MethodPatch, "/admin/v1/files/nodes/"+note.ID, bobTok, map[string]any{"parentId": aliceOnly.ID}); rec.Code != http.StatusNotFound && rec.Code != http.StatusForbidden {
		t.Fatalf("bob move to AliceOnly: got %d, want 403/404", rec.Code)
	}
	if rec := e.Do(t, http.MethodPatch, "/admin/v1/files/nodes/"+note.ID, bobTok, map[string]any{"parentId": nil}); rec.Code != http.StatusForbidden {
		t.Fatalf("bob move to root: got %d, want 403", rec.Code)
	}
	if rec := e.Do(t, http.MethodPatch, "/admin/v1/files/nodes/"+sharedRoot.ID, bobTok, map[string]any{"name": "Hijacked"}); rec.Code != http.StatusForbidden {
		t.Fatalf("bob rename shared root: got %d, want 403", rec.Code)
	}
	if rec := e.Do(t, http.MethodDelete, "/admin/v1/files/nodes/"+sharedRoot.ID, bobTok, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("bob delete shared root: got %d, want 403", rec.Code)
	}

	// Admin explicit edit share must NOT be downgraded to view.
	_, admin2Tok := e.seedStaffMember(t, auth.RoleAdmin, "admin", "d2kr")
	rec = e.Do(t, http.MethodGet, "/admin/v1/files?folderId="+sharedRoot.ID, admin2Tok, nil)
	var admin2List struct {
		Access string `json:"access"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &admin2List)
	if admin2List.Access != "edit" {
		t.Fatalf("admin explicit edit share downgraded to %q", admin2List.Access)
	}

	// Viewer role is capped at view even when team d2kr has edit share.
	rec = e.Do(t, http.MethodGet, "/admin/v1/files?folderId="+sharedRoot.ID, viewerTok, nil)
	var viewerList struct {
		Access string `json:"access"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &viewerList)
	if viewerList.Access != "view" {
		t.Fatalf("viewer access = %q, want view", viewerList.Access)
	}

	// Deactivated owner: admin gets owner rights to manage/delete zombie files.
	e.Exec(t, `update app.staff_members set active = false where account_id = $1`, aliceID)
	rec = e.Do(t, http.MethodPut, "/admin/v1/files/nodes/"+aliceOnly.ID+"/shares", adminTok, map[string]any{"items": []any{}})
	if rec.Code != http.StatusOK {
		t.Fatalf("admin manage deactivated owner shares: got %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
}

func TestUploadConflictCleanupAndDeleteJob(t *testing.T) {
	e := openEnv(t)
	_, aliceTok := e.seedStaffMember(t, auth.RoleConsultant, "staff", "d2mn")

	folder := decodeJSON[files.FsNode](t, e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, map[string]any{"name": "Cleanup"}))
	rec := uploadMultipart(t, e, aliceTok, folder.ID, "dup.txt", []byte("first"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("first upload: %d %s", rec.Code, rec.Body.String())
	}
	keysBefore := len(e.mem.Keys())
	if keysBefore != 1 {
		t.Fatalf("expected 1 stored key, got %d", keysBefore)
	}

	// Duplicate upload -> 409 and orphaned S3 object cleaned up.
	rec = uploadMultipart(t, e, aliceTok, folder.ID, "dup.txt", []byte("second"))
	if rec.Code != http.StatusConflict {
		t.Fatalf("dup upload: got %d, want 409 (%s)", rec.Code, rec.Body.String())
	}
	if got := len(e.mem.Keys()); got != 1 {
		t.Fatalf("orphan S3 object leaked: got %d keys, want 1", got)
	}

	// Soft-delete folder enqueues files.object.delete job and deletes S3 object when run.
	uploadedKey := e.mem.Keys()[0]
	rec = e.Do(t, http.MethodDelete, "/admin/v1/files/nodes/"+folder.ID, aliceTok, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete folder: %d %s", rec.Code, rec.Body.String())
	}
	var jobCount int
	if err := e.Pool.QueryRow(context.Background(), `select count(*) from app.jobs where kind = 'files.object.delete' and payload->>'key' = $1`, uploadedKey).Scan(&jobCount); err != nil {
		t.Fatal(err)
	}
	if jobCount != 1 {
		t.Fatalf("expected 1 delete job for %s, got %d", uploadedKey, jobCount)
	}
	for range 20 {
		worked, err := e.Deps.Jobs.RunOnce(context.Background())
		if err != nil {
			t.Fatalf("RunOnce: %v", err)
		}
		if !worked {
			break
		}
	}
	if got := len(e.mem.Keys()); got != 0 {
		t.Fatalf("expected S3 object deleted, still have %v", e.mem.Keys())
	}
}

func TestContentSecurityHeadersAndRange(t *testing.T) {
	e := openEnv(t)
	_, aliceTok := e.seedStaffMember(t, auth.RoleConsultant, "staff", "d2mn")

	// Dangerous HTML / SVG / JS files MUST be forced to application/octet-stream + attachment.
	for _, tc := range []struct {
		name string
		body string
	}{
		{"evil.html", "<html><script>alert(1)</script></html>"},
		{"evil.svg", "<svg xmlns='http://www.w3.org/2000/svg'><script>alert(1)</script></svg>"},
		{"evil.js", "alert(1)"},
		{"disguised.html", strings.Repeat(" ", 600) + "<script>alert(1)</script>"},
	} {
		rec := uploadMultipart(t, e, aliceTok, "", tc.name, []byte(tc.body))
		if rec.Code != http.StatusCreated {
			t.Fatalf("upload %s: %d %s", tc.name, rec.Code, rec.Body.String())
		}
		node := decodeJSON[files.FsNode](t, rec)
		c := e.Do(t, http.MethodGet, "/admin/v1/files/nodes/"+node.ID+"/content", aliceTok, nil)
		if c.Code != http.StatusOK {
			t.Fatalf("get %s: %d", tc.name, c.Code)
		}
		if ct := c.Header().Get("Content-Type"); ct != "application/octet-stream" {
			t.Errorf("%s Content-Type = %q, want application/octet-stream", tc.name, ct)
		}
		if cd := c.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment") {
			t.Errorf("%s Content-Disposition = %q, want attachment", tc.name, cd)
		}
		if cc := c.Header().Get("Cache-Control"); cc != "private, no-store" {
			t.Errorf("%s Cache-Control = %q, want private, no-store", tc.name, cc)
		}
		if csp := c.Header().Get("Content-Security-Policy"); csp != "default-src 'none'; sandbox" {
			t.Errorf("%s CSP = %q", tc.name, csp)
		}
	}

	// Safe PDF inline + Range request (206).
	pdfBody := []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF")
	pdf := decodeJSON[files.FsNode](t, uploadMultipart(t, e, aliceTok, "", "guide.pdf", pdfBody))
	req := httptest.NewRequest(http.MethodGet, "/admin/v1/files/nodes/"+pdf.ID+"/content", nil)
	req.Header.Set("Authorization", "Bearer "+aliceTok)
	req.Header.Set("Range", "bytes=0-7")
	rec := httptest.NewRecorder()
	e.Router.ServeHTTP(rec, req)
	if rec.Code != http.StatusPartialContent {
		t.Fatalf("range request: got %d, want 206 (%s)", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("pdf Content-Type = %q, want application/pdf", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "inline") {
		t.Fatalf("pdf Content-Disposition = %q, want inline", cd)
	}
	got, _ := io.ReadAll(rec.Body)
	if string(got) != "%PDF-1.4" {
		t.Fatalf("range body = %q, want %%PDF-1.4", string(got))
	}

	// ?download=1 forces attachment + octet-stream even for safe PDF.
	dl := e.Do(t, http.MethodGet, "/admin/v1/files/nodes/"+pdf.ID+"/content?download=1", aliceTok, nil)
	if cd := dl.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment") {
		t.Fatalf("download PDF Content-Disposition = %q, want attachment", cd)
	}
}

func TestRecipientsAndShareValidation(t *testing.T) {
	e := openEnv(t)
	aliceID, aliceTok := e.seedStaffMember(t, auth.RoleConsultant, "staff", "d2mn")
	studentID, _ := e.SeedStudent(t, "Not", "Staff")

	folder := decodeJSON[files.FsNode](t, e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, map[string]any{"name": "Shared"}))

	// Recipients endpoint works for non-admin staff and excludes students.
	rec := e.Do(t, http.MethodGet, "/admin/v1/files/recipients", aliceTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("recipients: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), studentID) {
		t.Fatalf("recipients leaked student account")
	}

	for _, bad := range []map[string]any{
		{"items": []map[string]any{{"targetKind": "team", "targetId": "nope", "access": "view"}}},
		{"items": []map[string]any{{"targetKind": "user", "targetId": studentID, "access": "view"}}},
		{"items": []map[string]any{{"targetKind": "user", "targetId": aliceID, "access": "view"}}},
		{"items": []map[string]any{{"targetKind": "all", "targetId": "everyone", "access": "view"}}},
		{"items": []map[string]any{
			{"targetKind": "all", "targetId": "*", "access": "view"},
			{"targetKind": "all", "targetId": "*", "access": "edit"},
		}},
	} {
		rec := e.Do(t, http.MethodPut, fmt.Sprintf("/admin/v1/files/nodes/%s/shares", folder.ID), aliceTok, bad)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("bad share %v: got %d, want 400 (%s)", bad, rec.Code, rec.Body.String())
		}
	}
}

func TestViewAsDepthLimitAndOversizeUpload(t *testing.T) {
	e := openEnv(t)
	_, aliceTok := e.seedStaffMember(t, auth.RoleConsultant, "staff", "d2mn")
	_, adminTok := e.seedStaffMember(t, auth.RoleAdmin, "admin", "mgmt")

	priv := decodeJSON[files.FsNode](t, e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, map[string]any{"name": "AdminViewAsPriv"}))
	viewAsVal := url.QueryEscape(`{"teams":["d2kr"],"role":"staff","label":"d2kr staff"}`)
	req := func(method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Authorization", "Bearer "+adminTok)
		r.AddCookie(&http.Cookie{Name: "eduline_view_as", Value: viewAsVal})
		rr := httptest.NewRecorder()
		e.Router.ServeHTTP(rr, r)
		return rr
	}
	if rr := req(http.MethodGet, "/admin/v1/files?scope=all"); rr.Code != http.StatusForbidden {
		t.Fatalf("view-as scope=all: got %d, want 403", rr.Code)
	}
	if rr := req(http.MethodGet, "/admin/v1/files?folderId="+priv.ID); rr.Code != http.StatusNotFound {
		t.Fatalf("view-as private folder: got %d, want 404", rr.Code)
	}
	if rr := req(http.MethodGet, "/admin/v1/files/nodes/"+priv.ID+"/shares"); rr.Code != http.StatusNotFound {
		t.Fatalf("view-as private shares: got %d, want 404", rr.Code)
	}

	// Build MaxFolderDepth (20) nested folders, then verify 21st fails with 400.
	parentID := ""
	for i := 1; i <= files.MaxFolderDepth; i++ {
		body := map[string]any{"name": fmt.Sprintf("D%d", i)}
		if parentID != "" {
			body["parentId"] = parentID
		}
		rr := e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, body)
		if rr.Code != http.StatusCreated {
			t.Fatalf("depth %d create failed: %d %s", i, rr.Code, rr.Body.String())
		}
		parentID = decodeJSON[files.FsNode](t, rr).ID
	}
	if rr := e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, map[string]any{"name": "TooDeep", "parentId": parentID}); rr.Code != http.StatusBadRequest {
		t.Fatalf("depth %d create: got %d, want 400", files.MaxFolderDepth+1, rr.Code)
	}

	// Upload exceeding 50 MiB returns 413.
	big := make([]byte, files.MaxFileBytes+1)
	if rr := uploadMultipart(t, e, aliceTok, "", "huge.bin", big); rr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize upload: got %d, want 413", rr.Code)
	}
}
