import type { GuardianChild } from '@eduline/api';

import { demoChoice } from '@/data/mock/users';
import type { Group, User } from '@/data/types';
import { doneDates, monthDay } from '@/features/account';
import { timelineSteps } from '@/features/journey';
import { groupThemes } from '@/theme';
import type { TimelineStep } from '@/ui';

export const isGroup = (g: string): g is Group => g in groupThemes;

/** The child's journey step, worked out as the child's own app does (features/account toUser, application/status). */
export function childStep(c: GuardianChild, contractOpen = false): number {
  if (c.demoJourneyStep != null) return c.demoJourneyStep;
  if (contractOpen) return 5;
  // Older servers leave the form dates out: the parent then sees step 2, as before.
  return c.formSubmittedAt ? 4 : c.formStartedAt ? 3 : 2;
}

/**
 * The child as the student app models them, so the parent sees the same five steps the child sees (M24), at the
 * child's real step (MU-5): seed-demo accounts at their set step; else 3 once the child opened the step 3 form, 4
 * once they sent it, 5 once their deal reached the contract (contractOpen, from useChildStatus). Null before the
 * child has picked a group.
 */
export function childAsUser(c: GuardianChild, contractOpen = false): User | null {
  if (!isGroup(c.group)) return null;
  const step = childStep(c, contractOpen);
  return {
    id: c.studentId,
    firstName: c.firstName,
    lastName: c.lastName || undefined,
    phone: '',
    group: c.group,
    applyFrom: c.applyFrom,
    degree: c.degree,
    topik: '',
    journeyStep: step,
    stepDates: doneDates(step, monthDay(c.createdAt)),
    // Only test accounts, as in account.ts toUser: a real child's own choice isn't known here, and another school must
    // not stand in for it.
    choice: (c.demoJourneyStep ?? 0) >= 3 ? demoChoice(c.group) : undefined,
    unreadMessages: 0,
    unreadNotifications: false,
  };
}

/** The child's timeline, read-only: no "continue" buttons, the current step says the child is on it. */
export function childTimeline(user: User): TimelineStep[] {
  return timelineSteps(user).map((s) => ({
    ...s,
    action: undefined,
    progress: undefined,
    meta: s.state === 'now' ? 'Одоо энэ алхам дээр' : s.meta,
  }));
}
