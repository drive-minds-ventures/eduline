import { describe, expect, it } from 'vitest';
import type { StageMap } from '@eduline/api';
import { stageImpact, stageMapProblem } from '../web/stageMaps';

const map: StageMap = {
  categoryId: 7, name: 'D2', consultStage: 'B', consultInUse: 'B', contractStage: 'D', contractInUse: 'D', updatedBy: null, updatedAt: null,
  stages: [['A', 1], ['B', 2], ['C', 4], ['D', 8], ['WON', 16], ['LOSE', 32]].map(([id, students]) => ({
    id: String(id), name: String(id), students: Number(students), semantics: id === 'WON' ? 'success' : id === 'LOSE' ? 'failure' : 'process',
  })),
};

describe('stageImpact', () => {
  it('counts whose contract opens', () => {
    expect(stageImpact(map, { consultStage: 'B', contractStage: 'WON' })).toEqual({ opens: 0, closes: 8 });
    expect(stageImpact(map, { consultStage: 'A', contractStage: 'C' })).toEqual({ opens: 4, closes: 0 });
  });
  it('starts from the stage in use, not a chosen one that is gone', () => {
    const gone = { ...map, contractStage: 'X', contractInUse: '' };
    expect(stageMapProblem(gone)).toBe(true);
    expect(stageImpact(gone, { consultStage: 'B', contractStage: 'D' })).toEqual({ opens: 24, closes: 0 });
  });
  it('says nothing without counts', () => {
    expect(stageImpact({ ...map, stages: map.stages.map((s) => ({ ...s, students: null })) }, map)).toBeNull();
  });
});
