import type { QuietRange } from '../prefs/alerts';

const mins = (t: unknown) => { const m = /^([01]\d|2[0-3]):([0-5]\d)$/.exec(String(t)); return m ? Number(m[1]) * 60 + Number(m[2]) : null; };
export const cleanRanges = (v: unknown): QuietRange[] => (Array.isArray(v) ? v : []).filter((r) => r && mins(r.from) !== null && mins(r.to) !== null)
  .slice(0, 10).map((r) => ({ from: r.from, to: r.to, days: (Array.isArray(r.days) ? r.days : [0, 1, 2, 3, 4, 5, 6]).filter((d: unknown) => Number.isInteger(d) && (d as number) >= 0 && (d as number) <= 6) }));

/** Quiet now, in this computer's own time. 22:00 to 08:00 on Friday ends on Saturday morning; the same time twice is all day. */
export function isQuiet(ranges: unknown, now = new Date()): boolean {
  const m = now.getHours() * 60 + now.getMinutes();
  const day = now.getDay(), before = (day + 6) % 7;
  return cleanRanges(ranges).some((r) => {
    const a = mins(r.from)!, b = mins(r.to)!;
    if (a === b) return r.days.includes(day);
    if (a < b) return r.days.includes(day) && m >= a && m < b;
    return (r.days.includes(day) && m >= a) || (r.days.includes(before) && m < b);
  });
}
