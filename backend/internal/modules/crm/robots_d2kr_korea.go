package crm

// D2 students via Seoul, "2. СОЛОНГОС" (SPA 1050 Үндсэн анги (kr), pipeline 27): the Seoul side of each
// application, from the documents to the school the student chose. Replaces Bitrix24 robot templates 419, 421, 423,
// 437, 439, 601, 623 and 671.

import (
	"fmt"
	"slices"
)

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

// Programmes (list 61) the robots tell apart here ("B" and "M" in their titles).
const (
	krBachelor = 717
	krMaster   = 719
)

// krSchool: a school, its element in each of the five choice lists, and its option in ҮНДСЭН АНГИЙН СОНГОСОН
// СУРГУУЛЬ.
type krSchool struct {
	key    string // for action names
	ids    [5][]int
	chosen int
}

// krSchools: every school the robots know, in the order the СОНГОСОН СУРГУУЛЬ robots check them (named as that list
// names them).
var krSchools = []krSchool{
	{"ajou-motor", [5][]int{{1295}, {1297}, {1299}, {1301}, {1303}}, 2341},      // Ajou Motor College
	{"ajou", [5][]int{{163}, {237}, {295}, {353}, {411}}, 2343},                 // Ajou University
	{"bufs", [5][]int{{181}, {255}, {313}, {371}, {429}}, 2345},                 // Busan University of Foreign studies
	{"calvin", [5][]int{{1235}, {1237}, {1239}, {1241}, {1243}}, 2347},          // Calvin University
	{"chung-ang", [5][]int{{153}, {227}, {285}, {343}, {401}}, 2349},            // Chung-Ang University
	{"chungbuk-health", [5][]int{{1285}, {1287}, {1289}, {1291}, {1293}}, 2351}, // Chungbuk Health & Science University
	{"chungbuk", [5][]int{{187}, {261}, {319}, {377}, {435}}, 2353},             // Chungbuk National University
	{"chungcheong", [5][]int{{1255}, {1257}, {1259}, {1261}, {1263}}, 2355},     // Chungcheong University
	{"chungwoon", [5][]int{{541}, {543}, {573}, {575}, {605}}, 2357},            // Chungwoon University
	{"dongguk", [5][]int{{167}, {241}, {299}, {357}, {415}}, 2359},              // Dongguk University
	{"ewha", [5][]int{{531}, {553}, {563}, {585}, {595}}, 2361},                 // Ewha Women's University
	{"gachon", [5][]int{{193}, {267}, {325}, {383}, {441}}, 2363},               // Gachon University
	{"hanseo", [5][]int{{199}, {273}, {331}, {389}, {447}}, 2365},               // Hanseo University
	{"hanyang-seoul", [5][]int{{147}, {221}, {279}, {337}, {395}}, 2367},        // Hanyang University (Seoul Campus)
	{"hanyang-erica", [5][]int{{149}, {269}, {327}, {385}, {443}}, 2369},        // Hanyang University (Erica Campus)
	{"hongik", [5][]int{{165}, {239}, {297}, {355}, {413}}, 2371},               // Hongik University
	{"induk", [5][]int{{211}, {519}, {521}, {523}, {525}}, 2373},                // Induk University
	{"inha", [5][]int{{161}, {235}, {293}, {351}, {409}}, 2375},                 // Inha University
	{"jangan", [5][]int{{209}, {1227}, {1229}, {1231}, {1233}}, 2377},           // Jangan University
	{"kaist", [5][]int{{1305}, {1307}, {1309}, {1311}, {1313}}, 2379},           // KAIST
	{"keimyung", [5][]int{{183}, {257}, {315}, {373}, {431}}, 2381},             // Keimyung University
	{"konkuk", [5][]int{{159}, {233}, {291}, {349}, {407}}, 2383},               // Konkuk University
	{"kookmin", [5][]int{{533}, {551}, {565}, {583}, {597}}, 2385},              // Kookmin University
	{"aerospace", [5][]int{{205}, {511}, {513}, {515}, {517}}, 2387},            // Korea Aerospace University
	{"korea", [5][]int{{151}, {225}, {283}, {341}, {399}}, 2389},                // Korea University
	{"kunjang", [5][]int{{1275}, {1277}, {1279}, {1281}, {1283}}, 2391},         // Kunjang University
	{"kwangwoon", [5][]int{{539}, {545}, {571}, {577}, {603}}, 2393},            // Kwangwoon University
	{"kyung-hee", [5][]int{{169}, {243}, {301}, {359}, {417}}, 2395},            // Kyung Hee University
	{"kyung-in", [5][]int{{215}, {}, {}, {1401}, {1425}}, 2397},                 // Kyung In Women's University
	{"sejong", [5][]int{{535}, {549}, {567}, {581}, {599}}, 2399},               // Sejong University
	{"seojeong", [5][]int{{1245}, {1247}, {1249}, {1251}, {1253}}, 2401},        // Seojeong University
	{"snu", [5][]int{{191}, {265}, {323}, {381}, {439}}, 2403},                  // Seoul National University
	{"seoultech", [5][]int{{195}, {495}, {497}, {499}, {501}}, 2405},            // Seoul National University of Science and Technology
	{"seoul-theological", [5][]int{{173}, {247}, {305}, {363}, {421}}, 2407},    // Seoul Theological University
	{"seoul-womens", [5][]int{{177}, {251}, {309}, {367}, {425}}, 2409},         // Seoul Women`s University
	{"shinansan", [5][]int{{207}, {1219}, {1221}, {1223}, {1225}}, 2411},        // Shinansan University
	{"shinhan", [5][]int{{201}, {275}, {333}, {391}, {449}}, 2413},              // Shinhan University
	{"silla", [5][]int{{185}, {259}, {317}, {375}, {433}}, 2415},                // Silla University
	{"sookmyung", [5][]int{{179}, {253}, {311}, {369}, {427}}, 2417},            // Sookmyung Women`s University
	{"soongsil", [5][]int{{537}, {547}, {569}, {579}, {601}}, 2419},             // Soongsil University
	{"skku-seoul", [5][]int{{155}, {229}, {287}, {345}, {403}}, 2421},           // Sungkyunkwan University (Seoul Campus)
	{"skku-suwon", [5][]int{{157}, {231}, {289}, {347}, {405}}, 2423},           // Sungkyunkwan University (Suwon Campus)
	{"sungshin", [5][]int{{203}, {223}, {281}, {339}, {397}}, 2425},             // Sungshin Women's University
	{"sunmoon", [5][]int{{175}, {249}, {307}, {365}, {423}}, 2427},              // Sunmoon University
	{"catholic", [5][]int{{197}, {271}, {329}, {387}, {445}}, 2429},             // The Catholic University of Korea
	{"uos", [5][]int{{171}, {245}, {303}, {361}, {419}}, 2431},                  // University of Seoul
	{"yeungnam", [5][]int{{189}, {263}, {321}, {379}, {437}}, 2433},             // Yeungnam University
	{"yewon", [5][]int{{213}, {503}, {505}, {507}, {509}}, 2435},                // Yewon Arts University
	{"yonsei", [5][]int{{527}, {557}, {559}, {589}, {591}}, 2437},               // Yonsei University
	{"skku", [5][]int{{529}, {555}, {561}, {587}, {593}}, 2887},                 // Sungkyunkwan University
	{"george-mason", [5][]int{{1323}, {1345}, {1369}, {1393}, {1417}}, 2889},    // George Mason University Korea
	{"ghent", [5][]int{{1325}, {1347}, {1371}, {1395}, {1419}}, 2891},           // Ghent University Global Campus
	{"daegu", [5][]int{{1327}, {1349}, {1373}, {1397}, {1421}}, 2893},           // Daegu University
	{"hufs", [5][]int{{1329}, {1351}, {1375}, {1399}, {1423}}, 2895},            // Hankuk University of Foreign Studies
	{"suwon", [5][]int{{1331}, {1355}, {1379}, {1403}, {1427}}, 2897},           // University of Suwon
	{"suwon-science", [5][]int{{1333}, {1357}, {1381}, {1405}, {1429}}, 2899},   // Suwon Science College
	{"hansung", [5][]int{{1335}, {1359}, {1383}, {1407}, {1431}}, 2901},         // Hansung University
	{"ansan", [5][]int{{1337}, {1361}, {1385}, {1409}, {1433}}, 2903},           // Ansan University
	{"kyonggi", [5][]int{{1339}, {1363}, {1387}, {1411}, {1435}}, 2905},         // Kyonggi University
	{"hosan", [5][]int{{1341}, {1365}, {1389}, {1413}, {1437}}, 2907},           // Hosan University
	{"seoyeong", [5][]int{{1343}, {1367}, {1391}, {1415}, {1439}}, 2909},        // Seoyeong University
	{"other", [5][]int{{217}, {1441}, {335}, {393}, {451}}, 2911},               // Бусад
}

// krChosenIDs: schools whose СОНГОСОН СУРГУУЛЬ robot checks other list elements than the rest of the robots.
var krChosenIDs = map[string][5][]int{
	// Kwangwoon also has a second element in each list.
	"kwangwoon": {{539, 1265}, {545, 1267}, {571, 1269}, {577, 1271}, {603, 1273}},
	// Bitrix24 checked 1315, not 495, in the 2nd choice, and also 1319 and 1321 in the 4th and 5th.
	"seoultech": {{195}, {1315}, {497}, {499, 1319}, {501, 1321}},
}

func krSchoolByKey(key string) krSchool {
	i := slices.IndexFunc(krSchools, func(s krSchool) bool { return s.key == key })
	if i < 0 {
		panic("crm: no SPA 1050 school " + key)
	}
	return krSchools[i]
}

// krChose: one of the five choices is the school.
func krChose(x *robot, ids [5][]int) bool {
	for i, code := range f1050Choices {
		if len(ids[i]) > 0 && x.Is(code, ids[i]...) {
			return true
		}
	}
	return false
}

// krLink: a school's online application site, for one programme.
type krLink struct {
	school string
	link   string
}

// krLinks: the application site per programme and school, in the robots' order (a later one wins).
var krLinks = map[int][]krLink{
	krBachelor: {
		{"snu", "https://admission.snu.ac.kr"},
		{"korea", "https://www.uwayapply.com/main.htm"},
		{"hanyang-erica", "https://www.jinhakapply.com/"},
		{"hanyang-seoul", "https://www.jinhakapply.com/"},
		{"kyung-hee", "https://www.uwayapply.com/main.htm"},
		{"chung-ang", "http://korean.cau.ac.kr/apply"},
		{"konkuk", "https://www.ek-apply.com/ku/"},
		{"dongguk", "http://www.jinhak.com"},
		{"inha", "https://internationalcenter.inha.ac.kr"},
		{"hongik", "http://www.jinhak.com"},
		{"seoultech", "http://www.jinhak.com"},
		{"uos", "https://studyinkorea.go.kr/ko/main.do;jsessionid=osktb8b_U3KD3Cs-S-q12fBGijCQQTPTrdo5b-4I.studyinkorea10"},
		{"catholic", "https://enter.jinhakapply.com/"},
		{"gachon", "https://enter.jinhakapply.com/"},
		{"seoul-womens", "https://enter.jinhakapply.com/"},
		{"sookmyung", "https://enter.jinhakapply.com/"},
		{"sungshin", "https://enter.jinhakapply.com/"},
		{"shinhan", "https://enter.jinhakapply.com/"},
		{"aerospace", "https://enter.jinhakapply.com/"},
		{"yeungnam", "https://www.uwayapply.com/"},
		{"sunmoon", "https://ilove.sunmoon.ac.kr/main.do"},
		{"silla", "https://enter.jinhakapply.com/"},
		{"induk", "https://idu.induk.ac.kr/ipsiJiwon.do"},
	},
	krMaster: {
		{"snu", "https://admission.snu.ac.kr/international/notice"},
		{"skku", "http://admission-global.skku.edu"},
		{"yonsei", "https://graduate.yonsei.ac.kr"},
		{"korea", "https://graduate2.korea.ac.kr/main/main.html"},
		{"hanyang-erica", "https://www.jinhakapply.com/"},
		{"hanyang-seoul", "https://www.jinhakapply.com/"},
		{"kyung-hee", "https://www.uwayapply.com/main.htm"},
		{"ewha", "http://isa.ewha.ac.kr/"},
		{"chung-ang", "http://korean.cau.ac.kr/apply"},
		{"konkuk", "https://www.ek-apply.com/ku/"},
		{"dongguk", "http://www.jinhak.com"},
		{"inha", "https://internationalcenter.inha.ac.kr"},
		{"kookmin", "https://www.uwayapply.com/main.htm"},
		{"sejong", "https://sos.sejong.ac.kr/eng/index.do"},
		{"hongik", "http://www.jinhak.com"},
		{"seoultech", "http://www.jinhak.com"},
		{"uos", "https://studyinkorea.go.kr/ko/main.do;jsessionid=osktb8b_U3KD3Cs-S-q12fBGijCQQTPTrdo5b-4I.studyinkorea10"},
		{"catholic", "https://uportal.catholic.ac.kr/stw/recu/gexa/20/gexaForeignerAply.do"}, // see catholicMastersChosen
		{"gachon", "https://enter.jinhakapply.com/"},
		{"seoul-womens", "https://enter.jinhakapply.com/"},
		{"sookmyung", "https://enter.jinhakapply.com/"},
		{"sungshin", "https://enter.jinhakapply.com/"},
		{"shinhan", "https://enter.jinhakapply.com/"},
		{"yewon", ""}, // Bitrix24 did set an empty link (clears one set before)
		{"aerospace", "https://enter.jinhakapply.com/"},
		{"yeungnam", "http://engraduate.yu.ac.kr/"},
		{"sunmoon", "https://www.uwayapply.com/main.htm"},
		{"soongsil", "https://grad.ssu.ac.kr/"},
		{"silla", "http://www.jinhak.com"},
		{"kwangwoon", "https://www.studyinkorea.go.kr"},
		{"hanseo", "https://graduate.hanseo.ac.kr"},
		{"chungwoon", "https://applynow.kr/cwu_iec/main"},
	},
}

// catholicMastersChosen: Bitrix24 checked the 2nd and 3rd choices together for the Catholic University's master's
// link (both had to be it), not each alone.
func catholicMastersChosen(x *robot) bool {
	c := krSchoolByKey("catholic").ids
	return x.Is(f1050Choices[0], c[0]...) || (x.Is(f1050Choices[1], c[1]...) && x.Is(f1050Choices[2], c[2]...)) ||
		x.Is(f1050Choices[3], c[3]...) || x.Is(f1050Choices[4], c[4]...)
}

// krNoInterview: schools with no interview; a student who chose one goes on to wait for the school's answer.
var krNoInterview = map[int][]string{
	krBachelor: {"snu", "yonsei", "korea", "skku", "hanyang-erica", "ewha", "chung-ang", "konkuk", "kookmin", "uos", "hongik",
		"gachon", "seoul-womens", "sookmyung", "sungshin", "shinhan", "yewon", "yeungnam", "silla", "kwangwoon", "hanseo",
		"jangan", "shinansan", "inha"},
	krMaster: {"snu", "yonsei", "korea", "hongik", "seoul-womens", "shinhan", "yewon", "chungwoon"},
}

var krPrograms = []struct {
	id   int
	name string
}{{krBachelor, "bachelor"}, {krMaster, "master"}}

func init() { codePipelines = append(codePipelines, d2krKorea) }

var d2krKorea = codePipeline{EntityTypeID: 1050, CategoryID: 27, Name: "2. СОЛОНГОС", Stages: []codeStage{
	// 2.1. МАТЕРИАЛ БҮРДҮҮЛЭЛТ: the documents e-mail.
	{Stage: "DT1050_27:NEW", Template: 419, Run: func(x *robot) error {
		return x.Email("documents-email", "1050-419-0")
	}},
	// 2.2.2. ONLINE БҮРТГЭЛ: the online application link of each school the student chose, for their programme.
	{Stage: "DT1050_27:PREPARATION", Template: 421, Run: func(x *robot) error {
		for _, p := range krPrograms {
			if !x.Is(f1050Program, p.id) {
				continue
			}
			for _, l := range krLinks[p.id] {
				chose := krChose(x, krSchoolByKey(l.school).ids)
				if p.id == krMaster && l.school == "catholic" {
					chose = catholicMastersChosen(x)
				}
				if !chose {
					continue
				}
				if err := x.Set(p.name+"-link-"+l.school, map[string]any{f1050Link: l.link}); err != nil {
					return err
				}
			}
		}
		return nil
	}},
	// 2.3.1 ЯРИЛЦЛАГАД ОРОХ: a choice with no interview → 2.4. СУРГУУЛИЙН ХАРИУ ХҮЛЭЭХ; otherwise the interview e-mail.
	{Stage: "DT1050_27:CLIENT", Template: 423, Run: func(x *robot) error {
		for _, p := range krPrograms {
			if !x.Is(f1050Program, p.id) {
				continue
			}
			for i, code := range f1050Choices {
				for _, key := range krNoInterview[p.id] {
					if x.Is(code, krSchoolByKey(key).ids[i]...) {
						if err := x.Move(fmt.Sprintf("%s-no-interview-%d", p.name, i+1), "DT1050_27:UC_658QFR"); err != nil {
							return err
						}
					}
				}
			}
		}
		return x.Email("interview-email", "1050-423-0")
	}},
	// СОНГОСОН СУРГУУЛЬ: the majors into one field, the chosen school, then the student into 3. СОНГОСОН СУРГУУЛЬ.
	{Stage: "DT1050_27:SUCCESS", Template: 437, Run: func(x *robot) error {
		if err := x.Set("majors", map[string]any{f1050Major: f1050Majors}); err != nil {
			return err
		}
		// Bitrix24 checked every school in turn, so with several of them among the choices the last one wins.
		for _, s := range krSchools {
			ids, ok := krChosenIDs[s.key]
			if !ok {
				ids = s.ids
			}
			if !krChose(x, ids) {
				continue
			}
			if err := x.Set("chosen-"+s.key, map[string]any{f1050Chosen: s.chosen}); err != nil {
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
