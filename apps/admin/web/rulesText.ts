// Words for Settings → Rules (what the company changes itself) and → Approvals (changes staff suggested).
import { useT } from './i18n';

interface RulesText {
  nav: string; intro: string; approvals: string; approvalsIntro: string; mineOnly: string;
  edit: string; save: string; cancel: string; saved: string; reset: string; resetHint: (v: string) => string; others: (n: number) => string;
  on: string; off: string; units: Record<string, string>; changedBy: (who: string, when: string) => string; confirmTitle: string; from: string; to: string; fromNow: string;
  none: string; noneHint: string; decidedTitle: string; approve: string; decline: string; withdraw: string; askedBy: (who: string, when: string) => string;
  waits: string; status: Record<string, string>; whyDecline: string; approved: string; declined: string; withdrawn: string; was: string; becomes: string; noEditor: string;
}

const mn: RulesText = {
  nav: 'Дүрэм', intro: 'Дүн, хугацаа, эрхийг эндээс солино. Хадгалсан даруйд бүх ажилтанд үйлчилнэ. Хэн, хэзээ сольсон нь түүхэнд үлдэнэ.',
  approvals: 'Зөвшөөрөл', approvalsIntro: 'Зөвлөхүүдийн санал болгосон өөрчлөлт. Зөвшөөрөх хүртэл юу ч өөрчлөгдөхгүй.', mineOnly: 'Таны санал болгосон өөрчлөлтүүд. Менежер зөвшөөрөхөд хүчинтэй болно.',
  edit: 'Засах', save: 'Хадгалах', cancel: 'Болих', saved: 'Хадгаллаа', reset: 'Анхны утга руу буцаах', resetHint: (v) => `Анхны утга: ${v}`, others: (n) => `Бусад ${n} дүрэм: админ эсвэл өөр багийн менежер солино`,
  on: 'Тийм', off: 'Үгүй', units: { KRW: '₩', MNT: '₮', '%': '%', days: 'өдөр', hours: 'цаг', minutes: 'минут', months: 'сар', years: 'жил' },
  changedBy: (who, when) => `${who} · ${when}`, confirmTitle: 'Өөрчлөх үү?', from: 'Одоо', to: 'Шинэ', fromNow: 'Шинэ утга одооноос үйлчилнэ. Өмнө хийгдсэн гэрээ, төлбөр өөрчлөгдөхгүй.',
  none: 'Хүлээгдэж буй өөрчлөлт алга', noneHint: 'Зөвлөх өөрчлөлт санал болгоход энд гарна.', decidedTitle: 'Шийдсэн', approve: 'Зөвшөөрөх', decline: 'Татгалзах', withdraw: 'Буцааж авах',
  askedBy: (who, when) => `${who} · ${when}`, waits: 'Хүлээгдэж буй', status: { pending: 'Хүлээгдэж буй', approved: 'Зөвшөөрсөн', declined: 'Татгалзсан', withdrawn: 'Буцааж авсан' },
  whyDecline: 'Яагаад татгалзаж байна вэ?', approved: 'Зөвшөөрлөө. Өөрчлөлт хүчинтэй боллоо.', declined: 'Татгалзлаа', withdrawn: 'Буцааж авлаа', was: 'Одоо', becomes: 'Болно', noEditor: 'Үүнийг энд засах боломжгүй байна.',
};

const en: RulesText = {
  nav: 'Rules', intro: 'Change amounts, days and rights here. A change applies to all staff as soon as it is saved. Who changed what stays in the history.',
  approvals: 'Approvals', approvalsIntro: 'Changes consultants suggested. Nothing changes until you approve.', mineOnly: 'Changes you suggested. They apply once a manager approves.',
  edit: 'Edit', save: 'Save', cancel: 'Cancel', saved: 'Saved', reset: 'Back to the default', resetHint: (v) => `Default: ${v}`, others: (n) => `${n} more, changed by an admin or another team’s manager`,
  on: 'Yes', off: 'No', units: { KRW: '₩', MNT: '₮', '%': '%', days: 'days', hours: 'hours', minutes: 'minutes', months: 'months', years: 'years' },
  changedBy: (who, when) => `${who} · ${when}`, confirmTitle: 'Change this?', from: 'Now', to: 'New', fromNow: 'The new value applies from now on. Contracts and payments already made stay as they are.',
  none: 'No changes waiting', noneHint: 'When a consultant suggests a change, it shows here.', decidedTitle: 'Decided', approve: 'Approve', decline: 'Decline', withdraw: 'Take back',
  askedBy: (who, when) => `${who} · ${when}`, waits: 'Waiting', status: { pending: 'Waiting', approved: 'Approved', declined: 'Declined', withdrawn: 'Taken back' },
  whyDecline: 'Why are you declining?', approved: 'Approved. The change applies now.', declined: 'Declined', withdrawn: 'Taken back', was: 'Now', becomes: 'Becomes', noEditor: 'This can’t be edited here yet.',
};

const ko: RulesText = {
  ...en,
  nav: '규칙', intro: '금액, 기간, 권한을 여기서 바꿉니다. 저장하면 모든 직원에게 바로 적용되고 변경 내역이 남습니다.',
  approvals: '승인', approvalsIntro: '상담사가 제안한 변경입니다. 승인하기 전에는 아무것도 바뀌지 않습니다.', mineOnly: '내가 제안한 변경입니다. 매니저가 승인하면 적용됩니다.',
  edit: '수정', save: '저장', cancel: '취소', saved: '저장했습니다', reset: '기본값으로 되돌리기', resetHint: (v) => `기본값: ${v}`, others: (n) => `나머지 ${n}개: 관리자 또는 다른 팀 매니저가 변경`,
  on: '예', off: '아니요', units: { KRW: '₩', MNT: '₮', '%': '%', days: '일', hours: '시간', minutes: '분', months: '개월', years: '년' },
  confirmTitle: '변경할까요?', from: '현재', to: '새 값', fromNow: '새 값은 지금부터 적용됩니다. 이미 체결된 계약과 결제는 바뀌지 않습니다.',
  none: '대기 중인 변경이 없습니다', noneHint: '상담사가 변경을 제안하면 여기에 표시됩니다.', decidedTitle: '처리됨', approve: '승인', decline: '거절', withdraw: '취소',
  waits: '대기 중', status: { pending: '대기 중', approved: '승인됨', declined: '거절됨', withdrawn: '취소됨' },
  whyDecline: '거절하는 이유는 무엇인가요?', approved: '승인했습니다. 변경이 적용되었습니다.', declined: '거절했습니다', withdrawn: '취소했습니다', was: '현재', becomes: '변경 후', noEditor: '아직 여기서 수정할 수 없습니다.',
};

const words = { mn, en, ko };
export const useRulesText = () => words[useT().lang];
