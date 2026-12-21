package crm_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func (e env) upload(t *testing.T, tok, path, name string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(content)
	_ = mw.Close()
	req := httptest.NewRequest("POST", path, &buf)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	e.Router.ServeHTTP(rec, req)
	return rec
}

type fileView struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Pending bool   `json:"pending"`
}

// Staff upload a record's file (the tuition invoice) on the dashboard: it is kept here, Bitrix24 gets it, the card
// shows it by name without Bitrix24's links, it opens through the API, and the robot's e-mail attaches it from here.
func TestUploadFileToRecord(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMEmails = "all" })}
	e.Deps.Storage = storage.NewMemory()
	box := &mailBox{}
	e.Deps.Mail = box
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	pdf := []byte("%PDF-1.4 our invoice")
	id := e.itemForEmail(t, 1042, 19, "upload.mail@example.com", map[string]any{"UF_CRM_9_1788073911": "1725"})
	base := fmt.Sprintf("/admin/v1/crm/record/1042/%d", id)
	e.Exec(t, `delete from app.crm_files where entity_type_id = 1042 and item_id = $1`, id) // the test database is shared

	res := e.upload(t, admin, base+"/file/UF_CRM_9_1787827666520", "Нэхэмжлэл 2027.pdf", pdf)
	up := decode[struct {
		File fileView `json:"file"`
	}](t, res, 200)
	if up.File.Name != "Нэхэмжлэл 2027.pdf" || !strings.HasPrefix(up.File.ID, "app:") || up.File.Pending {
		t.Fatalf("upload: %+v", up.File)
	}

	// Bitrix24 has the file.
	var got struct {
		Item map[string]any `json:"item"`
	}
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.get", map[string]any{"entityTypeId": 1042, "id": id, "useOriginalUfNames": "Y"}, &got); err != nil {
		t.Fatal(err)
	}
	if f, _ := got.Item["UF_CRM_9_1787827666520"].(map[string]any); f == nil || f["urlMachine"] == nil {
		t.Fatalf("Bitrix24's field: %v", got.Item["UF_CRM_9_1787827666520"])
	}

	// The card: our name, no link to the portal.
	card := e.do(t, "GET", base, admin, nil)
	if strings.Contains(card.Body.String(), "urlMachine") || strings.Contains(card.Body.String(), "demo.item.file") {
		t.Fatalf("the card shows Bitrix24's file links")
	}
	rec := decode[struct {
		Values map[string]any `json:"values"`
	}](t, card, 200)
	files, _ := rec.Values["UF_CRM_9_1787827666520"].([]any)
	if len(files) != 1 || files[0].(map[string]any)["id"] != up.File.ID || files[0].(map[string]any)["name"] != "Нэхэмжлэл 2027.pdf" {
		t.Fatalf("card files: %v", rec.Values["UF_CRM_9_1787827666520"])
	}

	// Opening it.
	open := e.do(t, "GET", base+"/file/UF_CRM_9_1787827666520/"+up.File.ID, admin, nil)
	if open.Code != 200 || open.Body.String() != string(pdf) || !strings.Contains(open.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("open: %d %q", open.Code, open.Header().Get("Content-Disposition"))
	}
	if e.do(t, "GET", base+"/file/UF_CRM_9_1787827666520/app:00000000-0000-0000-0000-000000000000", admin, nil).Code != 404 {
		t.Fatal("an unknown file opened")
	}

	// Not a file field, a script.
	if c := e.upload(t, admin, base+"/file/UF_CRM_9_1788073911", "x.pdf", pdf).Code; c != 400 {
		t.Fatalf("upload to a list field: %d", c)
	}
	if c := e.upload(t, admin, base+"/file/UF_CRM_9_1787827666520", "x.html", []byte("<html><script>alert(1)</script>")).Code; c != 415 {
		t.Fatalf("html upload: %d", c)
	}

	// The robot's e-mail attaches our file.
	e.Exec(t, `delete from app.jobs where kind = 'crm.email'`)
	decode[map[string]any](t, e.do(t, "POST", base+"/stage", admin, map[string]any{"stageId": "DT1042_19:UC_SA20MK"}), 200)
	e.runJobs(t)
	mails := box.to("upload.mail@example.com")
	if len(mails) != 1 || len(mails[0].Attachments) != 1 || mails[0].Attachments[0].Filename != "Нэхэмжлэл 2027.pdf" || string(mails[0].Attachments[0].Content) != string(pdf) {
		t.Fatalf("e-mail: %+v", mails)
	}
}

// A multiple file field (the flight ticket) keeps its files when another is uploaded.
func TestUploadKeepsOtherFiles(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo())}
	e.Deps.Storage = storage.NewMemory()
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	id := e.itemForEmail(t, 1042, 41, "ticket.mail@example.com", map[string]any{})
	path := fmt.Sprintf("/admin/v1/crm/record/1042/%d/file/UF_CRM_9_1788082864", id)
	e.Exec(t, `delete from app.crm_files where entity_type_id = 1042 and item_id = $1`, id) // the test database is shared
	decode[map[string]any](t, e.upload(t, admin, path, "ticket-1.pdf", []byte("%PDF-1.4 one")), 200)
	decode[map[string]any](t, e.upload(t, admin, path, "ticket-2.pdf", []byte("%PDF-1.4 two")), 200)
	rec := decode[struct {
		Values map[string]any `json:"values"`
	}](t, e.do(t, "GET", fmt.Sprintf("/admin/v1/crm/record/1042/%d", id), admin, nil), 200)
	files, _ := rec.Values["UF_CRM_9_1788082864"].([]any)
	if len(files) != 2 || files[0].(map[string]any)["name"] != "ticket-1.pdf" || files[1].(map[string]any)["name"] != "ticket-2.pdf" {
		t.Fatalf("tickets: %v", rec.Values["UF_CRM_9_1788082864"])
	}
}

// A file Bitrix24 already had (staff added it there) is read from Bitrix24 the first time it is opened, then kept
// here: the next open doesn't ask Bitrix24.
func TestBitrixFileKeptOnFirstOpen(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo())}
	e.Deps.Storage = storage.NewMemory()
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	id := e.itemForEmail(t, 1042, 19, "kept.file@example.com", nil)
	base := fmt.Sprintf("/admin/v1/crm/record/1042/%d", id)
	e.Exec(t, `delete from app.crm_files where entity_type_id = 1042 and item_id = $1`, id)
	pdf := []byte("%PDF-1.4 from Bitrix24")
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.update", map[string]any{"entityTypeId": 1042, "id": id, "useOriginalUfNames": "Y",
		"fields": map[string]any{"UF_CRM_9_1787827666520": []any{"invoice.pdf", base64.StdEncoding.EncodeToString(pdf)}}}, nil); err != nil {
		t.Fatal(err)
	}
	rec := decode[struct {
		Values map[string]any `json:"values"`
	}](t, e.do(t, "GET", base, admin, nil), 200)
	files, _ := rec.Values["UF_CRM_9_1787827666520"].([]any)
	if len(files) != 1 || !strings.HasPrefix(fmt.Sprint(files[0].(map[string]any)["id"]), "bx:") {
		t.Fatalf("card files: %v", rec.Values["UF_CRM_9_1787827666520"])
	}
	bx := fmt.Sprint(files[0].(map[string]any)["id"])
	if open := e.do(t, "GET", base+"/file/UF_CRM_9_1787827666520/"+bx, admin, nil); open.Code != 200 || open.Body.String() != string(pdf) {
		t.Fatalf("first open: %d %s", open.Code, open.Body)
	}
	var n int
	if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.crm_files where entity_type_id = 1042 and item_id = $1
		and bitrix_file_id is not null and sent_at is not null`, id).Scan(&n); err != nil || n != 1 {
		t.Fatalf("%d files kept, %v", n, err)
	}
	// Bitrix24's link no longer works (it expired, or Bitrix24 is down): the file still opens, from here.
	e.Exec(t, `update app.crm_files set filename = 'kept.pdf' where entity_type_id = 1042 and item_id = $1`, id)
	open := e.do(t, "GET", base+"/file/UF_CRM_9_1787827666520/"+bx, admin, nil)
	if open.Code != 200 || open.Body.String() != string(pdf) || !strings.Contains(open.Header().Get("Content-Disposition"), "kept.pdf") {
		t.Fatalf("second open: %d %q", open.Code, open.Header().Get("Content-Disposition"))
	}
	card := decode[struct {
		Values map[string]any `json:"values"`
	}](t, e.do(t, "GET", base, admin, nil), 200)
	if files, _ := card.Values["UF_CRM_9_1787827666520"].([]any); len(files) != 1 || !strings.HasPrefix(fmt.Sprint(files[0].(map[string]any)["id"]), "app:") {
		t.Fatalf("card after the first open: %v", card.Values["UF_CRM_9_1787827666520"])
	}
}
