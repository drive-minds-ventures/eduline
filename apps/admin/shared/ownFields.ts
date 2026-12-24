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
  /** A payment figure: changing one takes the manager's check off again */
  pay?: true;
}

const l = (mn: string, en: string, ko: string): L => ({ mn, en, ko });
export const SLOTS = [1, 2, 3, 4, 5];
export const PAYMENTS = [1, 2, 3];
const HOW = [
  { id: 'bank', name: l('Дансаар', 'Bank transfer', '계좌이체') }, { id: 'cash', name: l('Бэлнээр', 'Cash', '현금') },
  { id: 'card', name: l('Картаар', 'Card', '카드') },
];
const ROUNDS = SLOTS.map((n) => ({ id: String(n), name: l(`${n}-р ээлж`, `Round ${n}`, `${n}차`) }));

export const PAY_OK = 'OWN_PAY_OK';
export const PARENT_PHONE = 'OWN_PARENT_PHONE';
export const ENTRY = 'OWN_ENTRY';

export const OWN_FIELDS: OwnField[] = [
  { code: ENTRY, type: 'enumeration', name: l('Шинэ / шилжих', 'New or transfer', '신입/편입'),
    options: [{ id: 'new', name: l('Шинэ', 'New', '신입') }, { id: 'transfer', name: l('Шилжих', 'Transfer', '편입') }] },
  { code: PARENT_PHONE, type: 'string', name: l('Эцэг эхийн утас', "Parent's phone", '부모님 연락처') },
  ...SLOTS.map((n): OwnField => ({ code: `OWN_ROUND_${n}`, type: 'enumeration', options: ROUNDS, name: l(`${n}-р сургуулийн ээлж`, `Round, university ${n}`, `${n}지망 차수`) })),
  ...SLOTS.map((n): OwnField => ({ code: `OWN_EXAM_FEE_${n}`, type: 'money', pay: true, name: l(`${n}-р сургуулийн шалгалтын хураамж`, `Exam fee, university ${n}`, `${n}지망 전형료`) })),
  ...PAYMENTS.flatMap((n): OwnField[] => [
    { code: `OWN_PAY_${n}_DATE`, type: 'date', pay: true, name: l(`${n}-р төлбөрийн өдөр`, `Payment ${n}, date`, `${n}차 수령일`) },
    { code: `OWN_PAY_${n}_SUM`, type: 'money', pay: true, name: l(`${n}-р төлбөр`, `Payment ${n}`, `${n}차 수령금액`) },
    { code: `OWN_PAY_${n}_HOW`, type: 'enumeration', pay: true, options: HOW, name: l(`${n}-р төлбөрийн хэлбэр`, `Payment ${n}, method`, `${n}차 수령방법`) },
  ]),
  { code: PAY_OK, type: 'boolean', manager: true, name: l('Ахлах шалгасан', 'Checked by manager', '팀장 확인') },
];

/** On a university item these stand for the deal's value of the item's own school slot. */
export const PER_SCHOOL: Record<string, L> = {
  OWN_ROUND: l('Ээлж', 'Round', '차수'), OWN_EXAM_FEE: l('Шалгалтын хураамж', 'Exam fee', '전형료'),
};

const BY_CODE = new Map(OWN_FIELDS.map((f) => [f.code, f]));
export const isOwn = (key: string) => key.startsWith('OWN_');
export const ownField = (key: string) => BY_CODE.get(PER_SCHOOL[key] ? `${key}_1` : key);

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
export const examFees = (own?: Record<string, string>) => SLOTS.reduce((s, n) => s + amount(own, `OWN_EXAM_FEE_${n}`), 0);
/** What came in by the payments written here, or null when none is written. */
export const received = (own?: Record<string, string>): number | null =>
  (PAYMENTS.some((n) => own?.[`OWN_PAY_${n}_SUM`]) ? PAYMENTS.reduce((s, n) => s + amount(own, `OWN_PAY_${n}_SUM`), 0) : null);
