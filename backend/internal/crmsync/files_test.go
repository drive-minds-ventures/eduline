package crmsync_test

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
)

// A file uploaded on the dashboard where the record saves first: the card shows it at once, waiting, and Bitrix24
// gets the file itself (not our reference to it) once it is back.
func TestUploadedFileSavedFirst(t *testing.T) {
	s := openSaver(t, "all")
	id := get[int64](t, s.env, `select min(id) from app.crm_records where entity_type_id = 1042 and fields->>'categoryId' = '19'`)
	s.Exec(t, `delete from app.crm_files where entity_type_id = 1042 and item_id = $1`, id) // the test database is shared
	path := fmt.Sprintf("/admin/v1/crm/record/1042/%d", id)

	s.bx.set("down")
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "invoice.pdf")
	_, _ = fw.Write([]byte("%PDF-1.4 saved first"))
	_ = mw.Close()
	req := httptest.NewRequest("POST", path+"/file/UF_CRM_9_1787827666520", &buf)
	req.Header.Set("Authorization", "Bearer "+s.tok)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	s.Router.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"pending":true`) {
		t.Fatalf("upload with Bitrix24 down: %d %s", w.Code, w.Body)
	}
	card := s.Do(t, "GET", path, s.tok, nil)
	if !strings.Contains(card.Body.String(), `"name":"invoice.pdf"`) || strings.Contains(card.Body.String(), "appFile") {
		t.Fatalf("card: %s", card.Body)
	}

	s.bx.set("")
	s.due(t)
	s.work(t)
	var got struct {
		Item map[string]any `json:"item"`
	}
	if err := s.Deps.Bitrix.Call(context.Background(), "crm.item.get", map[string]any{"entityTypeId": 1042, "id": id, "useOriginalUfNames": "Y"}, &got); err != nil {
		t.Fatal(err)
	}
	f, _ := got.Item["UF_CRM_9_1787827666520"].(map[string]any)
	if f == nil || f["urlMachine"] == nil || s.waiting(t) != 0 {
		t.Fatalf("in Bitrix24: %v, %d waiting", got.Item["UF_CRM_9_1787827666520"], s.waiting(t))
	}
	if n := get[int](t, s.env, `select count(*) from app.crm_files where item_id = $1 and sent_at is not null and bitrix_file_id is not null`, id); n != 1 {
		t.Fatalf("%d files marked sent", n)
	}
}
