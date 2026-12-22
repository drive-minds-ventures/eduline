import { describe, expect, it } from 'vitest';
import { SHEET_TABS, hasContract, owedOn, signedOn, type DealFacts } from '../shared/sheetTabs';
import { TEAMS } from '../shared/teams';
import { SNAPSHOT } from '../shared/snapshot';
import { pipelineOf } from '../shared/portal';
import { matches, raw, serverColumns, type Col, type Ctx } from '../web/sheet';
import { isToggle } from '../web/sheetPanel';
import type { Row } from '../web/lib';

const deal = (stageId: string, values: Record<string, unknown> = {}, opportunity: unknown = 300000): DealFacts => ({ stageId, createdTime: '2026-12-01T10:00:00+09:00', opportunity, values });
const OK = 'UF_CRM_1795160668496', FEE = 'UF_CRM_1789181770267';

describe('sheet tabs', () => {
  const all = Object.entries(SHEET_TABS).flatMap(([team, tabs]) => tabs.map((t) => ({ team: TEAMS.find((x) => x.id === team)!, t })));

  it('show only fields, stages and pipelines the portal has, in the team\'s own pipelines', () => {
    for (const { team, t } of all) {
      const et = Number(t.dataset);
      const cats = team.scopes.filter((s) => s.entityTypeId === et).map((s) => s.categoryId);
      expect(cats.length, t.id).toBeGreaterThan(0);
      for (const k of [...t.wide, ...t.columns, ...(t.groupBy ? [t.groupBy] : []), ...(t.month ? [t.month] : [])]) {
        const [type, code] = k.startsWith('PARENT.') ? [2, k.slice(7)] : [et, k];
        if (code.startsWith('UF_')) expect(SNAPSHOT.fields[String(type)]?.[code], `${t.id} ${k}`).toBeTruthy();
      }
      const stages = cats.flatMap((c) => pipelineOf(SNAPSHOT, et, c)!.stages.map((s) => s.id));
      for (const f of t.filters.filter((x) => x.field === 'STAGE')) for (const s of f.value as string[]) expect(stages, `${t.id} ${s}`).toContain(s);
      for (const s of t.strike || []) expect(stages, `${t.id} ${s}`).toContain(s);
      for (const f of t.filters.filter((x) => x.field === 'PIPELINE')) for (const p of f.value as string[]) expect(cats).toContain(Number(p.split(':')[1]));
    }
  });

  it('have each column once and are not items of the panel', () => {
    for (const { t } of all) {
      expect(new Set(t.wide).size, t.id).toBe(t.wide.length);
      expect(isToggle({ ...t, kind: 'tab' })).toBe(false);
    }
    expect(new Set(all.map((x) => x.t.id)).size).toBe(all.length);
  });

  it('date a contract by its confirmation, then the fee, then the deal', () => {
    expect(signedOn(deal('C9:WON', { [OK]: '2026-12-05', [FEE]: '2026-12-07' }))).toEqual({ date: '2026-12-05', exact: true });
    expect(signedOn(deal('C9:WON', { [FEE]: '2026-12-07' }))).toEqual({ date: '2026-12-07', exact: false });
    expect(signedOn(deal('C7:WON'))).toEqual({ date: '2026-12-01T10:00:00+09:00', exact: false });
  });

  it('count a contract from the fee stage on, and a failed deal only when its fields show one', () => {
    expect(hasContract(deal('C9:EXECUTING'))).toBe(false);
    for (const s of ['C9:PREPAYMENT_INVOICE', 'C7:EXECUTING', 'C5:PREPAYMENT_INVOICE', 'C5:WON']) expect(hasContract(deal(s)), s).toBe(true);
    // The same stage name means the contract stage in D2 Mongolia
    expect(hasContract(deal('C7:PREPAYMENT_INVOICE'))).toBe(false);
    expect(hasContract(deal('C9:UC_3PNRTD'))).toBe(false);
    expect(hasContract(deal('C9:UC_3PNRTD', { [OK]: '2026-12-05' }))).toBe(true);
  });

  it('work out what is left to pay', () => {
    expect(owedOn(deal('C9:PREPAYMENT_INVOICE'))).toBe(300000);
    expect(owedOn(deal('C9:WON'))).toBe(300000); // confirmed before paying
    expect(owedOn(deal('C9:WON', { [FEE]: '2026-12-07' }))).toBe(0);
    expect(owedOn(deal('C7:WON'))).toBe(0); // Mongolia's accountant confirms once paid
    expect(owedOn(deal('C9:UC_3PNRTD'))).toBe(0);
    expect(owedOn(deal('C7:EXECUTING', {}, 0))).toBe(0);
  });

  it('read the derived columns from a row, ask the server for their fields, and filter by month', () => {
    const r = { entityTypeId: 2, ...deal('C9:PREPAYMENT_INVOICE', { [OK]: '2026-11-30' }), currencyId: 'KRW' } as unknown as Row;
    expect(raw(r, 'OWED')).toBe('300000|KRW');
    expect(serverColumns({ dataset: '2', filters: [], columns: ['SIGNED'] }).columns).toEqual(expect.arrayContaining([OK, FEE]));
    const col: Col = { key: 'SIGNED', label: '', type: 'date' };
    const ctx = { options: {}, meId: null } as Ctx;
    expect(matches(r, { field: 'SIGNED', op: 'month', value: '2026-11' }, col, ctx)).toBe(true);
    expect(matches(r, { field: 'SIGNED', op: 'month', value: '2026-12' }, col, ctx)).toBe(false);
  });
});
