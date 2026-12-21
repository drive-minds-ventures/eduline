import type { Group, User } from '@/data/types';

export type ContractScope = 'training' | 'deal';

/** Resolves contract scope from optional query param, classId, and active program group. */
export function resolveContractScope(
  rawScope: string | undefined,
  classId: string | undefined,
  group: Group | undefined,
): ContractScope {
  if (rawScope === 'training' || rawScope === 'deal') return rawScope;
  return classId || group === 'academy' ? 'training' : 'deal';
}

/** Merges a freshly fetched /v1/me profile into the latest in-store user without clobbering concurrent changes. */
export function mergeRefreshedUser(latest: User, fresh: User): User {
  const programs = fresh.programs ?? [fresh.group];
  const group = programs.includes(latest.group) ? latest.group : programs[0];
  return {
    ...fresh,
    group,
    journeyStep: Math.max(fresh.journeyStep, latest.journeyStep),
    stepDates: { ...fresh.stepDates, ...latest.stepDates },
    choice: latest.choice ?? fresh.choice,
  };
}
