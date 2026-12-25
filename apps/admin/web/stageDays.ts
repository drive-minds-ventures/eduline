// After how many days in a stage a student is late, or waits long in a queue (backend crm/stage_days.go, Settings →
// Rules → Days). App hands over the setting before any screen shows, so lists and counts can simply ask.
import { phaseOf, type Phase } from '../shared/flows';
import type { Pipeline } from '../shared/portal';
import { TEAMS, type Team } from '../shared/teams';

export interface StageDays { days: number; stages: Record<string, number> }

let now: StageDays = { days: 7, stages: {} };
export const setStageDays = (v?: StageDays) => { if (v?.days) now = v; };
export const usualDays = () => now.days;

/** The stage's own number of days; 0 = nobody is late there. */
export const daysFor = (stageId: string) => now.stages[stageId] ?? now.days;
export const isLate = (stageId: string, days: number) => daysFor(stageId) > 0 && days >= daysFor(stageId);
/** A week past the limit. */
export const isVeryLate = (stageId: string, days: number) => daysFor(stageId) > 0 && days >= daysFor(stageId) + 7;
export const lateClass = (stageId: string, days: number) => (isVeryLate(stageId, days) ? 'text-danger' : isLate(stageId, days) ? 'text-warning' : '');

/** How many of these pipelines' stages have a number of their own. */
export const ownStages = (pipes: Pipeline[], v: StageDays) => pipes.flatMap((p) => p.stages).filter((s) => v.stages[s.id] !== undefined).length;

export interface StageGroup { phase: Phase | 'other'; teams: { team: Team | null; pipelines: Pipeline[] }[] }

/** Pipelines for the editor: before the contract, after it, then the rest the queues work in; the first two by the
 *  consultant team that works them. The customer centre counts minutes instead, so its pipeline stays out. */
export function stageGroups(pipelines: Pipeline[]): StageGroup[] {
  const consultants = TEAMS.filter((t) => t.workspace === 'consultant');
  const of = (t: Team, p: Pipeline) => t.scopes.some((s) => s.access === 'edit' && s.entityTypeId === p.entityTypeId && s.categoryId === p.categoryId);
  const main = (['deal', 'spa'] as const).map((phase) => ({
    phase, teams: consultants.map((team) => ({ team: team as Team | null, pipelines: pipelines.filter((p) => phaseOf(p.entityTypeId) === phase && of(team, p)) })).filter((x) => x.pipelines.length),
  }));
  const placed = new Set(main.flatMap((g) => g.teams.flatMap((x) => x.pipelines)));
  const rest = pipelines.filter((p) => !placed.has(p) && !(p.entityTypeId === 2 && p.categoryId === 1) && TEAMS.some((t) => of(t, p)));
  return [...main, ...(rest.length ? [{ phase: 'other' as const, teams: [{ team: null, pipelines: rest }] }] : [])];
}
