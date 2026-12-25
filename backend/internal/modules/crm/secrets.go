package crm

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/sealbox"
)

// The Never fields (bitrix.Never: the contact's register and passport numbers) never leave the API and aren't in our
// copy of the CRM. Every contract template prints one of them, though ({ContactUfCrm1779882720} the register number,
// {ContactUfCrm1779882735} the passport number in Seoul's), so the copy keeps them sealed apart (app.crm_secrets,
// crmsync/read.go; one typed in our app: secret_writes.go) and only the contract we make opens them. Without CRM_TOKEN_KEY nothing is kept, and a contract
// made from the copy asks Bitrix24 for them.

// SecretsBox seals and opens app.crm_secrets (nil without a key).
func SecretsBox(key string) (*sealbox.Box, error) { return sealbox.New(key, "crm-secrets") }

// SecretAD binds a sealed value to its record and field.
func SecretAD(et int, id int64, field string) []byte {
	return fmt.Appendf(nil, "%d/%d/%s", et, id, field)
}

// secrets: the record's sealed fields, opened (nil when we keep none: no key, or none on the record).
func (m *Module) secrets(ctx context.Context, et int, id int64) (map[string]any, error) {
	box, err := m.secretsBox()
	if box == nil || err != nil {
		return nil, err
	}
	rows, err := m.d.DB.Query(ctx, `select field, sealed from app.crm_secrets where entity_type_id = $1 and id = $2`, et, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out map[string]any
	for rows.Next() {
		var field string
		var sealed []byte
		if err := rows.Scan(&field, &sealed); err != nil {
			return nil, err
		}
		plain, err := box.Open(sealed, SecretAD(et, id, field))
		if err != nil {
			return nil, fmt.Errorf("crm secret %s of %d/%d: %w", field, et, id, err)
		}
		var v any
		if err := json.Unmarshal(plain, &v); err != nil {
			return nil, err
		}
		if out == nil {
			out = map[string]any{}
		}
		out[field] = v
	}
	return out, rows.Err()
}

var secretsBoxes sync.Map // CRM_TOKEN_KEY → *sealbox.Box

func (m *Module) secretsBox() (*sealbox.Box, error) {
	key := m.d.Config.CRMTokenKey
	if b, ok := secretsBoxes.Load(key); ok {
		return b.(*sealbox.Box), nil
	}
	b, err := SecretsBox(key)
	if err != nil {
		return nil, err
	}
	secretsBoxes.Store(key, b)
	return b, nil
}

// withNever adds the contact's Never fields to c when it came from our copy: from the sealed values, or from Bitrix24
// itself when we keep none for them. Bitrix24's own answer already has them.
func (m *Module) withNever(ctx context.Context, id int64, c map[string]any) {
	missing := false
	for _, code := range neverContactFields {
		if _, ok := c[code]; !ok {
			missing = true
		}
	}
	if !missing {
		return
	}
	// Ours first. One we have none of may be in Bitrix24 only (the backfill hasn't reached the contact, or the key
	// changed): it is asked then, so a contract never prints a blank number it could have had.
	got, err := m.secrets(ctx, 3, id)
	if err != nil {
		logWarn(ctx, "crm: sealed register and passport numbers not read, asking Bitrix24", err)
	}
	if got == nil {
		got = map[string]any{}
	}
	if slices.ContainsFunc(neverContactFields, func(code string) bool { _, ok := got[code]; return !ok }) {
		var live map[string]any
		if err := m.live().Call(ctx, "crm.contact.get", map[string]any{"id": id}, &live); err != nil {
			logWarn(ctx, "crm: register and passport numbers not read from Bitrix24", err)
		}
		for _, code := range neverContactFields {
			if _, ok := got[code]; !ok && live[code] != nil {
				got[code] = live[code]
			}
		}
	}
	for _, code := range neverContactFields {
		if _, ok := c[code]; !ok && got[code] != nil {
			c[code] = got[code]
		}
	}
}

// neverContactFields: the contact's Never fields the contract templates print.
var neverContactFields = []string{"UF_CRM_1779882720", "UF_CRM_1779882735"}
