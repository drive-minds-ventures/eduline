import { describe, expect, it } from 'vitest';
import {
  chooseProgram, emptyFilter, filterQuery, findSchools, isEmptyFilter, MAX_SAVED, phaseOfStage, readSaved, stageGroups, togglePhase, togglePicked, toggleSchool, toggleStage, withSaved,
} from '../web/chatFilters';

const stage = (id: string, phase: 'deal' | 'spa', program: string) => ({ id, name: id, phase, program, count: 1 });
const stages = [stage('C5:NEW', 'deal', 'language'), stage('C7:NEW', 'deal', 'higher'), stage('C9:NEW', 'deal', 'higher'), stage('C9:WON', 'spa', 'higher'), stage('DT1050_27:CLIENT', 'spa', 'higher')];

describe('chat filters', () => {
  it('writes the query the API reads', () => {
    expect(filterQuery(emptyFilter)).toBe('');
    const f = { ...emptyFilter, unread: true, picked: 'yes' as const, stages: ['C9:NEW', 'DT1050_27:CLIENT'], school: 'soongsil', schoolName: 'Soongsil', program: 'higher' };
    expect(new URLSearchParams(filterQuery(f)).getAll('stage')).toEqual(['C9:NEW', 'DT1050_27:CLIENT']);
    expect(filterQuery(f)).toBe('unread=1&picked=yes&stage=C9%3ANEW&stage=DT1050_27%3ACLIENT&school=soongsil&program=higher');
  });

  it('never leaves two choices that contradict each other', () => {
    const before = togglePhase(emptyFilter, 'deal');
    expect(toggleStage(before, 'DT1050_27:CLIENT')).toMatchObject({ phase: '', stages: ['DT1050_27:CLIENT'] });
    expect(togglePhase(toggleStage(emptyFilter, 'C9:NEW'), 'spa')).toMatchObject({ phase: 'spa', stages: [] });
    expect(toggleSchool(togglePicked(emptyFilter, 'no'), 'x', 'X')).toMatchObject({ picked: '', school: 'x' });
    expect(togglePicked(toggleSchool(emptyFilter, 'x', 'X'), 'no')).toMatchObject({ picked: 'no', school: '' });
    expect(chooseProgram({ ...emptyFilter, stages: ['C5:NEW', 'C9:NEW'] }, 'higher', stages).stages).toEqual(['C9:NEW']);
  });

  it('lets every choice go again', () => {
    expect(isEmptyFilter(toggleStage(toggleStage(emptyFilter, 'C9:NEW'), 'C9:NEW'))).toBe(true);
    expect(isEmptyFilter(togglePhase(togglePhase(emptyFilter, 'spa'), 'spa'))).toBe(true);
    expect(isEmptyFilter(togglePicked(togglePicked(emptyFilter, 'yes'), 'yes'))).toBe(true);
    expect(toggleSchool(toggleSchool(emptyFilter, 'x', 'X'), 'x', 'X')).toEqual(emptyFilter);
  });

  it('keeps before and after the contract apart, by pipeline and in order', () => {
    expect(stageGroups(stages, 'deal', '').map((g) => [g.entityTypeId, g.categoryId, g.stages.length])).toEqual([[2, 5, 1], [2, 7, 1], [2, 9, 1]]);
    expect(stageGroups(stages, 'spa', '').map((g) => [g.entityTypeId, g.categoryId])).toEqual([[2, 9], [1050, 27]]);
    for (const s of stages) expect(phaseOfStage(s.id)).toBe(s.phase);
    expect(stageGroups(stages, 'deal', 'language')).toHaveLength(1);
  });

  it('finds schools by any part of the name and keeps the chosen one in sight', () => {
    const schools = Array.from({ length: 10 }, (_, i) => ({ id: `s${i}`, name: `School ${i}`, count: 10 - i })).concat({ id: 'k', name: 'Soongsil University', count: 1 });
    expect(findSchools(schools, 'univ soong').shown.map((s) => s.id)).toEqual(['k']);
    expect(findSchools(schools, '')).toMatchObject({ more: 6 });
    expect(findSchools(schools, '', 'k').shown[0].id).toBe('k');
    expect(findSchools(schools, 'zzz')).toEqual({ shown: [], more: 0 });
  });

  it('reads saved filters without trusting them', () => {
    expect(readSaved(null)).toEqual([]);
    expect(readSaved('{oops')).toEqual([]);
    expect(readSaved('[null, 3, {"name":"x"}, {"name":"empty","filter":{}}, {"name":"ok","filter":{"unread":true,"stages":["C9:NEW",4],"phase":"else"}}]'))
      .toEqual([{ name: 'ok', filter: { ...emptyFilter, unread: true, stages: ['C9:NEW'] } }]);
    let list = withSaved([], 'a', { ...emptyFilter, unread: true });
    list = withSaved(list, 'a', { ...emptyFilter, picked: 'no' });
    expect(list).toEqual([{ name: 'a', filter: { ...emptyFilter, picked: 'no' } }]);
    for (let i = 0; i < 20; i++) list = withSaved(list, `n${i}`, { ...emptyFilter, unread: true });
    expect(list).toHaveLength(MAX_SAVED);
  });
});
