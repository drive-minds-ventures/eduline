package crm

// D4 language students, "1. СУРГУУЛЬ" (SPA 1042 Хэлний бэлтгэл, pipeline 19): the language school, from the
// contract to admission, tuition and the dormitory. Replaces Bitrix24 robot templates 361, 363, 365, 367, 369, 371,
// 373, 375, 493, 497, 591, 593, 529, 643 and 645.
//
// What differs per school is in three tables: d4sSchools (what 1.0–1.3 set and where they go), d4sOnlineLinks (the
// school's online registration page) and d4sUniversityIDs (the D4 UNIVERSITY ID for a school and intake).

import "strconv"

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
	d4sFixDeadlines  = "DT1042_19:UC_ZEAZOL"  // ХУГАЦАА ЗАСВАРЛАХ
	d4sInfoEntity    = 1056                   // ИХ СУРГУУЛИЙН МЭДЭЭЛЭЛ
	d4sInfoID        = "UF_CRM_15_1789390262" // its UNIVERSITY ID
	d4sPropertyMailY = "Y"                    // Автомат: үл хөдлөхийн имейл явсан
)

// Their options.
const (
	d4sInterviewYes       = 1679 // Ярилцлагатай эсэх: Ярилцлагатай сургууль
	d4sInterviewNo        = 1681 // Ярилцлагатай эсэх: Ярилцлагагүй сургууль
	d4sPayPaper           = 1719 // Сургалтын төлбөрийн төрөл: Цаас
	d4sPayFlywireOrAcct   = 1721 // Сургалтын төлбөрийн төрөл: Flywire эсвэл Солонгос 1 удаагийн данс
	d4sPayEmailAcct       = 1723 // Сургалтын төлбөрийн төрөл: Мейл - Солонгос 1 удаагийн данс
	d4sPayFlywire         = 1725 // Сургалтын төлбөрийн төрөл: Flywire
	d4sRoomGood           = 1965 // Дотуур байрны хүрэлцээ: Хүрэлцээ сайн
	d4sRoomLow            = 1967 // Дотуур байрны хүрэлцээ: Хүрэлцээ бага
	d4sRoomNone           = 1969 // Дотуур байрны хүрэлцээ: Дотуур байргүй
	d4sOnlineYes          = 2123 // Онлайн бүртгэл хийгдсэн эсэх: ТИЙМ
	d4sOnlineNo           = 2125 // Онлайн бүртгэл хийгдсэн эсэх: ҮГҮЙ
	d4sDormYes            = 1671 // Дотуур байранд орох эсэх: Тийм
	d4sDormNo             = 1673 // Дотуур байранд орох эсэх: Үгүй
	d4sLevelTestYes       = 1699 // Түвшин тогтоох шалгалт өгөх эсэх: Тийм
	d4sNotInterviewed     = 2129 // Ярилцлаганд орсон эсэх: ОРООГҮЙ
	d4sVisaInvite         = 1989 // Визний ангилал: Урилга
	d4sRound1             = 1821 // Ээлж: 1-р ээлж
	d4sRound2             = 1823 // Ээлж: 2-р ээлж
	d4sRound3             = 1825 // Ээлж: 3-р ээлж
	d4sYear2026           = 453  // Элсэлтийн он (list 47): 2026, by the IDs the robots write
	d4sSeasonDecember     = 669  // Элсэлтийн улирал (list 49): December ("-12-"), by the IDs the robots write
	d4sKeepInterviewField = -1   // d4sSchools: 1.0 leaves Ярилцлагатай эсэх as it is
)

// Language schools (Bitrix24 list 55, "Сонгосон сургууль"), named as the robots' titles name them. The list's own
// names aren't in our docs; schools no robot names are by their number.
const (
	schHanyangSeoul     = 609 // Hanyang University / Seoul campus
	schSungshin         = 611 // Sungshin Women's University
	schKorea            = 613 // Korea University
	schChungAng         = 615 // Chung-Ang University
	schSKKUSeoul        = 617 // SKKU / Seoul campus
	schSKKUSuwon        = 619 // SKKU / Suwon campus
	schKonkuk           = 621 // Konkuk University
	schInha             = 623 // Inha University
	schHongik           = 627 // Hongik University
	schDongguk          = 629 // Dongguk University
	sch631              = 631
	schUniversitySeoul  = 633 // University of Seoul
	schSeoulTheological = 635 // Seoul Theological University
	schSunmoon          = 637 // Sunmoon University
	schSWU              = 639 // Seoul Women's University (SWU)
	sch641              = 641
	schBUFS             = 643 // Busan University of Foreign Studies (BUFS)
	schKeimyung         = 645 // Keimyung University
	schSilla            = 647 // Silla University
	schChungbuk         = 649 // Chungbuk National University
	schYeungnam         = 651 // Yeungnam University
	schSNU              = 653 // Seoul National University
	schGachon           = 655 // Gachon University
	schHanyangERICA     = 657 // Hanyang University / ERICA
	schCatholic         = 659 // The Catholic University of Korea
	sch661              = 661
	schShinhan          = 663 // Shinhan University
	schSejong           = 665 // Sejong University
	schHansung          = 667 // Hansung University
	sch673              = 673
	sch675              = 675
	sch677              = 677
	sch679              = 679
	schKAU              = 681 // Korea Aerospace University (KAU)
)

// d4sSchoolSteps: what the robots do for one school.
type d4sSchoolSteps struct {
	// 1.0: Ярилцлагатай эсэх (0: Ярилцлагагүй, as for every school not listed), Сургалтын төлбөрийн төрөл and
	// Дотуур байрны хүрэлцээ (0: left as they are).
	interview, pay, room int
	// 1.2: the school has no online registration: "Онлайн бүртгэл хийгдсэн" is set to ТИЙМ (noOnline), and the
	// record goes straight on to 1.3 ЯРИЛЦЛАГАД ОРОХ (skipOnline).
	noOnline, skipOnline bool
	// 1.3: the school interviews, so the record waits there; any other school goes straight on to 1.4.
	interviews bool
}

var d4sSchools = map[int]d4sSchoolSteps{
	// Bitrix24 did: Hanyang is left out of "Ярилцлагагүй" but isn't in "Ярилцлагатай" either.
	schHanyangSeoul: {interview: d4sKeepInterviewField, pay: d4sPayPaper, room: d4sRoomLow},
	schSungshin:     {pay: d4sPayPaper, room: d4sRoomGood},
	schKorea:        {pay: d4sPayFlywireOrAcct, room: d4sRoomLow},
	schChungAng:     {pay: d4sPayFlywireOrAcct, room: d4sRoomLow},
	schSKKUSeoul:    {pay: d4sPayEmailAcct, room: d4sRoomNone},
	schSKKUSuwon:    {pay: d4sPayEmailAcct, room: d4sRoomLow},
	// Bitrix24 did: Konkuk is in both interview lists, so it wrote Ярилцлагагүй, then Ярилцлагатай.
	schKonkuk:       {interview: d4sInterviewYes, pay: d4sPayPaper, room: d4sRoomGood, interviews: true},
	schInha:         {pay: d4sPayPaper, room: d4sRoomGood, noOnline: true, skipOnline: true},
	schHongik:       {interview: d4sInterviewYes, pay: d4sPayPaper, room: d4sRoomNone, noOnline: true, skipOnline: true, interviews: true},
	schDongguk:      {pay: d4sPayPaper, room: d4sRoomLow, interviews: true},
	sch631:          {room: d4sRoomLow},
	schSunmoon:      {interview: d4sInterviewYes, pay: d4sPayPaper, noOnline: true, skipOnline: true, interviews: true},
	schSWU:          {pay: d4sPayFlywire, room: d4sRoomLow, noOnline: true, skipOnline: true},
	sch641:          {pay: d4sPayPaper},
	schBUFS:         {pay: d4sPayPaper, room: d4sRoomLow},
	schKeimyung:     {interview: d4sInterviewYes, pay: d4sPayPaper, room: d4sRoomLow, noOnline: true, skipOnline: true, interviews: true},
	schSilla:        {pay: d4sPayPaper, room: d4sRoomGood, noOnline: true, skipOnline: true},
	schChungbuk:     {pay: d4sPayPaper, room: d4sRoomGood, noOnline: true, skipOnline: true},
	schYeungnam:     {pay: d4sPayPaper, room: d4sRoomGood, noOnline: true, skipOnline: true},
	schSNU:          {pay: d4sPayPaper, room: d4sRoomLow},
	schGachon:       {pay: d4sPayPaper, room: d4sRoomGood},
	schHanyangERICA: {pay: d4sPayPaper, room: d4sRoomGood, noOnline: true, skipOnline: true},
	schCatholic:     {pay: d4sPayPaper, room: d4sRoomLow, noOnline: true}, // stays at 1.2
	sch661:          {skipOnline: true},                                   // to 1.3 without ТИЙМ
	schShinhan:      {pay: d4sPayPaper, room: d4sRoomLow},
	schHansung:      {interview: d4sInterviewYes, room: d4sRoomNone, interviews: true},
	sch673:          {pay: d4sPayPaper, room: d4sRoomGood, noOnline: true, skipOnline: true},
	sch675:          {pay: d4sPayPaper},
	sch677:          {pay: d4sPayPaper},
	sch679:          {pay: d4sPayPaper},
	schKAU:          {pay: d4sPayPaper},
}

// d4sOnlineLinks: the school's online registration page, set on 1.2.
var d4sOnlineLinks = map[int]string{
	schHanyangSeoul:     "https://portal.hanyang.ac.kr/haksa/wons/wonsH.do?yim=1#!Q09OVFJPTExFUiRAXiNoeWluQ29udGVudHMkQF5sb2dpblluPTAmbG9jYWxlPSYkQF4vaGFrc2Evd29ucy9qaXdvbkFubmFlLmRv",
	schSungshin:         "https://tis.sungshin.ac.kr/comm/nxui/member/join.do?join=5&fbclid=IwZXh0bgNhZW0CMTAAAR2vIIR8U2Sos5qT36Exvl6EMbNudBptjHzb8WvpFpjaAuLZ08xmFJJMhXQ_aem_92PakmVeFHdzE5OMN9vJOg",
	schKonkuk:           "https://www.eformsign.com/eform/document/external_user_view_service.html?company_id=751721d109f7474c91b23c7b294d8370&template_id=1d2d7c8e16774cf2b1d1f6e022f941c5&recipient&country_code=kr&fbclid=IwY2xjawPtLbdleHRuA2FlbQIxMAABHW142lv45UaIFNcswaUUnO8BRBxMlhUt7YpxLxzyGWwDwI_wTorOELc8-g_aem_7vJqDOQZD1SIKOx5uSvG4g",
	schChungAng:         "https://korean.cau.ac.kr/apply/index.php?mid=P00&lang=ko",
	schUniversitySeoul:  "https://uosklcp.uway.com/uosklcp/apply/login",
	schSeoulTheological: "https://klei.stu.ac.kr/application/?fbclid=IwZXh0bgNhZW0CMTAAAR2KAKKlzApUXhlET9n_FzS8D-3zh_i7jhrjOD7DYT_YrbHy3T9YjDLFUs0_aem_yeZRiZU_8QiQs33PA796_g",
	schKorea:            "https://klc.korea.ac.kr/klckor/course/regular_intro.do",
	schSKKUSeoul:        "https://kingoinfo.skku.edu/gaia/nxui/outdex.html?language=EN&menuId=NHSLK010101M",
	schSKKUSuwon:        "https://kingoinfo.skku.edu/gaia/nxui/outdex.html?language=EN&menuId=NHSLK010101M",
	schSunmoon:          "https://smukli.uway.com/smukli/apply/appls",
	schDongguk:          "https://support.dongguk.edu/unis/index.do?t=5653394862446C315A473131566E527064573535626C553064556B7A4B3239575456645A52465A6C546E70334B7A45724D45786C655778754D3049335748687A0D0A626B35575643397656464176636A52486130526E55673D3D",
	schGachon:           "https://www.jinhakapply.com/",
	schSNU:              "https://lei.snu.ac.kr/mobile/en/klec/regular/application.jsp",
	schSejong:           "https://sos.sejong.ac.kr/kor/admission/guide/koreanEdu.do",
	schHansung:          "https://koreandev.hansung.ac.kr/agency/login.php",
}

// d4sUniversityIDs: the D4 UNIVERSITY ID for a school, intake and round, set on 1.1 and ХУГАЦАА ЗАСВАРЛАХ. Every
// row that matches is written, in this order.
var d4sUniversityIDs = []struct {
	school, year, season, round int
	id                          string
}{
	{schSungshin, d4sYear2026, d4sSeasonDecember, d4sRound1, "SUNGSHIN-D4-2026-12-R1"},
	{schSungshin, d4sYear2026, d4sSeasonDecember, d4sRound2, "SUNGSHIN-D4-2026-12-R2"},
	{schSungshin, d4sYear2026, d4sSeasonDecember, d4sRound3, "SUNGSHIN-D4-2026-12-R3"},
	{schSunmoon, d4sYear2026, d4sSeasonDecember, d4sRound1, "SUNMOON-D4-2026-12-R1"},
	{schHanyangSeoul, d4sYear2026, d4sSeasonDecember, d4sRound1, "HANYANG-SEOUL-D4-2026-12-R1"},
	{schKorea, d4sYear2026, d4sSeasonDecember, d4sRound1, "KOREA-D4-2026-12-R1"},
	{schChungAng, d4sYear2026, d4sSeasonDecember, d4sRound1, "CHUNGANG-D4-2026-12-R1"},
	{schChungAng, d4sYear2026, d4sSeasonDecember, d4sRound2, "CHUNGANG-D4-2026-12-R2"},
	{schChungAng, d4sYear2026, d4sSeasonDecember, d4sRound3, "CHUNGANG-D4-2026-12-R3"},
	{schInha, d4sYear2026, d4sSeasonDecember, d4sRound1, "INHA-D4-2026-12-R1"},
	{schKeimyung, d4sYear2026, d4sSeasonDecember, d4sRound1, "KEIMYUNG-D4-2026-12-R1"},
	{schHongik, d4sYear2026, d4sSeasonDecember, d4sRound1, "HONGIK-D4-2026-12-R1"},
	{schDongguk, d4sYear2026, d4sSeasonDecember, d4sRound1, "DONGGUK-D4-2026-12-R1"},
	{schSKKUSeoul, d4sYear2026, d4sSeasonDecember, d4sRound1, "SKKU-SEOUL-D4-2026-12-R1"},
	{schSKKUSuwon, d4sYear2026, d4sSeasonDecember, d4sRound1, "SKKU-SUWON-D4-2026-12-R1"},
	{schHanyangERICA, d4sYear2026, d4sSeasonDecember, d4sRound1, "HANYANG-ERICA-D4-2026-12-R1"},
	{schKonkuk, d4sYear2026, d4sSeasonDecember, d4sRound1, "KONKUK-D4-2026-12-R1"},
	{schGachon, d4sYear2026, d4sSeasonDecember, d4sRound1, "GACHON-D4-2026-12-R1"},
	{schSWU, d4sYear2026, d4sSeasonDecember, d4sRound1, "SWU-D4-2026-12-R1"},
	{schYeungnam, d4sYear2026, d4sSeasonDecember, d4sRound1, "YEUNGNAM-D4-2026-12-R1"},
	{schSilla, d4sYear2026, d4sSeasonDecember, d4sRound1, "SILLA-D4-2026-12-R1"},
	{schSNU, d4sYear2026, d4sSeasonDecember, d4sRound1, "SNU-D4-2026-12-R1"},
	{schChungbuk, d4sYear2026, d4sSeasonDecember, d4sRound1, "CHUNGBUK-D4-2026-12-R1"},
	{schCatholic, d4sYear2026, d4sSeasonDecember, d4sRound1, "CATHOLIC-D4-2026-12-R1"},
	{schHansung, d4sYear2026, d4sSeasonDecember, d4sRound1, "HANSUNG-D4-2026-12-R1"},
	{schBUFS, d4sYear2026, d4sSeasonDecember, d4sRound1, "BUFS-D4-2026-12-R1"},
	{schKAU, d4sYear2026, d4sSeasonDecember, d4sRound1, "KAU-D4-2026-12-R1"},
	{schSejong, d4sYear2026, d4sSeasonDecember, d4sRound1, "SEJONG-D4-2026-12-R1"},
	{schShinhan, d4sYear2026, d4sSeasonDecember, d4sRound1, "SHINHAN-D4-2026-12-R1"},
	// Bitrix24 did: Inha's "2-р ээлж" robot checks 1-р ээлж, so a round-1 Inha student ends up with R2.
	{schInha, d4sYear2026, d4sSeasonDecember, d4sRound1, "INHA-D4-2026-12-R2"},
}

// d4sDeadlines: the deadlines 1.1 copies from the school's ИХ СУРГУУЛИЙН МЭДЭЭЛЭЛ row (SPA 1042 field ← SPA 1056 field).
var d4sDeadlines = [][2]string{
	{"UF_CRM_9_1789392201838", "UF_CRM_15_1789390878"},    // Материал бүрдүүлэлтийн хугацаа
	{"UF_CRM_9_1789392220019", "UF_CRM_15_1789390971"},    // Онлайн бүртгэлийн хугацаа
	{"UF_CRM_9_1789392244584", "UF_CRM_15_1789396116"},    // Ярилцлага авах өдөр
	{"UF_CRM_9_1789396642927", "UF_CRM_15_1789395974"},    // Сургалтын төлбөр төлөх хугацаа
	{"UF_CRM_9_1789396658065", "UF_CRM_15_1789396007"},    // Дотуур байрны төлбөр төлөх хугацаа
	{"UF_CRM_9_1789396677148", "UF_CRM_15_1789396053"},    // Тосох үйлчилгээнд хамрагдах эсэхийг шийдэх хугацаа
	{"UF_CRM_9_1789396708088", "UF_CRM_15_1789396234"},    // Дотуур байранд орох өдөр
	{"UF_CRM_9_1789396743932", "UF_CRM_15_1789396257"},    // Хилээр нэвтрэх өдөр
	{"UF_CRM_9_1789396756712", "UF_CRM_15_1789396295"},    // Хичээл эхлэх өдөр
	{"UF_CRM_9_1789396770522", "UF_CRM_15_1789396461676"}, // LEVEL TEST авах өдөр
	{d4sHasInterview, "UF_CRM_15_1789391269517"},          // Ярилцлагатай эсэх
	{d4sDormRoom, "UF_CRM_15_1789396423129"},              // Дотуур байрны хүрэлцээ (its "Дотуур байртай эсэх")
}

// d4sPayEmail: the tuition e-mail on 1.5 for each payment type.
var d4sPayEmail = map[int]string{
	d4sPayPaper: "1042-371-0", d4sPayFlywireOrAcct: "1042-371-1", d4sPayEmailAcct: "1042-371-2", d4sPayFlywire: "1042-371-3",
}

// d4sSchoolOf: the record's school and what the robots do for it.
func d4sSchoolOf(x *robot) d4sSchoolSteps {
	id, _ := strconv.Atoi(x.Text(d4sSchool))
	return d4sSchools[id]
}

// d4sSetUniversityID writes the D4 UNIVERSITY ID rows that match the record.
func d4sSetUniversityID(x *robot) error {
	for _, u := range d4sUniversityIDs {
		if x.Is(d4sSchool, u.school) && x.Is(d4sSeason, u.season) && x.Is(d4sRound, u.round) && x.Is(d4sYear, u.year) {
			if err := x.Set("university-id-"+u.id, map[string]any{d4sUniversityID: u.id}); err != nil {
				return err
			}
		}
	}
	return nil
}

// d4sReadInfo reads the school's ИХ СУРГУУЛИЙН МЭДЭЭЛЭЛ row by the record's D4 UNIVERSITY ID.
func d4sReadInfo(x *robot) (map[string]any, error) {
	fields := make([]string, 0, len(d4sDeadlines))
	for _, d := range d4sDeadlines {
		fields = append(fields, d[1])
	}
	return x.Read("university-info", d4sInfoEntity, [][]emailCond{{eq(d4sInfoID, "{=Document:"+d4sUniversityID+"}")}}, fields...)
}

func init() { codePipelines = append(codePipelines, d4School) }

var d4School = codePipeline{EntityTypeID: 1042, CategoryID: 19, Name: "1. СУРГУУЛЬ", Stages: []codeStage{
	// 1.0. ГЭРЭЭ БАЙГУУЛСАН ОЮУТАН: the student's name as the title, the school's interview, payment type and
	// dormitory room, the contract e-mail, then on to 1.1.
	{Stage: "DT1042_19:NEW", Template: 361, Run: func(x *robot) error {
		if err := x.Set("title", map[string]any{"TITLE": "{=Document:CONTACT_ID > printable}"}); err != nil {
			return err
		}
		s := d4sSchoolOf(x)
		interview := s.interview
		if interview == 0 {
			interview = d4sInterviewNo
		}
		if interview != d4sKeepInterviewField {
			if err := x.Set("interview", map[string]any{d4sHasInterview: interview}); err != nil {
				return err
			}
		}
		if s.pay != 0 {
			if err := x.Set("pay-type", map[string]any{d4sPayType: s.pay}); err != nil {
				return err
			}
		}
		if s.room != 0 {
			if err := x.Set("dorm-room", map[string]any{d4sDormRoom: s.room}); err != nil {
				return err
			}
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
		if err := d4sSetUniversityID(x); err != nil {
			return err
		}
		info, err := d4sReadInfo(x)
		if err != nil {
			return err
		}
		deadlines := map[string]any{}
		for _, d := range d4sDeadlines {
			deadlines[d[0]] = info[d[1]]
		}
		if err := x.Set("deadlines", deadlines); err != nil {
			return err
		}
		if err := x.Email("documents-email", "1042-593-0"); err != nil {
			return err
		}
		if ok, err := x.Wait("pause", "1m"); err != nil {
			return err
		} else if ok && x.Empty(d4sUniversityID) {
			return x.Todo("no-university-id", "{=Document:TITLE} ({=Document:UF_CRM_9_1787655637 > printable}, "+
				"{=Document:UF_CRM_9_1788071172 > printable} {=Document:UF_CRM_9_1787546688 > printable}): "+
				"\"D4 UNIVERSITY ID\" олдсонгүй тул материал, онлайн бүртгэл, ярилцлага, төлбөрийн хугацаанууд хоосон байна. "+
				"\"Их сургуулийн мэдээлэл\" (1056)-д энэ сургууль/элсэлтийн мөр байгаа эсэхийг шалгаад, картад "+
				"\"D4 UNIVERSITY ID\"-г бичнэ үү. ID бичихэд хугацаанууд автоматаар орж ирнэ.", 0)
		}
		return nil
	}},
	// 1.2. СУРГУУЛИЙН ОNLINE БҮРТГЭЛ: the school's registration link; schools without online registration are
	// marked done and go on to 1.3; the registration e-mail while it isn't done.
	{Stage: "DT1042_19:PREPARATION", Template: 363, Run: func(x *robot) error {
		id, _ := strconv.Atoi(x.Text(d4sSchool))
		s := d4sSchools[id]
		if link, ok := d4sOnlineLinks[id]; ok {
			if err := x.Set("online-link", map[string]any{d4sOnlineLink: link}); err != nil {
				return err
			}
		}
		if s.noOnline {
			if err := x.Set("online-done", map[string]any{d4sOnlineDone: d4sOnlineYes}); err != nil {
				return err
			}
		}
		if x.Is(d4sOnlineDone, d4sOnlineNo) {
			if err := x.Email("online-email", "1042-363-0"); err != nil {
				return err
			}
		}
		if s.skipOnline {
			return x.Move("to-interview", "DT1042_19:CLIENT")
		}
		return nil
	}},
	// 1.3. ЯРИЛЦЛАГАД ОРОХ: schools without an interview go straight on to 1.4; the interview e-mail.
	{Stage: "DT1042_19:CLIENT", Template: 365, Run: func(x *robot) error {
		if !d4sSchoolOf(x).interviews {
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
		if err := d4sSetUniversityID(x); err != nil {
			return err
		}
		info, err := d4sReadInfo(x)
		if err != nil {
			return err
		}
		// The deadlines again from the school's row, as 1.1 sets them. (Bitrix24's robot cleared them instead: its
		// "Modify item" read the result of 1.1's lookup, which doesn't run at this stage.)
		deadlines := map[string]any{}
		for _, d := range d4sDeadlines[:10] {
			deadlines[d[0]] = info[d[1]]
		}
		if err := x.Set("deadlines", deadlines); err != nil {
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
