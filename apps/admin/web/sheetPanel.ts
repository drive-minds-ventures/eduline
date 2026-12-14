// The sheet's left panel as filters that add up: "Fee not paid" + stage 4.2 + a university + 7+ days, rather than
// one ready-made view at a time. Built-in views that only pick columns (no filter of their own) go to the
// column sets in the toolbar instead.
import type { Cond, SheetConfig } from '../shared/presets';
import type { WebPreset } from './sheet';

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
export const isToggle = (p: WebPreset) => p.kind !== 'list' && !p.view && (stageOf(p) !== null || ownFilters(p).length > 0);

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

/** Adds the item's filters, or takes them off when it's already on. Null when it belongs to another table and must be opened whole. */
export function toggle(cfg: SheetConfig, p: WebPreset, presets: WebPreset[]): SheetConfig | null {
  if (cfg.dataset !== p.dataset || !isToggle(p)) return null;
  let filters = [...cfg.filters];
  const st = stageOf(p);
  if (st) {
    // Stages picked together mean "any of them"
    const i = filters.findIndex((f) => f.from === STAGES);
    const cur = i >= 0 ? (filters[i].value as string[]) : [];
    const next = cur.includes(st) ? cur.filter((x) => x !== st) : [...cur, st];
    if (i >= 0) filters.splice(i, 1);
    if (next.length) filters.push({ field: 'STAGE', op: 'is', value: next, from: STAGES });
    // Switching a stage on brings the columns its next step needs; switching it off leaves the columns alone
    return { ...cfg, filters, columns: cur.includes(st) ? cfg.columns : [...new Set([...cfg.columns, ...p.columns])] };
  }
  const own = ownFilters(p);
  if (isOn(cfg, p)) {
    const next = { ...cfg, filters: filters.filter((f) => f.from !== p.id) };
    return { ...next, closed: closedAfter(cfg, next, presets) };
  }
  // A chip of this item may have been taken off by hand; start it again whole
  filters = filters.filter((f) => f.from !== p.id);
  filters.push(...own.map((c) => ({ ...c, from: p.id })));
  return {
    ...cfg, filters,
    closed: cfg.closed || p.closed,
    columns: [...new Set([...cfg.columns, ...p.columns])],
    sort: p.sort || cfg.sort,
  };
}

/** What an item's count filters on: everything that's on now, with this item switched on. Stages count one by one
 *  (the other picked stages left out), so the counts of the picked stages add up to the list. Null when the item needs
 *  closed deals the table hasn't loaded. */
export function countConds(cfg: SheetConfig, p: WebPreset): Cond[] | null {
  if (p.closed && !cfg.closed) return null;
  const st = stageOf(p);
  if (st) return [...cfg.filters.filter((f) => f.from !== STAGES), { field: 'STAGE', op: 'is', value: [st] }];
  return [...cfg.filters.filter((f) => f.from !== p.id), ...ownFilters(p)];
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

/** Days in stage, as one choice: moved in the last 3 days, or stalled 3, 7 or 14 days and more. */
export const STALL_CHOICES = ['', 'lte3', 'gte3', 'gte7', 'gte14'] as const;
export type Stall = (typeof STALL_CHOICES)[number];
export const stallCond = (s: Stall): Omit<Cond, 'field' | 'from'> | null => (s ? { op: s.slice(0, 3) as Cond['op'], value: Number(s.slice(3)) } : null);
export const stallOf = (c?: Cond): Stall => (c && (c.op === 'gte' || c.op === 'lte') ? (`${c.op}${c.value}` as Stall) : '');
