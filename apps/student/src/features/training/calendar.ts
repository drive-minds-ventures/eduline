/**
 * The attendance calendar's arithmetic: month grids and day keys in the phone's own time (the same time the session
 * cards show).
 */

/** "2027-01-05": a day in the phone's time. */
export function dayKey(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

export function dayKeyOf(iso: string): string | null {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? null : dayKey(d);
}

/** The first moment of a month; month may run past 11 or below 0 (it rolls over the year). */
export function monthStart(year: number, month: number): Date {
  return new Date(year, month, 1);
}

/**
 * The month as weeks, Monday first: each cell is a day of the month, or null for the padding before the 1st and after
 * the last day.
 */
export function monthGrid(year: number, month: number): (Date | null)[][] {
  const first = monthStart(year, month);
  const days = new Date(year, month + 1, 0).getDate();
  const lead = (first.getDay() + 6) % 7; // Monday = 0
  const cells: (Date | null)[] = Array.from({ length: lead }, () => null);
  for (let d = 1; d <= days; d++) cells.push(new Date(year, month, d));
  while (cells.length % 7) cells.push(null);
  const weeks: (Date | null)[][] = [];
  for (let i = 0; i < cells.length; i += 7) weeks.push(cells.slice(i, i + 7));
  return weeks;
}

/** Items by the day they start on. */
export function byDay<T extends { startsAt: string }>(items: readonly T[]): Map<string, T[]> {
  const out = new Map<string, T[]>();
  for (const it of items) {
    const k = dayKeyOf(it.startsAt);
    if (!k) continue;
    const list = out.get(k);
    if (list) list.push(it);
    else out.set(k, [it]);
  }
  return out;
}

/** The day's worst mark decides its colour: absent, then late, then excused, then present. */
const RANK: Record<string, number> = { absent: 4, late: 3, excused: 2, present: 1 };

export function dayStatus(statuses: readonly string[]): string | null {
  let best: string | null = null;
  for (const s of statuses) if (!best || (RANK[s] ?? 0) > (RANK[best] ?? 0)) best = s;
  return best;
}

export const WEEKDAYS_SHORT = ['Да', 'Мя', 'Лх', 'Пү', 'Ба', 'Бя', 'Ня'];

export function monthLabel(year: number, month: number): string {
  const d = monthStart(year, month);
  return `${d.getFullYear()} оны ${d.getMonth() + 1}-р сар`;
}
