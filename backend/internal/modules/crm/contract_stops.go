package crm

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// What stops a deal from entering its contract stage although every detail is filled in (contract_info.go): the
// contract would say something nobody has decided on, or something that is probably wrong. writeRecord refuses the move
// and the stage card lists the same stops, so the consultant sees them first.

// contractStop is one reason. About: the schools, questions or answers it is about.
type contractStop struct {
	Code  string   `json:"code"`
	About []string `json:"about"`
}

const (
	stopChoices    = "choices_pending" // the student chose schools in the app and nobody approved or declined them
	stopUnread     = "form_unread"     // the student sent the contract form and nobody checked it
	stopCorrection = "form_correction" // the student was asked to correct the contract form
	stopTwoNumbers = "two_numbers"     // the anket has another register or passport number than the contract
	stopVisaRisk   = "visa_risk"       // a stay or visa answer Bitrix24's own trigger stops at; a manager can go on
	stopNoPrice    = "no_price"        // the fee type, class or school has no price: the contract would say 0
)

var contractStopText = map[string]string{
	stopChoices:    "Сурагчийн сонгосон сургуулийг эхлээд зөвшөөрөх эсвэл буцаана уу",
	stopUnread:     "Сурагчийн илгээсэн гэрээний мэдээллийг эхлээд шалгаж батална уу",
	stopCorrection: "Сурагчаас засвар хүссэн. Хариуг хүлээх эсвэл мэдээллийг өөрөө засаж хадгална уу",
	stopTwoNumbers: "Анкет болон гэрээний дугаар зөрж байна. Зөв дугаарыг гэрээний мэдээлэлд бичиж хадгална уу",
	stopVisaRisk:   "Визний эрсдэлтэй хариулт байна. Менежер шалтгаан бичиж зөвшөөрнө",
	stopNoPrice:    "Үнэ тохируулаагүй тул гэрээ 0 дүнтэй гарах байсан. Тохиргоо → Үнэ хэсэгт үнийг оруулна уу",
}

func (s contractStop) err() error {
	msg := contractStopText[s.Code]
	if len(s.About) > 0 {
		msg += ": " + strings.Join(s.About, ", ")
	}
	return httpx.NewError(http.StatusConflict, s.Code, msg).With("about", s.About)
}

// contractRisks: the deal's stay and visa answers that need a manager's yes, as "question: answer".
func contractRisks(p *Portal, deal item) []string {
	var out []string
	for _, f := range contractFieldsOf(int(num(deal["categoryId"]))) {
		id := jsString(first(deal[f.Code]))
		if f.Code == "" || !slices.Contains(f.Risk, id) {
			continue
		}
		answer := id
		if d := p.Fields["2"][f.Code]; d != nil {
			for _, o := range d.Items {
				if o.ID == id {
					answer = o.Value
				}
			}
		}
		out = append(out, f.Label+": "+answer)
	}
	return out
}

// contractStops: every stop but the price (priceStop), which only a contract we make has.
func (m *Module) contractStops(ctx context.Context, p *Portal, deal item) ([]contractStop, error) {
	out := []contractStop{}
	cat := int(num(deal["categoryId"]))
	student, err := m.studentByContact(ctx, num(deal["contactId"]))
	if err != nil {
		return nil, err
	}
	if student != nil {
		if cat == 7 || cat == 9 { // the other contracts name no school
			choices, err := schoolChoicesOf(ctx, m.d.DB, student.ID, false)
			if err != nil {
				return nil, err
			}
			var names []string
			for _, c := range choices {
				if c.Status == "pending" {
					names = append(names, c.School.Name)
				}
			}
			if len(names) > 0 {
				out = append(out, contractStop{stopChoices, names})
			}
		}
		var status string
		if err := m.d.DB.QueryRow(ctx, `select status from app.advisor_forms where student_id = $1 and form_key = $2`,
			student.ID, contractForms[cat]).Scan(&status); err != nil && !db.IsNoRows(err) {
			return nil, err
		}
		switch status {
		case "submitted":
			out = append(out, contractStop{stopUnread, []string{}})
		case "correction":
			out = append(out, contractStop{stopCorrection, []string{}})
		}
		differ, err := m.numbersDiffer(ctx, p, student.ID, deal)
		if err != nil {
			return nil, err
		}
		if len(differ) > 0 {
			out = append(out, contractStop{stopTwoNumbers, differ})
		}
	}
	if risks := contractRisks(p, deal); len(risks) > 0 {
		out = append(out, contractStop{stopVisaRisk, risks})
	}
	return out, nil
}

func sameNumber(a, b string) bool {
	clean := func(s string) string { return strings.ToUpper(strings.Join(strings.Fields(s), "")) }
	return clean(a) == clean(b)
}

// numbersDiffer: the labels of the contract's register or passport number that the anket the student sent has otherwise.
func (m *Module) numbersDiffer(ctx context.Context, p *Portal, student string, deal item) ([]string, error) {
	var sent bool
	if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.advisor_forms where student_id = $1
		and form_key = 'admission_personal' and status in ('submitted', 'approved'))`, student).Scan(&sent); err != nil || !sent {
		return nil, err
	}
	anket, err := m.anketAnswers(ctx, student)
	if err != nil {
		return nil, err
	}
	got, err := m.contractValuesOf(ctx, p, deal, true)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range contractFieldsOf(int(num(deal["categoryId"]))) {
		if admissionsNever[f.Key] != "" && anket[f.Key] != "" && got[f.Key] != "" && !sameNumber(anket[f.Key], got[f.Key]) {
			out = append(out, f.Label)
		}
	}
	return out, nil
}

// checkContractStops refuses a move into the contract stage that a stop applies to. Only the visa risk can be passed:
// by a manager who writes why. The reason is returned for the change log.
func (m *Module) checkContractStops(ctx context.Context, p *Portal, deal item, persona Persona, reason string) (string, error) {
	stops, err := m.contractStops(ctx, p, deal)
	if err != nil {
		return "", err
	}
	why := ""
	for _, s := range stops {
		if s.Code == stopVisaRisk && IsManager(persona) && strings.TrimSpace(reason) != "" {
			why = strings.TrimSpace(reason)
			continue
		}
		return "", s.err()
	}
	return why, nil
}

// priceStop: the contract we would make for the deal has something without a price. nil when we don't make it.
func (m *Module) priceStop(ctx context.Context, p *Portal, deal item) (*contractStop, error) {
	stage := contractStages[int(num(deal["categoryId"]))]
	if !m.makesContract(ctx, 2, deal, stage) {
		return nil, nil
	}
	rules, err := m.priceRules(ctx, int(num(deal["categoryId"])))
	if err != nil {
		return nil, err
	}
	return m.unpriced(ctx, p, deal, feeFor(int(num(deal["categoryId"])), deal, rules)), nil
}

func (m *Module) unpriced(ctx context.Context, p *Portal, deal item, fee contractFee) *contractStop {
	if len(fee.Unpriced) == 0 {
		return nil
	}
	stop := contractStop{Code: stopNoPrice, About: []string{}}
	for _, code := range fee.Unpriced {
		name := m.printable(ctx, p, code, deal[code])
		if name == "" {
			name = jsString(first(deal[code]))
		}
		stop.About = append(stop.About, name)
	}
	return &stop
}

/* ───────────── one answer, two forms ───────────── */

// fromAnket: what the student's anket already says about a contract question, so they check it instead of typing it
// again. The anket asks for each parent apart: the contract's first number is the father's, or the mother's alone.
func fromAnket(anket map[string]string, key string) string {
	switch key {
	case "registrationNo", "passportNo", "email":
		return anket[key]
	case "address":
		return anket["addressMn"]
	case "parentPhone":
		if anket["fatherPhone"] != "" {
			return anket["fatherPhone"]
		}
		return anket["motherPhone"]
	case "parentPhone2":
		if anket["fatherPhone"] != "" {
			return anket["motherPhone"]
		}
	}
	return ""
}

// anketFromContract: the anket's personal questions the student already answered in a contract form, the other way round.
func (m *Module) anketFromContract(ctx context.Context, student string, sealed map[string]map[string][]string) (map[string][]string, error) {
	rows, err := m.d.DB.Query(ctx, `select form_key, answers from app.advisor_forms
		where student_id = $1 and form_key like 'contract\_%' order by updated_at`, student)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	var key string
	var answers map[string][]string
	_, err = pgx.ForEachRow(rows, []any{&key, &answers}, func() error {
		for _, from := range []map[string][]string{answers, sealed[key]} {
			for contract, anket := range map[string]string{"registrationNo": "registrationNo", "passportNo": "passportNo", "email": "email", "address": "addressMn"} {
				if len(from[contract]) > 0 {
					out[anket] = from[contract]
				}
			}
		}
		answers = nil
		return nil
	})
	return out, err
}

// sameNumbersInAnket puts a register or passport number saved for the contract into the anket the student already has,
// so the two never say different things.
func (m *Module) sameNumbersInAnket(ctx context.Context, tx pgx.Tx, student string, in map[string]string) error {
	var has bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from app.advisor_forms where student_id = $1 and form_key = 'admission_personal')`,
		student).Scan(&has); err != nil || !has {
		return err
	}
	now, err := m.anketAnswers(ctx, student)
	if err != nil {
		return err
	}
	changed := map[string]string{}
	for key := range admissionsNever {
		if in[key] != "" && !sameNumber(in[key], now[key]) {
			changed[key] = in[key]
		}
	}
	if len(changed) == 0 {
		return nil
	}
	return m.anketToForms(ctx, tx, student, 0, changed)
}

// staffAnswered puts what staff typed for the contract into the form the student sent, so both show the same. A form
// sent back for correction is settled by it: the consultant corrected it themselves.
func (m *Module) staffAnswered(ctx context.Context, contactID int64, form string, in map[string]string) error {
	student, err := m.studentByContact(ctx, contactID)
	if err != nil || student == nil || len(in) == 0 {
		return err
	}
	fields := []formQuestion{}
	for _, f := range contractFieldsOf(contractFormCat(form)) {
		fields = append(fields, formQuestion{Code: f.Key, Label: f.Label, Type: "string", Format: f.Format})
	}
	box, err := m.secretsBox()
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		answers := map[string][]string{}
		if err := tx.QueryRow(ctx, `select answers from app.advisor_forms where student_id = $1 and form_key = $2
			and status in ('submitted', 'correction', 'approved') for update`, student.ID, form).Scan(&answers); db.IsNoRows(err) {
			return nil
		} else if err != nil {
			return err
		}
		if box != nil {
			sealed := map[string][]string{}
			if _, err := openSealed(ctx, tx, box, adForm(student.ID, form), &sealed,
				`select sealed from app.advisor_forms_sealed where student_id = $1 and form_key = $2`, student.ID, form); err != nil {
				return err
			}
			for k, v := range sealed {
				answers[k] = v
			}
		}
		for k, v := range in {
			answers[k] = []string{v}
		}
		plain, seal, err := m.formAnswersToSave(ctx, student.ID, form, fields, answers)
		if err != nil {
			return err
		}
		who := actualFrom(ctx).AccountID
		if _, err := tx.Exec(ctx, `update app.advisor_forms set answers = $3, revision = revision + 1, updated_at = now(),
			feedback = case when status = 'correction' then '' else feedback end,
			reviewed_by = case when status = 'correction' then nullif($4, '')::uuid else reviewed_by end,
			status = case when status = 'correction' then 'approved' else status end
			where student_id = $1 and form_key = $2`, student.ID, form, plain, who); err != nil {
			return err
		}
		if seal != nil {
			if err := seal(tx); err != nil {
				return err
			}
		}
		return audit.Log(ctx, tx, who, "advisor_form.staff_edit", "advisor_form:"+student.ID+":"+form, nil)
	})
}
