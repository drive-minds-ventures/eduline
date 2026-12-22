// Looks people send each other, and each team's starting look (GET/POST/DELETE /looks).
import { useQuery } from '@tanstack/react-query';
import { api } from '../api';
import { LOOK_AREAS, type Prefs } from './types';

export type LookPart = 'look' | 'home' | 'nav';
export interface SentLook { id: string; name: string; fromName: string; team: string | null; look: Partial<Prefs>; mine: boolean }
export const useLooks = (enabled = true) => useQuery({ queryKey: ['looks'], enabled, queryFn: () => api.get<SentLook[]>('/api/looks'), staleTime: 60_000, retry: false });

/** What goes out: only the parts chosen and changed, without the pictures only their owner can open. */
export function toSend(mine: Prefs, parts: LookPart[]): Partial<Prefs> {
  const out: Partial<Prefs> = {};
  for (const p of parts) {
    const v: any = { ...mine[p] };
    if (p === 'look') { delete v.photo; if (v.background === 'photo') delete v.background; }
    if (p === 'home' && v.place === 'photo') delete v.place;
    if (Object.keys(v).length) (out as any)[p] = v;
  }
  return out;
}
/** What a look sent to me may change: its three areas, when they are what they should be. */
export function received(raw: unknown): Partial<Prefs> {
  const out: any = {};
  if (raw && typeof raw === 'object') for (const a of LOOK_AREAS) { const v = (raw as any)[a]; if (v && typeof v === 'object' && !Array.isArray(v)) out[a] = v; }
  return out;
}
