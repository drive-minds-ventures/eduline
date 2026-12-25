import { afterEach, describe, expect, it } from 'vitest';
import type { Customer, CustomerOptions, TeamDate } from '@eduline/api';
import { canExport, type Persona } from '../shared/perms';
import portal from '../shared/portal.generated.json';
import type { Pipeline } from '../shared/portal';
import { TEAMS } from '../shared/teams';
import { NO_ENDING, endingGap, samePhone, split, teamFor } from '../web/customers';
import { daysFor, isLate, isVeryLate, lateClass, ownStages, setStageDays, stageGroups } from '../web/stageDays';
import { dateStart, dateTitle, toMinutes, toTime } from '../web/teamDates';

const person = (role: Persona['role'], teams: string[]) => ({ email: '', name: '', teams, role, bitrixUserId: 1 }) as Persona;

describe('the customer centre', () => {
  const mn = { teams: [{ team: 'd2mn' }, { team: 'd4mn' }, { team: 'surgalt' }], reasons: [] } as unknown as CustomerOptions;
  const kr = { teams: [{ team: 'd2kr' }], reasons: [] } as unknown as CustomerOptions;
  it('sends a service to its team, and Seoul only to D2 Korea', () => {
    expect(teamFor('d4mn', mn)).toBe('d4mn');
    expect(teamFor('unsure', mn)).toBe('');
    expect(teamFor('college', kr)).toBe('d2kr');
  });
  it('says what is missing before a talk ends', () => {
    expect(endingGap({ ...NO_ENDING, outcome: 'consult' })).toBe('needTeam');
    expect(endingGap({ ...NO_ENDING, outcome: 'consult', team: 'd2mn' })).toBe('needConsultant');
    expect(endingGap({ ...NO_ENDING, outcome: 'question' })).toBe('needReason');
    expect(endingGap({ ...NO_ENDING, outcome: 'question', reason: 'x' })).toBeNull();
  });
  it('finds a caller who is already in the list, however the number is written', () => {
    const list = [{ id: 1, phone: '+976 99100000' }, { id: 2, phone: '' }] as unknown as Customer[];
    expect(samePhone(list, '9910-0000')?.id).toBe(1);
    expect(samePhone(list, '97699100000')?.id).toBe(1);
    expect(samePhone(list, '100000')).toBeUndefined();
  });
  it('keeps everyone in exactly one list', () => {
    const list = [{ id: 1 }, { id: 2, takenAt: 'x', mine: true }, { id: 3, takenAt: 'x', mine: false }] as unknown as Customer[];
    const s = split(list);
    expect([s.waiting, s.mine, s.others].map((l) => l.map((c) => c.id))).toEqual([[1], [2], [3]]);
  });
});

describe('downloads', () => {
  it('are for managers and admins; accountants get their finance reports', () => {
    expect(canExport(person('staff', ['d2mn']))).toBe(false);
    expect(canExport(person('staff', ['docs']), true)).toBe(false);
    expect(canExport(person('accountant', ['acc_mn']))).toBe(false);
    expect(canExport(person('accountant', ['acc_mn']), true)).toBe(true);
    expect(canExport(person('manager', ['d2mn']))).toBe(true);
    expect(canExport(person('admin', []))).toBe(true);
  });
});

describe('days in a stage', () => {
  afterEach(() => setStageDays({ days: 7, stages: {} }));
  it('is 7 unless the stage has its own number, and 0 is never', () => {
    setStageDays({ days: 7, stages: { 'C5:A': 3, 'C5:B': 0 } });
    expect([isLate('C5:X', 6), isLate('C5:X', 7), isLate('C5:A', 3), isLate('C5:B', 400), isVeryLate('C5:B', 400)]).toEqual([false, true, true, false, false]);
    expect(daysFor('C5:A')).toBe(3);
    expect([lateClass('C5:A', 2), lateClass('C5:A', 3), lateClass('C5:A', 10)]).toEqual(['', 'text-warning', 'text-danger']);
  });
  it('keeps what it had when there is no setting', () => {
    setStageDays(undefined);
    expect(isLate('C5:X', 7)).toBe(true);
  });
  it('groups every stage a team works in, before and after the contract, without the customer centre', () => {
    const pipes = (portal as unknown as { pipelines: Pipeline[] }).pipelines;
    const groups = stageGroups(pipes);
    expect(groups.map((g) => g.phase).slice(0, 2)).toEqual(['deal', 'spa']);
    const shown = groups.flatMap((g) => g.teams.flatMap((t) => t.pipelines));
    expect(shown.some((p) => p.entityTypeId === 2 && p.categoryId === 1)).toBe(false);
    for (const t of TEAMS) for (const s of t.scopes) if (s.access === 'edit' && !(s.entityTypeId === 2 && s.categoryId === 1)) {
      const p = pipes.find((x) => x.entityTypeId === s.entityTypeId && x.categoryId === s.categoryId);
      if (p) expect(shown).toContain(p);
    }
    expect(ownStages(shown, { days: 7, stages: { [shown[0].stages[0].id]: 2 } })).toBe(1);
  });
});

describe('dates a team shares', () => {
  const x = { id: '1', team: 'd2kr', kind: 'interview', day: '2027-01-15', atMin: 630, school: 'Inha', title: '', student: 'Бат', hidden: false } as TeamDate;
  const w = { kinds: { interview: 'Ярилцлага' }, colleague: 'хамт олны сурагч' } as never;
  it('are on the team’s own clock', () => {
    expect(dateStart(x)).toBe('2027-01-15T10:30:00+09:00');
    expect(dateStart({ ...x, team: 'd2mn' })).toBe('2027-01-15T10:30:00+08:00');
    expect(dateStart({ ...x, atMin: null })).toBe('2027-01-15');
    expect([toTime(630), toTime(null), toMinutes('10:30'), toMinutes('')]).toEqual(['10:30', '', 630, -1]);
  });
  it('don’t name a colleague’s student', () => {
    expect(dateTitle(x, w)).toBe('Ярилцлага: Бат · Inha');
    expect(dateTitle({ ...x, hidden: true, student: '' }, w)).toBe('Ярилцлага: хамт олны сурагч · Inha');
  });
});
