import { describe, it, expect } from 'vitest';
import { SNAPSHOT } from '../shared/snapshot';
import { entryRule, guardsBroken, needMet, startValue } from '../shared/process';
import { TEAMS } from '../shared/teams';
import { isHiddenField } from '../shared/fieldmeta';

const P = SNAPSHOT;
const opt = (et: number, code: string, re: RegExp) => P.fields[String(et)][code].items!.find((i) => re.test(i.value))!.id;

describe('Bitrix24 triggers from the 3 Dec export', () => {
  it('are in the snapshot, with list values as option ids', () => {
    expect(P.triggers?.length).toBeGreaterThan(60);
    const t57 = P.triggers!.find((t) => t.id === 57)!;
    expect(t57.to).toBe('DT1042_21:UC_DKSYXZ');
    expect(t57.when).toEqual([{ field: 'UF_CRM_9_1790883872247', op: '=', value: opt(1042, 'UF_CRM_9_1790883872247', /тийм/i) }]);
  });

  it('D2 Korea fee: the fee date moves 4.2 to БАТАЛГААЖСАН', () => {
    const r = entryRule(P, 2, 'C9:WON', 'C9:PREPAYMENT_INVOICE')!;
    expect(r.need).toEqual([{ code: 'UF_CRM_1789181770267' }]);
    expect(startValue(r.need[0], 'date', '2026-12-03')).toBe('2026-12-03');
  });

  it('never asks for the fields eduline-forms owns', () => {
    const r = entryRule(P, 2, 'C9:PREPAYMENT_INVOICE', 'C9:EXECUTING')!;
    expect(r.need).toEqual([]);
    expect(r.byForms).toBe(true);
  });

  it('KT: number and fee move a number request to ТӨЛСӨН', () => {
    expect(entryRule(P, 1042, 'DT1042_47:SUCCESS')!.need.map((n) => n.code)).toEqual(['UF_CRM_9_KR_NUMBER', 'UF_CRM_9_KR_NUM_FEE']);
    expect(entryRule(P, 1046, 'DT1046_37:SUCCESS')!.need.map((n) => n.code)).toEqual(['UF_CRM_11_KR_NUMBER', 'UF_CRM_11_KR_NUM_FEE']);
  });

  it('D2 Mongolia stage 3 is closed to students the eligibility answers rule out', () => {
    const r = entryRule(P, 2, 'C7:UC_5TDJ46', 'C7:PREPARATION')!;
    expect(r.need.map((n) => n.code)).toEqual(['UF_CRM_1785654583', 'UF_CRM_1785654620']);
    expect(r.guards.length).toBe(4);
    const bad = r.guards[0];
    expect(guardsBroken(r, { [bad.code]: Number(bad.value) })).toHaveLength(1);
    expect(guardsBroken(r, {})).toHaveLength(0);
  });

  it('gives no rule where several triggers lead to a stage, or the export flattened an "any of" group', () => {
    expect(entryRule(P, 1042, 'DT1042_19:UC_T9JOE9', 'DT1042_19:CLIENT')).toBeNull(); // interview or no-interview school
    expect(entryRule(P, 1046, 'DT1046_31:SUCCESS', 'DT1046_31:UC_1U747V')).toBeNull(); // trigger 139
    expect(entryRule(P, 1062, 'DT1062_59:UC_EX0C6B')).toBeNull(); // seat counters
  });

  it('respects a trigger that only fires from one stage', () => {
    // 145/155 lead from 1.7 to 1.8: two paths, so no rule; 159 leads from 1.9 only
    expect(entryRule(P, 1042, 'DT1042_19:SUCCESS', 'DT1042_19:UC_C8L9ZE')?.trigger.id).toBe(159);
    expect(entryRule(P, 1042, 'DT1042_19:SUCCESS', 'DT1042_19:UC_0CK6X6')).toBeNull();
  });

  it('matches list and yes/no answers', () => {
    expect(needMet({ code: 'X', value: '7' }, 7)).toBe(true);
    expect(needMet({ code: 'X', value: '7' }, ['7'])).toBe(true);
    expect(needMet({ code: 'X', value: 'Y' }, 'N', 'boolean')).toBe(false);
    expect(needMet({ code: 'X' }, '')).toBe(false);
  });
});

describe('team queues follow the export', () => {
  const stages = new Set(P.pipelines.flatMap((p) => p.stages.map((s) => s.id)));
  it('name only stages that exist', () => {
    for (const team of TEAMS) for (const s of team.scopes) for (const id of s.stages || []) if (!id.startsWith('DT31_')) expect(stages, `${team.id} ${id}`).toContain(id);
  });
  it('queue stages where people work, not pass-through stages a robot empties at once', () => {
    const docs = TEAMS.find((t) => t.id === 'docs')!.scopes.flatMap((s) => s.stages || []);
    expect(docs).not.toContain('DT1046_25:UC_D3WEKG');
    expect(docs).toContain('DT1046_25:UC_67QD00');
    const kt = TEAMS.find((t) => t.id === 'kt')!.scopes;
    expect(kt.some((s) => s.entityTypeId === 1042 && s.categoryId === 41)).toBe(false);
  });
  it('hide the robots’ own bookkeeping fields', () => {
    for (const [et, code] of [[2, 'UF_CRM_AUTO_WON_RAN'], [1042, 'UF_CRM_9_DORM_INV_SENT'], [1046, 'UF_CRM_11_INTERVIEW_REMIND'], [1046, 'UF_CRM_11_KR_NUM_ITEM'], [2, 'UF_CRM_1795349329275']] as const) {
      expect(isHiddenField(P.fields[String(et)][code]), code).toBe(true);
    }
    expect(isHiddenField(P.fields['1042'].UF_CRM_9_KR_NUMBER)).toBe(false);
  });
});
