// Quick filters at the top of the sheet's panel: university, days in stage, created, contact-again date and,
// for managers, whose students. Each one is a single choice that adds up with the panel's items and the toolbar's filters.
import { useT } from '../i18n';
import { UNIVERSITY_TYPES } from '../university';
import { visibleFields } from '../sheet';
import { QUICK, RECONTACT, UNIVERSITY, closedAfter, quickCond, setQuick, stallCond, stallOf, STALL_CHOICES, isMine, type Stall } from '../sheetPanel';
import type { Cond, SheetConfig } from '../../shared/presets';
import type { Portal } from '../../shared/portal';
import type { Me } from '../lib';
import type { WebPreset } from '../sheet';

type T = ReturnType<typeof useT>['t'];

export { RECONTACT };

/** How a quick filter reads on its chip in the filter bar. */
export function quickSummary(f: Cond, t: T, uniName: (k: string) => string, personName: (id: string) => string): string {
  const v = f.value;
  if (f.field === UNIVERSITY) return ((v as string[]) || []).map(uniName).join(', ');
  if (f.field === 'ASSIGNED') return ((v as string[]) || []).map(personName).join(', ');
  if (f.field === 'DAYS_IN_STAGE') return f.op === 'lte' ? t.movedRecently : t.stalledN(Number(v));
  if (f.op === 'inMonth') return Number(v) === 0 ? t.thisMonth : t.lastMonth;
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

export function QuickFilters({ cfg, et, portal, me, unis, people, presets, onChange }: {
  cfg: SheetConfig; et: number; portal?: Portal; me: Me;
  unis: { key: string; name: string; n: number }[];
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
  const any = cfg.filters.some((f) => f.from === QUICK);
  const uniList = uni && !unis.some((u) => u.key === uni) ? [...unis, { key: uni, name: uni, n: 0 }] : unis;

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
      {UNIVERSITY_TYPES.includes(et) && select('q-uni', t.university, uni, uniList.map((u) => [u.key, u.n ? `${u.name} · ${u.n}` : u.name]),
        (v) => onChange(setQuick(cfg, UNIVERSITY, v ? { op: 'is', value: [v] } : null)))}
      {select('q-stall', t.cols.DAYS_IN_STAGE, stall, STALL_CHOICES.filter(Boolean).map((s) => [s, s === 'lte3' ? t.movedRecently : t.stalledN(Number(s.slice(3)))]),
        (v) => onChange(setQuick(cfg, 'DAYS_IN_STAGE', stallCond(v as Stall))))}
      {select('q-created', t.cols.CREATED, created, [['m0', t.thisMonth], ['m1', t.lastMonth], ['d7', t.lastNDays(7)], ['d30', t.lastNDays(30)]],
        (v) => onChange(setQuick(cfg, 'CREATED', v ? CREATED[v] : null)))}
      {hasRecontact && select('q-recontact', portal?.fields[String(et)]?.[RECONTACT]?.label || RECONTACT, recontact,
        [['overdue', t.overdue], ['next7', t.nextNDays(7)], ['any', t.hasDate]],
        // Most students to contact again sit in closed deals, so the table takes those in while this is set
        (v) => { const next = setQuick(cfg, RECONTACT, v ? RECONTACT_CHOICES[v] : null); onChange({ ...next, closed: v ? true : closedAfter(cfg, next, presets) }); }, t.recontactClosedHint)}
      {people.length > 1 && select('q-person', t.cols.ASSIGNED, person, people.map((p) => [p.id, p.name]),
        // Picking a person replaces "only mine"
        (v) => onChange(setQuick({ ...cfg, filters: v ? cfg.filters.filter((f) => !isMine(f)) : cfg.filters }, 'ASSIGNED', v ? { op: 'is', value: [v] } : null)))}
    </div>
  );
}
