// The Seoul team's money, worked out the way their spreadsheet does it: one line per student and school, the fees from
// the price list, the discounts for the second and later schools, and the fee for a cancelled contract. What someone
// types in a cell always wins over what is worked out here.
import { LINES, PAYMENTS, SLOTS, lineCode } from './ownFields';

/** One school in the price list. Empty (null): the list doesn't say, so the cell stays empty. */
export interface SheetPrice { key: string; name: string; nameKo: string; examUg: number | null; examGrad: number | null; serviceUg: number | null; serviceGrad: number | null }
/** The numbers in the team's rules; managers change them beside the price list. */
export interface FeeRules {
  /** A school with no fee: the 1st, 2nd, 3rd… of a student costs this much */
  free: number[];
  /** A school with the full fee, and what it costs after another one with the full fee */
  full: number; fullAgain: number;
  /** Kept when the whole contract is cancelled */
  cancelled: number;
}
export const FEE_RULES: FeeRules = { free: [0, 50000, 100000, 150000, 200000], full: 300000, fullAgain: 150000, cancelled: 50000 };

export interface Fees { service: number | null; exam: number | null; cancel: number | null }
const NONE: Fees = { service: null, exam: null, cancel: null };

/** The fees of a student's five schools ("" = no school there) and of the line that belongs to none. */
export function autoFees(schools: string[], grad: boolean, cancelled: boolean, prices: Map<string, SheetPrice>, rules: FeeRules = FEE_RULES): Fees[] {
  const seen = new Set<string>();
  let free = 0, full = 0;
  return LINES.map((n) => {
    const key = schools[n - 1] || '';
    if (cancelled) return n === 1 ? { service: 0, exam: 0, cancel: rules.cancelled } : key ? { service: 0, exam: 0, cancel: null } : NONE;
    const p = key ? prices.get(key) : undefined;
    if (!p) return NONE;
    const price = grad ? p.serviceGrad : p.serviceUg;
    let service = price;
    // The same school twice (another round, another major) costs its own price again and moves nobody up
    if (!seen.has(key)) {
      if (price === 0) service = rules.free[Math.min(free++, rules.free.length - 1)] ?? 0;
      else if (price === rules.full) service = full++ ? rules.fullAgain : price;
    }
    seen.add(key);
    return { service, exam: grad ? p.examGrad : p.examUg, cancel: null };
  });
}

export interface LineMoney { service: number; exam: number; cancel: number; due: number; received: number; owed: number }
const num = (v: unknown) => Number(v) || 0;

/** One line as the sheet shows it: typed values first, then the worked-out ones. */
export function lineMoney(own: Record<string, string> | undefined, auto: Fees | undefined, n: number): LineMoney {
  const v = (key: string, a?: number | null) => num(own?.[lineCode(key, n)] ?? a);
  const service = v('OWN_SERVICE', auto?.service), exam = v('OWN_EXAM_FEE', auto?.exam), cancel = v('OWN_CANCEL_FEE', auto?.cancel);
  const received = PAYMENTS.reduce((s, k) => s + v(`OWN_PAY_${k}_SUM`), 0);
  const due = service + exam + cancel;
  return { service, exam, cancel, due, received, owed: due - received };
}
/** A student's lines added up. */
export function allMoney(own: Record<string, string> | undefined, auto: Fees[]): LineMoney {
  const out: LineMoney = { service: 0, exam: 0, cancel: 0, due: 0, received: 0, owed: 0 };
  for (const n of LINES) { const m = lineMoney(own, auto[n - 1], n); for (const k of Object.keys(out) as (keyof LineMoney)[]) out[k] += m[k]; }
  return out;
}
/** Which lines a student has: one per school and any that something was written on; the first when there are none. */
export function linesOf(own: Record<string, string> | undefined, schools: string[]): number[] {
  const written = Object.entries(own || {}).filter(([, v]) => !!v).map(([k]) => k);
  const on = (n: number) => written.some((k) => k === `OWN_EXAM_FEE_${n}` || (n === 1 ? /^OWN_(PAY_|SERVICE|MEMO|OUT_|CANCEL_(FEE|OUT))/.test(k) : k.startsWith(`OWN_S${n}_`)));
  const out = LINES.filter((n) => (n <= SLOTS.length && !!schools[n - 1]) || on(n));
  return out.length ? out : [1];
}
