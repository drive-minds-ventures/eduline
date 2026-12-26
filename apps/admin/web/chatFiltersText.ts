// Words for the filters over the student chats (components/chat/ChatFilters.tsx).
import { useT } from './i18n';

const mn = {
  label: 'Чат шүүх',
  all: 'Бүгд', unread: 'Уншаагүй', none: 'Сургууль сонгоогүй', picked: 'Сургууль сонгосон',
  noneShort: 'Сургуульгүй', pickedShort: 'Сургуультай', // for the narrow window
  filter: 'Шүүлтүүр',
  chosen: 'Сонгосон шүүлтүүр',
  remove: (what: string) => `${what}: хасах`,
  clear: 'Цэвэрлэх',
  show: 'Чатуудыг харах',
  close: 'Шүүлтүүрийг хаах',
  program: 'Хөтөлбөр', everyProgram: 'Бүх хөтөлбөр',
  school: 'Сургууль', findSchool: 'Сургуулийн нэрээр хайх', noSchool: 'Ийм сургууль сонгосон сурагч алга',
  more: (n: number) => `Өөр ${n} сургууль бий. Нэрээр нь хайгаарай.`,
  before: 'Гэрээний өмнө', after: 'Гэрээний дараа',
  allBefore: 'Гэрээний өмнөх бүх сурагч', allAfter: 'Гэрээний дараах бүх сурагч',
  nobody: 'Энд сурагч алга',
  chats: (n: number) => `${n} чат`,
  off: 'Үе шат, сургуулиар шүүх боломж одоогоор алга. Чатууд хэвийн харагдана.',
  failed: 'Шүүлтүүр ачаалсангүй.', retry: 'Дахин оролдох',
  saveAs: 'Өдөр бүр хэрэглэдэг бол нэр өгөөд хадгална уу',
  name: 'Шүүлтүүрийн нэр', nameEg: 'Жишээ: Ярилцлага хүлээж буй',
  save: 'Хадгалах', mine: 'Миний шүүлтүүр',
  forget: (name: string) => `«${name}» шүүлтүүрийг устгах`,
};

export type ChatFiltersText = typeof mn;

const en: ChatFiltersText = {
  label: 'Filter chats',
  all: 'All', unread: 'Unread', none: 'No school yet', picked: 'School picked', noneShort: 'No school yet', pickedShort: 'School picked',
  filter: 'Filter',
  chosen: 'Chosen filters',
  remove: (what) => `Remove ${what}`,
  clear: 'Clear',
  show: 'Show chats',
  close: 'Close the filter',
  program: 'Programme', everyProgram: 'All programmes',
  school: 'School', findSchool: 'Find a school by name', noSchool: 'No student has picked a school like this',
  more: (n) => `${n} more schools. Search by name.`,
  before: 'Before the contract', after: 'After the contract',
  allBefore: 'Everyone before the contract', allAfter: 'Everyone after the contract',
  nobody: 'No students here',
  chats: (n) => `${n} ${n === 1 ? 'chat' : 'chats'}`,
  off: 'Filtering by stage and school isn’t available right now. Your chats are listed as usual.',
  failed: 'The filters didn’t load.', retry: 'Try again',
  saveAs: 'Use this every day? Give it a name and save it',
  name: 'Name of the filter', nameEg: 'For example: Waiting for interview',
  save: 'Save', mine: 'My filters',
  forget: (name) => `Delete the filter “${name}”`,
};

const ko: ChatFiltersText = {
  label: '채팅 필터',
  all: '전체', unread: '안 읽음', none: '학교 미선택', picked: '학교 선택함', noneShort: '학교 미선택', pickedShort: '학교 선택함',
  filter: '필터',
  chosen: '선택한 필터',
  remove: (what) => `${what} 해제`,
  clear: '초기화',
  show: '채팅 보기',
  close: '필터 닫기',
  program: '프로그램', everyProgram: '모든 프로그램',
  school: '학교', findSchool: '학교 이름으로 찾기', noSchool: '이 학교를 선택한 학생이 없습니다',
  more: (n) => `학교가 ${n}곳 더 있습니다. 이름으로 찾아보세요.`,
  before: '계약 전', after: '계약 후',
  allBefore: '계약 전 학생 전체', allAfter: '계약 후 학생 전체',
  nobody: '학생이 없습니다',
  chats: (n) => `채팅 ${n}개`,
  off: '지금은 단계와 학교로 필터링할 수 없습니다. 채팅은 평소처럼 표시됩니다.',
  failed: '필터를 불러오지 못했습니다.', retry: '다시 시도',
  saveAs: '매일 사용한다면 이름을 붙여 저장하세요',
  name: '필터 이름', nameEg: '예: 면접 대기 중',
  save: '저장', mine: '내 필터',
  forget: (name) => `“${name}” 필터 삭제`,
};

export const chatFiltersDicts = { mn, en, ko };
export function useChatFiltersT(): ChatFiltersText {
  return chatFiltersDicts[useT().lang];
}
