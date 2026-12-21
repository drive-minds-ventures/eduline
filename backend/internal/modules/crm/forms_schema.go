package crm

// The registration forms' questions (forms.go), as eduline-forms had them (src/forms/*.js, Nov–Dec 2026): Үндсэн анги
// (undsen, Bitrix24 form 5), Сөүл салбар (seoul, form 17) and Хэлний бэлтгэл (d4, form 3). The browser draws the form
// from this schema (data/forms/form.js) and the server checks the answers with the same rules (forms_engine.go).
//
// An option's b24 is the Bitrix24 list item it saves as. Lists matched by name when the form is sent (the language
// test types, TOPIK/IELTS score, the program, "Ажил эрхлэлтийн байдал") are looked up in our copy of the portal, so a
// new option there needs no change here.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

type formSchema struct {
	Slug     string     `json:"slug"`
	Title    string     `json:"title"`
	Subtitle string     `json:"subtitle"`
	Steps    []formStep `json:"steps"`
}

type formStep struct {
	ID        string        `json:"id"`
	Title     string        `json:"title"`
	Questions []regQuestion `json:"questions"`
}

type regQuestion struct {
	ID           string       `json:"id"`
	Type         string       `json:"type"` // name text textarea datalist email phone number date choice select multi consent note
	Label        string       `json:"label,omitempty"`
	Hint         string       `json:"hint,omitempty"`
	Text         string       `json:"text,omitempty"` // a note's text
	Tone         string       `json:"tone,omitempty"`
	Link         *formLink    `json:"link,omitempty"`
	Layout       string       `json:"layout,omitempty"`
	Autocomplete string       `json:"autocomplete,omitempty"`
	Required     bool         `json:"required,omitempty"`
	ShowIf       *formCond    `json:"showIf,omitempty"`
	Options      []formOption `json:"options,omitempty"`
	DefaultCc    string       `json:"defaultCc,omitempty"`
	CcFrom       *formCcFrom  `json:"ccFrom,omitempty"`
	Birthdate    bool         `json:"birthdate,omitempty"`
	MinAge       int          `json:"minAge,omitempty"`
	MaxAge       int          `json:"maxAge,omitempty"`
	Min          *float64     `json:"min,omitempty"`
	Max          *float64     `json:"max,omitempty"`
	Integer      bool         `json:"integer,omitempty"`
	MaxLength    int          `json:"maxLength,omitempty"`
	Suggestions  *[]string    `json:"suggestions,omitempty"`
}

type formOption struct {
	Value     string    `json:"value"`
	Label     string    `json:"label"`
	B24       string    `json:"b24,omitempty"`
	ShowIf    *formCond `json:"showIf,omitempty"`
	Exclusive bool      `json:"exclusive,omitempty"`
}

// formCond: {q, in} | {q, notIn} | {q, filled} | {all} | {any}.
type formCond struct {
	Q      string     `json:"q,omitempty"`
	In     []string   `json:"in,omitempty"`
	NotIn  []string   `json:"notIn,omitempty"`
	Filled bool       `json:"filled,omitempty"`
	All    []formCond `json:"all,omitempty"`
	Any    []formCond `json:"any,omitempty"`
}

type formLink struct {
	Href string `json:"href"`
	Text string `json:"text"`
}

// formCcFrom: the phone's country code follows another answer (Монголд → +976, Солонгост → +82).
type formCcFrom struct {
	Q   string            `json:"q"`
	Map map[string]string `json:"map"`
}

// formEnv is what a schema is drawn from besides the date.
type formEnv struct {
	PrivacyURL  string
	LangSchools []string // Сөүл: the D-4 schools list (iblock 55), suggested for "Одоо сурч буй хэлний бэлтгэлийн сургууль"
}

// formDef is one form: its questions and what a submission becomes.
type formDef struct {
	Slug         string
	BitrixFormID int
	schema       func(env formEnv, now time.Time) formSchema
	build        func(a formAnswers, s formSchema) formOutcome
	// suggestLangSchools: the schema wants the language-school list (seoul).
	suggestLangSchools bool
	// defaultResponsible: a new deal's responsible person (Bitrix24 user) when no consultant or origin deal says.
	defaultResponsible int64
}

// formOutcome is what a submission writes: the contact, the deal and the list lookups made when it is sent.
type formOutcome struct {
	CategoryID  int
	StageID     string
	TitleSuffix string
	Contact     map[string]any // LAST_NAME, NAME, BIRTHDATE, gender
	Phone       formPhone
	Email       string
	ParentPhone *formPhone
	Deal        map[string]any
	Lookups     []formLookup
}

// formLookup: a deal list field set by an option's name (kind dealEnum) or a Bitrix24 list element's name (iblock).
type formLookup struct {
	Field    string
	Names    []string
	Fallback string
	Single   bool
	Quiet    bool // a missing name with a fallback found gets no note
	Label    string
	Hint     string
	Iblock   int // a list element (iblock) instead of the field's own options
}

var regForms = map[string]*formDef{
	"undsen": {Slug: "undsen", BitrixFormID: 5, schema: undsenSchema, build: undsenBuild},
	"seoul":  {Slug: "seoul", BitrixFormID: 17, schema: seoulSchema, build: seoulBuild, suggestLangSchools: true},
	"d4":     {Slug: "d4", BitrixFormID: 3, schema: d4Schema, build: d4Build, defaultResponsible: 11},
}

// formSlugs in the order the index shows them.
var formSlugs = []string{"undsen", "seoul", "d4"}

const (
	fFormGender   = "UF_CRM_1788404690" // contact "Хүйс"
	fLangType     = "UF_CRM_1795068345" // deal "Хэлний онооны төрөл" (multiple list, matched by name)
	langTypeOther = "Бусад"
	fLangLevel    = "UF_CRM_1779951119" // "Хэлний бэлтгэлийн одоо сурч буй лэвэл"
	fScoreTopik   = "UF_CRM_1795355454" // TOPIK түвшин (list 1–6)
	fScoreIelts   = "UF_CRM_1795355675" // IELTS оноо (list 4.0–9.0)
	fScoreToefl   = "UF_CRM_1795355714" // TOEFL оноо (number)
	fEmployment   = "UF_CRM_1785636873" // "Ажил эрхлэлтийн байдал": status and graduation year in one list
	fFormProgram  = "UF_CRM_1785657202" // Элсэн орох хөтөлбөр (list element, iblock 61)
	fLangScore    = "UF_CRM_1785636278" // Хэлний оноо (text)
	fNoScorePlan  = "UF_CRM_1785636401" // Хэлний оноогүй
	fGradYear     = "UF_CRM_1782214436" // Хамгийн сүүлд сургууль төгссөн он (number)
	fEligVisa     = "UF_CRM_1779887855" // БНСУ-руу ... виз мэдүүлж байсан эсэх
	fEligParents  = "UF_CRM_1779949846" // Эцэг/эх ... хууль бусаар оршин сууж байсан эсэх
	fEligG1       = "UF_CRM_1792212830688"
	fFormSource   = "UF_CRM_1779886499" // Мэдээллийн эх сурвалж

	programIblock    = 61
	langSchoolIblock = 55
)

var langTypeNames = map[string]string{"TOPIK": "TOPIK", "IELTS": "IELTS", "TOEFL": "TOEFL", "NONE": "Байхгүй"}

func fptr(f float64) *float64 { return &f }

func opts(rows ...[3]string) []formOption {
	out := make([]formOption, len(rows))
	for i, r := range rows {
		out[i] = formOption{Value: r[0], Label: r[1], B24: r[2]}
	}
	return out
}

func personalQuestions(defaultCc string) []regQuestion {
	hint := "Монгол дугаар: 9911 2233"
	if defaultCc == "82" {
		hint = "Солонгос дугаар: 010-1234-5678"
	}
	return []regQuestion{
		{ID: "lastName", Type: "name", Label: "Овог (латинаар)", Hint: "Эцэг/эхийн бүтэн нэр, паспорт дээрхтэй адил. Жишээ: Tumurbaatar",
			Autocomplete: "family-name", Required: true},
		{ID: "firstName", Type: "name", Label: "Нэр (латинаар)", Hint: "Зөвхөн өөрийн нэр, паспорт дээрхтэй адил. Жишээ: Oyun-Erdene",
			Autocomplete: "given-name", Required: true},
		{ID: "birthdate", Type: "date", Label: "Төрсөн огноо", Birthdate: true, MinAge: 14, MaxAge: 60, Required: true},
		{ID: "gender", Type: "choice", Layout: "row", Label: "Хүйс", Required: true,
			Options: opts([3]string{"male", "Эрэгтэй", "1759"}, [3]string{"female", "Эмэгтэй", "1761"})},
		{ID: "phone", Type: "phone", Label: "Утасны дугаар", Hint: hint, DefaultCc: defaultCc, Required: true},
		{ID: "email", Type: "email", Label: "И-мэйл", Hint: "Байнга ашигладаг хаягаа бичнэ үү. Гэрээ, мэдэгдэл энэ хаяг руу очно.",
			Autocomplete: "email", Required: true},
	}
}

func languageQuestions() []regQuestion {
	var ielts []formOption
	for s := 4.0; s <= 9; s += 0.5 {
		v := strconv.FormatFloat(s, 'f', 1, 64)
		ielts = append(ielts, formOption{Value: v, Label: v})
	}
	var topik []formOption
	for n := 1; n <= 6; n++ {
		topik = append(topik, formOption{Value: strconv.Itoa(n), Label: strconv.Itoa(n)})
	}
	return []regQuestion{
		{ID: "langTests", Type: "multi", Label: "Танд ямар хэлний оноо байна вэ?", Hint: "Хэд хэдийг сонгож болно.", Required: true,
			Options: []formOption{
				{Value: "TOPIK", Label: "TOPIK (солонгос хэл)"},
				{Value: "IELTS", Label: "IELTS (англи хэл)"},
				{Value: "TOEFL", Label: "TOEFL (англи хэл)"},
				{Value: "NONE", Label: "Одоогоор оноо байхгүй", Exclusive: true},
			}},
		{ID: "topikLevel", Type: "choice", Layout: "row", Label: "TOPIK түвшин", Required: true,
			ShowIf: &formCond{Q: "langTests", In: []string{"TOPIK"}}, Options: topik},
		{ID: "ieltsScore", Type: "select", Label: "IELTS оноо", Required: true,
			ShowIf: &formCond{Q: "langTests", In: []string{"IELTS"}}, Options: ielts},
		{ID: "toeflScore", Type: "number", Label: "TOEFL оноо", Hint: "0–120", Integer: true, Min: fptr(0), Max: fptr(120), Required: true,
			ShowIf: &formCond{Q: "langTests", In: []string{"TOEFL"}}},
		{ID: "noScorePlan", Type: "choice", Label: "Оноогүй бол яаж элсэхээр төлөвлөж байна вэ?", Required: true,
			ShowIf: &formCond{Q: "langTests", In: []string{"NONE"}},
			Options: opts(
				[3]string{"placement", "Сургуулийн түвшин тогтоох шалгалт өгнө", "1507"},
				[3]string{"waiting", "TOPIK өгсөн, хариу хүлээж байна", "1509"},
				[3]string{"will_take", "TOPIK шалгалт өгнө", "1511"},
				[3]string{"lang_level", "Хэлний бэлтгэлийн түвшингээр элсэнэ", "1513"})},
	}
}

func langLevelQuestion(showIf *formCond) regQuestion {
	return regQuestion{ID: "langLevel", Type: "choice", Layout: "row", Label: "Хэлний бэлтгэлийн одоогийн түвшин (лэвэл)", Required: true,
		ShowIf: showIf,
		Options: opts([3]string{"1", "1", "217"}, [3]string{"2", "2", "219"}, [3]string{"3", "3", "221"}, [3]string{"4", "4", "223"},
			[3]string{"5", "5", "225"}, [3]string{"6", "6", "227"}, [3]string{"other", "Бусад", "229"})}
}

func programQuestion(allowPhd bool) regQuestion {
	o := []formOption{{Value: "ba", Label: "Бакалавр"}, {Value: "ma", Label: "Магистр"}}
	if allowPhd {
		o = append(o, formOption{Value: "phd", Label: "Доктор"})
	}
	return regQuestion{ID: "program", Type: "choice", Layout: "row", Label: "Ямар хөтөлбөрт элсэх вэ?", Required: true, Options: o}
}

func consentQuestion(privacyURL string) regQuestion {
	q := regQuestion{ID: "consent", Type: "consent", Required: true,
		Label: "Миний оруулсан мэдээлэл үнэн зөв бөгөөд Эдүлайн ХХК энэ мэдээллийг бүртгэл, зөвлөгөөний зорилгоор ашиглахыг зөвшөөрч байна."}
	if privacyURL != "" {
		q.Link = &formLink{Href: privacyURL, Text: "Нууцлалын бодлого"}
	}
	return q
}

func eligibilityQuestions() []regQuestion {
	return []regQuestion{
		{ID: "visaNote", Type: "note",
			Text: "Дараах асуултууд виз мэдүүлэх боломжийг урьдчилан шалгахад хэрэгтэй. Мэдээлэл зөвхөн таны зөвлөхөд харагдана."},
		{ID: "visaHistory", Type: "choice", Label: "Та өмнө нь Солонгос руу виз мэдүүлж байсан уу?", Required: true,
			Options: opts(
				[3]string{"never", "Үгүй, огт мэдүүлж байгаагүй", "149"},
				[3]string{"tourist_refused", "Аялалын виз мэдүүлээд татгалзсан", "151"},
				[3]string{"study_refused", "Сургалтын виз мэдүүлээд татгалзсан", "153"},
				[3]string{"visited", "Виз авч Солонгост очиж байсан", "155"},
				[3]string{"overstayed", "Хууль бусаар оршин сууж байсан", "2633"})},
		{ID: "parentsIllegalWarning", Type: "note", Tone: "warning",
			Text: "Дараах асуултад заавал үнэн зөв хариулна уу. Үүнийг нуувал виз мэдүүлэх шатанд татгалзсан хариу авч, таны цаг хугацаа, зардал дэмий үрэгдэнэ."},
		{ID: "parentsIllegal", Type: "choice", Label: "Эцэг, эх тань Солонгост хууль бусаар оршин сууж байсан уу?",
			Hint: "Заавал үнэн зөв хариулна уу — виз олгогдох эсэхийг шийднэ.", Required: true,
			Options: opts([3]string{"no", "Үгүй", "159"}, [3]string{"past", "Тийм, өмнө нь", "157"}, [3]string{"now", "Одоо оршин сууж байгаа", "161"})},
		{ID: "parentsG1", Type: "choice", Layout: "row",
			Label: "Эцэг, эх эсвэл асран хамгаалагч тань Солонгост G1 (цагаачлалын) виз хүсэж байсан уу?", Required: true,
			Options: opts([3]string{"no", "Үгүй", "2639"}, [3]string{"yes", "Тийм", "2637"})},
	}
}

func sourceQuestion() regQuestion {
	return regQuestion{ID: "source", Type: "select", Label: "Эдүлайны тухай хаанаас мэдсэн бэ?", Required: true,
		Options: opts(
			[3]string{"facebook", "Facebook", "91"}, [3]string{"instagram", "Instagram", "93"}, [3]string{"tiktok", "TikTok", "95"},
			[3]string{"website", "Вэбсайт", "1011"}, [3]string{"google", "Google хайлт", "1013"}, [3]string{"friend", "Танил", "97"},
			[3]string{"course", "Эдүлайн сургалт", "1015"}, [3]string{"expo", "Үзэсгэлэн (экспо)", "99"},
			[3]string{"agent", "Зуучлалын зөвлөх (D2, D4)", "101"}, [3]string{"print", "Хэвлэмэл зар", "1017"},
			[3]string{"fb_group", "Facebook групп", "1019"}, [3]string{"school_staff", "Сургуулийн монгол ажилтан", "1021"},
			[3]string{"other", "Бусад", "103"})}
}

// yearOptions: this year + 4 down to this year − 15.
func yearOptions(now time.Time) []formOption {
	var out []formOption
	for y := now.UTC().Year() + 4; y >= now.UTC().Year()-15; y-- {
		out = append(out, formOption{Value: strconv.Itoa(y), Label: strconv.Itoa(y)})
	}
	return out
}

func gradYearQuestion(now time.Time) regQuestion {
	return regQuestion{ID: "gradYear", Type: "select", Label: "Төгссөн эсвэл төгсөх он",
		Hint: "Хамгийн сүүлд төгссөн (эсвэл төгсөх) сургуулийнхаа он", Required: true,
		ShowIf: &formCond{Q: "eduStatus", Filled: true}, Options: yearOptions(now)}
}

// ---- answers ----

// formAnswers: the checked answers (forms_engine.go evaluate): strings, []string, float64, bool or formPhone.
type formAnswers map[string]any

func (a formAnswers) s(id string) string {
	switch v := a[id].(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

func (a formAnswers) list(id string) []string {
	v, _ := a[id].([]string)
	return v
}

func (a formAnswers) has(id string) bool { _, ok := a[id]; return ok }

func questionsByID(s formSchema) map[string]regQuestion {
	out := map[string]regQuestion{}
	for _, st := range s.Steps {
		for _, q := range st.Questions {
			out[q.ID] = q
		}
	}
	return out
}

// b24Of: the Bitrix24 list item of the answer's option ("" when the option has none).
func b24Of(q regQuestion, value string) string {
	for _, o := range q.Options {
		if o.Value == value {
			return o.B24
		}
	}
	return ""
}

func optionLabelOf(q regQuestion, value string) string {
	for _, o := range q.Options {
		if o.Value == value {
			return o.Label
		}
	}
	return value
}

func languageTypeLookup(tests []string) formLookup {
	if len(tests) == 0 {
		tests = []string{"NONE"}
	}
	var names []string
	for _, t := range tests {
		if n := langTypeNames[t]; n != "" {
			names = append(names, n)
		}
	}
	return formLookup{Field: fLangType, Names: names, Fallback: langTypeOther, Label: "Хэлний онооны төрөл", Hint: `Оноо нь "Хэлний оноо" талбарт бий.`}
}

// languageScoreText: "TOPIK 3; IELTS 6.5; TOEFL 90".
func languageScoreText(a formAnswers) string {
	tests := a.list("langTests")
	var parts []string
	if slices.Contains(tests, "TOPIK") && a.s("topikLevel") != "" {
		parts = append(parts, "TOPIK "+a.s("topikLevel"))
	}
	if slices.Contains(tests, "IELTS") && a.s("ieltsScore") != "" {
		parts = append(parts, "IELTS "+a.s("ieltsScore"))
	}
	if slices.Contains(tests, "TOEFL") && a.has("toeflScore") {
		parts = append(parts, "TOEFL "+a.s("toeflScore"))
	}
	return strings.Join(parts, "; ")
}

func languageScoreFields(a formAnswers, deal map[string]any) {
	if slices.Contains(a.list("langTests"), "TOEFL") {
		if v, ok := a["toeflScore"].(float64); ok {
			deal[fScoreToefl] = v
		}
	}
}

func languageScoreLookups(a formAnswers) []formLookup {
	tests := a.list("langTests")
	var out []formLookup
	if slices.Contains(tests, "TOPIK") && a.s("topikLevel") != "" {
		out = append(out, formLookup{Field: fScoreTopik, Names: []string{a.s("topikLevel")}, Single: true, Label: "TOPIK түвшин"})
	}
	if slices.Contains(tests, "IELTS") && a.s("ieltsScore") != "" {
		f, _ := strconv.ParseFloat(a.s("ieltsScore"), 64)
		out = append(out, formLookup{Field: fScoreIelts, Names: []string{strconv.FormatFloat(f, 'f', 1, 64)}, Single: true, Label: "IELTS оноо"})
	}
	return out
}

func programLookup(q map[string]regQuestion, a formAnswers) []formLookup {
	if a.s("program") == "" {
		return nil
	}
	return []formLookup{{Field: fFormProgram, Iblock: programIblock, Names: []string{optionLabelOf(q["program"], a.s("program"))}}}
}

func eligibilityFields(q map[string]regQuestion, a formAnswers, deal map[string]any) {
	deal[fEligVisa] = b24Of(q["visaHistory"], a.s("visaHistory"))
	deal[fEligParents] = b24Of(q["parentsIllegal"], a.s("parentsIllegal"))
	deal[fEligG1] = b24Of(q["parentsG1"], a.s("parentsG1"))
	deal[fFormSource] = b24Of(q["source"], a.s("source"))
}

// employmentLookup: "Ажил эрхлэлтийн байдал" mixes status and graduation year ("2027 онд ЕБС төгсөх сурагч"); a missing
// year option quietly falls back to the plain status.
func employmentLookup(status, gradYear string) *formLookup {
	type e struct {
		year  string // with %s for the year
		other string
	}
	names := map[string]e{
		"hs_student":  {"%s онд ЕБС төгсөх сурагч", "ЕБС сурагч"},
		"hs_grad":     {"", "ЕБС төгссөн - эрхэлсэн тодорхой ажилгүй"},
		"uni_student": {"%s онд Их сургууль төгсөх оюутан", "Бакалаврын оюутан"},
		"uni_grad":    {"", "Их сургууль төгссөн"},
		"ma_student":  {"", "Магистрын оюутан"},
		"working":     {"", "Ажил эрхэлдэг"},
	}
	x, ok := names[status]
	if !ok {
		return nil
	}
	want := []string{x.other}
	if x.year != "" && gradYear != "" {
		want = []string{fmt.Sprintf(x.year, gradYear)}
	}
	return &formLookup{Field: fEmployment, Names: want, Fallback: x.other, Single: true, Quiet: x.year != "", Label: "Ажил эрхлэлтийн байдал"}
}

func formContact(q map[string]regQuestion, a formAnswers) map[string]any {
	return map[string]any{"LAST_NAME": a.s("lastName"), "NAME": a.s("firstName"), "BIRTHDATE": a.s("birthdate"),
		fFormGender: b24Of(q["gender"], a.s("gender"))}
}

func phoneOf(a formAnswers, id string) *formPhone {
	p, ok := a[id].(formPhone)
	if !ok {
		return nil
	}
	return &p
}

// ---- Үндсэн анги (form 5): D-2 degree applicants; deal in ҮНДСЭН АНГИ mn (C7), or kr (C9) for students in Korea ----

const (
	fLivingIn = "UF_CRM_1782214266" // Хаанаас бүртгүүлж байгаагаа сонгох (the C7:NEW routing robot reads it)
	fGPA      = "UF_CRM_1785636985" // голч дүн (string)
	fKrCentre = "UF_CRM_1779950008" // Сурч байсан KR сургалтын төв
)

func undsenSchema(env formEnv, now time.Time) formSchema {
	personal := []regQuestion{
		{ID: "livingIn", Type: "choice", Layout: "row", Label: "Та одоо хаана амьдарч байна?", Required: true,
			Options: opts([3]string{"mn", "Монголд", "789"}, [3]string{"kr", "Солонгост", "791"})},
		{ID: "krNote", Type: "note", ShowIf: &formCond{Q: "livingIn", In: []string{"kr"}},
			Text: "Солонгост байгаа бол Сөүл салбарын формыг бөглөвөл илүү тохиромжтой.",
			Link: &formLink{Href: formsPath + "seoul", Text: "Сөүл салбарын форм руу шилжих"}},
	}
	for _, q := range personalQuestions("976") {
		if q.ID == "phone" {
			q.CcFrom = &formCcFrom{Q: "livingIn", Map: map[string]string{"kr": "82", "mn": "976"}}
		}
		personal = append(personal, q)
	}
	personal = append(personal, regQuestion{ID: "parentPhone", Type: "phone", Label: "Эцэг эсвэл эхийн утасны дугаар",
		Hint: "Яаралтай үед холбогдох дугаар", DefaultCc: "976", Required: true})

	ba, ma, phd := &formCond{Q: "program", In: []string{"ba"}}, &formCond{Q: "program", In: []string{"ma"}}, &formCond{Q: "program", In: []string{"phd"}}
	education := []regQuestion{
		programQuestion(true),
		{ID: "eduStatus", Type: "choice", Label: "Одоогийн байдал", Required: true, ShowIf: &formCond{Q: "program", Filled: true},
			Options: []formOption{
				{Value: "hs_student", Label: "Ерөнхий боловсролын сургуульд (ЕБС) сурч байгаа", ShowIf: ba},
				{Value: "hs_grad", Label: "ЕБС төгссөн", ShowIf: ba},
				{Value: "uni_student", Label: "Их сургуульд сурч байгаа", ShowIf: ba},
				{Value: "ba_student", Label: "Бакалаврт сурч байгаа", ShowIf: ma},
				{Value: "ba_grad", Label: "Бакалавр төгссөн", ShowIf: ma},
				{Value: "ma_student", Label: "Магистрт сурч байгаа", ShowIf: phd},
				{Value: "ma_grad", Label: "Магистр төгссөн", ShowIf: phd},
				{Value: "working", Label: "Ажил эрхэлдэг"},
			}},
		gradYearQuestion(now),
		{ID: "gpa", Type: "number", Label: "Голч дүн", Hint: "Жишээ: 3.4 (4-өөр) эсвэл 85 (100-аар). Мэдэхгүй бол хоосон орхино уу.",
			Min: fptr(0), Max: fptr(100), ShowIf: &formCond{Q: "eduStatus", Filled: true}},
	}

	language := []regQuestion{langLevelQuestion(&formCond{Q: "livingIn", In: []string{"kr"}})}
	language = append(language, languageQuestions()...)
	language = append(language,
		regQuestion{ID: "studiedKorean", Type: "choice", Layout: "row", Label: "Солонгос хэлний сургалтад суралцаж байсан уу?", Required: true,
			Options: []formOption{{Value: "yes", Label: "Тийм"}, {Value: "no", Label: "Үгүй"}}},
		regQuestion{ID: "krCentre", Type: "select", Label: "Аль сургалтын төвд?", Required: true,
			ShowIf: &formCond{Q: "studiedKorean", In: []string{"yes"}},
			Options: opts([3]string{"eduline", "Эдүлайн", "169"}, [3]string{"molly", "Molly class", "171"}, [3]string{"bolomj", "Боломж", "173"},
				[3]string{"ido", "Ido", "175"}, [3]string{"ganada", "Ganada", "177"}, [3]string{"sejong", "Сэжүн Хагдан", "179"},
				[3]string{"other", "Бусад", "181"})},
		regQuestion{ID: "krCentreOther", Type: "text", Label: "Сургалтын төвийн нэр", MaxLength: 100, Required: true,
			ShowIf: &formCond{Q: "krCentre", In: []string{"other"}}},
	)

	visa := append(eligibilityQuestions(), sourceQuestion(), consentQuestion(env.PrivacyURL))
	return formSchema{Slug: "undsen", Title: "Үндсэн анги — бүртгэл", Subtitle: "Солонгосын их, дээд сургуульд элсэх (D-2 виз)",
		Steps: []formStep{
			{ID: "personal", Title: "Хувийн мэдээлэл", Questions: personal},
			{ID: "education", Title: "Боловсрол", Questions: education},
			{ID: "language", Title: "Хэлний мэдлэг", Questions: language},
			{ID: "visa", Title: "Виз ба бусад", Questions: visa},
		}}
}

// undsenEmployment: the old "Ажил эрхлэлтийн байдал" items by status and year (ba_grad and ma_grad go by name).
var undsenEmployment = map[string]struct {
	byYear map[string]string
	other  string
}{
	"hs_student":  {map[string]string{"2027": "1515", "2028": "1517"}, "1527"},
	"hs_grad":     {nil, "1519"},
	"uni_student": {map[string]string{"2027": "1521", "2028": "1529"}, "1523"},
	"ba_student":  {map[string]string{"2027": "1521", "2028": "1529"}, "1523"},
	"ma_student":  {nil, "1525"},
	"working":     {nil, "1531"},
}

func undsenBuild(a formAnswers, s formSchema) formOutcome {
	q := questionsByID(s)
	deal := map[string]any{fLivingIn: b24Of(q["livingIn"], a.s("livingIn"))}
	if e, ok := undsenEmployment[a.s("eduStatus")]; ok {
		if v := e.byYear[a.s("gradYear")]; v != "" {
			deal[fEmployment] = v
		} else {
			deal[fEmployment] = e.other
		}
	}
	if y, err := strconv.Atoi(a.s("gradYear")); err == nil {
		deal[fGradYear] = y
	}
	if a.has("gpa") {
		deal[fGPA] = a.s("gpa")
	}
	deal[fLangScore] = languageScoreText(a)
	languageScoreFields(a, deal)
	if a.s("noScorePlan") != "" {
		deal[fNoScorePlan] = b24Of(q["noScorePlan"], a.s("noScorePlan"))
	}
	if a.s("krCentre") != "" {
		deal[fKrCentre] = b24Of(q["krCentre"], a.s("krCentre"))
	}
	if a.s("livingIn") == "kr" && a.s("langLevel") != "" {
		deal[fLangLevel] = b24Of(q["langLevel"], a.s("langLevel"))
	}
	eligibilityFields(q, a, deal)

	out := formOutcome{CategoryID: 7, StageID: "C7:NEW", TitleSuffix: "Үндсэн анги форм", Contact: formContact(q, a),
		Email: a.s("email"), ParentPhone: phoneOf(a, "parentPhone"), Deal: deal}
	if a.s("livingIn") == "kr" {
		out.CategoryID, out.StageID = 9, "C9:NEW"
	}
	if p := phoneOf(a, "phone"); p != nil {
		out.Phone = *p
	}
	out.Lookups = append([]formLookup{languageTypeLookup(a.list("langTests"))}, languageScoreLookups(a)...)
	if st := a.s("eduStatus"); st == "ba_grad" || st == "ma_grad" {
		out.Lookups = append(out.Lookups, *employmentLookup("uni_grad", a.s("gradYear")))
	}
	out.Lookups = append(out.Lookups, programLookup(q, a)...)
	return out
}

// ---- Сөүл салбар (form 17): students already in Korea (D-4 → D-2); deal in ҮНДСЭН АНГИ kr (C9) ----

const (
	fAgency     = "UF_CRM_1779951164" // Анх ирэхдээ зуучлуулсан компани
	fLangSchool = "UF_CRM_1779951046" // Сурч буй хэлний бэлтгэлийн сургуулийн нэр (text)
)

func seoulSchema(env formEnv, now time.Time) formSchema {
	schools := env.LangSchools
	if schools == nil {
		schools = []string{}
	}
	plans := append([]regQuestion{programQuestion(false)}, languageQuestions()...)
	plans = append(plans, consentQuestion(env.PrivacyURL))
	return formSchema{Slug: "seoul", Title: "Сөүл салбар — бүртгэл", Subtitle: "Солонгост хэлний бэлтгэлд сурч буй оюутнуудад",
		Steps: []formStep{
			{ID: "personal", Title: "Хувийн мэдээлэл", Questions: personalQuestions("82")},
			{ID: "langschool", Title: "Хэлний бэлтгэл", Questions: []regQuestion{
				{ID: "agency", Type: "select", Label: "Солонгост анх ямар компаниар дамжуулж ирсэн бэ?", Required: true,
					Options: opts(
						[3]string{"eduline", "Эдүлайн", "1833"}, [3]string{"self", "Хувиараа", "245"}, [3]string{"next", "Next Education", "231"},
						[3]string{"itop", "ITOP Edu", "233"}, [3]string{"setsoyu", "Sets Oyu", "235"}, [3]string{"edupia", "World Edupia", "237"},
						[3]string{"kjc", "KJC", "239"}, [3]string{"kline", "K line", "241"}, [3]string{"worldkorea", "World Korea", "243"},
						[3]string{"ace", "Ace education", "247"}, [3]string{"elite", "Elite garnet", "249"}, [3]string{"ido", "Ido class", "251"},
						[3]string{"nariin", "Nariin garts", "253"}, [3]string{"sr", "SR consulting", "255"}, [3]string{"lumo", "Lumo tour llc", "257"},
						[3]string{"hikorea", "Hi korea", "259"}, [3]string{"oneroad", "Oneroad llc", "261"}, [3]string{"other", "Бусад", "263"})},
				{ID: "langSchool", Type: "datalist", Label: "Одоо сурч буй хэлний бэлтгэлийн сургууль",
					Hint:      "Бичиж эхлэхэд жагсаалтаас санал болгоно. Байхгүй бол бүтэн нэрээр нь бичнэ үү.",
					MaxLength: 120, Required: true, Suggestions: &schools},
				langLevelQuestion(nil),
			}},
			{ID: "plans", Title: "Хэл ба хөтөлбөр", Questions: plans},
		}}
}

func seoulBuild(a formAnswers, s formSchema) formOutcome {
	q := questionsByID(s)
	deal := map[string]any{
		fAgency:     b24Of(q["agency"], a.s("agency")),
		fLangSchool: a.s("langSchool"),
		fLangLevel:  b24Of(q["langLevel"], a.s("langLevel")),
		fLangScore:  languageScoreText(a),
	}
	if a.s("noScorePlan") != "" {
		deal[fNoScorePlan] = b24Of(q["noScorePlan"], a.s("noScorePlan"))
	}
	languageScoreFields(a, deal)
	out := formOutcome{CategoryID: 9, StageID: "C9:NEW", TitleSuffix: "Сөүл салбар форм", Contact: formContact(q, a), Email: a.s("email"), Deal: deal}
	if p := phoneOf(a, "phone"); p != nil {
		out.Phone = *p
	}
	out.Lookups = append([]formLookup{languageTypeLookup(a.list("langTests"))}, languageScoreLookups(a)...)
	out.Lookups = append(out.Lookups, programLookup(q, a)...)
	return out
}

// ---- Хэлний бэлтгэл (form 3): D-4 language-programme applicants; deal in ХЭЛНИЙ БЭЛТГЭЛ (C5) ----
// Parents staying illegally now ("Одоо оршин сууж байгаа") → the deal goes straight to БҮРТГЭХ БОЛОМЖГҮЙ with the
// reason, as the trigger "Эцэг эх харлаж байсан" does for card edits.

const (
	fBlockedReason   = "UF_CRM_1788509955192" // Бүртгэх боломжгүй шалтгаан
	fConsultDate     = "UF_CRM_1790060023414" // Зөвлөгөө мэдээлэл авсан өдөр: the day the form was sent
	d4StageNew       = "C5:NEW"
	d4StageBlocked   = "C5:UC_41CK1S"
	reasonParentVisa = "1783" // Эцэг эхийн визний асуудалтай
)

func d4Schema(env formEnv, now time.Time) formSchema {
	return formSchema{Slug: "d4", Title: "Хэлний бэлтгэл — бүртгэл", Subtitle: "Солонгосын их сургуулийн хэлний бэлтгэлд суралцах (D-4 виз)",
		Steps: []formStep{
			{ID: "personal", Title: "Хувийн мэдээлэл", Questions: personalQuestions("976")},
			{ID: "status", Title: "Сургууль, ажил", Questions: []regQuestion{
				{ID: "eduStatus", Type: "choice", Label: "Одоогийн байдал", Required: true,
					Options: []formOption{
						{Value: "hs_student", Label: "Ерөнхий боловсролын сургуульд (ЕБС) сурч байгаа"},
						{Value: "hs_grad", Label: "ЕБС төгссөн"},
						{Value: "uni_student", Label: "Их сургуульд сурч байгаа"},
						{Value: "uni_grad", Label: "Их сургууль төгссөн"},
						{Value: "ma_student", Label: "Магистрт сурч байгаа"},
						{Value: "working", Label: "Ажил эрхэлдэг"},
					}},
				gradYearQuestion(now),
			}},
			{ID: "visa", Title: "Виз ба бусад", Questions: append(eligibilityQuestions(), sourceQuestion(), consentQuestion(env.PrivacyURL))},
		}}
}

func d4Build(a formAnswers, s formSchema) formOutcome {
	q := questionsByID(s)
	deal := map[string]any{}
	eligibilityFields(q, a, deal)
	if y, err := strconv.Atoi(a.s("gradYear")); err == nil {
		deal[fGradYear] = y
	}
	deal[fConsultDate] = time.Now().In(mongoliaZone).Format(time.DateOnly)
	out := formOutcome{CategoryID: 5, StageID: d4StageNew, TitleSuffix: "Хэлний бэлтгэл форм", Contact: formContact(q, a), Email: a.s("email"), Deal: deal}
	if a.s("parentsIllegal") == "now" {
		deal["stageId"] = d4StageBlocked // also moves an open D4 deal the student already has
		deal[fBlockedReason] = reasonParentVisa
		out.StageID = d4StageBlocked
	}
	if p := phoneOf(a, "phone"); p != nil {
		out.Phone = *p
	}
	if l := employmentLookup(a.s("eduStatus"), a.s("gradYear")); l != nil {
		out.Lookups = []formLookup{*l}
	}
	return out
}

// mongoliaZone: Asia/Ulaanbaatar (UTC+8, no summer time).
var mongoliaZone = time.FixedZone("ULAT", 8*60*60)
