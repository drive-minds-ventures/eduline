package crm_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// A register or passport number typed in the admissions details is the student's own: it is kept sealed for the
// contracts and never sent to Bitrix24, whose old number stays there and is read until one is typed here.
func TestAdmissionsNumbersStayHere(t *testing.T) {
	key := base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMTokenKey = key })}
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	item := e.find(t, admin, "entityTypeId=1050", func(r rowOut) bool { return r.ContactID != nil && *r.ContactID > 0 })
	contact := *item.ContactID
	path := fmt.Sprintf("/admin/v1/crm/flow/extras/1050/%d/admissions", item.ID)
	ctx := context.Background()
	box, err := crm.SecretsBox(key)
	if err != nil {
		t.Fatal(err)
	}
	sealed := func(code string) string {
		var b []byte
		if err := e.Pool.QueryRow(ctx, `select sealed from app.crm_secrets where entity_type_id = 3 and id = $1 and field = $2`,
			contact, code).Scan(&b); err != nil {
			return ""
		}
		plain, err := box.Open(b, crm.SecretAD(3, contact, code))
		if err != nil {
			t.Fatal(err)
		}
		return string(plain)
	}
	live := func(code string) any {
		var c map[string]any
		if err := e.Deps.Bitrix.Call(ctx, "crm.contact.get", map[string]any{"id": contact}, &c); err != nil {
			t.Fatal(err)
		}
		return c[code]
	}
	const passport, register = "UF_CRM_1779882735", "UF_CRM_1779882720"
	e.InBitrix(t, "crm.contact.update", map[string]any{"id": contact, "fields": map[string]any{passport: "E0000001", register: "ОО00000001"}}, nil)
	put := func(v map[string]any) {
		t.Helper()
		decode[map[string]any](t, e.do(t, "PUT", path, admin, map[string]any{"value": v}), 200)
		e.runJobs(t)
		if live(passport) != "E0000001" || live(register) != "ОО00000001" {
			t.Fatalf("Bitrix24's own numbers changed: %v %v", live(passport), live(register))
		}
	}
	put(map[string]any{"passportNo": "", "registrationNo": ""}) // the test database keeps earlier runs' rows
	put(map[string]any{"passportNo": " E7654321 ", "registrationNo": "АБ99112233", "nameKorean": "바트"})
	if got := sealed(passport); got != `"E7654321"` {
		t.Fatalf("sealed passport: %q", got)
	}
	if got := sealed(register); got != `"АБ99112233"` {
		t.Fatalf("sealed register: %q", got)
	}

	// Cleared: kept as cleared, or Bitrix24's old one would come back.
	put(map[string]any{"passportNo": ""})
	if got := sealed(passport); got != `""` {
		t.Fatalf("after clearing: %q", got)
	}

	// A job an older server queued keeps its number here instead of sending it, and never over a newer one.
	e.Exec(t, `delete from app.crm_secrets where entity_type_id = 3 and id = $1`, contact)
	for _, number := range []string{"E5555555", "E6666666"} {
		job := map[string]any{"contactId": contact, "field": passport, "at": 1,
			"sealed": box.Seal([]byte(`"`+number+`"`), append(crm.SecretAD(3, contact, passport), "/send"...))}
		if err := e.Deps.Jobs.Enqueue(ctx, crm.KindCRMSecret, job); err != nil {
			t.Fatal(err)
		}
		e.runJobs(t)
	}
	if got := sealed(passport); got != `"E5555555"` || live(passport) != "E0000001" {
		t.Fatalf("an old job: sealed %q, Bitrix24 %v", got, live(passport))
	}
}
