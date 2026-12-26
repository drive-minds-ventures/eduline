package crmsync_test

import (
	encjson "encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

// A consultant tries to reach a colleague's student every way the dashboard has: lists, search, the sheet, the record's
// own links, the calendar, the app chat, files and tasks. None may show the student, and none may change them.
func TestConsultantCantReachColleaguesStudent(t *testing.T) {
	s := openSaver(t, "all")
	type found struct {
		id, owner, contact int64
	}
	var f found
	if err := s.Pool.QueryRow(t.Context(), `select id, (fields->>'assignedById')::bigint, (fields->>'contactId')::bigint from app.crm_records
		where entity_type_id = 2 and (fields->>'categoryId')::int = 7 and coalesce((fields->>'assignedById')::bigint, 0) > 0 and coalesce((fields->>'contactId')::bigint, 0) > 0
		order by id limit 1`).Scan(&f.id, &f.owner, &f.contact); err != nil {
		t.Fatal(err)
	}
	// A name nobody else has, everywhere the student is written.
	mark := "Zolzaya" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	s.Exec(t, `update app.crm_records set fields = fields || jsonb_build_object('title', $2::text || ' — ҮНДСЭН АНГИ (mn)') where entity_type_id = 2 and id = $1`, f.id, mark)
	if err := s.Deps.Bitrix.Call(t.Context(), "crm.contact.update", map[string]any{"id": f.contact, "fields": map[string]any{"NAME": mark}}, nil); err != nil {
		t.Fatal(err)
	}
	s.Exec(t, `update app.crm_records set fields = fields || jsonb_build_object('NAME', $2::text) where entity_type_id = 3 and id = $1`, f.contact, mark)
	student, _ := s.SeedStudent(t, mark, "Test")
	s.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id = $1`, f.contact)
	s.Exec(t, `update app.students set group_id = 'higher', bitrix_contact_id = $2 where account_id = $1`, student, f.contact)

	person := func(role string, user int64) (string, string) {
		id, _ := s.SeedStaff(t, auth.RoleConsultant)
		s.Exec(t, `update app.staff_members set dashboard_role = $2, teams = '{d2mn}', bitrix_user_id = $3 where account_id = $1`, id, role, user)
		return id, s.Token(t, id)
	}
	s.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id = $1`, f.owner)
	_, owner := person("staff", f.owner)
	otherID, other := person("staff", f.owner+50000)
	_, boss := person("manager", f.owner+50001)

	// The owner's to-do about the student, on the team's board, and a team date for them.
	w := s.Do(t, "POST", "/admin/v1/tasks", owner, map[string]any{"title": "Call " + mark, "team": "d2mn", "entityTypeId": 2, "itemId": f.id})
	if w.Code/100 != 2 {
		t.Fatalf("task: %d %s", w.Code, w.Body)
	}
	var task struct {
		ID string `json:"id"`
	}
	_ = encjson.Unmarshal(w.Body.Bytes(), &task)

	rec := fmt.Sprintf("2/%d", f.id)
	lists := []string{
		"/crm/records?team=d2mn&active=0", "/crm/records?entityTypeId=2&categoryId=7&active=0", fmt.Sprintf("/crm/records?team=d2mn&active=0&assignedTo=%d", f.owner),
		"/crm/records?team=d2mn&active=0&q=" + mark, "/crm/search?q=" + mark, "/search?q=" + mark, "/search?limit=50&q=" + mark, "/crm/mywork", "/crm/uni-lists", "/crm/uni-lists/missing",
		"/crm/handovers", "/crm/activity", "/crm/todos", "/crm/unsent", "/crm/log", "/crm/feedback",
		"/calendar/events?from=2020-01-01&to=2030-01-01", "/chat/conversations", "/crm/app/status", "/crm/app/access",
		"/tasks?view=team&team=d2mn", "/tasks?view=mine", "/tasks?view=given", "/tasks?view=student&record=" + url.QueryEscape(fmt.Sprintf("2:%d", f.id)), "/tasks/news",
		"/files", "/files/index", "/files/index?q=" + mark, "/files/students?q=" + mark, "/files/index/filters", "/students?q=" + mark, "/finance/contracts", "/finance/qpay", "/finance/payments",
	}
	for _, path := range lists {
		w := s.Do(t, "GET", "/admin/v1"+path, other, nil)
		if w.Code >= 500 {
			t.Errorf("%s: %d %s", path, w.Code, w.Body)
		}
		if strings.Contains(w.Body.String(), mark) {
			t.Errorf("%s shows a colleague's student", path)
		}
	}
	for _, path := range []string{"/crm/record/" + rec, "/crm/record/" + rec + "/documents", "/crm/record/" + rec + "/form", "/crm/record/" + rec + "/language-school",
		"/crm/record/" + rec + "/school-choices", "/crm/record/" + rec + "/checklists", "/crm/record/" + rec + "/contract-info", "/crm/record/" + rec + "/advisor-forms",
		"/crm/record/" + rec + "/made-documents", "/crm/app/record/" + rec, "/crm/app/record/" + rec + "/messages", "/crm/flow/extras/" + rec, "/crm/flow/requirements/" + rec,
		fmt.Sprintf("/crm/log?entityTypeId=2&itemId=%d", f.id), fmt.Sprintf("/crm/handovers/deal/%d", f.id), "/tasks/" + task.ID,
		"/students/" + student, "/students/" + student + "/contract", "/students/" + student + "/guardians", "/chat/student?studentId=" + student} {
		w := s.Do(t, "GET", "/admin/v1"+path, other, nil)
		if w.Code < 400 || w.Code >= 500 || strings.Contains(w.Body.String(), mark) {
			t.Errorf("GET %s: %d %.200s", path, w.Code, w.Body)
		}
	}
	for path, body := range map[string]map[string]any{
		"PATCH /crm/record/" + rec:                  {"fields": map[string]any{"COMMENTS": "x"}},
		"PATCH /crm/record/" + rec + "/contact":     {"fields": map[string]any{"NAME": "x"}},
		"POST /crm/record/" + rec + "/stage":        {"stageId": "C7:LOSE"},
		"POST /crm/record/" + rec + "/note":         {"text": "x"},
		"POST /crm/record/" + rec + "/pull":         {},
		"POST /crm/app/record/" + rec + "/messages": {"body": "x"},
		"POST /tasks":                                          {"title": "x", "entityTypeId": 2, "itemId": f.id, "assigneeId": otherID},
		"PATCH /tasks/" + task.ID:                              {"title": "x"},
		"PUT /students/" + student + "/contract":               {},
		fmt.Sprintf("POST /crm/flow/deal/%d/later", f.id):      {"on": "2027-01-01"},
		fmt.Sprintf("POST /crm/flow/deal/%d/cancel", f.id):     {"reason": "x"},
		fmt.Sprintf("PUT /crm/flow/extras/%s/admissions", rec): {"value": map[string]any{}},
	} {
		method, p, _ := strings.Cut(path, " ")
		if w := s.Do(t, method, "/admin/v1"+p, other, body); w.Code < 400 || w.Code >= 500 {
			t.Errorf("%s: %d %.200s", path, w.Code, w.Body)
		}
	}
	// The same requests do show the student to whom they belong, and to the manager.
	for who, tok := range map[string]string{"consultant": owner, "manager": boss} {
		for _, path := range []string{"/crm/record/" + rec, "/crm/search?q=" + mark, "/search?q=" + mark, "/tasks?view=team&team=d2mn", "/tasks/" + task.ID} {
			if w := s.Do(t, "GET", "/admin/v1"+path, tok, nil); w.Code != 200 || !strings.Contains(w.Body.String(), mark) {
				t.Errorf("their %s, %s: %d", who, path, w.Code)
			}
		}
	}
}
