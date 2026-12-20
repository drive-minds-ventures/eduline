package guardians_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/guardians"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func TestStaffEditGuardian(t *testing.T) {
	env := testutil.Open(t)
	staffID, _ := env.SeedStaff(t, auth.RoleConsultant)
	staff := env.Token(t, staffID)
	studentID, _ := env.SeedStudent(t, "Сарнай", "Edit")
	student := env.Token(t, studentID)

	link := func(phone string) string {
		t.Helper()
		rec := env.Do(t, "POST", "/v1/me/guardians", student, map[string]any{"relation": "mother", "fullName": "Ээж", "phone": phone})
		if rec.Code != http.StatusCreated {
			t.Fatalf("invite: %d %s", rec.Code, rec.Body)
		}
		return decode[guardians.Invite](t, rec.Body.Bytes()).ID
	}
	id, other := link("99001101"), link("99001102")
	_ = other

	rec := env.Do(t, "PATCH", "/admin/v1/guardians/"+id, staff, map[string]any{
		"fullName": " Бат Оюун ", "relation": "father", "phone": "8800 1122", "email": "OYUN@example.com"})
	if rec.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body)
	}
	got := decode[guardians.AdminLink](t, rec.Body.Bytes())
	if got.FullName != "Бат Оюун" || got.Relation != "father" || got.Phone != "+97688001122" || got.Email == nil ||
		*got.Email != "oyun@example.com" || got.Bitrix != "off" {
		t.Fatalf("after patch: %+v", got)
	}
	var audited int
	if err := env.Pool.QueryRow(context.Background(), `select count(*) from app.audit_log where action = 'guardian.update' and target = $1`,
		"guardian_link:"+id).Scan(&audited); err != nil || audited != 1 {
		t.Fatalf("audit rows = %d (%v)", audited, err)
	}

	// The student's own list shows the change.
	mine := decode[struct{ Items []guardians.Link }](t, env.Do(t, "GET", "/v1/me/guardians", student, nil).Body.Bytes())
	found := false
	for _, l := range mine.Items {
		found = found || (l.ID == id && l.FullName == "Бат Оюун")
	}
	if !found {
		t.Fatal("the student's list doesn't show the edit")
	}

	for name, tc := range map[string]struct {
		body map[string]any
		code int
	}{
		"bad phone":      {map[string]any{"phone": "12"}, http.StatusBadRequest},
		"bad relation":   {map[string]any{"relation": "uncle"}, http.StatusBadRequest},
		"empty name":     {map[string]any{"fullName": "  "}, http.StatusBadRequest},
		"phone of other": {map[string]any{"phone": "99001102"}, http.StatusConflict},
		"remove e-mail":  {map[string]any{"email": ""}, http.StatusOK},
	} {
		if rec := env.Do(t, "PATCH", "/admin/v1/guardians/"+id, staff, tc.body); rec.Code != tc.code {
			t.Errorf("%s: want %d, got %d %s", name, tc.code, rec.Code, rec.Body)
		}
	}
	if rec := env.Do(t, "PATCH", "/admin/v1/guardians/00000000-0000-4000-8000-000000000000", staff, map[string]any{"fullName": "x"}); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown id: %d", rec.Code)
	}
	if rec := env.Do(t, "PATCH", "/admin/v1/guardians/nope", staff, map[string]any{"fullName": "x"}); rec.Code != http.StatusNotFound {
		t.Fatalf("bad id: %d", rec.Code)
	}
}
