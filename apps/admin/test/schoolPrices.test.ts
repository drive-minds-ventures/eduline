// The school list of Settings → Prices: columns, filters and what a press shows before it is saved.
import { describe, expect, it } from 'vitest';
import type { SchoolPriceLine, SchoolPriceRow, SchoolPriceTable } from '@eduline/api';
import { cellOf, countOn, filterSchools, pressed, sheetSays } from '../web/schoolPrices';

const line = (program: string, price: number, set = true, parts: SchoolPriceLine['parts'] = []): SchoolPriceLine => ({ program, price, set, parts });
const programs = [['717', 'bachelor', 'ug'], ['719', 'master', 'grad'], ['721', 'doctor', 'grad'], ['723', 'college', 'ug'], ['', '', '']].map(([id, degree, level]) => ({ id, name: '', degree, level }));
const row = (key: string, name: string, prices: [number, boolean?][], more: Partial<SchoolPriceRow> = {}): SchoolPriceRow => ({
  key, name, other: false, listed: true, sheetUg: null, sheetGrad: null, updatedBy: null, updatedAt: null, lines: programs.map((p, i) => line(p.id, prices[i][0], prices[i][1])), ...more });
const pack = (id: 'free' | 'low' | 'full', amount: number) => ({ id, amount, name: null, updatedBy: null, updatedAt: '' });
const table: SchoolPriceTable = {
  packages: [pack('free', 0), pack('low', 100000), pack('full', 300000)], programs, missing: 300000, edits: [],
  schools: [
    row('1', 'Hanyang University / ERICA', [[0], [300000], [300000, false], [300000, false], [300000, false]]),
    row('2', 'Soongsil University', [[300000], [0], [300000, false], [300000, false], [300000, false]], { sheetUg: 300000, sheetGrad: 150000 }),
    row('3', 'Odd University', [[250000], [250000], [250000], [250000], [250000]]),
    row('4', 'New University', [[300000, false], [300000, false], [300000, false], [300000, false], [300000, false]]),
    row('5', '', [[300000], [300000], [300000], [300000], [300000]], { other: true }),
  ],
};
const keys = (l: SchoolPriceRow[]) => l.map((s) => s.key).join();

describe('the school list', () => {
  it('shows the main programme and names the ones that cost something else', () => {
    const ug = cellOf(table, table.schools[0], 'ug')!;
    expect([ug.pack, ug.rest.map((l) => l.program)]).toEqual(['free', ['723']]);
    // The doctorate has no price of its own, but a contract charges the same as the master's: nothing to say
    expect(cellOf(table, table.schools[0], 'grad')).toMatchObject({ pack: 'full', rest: [] });
    expect(cellOf(table, table.schools[1], 'grad')!.rest.map((l) => l.program)).toEqual(['721']);
  });
  it('puts an odd amount and a missing price on no package', () => {
    expect(cellOf(table, table.schools[2], 'ug')!.pack).toBeNull();
    expect(cellOf(table, table.schools[3], 'ug')!.pack).toBeNull(); // ₩300,000, but by the rule
    const split = { ...table.schools[0], lines: table.schools[0].lines.map((l) => ({ ...l, parts: [{ choices: [1], price: 0, set: true }, { choices: [2], price: 300000, set: false }] })) };
    expect(cellOf(table, split, 'ug')!.pack).toBeNull();
  });
  it('filters by package in either column, by what needs a look, and by name', () => {
    expect(keys(filterSchools(table, 'free', ''))).toBe('1,2');
    expect(keys(filterSchools(table, 'low', ''))).toBe('');
    expect(keys(filterSchools(table, 'unset', ''))).toBe('4');
    expect(keys(filterSchools(table, 'odd', ''))).toBe('3');
    expect(keys(filterSchools(table, 'mixed', ''))).toBe('1,2');
    expect(keys(filterSchools(table, 'sheet', ''))).toBe('2');
    expect(keys(filterSchools(table, 'all', ' erica  hanyang'))).toBe('1');
    expect(countOn(table, 'full', 'ug')).toBe(1); // "Бусад" is not a school
  });
  it("compares with the team's sheet", () => {
    const s = table.schools[1];
    expect([sheetSays(s, 'ug', cellOf(table, s, 'ug')!), sheetSays(s, 'grad', cellOf(table, s, 'grad')!)]).toEqual([null, 150000]);
  });
  it('shows a press at once, on the pressed programmes only', () => {
    const now = pressed(table, ['1'], { level: 'ug' }, 'low');
    expect(now.schools[0].lines.map((l) => l.price)).toEqual([100000, 300000, 300000, 100000, 300000]);
    expect(now.schools.slice(1)).toEqual(table.schools.slice(1));
    expect(pressed(table, ['4'], { program: '721' }, 'free').schools[3].lines.map((l) => l.set)).toEqual([false, false, true, false, false]);
    expect(pressed(table, ['4'], { level: 'all' }, 'free').schools[3].lines.map((l) => l.set)).toEqual([true, true, true, true, false]);
  });
});
