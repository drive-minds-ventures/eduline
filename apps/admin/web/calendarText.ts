// Words for the Хуваарь (calendar) page, its fold on the home screen, and the director's journey counts.
import { useT } from './i18n';
import type { Bucket, DateKind } from '../shared/dates';
import type { Step } from '../shared/journey';

interface CalText {
  nav: string; title: string; sub: string; tip: string;
  buckets: Record<Bucket, string>;
  kinds: Record<DateKind, string>;
  all: string; range: string; ranges: { value: string; label: string }[]; team: string;
  empty: string; emptyHint: string;
  lateBy: (d: number) => string; inDays: (d: number) => string; today: string; tomorrow: string;
  expires: string; expired: string; validUntil: string;
  colDate: string; colWhat: string; colStudent: string; colOwner: string; colStage: string;
  showMore: (n: number) => string;
  fold: (n: number) => string; foldHint: string; seeAll: string;
  colSoon: string; soonHint: string;
  journeyTitle: string; journeySub: string; steps: Record<Step, string>; stepHints: Record<Step, string>;
  expirySetupTitle: string; expirySetup: string;
  /** The month and week grid: my meetings, busy times and notes beside the Bitrix24 dates */
  views: { list: string; month: string; week: string; days3: string }; todayBtn: string; allDay: string;
  hours: string; hoursTitle: (range: string) => string; hoursHint: (min: number) => string; hoursDefault: (seoul: boolean) => string; changed: string; resetWeek: string; weekdays: string[]; closed: string; meetingLocation: string; meetingLocationHint: string;
  addTitle: string; editTitle: string; kindsMine: { meeting: string; busy: string; note: string };
  fTitle: string; fNote: string; fLocation: string; fStudentNote: string; save: string; cancel: string; remove: string;
  removeAsk: (name: string) => string; removeYes: string; keep: string; removeNote: string; removeMeetingNote: string;
  meetingWith: (name: string) => string; removeMeetingHint: string; readOnly: string;
}

const mn: CalText = {
  nav: 'Хуваарь', title: 'Ойрын хуваарь',
  sub: 'Ярилцлага, төлбөр, материалын хугацаа, нислэг. Хамгийн ойрх нь дээрээ. Сурагч дээр дарж картыг нээнэ.',
  tip: 'Bitrix24 дээрх огнооны талбаруудаас уншина. Сурагчид очих сануулгыг Bitrix24-ийн роботууд илгээнэ.',
  buckets: { late: 'Хугацаа хэтэрсэн', today: 'Өнөөдөр', tomorrow: 'Маргааш', week: 'Энэ 7 хоногт', later: 'Дараа нь' },
  kinds: { interview: 'Ярилцлага', payment: 'Төлбөр', documents: 'Материал', travel: 'Нислэг, байр', class: 'Хичээл, шалгалт', expiry: 'Бичиг баримтын хугацаа' },
  all: 'Бүгд', range: 'Хугацаа', team: 'Баг',
  ranges: [{ value: '14', label: '2 долоо хоног' }, { value: '30', label: '30 хоног' }, { value: '60', label: '60 хоног' }],
  empty: 'Ойрын хугацаанд болох зүйл алга', emptyHint: 'Огноо Bitrix24-ийн картад бөглөгдсөн үед энд гарна.',
  lateBy: (d) => `${d} хоног хэтэрсэн`, inDays: (d) => `${d} хоногийн дараа`, today: 'Өнөөдөр', tomorrow: 'Маргааш',
  expires: 'Хугацаа дуусна', expired: 'Хугацаа дууссан', validUntil: 'Хүчинтэй хугацаа',
  colDate: 'Огноо', colWhat: 'Юу болох', colStudent: 'Сурагч', colOwner: 'Хариуцагч', colStage: 'Шат',
  showMore: (n) => `Дахиад ${n} харах`,
  fold: (n) => `Ойрын 7 хоногийн хуваарь · ${n}`, foldHint: 'Ярилцлага, төлбөр, материалын хугацаа', seeAll: 'Бүх хуваарийг харах',
  colSoon: 'Ойрын 3 хоногт', soonHint: 'Хугацаа хэтэрсэн, эсвэл 3 хоногийн дотор болох ярилцлага, төлбөр, материалын хугацаа',
  journeyTitle: 'Сурагчид хаана явна',
  journeySub: 'Сурагч бүр хамгийн хол хүрсэн шатандаа нэг удаа тоологдоно. Мөр дээр дарж багийг нээнэ.',
  steps: { consult: 'Зөвлөгөө, гэрээ', school: 'Сургууль', visa: 'Виз', going: 'Явах бэлтгэл', korea: 'Солонгост', training: 'Сургалтад' },
  stepHints: {
    consult: 'Гэрээ баталгаажих хүртэл', school: 'Материал, онлайн бүртгэл, ярилцлага, хариу, төлбөр', visa: 'Виз мэдүүлэх, гарах (Сөүлд: виз солих)',
    going: 'Нислэг, сим карт, тосох үйлчилгээ', korea: 'Солонгост сурч байгаа', training: 'Монгол дахь сургалтын түвшинд',
  },
  expirySetupTitle: 'Паспорт, дансны хуулгын хугацаа',
  expirySetup: 'Bitrix24-д «Паспортын хүчинтэй хугацаа» (харилцагч дээр) эсвэл «Дансны хуулгын огноо» гэсэн огнооны талбар нэмбэл энд автоматаар гарч, дуусахаас 7 ба 3 хоногийн өмнө анхааруулна.',
  views: { list: 'Жагсаалт', month: 'Сар', week: '7 хоног', days3: '3 хоног' }, todayBtn: 'Өнөөдөр', allDay: 'Өдөржин',
  hours: 'Ажлын цаг', hoursTitle: (r) => `Ажлын цаг: ${r}`, hoursHint: (n) => `Өөрчлөлт зөвхөн энэ 7 хоногт хамаарна. Сурагчид энэ цагт ${n} минутын уулзалт апп-аас захиална.`, hoursDefault: (kr) => `Бусад 7 хоногт ${kr ? 'Сөүлийн' : 'Улаанбаатарын'} оффисын цагаар. Админ «Дүрэм» дээр солино.`, meetingLocation: 'Уулзах газар (бүх 7 хоногт)', meetingLocationHint: 'Оффис, 3 давхар эсвэл https://meet.google.com/…', changed: 'Өөрчилсөн', resetWeek: 'Үндсэн цаг руу буцаах',
  weekdays: ['Ням', 'Даваа', 'Мягмар', 'Лхагва', 'Пүрэв', 'Баасан', 'Бямба'], closed: 'Амарна',
  addTitle: 'Хуанлид нэмэх', editTitle: 'Засах', kindsMine: { meeting: 'Уулзалт', busy: 'Завгүй', note: 'Тэмдэглэл' },
  fTitle: 'Гарчиг', fNote: 'Тайлбар', fLocation: 'Хаана (өрөө эсвэл видео холбоос)', fStudentNote: 'Сурагчийн бичсэн', save: 'Хадгалах', cancel: 'Болих', remove: 'Цуцлах',
  removeAsk: (n) => `«${n}» цуцлах уу?`, removeYes: 'Тийм, цуцлах', keep: 'Үгүй, үлдээх', removeNote: 'Хуваариас устна. Буцаах боломжгүй.', removeMeetingNote: 'Хуваариас устаж, сурагчид мэдэгдэл очно. Буцаах боломжгүй.',
  meetingWith: (n) => `Уулзалт: ${n}`, removeMeetingHint: 'Цуцлах эсвэл цагийг өөрчлөхөд сурагчид мэдэгдэл очно.', readOnly: 'Та зөвхөн харах эрхтэй.',
};

const en: CalText = {
  nav: 'Calendar', title: 'Coming up',
  sub: 'Interviews, payment and document deadlines, flights. Soonest first. Click a student to open their card.',
  tip: 'Read from the date fields in Bitrix24. Reminders to students are sent by Bitrix24 robots.',
  buckets: { late: 'Overdue', today: 'Today', tomorrow: 'Tomorrow', week: 'This week', later: 'Later' },
  kinds: { interview: 'Interviews', payment: 'Payments', documents: 'Documents', travel: 'Flights and dorms', class: 'Classes and tests', expiry: 'Expiring documents' },
  all: 'All', range: 'Range', team: 'Team',
  ranges: [{ value: '14', label: '2 weeks' }, { value: '30', label: '30 days' }, { value: '60', label: '60 days' }],
  empty: 'Nothing coming up', emptyHint: 'Dates show here once they are filled in on the Bitrix24 card.',
  lateBy: (d) => `${d} day${d === 1 ? '' : 's'} overdue`, inDays: (d) => `in ${d} days`, today: 'Today', tomorrow: 'Tomorrow',
  expires: 'Expires', expired: 'Expired', validUntil: 'Valid until',
  colDate: 'Date', colWhat: 'What', colStudent: 'Student', colOwner: 'Owner', colStage: 'Stage',
  showMore: (n) => `Show ${n} more`,
  fold: (n) => `Next 7 days · ${n}`, foldHint: 'Interviews, payments, document deadlines', seeAll: 'See the whole calendar',
  colSoon: 'Due in 3 days', soonHint: 'Overdue, or interviews, payments and document deadlines in the next 3 days',
  journeyTitle: 'Where students are',
  journeySub: 'Each student counts once, at the furthest step they have reached. Click a row to open that team.',
  steps: { consult: 'Consultation', school: 'School', visa: 'Visa', going: 'Departure', korea: 'In Korea', training: 'In training' },
  stepHints: {
    consult: 'Until the contract is confirmed', school: 'Documents, online application, interview, result, tuition', visa: 'Visa application and result (Seoul: visa change)',
    going: 'Flight, SIM card, airport pick-up', korea: 'Studying in Korea', training: 'In a training-centre level in Mongolia',
  },
  expirySetupTitle: 'Passport and bank statement dates',
  expirySetup: 'Add a date field called “Паспортын хүчинтэй хугацаа” (on the contact) or “Дансны хуулгын огноо” in Bitrix24, and it shows here by itself, with a warning 7 and 3 days before it runs out.',
  views: { list: 'List', month: 'Month', week: 'Week', days3: '3 days' }, todayBtn: 'Today', allDay: 'All day',
  hours: 'Working hours', hoursTitle: (r) => `Working hours: ${r}`, hoursHint: (n) => `Changes apply to this week only. Students book ${n}-minute meetings in the app inside these hours.`, hoursDefault: (kr) => `Other weeks follow the ${kr ? 'Seoul' : 'Ulaanbaatar'} office’s hours. An admin changes them in Rules.`, meetingLocation: 'Where you meet (every week)', meetingLocationHint: 'Office, 3rd floor, or https://meet.google.com/…', changed: 'Changed', resetWeek: 'Back to default hours',
  weekdays: ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'], closed: 'Off',
  addTitle: 'Add to calendar', editTitle: 'Edit', kindsMine: { meeting: 'Meeting', busy: 'Busy', note: 'Note' },
  fTitle: 'Title', fNote: 'Note', fLocation: 'Where (room or video link)', fStudentNote: 'From the student', save: 'Save', cancel: 'Cancel', remove: 'Cancel event',
  removeAsk: (n) => `Cancel “${n}”?`, removeYes: 'Yes, cancel it', keep: 'No, keep it', removeNote: 'It leaves the calendar. This can’t be undone.', removeMeetingNote: 'It leaves the calendar and the student is notified. This can’t be undone.',
  meetingWith: (n) => `Meeting: ${n}`, removeMeetingHint: 'The student is notified when you cancel or move it.', readOnly: 'You can only view.',
};

const ko: CalText = {
  nav: '일정', title: '다가오는 일정',
  sub: '면접, 납부·서류 마감, 출국. 가까운 순서. 학생을 누르면 카드가 열립니다.',
  tip: 'Bitrix24 날짜 필드에서 읽습니다. 학생 알림은 Bitrix24 로봇이 보냅니다.',
  buckets: { late: '기한 지남', today: '오늘', tomorrow: '내일', week: '이번 주', later: '그 후' },
  kinds: { interview: '면접', payment: '납부', documents: '서류', travel: '출국·기숙사', class: '수업·시험', expiry: '서류 유효기간' },
  all: '전체', range: '기간', team: '팀',
  ranges: [{ value: '14', label: '2주' }, { value: '30', label: '30일' }, { value: '60', label: '60일' }],
  empty: '다가오는 일정이 없습니다', emptyHint: 'Bitrix24 카드에 날짜를 입력하면 여기에 표시됩니다.',
  lateBy: (d) => `${d}일 지남`, inDays: (d) => `${d}일 후`, today: '오늘', tomorrow: '내일',
  expires: '만료 예정', expired: '만료됨', validUntil: '유효기간',
  colDate: '날짜', colWhat: '내용', colStudent: '학생', colOwner: '담당자', colStage: '단계',
  showMore: (n) => `${n}개 더 보기`,
  fold: (n) => `7일 이내 일정 · ${n}`, foldHint: '면접, 납부, 서류 마감', seeAll: '전체 일정 보기',
  colSoon: '3일 이내', soonHint: '기한이 지났거나 3일 안에 있는 면접·납부·서류 마감',
  journeyTitle: '학생 진행 현황',
  journeySub: '학생은 가장 멀리 간 단계에서 한 번만 셉니다. 행을 누르면 그 팀이 열립니다.',
  steps: { consult: '상담·계약', school: '학교 지원', visa: '비자', going: '출국 준비', korea: '한국 체류', training: '어학원' },
  stepHints: {
    consult: '계약 확정 전까지', school: '서류, 온라인 접수, 면접, 결과, 등록금', visa: '비자 신청·발급 (서울: 비자 변경)',
    going: '항공권, 유심, 공항 픽업', korea: '한국에서 수학 중', training: '몽골 어학원 레벨 수강 중',
  },
  expirySetupTitle: '여권·잔고증명서 유효기간',
  expirySetup: 'Bitrix24에 “Паспортын хүчинтэй хугацаа”(연락처) 또는 “Дансны хуулгын огноо” 날짜 필드를 추가하면 여기에 자동으로 표시되고 만료 7일, 3일 전에 경고합니다.',
  views: { list: '목록', month: '월', week: '주', days3: '3일' }, todayBtn: '오늘', allDay: '종일',
  hours: '근무 시간', hoursTitle: (r) => `근무 시간: ${r}`, hoursHint: (n) => `변경은 이번 주에만 적용됩니다. 학생은 이 시간 안에서 앱으로 ${n}분 상담을 예약합니다.`, hoursDefault: (kr) => `다른 주는 ${kr ? '서울' : '울란바토르'} 사무실 시간을 따릅니다. 관리자가 규칙에서 바꿉니다.`, meetingLocation: '상담 장소 (매주 동일)', meetingLocationHint: '사무실 3층 또는 https://meet.google.com/…', changed: '변경됨', resetWeek: '기본 시간으로',
  weekdays: ['일', '월', '화', '수', '목', '금', '토'], closed: '휴무',
  addTitle: '일정 추가', editTitle: '수정', kindsMine: { meeting: '상담', busy: '바쁨', note: '메모' },
  fTitle: '제목', fNote: '메모', fLocation: '장소 (방 또는 화상 링크)', fStudentNote: '학생 메모', save: '저장', cancel: '닫기', remove: '일정 취소',
  removeAsk: (n) => `“${n}” 일정을 취소할까요?`, removeYes: '네, 취소합니다', keep: '아니요, 유지', removeNote: '캘린더에서 삭제되며 되돌릴 수 없습니다.', removeMeetingNote: '캘린더에서 삭제되고 학생에게 알림이 갑니다. 되돌릴 수 없습니다.',
  meetingWith: (n) => `상담: ${n}`, removeMeetingHint: '취소하거나 옮기면 학생에게 알림이 갑니다.', readOnly: '보기 전용입니다.',
};

const ALL = { mn, en, ko };
export const useCal = () => ALL[useT().lang];
