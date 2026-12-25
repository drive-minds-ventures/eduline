package consent_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/consent"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func TestIdentity(t *testing.T) {
	for _, l := range []string{"Гадаад паспорт", "Гадаад пасспорт /Өөрийн/", "Иргэний үнэмлэхний хуулбар эсвэл лавлагаа", "Цэнхэр үнэмлэх", "Төрсний бүртгэлийн лавлагаа"} {
		if !consent.Identity(l) {
			t.Errorf("%q is an identity document", l)
		}
	}
	for _, l := range []string{"Цээж зураг", "Банкны хуулга", "Боловсролын гэрчилгээ", "Суралцах төлөвлөгөө", "TOPIK гэрчилгээ"} {
		if consent.Identity(l) {
			t.Errorf("%q isn't an identity document", l)
		}
	}
}

// Under 18, a passport isn't taken until a parent has agreed; the student and staff can see why and what helps.
func TestPassportWaitsForParent(t *testing.T) {
	e := testutil.Open(t)
	e.Deps.Storage = storage.NewMemory()
	child := func(name, born string) (string, string) {
		id, _ := e.SeedStudent(t, name, "Consent")
		e.SetStudentGroup(t, id, "language")
		e.Exec(t, `update app.students set birth_date = `+born+`, demo_journey_step = 3 where account_id = $1`, id)
		return id, e.Token(t, id)
	}
	upload := func(tok, line string) (int, string) {
		res := e.Do(t, "POST", "/v1/documents/uploads", tok, map[string]any{"requirement": line, "filename": "a.pdf", "contentType": "application/pdf", "sizeBytes": 10})
		return res.Code, res.Body.String()
	}
	const young = "current_date - interval '16 years'"
	id, tok := child("Young", young)
	if code, body := upload(tok, "app:passport"); code != http.StatusForbidden || !strings.Contains(body, "parent_consent_required") {
		t.Fatalf("passport of a minor: %d %s", code, body)
	}
	if code, body := upload(tok, "app:photo"); code != 200 {
		t.Fatalf("a photo needs no parent: %d %s", code, body)
	}
	box := e.Do(t, "GET", "/v1/documents", tok, nil).Body.String()
	if strings.Count(box, consent.LineNote) != 1 {
		t.Fatalf("the passport line doesn't say why: %s", box)
	}
	_, _ = upload(tok, "app:passport")
	count := func(sql string, args ...any) (n int) {
		t.Helper()
		if err := e.Deps.DB.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(`select count(*) from app.notifications where account_id = $1`, id); n != 1 {
		t.Fatalf("told %d times, want once a day", n)
	}

	// Staff: a consultant without the student can't see or answer; an admin writes the parent's word down.
	admin, _ := e.SeedStaff(t, auth.RoleAdmin)
	other, _ := e.SeedStaff(t, auth.RoleConsultant)
	aTok, oTok := e.Token(t, admin), e.Token(t, other)
	yes := map[string]any{"parentName": "Дорж", "relation": "father", "how": "office", "note": ""}
	if res := e.Do(t, "PUT", "/admin/v1/parent-consents/"+id, oTok, yes); res.Code != http.StatusForbidden {
		t.Fatalf("another's student: %d", res.Code)
	}
	if b := e.Do(t, "GET", "/admin/v1/parent-consents", oTok, nil).Body.String(); strings.Contains(b, id) {
		t.Fatal("listed to someone who may not open the student")
	}
	if b := e.Do(t, "GET", "/admin/v1/parent-consents", aTok, nil).Body.String(); !strings.Contains(b, id) {
		t.Fatal("not in the admin's list")
	}
	if res := e.Do(t, "PUT", "/admin/v1/parent-consents/"+id, aTok, yes); res.Code != 200 || !strings.Contains(res.Body.String(), `"given":true`) {
		t.Fatalf("record: %d %s", res.Code, res.Body.String())
	}
	if code, body := upload(tok, "app:passport"); code != 200 {
		t.Fatalf("after the parent agreed: %d %s", code, body)
	}
	e.Do(t, "DELETE", "/admin/v1/parent-consents/"+id, aTok, nil)
	if code, _ := upload(tok, "app:passport"); code != http.StatusForbidden {
		t.Fatalf("after it was withdrawn: %d", code)
	}

	// A parent who joined in the app; someone of age; someone who had sent a passport before the rule.
	linked, lTok := child("Linked", young)
	parent, _ := e.SeedGuardian(t)
	e.LinkGuardian(t, parent, linked)
	_, gTok := child("Grown", "current_date - interval '19 years'")
	before, bTok := child("Before", young)
	e.Exec(t, `insert into app.student_documents (student_id, requirement, label, object_key, filename, status, uploaded_at)
		values ($1::uuid, 'app:passport', 'Гадаад паспорт', 'students/' || $1::uuid::text || '/x.pdf', 'x.pdf', 'uploaded', (select at from app.since where name = 'parent_consent') - interval '1 day')`, before)
	for name, tk := range map[string]string{"linked": lTok, "grown": gTok, "before": bTok} {
		if code, body := upload(tk, "app:passport"); code != 200 {
			t.Errorf("%s: %d %s", name, code, body)
		}
	}
	if b := e.Do(t, "GET", "/admin/v1/parent-consents", aTok, nil).Body.String(); !strings.Contains(b, before) || strings.Contains(b, linked) {
		t.Error("the list should have the one from before, not the one with a parent")
	}
}
