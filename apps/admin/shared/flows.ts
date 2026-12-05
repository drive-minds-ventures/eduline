// The two halves of a student's journey.
//
//   1. Deals (deal)  — the consultant talks with the student until they sign the contract and pay our fee, or not.
//   2. SPA            — after signing: applications, admission, tuition, visa, travel… until the first day of school.
//
// Each consultant team has one deal pipeline and one smart process whose pipelines are steps of phase 2, in order.
import { SP, TEAMS, type Team } from './teams';

export type Phase = 'deal' | 'spa';

/** Smart processes that follow a student after the contract (not class records, season records or alumni). */
export const STUDENT_SPA: number[] = [SP.SURGALT, SP.D4, SP.D2_MN, SP.D2_KR];

/** Which smart process continues each deal pipeline. */
export const SPA_FOR_DEAL: Record<number, number> = { 3: SP.SURGALT, 5: SP.D4, 7: SP.D2_MN, 9: SP.D2_KR };

export const phaseOf = (entityTypeId: number): Phase | null =>
  entityTypeId === 2 ? 'deal' : STUDENT_SPA.includes(entityTypeId) ? 'spa' : null;

export const PHASE_COLOR: Record<Phase, string> = { deal: '#6366f1', spa: '#0d9488' };

export interface Flow { dealCats: number[]; spa: { entityTypeId: number; categoryIds: number[] } | null }

/** A team's two phases: its deal pipelines, then its smart process pipelines in the order students go through them. */
export function teamFlow(team: Team): Flow {
  const dealCats = team.scopes.filter((s) => s.entityTypeId === 2 && s.access === 'edit').map((s) => s.categoryId);
  const spaScopes = team.scopes.filter((s) => STUDENT_SPA.includes(s.entityTypeId) && s.access === 'edit');
  const et = spaScopes[0]?.entityTypeId;
  return {
    dealCats: [...new Set(dealCats)],
    spa: et ? { entityTypeId: et, categoryIds: [...new Set(spaScopes.filter((s) => s.entityTypeId === et).map((s) => s.categoryId))] } : null,
  };
}

/** The ordered pipelines of a smart process, taken from the team that works in it. */
export function spaSteps(entityTypeId: number): number[] {
  for (const t of TEAMS) {
    const f = teamFlow(t);
    if (f.spa?.entityTypeId === entityTypeId) return f.spa.categoryIds;
  }
  return [];
}

/** Teams whose home is the two-phase consultant journey. */
export const hasJourney = (team?: Team) => !!team && team.workspace === 'consultant' && !!teamFlow(team).spa;
