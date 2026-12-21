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
// contracts and sent on to the Bitrix24 contact, never shown back from the sealed copy.
func TestAdmissionsNumbersSealedAndSent(t *testing.T) {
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
	var since int64 // the test database keeps earlier runs' jobs
	if err := e.Pool.QueryRow(ctx, `select coalesce(max(id), 0) from app.jobs`).Scan(&since); err != nil {
		t.Fatal(err)
	}
	queued := func() (n int) { // every job queued since (a worker may have run some already)
		if err := e.Pool.QueryRow(ctx, `select count(*) from app.jobs where kind = $1 and id > $2`, crm.KindCRMSecret, since).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Start from none: the test database keeps earlier runs' rows.
	decode[map[string]any](t, e.do(t, "PUT", path, admin, map[string]any{"value": map[string]any{"passportNo": "", "registrationNo": ""}}), 200)
	e.runJobs(t)
	if err := e.Pool.QueryRow(ctx, `select coalesce(max(id), 0) from app.jobs`).Scan(&since); err != nil {
		t.Fatal(err)
	}
	decode[map[string]any](t, e.do(t, "PUT", path, admin, map[string]any{"value": map[string]any{
		"passportNo": " E7654321 ", "registrationNo": "АБ99112233", "nameKorean": "바트"}}), 200)
	if got := sealed("UF_CRM_1779882735"); got != `"E7654321"` {
		t.Fatalf("sealed passport: %q", got)
	}
	if got := sealed("UF_CRM_1779882720"); got != `"АБ99112233"` {
		t.Fatalf("sealed register: %q", got)
	}
	var plain int
	e.Pool.QueryRow(ctx, `select count(*) from app.jobs where kind = $1 and id > $2 and payload::text like '%E7654321%'`, crm.KindCRMSecret, since).Scan(&plain)
	if queued() != 2 || plain != 0 {
		t.Fatalf("jobs: %d queued, %d with the number in plain text", queued(), plain)
	}
	e.runJobs(t)
	if live("UF_CRM_1779882735") != "E7654321" || live("UF_CRM_1779882720") != "АБ99112233" {
		t.Fatalf("Bitrix24 contact: %v %v", live("UF_CRM_1779882735"), live("UF_CRM_1779882720"))
	}

	// Saving the other details again sends nothing.
	decode[map[string]any](t, e.do(t, "PUT", path, admin, map[string]any{"value": map[string]any{
		"passportNo": "E7654321", "registrationNo": "АБ99112233", "nameKorean": "바트 2"}}), 200)
	if queued() != 2 {
		t.Fatal("an unchanged number was sent again")
	}

	// Two quick changes: only the newest reaches Bitrix24, whichever job runs first.
	decode[map[string]any](t, e.do(t, "PUT", path, admin, map[string]any{"value": map[string]any{"passportNo": "E1111111"}}), 200)
	decode[map[string]any](t, e.do(t, "PUT", path, admin, map[string]any{"value": map[string]any{"passportNo": "E2222222"}}), 200)
	e.runJobs(t)
	if live("UF_CRM_1779882735") != "E2222222" || sealed("UF_CRM_1779882735") != `"E2222222"` {
		t.Fatalf("after two changes: %v", live("UF_CRM_1779882735"))
	}

	// Clearing it clears both.
	decode[map[string]any](t, e.do(t, "PUT", path, admin, map[string]any{"value": map[string]any{"passportNo": ""}}), 200)
	e.runJobs(t)
	if v := live("UF_CRM_1779882735"); v != "" && v != nil || sealed("UF_CRM_1779882735") != "" {
		t.Fatalf("after clearing: %v", v)
	}
}
