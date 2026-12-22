// The person's own words on the home page: sticky notes, the checklist and the countdown. Kept in prefs.data (private,
// never part of a look a colleague gets).
import { usePrefs } from '../prefs/store';

export const NOTE_COLOURS = ['yellow', 'pink', 'blue', 'green', 'violet'] as const;
export type NoteColour = (typeof NOTE_COLOURS)[number];
/** A sticky note; with a date it is the countdown block's day instead. */
export interface HomeNote { id: string; text: string; colour?: NoteColour; date?: string }
export interface Check { id: string; text: string; done?: boolean }

export const MAX_NOTES = 12, MAX_CHECKS = 40, NOTE_LENGTH = 600;
export const newId = () => Math.random().toString(36).slice(2, 9);
const isDay = (v: unknown): v is string => typeof v === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(v) && !Number.isNaN(Date.parse(v));

export function cleanNotes(v: unknown): HomeNote[] {
  if (!Array.isArray(v)) return [];
  return v.filter((x) => x && typeof x.id === 'string' && typeof x.text === 'string').map((x) => ({
    id: x.id, text: x.text.slice(0, NOTE_LENGTH), ...(NOTE_COLOURS.includes(x.colour) ? { colour: x.colour } : {}), ...(isDay(x.date) ? { date: x.date } : {}),
  }));
}
export function cleanChecks(v: unknown): Check[] {
  if (!Array.isArray(v)) return [];
  return v.filter((x) => x && typeof x.id === 'string' && typeof x.text === 'string').slice(0, MAX_CHECKS).map((x) => ({ id: x.id, text: x.text.slice(0, 200), done: !!x.done }));
}
/** Whole days from one YYYY-MM-DD to another. */
export const daysBetween = (from: string, to: string) => Math.round((Date.parse(to) - Date.parse(from)) / 864e5);

export function useNotes() {
  const [data, set] = usePrefs('data');
  const all = cleanNotes(data.notes);
  const change = (f: (now: HomeNote[]) => HomeNote[]) => set((now) => ({ notes: f(cleanNotes(now.notes)) }));
  return { notes: all.filter((n) => !n.date), day: all.find((n) => n.date), change };
}
export function useChecks() {
  const [data, set] = usePrefs('data');
  return { checks: cleanChecks(data.checks), change: (f: (now: Check[]) => Check[]) => set((now) => ({ checks: f(cleanChecks(now.checks)) })) };
}
/** ₮ for 1 ₩ as the person typed it ("2,45" works too). */
export function cleanRate(v: unknown): number | undefined {
  const n = Number(String(v ?? '').replace(',', '.').trim());
  return Number.isFinite(n) && n > 0 && n < 1000 ? n : undefined;
}
