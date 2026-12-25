// Words for the setting editors in rules/officeEditors.tsx.
import { useT } from './i18n';

const mn = {
  offices: { mn: 'Улаанбаатар', kr: 'Сөүл' } as Record<string, string>, days: ['Да', 'Мя', 'Лх', 'Пү', 'Ба', 'Бя', 'Ня'],
  workDays: 'Ажлын өдөр', open: 'Нээх', close: 'Хаах', lunch: 'Цайны цагтай', from: 'Эхлэх', to: 'Дуусах', meeting: 'Нэг уулзалт', min: (n: number) => `${n} минут`,
  holidays: 'Амралтын өдрүүд', noHolidays: 'Одоогоор алга.', date: 'Өдөр', name: 'Нэр', holidayPh: 'Цагаан сар', add: 'Нэмэх', remove: 'Хасах', holidayN: (n: number) => `${n} амралтын өдөр`, noLunch: 'цайны цаггүй',
  team: 'Баг', groups: { identity: 'Паспорт, регистр', financial: 'Данс, орлого', credentials: 'Нэвтрэх нууц үг', immigration: 'Цагаачлал, ARC', property: 'Хөрөнгө, барьцаа' } as Record<string, string>,
  nothing: 'Юу ч харахгүй', perTeam: (n: number) => `${n} баг тохируулсан`,
  source: 'Bitrix24 дахь код', channel: 'Сувгийн нэр', side: 'Хэн хариулах', sides: { mn: 'Монгол', kr: 'Сөүл' } as Record<string, string>,
  reason: 'Шалтгаан', counts: 'Bitrix24-д', lost: 'Амжилтгүй', told: 'Мэдээлэл өгсөн',
  usual: 'Ерөнхий', usualHint: 'Доор тусад нь бичээгүй бүх шатанд үйлчилнэ.', day: 'хоног', never: 'Тоолохгүй', neverHint: 'Энэ шатанд удаан байх нь хэвийн', back: (n: number) => `${n} хоног руу буцаах`,
  before: 'Гэрээний өмнө', after: 'Гэрээний дараа', own: (n: number) => `${n} шат өөр`, stagesOwn: (d: number, n: number) => (n ? `${d} хоног · ${n} шат өөр` : `${d} хоног`), other: 'Бусад',
};
const en: typeof mn = {
  offices: { mn: 'Ulaanbaatar', kr: 'Seoul' }, days: ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'],
  workDays: 'Working days', open: 'Opens', close: 'Closes', lunch: 'There is a lunch break', from: 'From', to: 'To', meeting: 'One meeting', min: (n) => `${n} minutes`,
  holidays: 'Holidays', noHolidays: 'None yet.', date: 'Day', name: 'Name', holidayPh: 'New Year', add: 'Add', remove: 'Remove', holidayN: (n) => `${n} holiday${n === 1 ? '' : 's'}`, noLunch: 'no lunch break',
  team: 'Team', groups: { identity: 'Passport, ID', financial: 'Bank, income', credentials: 'Passwords', immigration: 'Immigration, ARC', property: 'Property, collateral' },
  nothing: 'Nothing', perTeam: (n) => `${n} teams set`,
  source: 'Code in Bitrix24', channel: 'Channel', side: 'Who answers', sides: { mn: 'Mongolia', kr: 'Seoul' },
  reason: 'Reason', counts: 'In Bitrix24', lost: 'Lost', told: 'Informed',
  usual: 'Usual', usualHint: 'For every stage without a number of its own below.', day: 'days', never: 'Never', neverHint: 'Staying long in this stage is normal', back: (n) => `Back to ${n} days`,
  before: 'Before the contract', after: 'After the contract', own: (n) => `${n} different`, stagesOwn: (d, n) => (n ? `${d} days · ${n} stages differ` : `${d} days`), other: 'Other',
};
const ko: typeof mn = {
  offices: { mn: '울란바토르', kr: '서울' }, days: ['월', '화', '수', '목', '금', '토', '일'],
  workDays: '근무일', open: '시작', close: '종료', lunch: '점심시간 있음', from: '시작', to: '종료', meeting: '상담 1회', min: (n) => `${n}분`,
  holidays: '휴일', noHolidays: '아직 없습니다.', date: '날짜', name: '이름', holidayPh: '설날', add: '추가', remove: '삭제', holidayN: (n) => `휴일 ${n}일`, noLunch: '점심시간 없음',
  team: '팀', groups: { identity: '여권, 신분증', financial: '계좌, 소득', credentials: '비밀번호', immigration: '출입국, ARC', property: '재산, 담보' },
  nothing: '없음', perTeam: (n) => `${n}개 팀 설정`,
  source: 'Bitrix24 코드', channel: '채널', side: '담당', sides: { mn: '몽골', kr: '서울' },
  reason: '사유', counts: 'Bitrix24 처리', lost: '실패', told: '안내 완료',
  usual: '기본', usualHint: '아래에 따로 정하지 않은 모든 단계에 적용됩니다.', day: '일', never: '계산 안 함', neverHint: '이 단계에 오래 있는 것이 정상', back: (n) => `${n}일로 되돌리기`,
  before: '계약 전', after: '계약 후', own: (n) => `${n}개 다름`, stagesOwn: (d, n) => (n ? `${d}일 · ${n}개 단계 다름` : `${d}일`), other: '기타',
};
export const OFFICE_WORDS = { mn, en, ko };
export const useOfficeRules = () => OFFICE_WORDS[useT().lang];
