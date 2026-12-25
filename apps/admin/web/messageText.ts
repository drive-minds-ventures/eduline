// Words for what students are told and when: the editors of Settings → Rules → Messages, "ярилцсан" after a refusal, a
// parent's agreement to identity documents, and the old documents page.
import { useT } from './i18n';

interface MessageText {
  hours: { mn: string; kr: string; days: string[]; opens: string; closes: string; badTime: string; noDays: string };
  kinds: Record<string, string>; kindsNone: string;
  steps: {
    search: string; changedOnly: string; none: string; changed: (n: number) => string; reads: string; turn: string; turns: Record<'you' | 'us' | 'them', string>;
    staffName: string; alert: string; noAlert: string; ended: string; edit: string; done: string; back: string; tooShort: string; how: string;
  };
  talk: { title: string; body: string; button: string; confirm: string; saved: string };
  consent: {
    needs: string; needsBody: string; earlier: string; help: string; invited: string; button: string; title: string; name: string; relation: string;
    relations: Record<'mother' | 'father' | 'other', string>; how: string; hows: Record<'paper' | 'office' | 'phone', string>; note: string; save: string; saved: string;
    given: (who: string) => string; inApp: string; undo: string; undoAsk: string; undone: string; list: (n: number) => string; listHint: string; since: string; open: string; effect: string;
  };
  old: {
    nav: string; intro: (years: number) => string; stays: string; off: string; offBody: string; on: string; onBody: (days: number) => string; behind: string; change: string;
    list: string; none: string; noneHint: string; student: string; ended: string; files: string; when: string; notYet: string; soon: string; keep: string; keepTitle: string; keepBody: (name: string) => string;
    keepReason: string; kept: string; putBack: string; putBackAsk: (name: string, days: number) => string; saved: string; deleted: string; deletedNone: string; what: string; date: string; from: Record<'app' | 'card', string>;
  };
  cancel: string;
}

const mn: MessageText = {
  hours: { mn: 'Монголоос элсэгчид (Улаанбаатарын цаг)', kr: 'Солонгост байгаа сурагчид (Сөүлийн цаг)', days: ['Да', 'Мя', 'Лх', 'Пү', 'Ба', 'Бя', 'Ня'], opens: 'Эхлэх', closes: 'Дуусах',
    badTime: 'Дуусах цаг эхлэхээс хойш байна.', noDays: 'Дор хаяж нэг өдөр сонгоно уу.' },
  kinds: { chat: 'Чатын мессеж', consultant: 'Зөвлөх холбогдохыг хүссэн', meeting: 'Уулзалт', contract: 'Гэрээ', payment: 'Төлбөр төлөгдсөн, нэхэмжлэл', kt: 'KT-ийн дугаар, төлбөр',
    journey: 'Элсэлтийн алхам ахисан', school: 'Сургуулийн сонголт', training: 'Солонгос хэлний сургалт', reminder: 'Огнооны сануулга', news: 'Шинэ мэдээ', announcement: 'Олноор илгээсэн мэдэгдэл', other: 'Бусад' },
  kindsNone: 'Яаралтай гэж сонгосон зүйл алга. Бүгд ажлын цагт очно.',
  steps: { search: 'Алхам хайх: сурагчид харагдах үг эсвэл Bitrix24-ийн нэр', changedOnly: 'Зөвхөн өөрчилсөн', none: 'Ийм алхам олдсонгүй', changed: (n) => (n ? `${n} алхам өөрчилсөн` : 'Бүгд анхны үгээр'),
    reads: 'Сурагч уншина', turn: 'Хэний ээлж', turns: { you: 'Сурагчийн ээлж', us: 'Бид хийж байна', them: 'Хариу хүлээж байна' }, staffName: 'Bitrix24 дээр', alert: 'Утсанд мэдэгдэл очно', noAlert: 'Мэдэгдэлгүй', ended: 'Дууссан',
    edit: 'Засах', done: 'Болсон', back: 'Анхны үг рүү', tooShort: '2–80 тэмдэгт бичнэ үү.', how: 'Засаад доорх «Хадгалах» товчийг дарна. Дараа нь сурагчийн апп шууд шинэ үгийг харуулна.' },
  talk: { title: 'Эхлээд сурагчтай ярилцаарай', body: 'Хариу татгалзсан гарсан. Сурагчид зөвхөн «Зөвлөх тань тантай ярилцахыг хүсэж байна» гэж очсон, хариуг нь мэдээгүй байгаа. Утсаар ярь эсвэл чатаар бич, дараа нь энд тэмдэглэ.',
    button: 'Ярилцсан', confirm: 'Сурагчтай ярилцсан уу? Тэмдэглэмэгц сурагчийн апп дээр жинхэнэ хариу харагдаж, имэйл явна.', saved: 'Тэмдэглэлээ. Сурагч хариугаа апп дээрээ харна.' },
  consent: { needs: 'Эцэг эхийн зөвшөөрөл хүлээж байна', needsBody: '18 нас хүрээгүй тул паспорт, үнэмлэхээ илгээхийн өмнө эцэг эх нь зөвшөөрөх ёстой.',
    earlier: '18 нас хүрээгүй. Энэ дүрмээс өмнө бичиг баримтаа илгээсэн тул үргэлжлүүлж болно, гэхдээ эцэг эхээс нь зөвшөөрөл аваарай.',
    help: 'Сурагч апп дээрээ Профайл → Эцэг эх хэсгээс урьж болно. Эсвэл эцэг эхтэй нь ярьж, зөвшөөрлийг энд бичнэ.', invited: 'Эцэг эхээ апп-аар урьсан, нэгдээгүй байна.',
    button: 'Зөвшөөрөл бүртгэх', title: 'Эцэг эхийн зөвшөөрөл', name: 'Эцэг эхийн нэр', relation: 'Хэн нь болох', relations: { mother: 'Ээж', father: 'Аав', other: 'Асран хамгаалагч' },
    how: 'Хэрхэн зөвшөөрсөн', hows: { paper: 'Цаасан дээр гарын үсэг зурсан', office: 'Оффис дээр хэлсэн', phone: 'Утсаар хэлсэн' }, note: 'Тэмдэглэл (заавал биш)', save: 'Хадгалах', saved: 'Бүртгэлээ. Сурагч бичиг баримтаа илгээж болно.',
    given: (who) => `Эцэг эх зөвшөөрсөн: ${who}`, inApp: 'апп-аар холбогдсон', undo: 'Буцаах', undoAsk: 'Зөвшөөрлийг буцаах уу? Сурагч шинэ паспорт, үнэмлэх илгээж чадахгүй болно. Өмнө илгээсэн файл үлдэнэ.', undone: 'Зөвшөөрлийг буцаалаа',
    list: (n) => `Эцэг эхийн зөвшөөрөл хүлээж буй ${n} сурагч`, listHint: '18 нас хүрээгүй', since: 'Илгээх гэж оролдсон', open: 'Карт нээх', effect: 'Хадгалахад сурагчид бичиг баримтаа илгээж болно гэсэн мэдэгдэл очно.' },
  old: { nav: 'Хуучин баримт', intro: (y) => `Үйлчилгээ нь дуусаад ${y} жил болсон сурагчдын паспорт, виз, банкны бичиг баримтын файл.`, stays: 'Нэр, утас, хэлцэл, гэрээ, төлбөрийн баримт, чат устахгүй. Bitrix24 дээр байгаа файлд хүрэхгүй.',
    off: 'Устгал унтраалттай', offBody: 'Юу ч устахгүй. Доорх жагсаалт бол асаавал хэний файл устахыг харуулж байна.', on: 'Устгал асаалттай', onBody: (d) => `Сурагч жагсаалтад ${d} хоног байсны дараа файл нь бүр мөсөн устна. Үлдээх бол «Үлдээх» дарна уу.`,
    behind: 'Манай хуулбар Bitrix24-өөс хоцорсон байна. Гүйцтэл юу ч устахгүй.', change: 'Дүрмийг засах', list: 'Устах жагсаалт', none: 'Хугацаа нь болсон бичиг баримт алга', noneHint: 'Хугацаа нь болсон сурагч энд гарна.',
    student: 'Сурагч', ended: 'Дууссан өдөр', files: 'Файл', when: 'Устах өдөр', notYet: 'Устахгүй (унтраалттай)', soon: 'Жагсаалтад удахгүй орно', keep: 'Үлдээх', keepTitle: 'Файлыг үлдээх', keepBody: (n) => `${n}: бичиг баримтын файлыг устгахгүй, хугацаагүй хадгална.`,
    keepReason: 'Шалтгаан (жишээ нь маргаан, дахин бүртгүүлсэн)', kept: 'Үлдээсэн', putBack: 'Жагсаалтад буцаах', putBackAsk: (n, d) => `${n}-г жагсаалтад буцаах уу? Устгал асаалттай бол ${d} хоногийн дараа файл нь бүр мөсөн устна.`, saved: 'Хадгаллаа',
    deleted: 'Устгасан', deletedNone: 'Одоогоор юу ч устгаагүй.', what: 'Юу', date: 'Устгасан өдөр', from: { app: 'апп-аас', card: 'картаас' } },
  cancel: 'Болих',
};

const en: MessageText = {
  hours: { mn: 'Students in Mongolia (Ulaanbaatar time)', kr: 'Students in Korea (Seoul time)', days: ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'], opens: 'From', closes: 'To',
    badTime: 'The end must be after the start.', noDays: 'Pick at least one day.' },
  kinds: { chat: 'Chat messages', consultant: 'Their consultant wants to talk', meeting: 'Meetings', contract: 'Contract', payment: 'Payments and invoices', kt: 'KT number and bills',
    journey: 'A step forward in the application', school: 'School choices', training: 'Korean course', reminder: 'Reminders of dates', news: 'New posts', announcement: 'Announcements', other: 'Everything else' },
  kindsNone: 'Nothing is urgent. All alerts go in working hours.',
  steps: { search: 'Find a step: what the student reads, or its Bitrix24 name', changedOnly: 'Changed only', none: 'No such step', changed: (n) => (n ? `${n} ${n === 1 ? 'step' : 'steps'} changed` : 'All as they came'),
    reads: 'The student reads', turn: 'Whose turn', turns: { you: "The student's turn", us: 'We are working on it', them: 'Waiting for an answer' }, staffName: 'In Bitrix24', alert: 'Sends an alert', noAlert: 'No alert', ended: 'Ended',
    edit: 'Edit', done: 'Done', back: 'Back to the default', tooShort: 'Write 2 to 80 characters.', how: 'Edit, then press Save below. The app shows the new words at once.' },
  talk: { title: 'Talk with the student first', body: 'The answer was a refusal. The student was only told "your consultant would like to talk with you" and doesn’t know the answer yet. Call or write to them, then mark it here.',
    button: 'We talked', confirm: 'Did you talk with the student? Once you mark it, the app shows the real answer and the e-mail goes out.', saved: 'Marked. The student now sees the answer in the app.' },
  consent: { needs: 'Waiting for a parent’s agreement', needsBody: 'Under 18: a parent must agree before they send a passport or ID.',
    earlier: 'Under 18. They sent their papers before this rule, so they may go on, but please get a parent’s agreement.',
    help: 'The student can invite a parent in the app: Profile → Parents. Or talk with the parent and write the agreement down here.', invited: 'A parent was invited in the app and hasn’t joined yet.',
    button: 'Write down the agreement', title: 'A parent’s agreement', name: 'Parent’s name', relation: 'Who they are', relations: { mother: 'Mother', father: 'Father', other: 'Guardian' },
    how: 'How they agreed', hows: { paper: 'Signed on paper', office: 'Said so at the office', phone: 'Said so by phone' }, note: 'Note (optional)', save: 'Save', saved: 'Saved. The student can send the documents.',
    given: (who) => `A parent agreed: ${who}`, inApp: 'connected in the app', undo: 'Take back', undoAsk: 'Take the agreement back? The student can’t send new identity documents. Files already sent stay.', undone: 'Agreement taken back',
    list: (n) => `${n} ${n === 1 ? 'student waits' : 'students wait'} for a parent’s agreement`, listHint: 'Under 18', since: 'Tried to send', open: 'Open the card', effect: 'When you save, the student is told they can send their documents.' },
  old: { nav: 'Old documents', intro: (y) => `Passport, visa and bank files of students whose service ended ${y} or more years ago.`, stays: 'Names, phones, deals, contracts, receipts and chats are never deleted. Files in Bitrix24 aren’t touched.',
    off: 'Deleting is off', offBody: 'Nothing is deleted. The list shows whose files would go if you turned it on.', on: 'Deleting is on', onBody: (d) => `A student’s files are deleted for good after ${d} days on the list. Press Keep to stop it.`,
    behind: 'Our copy is behind Bitrix24. Nothing is deleted until it catches up.', change: 'Change the rule', list: 'To be deleted', none: 'No documents are old enough', noneHint: 'Students show here when their time comes.',
    student: 'Student', ended: 'Ended', files: 'Files', when: 'Deleted on', notYet: 'Not deleted (off)', soon: 'Listed soon', keep: 'Keep', keepTitle: 'Keep the files', keepBody: (n) => `${n}: the document files aren’t deleted and are kept with no end date.`,
    keepReason: 'Why (a dispute, signed up again…)', kept: 'Kept', putBack: 'Put back on the list', putBackAsk: (n, d) => `Put ${n} back on the list? If deleting is on, the files are gone for good after ${d} days.`, saved: 'Saved',
    deleted: 'Deleted', deletedNone: 'Nothing has been deleted.', what: 'What', date: 'Deleted on', from: { app: 'from the app', card: 'from the card' } },
  cancel: 'Cancel',
};

const ko: MessageText = {
  hours: { mn: '몽골에 있는 학생 (울란바토르 시간)', kr: '한국에 있는 학생 (서울 시간)', days: ['월', '화', '수', '목', '금', '토', '일'], opens: '시작', closes: '종료', badTime: '종료 시간은 시작 시간 이후여야 합니다.', noDays: '하루 이상 선택하세요.' },
  kinds: { chat: '채팅 메시지', consultant: '상담사 연락 요청', meeting: '상담 일정', contract: '계약', payment: '결제 및 청구서', kt: 'KT 번호 및 요금', journey: '진행 단계 변경', school: '학교 선택', training: '한국어 과정', reminder: '일정 알림', news: '새 소식', announcement: '공지', other: '기타' },
  kindsNone: '긴급 알림이 없습니다. 모두 근무 시간에 발송됩니다.',
  steps: { search: '단계 검색: 학생에게 보이는 문구 또는 Bitrix24 이름', changedOnly: '변경한 것만', none: '해당 단계가 없습니다', changed: (n) => (n ? `${n}개 단계 변경됨` : '모두 기본 문구'), reads: '학생이 보는 문구', turn: '누구의 차례',
    turns: { you: '학생 차례', us: '저희가 진행 중', them: '답변 대기 중' }, staffName: 'Bitrix24', alert: '알림 발송', noAlert: '알림 없음', ended: '종료', edit: '수정', done: '완료', back: '기본 문구로', tooShort: '2~80자로 입력하세요.', how: '수정한 뒤 아래 저장을 누르면 앱에 바로 반영됩니다.' },
  talk: { title: '먼저 학생과 이야기하세요', body: '거절 결과가 나왔습니다. 학생에게는 "상담사가 이야기하고 싶어 합니다"라고만 전달되었고 결과는 아직 모릅니다. 전화하거나 채팅한 뒤 여기에 표시하세요.', button: '상담 완료', confirm: '학생과 이야기하셨나요? 표시하면 앱에 실제 결과가 보이고 이메일이 발송됩니다.', saved: '표시했습니다. 학생이 앱에서 결과를 볼 수 있습니다.' },
  consent: { needs: '보호자 동의 대기 중', needsBody: '만 18세 미만: 여권이나 신분증을 보내기 전에 보호자 동의가 필요합니다.', earlier: '만 18세 미만. 이 규칙 이전에 서류를 보내 계속할 수 있지만 보호자 동의를 받아 주세요.',
    help: '학생이 앱의 프로필 → 보호자에서 초대할 수 있습니다. 또는 보호자와 통화 후 여기에 기록하세요.', invited: '앱에서 보호자를 초대했으나 아직 참여하지 않았습니다.', button: '동의 기록', title: '보호자 동의', name: '보호자 이름', relation: '관계',
    relations: { mother: '어머니', father: '아버지', other: '보호자' }, how: '동의 방법', hows: { paper: '서면 서명', office: '사무실에서 구두로', phone: '전화로' }, note: '메모 (선택)', save: '저장', saved: '저장했습니다. 학생이 서류를 보낼 수 있습니다.',
    given: (who) => `보호자 동의: ${who}`, inApp: '앱에서 연결됨', undo: '취소', undoAsk: '동의를 취소할까요? 학생이 새 신분 서류를 보낼 수 없습니다. 이미 보낸 파일은 남습니다.', undone: '동의를 취소했습니다', list: (n) => `보호자 동의를 기다리는 학생 ${n}명`, listHint: '만 18세 미만', since: '전송 시도', open: '카드 열기', effect: '저장하면 학생에게 서류를 보낼 수 있다는 알림이 갑니다.' },
  old: { nav: '오래된 서류', intro: (y) => `서비스 종료 후 ${y}년이 지난 학생의 여권·비자·은행 서류 파일입니다.`, stays: '이름, 연락처, 거래, 계약, 영수증, 채팅은 삭제되지 않습니다. Bitrix24의 파일은 건드리지 않습니다.', off: '삭제 꺼짐', offBody: '아무것도 삭제되지 않습니다. 켰을 때 삭제될 학생 목록입니다.',
    on: '삭제 켜짐', onBody: (d) => `목록에 ${d}일 있은 뒤 파일이 영구 삭제됩니다. 막으려면 보관을 누르세요.`, behind: '사본이 Bitrix24보다 늦습니다. 따라잡을 때까지 삭제하지 않습니다.', change: '규칙 수정', list: '삭제 예정', none: '기간이 지난 서류가 없습니다', noneHint: '기간이 되면 여기에 표시됩니다.',
    student: '학생', ended: '종료일', files: '파일', when: '삭제일', notYet: '삭제 안 함 (꺼짐)', soon: '곧 목록에 추가', keep: '보관', keepTitle: '파일 보관', keepBody: (n) => `${n}: 서류 파일을 삭제하지 않고 계속 보관합니다.`, keepReason: '이유 (분쟁, 재등록 등)', kept: '보관됨', putBack: '목록으로 되돌리기',
    putBackAsk: (n, d) => `${n} 학생을 목록으로 되돌릴까요? 삭제가 켜져 있으면 ${d}일 후 영구 삭제됩니다.`, saved: '저장했습니다', deleted: '삭제됨', deletedNone: '삭제된 것이 없습니다.', what: '항목', date: '삭제일', from: { app: '앱', card: '카드' } },
  cancel: '취소',
};

export const messageWords = { mn, en, ko };
export const useMessageText = () => messageWords[useT().lang];
