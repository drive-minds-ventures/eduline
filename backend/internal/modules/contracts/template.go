package contracts

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

// TemplateVersion names the text below. Bump it whenever the wording changes: a signature records the version
// and the exact text it was given, and the app must send back the hash of what it showed.
//
// DRAFT: this is a working draft written by the dev team, not reviewed by a lawyer. Replace it with the
// approved contract (and the company's registration details) before the feature is turned on for students.
const TemplateVersion = "draft-2026-12"

// Draft is true while the text above is not the approved contract; the app shows a "Төсөл" tag.
const Draft = true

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

// Party is what the contract needs to know about the student.
type Party struct {
	FirstName, LastName string
	BirthDate           *time.Time
	Group               string // academy | language | higher
	ApplyFrom           string // mn | kr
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

type service struct {
	title, subject string
	scope          []string
}

func serviceFor(p Party) service {
	switch p.Group {
	case "academy":
		return service{
			title:   "Сургалтын гэрээ",
			subject: "Солонгос хэлний сургалтад хамруулах",
			scope: []string{
				"Сонгосон анги, цагийн хуваарийн дагуу солонгос хэлний хичээл заах.",
				"Сургалтын материал, явцын шалгалт, ирцийн мэдээллийг аппаар хүргэх.",
				"Түвшин ахих, TOPIK шалгалтад бэлтгэхэд зөвлөгөө өгөх.",
			},
		}
	case "language":
		return service{
			title:   "Элсэлтийн үйлчилгээний гэрээ",
			subject: "БНСУ-ын хэлний бэлтгэлийн сургуульд элсүүлэх (D-4 виз)",
			scope: []string{
				"Хэлний сургууль сонгох, элсэлтийн нөхцөлийг тайлбарлах зөвлөгөө өгөх.",
				"Элсэлтийн материалыг бүрдүүлэх, шалгах, сургуульд илгээх.",
				"D-4 визийн бичиг баримтыг бүрдүүлэхэд туслах, ярилцлагад бэлтгэх.",
				"Солонгост очих, байрлах хүртэлх алхмуудыг аппаар мэдээлэх.",
			},
		}
	default: // higher
		s := service{
			title:   "Элсэлтийн үйлчилгээний гэрээ",
			subject: "БНСУ-ын их, дээд сургуульд элсүүлэх",
			scope: []string{
				"Их сургууль, хөтөлбөр сонгох зөвлөгөө өгөх.",
				"Өргөдлийн материал, сургалтын төлөвлөгөө, эссэ бэлтгэх, засварлахад туслах.",
				"Өргөдлийг сургуульд илгээх, хариуг хянах.",
			},
		}
		if p.ApplyFrom != "kr" {
			s.subject += " (D-2 виз)"
			s.scope = append(s.scope, "D-2 визийн бичиг баримтыг бүрдүүлэхэд туслах.")
		}
		return s
	}
}

// Render fills the draft for one student. `today` is the date printed on the contract.
func Render(p Party, today time.Time) Document {
	svc := serviceFor(p)
	birth := "[төрсөн огноо]"
	if p.BirthDate != nil {
		birth = p.BirthDate.Format("2006.01.02")
	}
	name := p.fullName()
	return Document{
		Title: svc.title,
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
				Heading: "2. Гэрээний зүйл",
				Paragraphs: []string{
					fmt.Sprintf("«Эдүлайн» нь Суралцагчийг %s үйлчилгээг энэ гэрээнд заасан нөхцөлөөр үзүүлж, Суралцагч үйлчилгээний төлбөрийг тохирсон хугацаанд төлнө.", svc.subject),
				},
			},
			{
				Heading:    "3. Үйлчилгээний хүрээ",
				Paragraphs: svc.scope,
			},
			{
				Heading: "4. Үйлчилгээний төлбөр",
				Paragraphs: []string{
					"Үйлчилгээний төлбөрийн хэмжээ, төлөх хуваарийг гэрээний хавсралт болох төлбөрийн төлөвлөгөөгөөр тогтооно. Төлбөрийг бүрэн, эсвэл хуваан төлж болно.",
					"Сургуулийн бүртгэлийн хураамж, сургалтын төлбөр, визийн хураамж, орчуулга, нотариат зэрэг гуравдагч этгээдэд төлөх зардал үйлчилгээний төлбөрт ороогүй бөгөөд Суралцагч өөрөө хариуцна.",
				},
			},
			{
				Heading: "5. «Эдүлайн»-ий үүрэг",
				Paragraphs: []string{
					"Гэрээний 3-т заасан үйлчилгээг мэргэжлийн түвшинд, цаг хугацаанд нь үзүүлэх.",
					"Суралцагчийн өргөдөл, бичиг баримтын явцыг аппаар тогтмол мэдээлэх.",
					"Суралцагчийн хувийн мэдээллийг зөвхөн энэ гэрээний зорилгоор ашиглаж, хадгалах.",
				},
			},
			{
				Heading: "6. Суралцагчийн үүрэг",
				Paragraphs: []string{
					"Үнэн зөв мэдээлэл, бичиг баримтыг тохирсон хугацаанд гаргаж өгөх.",
					"Үйлчилгээний төлбөрийг төлбөрийн төлөвлөгөөний дагуу төлөх.",
					"Сургууль, элчин сайдын яамны шийдвэр «Эдүлайн»-аас хамаарахгүй гэдгийг ойлгож хүлээн зөвшөөрөх.",
				},
			},
			{
				Heading: "7. Гэрээг цуцлах, төлбөр буцаах",
				Paragraphs: []string{
					"Аль нэг тал гэрээг цуцлах бол нөгөө талдаа бичгээр (апп, и-мэйлээр) мэдэгдэнэ.",
					"Төлбөр буцаах нөхцөлийг төлбөрийн төлөвлөгөөнд заана. Аль хэдийн үзүүлсэн үйлчилгээ, гуравдагч этгээдэд төлсөн зардлыг буцаахгүй.",
				},
			},
			{
				Heading: "8. Бусад",
				Paragraphs: []string{
					"Суралцагч 18 нас хүрээгүй бол гэрээг эцэг, эх эсвэл хууль ёсны асран хамгаалагч нь хамт баталгаажуулна.",
					"Талууд энэ гэрээг цахимаар байгуулж болох бөгөөд Суралцагч аппад нэрээ бичиж, гарын үсэг зурснаар цаасан гэрээтэй адил хүчинтэй байна.",
					"Гэрээтэй холбоотой маргааныг талууд эхлээд зөвшилцөж, шийдэгдээгүй бол Монгол Улсын хууль тогтоомжийн дагуу шүүхээр шийдвэрлүүлнэ.",
				},
			},
		},
	}
}
