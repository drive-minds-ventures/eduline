import type { GuardianChild } from '@eduline/api';

import { demoChoice } from '@/data/mock/users';
import type { Group, User } from '@/data/types';
import { doneDates, monthDay } from '@/features/account';
import { timelineSteps } from '@/features/journey';
import { groupThemes } from '@/theme';
import type { TimelineStep } from '@/ui';

export const isGroup = (g: string): g is Group => g in groupThemes;

/**
 * The child as the student app models them, so the parent sees the same five steps the child sees (M24).
 * The step comes from the same place as the child's (Profile.demoJourneyStep for seed-demo accounts, else
 * step 2) until Bitrix24 drives it. Null before the child has picked a group.
 */
export function childAsUser(c: GuardianChild): User | null {
  if (!isGroup(c.group)) return null;
  const step = c.demoJourneyStep ?? 2;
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
    choice: step >= 3 ? demoChoice(c.group) : undefined,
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
