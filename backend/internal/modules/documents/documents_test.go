package documents_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// fakeBitrix answers the one batch the module sends: the student's smart-process items, by contact 7001.
// An open 1046:31 visa item (passport ticked), an open 1050:27 school, and a failed 1050:27 school. 1042
// answers with the error the live portal gave for a deal filter: one bad list must not empty the box.
func fakeBitrix(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/1/secret/batch.json" {
			http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
			return
		}
		var in struct {
			Cmd map[string]string `json:"cmd"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		for et, cmd := range in.Cmd {
			q, _ := url.QueryUnescape(cmd)
			if !strings.Contains(q, "filter[contactId]=7001") || strings.Contains(q, "parentId2") {
				t.Errorf("%s: want the items by the student's contact, got %s", et, q)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{
			"result_error": map[string]any{
				"1042": map[string]any{"error": "INVALID_ARG_VALUE", "error_description": "Invalid filter: field 'PARENT_ID_2' is not allowed in filter"},
			},
			"result": map[string]any{
				"1046": map[string]any{"items": []any{
					map[string]any{"id": 81, "title": "test documents", "stageId": "DT1046_31:NEW", "categoryId": 31, "UF_CRM_11_1785670256": "Y"},
				}},
				"1050": map[string]any{"items": []any{
					map[string]any{"id": 90, "title": "Сөүлийн их сургууль", "stageId": "DT1050_27:NEW", "categoryId": 27},
					map[string]any{"id": 91, "title": "Хаагдсан сургууль", "stageId": "DT1050_27:FAIL", "categoryId": 27},
				}},
			},
		}})
	}))
	t.Cleanup(srv.Close)
	return srv
}

type listResp struct {
	Linked      bool `json:"linked"`
	Outstanding int  `json:"outstanding"`
	Groups      []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Items []struct {
			ID       string `json:"id"`
			Label    string `json:"label"`
			Received bool   `json:"received"`
			Files    []struct {
				ID string `json:"id"`
			} `json:"files"`
		} `json:"items"`
	} `json:"groups"`
}

func TestDocumentBox(t *testing.T) {
	fb := fakeBitrix(t)
	e := testutil.Open(t, func(c *config.Config) { c.BitrixWebhookURL = fb.URL + "/rest/1/secret/" })

	student, _ := e.SeedStudent(t, "test", "documents")
	// The test database outlives a run: free the contact id an earlier run linked.
	e.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where bitrix_contact_id = 7001`)
	e.Exec(t, `update app.students set bitrix_contact_id = 7001, bitrix_deal_id = 500 where account_id = $1`, student)
	tok := e.Token(t, student)

	get := func() listResp {
		t.Helper()
		res := e.Do(t, "GET", "/v1/documents", tok, nil)
		if res.Code != http.StatusOK {
			t.Fatalf("list: %d %s", res.Code, res.Body)
		}
		var out listResp
		_ = json.Unmarshal(res.Body.Bytes(), &out)
		return out
	}

	out := get()
	if !out.Linked || len(out.Groups) != 2 {
		t.Fatalf("want 2 open groups (the failed school hidden), got %+v", out)
	}
	visa, school := out.Groups[0], out.Groups[1]
	if visa.Title != "Визийн бичиг баримт" || len(visa.Items) != 10 {
		t.Fatalf("visa group: %q, %d lines", visa.Title, len(visa.Items))
	}
	if school.Title != "Сөүлийн их сургууль" || len(school.Items) == 0 {
		t.Fatalf("school group: %+v", school)
	}
	passport := "1046:81:UF_CRM_11_1785670256"
	ticked := 0
	for _, l := range visa.Items {
		if l.Received {
			ticked++
			if l.ID != passport {
				t.Errorf("unexpected ticked line %s", l.ID)
			}
		}
	}
	if ticked != 1 {
		t.Fatalf("want the passport ticked, got %d ticked", ticked)
	}
	total := len(visa.Items) + len(school.Items)
	if out.Outstanding != total-1 {
		t.Fatalf("outstanding = %d, want %d", out.Outstanding, total-1)
	}

	// Uploads: only lines on the student's own list, only PDFs/images. Storage is off in tests, so a
	// valid request gets as far as presigning and answers 503.
	photo := "1046:81:UF_CRM_11_1785670265"
	cases := []struct {
		name string
		body map[string]any
		want int
	}{
		{"not on the list", map[string]any{"requirement": "1046:999:UF_CRM_11_1785670265", "filename": "a.pdf"}, http.StatusUnprocessableEntity},
		{"wrong type", map[string]any{"requirement": photo, "filename": "a.exe"}, http.StatusBadRequest},
		{"too large", map[string]any{"requirement": photo, "filename": "a.pdf", "sizeBytes": 11 << 20}, http.StatusRequestEntityTooLarge},
		{"ok, storage off", map[string]any{"requirement": photo, "filename": "photo.jpg", "sizeBytes": 1000}, http.StatusServiceUnavailable},
	}
	for _, c := range cases {
		if res := e.Do(t, "POST", "/v1/documents/uploads", tok, c.body); res.Code != c.want {
			t.Errorf("%s: got %d %s, want %d", c.name, res.Code, res.Body, c.want)
		}
	}

	// A finished upload shows under its line and that line stops counting as outstanding.
	var fileID string
	if err := e.Pool.QueryRow(t.Context(), `insert into app.student_documents (student_id, requirement, label, object_key, filename, status, size_bytes, uploaded_at)
		values ($1, $2, 'Цээж зураг', $3, 'photo.jpg', 'uploaded', 1000, now()) returning id`, student, photo, "students/"+student+"/1.jpg").Scan(&fileID); err != nil {
		t.Fatal(err)
	}
	out = get()
	if out.Outstanding != total-2 {
		t.Fatalf("after upload outstanding = %d, want %d", out.Outstanding, total-2)
	}

	// Another student can't see, open or delete it.
	other, _ := e.SeedStudent(t, "test", "other")
	otok := e.Token(t, other)
	if res := e.Do(t, "GET", "/v1/documents/"+fileID+"/file", otok, nil); res.Code != http.StatusNotFound {
		t.Errorf("other student opening the file: %d", res.Code)
	}
	if res := e.Do(t, "DELETE", "/v1/documents/"+fileID, otok, nil); res.Code != http.StatusNotFound {
		t.Errorf("other student deleting the file: %d", res.Code)
	}
	if res := e.Do(t, "DELETE", "/v1/documents/not-a-uuid", tok, nil); res.Code != http.StatusNotFound {
		t.Errorf("bad id: %d", res.Code)
	}
	if res := e.Do(t, "DELETE", "/v1/documents/"+fileID, tok, nil); res.Code != http.StatusNoContent {
		t.Errorf("own delete: %d %s", res.Code, res.Body)
	}
	if out = get(); out.Outstanding != total-1 {
		t.Fatalf("after delete outstanding = %d, want %d", out.Outstanding, total-1)
	}

	// Academy, not linked: no documents step, an empty box (not an error).
	var notLinked listResp
	res := e.Do(t, "GET", "/v1/documents", otok, nil)
	_ = json.Unmarshal(res.Body.Bytes(), &notLinked)
	if res.Code != http.StatusOK || notLinked.Linked || len(notLinked.Groups) != 0 {
		t.Fatalf("academy unlinked: %d %s", res.Code, res.Body)
	}

	// Higher-ed from Mongolia, no Bitrix24 checklist yet, still on step 2: nothing to bring yet, and an app line
	// can't be uploaded to.
	e.Exec(t, `update app.students set group_id = 'higher', apply_from = 'mn' where account_id = $1`, other)
	var early listResp
	res = e.Do(t, "GET", "/v1/documents", otok, nil)
	_ = json.Unmarshal(res.Body.Bytes(), &early)
	if res.Code != http.StatusOK || len(early.Groups) != 0 || early.Outstanding != 0 {
		t.Fatalf("before step 3: %s", res.Body)
	}
	if res := e.Do(t, "POST", "/v1/documents/uploads", otok, map[string]any{"requirement": "app:passport", "filename": "p.pdf"}); res.Code != http.StatusUnprocessableEntity {
		t.Errorf("app line before step 3: %d %s", res.Code, res.Body)
	}

	// Step 3 (the form opened): the app's own step 3/4 list.
	if res := e.Do(t, "PUT", "/v1/me/form", otok, map[string]any{"answers": map[string]any{}, "sections": []any{}, "done": []int{}}); res.Code != http.StatusOK {
		t.Fatalf("start the form: %d %s", res.Code, res.Body)
	}
	early = listResp{}
	res = e.Do(t, "GET", "/v1/documents", otok, nil)
	_ = json.Unmarshal(res.Body.Bytes(), &early)
	if len(early.Groups) != 1 || early.Groups[0].ID != "app" || len(early.Groups[0].Items) != 5 || early.Outstanding != 5 {
		t.Fatalf("app list: %s", res.Body)
	}
	if res := e.Do(t, "POST", "/v1/documents/uploads", otok, map[string]any{"requirement": "app:passport", "filename": "p.pdf"}); res.Code != http.StatusServiceUnavailable {
		t.Errorf("app line upload (storage off): %d %s", res.Code, res.Body)
	}

	// Once Bitrix24 has a checklist it takes over; app lines with files stay under "Өмнө илгээсэн".
	e.Exec(t, `update app.students set group_id = 'higher' where account_id = $1`, student)
	e.Exec(t, `insert into app.student_documents (student_id, requirement, label, object_key, filename, status, uploaded_at)
		values ($1, 'app:passport', 'Гадаад паспорт', $2, 'p.pdf', 'uploaded', now())`, student, "students/"+student+"/2.pdf")
	out = get()
	if len(out.Groups) != 3 || out.Groups[2].Title != "Өмнө илгээсэн" || len(out.Groups[2].Items) != 1 {
		t.Fatalf("after Bitrix takes over: %+v", out.Groups)
	}
	if res := e.Do(t, "POST", "/v1/documents/uploads", tok, map[string]any{"requirement": "app:diploma", "filename": "d.pdf"}); res.Code != http.StatusUnprocessableEntity {
		t.Errorf("app line after Bitrix took over: %d", res.Code)
	}

	// Staff use the dashboard, not the box.
	staffID, _ := e.SeedStaff(t, auth.RoleAdmin)
	if res := e.Do(t, "GET", "/v1/documents", e.Token(t, staffID), nil); res.Code != http.StatusForbidden {
		t.Errorf("staff: %d", res.Code)
	}
}
