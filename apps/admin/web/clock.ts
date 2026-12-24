// Clocking in and out: the Go API's /admin/v1/timeclock answers, the browser's location, and times in the office's own
// time zone (a laptop from Ulaanbaatar used in Seoul still shows Seoul time).
import { useQuery } from '@tanstack/react-query';
import type { ClockHours, ClockMark, ClockMe, ClockPerson, ClockPlace, ClockShift, FinBranch } from '@eduline/api';
import { api, qs } from './api';

export type { ClockHours, ClockMark, ClockMe, ClockPerson, ClockPlace, ClockShift };

export const C = '/api/timeclock';

export const useClockMe = (enabled = true) => useQuery({
  queryKey: ['clock', 'me'], queryFn: () => api.get<ClockMe>(`${C}/me`), enabled, refetchInterval: 120_000, retry: false,
});
export const useShifts = (view: 'mine' | 'team' | 'check', month: string) => useQuery({
  queryKey: ['clock', 'shifts', view, view === 'check' ? '' : month],
  queryFn: () => api.get<{ shifts: ClockShift[] }>(`${C}/shifts?${qs({ view, month: view === 'check' ? undefined : month })}`).then((r) => r.shifts),
});
export const useClockHours = (branch: FinBranch, month: string, enabled = true) => useQuery({
  queryKey: ['clock', 'hours', branch, month], enabled,
  queryFn: () => api.get<{ rows: ClockHours[] }>(`${C}/hours?${qs({ branch, month })}`).then((r) => r.rows),
});

/* ───────────── Location ───────────── */

export type LocationProblem = 'denied' | 'unavailable';
export interface Here { lat?: number; lng?: number; accuracy?: number; problem?: LocationProblem }

/** Where this computer is, asked for now and used once. Never fails: a refusal comes back as `problem`. */
export function whereAmI(): Promise<Here> {
  return new Promise((done) => {
    if (!('geolocation' in navigator)) { done({ problem: 'unavailable' }); return; }
    navigator.geolocation.getCurrentPosition(
      (p) => done({ lat: p.coords.latitude, lng: p.coords.longitude, accuracy: p.coords.accuracy }),
      (e) => done({ problem: e.code === e.PERMISSION_DENIED ? 'denied' : 'unavailable' }),
      { enableHighAccuracy: true, timeout: 15_000, maximumAge: 0 },
    );
  });
}

/** Coordinates from "37.55, 126.97" or a Google Maps address. The pin (!3d…!4d…) wins over the middle of the map (@…). */
export function parseCoords(text: string): { lat: number; lng: number } | null {
  let s = text.trim();
  try { s = decodeURIComponent(s); } catch { /* not encoded */ }
  const n = String.raw`(-?\d{1,3}(?:\.\d+)?)`;
  const m = new RegExp(`!3d${n}!4d${n}`).exec(s)
    || new RegExp(String.raw`[?&](?:q|query|ll|destination)=${n},[\s+]*${n}`).exec(s)
    || new RegExp(`@${n},${n}`).exec(s)
    || new RegExp(String.raw`^\(?${n}\s*[,;\s]\s*${n}\)?$`).exec(s);
  if (!m) return null;
  const lat = Number(m[1]), lng = Number(m[2]);
  return Math.abs(lat) <= 90 && Math.abs(lng) <= 180 ? { lat, lng } : null;
}

export const mapLink = (p: { lat: number; lng: number }) => `https://www.google.com/maps?q=${p.lat},${p.lng}`;

/** Metres between two points. */
export function metresBetween(a: { lat: number; lng: number }, b: { lat: number; lng: number }): number {
  const rad = Math.PI / 180;
  const h = Math.sin(((b.lat - a.lat) * rad) / 2) ** 2 + Math.cos(a.lat * rad) * Math.cos(b.lat * rad) * Math.sin(((b.lng - a.lng) * rad) / 2) ** 2;
  return 2 * 6_371_000 * Math.asin(Math.min(1, Math.sqrt(h)));
}

export const fmtDistance = (m: number, unit: { m: string; km: string }) =>
  (m < 1000 ? `${Math.round(m)} ${unit.m}` : `${(m / 1000).toFixed(m < 10_000 ? 1 : 0)} ${unit.km}`);

/* ───────────── Times ───────────── */

export const zoneOf = (b: FinBranch) => (b === 'kr' ? 'Asia/Seoul' : 'Asia/Ulaanbaatar');

/** "2026-12-24T18:05" in the office's time: what a datetime-local field takes, and what the API reads back. */
export function officeTime(iso: string, b: FinBranch): string {
  const p = Object.fromEntries(new Intl.DateTimeFormat('en-GB', {
    timeZone: zoneOf(b), year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }).formatToParts(new Date(iso)).map((x) => [x.type, x.value]));
  return `${p.year}-${p.month}-${p.day}T${p.hour}:${p.minute}`;
}
export const hhmm = (iso: string, b: FinBranch) => officeTime(iso, b).slice(11);

/** Minutes as "8:05". */
export const fmtMinutes = (m: number) => `${Math.floor(m / 60)}:${String(m % 60).padStart(2, '0')}`;

/** What counts for pay: finished, confirmed and not removed. */
export const counted = (s: ClockShift) => (s.endedAt && !s.needsCheck && !s.removed ? s.minutes : 0);

/** People whose hours saved for the payroll differ from what they clocked. The accountant's own record is left out (someone
 *  else saves it), and hours moved from regular to overtime are the same hours. */
export function hoursDiffer(clocked: ClockHours[], saved: { employeeId: string; regularHours: number; overtimeHours: number }[]): ClockHours[] {
  return clocked.filter((h) => {
    if (h.own || h.hours <= 0) return false;
    const s = saved.find((x) => x.employeeId === h.employeeId);
    return Math.abs((s ? s.regularHours + s.overtimeHours : 0) - h.hours) > 0.005;
  });
}
