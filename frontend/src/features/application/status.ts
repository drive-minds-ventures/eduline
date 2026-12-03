import { useFocusEffect } from 'expo-router';
import { useCallback } from 'react';
import { create } from 'zustand';

import type { User } from '@/data/types';
import { api } from '@/lib/api';

/** Response of GET /v1/application-status (live Bitrix24 deal, read-only; backend modules/journey). */
export type ApplicationStatus =
  | { linked: false }
  | {
      linked: true;
      deal: {
        id: number;
        pipeline: { id: number; name: string };
        stage: {
          id: string;
          name: string;
          semantics: 'process' | 'success' | 'failure';
          /** 0-based position on the pipeline's road (-1 for a failure stage). */
          index: number;
          total: number;
        };
        stages: { id: string; name: string }[];
        /** ISO date the deal last changed in Bitrix24. */
        updatedAt: string;
        consultant: { name: string; position: string | null; photoUrl: string | null } | null;
      };
    };

type State = {
  userId: string | null;
  data: ApplicationStatus | null;
  error: boolean;
  loading: boolean;
  fetchedAt: number;
  load: (userId: string, force?: boolean) => Promise<void>;
};

/** Refetch when a screen regains focus if the copy is older than this. */
const STALE_MS = 15_000;

/** Shared by Home and Journey so both show the same, latest copy. */
export const useApplicationStatus = create<State>((set, get) => ({
  userId: null,
  data: null,
  error: false,
  loading: false,
  fetchedAt: 0,

  load: async (userId, force) => {
    const s = get();
    const sameUser = s.userId === userId;
    if (sameUser && s.loading) return;
    if (sameUser && !force && Date.now() - s.fetchedAt < STALE_MS) return;

    // A different user never sees the previous user's status.
    set(sameUser ? { loading: true } : { userId, data: null, error: false, loading: true, fetchedAt: 0 });
    let data: ApplicationStatus | null = null;
    let error: unknown = null;
    try {
      data = await api<ApplicationStatus>('/v1/application-status');
    } catch (e) {
      error = e;
    }
    if (get().userId !== userId) return; // signed in as someone else meanwhile
    if (error || !data) {
      console.warn('[application] status failed', error instanceof Error ? error.message : error);
      set({ loading: false, error: true, fetchedAt: Date.now() });
    } else {
      set({ loading: false, error: false, data, fetchedAt: Date.now() });
    }
  },
}));

/** Loads the status whenever the screen comes into focus (if stale). Returns a pull-to-refresh handler. */
export function useApplicationStatusOnFocus(user: User | null) {
  const load = useApplicationStatus((s) => s.load);
  const userId = user?.account ? user.id : null;

  useFocusEffect(
    useCallback(() => {
      if (userId) load(userId);
    }, [userId, load]),
  );

  const refreshing = useApplicationStatus((s) => s.loading && s.data !== null);
  const refresh = useCallback(() => {
    if (userId) load(userId, true);
  }, [userId, load]);
  return { refresh: userId ? refresh : undefined, refreshing };
}

/** "1.1 ШИНЭ БҮРТГЭЛ" → "Шинэ бүртгэл": staff stage names are numbered and upper case. */
export function prettyStage(name: string) {
  const text = name.replace(/^\s*\d+(\.\d+)*\.?\s*/, '').trim().toLocaleLowerCase('mn');
  const cased = text.charAt(0).toLocaleUpperCase('mn') + text.slice(1);
  return cased.replace(/eduline/gi, 'Eduline').replace(/\s*-\s*/g, ' - ').replace(/\s+/g, ' ');
}

/** "11.23 22:22" in the phone's time zone. */
export function fmtUpdated(iso: string) {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  const p = (n: number) => String(n).padStart(2, '0');
  return `${p(d.getMonth() + 1)}.${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}
