import { describe, expect, it } from 'vitest';
import type { SchoolRequirement } from '@eduline/api';
import { changedSections, changeLines, papersToCopy, staleProgrammes, withTuition, type FullContent } from '../web/schoolEdits';

const program = (id: string, tuition: number | null, removed = false) => ({ id, name: `P${id}`, langs: [], degrees: [], tuition, ...(removed ? { removed } : {}) });
const content = (over: Partial<FullContent> = {}) => ({
  basics: { name: 'A' }, language: {}, rounds: [], overview: {}, scholarships: [], dorms: [],
  tuition: [{ group: 'Eng', perSemester: 100, oneTime: null }, { group: 'Art', perSemester: 200, oneTime: null }],
  programs: [program('1', 100), program('2', 200), program('3', 100, true)], ...over,
}) as unknown as FullContent;

describe('school editor', () => {
  it('sends only what changed', () => {
    const was = content();
    expect(changedSections(was, content())).toBeUndefined();
    const now = content({ dorms: [{ name: 'D', fee: 1 }], programs: [was.programs[0], { ...was.programs[1], tuition: 5 }, was.programs[2], program('', 7)] as FullContent['programs'] });
    const out = changedSections(was, now)!;
    expect(Object.keys(out).sort()).toEqual(['dorms', 'programs']);
    expect(out.programs!.map((p) => p.id)).toEqual(['2', '']);
  });

  it('offers to update programmes that still have the old tuition', () => {
    const was = content();
    const now = content({ tuition: [{ ...was.tuition[0], perSemester: 150 }, was.tuition[1]] });
    expect(staleProgrammes(was, now)).toEqual([{ was: 100, now: 150, count: 1 }]);
    expect(staleProgrammes(was, { ...now, programs: withTuition(now.programs, 100, 150) })).toEqual([]);
    // Two groups at the same price: not clear whose programmes they are.
    const twins = content({ tuition: [was.tuition[0], { ...was.tuition[1], perSemester: 100 }] });
    expect(staleProgrammes(twins, content({ tuition: [{ ...was.tuition[0], perSemester: 150 }, { ...was.tuition[1], perSemester: 100 }] }))).toEqual([]);
  });

  it('copies only the papers a list does not have', () => {
    const d = (code: string) => ({ code, title: code }) as SchoolRequirement;
    expect(papersToCopy([d('a'), d('')], [d('a'), d('b')]).map((x) => x.code)).toEqual(['b']);
  });

  it('says what a save changed', () => {
    expect(changeLines({ appFee: 100000, name: 'A' }, { appFee: 120000, name: 'A' })).toEqual([{ row: undefined, field: 'appFee', was: '100,000', now: '120,000', kind: 'changed' }]);
    expect(changeLines([{ code: 'a', title: 'A' }, { code: 'b', title: 'B' }], [{ code: 'b', title: 'B2' }, { code: 'c', title: 'C' }])).toEqual([
      { row: 'B2', field: 'title', was: 'B', now: 'B2', kind: 'changed' }, { row: 'C', kind: 'added' }, { row: 'A', kind: 'removed' },
    ]);
    expect(changeLines([{ id: '1', name: 'Law' }], [{ id: '1', name: 'Law', removed: true }])).toEqual([{ row: 'Law', kind: 'removed' }]);
  });
});
