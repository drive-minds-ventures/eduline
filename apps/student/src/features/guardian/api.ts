import type { ApplicationStatus, GuardianChild } from '@eduline/api';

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
