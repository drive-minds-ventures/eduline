package crm

// D2 Mongolia students, "1. СУРГУУЛЬ" (SPA 1046 Үндсэн анги (mn), pipeline 25): applications and admission, one item
// per school the student applies to. Replaces Bitrix24 robot templates 379, 381, 383, 385, 387, 443, 447, 449, 589,
// 489, 665, 675 and 677.
//
// Each item holds its school in one of five fields (Сонгосон сургууль, then the 2nd–5th choice), each a Bitrix24 list
// of its own with its own element ids. What differs per school is in app.school_info (robot.School).

import (
	"fmt"
	"strings"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/schoolinfo"
)

// SPA 1046 fields of this pipeline.
const (
	f1046OtherSchool   = "UF_CRM_11_1795444574"    // Бусад сургуулийн нэр
	f1046SchoolName    = "UF_CRM_11_SCHOOL_NAME"   // Сургуулийн нэр (имэйлд)
	f1046SchoolKorean  = "UF_CRM_11_1786946324"    // Сургуулийн нэр /Солонгос/
	f1046SchoolAddress = "UF_CRM_11_1786946344"    // Сургуулийн хаяг
	f1046SchoolPhone   = "UF_CRM_11_1786946357"    // Сургуулийн дугаар
	f1046ApplyLink     = "UF_CRM_11_1785667460"    // Онлайн бүртгэлийн линк
	f1046Dorm          = "UF_CRM_11_1792008066919" // ⭐ Дотуур байрны бүртгэл хийлгэх эсэх
	f1046Admitted      = "UF_CRM_11_1788692381632" // Сургуульдаа тэнцсэн эсэх
	f1046StudentChoice = "UF_CRM_11_1785668237"    // Оюутны сонголт
)

// f1046Choice: the five school fields (Bitrix24 lists 37, 39, 41, 43, 45), and f1046Majors the major for each.
var (
	f1046Choice = [5]string{
		"UF_CRM_11_1785406270", // Сонгосон сургууль
		"UF_CRM_11_1785641792", // 2 дахь сургууль сонгох
		"UF_CRM_11_1785641824", // 3 дахь сургууль сонгох
		"UF_CRM_11_1785641852", // 4 дэх сургууль сонгох
		"UF_CRM_11_1785641877", // 5 дахь сургууль сонгох
	}
	f1046Majors = [5]string{
		"UF_CRM_11_1789723086", // 1 дэх мэргэжил
		"UF_CRM_11_1789723093", // 2 дах мэргэжил
		"UF_CRM_11_1789723102", // 3 дах мэргэжил
		"UF_CRM_11_1789723116", // 4 дэх мэргэжил
		"UF_CRM_11_1789723124", // 5 дах мэргэжил
	}
	// otherSchool1046: "Бусад" (other) in each school list: its name is typed in Бусад сургуулийн нэр.
	otherSchool1046 = [5]int{217, 1441, 335, 393, 451}
)

// Options and list elements.
const (
	programB        = 717  // Элсэн орох хөтөлбөр (list 61): bachelor's
	programM        = 719  // Элсэн орох хөтөлбөр: master's
	dormNo1046      = 2473 // Дотуур байрны бүртгэл хийлгэх эсэх: Үгүй
	admitted1046    = 1813 // Сургуульдаа тэнцсэн эсэх: ТЭНЦСЭН
	chosen1046      = 1551 // Оюутны сонголт: Сонгосон
	soongsilChoice1 = 537  // Soongsil University in Сонгосон сургууль
	soongsilUni     = 2557 // ҮНДСЭН АНГИЙН ИХ СУРГУУЛЬ: Soongsil University
)

// schoolNameFormula1046: the school's name for the e-mails: the chosen element's name, or the typed name for "Бусад".
var schoolNameFormula1046 = func() string {
	parts := make([]string, len(f1046Choice))
	for i, f := range f1046Choice {
		parts[i] = fmt.Sprintf("if({=Document:%s}=%d,{=Document:%s},{=Document:%s > printable})", f, otherSchool1046[i],
			f1046OtherSchool, f)
	}
	return "=" + strings.Join(parts, "&")
}()

// majorText1046: the five majors run together (only the school's own is filled).
var majorText1046 = func() string {
	var b strings.Builder
	for _, f := range f1046Majors {
		b.WriteString("{=Document:" + f + "}")
	}
	return b.String()
}()

// d2mnSchoolAddress writes where the school's papers go on the item: the mailing sheet is made from these fields. What
// we don't know stays as it is.
func d2mnSchoolAddress(x *robot) error {
	s, err := x.School(f1046Choice[:]...)
	if err != nil || s == nil {
		return err
	}
	fields, a := map[string]any{}, s.Address()
	for code, v := range map[string]string{f1046SchoolKorean: a.Office, f1046SchoolAddress: a.Address, f1046SchoolPhone: a.Phone} {
		if v != "" && x.Text(code) != v {
			fields[code] = v
		}
	}
	if len(fields) == 0 {
		return nil
	}
	return x.Set("address", fields)
}

func init() { codePipelines = append(codePipelines, d2mnSchool1) }

var d2mnSchool1 = codePipeline{EntityTypeID: 1046, CategoryID: 25, Name: "1. СУРГУУЛЬ", Stages: []codeStage{
	// 1.0. ГЭРЭЭ БАЙГУУЛСАН ОЮУТНУУД: the school's admissions office and address, then on to 1.1.
	{Stage: "DT1046_25:NEW", Template: 379, Run: func(x *robot) error {
		if err := d2mnSchoolAddress(x); err != nil {
			return err
		}
		return x.Move("to-documents", "DT1046_25:UC_DGBEVJ")
	}},
	// 1.2.1 ОНЛАЙН БҮРТГЭЛ МЭДЭЭЛЭЛ: the school's online application site for the programme, then the e-mail.
	{Stage: "DT1046_25:PREPARATION", Template: 381, Run: func(x *robot) error {
		s, err := x.School(f1046Choice[:]...)
		if err != nil {
			return err
		}
		if s != nil {
			if url := s.Link(schoolinfo.D2, x.Degree(f1046Program)); url != "" {
				if err := x.Set("apply-link", map[string]any{f1046ApplyLink: url}); err != nil {
					return err
				}
			}
		}
		return x.Email("online-registration-email", "1046-381-0")
	}},
	// 1.4. ЯРИЛЦЛАГАД ОРОХ: the school name for e-mails; schools with no interview for the programme go on to 1.5,
	// the others get the interview e-mail.
	{Stage: "DT1046_25:CLIENT", Template: 383, Run: func(x *robot) error {
		if err := x.Set("school-name", map[string]any{f1046SchoolName: schoolNameFormula1046}); err != nil {
			return err
		}
		s, err := x.School(f1046Choice[:]...)
		if err != nil {
			return err
		}
		if s != nil && s.Interview(schoolinfo.D2, x.Degree(f1046Program)) == "no" {
			return x.Move("no-interview", "DT1046_25:UC_EP0QW9")
		}
		return x.Email("interview-email", "1046-383-0")
	}},
	// СОНГОСОН СУРГУУЛЬ: a copy of the item in 2. ВИЗ МЭДҮҮЛЭХ.
	{Stage: "DT1046_25:SUCCESS", Template: 385, Run: func(x *robot) error {
		return x.Copy("visa-copy", "{=Document:TITLE} - {=Document:"+f1046University+"_PRINTABLE}", 31, "DT1046_31:NEW", nil)
	}},
	// АМЖИЛТГҮЙ: the school name and the not-admitted e-mail.
	{Stage: "DT1046_25:FAIL", Template: 387, Run: func(x *robot) error {
		if err := x.Set("school-name", map[string]any{f1046SchoolName: schoolNameFormula1046}); err != nil {
			return err
		}
		return x.Email("not-admitted-email", "1046-387-0")
	}},
	// 1.7. ДОТУУР БАЙРНЫ БҮРТГЭЛ: no dormitory wanted: straight to СОНГОСОН СУРГУУЛЬ.
	{Stage: "DT1046_25:UC_3V444Z", Template: 443, Run: func(x *robot) error {
		if x.Is(f1046Dorm, dormNo1046) {
			return x.Move("no-dorm", "DT1046_25:SUCCESS")
		}
		return nil
	}},
	// 1.5. СУРГУУЛИЙН ХАРИУ ХҮЛЭЭХ: the school name and the waiting-for-the-answer e-mail.
	{Stage: "DT1046_25:UC_EP0QW9", Template: 447, Run: func(x *robot) error {
		if err := x.Set("school-name", map[string]any{f1046SchoolName: schoolNameFormula1046}); err != nil {
			return err
		}
		return x.Email("waiting-email", "1046-447-0")
	}},
	// 1.6. СУРГАЛТЫН ТӨЛБӨР ТӨЛӨХ: the school name; the university (ҮНДСЭН АНГИЙН ИХ СУРГУУЛЬ) and major the later
	// pipelines go by; the tuition e-mail.
	{Stage: "DT1046_25:UC_N5RWDO", Template: 449, Run: func(x *robot) error {
		if err := x.Set("school-name", map[string]any{f1046SchoolName: schoolNameFormula1046}); err != nil {
			return err
		}
		s, err := x.School(f1046Choice[:]...)
		if err != nil {
			return err
		}
		if s != nil && s.BitrixUni != 0 {
			if err := x.Set("university", map[string]any{f1046University: s.BitrixUni, f1046Major: majorText1046}); err != nil {
				return err
			}
		}
		return x.Email("tuition-email", "1046-449-0")
	}},
	// 1.2.2. ОНЛАЙН БҮРТГЭЛ: its e-mail.
	{Stage: "DT1046_25:UC_67QD00", Template: 589, Run: func(x *robot) error {
		return x.Email("online-registration-email", "1046-589-0")
	}},
	// 1.1. МАТЕРИАЛ БҮРДҮҮЛЭЛТ: the documents e-mail.
	{Stage: "DT1046_25:UC_DGBEVJ", Template: 665, Run: func(x *robot) error {
		return x.Email("documents-email", "1046-665-0")
	}},
	// 1.5.1. ТЭНЦСЭН: the school name and the admitted e-mail (Soongsil master's students also get the property
	// e-mail); a student who already chose this school goes on to 1.6.
	{Stage: "DT1046_25:UC_1NFBPZ", Template: 675, Run: func(x *robot) error {
		if err := x.Set("school-name", map[string]any{f1046SchoolName: schoolNameFormula1046}); err != nil {
			return err
		}
		if err := x.Email("admitted-email", "1046-675-0"); err != nil {
			return err
		}
		// The contract gives the student 3 working days for the agency fee from here. The app asks for it as soon as staff
		// have chosen the package.
		if x.Empty(bitrix.AgencyTypeMN) && x.Empty(f1046FeePaidOn) {
			if err := x.Todo("agency-fee-type", "Тэнцсэн: зуучлалын төлбөрийн төрлийг сонгох\nСургууль тэнцүүлсэн тул гэрээгээр зуучлалын "+
				"төлбөрийг ажлын 3 өдрийн дотор төлнө. \"Зуучлалын төлбөрийн төрөл\"-ийг сонгоно уу: сурагчийн апп-д дүн, данс, хугацаа тэр даруй гарна. "+
				"Хэд хэдэн сургуульд тэнцсэн ч нэг л удаа төлнө.", 1); err != nil {
				return err
			}
		}
		// Bitrix24 did check Soongsil in Сонгосон сургууль only, not in the 2nd–5th choice fields.
		if x.Is(f1046Choice[0], soongsilChoice1) && x.Is(f1046Program, programM) {
			if err := x.Email("soongsil-property-email", "1046-675-1"); err != nil {
				return err
			}
		}
		if x.Is(f1046Admitted, admitted1046) && x.Is(f1046StudentChoice, chosen1046) {
			return x.Move("already-chosen", "DT1046_25:UC_N5RWDO")
		}
		return nil
	}},
	// 1.6.1. SOONGSIL ҮЛ ХӨДЛӨХ: the property step is only for Soongsil's non-bachelor students; everyone else goes
	// on to 1.7.
	{Stage: "DT1046_25:UC_BKCXGD", Template: 677, Run: func(x *robot) error {
		if !x.Is(f1046University, soongsilUni) || x.Is(f1046Program, programB) {
			return x.Move("not-soongsil-property", "DT1046_25:UC_3V444Z")
		}
		return nil
	}},
	// 1.3. ШУУДАНД ИЛГЭЭСЭН: the school's mailing address (Bitrix24 template 33), a to-do for the shipping team
	// (user 1233) with it and the Seoul office's, where the parcel goes first, the "sent by post" e-mail, then on to 1.4.
	{Stage: "DT1046_25:UC_D3WEKG", Template: 489, Run: func(x *robot) error {
		// The address as the school's page has it now: it may have been filled in since 1.0.
		if err := d2mnSchoolAddress(x); err != nil {
			return err
		}
		link, err := x.Document("mailing-address", "33", "Сургуулийн илгээх хаяг")
		if err != nil {
			return err
		}
		if link == "" {
			link = "-" // preview, or the document failed (its step in the log says why)
		}
		seoul, err := x.SeoulPost()
		if err != nil {
			return err
		}
		if err := x.TodoFor("post-todo", "user_1233", "[ШУУДАН] "+d2mnSchoolsPrinted+"  - {=Document:CONTACT_ID > printable}\n"+
			"📌 ШУУДАНГИЙН ТУХАЙ ТЭМДЭГЛЭЛ: {=Document:UF_CRM_11_1786349816}\n• Илгээж буй сургууль:  "+d2mnSchoolsPrinted+
			"\n• ТӨЛӨВ : {=Document:UF_CRM_11_1786949557}\n"+seoul+"\nСургуулийн илгээх хаяг file: "+link,
			"{=Document:UF_CRM_11_1786948853}"); err != nil {
			return err
		}
		if err := x.Email("posted-email", "1046-489-0"); err != nil {
			return err
		}
		return x.Move("to-interview", "DT1046_25:CLIENT")
	}},
}}

// d2mnSchoolsPrinted: the school in whichever of the five choice fields holds it, as the 1.3 robot prints it.
var d2mnSchoolsPrinted = "{=Document:UF_CRM_11_1785406270 > printable}{=Document:UF_CRM_11_1785641792 > printable}" +
	"{=Document:UF_CRM_11_1785641824 > printable}{=Document:UF_CRM_11_1785641852 > printable}" +
	"{=Document:UF_CRM_11_1785641877 > printable}"
