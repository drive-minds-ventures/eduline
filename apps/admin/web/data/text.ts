// Words for what each person sets up on tables, lists, the calendar, reports and the student card.
import { useT, type Lang } from '../i18n';
import type { ExtraLine, RuleOp, Tint } from '../prefs/data';
import type { SectionId } from './cardMine';

const mn = {
  up: 'Дээш зөөх', down: 'Доош зөөх', left: 'Зүүн тийш зөөх', right: 'Баруун тийш зөөх', del: 'Устгах', done: 'Болсон', edit: 'Засах', save: 'Хадгалах', cancel: 'Болих', choose: 'Сонгох…', rename: 'Нэр солих', newName: 'Шинэ нэр',
  options: 'Сонголт', colour: 'Өнгө', icon: 'Дүрс', takeOff: 'Хасах', preview: 'Ингэж харагдана', lastUsed: 'Сүүлд үзсэн', onlyYou: 'Зөвхөн танд харагдана',
  tints: { green: 'Ногоон', yellow: 'Шар', red: 'Улаан', blue: 'Цэнхэр', purple: 'Нил ягаан', grey: 'Саарал' } as Record<Tint, string>,
  // marks
  star: 'Одоор тэмдэглэх', unstar: 'Одыг авах', starred: 'Одтой', tagsFor: 'Шошго наах', tagName: 'Шошгоны нэр', tagNew: 'Шинэ шошго', tagNewPh: 'Шинэ шошгоны нэр', tagAdd: 'Шошго нэмэх', tagDeleteSure: 'Бүх сурагчаас хасагдана.', markFilter: 'Од, шошгоор шүүх',
  myNote: 'Миний тэмдэглэл', notePh: 'Энэ сурагчийн талаар өөртөө сануулах зүйл', noteFull: 'Тэмдэглэл хэт олон болжээ. Хуучин тэмдэглэлээ устгаад дахин оролдоно уу.', pinSide: 'Хажуугийн цэсэнд тогтоох', unpinSide: 'Хажуугийн цэснээс авах',
  // remember
  keptOn: 'Өмнө сонгосон шүүлтүүр асаалттай байна', keptClear: 'Шүүлтүүрийг арилгах', keepTitle: 'Сүүлийн сонголт', keep: 'Шүүлтүүрийг минь санах', keepHint: 'Шүүлтүүр, эрэмбэ, нээлттэй хэсгүүд дараагийн удаа хэвээрээ байна. Хайсан үгийг санахгүй.',
  keptN: (n: number) => `${n} сонголт санасан байна`, keptNone: 'Одоогоор санасан зүйл алга', forgetAll: 'Бүгдийг мартах',
  // spreadsheet
  viewGone: 'Энэ харагдац устсан эсвэл өөр багийнх байна.', viewMenu: 'Харагдацын сонголт', openFirst: 'Хүснэгтийг үүгээр эхлүүлэх', notFirst: 'Эхэлж нээхийг болиулах', onTop: 'Жагсаалтын дээр тогтоох', offTop: 'Дээрээс нь буулгах', iconColour: 'Дүрс, өнгө сонгох', usualIcon: 'Анхны дүрсэнд буцаах',
  sheetLook: 'Хүснэгтийн харагдац', moreInPanel: 'Бүх тохиргоог нээх', stripes: 'Мөрүүдийг судалтай болгох', lines: 'Зураас', lineKinds: { rows: 'Мөрийн хооронд', all: 'Бүх нүдэнд', none: 'Зураасгүй' }, namePictures: 'Нэрийн өмнөх дүрс', rowNumbers: 'Мөрийн дугаар',
  freeze: 'Байрандаа үлдэх багана', freezeHint: 'Хажуу тийш гүйлгэхэд нэрийн дараах хэдэн багана хөдлөхгүй байх',
  firstView: (team: string) => `${team}: хүснэгт аль харагдацаар нээгдэх вэ`, usualView: 'Багийн ердийн харагдац',
  // colour rules
  rulesTitle: 'Өнгөний дүрэм', rulesShort: 'Нөхцөл таарсан мөр, нүдийг өнгөөр ялгана', rulesOpen: 'Дүрэм тохируулах', rulesHint: 'Жишээ нь: «Утас хоосон бол мөрийг шараар будах». Эхэнд байгаа дүрэм түрүүлж үйлчилнэ. Хугацаа хэтэрсэн, татгалзсан зэрэг улаан тэмдэг хэвээрээ байна.',
  ruleAdd: 'Дүрэм нэмэх', ruleSave: 'Дүрмийг хадгалах', rulesFull: (n: number) => `${n} дүрэм хүртэл хийж болно.`, ruleElsewhere: 'Энэ хүснэгтэд байхгүй баганын дүрэм', ruleWhen: 'Багана', ruleIf: 'Нөхцөл', ruleValue: 'Утга', ruleDays: 'Хоног', ruleWhere: 'Юуг будах', wholeRow: 'Бүтэн мөр', oneCell: 'Зөвхөн нүд',
  colsShown: 'Хүснэгтэд харагдаж байгаа', colsOther: 'Бусад багана', colsAll: 'Багана',
  ruleOp: (o: RuleOp, date: boolean) => ({ is: 'яг тэнцүү', contains: 'дотроо агуулсан', empty: 'хоосон', filled: 'бөглөсөн', within: 'ойрын хэдэн хоногт', more: date ? 'өнгөрснөөс хойш илүү хоносон' : 'их', less: 'бага' })[o],
  ruleSays: (o: RuleOp, v: string, date: boolean) => ({ is: `«${v}» бол`, contains: `«${v}» агуулсан бол`, empty: 'хоосон бол', filled: 'бөглөсөн бол', within: `ойрын ${v} хоногт болох бол`, more: date ? `болоод ${v}-аас олон хоносон бол` : `${v}-аас их бол`, less: `${v}-аас бага бол` })[o],
  // students page
  pageLook: 'Энэ хуудасны харагдац', showAs: 'Хэлбэр', asKinds: { list: 'Жагсаалт', cards: 'Карт', board: 'Самбар' }, extraLines: 'Нэмж харуулах', extraHint: 'Сурагч бүрийн нэрийн доор гарна', extra: { phone: 'Утас', school: 'Сургууль', days: 'Хүлээсэн хоног', owner: 'Зөвлөх' } as Record<ExtraLine, string>,
  waiting: (n: number) => (n === 0 ? 'Энэ шатанд өнөөдөр орсон' : `Энэ шатанд ${n} хоносон`), showAllN: (n: number) => `Бүгдийг харуулах (${n})`,
  // calendar
  calOpens: 'Аль харагдацаар нээгдэх', calHours: 'Харагдах цаг', calHoursHint: 'Өдөр, долоо хоногийн харагдацад', calFrom: 'Эхлэх цаг', calTo: 'Дуусах цаг', calShow: 'Харуулах зүйлс', calShowHint: 'Унтраасан төрөл календарьт харагдахгүй', calColour: (k: string) => `Өнгө: ${k}`, sunday: 'Долоо хоногийг ням гарагаас эхлүүлэх',
  hiddenKinds: (k: string) => `Нуусан: ${k}`, hiddenUrgent: 'Нуусан дотор яаралтай нь', showAgain: 'Буцааж харуулах', earlier: (n: number, h: string) => `${h}-аас өмнө ${n} үйл явдал байна`, later: (n: number, h: string) => `${h}-аас хойш ${n} үйл явдал байна`, wholeDay: 'Бүтэн өдрийг харуулах',
  // reports
  myReports: 'Миний тайлангууд', reportName: 'Тайлангийн нэр', reportSave: 'Энэ сонголтыг товч болгох',
  // card
  rowLook: 'Хүснэгтийн мөр', cardOpens: 'Сурагчийн карт хэрхэн нээгдэх', openKinds: { narrow: 'Хажууд, нарийн', wide: 'Хажууд, өргөн', page: 'Бүтэн хуудсаар' },
  keyFields: 'Миний гол талбарууд', keyShort: 'Карт бүрийн хамгийн дээр гарна', keyHint: (n: number) => `Байнга хардаг талбараа сонговол карт бүрийн дээр гарна. ${n} хүртэл талбар, 5 орчим нь хамгийн тохиромжтой.`, keyFull: (n: number) => `${n} талбар сонгосон байна. Өөрийг нэмэхийн тулд нэгийг нь хасна уу.`, keyFind: 'Талбар хайх', keyChange: 'Гол талбаруудаа солих', keyChoose: 'Талбар сонгох', keyNone: 'Сонгоогүй', nFields: (n: number) => `${n} талбар`,
  moreTables: 'Хүснэгтийн бусад тохиргоо', moreStudents: 'Сурагчид хуудас', moreTags: 'Миний шошгонууд', moreCalendar: 'Хуваарь', moreCard: 'Сурагчийн картын хэсгүүд',
  cardFirst: '«Одоо хийх», гэрээ, төлбөрийн алхам үргэлж хамгийн дээр байна.', sectionsStart: 'Хэсгүүд хэрхэн нээгдэх', asLeft: 'Сүүлд үлдээснээр', iChoose: 'Би сонгоно', startsOpen: 'Нээлттэй', sectionOrder: 'Хэсгүүдийн дараалал', groupOrder: '«Бүх мэдээлэл» доторх дараалал', groupChoices: 'Их сургуулийн сонголт', groupLists: 'Шалгах жагсаалтууд',
  sections: { map: 'Сурагчийн зам', req: 'Материал, элсэлт', info: 'Бүх мэдээлэл', docs: 'Хэвлэх баримт', notes: 'Тэмдэглэл, түүх', app: 'Апп' } as Record<SectionId, string>,
  pinFolder: 'Хажуугийн цэсэнд тогтоох',
};
type Text = typeof mn;
const en: Text = {
  up: 'Move up', down: 'Move down', left: 'Move left', right: 'Move right', del: 'Delete', done: 'Done', edit: 'Edit', save: 'Save', cancel: 'Cancel', choose: 'Choose…', rename: 'Rename', newName: 'New name',
  options: 'Options', colour: 'Colour', icon: 'Icon', takeOff: 'Remove', preview: 'Looks like this', lastUsed: 'The last one I used', onlyYou: 'Only you see this',
  tints: { green: 'Green', yellow: 'Yellow', red: 'Red', blue: 'Blue', purple: 'Purple', grey: 'Grey' },
  star: 'Star this student', unstar: 'Remove the star', starred: 'Starred', tagsFor: 'Add a label', tagName: 'Label name', tagNew: 'New label', tagNewPh: 'New label name', tagAdd: 'Add label', tagDeleteSure: 'It comes off every student.', markFilter: 'Filter by star or label',
  myNote: 'My note', notePh: 'A reminder to yourself about this student', noteFull: 'You have too many notes. Delete an old one and try again.', pinSide: 'Pin in the sidebar', unpinSide: 'Unpin from the sidebar',
  keptOn: 'Your filter from last time is on', keptClear: 'Clear the filter', keepTitle: 'Your last choices', keep: 'Remember my filters', keepHint: 'Filters, sorting and open sections stay as you left them. What you type in a search box is never kept.',
  keptN: (n) => `${n} ${n === 1 ? 'choice' : 'choices'} remembered`, keptNone: 'Nothing remembered yet', forgetAll: 'Forget all',
  viewGone: 'This view was deleted or belongs to another team.', viewMenu: 'View options', openFirst: 'Open the spreadsheet with this', notFirst: 'Stop opening with this', onTop: 'Keep on top of the list', offTop: 'Take off the top', iconColour: 'Choose icon and colour', usualIcon: 'Use the usual icon',
  sheetLook: 'Spreadsheet look', moreInPanel: 'Open all settings', stripes: 'Striped rows', lines: 'Lines', lineKinds: { rows: 'Between rows', all: 'Every cell', none: 'None' }, namePictures: 'Picture beside the name', rowNumbers: 'Row numbers',
  freeze: 'Columns that stay in place', freezeHint: 'How many columns after the name stay when you scroll sideways',
  firstView: (team) => `${team}: the spreadsheet opens with`, usualView: "The team's usual view",
  rulesTitle: 'Colour rules', rulesShort: 'Colours the rows or cells that match', rulesOpen: 'Set up colour rules', rulesHint: 'For example: “When Phone is empty, colour the row yellow.” The first rule that fits wins. The marks for late, won and lost students stay as they are.',
  ruleAdd: 'Add a rule', ruleSave: 'Save the rule', rulesFull: (n) => `You can have up to ${n} rules.`, ruleElsewhere: 'A rule for a column this table does not have', ruleWhen: 'When', ruleIf: 'Condition', ruleValue: 'Value', ruleDays: 'Days', ruleWhere: 'Apply to', wholeRow: 'The whole row', oneCell: 'Only the cell',
  colsShown: 'Shown in the table', colsOther: 'Other columns', colsAll: 'Columns',
  ruleOp: (o, date) => ({ is: 'is', contains: 'contains', empty: 'is empty', filled: 'is filled', within: 'is in the next … days', more: date ? 'was more than … days ago' : 'is more than', less: 'is less than' })[o],
  ruleSays: (o, v, date) => ({ is: `is “${v}”`, contains: `contains “${v}”`, empty: 'is empty', filled: 'is filled', within: `is in the next ${v} days`, more: date ? `was more than ${v} days ago` : `is more than ${v}`, less: `is less than ${v}` })[o],
  pageLook: 'How this page looks', showAs: 'Show as', asKinds: { list: 'List', cards: 'Cards', board: 'Board' }, extraLines: 'Also show', extraHint: 'Under each student’s name', extra: { phone: 'Phone', school: 'School', days: 'Days waiting', owner: 'Consultant' },
  waiting: (n) => (n === 0 ? 'In this stage since today' : `${n} ${n === 1 ? 'day' : 'days'} in this stage`), showAllN: (n) => `Show all (${n})`,
  calOpens: 'Opens as', calHours: 'Hours shown', calHoursHint: 'In the week and 3-day views', calFrom: 'From', calTo: 'To', calShow: 'Show on the calendar', calShowHint: 'What you switch off is not drawn', calColour: (k) => `Colour: ${k}`, sunday: 'Start the week on Sunday',
  hiddenKinds: (k) => `Hidden: ${k}`, hiddenUrgent: 'Urgent ones among them', showAgain: 'Show again', earlier: (n, h) => `${n} earlier than ${h}`, later: (n, h) => `${n} later than ${h}`, wholeDay: 'Show the whole day',
  myReports: 'My reports', reportName: 'Report name', reportSave: 'Save as a button',
  rowLook: 'Spreadsheet rows', cardOpens: 'How a student opens', openKinds: { narrow: 'Side panel', wide: 'Wide side panel', page: 'Full page' },
  keyFields: 'My key fields', keyShort: 'They sit at the top of every card', keyHint: (n) => `Pick the fields you look at all the time and they sit at the top of every card. Up to ${n}; about 5 works best.`, keyFull: (n) => `You have ${n} fields. Remove one to add another.`, keyFind: 'Find a field', keyChange: 'Change my key fields', keyChoose: 'Choose fields', keyNone: 'None chosen', nFields: (n) => `${n} ${n === 1 ? 'field' : 'fields'}`,
  moreTables: 'More for the spreadsheet', moreStudents: 'Students page', moreTags: 'My labels', moreCalendar: 'Calendar', moreCard: 'Sections of the student card',
  cardFirst: '“Do now”, the contract and the fee always stay at the top.', sectionsStart: 'Sections open', asLeft: 'As I left them', iChoose: 'I choose', startsOpen: 'Open', sectionOrder: 'Order of the sections', groupOrder: 'Order inside “All details”', groupChoices: 'University choices', groupLists: 'Checklists',
  sections: { map: 'Student journey', req: 'Materials, admissions', info: 'All details', docs: 'Documents to print', notes: 'Notes and history', app: 'App' },
  pinFolder: 'Pin in the sidebar',
};
const ko: Text = {
  up: '위로 옮기기', down: '아래로 옮기기', left: '왼쪽으로 옮기기', right: '오른쪽으로 옮기기', del: '삭제', done: '완료', edit: '수정', save: '저장', cancel: '취소', choose: '선택…', rename: '이름 바꾸기', newName: '새 이름',
  options: '옵션', colour: '색', icon: '아이콘', takeOff: '빼기', preview: '이렇게 보여요', lastUsed: '마지막에 본 화면', onlyYou: '나만 볼 수 있어요',
  tints: { green: '초록', yellow: '노랑', red: '빨강', blue: '파랑', purple: '보라', grey: '회색' },
  star: '별표 달기', unstar: '별표 빼기', starred: '별표', tagsFor: '라벨 붙이기', tagName: '라벨 이름', tagNew: '새 라벨', tagNewPh: '새 라벨 이름', tagAdd: '라벨 추가', tagDeleteSure: '모든 학생에게서 사라져요.', markFilter: '별표와 라벨로 거르기',
  myNote: '내 메모', notePh: '이 학생에 대해 기억할 것', noteFull: '메모가 너무 많아요. 오래된 메모를 지우고 다시 시도하세요.', pinSide: '왼쪽 메뉴에 고정', unpinSide: '왼쪽 메뉴에서 빼기',
  keptOn: '지난번 필터가 켜져 있어요', keptClear: '필터 지우기', keepTitle: '마지막 선택', keep: '내 필터 기억하기', keepHint: '필터, 정렬, 펼친 항목이 다음에도 그대로예요. 검색어는 저장하지 않아요.',
  keptN: (n) => `선택 ${n}개를 기억하고 있어요`, keptNone: '아직 기억한 것이 없어요', forgetAll: '모두 잊기',
  viewGone: '삭제되었거나 다른 팀의 보기예요.', viewMenu: '보기 옵션', openFirst: '표를 이 보기로 열기', notFirst: '이 보기로 열지 않기', onTop: '목록 맨 위에 두기', offTop: '맨 위에서 내리기', iconColour: '아이콘과 색 고르기', usualIcon: '기본 아이콘 쓰기',
  sheetLook: '표 모양', moreInPanel: '모든 설정 열기', stripes: '줄무늬 행', lines: '선', lineKinds: { rows: '행 사이', all: '모든 칸', none: '없음' }, namePictures: '이름 옆 그림', rowNumbers: '행 번호',
  freeze: '고정할 열', freezeHint: '옆으로 넘겨도 이름 뒤에 남아 있을 열의 수',
  firstView: (team) => `${team}: 표를 열 때 처음 보기`, usualView: '팀 기본 보기',
  rulesTitle: '색 규칙', rulesShort: '조건에 맞는 행이나 칸에 색을 입혀요', rulesOpen: '색 규칙 정하기', rulesHint: '예: “전화가 비어 있으면 행을 노랑으로”. 먼저 맞는 규칙이 적용돼요. 지연, 완료, 실패 표시는 그대로 남아요.',
  ruleAdd: '규칙 추가', ruleSave: '규칙 저장', rulesFull: (n) => `규칙은 ${n}개까지 만들 수 있어요.`, ruleElsewhere: '이 표에 없는 열의 규칙', ruleWhen: '열', ruleIf: '조건', ruleValue: '값', ruleDays: '일', ruleWhere: '색칠할 곳', wholeRow: '행 전체', oneCell: '칸만',
  colsShown: '표에 보이는 열', colsOther: '다른 열', colsAll: '열',
  ruleOp: (o, date) => ({ is: '같음', contains: '포함', empty: '비어 있음', filled: '채워져 있음', within: '앞으로 며칠 안', more: date ? '지난 지 며칠 넘음' : '보다 큼', less: '보다 작음' })[o],
  ruleSays: (o, v, date) => ({ is: `“${v}”이면`, contains: `“${v}” 포함이면`, empty: '비어 있으면', filled: '채워져 있으면', within: `앞으로 ${v}일 안이면`, more: date ? `지난 지 ${v}일이 넘으면` : `${v}보다 크면`, less: `${v}보다 작으면` })[o],
  pageLook: '이 페이지 모양', showAs: '보기 방식', asKinds: { list: '목록', cards: '카드', board: '보드' }, extraLines: '함께 보기', extraHint: '학생 이름 아래에 나와요', extra: { phone: '전화', school: '학교', days: '대기 일수', owner: '담당자' },
  waiting: (n) => (n === 0 ? '오늘 이 단계로 왔어요' : `이 단계에서 ${n}일째`), showAllN: (n) => `모두 보기 (${n})`,
  calOpens: '열 때 보기', calHours: '보이는 시간', calHoursHint: '주간, 3일 보기에서', calFrom: '시작', calTo: '끝', calShow: '캘린더에 보일 것', calShowHint: '끈 종류는 보이지 않아요', calColour: (k) => `색: ${k}`, sunday: '일요일부터 한 주 시작',
  hiddenKinds: (k) => `숨김: ${k}`, hiddenUrgent: '그중 급한 것', showAgain: '다시 보기', earlier: (n, h) => `${h} 전에 ${n}개`, later: (n, h) => `${h} 뒤에 ${n}개`, wholeDay: '하루 전체 보기',
  myReports: '내 보고서', reportName: '보고서 이름', reportSave: '버튼으로 저장',
  rowLook: '표의 행', cardOpens: '학생 카드를 여는 방식', openKinds: { narrow: '옆 창', wide: '넓은 옆 창', page: '전체 페이지' },
  keyFields: '내 핵심 항목', keyShort: '모든 카드 맨 위에 나와요', keyHint: (n) => `자주 보는 항목을 고르면 모든 카드 맨 위에 나와요. 최대 ${n}개, 5개 정도가 좋아요.`, keyFull: (n) => `${n}개를 골랐어요. 더 넣으려면 하나를 빼세요.`, keyFind: '항목 찾기', keyChange: '핵심 항목 바꾸기', keyChoose: '항목 고르기', keyNone: '고르지 않음', nFields: (n) => `항목 ${n}개`,
  moreTables: '표 설정 더 보기', moreStudents: '학생 페이지', moreTags: '내 라벨', moreCalendar: '캘린더', moreCard: '학생 카드의 구역',
  cardFirst: '“지금 할 일”, 계약, 수수료 단계는 항상 맨 위에 있어요.', sectionsStart: '구역 열림', asLeft: '마지막 그대로', iChoose: '직접 고르기', startsOpen: '열림', sectionOrder: '구역 순서', groupOrder: '“전체 정보” 안의 순서', groupChoices: '대학 선택', groupLists: '체크리스트',
  sections: { map: '학생 여정', req: '서류, 입학', info: '전체 정보', docs: '인쇄할 문서', notes: '메모·기록', app: '앱' },
  pinFolder: '왼쪽 메뉴에 고정',
};
const ALL: Record<Lang, Text> = { mn, en, ko };
export const useDT = () => ALL[useT().lang] || mn;
