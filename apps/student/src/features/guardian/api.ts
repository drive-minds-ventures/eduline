import type {
  ApplicationStatus,
  GuardianChild,
  GuardianInvite,
  GuardianLink,
  GuardianLinkInput,
  TrainingMe,
} from '@eduline/api';

import { mapGuardianErrorCode, validateInviteCode } from '@/features/training/logic';
import { ApiError, api } from '@/lib/api';
import { useGet } from '@/lib/useGet';

export { validateInviteCode };

/** How the child is related to the signed-in guardian, as the child entered it on the invite. */
export const relationLabel: Record<GuardianChild['relation'], string> = {
  mother: 'Ээж',
  father: 'Аав',
  other: 'Асран хамгаалагч',
};

/** A child's live application status (GET /v1/guardian/children/{id}/status): what the child sees on Home. */
export function useChildStatus(studentId: string | null | undefined) {
  return useGet<ApplicationStatus>(studentId ? `/v1/guardian/children/${encodeURIComponent(studentId)}/status` : null);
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
  return mapGuardianErrorCode(err.code);
}
