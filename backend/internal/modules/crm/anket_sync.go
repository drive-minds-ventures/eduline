package crm

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

// The student's anket (the app's "admission_<section>" forms, advisor_forms.go) and the admissions details on their
// university items (the card's "Элсэлтийн мэдээлэл" pop-up, app.crm_extras 'admissions') are one set of answers, kept
// in step both ways (Cyberio, 21 Dec):
//   - the student sends a section from the app: what they filled in (or cleared) goes into the pop-up of each of their
//     university items (Seoul and Mongolia);
//   - a consultant changes a shared field in the pop-up: the student's form in the app shows it, and so do the
//     student's other university items.
//
// Only the fields shared by all of a student's universities: not the per-university ones, not portal passwords. A
// draft the student hasn't sent stays theirs. This is the consultants' own working copy: no robot or Bitrix24 field
// reads it, and nothing a student types here reaches a contract (secret_writes.go takes only what a consultant types
// in the pop-up).

// KindAnketToItems copies a student's anket answers into the admissions details of their university items.
const KindAnketToItems = "crm.anket_to_items"

// anketSections: the pop-up's sections the app's anket asks (admissionsForms).
var anketSections = []string{"personal", "education", "family", "language", "finance", "history"}

// anketForm: the app form an admissions key is asked in, or "" when the key isn't shared with the app.
func anketForm(key string) string {
	d := admissionsDef(key)
	if d == nil || d.PerItem || d.Sensitive == "credentials" || !slices.Contains(anketSections, d.Section) {
		return ""
	}
	return "admission_" + d.Section
}

func anketFormKeys() []string {
	out := make([]string, 0, len(anketSections))
	for _, s := range anketSections {
		out = append(out, "admission_"+s)
	}
	return out
}

// anketText: a form answer as the pop-up keeps it (one text).
func anketText(v []string) string {
	var parts []string
	for _, x := range v {
		if x = strings.TrimSpace(x); x != "" {
			parts = append(parts, x)
		}
	}
	return strings.Join(parts, ", ")
}

// anketJob: whose answers, which keys, and who changed them (for the change log). Skip is the item the change was
// typed on (it has them already). The values themselves are read when the job runs, never kept in the queue: some
// are identity numbers, kept sealed.
type anketJob struct {
	Student string   `json:"student"`
	Keys    []string `json:"keys"`
	Skip    int64    `json:"skip,omitempty"`
	By      string   `json:"by"`
	ByName  string   `json:"byName"`
}

// studentSent: the keys of a section the student just sent that go into the pop-up: what they filled in, and what they
// cleared that was filled before. A blank they never filled leaves the consultant's value alone.
func studentSent(form string, before, after map[string][]string) []string {
	var keys []string
	for _, d := range rules.Admissions {
		if anketForm(d.Key) != form {
			continue
		}
		if anketText(after[d.Key]) != "" || anketText(before[d.Key]) != "" {
			keys = append(keys, d.Key)
		}
	}
	return keys
}

// anketChangedByStaff: the shared keys a consultant changed in the pop-up, with their new values.
func anketChangedByStaff(before map[string]any, in map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range in {
		if anketForm(k) != "" && strings.TrimSpace(v) != strings.TrimSpace(jsString(before[k])) {
			out[k] = strings.TrimSpace(v)
		}
	}
	return out
}

// anketToForms puts what a consultant typed in the pop-up into the student's forms, in the transaction that saves
// the pop-up, and books the copy to their other university items. A form the student hasn't opened yet starts as a
// draft holding the consultant's answers; one they've sent keeps its status (its review goes on as before).
func (m *Module) anketToForms(ctx context.Context, tx pgx.Tx, student string, skip int64, values map[string]string) error {
	byForm := map[string]map[string]string{}
	for k, v := range values {
		f := anketForm(k)
		if byForm[f] == nil {
			byForm[f] = map[string]string{}
		}
		byForm[f][k] = v
	}
	box, err := m.secretsBox()
	if err != nil {
		return err
	}
	a := actualFrom(ctx)
	for _, form := range sortedKeys(byForm) {
		fields, err := m.formFields(ctx, form)
		if err != nil {
			return err
		}
		answers := map[string][]string{}
		exists := true
		if err := tx.QueryRow(ctx, `select answers from app.advisor_forms where student_id = $1 and form_key = $2 for update`,
			student, form).Scan(&answers); db.IsNoRows(err) {
			exists = false
		} else if err != nil {
			return err
		}
		if answers == nil {
			answers = map[string][]string{}
		}
		if exists && box != nil {
			sealed := map[string][]string{}
			if _, err := openSealed(ctx, tx, box, adForm(student, form), &sealed,
				`select sealed from app.advisor_forms_sealed where student_id = $1 and form_key = $2`, student, form); err != nil {
				return err
			}
			for k, v := range sealed {
				answers[k] = v
			}
		}
		for k, v := range byForm[form] {
			if v == "" {
				delete(answers, k)
			} else {
				answers[k] = []string{v}
			}
		}
		plain, seal, err := m.formAnswersToSave(ctx, student, form, fields, answers)
		if err != nil {
			return err
		}
		if exists {
			// A new revision: a student editing the form at this moment is asked to open it again.
			_, err = tx.Exec(ctx, `update app.advisor_forms set answers = $3, revision = revision + 1, updated_at = now()
				where student_id = $1 and form_key = $2`, student, form, plain)
		} else {
			_, err = tx.Exec(ctx, `insert into app.advisor_forms (student_id, form_key, answers, status) values ($1, $2, $3, 'draft')`,
				student, form, plain)
		}
		if err != nil {
			return err
		}
		if seal != nil {
			if err := seal(tx); err != nil {
				return err
			}
		}
		// Never the answers themselves in the audit log.
		if err := audit.Log(ctx, tx, a.AccountID, "advisor_form.staff_edit", "advisor_form:"+student+":"+form, nil); err != nil {
			return err
		}
	}
	by := a.Name
	if by == "" {
		by = a.Email
	}
	return jobs.EnqueueTx(ctx, tx, KindAnketToItems, anketJob{Student: student, Keys: sortedKeys(values), Skip: skip, By: a.AccountID, ByName: by})
}

// anketAnswers: the student's anket answers by admissions key, sealed ones included, whatever each form's status.
func (m *Module) anketAnswers(ctx context.Context, student string) (map[string]string, error) {
	rows, err := m.d.DB.Query(ctx, `select form_key, answers from app.advisor_forms where student_id = $1 and form_key = any($2)`,
		student, anketFormKeys())
	if err != nil {
		return nil, err
	}
	byForm := map[string]map[string][]string{}
	for rows.Next() {
		var form string
		var a map[string][]string
		if err := rows.Scan(&form, &a); err != nil {
			rows.Close()
			return nil, err
		}
		byForm[form] = a
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sealed, err := m.sealedFormAnswers(ctx, student)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for form, a := range byForm {
		for k, v := range sealed[form] {
			if a == nil {
				a = map[string][]string{}
			}
			a[k] = v
		}
		for code, v := range a {
			if anketForm(code) == form {
				out[code] = anketText(v)
			}
		}
	}
	return out, nil
}

// anketToItems (the job): the job's keys, as the student's forms hold them now, into the admissions details of each of
// the student's university items. Running it twice changes nothing more.
func (m *Module) anketToItems(ctx context.Context, raw json.RawMessage) error {
	var j anketJob
	if err := json.Unmarshal(raw, &j); err != nil {
		return err
	}
	var contact *int64
	if err := m.d.DB.QueryRow(ctx, `select bitrix_contact_id from app.students where account_id = $1`, j.Student).Scan(&contact); db.IsNoRows(err) {
		return nil
	} else if err != nil {
		return err
	}
	if contact == nil || len(j.Keys) == 0 {
		return nil
	}
	answers, err := m.anketAnswers(ctx, j.Student)
	if err != nil {
		return err
	}
	ctx = context.WithValue(ctx, ctxKey{}, who{actual: Actual{AccountID: j.By, Name: j.ByName}})
	items, err := m.contactItems(ctx, m.own(ctx, spa()), spa(), *contact, 0, nil, []string{"id", "title", "categoryId"}, 100)
	if err != nil {
		return err
	}
	for _, it := range items {
		id := num(it["id"])
		cat := int(num(it["categoryId"]))
		if id == 0 || id == j.Skip || (cat != rules.KR.SPA["KR"] && cat != rules.KR.SPA["MN"]) {
			continue
		}
		err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
			ex, err := m.readExtras(ctx, spa(), id)
			if err != nil {
				return err
			}
			cur := stripMeta(ex["admissions"])
			var changes []Change
			for _, k := range j.Keys {
				if anketForm(k) == "" {
					continue
				}
				v, old := answers[k], strings.TrimSpace(jsString(cur[k]))
				if v == old {
					continue
				}
				c := Change{Code: "ADM." + k, Label: k, Before: old, After: v}
				if d := admissionsDef(k); d != nil {
					c.Label = d.Label
					if d.Sensitive != "" {
						c.Before, c.After = "•••", "•••"
					}
				}
				changes = append(changes, c)
				if v == "" {
					delete(cur, k)
				} else {
					cur[k] = v
				}
			}
			if len(changes) == 0 {
				return nil
			}
			if err := m.putAdmissions(ctx, tx, spa(), id, cur); err != nil {
				return err
			}
			return m.logTx(ctx, tx, "extra", spa(), id, LogData{Title: str(it["title"]), Changes: changes, Via: "app"})
		})
		if err != nil {
			return err
		}
	}
	return nil
}
