// A person's own home page (web/home): saved layouts are read safely, and nothing that must be seen can go missing.
import { describe, expect, it } from 'vitest';
import { blocksOf, moved, runsOf, standardBlocks, tabsOf, tabWith, type BlockRule } from '../web/home/layout';
import { birthdaysIn, isFlight, monthGrid } from '../web/home/days';
import { holidayOn, isBirthday } from '../web/home/holidays';
import { heroOf } from '../web/home/hero';
import { cleanChecks, cleanNotes, cleanRate, daysBetween } from '../web/home/marks';
import { moversOf } from '../web/home/scenes';
import { numbersOf, STANDARD_NUMBERS } from '../web/home/numbers';

const STANDARD: BlockRule[] = [{ id: 'wins' }, { id: 'today', must: true }, { id: 'stats' }, { id: 'rest' }];
const EXTRA: BlockRule[] = [{ id: 'notes' }, { id: 'view', many: true }];
const ids = (tab: any) => blocksOf(tab, STANDARD, EXTRA).map((p) => p.b);

describe('home page layout', () => {
  it('is the standard page without choices, or with a broken one', () => {
    expect(ids({ id: 'main' })).toEqual(['wins', 'today', 'stats', 'rest']);
    expect(ids({ id: 'main', blocks: 'x' })).toEqual(['wins', 'today', 'stats', 'rest']);
  });
  it('brings back a block that must stay, even when it is marked as taken off', () => {
    expect(ids({ id: 'main', blocks: [{ k: 'stats', b: 'stats' }], off: ['wins', 'today', 'rest'] })).toEqual(['today', 'stats']);
  });
  it('shows a standard block added in a later version where it normally is', () => {
    expect(ids({ id: 'main', blocks: [{ k: 'stats', b: 'stats' }, { k: 'today', b: 'today' }, { k: 'wins', b: 'wins' }] })).toEqual(['stats', 'rest', 'today', 'wins']);
  });
  it('drops unknown and repeated blocks, but allows two spreadsheet views', () => {
    expect(ids({ id: 'a', off: ['wins', 'stats', 'rest'], blocks: [{ k: 'today', b: 'today' }, { k: 'x', b: 'gone' }, { k: 'n', b: 'notes' }, { k: 'n2', b: 'notes' }, { k: 'v1', b: 'view', view: 1 }, { k: 'v2', b: 'view', view: 2 }, null] })).toEqual(['today', 'notes', 'view', 'view']);
  });
  it('saves nothing for the standard order, and what was taken off otherwise', () => {
    expect(tabWith({ id: 'main', blocks: [] }, standardBlocks(STANDARD), STANDARD)).toEqual({ id: 'main' });
    expect(tabWith({ id: 'main' }, [{ k: 'today', b: 'today' }], STANDARD).off).toEqual(['wins', 'stats', 'rest']);
  });
  it('moves, groups and reads tabs', () => {
    expect(moved(['a', 'b', 'c'], 0, 2)).toEqual(['b', 'c', 'a']);
    expect(runsOf([{ k: '1', b: 'today' }, { k: '2', b: 'rest' }, { k: '3', b: 'rest' }, { k: '4', b: 'notes', w: 's' }], (b) => b === 'rest').map((r) => [r.kind, r.items.length])).toEqual([['plain', 1], ['folds', 2], ['grid', 1]]);
    expect(tabsOf(null)).toEqual([{ id: 'main' }]);
    expect(tabsOf([{ id: 'a' }, { id: 'a' }, 3, { id: 'b', name: 'x'.repeat(50) }]).map((t) => t.name?.length)).toEqual([undefined, 30]);
  });
  it('keeps at least the standard numbers', () => {
    expect(numbersOf(undefined)).toEqual(STANDARD_NUMBERS);
    expect(numbersOf(['nope'])).toEqual(STANDARD_NUMBERS);
    expect(numbersOf(['deal', 'deal', 'active'])).toEqual(['deal', 'active']);
  });
});

describe('home page dates', () => {
  it('knows the holidays', () => {
    expect(holidayOn(new Date(2027, 6, 12))).toBe('naadam');
    expect(holidayOn(new Date(2026, 11, 25))).toBe('christmas');
    expect(holidayOn(new Date(2027, 4, 5), '05-05')).toBe('birthday');
    expect(holidayOn(new Date(2027, 4, 5))).toBeNull();
    expect(isBirthday('02-30')).toBe(false);
  });
  it('lists birthdays soonest first across the new year', () => {
    const row = (id: string, b: string) => ({ id, contact: { values: { BIRTHDATE: b } } });
    const got = birthdaysIn([row('a', '2005-01-02'), row('b', '2004-12-30T00:00:00'), row('b', '2004-12-30'), row('c', ''), row('d', '2004-06-01')], '2026-12-28', 7, (r) => r.id);
    expect(got.map((x) => [x.key, x.date, x.days, x.age])).toEqual([['b', '2026-12-30', 2, 22], ['a', '2027-01-02', 5, 22]]);
  });
  it('draws a month from Monday', () => {
    const g = monthGrid('2026-12');
    expect(g[0]).toBeUndefined();
    expect(g[1]).toBe('2026-12-01');
    expect(g).toHaveLength(32);
  });
  it('finds flights and counts days', () => {
    expect(isFlight('X', 'Нислэгийн өдөр цаг')).toBe(true);
    expect(isFlight('X', 'Дотуур байр')).toBe(false);
    expect(daysBetween('2026-12-30', '2027-01-02')).toBe(3);
  });
});

describe('home picture and private marks', () => {
  it('reads any saved value safely', () => {
    const h = heroOf({ place: 'mars', size: 'huge', weather: 5, time: 'noon' } as any, { homePhotos: ['x'], birthday: '99-99' } as any);
    expect(h).toMatchObject({ place: 'seoul', size: 'full', sizeSet: false, weather: 'none', time: 'auto', photos: [], birthday: undefined });
    expect(heroOf({ place: 'photo' }, { photos: ['a'], homePhotos: ['a', 'gone'] }).photos).toEqual(['a']);
  });
  it('moves the usual things until told otherwise', () => {
    expect(moversOf('seoul', { boat: false, train: true })).toMatchObject({ boat: false, birds: true, train: true, fireworks: false });
  });
  it('cleans notes, checks and the rate', () => {
    expect(cleanNotes([{ id: 'a', text: 'x', colour: 'red', date: 'soon' }, 4])).toEqual([{ id: 'a', text: 'x' }]);
    expect(cleanChecks('x')).toEqual([]);
    expect(cleanRate('2,45')).toBe(2.45);
    expect(cleanRate('-1')).toBeUndefined();
  });
});
