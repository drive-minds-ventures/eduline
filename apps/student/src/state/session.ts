import { Alert, Platform } from 'react-native';
import { create } from 'zustand';

import { demoAccounts, demoGuardian } from '@/data/mock/users';
import type { ApplyFrom, Choice, Degree, Group, PhoneCountry, User } from '@/data/types';
import {
  onLanguageSchoolRefused,
  readLanguageSchoolChoice,
  saveLanguageSchoolChoice,
  setLanguageSchoolOwner,
} from '@/data/languageSchools';
import { clearUniversityRetryWait } from '@/data/universityData';
import { useSchoolChoices } from '@/features/schoolChoices/store';
import {
  acceptGuardianInviteAndLoad,
  deleteAccount,
  loadCurrentAccount,
  registerStudent,
  saveActiveGroup,
  signIn,
  signOutStudent,
  type Account,
  type Guardian,
  type UnfinishedSignUp,
} from '@/features/account';
import { registerChatProgram, registerProgramSwitcher, stopPush, useNotifications } from '@/features/notifications/notifications';
import { mergeRefreshedUser } from '@/features/programs';
import { hasSession, onSignedOut } from '@/lib/auth';
import { criticalFailure } from '@/features/diagnostics/criticalFailure';

import { useSaved } from './saved';
import { useStep3 } from './step3';
import { useUniversityUi } from './universities';

/** Details collected on sign-up (M02) before the group is chosen (M07). */
export type SignUpDraft = {
  createdAccountId?: string;
  signupToken: string;
  firstName: string;
  lastName: string;
  email: string;
  /** YYYY-MM-DD. Under 18, a parent or guardian co-signs the contract (MU-1). */
  birthDate: string;
  /** Kept in memory only until the account is created on choose-group. */
  password: string;
  country: PhoneCountry;
  /** Digits only. Optional for now (no SMS verification yet). */
  phone: string;
  /** Set on the consent screen (M06); sign-up can't finish without it. */
  consents?: { accepted: boolean; marketing: boolean };
};

type SessionState = {
  /** The signed-in student. Null for a guardian. */
  user: User | null;
  /** The signed-in parent or guardian (read-only view under /guardian). Null for a student. */
  guardian: Guardian | null;
  draft: SignUpDraft | null;
  /** Signed in to an account whose sign-up was never finished: the sign-up screens go on from the name. */
  unfinished: UnfinishedSignUp | null;
  /** False until the stored session has been checked on launch. */
  ready: boolean;
  /** Signed in, but the account couldn't be loaded (no connection, or the server is restarting). */
  offline: boolean;

  /** Restores the saved session on launch and follows sign-outs. Call once. */
  init: () => Promise<void>;
  /** Loads the stored session's account; sets `offline` when the server can't be reached. */
  restore: () => Promise<void>;
  /** Email + password (Eduline API). Resolves to an error message, or null on success. */
  signIn: (email: string, password: string, resetCode?: string) => Promise<string | null>;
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
  /** Switches the active UI program view (persisted locally) for dual-enrolled students. */
  switchProgram: (group: Group) => void;
  /** Re-fetches /v1/me (throttled) so staff-added or removed programs appear without restarting. */
  refreshProfile: () => Promise<void>;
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

/** Anything tied to the previous user (filters, saved schools) is cleared when the user changes (nextStudent: who is signed in now). */
function resetUserScopedState(nextStudent?: string) {
  setLanguageSchoolOwner(nextStudent);
  useUniversityUi.getState().reset();
  useSaved.getState().reset();
  useStep3.getState().reset();
  clearUniversityRetryWait();
  useSchoolChoices.getState().reset();
  lastProfileRefresh = 0;
  profileRefreshInFlight = false;
}

/** Step 3's start didn't reach the server when the student picked a school: start it now. */
function startFormIfMissing(account: Account) {
  if (account?.user && account.startForm) void useStep3.getState().save(account.user);
}

function showNotice(title: string, body: string) {
  if (Platform.OS === 'web') window.alert(`${title}\n${body}`);
  else Alert.alert(title, body);
}

let initStarted = false;
let restoring = false;
let lastProfileRefresh = 0;
let profileRefreshInFlight = false;

/**
 * Session. Every account, demo profiles included, is an Eduline API account (backend/ modules/authn);
 * the tokens persist (secure storage on native, src/lib/auth.ts), so the student stays signed in after a restart.
 * Journey progress (choose / completeStep3) is still local until it is read from Bitrix24.
 */
export const useSession = create<SessionState>((set, get) => ({
  user: null,
  guardian: null,
  draft: null,
  unfinished: null,
  ready: false,
  offline: false,

  init: async () => {
    if (initStarted) return;
    initStarted = true;
    registerProgramSwitcher((g) => get().switchProgram(g as Group));
    registerChatProgram(() => {
      const u = get().user;
      return u && (u.programs?.length ?? 0) > 1 ? u.group : undefined;
    });
    onLanguageSchoolRefused((accountId, schoolId) => {
      showNotice('Өөр хэлний төв сонгоно уу', 'Таны сонгосон хэлний төвийг одоогоор сонгох боломжгүй байна.');
      const picked = () => {
        const u = get().user;
        return u?.id === accountId && u.choice?.kind === 'school' && u.choice.schoolId === schoolId ? u : null;
      };
      if (!picked()) return;
      // Back to what the server has, if anything
      void readLanguageSchoolChoice(accountId).then((choice) => {
        const u = picked();
        if (u) set({ user: { ...u, choice } });
      });
    });
    onSignedOut(() => {
      // The refresh token expired or was revoked (password reset, sign-out elsewhere, account deleted).
      stopPush();
      set({ offline: false });
      if (get().user || get().guardian) {
        resetUserScopedState();
        set({ user: null, guardian: null });
      }
    });
    await get().restore();
  },

  restore: async () => {
    if (restoring) return;
    restoring = true;
    try {
      const account = await loadCurrentAccount();
      setLanguageSchoolOwner(account?.user?.id);
      if (account?.user) await useSaved.getState().load(account.user.id);
      if (account) set({ user: account.user ?? null, guardian: account.guardian ?? null });
      set({ offline: false });
      startFormIfMissing(account);
    } catch (e) {
      console.warn('[session] restore failed', e);
      // Still signed in on this phone: say so and try again, instead of showing the welcome screen.
      set({ offline: await hasSession().catch(() => false) });
    } finally {
      restoring = false;
      set({ ready: true });
    }
  },

  signIn: async (email, password, resetCode) => {
    const result = await signIn(email, password, resetCode);
    if (result.error !== undefined) return result.error;
    if (result.unfinished) {
      resetUserScopedState();
      set({ user: null, guardian: null, draft: null, unfinished: result.unfinished });
      return null;
    }
    resetUserScopedState(result.account.user?.id);
    if (result.account.user) await useSaved.getState().load(result.account.user.id);
    set({ user: result.account.user ?? null, guardian: result.account.guardian ?? null, draft: null, unfinished: null });
    startFormIfMissing(result.account);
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
    if (!draft?.consents?.accepted) return 'Бүртгэлийн мэдээлэл олдсонгүй. Дахин эхэлнэ үү.';
    const result = await registerStudent({ ...draft, consents: draft.consents, group, applyFrom, degree }, createdAccountId => {
      if (get().draft === draft) set({ draft: { ...draft, createdAccountId, signupToken: '', password: '' } });
    });
    if (result.error !== undefined) return result.error;
    resetUserScopedState(result.user.id);
    await useSaved.getState().load(result.user.id);
    set({ draft: null, unfinished: null, user: result.user });
    return null;
  },

  switchProgram: (group) => {
    const user = get().user;
    if (!user || user.group === group) return;
    const programs = user.programs ?? [user.group];
    if (!programs.includes(group)) return;
    void saveActiveGroup(user.id, group);
    useStep3.getState().reset();
    set({ user: { ...user, group } });
    void useNotifications.getState().refreshChat(user.id); // the chat badge is the shown program's chat
  },

  refreshProfile: async () => {
    const cur = get().user;
    if (!cur?.account || profileRefreshInFlight) return;
    if (Date.now() - lastProfileRefresh < 15_000) return;
    profileRefreshInFlight = true;
    try {
      const account = await loadCurrentAccount();
      const fresh = account?.user;
      const latest = get().user;
      if (!fresh || !latest || latest.id !== cur.id) return;
      lastProfileRefresh = Date.now();
      const merged = mergeRefreshedUser(latest, fresh);
      if (merged.group !== latest.group) {
        useStep3.getState().reset();
        void saveActiveGroup(latest.id, merged.group);
      }
      set({ user: merged });
      startFormIfMissing(account);
    } catch {
      // keep existing session state on transient network errors
    } finally {
      profileRefreshInFlight = false;
    }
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
    // A language centre is saved on the server too, so the consultant sees it on the student's card (MU-4).
    if (choice.kind === 'school') void saveLanguageSchoolChoice(user.id, choice.schoolId, choice.intake);
    // Step 3 starts now: start the form, so it is saved (and the document box opens) before the student opens it.
    // A new choice changes some of its answers (eg. the intake), until the form has been sent.
    const next = get().user;
    if (next) void useStep3.getState().save(next);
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
    set({ user: null, guardian: null, draft: null, unfinished: null, offline: false });
    signOutStudent().catch((e) => console.warn('[session] sign out failed', e));
  },
  deleteAccount: async () => {
    await deleteAccount();
    useSaved.getState().forget();
    resetUserScopedState();
    set({ user: null, guardian: null, draft: null });
  },
}));
