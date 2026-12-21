import type { GuardianChild, GuardianContractState } from '@eduline/api';
import { create } from 'zustand';

import type { ContractScope } from '@/features/contract/contract';
import { api } from '@/lib/api';

/** A child whose contract waits for the parent's co-signature. */
export type PendingSignature = { studentId: string; name: string; classId?: string; scope?: ContractScope };

type State = {
  pending: PendingSignature[];
  /** Checks each child's contract(s) (GET …/contract). Errors leave the last answer. */
  load: (children: GuardianChild[]) => Promise<void>;
};

const nameOf = (c: GuardianChild) => c.firstName.replace(/^test\s+/i, '') || 'Хүүхэд';

/**
 * What the parent has to do: for now, contracts the child signed that need the parent's signature too.
 * Dual-enrolled children check both deal and training scopes so neither pending co-signature is hidden.
 */
export const useGuardianTodo = create<State>((set) => ({
  pending: [],
  load: async (children) => {
    try {
      const checks: { c: GuardianChild; scope?: ContractScope }[] = children.flatMap((c): { c: GuardianChild; scope?: ContractScope }[] => {
        const progs = c.programs ?? [c.group];
        if (progs.length > 1) {
          return [
            { c, scope: 'deal' },
            { c, scope: 'training' },
          ];
        }
        return [{ c }];
      });
      const states = await Promise.all(
        checks.map(({ c, scope }) => {
          const qs = scope ? `?scope=${scope}` : '';
          return api<GuardianContractState>(`/v1/guardian/children/${encodeURIComponent(c.studentId)}/contract${qs}`).catch(() => null);
        }),
      );
      set({
        pending: checks
          .map((chk, i) => ({ ...chk, state: states[i] }))
          .filter((x) => x.state?.status === 'ready' && x.state?.guardianRequired)
          .map((x) => ({
            studentId: x.c.studentId,
            name: nameOf(x.c),
            classId: x.state?.classId ?? undefined,
            scope: x.scope,
          })),
      });
    } catch (e) {
      console.warn('[guardian] todo failed', e);
    }
  },
}));
