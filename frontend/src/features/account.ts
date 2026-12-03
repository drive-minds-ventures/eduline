import type { ApplyFrom, Degree, Group, PhoneCountry, StudentAccount, User } from '@/data/types';
import { api, ApiError } from '@/lib/api';
import { hasSession, setTokens, signOut, type Tokens } from '@/lib/auth';

/** GET /v1/me (backend/internal/modules/accounts). */
type Profile = {
  id: string;
  kind: '' | 'student' | 'guardian' | 'staff';
  email: string | null;
  phone: string | null;
  firstName: string;
  lastName: string;
  group: Group | null;
  applyFrom: ApplyFrom;
  degree: Degree;
  bitrixStatus: StudentAccount['bitrixStatus'] | '';
  bitrixContactId: number | null;
  bitrixDealId: number | null;
  hasProfile: boolean;
  createdAt: string;
};

/** What the student enters on sign-up (M02) and choose-group (M07). */
export type Registration = {
  firstName: string;
  lastName: string;
  email: string;
  password: string;
  country: PhoneCountry;
  /** Digits only, without the country code. May be empty. */
  phone: string;
  group: Group;
  applyFrom: ApplyFrom;
  degree: Degree;
};

export function toE164(country: PhoneCountry, digits: string) {
  if (!digits) return '';
  return `${country === 'kr' ? '+82' : '+976'}${digits.replace(/^0/, '')}`;
}

/** "MM.DD" from an ISO date. */
function monthDay(iso: string) {
  const d = new Date(iso);
  return `${String(d.getMonth() + 1).padStart(2, '0')}.${String(d.getDate()).padStart(2, '0')}`;
}

function toUser(p: Profile & { group: Group }): User {
  return {
    id: p.id,
    firstName: p.firstName,
    lastName: p.lastName || undefined,
    email: p.email ?? undefined,
    phone: p.phone ?? '',
    group: p.group,
    applyFrom: p.applyFrom,
    degree: p.degree,
    topik: 'Мэдэхгүй',
    // Step 1 (registration) is done once the group is chosen. Later steps come from Bitrix24 (Module 5).
    journeyStep: 2,
    stepDates: { 1: monthDay(p.createdAt) },
    unreadMessages: 0,
    unreadNotifications: false,
    account: {
      bitrixContactId: p.bitrixContactId,
      bitrixDealId: p.bitrixDealId,
      bitrixStatus: p.bitrixStatus || 'pending',
    },
  };
}

/** Loads the signed-in student. Null = no session, or an account without a finished sign-up (no group). */
export async function loadCurrentStudent(): Promise<User | null> {
  if (!(await hasSession())) return null;
  const me = await api<Profile>('/v1/me');
  return me.hasProfile && me.group ? toUser({ ...me, group: me.group }) : null;
}

function authMessage(e: unknown) {
  if (!(e instanceof ApiError)) return 'Сервертэй холбогдож чадсангүй. Интернэтээ шалгаад дахин оролдоно уу.';
  switch (e.code) {
    case 'invalid_credentials':
      return 'Имэйл эсвэл нууц үг буруу байна.';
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

export type Result = { user: User; error?: undefined } | { user?: undefined; error: string };

/**
 * Creates the account, then the student profile. The API links the profile to a Bitrix24 contact + deal
 * in the background (and retries), so sign-up never waits on Bitrix24.
 */
export async function registerStudent(reg: Registration): Promise<Result> {
  try {
    const tokens = await api<Tokens>('/v1/auth/signup', {
      method: 'POST',
      auth: false,
      body: { email: reg.email.trim(), password: reg.password },
    });
    await setTokens(tokens);
  } catch (e) {
    return { error: authMessage(e) };
  }
  try {
    const phone = toE164(reg.country, reg.phone);
    await api('/v1/me/profile', {
      method: 'PUT',
      body: {
        firstName: reg.firstName,
        lastName: reg.lastName,
        ...(phone ? { phone } : {}),
        group: reg.group,
        applyFrom: reg.applyFrom,
        degree: reg.degree,
      },
    });
    const user = await loadCurrentStudent();
    return user ? { user } : { error: 'Профайл ачаалж чадсангүй. Дахин нэвтэрнэ үү.' };
  } catch (e) {
    return { error: authMessage(e) };
  }
}

export async function signInStudent(email: string, password: string): Promise<Result> {
  try {
    const tokens = await api<Tokens>('/v1/auth/login', {
      method: 'POST',
      auth: false,
      body: { email: email.trim(), password },
    });
    await setTokens(tokens);
    const user = await loadCurrentStudent();
    if (!user) {
      await signOut();
      return { error: 'Бүртгэл бүрэн биш байна. Дахин бүртгүүлнэ үү.' };
    }
    return { user };
  } catch (e) {
    return { error: authMessage(e) };
  }
}

export async function signOutStudent() {
  await signOut();
}
