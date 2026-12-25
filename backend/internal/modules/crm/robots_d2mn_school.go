package crm

// D2 Mongolia students, "1. СУРГУУЛЬ" (SPA 1046 Үндсэн анги (mn), pipeline 25): applications and admission, one item
// per school the student applies to. Replaces Bitrix24 robot templates 379, 381, 383, 385, 387, 443, 447, 449, 589,
// 489, 665, 675 and 677.
//
// Each item holds its school in one of five fields (Сонгосон сургууль, then the 2nd–5th choice), each a Bitrix24 list
// of its own with its own element ids. The per-school robots are one table, d2mnSchools, and a loop per stage.

import (
	"fmt"
	"strings"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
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

// d2mnSchool: one university, and what the 1. СУРГУУЛЬ robots do for it.
type d2mnSchool struct {
	name string
	// choice: its element in each school list, in f1046Choice's order (0: not in that list).
	choice [5]int
	// quirk: stages (by template) whose Bitrix24 robots check other elements than choice.
	quirk map[int][5]int
	// uni: the ҮНДСЭН АНГИЙН ИХ СУРГУУЛЬ option 1.6 sets, with the major (0: none).
	uni int
	// post: where 1.0 says to post the documents (nil: no step).
	post *schoolPost
	// apply: the online application site 1.2.1 sets, by programme.
	apply map[int]string
	// noInterview: programmes with no interview: 1.4 goes straight on to 1.5.
	noInterview []int
}

// schoolPost: the admissions office in Korean, its address and phone.
type schoolPost struct{ office, address, phone string }

// chosen: the item's school is this one, as the stage's robots check it.
func (s *d2mnSchool) chosen(x *robot, template int) bool {
	ids := s.choice
	if q, ok := s.quirk[template]; ok {
		ids = q
	}
	for i, id := range ids {
		if id != 0 && x.Is(f1046Choice[i], id) {
			return true
		}
	}
	return false
}

// d2mnSchools, by their element in Сонгосон сургууль. Where an item matches two rows (only Sunmoon and Silla at 1.0),
// the later row's step runs last, as in Bitrix24.
var d2mnSchools = []d2mnSchool{
	{name: "Hanyang University / Seoul campus", choice: [5]int{147, 221, 279, 337, 395}, uni: 2505,
		post:  &schoolPost{"한양대학교 국제입학팀", "(04763) 서울시 성동구 왕십리로 222 한양대학교 국제관 218호 국제입학팀 ", "82-2-2220-2445"},
		apply: map[int]string{programB: "https://www.jinhakapply.com/", programM: "https://www.jinhakapply.com/"}},
	{name: "Hanyang University / ERICA campus", choice: [5]int{149, 269, 327, 385, 443}, uni: 2507, noInterview: []int{programB},
		post:  &schoolPost{"한양대학교 국제팀", "대한민국 안산시  상록구 한양대학로 55 한양대학교 행복복지관 3층 국제팀  ", "82-31-400-4912"},
		apply: map[int]string{programB: "https://www.jinhakapply.com/", programM: "https://www.jinhakapply.com/"}},
	{name: "Korea University", choice: [5]int{151, 225, 283, 341, 399}, uni: 2527, noInterview: []int{programB, programM},
		post:  &schoolPost{"고려대학교 국제처 국제교육팀 ", "(02841) 서울특별시 성북구 안암로 145 고려대학교 동원글로벌리더십홀 301호", "82-2-3290-5156"},
		apply: map[int]string{programB: "https://www.uwayapply.com/main.htm", programM: "https://graduate2.korea.ac.kr/main/main.html"}},
	{name: "Chung-Ang University", choice: [5]int{153, 227, 285, 343, 401}, uni: 2487, noInterview: []int{programB},
		post:  &schoolPost{"중앙대학교 국제교류팀", "(06974) 서울시 동작구 흑석로 84 (흑석동 221) 중앙대학교 310관 (100주년 기념관) 2층 ", "82-02-820-6575"},
		apply: map[int]string{programB: "http://korean.cau.ac.kr/apply", programM: "http://korean.cau.ac.kr/apply"}},
	{name: "Sungkyunkwan University / Seoul campus", choice: [5]int{155, 229, 287, 345, 403}, uni: 2559},
	{name: "Sungkyunkwan University / Suwon campus", choice: [5]int{157, 231, 289, 347, 405}, uni: 2561},
	{name: "Konkuk University", choice: [5]int{159, 233, 291, 349, 407}, uni: 2521, noInterview: []int{programB},
		post:  &schoolPost{"건국대학교 국제처", "(05029) 서울특별시 광진구 능동로 120 건국대학교 법학관(8번 건물) 105호 외국인학생센터", "82-02-2049-6202"},
		apply: map[int]string{programB: "https://www.ek-apply.com/ku/", programM: "https://www.ek-apply.com/ku/"}},
	{name: "Inha University", choice: [5]int{161, 235, 293, 351, 409}, uni: 2513, noInterview: []int{programB},
		post:  &schoolPost{"인하대학교 국제입학팀", "(22212) 인천광역시 미추홀구 인하로 100 인하대학교 김현태 인하드림센터 5층 국제입학팀 외국인 특별전형 담당자 앞", "032-860-8609"},
		apply: map[int]string{programB: "https://internationalcenter.inha.ac.kr", programM: "https://internationalcenter.inha.ac.kr"}},
	{name: "Ajou University", choice: [5]int{163, 237, 295, 353, 411}, uni: 2481,
		post: &schoolPost{"아주대학교 유학생입학팀", "16499 경기도 수원시 영통구 월드컵로 206 율곡관 153", "82-31-219-2925"}},
	{name: "Hongik University", choice: [5]int{165, 239, 297, 355, 413}, uni: 2509, noInterview: []int{programB, programM},
		apply: map[int]string{programB: "http://www.jinhak.com", programM: "http://www.jinhak.com"}},
	{name: "Dongguk University", choice: [5]int{167, 241, 299, 357, 415}, uni: 2497,
		post:  &schoolPost{"동국대학교 글로벌학생팀  ", "(04620) 서울특별시 중구 필동로 1길 30 동국대학교 신공학관 9층 9139호 글로벌학생팀 ", "82-02-2260-4944"},
		apply: map[int]string{programB: "http://www.jinhak.com", programM: "http://www.jinhak.com"}},
	{name: "Kyung Hee University", choice: [5]int{169, 243, 301, 359, 417}, uni: 2533,
		post:  &schoolPost{"경희대학교 글로벌입학팀 ", "(02477) 서울특별시 동대문구 경희대로 26 경희대학교 청운관 1층 학생생활지원 ZONE 글로벌입학팀 ", "82-2-961-9286"},
		apply: map[int]string{programB: "https://www.uwayapply.com/main.htm", programM: "https://www.uwayapply.com/main.htm"}},
	{name: "University of Seoul", choice: [5]int{171, 245, 303, 361, 419}, uni: 2569, noInterview: []int{programB},
		post:  &schoolPost{"서울시립대학교 국제처", "02504) 서울특별시 동대문구 서울시립대로 163 서울시립대학교 대학본부 506호 국제처 학부 외국인특별전형 담당자 앞", "82-02-6490-6659"},
		apply: map[int]string{programB: "https://studyinkorea.go.kr/ko/main.do;jsessionid=osktb8b_U3KD3Cs-S-q12fBGijCQQTPTrdo5b-4I.studyinkorea10", programM: "http://www.jinhak.com"}},
	{name: "Seoul Theological University", choice: [5]int{173, 247, 305, 363, 421}, uni: 2545},
	// Sunmoon: Bitrix24 titled its 1.6 step "Sungshin women's university".
	{name: "Sunmoon University", choice: [5]int{175, 249, 307, 365, 423}, uni: 2565,
		post:  &schoolPost{"선문대학교 글로벌입학팀 ", "(31460) 충남 아산시 탕정면 선문로 221번길 70본관 117호", "82-041-530-2090"},
		apply: map[int]string{programB: "https://ilove.sunmoon.ac.kr/main.do", programM: "https://www.uwayapply.com/main.htm"}},
	{name: "Seoul Women's University", choice: [5]int{177, 251, 309, 367, 425}, uni: 2547, noInterview: []int{programB, programM},
		apply: map[int]string{programB: "https://enter.jinhakapply.com/", programM: "https://enter.jinhakapply.com/"}},
	{name: "Sookmyung Women's University", choice: [5]int{179, 253, 311, 369, 427}, uni: 2555, noInterview: []int{programB},
		post:  &schoolPost{"숙명여자대학교 국제입학팀 학부 담당자 앞", "(04310) 서울시 용산구 청파로 47길 100 숙명여자대학교 백주년기념관 106호", "82-2-710-9813"},
		apply: map[int]string{programB: "https://enter.jinhakapply.com/", programM: "https://enter.jinhakapply.com/"}},
	{name: "Busan University of Foreign Studies", choice: [5]int{181, 255, 313, 371, 429}, uni: 2483},
	// Keimyung: Bitrix24 did post it to Silla's address.
	{name: "Keimyung University", choice: [5]int{183, 257, 315, 373, 431}, uni: 2519,
		post: &schoolPost{"계명대학교 국제협력팀", "(46958) 한국 부산광역시 사상구 백양대로 700번길 140(괘동) 신라대학교 국제교육관 316호, 국제교류팀 ", "82-053-580-6557"}},
	// Silla: Bitrix24 did check Sunmoon's 4th-choice element (365) at 1.0, so those students get Silla's address.
	{name: "Silla University", choice: [5]int{185, 259, 317, 375, 433}, uni: 2553, quirk: map[int][5]int{379: {185, 259, 317, 365, 433}}, noInterview: []int{programB},
		post:  &schoolPost{"신라대학교 국제교류팀", "(46958) 한국 부산광역시 사상구 백양대로 700번길 140(괘동) 신라대학교 국제교육관 316호, 국제교류팀", "82-051-999-5511"},
		apply: map[int]string{programB: "https://enter.jinhakapply.com/", programM: "http://www.jinhak.com"}},
	{name: "Chungbuk National University", choice: [5]int{187, 261, 319, 377, 435}, uni: 2491},
	{name: "Yeungnam University", choice: [5]int{189, 263, 321, 379, 437}, uni: 2571, noInterview: []int{programB},
		apply: map[int]string{programB: "https://www.uwayapply.com/", programM: "http://engraduate.yu.ac.kr/"}},
	{name: "Seoul National University", choice: [5]int{191, 265, 323, 381, 439}, uni: 2541, noInterview: []int{programB, programM},
		apply: map[int]string{programB: "https://admission.snu.ac.kr", programM: "https://admission.snu.ac.kr/international/notice"}},
	{name: "Gachon University", choice: [5]int{193, 267, 325, 383, 441}, uni: 2501, noInterview: []int{programB},
		post:  &schoolPost{"가천대학교 외국인 학부 신 편입학 특별전형’ 담당자", "(13120) 경기도 성남시 수정구 성남대로 1342 가천대학교 글로벌센터 7층 731호 국제교류처 외국인입학팀", "82-031-750-8889"},
		apply: map[int]string{programB: "https://enter.jinhakapply.com/", programM: "https://enter.jinhakapply.com/"}},
	// Seoul Tech: 1.6 checks 2nd-choice element 1315, the other stages 495.
	{name: "Seoul National University of Science and Technology", choice: [5]int{195, 495, 497, 499, 501}, uni: 2543, quirk: map[int][5]int{449: {195, 1315, 497, 499, 501}},
		post:  &schoolPost{"서울과학기술학교 국제처", "(01811) 서울특별시 노원구 공릉로 232, 서울과학기술대학교 국제교류처 국제관 (38번 건물) (115호) 외국인특별전형 담당자 (귀하)", "82-2-970-9206"},
		apply: map[int]string{programB: "http://www.jinhak.com", programM: "http://www.jinhak.com"}},
	{name: "The Catholic University of Korea", choice: [5]int{197, 271, 329, 387, 445}, uni: 2567,
		post:  &schoolPost{"가톨릭대학교 글로벌입학팀 ", "(14662) 경기도 부천시 지봉로 43 가톨릭대학교 성심교정 김수환관 K340 글로벌입학팀 원서접수 담당자 앞 ", "82-2-2164-4751"},
		apply: map[int]string{programB: "https://enter.jinhakapply.com/", programM: "https://uportal.catholic.ac.kr/stw/recu/gexa/20/gexaForeignerAply.do"}},
	{name: "Hanseo University", choice: [5]int{199, 273, 331, 389, 447}, uni: 2503, noInterview: []int{programB},
		apply: map[int]string{programM: "https://graduate.hanseo.ac.kr"}},
	{name: "Shinhan University", choice: [5]int{201, 275, 333, 391, 449}, uni: 2551, noInterview: []int{programB, programM},
		apply: map[int]string{programB: "https://enter.jinhakapply.com/", programM: "https://enter.jinhakapply.com/"}},
	// Sungshin: Bitrix24 had no 1.6 step for it (its "Sungshin" step was Sunmoon's); 2563 is our fix.
	{name: "Sungshin Women's University", choice: [5]int{203, 223, 281, 339, 397}, uni: 2563, noInterview: []int{programB},
		post:  &schoolPost{"성신여자대학교 국제교류처", "/03162/ 서울시 종로구 인사동 5길 25 하나로빌딩 10층 1007호", "82-920-7994"},
		apply: map[int]string{programB: "https://enter.jinhakapply.com/", programM: "https://enter.jinhakapply.com/"}},
	{name: "Korea Aerospace University", choice: [5]int{205, 511, 513, 515, 517}, uni: 2525,
		apply: map[int]string{programB: "https://enter.jinhakapply.com/", programM: "https://enter.jinhakapply.com/"}},
	{name: "Shinansan University", choice: [5]int{207, 1219, 1221, 1223, 1225}, uni: 2549, noInterview: []int{programB}},
	{name: "Jangan University", choice: [5]int{209, 1227, 1229, 1231, 1233}, uni: 2515, noInterview: []int{programB}},
	{name: "Induk University", choice: [5]int{211, 519, 521, 523, 525}, uni: 2511,
		post:  &schoolPost{"인덕대학교 외국인전형 담당자", "(01878) 서울시 노원구 초안산로 12, 인덕대학교 국제교류원 외국인전형 담당자 앞 (귀하)", "82-02-950-7196"},
		apply: map[int]string{programB: "https://idu.induk.ac.kr/ipsiJiwon.do"}},
	{name: "Yewon Arts University", choice: [5]int{213, 503, 505, 507, 509}, uni: 2573, noInterview: []int{programB, programM},
		apply: map[int]string{programM: ""}},
	// Kyung In: only in Сонгосон сургууль.
	{name: "Kyung In Women's University", choice: [5]int{215, 0, 0, 0, 0}, uni: 2535},
	{name: "Yonsei University", choice: [5]int{527, 557, 559, 589, 591}, uni: 2575, noInterview: []int{programB, programM},
		post:  &schoolPost{"연세대학교 입학전형실 외국인전형 담당자 앞 ", "(03722) 서울특별시 서대문구 연세로 50 연세대학교 201동 (백주년기념관) 3층 입학전형실 외국인전형 담당자 앞 ", "82-02-2123-4131"},
		apply: map[int]string{programM: "https://graduate.yonsei.ac.kr"}},
	// Sungkyunkwan without a campus: 1.6 sets nothing for it (it knows only the two campuses).
	{name: "Sungkyunkwan University", choice: [5]int{529, 555, 561, 587, 593}, noInterview: []int{programB},
		post:  &schoolPost{"인문사회과학캠퍼스 국제처 외국인유학생지원팀", "(03063) 서울특별시 종로구 성균관로 25-2 성균관대학교 국제관 2층  90213호", "82- 02-760-0026"},
		apply: map[int]string{programM: "http://admission-global.skku.edu"}},
	{name: "Ewha Women's University", choice: [5]int{531, 553, 563, 585, 595}, uni: 2499, noInterview: []int{programB},
		apply: map[int]string{programM: "http://isa.ewha.ac.kr/"}},
	{name: "Kookmin University", choice: [5]int{533, 551, 565, 583, 597}, uni: 2523, noInterview: []int{programB},
		post:  &schoolPost{"국민대학교 외국인유학생 학부과정 입학 담당자", "(02707) 서울시 성북구 정릉로 77 국민대학교 글로벌센터 203호 국제교류팀 외국인유학생 학부과정 입학 담당자 ", "82-02-910-5823"},
		apply: map[int]string{programM: "https://www.uwayapply.com/main.htm"}},
	{name: "Sejong University", choice: [5]int{535, 549, 567, 581, 599}, uni: 2537,
		post:  &schoolPost{"세종대학교 국제입학팀", "(05006) 서울시 광진구 능동로 209 세종대학교 원스탑서비스센터 (학생회관 209호) 입학팀", "82-02-3408-3973"},
		apply: map[int]string{programM: "https://sos.sejong.ac.kr/eng/index.do"}},
	{name: "Soongsil University", choice: [5]int{537, 547, 569, 579, 601}, uni: 2557,
		post:  &schoolPost{"숭실대학교 중소기업대학원 교학팀 대학원 담당자", "(06978) 서울시 동작구 상도로 369 숭실대학교 웨스트민스터홀541호 중소기업대학원 교학팀", "82-02-820-0263"},
		apply: map[int]string{programM: "https://grad.ssu.ac.kr/"}},
	{name: "Kwangwoon University", choice: [5]int{539, 545, 571, 577, 603}, uni: 2531, noInterview: []int{programB},
		apply: map[int]string{programM: "https://www.studyinkorea.go.kr"}},
	{name: "Chungwoon University", choice: [5]int{541, 543, 573, 575, 605}, uni: 2495, noInterview: []int{programM},
		apply: map[int]string{programM: "https://applynow.kr/cwu_iec/main"}},
	{name: "Calvin University", choice: [5]int{1235, 1237, 1239, 1241, 1243}, uni: 2485},
	{name: "Seojeong University", choice: [5]int{1245, 1247, 1249, 1251, 1253}, uni: 2539},
	{name: "Chungcheong University", choice: [5]int{1255, 1257, 1259, 1261, 1263}, uni: 2493},
	{name: "Kunjang University", choice: [5]int{1275, 1277, 1279, 1281, 1283}, uni: 2529},
	{name: "Chungbuk Health & Science University", choice: [5]int{1285, 1287, 1289, 1291, 1293}, uni: 2489},
	{name: "Ajou Motor College", choice: [5]int{1295, 1297, 1299, 1301, 1303}, uni: 2479},
	{name: "KAIST", choice: [5]int{1305, 1307, 1309, 1311, 1313}, uni: 2517},
}

func init() { codePipelines = append(codePipelines, d2mnSchool1) }

var d2mnSchool1 = codePipeline{EntityTypeID: 1046, CategoryID: 25, Name: "1. СУРГУУЛЬ", Stages: []codeStage{
	// 1.0. ГЭРЭЭ БАЙГУУЛСАН ОЮУТНУУД: the school's admissions office and address, then on to 1.1.
	{Stage: "DT1046_25:NEW", Template: 379, Run: func(x *robot) error {
		for i := range d2mnSchools {
			s := &d2mnSchools[i]
			if s.post == nil || !s.chosen(x, 379) {
				continue
			}
			if err := x.Set("address "+s.name, map[string]any{f1046SchoolKorean: s.post.office,
				f1046SchoolAddress: s.post.address, f1046SchoolPhone: s.post.phone}); err != nil {
				return err
			}
		}
		return x.Move("to-documents", "DT1046_25:UC_DGBEVJ")
	}},
	// 1.2.1 ОНЛАЙН БҮРТГЭЛ МЭДЭЭЛЭЛ: the school's online application site for the programme, then the e-mail.
	{Stage: "DT1046_25:PREPARATION", Template: 381, Run: func(x *robot) error {
		for i := range d2mnSchools {
			s := &d2mnSchools[i]
			for _, p := range []int{programB, programM} {
				url, ok := s.apply[p]
				if !ok || !x.Is(f1046Program, p) || !s.chosen(x, 381) {
					continue
				}
				if err := x.Set(fmt.Sprintf("apply-link %d %s", p, s.name), map[string]any{f1046ApplyLink: url}); err != nil {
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
		for i := range d2mnSchools {
			s := &d2mnSchools[i]
			for _, p := range s.noInterview {
				if x.Is(f1046Program, p) && s.chosen(x, 383) {
					return x.Move("no-interview", "DT1046_25:UC_EP0QW9")
				}
			}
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
		for i := range d2mnSchools {
			s := &d2mnSchools[i]
			if s.uni == 0 || !s.chosen(x, 449) {
				continue
			}
			if err := x.Set("university "+s.name, map[string]any{f1046University: s.uni, f1046Major: majorText1046}); err != nil {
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
	// (user 1233) with it, the "sent by post" e-mail, then on to 1.4.
	{Stage: "DT1046_25:UC_D3WEKG", Template: 489, Run: func(x *robot) error {
		link, err := x.Document("mailing-address", "33", "Сургуулийн илгээх хаяг")
		if err != nil {
			return err
		}
		if link == "" {
			link = "-" // preview, or the document failed (its step in the log says why)
		}
		if err := x.TodoFor("post-todo", "user_1233", "[ШУУДАН] "+d2mnSchoolsPrinted+"  - {=Document:CONTACT_ID > printable}\n"+
			"📌 ШУУДАНГИЙН ТУХАЙ ТЭМДЭГЛЭЛ: {=Document:UF_CRM_11_1786349816}\n• Илгээж буй сургууль:  "+d2mnSchoolsPrinted+
			"\n• ТӨЛӨВ : {=Document:UF_CRM_11_1786949557}\n\nСургуулийн илгээх хаяг file: "+link,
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
