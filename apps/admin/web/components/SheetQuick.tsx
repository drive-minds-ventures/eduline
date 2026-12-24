// Quick filters at the top of the sheet's panel: university, intake, degree, days in stage, created, contact-again date,
// payments not made yet and, for managers, whose students. Each one is a single choice that adds up with the panel's
// items and the toolbar's filters.
import { useT } from '../i18n';
import { UNIVERSITY_TYPES } from '../university';
import { visibleFields } from '../sheet';
import { QUICK, RECONTACT, UNIVERSITY, closedAfter, quickCond, setQuick, stallCond, stallOf, STALL_CHOICES, isMine, type Stall } from '../sheetPanel';
import type { Cond, SheetConfig } from '../../shared/presets';
import type { Portal } from '../../shared/portal';
import type { Me } from '../lib';
import type { WebPreset } from '../sheet';
import { INTAKE, OUTSTANDING } from '../quickFields';

type T = ReturnType<typeof useT>['t'];

/** Names for the values quick filters hold: a university, a person, an intake, a payment, a list option. */
export interface QuickNames {
  uni: (key: string) => string; person: (id: string) => string; intake: (key: string) => string; due: (id: string) => string;
  value: (field: string, id: string) => string;
}

/** What a quick filter's chip is called in the filter bar; undefined leaves it to the field's own name. */
export function quickLabel(f: Cond, t: T): string | undefined {
  return f.field === UNIVERSITY ? t.university : f.field === INTAKE ? t.qIntake : f.field === OUTSTANDING ? t.qOutstanding : undefined;
}

/** How a quick filter reads on its chip in the filter bar. */
export function quickSummary(f: Cond, t: T, names: QuickNames): string {
  const v = f.value;
  const list = (name: (x: string) => string) => ((v as string[]) || []).map(String).map(name).join(', ');
  if (f.field === UNIVERSITY) return list(names.uni);
  if (f.field === 'ASSIGNED') return list(names.person);
  if (f.field === INTAKE) return list(names.intake);
  if (f.field === OUTSTANDING) return list(names.due);
  if (f.op === 'is') return list((x) => names.value(f.field, x));
  if (f.field === 'DAYS_IN_STAGE') return f.op === 'lte' ? t.movedRecently : t.stalledN(Number(v));
  if (f.op === 'inMonth') return Number(v) === 0 ? t.thisMonth : t.lastMonth;
  if (f.op === 'month') return String(v).replace('-', '.');
  if (f.op === 'withinDays') return t.lastNDays(Number(v));
  if (f.op === 'olderThan') return t.overdue;
  if (f.op === 'next') return t.nextNDays(Number(v));
  if (f.op === 'notEmpty') return t.hasDate;
  return String(v ?? '');
}

const CREATED: Record<string, Omit<Cond, 'field' | 'from'>> = {
  m0: { op: 'inMonth', value: 0 }, m1: { op: 'inMonth', value: -1 }, d7: { op: 'withinDays', value: 7 }, d30: { op: 'withinDays', value: 30 },
};
const RECONTACT_CHOICES: Record<string, Omit<Cond, 'field' | 'from'>> = {
  overdue: { op: 'olderThan', value: 0 }, next7: { op: 'next', value: 7 }, any: { op: 'notEmpty' },
};
const keyOf = (map: Record<string, Omit<Cond, 'field' | 'from'>>, c?: Cond) =>
  (c && Object.entries(map).find(([, x]) => x.op === c.op && (x.value ?? null) === (c.value ?? null))?.[0]) || '';

/** A choice in a quick filter's list: its value, its name and how many rows in the table have it. */
export interface QuickOption { key: string; name: string; n?: number }

export function QuickFilters({ cfg, et, portal, me, unis, intakes, degree, dues, people, presets, onChange }: {
  cfg: SheetConfig; et: number; portal?: Portal; me: Me;
  unis: { key: string; name: string; n: number }[];
  /** The intakes found in the table (none hides the choice) */
  intakes: QuickOption[];
  /** The degree field and its options found in the table */
  degree?: { field: string; label: string; options: QuickOption[] };
  /** The payments this table tracks (none hides the choice) */
  dues: QuickOption[];
  /** Whose students can be picked (managers only); empty hides the choice */
  people: { id: string; name: string }[];
  /** The panel's items, to tell whether one of them still needs closed deals */
  presets: WebPreset[];
  onChange: (next: SheetConfig) => void;
}) {
  const { t } = useT();
  const uni = (quickCond(cfg, UNIVERSITY)?.value as string[] | undefined)?.[0] || '';
  const stall = stallOf(quickCond(cfg, 'DAYS_IN_STAGE'));
  const created = keyOf(CREATED, quickCond(cfg, 'CREATED'));
  const hasRecontact = visibleFields(portal, me, et).some(([c]) => c === RECONTACT);
  const recontact = keyOf(RECONTACT_CHOICES, quickCond(cfg, RECONTACT));
  const person = (quickCond(cfg, 'ASSIGNED')?.value as string[] | undefined)?.[0] || '';
  const intake = (quickCond(cfg, INTAKE)?.value as string[] | undefined)?.[0] || '';
  const deg = degree ? (quickCond(cfg, degree.field)?.value as string[] | undefined)?.[0] || '' : '';
  const due = (quickCond(cfg, OUTSTANDING)?.value as string[] | undefined)?.[0] || '';
  const any = cfg.filters.some((f) => f.from === QUICK);

  // A choice that's on stays in its list even when no row has it any more (a saved view, a changed record)
  const keep = (opts: QuickOption[], v: string, name: string): [string, string][] =>
    [...opts, ...(v && !opts.some((o) => o.key === v) ? [{ key: v, name }] : [])].map((o) => [o.key, o.n !== undefined ? `${o.name} · ${o.n}` : o.name]);

  const select = (id: string, label: string, value: string, opts: [string, string][], set: (v: string) => void, hint?: string) => (
    <label className={`quick-row ${value ? 'on' : ''}`} htmlFor={id} title={hint}>
      <span className="quick-label">{label}</span>
      <select id={id} value={value} onChange={(e) => set(e.target.value)}>
        <option value="">{t.anyValue}</option>
        {opts.map(([v, l]) => <option key={v} value={v}>{l}</option>)}
      </select>
    </label>
  );

  return (
    <div className="quick" role="group" aria-label={t.quickFilters}>
      <div className="views-label quick-head">
        <span>{t.quickFilters}</span>
        {any && <button className="link-btn" onClick={() => { const next = { ...cfg, filters: cfg.filters.filter((f) => f.from !== QUICK) }; onChange({ ...next, closed: closedAfter(cfg, next, presets) }); }}>{t.clearQuick}</button>}
      </div>
      {UNIVERSITY_TYPES.includes(et) && select('q-uni', t.university, uni, keep(unis, uni, uni),
        (v) => onChange(setQuick(cfg, UNIVERSITY, v ? { op: 'is', value: [v] } : null)))}
      {(intakes.length > 0 || intake) && select('q-intake', t.qIntake, intake, keep(intakes, intake, intake),
        (v) => onChange(setQuick(cfg, INTAKE, v ? { op: 'is', value: [v] } : null)))}
      {degree && (degree.options.length > 0 || deg) && select('q-degree', degree.label, deg, keep(degree.options, deg, deg),
        (v) => onChange(setQuick(cfg, degree.field, v ? { op: 'is', value: [v] } : null)))}
      {select('q-stall', t.cols.DAYS_IN_STAGE, stall, STALL_CHOICES.filter(Boolean).map((s) => [s, s.startsWith('lte') ? t.movedRecently : t.stalledN(Number(s.slice(3)))]),
        (v) => onChange(setQuick(cfg, 'DAYS_IN_STAGE', stallCond(v as Stall))))}
      {select('q-created', t.cols.CREATED, created, [['m0', t.thisMonth], ['m1', t.lastMonth], ['d7', t.lastNDays(7)], ['d30', t.lastNDays(30)]],
        (v) => onChange(setQuick(cfg, 'CREATED', v ? CREATED[v] : null)))}
      {hasRecontact && select('q-recontact', portal?.fields[String(et)]?.[RECONTACT]?.label || RECONTACT, recontact,
        [['overdue', t.overdue], ['next7', t.nextNDays(7)], ['any', t.hasDate]],
        // Most students to contact again sit in closed deals, so the table takes those in while this is set
        (v) => { const next = setQuick(cfg, RECONTACT, v ? RECONTACT_CHOICES[v] : null); onChange({ ...next, closed: v ? true : closedAfter(cfg, next, presets) }); }, t.recontactClosedHint)}
      {dues.length > 0 && select('q-due', t.qOutstanding, due, keep(dues, due, due),
        // Confirmed deals and chosen schools are closed rows, so the table takes those in while this is set
        (v) => { const next = setQuick(cfg, OUTSTANDING, v ? { op: 'is', value: [v] } : null); onChange({ ...next, closed: v ? true : closedAfter(cfg, next, presets) }); }, t.qOutstandingHint)}
      {people.length > 1 && select('q-person', t.cols.ASSIGNED, person, people.map((p) => [p.id, p.name]),
        // Picking a person replaces "only mine"
        (v) => onChange(setQuick({ ...cfg, filters: v ? cfg.filters.filter((f) => !isMine(f)) : cfg.filters }, 'ASSIGNED', v ? { op: 'is', value: [v] } : null)))}
    </div>
  );
}
