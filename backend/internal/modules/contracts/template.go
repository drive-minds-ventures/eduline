package contracts

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/contractdoc"
)

// TemplateVersion names the contract text the app sets itself, from the company's own contracts (contractdoc/templates,
// the 20 Dec 2026 texts, laid out again on the 24th and 25th), for demo and test students and where there is no Bitrix24. Bump it when a template changes: a
// signature records the version and the exact text, and the app must send back the hash of what it showed.
const TemplateVersion = "contract-2026-12-25"

// TrainingTemplateVersion is TemplateVersion for a class's contract (template 63).
const TrainingTemplateVersion = "contract-2026-12-25-training"

// TrainingDraftVersion names the text below, which a real student gets where the company's contract can't be filled in:
// the class has no monthly fee yet, or an app from before it (1.4 and older) can't ask for the register number and the
// parent's phone. Those apps must still be able to sign.
//
// DRAFT: written by the dev team, not reviewed by a lawyer.
const TrainingDraftVersion = "draft-2026-12-training"

type Section struct {
	Heading    string   `json:"heading"`
	Paragraphs []string `json:"paragraphs"`
}

type Document struct {
	Title    string    `json:"title"`
	Sections []Section `json:"sections"`
}

// Hash is the hex SHA-256 of the document's canonical JSON. The app echoes it when signing so we know the
// student signed this exact text.
func (d Document) Hash() string {
	b, _ := json.Marshal(d)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// TrainingTerms holds the selected class details printed inside a training contract.
type TrainingTerms struct {
	CourseTitle   string
	LevelCode     string
	ClassName     string
	ScheduleLabel string
	ScheduleDays  string
	ScheduleTime  string
	Location      string
	TeacherName   string
	StartsOn      *time.Time
	MonthlyFee    int   // tögrög; 0 = staff haven't set it
	Number        int64 // the enrollment's contract number
}

// Party is what the contract needs to know about the student.
type Party struct {
	FirstName, LastName string
	BirthDate           *time.Time
	Group               string // academy | language | higher
	ApplyFrom           string // mn | kr
	Training            *TrainingTerms
	// Known: what else we know, by the contract's placeholder ({ContactPhone}).
	Known map[string]string
}

func (p Party) fullName() string {
	n := p.LastName + " " + p.FirstName
	if p.LastName == "" || p.FirstName == "" {
		n = p.LastName + p.FirstName
	}
	if n == "" {
		return "[Овог Нэр]"
	}
	return n
}

// knownName is the name the contract prints, "" when we don't have both parts of it.
func (p Party) knownName() string {
	if strings.TrimSpace(p.LastName) == "" || strings.TrimSpace(p.FirstName) == "" {
		return ""
	}
	return strings.Join(strings.Fields(p.LastName+" "+p.FirstName), " ")
}

// contractTemplateFor: the company's contract for the student's programme: the class (63), the language course (55),
// a university from Korea (53) or from Mongolia (61).
func contractTemplateFor(p Party) string {
	switch {
	case p.Training != nil || p.Group == "academy":
		return "63"
	case p.Group == "language":
		return "55"
	case p.ApplyFrom == "kr":
		return "53"
	}
	return "61"
}

// Render sets the company's own contract as sections, filled in for a demo or test student: made-up values where we
// know none (contractdoc.Sample). `today` is the date printed on it.
func Render(p Party, today time.Time) (Document, error) {
	doc, _, err := render(p, today)
	return doc, err
}

// wordFill is what a contract the app set itself was filled in with, so its signed copy can be the Word file.
type wordFill struct {
	Template string            `json:"template"`
	Values   map[string]string `json:"values"`
}

func render(p Party, today time.Time) (Document, *wordFill, error) {
	return renderWith(p, today, func(id string, _ []contractdoc.Para, known map[string]string) map[string]string {
		return contractdoc.Sample(id, today, known)
	})
}

// renderReal is render for a real student: nothing made up, "-" where we know nothing.
func renderReal(p Party, today time.Time) (Document, *wordFill, error) {
	return renderWith(p, today, func(_ string, paras []contractdoc.Para, known map[string]string) map[string]string {
		return contractdoc.Real(paras, today, known)
	})
}

func renderWith(p Party, today time.Time, fill func(id string, paras []contractdoc.Para, known map[string]string) map[string]string) (Document, *wordFill, error) {
	id := contractTemplateFor(p)
	paras, ok, err := contractdoc.Template(id)
	if err != nil || !ok {
		return Document{}, nil, fmt.Errorf("contract template %s: found %v: %w", id, ok, err)
	}
	known := maps.Clone(p.Known)
	if known == nil {
		known = map[string]string{}
	}
	known["ContactLastName"], known["ContactName"] = p.LastName, p.FirstName
	if tr := p.Training; tr != nil {
		known["UfCrm1781515601"] = strings.TrimSpace(tr.LevelCode)
		known["UfCrm1791775656"] = strings.TrimSpace(tr.ClassName)
		known["UfCrm1791776987"] = joined(tr.ScheduleLabel, tr.ScheduleDays, tr.ScheduleTime)
		known["UfCrm1791776373"] = strings.TrimSpace(tr.Location)
		known["UfCrm1782108767Name"] = strings.TrimSpace(tr.TeacherName)
		if tr.StartsOn != nil {
			known["UfCrm1782108610"] = tr.StartsOn.Format("2006.01.02")
		}
		if tr.MonthlyFee > 0 {
			known["OpportunityAccount"] = thousands(tr.MonthlyFee)
		}
	}
	values := fill(id, paras, known)
	return document(contractdoc.Fill(paras, values)), &wordFill{Template: id, Values: values}, nil
}

// thousands: 330000 → "330,000".
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// joined puts the parts that say something together: "7 хоногт 3 удаа · Да, Лх, Ба · 10:00".
func joined(parts ...string) string {
	var out []string
	for _, s := range parts {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, " · ")
}

var spaces = regexp.MustCompile(`[ \t]+`)

// document groups a contract's paragraphs under its headings: the bold, centred ones. The first are its title.
func document(paras []contractdoc.Para) Document {
	var d Document
	text := func(p contractdoc.Para) string { return strings.TrimSpace(spaces.ReplaceAllString(p.Text, " ")) }
	i := 0
	for ; i < len(paras) && paras[i].Bold && paras[i].Align == "C"; i++ {
		d.Title = strings.TrimSpace(d.Title + " " + text(paras[i]))
	}
	d.Sections = []Section{{Heading: "Гэрээний талууд", Paragraphs: []string{}}}
	for _, p := range paras[i:] {
		if p.Bold && p.Align == "C" {
			d.Sections = append(d.Sections, Section{Heading: text(p), Paragraphs: []string{}})
			continue
		}
		last := &d.Sections[len(d.Sections)-1]
		last.Paragraphs = append(last.Paragraphs, text(p))
	}
	return d
}

// renderTraining is the draft (TrainingDraftVersion).
func renderTraining(p Party, tr *TrainingTerms, today time.Time) Document {
	birth := "[төрсөн огноо]"
	if p.BirthDate != nil {
		birth = p.BirthDate.Format("2006.01.02")
	}
	name := p.fullName()

	courseLabel := strings.TrimSpace(tr.CourseTitle)
	if tr.LevelCode != "" && !strings.Contains(courseLabel, tr.LevelCode) {
		courseLabel = strings.TrimSpace(tr.LevelCode + " · " + courseLabel)
	}
	if courseLabel == "" {
		courseLabel = "Солонгос хэлний сургалт"
	}

	classDetails := []string{fmt.Sprintf("Сонгосон түвшин, анги: %s, %s.", courseLabel, tr.ClassName)}
	if sched := joined(tr.ScheduleLabel, tr.ScheduleDays, tr.ScheduleTime); sched != "" {
		classDetails = append(classDetails, "Хичээлийн хуваарь: "+sched+".")
	}
	if loc := strings.TrimSpace(tr.Location); loc != "" {
		classDetails = append(classDetails, "Хичээллэх хэлбэр / байршил: "+loc+".")
	}
	if teacher := strings.TrimSpace(tr.TeacherName); teacher != "" {
		classDetails = append(classDetails, "Хариуцсан багш: "+teacher+".")
	}
	if tr.StartsOn != nil {
		classDetails = append(classDetails, "Эхлэх огноо: "+tr.StartsOn.Format("2006.01.02")+".")
	}

	return Document{
		Title: "Сургалтын гэрээ",
		Sections: []Section{
			{
				Heading: "1. Гэрээний талууд",
				Paragraphs: []string{
					fmt.Sprintf("Энэхүү гэрээг %s-ны өдөр Улаанбаатар хотод дараах талууд байгуулав.", today.Format("2006.01.02")),
					"Үйлчилгээ үзүүлэгч: «Эдүлайн» ХХК (регистрийн дугаар [_______], хаяг [_______]), цаашид «Эдүлайн» гэх.",
					fmt.Sprintf("Үйлчлүүлэгч: %s (төрсөн огноо %s), цаашид «Суралцагч» гэх.", name, birth),
				},
			},
			{
				Heading:    "2. Гэрээний зүйл ба сонгосон анги",
				Paragraphs: append([]string{"«Эдүлайн» нь Суралцагчийг дараах солонгос хэлний сургалтын ангид суралцуулж, Суралцагч сургалтын төлбөрийг тогтоосон хугацаанд төлнө."}, classDetails...),
			},
			{
				Heading: "3. Сургалтын хүрээ",
				Paragraphs: []string{
					"Сонгосон анги, цагийн хуваарийн дагуу солонгос хэлний хичээлийг хөтөлбөрийн дагуу заана.",
					"Сургалтын ахиц, ирцийн бүртгэл, түвшин ахих шалгалтын мэдээллийг Eduline аппаар хүргэнэ.",
					"Тухайн түвшний төгсөлтийн шалгалтад тэнцсэнээр дараагийн түвшний ангид элсэх эрх нээгдэнэ.",
				},
			},
			{
				Heading: "4. Сургалтын төлбөр ба анги идэвхжих нөхцөл",
				Paragraphs: []string{
					"Сургалтын төлбөрийг тухайн ангийн хуваарь, салбарын батлагдсан үнийн санал, нэхэмжлэлийн дагуу төлнө.",
					"Энэхүү гэрээг Суралцагч (18 нас хүрээгүй бол эцэг, эх эсвэл хууль ёсны асран хамгаалагчийн хамт) баталгаажуулж, сургалтын төлбөр баталгаажсаны дараа таны суудлын бүртгэл албан ёсоор идэвхжинэ.",
				},
			},
			{
				Heading: "5. «Эдүлайн»-ий үүрэг",
				Paragraphs: []string{
					"Гэрээний 2 ба 3-т заасан сургалтыг батлагдсан хөтөлбөр, хуваарийн дагуу чанартай зохион байгуулах.",
					"Суралцагчийн ирц, хичээлийн ахиц болон шалгалтын дүнг аппаар тогтмол мэдээлэх.",
					"Суралцагчийн хувийн мэдээллийг зөвхөн сургалт зохион байгуулах зорилгоор ашиглаж, хамгаалах.",
				},
			},
			{
				Heading: "6. Суралцагчийн үүрэг",
				Paragraphs: []string{
					"Хичээлд цагтаа тогтмол хамрагдаж, багшийн өгсөн даалгавар, түвшний шалгалтыг хугацаанд нь гүйцэтгэх.",
					"Сургалтын төвийн дотоод журам, сургалтын төлбөр төлөх хугацааг чанд баримтлах.",
					"Төлбөрийн баримт болон хувийн мэдээллээ үнэн зөв бүртгүүлэх.",
				},
			},
			{
				Heading: "7. Гэрээг цуцлах, төлбөр буцаах",
				Paragraphs: []string{
					"Аль нэг тал гэрээг цуцлах бол нөгөө талдаа бичгээр (апп, и-мэйлээр) мэдэгдэнэ.",
					"Хичээл эхэлснээс хойших төлбөрийн буцаалт болон анги шилжүүлгийг сургалтын төвийн дотоод журмын дагуу шийдвэрлэнэ. Аль хэдийн орсон хичээлийн зардлыг буцаахгүй.",
				},
			},
			{
				Heading: "8. Бусад",
				Paragraphs: []string{
					"Суралцагч 18 нас хүрээгүй бол гэрээг эцэг, эх эсвэл хууль ёсны асран хамгаалагч нь хамт баталгаажуулна.",
					"Талууд энэ гэрээг цахимаар байгуулж болох бөгөөд Суралцагч аппад нэрээ бичиж, гарын үсэг зурснаар цаасан гэрээтэй адил хүчинтэй байна.",
					"Гэрээтэй холбоотой маргааныг талууд эхлээд зөвшилцөж, шийдэгдээгүй бол Монгол Улсын хууль тогтоомжийн дагуу шүүхээр шийдэгдүүлнэ.",
				},
			},
		},
	}
}
