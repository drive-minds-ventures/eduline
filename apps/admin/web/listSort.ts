// Sorting for the student lists (the phase pages and Students): by a date, the name, the university or the amount,
// either way round. The choice lives in the page address (?sort=…&dir=…) so a reload or a shared link keeps it.
import type { Row } from './lib';
import type { University } from './university';

export type SortKey = 'urgent' | 'moved' | 'updated' | 'created' | 'name' | 'school' | 'amount';
export type SortDir = 'asc' | 'desc';
export type SortKind = 'date' | 'text' | 'number' | 'rank';
export const SORT_KIND: Record<SortKey, SortKind> = { urgent: 'rank', moved: 'date', updated: 'date', created: 'date', name: 'text', school: 'text', amount: 'number' };

const time = (v?: string | null) => { const t = v ? Date.parse(v) : NaN; return Number.isNaN(t) ? null : t; };
export const rowName = (r: Row) => (r.contact?.name || r.title || '').trim();

/** The value a row is sorted by; null for "nothing to sort by" (always last, whichever way round). */
export function sortValue(r: Row, key: SortKey, universityOf?: (r: Row) => University | null): string | number | null {
  switch (key) {
    case 'moved': return time(r.movedTime || r.updatedTime);
    case 'updated': return time(r.updatedTime);
    case 'created': return time(r.createdTime);
    case 'name': return rowName(r) || null;
    case 'school': return universityOf?.(r)?.name || null;
    case 'amount': { const n = Number(r.opportunity); return r.opportunity === null || r.opportunity === undefined || Number.isNaN(n) || n === 0 ? null : n; }
    default: return null;
  }
}

/** A sorted copy. Ties keep the order the rows came in. */
export function sortRows(rows: Row[], key: SortKey, dir: SortDir, universityOf?: (r: Row) => University | null): Row[] {
  if (key === 'urgent') return dir === 'asc' ? [...rows].reverse() : [...rows];
  const sign = dir === 'asc' ? 1 : -1;
  const vals = new Map(rows.map((r) => [r.key, sortValue(r, key, universityOf)]));
  return [...rows].sort((a, b) => {
    const x = vals.get(a.key) ?? null, y = vals.get(b.key) ?? null;
    if (x === null || y === null) return x === y ? 0 : x === null ? 1 : -1;
    const c = typeof x === 'string' && typeof y === 'string' ? x.localeCompare(y, undefined, { sensitivity: 'base', numeric: true }) : (x as number) - (y as number);
    return c * sign;
  });
}

/** Reads ?sort and ?dir, falling back to the page's default and to keys the page offers. */
export function readSort(params: URLSearchParams, keys: SortKey[], fallback: [SortKey, SortDir]): [SortKey, SortDir] {
  const k = params.get('sort') as SortKey | null;
  const d = params.get('dir');
  if (!k || !keys.includes(k)) return fallback;
  return [k, d === 'asc' || d === 'desc' ? d : fallback[1]];
}
