// What students do in the app, in words: the bell (components/Bell.tsx), its pop-ups and the history on the student's card.
import type { StudentActivity } from '@eduline/api';
import type { Lang } from './i18n';
import { shortDate, toLocalInput } from './lib';

interface Words {
  title: string; open: (unread: number) => string; none: string; student: string;
  chose: string; removed: string; order: string; was: string;
  papers: (n: number) => string; paperRemoved: string;
  booked: string; cancelled: string; form: string; signed: string; signedBoth: string;
  chat: (n: number) => string; file: string;
}

const WORDS: Record<Lang, Words> = {
  mn: {
    title: 'Мэдэгдэл', open: (n) => (n ? `Мэдэгдэл: ${n} шинэ` : 'Мэдэгдэл'), none: 'Таны хариуцсан сурагчид аппаар юм хийхэд энд гарна.', student: 'Сурагч',
    chose: 'Сургууль сонголоо', removed: 'Сургууль хаслаа', order: 'Сургуулийнхаа дарааллыг өөрчиллөө', was: 'өмнө нь',
    papers: (n) => (n > 1 ? `${n} баримт илгээлээ` : 'Баримт илгээлээ'), paperRemoved: 'Илгээсэн баримтаа устгалаа',
    booked: 'Уулзалт захиаллаа', cancelled: 'Уулзалтаа цуцаллаа', form: 'Анкет илгээлээ', signed: 'Гэрээгээ аппаар зурлаа', signedBoth: 'Сурагч, эцэг эх хоёулаа гэрээгээ зурлаа',
    chat: (n) => (n > 1 ? `${n} шинэ зурвас` : 'Шинэ зурвас'), file: 'Хавсралт',
  },
  en: {
    title: 'Notifications', open: (n) => (n ? `Notifications: ${n} new` : 'Notifications'), none: 'What your students do in the app shows here.', student: 'Student',
    chose: 'Chose', removed: 'Removed', order: 'Changed the order of their universities', was: 'was',
    papers: (n) => (n > 1 ? `Sent ${n} papers` : 'Sent a paper'), paperRemoved: 'Took back a paper',
    booked: 'Booked a meeting', cancelled: 'Cancelled the meeting', form: 'Sent a form', signed: 'Signed the contract in the app', signedBoth: 'Student and parent signed the contract',
    chat: (n) => (n > 1 ? `${n} new messages` : 'New message'), file: 'Attachment',
  },
  ko: {
    title: '알림', open: (n) => (n ? `알림: 새 알림 ${n}개` : '알림'), none: '담당 학생이 앱에서 한 일이 여기에 표시됩니다.', student: '학생',
    chose: '대학 선택', removed: '대학 삭제', order: '대학 순서를 바꿨습니다', was: '이전',
    papers: (n) => (n > 1 ? `서류 ${n}개 제출` : '서류 제출'), paperRemoved: '제출한 서류 삭제',
    booked: '상담 예약', cancelled: '상담 취소', form: '신청서 제출', signed: '앱에서 계약서 서명', signedBoth: '학생과 학부모가 계약서에 서명',
    chat: (n) => (n > 1 ? `새 메시지 ${n}개` : '새 메시지'), file: '첨부파일',
  },
};

export const activityWords = (lang: Lang) => WORDS[lang];

const day = (iso: string | undefined, lang: Lang) => `${shortDate(iso, lang)} ${toLocalInput(iso).slice(11)}`;

/** One line as a sentence: what the student did. An unknown kind (a newer server) shows as it is. */
export function activityText(x: Pick<StudentActivity, 'kind' | 'data'>, lang: Lang): string {
  const w = WORDS[lang];
  const d = x.data;
  const labels = d.labels || [];
  switch (x.kind) {
    case 'choices': {
      const before = d.before || [], after = d.after || [];
      const added = after.filter((s) => !before.includes(s)), gone = before.filter((s) => !after.includes(s));
      if (added.length) return `${w.chose}: ${added.join(', ')}${gone.length ? ` (${w.was}: ${gone.join(', ')})` : ''}`;
      return gone.length ? `${w.removed}: ${gone.join(', ')}` : `${w.order}: ${after.join(', ')}`;
    }
    case 'papers': return `${w.papers(labels.length)}: ${labels.join(', ')}`;
    case 'paper_removed': return `${w.paperRemoved}: ${labels.join(', ')}`;
    case 'meeting_booked': return `${w.booked}: ${day(d.startsAt, lang)}`;
    case 'meeting_cancelled': return `${w.cancelled}: ${day(d.startsAt, lang)}`;
    case 'form': return `${w.form}: ${d.title || ''}`;
    case 'signed': return d.withParent ? w.signedBoth : w.signed;
    case 'chat': return `${w.chat(d.count || 1)}: ${d.body || w.file}`;
    default: return x.kind;
  }
}
