import { useFocusEffect } from 'expo-router';
import { useCallback } from 'react';
import { create } from 'zustand';

import type { ContractSignInput, ContractState } from '@eduline/api';

import type { User } from '@/data/types';
import { criticalFailure } from '@/features/diagnostics/criticalFailure';
import { resolveContractScope, type ContractScope } from '@/features/programs';
import { api, ApiError } from '@/lib/api';

export { resolveContractScope, type ContractScope, type ContractState };

const NOT_READY: ContractState = { status: 'not_ready', guardianRequired: false, contract: null, signature: null, guardianSignature: null };

type ContractTarget = { userId: string; classId?: string; scope: ContractScope };

type State = {
  target: ContractTarget | null;
  scopeKey: string | null;
  data: ContractState | null;
  error: boolean;
  loading: boolean;
  load: (userId: string, classId?: string, scope?: ContractScope) => Promise<void>;
};

export function contractScopeKey(userId: string, classId?: string, scope?: ContractScope) {
  return `${userId}:${scope ?? ''}:${classId ?? ''}`;
}

function contractPath(base: string, classId?: string, scope?: ContractScope) {
  const params: string[] = [];
  if (classId) params.push(`classId=${encodeURIComponent(classId)}`);
  if (scope) params.push(`scope=${encodeURIComponent(scope)}`);
  return params.length ? `${base}?${params.join('&')}` : base;
}

/**
 * The student's contract (GET /v1/contract, backend modules/contracts): `not_ready` until the consultant
 * moves the deal to stage 4.1 ГЭРЭЭ (or until a training student picks a class), then `ready` with the text to
 * sign, then `signed` with the signed copy. Shared by the contract screen and the signing screen.
 */
export const useContract = create<State>((set, get) => ({
  target: null,
  scopeKey: null,
  data: null,
  error: false,
  loading: false,

  load: async (userId, classId, scope) => {
    const resolvedScope: ContractScope = resolveContractScope(scope, classId, undefined);
    const scopeKey = contractScopeKey(userId, classId, resolvedScope);
    const same = get().scopeKey === scopeKey;
    if (same && get().loading) return;
    const target: ContractTarget = { userId, classId, scope: resolvedScope };
    set(same ? { loading: true } : { target, scopeKey, data: null, error: false, loading: true });
    try {
      const data = await api<ContractState>(contractPath('/v1/contract', classId, resolvedScope));
      if (get().scopeKey === scopeKey) set({ data, error: false, loading: false });
    } catch (e) {
      if (get().scopeKey !== scopeKey) return;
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
export function useContractOnFocus(user: User | null, classId?: string, scope?: ContractScope) {
  const load = useContract((s) => s.load);
  const userId = user?.account ? user.id : null;
  const resolvedScope: ContractScope = resolveContractScope(scope, classId, user?.group);
  const scopeKey = userId ? contractScopeKey(userId, classId, resolvedScope) : null;
  useFocusEffect(
    useCallback(() => {
      if (userId) load(userId, classId, resolvedScope);
    }, [userId, classId, resolvedScope, load]),
  );
  const refreshing = useContract((s) => Boolean(scopeKey && s.scopeKey === scopeKey && s.loading && s.data !== null));
  const refresh = useCallback(() => {
    if (userId) load(userId, classId, resolvedScope);
  }, [userId, classId, resolvedScope, load]);
  const data = useContract((s) => (scopeKey && s.scopeKey === scopeKey ? s.data : null));
  const error = useContract((s) => Boolean(scopeKey && s.scopeKey === scopeKey && s.error));
  return { data: userId ? data : NOT_READY, error: userId ? error : false, refresh: userId ? refresh : undefined, refreshing };
}

export type SignResult = { ok: true } | { ok: false; message: string };

/** POST /v1/contract/sign. On success the store holds the signed state. */
export async function signContract(input: ContractSignInput, classId?: string, scope?: ContractScope): Promise<SignResult> {
  const reportFailure = criticalFailure('contract_sign');
  try {
    const data = await api<ContractState>(contractPath('/v1/contract/sign', classId, scope), { method: 'POST', body: input });
    useContract.setState({ data });
    return { ok: true };
  } catch (e) {
    reportFailure(e);
    if (e instanceof ApiError) {
      const code = e.code;
      if (code === 'contract_changed') {
        const target = useContract.getState().target;
        if (target) void useContract.getState().load(target.userId, target.classId, target.scope);
        return { ok: false, message: 'Гэрээ шинэчлэгдсэн байна. Дахин уншаад гарын үсгээ зурна уу.' };
      }
      if (code === 'already_signed') return { ok: false, message: 'Та гэрээгээ аль хэдийн баталгаажуулсан байна.' };
      if (code === 'not_ready') return { ok: false, message: 'Гэрээ тань одоогоор бэлэн болоогүй байна.' };
      if (e.status === 400) return { ok: false, message: 'Нэрээ бүтэн бичиж, гарын үсгээ зурна уу.' };
    }
    return { ok: false, message: 'Илгээж чадсангүй. Интернэтээ шалгаад дахин оролдоно уу.' };
  }
}

/** "I've paid": tells the consultant to look for the transfer (POST /v1/contract/payment-reported). */
export async function reportPayment(classId?: string, scope?: ContractScope): Promise<boolean> {
  try {
    const data = await api<ContractState>(contractPath('/v1/contract/payment-reported', classId, scope), { method: 'POST' });
    useContract.setState({ data });
    return true;
  } catch (e) {
    console.warn('[contract] payment report failed', e instanceof Error ? e.message : e);
    return false;
  }
}

/** "2026.12.10" */
export function formatDate(iso: string) {
  const d = new Date(iso);
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}.${p(d.getMonth() + 1)}.${p(d.getDate())}`;
}
