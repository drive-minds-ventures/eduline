package crm

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// What a contract needs before a deal may enter its contract stage (Eduline, 23 Dec 2026). The deal's own fields are
// asked like every other required field (rules.ContractFields, portal.RequiredAt). The rest is on the student's contact
// and their parents' company, which Bitrix24 can't require: contractMissing checks it, and the student (the
// "Гэрээний мэдээлэл" form, once a consultant approves it) or staff (PUT …/contract-info) fill it in.

// contractForms: the student's form per deal pipeline. No digits: app builds already on phones only open such keys.
var contractForms = map[int]string{3: "contract_academy", 5: "contract_language", 7: "contract_mongolia", 9: "contract_seoul"}

func contractFormCat(key string) int {
	for cat, k := range contractForms {
		if k == key {
			return cat
		}
	}
	return 0
}

type contractField struct {
	Key, Label string
	Cats       []int
	Code       string // a deal list field; "" is the contact's or the parents' (contractValuesOf)
	Format     string
	Optional   []int    // pipelines whose contract doesn't print it: the student may leave it out, staff aren't asked
	Risk       []string // answers a contract needs a manager's yes for (option ids, contractRisks)
	Never      []string // answers that rule the student out, whoever asks (neverRegistered)
}

// Register and passport numbers use the admissions keys, so the form keeps them sealed (sealed_answers.go).
var contractFields = []contractField{
	{Key: "lastName", Label: "Овог", Cats: []int{3, 5, 7, 9}},
	{Key: "firstName", Label: "Нэр", Cats: []int{3, 5, 7, 9}},
	{Key: "registrationNo", Label: "Регистрийн дугаар", Cats: []int{3, 5, 7}},
	{Key: "passportNo", Label: "Гадаад пасспортын дугаар", Cats: []int{9}, Format: "passport"},
	{Key: "phone", Label: "Утас", Cats: []int{3, 5, 7, 9}, Format: "phone"},
	{Key: "phone2", Label: "Утас 2", Cats: []int{3, 5, 7}, Format: "phone"},
	{Key: "email", Label: "И-мэйл", Cats: []int{5, 7, 9}},
	{Key: "facebook", Label: "Facebook", Cats: []int{5, 7, 9}, Optional: []int{9}},
	{Key: "address", Label: "Оршин суугаа хаяг", Cats: []int{5, 7}},
	{Key: "parentPhone", Label: "Эцэг эх, асран хамгаалагчийн утас", Cats: []int{3, 5, 7}, Format: "phone"},
	{Key: "parentPhone2", Label: "Эцэг эх, асран хамгаалагчийн утас 2", Cats: []int{5, 7}, Format: "phone"},
	{Key: "parentFacebook", Label: "Эцэг эх, асран хамгаалагчийн Facebook", Cats: []int{5, 7}},
	{Key: "visaApplied", Label: "Солонгосын виз мэдүүлж байсан эсэх", Cats: []int{5, 7}, Code: "UF_CRM_1779887855", Risk: []string{"2633"}},
	{Key: "parentsIllegal", Label: "Эцэг эх Солонгост хууль бусаар оршин сууж байсан эсэх", Cats: []int{5, 7}, Code: "UF_CRM_1779949846", Risk: []string{"157"}, Never: []string{"161"}},
	{Key: "parentsG1", Label: "Эцэг эх Солонгосын G1 виз хүсэж байсан эсэх", Cats: []int{5, 7}, Code: "UF_CRM_1792212830688", Never: []string{"2637"}},
	{Key: "langCentre", Label: "Сурч байгаа/байсан сургалтын төв", Cats: []int{5, 7}, Code: "UF_CRM_1779950008"},
}

func contractFieldsOf(cat int) []contractField {
	var out []contractField
	for _, f := range contractFields {
		if slices.Contains(f.Cats, cat) {
			out = append(out, f)
		}
	}
	return out
}

// contractAhead: a deal at stage from hasn't had its contract yet (contract: the pipeline's contract stage, contractStageOf); a closed one that is reopened needs it again.
// Not beforeContract (school_choices.go), which has no academy.
func contractAhead(p *Portal, cat int, contractID, from string) bool {
	pipe := p.PipelineOf(2, cat)
	if pipe == nil {
		return false
	}
	at, contract := pipe.stage(from), pipe.stage(contractID)
	return at != nil && contract != nil && (at.Semantics == "failure" || (at.Semantics == "process" && at.Sort < contract.Sort))
}

// entersContract: a move that brings a deal to its contract stage or past it. Deals already there aren't stopped.
func entersContract(p *Portal, et int, it item, contractID, stageID string) bool {
	cat := int(num(it["categoryId"]))
	if et != 2 || contractID == "" || !contractAhead(p, cat, contractID, str(it["stageId"])) {
		return false
	}
	to, c := p.PipelineOf(2, cat).stage(stageID), p.PipelineOf(2, cat).stage(contractID)
	return to != nil && to.Semantics != "failure" && to.Sort >= c.Sort
}

// facebookOf: the first messenger staff or the student gave. Bitrix24 keeps its own open-channel ids (imol|…) there too.
func facebookOf(im any) string {
	for _, v := range allValues(im) {
		if !strings.HasPrefix(v, "imol|") && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// contractParties: the deal's contact and the parents' company (nil without one).
func (m *Module) contractParties(ctx context.Context, deal item) (contact, company item, err error) {
	if id := num(deal["contactId"]); id > 0 {
		if contact, _, err = m.formContact(ctx, id); err != nil {
			return nil, nil, bitrixErr(err)
		}
	}
	if id := num(deal["companyId"]); id > 0 {
		if company, _, err = m.companyOf(ctx, id); err != nil {
			return nil, nil, err
		}
	}
	return contact, company, nil
}

// companyOf: the parents' company from Bitrix24, or from our database when we made it and Bitrix24 can't be reached or
// doesn't have it yet (waiting). One deleted in Bitrix24 counts as none (nil).
func (m *Module) companyOf(ctx context.Context, id int64) (c item, waiting bool, err error) {
	err = m.copy.Call(ctx, "crm.company.get", map[string]any{"id": id}, &c)
	if err == nil {
		return c, false, nil
	}
	gone := errors.Is(bitrixErr(err), httpx.ErrNotFound) || strings.Contains(strings.ToLower(err.Error()), "not found")
	var raw []byte
	e := m.d.DB.QueryRow(ctx, `select c.fields, exists (select 1 from app.crm_unsent u where u.entity_type_id = 4 and u.item_id = c.id)
		from app.crm_records c where c.entity_type_id = 4 and c.id = $1 and c.deleted_at is null`, id).Scan(&raw, &waiting)
	if e != nil && !db.IsNoRows(e) {
		return nil, false, e
	}
	switch {
	case e == nil && (waiting || !gone):
		return c, waiting, json.Unmarshal(raw, &c)
	case gone:
		return nil, false, nil
	}
	return nil, false, bitrixErr(err)
}

// contractValuesOf: what is filled in, by contractFields key. never adds the register and passport numbers (they may
// have to be asked of Bitrix24); they are only for checking, never to be shown.
func (m *Module) contractValuesOf(ctx context.Context, p *Portal, deal item, never bool) (map[string]string, error) {
	contact, company, err := m.contractParties(ctx, deal)
	if err != nil {
		return nil, err
	}
	at := func(v []string, i int) string {
		if i < len(v) {
			return strings.TrimSpace(v[i])
		}
		return ""
	}
	phones, parents := allValues(contact["PHONE"]), allValues(company["PHONE"])
	out := map[string]string{
		"lastName": strings.TrimSpace(str(contact["LAST_NAME"])), "firstName": strings.TrimSpace(str(contact["NAME"])),
		"phone": at(phones, 0), "phone2": at(phones, 1), "email": at(allValues(contact["EMAIL"]), 0),
		"facebook": facebookOf(contact["IM"]), "address": strings.TrimSpace(str(contact["ADDRESS"])),
		"parentPhone": at(parents, 0), "parentPhone2": at(parents, 1), "parentFacebook": facebookOf(company["IM"]),
	}
	if never && contact != nil {
		c := merged(contact, nil) // withNever writes into it
		m.withNever(ctx, num(deal["contactId"]), c)
		for key, code := range admissionsNever {
			out[key] = strings.TrimSpace(jsString(first(c[code])))
		}
	}
	for _, f := range contractFields {
		if f.Code == "" {
			continue
		}
		if d := p.Fields["2"][f.Code]; d != nil {
			id := jsString(first(deal[f.Code]))
			for _, o := range d.Items {
				if o.ID == id {
					out[f.Key] = o.Value
				}
			}
		}
	}
	return out, nil
}

// contractMissing: the contact's and parents' details still to fill in, by key.
func (m *Module) contractMissing(ctx context.Context, p *Portal, deal item) ([]string, error) {
	got, err := m.contractValuesOf(ctx, p, deal, true)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range contractFieldsOf(int(num(deal["categoryId"]))) {
		if f.Code == "" && got[f.Key] == "" && !slices.Contains(f.Optional, int(num(deal["categoryId"]))) { // the deal's own fields are missingFor's
			out = append(out, f.Key)
		}
	}
	return out, nil
}

var reRegister = regexp.MustCompile(`^[А-ЯЁӨҮ]{2}[0-9]{8}$`)

// checkContractAnswers: the answers as they are stored; a wrong one is a 422 naming its question. Blanks are left out.
func checkContractAnswers(p *Portal, cat int, in map[string]string) (map[string]string, error) {
	out := map[string]string{}
	fields := contractFieldsOf(cat)
	for key, v := range in {
		i := slices.IndexFunc(fields, func(f contractField) bool { return f.Key == key })
		if i < 0 {
			return nil, httpx.BadRequest("Unknown field")
		}
		f := fields[i]
		invalid := httpx.NewError(422, "invalid_answer", f.Label)
		if v = strings.TrimSpace(v); v == "" {
			continue
		}
		if len([]rune(v)) > 255 {
			return nil, invalid
		}
		var err error
		if v, err = CheckFieldValue(f.Format, v); err != nil {
			return nil, invalid
		}
		switch {
		case key == "registrationNo":
			if v = strings.ToUpper(strings.ReplaceAll(v, " ", "")); !reRegister.MatchString(v) {
				return nil, invalid
			}
		case key == "email":
			var bad string
			if v, bad = normalizeEmail(v); bad != "" {
				return nil, invalid
			}
		case f.Code != "" && contractOption(p, f, v) == "":
			return nil, invalid
		}
		out[key] = v
	}
	for _, k := range []string{"phone", "parentPhone"} { // two numbers, not one twice
		if out[k] != "" && out[k+"2"] != "" && samePhone(out[k])(out[k+"2"]) {
			i := slices.IndexFunc(fields, func(f contractField) bool { return f.Key == k+"2" })
			return nil, httpx.NewError(422, "invalid_answer", fields[i].Label)
		}
	}
	return out, nil
}

func contractOption(p *Portal, f contractField, label string) string {
	if d := p.Fields["2"][f.Code]; d != nil {
		for _, o := range d.Items {
			if o.Value == label {
				return o.ID
			}
		}
	}
	return ""
}

// samePhone compares the last eight digits, so +976 9911 2233 is 99112233.
func samePhone(v string) func(string) bool {
	tail := func(s string) string { d := digitsOnly(s); return d[max(0, len(d)-8):] }
	return func(x string) bool { return tail(x) == tail(v) }
}

// saveContractInfo writes checked answers (checkContractAnswers) to the student's contact, their parents' company and
// the deal, as the signed-in person. Phones, e-mail and Facebook take the place the contract prints them from (putWays).
// Every step can be repeated, so a failure halfway is mended by saving again.
func (m *Module) saveContractInfo(ctx context.Context, p *Portal, dealID int64, in map[string]string) error {
	if !m.d.Bitrix.WriteEnabled() {
		return errWritesOff
	}
	deal, ref, err := m.pageItem(ctx, 2, dealID)
	if err != nil {
		return err
	}
	if !CanEdit(personaFrom(ctx), ref) {
		return errCantEdit
	}
	contactID := num(deal["contactId"])
	contact, company, err := m.contractParties(ctx, deal)
	if err != nil {
		return err
	}
	if contact == nil {
		return httpx.NewError(http.StatusBadRequest, "no_contact", "This record has no student contact.")
	}
	a := actualFrom(ctx)
	_, via := m.via(ctx, a)
	who := Unsent{ContactID: contactID, AccountID: a.AccountID, Via: via, Action: "update"}

	fields := map[string]any{}
	for key, code := range map[string]string{"lastName": "LAST_NAME", "firstName": "NAME", "address": "ADDRESS"} {
		if v := in[key]; v != "" && v != str(contact[code]) {
			fields[code] = v
		}
	}
	putWays(fields, contact, "PHONE", "MOBILE", samePhone, in["phone"], in["phone2"])
	putWays(fields, contact, "EMAIL", "HOME", sameText, in["email"])
	putWays(fields, contact, "IM", "FACEBOOK", sameText, in["facebook"])
	if len(fields) > 0 {
		d := LogData{Title: str(deal["title"]), Changes: formChanges(contact, fields), Via: via}
		c := who
		c.EntityTypeID, c.ItemID, c.Fields, c.Log = contactType, contactID, fields, d
		saved, err := m.copy.Save(ctx, []Unsent{c}, func(tx pgx.Tx) error { return m.logTx(ctx, tx, c.Action, contactType, contactID, d) })
		if err != nil {
			return err
		}
		if !saved {
			if err := m.copy.CallAs(ctx, "", "crm.contact.update", map[string]any{"id": contactID, "fields": fields}, nil); err != nil {
				return bitrixErr(err)
			}
			m.logAction(ctx, c.Action, contactType, contactID, d)
		}
	}

	never := map[string]string{}
	var hidden []Change
	for key, code := range admissionsNever {
		if in[key] != "" {
			never[code] = in[key]
			hidden = append(hidden, Change{Code: code, Label: code, Before: "•••", After: "•••"})
		}
	}
	if len(never) > 0 {
		student, err := m.studentByContact(ctx, contactID)
		if err != nil {
			return err
		}
		if err := m.saveWithNever(ctx, contactID, never, func(tx pgx.Tx) error {
			if student != nil {
				if err := m.sameNumbersInAnket(ctx, tx, student.ID, in); err != nil {
					return err
				}
			}
			return m.logTx(ctx, tx, "update", contactType, contactID, LogData{Title: str(deal["title"]), Changes: hidden, Via: via})
		}); err != nil {
			return err
		}
	}

	parents := map[string]any{}
	putWays(parents, company, "PHONE", "MOBILE", samePhone, in["parentPhone"], in["parentPhone2"])
	putWays(parents, company, "IM", "FACEBOOK", sameText, in["parentFacebook"])
	if len(parents) > 0 {
		if err := m.saveParents(ctx, deal, company, parents, who); err != nil {
			return err
		}
	}

	dealFields := map[string]any{}
	for _, f := range contractFields {
		if id := contractOption(p, f, in[f.Key]); f.Code != "" && id != "" && id != jsString(first(deal[f.Code])) {
			dealFields[f.Code] = id
		}
	}
	if len(dealFields) > 0 {
		if _, err := m.writeRecord(ctx, p, 2, dealID, dealFields, "", ours); err != nil {
			return err
		}
	}
	m.Bump(2)
	m.Bump(contactType)
	return nil
}

// saveParents: the parents' phones and Facebook on the deal's company, made when the deal has none (as the
// registration forms do, forms.go). Bitrix24 itself: companies aren't copied.
func (m *Module) saveParents(ctx context.Context, deal, company item, fields map[string]any, who Unsent) error {
	if company != nil {
		if _, waiting, err := m.companyOf(ctx, num(deal["companyId"])); err != nil {
			return err
		} else if waiting {
			return httpx.NewError(http.StatusServiceUnavailable, "try_again", "Эцэг эхийн мэдээлэл хадгалагдаж байна. Хэдэн секундын дараа дахин оролдоно уу.")
		}
		sent := map[string]any{}
		for k, v := range fields {
			all, _ := v.([]any)
			old, _ := company[k].([]any)
			var diff []any // Bitrix24 changes the entries sent with their ID and adds those without
			for i, x := range all {
				if i >= len(old) || !reflect.DeepEqual(x, old[i]) {
					diff = append(diff, x)
				}
			}
			sent[k] = diff
		}
		if err := m.live().Call(ctx, "crm.company.update", map[string]any{"id": num(deal["companyId"]), "fields": sent}, nil); err != nil {
			return bitrixErr(err)
		}
		m.logAction(ctx, "update", companyType, num(deal["companyId"]), LogData{Title: str(deal["title"]), Changes: formChanges(company, fields), Via: who.Via})
		return nil
	}
	fields["TITLE"] = str(deal["title"]) + " — эцэг/эх"
	d := LogData{Title: str(fields["TITLE"]), Via: who.Via}
	who.Log = d
	id, err := m.copy.Create(ctx, companyType, fields, map[string]any{"TITLE": fields["TITLE"]}, who,
		func(tx pgx.Tx, id int64) error { return m.logTx(ctx, tx, who.Action, companyType, id, d) })
	if err != nil {
		return err
	}
	return m.tellBitrix(ctx, deal, map[string]any{"companyId": id}, "", "update")
}

func sameText(v string) func(string) bool {
	return func(x string) bool { return strings.EqualFold(strings.TrimSpace(x), v) }
}

// putWays puts into fields the record's list with values in the places the contract prints: the first value first, the
// second one second ("" leaves its place alone). An entry keeps its Bitrix24 ID when its value changes. The value it
// replaces moves behind the printed ones, unless there it would be printed itself (a lone old number would become
// "phone 2"): then only the change log keeps it.
func putWays(fields map[string]any, record item, field, kind string, same func(string) func(string) bool, values ...string) {
	old, _ := record[field].([]any)
	list := slices.Clone(old)
	var places []int // the entries that count, in order: Bitrix24's own open-channel ids don't
	for i, x := range list {
		if e, ok := x.(map[string]any); ok {
			if v := strings.TrimSpace(str(e["VALUE"])); v != "" && !strings.HasPrefix(v, "imol|") {
				places = append(places, i)
			}
		}
	}
	var replaced []any
	changed := false
	for n, v := range values {
		if v == "" {
			continue
		}
		if n >= len(places) {
			places = append(places, len(list))
			list, changed = append(list, map[string]any{"VALUE": v, "VALUE_TYPE": kind}), true
			continue
		}
		e, _ := list[places[n]].(map[string]any)
		if same(v)(str(e["VALUE"])) {
			continue
		}
		replaced = append(replaced, map[string]any{"VALUE": e["VALUE"], "VALUE_TYPE": e["VALUE_TYPE"]})
		e = maps.Clone(e)
		e["VALUE"] = v
		list[places[n]], changed = e, true
	}
	if !changed {
		return
	}
	for _, x := range replaced {
		v := str(x.(map[string]any)["VALUE"])
		if len(places) >= len(values) && !slices.ContainsFunc(allValues(list), same(v)) {
			list = append(list, x)
		}
	}
	fields[field] = list
}

/* ───────────── the student's form ───────────── */

type contractAsk struct {
	form   advisorForm
	deal   int64
	open   bool // the deal has no contract yet
	due    bool // the contract is the deal's next stage and something is still missing
	filled map[string]string
	anket  map[string]string // what the student's anket says about a question with nothing on file (fromAnket)
}

// contractAsks: a "Гэрээний мэдээлэл" form for each of the student's deals that has no contract yet, or whose form they
// already sent. One they never finished goes once the contract is made. A training contract is signed in the app while
// its deal stays where it is, so the signature is what counts there. Without Bitrix24 there is none: the student's other forms still open.
func (m *Module) contractAsks(ctx context.Context, student string) ([]contractAsk, error) {
	var contactID int64
	var kept []string
	var inTraining bool
	if err := m.d.DB.QueryRow(ctx, `select coalesce(s.bitrix_contact_id, 0),
		array(select form_key from app.advisor_forms where student_id = s.account_id and form_key like 'contract\_%'
			and status in ('submitted', 'approved')),
		exists (select 1 from app.student_contracts where student_id = s.account_id and training_class_id is not null and voided_at is null)
		from app.students s where s.account_id = $1`, student).Scan(&contactID, &kept, &inTraining); err != nil {
		return nil, err
	}
	if contactID == 0 {
		return nil, nil
	}
	p := m.portalNow(ctx, false).Portal
	sel := []string{"id", "title", "categoryId", "stageId", "contactId", "companyId"}
	for _, f := range contractFields {
		if f.Code != "" {
			sel = append(sel, f.Code)
		}
	}
	deals, err := m.contactItems(ctx, m.own(ctx, 2), 2, contactID, 0, outsideCC, sel, 50)
	if err != nil {
		logWarn(ctx, "crm: contract form: deals not read", err)
		return nil, nil
	}
	slices.SortFunc(deals, func(a, b item) int { return int(num(b["id"]) - num(a["id"])) })
	// The numbers we keep sealed: enough to not ask again. Bitrix24 isn't asked for them each time the list opens.
	secrets, err := m.secrets(ctx, contactType, contactID)
	if err != nil {
		logWarn(ctx, "crm: contract form: sealed numbers not read", err)
	}
	anket, err := m.anketAnswers(ctx, student)
	if err != nil {
		return nil, err
	}
	var out []contractAsk
	seen := map[int]bool{}
	for _, deal := range deals {
		cat := int(num(deal["categoryId"]))
		pipe := p.PipelineOf(2, cat)
		if contractForms[cat] == "" || pipe == nil || seen[cat] {
			continue
		}
		seen[cat] = true
		stage := pipe.stage(str(deal["stageId"]))
		contract, err := m.contractStageOf(ctx, p, cat)
		if err != nil {
			return nil, err
		}
		open := stage != nil && stage.Semantics == "process" && contractAhead(p, cat, contract, stage.ID) && !(cat == 3 && inTraining)
		if !open && !slices.Contains(kept, contractForms[cat]) {
			continue
		}
		ask := contractAsk{deal: num(deal["id"]), open: open, anket: map[string]string{}, form: advisorForm{Key: contractForms[cat], Title: "Гэрээний мэдээлэл"}}
		if ask.filled, err = m.contractValuesOf(ctx, p, deal, false); err != nil {
			logWarn(ctx, "crm: contract form: details not read", err)
			ask.filled = map[string]string{}
		}
		missing := false
		for _, f := range contractFieldsOf(cat) {
			q := formQuestion{Code: f.Key, Label: f.Label, Type: "string", Format: f.Format, Options: []string{}, Required: !slices.Contains(f.Optional, cat)}
			if code := admissionsNever[f.Key]; code != "" && jsString(first(secrets[code])) != "" {
				q.Required = false
				q.Label += " (бүртгэлтэй, зөвхөн өөрчлөгдсөн бол бичнэ)"
			} else if ask.filled[f.Key] == "" {
				missing = missing || q.Required
				ask.anket[f.Key] = fromAnket(anket, f.Key)
			}
			if f.Code != "" {
				q.Type = "select"
				if d := p.Fields["2"][f.Code]; d != nil {
					for _, o := range d.Items {
						q.Options = append(q.Options, o.Value)
					}
				}
			}
			ask.form.Fields = append(ask.form.Fields, q)
		}
		if next := NextStage(pipe, str(deal["stageId"])); open && next != nil && next.ID == contract {
			ask.due = missing
		}
		out = append(out, ask)
	}
	return out, nil
}

func oneEach(answers map[string][]string) map[string]string {
	out := map[string]string{}
	for k, v := range answers {
		if len(v) > 0 {
			out[k] = v[0]
		}
	}
	return out
}

/* ───────────── staff ───────────── */

type contractInfoField struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Options []string `json:"options"`
	Filled  bool     `json:"filled"`
	Locked  bool     `json:"locked"` // this person may not see or type it
	Value   string   `json:"value"`  // as the contract prints it; never the register or passport number
	Hidden  bool     `json:"hidden"` // filled in, but the value isn't shown here (Never fields)
}

// GET /admin/v1/crm/record/2/{id}/contract-info: the contact's and parents' details as the contract will print them,
// and what stops the contract. The register and passport numbers are Never fields: only whether they are there.
// PUT {answers}: fills them in or corrects them.
func (m *Module) contractInfo(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Cache-Control", "no-store")
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	if et != 2 {
		return httpx.ErrNotFound
	}
	ctx := r.Context()
	deal, ref, err := m.pageItem(ctx, 2, id)
	if err != nil {
		return err
	}
	if !CanEdit(personaFrom(ctx), ref) {
		return errCantEdit
	}
	p := m.portalNow(ctx, false).Portal
	locked := func(f contractField) bool {
		return !canReviewForm(ctx, []formQuestion{{Code: f.Key, Label: f.Label, Type: "string", Format: f.Format}})
	}
	if r.Method == http.MethodPut {
		var in struct{ Answers map[string]string }
		if err := httpx.Decode(r, &in); err != nil {
			return err
		}
		for _, f := range contractFieldsOf(ref.CategoryID) {
			if in.Answers[f.Key] != "" && locked(f) {
				return httpx.ErrForbidden
			}
		}
		answers, err := checkContractAnswers(p, ref.CategoryID, in.Answers)
		if err != nil {
			return err
		}
		if err := m.saveContractInfo(ctx, p, id, answers); err != nil {
			return err
		}
		if err := m.staffAnswered(ctx, num(deal["contactId"]), contractForms[ref.CategoryID], answers); err != nil {
			return err
		}
		if deal, _, err = m.pageItem(ctx, 2, id); err != nil {
			return err
		}
	}
	got, err := m.contractValuesOf(ctx, p, deal, true)
	if err != nil {
		return err
	}
	stops, err := m.contractStops(ctx, p, deal)
	if err != nil {
		return err
	}
	contract, err := m.contractStageOf(ctx, p, ref.CategoryID)
	if err != nil {
		return err
	}
	out := struct {
		StageID     string              `json:"stageId"` // the pipeline's contract stage, "" when it has none
		FormKey     string              `json:"formKey"`
		Fields      []contractInfoField `json:"fields"`
		Stops       []contractStop      `json:"stops"`
		CanOverride bool                `json:"canOverride"`
	}{contract, contractForms[ref.CategoryID], []contractInfoField{}, stops, IsManager(personaFrom(ctx))}
	for _, f := range contractFieldsOf(ref.CategoryID) {
		// The deal's own fields are on the stage card already; one the contract doesn't print isn't staff's to fill in here.
		if f.Code == "" && !slices.Contains(f.Optional, ref.CategoryID) {
			x := contractInfoField{Key: f.Key, Label: f.Label, Options: []string{}, Filled: got[f.Key] != "", Locked: locked(f)}
			if x.Hidden = x.Filled && (x.Locked || admissionsNever[f.Key] != ""); !x.Hidden {
				x.Value = got[f.Key]
			}
			out.Fields = append(out.Fields, x)
		}
	}
	return httpx.OK(w, out)
}
