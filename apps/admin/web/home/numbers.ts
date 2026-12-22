// The numbers a person can choose for "My numbers". All are counted from the rows the page already has.
import type { Row } from '../lib';
import { daysSince } from '../lib';
import { countStudents } from '../components/WorkList';
import { phaseOf } from '../../shared/flows';

export const STANDARD_NUMBERS = ['active', 'fresh', 'moved', 'stale'];
export const MORE_NUMBERS = ['deal', 'spa', 'fresh30', 'movedDay', 'noPhone', 'oldest'];
export const ALL_NUMBERS = [...STANDARD_NUMBERS, ...MORE_NUMBERS];
export const MAX_NUMBERS = 8;

/** The chosen ones that exist, each once; the standard four when nothing is left. */
export function numbersOf(chosen: unknown): string[] {
  const list = (Array.isArray(chosen) ? [...new Set(chosen)] : []).filter((x): x is string => ALL_NUMBERS.includes(x)).slice(0, MAX_NUMBERS);
  return list.length ? list : STANDARD_NUMBERS;
}
const since = (iso: string | undefined, days: number) => Date.parse(iso || '') >= Date.now() - days * 864e5;
export function countNumber(id: string, rows: Row[]): number {
  switch (id) {
    case 'deal': return countStudents(rows.filter((r) => phaseOf(r.entityTypeId) === 'deal'));
    case 'spa': return countStudents(rows.filter((r) => phaseOf(r.entityTypeId) === 'spa'));
    case 'fresh30': return countStudents(rows.filter((r) => since(r.createdTime, 30)));
    case 'movedDay': return countStudents(rows.filter((r) => since(r.movedTime, 1)));
    case 'noPhone': return countStudents(rows.filter((r) => r.contact && !r.contact.phone));
    case 'oldest': return Math.max(0, ...rows.filter((r) => r.entityTypeId === 2).map((r) => daysSince(r.movedTime || r.updatedTime)));
    default: return 0;
  }
}
