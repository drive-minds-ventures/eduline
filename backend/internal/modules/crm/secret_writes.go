package crm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// The register and passport numbers someone types in our app: the admissions details on a Seoul university item
// (passportNo, registrationNo; a student's approved answers reach them there too, admissionAnswers.ts) and the
// contract's details (contract_info.go). They are the contact's Never fields and stay here: sealed in app.crm_secrets
// (ours = true) for the contracts, and never sent to Bitrix24 (row 98). A number Bitrix24 already had is still read
// from it until one is typed here. Nothing here shows them back.

// KindCRMSecret is a job older servers queued to send a sealed number to Bitrix24. Now it keeps the number here.
const KindCRMSecret = "crm.secret"

// admissionsNever: the admissions keys that are the contact's Never fields.
var admissionsNever = map[string]string{ //nolint:gosec // Bitrix24 field codes, not credentials
	"registrationNo": "UF_CRM_1779882720", // Регистрийн дугаар
	"passportNo":     "UF_CRM_1779882735", // Гадаад пасспортын дугаар
}

type secretJob struct {
	ContactID int64  `json:"contactId"`
	Field     string `json:"field"`
	Sealed    []byte `json:"sealed"` // the value as JSON, sealed with secretJobAD
	At        int64  `json:"at"`     // when it was typed (Unix ns)
}

func secretJobAD(id int64, field string) []byte { return append(SecretAD(3, id, field), "/send"...) }

// neverFromAdmissions: the Never fields an admissions save changes (code → new value, "" clears it). in holds only
// what the person may see (cleanAdmissions), so someone without identity access never changes them.
func neverFromAdmissions(before map[string]any, in map[string]string) map[string]string {
	var out map[string]string
	for key, code := range admissionsNever {
		v, ok := in[key]
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if v == strings.TrimSpace(jsString(before[key])) {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[code] = v
	}
	return out
}

var errNoNumberKey = httpx.NewError(http.StatusServiceUnavailable, "secrets_unavailable",
	"The register or passport number can’t be saved safely right now, so it wasn’t saved. Tell the people who run the website (CRM_TOKEN_KEY is not set).")

// saveWithNever runs save and keeps the contact's changed Never fields, sealed, in one transaction.
func (m *Module) saveWithNever(ctx context.Context, contactID int64, never map[string]string, save func(pgx.Tx) error) error {
	if contactID == 0 || len(never) == 0 {
		return pgx.BeginFunc(ctx, m.d.DB, save)
	}
	box, err := m.secretsBox()
	if err != nil {
		return err
	}
	if box == nil {
		return errNoNumberKey
	}
	return pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := save(tx); err != nil {
			return err
		}
		for _, code := range sortedKeys(never) {
			plain, err := json.Marshal(never[code])
			if err != nil {
				return err
			}
			// A cleared number is kept as cleared, or the one Bitrix24 still has would come back.
			if err := keepNumber(ctx, tx, contactID, code, box.Seal(plain, SecretAD(3, contactID, code)), true); err != nil {
				return err
			}
		}
		return nil
	})
}

// keepNumber saves a sealed Never field as ours. replace: over one already typed here.
func keepNumber(ctx context.Context, q execer, contactID int64, code string, sealed []byte, replace bool) error {
	_, err := q.Exec(ctx, `insert into app.crm_secrets (entity_type_id, id, field, sealed, ours) values (3, $1, $2, $3, true)
		on conflict (entity_type_id, id, field) do update set sealed = excluded.sealed, ours = true, updated_at = now()
		where $4 or not app.crm_secrets.ours`, contactID, code, sealed, replace)
	return err
}

// sendSecret: a KindCRMSecret job from before the numbers stayed here. Its number is kept as ours, unless one was
// typed since. Safe to run twice.
func (m *Module) sendSecret(ctx context.Context, payload json.RawMessage) error {
	var j secretJob
	if err := json.Unmarshal(payload, &j); err != nil {
		return err
	}
	if j.ContactID == 0 || (j.Field != admissionsNever["registrationNo"] && j.Field != admissionsNever["passportNo"]) {
		return errors.New("crm secret job: bad payload")
	}
	box, err := m.secretsBox()
	if err != nil {
		return err
	}
	if box == nil {
		return errors.New("crm secret job: CRM_TOKEN_KEY is not set, the number can't be opened")
	}
	plain, err := box.Open(j.Sealed, secretJobAD(j.ContactID, j.Field))
	if err != nil {
		return err
	}
	var newer bool // a later job for the same field: that one has the number
	if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.jobs where kind = $1 and failed_at is null
		and (payload->>'contactId')::bigint = $2 and payload->>'field' = $3 and (payload->>'at')::bigint > $4)`,
		KindCRMSecret, j.ContactID, j.Field, j.At).Scan(&newer); err != nil || newer {
		return err
	}
	return keepNumber(ctx, m.d.DB, j.ContactID, j.Field, box.Seal(plain, SecretAD(3, j.ContactID, j.Field)), false)
}
