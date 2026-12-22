// What a person saves about tables, lists, the calendar and cards: old, broken or unknown values never break a page.
import { describe, expect, it } from 'vitest';
import type { Row } from '../web/lib';
import type { Ctx } from '../web/sheet';
import { cleanTags, clamp, inOrder, place, putKept, step } from '../web/data/clean';
import { cleanRules, daysTo, ruleHit, tintsOf } from '../web/data/rules';
import { cleanLayer, lay, lookOf, noted, openKey, orderViews } from '../web/data/sheetMine';
import { cleanCalendar, outside } from '../web/data/calendarMine';
import { cleanChoice, cleanReports, forNextTime } from '../web/data/Reports';
import { cleanCard } from '../web/data/cardMine';

const id = (x: string) => x;
describe('order', () => {
  it('ignores unknown ids and puts a new item after its usual neighbour', () => {
    expect(inOrder(['a', 'b', 'c', 'd'], ['d', 'gone', 'a'], id)).toEqual(['d', 'a', 'b', 'c']);
    expect(inOrder(['a', 'b'], 'nonsense', id)).toEqual(['a', 'b']);
  });
  it('moves one step or beside another, and never out of the list', () => {
    expect(step(['a', 'b'], 0, -1)).toEqual(['a', 'b']);
    expect(step(['a', 'b'], 0, 1)).toEqual(['b', 'a']);
    expect(place(['a', 'b', 'c'], 'a', 'c', true)).toEqual(['b', 'c', 'a']);
    expect(place(['a', 'b'], 'x', 'a')).toEqual(['a', 'b']);
  });
  it('clamps numbers', () => { expect(clamp(99, 0, 5, 0)).toBe(5); expect(clamp('3', 0, 5, 1)).toBe(1); });
});

describe('remembered choices', () => {
  it('drops the oldest when full, and forgets an empty one', () => {
    let kept: unknown;
    for (let i = 0; i < 5; i++) kept = putKept(kept, `k${i}`, i, 3);
    expect(kept).toEqual({ k2: 2, k3: 3, k4: 4 });
    expect(putKept({ a: 1 }, 'a', undefined)).toBeUndefined();
    expect(putKept({ a: 1 }, 'big', 'x'.repeat(3000))).toEqual({ a: 1 });
  });
  it('labels with a wrong shape are left out', () => {
    expect(cleanTags([{ id: 'a', name: 'VIP', tint: 'red' }, { id: 1 }, null, { id: 'b', name: 'x', tint: '#fff' }]).map((x) => x.id)).not.toContain(1);
  });
});

describe('colour rules', () => {
  const ctx = { meId: 7 } as Ctx;
  const row = (values: Record<string, unknown>, more = {}) => ({ key: '2:1', id: 1, entityTypeId: 2, title: 'Deal', values, assignedById: 7, ...more }) as unknown as Row;
  const col = (key: string, type: string) => ({ key, label: key, type });
  const rule = (op: string, value?: string, scope = 'row') => cleanRules([{ id: 'r', col: 'UF_A', op, value, tint: 'red', scope }])[0];
  it('keeps only whole rules, ten at most', () => {
    expect(cleanRules([{ id: 'a' }, { id: 'b', col: 'X', op: 'contains', value: '', tint: 'red' }, { id: 'c', col: 'X', op: 'empty', tint: 'pink' }])).toEqual([]);
    expect(cleanRules(Array.from({ length: 14 }, (_, i) => ({ id: `${i}`, col: 'X', op: 'empty', tint: 'red' })))).toHaveLength(10);
  });
  it('counts days on dates', () => {
    const now = new Date('2026-03-10T12:00:00');
    expect(daysTo('2026-03-13', now)).toBe(3);
    const d = col('UF_A', 'date');
    expect(ruleHit(rule('within', '7'), row({ UF_A: '2026-03-13' }), d, ctx, now)).toBe(true);
    expect(ruleHit(rule('within', '7'), row({ UF_A: '2026-03-01' }), d, ctx, now)).toBe(false);
    expect(ruleHit(rule('more', '7'), row({ UF_A: '2026-03-01' }), d, ctx, now)).toBe(true);
    expect(ruleHit(rule('more', '7'), row({ UF_A: '' }), d, ctx, now)).toBe(false);
  });
  it('finds empty, text and numbers; the first rule wins', () => {
    expect(ruleHit(rule('empty'), row({ UF_A: '' }), col('UF_A', 'string'), ctx)).toBe(true);
    expect(ruleHit(rule('contains', 'seo'), row({ UF_A: 'Seoul' }), col('UF_A', 'string'), ctx)).toBe(true);
    expect(ruleHit(rule('more', '10'), row({ UF_A: '11' }), col('UF_A', 'integer'), ctx)).toBe(true);
    const list = cleanRules([{ id: '1', col: 'UF_A', op: 'filled', tint: 'green', scope: 'row' }, { id: '2', col: 'UF_A', op: 'filled', tint: 'red', scope: 'row' }, { id: '3', col: 'GONE', op: 'empty', tint: 'blue' }]);
    expect(tintsOf(list, row({ UF_A: 'x' }), new Map([['UF_A', col('UF_A', 'string') as never]]), ctx)).toEqual({ row: 'green' });
  });
});

describe('spreadsheet', () => {
  const cfg = { dataset: 'd', columns: ['A'], filters: [], sort: { key: 'A', dir: 1 as const } };
  it('lays my sort and grouping over a view without touching it', () => {
    const layer = noted({}, { sort: { key: 'B', dir: -1 } })!;
    expect(lay(cfg as never, layer).sort).toEqual({ key: 'B', dir: -1 });
    expect(cfg.sort.key).toBe('A');
    expect(noted(layer, { columns: ['B'] } as never)).toBeNull();
    expect(cleanLayer({ layout: 'huge', sort: { key: 1 } })).toEqual({ layout: undefined, sort: undefined, group: undefined });
  });
  it('a view that is gone opens nothing', () => {
    expect(openKey('view:12', { presets: [], datasets: [], views: [] })).toBeNull();
    expect(openKey('rubbish', { presets: [], datasets: [] })).toBeNull();
  });
  it('orders saved views, the pinned ones first', () => {
    const list = [{ id: 1 }, { id: 2 }, { id: 3 }];
    expect(orderViews(list, { order: [3, 2, 9], top: [2] }).map((x) => x.id)).toEqual([2, 1, 3]);
  });
  it('someone who changed nothing gets the usual grid', () => {
    expect(lookOf({})).toEqual({ stripes: false, lines: 'rows', avatars: true, numbers: true, freeze: 0 });
    expect(lookOf({ freeze: 50, lines: 'dotted' } as never).freeze).toBe(5);
  });
});

describe('calendar', () => {
  it('keeps two hours on screen and drops unknown kinds', () => {
    expect(cleanCalendar(undefined)).toMatchObject({ from: 7, to: 22, sunday: false, hide: [], view: undefined });
    expect(cleanCalendar({ from: 20, to: 8, hide: ['busy', 'x'], view: 'year' })).toMatchObject({ from: 20, to: 22, hide: ['busy'], view: undefined });
  });
  it('counts what falls outside the hours', () => {
    const at = (from: string, to: string, allDay = false) => ({ startsAt: `2026-03-10T${from}:00+08:00`, endsAt: `2026-03-10T${to}:00+08:00`, allDay });
    expect(outside([at('06:00', '07:00'), at('08:30', '09:30'), at('18:00', '19:00'), at('00:00', '01:00', true)], 9, 18, 'Asia/Ulaanbaatar')).toEqual({ before: 1, after: 1 });
  });
});

describe('finance reports', () => {
  it('drops a branch the person lost and a half custom period', () => {
    expect(cleanChoice({ kind: 'cash', period: 'custom', from: '2026-01-01', branch: 'seoul' }, ['ub', 'busan'])).toMatchObject({ kind: 'cash', period: 'last', branch: '' });
    expect(cleanChoice(null, ['ub'])).toMatchObject({ kind: 'ie', period: 'last', branch: 'ub' });
  });
  it('never remembers the dates someone looked at payroll for', () => {
    const c = { kind: 'payroll', period: 'custom', from: '2026-01-01', to: '2026-01-31', branch: '' };
    expect(forNextTime(c)).toMatchObject({ period: 'last', from: undefined, to: undefined });
    expect(forNextTime({ ...c, kind: 'cash' }).from).toBe('2026-01-01');
  });
  it('leaves out broken buttons', () => { expect(cleanReports([{ id: 'a', name: 'A', at: {} }, { id: 2 }, 'x'])).toHaveLength(1); });
});

it('student card: at most eight key fields, unknown ways to open are ignored', () => {
  const c = cleanCard({ open: 'popup', fields: { 'd2kr:2': Array.from({ length: 12 }, (_, i) => `UF_${i}`) } });
  expect(c.open).toBe('narrow');
  expect(c.fieldsFor('d2kr:2')).toHaveLength(8);
  expect(c.fieldsFor('d2mn:2')).toEqual([]);
  expect(c.sections).toBeUndefined();
});
