package crm

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type formCondition struct {
	Code  string `json:"code"`
	Value string `json:"value"`
}

type formQuestion struct {
	ShowIf   *formCondition `json:"showIf,omitempty"`
	Required bool           `json:"required,omitempty"`
	Code     string         `json:"code"`
	Label    string         `json:"label"`
	Type     string         `json:"type"`
	Format   string         `json:"format"`
	Options  []string       `json:"options"`
}
type advisorForm struct {
	Key       string              `json:"key"`
	Title     string              `json:"title"`
	Status    string              `json:"status"`
	Revision  int                 `json:"revision"`
	Feedback  string              `json:"feedback"`
	Answers   map[string][]string `json:"answers"`
	Fields    []formQuestion      `json:"fields"`
	CanReview bool                `json:"canReview"`
	contract  *contractAsk        // a contract form: its deal and what is on file (contract_info.go)
}

// The registration number and dates of the per-university section are staff's to fill in: Eduline registers the student
// and knows them first, and the student sees them on their application (registration.go). Its form is only for the
// answers students sent while they were still asked (formsFor).
func admissionsForms() []advisorForm {
	var out []advisorForm
	for _, d := range rules.Admissions {
		if d.Section == "portal" {
			if !d.PerItem || d.Sensitive != "" || !slices.Contains([]string{"applicationNo", "appliedAt", "interviewAt", "examAt", "resultAt"}, d.Key) {
				continue
			}
		} else if d.PerItem || d.Sensitive == "credentials" || !slices.Contains([]string{"personal", "education", "family", "language", "finance", "history"}, d.Section) {
			continue
		}
		key := "admission_" + d.Section
		i := slices.IndexFunc(out, func(f advisorForm) bool { return f.Key == key })
		if i < 0 {
			i = len(out)
			title := d.Title
			if d.Section == "portal" {
				title = "Сургуулийн онлайн бүртгэл"
			}
			out = append(out, advisorForm{Key: key, Title: title})
		}
		kind := "string"
		if len(d.Options) > 0 {
			kind = "select"
		} else if d.Type == "date" || d.Type == "datetime" {
			kind = "date"
		}
		out[i].Fields = append(out[i].Fields, formQuestion{Code: d.Key, Label: d.Label, Type: kind, Options: d.Options,
			Required: d.Required, Format: anketFormat(d)})
	}
	return out
}

// anketFormat: how an anket answer is checked (field_formats.go).
func anketFormat(d admissionsField) string {
	switch d.Key {
	case "passportNo":
		return "passport"
	case "arcNo":
		return "arc"
	case "registrationNo":
		return "register"
	}
	if d.Type == "phone" || d.Type == "email" {
		return d.Type
	}
	return ""
}

// lenient: an anket's questions as app builds from before the checks may answer them. They send no "strict", and
// what they could send before must still be accepted (AGENTS.md, "Old app versions"): staff see the gaps and ask.
func lenient(key string, fields []formQuestion) []formQuestion {
	if !strings.HasPrefix(key, "admission_") {
		return fields
	}
	out := slices.Clone(fields)
	for i := range out {
		out[i].Required, out[i].Format = false, ""
	}
	return out
}

// Existing workbook answers stay separate. Never reinterpret them as registration fields.
// A choice UUID, not a rank or display name, identifies each school's answers.
// For students without an active choice keep a separate, unassigned form.
func (m *Module) formsFor(ctx context.Context, student, key string, staff bool) ([]advisorForm, error) {
	asks, err := m.contractAsks(ctx, student)
	if err != nil {
		return nil, err
	}
	definitions := make([]advisorForm, 0, len(asks)+8)
	for _, a := range asks {
		definitions = append(definitions, a.form)
	}
	definitions = append(definitions, admissionsForms()...)
	asked, err := m.anketAskedOf(ctx, student)
	if err != nil {
		return nil, err
	}
	rows, err := m.d.DB.Query(ctx, `with choices as (
 select c.id,c.rank,s.name,c.school_id,
 case when page.level='grad' then 'ma' when page.level is not null then 'ba'
      when student.degree in ('ma','phd') then 'ma' else 'ba' end as degree
 from app.student_school_choices c join app.schools s on s.id=c.school_id
 join app.students student on student.account_id=c.student_id
 left join app.school_pages page on page.id=c.page_id
 where c.student_id=$1 and c.status in ('approved','pending')
 ), definitions as (
 select x->>'key' as key,x->>'title' as title,n,x->'fields' as fields from jsonb_array_elements($4::jsonb) with ordinality as t(x,n)
 ), templates as (
 select d.key,d.title,d.n*100 as position,d.fields from definitions d
 where (d.key not like 'admission\_%' or $5 and d.key<>'admission_portal'
  or exists(select 1 from app.advisor_forms existing where existing.student_id=$1 and existing.form_key=d.key))
 and (d.key<>'admission_portal' or $3 or $2<>'')
 union all
 select d.key||'_'||c.id::text,d.title||' · '||c.name,d.n*100+c.rank,d.fields
 from definitions d cross join choices c where d.key='admission_portal' and ($3 or $2<>'')
 and exists(select 1 from app.advisor_forms existing where existing.student_id=$1 and existing.form_key=d.key||'_'||c.id::text)
 union all
 select f.key, f.title, 10000+f.position, (select jsonb_agg(jsonb_build_object('code',code,'label',label,'type',type,'format',format,'options',options) order by position)
 from app.application_form_fields where form_key=f.key) from app.application_forms f
 where exists (select 1 from choices c join app.school_required_forms required using (school_id, degree)
               where required.form_key=f.key)
 or (not $3 and f.key=$2 and f.key<>'school_application' and exists
     (select 1 from app.advisor_forms old where old.student_id=$1 and old.form_key=f.key))
 )
 select f.key,f.title,coalesce(a.status,'new'),coalesce(a.revision,0),coalesce(a.feedback,''),
 case when $3 and a.status not in ('submitted','approved') then '{}'::jsonb else coalesce(a.answers,'{}') end,
 f.fields from templates f left join app.advisor_forms a on a.form_key=f.key and a.student_id=$1
 where ($2='' or f.key=$2) order by f.position`, student, key, staff, definitions, asked.anket)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sealed, err := m.sealedFormAnswers(ctx, student)
	if err != nil {
		return nil, err
	}
	known := map[string][]string{}
	if !staff {
		if known, err = m.anketFromContract(ctx, student, sealed); err != nil {
			return nil, err
		}
	}
	out := []advisorForm{}
	for rows.Next() {
		var f advisorForm
		if err := rows.Scan(&f.Key, &f.Title, &f.Status, &f.Revision, &f.Feedback, &f.Answers, &f.Fields); err != nil {
			return nil, err
		}
		if len(f.Fields) == 0 {
			continue
		}
		// The identity answers kept sealed, for whoever sees the others (staff only once they are sent).
		if !staff || f.Status == "submitted" || f.Status == "approved" {
			for code, v := range sealed[f.Key] {
				if f.Answers == nil {
					f.Answers = map[string][]string{}
				}
				f.Answers[code] = v
			}
		}
		if i := slices.IndexFunc(asks, func(a contractAsk) bool { return a.form.Key == f.Key }); i >= 0 {
			f.contract = &asks[i]
			if f.Status == "new" || f.Status == "requested" { // what is on file, for the student to check
				f.Answers = map[string][]string{}
				for _, q := range f.Fields {
					v := asks[i].filled[q.Code]
					if v == "" {
						v = asks[i].anket[q.Code]
					}
					if v != "" && !staff {
						f.Answers[q.Code] = []string{v}
					}
				}
			}
		} else if f.Key == "admission_personal" && (f.Status == "new" || f.Status == "requested") && len(known) > 0 {
			// Asked once: what the student already gave for the contract is there to check.
			f.Answers = maps.Clone(known)
		}
		if asked.visaInContract && f.Key == "admission_history" {
			dropContractVisa(&f)
		}
		setFormRules(&f)
		if staff {
			f.CanReview = canReviewForm(ctx, f.Fields)
			if !f.CanReview {
				f.Answers = map[string][]string{}
				f.Feedback = ""
			}
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// anketAsked: which parts of the anket a student is asked.
type anketAsked struct {
	anket          bool // the anket at all: not a training centre student, who applies to no school and for no visa
	visaInContract bool // their contract form asks the visa history (contractFields visaApplied), so the anket doesn't
}

func (m *Module) anketAskedOf(ctx context.Context, student string) (anketAsked, error) {
	var a anketAsked
	err := m.d.DB.QueryRow(ctx, `with programs as (
 select group_id from app.students where account_id = $1 and group_id is not null
 union select group_id from app.student_programs where student_id = $1 and status = 'active')
 select not exists (select 1 from programs) or exists (select 1 from programs where group_id <> 'academy'),
 exists (select 1 from programs where group_id = 'language')
 or exists (select 1 from programs where group_id = 'higher') and coalesce(s.apply_from, '') <> 'kr'
 from app.students s where s.account_id = $1`, student).Scan(&a.anket, &a.visaInContract)
	if db.IsNoRows(err) {
		return anketAsked{anket: true}, nil
	}
	return a, err
}

// contractVisa: the anket's questions the contract form asks in one question, "Солонгосын виз мэдүүлж байсан эсэх"
// (refused, or stayed illegally, are among its answers).
var contractVisa = []string{"visaRefused", "illegalStay"}

// dropContractVisa takes those out of the anket. One the student already sent keeps its answers, for staff to read.
func dropContractVisa(f *advisorForm) {
	sent := f.Status == "submitted" || f.Status == "approved"
	f.Fields = slices.DeleteFunc(f.Fields, func(q formQuestion) bool {
		return slices.Contains(contractVisa, q.Code) && (!sent || len(f.Answers[q.Code]) == 0)
	})
	if !sent {
		for _, code := range contractVisa {
			delete(f.Answers, code)
		}
	}
}

// Each imported template has one yes/no branch. Preserve the original option
// casing in answers ("Yes" on the school application, "yes" elsewhere).
func setFormRules(f *advisorForm) {
	const exam = "шалгалт-өгөх-эсэх"
	var parent string
	for i := range f.Fields {
		q := &f.Fields[i]
		if q.Type == "yesno" {
			parent = q.Code
			q.Required = q.Required || parent == exam
			continue
		}
		if parent == "" {
			continue
		}
		switch {
		case strings.HasPrefix(q.Code, "if-no-"):
			q.ShowIf = &formCondition{parent, "no"}
		case strings.HasPrefix(q.Code, "if-yes-"), parent == exam && q.Code == "шалгалтын-хариу-гарах-огноо":
			q.ShowIf = &formCondition{parent, "yes"}
		}
	}
}

// Both the signed-in person and their active persona must be allowed the whole answer set.
func canReviewForm(ctx context.Context, fields []formQuestion) bool {
	a := actualFrom(ctx)
	actual := SensitiveGroupsFor(Persona{Role: a.Role, Teams: a.Teams, Sensitive: a.Sensitive})
	visible := SensitiveGroupsFor(personaFrom(ctx))
	for _, q := range fields {
		group := formGroup(q)
		if group != "" && (!slices.Contains(actual, group) || !slices.Contains(visible, group)) {
			return false
		}
	}
	return true
}

func cleanAnswers(fields []formQuestion, answers map[string][]string, submit bool) (map[string][]string, error) {
	out := map[string][]string{}
	for code, values := range answers {
		i := slices.IndexFunc(fields, func(f formQuestion) bool { return f.Code == code })
		if i < 0 {
			return nil, httpx.BadRequest("Unknown field")
		}
		f := fields[i]
		invalid := httpx.NewError(422, "invalid_answer", f.Label)
		if len(values) > 1 && f.Type != "multiselect" {
			return nil, invalid
		}
		for _, value := range values {
			v := strings.TrimSpace(value)
			if v == "" {
				continue
			}
			if len([]rune(v)) > 1000 || strings.ContainsRune(v, 0) || slices.Contains(out[code], v) {
				return nil, invalid
			}
			switch f.Type {
			case "select", "multiselect", "yesno":
				if !slices.Contains(f.Options, v) {
					return nil, invalid
				}
			case "date":
				if _, err := time.Parse("2006-01-02", v); submit && err != nil {
					return nil, invalid
				}
			case "link":
				u, err := url.Parse(v)
				if submit && (err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http")) {
					return nil, invalid
				}
			case "string":
				if submit {
					var err error
					v, err = CheckFieldValue(f.Format, v)
					if err != nil {
						return nil, invalid
					}
				}
			default:
				return nil, invalid
			}
			out[code] = append(out[code], v)
		}
	}
	if submit && len(out) == 0 {
		return nil, httpx.NewError(422, "empty_form", "Хариултаа оруулна уу.")
	}
	return out, nil
}

var staleForm = httpx.NewError(409, "stale_form", "Анкет шинэчлэгдсэн байна. Дахин нээнэ үү.")

// Never put answers or correction notes in the audit log.
func (m *Module) changeForm(ctx context.Context, actor, student, key, action, sql string, args ...any) error {
	return m.changeFormThen(ctx, nil, actor, student, key, action, sql, args...)
}

// changeFormThen: changeForm, with then run in the same transaction once the form's row is changed.
func (m *Module) changeFormThen(ctx context.Context, then func(pgx.Tx) error, actor, student, key, action, sql string, args ...any) error {
	return pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, sql, args...)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return staleForm
		}
		if then != nil {
			if err := then(tx); err != nil {
				return err
			}
		}
		return audit.Log(ctx, tx, actor, "advisor_form."+action, "advisor_form:"+student+":"+key, nil)
	})
}

type advisorSummary struct {
	Key      string `json:"key"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Feedback string `json:"feedback,omitempty"`
	Filled   int    `json:"filled"`
	Total    int    `json:"total"`
	// Due: the student's stage, or the next one, waits for it.
	Due bool `json:"due"`
}

// registrationStages: "Онлайн бүртгэлийн мэдээлэл өгөх", where staff register the student on the school's site with
// what the forms say.
var registrationStages = map[int]string{1046: "DT1046_25:PREPARATION", 1050: "DT1050_27:UC_LCDFHV"}

func registrationForm(key string) bool {
	switch key {
	case "admission_personal", "admission_education", "admission_family", "admission_language":
		return true
	}
	return false
}

// registering: one of the student's applications is at its online registration.
func (m *Module) registering(ctx context.Context, student string) (bool, error) {
	var contact, deal int64
	err := m.d.DB.QueryRow(ctx, `select coalesce(bitrix_contact_id, 0), coalesce(bitrix_deal_id, 0) from app.students where account_id = $1`, student).
		Scan(&contact, &deal)
	if db.IsNoRows(err) || contact == 0 || !m.d.Bitrix.Configured() {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for et, stage := range registrationStages {
		items, err := m.contactItems(ctx, m.copy, et, contact, deal, map[string]any{"stageId": stage}, []string{"id", "stageId"}, 1)
		if err != nil || len(items) > 0 {
			return err == nil, err
		}
	}
	return false, nil
}

// Count the same conditional questions the student sees on the detail page.
// The list never sends answer values, staff metadata or question definitions.
func (m *Module) studentFormList(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	forms, err := m.formsFor(ctx, auth.MustFrom(ctx).AccountID, "", false)
	if err != nil {
		return err
	}
	registering, err := m.registering(ctx, auth.MustFrom(ctx).AccountID)
	if err != nil {
		logWarn(ctx, "crm: forms: the student's applications not read", err) // the list still opens
	}
	list := make([]advisorSummary, 0, len(forms))
	for _, f := range forms {
		row := advisorSummary{Key: f.Key, Title: f.Title, Status: f.Status, Due: f.contract != nil && f.contract.due || registering && registrationForm(f.Key)}
		if f.Status == "correction" {
			row.Feedback = f.Feedback
		}
		for _, q := range f.Fields {
			if c := q.ShowIf; c != nil {
				parent := f.Answers[c.Code]
				if len(parent) != 1 || !strings.EqualFold(parent[0], c.Value) {
					continue
				}
			}
			row.Total++
			if len(f.Answers[q.Code]) > 0 {
				row.Filled++
			}
		}
		list = append(list, row)
	}
	return httpx.OK(w, list)
}

func (m *Module) studentAdvisorForm(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	sid := auth.MustFrom(ctx).AccountID
	forms, err := m.formsFor(ctx, sid, chi.URLParam(r, "key"), false)
	if err != nil {
		return err
	}
	if len(forms) != 1 {
		return httpx.ErrNotFound
	}
	f := forms[0]
	if r.Method == http.MethodGet {
		return httpx.OK(w, f)
	}
	var in struct {
		Revision int
		Submit   bool
		Strict   bool
		Answers  map[string][]string
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Answers == nil {
		return httpx.BadRequest("Missing answers")
	}
	// A reminder may have arrived while the student was filling a blank form.
	if in.Revision == 0 && f.Status == "requested" {
		in.Revision = f.Revision
	}
	if in.Revision != f.Revision || f.Status == "submitted" || f.Status == "approved" {
		return staleForm
	}
	if !slices.ContainsFunc(f.Fields, func(q formQuestion) bool { return slices.Contains(contractVisa, q.Code) }) && f.Key == "admission_history" {
		for _, code := range contractVisa { // an app that opened the form while it still asked them
			delete(in.Answers, code)
		}
	}
	for _, q := range f.Fields {
		if c := q.ShowIf; c != nil {
			v := in.Answers[c.Code]
			if len(v) != 1 || !strings.EqualFold(strings.TrimSpace(v[0]), c.Value) {
				delete(in.Answers, q.Code)
			}
		}
	}
	before := f.Answers
	asked := f.Fields
	if !in.Strict {
		asked = lenient(f.Key, f.Fields)
	}
	f.Answers, err = cleanAnswers(asked, in.Answers, in.Submit)
	if err != nil {
		return err
	}
	if in.Submit {
		for _, q := range asked {
			if c := q.ShowIf; c != nil && !strings.EqualFold(anketText(f.Answers[c.Code]), c.Value) {
				continue
			}
			if q.Required && len(f.Answers[q.Code]) == 0 {
				return httpx.NewError(422, "invalid_answer", q.Label)
			}
		}
		if cat := contractFormCat(f.Key); cat != 0 {
			checked, err := checkContractAnswers(m.portalNow(ctx, false).Portal, cat, oneEach(f.Answers))
			if err != nil {
				return err
			}
			for k, v := range checked {
				f.Answers[k] = []string{v}
			}
		}
	}
	if in.Submit {
		f.Feedback = ""
		f.Status = "submitted"
	} else if f.Status != "correction" {
		f.Status = "draft"
	}
	// The identity answers (passport, register numbers) are kept sealed apart (sealed_answers.go).
	plain, seal, err := m.formAnswersToSave(ctx, sid, f.Key, f.Fields, f.Answers)
	if err != nil {
		return err
	}
	// A sent anket section goes into the card's admissions details too (anket_sync.go).
	if keys := studentSent(f.Key, before, f.Answers); in.Submit && len(keys) > 0 {
		sealIt := seal
		seal = func(tx pgx.Tx) error {
			if sealIt != nil {
				if err := sealIt(tx); err != nil {
					return err
				}
			}
			return jobs.EnqueueTx(ctx, tx, KindAnketToItems, anketJob{Student: sid, Keys: keys, By: sid, ByName: "Оюутан (апп)"})
		}
	}
	// The consultant hears of it on their home page (form_todos.go).
	if in.Submit {
		if todo := m.formTodo(ctx, sid, f); todo != nil {
			sealIt := seal
			seal = func(tx pgx.Tx) error {
				if sealIt != nil {
					if err := sealIt(tx); err != nil {
						return err
					}
				}
				return todo(tx)
			}
		}
	}
	if f.Revision == 0 {
		err = m.changeFormThen(ctx, seal, sid, sid, f.Key, f.Status, `insert into app.advisor_forms(student_id,form_key,answers,status)
 values ($1,$2,$3,$4) on conflict do nothing`, sid, f.Key, plain, f.Status)
	} else {
		err = m.changeFormThen(ctx, seal, sid, sid, f.Key, f.Status, `update app.advisor_forms set answers=$3,status=$4,feedback=$6,revision=revision+1,updated_at=now()
 where student_id=$1 and form_key=$2 and revision=$5`, sid, f.Key, plain, f.Status, f.Revision, f.Feedback)
	}
	if err != nil {
		return err
	}
	f.Revision++
	return httpx.OK(w, f)
}

func (m *Module) staffForms(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	contact, edit, _, err := m.recordContact(ctx, et, id)
	if err != nil {
		return err
	}
	a := actualFrom(ctx)
	if !edit || !canWriteApp(a) || m.chat == nil {
		return httpx.ErrForbidden
	}
	student, err := m.studentByContact(ctx, contact)
	if err != nil {
		return err
	}
	if student == nil {
		return errNotInApp
	}
	sid := student.ID
	forms, err := m.formsFor(ctx, sid, "", true)
	if err != nil {
		return err
	}
	if r.Method == http.MethodGet {
		return httpx.OK(w, forms)
	}
	var in struct {
		StudentID, Key, Action, Feedback string
		Revision                         int
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.StudentID != sid {
		return staleForm
	}
	i := slices.IndexFunc(forms, func(f advisorForm) bool { return f.Key == in.Key })
	if i < 0 {
		return httpx.ErrNotFound
	}
	f := forms[i]
	if f.Revision != in.Revision {
		return staleForm
	}
	switch in.Action {
	case "request":
		if f.Status != "new" {
			return staleForm
		}
		err = m.changeForm(ctx, a.AccountID, sid, f.Key, in.Action, `insert into app.advisor_forms(student_id,form_key,status,requested_by) values($1,$2,'requested',$3) on conflict do nothing`, sid, f.Key, a.AccountID)
		if err != nil {
			return err
		}
		f.Revision++
	case "approve", "correct":
		if !f.CanReview {
			return httpx.ErrForbidden
		}
		// An approved form can still go back to the student, a contract's only until the contract is made.
		if in.Action == "correct" && f.Status == "approved" && f.contract != nil && !f.contract.open {
			return httpx.NewError(409, "contract_made", "Гэрээ хийгдсэн тул энэ анкетыг буцаах боломжгүй.")
		}
		reopen := in.Action == "correct" && f.Status == "approved"
		if f.Status != "submitted" && !reopen {
			return staleForm
		}
		next := "approved"
		feedback := ""
		if in.Action == "correct" {
			next = "correction"
			feedback = strings.TrimSpace(in.Feedback)
			if feedback == "" || len([]rune(feedback)) > 500 {
				return httpx.BadRequest("Correction note required (1–500 characters)")
			}
		}
		if f.contract != nil && in.Action == "approve" {
			// Only what a consultant approved reaches the contract. Saved first: a failure leaves the form to approve again.
			p := m.portalNow(ctx, false).Portal
			answers, err := checkContractAnswers(p, contractFormCat(f.Key), oneEach(f.Answers))
			if err != nil {
				return err
			}
			if err := m.saveContractInfo(ctx, p, f.contract.deal, answers); err != nil {
				return err
			}
		}
		done := func(tx pgx.Tx) error { return formTodoDone(ctx, tx, sid, f.Key, a.Email) }
		err = m.changeFormThen(ctx, done, a.AccountID, sid, f.Key, in.Action, `update app.advisor_forms set status=$3,feedback=$4,reviewed_by=$5,revision=revision+1,updated_at=now() where student_id=$1 and form_key=$2 and revision=$6`, sid, f.Key, next, feedback, a.AccountID, f.Revision)
		if err != nil {
			return err
		}
		f.Revision++
	case "resend":
		if f.Status == "new" {
			return staleForm
		}
	default:
		return httpx.BadRequest("Unknown form action")
	}
	// A failed delivery can be retried without changing or discarding the student's answers.
	conv, err := m.chat.ConversationFor(ctx, sid, "") // the main program's chat
	if err != nil {
		return err
	}
	body := f.Title + "\nhttps://student.eduline.mn/advisor-form?key=" + url.QueryEscape(f.Key)
	deliveryID := "form-" + f.Key + "-" + strconv.Itoa(f.Revision)
	if in.Action == "resend" {
		deliveryID = uuid.NewString()
	}
	_, err = m.chat.Send(ctx, conv, a.AccountID, body, deliveryID)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"sent": true})
}
