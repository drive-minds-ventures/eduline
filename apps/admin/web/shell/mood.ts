import { useEffect, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { usePrefs } from '../prefs/store';
import type { Face } from '../prefs/faces';
import type { MePrefs } from '../prefs/me';

export type Until = 'm30' | 'h1' | 'today' | 'keep';
export function untilTime(u: Until, now = new Date()): string | undefined {
  if (u === 'keep') return undefined;
  if (u === 'today') return new Date(now.getFullYear(), now.getMonth(), now.getDate(), 23, 59, 59).toISOString();
  return new Date(now.getTime() + (u === 'm30' ? 30 : 60) * 60_000).toISOString();
}
/** A status that still counts: its time isn't over. */
export function liveMood(m: Face['mood'] | undefined, now = Date.now()): NonNullable<Face['mood']> | null {
  if (!m || typeof m !== 'object' || typeof m.emoji !== 'string' || typeof m.text !== 'string' || !(m.emoji || m.text)) return null;
  if (m.until && !(Date.parse(m.until) > now)) return null;
  return m;
}
export const untilText = (iso: string, lang: string) => new Date(iso).toLocaleTimeString(lang === 'en' ? 'en-GB' : lang, { hour: '2-digit', minute: '2-digit', hour12: false });

/** My avatar and status. Colleagues' copies (and mine beside my name) are read again once the change is saved. */
export function useMine(): [MePrefs, (patch: Partial<MePrefs>) => void] {
  const [me, set] = usePrefs('me');
  const qc = useQueryClient();
  return [me, (patch) => { set(patch); setTimeout(() => void qc.invalidateQueries({ queryKey: ['faces'] }), 1600); }];
}
export function useMyMood() {
  const m = usePrefs('me')[0].mood;
  const [, tick] = useState(0);
  useEffect(() => {
    if (!m?.until) return;
    const ms = Date.parse(m.until) - Date.now();
    if (!(ms > 0 && ms < 864e5)) return;
    const id = setTimeout(() => tick((x) => x + 1), ms + 500);
    return () => clearTimeout(id);
  }, [m?.until]);
  return liveMood(m as Face['mood']);
}
