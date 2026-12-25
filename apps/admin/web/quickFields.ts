// The Bitrix24 fields behind the sheet's intake, degree and "not paid yet" quick filters, per table, and how a row is
// matched against them. Field codes and stage IDs are the portal's own (docs/BITRIX24_FIELDS.md, shared/presets.ts).
import { isEmpty, pipelineOf, type FieldDef, type Portal } from '../shared/portal';
import type { Row } from './lib';

/** Quick filters that read more than one field, matched here rather than by a single field's value. */
export const INTAKE = 'INTAKE';
export { OUTSTANDING } from './sheetPanel';

/** Элсэлтийн он (list 47) and Элсэлтийн улирал (list 49) on each table. */
export const INTAKE_FIELDS: Record<number, { year: string; season: string }> = {
  2: { year: 'UF_CRM_1785654583', season: 'UF_CRM_1785654620' },
  1050: { year: 'UF_CRM_13_1788959711', season: 'UF_CRM_13_1786430257' },
  1046: { year: 'UF_CRM_11_1785659473', season: 'UF_CRM_11_1785659504' },
  1042: { year: 'UF_CRM_9_1788071172', season: 'UF_CRM_9_1787546688' },
};

/** Элсэн орох хөтөлбөр: Бакалавр, Магистр, Доктор, Коллеж (list 61; an enumeration on 1042). */
export const PROGRAM_FIELD: Record<number, string> = {
  2: 'UF_CRM_1785657202',
  1050: 'UF_CRM_13_1788612651',
  1046: 'UF_CRM_11_1788612375',
  1042: 'UF_CRM_9_1787546589',
};

export type DueKind = 'regFee' | 'tuition' | 'agency';

/** A payment the student still owes: in the pipeline's payment stage or any later stage (lost ones aside), and not
 *  marked paid. `paid` is a date field (empty = not paid) or a yes/no list (anything but the yes option = not paid). */
export interface Due {
  id: string; kind: DueKind; entityTypeId: number; categoryId: number;
  /** The stage where the payment is asked for */
  from: string;
  paid: string;
  /** Only rows with an amount to pay (the deal's total) */
  amount?: boolean;
  /** A fee-type list whose "… - 0₮" options mean there's nothing to pay */
  feeType?: string;
}

export const DUES: Due[] = [
  // Seoul deals: 4.2 ХУРААМЖ ТӨЛӨХ, and confirmed deals that went ahead without a fee date ("deferred" in finance)
  { id: 'kr-fee', kind: 'regFee', entityTypeId: 2, categoryId: 9, from: 'C9:PREPAYMENT_INVOICE', paid: 'UF_CRM_1789181770267', amount: true },
  // Seoul school items: the chosen school's tuition (⭐ Сургалтын төлбөр төлсөн эсэх)
  { id: 'kr-tuition', kind: 'tuition', entityTypeId: 1050, categoryId: 27, from: 'DT1050_27:SUCCESS', paid: 'UF_CRM_13_1792000384759' },
  // Mongolia main class: 1.6 СУРГАЛТЫН ТӨЛБӨР ТӨЛӨХ (⭐ Сургалтын төлбөр төлсөн эсэх)
  { id: 'mn-tuition', kind: 'tuition', entityTypeId: 1046, categoryId: 25, from: 'DT1046_25:UC_N5RWDO', paid: 'UF_CRM_11_1792013597956' },
  // Mongolia main class: the agency fee, due after 1.5 СУРГУУЛЬ ГАРСАН (Зуучлалын төлбөр төлсөн өдөр)
  { id: 'mn-agency-school', kind: 'agency', entityTypeId: 1046, categoryId: 25, from: 'DT1046_25:UC_1NFBPZ', paid: 'UF_CRM_11_1792015603677', feeType: 'UF_CRM_11_1792015589588' },
  // Mongolia main class, visa: 2.3 ВИЗ ГАРСАН: ЗУУЧЛАЛЫН ТӨЛБӨР (Зуучлалын төлбөр төлсөн өдөр)
  { id: 'mn-agency', kind: 'agency', entityTypeId: 1046, categoryId: 31, from: 'DT1046_31:NEW', paid: 'UF_CRM_11_1792015603677', feeType: 'UF_CRM_11_1792015589588' },
  // Language programme, visa: 2.3 ЗУУЧЛАЛЫН ХӨЛС (ЗУУЧЛАЛЫН ТӨЛБӨР ТӨЛСӨН ЭСЭХ)
  { id: 'd4-agency', kind: 'agency', entityTypeId: 1042, categoryId: 21, from: 'DT1042_21:PREPARATION', paid: 'UF_CRM_9_1790883872247', feeType: 'UF_CRM_9_1787908663068' },
];

const YES = /^(тийм|төлсөн)$/i;
const FREE = /-\s*0\s*₮$/;

/** A payment rule worked out against the portal: which stages count, which option means paid, which fee types are free. */
export interface DueRule { due: Due; stages: Set<string>; yes: Set<string> | null; free: Set<string> }

/** Null when the portal lacks the pipeline, the stage or the field, so the choice isn't offered at all. */
export function dueRule(portal: Portal | undefined, due: Due): DueRule | null {
  if (!portal) return null;
  const pipe = pipelineOf(portal, due.entityTypeId, due.categoryId);
  const fields = portal.fields[String(due.entityTypeId)] || {};
  const paid = fields[due.paid];
  if (!pipe || !paid) return null;
  const ordered = [...pipe.stages].sort((a, b) => a.sort - b.sort);
  const at = ordered.findIndex((s) => s.id === due.from);
  if (at < 0) return null;
  const stages = new Set(ordered.slice(at).filter((s) => s.semantics !== 'failure').map((s) => s.id));
  let yes: Set<string> | null = null;
  if (paid.type === 'enumeration') {
    yes = new Set((paid.items || []).filter((i) => YES.test(i.value.trim())).map((i) => i.id));
    if (!yes.size) return null; // no option reads as "paid": can't tell
  } else if (paid.type !== 'date' && paid.type !== 'datetime') return null;
  const ft: FieldDef | undefined = due.feeType ? fields[due.feeType] : undefined;
  const free = new Set((ft?.items || []).filter((i) => FREE.test(i.value.trim())).map((i) => i.id));
  return { due, stages, yes, free };
}

/** Whether a row still owes this payment. */
export function owes(r: Row, rule: DueRule): boolean {
  const { due } = rule;
  if (r.entityTypeId !== due.entityTypeId || r.categoryId !== due.categoryId || !rule.stages.has(r.stageId)) return false;
  const v = r.values?.[due.paid];
  if (rule.yes ? [v].flat().some((x) => rule.yes!.has(String(x))) : !isEmpty(v)) return false;
  if (due.feeType && rule.free.has(String(r.values?.[due.feeType] ?? ''))) return false;
  if (due.amount && !(Number(r.opportunity) > 0)) return false;
  return true;
}

/** The fields each table's quick filters read, so the server sends them. */
export function quickColumns(et: number | undefined): string[] {
  if (et === undefined) return [];
  const out: string[] = [];
  const i = INTAKE_FIELDS[et];
  if (i) out.push(i.year, i.season);
  if (PROGRAM_FIELD[et]) out.push(PROGRAM_FIELD[et]);
  for (const d of DUES) if (d.entityTypeId === et) out.push(d.paid, ...(d.feeType ? [d.feeType] : []));
  return [...new Set(out)];
}

// ---------- intake: one choice for year and season together
// A choice is "year|season": "455|473" is 2027 Хавар, "455|*" every season of 2027, "455|" 2027 with no season set,
// "|473" Хавар with no year set.
const one = (v: unknown) => String([v].flat()[0] ?? '');
export function intakeOf(r: Row): { year: string; season: string } | null {
  const f = INTAKE_FIELDS[r.entityTypeId];
  return f ? { year: one(r.values?.[f.year]), season: one(r.values?.[f.season]) } : null;
}
export function intakeOk(r: Row, key: string): boolean {
  const i = intakeOf(r);
  if (!i) return false;
  const [y, s = ''] = key.split('|');
  return i.year === y && (s === '*' || i.season === s);
}

export interface IntakeOption { key: string; year: string; season: string; n: number }
/** The intakes found in these rows: per year, every season (when there's more than one), then each season. Years in the
 *  list's order by name, seasons in the list's own order; no year comes last. */
export function intakeOptions(rows: Row[], yearName: (id: string) => string): IntakeOption[] {
  const byYear = new Map<string, Map<string, number>>();
  for (const r of rows) {
    const i = intakeOf(r);
    if (!i || (!i.year && !i.season)) continue;
    const m = byYear.get(i.year) || new Map<string, number>();
    m.set(i.season, (m.get(i.season) || 0) + 1);
    byYear.set(i.year, m);
  }
  const num = (x: string) => (x === '' ? Infinity : Number(x) || 0);
  const years = [...byYear.keys()].sort((a, b) => (a === '' ? 1 : b === '' ? -1 : yearName(a).localeCompare(yearName(b), undefined, { numeric: true })));
  const out: IntakeOption[] = [];
  for (const y of years) {
    const seasons = byYear.get(y)!;
    const keys = [...seasons.keys()].sort((a, b) => num(a) - num(b));
    if (y && keys.length > 1) out.push({ key: `${y}|*`, year: y, season: '*', n: [...seasons.values()].reduce((a, b) => a + b, 0) });
    for (const s of keys) out.push({ key: `${y}|${s}`, year: y, season: s, n: seasons.get(s)! });
  }
  return out;
}
