package crmsync_test

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
)

// robotScenario: a record that enters a stage, and everything the stage's robots do for it, as the step log
// (Settings → Automation) writes it. A want is the start of a step; none may be missing or left over. A robot
// changed on purpose changes its row; a new stage needs a row (TestEveryRobotStage fails until it has one).
type robotScenario struct {
	stage string
	name  string
	with  map[string]any
	want  []string
	// later: the steps that follow once the pauses are over, one list for each round of pauses.
	later [][]string
}

// Files on a record, and dates.
var (
	aFile = []any{[]any{"ticket.pdf", "JVBERi0xLjQgdGVzdA=="}}
	soon  = "2030-03-04T10:00:00+08:00"
)

var robotScenarios = []robotScenario{
	// d4 school
	{stage: "DT1042_19:NEW", name: "Sungshin: no interview, paper, rooms", with: map[string]any{"UF_CRM_9_1787655637": "611"},
		want: []string{"set title = Бат Тест", "set UF_CRM_9_1787829470836 = 1681", "set UF_CRM_9_1788073911 = 1719", "set UF_CRM_9_1789611954694 = 1965", "e-mail 1042-361-0", "move → DT1042_19:UC_RSS1BZ"}},
	{stage: "DT1042_19:NEW", name: "Hongik: interview, no dormitory", with: map[string]any{"UF_CRM_9_1787655637": "627"},
		want: []string{"set title = Бат Тест", "set UF_CRM_9_1787829470836 = 1679", "set UF_CRM_9_1788073911 = 1719", "set UF_CRM_9_1789611954694 = 1969", "e-mail 1042-361-0", "move → DT1042_19:UC_RSS1BZ"}},
	{stage: "DT1042_19:NEW", name: "Hanyang: the interview field is left alone", with: map[string]any{"UF_CRM_9_1787655637": "609"},
		want: []string{"set title = Бат Тест", "set UF_CRM_9_1788073911 = 1719", "set UF_CRM_9_1789611954694 = 1967", "e-mail 1042-361-0", "move → DT1042_19:UC_RSS1BZ"}},
	{stage: "DT1042_19:UC_RSS1BZ", name: "no school row: a to-do after a minute", with: map[string]any{"UF_CRM_9_1787655637": "631"},
		want:  []string{"set UF_CRM_9_1788697631068 = 1821", "read", "set UF_CRM_9_1789392201838 = , UF_CRM_9_1789392220019 = , UF_CRM_9_1789392244584 = , UF_CRM_9_1789396642927 = ", "e-mail 1042-593-0", "wait"},
		later: [][]string{{"to-do for [5]: test robots (631,  ): энэ элсэлтийн ээлжийн"}}},
	{stage: "DT1042_19:UC_RSS1BZ", name: "Korea University, December 2026", with: map[string]any{"UF_CRM_9_1787655637": "613", "UF_CRM_9_1787546688": "669", "UF_CRM_9_1788071172": "453"},
		want: []string{"set UF_CRM_9_1788697631068 = 1821", "set UF_CRM_9_1789392827330 = KOREA-D4-2026-12-R1", "read", "set UF_CRM_9_1789392201838 = , UF_CRM_9_1789392220019 = , UF_CRM_9_1789392244584 = , UF_CRM_9_1789396642927 = ", "e-mail 1042-593-0", "wait"}},
	{stage: "DT1042_19:UC_RSS1BZ", name: "Inha, round 1", with: map[string]any{"UF_CRM_9_1787655637": "623", "UF_CRM_9_1787546688": "669", "UF_CRM_9_1788071172": "453", "UF_CRM_9_1788697631068": "1821"},
		want: []string{"set UF_CRM_9_1789392827330 = INHA-D4-2026-12-R1", "read", "set UF_CRM_9_1789392201838 = , UF_CRM_9_1789392220019 = , UF_CRM_9_1789392244584 = , UF_CRM_9_1789396642927 = ", "e-mail 1042-593-0", "wait"}},
	{stage: "DT1042_19:UC_RSS1BZ", name: "Inha, round 2", with: map[string]any{"UF_CRM_9_1787655637": "623", "UF_CRM_9_1787546688": "669", "UF_CRM_9_1788071172": "453", "UF_CRM_9_1788697631068": "1823"},
		want: []string{"set UF_CRM_9_1789392827330 = INHA-D4-2026-12-R2", "read", "set UF_CRM_9_1789392201838 = , UF_CRM_9_1789392220019 = , UF_CRM_9_1789392244584 = , UF_CRM_9_1789396642927 = ", "e-mail 1042-593-0", "wait"}},
	{stage: "DT1042_19:PREPARATION", name: "Korea University: a link, not registered yet", with: map[string]any{"UF_CRM_9_1787655637": "613", "UF_CRM_9_1790853128642": "2125"},
		want: []string{"set UF_CRM_9_1787546948 = https://klc.korea.ac.kr/klckor/course/regular_intro.do", "e-mail 1042-363-0"}},
	{stage: "DT1042_19:PREPARATION", name: "Inha has no online registration", with: map[string]any{"UF_CRM_9_1787655637": "623", "UF_CRM_9_1790853128642": "2125"},
		want: []string{"set UF_CRM_9_1790853128642 = 2123", "move → DT1042_19:CLIENT"}},
	{stage: "DT1042_19:PREPARATION", name: "Catholic has no online registration", with: map[string]any{"UF_CRM_9_1787655637": "659"},
		want: []string{"set UF_CRM_9_1790853128642 = 2123", "move → DT1042_19:CLIENT"}},
	{stage: "DT1042_19:CLIENT", name: "Konkuk interviews", with: map[string]any{"UF_CRM_9_1787655637": "621"},
		want: []string{"e-mail 1042-365-0"}},
	{stage: "DT1042_19:CLIENT", name: "SKKU doesn't interview", with: map[string]any{"UF_CRM_9_1787655637": "617"},
		want: []string{"move → DT1042_19:UC_T9JOE9"}},
	{stage: "DT1042_19:UC_T9JOE9", name: "interviewed", with: map[string]any{"UF_CRM_9_1790853995437": "2127"},
		want: []string{"e-mail 1042-493-0"}},
	{stage: "DT1042_19:UC_T9JOE9", name: "missed the interview", with: map[string]any{"UF_CRM_9_1790853995437": "2129"},
		want: []string{"move → DT1042_19:UC_NNSZ2P"}},
	{stage: "DT1042_19:UC_4C7R12", name: "pays on paper", with: map[string]any{"UF_CRM_9_1788073911": "1719"},
		want: []string{"e-mail 1042-591-0", "e-mail 1042-591-3", "set UF_CRM_9_PROPERTY_MAIL_SENT = Y"}},
	{stage: "DT1042_19:UC_4C7R12", name: "pays by Flywire, visa by invitation", with: map[string]any{"UF_CRM_9_1788073911": "1725", "UF_CRM_9_1789662424167": "1989"},
		want: []string{"e-mail 1042-591-1"}},
	{stage: "DT1042_19:UC_4C7R12", name: "no payment type, property e-mail sent before", with: map[string]any{"UF_CRM_9_PROPERTY_MAIL_SENT": "Y"},
		want: []string{"e-mail 1042-591-2", "to-do for [5]: Сургалтын төлбөрийн төрөл хоосон байна"}},
	{stage: "DT1042_19:UC_SA20MK", name: "paper", with: map[string]any{"UF_CRM_9_1788073911": "1719"},
		want: []string{"e-mail 1042-371-0"}},
	{stage: "DT1042_19:UC_SA20MK", name: "Flywire or a one-time account", with: map[string]any{"UF_CRM_9_1788073911": "1721"},
		want: []string{"e-mail 1042-371-1"}},
	{stage: "DT1042_19:UC_SA20MK", name: "a one-time account by e-mail", with: map[string]any{"UF_CRM_9_1788073911": "1723"},
		want: []string{"e-mail 1042-371-2"}},
	{stage: "DT1042_19:UC_SA20MK", name: "Flywire", with: map[string]any{"UF_CRM_9_1788073911": "1725"},
		want: []string{"e-mail 1042-371-3"}},
	{stage: "DT1042_19:UC_SA20MK", name: "no payment type",
		want: []string{"e-mail 1042-371-4"}},
	{stage: "DT1042_19:UC_IVPHZN", name: "the contracts to print",
		want: []string{"document property-pledge", "document training-contract"}},
	{stage: "DT1042_19:UC_JJ0W19", name: "visa by invitation", with: map[string]any{"UF_CRM_9_1789662424167": "1989"},
		want: []string{"move → DT1042_19:UC_0CK6X6"}},
	{stage: "DT1042_19:UC_JJ0W19", name: "another visa", with: map[string]any{"UF_CRM_9_1789662424167": "1985"},
		want: []string{"e-mail 1042-645-0"}},
	{stage: "DT1042_19:UC_0CK6X6", name: "no dormitory", with: map[string]any{"UF_CRM_9_1787546916": "1673"},
		want: []string{"move → DT1042_19:UC_0NQF10"}},
	{stage: "DT1042_19:UC_0CK6X6", name: "a dormitory", with: map[string]any{"UF_CRM_9_1787546916": "1671"},
		want: []string{"e-mail 1042-367-0"}},
	{stage: "DT1042_19:UC_0CK6X6", name: "not answered"},
	{stage: "DT1042_19:UC_0NQF10", name: "a level test", with: map[string]any{"UF_CRM_9_1787845538613": "1699"},
		want: []string{"to-do for [5]: test robots () түвшин тогтоох шалгалт өгөх шатан"}},
	{stage: "DT1042_19:UC_0NQF10", name: "no test, a dormitory", with: map[string]any{"UF_CRM_9_1787546916": "1671"},
		want: []string{"move → DT1042_19:UC_C8L9ZE"}},
	{stage: "DT1042_19:UC_0NQF10", name: "no test, no dormitory", with: map[string]any{"UF_CRM_9_1787546916": "1673"},
		want: []string{"move → DT1042_19:SUCCESS"}},
	{stage: "DT1042_19:UC_C8L9ZE", name: "no dormitory", with: map[string]any{"UF_CRM_9_1787546916": "1673"},
		want: []string{"move → DT1042_19:SUCCESS"}},
	{stage: "DT1042_19:UC_C8L9ZE", name: "a dormitory", with: map[string]any{"UF_CRM_9_1787546916": "1671"},
		want: []string{"to-do for [5]: test robots () дотуур байрны төлбөрийн шатанд ор"}},
	{stage: "DT1042_19:SUCCESS", name: "the dormitory is paid", with: map[string]any{"UF_CRM_9_DORM_RECEIPT": aFile[0]},
		want: []string{"e-mail 1042-375-0", "copy \"test robots\" → pipeline 21, DT1042_21:NEW"}},
	{stage: "DT1042_19:SUCCESS", name: "no receipt",
		want: []string{"copy \"test robots\" → pipeline 21, DT1042_21:NEW"}},
	{stage: "DT1042_19:UC_NNSZ2P", name: "not admitted",
		want: []string{"e-mail 1042-497-0", "to-do for [5]: test robots сургуульдаа тэнцээгүй (). Оюутантай"}},
	{stage: "DT1042_19:UC_ZEAZOL", name: "back to 1.4", with: map[string]any{"previousStageId": "DT1042_19:UC_T9JOE9"},
		want: []string{"read", "set UF_CRM_9_1789392201838 = , UF_CRM_9_1789392220019 = , UF_CRM_9_1789392244584 = , UF_CRM_9_1789396642927 = ", "move → DT1042_19:UC_T9JOE9"}},
	// d4 visa
	{stage: "DT1042_21:NEW", name: "by invitation", with: map[string]any{"UF_CRM_9_1789662424167": "1989"},
		want: []string{"e-mail 1042-477-0", "set UF_CRM_9_PROPERTY_MAIL_SENT = Y", "e-mail 1042-477-3"}},
	{stage: "DT1042_21:NEW", name: "by invitation, property e-mail sent before", with: map[string]any{"UF_CRM_9_1789662424167": "1989", "UF_CRM_9_PROPERTY_MAIL_SENT": "Y"},
		want: []string{"e-mail 1042-477-3"}},
	{stage: "DT1042_21:NEW", name: "top school's invitation", with: map[string]any{"UF_CRM_9_1789662424167": "1987"},
		want: []string{"e-mail 1042-477-1"}},
	{stage: "DT1042_21:NEW", name: "electronic code", with: map[string]any{"UF_CRM_9_1789662424167": "1985"},
		want: []string{"e-mail 1042-477-2"}},
	{stage: "DT1042_21:NEW", name: "no visa class: a to-do",
		want: []string{"to-do for [5]: test robots (): визний ангилал тодорхойгүй"}},
	{stage: "DT1042_21:UC_41LF8J", name: "the property contract is made", with: map[string]any{"UF_CRM_9_1788077676": "1733"},
		want: []string{"move → DT1042_21:PREPARATION"}},
	{stage: "DT1042_21:UC_41LF8J", name: "not yet"},
	{stage: "DT1042_21:CLIENT", name: "the contracts to print",
		want: []string{"document property-pledge", "document training-contract"}},
	{stage: "DT1042_21:UC_DKSYXZ", name: "filed",
		want: []string{"set UF_CRM_9_1790884563395 = 20", "e-mail 1042-483-0"}},
	{stage: "DT1042_21:UC_PPYECO", name: "ticket",
		want: []string{"e-mail 1042-511-0", "set UF_CRM_9_TICKET_MAIL_SENT = Y"}},
	{stage: "DT1042_21:UC_PPYECO", name: "ticket e-mail sent before", with: map[string]any{"UF_CRM_9_TICKET_MAIL_SENT": "Y"}},
	{stage: "DT1042_21:SUCCESS", name: "the visa is out",
		want: []string{"set UF_CRM_9_1790885173167 = 20", "e-mail 1042-485-0", "e-mail 1042-485-1", "set UF_CRM_9_TICKET_MAIL_SENT = Y", "copy \"test robots\" → pipeline 41, DT1042_41:PREPARATION"}},
	{stage: "DT1042_21:FAIL", name: "refused",
		want: []string{"e-mail 1042-487-0"}},
	// d4 going
	{stage: "DT1042_41:PREPARATION", name: "flight and ticket are in", with: map[string]any{"UF_CRM_9_1788082672": soon, "UF_CRM_9_1788082864": aFile},
		want:  []string{"e-mail 1042-531-0", "wait"},
		later: [][]string{{"move → DT1042_41:UC_605N4R"}}},
	{stage: "DT1042_41:PREPARATION", name: "no flight time", with: map[string]any{"UF_CRM_9_1788082864": aFile},
		want: []string{"to-do for [5]: Нислэгийн мэдээлэл дутуу байна: test robots. \"Ни", "no time (dateadd: not a date: <nil>): went on"}},
	{stage: "DT1042_41:UC_605N4R", name: "picked up, no SIM card", with: map[string]any{"UF_CRM_9_1788082672": soon, "UF_CRM_9_1788082718": "1737"},
		want:  []string{"e-mail 1042-649-0", "wait"},
		later: [][]string{{"to-do for [5]: Ирсэн эсэхийг шалгана уу: test robots өчигдөр (", "set UF_CRM_9_ARRIVAL_NOTIFIED = Y"}}},
	{stage: "DT1042_41:UC_605N4R", name: "a SIM card", with: map[string]any{"UF_CRM_9_1788082672": soon, "UF_CRM_9_1790891565250": "2151"},
		want: []string{"e-mail 1042-649-1", "move → DT1042_41:CLIENT"}},
	{stage: "DT1042_41:CLIENT", name: "SIM card", with: map[string]any{"UF_CRM_9_1788082672": soon},
		want:  []string{"copy \"test robots\" → pipeline 47, DT1042_47:NEW", "wait"},
		later: [][]string{{"to-do for [5]: Ирсэн эсэхийг шалгана уу: test robots өчигдөр (", "set UF_CRM_9_ARRIVAL_NOTIFIED = Y"}}},
	{stage: "DT1042_41:NEW", name: "picked up", with: map[string]any{"UF_CRM_9_1788082672": soon},
		want:  []string{"wait"},
		later: [][]string{{"to-do for [5]: Ирсэн эсэхийг шалгана уу: test robots өчигдөр (", "set UF_CRM_9_ARRIVAL_NOTIFIED = Y"}}},
	{stage: "DT1042_41:NEW", name: "asked about before", with: map[string]any{"UF_CRM_9_1788082672": soon, "UF_CRM_9_ARRIVAL_NOTIFIED": "Y"},
		want: []string{"wait"}},
	{stage: "DT1042_41:NEW", name: "no flight time",
		want: []string{"no time (dateadd: not a date: <nil>): went on"}},
	{stage: "DT1042_41:SUCCESS", name: "in Korea",
		want: []string{"copy \"test robots\" → pipeline 43, DT1042_43:NEW"}},
	// d4 korea, phone
	{stage: "DT1042_43:NEW", name: "a property contract", with: map[string]any{"UF_CRM_9_1788077676": "1733"},
		want: []string{"set UF_CRM_9_1790892501690 = 2185", "set UF_CRM_9_1790892467346 = 2177"}},
	{stage: "DT1042_43:NEW", name: "none",
		want: []string{"set UF_CRM_9_1790892467346 = 2177"}},
	{stage: "DT1042_43:UC_95DQXS", name: "needs attention",
		want: []string{"to-do for [5]: Анхаарах шаардлагатай оюутан: test robots. Оюута"}},
	{stage: "DT1042_43:UC_B2PLD6", name: "a degree deal", with: map[string]any{"UF_CRM_9_1787655637": "611", "UF_CRM_9_1790892350930": "2163"},
		want: []string{"new 2 item \"Бат Тест - Эдүлайн оюутан\""}},
	{stage: "DT1042_47:NEW", name: "new number",
		want: []string{"to-do for [5]: Солонгос дугаар: test robots. Оюутан Солонгос д"}},
	{stage: "DT1042_47:SUCCESS", name: "the number is in", with: map[string]any{"UF_CRM_9_KR_NUMBER": "010-1234-5678"},
		want: []string{"e-mail 1042-705-0"}},
	{stage: "DT1042_47:SUCCESS", name: "no number"},
	// d2 mn school
	{stage: "DT1046_25:NEW", name: "Ajou, the 2nd choice", with: map[string]any{"UF_CRM_11_1785641792": "237"},
		want: []string{"set UF_CRM_11_1786946324 = 아주대학교 유학생입학팀, UF_CRM_11_1786946344 = 16499 경기도 수원시 영통구 월드컵로 206 율곡관 153, UF_CRM_11_1786946357 = 82-31-219-2925", "move → DT1046_25:UC_DGBEVJ"}},
	{stage: "DT1046_25:NEW", name: "Hongik takes no post", with: map[string]any{"UF_CRM_11_1785406270": "165"},
		want: []string{"move → DT1046_25:UC_DGBEVJ"}},
	{stage: "DT1046_25:NEW", name: "Sunmoon as the 4th choice gets its own address", with: map[string]any{"UF_CRM_11_1785641852": "365"},
		want: []string{"set UF_CRM_11_1786946324 = 선문대학교 글로벌입학팀, UF_CRM_11_1786946344 = (31460) 충남 아산시 탕정면 선문로 221번길 70본관 117호, UF_CRM_11_1786946357 = 82-041-530-2090", "move → DT1046_25:UC_DGBEVJ"}},
	{stage: "DT1046_25:NEW", name: "Keimyung: its address isn't known", with: map[string]any{"UF_CRM_11_1785406270": "183"},
		want: []string{"set UF_CRM_11_1786946324 = 계명대학교 국제협력팀, UF_CRM_11_1786946357 = 82-053-580-6557", "move → DT1046_25:UC_DGBEVJ"}},
	{stage: "DT1046_25:UC_DGBEVJ", name: "documents",
		want: []string{"e-mail 1046-665-0"}},
	{stage: "DT1046_25:PREPARATION", name: "SNU master's", with: map[string]any{"UF_CRM_11_1785406270": "191", "UF_CRM_11_1788612375": "719"},
		want: []string{"set UF_CRM_11_1785667460 = https://admission.snu.ac.kr/international/notice", "e-mail 1046-381-0"}},
	{stage: "DT1046_25:PREPARATION", name: "SNU doctorate: no link", with: map[string]any{"UF_CRM_11_1785406270": "191", "UF_CRM_11_1788612375": "721"},
		want: []string{"e-mail 1046-381-0"}},
	{stage: "DT1046_25:UC_67QD00", name: "registration",
		want: []string{"e-mail 1046-589-0"}},
	{stage: "DT1046_25:UC_D3WEKG", name: "posted", with: map[string]any{"UF_CRM_11_1785406270": "163"},
		want: []string{"set UF_CRM_11_1786946324 = 아주대학교 유학생입학팀, UF_CRM_11_1786946344 = 16499 경기도 수원시 영통구 월드컵로 206 율곡관 153, UF_CRM_11_1786946357 = 82-31-219-2925", "document mailing-address", "to-do for [1233]: [ШУУДАН] 163  - Бат Тест", "e-mail 1046-489-0", "move → DT1046_25:CLIENT"}},
	{stage: "DT1046_25:CLIENT", name: "Hanyang ERICA bachelor's: no interview", with: map[string]any{"UF_CRM_11_1785406270": "149", "UF_CRM_11_1788612375": "717"},
		want: []string{"set UF_CRM_11_SCHOOL_NAME = 149", "move → DT1046_25:UC_EP0QW9"}},
	{stage: "DT1046_25:CLIENT", name: "Hanyang ERICA master's: an interview", with: map[string]any{"UF_CRM_11_1785406270": "149", "UF_CRM_11_1788612375": "719"},
		want: []string{"set UF_CRM_11_SCHOOL_NAME = 149", "e-mail 1046-383-0"}},
	{stage: "DT1046_25:UC_EP0QW9", name: "waiting for the answer", with: map[string]any{"UF_CRM_11_1785406270": "163"},
		want: []string{"set UF_CRM_11_SCHOOL_NAME = 163", "e-mail 1046-447-0"}},
	{stage: "DT1046_25:UC_1NFBPZ", name: "admitted, not chosen yet", with: map[string]any{"UF_CRM_11_1785406270": "163", "UF_CRM_11_1788692381632": "1813"},
		want: []string{"set UF_CRM_11_SCHOOL_NAME = 163", "e-mail 1046-675-0", "to-do for [5]: Тэнцсэн: зуучлалын төлбөрийн төрлийг сонгох"}},
	{stage: "DT1046_25:UC_1NFBPZ", name: "Soongsil master's, chosen", with: map[string]any{"UF_CRM_11_1785406270": "537", "UF_CRM_11_1788612375": "719", "UF_CRM_11_1788692381632": "1813", "UF_CRM_11_1785668237": "1551"},
		want: []string{"set UF_CRM_11_SCHOOL_NAME = 537", "e-mail 1046-675-0", "to-do for [5]: Тэнцсэн: зуучлалын төлбөрийн төрлийг сонгох", "e-mail 1046-675-1", "move → DT1046_25:UC_N5RWDO"}},
	{stage: "DT1046_25:UC_N5RWDO", name: "Seoul Tech in the 2nd choice, with its major", with: map[string]any{"UF_CRM_11_1785641792": "1315", "UF_CRM_11_1789723093": "Law"},
		want: []string{"set UF_CRM_11_SCHOOL_NAME = 1315", "set UF_CRM_11_1792009717768 = Law, UF_CRM_11_1792010235851 = 2543", "e-mail 1046-449-0"}},
	{stage: "DT1046_25:UC_BKCXGD", name: "Soongsil master's: property", with: map[string]any{"UF_CRM_11_1792010235851": "2557", "UF_CRM_11_1788612375": "719"}},
	{stage: "DT1046_25:UC_BKCXGD", name: "Soongsil bachelor's", with: map[string]any{"UF_CRM_11_1792010235851": "2557", "UF_CRM_11_1788612375": "717"},
		want: []string{"move → DT1046_25:UC_3V444Z"}},
	{stage: "DT1046_25:UC_BKCXGD", name: "another school", with: map[string]any{"UF_CRM_11_1792010235851": "2481", "UF_CRM_11_1788612375": "719"},
		want: []string{"move → DT1046_25:UC_3V444Z"}},
	{stage: "DT1046_25:UC_3V444Z", name: "no dormitory", with: map[string]any{"UF_CRM_11_1792008066919": "2473"},
		want: []string{"move → DT1046_25:SUCCESS"}},
	{stage: "DT1046_25:UC_3V444Z", name: "a dormitory", with: map[string]any{"UF_CRM_11_1792008066919": "2471"}},
	{stage: "DT1046_25:SUCCESS", name: "the chosen school", with: map[string]any{"UF_CRM_11_1792010235851": "2481"},
		want: []string{"copy \"test robots - Ajou University\" → pipeline 31, DT1046_31:NEW"}},
	{stage: "DT1046_25:FAIL", name: "not admitted", with: map[string]any{"UF_CRM_11_1785406270": "163"},
		want: []string{"set UF_CRM_11_SCHOOL_NAME = 163", "e-mail 1046-387-0"}},
	// d2 mn visa, phone
	{stage: "DT1046_31:NEW", name: "an accredited school", with: map[string]any{"UF_CRM_11_1792010235851": "2481"},
		want: []string{"read", "set UF_CRM_11_1792015721520 = 2591", "e-mail 1046-465-0"}},
	{stage: "DT1046_31:NEW", name: "Gachon master's: e-visa", with: map[string]any{"UF_CRM_11_1792010235851": "2501", "UF_CRM_11_1788612375": "719"},
		want: []string{"read", "set UF_CRM_11_1792015721520 = 2595", "e-mail 1046-465-1"}},
	{stage: "DT1046_31:NEW", name: "Gachon bachelor's: paper", with: map[string]any{"UF_CRM_11_1792010235851": "2501", "UF_CRM_11_1788612375": "717"},
		want: []string{"read", "set UF_CRM_11_1792015721520 = 2593", "e-mail 1046-465-2"}},
	{stage: "DT1046_31:NEW", name: "the class staff set stays", with: map[string]any{"UF_CRM_11_1792010235851": "2481", "UF_CRM_11_1792015721520": "2593"},
		want: []string{"read", "e-mail 1046-465-2"}},
	{stage: "DT1046_31:UC_N7DNTQ", name: "filed",
		want: []string{"e-mail 1046-469-0"}},
	{stage: "DT1046_31:PREPARATION", name: "the fee isn't paid",
		want: []string{"to-do for [5]: Виз гарсан, зуучлалын төлбөр төлөгдөөгүй байна"}},
	{stage: "DT1046_31:PREPARATION", name: "the fee is paid", with: map[string]any{"UF_CRM_11_1792015603677": "2026-12-01"}},
	{stage: "DT1046_31:UC_1U747V", name: "we book the ticket", with: map[string]any{"UF_CRM_11_1792016967010": "2601"},
		want: []string{"e-mail 1046-471-0"}},
	{stage: "DT1046_31:UC_1U747V", name: "the visa is out, the fee paid, no ticket", with: map[string]any{"UF_CRM_11_1792016967010": "2603", "UF_CRM_11_1792017834774": "2605", "UF_CRM_11_1792015603677": "2026-12-01"},
		want: []string{"move → DT1046_31:SUCCESS"}},
	{stage: "DT1046_31:UC_1U747V", name: "no ticket, the fee isn't paid", with: map[string]any{"UF_CRM_11_1792016967010": "2603", "UF_CRM_11_1792017834774": "2605"}},
	{stage: "DT1046_31:SUCCESS", name: "a doctorate", with: map[string]any{"UF_CRM_11_1792010235851": "2481", "UF_CRM_11_1788612375": "721"},
		want: []string{"set UF_CRM_11_1792214877851 = 20", "e-mail 1046-473-0", "new 1068 item \"Ajou University -   - Бат Тест\""}},
	{stage: "DT1046_31:SUCCESS", name: "no programme: no alumni item",
		want: []string{"set UF_CRM_11_1792214877851 = 20", "e-mail 1046-473-0"}},
	{stage: "DT1046_31:FAIL", name: "refused",
		want: []string{"e-mail 1046-475-0"}},
	{stage: "DT1046_37:NEW", name: "new number",
		want: []string{"to-do for [5]: Солонгос дугаар:"}},
	// d2 kr
	{stage: "DT1050_33:NEW", name: "documents",
		want: []string{"responsible → 53"}},
	{stage: "DT1050_33:SUCCESS", name: "two schools, no item in Korea", with: map[string]any{"UF_CRM_13_1786430297": "191", "UF_CRM_13_1786430324": "237"},
		want: []string{"to-do for [1233]: test robots - Материал хүлээн авах", "skipped: no item matches", "skipped: no item matches"}},
	{stage: "DT1050_27:NEW", name: "documents",
		want: []string{"e-mail 1050-419-0"}},
	{stage: "DT1050_27:UC_LCDFHV", name: "online registration",
		want: []string{"e-mail 1050-601-0"}},
	{stage: "DT1050_27:PREPARATION", name: "Yonsei master's", with: map[string]any{"UF_CRM_13_1786430297": "527", "UF_CRM_13_1788612651": "719"},
		want: []string{"set UF_CRM_13_1786430429 = https://graduate.yonsei.ac.kr"}},
	{stage: "DT1050_27:PREPARATION", name: "Yonsei bachelor's: no link", with: map[string]any{"UF_CRM_13_1786430297": "527", "UF_CRM_13_1788612651": "717"}},
	{stage: "DT1050_27:CLIENT", name: "Hongik master's in the 3rd choice: no interview", with: map[string]any{"UF_CRM_13_1786430340": "297", "UF_CRM_13_1788612651": "719"},
		want: []string{"move → DT1050_27:UC_658QFR"}},
	{stage: "DT1050_27:CLIENT", name: "Ajou: an interview", with: map[string]any{"UF_CRM_13_1786430297": "163", "UF_CRM_13_1788612651": "717"},
		want: []string{"e-mail 1050-423-0"}},
	{stage: "DT1050_27:UC_658QFR", name: "waiting for the answer",
		want: []string{"e-mail 1050-671-0"}},
	{stage: "DT1050_27:UC_ME3XE2", name: "admitted",
		want: []string{"e-mail 1050-623-0"}},
	{stage: "DT1050_27:FAIL", name: "not admitted",
		want: []string{"e-mail 1050-439-0"}},
	{stage: "DT1050_27:SUCCESS", name: "two choices: the first one", with: map[string]any{"UF_CRM_13_1786430297": "163", "UF_CRM_13_1786430324": "265"},
		want: []string{"set UF_CRM_13_1791997173450 = ", "set UF_CRM_13_1791997308 = 2343", "copy \"test robots - 2343\" → pipeline 35, DT1050_35:NEW"}},
	{stage: "DT1050_35:NEW", name: "tuition",
		want: []string{"e-mail 1050-613-0"}},
	{stage: "DT1050_35:CLIENT", name: "visa class",
		want: []string{"e-mail 1050-617-0"}},
	{stage: "DT1050_35:SUCCESS", name: "a college student", with: map[string]any{"UF_CRM_13_1788612651": "723", "UF_CRM_13_1791997308": "2437"},
		want: []string{"new 1068 item \"Yonsei University -   - "}},
	// classes, refunds
	{stage: "DT1062_59:NEW", name: "a student signed up", with: map[string]any{"UF_CRM_17_1791222955": "1"},
		want: []string{"move → DT1062_59:UC_EX0C6B"}},
	{stage: "DT1062_59:NEW", name: "nobody yet", with: map[string]any{"UF_CRM_17_1791222955": "0"}},
	{stage: "DT1062_59:UC_EX0C6B", name: "seats", with: map[string]any{"UF_CRM_17_1791222923": "12", "UF_CRM_17_1791222955": "5"},
		want: []string{"set UF_CRM_17_1791222978 = 7", "set UF_CRM_17_1791223027 = 2259, UF_CRM_17_1791223185 = 2269"}},
	{stage: "DT1062_59:PREPARATION", name: "full",
		want: []string{"set UF_CRM_17_1791223027 = 2263, UF_CRM_17_1791223185 = 2271"}},
	{stage: "DT1080_71:CLIENT", name: "Seoul's fee", with: map[string]any{"UF_CRM_23_REFUND_TYPE": "2913"},
		want: []string{"to-do for [47]: Буцаалт батлах (Сөүлийн үйлчилгээний хураамж)"}},
	{stage: "DT1080_71:CLIENT", name: "another", with: map[string]any{"UF_CRM_23_REFUND_TYPE": "2915"},
		want: []string{"to-do for [1]: Буцаалт батлах (Монгол)"}},
	{stage: "DT1080_71:UC_ACCOUNT", name: "Seoul's fee", with: map[string]any{"UF_CRM_23_REFUND_TYPE": "2913"}},
	{stage: "DT1080_71:UC_ACCOUNT", name: "another", with: map[string]any{"UF_CRM_23_REFUND_TYPE": "2915"},
		want: []string{"to-do for [13]: Буцаалт шилжүүлэх", "to-do for [15]: Буцаалт шилжүүлэх"}},
	// deals
	{stage: "NEW", name: "a deal",
		want:  []string{"to-do for [5]: New deal created:", "wait", "wait"},
		later: [][]string{{"to-do for [5]: Congratulations! You're now working on the deal", "to-do for [5]: Attention! The deal"}}},
	{stage: "NEW", name: "a call", with: map[string]any{"sourceId": "CALL"},
		want: []string{"move → pipeline 1, C1:NEW"}},
	{stage: "LOSE", name: "lost",
		want: []string{"to-do for [5]: The deal"}},
	{stage: "PREPARATION", name: "papers",
		want:  []string{"to-do for [5]: Congratulations! You're working hard on the deal", "wait", "wait"},
		later: [][]string{{"to-do for [5]: Remember that you have to move the deal forward", "to-do for [5]: Attention! The deal"}}},
	{stage: "PREPAYMENT_INVOICE", name: "invoice",
		want:  []string{"to-do for [5]: Congratulations! You're working hard on the deal", "wait"},
		later: [][]string{{"to-do for [5]: Call: Remind about invoice", "wait"}, {"to-do for [5]: Attention! The deal"}}},
	{stage: "EXECUTING", name: "in progress",
		want:  []string{"to-do for [5]: Congratulations! You're working hard on the deal", "wait"},
		later: [][]string{{"to-do for [5]: Attention! The deal"}}},
	{stage: "FINAL_INVOICE", name: "final invoice",
		want:  []string{"to-do for [5]: Congratulations! You're working hard on the deal", "wait"},
		later: [][]string{{"to-do for [5]: Call: Remind about invoice", "wait"}, {"to-do for [5]: Congratulations! You're working hard on the deal"}}},
	{stage: "C3:NEW", name: "no class with that code", with: map[string]any{"UF_CRM_1791257294968": "NO-SUCH-CLASS"},
		want: []string{"read", "set UF_CRM_1791265134 = , UF_CRM_1791265158 = , UF_CRM_1791265189 = , UF_CRM_1791265217 = , UF_CRM_1791265239 = , UF_CRM_1791265298 = ", "set UF_CRM_1782108767 = "}},
	{stage: "C5:UC_8O3XVR", name: "a consultant", with: map[string]any{"UF_CRM_1785660288": "7"},
		want: []string{"responsible → 7", "e-mail deal-495-0"}},
	{stage: "C5:UC_8O3XVR", name: "no consultant",
		want: []string{"skipped: no responsible person, nobody is set on the record", "e-mail deal-495-0"}},
	{stage: "C5:UC_ACIQ3T", name: "two weeks later",
		want:  []string{"wait"},
		later: [][]string{{"to-do for [5]: Бүртгэх боломжтой оюутантай холбогдох"}}},
	{stage: "C5:LOSE", name: "with a date", with: map[string]any{"UF_CRM_RECONTACT_DATE": "2030-06-03"},
		want:  []string{"wait"},
		later: [][]string{{"to-do for [5]: Эргэн холбогдох өдөр боллоо: test robots. Шалтга"}}},
	{stage: "C5:LOSE", name: "no date",
		want: []string{"to-do for [5]: ДАРАА БҮРТГЭХ шатанд орсон ч эргэн холбогдох огн", "no time (settime: not a date: <nil>): went on"}},
	{stage: "C5:UC_EZBU1X", name: "to a degree",
		want: []string{"observers add [5]", "copy \"test robots\" → pipeline 7, C7:NEW"}},
	{stage: "C7:NEW", name: "from Mongolia", with: map[string]any{"UF_CRM_1782214266": "789"}},
	{stage: "C7:NEW", name: "from Korea", with: map[string]any{"UF_CRM_1782214266": "791"},
		want: []string{"move → pipeline 9, C9:NEW"}},
	{stage: "C7:PREPARATION", name: "a consultant", with: map[string]any{"UF_CRM_1785660288": "7"},
		want:  []string{"responsible → 7", "e-mail deal-347-0", "set UF_CRM_1785660288 = ", "wait"},
		later: [][]string{{"to-do for [7]: Сануулга:"}}},
	{stage: "C7:PREPARATION", name: "the parents live there illegally", with: map[string]any{"UF_CRM_1779949846": "161"},
		want:  []string{"to-do for [5]: Анхаар:", "wait"},
		later: [][]string{{"to-do for [5]: Сануулга:"}}},
	{stage: "C7:PREPARATION", name: "the parents asked for a G1 visa", with: map[string]any{"UF_CRM_1792212830688": "2637"},
		want:  []string{"to-do for [5]: Анхаар:", "wait"},
		later: [][]string{{"to-do for [5]: Сануулга:"}}},
	{stage: "C7:LOSE", name: "to the language course",
		want: []string{"observers add [5]", "copy \"test robots\" → pipeline 5, C5:NEW"}},
	{stage: "C7:UC_5TDJ46", name: "two weeks, then two more",
		want:  []string{"wait"},
		later: [][]string{{"to-do for [5]: Бүртгүүлэх боломжтой оюутантай эргэн холбогдох", "wait"}, {"e-mail deal-557-0"}}},
	{stage: "C7:UC_CRYD6T", name: "an Eduline student",
		want: []string{"set UF_CRM_1779950008 = 169"}},
	{stage: "C9:NEW", name: "someone else's student", with: map[string]any{"currencyId": "MNT"},
		want: []string{"responsible → 47", "set currencyId = KRW"}},
	{stage: "C9:NEW", name: "the Seoul desk's student", with: map[string]any{"assignedById": "43"},
		want: []string{"set currencyId = KRW"}},
	{stage: "C9:PREPARATION", name: "in won", with: map[string]any{"currencyId": "MNT"},
		want: []string{"set currencyId = KRW"}},
	{stage: "C9:PREPAYMENT_INVOICE", name: "a fee to pay",
		want: []string{"set currencyId = KRW"}},
	{stage: "C9:UC_GUHVWY", name: "in won",
		want: []string{"set currencyId = KRW"}},
	{stage: "C9:LOSE", name: "with a date", with: map[string]any{"UF_CRM_RECONTACT_DATE": "2030-06-03"},
		want:  []string{"wait"},
		later: [][]string{{"to-do for [5]: Эргэн холбогдох өдөр боллоо: test robots. Шалтга"}}},
	{stage: "C9:LOSE", name: "no date",
		want: []string{"to-do for [5]: ЭРГЭН ХОЛБОГДОХ шатанд орсон ч эргэн холбогдох о", "no time (settime: not a date: <nil>): went on"}},
	{stage: "C9:UC_2V8BP4", name: "not confirmed",
		want:  []string{"set currencyId = KRW", "wait"},
		later: [][]string{{"to-do for [5]: Бүртгэх боломжтой оюутантай эргэн холбогдох", "wait"}, {"e-mail deal-603-0"}}},
	{stage: "C9:UC_2V8BP4", name: "confirmed", with: map[string]any{"UF_CRM_1795160621745": "2757"},
		want:  []string{"set currencyId = KRW", "wait"},
		later: [][]string{{"to-do for [5]: Бүртгэх боломжтой оюутантай эргэн холбогдох", "wait"}}},
}

// robotStagesElsewhere: stages with no row here, and the test that drives them.
var robotStagesElsewhere = map[string]string{
	"C1:NEW":       "TestCodePipelineDealCustomerCenter (our copy leaves Customer Center deals out)",
	"C1:UC_Z57UA5": "TestCodePipelineDealCustomerCenter",
	"C1:UC_VYB9IX": "none: the same copy step as C1:UC_Z57UA5, into C9",
	"C1:UC_FIUPZ1": "none: the same copy step as C1:UC_Z57UA5, into C7",
}

// drain runs every waiting job (work does 30 at a time); sweep runs the robots once more, after what waits before them.
func (l robotLab) drain(t *testing.T) {
	t.Helper()
	for range 8 {
		l.s.work(t)
	}
}

func (l robotLab) sweep(t *testing.T) {
	t.Helper()
	l.drain(t)
	l.s.rules(t)
	if n := get[int](t, l.s.env, `select count(*) from app.jobs where kind = 'crm.rules' and done_at is null and run_at <= now()`); n != 0 {
		t.Fatal("the robots' sweep didn't run")
	}
}

func stepsLeft(want, got []string) (missing, extra []string) {
	extra = slices.Clone(got)
	for _, w := range want {
		if i := slices.IndexFunc(extra, func(g string) bool { return strings.HasPrefix(g, w) }); i >= 0 {
			extra = slices.Delete(extra, i, i+1)
		} else {
			missing = append(missing, w)
		}
	}
	return missing, extra
}

// Every stage whose robots run here does exactly what its row says, and does it once. The e-mails are sent for
// real (to a made-up outbox): to the student, with every placeholder filled in.
func TestEveryRobotStage(t *testing.T) {
	l := openRobotLab(t)
	box := &outbox{}
	l.s.Deps.Mail = box
	l.s.Exec(t, `truncate app.crm_emails, app.crm_documents, app.crm_files`)
	call := func(method string, params map[string]any, out any) {
		t.Helper()
		if err := l.s.Deps.Bitrix.Call(l.ctx, method, params, out); err != nil {
			t.Fatal(err)
		}
	}
	var contact int64
	call("crm.contact.add", map[string]any{"fields": map[string]any{"NAME": "Бат", "LAST_NAME": "Тест",
		"EMAIL": []any{map[string]any{"VALUE": "robots@example.com", "VALUE_TYPE": "WORK"}},
		"PHONE": []any{map[string]any{"VALUE": "99001122", "VALUE_TYPE": "WORK"}}}}, &contact)

	var page struct {
		Pipelines []struct {
			Pipeline     string `json:"pipeline"`
			EntityTypeID int    `json:"entityTypeId"`
			CategoryID   int    `json:"categoryId"`
			Stages       []struct {
				Template int    `json:"templateId"`
				Stage    string `json:"stage"`
				RunsHere bool   `json:"runsHere"`
			} `json:"stages"`
		} `json:"pipelines"`
	}
	l.s.json(t, "GET", "/admin/v1/crm/automation", nil, &page)
	type place struct{ et, category, template int }
	where, rows := map[string]place{}, map[string]bool{}
	for _, r := range robotScenarios {
		rows[r.stage] = true
	}
	for _, p := range page.Pipelines {
		for _, st := range p.Stages {
			if !st.RunsHere {
				continue
			}
			where[st.Stage] = place{p.EntityTypeID, p.CategoryID, st.Template}
			if !rows[st.Stage] && robotStagesElsewhere[st.Stage] == "" {
				t.Errorf("no scenario for %s (pipeline %s): add a row to robotScenarios", st.Stage, p.Pipeline)
			}
		}
	}

	// Each record waits at another stage of its pipeline, since long before the switch, then all move at once.
	portal := crm.Snapshot()
	ids := make([]int64, len(robotScenarios))
	for i, r := range robotScenarios {
		at, ok := where[r.stage]
		if !ok {
			t.Fatalf("%s: no robots run here for this stage", r.stage)
		}
		parked := "WON" // the Default deal pipeline isn't in portal.json
		if pipe := portal.PipelineOf(at.et, at.category); pipe != nil {
			parked = pipe.Stages[slices.IndexFunc(pipe.Stages, func(s crm.Stage) bool { return s.ID != r.stage })].ID
		}
		fields := map[string]any{"title": "test robots", "categoryId": at.category, "stageId": parked, "assignedById": 5,
			"contactId": contact, "opportunity": 1000000, "movedTime": "2026-01-01T00:00:00Z"}
		for k, v := range r.with {
			fields[k] = v
		}
		var made struct {
			Item struct {
				ID int64 `json:"id"`
			} `json:"item"`
		}
		call("crm.item.add", map[string]any{"entityTypeId": at.et, "useOriginalUfNames": "Y", "fields": fields}, &made)
		ids[i] = made.Item.ID
	}
	call("demo.copyRobots.off", map[string]any{}, nil) // Bitrix24's own robots are off
	for _, p := range page.Pipelines {
		if p.Pipeline == "2-1" { // the dashboard refuses (Customer Center deals aren't copied); its robots' code is still checked
			l.s.Exec(t, `insert into app.crm_rule_pipelines (pipeline, mode, since) values ('2-1', 'on', now()) on conflict (pipeline) do update set mode = 'on', since = now()`)
			continue
		}
		l.s.json(t, "PUT", "/admin/v1/crm/automation/"+p.Pipeline, map[string]any{"mode": "on"}, nil)
	}
	l.s.Exec(t, `update app.crm_rule_pipelines set since = since - interval '2 seconds'`)
	for i, r := range robotScenarios {
		call("crm.item.update", map[string]any{"entityTypeId": where[r.stage].et, "id": ids[i], "fields": map[string]any{"stageId": r.stage}}, nil)
	}
	l.s.run(t)
	l.sweep(t)

	// steps: what the stage's robots wrote down for a record, since the last look.
	looked := map[string]bool{}
	steps := func(id int64, template int) []string {
		rows, err := l.s.Pool.Query(context.Background(), `select step, status, note from app.crm_bizproc_steps
			where item_id = $1 and template_id = $2 and status <> 'entered' order by at, step`, id, template)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := []string{}
		for rows.Next() {
			var step, status, note string
			if err := rows.Scan(&step, &status, &note); err != nil {
				t.Fatal(err)
			}
			key := fmt.Sprint(id, step)
			if looked[key] {
				continue
			}
			looked[key] = true
			_, err := strconv.Atoi(note)
			switch {
			case status == "waiting":
				note = strings.TrimSpace("wait " + note)
			case strings.HasPrefix(note, "{"):
				note = "read " + note
			case status != "done":
				note = status + ": " + note
			case err == nil: // a document's number
				_, name, _ := strings.Cut(step, ":")
				note = "document " + name
			}
			out = append(out, note)
		}
		return out
	}
	check := func(i int, round string, want []string) {
		r := robotScenarios[i]
		got := steps(ids[i], where[r.stage].template)
		if missing, extra := stepsLeft(want, got); len(missing)+len(extra) > 0 {
			t.Errorf("%s, %s%s:\n  missing %q\n  not in the row %q", r.stage, r.name, round, missing, extra)
		}
	}
	for i, r := range robotScenarios {
		check(i, "", r.want)
	}
	l.sweep(t)
	for i := range robotScenarios {
		check(i, " (the next sweep)", nil)
	}
	for round := range 2 {
		l.s.Exec(t, `update app.crm_bizproc_steps set due_at = now() - interval '1 minute' where status = 'waiting'`)
		l.sweep(t)
		for i, r := range robotScenarios {
			var want []string
			if round < len(r.later) {
				want = r.later[round]
			}
			check(i, fmt.Sprintf(" (after pause %d)", round+1), want)
		}
	}

	l.drain(t)
	if left := get[string](t, l.s.env, `select coalesce(string_agg(payload->>'key' || ': ' || coalesce(last_error, ''), ', '), '')
		from app.jobs where kind = 'crm.email' and done_at is null`); left != "" {
		t.Errorf("e-mails still waiting: %s", left)
	}
	if bad := get[string](t, l.s.env, `select coalesce(string_agg(email_key || ' ' || status, ', '), '') from app.crm_emails where status <> 'sent'`); bad != "" {
		t.Errorf("not sent: %s", bad)
	}
	// Where the robots' new records went: a college student's and a doctorate's ЭДҮЛАЙН ОЮУТНУУД items, and the degree
	// deal (the step log has only their titles).
	for et, want := range map[int][]string{1068: {"DT1068_61:NEW", "DT1068_67:NEW"}, 2: {"C9:UC_GUHVWY"}} {
		var list struct {
			Items []map[string]any `json:"items"`
		}
		call("crm.item.list", map[string]any{"entityTypeId": et, "filter": map[string]any{"contactId": contact}, "order": map[string]any{"id": "desc"}}, &list)
		got := []string{}
		for _, it := range list.Items {
			if title := fmt.Sprint(it["title"]); et == 1068 || strings.HasSuffix(title, "Эдүлайн оюутан") {
				got = append(got, fmt.Sprint(it["stageId"]))
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("new records of type %d at %v, want %v", et, got, want)
		}
	}

	mails := box.to("robots@example.com")
	if len(mails) < 60 {
		t.Errorf("%d e-mails to the student", len(mails))
	}
	for _, m := range mails {
		if m.Subject == "" || strings.Contains(m.HTML, "{=") || strings.Contains(m.HTML, "{{") {
			t.Errorf("e-mail %q has no subject or a placeholder left", m.Subject)
		}
	}
}
