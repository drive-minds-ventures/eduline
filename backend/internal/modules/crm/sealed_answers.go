package crm

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/sealbox"
)

// Identity numbers people type in our app (passport, register and residence card numbers, the passport's expiry) are
// kept sealed apart from the plain answers they belong to, with the CRM_TOKEN_KEY box (secrets.go):
//   - a Seoul university item's admissions details: app.crm_extras_sealed beside app.crm_extras 'admissions';
//   - a student's form answers: app.advisor_forms_sealed beside app.advisor_forms.answers.
//
// Reads put them back for whoever could see them before, so nothing changes on screen. Without the key they stay in
// the plain answers. Values saved before this are moved once by the KindSealBacklog job.

// KindSealBacklog moves identity numbers still kept in plain answers into the sealed tables. Safe to run again.
const KindSealBacklog = "crm.seal_backlog"

func adAdmissions(et int, id int64) []byte {
	return fmt.Appendf(nil, "crm_extras_sealed/%d/%d", et, id)
}

func adForm(student, key string) []byte {
	return fmt.Appendf(nil, "advisor_forms_sealed/%s/%s", student, key)
}

type oneRow interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// openSealed reads one sealed row into v; false when there is none.
func openSealed(ctx context.Context, q oneRow, box *sealbox.Box, ad []byte, v any, sql string, args ...any) (bool, error) {
	var sealed []byte
	if err := q.QueryRow(ctx, sql, args...).Scan(&sealed); err != nil {
		if db.IsNoRows(err) {
			return false, nil
		}
		return false, err
	}
	plain, err := box.Open(sealed, ad)
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal(plain, v)
}

/* ───────────── admissions details ───────────── */

// identityAdmission: an admissions key kept sealed.
func identityAdmission(key string) bool {
	d := admissionsDef(key)
	return d != nil && d.Sensitive == "identity"
}

func identityAdmissionKeys() []string {
	var out []string
	for _, d := range rules.Admissions {
		if d.Sensitive == "identity" {
			out = append(out, d.Key)
		}
	}
	return out
}

// putAdmissions saves an item's admissions details (nil deletes them), the identity fields sealed apart.
func (m *Module) putAdmissions(ctx context.Context, q execer, et int, id int64, value map[string]any) error {
	box, err := m.secretsBox()
	if err != nil {
		return err
	}
	if box == nil {
		if value == nil {
			return putExtraQ(ctx, q, et, id, "admissions", nil)
		}
		return putExtraQ(ctx, q, et, id, "admissions", value)
	}
	plain, secret := map[string]any{}, map[string]any{}
	for k, v := range value {
		if identityAdmission(k) {
			if jsString(v) != "" {
				secret[k] = v
			}
		} else {
			plain[k] = v
		}
	}
	if err := sealAdmissions(ctx, q, box, et, id, secret); err != nil {
		return err
	}
	if value == nil {
		return putExtraQ(ctx, q, et, id, "admissions", nil)
	}
	return putExtraQ(ctx, q, et, id, "admissions", plain)
}

func sealAdmissions(ctx context.Context, q execer, box *sealbox.Box, et int, id int64, secret map[string]any) error {
	if len(secret) == 0 {
		_, err := q.Exec(ctx, `delete from app.crm_extras_sealed where entity_type_id = $1 and item_id = $2`, et, id)
		return err
	}
	raw, err := json.Marshal(secret)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `insert into app.crm_extras_sealed (entity_type_id, item_id, sealed) values ($1, $2, $3)
		on conflict (entity_type_id, item_id) do update set sealed = excluded.sealed, updated_at = now()`,
		et, id, box.Seal(raw, adAdmissions(et, id)))
	return err
}

// withSealedAdmissions puts an item's sealed identity fields back into its admissions details.
func (m *Module) withSealedAdmissions(ctx context.Context, et int, id int64, adm map[string]any) error {
	box, err := m.secretsBox()
	if box == nil || err != nil || adm == nil {
		return err
	}
	var secret map[string]any
	if _, err := openSealed(ctx, m.d.DB, box, adAdmissions(et, id), &secret,
		`select sealed from app.crm_extras_sealed where entity_type_id = $1 and item_id = $2`, et, id); err != nil {
		return err
	}
	for k, v := range secret {
		adm[k] = v
	}
	return nil
}

/* ───────────── student forms ───────────── */

// formGroup: the sensitive group of a form question.
func formGroup(q formQuestion) string {
	group := SensitiveGroup(q.Code, q.Label, q.Type)
	switch q.Format {
	case "passport", "arc", "register":
		group = "identity"
	case "bank_account":
		group = "financial"
	}
	if strings.Contains(strings.ToLower(q.Label), "банк") {
		group = "financial"
	}
	if d := admissionsDef(q.Code); d != nil && d.Sensitive != "" {
		group = d.Sensitive
	}
	return group
}

// splitAnswers: the identity answers come out of the plain ones.
func splitAnswers(fields []formQuestion, answers map[string][]string) (plain, secret map[string][]string) {
	plain, secret = map[string][]string{}, map[string][]string{}
	for code, v := range answers {
		i := slices.IndexFunc(fields, func(q formQuestion) bool { return q.Code == code })
		if i >= 0 && formGroup(fields[i]) == "identity" {
			secret[code] = v
		} else {
			plain[code] = v
		}
	}
	return plain, secret
}

// formAnswersToSave: what goes into app.advisor_forms.answers, and the step (run after it, in its transaction) that
// keeps the identity answers sealed.
func (m *Module) formAnswersToSave(ctx context.Context, student, key string, fields []formQuestion, answers map[string][]string) (map[string][]string, func(pgx.Tx) error, error) {
	box, err := m.secretsBox()
	if err != nil || box == nil {
		return answers, nil, err
	}
	plain, secret := splitAnswers(fields, answers)
	return plain, func(tx pgx.Tx) error { return sealForm(ctx, tx, box, student, key, secret) }, nil
}

func sealForm(ctx context.Context, q execer, box *sealbox.Box, student, key string, secret map[string][]string) error {
	if len(secret) == 0 {
		_, err := q.Exec(ctx, `delete from app.advisor_forms_sealed where student_id = $1 and form_key = $2`, student, key)
		return err
	}
	raw, err := json.Marshal(secret)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `insert into app.advisor_forms_sealed (student_id, form_key, sealed) values ($1, $2, $3)
		on conflict (student_id, form_key) do update set sealed = excluded.sealed, updated_at = now()`,
		student, key, box.Seal(raw, adForm(student, key)))
	return err
}

// sealedFormAnswers: a student's sealed answers by form key (nil without the key).
func (m *Module) sealedFormAnswers(ctx context.Context, student string) (map[string]map[string][]string, error) {
	box, err := m.secretsBox()
	if box == nil || err != nil {
		return nil, err
	}
	rows, err := m.d.DB.Query(ctx, `select form_key, sealed from app.advisor_forms_sealed where student_id = $1`, student)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string][]string{}
	for rows.Next() {
		var key string
		var sealed []byte
		if err := rows.Scan(&key, &sealed); err != nil {
			return nil, err
		}
		plain, err := box.Open(sealed, adForm(student, key))
		if err != nil {
			return nil, err
		}
		var a map[string][]string
		if err := json.Unmarshal(plain, &a); err != nil {
			return nil, err
		}
		out[key] = a
	}
	return out, rows.Err()
}

/* ───────────── moving what was saved before ───────────── */

// queueSealBacklog books the move at start when there is a key (it finds nothing to do once done).
func (m *Module) queueSealBacklog(q *jobs.Queue) {
	if m.d.Config.CRMTokenKey == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := q.Enqueue(ctx, KindSealBacklog, struct{}{}); err != nil {
		slog.Warn("crm: moving identity numbers into sealed storage not scheduled", "err", err)
	}
}

func (m *Module) sealBacklog(ctx context.Context, _ json.RawMessage) error {
	box, err := m.secretsBox()
	if box == nil || err != nil {
		return err
	}
	if err := m.sealAdmissionsBacklog(ctx, box); err != nil {
		return err
	}
	return m.sealFormsBacklog(ctx, box)
}

func (m *Module) sealAdmissionsBacklog(ctx context.Context, box *sealbox.Box) error {
	keys := identityAdmissionKeys()
	type row struct {
		et int
		id int64
	}
	rows, err := m.d.DB.Query(ctx, `select entity_type_id, item_id from app.crm_extras where key = 'admissions' and value ?| $1`, keys)
	if err != nil {
		return err
	}
	todo, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		return x, r.Scan(&x.et, &x.id)
	})
	if err != nil {
		return err
	}
	for _, x := range todo {
		err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
			var plain map[string]any
			if err := tx.QueryRow(ctx, `select value from app.crm_extras where entity_type_id = $1 and item_id = $2 and key = 'admissions' for update`,
				x.et, x.id).Scan(&plain); err != nil {
				return err
			}
			secret := map[string]any{}
			if _, err := openSealed(ctx, tx, box, adAdmissions(x.et, x.id), &secret,
				`select sealed from app.crm_extras_sealed where entity_type_id = $1 and item_id = $2`, x.et, x.id); err != nil {
				return err
			}
			for _, k := range keys {
				if _, sealed := secret[k]; !sealed && jsString(plain[k]) != "" {
					secret[k] = plain[k] // what's sealed is newer than a value left in plain text
				}
			}
			if err := sealAdmissions(ctx, tx, box, x.et, x.id, secret); err != nil {
				return err
			}
			// updated_by and updated_at stay: nobody changed the details.
			_, err := tx.Exec(ctx, `update app.crm_extras set value = value - $3::text[] where entity_type_id = $1 and item_id = $2 and key = 'admissions'`,
				x.et, x.id, keys)
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (m *Module) sealFormsBacklog(ctx context.Context, box *sealbox.Box) error {
	type row struct{ student, key string }
	rows, err := m.d.DB.Query(ctx, `select student_id::text, form_key from app.advisor_forms where answers <> '{}'`)
	if err != nil {
		return err
	}
	todo, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		return x, r.Scan(&x.student, &x.key)
	})
	if err != nil {
		return err
	}
	fieldsOf := map[string][]formQuestion{}
	for _, x := range todo {
		fields, ok := fieldsOf[x.key]
		if !ok {
			if fields, err = m.formFields(ctx, x.key); err != nil {
				return err
			}
			fieldsOf[x.key] = fields
		}
		err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
			var answers map[string][]string
			if err := tx.QueryRow(ctx, `select answers from app.advisor_forms where student_id = $1 and form_key = $2 for update`,
				x.student, x.key).Scan(&answers); err != nil {
				return err
			}
			plain, secret := splitAnswers(fields, answers)
			if len(secret) == 0 {
				return nil
			}
			sealed := map[string][]string{}
			if _, err := openSealed(ctx, tx, box, adForm(x.student, x.key), &sealed,
				`select sealed from app.advisor_forms_sealed where student_id = $1 and form_key = $2`, x.student, x.key); err != nil {
				return err
			}
			for k, v := range secret {
				if _, ok := sealed[k]; !ok {
					sealed[k] = v
				}
			}
			if err := sealForm(ctx, tx, box, x.student, x.key, sealed); err != nil {
				return err
			}
			// Status, revision and updated_at stay: the student changed nothing.
			_, err := tx.Exec(ctx, `update app.advisor_forms set answers = $3 where student_id = $1 and form_key = $2`, x.student, x.key, plain)
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// formFields: a form's questions by its key (admission_portal_<choice> is the portal form for one school).
func (m *Module) formFields(ctx context.Context, key string) ([]formQuestion, error) {
	for _, f := range admissionsForms() {
		if f.Key == key || strings.HasPrefix(key, f.Key+"_") {
			return f.Fields, nil
		}
	}
	rows, err := m.d.DB.Query(ctx, `select code, label, type, format from app.application_form_fields where form_key = $1`, key)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (formQuestion, error) {
		var q formQuestion
		return q, r.Scan(&q.Code, &q.Label, &q.Type, &q.Format)
	})
}
