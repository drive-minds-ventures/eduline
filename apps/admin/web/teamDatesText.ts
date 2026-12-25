// Words for the dates a team shares (components/TeamDates.tsx): on the calendar and on the student's card.
import { useT } from './i18n';

const mn = {
  add: 'Огноо нэмэх', title: 'Багийн хуваарь', edit: 'Огноог засах',
  kinds: { interview: 'Ярилцлага', exam: 'Шалгалт', result: 'Хариу', tuition: 'Сургалтын төлбөр', other: 'Бусад' } as Record<string, string>,
  what: 'Юу болох вэ?', day: 'Өдөр', time: 'Цаг (заавал биш)', school: 'Сургууль', note: 'Тэмдэглэл', name: 'Гарчиг', team: 'Аль багт?',
  who: (n: string) => `${n} сурагчид`, teamSees: 'Багийнхан тань хуанлидаа харна. Сурагчид харагдахгүй.', about: 'Сургууль эсвэл гарчгийн аль нэгийг бичнэ үү.', needDay: 'Өдрөө сонгоно уу.',
  save: 'Хадгалах', saved: 'Хуваарьт орлоо', cancel: 'Болих', remove: 'Устгах', removeAsk: 'Багийн хуанлиас устгах уу?', removeYes: 'Тийм, устгах', removed: 'Устгалаа',
  colleague: 'хамт олны сурагч', by: (n: string) => `${n} нэмсэн`, none: 'Ярилцлага, шалгалт, хариу, төлбөрийн өдрийг энд нэмнэ.', readOnly: 'Нэмсэн хүн, сурагчийн зөвлөх эсвэл менежер засна.',
};
const en: typeof mn = {
  add: 'Add a date', title: 'Team dates', edit: 'Change the date',
  kinds: { interview: 'Interview', exam: 'Exam', result: 'Result', tuition: 'Tuition', other: 'Other' },
  what: 'What is it?', day: 'Day', time: 'Time (optional)', school: 'School', note: 'Note', name: 'Title', team: 'Which team?',
  who: (n) => `For ${n}`, teamSees: 'Your team sees it on their calendar. Students don’t.', about: 'Enter a school or a title.', needDay: 'Choose the day.',
  save: 'Save', saved: 'Added to the calendar', cancel: 'Cancel', remove: 'Delete', removeAsk: 'Delete it from the team’s calendar?', removeYes: 'Yes, delete', removed: 'Deleted',
  colleague: 'a colleague’s student', by: (n) => `added by ${n}`, none: 'Add interview, exam, result and tuition days here.', readOnly: 'Whoever added it, the student’s consultant or a manager can change it.',
};
const ko: typeof mn = {
  add: '날짜 추가', title: '팀 일정', edit: '날짜 수정',
  kinds: { interview: '면접', exam: '시험', result: '결과', tuition: '등록금', other: '기타' },
  what: '무슨 일정인가요?', day: '날짜', time: '시간 (선택)', school: '학교', note: '메모', name: '제목', team: '어느 팀?',
  who: (n) => `${n} 학생`, teamSees: '팀원이 캘린더에서 봅니다. 학생에게는 보이지 않습니다.', about: '학교나 제목을 입력하세요.', needDay: '날짜를 선택하세요.',
  save: '저장', saved: '일정에 추가했습니다', cancel: '취소', remove: '삭제', removeAsk: '팀 캘린더에서 삭제할까요?', removeYes: '네, 삭제', removed: '삭제했습니다',
  colleague: '동료의 학생', by: (n) => `${n} 추가`, none: '면접, 시험, 결과, 등록금 날짜를 여기에 추가하세요.', readOnly: '추가한 사람, 담당 상담사, 매니저가 수정할 수 있습니다.',
};
const ALL = { mn, en, ko };
export type TeamDatesText = typeof mn;
export const useTeamDatesText = () => ALL[useT().lang];
