package crm_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// Passport and register numbers typed in the admissions details or a student's form are kept sealed, not in the plain
// answers, and read back for whoever saw them before. Values saved before that are moved by the backlog job.
func TestIdentityAnswersSealed(t *testing.T) {
	key := base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMTokenKey = key })}
	ctx := context.Background()
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	plainText := func(sql string, args ...any) string {
		t.Helper()
		var s string
		if err := e.Pool.QueryRow(ctx, sql, args...).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	// The admissions details.
	items := decode[struct {
		Rows []rowOut `json:"rows"`
	}](t, e.do(t, "GET", "/admin/v1/crm/records?entityTypeId=1050", admin, nil), 200).Rows
	if len(items) < 2 {
		t.Fatal("the demo portal needs two university items")
	}
	extras := func(id int64) map[string]any {
		return decode[map[string]map[string]any](t, e.do(t, "GET", fmt.Sprintf("/admin/v1/crm/flow/extras/1050/%d", id), admin, nil), 200)["admissions"]
	}
	put := func(id int64, v map[string]any) {
		decode[map[string]any](t, e.do(t, "PUT", fmt.Sprintf("/admin/v1/crm/flow/extras/1050/%d/admissions", id), admin, map[string]any{"value": v}), 200)
	}
	a := items[0].ID
	put(a, map[string]any{"passportNo": "E3333333", "arcNo": "990101-5123456", "nameKorean": "바트"})
	if s := plainText(`select value::text from app.crm_extras where entity_type_id = 1050 and item_id = $1 and key = 'admissions'`, a); strings.Contains(s, "E3333333") || strings.Contains(s, "990101") || !strings.Contains(s, "바트") {
		t.Fatalf("plain admissions: %s", s)
	}
	if x := extras(a); x["passportNo"] != "E3333333" || x["arcNo"] != "990101-5123456" || x["nameKorean"] != "바트" {
		t.Fatalf("admissions read back: %v", x)
	}
	put(a, map[string]any{"nameKorean": "바트 2"}) // a save of the other fields keeps the numbers
	if x := extras(a); x["passportNo"] != "E3333333" {
		t.Fatalf("after another save: %v", x)
	}

	// A student's form answers.
	deal := e.find(t, admin, "entityTypeId=2&categoryId=9", func(r rowOut) bool { return r.ContactID != nil })
	sid, _ := e.SeedStudent(t, "test", "Sealed")
	e.SetStudentGroup(t, sid, "higher")
	e.Exec(t, "update app.students set bitrix_contact_id=null where bitrix_contact_id=$1", *deal.ContactID)
	e.Exec(t, "update app.students set bitrix_contact_id=$2 where account_id=$1", sid, *deal.ContactID)
	stu := e.Token(t, sid)
	const form = "/v1/advisor-forms/admission_personal"
	type formOut struct {
		Revision int
		Answers  map[string][]string
	}
	f := decode[formOut](t, e.do(t, "GET", form, stu, nil), 200)
	decode[formOut](t, e.do(t, "PUT", form, stu, map[string]any{"revision": f.Revision, "answers": map[string][]string{
		"passportNo": {"E4444444"}, "registrationNo": {"АБ01020304"}, "nameKorean": {"바트"}}}), 200)
	if s := plainText(`select answers::text from app.advisor_forms where student_id = $1 and form_key = 'admission_personal'`, sid); strings.Contains(s, "E4444444") || strings.Contains(s, "АБ01020304") || !strings.Contains(s, "바트") {
		t.Fatalf("plain answers: %s", s)
	}
	if got := decode[formOut](t, e.do(t, "GET", form, stu, nil), 200).Answers; got["passportNo"][0] != "E4444444" || got["registrationNo"][0] != "АБ01020304" {
		t.Fatalf("student reads back: %v", got)
	}

	// Saved in plain text before this: moved by the backlog job, and nothing else changes.
	b := items[1].ID
	e.Exec(t, `insert into app.crm_extras (entity_type_id, item_id, key, value, updated_by) values (1050, $1, 'admissions', '{"passportNo": "E5555555", "nameKorean": "Old"}', 'Someone')
		on conflict (entity_type_id, item_id, key) do update set value = excluded.value, updated_by = excluded.updated_by`, b)
	e.Exec(t, `delete from app.crm_extras_sealed where entity_type_id = 1050 and item_id = $1`, b)
	e.Exec(t, `update app.advisor_forms set answers = answers || '{"passportNo": ["E6666666"]}' where student_id = $1 and form_key = 'admission_personal'`, sid)
	if err := e.Deps.Jobs.Enqueue(ctx, crm.KindSealBacklog, struct{}{}); err != nil {
		t.Fatal(err)
	}
	e.runJobs(t)
	if s := plainText(`select value::text || updated_by from app.crm_extras where entity_type_id = 1050 and item_id = $1 and key = 'admissions'`, b); strings.Contains(s, "E5555555") || !strings.HasSuffix(s, "Someone") {
		t.Fatalf("plain admissions after the move: %s", s)
	}
	if x := extras(b); x["passportNo"] != "E5555555" || x["nameKorean"] != "Old" {
		t.Fatalf("moved admissions read back: %v", x)
	}
	if s := plainText(`select answers::text from app.advisor_forms where student_id = $1 and form_key = 'admission_personal'`, sid); strings.Contains(s, "E6666666") {
		t.Fatalf("plain answers after the move: %s", s)
	}
	// The sealed answer typed through the app is newer than the one left in plain text.
	if got := decode[formOut](t, e.do(t, "GET", form, stu, nil), 200).Answers; got["passportNo"][0] != "E4444444" {
		t.Fatalf("after the move: %v", got)
	}
}
