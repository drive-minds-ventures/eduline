import { describe, expect, it } from 'vitest';
import { QUICK, RECONTACT, STAGES, closedAfter, countConds, needsClosed, isColumnSet, isOn, isToggle, setQuick, stageOf, stallCond, stallOf, toggle, withTags } from '../web/sheetPanel';
import { matches, monthKey, monthOf, type WebPreset, type Col, type Ctx } from '../web/sheet';
import type { Row } from '../web/lib';
import type { SheetConfig } from '../shared/presets';

const me = { field: 'ASSIGNED', op: 'is' as const, value: ['me'] };
const P = (id: string, extra: Partial<WebPreset>): WebPreset => ({ id, name: { mn: id, en: id, ko: id }, icon: 'users', dataset: '2', filters: [me], columns: ['PHONE'], kind: 'hand', ...extra });
const mine = P('mine', {});
const lang = P('lang', { columns: ['UF_TOPIK'] });
const unpaid = P('unpaid', { filters: [me, { field: 'STAGE', op: 'is', value: ['C9:EXECUTING', 'C9:INVOICE'] }, { field: 'UF_PAID', op: 'empty' }], columns: ['OPPORTUNITY'], sort: { key: 'DAYS_IN_STAGE', dir: -1 } });
const later = P('later', { filters: [me, { field: 'STAGE', op: 'is', value: ['C9:LOSE'] }], closed: true });
const stale = P('stale', { filters: [me, { field: 'DAYS_IN_STAGE', op: 'gte', value: 7 }] });
const st1 = P('st-1', { kind: 'stage', filters: [{ field: 'STAGE', op: 'is', value: ['C9:NEW'] }], columns: ['PHONE', 'UF_NEED'] });
const st2 = P('st-2', { kind: 'stage', filters: [{ field: 'STAGE', op: 'is', value: ['C9:EXECUTING'] }] });
const spaStage = P('st-9', { kind: 'stage', dataset: '1050', filters: [{ field: 'STAGE', op: 'is', value: ['DT1050_27:NEW'] }] });
const summary = P('report', { view: 'summary', filters: [{ field: 'DAYS_IN_STAGE', op: 'gte', value: 1 }] });
const all = [mine, lang, unpaid, later, stale, st1, st2, spaStage, summary];
const start: SheetConfig = withTags(mine);

describe('sheet panel', () => {
  it('sorts views into column sets and items that add up', () => {
    expect(all.filter(isColumnSet).map((p) => p.id)).toEqual(['mine', 'lang']);
    expect(all.filter(isToggle).map((p) => p.id)).toEqual(['unpaid', 'later', 'stale', 'st-1', 'st-2', 'st-9']);
    expect(stageOf(st1)).toBe('C9:NEW');
    expect(stageOf(unpaid)).toBeNull(); // two stages and a field: a filter of its own, not a stage pick
  });

  it('adds items up and takes each off again', () => {
    let c = toggle(start, unpaid, all)!;
    expect(isOn(c, unpaid)).toBe(true);
    expect(c.columns).toEqual(['PHONE', 'OPPORTUNITY']);
    expect(c.sort).toEqual(unpaid.sort);
    c = toggle(c, stale, all)!;
    expect(isOn(c, unpaid) && isOn(c, stale)).toBe(true);
    c = toggle(c, unpaid, all)!;
    expect(isOn(c, unpaid)).toBe(false);
    expect(isOn(c, stale)).toBe(true);
    expect(c.filters.filter((f) => f.field === 'STAGE')).toEqual([]); // unpaid's own stage filter left with it
    expect(c.filters).toContainEqual(me);
  });

  it('treats picked stages as "any of them", apart from an item\'s own stage filter', () => {
    let c = toggle(start, unpaid, all)!;
    c = toggle(c, st1, all)!;
    c = toggle(c, st2, all)!;
    const picked = c.filters.find((f) => f.from === STAGES)!;
    expect(picked.value).toEqual(['C9:NEW', 'C9:EXECUTING']);
    expect(c.filters.filter((f) => f.from === 'unpaid')).toHaveLength(2);
    expect(c.columns).toContain('UF_NEED');
    c = toggle(c, st1, all)!;
    expect(c.filters.find((f) => f.from === STAGES)!.value).toEqual(['C9:EXECUTING']);
    c = toggle(c, st2, all)!;
    expect(c.filters.some((f) => f.from === STAGES)).toBe(false);
  });

  it('opens an item of another table, or a summary, whole', () => {
    expect(toggle(start, spaStage, all)).toBeNull();
    expect(toggle(start, summary, all)).toBeNull();
    expect(isOn(start, spaStage)).toBe(false);
  });

  it('keeps closed deals in only while an item needs them', () => {
    let c = toggle(start, later, all)!;
    expect(c.closed).toBe(true);
    c = toggle(c, stale, all)!;
    c = toggle(c, later, all)!;
    expect(c.closed).toBe(false);
  });

  it('marks a ready-made view\'s filters so they show as on, but not "only mine"', () => {
    const c = withTags(unpaid);
    expect(isOn(c, unpaid)).toBe(true);
    expect(c.filters.find((f) => f.field === 'ASSIGNED')!.from).toBeUndefined();
    expect(withTags(st1).filters[0].from).toBe(STAGES);
  });

  it('sets one quick filter per field', () => {
    let c = setQuick(start, 'DAYS_IN_STAGE', stallCond('gte7'));
    c = setQuick(c, 'DAYS_IN_STAGE', stallCond('gte14'));
    expect(c.filters.filter((f) => f.from === QUICK)).toEqual([{ field: 'DAYS_IN_STAGE', op: 'gte', value: 14, from: QUICK }]);
    expect(stallOf(c.filters.find((f) => f.from === QUICK))).toBe('gte14');
    c = setQuick(c, 'DAYS_IN_STAGE', stallCond(''));
    expect(c.filters.some((f) => f.from === QUICK)).toBe(false);
    // An item's own days filter is left alone
    c = setQuick(toggle(start, stale, all)!, 'DAYS_IN_STAGE', null);
    expect(isOn(c, stale)).toBe(true);
  });

  it('matches this month and last month, across a year end', () => {
    expect(monthKey(0, new Date(2027, 0, 15))).toBe('2027-01');
    expect(monthKey(-1, new Date(2027, 0, 15))).toBe('2026-12');
    // a date alone is its own month; a date-time is read on the viewer's calendar
    expect(monthOf('2026-11-30')).toBe('2026-11');
    const late = new Date(2026, 10, 30, 23, 30); // 30 Nov, 23:30 local
    expect(monthOf(late.toISOString())).toBe('2026-11');
    expect(monthOf(new Date(2026, 11, 1, 0, 30).toISOString())).toBe('2026-12');
    const col: Col = { key: 'CREATED', label: '', type: 'datetime' };
    const ctx: Ctx = { options: {}, meId: 1 };
    const r = (createdTime?: string) => ({ createdTime } as Row);
    const now = monthKey(0);
    expect(matches(r(`${now}-03T10:00:00+09:00`), { field: 'CREATED', op: 'inMonth', value: 0 }, col, ctx)).toBe(true);
    expect(matches(r(`${now}-03T10:00:00+09:00`), { field: 'CREATED', op: 'inMonth', value: -1 }, col, ctx)).toBe(false);
    expect(matches(r(undefined), { field: 'CREATED', op: 'inMonth', value: 0 }, col, ctx)).toBe(false);
  });
  it('keeps closed deals while something needs them, and when they were switched on by hand', () => {
    const withLater = toggle(start, later, all)!;
    expect(withLater.closed).toBe(true);
    // the contact-again quick filter also needs them, so taking "later" off keeps them
    const both = setQuick(withLater, RECONTACT, { op: 'olderThan', value: 0 });
    expect(needsClosed(both, all)).toBe(true);
    expect(toggle(both, later, all)!.closed).toBe(true);
    expect(toggle(withLater, later, all)!.closed).toBe(false);
    // closed switched on by hand stays when an unrelated filter comes off
    const byHand = { ...toggle(start, stale, all)!, closed: true };
    const off = toggle(byHand, stale, all)!;
    expect(off.closed).toBe(true);
    expect(closedAfter(byHand, { ...byHand, filters: [] }, all)).toBe(true);
  });

  it('starts an item again whole when one of its chips was taken off', () => {
    const c = toggle(start, unpaid, all)!;
    const partial = { ...c, filters: c.filters.filter((f) => !(f.from === 'unpaid' && f.field === 'STAGE')) };
    expect(isOn(partial, unpaid)).toBe(false);
    const again = toggle(partial, unpaid, all)!;
    expect(again.filters.filter((f) => f.from === 'unpaid')).toHaveLength(2);
    expect(isOn(again, unpaid)).toBe(true);
  });
  it('counts each item the way the list would show it, and picked stages add up to the list', () => {
    const rows = [
      { id: 1, stageId: 'C9:NEW', assignedById: 5, movedTime: new Date().toISOString() },
      { id: 2, stageId: 'C9:EXECUTING', assignedById: 5, movedTime: '2020-01-01T00:00:00Z' },
      { id: 3, stageId: 'C9:EXECUTING', assignedById: 6, movedTime: '2020-01-01T00:00:00Z' },
      { id: 4, stageId: 'C9:INVOICE', assignedById: 5, movedTime: '2020-01-01T00:00:00Z' },
    ] as unknown as Row[];
    const ctx = { meId: 5 } as unknown as Ctx;
    const col = (field: string) => ({ key: field, label: field, type: field === 'DAYS_IN_STAGE' ? 'integer' : 'string' }) as Col;
    const count = (conds: ReturnType<typeof countConds>) => conds && rows.filter((r) => conds.every((f) => matches(r, f, col(f.field), ctx))).length;
    const list = (c: SheetConfig) => rows.filter((r) => c.filters.every((f) => matches(r, f, col(f.field), ctx))).length;
    let c = toggle(start, st1, all)!;
    c = toggle(c, st2, all)!;
    // mine (id 5): C9:NEW 1, C9:EXECUTING 1
    expect(count(countConds(c, st1))).toBe(1);
    expect(count(countConds(c, st2))).toBe(1);
    expect(list(c)).toBe(2);
    // with "stuck 7+ days" on too, only the old row in EXECUTING is left, and the counts follow
    c = toggle(c, stale, all)!;
    expect(count(countConds(c, st1))).toBe(0);
    expect(count(countConds(c, st2))).toBe(1);
    expect(list(c)).toBe(1);
    // an item that's on counts the list itself; closed deals not loaded give no count
    expect(count(countConds(c, stale))).toBe(1);
    expect(countConds(c, later)).toBeNull();
  });
});
