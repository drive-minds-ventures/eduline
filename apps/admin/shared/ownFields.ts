// Columns the teams kept in their spreadsheets that a deal has no field for. They live in our own database
// (app.crm_own_values), by deal; nothing of them goes to Bitrix24. The Go API checks what is saved against this same
// list (backend/internal/modules/crm/own_values.go): run `npm run export-rules` after changing it.
import type { FieldDef } from './portal';
import type { L } from './presets';

export interface OwnField {
  code: string;
  name: L;
  type: 'string' | 'enumeration' | 'money' | 'date' | 'boolean';
  options?: { id: string; name: L }[];
  /** Only a manager may fill it in */
  manager?: true;
  /** A payment figure: changing one takes this check off again */
  check?: string;
}

const l = (mn: string, en: string, ko: string): L => ({ mn, en, ko });
export const SLOTS = [1, 2, 3, 4, 5];
export const PAYMENTS = [1, 2, 3];
const HOW = [
  { id: 'bank', name: l('Дансаар', 'Bank transfer', '계좌이체') }, { id: 'cash', name: l('Бэлнээр', 'Cash', '현금') },
  { id: 'card', name: l('Картаар', 'Card', '카드') },
  { id: 'kakao', name: l('Какао данс', 'Kakao account', '카카오계좌') }, { id: 'mongolia', name: l('Монголд (захирал)', 'In Mongolia (director)', '대표몽골') },
  { id: 'cashmgr', name: l('Бэлнээр, ахлахаар', 'Cash, through the manager', '현금(팀장)') }, { id: 'other', name: l('Бусад', 'Other', '기타') },
];
const ROUNDS = SLOTS.map((n) => ({ id: String(n), name: l(`${n}-р ээлж`, `Round ${n}`, `${n}차`) }));

export const PAY_OK = 'OWN_PAY_OK';
export const PARENT_PHONE = 'OWN_PARENT_PHONE';
export const ENTRY = 'OWN_ENTRY';
/** The columns of the Seoul team's register that Bitrix24 has no field for, or that a manager may have to correct. */
export const CODE = 'OWN_CODE', CANCEL = 'OWN_CANCEL', CANCEL_ON = 'OWN_CANCEL_DATE', CANCEL_WHY = 'OWN_CANCEL_WHY';
export const SIGNED_ON = 'OWN_SIGNED', NUMBER = 'OWN_CONTRACT_NO', HOW_SIGNED = 'OWN_HOW', LANG = 'OWN_LANG', AGENCY = 'OWN_AGENCY';
export const TRANSLATE = 'OWN_TRANSLATE', TR_STATUS = 'OWN_TR_STATUS', TR_NOTE = 'OWN_TR_NOTE', HIDE = 'OWN_HIDE', ACCOUNT = 'OWN_ACCOUNT', LINK = 'OWN_LINK';
/** After the contract, D2 Mongolia and D4: what the consultant follows that Bitrix24 has no field for. */
export const ESSAY = 'OWN_ESSAY', EMBASSY = 'OWN_EMBASSY', NOTARY = 'OWN_NOTARY', EXTRA = 'OWN_EXTRA', EXTRA_OK = 'OWN_EXTRA_OK';

/** The Seoul team keeps the money per student and school, not per student. The 6th line is for a payment that belongs
 *  to no school (a visa change, say). */
export const LINES = [1, 2, 3, 4, 5, 6];
/** What a line of money holds, as the first line's codes. */
export const PER_LINE = ['OWN_SERVICE', 'OWN_EXAM_FEE', 'OWN_CANCEL_FEE', ...PAYMENTS.flatMap((n) => [`OWN_PAY_${n}_DATE`, `OWN_PAY_${n}_SUM`, `OWN_PAY_${n}_HOW`]), PAY_OK,
  'OWN_MEMO', 'OWN_OUT_DATE', 'OWN_OUT_HOW', 'OWN_CANCEL_OUT_DATE', 'OWN_CANCEL_OUT_HOW'];
/** Where line n keeps a value: the first line in the columns the table had before there were lines. */
export const lineCode = (key: string, n: number) => (key === 'OWN_EXAM_FEE' ? `OWN_EXAM_FEE_${n}` : n === 1 ? key : key.replace('OWN_', `OWN_S${n}_`));

/** One line of money. The names carry the line from the second on, so the change log says which school it was. */
function moneyLine(n: number): OwnField[] {
  const at = (mn: string, en: string, ko: string) => (n === 1 ? l(mn, en, ko) : n === 6 ? l(`${mn} (бусад)`, `${en} (other)`, `${ko} (기타)`) : l(`${mn} (${n}-р сургууль)`, `${en} (university ${n})`, `${ko} (${n}지망)`));
  const code = (key: string) => lineCode(key, n);
  const check = code(PAY_OK);
  return [
    { code: code('OWN_SERVICE'), type: 'money', check, name: at('Манай хураамж', 'Our fee', '서비스비용') },
    { code: code('OWN_EXAM_FEE'), type: 'money', check, name: l(`${n}-р сургуулийн шалгалтын хураамж`, `Exam fee, university ${n}`, `${n}지망 전형료`) },
    { code: code('OWN_CANCEL_FEE'), type: 'money', check, name: at('Цуцлалтын хураамж', 'Cancellation fee', '계약취소비용') },
    ...PAYMENTS.flatMap((k): OwnField[] => [
      { code: code(`OWN_PAY_${k}_DATE`), type: 'date', check, name: at(`${k}-р төлбөрийн өдөр`, `Payment ${k}, date`, `${k}차 수령일`) },
      { code: code(`OWN_PAY_${k}_SUM`), type: 'money', check, name: at(`${k}-р төлбөр`, `Payment ${k}`, `${k}차 수령금액`) },
      { code: code(`OWN_PAY_${k}_HOW`), type: 'enumeration', check, options: HOW, name: at(`${k}-р төлбөрийн хэлбэр`, `Payment ${k}, method`, `${k}차 수령방법`) },
    ]),
    { code: check, type: 'boolean', manager: true, name: at('Ахлах шалгасан', 'Checked by manager', '팀장 확인') },
    { code: code('OWN_MEMO'), type: 'string', name: at('Тэмдэглэл', 'Note', '메모') },
    { code: code('OWN_OUT_DATE'), type: 'string', name: at('Сургуульд төлсөн өдөр', 'Paid to the school on', '지불일') },
    { code: code('OWN_OUT_HOW'), type: 'string', name: at('Сургуульд төлсөн хэлбэр', 'Paid to the school by', '지불방법') },
    { code: code('OWN_CANCEL_OUT_DATE'), type: 'string', name: at('Буцаалт хийсэн өдөр', 'Refunded on', '취소 지불일') },
    { code: code('OWN_CANCEL_OUT_HOW'), type: 'string', name: at('Буцаалтын хэлбэр', 'Refunded by', '취소 지불방법') },
  ];
}

export const OWN_FIELDS: OwnField[] = [
  { code: ENTRY, type: 'enumeration', name: l('Шинэ / шилжих', 'New or transfer', '신입/편입'),
    options: [{ id: 'new', name: l('Шинэ', 'New', '신입') }, { id: 'transfer', name: l('Шилжих', 'Transfer', '편입') }] },
  { code: PARENT_PHONE, type: 'string', name: l('Эцэг эхийн утас', "Parent's phone", '부모님 연락처') },
  { code: CODE, type: 'string', name: l('Код', 'Code', '코드') },
  { code: SIGNED_ON, type: 'date', name: l('Гэрээний огноо', 'Contract date', '계약일') },
  { code: NUMBER, type: 'string', name: l('Гэрээний №', 'Contract no.', '계약번호') },
  { code: HOW_SIGNED, type: 'enumeration', name: l('Гэрээ байгуулсан хэлбэр', 'How the contract was made', '계약한 타입'),
    options: [{ id: 'online', name: l('Онлайн', 'Online', '온라인') }, { id: 'visit', name: l('Оффис', 'At the office', '방문') }, { id: 'event', name: l('Эвент', 'Event', 'event') }] },
  { code: LANG, type: 'enumeration', name: l('TOPIK / IELTS', 'TOPIK / IELTS', 'Topik / IELTS'), options: [
    { id: 'none', name: l('Байхгүй', 'None', '없음') }, ...[1, 2, 3, 4, 5, 6].map((n) => ({ id: `t${n}`, name: l(`TOPIK ${n}`, `TOPIK ${n}`, `TOPIK ${n}`) })),
    ...['4.0', '4.5', '5.0', '5.5', '6.0', '6.5', '7.0', '7.5', '8.0', '8.5', '9.0'].map((n) => ({ id: `i${n}`, name: l(`IELTS ${n}`, `IELTS ${n}`, `IELTS ${n}`) })),
    { id: 'soon', name: l('Шалгалт өгөх', 'Test planned', '시험 예정') }] },
  { code: AGENCY, type: 'string', name: l('Анх зуучилсан', 'First agency', '어학업체') },
  { code: TRANSLATE, type: 'boolean', name: l('Орчуулга', 'Translation', '너밍') },
  { code: TR_STATUS, type: 'enumeration', name: l('Орчуулгын төлөв', 'Translation status', '번역 상태'), options: [
    { id: 'met', name: l('Ирж уулзсан', 'Came in', '방문함') }, { id: 'waiting', name: l('Материал хүлээж байна', 'Waiting for papers', '서류 대기') },
    { id: 'doing', name: l('Орчуулж байна', 'Translating', '번역 중') }, { id: 'ready', name: l('Бэлэн болсон', 'Ready', '완료') }, { id: 'sent', name: l('Солонгос явуулсан', 'Sent to Korea', '한국 발송') }] },
  { code: TR_NOTE, type: 'string', name: l('Орчуулгын тэмдэглэл', 'Translation note', '번역 메모') },
  { code: CANCEL, type: 'enumeration', name: l('Гэрээ цуцлалт', 'Cancelled', '계약_취소'), options: [
    { id: 'all', name: l('Гэрээ бүхэлдээ', 'Whole contract', '계약_취소') },
    ...SLOTS.map((n) => ({ id: String(n), name: l(`${n}-р сургууль`, `University ${n}`, `${['첫번째', '두번째', '셋번째', '네번째', '다섯번째'][n - 1]} 접수`) }))] },
  // Text: the team also writes "11 сар" when nobody noted the day
  { code: CANCEL_ON, type: 'string', name: l('Цуцалсан огноо', 'Cancelled on', '계약 취소일') },
  { code: CANCEL_WHY, type: 'string', name: l('Цуцалсан шалтгаан', 'Why cancelled', '취소 사유') },
  { code: ACCOUNT, type: 'string', name: l('Аккаунт', 'Account', 'Account') },
  { code: LINK, type: 'string', name: l('Линк', 'Link', 'LINK') },
  { code: HIDE, type: 'boolean', manager: true, name: l('Хүснэгтээс нуух', 'Leave out of the sheet', '시트에서 숨김') },
  ...SLOTS.map((n): OwnField => ({ code: `OWN_ROUND_${n}`, type: 'enumeration', options: ROUNDS, name: l(`${n}-р сургуулийн ээлж`, `Round, university ${n}`, `${n}지망 차수`) })),
  ...SLOTS.map((n): OwnField => ({ code: `OWN_SCHOLAR_${n}`, type: 'string', name: l(`${n}-р сургуулийн тэтгэлэг %`, `Scholarship %, university ${n}`, `${n}지망 장학금 %`) })),
  { code: ESSAY, type: 'enumeration', name: l('Эссэ', 'Essay', '에세이'), options: [
    { id: 'writing', name: l('Сурагч бичиж байна', 'Student is writing', '학생 작성 중') }, { id: 'checking', name: l('Бид засаж байна', 'We are correcting', '교정 중') }, { id: 'done', name: l('Бэлэн', 'Ready', '완료') }] },
  { code: EMBASSY, type: 'enumeration', name: l('Элчингийн анкет', 'Embassy form', '대사관 신청서'), options: [
    { id: 'filling', name: l('Бөглөж байна', 'Being filled in', '작성 중') }, { id: 'checked', name: l('Шалгасан', 'Checked', '확인함') }, { id: 'given', name: l('Өгсөн', 'Handed in', '제출함') }] },
  { code: NOTARY, type: 'enumeration', name: l('Нотариат', 'Notary', '공증'), options: [
    { id: 'needed', name: l('Хийлгэх хэрэгтэй', 'Needed', '필요') }, { id: 'done', name: l('Хийлгэсэн', 'Done', '완료') }, { id: 'no', name: l('Хэрэггүй', 'Not needed', '불필요') }] },
  { code: EXTRA, type: 'string', name: l('Нэмэлт материал', 'Extra papers', '추가 서류') },
  { code: EXTRA_OK, type: 'boolean', name: l('Нэмэлт материал ирсэн', 'Extra papers are in', '추가 서류 받음') },
  ...LINES.flatMap(moneyLine),
];

/** On a university item these stand for the deal's value of the item's own school slot. */
export const PER_SCHOOL: Record<string, L> = {
  OWN_ROUND: l('Ээлж', 'Round', '차수'), OWN_EXAM_FEE: l('Шалгалтын хураамж', 'Exam fee', '전형료'),
  OWN_SCHOLAR: l('Тэтгэлэг %', 'Scholarship %', '장학금 %'),
};

const BY_CODE = new Map(OWN_FIELDS.map((f) => [f.code, f]));
/** Columns worked out from the student that a typed value corrects: what is typed is kept under the own column. */
export const CORRECTS: Record<string, string> = { SIGNED: SIGNED_ON, CONTRACT_NO: NUMBER };
export const isOwn = (key: string) => key.startsWith('OWN_') || key in CORRECTS;
export const ownField = (key: string) => BY_CODE.get(CORRECTS[key] || (PER_SCHOOL[key] ? `${key}_1` : key));

/** The field as the table's cells and editors read it. */
export function ownDef(key: string, lang: keyof L): FieldDef | undefined {
  const f = ownField(key);
  return f && { label: (PER_SCHOOL[key] || f.name)[lang], type: f.type, multiple: false, mandatory: false,
    ...(f.options ? { items: f.options.map((o) => ({ id: o.id, value: o.name[lang] })) } : {}) };
}

/** The option someone typed or pasted, by its name in any of the three languages ("신입", "1", "дансаар"). */
export function ownOption(key: string, typed: string): string | undefined {
  const s = typed.trim().toLowerCase();
  const names = (o: { id: string; name: L }) => [o.name.mn, o.name.en, o.name.ko].map((n) => n.toLowerCase());
  const opts = ownField(key)?.options || [];
  return (opts.find((o) => o.id === s || names(o).includes(s)) || opts.find((o) => names(o).some((n) => n.startsWith(s))))?.id;
}

const amount = (own: Record<string, string> | undefined, code: string) => Number(own?.[code]) || 0;
export const examFees = (own?: Record<string, string>) => LINES.reduce((s, n) => s + amount(own, `OWN_EXAM_FEE_${n}`), 0);
/** What came in by the payments written here, or null when none is written. */
export const received = (own?: Record<string, string>): number | null =>
  (PAYMENTS.some((n) => own?.[`OWN_PAY_${n}_SUM`]) ? PAYMENTS.reduce((s, n) => s + amount(own, `OWN_PAY_${n}_SUM`), 0) : null);
