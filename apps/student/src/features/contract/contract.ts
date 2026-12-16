import { useFocusEffect } from 'expo-router';
import { useCallback } from 'react';
import { create } from 'zustand';

import type { ContractSignInput, ContractState } from '@eduline/api';

import type { User } from '@/data/types';
import { criticalFailure } from '@/features/diagnostics/criticalFailure';
import { api, ApiError } from '@/lib/api';

export type { ContractState };

const NOT_READY: ContractState = { status: 'not_ready', guardianRequired: false, contract: null, signature: null, guardianSignature: null };

type State = {
  userId: string | null;
  data: ContractState | null;
  error: boolean;
  loading: boolean;
  load: (userId: string) => Promise<void>;
};

/**
 * The student's contract (GET /v1/contract, backend modules/contracts): `not_ready` until the consultant
 * moves the deal to stage 4.1 ГЭРЭЭ, then `ready` with the text to sign, then `signed` with the signed copy.
 * Shared by the contract screen and the signing screen.
 */
export const useContract = create<State>((set, get) => ({
  userId: null,
  data: null,
  error: false,
  loading: false,

  load: async (userId) => {
    const same = get().userId === userId;
    if (same && get().loading) return;
    set(same ? { loading: true } : { userId, data: null, error: false, loading: true });
    try {
      const data = await api<ContractState>('/v1/contract');
      if (get().userId === userId) set({ data, error: false, loading: false });
    } catch (e) {
      if (get().userId !== userId) return;
      // 403/404: not a student account. Nothing to sign: the calm "not yet" state, not an error.
      if (e instanceof ApiError && (e.status === 403 || e.status === 404)) {
        set({ data: NOT_READY, error: false, loading: false });
        return;
      }
      console.warn('[contract] load failed', e instanceof Error ? e.message : e);
      set({ error: true, loading: false });
    }
  },
}));

/** Loads the contract when the screen comes into focus. Demo profiles have no account: nothing to sign. */
export function useContractOnFocus(user: User | null) {
  const load = useContract((s) => s.load);
  const userId = user?.account ? user.id : null;
  useFocusEffect(
    useCallback(() => {
      if (userId) load(userId);
    }, [userId, load]),
  );
  const refreshing = useContract((s) => s.loading && s.data !== null);
  const refresh = useCallback(() => {
    if (userId) load(userId);
  }, [userId, load]);
  const data = useContract((s) => (userId && s.userId === userId ? s.data : null));
  const error = useContract((s) => s.error);
  return { data: userId ? data : NOT_READY, error: userId ? error : false, refresh: userId ? refresh : undefined, refreshing };
}

export type SignResult = { ok: true } | { ok: false; message: string };

/** POST /v1/contract/sign. On success the store holds the signed state. */
export async function signContract(input: ContractSignInput): Promise<SignResult> {
  const reportFailure = criticalFailure('contract_sign');
  try {
    const data = await api<ContractState>('/v1/contract/sign', { method: 'POST', body: input });
    useContract.setState({ data });
    return { ok: true };
  } catch (e) {
    reportFailure(e);
    if (e instanceof ApiError) {
      const code = e.code;
      if (code === 'contract_changed') {
        const userId = useContract.getState().userId;
        if (userId) void useContract.getState().load(userId);
        return { ok: false, message: 'Гэрээ шинэчлэгдсэн байна. Дахин уншаад гарын үсгээ зурна уу.' };
      }
      if (code === 'already_signed') return { ok: false, message: 'Та гэрээгээ аль хэдийн баталгаажуулсан байна.' };
      if (code === 'not_ready') return { ok: false, message: 'Гэрээ тань одоогоор бэлэн болоогүй байна.' };
      if (e.status === 400) return { ok: false, message: 'Нэрээ бүтэн бичиж, гарын үсгээ зурна уу.' };
    }
    return { ok: false, message: 'Илгээж чадсангүй. Интернэтээ шалгаад дахин оролдоно уу.' };
  }
}

/** "2026.12.10" */
export function formatDate(iso: string) {
  const d = new Date(iso);
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}.${p(d.getMonth() + 1)}.${p(d.getDate())}`;
}
