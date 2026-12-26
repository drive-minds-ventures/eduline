// Words for the two modes of work: with students, and Eduline's own work (the menu's two groups, the home page's two parts).
import { useT } from './i18n';

const mn = {
  students: 'Сурагчтай ажиллах', eduline: 'Eduline-ийн ажил',
  fold: (group: string) => `${group}: хураах`, unfold: (group: string) => `${group}: дэлгэх`,
  waiting: (n: number) => `${n} зүйл хүлээж байна`,
  first: 'Эхлээд үүнийг',
  studentsClear: 'Сурагчидтай холбоотой яаралтай ажил алга.',
  finance: 'Таны шийдвэр, төлбөр хүлээж байна',
  hours: 'Шалгах цагийн бүртгэл',
  changes: 'Шийдэх өөрчлөлтийн санал',
};
type Nav = typeof mn;

const en: Nav = {
  students: 'With students', eduline: 'Eduline work',
  fold: (g) => `Fold ${g}`, unfold: (g) => `Open ${g}`,
  waiting: (n) => `${n} waiting`,
  first: 'Do this first',
  studentsClear: 'Nothing urgent with your students right now.',
  finance: 'Waiting for your approval or payment',
  hours: 'Working hours to check',
  changes: 'Suggested changes to decide',
};

const ko: Nav = {
  students: '학생 업무', eduline: 'Eduline 업무',
  fold: (g) => `${g} 접기`, unfold: (g) => `${g} 펼치기`,
  waiting: (n) => `${n}건 대기 중`,
  first: '먼저 할 일',
  studentsClear: '지금 급한 학생 업무가 없어요.',
  finance: '승인이나 지급을 기다리고 있어요',
  hours: '확인할 근무 기록',
  changes: '결정할 변경 제안',
};

export const navDicts = { mn, en, ko };
export const useNavT = (): Nav => navDicts[useT().lang];
