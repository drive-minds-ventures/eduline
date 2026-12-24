// Words for the staff task board (Даалгавар).
import { useT } from './i18n';
import type { Due, Status, View } from './tasks';

interface TaskText {
  nav: string; help: string; add: string; addFor: string; quick: string; quickHint: string;
  views: Record<View, string>; waiting: (n: number) => string; nobody: string; cols: Record<'title' | 'student' | 'who' | 'due' | 'status', string>;
  board: string; table: string; status: Record<Status, string>;
  start: string; finish: string; take: string; reopen: string;
  empty: Record<Status, string>; none: string; noneHint: string; noMatch: string; clear: string;
  filter: string; find: string; anyone: string; due: Record<Due, string>; urgentOnly: string; oldDone: string; cut: string;
  team: string; allTeams: string;
  late: (n: number) => string; today: string; tomorrow: string; noDay: string; urgent: string; unread: string;
  title: string; titleHint: string; who: string; me: string; wholeTeam: (team: string) => string; noTeam: string; when: string; more: string;
  note: string; urgentLabel: string; student: string; studentHint: string; studentNone: string; removeStudent: string; openStudent: string;
  create: string; save: string; remove: string; removeSure: string; readOnly: string;
  history: string; comment: string; send: string;
  event: (kind: string, body: string) => string; news: (kind: string, by: string, title: string, body: string) => string;
  giver: string; created: string; saved: string; failed: string; gone: string;
  reminders: string; remindersHint: string; showAll: (n: number) => string; fold: string; tick: string;
  home: string; cardButton: string; cardOpen: (n: number) => string;
}

const st = { mn: { todo: 'Хийх', doing: 'Хийж байна', done: 'Дууссан' }, en: { todo: 'To do', doing: 'Doing', done: 'Done' }, ko: { todo: '할 일', doing: '진행 중', done: '완료' } };

const mn: TaskText = {
  nav: 'Даалгавар', help: 'Өөртөө болон хамт олондоо ажил өгч, хаана явааг нь харна. Картыг дараагийн багана руу чирж, эсвэл товчийг нь дарж урагшлуулна.',
  add: 'Шинэ даалгавар', addFor: 'Энэ сурагчийн талаар даалгавар өгөх', quick: 'Өөртөө даалгавар нэмэх', quickHint: 'Бичээд Enter дарна',
  views: { mine: 'Надад', given: 'Миний өгсөн', team: 'Багийн' }, waiting: (n) => `${n} даалгаврыг хэн ч аваагүй байна`,
  nobody: 'Хэн ч аваагүй', cols: { title: 'Даалгавар', student: 'Сурагч', who: 'Хийх хүн', due: 'Хугацаа', status: 'Төлөв' },
  board: 'Самбар', table: 'Хүснэгт', status: st.mn,
  start: 'Эхлэх', finish: 'Дууссан', take: 'Би хийе', reopen: 'Дахин нээх',
  empty: { todo: 'Хийх даалгавар алга', doing: 'Эхэлсэн даалгавар энд орно', done: 'Дууссан даалгавар энд 14 хоног харагдана' },
  none: 'Даалгавар алга', noneHint: '«Шинэ даалгавар» дарж эхнийхийг нэмнэ үү.', noMatch: 'Шүүлтүүрт таарах даалгавар алга', clear: 'Шүүлтүүр арилгах',
  filter: 'Шүүх', find: 'Даалгавар хайх', anyone: 'Бүх хүн', due: { all: 'Бүх хугацаа', late: 'Хоцорсон', today: 'Өнөөдөр хүртэл', week: '7 хоногт', none: 'Хугацаагүй' },
  urgentOnly: 'Зөвхөн яаралтай', oldDone: 'Хуучин дууссаныг харуулах', cut: 'Эхний 500 даалгавар харагдаж байна. Шүүлтүүр ашиглана уу.',
  team: 'Баг', allTeams: 'Бүх баг',
  late: (n) => `${n} хоног хоцорсон`, today: 'Өнөөдөр', tomorrow: 'Маргааш', noDay: 'Хугацаагүй', urgent: 'Яаралтай', unread: 'Шинэ зүйлтэй',
  title: 'Юу хийх вэ?', titleHint: 'Жишээ: Батын дипломыг орчуулах', who: 'Хэн хийх вэ?', me: 'Би өөрөө', wholeTeam: (x) => `${x}: хэн нэг нь`, noTeam: 'Баггүй', when: 'Хэзээ дуусгах вэ?', more: 'Тайлбар, сурагч, яаралтай эсэх',
  note: 'Тайлбар', urgentLabel: 'Яаралтай', student: 'Сурагч', studentHint: 'Нэр эсвэл утсаар хайх', studentNone: 'Олдсонгүй', removeStudent: 'Сурагчийг хасах', openStudent: 'Сурагчийн картыг нээх',
  create: 'Даалгавар өгөх', save: 'Хадгалах', remove: 'Устгах', removeSure: 'Дахин дарж устгана', readOnly: 'Энэ даалгаврыг өгсөн, хийж буй хүн эсвэл багийн менежер өөрчилнө. Та сэтгэгдэл бичиж болно.',
  history: 'Сэтгэгдэл, түүх', comment: 'Сэтгэгдэл бичих', send: 'Илгээх',
  event: (k, b) => (k === 'created' ? 'даалгавар үүсгэлээ' : k === 'assigned' ? (b ? `${b}-д шилжүүллээ` : 'багт шилжүүллээ') : k === 'status' ? `«${st.mn[b as Status] || b}» болголоо` : k === 'edited' ? 'мэдээллийг нь өөрчиллөө' : b),
  news: (k, by, x, b) => (k === 'created' || k === 'assigned' ? `${by} даалгавар өглөө: ${x}` : k === 'comment' ? `${by} сэтгэгдэл бичлээ (${x}): ${b}` : `${by}: ${x} → ${st.mn[b as Status] || b}`),
  giver: 'Өгсөн', created: 'Даалгавар нэмэгдлээ', saved: 'Хадгалагдлаа', failed: 'Хадгалж чадсангүй. Дахин оролдоно уу.', gone: 'Энэ даалгавар устсан эсвэл танд нээлттэй биш байна.',
  reminders: 'Автомат сануулга', remindersHint: 'Систем сурагчийн явцаас өөрөө үүсгэсэн', showAll: (n) => `Бүгдийг харах (${n})`, fold: 'Хураах', tick: 'Хийсэн гэж тэмдэглэх',
  home: 'Танд өгсөн даалгавар', cardButton: 'Даалгавар өгөх', cardOpen: (n) => `${n} нээлттэй даалгавар`,
};

const en: TaskText = {
  nav: 'Tasks', help: 'Give yourself or a colleague a job and see where it stands. Drag a card to the next column, or press its button.',
  add: 'New task', addFor: 'Give a task about this student', quick: 'Add a task for yourself', quickHint: 'Type and press Enter',
  views: { mine: 'For me', given: 'I gave', team: 'Team' }, waiting: (n) => (n === 1 ? 'Nobody has taken 1 task yet' : `Nobody has taken ${n} tasks yet`),
  nobody: 'Nobody yet', cols: { title: 'Task', student: 'Student', who: 'Person', due: 'Due', status: 'Status' },
  board: 'Board', table: 'Table', status: st.en,
  start: 'Start', finish: 'Done', take: 'I’ll do it', reopen: 'Reopen',
  empty: { todo: 'Nothing to do', doing: 'Tasks you start go here', done: 'Finished tasks stay here for 14 days' },
  none: 'No tasks', noneHint: 'Press “New task” to add the first one.', noMatch: 'No task matches the filters', clear: 'Clear filters',
  filter: 'Filter', find: 'Find a task', anyone: 'Everyone', due: { all: 'Any day', late: 'Late', today: 'Due by today', week: 'Due in 7 days', none: 'No day set' },
  urgentOnly: 'Urgent only', oldDone: 'Show older finished tasks', cut: 'Showing the first 500 tasks. Use the filters.',
  team: 'Team', allTeams: 'All teams',
  late: (n) => (n === 1 ? '1 day late' : `${n} days late`), today: 'Today', tomorrow: 'Tomorrow', noDay: 'No day', urgent: 'Urgent', unread: 'Something new',
  title: 'What needs doing?', titleHint: 'Example: Translate Bat’s diploma', who: 'Who does it?', me: 'Me', wholeTeam: (x) => `${x}: anyone`, noTeam: 'No team', when: 'Done by when?', more: 'Details, student, urgent',
  note: 'Details', urgentLabel: 'Urgent', student: 'Student', studentHint: 'Search by name or phone', studentNone: 'Nothing found', removeStudent: 'Take the student off', openStudent: 'Open the student’s card',
  create: 'Give the task', save: 'Save', remove: 'Delete', removeSure: 'Press again to delete', readOnly: 'Only the person who gave it, the person doing it or the team’s manager can change this task. You can comment.',
  history: 'Comments and history', comment: 'Write a comment', send: 'Send',
  event: (k, b) => (k === 'created' ? 'added the task' : k === 'assigned' ? (b ? `gave it to ${b}` : 'gave it to the team') : k === 'status' ? `moved it to “${st.en[b as Status] || b}”` : k === 'edited' ? 'changed the details' : b),
  news: (k, by, x, b) => (k === 'created' || k === 'assigned' ? `${by} gave a task: ${x}` : k === 'comment' ? `${by} commented (${x}): ${b}` : `${by}: ${x} → ${st.en[b as Status] || b}`),
  giver: 'Given by', created: 'Task added', saved: 'Saved', failed: 'Couldn’t save. Please try again.', gone: 'This task was deleted, or isn’t open to you.',
  reminders: 'Automatic reminders', remindersHint: 'Made by the system from your students’ progress', showAll: (n) => `Show all (${n})`, fold: 'Show less', tick: 'Mark as done',
  home: 'Tasks for you', cardButton: 'Give a task', cardOpen: (n) => (n === 1 ? '1 open task' : `${n} open tasks`),
};

const ko: TaskText = {
  nav: '업무', help: '나 또는 동료에게 할 일을 주고 진행 상황을 봅니다. 카드를 다음 칸으로 끌거나 버튼을 누르세요.',
  add: '새 업무', addFor: '이 학생에 대한 업무 주기', quick: '내 업무 추가', quickHint: '입력하고 Enter를 누르세요',
  views: { mine: '내 업무', given: '내가 준 업무', team: '팀 업무' }, waiting: (n) => `아직 아무도 맡지 않은 업무 ${n}개`,
  nobody: '담당자 없음', cols: { title: '업무', student: '학생', who: '담당자', due: '기한', status: '상태' },
  board: '보드', table: '표', status: st.ko,
  start: '시작', finish: '완료', take: '제가 할게요', reopen: '다시 열기',
  empty: { todo: '할 일이 없습니다', doing: '시작한 업무가 여기에 옵니다', done: '완료한 업무는 14일 동안 보입니다' },
  none: '업무가 없습니다', noneHint: '“새 업무”를 눌러 첫 업무를 추가하세요.', noMatch: '필터에 맞는 업무가 없습니다', clear: '필터 지우기',
  filter: '필터', find: '업무 찾기', anyone: '모든 사람', due: { all: '모든 기한', late: '기한 지남', today: '오늘까지', week: '7일 이내', none: '기한 없음' },
  urgentOnly: '긴급만', oldDone: '이전 완료 업무 보기', cut: '처음 500개만 표시됩니다. 필터를 사용하세요.',
  team: '팀', allTeams: '모든 팀',
  late: (n) => `${n}일 지남`, today: '오늘', tomorrow: '내일', noDay: '기한 없음', urgent: '긴급', unread: '새 소식',
  title: '무엇을 해야 하나요?', titleHint: '예: 바트 졸업증명서 번역', who: '누가 하나요?', me: '나', wholeTeam: (x) => `${x}: 누구나`, noTeam: '팀 없음', when: '언제까지 하나요?', more: '설명, 학생, 긴급 여부',
  note: '설명', urgentLabel: '긴급', student: '학생', studentHint: '이름 또는 전화번호로 검색', studentNone: '결과 없음', removeStudent: '학생 빼기', openStudent: '학생 카드 열기',
  create: '업무 주기', save: '저장', remove: '삭제', removeSure: '한 번 더 누르면 삭제됩니다', readOnly: '업무를 준 사람, 맡은 사람 또는 팀 매니저만 수정할 수 있습니다. 댓글은 쓸 수 있습니다.',
  history: '댓글과 기록', comment: '댓글 쓰기', send: '보내기',
  event: (k, b) => (k === 'created' ? '업무 추가' : k === 'assigned' ? (b ? `${b}에게 넘김` : '팀에 넘김') : k === 'status' ? `“${st.ko[b as Status] || b}”(으)로 변경` : k === 'edited' ? '내용 수정' : b),
  news: (k, by, x, b) => (k === 'created' || k === 'assigned' ? `${by} 님이 업무를 주었습니다: ${x}` : k === 'comment' ? `${by} 님의 댓글 (${x}): ${b}` : `${by}: ${x} → ${st.ko[b as Status] || b}`),
  giver: '준 사람', created: '업무가 추가되었습니다', saved: '저장되었습니다', failed: '저장하지 못했습니다. 다시 시도해 주세요.', gone: '삭제되었거나 볼 수 없는 업무입니다.',
  reminders: '자동 알림', remindersHint: '학생 진행 상황에 따라 시스템이 만든 알림', showAll: (n) => `모두 보기 (${n})`, fold: '접기', tick: '완료로 표시',
  home: '나에게 온 업무', cardButton: '업무 주기', cardOpen: (n) => `진행 중 업무 ${n}개`,
};

const ALL = { mn, en, ko };
export const useTaskT = (): TaskText => ALL[useT().lang];
