package crmsync_test

import (
	encjson "encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

// The dashboard's search box (modules/search) on the made-up portal.

type searchAnswer struct {
	Students struct {
		Items []struct {
			Key, Name, Phone, Matched string
			Records                   []struct {
				EntityTypeID int   `json:"entityTypeId"`
				ID           int64 `json:"id"`
			}
			Score float64
		}
		More bool
	}
	Academy struct {
		Items []struct{ AccountID, Name string }
	}
	Accounts struct{ Items []struct{ ID, Name string } }
	Tasks    struct{ Items []struct{ ID, Title string } }
	Files    struct {
		Items []struct{ ID, Name, Source, ContentURL string }
	}
	Failed []string
}

func (s saver) look(t *testing.T, q, tok string) searchAnswer {
	t.Helper()
	out := parsed[searchAnswer](t, s.Do(t, "GET", "/admin/v1/search?limit=50&q="+url.QueryEscape(q), tok, nil), 200)
	if len(out.Failed) > 0 {
		t.Errorf("%q: failed %v", q, out.Failed)
	}
	return out
}

func (a searchAnswer) count() int {
	return len(a.Students.Items) + len(a.Academy.Items) + len(a.Accounts.Items) + len(a.Tasks.Items) + len(a.Files.Items)
}

// target is a student of D2 Mongolia with one consultant, known by things nobody else has.
type target struct {
	deal, owner, contact int64
	account              string
}

func (s saver) target(t *testing.T) target {
	t.Helper()
	var f target
	if err := s.Pool.QueryRow(t.Context(), `select d.id, (d.fields->>'assignedById')::bigint, (d.fields->>'contactId')::bigint from app.crm_records d
		where d.entity_type_id = 2 and d.fields->>'categoryId' = '7' and coalesce((d.fields->>'assignedById')::bigint, 0) > 0 and coalesce((d.fields->>'contactId')::bigint, 0) > 0
			and not exists (select 1 from app.crm_application_facets f where f.contact_id = (d.fields->>'contactId')::bigint and f.record_id <> d.id)
		order by d.id limit 1`).Scan(&f.deal, &f.owner, &f.contact); err != nil {
		t.Fatal(err)
	}
	s.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id between $1 and $1 + 60000`, f.owner)
	s.Exec(t, `update app.crm_records set synced_at = now(), fields = fields || '{"NAME": "Өнөрзаяа", "LAST_NAME": "Чулуунхүү", "SECOND_NAME": "",
		"PHONE": [{"VALUE": "+976 8877-6655"}, {"VALUE": "010-4433-2211"}], "EMAIL": [{"VALUE": "unuruu.search@example.com"}]}' where entity_type_id = 3 and id = $1`, f.contact)
	f.account, _ = s.SeedStudent(t, "Өнөрзаяа", "Чулуунхүү")
	s.Exec(t, `delete from app.student_programs where student_id in (select account_id from app.students where last_name = 'Чулуунхүү')`) // or the academy lists them too
	s.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id = $1`, f.contact)
	s.Exec(t, `update app.students set group_id = 'higher', bitrix_contact_id = $2 where account_id = $1`, f.account, f.contact)
	s.Exec(t, `delete from app.crm_own_values where deal_id = $1`, f.deal)
	s.Exec(t, `insert into app.crm_own_values (deal_id, field, value) values ($1, 'OWN_CODE', 'ZQX-7741'), ($1, 'OWN_CONTRACT_NO', '2026-ZQ/5533')`, f.deal)
	s.Exec(t, `delete from app.contract_app_documents where code = 'D2MNZQ-009917'`)
	s.Exec(t, `insert into app.contract_app_documents (deal_id, template_id, title, pdf_key, pdf_sha256, token, code) values ($1, '25', 'x', 'x', 'x', $2, 'D2MNZQ-009917')`, f.deal, uuid.NewString())
	t.Cleanup(func() {
		s.Exec(t, `delete from app.contract_app_documents where code = 'D2MNZQ-009917'`)
		s.Exec(t, `delete from app.crm_own_values where deal_id = $1`, f.deal)
	})
	return f
}

func (a searchAnswer) has(deal int64) bool {
	for _, x := range a.Students.Items {
		for _, r := range x.Records {
			if r.EntityTypeID == 2 && r.ID == deal {
				return true
			}
		}
	}
	return false
}

// Every way to name a student finds them for their consultant and manager, and for no other consultant.
func TestSearchFindsAStudentOnlyForWhoMayOpenThem(t *testing.T) {
	s := openSaver(t, "all")
	f := s.target(t)
	var email string
	if err := s.Pool.QueryRow(t.Context(), `select email from app.accounts where id = $1`, f.account).Scan(&email); err != nil {
		t.Fatal(err)
	}
	owner, other := s.person(t, "staff", f.owner, "d2mn"), s.person(t, "staff", f.owner+50000, "d2mn")
	boss, admin := s.person(t, "manager", f.owner+50001, "d2mn"), s.person(t, "admin", f.owner+50002, "mgmt")
	outside := map[string]string{"another consultant": other, "a D4 consultant": s.person(t, "staff", f.owner+50003, "d4mn"),
		"a teacher": s.person(t, "staff", f.owner+50004, "surgalt"), "KT's agent": s.person(t, "staff", f.owner+50005, "kt"), "KT's manager": s.person(t, "manager", f.owner+50006, "kt")}
	noTeam, _ := s.SeedStaff(t, auth.RoleConsultant)
	outside["someone without a team"] = s.Token(t, noTeam)

	queries := map[string]string{
		"name": "Өнөрзаяа", "both names": "Чулуунхүү Өнөрзаяа", "the other way": "өнөрзаяа чулуунхүү", "the beginning": "Чулуунх", "in Latin": "Chuluunkhuu", "as people write Ө": "unurzaya",
		"a letter wrong": "Чулуунхуө", "letters swapped": "Chuluunkuhu", "the wrong keyboard": "xeleeyh" /* the keys of Чулуунх */, "phone": "88776655", "with a code": "+976 8877 6655", "the last four": "6655",
		"second phone": "+82 10 4433 2211", "name and phone": "Өнөрзаяа 6655", "e-mail": "unuruu.search@example.com", "half an e-mail": "unuruu.sea", "the app's e-mail": email,
		"contract": "D2MNZQ-009917", "part of the contract": "zq-0099", "the table's contract number": "2026-zq/5533", "code": "ZQX-7741", "code, small": "zqx-77",
	}
	for how, q := range queries {
		for who, tok := range map[string]string{"their consultant": owner, "the manager": boss, "an admin": admin} {
			if !s.look(t, q, tok).has(f.deal) {
				t.Errorf("%s (%q): %s doesn't find the student", how, q, who)
			}
		}
		for who, tok := range outside {
			w := s.Do(t, "GET", "/admin/v1/search?limit=50&q="+url.QueryEscape(q), tok, nil)
			body := w.Body.String()
			for _, x := range []string{"Өнөрзаяа", "8877", "4433", "unuruu", "009917", "7741", "5533", email, f.account} {
				if strings.Contains(body, x) {
					t.Errorf("%s (%q): %s sees %q: %s", how, q, who, x, body)
				}
			}
		}
	}

	// The student moves to the other consultant: at once theirs, and no longer the first one's.
	s.look(t, "Өнөрзаяа", owner) // the names are in memory now
	s.Exec(t, `update app.crm_records set fields = fields || jsonb_build_object('assignedById', $2::bigint) where entity_type_id = 2 and id = $1`, f.deal, f.owner+50000)
	if s.look(t, "Өнөрзаяа", owner).has(f.deal) || !s.look(t, "Өнөрзаяа", other).has(f.deal) {
		t.Error("the search goes by who had the student before")
	}
}

// A hidden field that answers a search gives itself away. None is searched, for anyone.
func TestSearchNeverLooksInSensitiveFields(t *testing.T) {
	s := openSaver(t, "all")
	f := s.target(t)
	portal := crm.Snapshot()
	secret := map[string]string{} // code → a value nothing else has
	put := func(et int, id int64, least int) {
		all := crm.HiddenFor(portal, crm.Persona{Role: crm.RoleStaff, Teams: []string{"cc"}, Sensitive: []string{}}, et)
		if len(all) < least {
			t.Fatalf("type %d: only %d hidden fields", et, len(all))
		}
		vals := map[string]any{}
		for code := range all {
			v := fmt.Sprintf("SECRET%08d", len(secret)+31415900)
			secret[fmt.Sprintf("%d %s", et, code)] = v
			vals[code] = v
		}
		s.Exec(t, `update app.crm_records set synced_at = now(), fields = fields || $3 where entity_type_id = $1 and id = $2`, et, id, vals)
	}
	put(2, f.deal, 4)
	put(3, f.contact, 1)
	owner, admin := s.person(t, "staff", f.owner, "d2mn"), s.person(t, "admin", f.owner+50002, "mgmt")
	for code, v := range secret {
		for _, q := range []string{v, v[6:]} {
			for _, tok := range []string{owner, admin} {
				if out := s.look(t, q, tok); out.has(f.deal) {
					t.Fatalf("%s answers a search for its value", code)
				}
			}
		}
	}
	if body := s.Do(t, "GET", "/admin/v1/search?q=unurzaya", admin, nil).Body.String(); strings.Contains(body, "SECRET") {
		t.Errorf("a sensitive value is in the answer: %s", body)
	}
}

// Whoever asks, and whatever for, everything in the answer opens for them.
func TestSearchGivesNothingThatDoesNotOpen(t *testing.T) {
	s := openSaver(t, "all")
	users := []int64{}
	rows, err := s.Pool.Query(t.Context(), `select (fields->>'assignedById')::bigint from app.crm_records where entity_type_id = 2 and fields->>'categoryId' = '7'
		and coalesce((fields->>'assignedById')::bigint, 0) > 0 group by 1 order by count(*) desc limit 2`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		users = append(users, id)
	}
	rows.Close()
	s.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id = any($1)`, users)
	found := map[string]int{}
	for i, team := range []string{"cc", "d2mn", "d2kr", "d4mn", "surgalt", "acc_mn", "acc_kr", "docs", "fr", "deposit", "mgmt", "kt"} {
		for _, role := range []string{"staff", "manager", "accountant"} {
			user := users[i%len(users)]
			id, _ := s.SeedStaff(t, auth.RoleConsultant)
			s.Exec(t, `update app.staff_members set dashboard_role = $2, teams = $3 where account_id = $1`, id, role, []string{team})
			s.Exec(t, `update app.staff_members set bitrix_user_id = case when account_id = $1 then $2::bigint end where account_id = $1 or bitrix_user_id = $2`, id, user)
			tok := s.Token(t, id)
			for _, q := range []string{"ба", "Билгүүн", "en", "99", "тест"} {
				out := s.look(t, q, tok)
				found[team+" "+role] += out.count()
				opens := func(path string) {
					if w := s.Do(t, "GET", "/admin/v1"+path, tok, nil); w.Code != 200 {
						t.Errorf("%s %s finds %s for %q, which answers %d", team, role, path, q, w.Code)
					}
				}
				for n, x := range out.Students.Items {
					if len(x.Records) == 0 {
						t.Errorf("%s %s: %s has nothing to open", team, role, x.Name)
					}
					for _, r := range x.Records {
						if n < 8 {
							opens(fmt.Sprintf("/crm/record/%d/%d", r.EntityTypeID, r.ID))
						}
					}
				}
				for _, x := range out.Tasks.Items {
					opens("/tasks/" + x.ID)
				}
				for n, x := range out.Academy.Items {
					if n < 5 {
						opens("/training/students/" + x.AccountID)
					}
				}
				for n, x := range out.Files.Items {
					if n < 5 && x.ContentURL != "" {
						if w := s.Do(t, "GET", x.ContentURL, tok, nil); w.Code == 403 || w.Code == 404 {
							t.Errorf("%s %s finds the file %s (%s), which answers %d", team, role, x.Name, x.Source, w.Code)
						}
					}
				}
				for n, x := range out.Accounts.Items {
					if n < 5 {
						opens("/students/" + x.ID)
					}
				}
			}
		}
	}
	for _, who := range []string{"d2mn staff", "d2mn manager", "d4mn manager", "docs staff", "mgmt manager"} {
		if found[who] == 0 {
			t.Errorf("%s found nothing at all", who)
		}
	}
}

// KT's agent isn't Eduline's staff: they find who asked for KT, with a name, a phone and an e-mail, and nobody else.
func TestSearchForKT(t *testing.T) {
	s := openSaver(t, "all")
	s.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id between 77000 and 78999`) // of the last run
	mark := "Ktzaya" + strings.Repeat("q", 3) + uuid.NewString()[:4]
	asked, _ := s.SeedStudent(t, mark, "Asked")
	other, _ := s.SeedStudent(t, mark, "Other")
	s.Exec(t, `insert into app.conversations (student_id, program) values ($1, 'kt')`, asked)
	s.Exec(t, `insert into app.messages (conversation_id, sender_id, body) select id, $1, 'hi' from app.conversations where student_id = $1 and program = 'kt'`, asked)
	for _, role := range []string{"staff", "manager"} {
		out := s.look(t, mark, s.person(t, role, 77001, "kt"))
		if len(out.Accounts.Items) != 1 || out.Accounts.Items[0].ID != asked || len(out.Students.Items)+len(out.Academy.Items)+len(out.Files.Items) > 0 {
			t.Errorf("KT %s: %+v", role, out)
		}
	}
	if out := s.look(t, mark, s.person(t, "manager", 77002, "d2mn")); len(out.Accounts.Items) != 2 {
		t.Errorf("a manager: %+v", out.Accounts)
	}
	if out := s.look(t, mark, s.person(t, "staff", 77003, "d2mn")); out.count() != 0 {
		t.Errorf("a consultant has no list of app users: %+v", out)
	}
	_ = other
}

// Tasks and files come by the rules of the board and of the Files page.
func TestSearchTasksAndFiles(t *testing.T) {
	s := openSaver(t, "all")
	f := s.target(t)
	mark := "Zxtask" + uuid.NewString()[:6]
	owner, other := s.person(t, "staff", f.owner, "d2mn"), s.person(t, "staff", f.owner+50000, "d2mn")
	boss, stranger := s.person(t, "manager", f.owner+50001, "d2mn"), s.person(t, "manager", f.owner+50002, "docs")
	var me string
	if err := s.Pool.QueryRow(t.Context(), `select account_id::text from app.staff_members where bitrix_user_id = $1`, f.owner).Scan(&me); err != nil {
		t.Fatal(err)
	}
	for title, body := range map[string]map[string]any{
		" student": {"team": "d2mn", "entityTypeId": 2, "itemId": f.deal}, " team": {"team": "d2mn"}, " own": {"assigneeId": me},
	} {
		body["title"] = mark + title
		if w := s.Do(t, "POST", "/admin/v1/tasks", owner, body); w.Code/100 != 2 {
			t.Fatalf("task: %d %s", w.Code, w.Body)
		}
	}
	folder := parsed[struct{ ID string }](t, s.Do(t, "POST", "/admin/v1/files/folders", owner, map[string]any{"name": mark + " folder"}), 201)
	inside := parsed[struct{ ID string }](t, s.Do(t, "POST", "/admin/v1/files/folders", owner, map[string]any{"name": mark + " inside", "parentId": folder.ID}), 201)
	titles := func(who string, tok string, tasks, files int) {
		t.Helper()
		out := s.look(t, mark, tok)
		if len(out.Tasks.Items) != tasks || len(out.Files.Items) != files {
			t.Errorf("%s: %d tasks, %d files, want %d, %d: %+v", who, len(out.Tasks.Items), len(out.Files.Items), tasks, files, out)
		}
	}
	titles("owner", owner, 3, 2)
	titles("a colleague", other, 2, 0) // not the one about a student who isn't theirs
	titles("the manager", boss, 3, 0)
	titles("another team", stranger, 0, 0)
	s.Exec(t, `insert into app.fs_shares (node_id, target_kind, target_id, access, granted_by) select $1, 'team', 'docs', 'view', owner_id from app.fs_nodes where id = $1`, inside.ID)
	titles("another team, shared one folder", stranger, 0, 1)
}

func TestSearchAsks(t *testing.T) {
	s := openSaver(t, "all")
	for path, code := range map[string]int{"?q=b": 200, "": 200, "?q=" + strings.Repeat("a", 101): 400, "?q=bat&kind=passports": 400, "?q=bat&limit=0": 400, "?q=bat&limit=999": 400, "?q=%25%5C_": 200, "?q=%00ab": 400, "?q=2026%2F": 200} {
		if w := s.Do(t, "GET", "/admin/v1/search"+path, s.tok, nil); w.Code != code {
			t.Errorf("%s: %d %s", path, w.Code, w.Body)
		}
	}
	one := parsed[searchAnswer](t, s.Do(t, "GET", "/admin/v1/search?kind=students&limit=2&q=ba", s.tok, nil), 200)
	if len(one.Students.Items) != 2 || !one.Students.More || one.Students.Items[0].Score < one.Students.Items[1].Score {
		t.Errorf("two of many: %+v", one.Students)
	}
}

// An admin looking at the dashboard as someone finds what that person would.
func TestSearchViewingAsSomeone(t *testing.T) {
	s := openSaver(t, "all")
	f := s.target(t)
	id, _ := s.SeedStaff(t, auth.RoleAdmin)
	tok := s.Token(t, id)
	as := func(user int64) *httptest.ResponseRecorder {
		raw, _ := encjson.Marshal(map[string]any{"teams": []string{"d2mn"}, "role": "staff", "bitrixUserId": user, "label": "x"})
		req := httptest.NewRequest("GET", "/admin/v1/search?q=unurzaya", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Cookie", crm.ViewAsCookie+"="+url.QueryEscape(string(raw)))
		w := httptest.NewRecorder()
		s.Router.ServeHTTP(w, req)
		return w
	}
	if !parsed[searchAnswer](t, as(f.owner), 200).has(f.deal) {
		t.Error("as their consultant: not found")
	}
	if out := parsed[searchAnswer](t, as(f.owner+50000), 200); out.count() != 0 {
		t.Errorf("as another consultant: %+v", out)
	}
}

// A teacher finds the students of their list: their classes' and the ones without a level, not another teacher's.
func TestSearchForATeacher(t *testing.T) {
	s := openSaver(t, "all")
	s.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id between 77000 and 78999`) // of the last run
	mark := "Tzaya" + uuid.NewString()[:6]
	mine, _ := s.SeedStudent(t, mark, "Mine")
	other, _ := s.SeedStudent(t, mark, "Other")
	placed, _ := s.SeedStudent(t, mark, "Unplaced")
	teacher := s.person(t, "staff", 78001, "surgalt")
	var course, class, class2 string
	if err := s.Pool.QueryRow(t.Context(), `insert into app.courses (level_code, title, sort_order, active) values ($1, 'Test', 999, true) returning id::text`, mark[len(mark)-5:]).Scan(&course); err != nil {
		t.Fatal(err)
	}
	if err := s.Pool.QueryRow(t.Context(), `with t as (insert into app.teachers (account_id, full_name, status) select account_id, 'T', 'active' from app.staff_members where bitrix_user_id = 78001 returning id)
		insert into app.course_classes (course_id, name, status, teacher_id) select $1, 'Mine', 'open', id from t returning id::text`, course).Scan(&class); err != nil {
		t.Fatal(err)
	}
	if err := s.Pool.QueryRow(t.Context(), `insert into app.course_classes (course_id, name, status) values ($1, 'Theirs', 'open') returning id::text`, course).Scan(&class2); err != nil {
		t.Fatal(err)
	}
	s.Exec(t, `insert into app.enrollments (class_id, student_id, status) values ($1, $2, 'active'), ($3, $4, 'active')`, class, mine, class2, other)
	s.Exec(t, `update app.students set eligible_course_id = $1 where account_id = any($2)`, course, []string{mine, other})
	names := func(tok string) string {
		all := []string{}
		for _, x := range s.look(t, mark, tok).Academy.Items {
			all = append(all, x.AccountID)
		}
		return strings.Join(all, " ")
	}
	if got := names(teacher); !strings.Contains(got, mine) || !strings.Contains(got, placed) || strings.Contains(got, other) {
		t.Errorf("the teacher: %q (mine %s, unplaced %s, other %s)", got, mine, placed, other)
	}
	if got := names(s.person(t, "manager", 78002, "surgalt")); !strings.Contains(got, other) {
		t.Errorf("the academy's manager: %q", got)
	}
	if got := names(s.person(t, "staff", 78003, "d2mn")); got != "" {
		t.Errorf("a consultant isn't in the academy: %q", got)
	}
}
