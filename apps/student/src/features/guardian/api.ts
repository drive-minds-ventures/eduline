import type {
  ApplicationStatus,
  GuardianChild,
  GuardianInvite,
  GuardianLink,
  GuardianLinkInput,
  KeyDate,
  TrainingMe,
} from '@eduline/api';

import type { Applications } from '@/features/applications/applications';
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

/** A linked child's Korean language training overview (GET /v1/guardian/children/{id}/training, read-only). */
export function useChildTraining(studentId: string | null) {
  return useGet<TrainingMe>(studentId ? `/v1/guardian/children/${encodeURIComponent(studentId)}/training` : null);
}

/** A linked child's school applications after the contract, as the child sees them (read-only). */
export function useChildApplications(child: GuardianChild) {
  const path = `/v1/guardian/children/${encodeURIComponent(child.studentId)}/applications`;
  const { data, reload } = useGet<Applications>(child.group === 'academy' ? null : path);
  return { tracks: data?.tracks ?? [], reload };
}

/** A linked child's interviews, payment deadlines and flight, as on the child's own Home (read-only). */
export function useChildKeyDates(child: GuardianChild) {
  const { data, reload } = useGet<{ dates: KeyDate[] }>(`/v1/guardian/children/${encodeURIComponent(child.studentId)}/key-dates`);
  return { dates: data?.dates ?? [], reload };
}

/**
 * A linked child's live deal (GET /v1/guardian/children/{id}/status, as the child's /v1/application-status). Its
 * contractOpen moves the child's journey to step 5, as on the child's own app. Not for academy (training) children.
 */
export function useChildStatus(child: GuardianChild) {
  const path = `/v1/guardian/children/${encodeURIComponent(child.studentId)}/status`;
  const { data, reload } = useGet<ApplicationStatus>(child.group === 'academy' ? null : path);
  return { contractOpen: !!(data && data.linked && data.deal.contractOpen), reload };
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
