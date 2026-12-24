// The sheet's left panel as filters that add up: "Fee not paid" + stage 4.2 + a university + 7+ days, rather than
// one ready-made view at a time. Built-in views that only pick columns (no filter of their own) go to the
// column sets in the toolbar instead.
import type { Cond, SheetConfig } from '../shared/presets';
import { allView, type Dataset, type WebPreset } from './sheet';

export const STAGES = 'stages';
export const QUICK = 'quick';
export const UNIVERSITY = 'UNIVERSITY';
/** The contact-again date: most of those students sit in closed deals. */
export const RECONTACT = 'UF_CRM_RECONTACT_DATE';
/** The "not paid yet" quick filter (see quickFields.ts). */
export const OUTSTANDING = 'OUTSTANDING';

export const isMine = (f: Cond) => f.field === 'ASSIGNED' && f.op === 'is' && (f.value as string[] | undefined)?.[0] === 'me';
const strip = ({ from: _f, ...c }: Cond) => c; // eslint-disable-line @typescript-eslint/no-unused-vars
export const sameCond = (a: Cond, b: Cond) => JSON.stringify(strip(a)) === JSON.stringify(strip(b));

/** A built-in view's own filters, without "only mine" (which the toolbar handles). */
export const ownFilters = (p: WebPreset) => p.filters.filter((f) => !isMine(f));

/** The one stage a view shows: the "each stage" items and a queue's stages (drawn with a stage dot). A hand-made view
 *  that happens to filter on one stage, like "Contact again" on the lost stage, keeps its own columns and sort instead. */
export function stageOf(p: WebPreset): string | null {
  if (p.kind !== 'stage' && !(p.color && p.icon === 'inbox')) return null;
  const own = ownFilters(p);
  if (own.length !== 1) return null;
  const [f] = own;
  return f.field === 'STAGE' && f.op === 'is' && Array.isArray(f.value) && f.value.length === 1 ? String(f.value[0]) : null;
}

/** Views that only choose columns, and views that open the summary or a list, are picked whole, not added up. */
export const isColumnSet = (p: WebPreset) => p.kind === 'hand' && !p.view && ownFilters(p).length === 0;
export const isToggle = (p: WebPreset) => p.kind !== 'list' && p.kind !== 'tab' && !p.view && (stageOf(p) !== null || ownFilters(p).length > 0);

/** A view as a starting point, with its filters marked as the panel's so they can be taken off again. */
export function withTags(p: SheetConfig & { id?: string }): SheetConfig {
  const st = 'id' in p && p.id ? stageOf(p as WebPreset) : null;
  return {
    ...p,
    filters: p.filters.map((f) => (isMine(f) || f.from ? f : st && f.field === 'STAGE' ? { ...f, from: STAGES } : p.id ? { ...f, from: p.id } : f)),
  };
}

export function isOn(cfg: SheetConfig, p: WebPreset): boolean {
  if (cfg.dataset !== p.dataset) return false;
  const st = stageOf(p);
  if (st) return cfg.filters.some((f) => f.from === STAGES && (f.value as string[]).includes(st));
  const own = ownFilters(p);
  return own.length > 0 && own.every((c) => cfg.filters.some((f) => f.from === p.id && sameCond(f, c)));
}

const ME: Cond = { field: 'ASSIGNED', op: 'is', value: ['me'] };
const hasMine = (c: SheetConfig) => c.filters.some(isMine);
/** "Only mine" on or off. On replaces a person picked in the quick filters, as the toolbar's switch does. */
export function withMine(filters: Cond[], on: boolean): Cond[] {
  const rest = filters.filter((f) => !isMine(f));
  return on ? [ME, ...rest.filter((f) => !(f.from === QUICK && f.field === 'ASSIGNED'))] : rest;
}

/** Whether "only mine" is on once item p is switched on. An item of one's own students (it brings "only mine") turns it
 *  on. An item for the whole team, switched on while nothing else from the panel is on, shows the whole team, as
 *  opening it always did. Added to other items, it keeps what's set. Where "only mine" can't be switched (consultants
 *  only ever see their own students) it stays as it is. */
export function mineWith(cfg: SheetConfig, p: WebPreset, presets: WebPreset[], fixedMine = false): boolean {
  if (fixedMine) return hasMine(cfg);
  if (p.filters.some(isMine)) return true;
  return presets.some((x) => x.id !== p.id && isToggle(x) && isOn(cfg, x)) && hasMine(cfg);
}

/** Adds the item's filters, or takes them off when it's already on. Null when it belongs to another table and must be opened whole. */
export function toggle(cfg: SheetConfig, p: WebPreset, presets: WebPreset[], fixedMine = false): SheetConfig | null {
  if (cfg.dataset !== p.dataset || !isToggle(p)) return null;
  const st = stageOf(p);
  if (st) {
    // Stages picked together mean "any of them"
    const i = cfg.filters.findIndex((f) => f.from === STAGES);
    const cur = i >= 0 ? (cfg.filters[i].value as string[]) : [];
    if (cur.includes(st)) {
      // Switching a stage off leaves the columns and "only mine" alone
      const filters = cfg.filters.filter((f) => f.from !== STAGES);
      const next = [...cur.filter((x) => x !== st)];
      if (next.length) filters.push({ field: 'STAGE', op: 'is', value: next, from: STAGES });
      return { ...cfg, filters };
    }
    const filters = withMine(cfg.filters, mineWith(cfg, p, presets, fixedMine)).filter((f) => f.from !== STAGES);
    filters.push({ field: 'STAGE', op: 'is', value: [...cur, st], from: STAGES });
    // Switching a stage on brings the columns its next step needs
    return { ...cfg, filters, columns: [...new Set([...cfg.columns, ...p.columns])] };
  }
  const own = ownFilters(p);
  if (isOn(cfg, p)) {
    const next = { ...cfg, filters: cfg.filters.filter((f) => f.from !== p.id) };
    return { ...next, closed: closedAfter(cfg, next, presets) };
  }
  // A chip of this item may have been taken off by hand; start it again whole
  const filters = withMine(cfg.filters, mineWith(cfg, p, presets, fixedMine)).filter((f) => f.from !== p.id);
  filters.push(...own.map((c) => ({ ...c, from: p.id })));
  return {
    ...cfg, filters,
    closed: cfg.closed || p.closed,
    columns: [...new Set([...cfg.columns, ...p.columns])],
    sort: p.sort || cfg.sort,
  };
}

/** A stage filter brought by a panel item (not a stage picked under "each stage", a quick filter or one added by hand). */
const itemStage = (f: Cond) => f.field === 'STAGE' && f.op === 'is' && Array.isArray(f.value) && !!f.from && f.from !== STAGES && f.from !== QUICK;

/** The conditions a row must meet. Items that each bring their own stages mean any of those stages, since two items on
 *  different stages ("Online applications" and "Interviews") would otherwise leave nothing. A stage picked under "each
 *  stage", or a stage filter added from the toolbar, still narrows them ("Fee not paid" and stage 4.2). */
export function rowConds(filters: Cond[]): Cond[] {
  const stages = filters.filter(itemStage);
  if (stages.length < 2) return filters;
  const merged: Cond = { field: 'STAGE', op: 'is', value: [...new Set(stages.flatMap((f) => f.value as string[]))] };
  return filters.flatMap((f) => (f === stages[0] ? [merged] : itemStage(f) ? [] : [f]));
}

/** What an item's count filters on: the list it would show once switched on, given everything else that's on. Stages
 *  count one by one (the other picked stages left out), so the counts of the picked stages add up to the list. Null
 *  when the item needs closed deals the table hasn't loaded. */
export function countConds(cfg: SheetConfig, p: WebPreset, presets: WebPreset[], fixedMine = false): Cond[] | null {
  if (p.closed && !cfg.closed) return null;
  const st = stageOf(p);
  if (st) {
    const picked = cfg.filters.some((f) => f.from === STAGES && (f.value as string[]).includes(st));
    const base = picked ? cfg.filters : withMine(cfg.filters, mineWith(cfg, p, presets, fixedMine));
    return rowConds([...base.filter((f) => f.from !== STAGES), { field: 'STAGE', op: 'is', value: [st] }]);
  }
  if (isOn(cfg, p)) return rowConds(cfg.filters);
  const base = withMine(cfg.filters, mineWith(cfg, p, presets, fixedMine)).filter((f) => f.from !== p.id);
  return rowConds([...base, ...ownFilters(p).map((c) => ({ ...c, from: p.id }))]);
}

/** Whether the table must take in closed rows: an item that's on asks for them, or the contact-again or "not paid yet"
 *  filter is set (most of those students sit in closed deals, confirmed deals and chosen schools). */
export const needsClosed = (cfg: SheetConfig, presets: WebPreset[]) =>
  presets.some((p) => p.closed && isOn(cfg, p)) || cfg.filters.some((f) => f.from === QUICK && (f.field === RECONTACT || f.field === OUTSTANDING));

/** Closed deals after some filters come off: kept while still needed, and kept when they were switched on by hand
 *  (with the toolbar's button, or while nothing needed them); dropped when the filter that needed them is gone. */
export const closedAfter = (prev: SheetConfig, next: SheetConfig, presets: WebPreset[]) =>
  !!prev.closed && (needsClosed(next, presets) || !!prev.closedByHand || !needsClosed(prev, presets));

// ---------- quick filters: one each for university, intake, degree, days in stage, created, contact again, payments
export const quickCond = (cfg: SheetConfig, field: string) => cfg.filters.find((f) => f.from === QUICK && f.field === field);
export function setQuick(cfg: SheetConfig, field: string, c: Omit<Cond, 'field' | 'from'> | null, extra: Partial<SheetConfig> = {}): SheetConfig {
  const filters = cfg.filters.filter((f) => !(f.from === QUICK && f.field === field));
  if (c) filters.push({ ...c, field, from: QUICK });
  return { ...cfg, ...extra, filters };
}

/** Days in stage, as one choice: moved in the last 3 days (0, 1 or 2 days in the stage), or stalled 3, 7 or 14 days
 *  and more. The two first choices meet at 3 days without overlapping. */
export const STALL_CHOICES = ['', 'lte2', 'gte3', 'gte7', 'gte14'] as const;
export type Stall = (typeof STALL_CHOICES)[number];
export const stallCond = (s: Stall): Omit<Cond, 'field' | 'from'> | null => (s ? { op: s.slice(0, 3) as Cond['op'], value: Number(s.slice(3)) } : null);
export const stallOf = (c?: Cond): Stall => (c && (c.op === 'gte' || c.op === 'lte') ? (`${c.op}${c.value}` as Stall) : '');

// ---------- which view is open, and whether it was changed
export type Active = { kind: 'preset' | 'view' | 'all'; id: string };
export interface Opened { active: Active; cfg: SheetConfig }

const norm = (c: SheetConfig) => ({ dataset: c.dataset, filters: c.filters.map(strip),
  columns: c.columns, wide: c.wide || null, widths: c.widths || null, sort: c.sort || null, groupBy: c.groupBy || null, groupMonth: !!c.groupBy && !!c.groupMonth, closed: !!c.closed, pivot: c.pivot || null });
/** The same table, filters, columns and layout; which panel item brought a filter doesn't matter. */
export const sameConfig = (a: SheetConfig, b: SheetConfig) => JSON.stringify(norm(a)) === JSON.stringify(norm(b));

/** A table's start, as "All students" opens it: its first column set ("My students") while "only mine" is on, its rows
 *  as a whole otherwise. "Only mine" carries over either way, so the count beside "All students" is what opens. */
export function startOf(dsId: string, presets: WebPreset[], datasets: Dataset[], mine: boolean): Opened {
  const p = presets.find((x) => x.dataset === dsId && isColumnSet(x) && x.filters.some(isMine) === mine);
  if (p) return { active: { kind: 'preset', id: p.id }, cfg: withTags(p) };
  const d = datasets.find((x) => x.id === dsId) || datasets[0];
  const v = allView(d);
  return { active: { kind: 'all', id: d.id }, cfg: { ...v, filters: withMine(v.filters, mine) } };
}

/** After a panel item is switched on or off, the title follows what's on. One item alone opens as that view (its
 *  columns and sort, as the panel always did); two or more keep the columns they brought together; nothing at all
 *  goes back to the table's start. Quick filters and "only mine" stay throughout. A saved view stays the saved view,
 *  and so does a table with filters added from the toolbar. */
export function settleView(next: SheetConfig, active: Active, presets: WebPreset[], datasets: Dataset[]): Opened {
  if (active.kind === 'view') return { active, cfg: next };
  if (next.filters.some((f) => !f.from && !isMine(f))) return { active, cfg: next };
  const on = presets.filter((p) => isToggle(p) && isOn(next, p));
  if (on.length === 1) {
    const p = on[0];
    return { active: { kind: 'preset', id: p.id }, cfg: { ...next, columns: p.columns, sort: p.sort, groupBy: p.groupBy, groupMonth: p.groupMonth, wide: p.wide, widths: p.widths } };
  }
  if (on.length === 0) {
    const h = startOf(next.dataset, presets, datasets, hasMine(next));
    // Back at the start: its columns too, unless they were picked from a column set
    const keepCols = presets.some((p) => isColumnSet(p) && p.dataset === next.dataset && JSON.stringify(p.columns) === JSON.stringify(next.columns));
    return { active: h.active, cfg: keepCols ? { ...h.cfg, columns: next.columns, sort: next.sort, filters: next.filters, closed: next.closed, closedByHand: next.closedByHand } : { ...h.cfg, filters: next.filters, closed: next.closed, closedByHand: next.closedByHand } };
  }
  return { active, cfg: next };
}

/** What doesn't count as changing the open view: quick filters (except on a saved view, where they are part of what
 *  was saved), and "only mine" where it can't be switched or on a table's rows as a whole. */
export interface Ignore { quick: boolean; mine: boolean }
function core(c: SheetConfig, base: SheetConfig, o: Ignore, person: boolean, closing: boolean): SheetConfig {
  return {
    ...c,
    filters: c.filters.filter((f) => !(o.quick && f.from === QUICK) && !((o.mine || person) && isMine(f))),
    // The contact-again and "not paid yet" quick filters bring closed rows in by themselves
    closed: closing ? !!base.closed : !!c.closed,
  };
}
const flags = (cfg: SheetConfig, o: Ignore) => ({
  // A person picked in the quick filters takes the place of "only mine"
  person: o.quick && cfg.filters.some((f) => f.from === QUICK && f.field === 'ASSIGNED'),
  closing: o.quick && cfg.filters.some((f) => f.from === QUICK && (f.field === RECONTACT || f.field === OUTSTANDING)),
});
export function viewChanged(base: SheetConfig, cfg: SheetConfig, o: Ignore): boolean {
  const { person, closing } = flags(cfg, o);
  return !sameConfig(core(base, base, o, person, closing), core(cfg, base, o, person, closing));
}
/** Back to the view as it was opened, keeping what doesn't count as a change. */
export function revertTo(base: SheetConfig & { id?: string }, cfg: SheetConfig, o: Ignore): SheetConfig {
  const b = withTags(base);
  const quick = o.quick ? cfg.filters.filter((f) => f.from === QUICK) : [];
  const { person, closing } = flags(cfg, o);
  const mine = o.mine ? hasMine(cfg) : hasMine(b) && !person;
  return { ...b, filters: [...withMine(b.filters, mine), ...quick], closed: !!b.closed || closing };
}
