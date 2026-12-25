package crmsync_test

import (
	"context"
	"encoding/base64"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
)

// The register and passport numbers (bitrix.Never) aren't in our copy, but are kept sealed apart for the contracts we
// make; contacts copied before that get them from the backfill.
func TestNeverFieldsKeptSealed(t *testing.T) {
	key := base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	s := openSaver(t, "", func(c *config.Config) { c.CRMTokenKey = key })
	contact := get[int64](t, s.env, `select (fields->>'contactId')::bigint from app.crm_records where entity_type_id = 2 and id = $1`, s.id)
	s.InBitrix(t, "crm.contact.update", map[string]any{"id": contact, "fields": map[string]any{"UF_CRM_1779882735": "E1234567"}}, nil)
	s.Exec(t, `delete from app.crm_secrets where entity_type_id = 3`) // the test database keeps earlier runs' rows
	box, err := crm.SecretsBox(key)
	if err != nil {
		t.Fatal(err)
	}
	opened := func() string {
		var sealed []byte
		if err := s.Pool.QueryRow(context.Background(), `select sealed from app.crm_secrets where entity_type_id = 3 and id = $1 and field = 'UF_CRM_1779882735'`,
			contact).Scan(&sealed); err != nil {
			return ""
		}
		b, err := box.Open(sealed, crm.SecretAD(3, contact, "UF_CRM_1779882735"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	// Read with the contact (here: the contact is read again because it changed).
	s.Exec(t, `update app.crm_records set updated_at = 'epoch' where entity_type_id = 3 and id = $1`, contact)
	s.Exec(t, `update app.crm_sync_state set full_at = null where entity_type_id = 3`)
	s.run(t)
	if got := opened(); got != `"E1234567"` {
		t.Fatalf("kept sealed: %q", got)
	}
	if n := get[int](t, s.env, `select count(*) from app.crm_records where entity_type_id = 3 and id = $1 and fields ? 'UF_CRM_1779882735'`, contact); n != 0 {
		t.Fatal("the passport number is in the copy itself")
	}

	// A copy made before: the backfill reads it once.
	s.Exec(t, `delete from app.crm_secrets`)
	s.Exec(t, `delete from app.crm_reference where key = 'secrets:backfill'`)
	s.run(t)
	if got := opened(); got != `"E1234567"` {
		t.Fatalf("backfilled: %q", got)
	}
	if n := get[int](t, s.env, `select count(*) from app.crm_reference where key = 'secrets:backfill' and data->>'done' = 'true'`); n != 1 {
		t.Fatal("the backfill didn't finish")
	}

	// One typed on our side stays, whatever Bitrix24 still has.
	ad := crm.SecretAD(3, contact, "UF_CRM_1779882735")
	s.Exec(t, `update app.crm_secrets set sealed = $2, ours = true where entity_type_id = 3 and id = $1 and field = 'UF_CRM_1779882735'`,
		contact, box.Seal([]byte(`"E7777777"`), ad))
	s.Exec(t, `update app.crm_records set updated_at = 'epoch' where entity_type_id = 3 and id = $1`, contact)
	s.Exec(t, `update app.crm_sync_state set full_at = null where entity_type_id = 3`)
	s.Exec(t, `delete from app.crm_reference where key = 'secrets:backfill'`)
	s.run(t)
	if got := opened(); got != `"E7777777"` {
		t.Fatalf("the number typed here was replaced: %q", got)
	}
}
