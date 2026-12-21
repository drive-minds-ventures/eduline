package crm

// Deals, C7 ҮНДСЭН АНГИ (mn): D2 degree sales in Mongolia (D2 Mongolia team). The contract, fee and won stages stay
// with Bitrix24 (documents, product rows) and the CRM_CONTRACTS / CRM_INVOICES / CRM_WON_ITEMS switches.

// C7 deal fields and their options.
const (
	fC7SignUpFrom     = "UF_CRM_1782214266"    // Хаанаас бүртгүүлж байгаагаа сонгох
	fC7VisaBefore     = "UF_CRM_1779887855"    // БНСУ -руу ямар нэг төрлийн виз мэдүүлж байсан эсэх
	fC7ParentsIllegal = "UF_CRM_1779949846"    // Эцэг/эх өмнө нь Солонгос улсад хууль бусаар оршин сууж байсан эсэх
	fC7ParentsG1      = "UF_CRM_1792212830688" // Эцэг эх, асран хамгаалагч нь … G1 /цагаачлалын виз/-ний хүсэлт гаргаж байсан эсэх
	fC7LanguageCenter = "UF_CRM_1779950008"    // Сурч байгаа/байсан сургалтын төвийн нэр
	c7FromKorea       = 791                    // Хаанаас бүртгүүлж: Солонгос-оос
	c7StayedIllegally = 2633                   // Виз мэдүүлж байсан: Хууль бусаар оршин сууж байсан
	c7ParentsWere     = 157                    // Эцэг/эх хууль бусаар: Тийм
	c7ParentsAre      = 161                    // Эцэг/эх хууль бусаар: Одоо хууль бусаар оршин суудаг
	c7G1Yes           = 2637                   // G1 хүсэлт: Тийм
	c7Eduline         = 169                    // Сургалтын төв: Eduline
)

// c7VisaRisk: an answer that may keep the student from enrolling (they or their parents stayed in Korea illegally,
// or the parents asked for a G1 visa).
func c7VisaRisk(x *robot) bool {
	return x.Is(fC7VisaBefore, c7StayedIllegally) || x.Is(fC7ParentsIllegal, c7ParentsWere, c7ParentsAre) ||
		x.Is(fC7ParentsG1, c7G1Yes)
}

func init() { codePipelines = append(codePipelines, dealD2MN) }

var dealD2MN = codePipeline{EntityTypeID: 2, CategoryID: 7, Name: "ҮНДСЭН АНГИ (mn)", Stages: []codeStage{
	// 1.1 ШИНЭ БҮРТГЭЛ: a student signing up from Korea goes to C9 ҮНДСЭН АНГИ (kr).
	{Stage: "C7:NEW", Template: 345, Run: func(x *robot) error {
		if x.Is(fC7SignUpFrom, c7FromKorea) {
			return x.MoveTo("from-korea", 9, "C9:NEW")
		}
		return nil
	}},
	// 2. ЗӨВЛӨГӨӨ МЭДЭЭЛЭЛ ӨГӨХ: the consultant (when set) becomes responsible, the welcome e-mail goes, and the
	// consultant field is emptied; a to-do when the visa history is a risk; after 3 days a reminder.
	{Stage: "C7:PREPARATION", Template: 347, Run: func(x *robot) error {
		if !x.Empty(fDealConsultant) {
			if err := x.Responsible("consultant", dealToConsultant); err != nil {
				return err
			}
			if err := x.Email("welcome-email", "deal-347-0"); err != nil {
				return err
			}
			if err := x.Set("clear-consultant", map[string]any{fDealConsultant: nil}); err != nil {
				return err
			}
		}
		if c7VisaRisk(x) {
			if err := x.Todo("check-visa-history", "Анхаар: [{=Document:ID}] {=Document:TITLE} — визний түүхийн хариултад "+
				"хууль бус оршин суулт эсвэл G1 хүсэлт байна. Гэрээ \"3. Бүртгэх боломжтой\" руу автоматаар шилжихгүй. "+
				"Шалгаад шийдвэрлэнэ үү.", 0); err != nil {
				return err
			}
		}
		if ok, err := x.Wait("three-days", "3d"); err != nil || !ok {
			return err
		}
		return x.Todo("reminder", "Сануулга: [{=Document:ID}] {=Document:TITLE} гэрээ \"2. Зөвлөгөө мэдээлэл өгөх\" шатанд "+
			"3 хоног болж байна. Зөвлөгөө өгөөд дараагийн шат руу шилжүүлнэ үү.", 0)
	}},
	// ХЭЛНИЙ БЭЛТГЭЛД ШИЛЖҮҮЛЭХ: the responsible person watches it; a copy in C5 ХЭЛНИЙ БЭЛТГЭЛ, 1.1. ШИНЭ БҮРТГЭЛ.
	{Stage: "C7:LOSE", Template: 357, Run: func(x *robot) error {
		if err := x.AddObservers("observe", dealToResponsible); err != nil {
			return err
		}
		return x.Copy("copy-to-d4", dealTitle, 5, "C5:NEW", nil)
	}},
	// 3. БҮРТГЭХ БОЛОМЖТОЙ: after 2 weeks a to-do (3 working days) to contact the student; 2 weeks later an e-mail.
	{Stage: "C7:UC_5TDJ46", Template: 557, Run: func(x *robot) error {
		if ok, err := x.Wait("two-weeks", "14d"); err != nil || !ok {
			return err
		}
		if err := x.Todo("contact-student", "Бүртгүүлэх боломжтой оюутантай эргэн холбогдох\n{=Document:CONTACT.NAME} "+
			"{=Document:CONTACT.LAST_NAME} оюутан бүртгүүлэх боломжтой байгаа тул тухайн оюутантай холбогдож, шийдвэр "+
			"гаргалтанд чиглүүлээрэй. \n{=Document:URL}", 3); err != nil {
			return err
		}
		if ok, err := x.Wait("four-weeks", "14d"); err != nil || !ok {
			return err
		}
		return x.Email("follow-up-email", "deal-557-0")
	}},
	// 1.2 EDULINE- СУРАГЧ: the language centre is Eduline.
	{Stage: "C7:UC_CRYD6T", Template: 587, Run: func(x *robot) error {
		return x.Set("eduline-student", map[string]any{fC7LanguageCenter: c7Eduline})
	}},
}, Stays: []codeStay{
	{Stage: "C7:PREPAYMENT_INVOICE", Template: 349, Why: "CRM_CONTRACTS makes its contract and fee rows; adds product rows; " +
		"makes a Bitrix24 document; removes product rows"},
	{Stage: "C7:EXECUTING", Template: 351, Why: "CRM_INVOICES makes its invoice; converts the deal (smart invoice)"},
	{Stage: "C7:WON", Template: 355, Why: "CRM_WON_ITEMS makes its school items"},
}}
