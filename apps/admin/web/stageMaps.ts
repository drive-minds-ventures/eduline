// What a change in Settings → Stages does to the students who are in the pipeline now.
import type { StageMap, StageMapInput } from '@eduline/api';

export interface StageImpact { opens: number; closes: number }

/** The app goes by another stage than the chosen one: that one is gone from Bitrix24. */
export const stageMapProblem = (m: StageMap) => m.consultInUse !== m.consultStage || m.contractInUse !== m.contractStage;

/** Students whose contract opens or closes; null when nobody can count them. The same rule as ContractOpen in backend/internal/bitrix/stages.go. */
export function stageImpact(m: StageMap, next: StageMapInput): StageImpact | null {
  const at = (id: string) => m.stages.findIndex((s) => s.id === id);
  const open = (i: number, contract: string) => at(contract) >= 0 && i >= at(contract) && m.stages[i].semantics !== 'failure';
  const out = { opens: 0, closes: 0 };
  for (const [i, s] of m.stages.entries()) {
    if (s.students === null) return null;
    const o0 = open(i, m.contractInUse), o1 = open(i, next.contractStage);
    if (!o0 && o1) out.opens += s.students;
    if (o0 && !o1) out.closes += s.students;
  }
  return out;
}
