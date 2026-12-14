import type { GuardianChild, GuardianContractState } from '@eduline/api';
import { create } from 'zustand';

import { api } from '@/lib/api';

/** A child whose contract waits for the parent's co-signature. */
export type PendingSignature = { studentId: string; name: string };

type State = {
  pending: PendingSignature[];
  /** Checks each child's contract (GET …/contract). Errors leave the last answer. */
  load: (children: GuardianChild[]) => Promise<void>;
};

const nameOf = (c: GuardianChild) => c.firstName.replace(/^test\s+/i, '') || 'Хүүхэд';

/**
 * What the parent has to do: for now, contracts the child signed that need the parent's signature too.
 * Drives the Home banner and the badge on the Явц tab. Loaded by the parent's tab layout and after signing.
 */
export const useGuardianTodo = create<State>((set) => ({
  pending: [],
  load: async (children) => {
    try {
      const states = await Promise.all(
        children.map((c) =>
          api<GuardianContractState>(`/v1/guardian/children/${encodeURIComponent(c.studentId)}/contract`).catch(() => null),
        ),
      );
      set({
        pending: children
          .filter((_, i) => states[i]?.status === 'ready' && states[i]?.guardianRequired)
          .map((c) => ({ studentId: c.studentId, name: nameOf(c) })),
      });
    } catch (e) {
      console.warn('[guardian] todo failed', e);
    }
  },
}));
