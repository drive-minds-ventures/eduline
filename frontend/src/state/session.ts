import { create } from 'zustand';

import { demoAccounts, normalizePhone } from '@/data/mock/users';
import type { ApplyFrom, Choice, Degree, Group, PhoneCountry, User } from '@/data/types';

import { useSaved } from './saved';
import { useStep3 } from './step3';
import { useUniversityUi } from './universities';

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
  /** Step 2: pick a course (M13), language school (M14/M15) or program (M20) → journey moves to step 3. */
  choose: (choice: Choice) => void;
  /** Step 3 sent to the advisor (M28 / M25 CTA) → journey moves to step 4. */
  completeStep3: () => void;
  signOut: () => void;
};

/** "MM.DD" for today — the date format used on journey cards. */
function today() {
  const d = new Date();
  return `${String(d.getMonth() + 1).padStart(2, '0')}.${String(d.getDate()).padStart(2, '0')}`;
}

/** Copy a demo user so in-session changes never mutate the fixtures. */
function cloneUser(u: User): User {
  return { ...u, stepDates: { ...u.stepDates }, choice: u.choice ? { ...u.choice } : undefined };
}

/** Anything tied to the previous user (filters, saved schools) is cleared when the user changes. */
function resetUserScopedState() {
  useUniversityUi.getState().reset();
  useSaved.getState().reset();
  useStep3.getState().reset();
}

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
    resetUserScopedState();
    set({ user: cloneUser(account.user) });
    return null;
  },

  signInDemo: (userId) => {
    const account = demoAccounts.find((a) => a.user.id === userId);
    if (!account) return;
    resetUserScopedState();
    set({ user: cloneUser(account.user) });
  },

  startSignUp: (draft) => set({ draft }),

  completeSignUp: ({ group, applyFrom, degree }) => {
    const draft = get().draft;
    const prefix = draft?.country === 'kr' ? '+82' : '+976';
    resetUserScopedState();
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
        stepDates: { 1: today() },
        unreadMessages: 0,
        unreadNotifications: false,
      },
    });
  },

  choose: (choice) => {
    const user = get().user;
    if (!user) return;
    // A new choice changes what step 3 asks (eg. the intake), so start the form over.
    if (user.journeyStep <= 3) useStep3.getState().reset();
    set({
      user: {
        ...user,
        choice,
        journeyStep: Math.max(user.journeyStep, 3),
        stepDates: { ...user.stepDates, 2: user.stepDates[2] ?? today() },
      },
    });
  },

  completeStep3: () => {
    const user = get().user;
    if (!user) return;
    set({
      user: {
        ...user,
        journeyStep: Math.max(user.journeyStep, 4),
        stepDates: { ...user.stepDates, 3: user.stepDates[3] ?? today() },
      },
    });
  },

  signOut: () => {
    resetUserScopedState();
    set({ user: null, draft: null });
  },
}));
