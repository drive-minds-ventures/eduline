import AsyncStorage from '@react-native-async-storage/async-storage';
import { Platform } from 'react-native';

import type { GuardianChild, Profile, SchoolChoices, Tokens } from '@eduline/api';

import type { ApplyFrom, Degree, Group, PhoneCountry, User } from '@/data/types';
import { demoChoice } from '@/data/mock/users';
import { readLanguageSchoolChoice } from '@/data/languageSchools';
import { releasePush } from '@/features/notifications/notifications';
import { acceptGuardianInvite, guardianErrorText } from '@/features/guardian/api';
import { rememberSignup } from '@/features/welcomePreference';
import { recordConsents } from '@/features/legal';
import { api, ApiError } from '@/lib/api';
import { hasSession, setTokens, signOut } from '@/lib/auth';

/** What the student enters on sign-up (M02) and choose-group (M07). */
export type Registration = {
  createdAccountId?: string;
  signupToken: string;
  firstName: string;
  lastName: string;
  email: string;
  /** YYYY-MM-DD. */
  birthDate: string;
  password: string;
  country: PhoneCountry;
  /** Digits only, without the country code. May be empty. */
  phone: string;
  group: Group;
  applyFrom: ApplyFrom;
  degree: Degree;
  /** The answers on the consent screen (M06), recorded once the profile exists. */
  consents: { accepted: boolean; marketing: boolean };
};

export function toE164(country: PhoneCountry, digits: string) {
  if (!digits) return '';
  return `${country === 'kr' ? '+82' : '+976'}${digits.replace(/^0/, '')}`;
}

/** "MM.DD" from an ISO date. */
export function monthDay(iso: string) {
  const d = new Date(iso);
  return `${String(d.getMonth() + 1).padStart(2, '0')}.${String(d.getDate()).padStart(2, '0')}`;
}

/** Steps before `step` marked done, all dated with the sign-up day (test accounts skip ahead). */
export function doneDates(step: number, first: string) {
  const out: Record<number, string> = {};
  for (let n = 1; n < step; n++) out[n] = first;
  return out;
}

const VALID_GROUPS: Group[] = ['academy', 'language', 'higher'];
const isValidGroup = (g: unknown): g is Group => typeof g === 'string' && VALID_GROUPS.includes(g as Group);
const activeGroupKey = (accountId: string) => `eduline.activeGroup.${accountId}`;

export async function saveActiveGroup(accountId: string, group: Group): Promise<void> {
  if (Platform.OS === 'web' && typeof window === 'undefined') return;
  await AsyncStorage.setItem(activeGroupKey(accountId), group).catch(() => undefined);
}

async function readActiveGroup(accountId: string): Promise<Group | null> {
  if (Platform.OS === 'web' && typeof window === 'undefined') return null;
  const raw = await AsyncStorage.getItem(activeGroupKey(accountId)).catch(() => null);
  return isValidGroup(raw) ? raw : null;
}

function programsOf(p: Profile & { group: Group }): Group[] {
  const list = (p.programs ?? []).filter(isValidGroup);
  return list.length > 0 ? list : [p.group];
}

export function toUser(p: Profile & { group: Group }, activeGroup?: Group | null): User {
  // Test accounts from seed-demo start at a given step (Profile.demoJourneyStep). Everyone else: step 2, or 3 once
  // they've opened the step 3 form, or 4 once they've sent it (saved on the server, modules/forms).
  const step = p.demoJourneyStep ?? (p.formSubmittedAt ? 4 : p.formStartedAt ? 3 : 2);
  const programs = programsOf(p);
  const group = activeGroup && programs.includes(activeGroup) ? activeGroup : p.group;
  return {
    id: p.id,
    diagnosticsEligible: !!p.birthDate && !p.isMinor,
    firstName: p.firstName,
    lastName: p.lastName || undefined,
    email: p.email ?? undefined,
    phone: p.phone ?? '',
    group,
    programs,
    applyFrom: p.applyFrom,
    degree: p.degree,
    topik: 'Мэдэхгүй',
    // Step 1 (registration) is done once the group is chosen. Later steps come from Bitrix24 (Module 5).
    journeyStep: step,
    stepDates: doneDates(step, monthDay(p.createdAt)),
    // Test accounts start with a made-up pick. A language student's own pick is read from the server afterwards
    // (loadCurrentAccount); another school must not stand in for it.
    choice: (p.demoJourneyStep ?? 0) >= 3 ? demoChoice(p.group) : undefined,
    unreadMessages: 0,
    unreadNotifications: false,
    account: {
      bitrixContactId: p.bitrixContactId,
      bitrixDealId: p.bitrixDealId,
      bitrixStatus: p.bitrixStatus || 'pending',
    },
  };
}

/** A parent or guardian (Module 2): read-only, sees their linked children and what the children see. */
export type Guardian = {
  id: string;
  email: string;
  children: GuardianChild[];
};

/** Who is signed in: a student, a guardian, or nobody (no session, or a sign-up that isn't finished). */
export type Account =
  /** startForm: the student picked a school in step 2, but step 3 was never started on the server. */
  | { user: User; startForm?: boolean; guardian?: undefined }
  | { guardian: Guardian; user?: undefined }
  | null;

async function loadGuardian(me: Profile): Promise<Guardian> {
  const { items } = await api<{ items: GuardianChild[] }>('/v1/guardian/children');
  return { id: me.id, email: me.email ?? '', children: items };
}

/** An account whose sign-up stopped before the profile was saved (the connection dropped, the app was closed). */
export type UnfinishedSignUp = { accountId: string; email: string };

/** Loads the signed-in account. A student without a group yet counts as not signed in (clears orphaned tokens). */
export async function loadCurrentAccount(): Promise<Account> {
  const account = await loadAccount(false);
  return account && 'unfinished' in account ? null : account;
}

async function loadAccount(keepUnfinished: boolean): Promise<Account | { unfinished: UnfinishedSignUp }> {
  if (!(await hasSession())) return null;
  const me = await api<Profile>('/v1/me');
  if (me.kind === 'guardian') return { guardian: await loadGuardian(me) };
  if (me.hasProfile && me.group) {
    const saved = await readActiveGroup(me.id);
    const user = toUser({ ...me, group: me.group }, saved);
    // A language student's pick of centre is kept on the server (MU-4): read it back, so it survives a restart
    if (user.group === 'language') {
      const choice = await readLanguageSchoolChoice(me.id);
      if (choice) user.choice = choice;
      // A pick means step 2 is done, even if the phone lost its connection before step 3 was saved as started
      if (choice && me.demoJourneyStep == null) {
        user.stepDates = { ...user.stepDates, 2: user.stepDates[2] ?? monthDay(new Date().toISOString()) };
        user.journeyStep = Math.max(user.journeyStep, 3);
        return { user, startForm: !me.formStartedAt };
      }
    }
    // The same for universities: a saved choice means step 2 is done (older builds moved on only for a programme)
    if (user.group === 'higher' && user.journeyStep === 2 && me.demoJourneyStep == null && (await hasSchoolChoice())) {
      user.stepDates = { ...user.stepDates, 2: user.stepDates[2] ?? monthDay(new Date().toISOString()) };
      user.journeyStep = 3;
      return { user, startForm: true };
    }
    return { user };
  }
  if (keepUnfinished && me.kind === 'student' && me.email) return { unfinished: { accountId: me.id, email: me.email } };
  await signOut().catch(() => undefined);
  return null;
}

/** Has the student chosen a university? A failed request counts as no: the next refresh asks again. */
async function hasSchoolChoice(): Promise<boolean> {
  try {
    return (await api<SchoolChoices>('/v1/school-choices')).choices.length > 0;
  } catch {
    return false;
  }
}

/** Loads the signed-in student. Null = no session, a guardian, or an account without a finished sign-up. */
export async function loadCurrentStudent(): Promise<User | null> {
  return (await loadCurrentAccount())?.user ?? null;
}

function authMessage(e: unknown) {
  if (!(e instanceof ApiError)) return 'Сервертэй холбогдож чадсангүй. Интернэтээ шалгаад дахин оролдоно уу.';
  switch (e.code) {
    case 'invalid_invite':
      return 'Урилгын код буруу, ашиглагдсан эсвэл хугацаа нь дууссан байна. Сурагчаас шинэ код авна уу.';
    case 'verification_expired':
      return 'Имэйл баталгаажуулах хугацаа дууссан байна. Бүртгэлээ дахин эхлүүлнэ үү.';
    case 'invalid_code':
      return 'Код буруу эсвэл хугацаа нь дууссан байна. Кодоо шалгах эсвэл дахин авна уу.';
    case 'email_unavailable':
      return 'Код илгээж чадсангүй. Нэг минутын дараа дахин оролдоно уу.';
    case 'invalid_credentials':
      return 'Имэйл эсвэл нууц үг буруу байна.';
    case 'email_not_registered':
      return 'Бүртгэлгүй имэйл';
    case 'email_exists':
      return 'Энэ имэйлээр бүртгэл үүссэн байна. Нэвтэрнэ үү.';
    case 'invalid_email':
      return 'Имэйл хаяг буруу байна.';
    case 'weak_password':
      return 'Нууц үг хэт сул байна.';
    case 'rate_limited':
      return 'Хэт олон оролдлого хийлээ. Түр хүлээгээд дахин оролдоно уу.';
    default:
      return e.message;
  }
}

export async function checkGuardianInvite(guardianInvite: string): Promise<string | undefined> {
  try {
    await api('/v1/auth/signup/invite', { method: 'POST', auth: false, body: { guardianInvite } });
  } catch (e) {
    return authMessage(e);
  }
}

export async function requestSignupCode(email: string, guardianInvite?: string): Promise<string | undefined> {
  try {
    await api('/v1/auth/signup/code', { method: 'POST', auth: false, body: { email, guardianInvite } });
  } catch (e) {
    if (e instanceof ApiError && e.code === 'rate_limited' && !guardianInvite) {
      return 'Шинэ код илгээгүй. Сүүлийн кодоо оруулна уу. Нэг минутанд нэг, нэг цагт тав хүртэлх код авах боломжтой.';
    }
    return authMessage(e);
  }
}

export async function confirmSignupEmail(email: string, code: string) {
  try {
    return await api<{ signupToken: string }>('/v1/auth/signup/confirm', { method: 'POST', auth: false, body: { email, code } });
  } catch (e) {
    return { error: authMessage(e) };
  }
}

export type Result = { user: User; error?: undefined } | { user?: undefined; error: string };
export type SignInResult =
  | { account: NonNullable<Account>; unfinished?: undefined; error?: undefined }
  /** Signed in, but the profile is still missing: the student finishes sign-up from the name on. */
  | { unfinished: UnfinishedSignUp; account?: undefined; error?: undefined }
  | { account?: undefined; unfinished?: undefined; error: string };

/**
 * Creates the account, then the student profile. The API links the profile to a Bitrix24 contact + deal
 * in the background (and retries), so sign-up never waits on Bitrix24.
 */
export async function registerStudent(reg: Registration, onCreated: (id: string) => void): Promise<Result> {
  try {
    if (reg.createdAccountId) {
      // The one-time proof was consumed. Only resume in the session it created.
      const me = await api<Profile>('/v1/me');
      if (me.id !== reg.createdAccountId || me.email?.toLowerCase() !== reg.email.trim().toLowerCase()) {
        return { error: 'Бүртгэл үүссэн байна. Имэйлээрээ дахин нэвтэрнэ үү.' };
      }
    } else {
      const tokens = await api<Tokens>('/v1/auth/signup/complete', {
        method: 'POST',
        auth: false,
        body: { email: reg.email.trim(), password: reg.password, signupToken: reg.signupToken },
      });
      await setTokens(tokens);
      onCreated(tokens.accountId);
    }
    const phone = toE164(reg.country, reg.phone);
    await api('/v1/me/profile', {
      method: 'PUT',
      body: {
        firstName: reg.firstName,
        lastName: reg.lastName,
        birthDate: reg.birthDate,
        ...(phone ? { phone } : {}),
        group: reg.group,
        applyFrom: reg.applyFrom,
        degree: reg.degree,
      },
    });
    await recordConsents(reg.consents);
    const user = await loadCurrentStudent();
    if (user) await rememberSignup().catch(() => undefined);
    return user ? { user } : { error: 'Профайл ачаалж чадсангүй. Дахин нэвтэрнэ үү.' };
  } catch (e) {
    return { error: authMessage(e) };
  }
}

export async function requestPasswordReset(email: string): Promise<string | undefined> {
  try {
    await api('/v1/auth/password/forgot', { method: 'POST', auth: false, body: { email: email.trim(), reportStatus: true } });
  } catch (e) {
    return authMessage(e);
  }
}

/** Login and a successful password reset both issue a fresh session. */
export async function signIn(email: string, password: string, resetCode?: string): Promise<SignInResult> {
  try {
    const tokens = await api<Tokens>(resetCode === undefined ? '/v1/auth/login' : '/v1/auth/password/reset', {
      method: 'POST',
      auth: false,
      body: { email: email.trim(), password, code: resetCode },
    });
    await setTokens(tokens);
    const account = await loadAccount(true);
    if (account && 'unfinished' in account) return account;
    if (!account) {
      await signOut();
      return { error: 'Бүртгэл бүрэн биш байна. Дахин бүртгүүлнэ үү.' };
    }
    return { account };
  } catch (e) {
    return { error: authMessage(e) };
  }
}

/** Signs up or logs in an account intended to accept a guardian invite (no student profile required). */
export async function authenticateForGuardian(
  mode: 'signup' | 'login',
  email: string,
  password: string,
  emailCode: string,
  guardianInvite: string,
): Promise<{ error?: string }> {
  try {
    const path = mode === 'signup' ? '/v1/auth/signup/verify' : '/v1/auth/login';
    const tokens = await api<Tokens>(path, {
      method: 'POST',
      auth: false,
      body: { email: email.trim(), password, ...(mode === 'signup' ? { code: emailCode, guardianInvite } : {}) },
    });
    await setTokens(tokens);
    return {};
  } catch (e) {
    return { error: authMessage(e) };
  }
}

/** Accepts a student's one-time invite code on the authenticated account and loads the guardian profile. */
export async function acceptGuardianInviteAndLoad(
  code: string,
  alreadyAccepted = false,
): Promise<
  | { guardian: Guardian; error?: undefined; resetAuth?: undefined; accepted?: undefined }
  | { guardian?: undefined; error: string; resetAuth?: boolean; accepted?: boolean }
> {
  let accepted = alreadyAccepted;
  try {
    if (!accepted) {
      await acceptGuardianInvite(code);
      accepted = true;
    }
    // The join screen can't be sent without the terms and privacy tick; the API takes it once the guardian profile exists.
    await recordConsents({ accepted: true });
    const account = await loadCurrentAccount();
    if (!account?.guardian) {
      return { error: 'Эцэг эхийн профайл ачаалж чадсангүй. Дахин оролдоно уу.', accepted };
    }
    return { guardian: account.guardian };
  } catch (e) {
    if (e instanceof ApiError) {
      const resetAuth = !accepted && (e.code === 'student_account' || e.code === 'staff_account');
      if (resetAuth || e.code === 'invalid_code' || e.code === 'already_linked') {
        return { error: guardianErrorText(e), resetAuth, accepted };
      }
    }
    return { error: authMessage(e), accepted };
  }
}

export async function signOutStudent() {
  await signOut(releasePush());
}

/**
 * Deletes the signed-in account (App Store / Play rule: deletion starts in the app). The API disables it at once,
 * revokes every session and removes the data after 30 days. Throws if the API refuses, so the screen can say so.
 */
export async function deleteAccount() {
  await api('/v1/me', { method: 'DELETE' });
  await signOutStudent().catch(() => undefined); // the API already revoked the tokens: forget them and this phone
}

/** "2009.02.21", "2009-02-21" or "20090221" → "2009-02-21"; null for anything that isn't a real past date. */
export function birthDateISO(typed: string): string | null {
  const d = typed.replace(/\D/g, '');
  if (d.length !== 8) return null;
  const iso = `${d.slice(0, 4)}-${d.slice(4, 6)}-${d.slice(6, 8)}`;
  const t = new Date(`${iso}T00:00:00Z`);
  if (Number.isNaN(t.getTime()) || t.toISOString().slice(0, 10) !== iso) return null;
  const year = Number(d.slice(0, 4));
  return year >= 1940 && t.getTime() < Date.now() ? iso : null;
}

/** Saves the student's birth date (the under-18 rule on the contract, MU-1). Returns an error to show, or undefined. */
export async function saveBirthDate(group: Group, typed: string): Promise<string | undefined> {
  const birthDate = birthDateISO(typed);
  if (!birthDate) return 'Төрсөн он, сар, өдрөө сонгоно уу.';
  try {
    await api('/v1/me/profile', { method: 'PUT', body: { group, birthDate } });
    return undefined;
  } catch {
    return 'Хадгалж чадсангүй. Дахин оролдоно уу.';
  }
}
