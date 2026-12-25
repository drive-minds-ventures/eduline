import type { Meeting } from '@eduline/api';

import { useGet } from '@/lib/useGet';

/** Meetings with my consultant (backend modules/calendar). Times show in the phone's own time zone. */
export type { Meeting };

export type Slots = { consultant: { id: string; name: string } | null; slotMinutes: number; slots: string[] };

/** canBook is missing from a server older than this app: book as before. */
export const useMyMeetings = () => useGet<{ meetings: Meeting[]; canBook?: boolean }>('/v1/meetings');

export const WEEKDAYS = ['Ням', 'Даваа', 'Мягмар', 'Лхагва', 'Пүрэв', 'Баасан', 'Бямба'];
export const WEEKDAYS_SHORT = ['Ня', 'Да', 'Мя', 'Лх', 'Пү', 'Ба', 'Бя'];

export const hhmm = (d: Date) => `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;

/** "12-р сарын 21, Даваа" */
export const dayName = (d: Date) => `${d.getMonth() + 1}-р сарын ${d.getDate()}, ${WEEKDAYS[d.getDay()]}`;

/** "12-р сарын 21, Даваа · 10:00" */
export const when = (iso: string) => {
  const d = new Date(iso);
  return `${dayName(d)} · ${hhmm(d)}`;
};

/** "10:00 – 10:30" */
export const span = (startIso: string, endIso: string) => `${hhmm(new Date(startIso))} – ${hhmm(new Date(endIso))}`;

export type Day = { key: string; date: Date; times: string[] };

/** Slot starts grouped by the phone's calendar day, in order. */
export function byDay(slots: string[]): Day[] {
  const out: Day[] = [];
  for (const s of slots) {
    const date = new Date(s);
    const key = `${date.getFullYear()}-${date.getMonth()}-${date.getDate()}`;
    if (out[out.length - 1]?.key !== key) out.push({ key, date, times: [] });
    out[out.length - 1].times.push(s);
  }
  return out;
}

export const PARTS = [
  { label: 'Өглөө', until: 12 },
  { label: 'Өдөр', until: 17 },
  { label: 'Орой', until: 24 },
] as const;

/** A day's times split into morning, afternoon and evening; empty parts dropped. */
export function partsOf(times: string[]) {
  let from = 0;
  return PARTS.map((p) => {
    const list = times.filter((t) => {
      const h = new Date(t).getHours();
      return h >= from && h < p.until;
    });
    from = p.until;
    return { label: p.label, times: list };
  }).filter((p) => p.times.length);
}

const ZONE_NAMES: Record<string, string> = {
  'Asia/Ulaanbaatar': 'Монголын цаг',
  'Asia/Choibalsan': 'Монголын цаг',
  'Asia/Hovd': 'Ховдын цаг',
  'Asia/Seoul': 'Солонгосын цаг',
};

/** The phone's time zone, in which every time on these screens is shown: "Монголын цаг (GMT+8)". */
export function zoneLabel(at = new Date()) {
  const off = -at.getTimezoneOffset();
  const h = Math.floor(Math.abs(off) / 60);
  const m = Math.abs(off) % 60;
  const gmt = `GMT${off < 0 ? '-' : '+'}${h}${m ? `:${String(m).padStart(2, '0')}` : ''}`;
  let zone = '';
  try {
    zone = Intl.DateTimeFormat().resolvedOptions().timeZone ?? '';
  } catch {
    // No Intl time zones on this engine: the offset alone still says which clock
  }
  return `${ZONE_NAMES[zone] ?? 'Таны утасны цаг'} (${gmt})`;
}
