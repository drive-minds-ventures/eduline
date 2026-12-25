package crm

// D2 Mongolia students, "2. ВИЗ МЭДҮҮЛЭХ" (SPA 1046 Үндсэн анги (mn), pipeline 31): the visa, from the documents to
// the visa being granted. Replaces Bitrix24 robot templates 465, 467, 469, 471, 473 and 475.

import (
	"strconv"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
)

// SPA 1046 fields.
const (
	f1046University = "UF_CRM_11_1792010235851" // ҮНДСЭН АНГИЙН ИХ СУРГУУЛЬ (list)
	f1046Major      = "UF_CRM_11_1792009717768" // ҮНДСЭН АНГИЙН МЭРГЭЖИЛ
	f1046Program    = "UF_CRM_11_1788612375"    // Элсэн орох хөтөлбөр (Bitrix24 list 61)
	f1046Year       = "UF_CRM_11_1785659473"    // Элсэлтийн он
	f1046Season     = "UF_CRM_11_1785659504"    // Элсэлтийн улирал
	f1046VisaClass  = "UF_CRM_11_1792015721520" // Визний ангилал
	f1046FeePaidOn  = "UF_CRM_11_1792015603677" // Зуучлалын төлбөр төлсөн өдөр
	f1046Ticket     = "UF_CRM_11_1792016967010" // ⭐ Онгоцны тийз захиалах эсэх
	f1046VisaIssued = "UF_CRM_11_1792017834774" // ⭐ Виз гарсан эсэх
	f1046VisaDate   = "UF_CRM_11_1792214877851" // ⭐ Виз гарсан өдөр
	f1046Branch     = "UF_CRM_11_1792215336595" // Харъяалагдах салбар
)

// Their options.
const (
	visaTop    = 2591 // Шилдэг магадлан
	visaPaper  = 2593 // Цахим бус
	visaE      = 2595 // Е-ВИЗ
	yes1046    = 2601 // Онгоцны тийз: Тийм
	no1046     = 2603 // Онгоцны тийз: Үгүй
	visaIssued = 2605 // Виз гарсан эсэх: ВИЗ ГАРСАН
	branchMN   = 2641 // Харъяалагдах салбар: Монгол салбар
)

// Programmes (list 61), as the robots group them.
var (
	programBachelor = []int{717, 725}
	programMaster   = []int{719, 727}
	programCollege  = []int{723}
	programDoctor   = []int{721, 729}
)

// topUniversities: "Шилдэг магадлан" (accredited) universities: their students get that visa class.
var topUniversities = []int{
	2481, // Ajou University
	2483, // Busan University of Foreign Studies
	2487, // Chung-Ang University
	2497, // Dongguk University
	2499, // Ewha Women's University
	2505, // Hanyang University / Seoul campus
	2509, // Hongik University
	2513, // Inha University
	2519, // Keimyung University
	2521, // Konkuk University
	2525, // Korea Aerospace University
	2527, // Korea University
	2533, // Kyung Hee University
	2537, // Sejong University
	2545, // Seoul Theological University
	2547, // Seoul Women's University
	2555, // Sookmyung Women's University
	2559, // Sungkyunkwan / Seoul campus
	2561, // Sungkyunkwan / Suwon campus
	2563, // Sungshin Women's University
	2565, // Sunmoon University
	2569, // University of Seoul
}

// eVisa: universities whose students in these programmes get an e-visa.
var eVisa = map[int][]int{
	2501: {719},      // Gachon University: master's
	2491: {719, 721}, // Chungbuk National University: master's and doctorate
	2553: {719},      // Silla University: master's
	2567: {719},      // The Catholic University of Korea: master's
	2557: {719},      // Soongsil University: master's
}

// visaClass: the visa class for a university and programme. Unknown: not electronic ("Цахим бус").
func visaClass(x *robot) int {
	for uni, programs := range eVisa {
		if x.Is(f1046University, uni) && x.Is(f1046Program, programs...) {
			return visaE
		}
	}
	if x.Is(f1046University, topUniversities...) {
		return visaTop
	}
	return visaPaper
}

// visaEmail: the documents e-mail for each visa class.
var visaEmail = map[int]string{visaTop: "1046-465-0", visaE: "1046-465-1", visaPaper: "1046-465-2"}

// agencyPaidElsewhere copies the agency fee's payment from the student's other school record of this contract. A date more
// than a year old is an earlier contract's (a contract lasts a year).
func agencyPaidElsewhere(x *robot) error {
	if !x.Empty(f1046FeePaidOn) {
		return nil
	}
	got, err := x.Read("agency-paid", 1046, [][]emailCond{{eq("CONTACT_ID", "{=Document:CONTACT_ID}"), eq("CATEGORY_ID", "25"),
		{Field: f1046FeePaidOn, Op: "!empty"}}}, f1046FeePaidOn, bitrix.AgencyTypeMN)
	if err != nil {
		return err
	}
	on := dateValue.FindStringSubmatch(str(got[f1046FeePaidOn]))
	if on == nil {
		return nil
	}
	if day, err := time.Parse(time.DateOnly, on[1]); err != nil || time.Since(day) > 365*24*time.Hour {
		return nil
	}
	set := map[string]any{f1046FeePaidOn: on[1]}
	if x.Empty(bitrix.AgencyTypeMN) && !isEmpty(got[bitrix.AgencyTypeMN], "") {
		set[bitrix.AgencyTypeMN] = got[bitrix.AgencyTypeMN]
	}
	return x.Set("agency-paid-date", set)
}

func init() { codePipelines = append(codePipelines, d2mnVisa) }

var d2mnVisa = codePipeline{EntityTypeID: 1046, CategoryID: 31, Name: "2. ВИЗ МЭДҮҮЛЭХ", Stages: []codeStage{
	// 2.1. МАТЕРИАЛ БҮРДҮҮЛЭЛТ: the visa class (unless staff set it), then that class's documents e-mail. The agency fee
	// is asked for when the school says yes, so it may be paid on another school's record by now: its date comes along.
	{Stage: "DT1046_31:NEW", Template: 465, Run: func(x *robot) error {
		if err := agencyPaidElsewhere(x); err != nil {
			return err
		}
		class := visaClass(x)
		if !x.Empty(f1046VisaClass) {
			class, _ = strconv.Atoi(x.Text(f1046VisaClass))
		} else if err := x.Set("visa-class", map[string]any{f1046VisaClass: class}); err != nil {
			return err
		}
		if key, ok := visaEmail[class]; ok {
			return x.Email("documents-email", key)
		}
		return nil
	}},
	// 2.3. ВИЗ ГАРСАН: ЗУУЧЛАЛЫН ТӨЛБӨР: the fee was due 3 working days after the school's yes; a to-do when it still
	// isn't paid.
	{Stage: "DT1046_31:PREPARATION", Template: 467, Run: func(x *robot) error {
		if !x.Empty(f1046FeePaidOn) {
			return nil
		}
		return x.Todo("invoice-fee", "Виз гарсан, зуучлалын төлбөр төлөгдөөгүй байна\nГэрээгээр энэ төлбөрийг сургуульд тэнцсэнээс хойш ажлын 3 өдрийн "+
			"дотор төлөх ёстой байсан. Сурагчтай холбогдож, төлөгдсөний дараа \"Зуучлалын төлбөрийн төрөл\", \"Зуучлалын төлбөр төлсөн өдөр\"-ийг бөглөнө үү. "+
			"Сөүлээр зуучлуулсан (100,000₩ урьдчилж төлсөн) бол зөвхөн огноог шалгана.", 2)
	}},
	// 2.2. ВИЗ МЭДҮҮЛЭХ: how to follow the visa application.
	{Stage: "DT1046_31:UC_N7DNTQ", Template: 469, Run: func(x *robot) error {
		return x.Email("follow-visa-email", "1046-469-0")
	}},
	// 2.4. ТИКЕТ, ХИЛЭЭР ГАРАХ ЗӨВЛӨГӨӨ: the ticket e-mail if we book it; straight to ВИЗ ГАРСАН when the visa is
	// already out, the fee paid and no ticket to book.
	{Stage: "DT1046_31:UC_1U747V", Template: 471, Run: func(x *robot) error {
		if x.Is(f1046Ticket, yes1046) {
			if err := x.Email("ticket-email", "1046-471-0"); err != nil {
				return err
			}
		}
		if x.Is(f1046VisaIssued, visaIssued) && !x.Empty(f1046FeePaidOn) && x.Is(f1046Ticket, no1046) {
			return x.Move("visa-already-out", "DT1046_31:SUCCESS")
		}
		return nil
	}},
	// ВИЗ ГАРСАН: the visa date and branch, the congratulations e-mail, and the student in ЭДҮЛАЙН ОЮУТНУУД (SPA 1068)
	// under their degree.
	{Stage: "DT1046_31:SUCCESS", Template: 473, Run: func(x *robot) error {
		if err := x.Set("visa-date", map[string]any{f1046VisaDate: "{=Document:MOVED_TIME}", f1046Branch: branchMN}); err != nil {
			return err
		}
		if err := x.Email("congratulations-email", "1046-473-0"); err != nil {
			return err
		}
		for _, d := range []struct {
			programs []int
			category int // ЭДҮЛАЙН ОЮУТНУУД pipeline
		}{{programBachelor, 63}, {programMaster, 65}, {programCollege, 61}, {programDoctor, 67}} {
			if !x.Is(f1046Program, d.programs...) {
				continue
			}
			cat := d.category
			return x.Create("alumni-item", 1068, map[string]any{
				"TITLE": x.Printed(f1046University) + " - " + x.Printed(f1046Year) + " " + x.Printed(f1046Season) +
					" - " + x.Printed("CONTACT_ID"),
				"ASSIGNED_BY_ID": "{=Document:ASSIGNED_BY_ID}", "OPENED": "Y",
				"COMPANY_ID": "{=Document:COMPANY_ID}", "CONTACT_ID": "{=Document:CONTACT_ID}", "CONTACT_IDS": "{=Document:CONTACT_IDS}",
				"CATEGORY_ID": cat, "STAGE_ID": "DT1068_" + strconv.Itoa(cat) + ":NEW",
				"UF_CRM_19_1792215449": 2645,                       // Харъяалагдах салбар: Монгол салбар
				"UF_CRM_19_1792215608": x.Printed(f1046University), // Суралцаж буй их сургууль
				"UF_CRM_19_1792215662": x.Value(f1046Major),        // Суралцаж буй мэргэжил
				"UF_CRM_19_1792215697": x.Value(f1046VisaDate),     // Виз гарсан өдөр
				"UF_CRM_19_1792217812": x.Value(f1046Year),         // Элсэн орсон он
				"UF_CRM_19_1792217838": x.Value(f1046Season),       // Элсэн орсон улирал
			})
		}
		return nil
	}},
	// ВИЗ ТАТГАЛЗСАН: the refusal e-mail.
	{Stage: "DT1046_31:FAIL", Template: 475, Run: func(x *robot) error {
		return x.Email("refused-email", "1046-475-0")
	}},
}}
