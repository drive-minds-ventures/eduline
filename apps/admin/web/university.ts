// Which university a smart-process item is for. Хэлний бэлтгэл (1042) and Үндсэн анги (1046 mn, 1050 kr) items are one
// application each. The deal robot copies slot N's school into the item's slot-N field, and every slot uses its own
// Bitrix24 list, so the same university has a different list ID in each field. Items are matched by the school's
// name instead (and by the typed name when the list says "Бусад").
import { useCallback, useMemo } from 'react';
import { useQueries } from '@tanstack/react-query';
import { api, qs } from './api';
import { OTHER_SCHOOL_NAME, isOtherOption } from '../shared/fieldmeta';
import { MAIN_SCHOOL_FIELD, NO_SKIPS, hasSchoolOnly, skipsFor, type Skips } from '../shared/schoolOnly';
import type { Portal } from '../shared/portal';
import type { Row } from './lib';

/** Smart processes whose items belong to one university each. */
export const UNIVERSITY_TYPES = [1042, 1046, 1050];

/** An item type's school fields (one per deal slot) and their "Бусад" name fields, for a list's `columns`. */
export const universityColumns = (et?: number): string[] => {
  const m = OTHER_SCHOOL_NAME[String(et)];
  return m && UNIVERSITY_TYPES.includes(et!) ? [...new Set([...Object.keys(m), ...Object.values(m)])] : [];
};
export const allUniversityColumns = () => UNIVERSITY_TYPES.flatMap(universityColumns);
/** A team's whole open list with the school fields along. The manager's home, the overview and the Students page all
 *  read this same query, so they share one load (the school fields only come back on the university items). */
export const teamRowsQuery = (team: string, assignedTo?: number) => qs({ team, assignedTo, columns: allUniversityColumns().join(',') });

/** "HANYANG UNIVERSITY /ERICA/" and "Hanyang University (ERICA)" are the same school. */
export const universityKey = (name: string) => name.normalize('NFKC').toLowerCase().replace(/[^\p{L}\p{N}]+/gu, '');

export interface University { key: string; name: string }

/** Items set to "Бусад" with no school name typed yet. */
export const OTHER_KEY = '~other';

const first = (v: unknown): unknown => (Array.isArray(v) ? v[0] : v);
const blank = (v: unknown) => v === undefined || v === null || v === '' || v === 0 || v === '0';

/** `universityOf(row)`: the row's university, or null for a deal, a training item, an item with no school yet, or
 *  while the school lists are still loading (`ready` says which). */
export function useUniversityOf(portal?: Portal) {
  const fields = useMemo((): SchoolField[] => UNIVERSITY_TYPES.flatMap((et) =>
    Object.entries(OTHER_SCHOOL_NAME[String(et)] || {}).map(([code, other]) => ({ et, code, other, iblockId: portal?.fields[String(et)]?.[code]?.iblockId }))), [portal]);
  const ids = useMemo(() => [...new Set(fields.map((f) => f.iblockId).filter((x): x is number => !!x))], [fields]);
  const lists = useQueries({
    queries: ids.map((id) => ({ queryKey: ['list-options', id], staleTime: 60 * 60_000, queryFn: () => api.get<{ id: string; value: string }[]>(`/api/list-options/${id}`) })),
  });
  const stamp = lists.map((q) => q.dataUpdatedAt).join(',');
  const ready = !!portal && lists.every((q) => !q.isLoading);
  const names = useMemo(() => new Map(ids.map((id, i) => [id, new Map((lists[i]?.data || []).map((o) => [String(o.id), o.value.trim()]))])), [ids, stamp]); // eslint-disable-line react-hooks/exhaustive-deps

  const universityOf = useCallback((r: Row) => resolveUniversity(r, fields, names), [fields, names]);
  return { universityOf, ready };
}

/** An item type's school fields, slot 1 first. */
export const schoolFields = (et: number): string[] => (UNIVERSITY_TYPES.includes(et) ? Object.keys(OTHER_SCHOOL_NAME[String(et)] || {}) : []);
/** The major beside each slot's school (won_items.go copies it there with the school). */
export const MAJOR_FIELDS: Record<number, string[]> = {
  1046: ['UF_CRM_11_1789723086', 'UF_CRM_11_1789723093', 'UF_CRM_11_1789723102', 'UF_CRM_11_1789723116', 'UF_CRM_11_1789723124'],
  1050: ['UF_CRM_13_1789723148', 'UF_CRM_13_1789723156', 'UF_CRM_13_1789723165', 'UF_CRM_13_1789723175', 'UF_CRM_13_1789723186'],
};
/** Which of the deal's five school choices this item is for (1 to 5), or 0 while no school is set. */
export const itemSlot = (r: Pick<Row, 'entityTypeId' | 'values'>): number =>
  schoolFields(r.entityTypeId).findIndex((c) => !blank(first(r.values?.[c]))) + 1;

export interface SchoolField { et: number; code: string; other: string; iblockId?: number }

/** One row's university from its school fields, given each list's options (list id → option id → name). */
export function resolveUniversity(r: Row, fields: SchoolField[], names: Map<number, Map<string, string>>): University | null {
  if (!UNIVERSITY_TYPES.includes(r.entityTypeId)) return null;
  for (const f of fields) {
    if (f.et !== r.entityTypeId) continue;
    const v = first(r.values?.[f.code]);
    if (blank(v)) continue;
    const label = f.iblockId ? names.get(f.iblockId)?.get(String(v)) : undefined;
    const typed = String(r.values?.[f.other] ?? '').trim();
    // "Бусад" with no typed name: one group, whichever slot list it came from (each words it differently)
    if (label && isOtherOption(label) && !typed) return { key: OTHER_KEY, name: label };
    const name = label && isOtherOption(label) ? typed : label || typed;
    if (!name) continue; // list not loaded yet, or an option that no longer exists
    return { key: universityKey(name) || name, name };
  }
  return null;
}

/** The universities in these rows, by how many students apply to each (most first). */
export function universityOptions(rows: Row[], universityOf: (r: Row) => University | null, studentOf: (r: Row) => string) {
  const m = new Map<string, { key: string; name: string; students: Set<string> }>();
  for (const r of rows) {
    const u = universityOf(r);
    if (!u) continue;
    const e = m.get(u.key) || { key: u.key, name: u.name, students: new Set<string>() };
    e.students.add(studentOf(r));
    m.set(u.key, e);
  }
  return [...m.values()].map((e) => ({ key: e.key, name: e.name, n: e.students.size }))
    .sort((a, b) => b.n - a.n || a.name.localeCompare(b.name));
}

/** The name an item's university goes by. The 1.6 robot's plain list (MAIN_SCHOOL_FIELD) decides once it's set,
 *  as Bitrix24's own robots at the Soongsil stage go by it; before that, the item's school field. */
export function schoolNames(r: Pick<Row, 'entityTypeId' | 'values'>, portal: Portal | undefined, universityOf: (r: Row) => University | null): string[] {
  const main = MAIN_SCHOOL_FIELD[String(r.entityTypeId)];
  const v = main ? first(r.values?.[main]) : undefined;
  if (main && !blank(v)) {
    const label = portal?.fields[String(r.entityTypeId)]?.[main]?.items?.find((o) => o.id === String(v))?.value;
    if (label && !isOtherOption(label)) return [label];
  }
  const u = universityOf(r as Row);
  return u && u.key !== OTHER_KEY ? [u.name] : [];
}

/** `skipsOf(record)`: the stages and fields that don't apply to it because they belong to another university
 *  (shared/schoolOnly.ts). Nothing is skipped while its university isn't known. */
export function useSkips(portal?: Portal) {
  const { universityOf } = useUniversityOf(portal);
  return useCallback((r: Pick<Row, 'entityTypeId' | 'categoryId' | 'values'>): Skips =>
    hasSchoolOnly(r.entityTypeId, r.categoryId) ? skipsFor(r.entityTypeId, r.categoryId, schoolNames(r, portal, universityOf)) : NO_SKIPS,
  [portal, universityOf]);
}
