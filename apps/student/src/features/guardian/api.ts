import type {
  ApplicationStatus,
  GuardianChild,
  GuardianInvite,
  GuardianLink,
  GuardianLinkInput,
  TrainingMe,
} from '@eduline/api';

import { ApiError, api } from '@/lib/api';
import { useGet } from '@/lib/useGet';

/** How the child is related to the signed-in guardian, as the child entered it on the invite. */
export const relationLabel: Record<GuardianChild['relation'], string> = {
  mother: 'Ээж',
  father: 'Аав',
  other: 'Асран хамгаалагч',
};

/** A child's live application status (GET /v1/guardian/children/{id}/status): what the child sees on Home. */
export function useChildStatus(studentId: string) {
  return useGet<ApplicationStatus>(`/v1/guardian/children/${encodeURIComponent(studentId)}/status`);
}

/** A linked child's Korean language training overview (GET /v1/guardian/children/{id}/training, read-only). */
export function useChildTraining(studentId: string | null) {
  return useGet<TrainingMe>(studentId ? `/v1/guardian/children/${encodeURIComponent(studentId)}/training` : null);
}

/** The signed-in student's invited and active guardians (GET /v1/me/guardians). */
export function useMyGuardians(enabled = true) {
  const res = useGet<{ items: GuardianLink[] }>(enabled ? '/v1/me/guardians' : null);
  return { ...res, items: res.data?.items ?? [] };
}

/** Student invites a parent/guardian and receives a one-time XXXX-XXXX code. */
export function inviteGuardian(input: GuardianLinkInput): Promise<GuardianInvite> {
  return api<GuardianInvite>('/v1/me/guardians', {
    method: 'POST',
    body: input,
  });
}

/** Student revokes a guardian link or cancels a pending invite. */
export function removeGuardian(id: string): Promise<void> {
  return api<void>(`/v1/me/guardians/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

/** Guardian accepts a student's invite code to link an additional child. */
export function acceptGuardianInvite(code: string): Promise<GuardianChild> {
  return api<GuardianChild>('/v1/guardian/accept', {
    method: 'POST',
    body: { code: code.trim() },
  });
}

export function guardianErrorText(err: unknown): string {
  if (!(err instanceof ApiError)) return 'Сервертэй холбогдож чадсангүй. Дахин оролдоно уу.';
  switch (err.code) {
    case 'invalid_phone':
      return 'Утасны дугаар буруу байна (жишээ: 99112233 эсвэл +97699112233).';
    case 'invalid_email':
      return 'Имэйл хаяг буруу байна.';
    case 'too_many_guardians':
      return 'Хамгийн ихдээ 3 эцэг эх, асран хамгаалагч холбох боломжтой.';
    case 'already_linked':
      return 'Энэ холболт аль хэдийн үүссэн байна.';
    case 'profile_required':
      return 'Эхлээд сурагчийн профайлаа бүрэн бөглөнө үү.';
    case 'invalid_code':
      return 'Урилгын код буруу, ашиглагдсан эсвэл хугацаа нь дууссан байна.';
    case 'student_account':
      return 'Сурагчийн бүртгэлийг эцэг эхээр ашиглах боломжгүй.';
    case 'staff_account':
      return 'Ажилтны бүртгэлийг эцэг эхээр ашиглах боломжгүй.';
    default:
      return err.message;
  }
}
