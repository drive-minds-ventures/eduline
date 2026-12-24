import { describe, expect, it } from 'vitest';
import { SHEET_TABS, hasContract, moneyOn, signedOn, type DealFacts } from '../shared/sheetTabs';
import { TEAMS } from '../shared/teams';
import { SNAPSHOT } from '../shared/snapshot';
import { pipelineOf } from '../shared/portal';
import { BASIC, colInfo, matches, ownCode, raw, serverColumns, teamColumns, text, writableCol, type Col, type Ctx } from '../web/sheet';
import { ownOption } from '../shared/ownFields';
import { isToggle } from '../web/sheetPanel';
import type { Row } from '../web/lib';

const deal = (stageId: string, values: Record<string, unknown> = {}, opportunity: unknown = 300000): DealFacts => ({ stageId, createdTime: '2026-12-01T10:00:00+09:00', opportunity, values });
const OK = 'UF_CRM_1795160668496', FEE = 'UF_CRM_1789181770267';

const owed = (d: DealFacts) => moneyOn(d).owed;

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
    expect(owed(deal('C9:PREPAYMENT_INVOICE'))).toBe(300000);
    expect(owed(deal('C9:WON'))).toBe(300000); // confirmed before paying
    expect(owed(deal('C9:WON', { [FEE]: '2026-12-07' }))).toBe(0);
    expect(owed(deal('C7:WON'))).toBe(0); // Mongolia's accountant confirms once paid
    expect(owed(deal('C9:UC_3PNRTD'))).toBe(0);
    expect(owed(deal('C7:EXECUTING', {}, 0))).toBe(0);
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

  it('show the contract number our app gave, and nothing for a contract made elsewhere', () => {
    const r = { key: '2:1', entityTypeId: 2, id: 1, contractCode: 'D2KR2709-000001' } as Row;
    expect(raw(r, 'CONTRACT_NO')).toBe('D2KR2709-000001');
    expect(raw({ ...r, contractCode: undefined }, 'CONTRACT_NO')).toBeNull();
  });

  it('count the exam fees and the payments the team writes down', () => {
    const own = { OWN_EXAM_FEE_1: '150000', OWN_EXAM_FEE_2: '120000', OWN_PAY_1_SUM: '300000', OWN_PAY_2_SUM: '100000' };
    expect(moneyOn({ ...deal('C9:PREPAYMENT_INVOICE'), own })).toEqual({ exams: 270000, due: 570000, received: 400000, owed: 170000 });
    // Nothing written: our fee is in once it is confirmed, the exam fees are still to come
    expect(moneyOn({ ...deal('C9:WON', { [FEE]: '2026-12-07' }), own: { OWN_EXAM_FEE_1: '150000' } })).toEqual({ exams: 150000, due: 450000, received: 300000, owed: 150000 });
    // Paid too much, and a cancelled contract owes nothing
    expect(owed({ ...deal('C7:WON'), own: { OWN_PAY_1_SUM: '350000' } })).toBe(-50000);
    expect(owed({ ...deal('C9:UC_3PNRTD'), own })).toBe(0);
  });

  it('read a university item from its own school slot', () => {
    // Slot 2: the robots leave the first school's fields empty
    const r = { entityTypeId: 1050, id: 5, dealId: 9, values: { UF_CRM_13_1786430297: 0, UF_CRM_13_1786430324: '3702', UF_CRM_13_1789723148: '', UF_CRM_13_1789723156: 'Design' },
      own: { OWN_ROUND_1: '1', OWN_ROUND_2: '3', OWN_EXAM_FEE_2: '90000' } } as unknown as Row;
    expect([raw(r, 'OWN_ROUND'), raw(r, 'OWN_EXAM_FEE'), raw(r, 'MAJOR'), raw(r, 'SCHOOL')]).toEqual(['3', '90000', 'Design', '3702']);
    expect(ownCode(r, 'OWN_ROUND')).toBe('OWN_ROUND_2');
    expect(ownCode({ ...r, values: {} }, 'OWN_ROUND')).toBeNull(); // no school yet: nowhere to keep it
    const ctx = { options: {}, meId: null, universityOf: () => ({ key: 'x', name: 'Inha' }) } as Ctx;
    expect(text(r, colInfo(undefined, 1050, 'SCHOOL', {}), ctx)).toBe('Inha');
    expect(serverColumns({ dataset: '1050', filters: [], columns: ['MAJOR', 'OWN_ROUND'] })).toMatchObject({ own: true, columns: expect.arrayContaining(['UF_CRM_13_1789723156']) });
  });

  it('take pasted options in any language, and leave the check to managers', () => {
    expect(['신입', 'Шилжих', 'transfer', '?'].map((x) => ownOption('OWN_ENTRY', x))).toEqual(['new', 'transfer', 'transfer', undefined]);
    expect([ownOption('OWN_ROUND', '2'), ownOption('OWN_ROUND_4', '4차'), ownOption('OWN_PAY_1_HOW', '계좌이체')]).toEqual(['2', '4', 'bank']);
    const ok = colInfo(undefined, 2, 'OWN_PAY_OK', {});
    expect([writableCol(ok, { manager: true }), writableCol(ok, {})]).toEqual([true, false]);
    expect(writableCol(colInfo(undefined, 2, 'RECEIVED', {}), { manager: true })).toBe(false);
  });

  it('have only columns their table can show', () => {
    for (const { team, t } of all) {
      const et = Number(t.dataset);
      const own = teamColumns({ entityTypeId: et, categoryIds: team.scopes.filter((s) => s.entityTypeId === et).map((s) => s.categoryId) });
      for (const k of t.wide) if (!/^((PARENT|CONTACT)\.)?UF_|^CONTACT\.BIRTHDATE$/.test(k) && ![...BASIC, 'COMMENTS'].includes(k)) expect(own, `${t.id} ${k}`).toContain(k);
    }
  });
});
