// Words of the search (components/CommandSearch.tsx, screens/Search.tsx), and the other words people look for things by.
import { useT } from './i18n';

const GROUPS = ['students', 'actions', 'pages', 'settings', 'stages', 'schools', 'classes', 'academy', 'accounts', 'people', 'tasks', 'files', 'help'] as const;
export type GroupId = typeof GROUPS[number];
/** Which group goes first when two fit equally well. */
export const GROUP_ORDER: readonly GroupId[] = GROUPS;

const mn = {
  title: 'Хайх', placeholder: 'Сурагч, хуудас, тохиргоо хайх', inputLabel: 'Сурагч, хуудас, тохиргоо, файл хайх', close: 'Хаах', clear: 'Арилгах',
  hint: 'Нэр, утас, и-мэйл, гэрээний дугаар, хуудас, тохиргоо… Кирилл, латин аль нь ч болно.', ownHint: 'Сурагчаас зөвхөн танд оноогдсоныг хайна.',
  groups: { students: 'Сурагч', actions: 'Шинээр нэмэх', pages: 'Хуудас', settings: 'Тохиргоо', stages: 'Шат', schools: 'Сургууль', classes: 'Анги', academy: 'Сургалтын сурагч', accounts: 'Аппын хэрэглэгч', people: 'Ажилтан', tasks: 'Даалгавар', files: 'Файл', help: 'Тусламж' } as Record<GroupId, string>,
  all: 'Бүгд', only: 'Төрлөөр шүүх', showAll: 'Бүгдийг харах', showAllOf: (g: string) => `${g}: бүгдийг харах`,
  recent: 'Саяхан нээсэн', suggested: 'Түгээмэл', looking: 'Хайж байна…', oneMore: 'Дахиад нэг үсэг бичнэ үү',
  none: (q: string) => `«${q}» олдсонгүй`, noneTip: 'Нэрийн эхний хэдэн үсэг эсвэл утасны сүүлийн 4 оронгоор хайгаад үзээрэй.',
  failed: (g: string) => `${g} хайж чадсангүй. Бусад нь бүрэн.`, failedAll: 'Сурагч, даалгавар, файл хайж чадсангүй. Интернэтээ шалгаад дахин оролдоно уу.', retry: 'Дахин хайх', everywhere: 'Бүх төрлөөс хайх', noneIn: (g: string, q: string) => `«${g}» дотор «${q}» олдсонгүй`,
  found: (n: number) => `${n} үр дүн`, keys: 'Сонгох', keysOpen: 'Нээх', keysClose: 'Хаах',
  records: 'Бүртгэл бүрээр', recordsHint: 'Сурагчийн хэлцэл, сургуулийн бүртгэл тус бүрээр, шат болон хариуцсан хүнтэй нь.',
  newStudent: 'Шинэ сурагч нэмэх', newTask: 'Шинэ даалгавар өгөх', before: 'Гэрээний өмнө', after: 'Гэрээний дараа', sheet: 'Хүснэгт', chatWith: 'Чат бичих', tour: 'Заавар үзэх', guide: 'Гарын авлага',
  due: (d: string) => `${d} хүртэл`, folder: 'Хавтас', contract: 'Гэрээ', from: 'Сурагчийн файл',
};
type Text = typeof mn;
const en: Text = {
  title: 'Search', placeholder: 'Search students, pages, settings', inputLabel: 'Search students, pages, settings, files', close: 'Close', clear: 'Clear',
  hint: 'A name, phone, e-mail, contract number, page, setting… in Cyrillic or Latin letters.', ownHint: 'Only students assigned to you are searched.',
  groups: { students: 'Students', actions: 'Add new', pages: 'Pages', settings: 'Settings', stages: 'Stages', schools: 'Schools', classes: 'Classes', academy: 'Academy students', accounts: 'App users', people: 'Staff', tasks: 'Tasks', files: 'Files', help: 'Help' },
  all: 'All', only: 'Show only one type', showAll: 'Show all', showAllOf: (g) => `${g}: show all`,
  recent: 'Opened recently', suggested: 'Suggested', looking: 'Searching…', oneMore: 'Type one more letter',
  none: (q) => `Nothing found for “${q}”`, noneTip: 'Try the first letters of the name, or the last 4 digits of the phone.',
  failed: (g) => `${g} couldn’t be searched. The rest is complete.`, failedAll: 'Students, tasks and files couldn’t be searched. Check your internet and try again.', retry: 'Search again', everywhere: 'Search all types', noneIn: (g, q) => `Nothing in ${g} for “${q}”`,
  found: (n) => `${n} ${n === 1 ? 'result' : 'results'}`, keys: 'Choose', keysOpen: 'Open', keysClose: 'Close',
  records: 'Every record', recordsHint: 'Each deal and school application of a student, with its stage and who has it.',
  newStudent: 'Add a new student', newTask: 'Give a new task', before: 'Before the contract', after: 'After the contract', sheet: 'Sheet', chatWith: 'Write a chat message', tour: 'Take the tour', guide: 'Staff guide',
  due: (d) => `due ${d}`, folder: 'Folder', contract: 'Contract', from: 'Student’s file',
};
const ko: Text = {
  title: '검색', placeholder: '학생, 페이지, 설정 검색', inputLabel: '학생, 페이지, 설정, 파일 검색', close: '닫기', clear: '지우기',
  hint: '이름, 전화번호, 이메일, 계약 번호, 페이지, 설정… 키릴 문자와 로마자 모두 됩니다.', ownHint: '학생은 내 담당만 검색합니다.',
  groups: { students: '학생', actions: '새로 추가', pages: '페이지', settings: '설정', stages: '단계', schools: '학교', classes: '반', academy: '교육 센터 학생', accounts: '앱 사용자', people: '직원', tasks: '업무', files: '파일', help: '도움말' },
  all: '전체', only: '종류별로 보기', showAll: '모두 보기', showAllOf: (g) => `${g}: 모두 보기`,
  recent: '최근 연 항목', suggested: '추천', looking: '검색 중…', oneMore: '한 글자 더 입력하세요',
  none: (q) => `“${q}” 검색 결과가 없습니다`, noneTip: '이름의 앞 글자나 전화번호 끝 4자리로 찾아보세요.',
  failed: (g) => `${g} 검색에 실패했습니다. 나머지는 모두 표시됩니다.`, failedAll: '학생, 업무, 파일을 검색하지 못했습니다. 인터넷을 확인하고 다시 시도하세요.', retry: '다시 검색', everywhere: '전체에서 검색', noneIn: (g, q) => `${g}에 “${q}” 결과가 없습니다`,
  found: (n) => `결과 ${n}개`, keys: '선택', keysOpen: '열기', keysClose: '닫기',
  records: '기록별', recordsHint: '학생의 상담 건과 학교 지원 건을 단계, 담당자와 함께 봅니다.',
  newStudent: '새 학생 추가', newTask: '새 업무 주기', before: '계약 전', after: '계약 후', sheet: '시트', chatWith: '채팅 보내기', tour: '안내 보기', guide: '직원 안내서',
  due: (d) => `${d}까지`, folder: '폴더', contract: '계약서', from: '학생 파일',
};
export const SEARCH_TEXT = { mn, en, ko };
export type SearchText = Text;
export function useSearchT(): Text { const { lang } = useT(); return SEARCH_TEXT[lang]; }

/**
 * Words people use for the same thing, in Mongolian, English and Korean. Whatever has one of them in its name is found by
 * the others too: "refund" and "환불" find «Буцаалт». Whole words or the beginning of one (буцаалт also covers буцаалтын).
 */
export const SAME: string[][] = [
  ['цалин', 'payroll', 'salary', 'wage', '급여', '월급'],
  ['буцаалт', 'буцаах', 'refund', '환불'],
  ['цуцлалт', 'цуцалсан', 'больсон', 'cancel', 'cancelled', '취소', '중단'],
  ['төлбөр', 'хураамж', 'payment', 'fee', 'fees', '납부', '수수료'],
  ['нэхэмжлэх', 'invoice', 'invoices', 'qpay', '청구서'],
  ['урамшуулал', 'bonus', 'bonuses', '보너스'],
  ['хөнгөлөлт', 'discount', 'discounts', '할인'],
  ['шимтгэл', 'commission', '수수료'],
  ['үнэ', 'price', 'prices', '가격'],
  ['төсөв', 'төсвийн', 'budget', '예산'],
  ['тайлан', 'report', 'reports', '보고서'],
  ['гэрээ', 'contract', 'contracts', '계약', '계약서'],
  ['виз', 'visa', '비자'],
  ['паспорт', 'passport', '여권'],
  ['материал', 'бичиг баримт', 'document', 'documents', '서류'],
  ['орчуулга', 'translation', '번역'],
  ['ярилцлага', 'interview', 'interviews', '면접'],
  ['шалгалт', 'тест', 'exam', 'exams', 'test', '시험'],
  ['онлайн бүртгэл', 'online application', '온라인 접수'],
  ['хариу', 'result', 'results', '결과'],
  ['тэнцсэн', 'admitted', 'accepted', '합격'],
  ['нислэг', 'тийз', 'flight', 'ticket', '항공', '출국'],
  ['барьцаа', 'collateral', 'deposit', '보증금'],
  ['байр', 'дотуур байр', 'dorm', 'dormitory', '기숙사'],
  ['хуанли', 'календар', 'хуваарь', 'calendar', 'schedule', '일정', '캘린더'],
  ['ирц', 'attendance', '출석'],
  ['анги', 'class', 'classes', '반'],
  ['багш', 'teacher', 'teachers', '교사', '선생님'],
  ['ажилтан', 'ажилтнууд', 'staff', 'employee', 'people', '직원'],
  ['цаг', 'hours', 'clock', '근무시간'],
  ['мэдэгдэл', 'notification', 'notifications', 'push', 'announcement', '알림', '공지'],
  ['мэдээ', 'post', 'posts', 'news', '게시물'],
  ['чат', 'мессеж', 'chat', 'message', 'messages', '채팅', '메시지'],
  ['сургууль', 'их сургууль', 'school', 'schools', 'university', 'universities', '학교', '대학'],
  ['хүснэгт', 'sheet', 'spreadsheet', 'excel', 'table', '시트', '엑셀'],
  ['эрх', 'permission', 'permissions', 'access', 'role', '권한'],
  ['даалгавар', 'task', 'tasks', 'todo', '업무', '할 일'],
  ['файл', 'хавтас', 'file', 'files', 'folder', 'drive', '파일', '폴더'],
  ['дугаар', 'сим', 'sim', 'phone number', '번호', '유심'],
  ['сурагч', 'сурагчид', 'оюутан', 'student', 'students', '학생'],
  ['зөвлөх', 'consultant', 'consultants', '상담사', '담당자'],
  ['гомдол', 'complaint', 'feedback', '불만'],
  ['шат', 'stage', 'stages', '단계'],
  ['автомат', 'робот', 'automation', 'robot', '자동화'],
  ['түүх', 'log', 'history', '기록'],
];

/** What else a page or a tab is looked for by, by its id in the search (searchCatalog.ts). */
export const PAGE_WORDS: Record<string, string> = {
  'page:messages': 'чат зурвас мессеж messenger chat messages facebook 채팅 메시지', 'page:home': 'нүүр өнөөдөр home main today 홈 오늘', 'home:mine': 'миний ажил my work 내 업무', 'home:company': 'ерөнхий тойм компани overview company director 현황', 'home:team': 'багийн тойм миний баг team overview 팀',
  'page:customers': 'шинэ хүн facebook instagram leads customers inbox 고객 문의', 'page:students': 'сурагчид students 학생',
  'page:deal': 'гэрээний өмнө хэлцэл before contract deals 계약 전 상담', 'page:spa': 'гэрээний дараа after contract application visa 계약 후 지원',
  'page:calendar': 'calendar хуанли уулзалт meeting 일정', 'page:sheet': 'хүснэгт sheet spreadsheet excel table 시트 엑셀', 'page:shipping': 'материал илгээх shipping dhl courier parcel 발송',
  'page:arrivals': 'ирэлт тосох arrivals pickup airport 입국 픽업', 'page:universities': 'их сургууль universities lists 대학', 'page:schools': 'сургууль schools 학교',
  'page:tasks': 'даалгавар tasks todo 업무', 'page:finance': 'санхүү мөнгө finance money accounting 재무 회계', 'page:files': 'файл files drive documents 파일',
  'page:training': 'сургалт academy training language 교육', 'page:classes': 'анги ирц classes attendance 수업 출석', 'page:curriculum': 'хөтөлбөр curriculum courses 커리큘럼', 'page:kt': 'утас дугаар сим kt phone sim 유심 통신',
  'page:app': 'апп app mobile 앱', 'page:settings': 'тохиргоо settings options 설정', 'page:approvals': 'санал хүсэлт approvals 승인', 'page:help': 'тусламж заавар help guide support 도움말',
  'hours:mine': 'ирсэн явсан clock in out attendance 출근 퇴근', 'hours:team': 'ирсэн явсан хоцорсон clock late 출근', 'hours:places': 'оффис байршил office location gps 사무실',
  'finance:payroll': 'цалин хөлс нийгмийн даатгал slip 급여명세', 'finance:reports': 'ашиг орлого зарлага profit revenue 매출', 'finance:people': 'үндсэн цалин base salary 기본급', 'finance:ledger': 'данс гүйлгээ bank transactions 거래',
  'finance:budget': 'зардал expense request money 비용', 'app:users': 'нууц үг нэвтрэх login account 로그인 계정', 'app:announce': 'push', 'app:chat': 'сурагчийн чат student messages',
  'settings:view-as': 'view as impersonate', 'settings:staff': 'ажилтан нэмэх эрх баг invite role team 초대', 'settings:prices': 'хураамж үнэ fee tuition', 'settings:log': 'хэн юу өөрчилсөн audit who changed',
  'settings:health': 'алдаа bitrix sync error status', 'settings:form-links': 'google form link', 'settings:automation': 'robot trigger',
};
