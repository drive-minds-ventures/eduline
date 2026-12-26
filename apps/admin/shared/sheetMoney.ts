// The Seoul team's money, worked out the way their spreadsheet does it: one line per student and school, our own fee as
// the contract charges it, the universities' exam fees from the team's list, and the fee for a cancelled contract. What
// someone types in a cell always wins over what is worked out here.
import { LINES, PAYMENTS, SLOTS, lineCode } from './ownFields';

/** One school in the team's list. Empty (null): the list doesn't say, so the cell stays empty. The service fees are what
 *  the team's own spreadsheet says; the contract's price list decides, and Settings → Prices shows them beside a gap. */
export interface SheetPrice { key: string; name: string; nameKo: string; examUg: number | null; examGrad: number | null; serviceUg: number | null; serviceGrad: number | null }
/** The numbers behind our fee (Settings → Rules, "fees.kr.…"). */
export interface FeeRules {
  /** A school with no price in the list */
  missing: number;
  /** Each free school after the first */
  step: number;
  /** A school with the full fee, and what each later one costs */
  full: number; fullAgain: number;
  /** Kept when the whole contract is cancelled */
  cancelled: number;
}
export const FEE_RULES: FeeRules = { missing: 300000, step: 50000, full: 300000, fullAgain: 150000, cancelled: 50000 };

/** A row of the contract's price list (Settings → Prices, Seoul). schoolIds: the school's option in each of the five lists. */
export interface ContractPrice { id: number; program: string; schoolIds: number[]; price: number }

const NO_SECOND = '987'; // "no second school", an option of the second list only
const OTHER = ['217', '1441', '335', '393', '451']; // "Бусад" in each list: the school's name is typed beside it

/** What each chosen school costs; null where none is chosen, or one is chosen a second time. The same steps as the
 *  server's seoulFees (backend crm/seoul_fee.go), which makes the contract; one file of cases tests both. */
export function seoulFees(slots: string[], program: string, others: string[], prices: ContractPrice[], rules: FeeRules, discount = 0): (number | null)[] {
  const seen = new Set<string>();
  let free = 0, full = 0;
  return SLOTS.map((_, n) => {
    const id = slots[n] || '';
    if (!/^[1-9]\d*$/.test(id) || (n === 1 && id === NO_SECOND)) return null;
    const rows = prices.filter((p) => p.schoolIds.includes(Number(id)));
    const row = rows.find((p) => p.program === program) ?? rows.find((p) => p.program === '*');
    const key = id === OTHER[n] ? `other:${others[n]?.trim().toLowerCase() || n}` : rows.length ? `school:${Math.min(...rows.flatMap((p) => p.schoolIds))}` : `option:${id}`;
    if (seen.has(key)) return null;
    seen.add(key);
    let price = row ? row.price : rules.missing;
    if (price === 0) price = free++ ? rules.step : 0;
    else if (price >= rules.full) price = full++ ? Math.min(price, rules.fullAgain) : price;
    return Math.round(price * (100 - discount)) / 100;
  });
}

/** A contract that is made keeps its amount, whatever the prices say now: the lines are brought to it, the later schools first. */
export function toContract(fees: (number | null)[], amount: number): (number | null)[] {
  const out = [...fees];
  let left = out.reduce<number>((s, v) => s + (v ?? 0), 0) - amount;
  for (let i = out.length - 1; i >= 0 && left > 0; i--) { const cut = Math.min(out[i] ?? 0, left); if (cut) { out[i] = out[i]! - cut; left -= cut; } }
  if (left < 0) { const at = Math.max(0, out.findIndex((v) => v !== null)); out[at] = (out[at] ?? 0) - left; }
  return out;
}

export interface Fees { service: number | null; exam: number | null; cancel: number | null }
const NONE: Fees = { service: null, exam: null, cancel: null };

/** The fees of a student's five schools ("" = no school there) and of the line that belongs to none. */
export function autoFees(schools: string[], service: (number | null)[], grad: boolean, cancelled: boolean, prices: Map<string, SheetPrice>, rules: FeeRules = FEE_RULES): Fees[] {
  return LINES.map((n) => {
    const key = schools[n - 1] || '';
    if (cancelled) return n === 1 ? { service: 0, exam: 0, cancel: rules.cancelled } : key ? { service: 0, exam: 0, cancel: null } : NONE;
    const p = key ? prices.get(key) : undefined;
    // The same school chosen again (another round, another major) has its exam fee again, but our fee once
    return { service: service[n - 1] ?? (key ? 0 : null), exam: (p && (grad ? p.examGrad : p.examUg)) ?? null, cancel: null };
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
