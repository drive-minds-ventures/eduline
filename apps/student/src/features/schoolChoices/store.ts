import type { SchoolChoice, SchoolChoices } from '@eduline/api';
import { useFocusEffect } from 'expo-router';
import { useCallback } from 'react';
import { create } from 'zustand';

import type { User } from '@/data/types';
import { findUniversity } from '@/data/universityData';
import { api, ApiError } from '@/lib/api';

export type { SchoolChoice };

/** How many universities the student may choose until the server says (max): the contract made in Mongolia is for
 *  three, the deal has five school slots in Bitrix24. */
const maxFor = (user: User) => (user.group === 'higher' && user.applyFrom !== 'kr' ? 3 : 5);

/** A university page, and optionally one of its programmes (its index in the page's programs). */
export type ChoicePick = { pageId: string; programIndex: number | null };

/** One entry of the list sent to PUT /v1/school-choices: a choice already in it, or a new pick. */
type Entry = { id: string } | ChoicePick;

type State = {
  userId: string | null;
  /** Demo profiles have no account: their list stays on the phone and nobody approves it. */
  local: boolean;
  choices: SchoolChoice[];
  /** How many they may choose. A list made in an older app may be longer: it can be reordered, not added to. */
  max: number;
  loaded: boolean;
  loading: boolean;
  error: boolean;
  saving: boolean;
  load: (user: User, force?: boolean) => Promise<void>;
  /** Replaces the list (in order of preference). Returns why it couldn't be saved, or null. */
  save: (entries: Entry[]) => Promise<string | null>;
  reset: () => void;
};

/**
 * The universities the student chose (up to `max`, in their order of preference): GET/PUT /v1/school-choices. They
 * stay in Eduline's database until the student's consultant approves each one, which writes it into the deal in
 * Bitrix24, or declines it with a reason.
 */
export const useSchoolChoices = create<State>((set, get) => ({
  userId: null,
  local: false,
  choices: [],
  max: 5,
  loaded: false,
  loading: false,
  error: false,
  saving: false,

  load: async (user, force) => {
    const s = get();
    const same = s.userId === user.id;
    if (!user.account) {
      if (!same) set({ userId: user.id, local: true, choices: [], max: maxFor(user), loaded: true, loading: false, error: false });
      return;
    }
    if (same && (s.loading || (s.loaded && !force))) return;
    set(same ? { loading: true } : { userId: user.id, local: false, choices: [], max: maxFor(user), loaded: false, loading: true, error: false });
    try {
      const data = await api<SchoolChoices>('/v1/school-choices');
      if (get().userId === user.id) set({ choices: data.choices, max: data.max, loaded: true, loading: false, error: false });
    } catch (e) {
      if (get().userId !== user.id) return;
      console.warn('[school-choices] load failed', e instanceof Error ? e.message : e);
      set({ loading: false, error: true });
    }
  },

  save: async (entries) => {
    const s = get();
    if (entries.length > s.max && entries.length > s.choices.length) return saveError('too_many', s.max);
    if (s.local) {
      set({ choices: localList(s.choices, entries) });
      return null;
    }
    set({ saving: true });
    try {
      const data = await api<SchoolChoices>('/v1/school-choices', { method: 'PUT', body: { choices: entries } });
      set({ choices: data.choices, max: data.max, saving: false, loaded: true, error: false });
      return null;
    } catch (e) {
      set({ saving: false });
      return saveError(e instanceof ApiError ? e.code : '', s.max);
    }
  },

  reset: () => set({ userId: null, local: false, choices: [], max: 5, loaded: false, loading: false, error: false, saving: false }),
}));

function saveError(code: string, max: number): string {
  switch (code) {
    case 'too_many':
      return `Хамгийн ихдээ ${max} сургууль сонгоно.`;
    case 'duplicate':
      return 'Энэ сургууль таны жагсаалтад аль хэдийн байна.';
    case 'approved_kept':
      return 'Зөвлөх тань баталгаажуулсан сургуулийг хасах боломжгүй. Өөрчлөх бол зөвлөхтэйгөө холбогдоно уу.';
    case 'unknown_page':
    case 'unknown_program':
      return 'Энэ сургуулийн мэдээлэл шинэчлэгдсэн байна. Хуудсаа дахин нээгээд оролдоно уу.';
    default:
      return 'Хадгалж чадсангүй. Интернэт холболтоо шалгаад дахин оролдоно уу.';
  }
}

/** A demo profile's list, made on the phone the way the server would. */
function localList(current: SchoolChoice[], entries: Entry[]): SchoolChoice[] {
  return entries.map((e, i) => {
    if ('id' in e) {
      const c = current.find((x) => x.id === e.id)!;
      return { ...c, rank: i + 1 };
    }
    const same = current.find((x) => x.pageId === e.pageId);
    if (same) return { ...same, rank: i + 1, programIndex: e.programIndex, programName: null, status: 'pending', declineReason: null };
    const u = findUniversity(e.pageId);
    return {
      id: e.pageId,
      rank: i + 1,
      pageId: e.pageId,
      programIndex: e.programIndex,
      programName: null,
      school: { slug: e.pageId, name: u?.name ?? e.pageId, nameKo: u?.koreanName ?? null },
      status: 'pending',
      declineReason: null,
      decidedBy: null,
      decidedAt: null,
      slot: null,
    };
  });
}

const keep = (choices: SchoolChoice[]): Entry[] => choices.map((c) => ({ id: c.id }));

/** Adds a pick at the end of the list. A university already in the list keeps its place and takes the pick's
 *  programme (one entry per university page). */
export function addChoice(pick: ChoicePick) {
  const { choices, save } = useSchoolChoices.getState();
  const entries: Entry[] = choices.map((c) => (c.pageId === pick.pageId ? pick : { id: c.id }));
  if (!choices.some((c) => c.pageId === pick.pageId)) entries.push(pick);
  return save(entries);
}

export function removeChoice(id: string) {
  const { choices, save } = useSchoolChoices.getState();
  return save(keep(choices.filter((c) => c.id !== id)));
}

/** Moves a choice one place up (-1) or down (+1). */
export function moveChoice(id: string, by: -1 | 1) {
  const { choices, save } = useSchoolChoices.getState();
  const i = choices.findIndex((c) => c.id === id);
  const j = i + by;
  if (i < 0 || j < 0 || j >= choices.length) return Promise.resolve(null);
  const next = [...choices];
  [next[i], next[j]] = [next[j], next[i]];
  return save(keep(next));
}

/** The student's choice of a university page (whatever programme it has), if they have one. */
export function useChoiceFor(pageId: string | null): SchoolChoice | undefined {
  const choices = useSchoolChoices((s) => s.choices);
  return pageId ? choices.find((c) => c.pageId === pageId) : undefined;
}

/** Loads the list when the screen comes into focus; returns a pull-to-refresh handler. */
export function useSchoolChoicesOnFocus(user: User | null) {
  const load = useSchoolChoices((s) => s.load);
  useFocusEffect(
    useCallback(() => {
      if (user) void load(user);
    }, [user, load]),
  );
  const refreshing = useSchoolChoices((s) => s.loading && s.loaded);
  const refresh = useCallback(() => {
    if (user) void load(user, true);
  }, [user, load]);
  return { refresh, refreshing };
}

export const statusLabel: Record<SchoolChoice['status'], string> = {
  pending: 'Зөвлөх шалгаж байна',
  approved: 'Зөвшөөрсөн',
  declined: 'Татгалзсан',
};
