import type { SchoolChoice, SchoolChoices } from '@eduline/api';
import { useFocusEffect } from 'expo-router';
import { useCallback } from 'react';
import { create } from 'zustand';

import type { User } from '@/data/types';
import { findUniversity } from '@/data/universityData';
import { api, ApiError } from '@/lib/api';
import { useSession } from '@/state/session';

export type { SchoolChoice };

/** How many universities a student may choose (the deal has five school slots in Bitrix24). */
export const MAX_CHOICES = 5;

/** A university page, and optionally one of its programmes (its index in the page's programs). */
export type ChoicePick = { pageId: string; programIndex: number | null };

/** One entry of the list sent to PUT /v1/school-choices: a choice already in it, or a new pick. */
type Entry = { id: string } | ChoicePick;

type State = {
  userId: string | null;
  /** Demo profiles have no account: their list stays on the phone and nobody approves it. */
  local: boolean;
  choices: SchoolChoice[];
  /** When the list was sent to the consultant; null until then, and after a change. */
  submittedAt: string | null;
  loaded: boolean;
  loading: boolean;
  error: boolean;
  saving: boolean;
  load: (user: User, force?: boolean) => Promise<void>;
  /** Replaces the list (in order of preference). Returns why it couldn't be saved, or null. */
  save: (entries: Entry[]) => Promise<string | null>;
  /** The student is done choosing: sends the list to the consultant. Returns why it couldn't, or null. */
  submit: () => Promise<string | null>;
  reset: () => void;
};

/**
 * The universities the student chose (up to five, in their order of preference): GET/PUT /v1/school-choices. They
 * stay in Eduline's database until the student's consultant approves each one, which writes it into the deal in
 * Bitrix24, or declines it with a reason.
 */
export const useSchoolChoices = create<State>((set, get) => ({
  userId: null,
  local: false,
  choices: [],
  submittedAt: null,
  loaded: false,
  loading: false,
  error: false,
  saving: false,

  load: async (user, force) => {
    const s = get();
    const same = s.userId === user.id;
    if (!user.account) {
      if (!same) set({ userId: user.id, local: true, choices: [], submittedAt: null, loaded: true, loading: false, error: false });
      return;
    }
    if (same && (s.loading || (s.loaded && !force))) return;
    set(same ? { loading: true } : { userId: user.id, local: false, choices: [], submittedAt: null, loaded: false, loading: true, error: false });
    const before = get().choices;
    try {
      const data = await api<SchoolChoices>('/v1/school-choices');
      if (get().userId !== user.id) return;
      // A list saved while this was loading is newer than this answer.
      const newer = get().saving || get().choices !== before;
      set({ ...(newer ? {} : { choices: data.choices, submittedAt: data.submittedAt ?? null }), loaded: true, loading: false, error: false });
      openStep3(get());
    } catch (e) {
      if (get().userId !== user.id) return;
      console.warn('[school-choices] load failed', e instanceof Error ? e.message : e);
      set({ loading: false, error: true });
    }
  },

  save: async (entries) => {
    const s = get();
    if (entries.length > MAX_CHOICES) return saveError('too_many');
    if (s.local) {
      set({ choices: localList(s.choices, entries), submittedAt: null });
      return null;
    }
    set({ saving: true });
    try {
      const data = await api<SchoolChoices>('/v1/school-choices', { method: 'PUT', body: { choices: entries } });
      set({ choices: data.choices, submittedAt: data.submittedAt ?? null, saving: false, loaded: true, error: false });
      return null;
    } catch (e) {
      set({ saving: false });
      return saveError(e instanceof ApiError ? e.code : '');
    }
  },

  submit: async () => {
    if (get().local) {
      set({ submittedAt: new Date().toISOString() });
      openStep3(get());
      return null;
    }
    set({ saving: true });
    try {
      const data = await api<SchoolChoices>('/v1/school-choices/submit', { method: 'POST' });
      set({ choices: data.choices, submittedAt: data.submittedAt ?? null, saving: false });
      openStep3(get());
      return null;
    } catch (e) {
      set({ saving: false });
      return saveError(e instanceof ApiError ? e.code : '');
    }
  },

  reset: () => set({ userId: null, local: false, choices: [], submittedAt: null, loaded: false, loading: false, error: false, saving: false }),
}));

function saveError(code: string): string {
  switch (code) {
    case 'too_many':
      return `Хамгийн ихдээ ${MAX_CHOICES} сургууль сонгоно.`;
    case 'duplicate':
      return 'Энэ сургууль таны жагсаалтад аль хэдийн байна.';
    case 'approved_kept':
      return 'Зөвлөх тань баталгаажуулсан сургуулийг хасах боломжгүй. Өөрчлөх бол зөвлөхтэйгөө холбогдоно уу.';
    case 'declined_left':
      return 'Татгалзсан сургуулиа хасах эсвэл өөр хөтөлбөр сонгоод дахин илгээнэ үү.';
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

/** Step 2 is done once the student sent the list and the consultant approved every university in it: the journey goes
 *  on to step 3, whose form is written for the first programme in the list. Demo profiles have no consultant. */
function openStep3({ userId, choices, submittedAt, local }: State) {
  const { user, choose } = useSession.getState();
  if (user?.id !== userId || user.group !== 'higher' || user.journeyStep >= 3) return;
  if (!submittedAt || choices.length === 0 || !(local || choices.every((c) => c.status === 'approved'))) return;
  const c = choices.find((x) => x.pageId != null && x.programIndex != null);
  choose(c ? { kind: 'program', universityId: c.pageId!, programId: `${c.pageId}~${c.programIndex}` } : undefined);
}

/** Reloads the list when the screen comes into focus (the consultant may have decided); returns a pull-to-refresh handler. */
export function useSchoolChoicesOnFocus(user: User | null) {
  const load = useSchoolChoices((s) => s.load);
  const userId = user?.id;
  useFocusEffect(
    useCallback(() => {
      if (userId) void load(useSession.getState().user!, true);
    }, [userId, load]),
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
