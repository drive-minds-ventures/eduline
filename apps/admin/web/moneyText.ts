// Words for the money rules (Settings → Rules: refunds, bonus, pay days, tax rates) and the refund's own panel.
import { useT } from './i18n';

const mn = {
  side: { mn: 'Монгол', kr: 'Сөүл' } as Record<string, string>,
  program: { d2mn: 'D2 Монгол', d4mn: 'D4 Монгол', d2kr: 'D2 Сөүл', surgalt: 'Сургалт' } as Record<string, string>,
  yes: 'Тийм', no: 'Үгүй', remove: 'Хасах', editRule: 'Дүрэм засах',

  // Approvers
  addPerson: 'Хүн нэмэх…', approversLine: (side: string, names: string) => `${side}: ${names}`,
  waitingRefunds: 'Таны батлах буцаалт', noAmountYet: 'Дүн ороогүй', waitedDays: (n: number) => (n > 0 ? `${n} хоног хүлээсэн` : 'өнөөдөр ирсэн'), openRefund: 'Нээж шалгах',
  away: 'Сөүлийн батлагч эзгүй', awayOff: 'Сөүлийн батлагч байгаа', awayOn: (n: string) => `Сөүлийн буцаалт, төсвийг одоо ${n || 'Монголын батлагч'} ч бас батална.`,
  awayTurnOn: 'Эзгүй гэж тэмдэглэх', awayTurnOff: 'Буцаж ирсэн', awayAskOn: 'Сөүлийн батлагчийг эзгүй гэж тэмдэглэх үү?', awayAskOff: 'Сөүлийн батлагч буцаж ирсэн үү?',
  awayExplainOn: 'Буцаж иртэл Монголын батлагч Сөүлийн буцаалт, төсвийн хүсэлтийг ч харж, батална.', awayExplainOff: 'Сөүлийн буцаалт, төсвийг зөвхөн Сөүлийн батлагч харж, батална.', cancel: 'Болих',

  // Refund rules
  caseName: 'Тохиолдлын нэр', caseNameEn: 'Англи нэр', clause: 'Гэрээний заалт', way: 'Юуг суутгах вэ',
  ways: { share: 'Төлсөн дүнгийн хувь', work: 'Хийсэн ажлын зардал (хүнээс асууна)', hours: 'Суусан цагийн үнэ (хүнээс асууна)' } as Record<string, string>,
  keptPct: 'Суутгах хувь', keptHint: '0 бол бүтнээр буцаана, 100 бол буцаахгүй', vat: 'НӨАТ-ыг суутгана', incomeTax: 'ААНОАТ-ыг суутгана',
  fixed: 'Тогтмол суутгал', fixedIf: 'Ямар үед суутгах вэ (асуулт)', fixedIfHint: 'Хоосон бол үргэлж суутгана. Жишээ нь: Орчуулга хийсэн үү?',
  limit: 'Хугацаа', limits: { '': 'Хязгааргүй', days: 'Гэрээнээс хойш хэд хоногийн дотор', month: 'Төлсөн сардаа' } as Record<string, string>, days: 'Хоног',
  addCase: 'Тохиолдол нэмэх', newCase: 'Шинэ тохиолдол', removeCase: 'Энэ тохиолдлыг хасах', cases: (n: number) => `${n} тохиолдол`,
  lineAll: 'Бүтнээр буцаана', lineNone: 'Буцаахгүй', lineKept: (p: number) => `${p}% суутгана`, lineWork: 'Хийсэн ажлын зардлыг суутгана', lineHours: 'Суусан цагийн үнийг суутгана',
  lineVat: 'НӨАТ хасна', lineTax: 'ААНОАТ хасна', lineFixed: (a: string, q: string) => (q ? `${a} суутгана («${q}» тийм бол)` : `${a} суутгана`), lineDays: (n: number) => `${n} хоногийн дотор хүссэн бол`, lineMonth: 'төлсөн сардаа хүссэн бол',

  // The refund's panel
  title: 'Буцаах дүн', which: 'Юу болсон бэ?', none: 'Дүнг хараахан бодоогүй байна.', start: 'Дүн бодох', again: 'Дахин бодох', clauseOf: (c: string) => `Гэрээний ${c}`,
  q: { paid: 'Хэдийг төлсөн бэ?', startedOn: 'Гэрээ хэзээ хийсэн бэ?', paidDay: 'Хэзээ төлсөн бэ?', askedOn: 'Хэзээ буцаалт хүссэн бэ?', workCost: 'Хийсэн ажлын зардал хэд болсон бэ?', hoursDone: 'Хэдэн цаг суусан бэ?', hoursTotal: 'Төлсөн сард нийт хэдэн цаг хичээлтэй вэ?' },
  step: {
    paid: 'Төлсөн', late: 'Хугацаа хэтэрсэн тул буцаахгүй', vat: 'НӨАТ', income_tax: 'ААНОАТ', kept: 'Суутгал', hours: 'Суусан цаг', work: 'Хийсэн ажлын зардал', fixed: 'Тогтмол суутгал',
  } as Record<string, string>,
  hoursN: (n: number) => `${n} цаг`, givesBack: 'Буцаах дүн', owes: (a: string) => `Суутгал төлснөөс их байна. Сурагч ${a} нэмж төлөх ёстой.`,
  fill: 'Асуултад хариулахад дүн энд гарна.', use: 'Энэ дүнгээр хадгалах', other: 'Өөр дүн оруулах', otherBack: 'Бодсон дүнгээр', otherAmount: 'Буцаах дүн', reason: 'Яагаад өөр дүн вэ?', reasonHint: 'Батлагч энэ тайлбарыг харна.',
  saved: 'Буцаах дүн хадгалагдлаа', by: (who: string, when: string) => `${who} · ${when}`, changedFrom: (a: string) => `Дүрмээр ${a} байсан.`,
  approver: (n: string) => `Батлах хүн: ${n}`, noApprover: 'Батлагч самбарт бүртгэлгүй байна. Админ батална.', settled: 'Батлагдсан дүн тул өөрчлөхгүй.',
  sameCase: 'Хадгалсны дараа батлагч энэ дүнг харна. Мөнгө хараахан гарахгүй.',

  // Bonus rules
  earned: 'Бонус хэзээ тооцогдох вэ', earns: { signed: 'Гэрээ хийсэн үед', paid: 'Төлбөр төлсөн үед', visa: 'Виз гарсан үед' } as Record<string, string>,
  onCancel: 'Гэрээ цуцлагдвал бонусыг буцаана', onDecline: 'Тэнцсэн ч аль ч сургуульд элсэхгүй бол бонусыг буцаана',
  backCancel: 'цуцлагдвал буцаана', backDecline: 'тэнцээд элсэхгүй бол буцаана', backNever: 'буцаахгүй',

  // Pay days
  payTimes: 'Сард хэдэн удаа олгох вэ', once: 'Нэг удаа', twice: 'Хоёр удаа', firstDay: 'Эхний өдөр', secondDay: 'Хоёр дахь өдөр', payDay: 'Өдөр', firstPct: 'Эхний өдөр олгох хувь', restPct: (n: number) => `Үлдсэн ${n}% хоёр дахь өдөр гарна.`,
  payLine: (days: number[], pct: number) => (days.length > 1 ? `Дараа сарын ${days[0]}-нд ${pct}%, ${days[1]}-нд ${100 - pct}%` : `Дараа сарын ${days[0]}-нд бүгд`),

  // Tax rates
  unconfirmed: 'Нягтлан баталгаажуулаагүй', confirmed: 'Нягтлан баталгаажуулсан', confirmTick: 'Мэргэжлийн нягтлан эдгээр хувийг баталгаажуулсан', fromMonth: 'Хэдэн сараас', name: 'Нэр', base: 'Юунаас', gross: 'Нийт цалингаас', remaining: 'Өмнөх суутгалын дараах дүнгээс',
  cap: 'Сарын дээд дүн', free: 'Татвар авахгүй дүн', addTax: 'Суутгал нэмэх', addMonth: 'Шинэ хугацаа нэмэх', noTax: 'Суутгал оруулаагүй', since: (m: string) => `${m}-с`,
  unconfirmedHint: 'Эдгээр хувийг мэргэжлийн нягтлан хараахан шалгаагүй. Цалин батлахаас өмнө шалгуулна уу.',

  // Payroll
  payouts: 'Олгох өдрүүд', partOf: (n: number, on: string) => `${n}-р хэсэг · ${on}`, all: (on: string) => on, isPaid: (d: string) => `${d}-д олгосон`, payPart: 'Олгосон гэж тэмдэглэх', dueNow: 'Өдөр нь болсон',
  payAsk: 'Банкаар шилжүүлсний дараа тэмдэглэнэ. Мөнгөний тайланд энэ дүн бичигдэнэ.', missed: (h: number) => `Ажиллаагүй ${h} цаг`, missedCol: 'Ажиллаагүй цаг', companyRate: (n: number) => `Хоосон бол компанийн дүрмээр (${n} дахин)`,
  noFine: 'Хоцорсон, тасалсанд торгууль байхгүй. Ажиллаагүй цагийг цагийн хөлсөөр нь хасна.', toPayRun: (n: number) => `${n} сарын цалин олгох өдөр нь болсон`, perHour: (a: string) => `цагт ${a}`, perMonth: (a: string) => `сард ${a}`,

  // Budget approvers
  budgetBy: (b: string, names: string) => `${b}: ${names}`, budgetByTitle: 'Төсвийн хүсэлтийг одоо хэн батлах вэ', budgetFrom: { settings: 'эндээс сонгосон', rules: 'дүрмээр', directors: 'батлагч олдоогүй тул захирал', '': 'зөвхөн админ' } as Record<string, string>,
  budgetEmpty: 'Сонгоогүй бол Нурсауле, Индра дүрмээр батална.', goesToNames: (n: string) => `Энэ хүсэлт ${n} руу очно, баталсны дараа нягтлан төлнө.`,

  // Income report
  medTitle: 'Зуучлалын төлбөр', medHint: 'Дээрх орлогод гэрээ хийснээр (виз гарч, төлөх болсон өдрөөр) орсон. Орж ирсэн мөнгөө давхар нэмэхгүй.', medSigned: 'Гэрээгээр', medReceived: 'Орж ирсэн', withVat: 'НӨАТ-тай', netOfVat: 'НӨАТ-гүй', medSheet: 'Зуучлалын төлбөр (Excel)', when: 'Хэзээ',
  bonusPaid: (d: string) => `Бонус: төлбөр ${d}`, bonusWaitsPaid: 'Бонус: төлбөр хүлээж байна', keptOnCancel: 'Цуцалсан ч бонус үлдэнэ',
};

export type MoneyText = typeof mn;

const en: MoneyText = {
  side: { mn: 'Mongolia', kr: 'Seoul' }, program: { d2mn: 'D2 Mongolia', d4mn: 'D4 Mongolia', d2kr: 'D2 Seoul', surgalt: 'Training' },
  yes: 'Yes', no: 'No', remove: 'Remove', editRule: 'Edit the rule',
  addPerson: 'Add someone…', approversLine: (s, n) => `${s}: ${n}`,
  waitingRefunds: 'Refunds for you to approve', noAmountYet: 'No amount yet', waitedDays: (n) => (n > 0 ? `waiting ${n} day${n === 1 ? '' : 's'}` : 'came in today'), openRefund: 'Open and check',
  away: 'Seoul’s approver is away', awayOff: 'Seoul’s approver is here', awayOn: (n) => `${n || 'Mongolia’s approver'} also approves Seoul’s refunds and budgets now.`,
  awayTurnOn: 'Mark as away', awayTurnOff: 'Back again', awayAskOn: 'Mark Seoul’s approver as away?', awayAskOff: 'Is Seoul’s approver back?',
  awayExplainOn: 'Until they are back, Mongolia’s approver also sees and approves Seoul’s refunds and budget requests.', awayExplainOff: 'Only Seoul’s approver will see and approve Seoul’s refunds and budgets.', cancel: 'Cancel',
  caseName: 'Name of the case', caseNameEn: 'English name', clause: 'Contract clause', way: 'What is kept',
  ways: { share: 'A share of what was paid', work: 'The cost of work already done (asked)', hours: 'The hours attended (asked)' },
  keptPct: 'Percent kept', keptHint: '0 gives everything back, 100 gives nothing back', vat: 'Take VAT off', incomeTax: 'Take company income tax off',
  fixed: 'Fixed deduction', fixedIf: 'When is it taken off (a question)', fixedIfHint: 'Empty: always. For example: Was the translation done?',
  limit: 'Time limit', limits: { '': 'No limit', days: 'Within some days of the contract', month: 'In the month it was paid' }, days: 'Days',
  addCase: 'Add a case', newCase: 'New case', removeCase: 'Remove this case', cases: (n) => `${n} case${n === 1 ? '' : 's'}`,
  lineAll: 'Everything is given back', lineNone: 'Nothing is given back', lineKept: (p) => `${p}% is kept`, lineWork: 'The cost of the work done is kept', lineHours: 'The hours attended are kept',
  lineVat: 'less VAT', lineTax: 'less income tax', lineFixed: (a, q) => (q ? `less ${a} (if “${q}” is yes)` : `less ${a}`), lineDays: (n) => `if asked within ${n} days`, lineMonth: 'if asked in the month it was paid',
  title: 'Amount to give back', which: 'What happened?', none: 'The amount isn’t worked out yet.', start: 'Work it out', again: 'Work it out again', clauseOf: (c) => `Contract ${c}`,
  q: { paid: 'How much was paid?', startedOn: 'When was the contract signed?', paidDay: 'When was it paid?', askedOn: 'When did they ask for the refund?', workCost: 'What did the work already done cost?', hoursDone: 'How many hours did they attend?', hoursTotal: 'How many hours are in the month they paid for?' },
  step: { paid: 'Paid', late: 'Asked too late, nothing is given back', vat: 'VAT', income_tax: 'Income tax', kept: 'Kept', hours: 'Hours attended', work: 'Work already done', fixed: 'Fixed deduction' },
  hoursN: (n) => `${n} h`, givesBack: 'To give back', owes: (a) => `The deductions are more than was paid. The student still owes ${a}.`,
  fill: 'Answer the questions and the amount shows here.', use: 'Save this amount', other: 'Enter another amount', otherBack: 'Use the worked-out amount', otherAmount: 'Amount to give back', reason: 'Why another amount?', reasonHint: 'The approver sees this.',
  saved: 'Amount saved', by: (w, d) => `${w} · ${d}`, changedFrom: (a) => `By the rule it was ${a}.`,
  approver: (n) => `Approved by: ${n}`, noApprover: 'The approver has no account here. An admin approves it.', settled: 'This amount is approved and stays.',
  sameCase: 'Once saved, the approver sees this amount. No money goes out yet.',
  earned: 'When is the bonus earned', earns: { signed: 'When the contract is signed', paid: 'When the fee is paid', visa: 'When the visa is approved' },
  onCancel: 'A cancelled contract takes the bonus back', onDecline: 'Accepted by a school but enrolling in none takes the bonus back',
  backCancel: 'taken back if cancelled', backDecline: 'taken back if accepted but enrols nowhere', backNever: 'never taken back',
  payTimes: 'How many times a month', once: 'Once', twice: 'Twice', firstDay: 'First day', secondDay: 'Second day', payDay: 'Day', firstPct: 'Percent paid on the first day', restPct: (n) => `The other ${n}% goes out on the second day.`,
  payLine: (d, p) => (d.length > 1 ? `${p}% on day ${d[0]}, ${100 - p}% on day ${d[1]} of the next month` : `All on day ${d[0]} of the next month`),
  unconfirmed: 'Not confirmed by an accountant', confirmed: 'Confirmed by an accountant', confirmTick: 'A professional accountant confirmed these rates', fromMonth: 'From month', name: 'Name', base: 'Of', gross: 'Gross pay', remaining: 'What is left after the ones above',
  cap: 'Most per month', free: 'Tax-free part', addTax: 'Add a deduction', addMonth: 'Add rates from a new month', noTax: 'No deductions', since: (m) => `from ${m}`,
  unconfirmedHint: 'A professional accountant hasn’t checked these rates yet. Have them checked before approving payroll.',
  payouts: 'Pay days', partOf: (n, on) => `Part ${n} · ${on}`, all: (on) => on, isPaid: (d) => `Paid on ${d}`, payPart: 'Mark as paid', dueNow: 'Due now',
  payAsk: 'Mark it after the bank transfer. This amount goes into the cash report.', missed: (h) => `${h} hours missed`, missedCol: 'Missed hours', companyRate: (n) => `Empty: the company’s rate (${n} ×)`,
  noFine: 'There are no fines for being late or absent. Missed hours come off at the hourly rate.', toPayRun: (n) => `${n} payroll${n === 1 ? '' : 's'} due to be paid`, perHour: (a) => `${a} an hour`, perMonth: (a) => `${a} a month`,
  budgetBy: (b, n) => `${b}: ${n}`, budgetByTitle: 'Who approves budget requests now', budgetFrom: { settings: 'chosen here', rules: 'by the rules', directors: 'the director, as no approver was found', '': 'only an admin' },
  budgetEmpty: 'With nobody chosen, Нурсауле and Индра approve, as the rules say.', goesToNames: (n) => `This goes to ${n}, then the accountant pays it.`,
  medTitle: 'Mediation fees', medHint: 'The income above counts them when agreed (the visa came and the fee fell due). Money received isn’t added again.', medSigned: 'Agreed', medReceived: 'Received', withVat: 'With VAT', netOfVat: 'Without VAT', medSheet: 'Mediation fees (Excel)', when: 'When',
  bonusPaid: (d) => `Bonus: fee paid ${d}`, bonusWaitsPaid: 'Bonus: waiting for the fee', keptOnCancel: 'Bonus stays though cancelled',
};

const ko: MoneyText = {
  side: { mn: '몽골', kr: '서울' }, program: { d2mn: 'D2 몽골', d4mn: 'D4 몽골', d2kr: 'D2 서울', surgalt: '교육' },
  yes: '예', no: '아니요', remove: '삭제', editRule: '규칙 수정',
  addPerson: '사람 추가…', approversLine: (s, n) => `${s}: ${n}`,
  waitingRefunds: '승인할 환불', noAmountYet: '금액 없음', waitedDays: (n) => (n > 0 ? `${n}일째 대기` : '오늘 접수'), openRefund: '열어서 확인',
  away: '서울 승인자 부재 중', awayOff: '서울 승인자 근무 중', awayOn: (n) => `지금은 ${n || '몽골 승인자'}도 서울의 환불과 예산을 승인합니다.`,
  awayTurnOn: '부재로 표시', awayTurnOff: '복귀함', awayAskOn: '서울 승인자를 부재로 표시할까요?', awayAskOff: '서울 승인자가 돌아왔나요?',
  awayExplainOn: '돌아올 때까지 몽골 승인자도 서울의 환불과 예산 요청을 보고 승인합니다.', awayExplainOff: '서울의 환불과 예산은 서울 승인자만 보고 승인합니다.', cancel: '취소',
  caseName: '경우 이름', caseNameEn: '영문 이름', clause: '계약 조항', way: '공제 방식',
  ways: { share: '납부액의 일정 비율', work: '이미 진행한 업무 비용 (직접 입력)', hours: '수강한 시간 (직접 입력)' },
  keptPct: '공제 비율', keptHint: '0이면 전액 환불, 100이면 환불 없음', vat: '부가세 공제', incomeTax: '법인세 공제',
  fixed: '고정 공제액', fixedIf: '공제 조건 (질문)', fixedIfHint: '비워 두면 항상 공제합니다. 예: 번역을 했나요?',
  limit: '기한', limits: { '': '제한 없음', days: '계약 후 며칠 이내', month: '납부한 달 이내' }, days: '일수',
  addCase: '경우 추가', newCase: '새 경우', removeCase: '이 경우 삭제', cases: (n) => `${n}개 경우`,
  lineAll: '전액 환불', lineNone: '환불 없음', lineKept: (p) => `${p}% 공제`, lineWork: '진행한 업무 비용 공제', lineHours: '수강한 시간 공제',
  lineVat: '부가세 공제', lineTax: '법인세 공제', lineFixed: (a, q) => (q ? `${a} 공제 (“${q}” 예인 경우)` : `${a} 공제`), lineDays: (n) => `${n}일 이내 요청 시`, lineMonth: '납부한 달에 요청 시',
  title: '환불 금액', which: '어떤 경우인가요?', none: '아직 금액을 계산하지 않았습니다.', start: '금액 계산', again: '다시 계산', clauseOf: (c) => `계약 ${c}`,
  q: { paid: '얼마를 납부했나요?', startedOn: '계약일은 언제인가요?', paidDay: '언제 납부했나요?', askedOn: '언제 환불을 요청했나요?', workCost: '이미 진행한 업무 비용은 얼마인가요?', hoursDone: '몇 시간 수강했나요?', hoursTotal: '납부한 달의 총 수업 시간은 몇 시간인가요?' },
  step: { paid: '납부액', late: '기한이 지나 환불 없음', vat: '부가세', income_tax: '법인세', kept: '공제', hours: '수강 시간', work: '진행한 업무 비용', fixed: '고정 공제' },
  hoursN: (n) => `${n}시간`, givesBack: '환불할 금액', owes: (a) => `공제액이 납부액보다 큽니다. 학생이 ${a}을 더 내야 합니다.`,
  fill: '질문에 답하면 금액이 표시됩니다.', use: '이 금액으로 저장', other: '다른 금액 입력', otherBack: '계산된 금액 사용', otherAmount: '환불 금액', reason: '금액을 바꾸는 이유', reasonHint: '승인자가 볼 수 있습니다.',
  saved: '환불 금액을 저장했습니다', by: (w, d) => `${w} · ${d}`, changedFrom: (a) => `규칙에 따른 금액은 ${a}이었습니다.`,
  approver: (n) => `승인자: ${n}`, noApprover: '승인자의 계정이 없습니다. 관리자가 승인합니다.', settled: '승인된 금액이라 바꿀 수 없습니다.',
  sameCase: '저장하면 승인자가 이 금액을 봅니다. 아직 돈이 나가지 않습니다.',
  earned: '보너스 지급 시점', earns: { signed: '계약 체결 시', paid: '수수료 납부 시', visa: '비자 승인 시' },
  onCancel: '계약이 취소되면 보너스를 회수', onDecline: '합격했지만 어느 학교에도 등록하지 않으면 회수',
  backCancel: '취소 시 회수', backDecline: '합격 후 미등록 시 회수', backNever: '회수 안 함',
  payTimes: '한 달 지급 횟수', once: '1회', twice: '2회', firstDay: '첫 번째 날', secondDay: '두 번째 날', payDay: '날짜', firstPct: '첫 번째 날 지급 비율', restPct: (n) => `나머지 ${n}%는 두 번째 날에 지급합니다.`,
  payLine: (d, p) => (d.length > 1 ? `다음 달 ${d[0]}일 ${p}%, ${d[1]}일 ${100 - p}%` : `다음 달 ${d[0]}일 전액`),
  unconfirmed: '회계사 확인 전', confirmed: '회계사 확인 완료', confirmTick: '전문 회계사가 이 요율을 확인했습니다', fromMonth: '시작 월', name: '이름', base: '기준', gross: '총 급여', remaining: '앞선 공제 후 금액',
  cap: '월 최대 금액', free: '비과세 금액', addTax: '공제 추가', addMonth: '새 기간 추가', noTax: '공제 없음', since: (m) => `${m}부터`,
  unconfirmedHint: '전문 회계사가 아직 이 요율을 확인하지 않았습니다. 급여 승인 전에 확인받으세요.',
  payouts: '지급일', partOf: (n, on) => `${n}차 · ${on}`, all: (on) => on, isPaid: (d) => `${d} 지급됨`, payPart: '지급 완료 표시', dueNow: '지급일 도래',
  payAsk: '은행 이체 후 표시하세요. 이 금액이 현금 보고서에 기록됩니다.', missed: (h) => `결근·지각 ${h}시간`, missedCol: '결근·지각 시간', companyRate: (n) => `비워 두면 회사 기준 (${n}배)`,
  noFine: '지각·결근 벌금은 없습니다. 근무하지 않은 시간만 시급으로 공제합니다.', toPayRun: (n) => `지급일이 된 급여 ${n}건`, perHour: (a) => `시간당 ${a}`, perMonth: (a) => `월 ${a}`,
  budgetBy: (b, n) => `${b}: ${n}`, budgetByTitle: '현재 예산 요청 승인자', budgetFrom: { settings: '여기서 선택', rules: '규칙에 따름', directors: '승인자가 없어 대표', '': '관리자만' },
  budgetEmpty: '선택하지 않으면 규칙대로 Нурсауле, Индра가 승인합니다.', goesToNames: (n) => `이 요청은 ${n}에게 전달되고, 승인 후 회계 담당자가 지급합니다.`,
  medTitle: '중개 수수료', medHint: '위 수입에는 확정된 날(비자 발급으로 납부할 때) 기준으로 포함됩니다. 입금액을 다시 더하지 않습니다.', medSigned: '확정', medReceived: '입금', withVat: '부가세 포함', netOfVat: '부가세 제외', medSheet: '중개 수수료 (Excel)', when: '시점',
  bonusPaid: (d) => `보너스: 납부 ${d}`, bonusWaitsPaid: '보너스: 납부 대기', keptOnCancel: '취소되어도 보너스 유지',
};

const words = { mn, en, ko };
export const useMoney = () => words[useT().lang];
export const moneyIn = (lang: string): MoneyText => words[lang as 'mn'] ?? en;

export const money = (n: number, currency: string) => `${Math.round(n).toLocaleString('en-US')} ${currency === 'KRW' ? '₩' : '₮'}`;
