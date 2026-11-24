import type { AuthError, User as AuthUser } from '@supabase/supabase-js';

import type { ApplyFrom, Degree, Group, PhoneCountry, StudentAccount, User } from '@/data/types';
import { supabase } from '@/lib/supabase';

/** A row of `public.students` (supabase/migrations). Written only by the `bitrix-link` edge function. */
type StudentRow = {
  id: string;
  email: string | null;
  first_name: string;
  last_name: string;
  phone: string | null;
  group: Group;
  apply_from: ApplyFrom;
  degree: Degree;
  journey_step: number;
  bitrix_contact_id: number | null;
  bitrix_deal_id: number | null;
  bitrix_status: StudentAccount['bitrixStatus'];
  created_at: string;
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

function toUser(row: StudentRow): User {
  return {
    id: row.id,
    firstName: row.first_name,
    lastName: row.last_name || undefined,
    email: row.email ?? undefined,
    phone: row.phone ?? '',
    group: row.group,
    applyFrom: row.apply_from,
    degree: row.degree,
    topik: 'Мэдэхгүй',
    journeyStep: row.journey_step,
    stepDates: { 1: monthDay(row.created_at) },
    unreadMessages: 0,
    unreadNotifications: false,
    account: {
      bitrixContactId: row.bitrix_contact_id,
      bitrixDealId: row.bitrix_deal_id,
      bitrixStatus: row.bitrix_status,
    },
  };
}

/** Before the students row exists (edge function not reached yet), build the user from sign-up metadata. */
function fromMetadata(auth: AuthUser): User | null {
  const m = auth.user_metadata ?? {};
  if (!m.group) return null;
  return toUser({
    id: auth.id,
    email: auth.email ?? null,
    first_name: m.first_name ?? '',
    last_name: m.last_name ?? '',
    phone: m.phone ?? null,
    group: m.group,
    apply_from: m.apply_from ?? 'mn',
    degree: m.degree ?? 'ba',
    journey_step: 2,
    bitrix_contact_id: null,
    bitrix_deal_id: null,
    bitrix_status: 'pending',
    created_at: auth.created_at,
  });
}

/** Loads the signed-in student. Null = no session (or a session without a finished sign-up). */
export async function loadCurrentStudent(): Promise<User | null> {
  const { data } = await supabase.auth.getSession();
  const auth = data.session?.user;
  if (!auth) return null;

  const { data: row, error } = await supabase.from('students').select('*').eq('id', auth.id).maybeSingle<StudentRow>();
  if (error) console.warn('[account] students read failed', error.message);
  return row ? toUser(row) : fromMetadata(auth);
}

/**
 * Asks the `bitrix-link` edge function to save the profile and link it to a Bitrix24 contact + deal.
 * Safe to call again: the function reuses the link it already made.
 */
async function linkBitrix(profile: Omit<Registration, 'password' | 'email'>) {
  const { error } = await supabase.functions.invoke('bitrix-link', {
    body: {
      firstName: profile.firstName,
      lastName: profile.lastName,
      phone: toE164(profile.country, profile.phone),
      group: profile.group,
      applyFrom: profile.applyFrom,
      degree: profile.degree,
    },
  });
  // The account still works without the link; staff can link it later.
  if (error) console.warn('[account] bitrix-link failed', error.message);
}

function authMessage(error: AuthError) {
  switch (error.code) {
    case 'invalid_credentials':
      return 'Имэйл эсвэл нууц үг буруу байна.';
    case 'email_not_confirmed':
      return 'Имэйл хаягаа баталгаажуулаад дахин оролдоно уу.';
    case 'user_already_exists':
    case 'email_exists':
      return 'Энэ имэйлээр бүртгэл үүссэн байна. Нэвтэрнэ үү.';
    case 'weak_password':
      return 'Нууц үг хэт сул байна.';
    case 'over_email_send_rate_limit':
    case 'over_request_rate_limit':
      return 'Хэт олон оролдлого хийлээ. Түр хүлээгээд дахин оролдоно уу.';
    default:
      return error.message;
  }
}

export type Result = { user: User; error?: undefined } | { user?: undefined; error: string };

export async function registerStudent(reg: Registration): Promise<Result> {
  const phone = toE164(reg.country, reg.phone);
  const { data, error } = await supabase.auth.signUp({
    email: reg.email.trim(),
    password: reg.password,
    // Profile only (user-editable): never used for authorization.
    options: {
      data: { first_name: reg.firstName, last_name: reg.lastName, phone, group: reg.group, apply_from: reg.applyFrom, degree: reg.degree },
    },
  });
  if (error) return { error: authMessage(error) };
  if (!data.session) {
    // "Confirm email" is on in Supabase Auth settings: the account exists but needs the link first.
    return { error: 'Бүртгэл үүслээ. Имэйл рүү очсон холбоосоор баталгаажуулаад нэвтэрнэ үү.' };
  }

  await linkBitrix(reg);
  const user = await loadCurrentStudent();
  return user ? { user } : { error: 'Профайл ачаалж чадсангүй. Дахин нэвтэрнэ үү.' };
}

export async function signInStudent(email: string, password: string): Promise<Result> {
  const { error } = await supabase.auth.signInWithPassword({ email: email.trim(), password });
  if (error) return { error: authMessage(error) };
  const user = await loadCurrentStudent();
  if (!user) {
    await supabase.auth.signOut();
    return { error: 'Бүртгэл бүрэн биш байна. Дахин бүртгүүлнэ үү.' };
  }
  // Signed up while the edge function was unreachable: try the Bitrix link again.
  if (user.account?.bitrixStatus === 'pending') {
    const m = (await supabase.auth.getUser()).data.user?.user_metadata ?? {};
    const phone: string = m.phone ?? '';
    await linkBitrix({
      firstName: user.firstName,
      lastName: user.lastName ?? m.last_name ?? '',
      country: phone.startsWith('+82') ? 'kr' : 'mn',
      phone: phone.replace(/^\+(976|82)/, ''),
      group: user.group,
      applyFrom: user.applyFrom,
      degree: user.degree,
    });
    return { user: (await loadCurrentStudent()) ?? user };
  }
  return { user };
}

export async function signOutStudent() {
  await supabase.auth.signOut();
}
