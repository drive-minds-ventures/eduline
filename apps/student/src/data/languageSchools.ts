import { create } from 'zustand';

import type { LanguageSchool as ApiLanguageSchool } from '@eduline/api';

import { api } from '@/lib/api';
import { palette } from '@/theme';

import type { LanguageSchool } from './types';

/**
 * Korean university language centres (M10, M14, M15), from GET /v1/language-schools (app.schools on the server, kept
 * up to date by staff). What the server doesn't know yet (fees, dorm, payment) reads "ask your consultant".
 */

const ask = 'Зөвлөхөөс асууна уу';
const tints = [palette.blueSoft, palette.greenSoft, palette.eggshell, palette.purpleSoft];

function toApp(s: ApiLanguageSchool, i: number): LanguageSchool {
  const tags: LanguageSchool['tags'] = [];
  if (s.hasDorm) tags.push({ label: 'Дотуур байртай', tone: 'success' });
  if (s.installments) tags.push({ label: 'Хуваан төлөх', tone: 'warning' });
  tags.push({ label: 'D-4', tone: 'info' });
  return {
    id: s.id,
    name: s.name,
    shortName: s.shortName || s.name,
    fullName: s.fullName || s.name,
    city: s.city,
    district: s.district,
    tags,
    tint: tints[i % tints.length],
    hasDorm: s.hasDorm ?? null,
    dormNote: s.dormNote || undefined,
    installments: s.installments,
    terms: s.terms.map((t) => ({ ...t, open: t.term === s.openTerm })),
    fees: {
      registration: s.fees.registration || ask,
      tuition: s.fees.tuition || ask,
      dorm: s.fees.dorm || (s.hasDorm ? ask : undefined),
    },
    paymentNote: s.paymentNote || ask,
    photos: 0,
  };
}

type State = {
  status: 'idle' | 'loading' | 'ready' | 'error';
  schools: LanguageSchool[];
  load: (force?: boolean) => Promise<void>;
};

export const useLanguageSchoolData = create<State>((set, get) => ({
  status: 'idle',
  schools: [],
  load: async (force) => {
    const { status } = get();
    if (status === 'loading' || (status === 'ready' && !force)) return;
    set({ status: 'loading' });
    try {
      const res = await api<{ items: ApiLanguageSchool[] }>('/v1/language-schools');
      set({ status: 'ready', schools: res.items.map(toApp) });
    } catch (e) {
      console.warn('[language-schools] load failed', e instanceof Error ? e.message : e);
      set({ status: get().schools.length ? 'ready' : 'error' });
    }
  },
}));

/** A school by id from the loaded list, or null (not loaded yet, or hidden by staff since). */
export function languageSchoolById(id: string | undefined): LanguageSchool | null {
  return (id && useLanguageSchoolData.getState().schools.find((s) => s.id === id)) || null;
}

/** The cities that have a centre, in the order the staff list them. */
export function citiesOf(schools: LanguageSchool[]): string[] {
  return [...new Set(schools.map((s) => s.city).filter(Boolean))];
}

/**
 * Saves the student's pick on the server (PUT /v1/language-school-choice), so their consultant sees it on the card.
 * The app keeps its own copy as before; a failed save is retried on the next pick.
 */
export async function saveLanguageSchoolChoice(schoolId: string, intake: string) {
  try {
    await api('/v1/language-school-choice', { method: 'PUT', body: { schoolId, intake } });
  } catch (e) {
    console.warn('[language-schools] save choice failed', e instanceof Error ? e.message : e);
  }
}
