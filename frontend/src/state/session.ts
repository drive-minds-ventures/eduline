import { create } from 'zustand';

import { demoAccounts, normalizePhone } from '@/data/mock/users';
import type { ApplyFrom, Degree, Group, PhoneCountry, User } from '@/data/types';

/** Details collected on sign-up (M02) before the group is chosen (M07). */
export type SignUpDraft = {
  country: PhoneCountry;
  phone: string;
  email?: string;
};

type SessionState = {
  user: User | null;
  draft: SignUpDraft | null;

  /** Returns an error message, or null on success. */
  signIn: (phone: string, password: string) => string | null;
  signInDemo: (userId: string) => void;
  startSignUp: (draft: SignUpDraft) => void;
  /** Finishes registration after M07. M08 (profile) is skipped for now. */
  completeSignUp: (choice: { group: Group; applyFrom: ApplyFrom; degree: Degree }) => void;
  signOut: () => void;
};

/**
 * In-memory session (mock auth). Restarting the app signs out — fine for the demo.
 * Persist with expo-secure-store once a real API exists.
 */
export const useSession = create<SessionState>((set, get) => ({
  user: null,
  draft: null,

  signIn: (phone, password) => {
    const account = demoAccounts.find((a) => normalizePhone(a.user.phone) === normalizePhone(phone));
    if (!account) return 'Энэ дугаараар бүртгэл олдсонгүй.';
    if (account.password !== password) return 'Нууц үг буруу байна.';
    set({ user: { ...account.user } });
    return null;
  },

  signInDemo: (userId) => {
    const account = demoAccounts.find((a) => a.user.id === userId);
    if (account) set({ user: { ...account.user } });
  },

  startSignUp: (draft) => set({ draft }),

  completeSignUp: ({ group, applyFrom, degree }) => {
    const draft = get().draft;
    const prefix = draft?.country === 'kr' ? '+82' : '+976';
    set({
      draft: null,
      user: {
        id: `new-${Date.now()}`,
        firstName: '',
        phone: draft ? `${prefix} ${draft.phone}` : '',
        group,
        applyFrom,
        degree,
        topik: 'Мэдэхгүй',
        journeyStep: 2, // step 1 (registration) is done once the group is chosen
        unreadMessages: 0,
        unreadNotifications: false,
      },
    });
  },

  signOut: () => set({ user: null, draft: null }),
}));
