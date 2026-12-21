package crm

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

// The register and passport numbers someone types in our app: the admissions details on a Seoul university item
// (passportNo, registrationNo; a student's approved answers reach them there too, admissionAnswers.ts). They are the
// contact's Never fields, so a new number is kept sealed in app.crm_secrets for the contracts and sent on to
// Bitrix24 by a job (KindCRMSecret), whose payload holds the number sealed too. Nothing here shows them back.

// KindCRMSecret sends one sealed Never field to the Bitrix24 contact. Payload: secretJob.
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
	At        int64  `json:"at"`     // when it was typed (Unix ns): an older job never overwrites a newer number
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

// saveWithNever runs save and keeps the contact's changed Never fields in one transaction, then Bitrix24 hears of
// them. Without CRM_TOKEN_KEY nothing can be kept sealed, so Bitrix24 is told first, directly.
func (m *Module) saveWithNever(ctx context.Context, contactID int64, never map[string]string, save func(pgx.Tx) error) error {
	if contactID == 0 || len(never) == 0 {
		return pgx.BeginFunc(ctx, m.d.DB, save)
	}
	box, err := m.secretsBox()
	if err != nil {
		return err
	}
	if box == nil {
		if !m.d.Bitrix.WriteEnabled() {
			return errWritesOff
		}
		fields := map[string]any{}
		for code, v := range never {
			fields[code] = v
		}
		if err := m.d.Bitrix.Call(ctx, "crm.contact.update", map[string]any{"id": contactID, "fields": fields}, nil); err != nil {
			return bitrixErr(err)
		}
		return pgx.BeginFunc(ctx, m.d.DB, save)
	}
	at := time.Now().UnixNano()
	return pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := save(tx); err != nil {
			return err
		}
		for _, code := range sortedKeys(never) {
			v := never[code]
			plain, err := json.Marshal(v)
			if err != nil {
				return err
			}
			if v == "" {
				_, err = tx.Exec(ctx, `delete from app.crm_secrets where entity_type_id = 3 and id = $1 and field = $2`, contactID, code)
			} else {
				_, err = tx.Exec(ctx, `insert into app.crm_secrets (entity_type_id, id, field, sealed) values (3, $1, $2, $3)
					on conflict (entity_type_id, id, field) do update set sealed = excluded.sealed, updated_at = now()`,
					contactID, code, box.Seal(plain, SecretAD(3, contactID, code)))
			}
			if err != nil {
				return err
			}
			job := secretJob{ContactID: contactID, Field: code, Sealed: box.Seal(plain, secretJobAD(contactID, code)), At: at}
			if err := jobs.EnqueueTx(ctx, tx, KindCRMSecret, job); err != nil {
				return err
			}
		}
		return nil
	})
}

// sendSecret: the KindCRMSecret job. Safe to run twice (it sets the same value), and skipped when a newer number for
// the same field was typed since: that job sends it.
func (m *Module) sendSecret(ctx context.Context, payload json.RawMessage) error {
	var j secretJob
	if err := json.Unmarshal(payload, &j); err != nil {
		return err
	}
	if j.ContactID == 0 || (j.Field != admissionsNever["registrationNo"] && j.Field != admissionsNever["passportNo"]) {
		return errors.New("crm secret job: bad payload")
	}
	var newer bool
	if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.jobs where kind = $1 and failed_at is null
		and (payload->>'contactId')::bigint = $2 and payload->>'field' = $3 and (payload->>'at')::bigint > $4)`,
		KindCRMSecret, j.ContactID, j.Field, j.At).Scan(&newer); err != nil {
		return err
	}
	if newer {
		return nil
	}
	if !m.d.Bitrix.WriteEnabled() {
		slog.WarnContext(ctx, "crm: a register or passport number was not sent to Bitrix24: writes are off", "contact", j.ContactID)
		return nil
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
	var v string
	if err := json.Unmarshal(plain, &v); err != nil {
		return err
	}
	return m.d.Bitrix.Call(ctx, "crm.contact.update", map[string]any{"id": j.ContactID, "fields": map[string]any{j.Field: v}}, nil)
}
