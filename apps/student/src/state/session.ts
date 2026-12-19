import { create } from 'zustand';

import { demoAccounts, demoGuardian } from '@/data/mock/users';
import type { ApplyFrom, Choice, Degree, Group, PhoneCountry, User } from '@/data/types';
import { clearUniversityRetryWait } from '@/data/universityData';
import { useSchoolChoices } from '@/features/schoolChoices/store';
import {
  acceptGuardianInviteAndLoad,
  deleteAccount,
  loadCurrentAccount,
  registerStudent,
  signIn,
  signOutStudent,
  type Guardian,
} from '@/features/account';
import { stopPush } from '@/features/notifications/notifications';
import { hasSession, onSignedOut } from '@/lib/auth';
import { criticalFailure } from '@/features/diagnostics/criticalFailure';

import { useSaved } from './saved';
import { useStep3 } from './step3';
import { useUniversityUi } from './universities';

/** Details collected on sign-up (M02) before the group is chosen (M07). */
export type SignUpDraft = {
  firstName: string;
  lastName: string;
  email: string;
  /** Kept in memory only until the account is created on choose-group. */
  password: string;
  country: PhoneCountry;
  /** Digits only. Optional for now (no SMS verification yet). */
  phone: string;
};

type SessionState = {
  /** The signed-in student. Null for a guardian. */
  user: User | null;
  /** The signed-in parent or guardian (read-only view under /guardian). Null for a student. */
  guardian: Guardian | null;
  draft: SignUpDraft | null;
  /** False until the stored session has been checked on launch. */
  ready: boolean;

  /** Restores the saved session on launch and follows sign-outs. Call once. */
  init: () => Promise<void>;
  /** Email + password (Eduline API). Resolves to an error message, or null on success. */
  signIn: (email: string, password: string) => Promise<string | null>;
  /** Signs in to one of the demo accounts (`eduline seed-demo`). Resolves to an error message, or null. */
  signInDemo: (userId: string) => Promise<string | null>;
  /** Signs in to the demo guardian (`eduline seed-demo`). Resolves to an error message, or null. */
  signInDemoGuardian: () => Promise<string | null>;
  /** Reloads the guardian's children (pull to refresh). */
  reloadGuardian: () => Promise<void>;
  /** Accepts an invite code on an authenticated non-student account and enters guardian mode. */
  completeGuardianJoin: (
    code: string,
    alreadyAccepted?: boolean,
  ) => Promise<{ error: string; resetAuth?: boolean; accepted?: boolean } | null>;
  startSignUp: (draft: SignUpDraft) => void;
  /** Creates the account after M07; the API links it to Bitrix24. Resolves to an error message, or null. */
  completeSignUp: (choice: { group: Group; applyFrom: ApplyFrom; degree: Degree }) => Promise<string | null>;
  /** Step 2: pick a course (M13), language school (M14/M15) or program (M20) → journey moves to step 3. */
  choose: (choice: Choice) => void;
  /** Step 3 sent to the advisor (M28 / M25 CTA) → journey moves to step 4. */
  completeStep3: () => void;
  /** Bitrix24 says the deal is at the contract stage or past it (ApplicationStatus.deal.contractOpen): step 5. */
  reachContract: () => void;
  signOut: () => void;
  /** Deletes the account on the API, then clears this phone. Rejects if the API refuses. */
  deleteAccount: () => Promise<void>;
};

/** "MM.DD" for today — the date format used on journey cards. */
function today() {
  const d = new Date();
  return `${String(d.getMonth() + 1).padStart(2, '0')}.${String(d.getDate()).padStart(2, '0')}`;
}

/** Anything tied to the previous user (filters, saved schools) is cleared when the user changes. */
function resetUserScopedState() {
  useUniversityUi.getState().reset();
  useSaved.getState().reset();
  useStep3.getState().reset();
  clearUniversityRetryWait();
  useSchoolChoices.getState().reset();
}

let initStarted = false;

/**
 * Session. Every account, demo profiles included, is an Eduline API account (backend/ modules/authn);
 * the tokens persist (secure storage on native, src/lib/auth.ts), so the student stays signed in after a restart.
 * Journey progress (choose / completeStep3) is still local until it is read from Bitrix24.
 */
export const useSession = create<SessionState>((set, get) => ({
  user: null,
  guardian: null,
  draft: null,
  ready: false,

  init: async () => {
    if (initStarted) return;
    initStarted = true;
    onSignedOut(() => {
      // The refresh token expired or was revoked (password reset, sign-out elsewhere, account deleted).
      stopPush();
      if (get().user || get().guardian) {
        resetUserScopedState();
        set({ user: null, guardian: null });
      }
    });
    try {
      const account = await loadCurrentAccount();
      if (account) set({ user: account.user ?? null, guardian: account.guardian ?? null });
    } catch (e) {
      console.warn('[session] restore failed', e);
    } finally {
      set({ ready: true });
    }
  },

  signIn: async (email, password) => {
    const result = await signIn(email, password);
    if (result.error !== undefined) return result.error;
    resetUserScopedState();
    set({ user: result.account.user ?? null, guardian: result.account.guardian ?? null, draft: null });
    return null;
  },

  signInDemo: async (userId) => {
    const account = demoAccounts.find((a) => a.user.id === userId);
    if (!account) return 'Демо профайл олдсонгүй.';
    return get().signIn(account.email, account.password);
  },

  signInDemoGuardian: () => get().signIn(demoGuardian.email, demoGuardian.password),

  reloadGuardian: async () => {
    if (!get().guardian) return;
    const reportFailure = criticalFailure('guardian_reload');
    try {
      const account = await loadCurrentAccount();
      if (account?.guardian && get().guardian) set({ guardian: account.guardian });
    } catch (e) {
      reportFailure(e);
      console.warn('[session] guardian reload failed');
    }
  },

  completeGuardianJoin: async (code, alreadyAccepted = false) => {
    const result = await acceptGuardianInviteAndLoad(code, alreadyAccepted);
    if (result.error !== undefined) {
      return { error: result.error, resetAuth: result.resetAuth, accepted: result.accepted };
    }
    // Guard against swipe-back unmount calling signOut() while the request was in flight.
    if (!(await hasSession())) {
      return { error: 'Хүсэлт цуцлагдлаа. Дахин оролдоно уу.' };
    }
    resetUserScopedState();
    set({ user: null, guardian: result.guardian, draft: null });
    return null;
  },

  startSignUp: (draft) => set({ draft }),

  completeSignUp: async ({ group, applyFrom, degree }) => {
    const draft = get().draft;
    if (!draft) return 'Бүртгэлийн мэдээлэл олдсонгүй. Дахин эхэлнэ үү.';
    const result = await registerStudent({ ...draft, group, applyFrom, degree });
    if (result.error !== undefined) return result.error;
    resetUserScopedState();
    set({ draft: null, user: result.user });
    return null;
  },

  choose: (choice) => {
    const user = get().user;
    if (!user) return;
    set({
      user: {
        ...user,
        choice,
        journeyStep: Math.max(user.journeyStep, 3),
        stepDates: { ...user.stepDates, 2: user.stepDates[2] ?? today() },
      },
    });
    // Step 3 starts now: start the form, so it is saved (and the document box opens) before the student opens it.
    // A new choice changes some of its answers (eg. the intake), until the form has been sent.
    const next = get().user;
    if (next) useStep3.getState().start(next, user.journeyStep <= 3);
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

  reachContract: () => {
    const user = get().user;
    if (!user || user.journeyStep >= 5) return;
    const stepDates = { ...user.stepDates };
    for (let n = 1; n < 5; n++) stepDates[n] ??= today();
    set({ user: { ...user, journeyStep: 5, stepDates } });
  },

  signOut: () => {
    resetUserScopedState();
    set({ user: null, guardian: null, draft: null });
    signOutStudent().catch((e) => console.warn('[session] sign out failed', e));
  },
  deleteAccount: async () => {
    await deleteAccount();
    resetUserScopedState();
    set({ user: null, guardian: null, draft: null });
  },
}));
