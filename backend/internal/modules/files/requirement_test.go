package files_test

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/files"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

// A consultant's file for a checklist line of the student card's Materials pop-up: tagged with the student and the
// line, given a free name when the same name is sent again, viewable by the uploader's team (not by other teams), and
// found by the card through contactId + requirement.
func TestFileForChecklistLine(t *testing.T) {
	e := openEnv(t)
	base := int64(9000000 + rand.IntN(1000000))
	aliceID, aliceTok := e.seedStaffMember(t, auth.RoleConsultant, "staff", "d2kr")
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, aliceID, base+1)
	_, bobTok := e.seedStaffMember(t, auth.RoleConsultant, "staff", "d2kr")
	_, ktTok := e.seedStaffMember(t, auth.RoleConsultant, "staff", "kt")
	_, d4Tok := e.seedStaffMember(t, auth.RoleConsultant, "staff", "d4mn")
	cID, spaID := base+101, base+301
	e.Exec(t, `insert into app.crm_application_facets (entity_type_id, record_id, contact_id, category_id, stage_id, assigned_by_id, title, school_keys, school_names)
		values (1050, $1, $2, 27, 'DT1050_27:NEW', $3, 'Alice SPA', array['hanyang'], array['Hanyang University'])`, spaID, cID, base+1)
	line := fmt.Sprintf("1050:%d:UF_CRM_13_1786433616", spaID)

	send := func(tok, requirement string, contact int64) *httptest.ResponseRecorder {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		if contact > 0 {
			_ = mw.WriteField("bitrixContactId", fmt.Sprint(contact))
		}
		_ = mw.WriteField("requirement", requirement)
		fw, _ := mw.CreateFormFile("file", "passport.pdf")
		_, _ = fw.Write([]byte("%PDF-1.4\npassport"))
		_ = mw.Close()
		req := httptest.NewRequest(http.MethodPost, "/admin/v1/files/upload", &buf)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		e.Router.ServeHTTP(rec, req)
		return rec
	}
	if c := send(aliceTok, "not a line", cID).Code; c != http.StatusBadRequest {
		t.Fatalf("bad requirement: %d", c)
	}
	if c := send(aliceTok, line, 0).Code; c != http.StatusBadRequest {
		t.Fatalf("requirement without the student: %d", c)
	}
	first := decodeJSON[files.FsNode](t, send(aliceTok, line, cID))
	second := decodeJSON[files.FsNode](t, send(aliceTok, line, cID))
	if first.Name != "passport.pdf" || second.Name != "passport (2).pdf" {
		t.Fatalf("names: %q %q", first.Name, second.Name)
	}

	list := func(tok string) []files.FsIndexedItem {
		t.Helper()
		rec := e.Do(t, http.MethodGet, fmt.Sprintf("/admin/v1/files/index?contactId=%d&requirement=1050:%d:", cID, spaID), tok, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("index: %d %s", rec.Code, rec.Body.String())
		}
		return decodeJSON[struct {
			Items []files.FsIndexedItem `json:"items"`
		}](t, rec).Items
	}
	got := list(bobTok)
	if len(got) != 2 || got[0].Source != "staff_file" || got[0].Requirement == nil || *got[0].Requirement != line {
		t.Fatalf("team mate's list: %+v", got)
	}
	if c := e.Do(t, http.MethodGet, "/admin/v1/files/nodes/"+first.ID+"/content", bobTok, nil).Code; c != http.StatusOK {
		t.Fatalf("team mate opens the file: %d", c)
	}
	if other := list(d4Tok); len(other) != 0 {
		t.Fatalf("another team sees the file: %+v", other)
	}
	// KT's own people have no student files at all (crm/outsider.go), and can't open one by its address
	for _, p := range []string{"/admin/v1/files/index", "/admin/v1/files/nodes/" + first.ID + "/content"} {
		if c := e.Do(t, http.MethodGet, p, ktTok, nil).Code; c != http.StatusForbidden && c != http.StatusNotFound {
			t.Fatalf("KT opens %s: %d", p, c)
		}
	}
}
