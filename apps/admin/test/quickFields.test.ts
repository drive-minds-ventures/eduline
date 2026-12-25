import { describe, expect, it } from 'vitest';
import portalJson from '../shared/portal.generated.json';
import { DUES, INTAKE_FIELDS, PROGRAM_FIELD, dueRule, intakeOk, intakeOptions, owes, quickColumns } from '../web/quickFields';
import { OUTSTANDING, QUICK, closedAfter, needsClosed, setQuick } from '../web/sheetPanel';
import { isHiddenField } from '../shared/fieldmeta';
import { sensitiveGroup } from '../shared/sensitive';
import type { Portal } from '../shared/portal';
import type { Row } from '../web/lib';
import type { SheetConfig } from '../shared/presets';

// The real portal's schema: the field codes and stage IDs below must exist there
const portal = portalJson as unknown as Portal;
const field = (et: number, code: string) => portal.fields[String(et)]?.[code];

const row = (et: number, cat: number, stageId: string, values: Record<string, unknown> = {}, opportunity: number | null = null): Row =>
  ({ key: `${et}-${Math.random()}`, entityTypeId: et, id: 1, title: '', stageId, categoryId: cat, assignedById: 1, updatedTime: '', contactId: null, values, opportunity, canEdit: true });

describe('quick filter fields', () => {
  it('finds every intake, degree and payment field on the portal, under the label it should have', () => {
    for (const [et, f] of Object.entries(INTAKE_FIELDS)) {
      expect(field(Number(et), f.year)).toMatchObject({ type: 'iblock_element', label: 'Элсэлтийн он', iblockId: 47 });
      expect(field(Number(et), f.season)).toMatchObject({ type: 'iblock_element', label: 'Элсэлтийн улирал', iblockId: 49 });
    }
    for (const [et, code] of Object.entries(PROGRAM_FIELD)) expect(field(Number(et), code)?.label).toBe('Элсэн орох хөтөлбөр');
    expect(field(1042, PROGRAM_FIELD[1042])?.items?.map((i) => i.value)).toEqual(['Бакалавр', 'Магистр', 'Доктор', 'Коллеж']);
    for (const d of DUES) {
      const f = field(d.entityTypeId, d.paid)!;
      expect(f, d.id).toBeTruthy();
      expect(f.label, d.id).toMatch(/төлсөн/i);
      if (d.feeType) expect(field(d.entityTypeId, d.feeType)?.label, d.id).toMatch(/төлбөрийн төрөл/i);
    }
  });

  it('only uses fields a consultant may see', () => {
    for (const et of [2, 1042, 1046, 1050]) for (const code of quickColumns(et)) {
      const f = field(et, code)!;
      expect(isHiddenField(f), code).toBe(false);
      expect(sensitiveGroup(code, f.label, f.type), code).toBeNull();
    }
  });

  it('works out each payment rule from the portal: from the payment stage on, lost stages left out', () => {
    const rules = Object.fromEntries(DUES.map((d) => [d.id, dueRule(portal, d)]));
    for (const d of DUES) expect(rules[d.id], d.id).not.toBeNull();
    expect([...rules['kr-fee']!.stages]).toEqual(['C9:PREPAYMENT_INVOICE', 'C9:WON']);
    expect([...rules['kr-tuition']!.stages]).toEqual(['DT1050_27:SUCCESS']);
    expect([...rules['mn-tuition']!.stages]).toEqual(['DT1046_25:UC_N5RWDO', 'DT1046_25:UC_BKCXGD', 'DT1046_25:UC_3V444Z', 'DT1046_25:SUCCESS']);
    expect([...rules['mn-agency']!.stages]).toEqual(['DT1046_31:NEW', 'DT1046_31:UC_N7DNTQ', 'DT1046_31:PREPARATION', 'DT1046_31:UC_1U747V', 'DT1046_31:SUCCESS']);
    expect([...rules['d4-agency']!.stages]).toEqual(['DT1042_21:PREPARATION', 'DT1042_21:UC_DKSYXZ', 'DT1042_21:UC_PPYECO', 'DT1042_21:SUCCESS']);
    // "Paid" is read from the option's name: Төлсөн, Тийм, ТИЙМ
    const name = (et: number, code: string, ids: Set<string> | null) => [...(ids || [])].map((id) => field(et, code)!.items!.find((i) => i.id === id)!.value);
    expect(name(1050, 'UF_CRM_13_1792000384759', rules['kr-tuition']!.yes)).toEqual(['Төлсөн']);
    expect(name(1046, 'UF_CRM_11_1792013597956', rules['mn-tuition']!.yes)).toEqual(['Тийм']);
    expect(name(1042, 'UF_CRM_9_1790883872247', rules['d4-agency']!.yes)).toEqual(['ТИЙМ']);
    expect(rules['kr-fee']!.yes).toBeNull(); // a date
    expect(name(1042, 'UF_CRM_9_1787908663068', rules['d4-agency']!.free)).toEqual(['Голч дүнгийн тэтгэлэг - 0₮', 'Урамшуулал - 0₮']);
    expect(name(1046, 'UF_CRM_11_1792015589588', rules['mn-agency']!.free)).toEqual(['Урамшуулалтай - 0₮']);
  });

  it('offers no rule when the portal lacks its stage or field', () => {
    expect(dueRule(undefined, DUES[0])).toBeNull();
    expect(dueRule(portal, { ...DUES[0], from: 'C9:GONE' })).toBeNull();
    expect(dueRule(portal, { ...DUES[0], paid: 'UF_CRM_GONE' })).toBeNull();
    expect(dueRule(portal, { ...DUES[0], categoryId: 999 })).toBeNull();
    // A list with no option that reads as paid can't tell paid from not paid
    expect(dueRule(portal, { ...DUES[0], paid: 'UF_CRM_1789377157591' })).toBeNull();
  });

  it('tells who still owes', () => {
    const r = (id: string) => dueRule(portal, DUES.find((d) => d.id === id)!)!;
    const fee = r('kr-fee');
    const FEE = 'UF_CRM_1789181770267';
    expect(owes(row(2, 9, 'C9:PREPAYMENT_INVOICE', {}, 330000), fee)).toBe(true);
    expect(owes(row(2, 9, 'C9:WON', {}, 330000), fee)).toBe(true); // confirmed without a fee date
    expect(owes(row(2, 9, 'C9:WON', { [FEE]: '2026-12-03' }, 330000), fee)).toBe(false);
    expect(owes(row(2, 9, 'C9:PREPAYMENT_INVOICE', {}, 0), fee)).toBe(false); // nothing to pay
    expect(owes(row(2, 9, 'C9:PREPAYMENT_INVOICE', {}, null), fee)).toBe(false);
    expect(owes(row(2, 9, 'C9:EXECUTING', {}, 330000), fee)).toBe(false); // before the fee stage
    expect(owes(row(2, 9, 'C9:LOSE', {}, 330000), fee)).toBe(false); // lost
    expect(owes(row(2, 7, 'C9:PREPAYMENT_INVOICE', {}, 330000), fee)).toBe(false); // another pipeline

    const tu = r('mn-tuition');
    const PAID = 'UF_CRM_11_1792013597956';
    const yes = [...tu.yes!][0];
    const no = field(1046, PAID)!.items!.find((i) => i.value === 'Үгүй')!.id;
    expect(owes(row(1046, 25, 'DT1046_25:UC_N5RWDO'), tu)).toBe(true); // not marked
    expect(owes(row(1046, 25, 'DT1046_25:UC_3V444Z', { [PAID]: no }), tu)).toBe(true);
    expect(owes(row(1046, 25, 'DT1046_25:SUCCESS', { [PAID]: yes }), tu)).toBe(false);
    expect(owes(row(1046, 25, 'DT1046_25:SUCCESS', { [PAID]: Number(yes) }), tu)).toBe(false); // a number from the API
    expect(owes(row(1046, 25, 'DT1046_25:UC_1NFBPZ'), tu)).toBe(false); // admitted, not at the tuition stage yet

    const ag = r('d4-agency');
    const TYPE = 'UF_CRM_9_1787908663068';
    const free = [...ag.free][0];
    const paidType = field(1042, TYPE)!.items!.find((i) => i.value.endsWith('1,150,000₮'))!.id;
    expect(owes(row(1042, 21, 'DT1042_21:UC_DKSYXZ', { [TYPE]: paidType }), ag)).toBe(true);
    expect(owes(row(1042, 21, 'DT1042_21:UC_DKSYXZ', { [TYPE]: free }), ag)).toBe(false); // a 0₮ fee
    expect(owes(row(1042, 21, 'DT1042_21:UC_DKSYXZ'), ag)).toBe(true); // no type set yet: still asked to pay
    expect(owes(row(1042, 19, 'DT1042_21:UC_DKSYXZ'), ag)).toBe(false);

    const mnAg = r('mn-agency');
    expect(owes(row(1046, 31, 'DT1046_31:PREPARATION', { UF_CRM_11_1792015603677: '2026-12-01' }), mnAg)).toBe(false);
    expect(owes(row(1046, 31, 'DT1046_31:PREPARATION', { UF_CRM_11_1792015603677: '' }), mnAg)).toBe(true);
  });

  it('matches intakes by year and season, every season, or with a part missing', () => {
    const { year: Y, season: S } = INTAKE_FIELDS[1050];
    const a = row(1050, 27, 'x', { [Y]: '455', [S]: '473' });
    const b = row(1050, 27, 'x', { [Y]: '455', [S]: '477' });
    const c = row(1050, 27, 'x', { [Y]: '455' });
    const d = row(1050, 27, 'x', { [S]: '473' });
    const e = row(1050, 27, 'x', { [Y]: 455, [S]: 473 }); // numbers from the API
    expect([a, b, c, d, e].map((r) => intakeOk(r, '455|473'))).toEqual([true, false, false, false, true]);
    expect([a, b, c, d, e].map((r) => intakeOk(r, '455|*'))).toEqual([true, true, true, false, true]);
    expect([a, b, c, d, e].map((r) => intakeOk(r, '455|'))).toEqual([false, false, true, false, false]);
    expect([a, b, c, d, e].map((r) => intakeOk(r, '|473'))).toEqual([false, false, false, true, false]);
    expect(intakeOk(row(1038, 1, 'x', { [Y]: '455' }), '455|*')).toBe(false); // a table with no intake
    // Deals read their own fields
    expect(intakeOk(row(2, 9, 'x', { [INTAKE_FIELDS[2].year]: '453', [INTAKE_FIELDS[2].season]: '477' }), '453|477')).toBe(true);
  });

  it('lists the intakes in the table, years in order, every season first when there are several', () => {
    const { year: Y, season: S } = INTAKE_FIELDS[1042];
    const names: Record<string, string> = { 453: '2026', 455: '2027', 457: '2028' };
    const rows = [
      row(1042, 19, 'x', { [Y]: '455', [S]: '477' }), row(1042, 19, 'x', { [Y]: '455', [S]: '473' }), row(1042, 19, 'x', { [Y]: '455', [S]: '473' }),
      row(1042, 19, 'x', { [Y]: '453', [S]: '669' }), row(1042, 19, 'x', { [Y]: '457' }), row(1042, 19, 'x', { [S]: '477' }), row(1042, 19, 'x', {}),
    ];
    expect(intakeOptions(rows, (id) => names[id]).map((o) => `${o.key}=${o.n}`)).toEqual(['453|669=1', '455|*=3', '455|473=2', '455|477=1', '457|=1', '|477=1']);
    // Each option's count is what it matches
    for (const o of intakeOptions(rows, (id) => names[id])) expect(rows.filter((r) => intakeOk(r, o.key)).length).toBe(o.n);
  });

  it('asks the server for the fields each table uses', () => {
    expect(quickColumns(2)).toEqual(['UF_CRM_1785654583', 'UF_CRM_1785654620', 'UF_CRM_1785657202', 'UF_CRM_1789181770267']);
    expect(quickColumns(1046)).toEqual(['UF_CRM_11_1785659473', 'UF_CRM_11_1785659504', 'UF_CRM_11_1788612375', 'UF_CRM_11_1792013597956', 'UF_CRM_11_1792015603677', 'UF_CRM_11_1792015589588']);
    expect(quickColumns(1038)).toEqual([]);
    expect(quickColumns(undefined)).toEqual([]);
  });

  it('takes closed rows in while "not paid yet" is on, and lets them go after', () => {
    const base: SheetConfig = { dataset: '2', filters: [], columns: [] };
    const on = { ...setQuick(base, OUTSTANDING, { op: 'is', value: ['kr-fee'] }), closed: true };
    expect(on.filters).toEqual([{ field: OUTSTANDING, op: 'is', value: ['kr-fee'], from: QUICK }]);
    expect(needsClosed(on, [])).toBe(true);
    const off = setQuick(on, OUTSTANDING, null);
    expect(closedAfter(on, off, [])).toBe(false);
    // Closed rows switched on by hand stay on
    const byHand = { ...base, closed: true, closedByHand: true };
    const on2 = setQuick(byHand, OUTSTANDING, { op: 'is', value: ['kr-fee'] });
    expect(closedAfter(on2, setQuick(on2, OUTSTANDING, null), [])).toBe(true);
  });
});
