// What a row of the accountants' list is about: how much, in which currency, and what the fee type or discount says.
import type { FieldDef, Portal } from '../shared/portal';
import { fieldDef, type Row } from './lib';

const AMOUNT_FIELD = 'UF_CRM_1787839771845';
const FEE_TYPE_FIELDS = ['UF_CRM_1789377157591', 'UF_CRM_1787840057199'];
/** Хөнгөлөлт % (Урамшуулал): D2 Korea's discount, which replaced its fee-type list */
const DISCOUNT_FIELD = 'UF_CRM_1795152770637';
/** Зуучлалын төлбөрийн төрөл, by smart process: its options say the amount ("Үндсэн - 990,000₮") */
const AGENCY_FEE: Record<number, string> = { 1042: 'UF_CRM_9_1787908663068', 1046: 'UF_CRM_11_1792015589588' };

export const PAY_COLUMNS = [AMOUNT_FIELD, ...FEE_TYPE_FIELDS, DISCOUNT_FIELD, ...Object.values(AGENCY_FEE)];

const option = (def: FieldDef | undefined, v: unknown) => def?.items?.find((x) => x.id === String([v].flat()[0] ?? ''))?.value || '';

/** The amount an option's name ends with: "Гэр бүлийн тэтгэлэг - 850,000₮" is 850000; null when it says none. */
export function optionAmount(label: string): number | null {
  const m = /-\s*([\d,]+)\s*₮$/.exec(label.trim());
  return m ? Number(m[1].replaceAll(',', '')) : null;
}

export interface PayFacts {
  amount: number;
  currency: string;
  /** Nothing to pay: a 100% discount or a "0₮" fee type. It still has to be confirmed. */
  free: boolean;
  feeType: string;
  discount: number;
}

export function payFacts(portal: Portal | undefined, r: Row): PayFacts {
  const agency = AGENCY_FEE[r.entityTypeId];
  const code = agency ?? FEE_TYPE_FIELDS.find((c) => r.values?.[c]);
  const feeType = code ? option(fieldDef(portal, r.entityTypeId, code), r.values?.[code]) : '';
  const discount = r.entityTypeId === 2 ? Number(r.values?.[DISCOUNT_FIELD]) || 0 : 0;
  const [field, fieldCurrency] = String(r.values?.[AMOUNT_FIELD] ?? '').split('|');
  const named = optionAmount(feeType);
  const amount = Number(r.opportunity) > 0 ? Number(r.opportunity) : Number(field) > 0 ? Number(field) : (agency && named) || 0;
  // A record without a currency: the programme's own (only the Korean one is paid in won).
  const currency = (Number(r.opportunity) > 0 ? r.currencyId : fieldCurrency) || (r.entityTypeId === 2 && r.categoryId === 9 ? 'KRW' : 'MNT');
  return { amount, currency, free: discount >= 100 || (!amount && named === 0), feeType, discount };
}

/** What "Дүн оруулах" asks for: the deal's amount, or the fee type that sets the agency fee; null when only the card can. */
export const amountQuestion = (r: Row): string | null => (r.entityTypeId === 2 ? 'OPPORTUNITY' : AGENCY_FEE[r.entityTypeId] ?? null);

/** Our own number for a deal Bitrix24 hasn't numbered yet starts here (CRM_OWN_IDS). */
const OWN_IDS = 90_000_000;

/** The contract's number as the app tells the student to write it. A contract Bitrix24 made is numbered by its deal. */
export function contractNumber(r: Row): string {
  if (r.contractCode) return r.contractCode;
  const year = String(r.createdTime ?? '').slice(0, 4);
  return r.entityTypeId === 2 && /^\d{4}$/.test(year) && r.id < OWN_IDS ? `${year}/${r.id}` : '';
}
