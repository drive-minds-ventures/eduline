package crm

// D2 students via Seoul, "2. СОЛОНГОС" (SPA 1050 Үндсэн анги (kr), pipeline 27): the Seoul side of each
// application, from the documents to the school the student chose. Replaces Bitrix24 robot templates 419, 421, 423,
// 437, 439, 601, 623 and 671.

import "github.com/drive-minds-ventures/eduline/backend/internal/schoolinfo"

// SPA 1050 fields.
const (
	f1050Program = "UF_CRM_13_1788612651"    // Элсэн орох хөтөлбөр (Bitrix24 list 61)
	f1050Link    = "UF_CRM_13_1786430429"    // Онлайн бүртгэлийн линк
	f1050Chosen  = "UF_CRM_13_1791997308"    // ҮНДСЭН АНГИЙН СОНГОСОН СУРГУУЛЬ (list)
	f1050Major   = "UF_CRM_13_1791997173450" // ҮНДСЭН АНГИЙН МЭРГЭЖИЛ
	f1050Year    = "UF_CRM_13_1788959711"    // Элсэлтийн он
	f1050Season  = "UF_CRM_13_1786430257"    // Элсэлтийн улирал
	f1050DocsMN  = "UF_CRM_13_MN_DOCS_SENT"  // Монголоос материал илгээсэн огноо
)

// f1050Choices: the five school choices. Each is its own Bitrix24 list (37, 39, 41, 43, 45), so a school has a
// different element id in each.
var f1050Choices = [5]string{
	"UF_CRM_13_1786430297", // Сонгосон сургууль
	"UF_CRM_13_1786430324", // 2 дахь сургууль сонгох
	"UF_CRM_13_1786430340", // 3 дахь сургууль сонгох
	"UF_CRM_13_1786430379", // 4 дэх сургууль сонгох
	"UF_CRM_13_1786430399", // 5 дахь сургууль сонгох
}

// The majors for each choice: 1 дэх … 5 дах мэргэжил.
const f1050Majors = "{=Document:UF_CRM_13_1789723148}{=Document:UF_CRM_13_1789723156}{=Document:UF_CRM_13_1789723165}" +
	"{=Document:UF_CRM_13_1789723175}{=Document:UF_CRM_13_1789723186}"

// Бусад (a school not on the lists) in each choice list, and in ҮНДСЭН АНГИЙН СОНГОСОН СУРГУУЛЬ.
var krOtherIDs = [5]int{217, 1441, 335, 393, 451}

const krOtherChosen = 2911

func init() { codePipelines = append(codePipelines, d2krKorea) }

var d2krKorea = codePipeline{EntityTypeID: 1050, CategoryID: 27, Name: "2. СОЛОНГОС", Stages: []codeStage{
	// 2.1. МАТЕРИАЛ БҮРДҮҮЛЭЛТ: the documents e-mail.
	{Stage: "DT1050_27:NEW", Template: 419, Run: func(x *robot) error {
		return x.Email("documents-email", "1050-419-0")
	}},
	// 2.2.2. ONLINE БҮРТГЭЛ: the online application link of each school the student chose, for their programme.
	{Stage: "DT1050_27:PREPARATION", Template: 421, Run: func(x *robot) error {
		s, err := x.School(f1050Choices[:]...)
		if err != nil || s == nil {
			return err
		}
		if url := s.Link(schoolinfo.D2, x.Degree(f1050Program)); url != "" {
			return x.Set("link", map[string]any{f1050Link: url})
		}
		return nil
	}},
	// 2.3.1 ЯРИЛЦЛАГАД ОРОХ: a choice with no interview → 2.4. СУРГУУЛИЙН ХАРИУ ХҮЛЭЭХ; otherwise the interview e-mail.
	{Stage: "DT1050_27:CLIENT", Template: 423, Run: func(x *robot) error {
		s, err := x.School(f1050Choices[:]...)
		if err != nil {
			return err
		}
		if s != nil && s.Interview(schoolinfo.D2, x.Degree(f1050Program)) == "no" {
			return x.Move("no-interview", "DT1050_27:UC_658QFR")
		}
		return x.Email("interview-email", "1050-423-0")
	}},
	// СОНГОСОН СУРГУУЛЬ: the majors into one field, the chosen school, then the student into 3. СОНГОСОН СУРГУУЛЬ.
	{Stage: "DT1050_27:SUCCESS", Template: 437, Run: func(x *robot) error {
		if err := x.Set("majors", map[string]any{f1050Major: f1050Majors}); err != nil {
			return err
		}
		s, err := x.School(f1050Choices[:]...)
		if err != nil {
			return err
		}
		chosen := 0
		if s != nil {
			chosen = s.BitrixChosen
		} else if x.AnyIs(f1050Choices[:1], krOtherIDs[0]) || x.AnyIs(f1050Choices[1:2], krOtherIDs[1]) || x.AnyIs(f1050Choices[2:3], krOtherIDs[2]) ||
			x.AnyIs(f1050Choices[3:4], krOtherIDs[3]) || x.AnyIs(f1050Choices[4:], krOtherIDs[4]) {
			chosen = krOtherChosen
		}
		if chosen != 0 {
			if err := x.Set("chosen", map[string]any{f1050Chosen: chosen}); err != nil {
				return err
			}
		}
		// Bitrix24 put the option's id in the title, not its name.
		return x.Copy("chosen-school-item", "{=Document:TITLE} - {=Document:"+f1050Chosen+"}", 35, "DT1050_35:NEW", nil)
	}},
	// ТЭНЦЭЭГҮЙ: the e-mail that the student wasn't admitted.
	{Stage: "DT1050_27:FAIL", Template: 439, Run: func(x *robot) error {
		return x.Email("not-admitted-email", "1050-439-0")
	}},
	// 2.2.1. ОНЛАЙН БҮРТГЭЛИЙН МЭДЭЭЛЭЛ: the online application e-mail.
	{Stage: "DT1050_27:UC_LCDFHV", Template: 601, Run: func(x *robot) error {
		return x.Email("online-application-email", "1050-601-0")
	}},
	// 2.4.1. ТЭНЦСЭН СУРГУУЛЬ: the e-mail that the student was admitted.
	{Stage: "DT1050_27:UC_ME3XE2", Template: 623, Run: func(x *robot) error {
		return x.Email("admitted-email", "1050-623-0")
	}},
	// 2.4. СУРГУУЛИЙН ХАРИУ ХҮЛЭЭХ: the e-mail on waiting for the school's answer.
	{Stage: "DT1050_27:UC_658QFR", Template: 671, Run: func(x *robot) error {
		return x.Email("school-answer-email", "1050-671-0")
	}},
}}
