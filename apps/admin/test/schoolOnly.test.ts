import { describe, expect, it } from 'vitest';
import { MAIN_SCHOOL_FIELD, NO_SKIPS, SCHOOL_ONLY, hasSchoolOnly, skipsFor } from '../shared/schoolOnly';
import { nextStage } from '../shared/portal';
import { SNAPSHOT } from '../shared/snapshot';
import { OTHER_KEY, schoolNames, type University } from '../web/university';
import type { Row } from '../web/lib';

const PROPERTY = 'DT1046_25:UC_BKCXGD';
const main = MAIN_SCHOOL_FIELD['1046'];
const items = SNAPSHOT.fields['1046'][main].items || [];
const soongsil = items.find((o) => /soongsil/i.test(o.value))!.id;
const gachon = items.find((o) => /gachon/i.test(o.value))!.id;
const row = (values: Record<string, unknown>) => ({ entityTypeId: 1046, categoryId: 25, values } as Pick<Row, 'entityTypeId' | 'categoryId' | 'values'>);
const at = (u: University | null) => () => u;

describe('stages and fields only one university asks for', () => {
  it('names a real stage and real fields of D2 Mongolia applications', () => {
    for (const s of SCHOOL_ONLY) {
      const pipe = SNAPSHOT.pipelines.find((p) => p.entityTypeId === s.et && p.categoryId === s.categoryId)!;
      expect(pipe).toBeTruthy();
      for (const st of s.stages) expect(pipe.stages.some((x) => x.id === st)).toBe(true);
      for (const f of s.fields) expect(SNAPSHOT.fields[String(s.et)][f]).toBeTruthy();
    }
    expect(hasSchoolOnly(1046, 25)).toBe(true);
    expect(hasSchoolOnly(1050, 27)).toBe(false);
  });

  it('lets the 1.6 robot\'s list decide once it is set', () => {
    expect(schoolNames(row({ [main]: gachon }), SNAPSHOT, at({ key: 'soongsiluniversity', name: 'Soongsil University' }))).toEqual([expect.stringMatching(/gachon/i)]);
    expect(schoolNames(row({ [main]: soongsil }), SNAPSHOT, at(null))).toEqual([expect.stringMatching(/soongsil/i)]);
    expect(schoolNames(row({}), SNAPSHOT, at({ key: 'gachonuniversity', name: 'Gachon University' }))).toEqual(['Gachon University']);
    expect(schoolNames(row({}), SNAPSHOT, at({ key: OTHER_KEY, name: 'Бусад' }))).toEqual([]);
    expect(schoolNames(row({}), SNAPSHOT, at(null))).toEqual([]);
  });

  it('passes other students over the Soongsil property step, and only them', () => {
    const pipe = SNAPSHOT.pipelines.find((p) => p.entityTypeId === 1046 && p.categoryId === 25)!;
    const tuition = pipe.stages[pipe.stages.findIndex((s) => s.id === PROPERTY) - 1].id;
    const skips = (values: Record<string, unknown>, u: University | null) => skipsFor(1046, 25, schoolNames(row(values), SNAPSHOT, at(u)));

    const gachonSkips = skips({ [main]: gachon }, null);
    expect(gachonSkips.stages.has(PROPERTY)).toBe(true);
    expect(gachonSkips.fields.has('UF_CRM_11_1792220306710')).toBe(true);
    expect(nextStage(pipe, tuition, gachonSkips.stages)?.id).not.toBe(PROPERTY);
    // A student already on the step still sees where they are and where it goes.
    expect(nextStage(pipe, PROPERTY, gachonSkips.stages)?.id).toBeTruthy();

    expect(nextStage(pipe, tuition, skips({ [main]: soongsil }, null).stages)?.id).toBe(PROPERTY);
    // University not known yet: nothing is hidden.
    expect(skips({}, null)).toEqual(NO_SKIPS);
    expect(nextStage(pipe, tuition, skips({}, null).stages)?.id).toBe(PROPERTY);
  });
});
