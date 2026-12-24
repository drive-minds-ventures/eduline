// What students do in the app, in words: the bell (components/Bell.tsx), its pop-ups and the history on the student's card.
import type { StudentActivity } from '@eduline/api';
import type { Lang } from './i18n';
import { shortDate, toLocalInput } from './lib';

/** The bell's tabs, by the kind of work. A kind from a newer server is only under "all". */
export type BellTab = 'all' | 'schools' | 'papers' | 'meetings' | 'chat';
export const BELL_TABS: BellTab[] = ['all', 'schools', 'papers', 'meetings', 'chat'];
const TAB_OF: Record<string, BellTab> = {
  choices: 'schools', papers: 'papers', form: 'papers', signed: 'papers',
  meeting_booked: 'meetings', meeting_cancelled: 'meetings',
  placement_test: 'schools', placement_beginner: 'schools',
  placement_meeting: 'meetings', placement_meeting_cancelled: 'meetings',
  chat: 'chat',
};
export const inTab = (x: Pick<StudentActivity, 'kind'>, tab: BellTab) => tab === 'all' || TAB_OF[x.kind] === tab;

interface Words {
  tabs: Record<BellTab, string>; noneHere: string;
  title: string; open: (unread: number) => string; none: string; student: string;
  chose: string; removed: string; order: string; was: string;
  papers: (n: number) => string; paperRemoved: string;
  booked: string; cancelled: string; form: string; signed: string; signedBoth: string;
  placementTest: (level?: string, score?: number, maxScore?: number) => string;
  placementBeginner: (level?: string) => string;
  placementMeeting: string; placementMeetingCancelled: string;
  chat: (n: number) => string; file: string;
}

const WORDS: Record<Lang, Words> = {
  mn: {
    tabs: { all: 'Бүгд', schools: 'Сургууль', papers: 'Баримт', meetings: 'Уулзалт', chat: 'Чат' }, noneHere: 'Энд одоохондоо юм алга.',
    title: 'Мэдэгдэл', open: (n) => (n ? `Мэдэгдэл: ${n} шинэ` : 'Мэдэгдэл'), none: 'Таны хариуцсан сурагчид аппаар юм хийхэд энд гарна.', student: 'Сурагч',
    chose: 'Сургууль сонголоо', removed: 'Сургууль хаслаа', order: 'Сургуулийнхаа дарааллыг өөрчиллөө', was: 'өмнө нь',
    papers: (n) => (n > 1 ? `${n} баримт илгээлээ` : 'Баримт илгээлээ'), paperRemoved: 'Илгээсэн баримтаа устгалаа',
    booked: 'Уулзалт захиаллаа', cancelled: 'Уулзалтаа цуцаллаа', form: 'Анкет илгээлээ', signed: 'Гэрээгээ аппаар зурлаа', signedBoth: 'Сурагч, эцэг эх хоёулаа гэрээгээ зурлаа',
    placementTest: (level, score, maxScore) =>
      `Түвшин тогтоох тест өглөө${score != null && maxScore != null ? `: ${score}/${maxScore}` : ''}${level ? ` → ${level}` : ''}`,
    placementBeginner: (level) => `Анхан шат${level ? ` (${level})` : ''} сонголоо`,
    placementMeeting: 'Түвшин тогтоох шалгалтын цаг хүслээ', placementMeetingCancelled: 'Түвшин тогтоох шалгалтын хүсэлтээ цуцаллаа',
    chat: (n) => (n > 1 ? `${n} шинэ зурвас` : 'Шинэ зурвас'), file: 'Хавсралт',
  },
  en: {
    tabs: { all: 'All', schools: 'Schools', papers: 'Papers', meetings: 'Meetings', chat: 'Chat' }, noneHere: 'Nothing here yet.',
    title: 'Notifications', open: (n) => (n ? `Notifications: ${n} new` : 'Notifications'), none: 'What your students do in the app shows here.', student: 'Student',
    chose: 'Chose', removed: 'Removed', order: 'Changed the order of their universities', was: 'was',
    papers: (n) => (n > 1 ? `Sent ${n} papers` : 'Sent a paper'), paperRemoved: 'Took back a paper',
    booked: 'Booked a meeting', cancelled: 'Cancelled the meeting', form: 'Sent a form', signed: 'Signed the contract in the app', signedBoth: 'Student and parent signed the contract',
    placementTest: (level, score, maxScore) =>
      `Completed placement test${score != null && maxScore != null ? `: ${score}/${maxScore}` : ''}${level ? ` → ${level}` : ''}`,
    placementBeginner: (level) => `Chose beginner level${level ? ` (${level})` : ''}`,
    placementMeeting: 'Asked for a placement meeting', placementMeetingCancelled: 'Cancelled the placement meeting',
    chat: (n) => (n > 1 ? `${n} new messages` : 'New message'), file: 'Attachment',
  },
  ko: {
    tabs: { all: '전체', schools: '대학', papers: '서류', meetings: '상담', chat: '채팅' }, noneHere: '아직 없습니다.',
    title: '알림', open: (n) => (n ? `알림: 새 알림 ${n}개` : '알림'), none: '담당 학생이 앱에서 한 일이 여기에 표시됩니다.', student: '학생',
    chose: '대학 선택', removed: '대학 삭제', order: '대학 순서를 바꿨습니다', was: '이전',
    papers: (n) => (n > 1 ? `서류 ${n}개 제출` : '서류 제출'), paperRemoved: '제출한 서류 삭제',
    booked: '상담 예약', cancelled: '상담 취소', form: '신청서 제출', signed: '앱에서 계약서 서명', signedBoth: '학생과 학부모가 계약서에 서명',
    placementTest: (level, score, maxScore) =>
      `레벨 테스트 완료${score != null && maxScore != null ? `: ${score}/${maxScore}` : ''}${level ? ` → ${level}` : ''}`,
    placementBeginner: (level) => `입문 과정${level ? ` (${level})` : ''} 선택`,
    placementMeeting: '레벨 테스트 상담 요청', placementMeetingCancelled: '레벨 테스트 상담 취소',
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
    case 'placement_test': return w.placementTest(d.level, d.score, d.maxScore);
    case 'placement_beginner': return w.placementBeginner(d.level);
    case 'placement_meeting': return w.placementMeeting;
    case 'placement_meeting_cancelled': return w.placementMeetingCancelled;
    case 'chat': return `${w.chat(d.count || 1)}: ${d.body || w.file}`;
    default: return x.kind;
  }
}
