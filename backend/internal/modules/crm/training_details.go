package crm

import (
	"cmp"
	"context"
	"maps"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// What the training centre's contract (template 63) needs and the training tables don't have: the student's register
// number and a parent's phone. They are the same answers as the "Гэрээний мэдээлэл" form of a training deal
// (contractForms[3]) and are kept there, so nobody is asked twice: a student who sent that form isn't asked again before
// signing, and what they type on the contract reaches the consultant as that form, sent.

const academyForm = "contract_academy"

// TrainingDetails: what we know, checked and as the contract prints it ("" = not known).
type TrainingDetails struct {
	RegistrationNo string
	ParentPhone    string
	Phone, Phone2  string // the student's own, never asked for this: their account's or what is on file
	// Again: the consultant sent the form back, so the student has to check the two before they can sign.
	Again bool
}

// Complete: enough for the contract.
func (d TrainingDetails) Complete() bool {
	return d.RegistrationNo != "" && d.ParentPhone != "" && !d.Again
}

// detail is a value as the contract prints it, "" when it isn't one.
func detail(format, v string) string {
	v, err := CheckFieldValue(format, v)
	if err != nil {
		return ""
	}
	return v
}

// TrainingDetails reads them from where the student or staff gave them last: the form, then the student's contact and
// their parents' company, then the anket, then the parent invited in the app. The student reads them in the contract
// before signing. Bitrix24 being down is not an error: the student is asked then.
func (m *Module) TrainingDetails(ctx context.Context, student string) (TrainingDetails, error) {
	var out TrainingDetails
	answers, status, err := m.academyAnswers(ctx, m.d.DB, student, false)
	if err != nil {
		return out, err
	}
	out.Again = status == "correction"
	var phone string
	if err := m.d.DB.QueryRow(ctx, `select coalesce(phone, '') from app.accounts where id = $1`, student).Scan(&phone); err != nil {
		return out, err
	}
	out.Phone = detail("phone", phone)
	fill := func(from map[string]string) {
		out.RegistrationNo = cmp.Or(out.RegistrationNo, detail("register", from["registrationNo"]))
		out.ParentPhone = cmp.Or(out.ParentPhone, detail("phone", from["parentPhone"]))
		out.Phone = cmp.Or(out.Phone, detail("phone", from["phone"]))
		out.Phone2 = cmp.Or(out.Phone2, detail("phone", from["phone2"]))
	}
	known := func() bool { return out.RegistrationNo != "" && out.ParentPhone != "" && out.Phone != "" }
	if fill(oneEach(answers)); known() {
		return out, nil
	}

	if contact, deal, err := m.academyDeal(ctx, student); err != nil {
		return out, err
	} else if contact != 0 {
		got, err := m.contractValuesOf(ctx, m.portalNow(ctx, false).Portal, deal, true)
		if err != nil {
			logWarn(ctx, "crm: training contract: details not read", err)
		}
		if fill(got); known() {
			return out, nil
		}
	}

	anket, err := m.anketAnswers(ctx, student)
	if err != nil {
		return out, err
	}
	fill(map[string]string{"registrationNo": fromAnket(anket, "registrationNo"), "parentPhone": fromAnket(anket, "parentPhone")})
	if out.ParentPhone == "" {
		err := m.d.DB.QueryRow(ctx, `select phone from app.guardian_links where student_id = $1 and status <> 'revoked'
			order by (status = 'active') desc, created_at limit 1`, student).Scan(&phone)
		if err != nil && !db.IsNoRows(err) {
			return out, err
		}
		out.ParentPhone = detail("phone", phone)
	}
	return out, nil
}

// SaveTrainingDetails keeps what the student typed on the contract screen as their training deal's form, sent: the
// consultant checks it as any other (a to-do, an approval that writes it to the contact).
func (m *Module) SaveTrainingDetails(ctx context.Context, student, registrationNo, parentPhone string) error {
	in := map[string]string{"registrationNo": strings.TrimSpace(registrationNo), "parentPhone": strings.TrimSpace(parentPhone)}
	for _, key := range []string{"registrationNo", "parentPhone"} {
		if in[key] == "" {
			return httpx.NewError(http.StatusUnprocessableEntity, "invalid_answer", contractLabel(key))
		}
	}
	// None of a training contract's questions is a deal list, so the portal's options aren't needed.
	checked, err := checkContractAnswers(&Portal{}, 3, in)
	if err != nil {
		return err
	}
	var lastName, firstName, phone string
	if err := m.d.DB.QueryRow(ctx, `select s.last_name, s.first_name, coalesce(a.phone, '')
		from app.students s join app.accounts a on a.id = s.account_id where s.account_id = $1`, student).Scan(&lastName, &firstName, &phone); err != nil {
		return err
	}
	_, deal, err := m.academyDeal(ctx, student)
	if err != nil {
		return err
	}
	todo := m.formTodo(ctx, student, advisorForm{Key: academyForm, Title: "Гэрээний мэдээлэл", contract: &contractAsk{deal: num(deal["id"])}})
	fields := []formQuestion{}
	for _, f := range contractFieldsOf(3) {
		fields = append(fields, formQuestion{Code: f.Key, Label: f.Label, Type: "string", Format: f.Format})
	}
	return pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		// The row first, so two saves at once wait for each other.
		if _, err := tx.Exec(ctx, `insert into app.advisor_forms (student_id, form_key, answers, status) values ($1, $2, '{}', 'draft')
			on conflict do nothing`, student, academyForm); err != nil {
			return err
		}
		before, status, err := m.academyAnswers(ctx, tx, student, true)
		if err != nil {
			return err
		}
		answers := maps.Clone(before)
		for key, v := range checked {
			answers[key] = []string{v}
		}
		// The rest of the form as the app knows it, so the consultant doesn't get it half empty.
		for key, v := range map[string]string{"lastName": strings.TrimSpace(lastName), "firstName": strings.TrimSpace(firstName), "phone": detail("phone", phone)} {
			if len(answers[key]) == 0 && v != "" {
				answers[key] = []string{v}
			}
		}
		if (status == "submitted" || status == "approved") && maps.EqualFunc(before, answers, func(a, b []string) bool { return anketText(a) == anketText(b) }) {
			return nil // nothing new for the consultant to check
		}
		plain, seal, err := m.formAnswersToSave(ctx, student, academyForm, fields, answers)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update app.advisor_forms set answers = $3, status = 'submitted', feedback = '', revision = revision + 1, updated_at = now()
			where student_id = $1 and form_key = $2`, student, academyForm, plain); err != nil {
			return err
		}
		if seal != nil {
			if err := seal(tx); err != nil {
				return err
			}
		}
		if err := todo(tx); err != nil {
			return err
		}
		return audit.Log(ctx, tx, student, "advisor_form.submitted", "advisor_form:"+student+":"+academyForm, nil) // never the answers
	})
}

func contractLabel(key string) string {
	for _, f := range contractFields {
		if f.Key == key {
			return f.Label
		}
	}
	return key
}

// academyAnswers: the form's answers so far, the sealed ones too, and its status ("" = never opened).
func (m *Module) academyAnswers(ctx context.Context, q oneRow, student string, lock bool) (map[string][]string, string, error) {
	answers, status := map[string][]string{}, ""
	sql := `select answers, status from app.advisor_forms where student_id = $1 and form_key = $2`
	if lock {
		sql += ` for update`
	}
	if err := q.QueryRow(ctx, sql, student, academyForm).Scan(&answers, &status); db.IsNoRows(err) {
		return map[string][]string{}, "", nil
	} else if err != nil {
		return nil, "", err
	}
	if answers == nil {
		answers = map[string][]string{}
	}
	box, err := m.secretsBox()
	if err != nil || box == nil {
		return answers, status, err
	}
	sealed := map[string][]string{}
	if _, err := openSealed(ctx, q, box, adForm(student, academyForm), &sealed,
		`select sealed from app.advisor_forms_sealed where student_id = $1 and form_key = $2`, student, academyForm); err != nil {
		return nil, "", err
	}
	maps.Copy(answers, sealed)
	return answers, status, nil
}

// academyDeal: the student's contact (0 without one) and their newest training deal. Without a deal, or while Bitrix24
// can't be read, the deal has only the contact.
func (m *Module) academyDeal(ctx context.Context, student string) (int64, item, error) {
	var contact int64
	if err := m.d.DB.QueryRow(ctx, `select coalesce(bitrix_contact_id, 0) from app.students where account_id = $1`, student).Scan(&contact); err != nil {
		return 0, nil, err
	}
	deal := item{"contactId": contact, "categoryId": 3}
	if contact == 0 || !m.d.Bitrix.Configured() {
		return 0, deal, nil
	}
	deals, err := m.contactItems(ctx, m.own(ctx, 2), 2, contact, 0, map[string]any{"categoryId": 3}, []string{"id", "title", "categoryId", "contactId", "companyId"}, 50)
	if err != nil {
		logWarn(ctx, "crm: training contract: the deal not read", err)
		return contact, deal, nil
	}
	for _, d := range deals {
		if num(d["id"]) > num(deal["id"]) {
			deal = d
		}
	}
	return contact, deal, nil
}
