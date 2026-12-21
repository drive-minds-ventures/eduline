package crm

// D4 language students, "2. VISA" (SPA 1042 Хэлний бэлтгэл, pipeline 21): the visa documents, the filing and the
// ticket. Replaces Bitrix24 robot templates 477, 483, 485, 487, 511 and 647; 479 and 481 stay in Bitrix24.
// The SPA 1042 fields and firstHolds below are shared with robots_d4_going.go and robots_d4_in_korea.go.

import "errors"

// SPA 1042 fields.
const (
	f1042School        = "UF_CRM_9_1787655637"         // Сонгосон сургууль (iblock 55)
	f1042VisaClass     = "UF_CRM_9_1789662424167"      // Визний ангилал
	f1042PropertyDeal  = "UF_CRM_9_1788077676"         // Үл хөдлөхийн гэрээ байгууллагдсан эсэх
	f1042VisaFiledOn   = "UF_CRM_9_1790884563395"      // ⭐ Виз мэдүүлсэн өдөр
	f1042VisaIssuedOn  = "UF_CRM_9_1790885173167"      // Виз гарсан өдөр
	f1042PropertyMail  = "UF_CRM_9_PROPERTY_MAIL_SENT" // Автомат: үл хөдлөхийн имейл явсан ("Y")
	f1042TicketMail    = "UF_CRM_9_TICKET_MAIL_SENT"   // Автомат: тийзний имейл явсан ("Y")
	f1042FlightAt      = "UF_CRM_9_1788082672"         // Нислэгийн өдөр цаг
	f1042FlightNo      = "UF_CRM_9_1788082690"         // Нислэгийн дугаар
	f1042TicketFile    = "UF_CRM_9_1788082864"         // Онгоцны тийз - File
	f1042Pickup        = "UF_CRM_9_1788082718"         // Тосох үйлчилгээнд хамрагдах эсэх
	f1042SimCard       = "UF_CRM_9_1790891565250"      // СИМ КАРТ АВАХ ЭСЭХ
	f1042ArrivalNoted  = "UF_CRM_9_ARRIVAL_NOTIFIED"   // Автомат: ирсэн эсэх мэдэгдэл явсан ("Y")
	f1042StudentStatus = "UF_CRM_9_1790892467346"      // ОЮУТНЫ СТАТУС
	f1042Level         = "UF_CRM_9_1790892350930"      // СУРАЛЦАЖ БУЙ ТҮВШИН
	f1042Deposit       = "UF_CRM_9_1790892501690"      // БАРЬЦААТ БАТАЛГААНЫ ГЭРЭЭ
)

// Their options.
const (
	visaInvite    = 1989 // Визний ангилал: Урилга
	visaTopInvite = 1987 // Визний ангилал: Шилдэг магадлан - Урилга
	visaCode      = 1985 // Визний ангилал: Цахим код
	propertyYes   = 1733 // Үл хөдлөхийн гэрээ: Тийм
)

// d4VisaEmails: the documents e-mail for each visa class.
var d4VisaEmails = []struct {
	name  string
	class int
	key   string
}{
	{"top-invite", visaTopInvite, "1042-477-1"}, // Сайн цахим Урилга
	{"code", visaCode, "1042-477-2"},            // Сайн цахим код
	{"invite", visaInvite, "1042-477-3"},        // Цахим бус
}

// firstHolds: whether a condition held the first time this entry's run reached it. Bitrix24 checks a condition
// once, when the robot gets to it, while a code stage runs again on every sweep: without this a field filled in
// later would fire a step late. Kept as the step row "<name>" (note "yes" or "no").
func firstHolds(x *robot, name string, holds bool) bool {
	if x.r.moved {
		return false
	}
	n := bpNode{ID: name, Type: "if"}
	if s, ok := x.r.steps[x.r.key(n)]; ok {
		return s.Note == "yes"
	}
	note := "no"
	if holds {
		note = "yes"
	}
	if err := x.r.mark(x.r.m.d.DB, n, "done", nil, note); err != nil && !errors.Is(err, errRuleRan) {
		return false // not written down: the next sweep checks again
	}
	return x.r.steps[x.r.key(n)].Note == "yes"
}

// notYet: a robot's "sent" flag isn't set.
func notYet(x *robot, flag string) bool { return x.Text(flag) != "Y" }

// d4TicketEmail: the ticket and pick-up e-mail, once per student (the flag stays set).
func d4TicketEmail(x *robot, key string) error {
	if !firstHolds(x, "ticket-email?", notYet(x, f1042TicketMail)) {
		return nil
	}
	if err := x.Email("ticket-email", key); err != nil {
		return err
	}
	return x.Set("ticket-email-sent", map[string]any{f1042TicketMail: "Y"})
}

func init() { codePipelines = append(codePipelines, d4Visa) }

var d4Visa = codePipeline{EntityTypeID: 1042, CategoryID: 21, Name: "2. VISA", Stages: []codeStage{
	// 2.1. ВИЗИЙН МАТЕРИАЛ БҮРДҮҮЛЭЛТ: for an invitation (paper) visa the property e-mail, once per student; then the
	// documents e-mail of the visa class.
	{Stage: "DT1042_21:NEW", Template: 477, Run: func(x *robot) error {
		if firstHolds(x, "property-email?", x.Is(f1042VisaClass, visaInvite) && notYet(x, f1042PropertyMail)) {
			if err := x.Email("property-email", "1042-477-0"); err != nil {
				return err
			}
			if err := x.Set("property-email-sent", map[string]any{f1042PropertyMail: "Y"}); err != nil {
				return err
			}
		}
		for _, v := range d4VisaEmails {
			if firstHolds(x, v.name+"?", x.Is(f1042VisaClass, v.class)) {
				if err := x.Email(v.name+"-email", v.key); err != nil {
					return err
				}
			}
		}
		return nil
	}},
	// 2.4. ВИЗ МЭДҮҮЛЭХ: the filing date and the "visa filed" e-mail.
	{Stage: "DT1042_21:UC_DKSYXZ", Template: 483, Run: func(x *robot) error {
		if err := x.Set("filed-date", map[string]any{f1042VisaFiledOn: "{=Document:MOVED_TIME}"}); err != nil {
			return err
		}
		return x.Email("filed-email", "1042-483-0")
	}},
	// ВИЗ ГАРСАН: the visa date, the e-mails, and the student copied into 3. СОЛОНГОС ЯВАХ at 3.1. НИСЛЭГИЙН ӨДӨР.
	{Stage: "DT1042_21:SUCCESS", Template: 485, Run: func(x *robot) error {
		if err := x.Set("visa-date", map[string]any{f1042VisaIssuedOn: "{=Document:MOVED_TIME}"}); err != nil {
			return err
		}
		if err := x.Email("visa-email", "1042-485-0"); err != nil {
			return err
		}
		if err := d4TicketEmail(x, "1042-485-1"); err != nil {
			return err
		}
		return x.Copy("going-copy", "{=Document:TITLE}", 41, "DT1042_41:PREPARATION", nil)
	}},
	// ВИЗ ГАРААГҮЙ: the refusal e-mail.
	{Stage: "DT1042_21:FAIL", Template: 487, Run: func(x *robot) error {
		return x.Email("refused-email", "1042-487-0")
	}},
	// 2.5. ОНГОЦНЫ ТИЙЗ ЗАХИАЛГА: the ticket e-mail, unless ВИЗ ГАРСАН sent it.
	{Stage: "DT1042_21:UC_PPYECO", Template: 511, Run: func(x *robot) error {
		return d4TicketEmail(x, "1042-511-0")
	}},
	// 2.2. ҮЛ ХӨДЛӨХ ГЭРЭЭ ХҮЛЭЭГДЭЖ БАЙГАА: on to 2.3. ЗУУЧЛАЛЫН ХӨЛС once the property contract is made.
	{Stage: "DT1042_21:UC_41LF8J", Template: 647, Run: func(x *robot) error {
		if firstHolds(x, "property-done?", x.Is(f1042PropertyDeal, propertyYes)) {
			return x.Move("to-fee", "DT1042_21:PREPARATION")
		}
		return nil
	}},
}, Stays: []codeStay{
	{Stage: "DT1042_21:PREPARATION", Template: 479, Why: "CRM_INVOICES makes its invoice; adds product rows; removes product rows"},
	{Stage: "DT1042_21:CLIENT", Template: 481, Why: "makes a Bitrix24 document"},
}}
