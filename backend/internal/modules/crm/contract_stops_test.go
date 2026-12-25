package crm_test

import (
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type stopsOut struct {
	Fields []struct {
		Key, Value     string
		Filled, Hidden bool
	}
	Stops []struct {
		Code  string
		About []string
	}
}

func (s stopsOut) codes() (out []string) {
	for _, x := range s.Stops {
		out = append(out, x.Code)
	}
	return out
}

func (s stopsOut) value(key string) string {
	for _, f := range s.Fields {
		if f.Key == key {
			return f.Value
		}
	}
	return ""
}

type stopEnv struct {
	env
	admin, student, sid, record string
	deal, contact               int64
}

// openStops: a deal whose contract details are all filled in, one stage before its contract, with its student in the app.
func openStops(t *testing.T, cat int, before, contract string) stopEnv {
	t.Helper()
	key := base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	e := stopEnv{env: env{Env: testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMTokenKey = key })}}
	_, _, e.admin = e.staff(t, auth.RoleAdmin, "admin")
	made := decode[struct{ ID int64 }](t, e.do(t, "POST", "/admin/v1/crm/test/records", e.admin,
		map[string]any{"categoryId": cat, "email": "stops@example.com", "phone": "99112233"}), 200)
	e.deal, e.record = made.ID, fmt.Sprintf("/admin/v1/crm/record/2/%d", made.ID)
	t.Cleanup(func() { e.Exec(t, `delete from app.crm_test_records where item_id = $1`, made.ID) })
	var got struct{ Item struct{ ContactID int64 } }
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.get", map[string]any{"entityTypeId": 2, "id": made.ID}, &got); err != nil {
		t.Fatal(err)
	}
	e.contact = got.Item.ContactID
	// The demo portal's ids start again each run; the test database keeps changes an earlier run never sent.
	e.Exec(t, `delete from app.crm_unsent`)
	e.Exec(t, `delete from app.crm_ids where entity_type_id = 4`)
	e.Exec(t, `delete from app.crm_records where (entity_type_id = 2 and id = $1) or (entity_type_id = 3 and id = $2)`, made.ID, e.contact)
	e.Exec(t, `delete from app.crm_secrets where entity_type_id = 3 and id = $1`, e.contact)
	e.Exec(t, `update app.students set bitrix_contact_id = null where bitrix_contact_id = $1`, e.contact)
	for _, stage := range []string{before, contract} {
		v := decode[struct{ Values map[string]any }](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/test/fill/2/%d", made.ID), e.admin, map[string]any{"stageId": stage}), 200)
		v.Values["UF_CRM_1785660288"] = "1"
		decode[map[string]any](t, e.do(t, "PATCH", e.record, e.admin, map[string]any{"fields": v.Values}), 200)
	}
	// The parents are in Bitrix24 already, with the numbers contractInfo would give.
	var company int64
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.company.add", map[string]any{"fields": map[string]any{"TITLE": "Parents",
		"PHONE": []any{map[string]any{"VALUE": "99001122", "VALUE_TYPE": "MOBILE"}, map[string]any{"VALUE": "99001133", "VALUE_TYPE": "MOBILE"}},
		"IM":    []any{map[string]any{"VALUE": "fb.com/parent", "VALUE_TYPE": "FACEBOOK"}}}}, &company); err != nil {
		t.Fatal(err)
	}
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.update", map[string]any{"entityTypeId": 2, "id": made.ID,
		"fields": map[string]any{"companyId": company}}, nil); err != nil {
		t.Fatal(err)
	}
	e.contractInfo(t, e.admin, made.ID)
	e.sid, _ = e.SeedStudent(t, "Stops", "Test")
	e.Exec(t, `update app.students set group_id = 'higher', bitrix_deal_id = $2, bitrix_contact_id = $3 where account_id = $1`, e.sid, made.ID, e.contact)
	t.Cleanup(func() {
		e.Exec(t, `update app.students set bitrix_deal_id = null, bitrix_contact_id = null where account_id = $1`, e.sid)
	})
	e.student = e.Token(t, e.sid)
	return e
}

func (e stopEnv) info(t *testing.T) stopsOut {
	t.Helper()
	return decode[stopsOut](t, e.do(t, "GET", e.record+"/contract-info", e.admin, nil), 200)
}

func (e stopEnv) put(t *testing.T, answers map[string]string) {
	t.Helper()
	decode[stopsOut](t, e.do(t, "PUT", e.record+"/contract-info", e.admin, map[string]any{"answers": answers}), 200)
}

// move returns the error code of a refused move.
func (e stopEnv) move(t *testing.T, tok, stage, reason string, want int) string {
	t.Helper()
	w := e.do(t, "POST", e.record+"/stage", tok, map[string]any{"stageId": stage, "reason": reason})
	if w.Code != want {
		t.Fatalf("move to %s: %d %s", stage, w.Code, w.Body)
	}
	if want == 200 {
		return ""
	}
	return decode[struct{ Error struct{ Code string } }](t, w, want).Error.Code
}

// The contract waits for a decision on the student's schools, and for a manager's reason when an answer is a visa risk.
func TestContractWaitsForSchoolsAndVisa(t *testing.T) {
	const contract = "C7:PREPAYMENT_INVOICE"
	e := openStops(t, 7, "C7:UC_5TDJ46", contract)
	e.Exec(t, `insert into app.student_school_choices (student_id, rank, school_id) select $1, 1, id from app.schools where name = 'Yonsei University'`, e.sid)
	decode[map[string]any](t, e.do(t, "PATCH", e.record, e.admin, map[string]any{"fields": map[string]any{"UF_CRM_1779949846": "157"}}), 200)
	info := e.info(t)
	if got := info.codes(); !slices.Equal(got, []string{"choices_pending", "visa_risk"}) || !slices.Contains(info.Stops[0].About, "Yonsei University") {
		t.Fatalf("stops: %+v", info.Stops)
	}
	if got := e.move(t, e.admin, contract, "", 409); got != "choices_pending" {
		t.Fatal(got)
	}
	if got := e.move(t, e.admin, "C7:EXECUTING", "", 409); got != "choices_pending" { // nor past it
		t.Fatal(got)
	}
	var choice string
	if err := e.Pool.QueryRow(t.Context(), `select id::text from app.student_school_choices where student_id = $1`, e.sid).Scan(&choice); err != nil {
		t.Fatal(err)
	}
	decode[map[string]any](t, e.do(t, "POST", e.record+"/school-choices/"+choice+"/decline", e.admin, map[string]any{"reason": "full"}), 200)

	if got := e.move(t, e.admin, contract, "", 409); got != "visa_risk" {
		t.Fatal(got)
	}
	// The deal's own consultant can't pass it, whatever they write.
	id, _, consultant := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	e.Exec(t, "update app.staff_members set bitrix_user_id = null where bitrix_user_id = 1")
	e.Exec(t, "update app.staff_members set bitrix_user_id = 1 where account_id = $1", id)
	decode[map[string]any](t, e.do(t, "PATCH", e.record, e.admin, map[string]any{"fields": map[string]any{"ASSIGNED_BY_ID": 1}}), 200)
	if got := e.move(t, consultant, contract, "please", 409); got != "visa_risk" {
		t.Fatal(got)
	}
	e.move(t, e.admin, contract, "Parents have left Korea", 200)
	var logged bool
	if err := e.Pool.QueryRow(t.Context(), `select exists (select 1 from app.audit_log where target = $1 and data->>'reason' = 'Parents have left Korea')`,
		fmt.Sprintf("crm:2:%d", e.deal)).Scan(&logged); err != nil || !logged {
		t.Fatalf("the manager's reason isn't in the change log: %v", err)
	}
}

// Nobody registers a student whose parent stays in Korea illegally or asked for a G-1 visa: not a manager, not an
// administrator, with a reason and force or without. Correcting a wrong answer opens it again.
func TestNeverRegistered(t *testing.T) {
	for _, c := range []struct {
		cat                       int
		from, open, contract, won string
	}{{5, "C5:UC_8O3XVR", "C5:UC_ACIQ3T", "C5:PREPARATION", "C5:WON"}, {7, "C7:PREPARATION", "C7:UC_5TDJ46", "C7:PREPAYMENT_INVOICE", "C7:WON"}} {
		e := openStops(t, c.cat, c.from, c.contract)
		for _, bad := range []struct{ code, option, fixed string }{{"UF_CRM_1779949846", "161", "159"}, {"UF_CRM_1792212830688", "2637", "2639"}} {
			set := func(v string) {
				decode[map[string]any](t, e.do(t, "PATCH", e.record, e.admin, map[string]any{"fields": map[string]any{bad.code: v}}), 200)
			}
			set(bad.option)
			if got := e.info(t).codes(); !slices.Contains(got, "never_register") {
				t.Fatalf("the card doesn't say why: %v", got)
			}
			for _, stage := range []string{c.open, c.contract, c.won} {
				w := e.do(t, "POST", e.record+"/stage", e.admin, map[string]any{"stageId": stage, "reason": "they are friends", "force": true})
				out := decode[struct {
					Error struct {
						Code     string
						Override bool
					}
				}](t, w, 409)
				if out.Error.Code != "never_register" || out.Error.Override {
					t.Fatalf("%s to %s: %+v", bad.code, stage, out)
				}
			}
			set(bad.fixed)
		}
		if got := e.info(t).codes(); slices.Contains(got, "never_register") {
			t.Fatalf("a corrected answer still stops it: %v", got)
		}
	}
}

// The consultant sees what the contract will print and corrects it, and the student's forms say the same afterwards.
func TestContractDetailsCorrected(t *testing.T) {
	const contract = "C5:PREPARATION"
	e := openStops(t, 5, "C5:UC_ACIQ3T", contract)
	info := e.info(t)
	if info.value("phone") == "" || info.value("parentPhone") != "99001122" || info.value("registrationNo") != "" {
		t.Fatalf("details: %+v", info.Fields)
	}
	e.put(t, map[string]string{"phone": "80112233", "email": "right@example.com", "parentPhone": "80001122"})
	if info = e.info(t); info.value("phone") != "80112233" || info.value("phone2") != "88112233" ||
		info.value("email") != "right@example.com" || info.value("parentPhone") != "80001122" || info.value("parentPhone2") != "99001133" {
		t.Fatalf("corrections aren't what the contract prints: %+v", info.Fields)
	}

	// The anket has another register number than the contract: neither is trusted until someone says which.
	type form struct {
		Status   string
		Revision int
		Answers  map[string][]string
	}
	const personal, details = "/v1/advisor-forms/admission_personal", "/v1/advisor-forms/contract_language"
	decode[form](t, e.do(t, "PUT", personal, e.student, map[string]any{"revision": 0, "submit": true,
		"answers": map[string][]string{"registrationNo": {"УБ00000000"}}}), 200)
	if got := e.move(t, e.admin, contract, "", 409); got != "two_numbers" {
		t.Fatal(got)
	}
	e.put(t, map[string]string{"registrationNo": "УБ99112233"})
	if f := decode[form](t, e.do(t, "GET", personal, e.student, nil), 200); f.Answers["registrationNo"][0] != "УБ99112233" {
		t.Fatalf("the anket kept the other number: %v", f.Answers)
	}

	// A sent form is read before the contract, and an approved one can still go back.
	f := decode[form](t, e.do(t, "GET", details, e.student, nil), 200)
	for k, v := range map[string]string{"visaApplied": "Огт виз мэдүүлж байгаагүй", "parentsIllegal": "Үгүй", "parentsG1": "Үгүй"} {
		f.Answers[k] = []string{v}
	}
	decode[form](t, e.do(t, "PUT", details, e.student, map[string]any{"revision": f.Revision, "submit": true, "answers": f.Answers}), 200)
	if got := e.move(t, e.admin, contract, "", 409); got != "form_unread" {
		t.Fatal(got)
	}
	todo := func() (open int) {
		t.Helper()
		if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.staff_todos where source = $1 and done_at is null`,
			"form:"+e.sid+":contract_language").Scan(&open); err != nil {
			t.Fatal(err)
		}
		return open
	}
	if todo() != 1 {
		t.Fatal("the consultant has no to-do for the form")
	}
	review := func(action string, revision int) {
		t.Helper()
		decode[map[string]any](t, e.do(t, "POST", e.record+"/advisor-forms", e.admin, map[string]any{"studentId": e.sid,
			"key": "contract_language", "action": action, "revision": revision, "feedback": "Address?"}), 200)
	}
	review("approve", 1)
	if todo() != 0 {
		t.Fatal("the to-do stayed after the review")
	}
	review("correct", 2)
	if got := e.move(t, e.admin, contract, "", 409); got != "form_correction" {
		t.Fatal(got)
	}
	e.put(t, map[string]string{"address": "УБ, ХУД"}) // the consultant corrects it themselves
	f = decode[form](t, e.do(t, "GET", details, e.student, nil), 200)
	if f.Status != "approved" || f.Answers["address"][0] != "УБ, ХУД" {
		t.Fatalf("the student's form: %+v", f)
	}
	e.move(t, e.admin, contract, "", 200)
}

// What the student answered in one form is there to check in the other.
func TestAskedOnce(t *testing.T) {
	e := openStops(t, 5, "C5:UC_ACIQ3T", "C5:PREPARATION")
	e.Exec(t, `delete from app.crm_secrets where entity_type_id = 3 and id = $1`, e.contact)
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.contact.update", map[string]any{"id": e.contact,
		"fields": map[string]any{"UF_CRM_1779882720": "", "ADDRESS": ""}}, nil); err != nil {
		t.Fatal(err)
	}
	type form struct{ Answers map[string][]string }
	decode[form](t, e.do(t, "PUT", "/v1/advisor-forms/admission_personal", e.student, map[string]any{"revision": 0, "submit": true,
		"answers": map[string][]string{"registrationNo": {"УБ99112233"}, "addressMn": {"Дархан"}}}), 200)
	f := decode[form](t, e.do(t, "GET", "/v1/advisor-forms/contract_language", e.student, nil), 200)
	if got := f.Answers["registrationNo"]; len(got) != 1 || got[0] != "УБ99112233" {
		t.Fatalf("the register number is asked again: %v", f.Answers)
	}
	if got := f.Answers["address"]; len(got) != 1 || got[0] != "Дархан" {
		t.Fatalf("the address is asked again: %v", f.Answers)
	}
}

// A new app's anket is checked when it is sent; one from an older build is taken as before.
func TestAnketChecked(t *testing.T) {
	e := openDemo(t)
	sid, _ := e.SeedStudent(t, "Strict", "Test")
	e.SetStudentGroup(t, sid, "language")
	tok := e.Token(t, sid)
	const path = "/v1/advisor-forms/admission_family"
	send := func(strict, submit bool, revision int, answers map[string][]string) (int, string) {
		w := e.do(t, "PUT", path, tok, map[string]any{"revision": revision, "submit": submit, "strict": strict, "answers": answers})
		return w.Code, w.Body.String()
	}
	one := map[string][]string{"emergencyPhone": {"1"}}
	if code, body := send(true, true, 0, one); code != 422 || !strings.Contains(body, "Яаралтай үеийн утас") {
		t.Fatalf("a phone of one digit: %d %s", code, body)
	}
	if code, body := send(true, true, 0, map[string][]string{"emergencyPhone": {"99112233"}}); code != 422 || !strings.Contains(body, "Яаралтай үед холбоо барих хүн") {
		t.Fatalf("required answer missing: %d %s", code, body)
	}
	if code, body := send(true, false, 0, one); code != 200 { // a draft is never checked
		t.Fatalf("draft: %d %s", code, body)
	}
	if code, body := send(false, true, 1, one); code != 200 {
		t.Fatalf("an older build's answers refused: %d %s", code, body)
	}
}
