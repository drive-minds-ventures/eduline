import AsyncStorage from '@react-native-async-storage/async-storage';
import { Platform } from 'react-native';
import { create } from 'zustand';

import type { LanguageSchool as ApiLanguageSchool, LanguageSchoolChoice } from '@eduline/api';

import { api } from '@/lib/api';
import { palette } from '@/theme';

import type { Choice, LanguageSchool } from './types';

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
      // Only a list that was loaded whole counts (not the one school remembered from the student's pick)
      set({ status: status === 'ready' ? 'ready' : 'error' });
    }
  },
}));

/** Keeps a school the server sent with the student's pick, so its name shows before the whole list is loaded. */
function rememberLanguageSchool(s: ApiLanguageSchool) {
  const { schools } = useLanguageSchoolData.getState();
  if (schools.some((x) => x.id === s.id)) return;
  useLanguageSchoolData.setState({ schools: [...schools, toApp(s, schools.length)] });
}

/** A school by id from the loaded list, or null (not loaded yet, or hidden by staff since). */
export function languageSchoolById(id: string | undefined): LanguageSchool | null {
  return (id && useLanguageSchoolData.getState().schools.find((s) => s.id === id)) || null;
}

/** The cities that have a centre, in the order the staff list them. */
export function citiesOf(schools: LanguageSchool[]): string[] {
  return [...new Set(schools.map((s) => s.city).filter(Boolean))];
}

// ---------------------------------------------------------------- the student's pick

/** A pick not yet on the server (the save failed): kept on the phone and sent again until it is. */
type Pending = { accountId: string; schoolId: string; intake: string };
const PENDING_KEY = 'eduline.languageSchoolChoice.pending';
const RETRY_MS = 30_000;
const storageOk = () => !(Platform.OS === 'web' && typeof window === 'undefined');
let retryTimer: ReturnType<typeof setTimeout> | undefined;

async function readPending(accountId: string): Promise<Pending | null> {
  if (!storageOk()) return null;
  const raw = await AsyncStorage.getItem(PENDING_KEY).catch(() => null);
  try {
    const p = raw ? (JSON.parse(raw) as Pending) : null;
    return p && p.accountId === accountId && p.schoolId ? p : null;
  } catch {
    return null;
  }
}

async function send(p: Pending): Promise<boolean> {
  try {
    await api('/v1/language-school-choice', { method: 'PUT', body: { schoolId: p.schoolId, intake: p.intake } });
  } catch (e) {
    console.warn('[language-schools] save choice failed', e instanceof Error ? e.message : e);
    return false;
  }
  // Sent: forget it, unless a newer pick replaced it meanwhile
  const now = await readPending(p.accountId);
  if (now && now.schoolId === p.schoolId && now.intake === p.intake) await AsyncStorage.removeItem(PENDING_KEY).catch(() => undefined);
  return true;
}

/** Sends a pick that didn't reach the server yet. True when nothing is left to send. */
export async function sendPendingLanguageSchoolChoice(accountId: string): Promise<boolean> {
  const p = await readPending(accountId);
  return !p || send(p);
}

/**
 * Saves the student's pick on the server (PUT /v1/language-school-choice), so their consultant sees it on the card.
 * It is kept on the phone first: if the save fails (no connection), it is sent again in a while, and on every
 * profile refresh and app start, until the server has it.
 */
export async function saveLanguageSchoolChoice(accountId: string, schoolId: string, intake: string) {
  const p: Pending = { accountId, schoolId, intake };
  if (storageOk()) await AsyncStorage.setItem(PENDING_KEY, JSON.stringify(p)).catch(() => undefined);
  if (await send(p)) return;
  clearTimeout(retryTimer);
  retryTimer = setTimeout(() => void sendPendingLanguageSchoolChoice(accountId), RETRY_MS);
}

/**
 * The student's pick, for the session: one not sent yet (it is sent now), else the one on the server
 * (GET /v1/language-school-choice). Undefined when there is none, or the server can't be reached.
 */
export async function readLanguageSchoolChoice(accountId: string): Promise<Choice | undefined> {
  const pending = await readPending(accountId);
  if (pending) {
    void send(pending);
    // The journey names the school from the list: have it before the session starts
    await useLanguageSchoolData.getState().load();
    return { kind: 'school', schoolId: pending.schoolId, intake: pending.intake };
  }
  try {
    const { choice } = await api<{ choice: LanguageSchoolChoice | null }>('/v1/language-school-choice');
    if (!choice) return undefined;
    rememberLanguageSchool(choice.school);
    return { kind: 'school', schoolId: choice.school.id, intake: choice.intake };
  } catch (e) {
    console.warn('[language-schools] read choice failed', e instanceof Error ? e.message : e);
    return undefined;
  }
}
