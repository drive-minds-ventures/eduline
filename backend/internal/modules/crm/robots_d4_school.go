package crm

// D4 language students, "1. СУРГУУЛЬ" (SPA 1042 Хэлний бэлтгэл, pipeline 19): the language school, from the
// contract to admission, tuition and the dormitory. Replaces Bitrix24 robot templates 361, 363, 365, 367, 369, 371,
// 373, 375, 493, 497, 591, 593, 529, 643 and 645.
//
// What differs per school is in app.school_info (robot.School): the interview, the payment type, the dormitory, the
// online registration page, the visa type and the rounds with their dates.

import (
	"strings"

	"github.com/drive-minds-ventures/eduline/backend/internal/schoolinfo"
)

// SPA 1042 fields.
const (
	d4sSchool        = "UF_CRM_9_1787655637"    // Сонгосон сургууль (Bitrix24 list 55)
	d4sSeason        = "UF_CRM_9_1787546688"    // Элсэлтийн улирал (Bitrix24 list 49)
	d4sYear          = "UF_CRM_9_1788071172"    // Элсэлтийн он (Bitrix24 list 47)
	d4sRound         = "UF_CRM_9_1788697631068" // Ээлж
	d4sUniversityID  = "UF_CRM_9_1789392827330" // D4 UNIVERSITY ID (its row in ИХ СУРГУУЛИЙН МЭДЭЭЛЭЛ, SPA 1056)
	d4sHasInterview  = "UF_CRM_9_1787829470836" // Ярилцлагатай эсэх
	d4sPayType       = "UF_CRM_9_1788073911"    // Сургалтын төлбөрийн төрөл
	d4sDormRoom      = "UF_CRM_9_1789611954694" // Дотуур байрны хүрэлцээ
	d4sOnlineLink    = "UF_CRM_9_1787546948"    // Онлайн бүртгэлийн линк
	d4sOnlineDone    = "UF_CRM_9_1790853128642" // ⭐ Онлайн бүртгэл хийгдсэн эсэх
	d4sDorm          = "UF_CRM_9_1787546916"    // Дотуур байранд орох эсэх
	d4sLevelTest     = "UF_CRM_9_1787845538613" // Түвшин тогтоох шалгалт өгөх эсэх
	d4sDormReceipt   = "UF_CRM_9_DORM_RECEIPT"  // Дотуур байрны төлбөр төлсөн баримт
	d4sInterviewed   = "UF_CRM_9_1790853995437" // ❤️️ Ярилцлаганд орсон эсэх
	d4sVisaClass     = "UF_CRM_9_1789662424167" // Визний ангилал
	d4sPropertyMail  = "UF_CRM_9_PROPERTY_MAIL_SENT"
	d4sPrevStage     = "PREVIOUS_STAGE_ID"
	d4sFixDeadlines  = "DT1042_19:UC_ZEAZOL"     // ХУГАЦАА ЗАСВАРЛАХ
	d4sInfoEntity    = 1056                      // ИХ СУРГУУЛИЙН МЭДЭЭЛЭЛ
	d4sInfoID        = "UF_CRM_15_1789390262"    // its UNIVERSITY ID
	d4sInfoInterview = "UF_CRM_15_1789391269517" // Ярилцлагатай эсэх
	d4sInfoRoom      = "UF_CRM_15_1789396423129" // Дотуур байртай эсэх
	d4sPropertyMailY = "Y"                       // Автомат: үл хөдлөхийн имейл явсан
)

// Their options.
const (
	d4sInterviewYes     = 1679 // Ярилцлагатай эсэх: Ярилцлагатай сургууль
	d4sInterviewNo      = 1681 // Ярилцлагатай эсэх: Ярилцлагагүй сургууль
	d4sPayPaper         = 1719 // Сургалтын төлбөрийн төрөл: Цаас
	d4sPayFlywireOrAcct = 1721 // Сургалтын төлбөрийн төрөл: Flywire эсвэл Солонгос 1 удаагийн данс
	d4sPayEmailAcct     = 1723 // Сургалтын төлбөрийн төрөл: Мейл - Солонгос 1 удаагийн данс
	d4sPayFlywire       = 1725 // Сургалтын төлбөрийн төрөл: Flywire
	d4sRoomGood         = 1965 // Дотуур байрны хүрэлцээ: Хүрэлцээ сайн
	d4sRoomLow          = 1967 // Дотуур байрны хүрэлцээ: Хүрэлцээ бага
	d4sRoomNone         = 1969 // Дотуур байрны хүрэлцээ: Дотуур байргүй
	d4sOnlineYes        = 2123 // Онлайн бүртгэл хийгдсэн эсэх: ТИЙМ
	d4sOnlineNo         = 2125 // Онлайн бүртгэл хийгдсэн эсэх: ҮГҮЙ
	d4sDormYes          = 1671 // Дотуур байранд орох эсэх: Тийм
	d4sDormNo           = 1673 // Дотуур байранд орох эсэх: Үгүй
	d4sLevelTestYes     = 1699 // Түвшин тогтоох шалгалт өгөх эсэх: Тийм
	d4sNotInterviewed   = 2129 // Ярилцлаганд орсон эсэх: ОРООГҮЙ
	d4sVisaInvite       = 1989 // Визний ангилал: Урилга
	d4sRound1           = 1821 // Ээлж: 1-р ээлж
	d4sRound2           = 1823 // Ээлж: 2-р ээлж
	d4sRound3           = 1825 // Ээлж: 3-р ээлж
)

// d4sDeadlines: the deadlines 1.1 puts on the record: from the school's round in app.school_info (RoundDates), and
// where that has none from its ИХ СУРГУУЛИЙН МЭДЭЭЛЭЛ row (SPA 1042 field ← SPA 1056 field).
var d4sDeadlines = [][3]string{
	{"UF_CRM_9_1789392201838", "UF_CRM_15_1789390878", "documents"},    // Материал бүрдүүлэлтийн хугацаа
	{"UF_CRM_9_1789392220019", "UF_CRM_15_1789390971", "online"},       // Онлайн бүртгэлийн хугацаа
	{"UF_CRM_9_1789392244584", "UF_CRM_15_1789396116", "interview"},    // Ярилцлага авах өдөр
	{"UF_CRM_9_1789396642927", "UF_CRM_15_1789395974", "tuition"},      // Сургалтын төлбөр төлөх хугацаа
	{"UF_CRM_9_1789396658065", "UF_CRM_15_1789396007", "dormPayment"},  // Дотуур байрны төлбөр төлөх хугацаа
	{"UF_CRM_9_1789396677148", "UF_CRM_15_1789396053", "pickup"},       // Тосох үйлчилгээнд хамрагдах эсэхийг шийдэх хугацаа
	{"UF_CRM_9_1789396708088", "UF_CRM_15_1789396234", "dormMoveIn"},   // Дотуур байранд орох өдөр
	{"UF_CRM_9_1789396743932", "UF_CRM_15_1789396257", "entry"},        // Хилээр нэвтрэх өдөр
	{"UF_CRM_9_1789396756712", "UF_CRM_15_1789396295", "classes"},      // Хичээл эхлэх өдөр
	{"UF_CRM_9_1789396770522", "UF_CRM_15_1789396461676", "levelTest"}, // LEVEL TEST авах өдөр
}

// d4sPayEmail: the tuition e-mail on 1.5 for each payment type.
var d4sPayEmail = map[int]string{
	d4sPayPaper: "1042-371-0", d4sPayFlywireOrAcct: "1042-371-1", d4sPayEmailAcct: "1042-371-2", d4sPayFlywire: "1042-371-3",
}

// The options for what app.school_info says of a school.
var (
	d4sInterviewOption = map[string]int{"yes": d4sInterviewYes, "no": d4sInterviewNo}
	d4sPayOption       = map[string]int{"paper": d4sPayPaper, "flywire_or_account": d4sPayFlywireOrAcct, "email_account": d4sPayEmailAcct, "flywire": d4sPayFlywire}
	d4sRoomOption      = map[string]int{"good": d4sRoomGood, "low": d4sRoomLow, "none": d4sRoomNone}
)

// d4sIntakeMonth: the month of an intake from the season list's names; its elements' ids where we know them.
func d4sIntakeMonth(id, name string) string {
	if id == "669" { // December, by the ids the robots wrote
		return "12"
	}
	name = strings.ToLower(name)
	for _, x := range [][2]string{{"12", "12"}, {"хавар", "03"}, {"зун", "06"}, {"намар", "09"}, {"өвөл", "12"}, {"9", "09"}, {"6", "06"}, {"3", "03"}} {
		if strings.Contains(name, x[0]) {
			return x[1]
		}
	}
	return ""
}

// d4sIntake: the record's intake as "2026-12", "" when it isn't filled in.
func d4sIntake(x *robot) string {
	year := strings.TrimSpace(x.Printed(d4sYear))
	if x.Text(d4sYear) == "453" {
		year = "2026"
	}
	month := d4sIntakeMonth(x.Text(d4sSeason), x.Printed(d4sSeason))
	if len(year) != 4 || month == "" {
		return ""
	}
	return year + "-" + month
}

// d4sRoundOf: the school's round the student is in, nil when we don't have it.
func d4sRoundOf(x *robot, s *schoolinfo.Info) *schoolinfo.Round {
	if s == nil {
		return nil
	}
	n := 1
	for i, option := range []int{d4sRound1, d4sRound2, d4sRound3} {
		if x.Is(d4sRound, option) {
			n = i + 1
		}
	}
	return s.Round(schoolinfo.D4MN, d4sIntake(x), n)
}

// d4sDates puts the round's D4 UNIVERSITY ID and deadlines on the record. have: some deadline was found.
func d4sDates(x *robot) (have bool, err error) {
	s, err := x.School(d4sSchool)
	if err != nil {
		return false, err
	}
	round := d4sRoundOf(x, s)
	if round != nil && round.Key != "" {
		if err := x.Set("university-id", map[string]any{d4sUniversityID: round.Key}); err != nil {
			return false, err
		}
	}
	fields := make([]string, 0, len(d4sDeadlines))
	for _, d := range d4sDeadlines {
		fields = append(fields, d[1])
	}
	fields = append(fields, d4sInfoInterview, d4sInfoRoom)
	info, err := x.Read("university-info", d4sInfoEntity, [][]emailCond{{eq(d4sInfoID, "{=Document:"+d4sUniversityID+"}")}}, fields...)
	if err != nil {
		return false, err
	}
	deadlines := map[string]any{}
	for _, d := range d4sDeadlines {
		deadlines[d[0]] = info[d[1]]
		if round != nil && round.Dates[d[2]] != "" {
			deadlines[d[0]] = round.Dates[d[2]]
		}
		have = have || !bxEmpty(deadlines[d[0]])
	}
	// What our page doesn't say about the interview and the dormitory, the row may.
	if v := info[d4sInfoInterview]; s.Interview(schoolinfo.D4MN, schoolinfo.Any) == "" && !bxEmpty(v) {
		deadlines[d4sHasInterview] = v
	}
	if v := info[d4sInfoRoom]; s.Payment(schoolinfo.D4MN).Room == "" && !bxEmpty(v) {
		deadlines[d4sDormRoom] = v
	}
	return have, x.Set("deadlines", deadlines)
}

// d4DefaultVisa gives the student their school's visa type, unless staff chose one already.
func d4DefaultVisa(x *robot) error {
	if !x.Empty(d4sVisaClass) {
		return nil
	}
	s, err := x.School(d4sSchool)
	if err != nil {
		return err
	}
	if class := d4VisaClass[s.Visa(schoolinfo.D4MN, schoolinfo.Any)]; class != 0 {
		return x.Set("visa-class", map[string]any{d4sVisaClass: class})
	}
	return nil
}

// d4sSchoolFields writes what is known of the school's interview, payment type and dormitory.
func d4sSchoolFields(x *robot, s *schoolinfo.Info) error {
	pay := s.Payment(schoolinfo.D4MN)
	for _, f := range []struct {
		name, code string
		option     int
	}{
		{"interview", d4sHasInterview, d4sInterviewOption[s.Interview(schoolinfo.D4MN, schoolinfo.Any)]},
		{"pay-type", d4sPayType, d4sPayOption[pay.Pay]}, {"dorm-room", d4sDormRoom, d4sRoomOption[pay.Room]},
	} {
		if f.option == 0 {
			continue
		}
		if err := x.Set(f.name, map[string]any{f.code: f.option}); err != nil {
			return err
		}
	}
	return nil
}

func init() { codePipelines = append(codePipelines, d4School) }

var d4School = codePipeline{EntityTypeID: 1042, CategoryID: 19, Name: "1. СУРГУУЛЬ", Stages: []codeStage{
	// 1.0. ГЭРЭЭ БАЙГУУЛСАН ОЮУТАН: the student's name as the title, the school's interview, payment type and
	// dormitory room, the contract e-mail, then on to 1.1.
	{Stage: "DT1042_19:NEW", Template: 361, Run: func(x *robot) error {
		if err := x.Set("title", map[string]any{"TITLE": "{=Document:CONTACT_ID > printable}"}); err != nil {
			return err
		}
		s, err := x.School(d4sSchool)
		if err != nil {
			return err
		}
		if err := d4sSchoolFields(x, s); err != nil {
			return err
		}
		if err := d4DefaultVisa(x); err != nil {
			return err
		}
		if err := x.Email("contract-email", "1042-361-0"); err != nil {
			return err
		}
		return x.Move("to-documents", "DT1042_19:UC_RSS1BZ")
	}},
	// 1.1 МАТЕРИАЛ БҮРДҮҮЛЭЛТ: round 1 unless set, the D4 UNIVERSITY ID, the school's deadlines from its row, the
	// documents e-mail; a minute later a to-do when no ID was found.
	{Stage: "DT1042_19:UC_RSS1BZ", Template: 593, Run: func(x *robot) error {
		if x.Empty(d4sRound) {
			if err := x.Set("first-round", map[string]any{d4sRound: d4sRound1}); err != nil {
				return err
			}
		}
		have, err := d4sDates(x)
		if err != nil {
			return err
		}
		if err := x.Email("documents-email", "1042-593-0"); err != nil {
			return err
		}
		if ok, err := x.Wait("pause", "1m"); err != nil {
			return err
		} else if ok && !have && x.Empty(d4sUniversityID) {
			return x.Todo("no-university-id", "{=Document:TITLE} ({=Document:UF_CRM_9_1787655637 > printable}, "+
				"{=Document:UF_CRM_9_1788071172 > printable} {=Document:UF_CRM_9_1787546688 > printable}): "+
				"энэ элсэлтийн ээлжийн хугацаанууд сургуулийн мэдээлэлд алга тул материал, онлайн бүртгэл, ярилцлага, "+
				"төлбөрийн хугацаанууд хоосон байна. Сургуулиуд хэсэгт энэ сургуулийн ээлжийн огноог оруулаад, картыг "+
				"ХУГАЦАА ЗАСВАРЛАХ руу шилжүүлбэл хугацаанууд автоматаар орж ирнэ.", 0)
		}
		return nil
	}},
	// 1.2. СУРГУУЛИЙН ОNLINE БҮРТГЭЛ: the school's registration link; schools without online registration are
	// marked done and go on to 1.3; the registration e-mail while it isn't done.
	{Stage: "DT1042_19:PREPARATION", Template: 363, Run: func(x *robot) error {
		s, err := x.School(d4sSchool)
		if err != nil {
			return err
		}
		if link := s.Link(schoolinfo.D4MN, schoolinfo.Any); link != "" {
			if err := x.Set("online-link", map[string]any{d4sOnlineLink: link}); err != nil {
				return err
			}
		}
		if s.Online(schoolinfo.D4MN).Online == "no" {
			if err := x.Set("online-done", map[string]any{d4sOnlineDone: d4sOnlineYes}); err != nil {
				return err
			}
			return x.Move("to-interview", "DT1042_19:CLIENT")
		}
		if x.Is(d4sOnlineDone, d4sOnlineNo) {
			if err := x.Email("online-email", "1042-363-0"); err != nil {
				return err
			}
		}
		return nil
	}},
	// 1.3. ЯРИЛЦЛАГАД ОРОХ: schools without an interview go straight on to 1.4; the interview e-mail.
	{Stage: "DT1042_19:CLIENT", Template: 365, Run: func(x *robot) error {
		s, err := x.School(d4sSchool)
		if err != nil {
			return err
		}
		if s.Interview(schoolinfo.D4MN, schoolinfo.Any) != "yes" {
			if err := x.Move("no-interview", "DT1042_19:UC_T9JOE9"); err != nil {
				return err
			}
		}
		return x.Email("interview-email", "1042-365-0")
	}},
	// 1.4. СУРГУУЛИЙН ХАРИУ: missed the interview → ТЭНЦЭЭГҮЙ; else the e-mail on waiting for the answer.
	{Stage: "DT1042_19:UC_T9JOE9", Template: 493, Run: func(x *robot) error {
		if x.Is(d4sInterviewed, d4sNotInterviewed) {
			if err := x.Move("missed-interview", "DT1042_19:UC_NNSZ2P"); err != nil {
				return err
			}
		}
		return x.Email("answer-email", "1042-493-0")
	}},
	// 1.4.1 ТЭНЦСЭН: the admission e-mail for the payment type (a to-do when it's empty) and, unless the visa is
	// by invitation, the property e-mail once.
	{Stage: "DT1042_19:UC_4C7R12", Template: 591, Run: func(x *robot) error {
		if err := d4DefaultVisa(x); err != nil {
			return err
		}
		switch {
		case x.Is(d4sPayType, d4sPayPaper, d4sPayFlywireOrAcct):
			if err := x.Email("admitted-pay-email", "1042-591-0"); err != nil {
				return err
			}
		case x.Is(d4sPayType, d4sPayEmailAcct, d4sPayFlywire):
			if err := x.Email("admitted-invoice-email", "1042-591-1"); err != nil {
				return err
			}
		case x.Empty(d4sPayType):
			if err := x.Email("admitted-no-pay-type-email", "1042-591-2"); err != nil {
				return err
			}
			if err := x.TodoFor("no-pay-type", "{=Document:ASSIGNED_BY_ID}", "Сургалтын төлбөрийн төрөл хоосон байна\n"+
				"Энэ сургуулийн төлбөрийн төрөл тодорхойгүй байна. Оюутанд төлбөрийн заавраа өгч, item дээр төрлийг нь сонгоно уу",
				`=dateadd({=System:Now},"24h")`); err != nil {
				return err
			}
		}
		if !x.Is(d4sVisaClass, d4sVisaInvite) && x.Text(d4sPropertyMail) != d4sPropertyMailY {
			if err := x.Email("property-email", "1042-591-3"); err != nil {
				return err
			}
			return x.Set("property-email-sent", map[string]any{d4sPropertyMail: d4sPropertyMailY})
		}
		return nil
	}},
	// 1.5. СУРГАЛТЫН ТӨЛБӨР ТӨЛӨХ: the tuition e-mail for the payment type.
	{Stage: "DT1042_19:UC_SA20MK", Template: 371, Run: func(x *robot) error {
		for pay, key := range d4sPayEmail {
			if x.Is(d4sPayType, pay) {
				if err := x.Email("tuition-email", key); err != nil {
					return err
				}
			}
		}
		if x.Empty(d4sPayType) {
			return x.Email("tuition-no-pay-type-email", "1042-371-4")
		}
		return nil
	}},
	// 1.6.1 ҮЛ ХӨДЛӨХ ХҮЛЭЭГДЭЖ БАЙГАА: a visa by invitation needs no property → 1.7; else the property e-mail.
	{Stage: "DT1042_19:UC_JJ0W19", Template: 645, Run: func(x *robot) error {
		if err := d4DefaultVisa(x); err != nil {
			return err
		}
		if x.Is(d4sVisaClass, d4sVisaInvite) {
			return x.Move("no-property", "DT1042_19:UC_0CK6X6")
		}
		return x.Email("property-email", "1042-645-0")
	}},
	// 1.7. ДОТУУР БАЙРНЫ БҮРТГЭЛ: no dormitory → 1.8; with one, the dormitory e-mail.
	{Stage: "DT1042_19:UC_0CK6X6", Template: 367, Run: func(x *robot) error {
		if x.Is(d4sDorm, d4sDormNo) {
			return x.Move("no-dorm", "DT1042_19:UC_0NQF10")
		}
		if x.Is(d4sDorm, d4sDormYes) {
			return x.Email("dorm-email", "1042-367-0")
		}
		return nil
	}},
	// 1.8. ТҮВШИН ТОГТООХ ШАЛГАЛТ: no level test → 1.9 (with a dormitory) or АМЖИЛТТАЙ; with one, a to-do.
	{Stage: "DT1042_19:UC_0NQF10", Template: 369, Run: func(x *robot) error {
		if !x.Is(d4sLevelTest, d4sLevelTestYes) {
			if x.Is(d4sDorm, d4sDormYes) {
				return x.Move("no-test-dorm", "DT1042_19:UC_C8L9ZE")
			}
			return x.Move("no-test-no-dorm", "DT1042_19:SUCCESS")
		}
		return x.Todo("level-test", "{=Document:TITLE} ({=Document:UF_CRM_9_1787655637 > printable}) түвшин тогтоох "+
			"шалгалт өгөх шатанд орлоо. \"Түвшин тогтоох шалгалтын өдөр\"-ийг бөглөж, шалгалт өгсний дараа "+
			"\"Түвшин тогтоох шалгалт өгсөн\"-ийг чагтална уу.", 0)
	}},
	// 1.9. ДОТУУР БАЙРНЫ ТӨЛБӨР: no dormitory → АМЖИЛТТАЙ; with one, a to-do for the invoice and deadline.
	{Stage: "DT1042_19:UC_C8L9ZE", Template: 373, Run: func(x *robot) error {
		if x.Is(d4sDorm, d4sDormNo) {
			return x.Move("no-dorm", "DT1042_19:SUCCESS")
		}
		if x.Is(d4sDorm, d4sDormYes) {
			return x.Todo("dorm-payment", "{=Document:TITLE} ({=Document:UF_CRM_9_1787655637 > printable}) дотуур байрны "+
				"төлбөрийн шатанд орлоо. Сургуулиас ирсэн \"Дотуур байрны нэхэмжлэл\" файл болон \"Дотуур байрны төлбөр "+
				"төлөх хугацаа\"-г оруулна уу. Төлбөр төлсөн баримтыг \"Дотуур байрны төлбөр төлсөн баримт\"-д оруулахад "+
				"АМЖИЛТТАЙ руу шилжинэ.", 0)
		}
		return nil
	}},
	// АМЖИЛТТАЙ: the dormitory e-mail when its receipt is in, and the record copied into 2. VISA.
	{Stage: "DT1042_19:SUCCESS", Template: 375, Run: func(x *robot) error {
		if !x.Empty(d4sDormReceipt) {
			if err := x.Email("dorm-paid-email", "1042-375-0"); err != nil {
				return err
			}
		}
		return x.Copy("to-visa", "{=Document:TITLE}", 21, "DT1042_21:NEW", nil)
	}},
	// ТЭНЦЭЭГҮЙ: the e-mail and a to-do to agree the next school.
	{Stage: "DT1042_19:UC_NNSZ2P", Template: 497, Run: func(x *robot) error {
		if err := x.Email("failed-email", "1042-497-0"); err != nil {
			return err
		}
		return x.Todo("next-school", "{=Document:TITLE} сургуульдаа тэнцээгүй ({=Document:UF_CRM_9_1787655637 > printable}). "+
			"Оюутантай холбогдож дараагийн сургууль/элсэлтийг тохирно уу. Шинэ сургууль сонгосон бол шинэ карт үүсгэнэ үү.", 0)
	}},
	// ХУГАЦАА ЗАСВАРЛАХ: the D4 UNIVERSITY ID again (after the round or intake changed), then back to the stage before.
	{Stage: d4sFixDeadlines, Template: 643, Run: func(x *robot) error {
		// The deadlines again, as 1.1 sets them. (Bitrix24's robot cleared them instead: its "Modify item" read the
		// result of 1.1's lookup, which doesn't run at this stage.)
		if _, err := d4sDates(x); err != nil {
			return err
		}
		// Bitrix24 moves the record to {=Document:PREVIOUS_STAGE_ID}: our copy's previousStageId.
		if prev := x.Text(d4sPrevStage); prev != "" && prev != d4sFixDeadlines {
			return x.Move("back", prev)
		}
		return nil
	}},
	// 1.6.2 САЙН ЦАХИМ - ҮЛ ХӨДЛӨХ: the property pledge and the training contract, for staff to print (Bitrix24
	// templates 35 and 21).
	{Stage: "DT1042_19:UC_IVPHZN", Template: 529, Run: d4PrintContracts},
}}

// d4PrintContracts makes the D4 training contract and the property pledge (Bitrix24 templates 21 and 35), for staff to
// print and sign with the student. Stages 1.6.2 (529) and 2.2.1 (481) make both.
func d4PrintContracts(x *robot) error {
	if _, err := x.Document("property-pledge", "35", "Үл хөдлөх хөрөнгийн барьцаа, баталгааны гэрээ"); err != nil {
		return err
	}
	_, err := x.Document("training-contract", "21", "Хэлний бэлтгэлийн элсэлт, сургалтын гэрээ")
	return err
}
