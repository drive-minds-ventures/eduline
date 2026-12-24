import AsyncStorage from '@react-native-async-storage/async-storage';
import { Platform } from 'react-native';
import { create } from 'zustand';

import type { LanguageSchool as ApiLanguageSchool, LanguageSchoolChoice } from '@eduline/api';

import { api, ApiError } from '@/lib/api';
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
  /** The school of the student's own pick, as the server sent it with the pick. It is kept apart from the list, so
   *  its name shows before the list is loaded, when loading fails, and after staff hide the school. */
  picked: LanguageSchool | null;
  load: (force?: boolean) => Promise<void>;
};

export const useLanguageSchoolData = create<State>((set, get) => ({
  status: 'idle',
  schools: [],
  picked: null,
  load: async (force) => {
    const { status } = get();
    if (status === 'loading' || (status === 'ready' && !force)) return;
    set({ status: 'loading' });
    try {
      const res = await api<{ items: ApiLanguageSchool[] }>('/v1/language-schools');
      set({ status: 'ready', schools: res.items.map(toApp) });
    } catch (e) {
      console.warn('[language-schools] load failed', e instanceof Error ? e.message : e);
      set({ status: status === 'ready' ? 'ready' : 'error' });
    }
  },
}));

/** A school by id from the loaded list, or the student's own pick; null when neither has it. */
export function findLanguageSchool(state: Pick<State, 'schools' | 'picked'>, id: string | undefined): LanguageSchool | null {
  if (!id) return null;
  return state.schools.find((s) => s.id === id) ?? (state.picked?.id === id ? state.picked : null);
}

export const languageSchoolById = (id: string | undefined) => findLanguageSchool(useLanguageSchoolData.getState(), id);

/** The cities that have a centre, in the order the staff list them. */
export function citiesOf(schools: LanguageSchool[]): string[] {
  return [...new Set(schools.map((s) => s.city).filter(Boolean))];
}

// ---------------------------------------------------------------- the student's pick

/** A pick not yet on the server (the save failed): kept on the phone, per account, and sent again until it is. */
type Pending = { accountId: string; schoolId: string; intake: string };
type SendResult = 'sent' | 'failed' | 'refused';
const pendingKey = (accountId: string) => `eduline.languageSchoolChoice.pending.${accountId}`;
const RETRY_MS = 30_000;
const storageOk = () => !(Platform.OS === 'web' && typeof window === 'undefined');

/** Whose pick may be sent: the request carries the signed-in account's token, so nobody else's. */
let owner: string | undefined;
let retryTimer: ReturnType<typeof setTimeout> | undefined;
let queue: Promise<unknown> = Promise.resolve(); // one save at a time, so the last pick is the one that stays
let refused: (accountId: string, schoolId: string) => void = () => undefined;

/** Called when the server no longer offers the picked school (staff hid it): the session drops the pick. */
export function onLanguageSchoolRefused(fn: typeof refused) {
  refused = fn;
}

/** The signed-in account changed (or signed out): another account's unsent pick waits on the phone for its owner. */
export function setLanguageSchoolOwner(accountId: string | undefined) {
  if (owner === accountId) return;
  owner = accountId;
  clearTimeout(retryTimer);
  useLanguageSchoolData.setState({ picked: null });
}

async function readPending(accountId: string): Promise<Pending | null> {
  if (!storageOk()) return null;
  const raw = await AsyncStorage.getItem(pendingKey(accountId)).catch(() => null);
  try {
    const p = raw ? (JSON.parse(raw) as Pending) : null;
    return p && p.accountId === accountId && p.schoolId ? p : null;
  } catch {
    return null;
  }
}

/** Forgets a pick that is settled, unless a newer one replaced it meanwhile. */
async function forget(p: Pending) {
  const now = await readPending(p.accountId);
  if (now && now.schoolId === p.schoolId && now.intake === p.intake) {
    await AsyncStorage.removeItem(pendingKey(p.accountId)).catch(() => undefined);
  }
}

function send(p: Pending): Promise<SendResult> {
  const run = queue.then(async (): Promise<SendResult> => {
    if (owner !== p.accountId) return 'failed';
    try {
      await api('/v1/language-school-choice', { method: 'PUT', body: { schoolId: p.schoolId, intake: p.intake } });
    } catch (e) {
      console.warn('[language-schools] save choice failed', e instanceof Error ? e.message : e);
      if (e instanceof ApiError && e.code === 'unknown_school') {
        await forget(p);
        void useLanguageSchoolData.getState().load(true);
        refused(p.accountId, p.schoolId);
        return 'refused';
      }
      if (owner === p.accountId) {
        clearTimeout(retryTimer);
        retryTimer = setTimeout(() => void sendPending(p.accountId), RETRY_MS);
      }
      return 'failed';
    }
    await forget(p);
    return 'sent';
  });
  queue = run;
  return run;
}

async function sendPending(accountId: string) {
  const p = await readPending(accountId);
  if (p) await send(p);
}

/**
 * Saves the student's pick on the server (PUT /v1/language-school-choice), so their consultant sees it on the card.
 * It is kept on the phone first: if the save fails (no connection), it is sent again in a while, and on every
 * profile refresh and app start, until the server has it.
 */
export async function saveLanguageSchoolChoice(accountId: string, schoolId: string, intake: string) {
  const p: Pending = { accountId, schoolId, intake };
  if (storageOk()) await AsyncStorage.setItem(pendingKey(accountId), JSON.stringify(p)).catch(() => undefined);
  await send(p);
}

/**
 * The signed-in student's pick: one not sent yet (it is sent now), else the one on the server
 * (GET /v1/language-school-choice). Undefined when there is none, or the server can't be reached.
 */
export async function readLanguageSchoolChoice(accountId: string): Promise<Choice | undefined> {
  setLanguageSchoolOwner(accountId);
  const pending = await readPending(accountId);
  if (pending) {
    // The journey names the school from the list: have it before the session starts
    const [result] = await Promise.all([send(pending), useLanguageSchoolData.getState().load()]);
    if (result !== 'refused') return { kind: 'school', schoolId: pending.schoolId, intake: pending.intake };
  }
  try {
    const { choice } = await api<{ choice: LanguageSchoolChoice | null }>('/v1/language-school-choice');
    if (!choice) return undefined;
    if (owner === accountId) useLanguageSchoolData.setState({ picked: toApp(choice.school, 0) });
    return { kind: 'school', schoolId: choice.school.id, intake: choice.intake };
  } catch (e) {
    console.warn('[language-schools] read choice failed', e instanceof Error ? e.message : e);
    return undefined;
  }
}
