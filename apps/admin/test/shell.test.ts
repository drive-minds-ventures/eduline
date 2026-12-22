// The person's own sidebar, shortcuts, quiet hours, replies and fun things: the rules behind them.
import { describe, expect, it } from 'vitest';
import { inOrder, move, toSave } from '../web/shell/order';
import { cleanKeys, comboOf, comboParts, goodCombo, withKey } from '../web/shell/keys';
import { allowedPlace, pinKind, placeOf, safePlace } from '../web/shell/places';
import { cleanRanges, isQuiet } from '../web/shell/quiet';
import { cleanReplies, fillReply } from '../web/shell/replies';
import { liveMood, untilTime } from '../web/shell/mood';
import { arrange, isHead, sumCounts } from '../web/shell/items';
import { faceOf, goodAvatar } from '../web/shell/faces';
import { GARDEN_FULL, growth } from '../web/shell/Garden';
import { sendsNow } from '../web/shell/ChatTools';
import { oneEmoji } from '../web/shell/icons';
import { isDone } from '../web/celebrate';
import type { NavPrefs } from '../web/prefs/nav';

describe('own order', () => {
  const usual = ['home', 'students', 'calendar', 'files', 'settings'];
  it('is the usual one without a saved order', () => {
    for (const saved of [undefined, null, 'x', [], [1, 2], ['gone']]) expect(inOrder(usual, saved)).toEqual(usual);
  });
  it('skips unknown and double ids, and puts new ones after their usual neighbour', () => {
    expect(inOrder(usual, ['settings', 'gone', 'files', 'home', 'files'])).toEqual(['settings', 'files', 'home', 'students', 'calendar']);
    expect(inOrder(['new', ...usual], [...usual].reverse())[0]).toBe('new');
  });
  it('keeps the place of buttons that another team has', () => {
    expect(toSave(['students', 'home'], ['home', 'flow-deal', 'students'])).toEqual(['students', 'home', 'flow-deal']);
  });
  it('moves within the list only', () => {
    expect(move(['a', 'b', 'c'], 0, 2)).toEqual(['b', 'c', 'a']);
    expect(move(['a', 'b'], 0, -1)).toEqual(['a', 'b']);
  });
});

describe('sidebar', () => {
  const icon = (() => null) as never;
  const item = (id: string, count?: number) => ({ id, to: `/${id}`, label: id.toUpperCase(), hint: id, icon, count });
  const usual = [item('home'), item('kt', 2), { id: 'h:1', head: true as const, label: '' }, item('app', 3), item('settings', 1)];
  const go = (nav: unknown) => arrange(usual, nav as NavPrefs);
  it('is unchanged without settings', () => {
    const a = go({});
    expect(a.shown.map((x) => x.id)).toEqual(['home', 'kt', 'h:1', 'app', 'settings']);
    expect(a.more).toEqual([]);
  });
  it('puts hidden buttons under More with their counts, and never Settings', () => {
    const a = go({ hidden: ['kt', 'app', 'settings', 'nope'] });
    expect(a.shown.filter((x) => !isHead(x)).map((x) => x.id)).toEqual(['home', 'settings']);
    expect(a.more.map((x) => x.id)).toEqual(['kt', 'app']);
    expect(sumCounts(a.more)).toBe(5);
  });
  it('never shows a button the person may not open', () => {
    expect(go({ order: ['finance', 'app'], looks: { finance: { name: 'Money' } } }).items.map((x) => x.id)).not.toContain('finance');
  });
  it('uses own names and headings, and survives nonsense', () => {
    const a = go({ looks: { kt: { name: '  Phones ' } }, heads: [{ id: 'h:u1', name: 'Mine' }, { id: 'kt', name: 'bad' }, null], order: ['h:u1', 'home'] });
    expect(a.list.find((x) => x.id === 'kt')!.label).toBe('Phones');
    expect(a.list[0]).toMatchObject({ id: 'h:u1', label: 'Mine', own: true });
    expect(go({ looks: 5, heads: 'x', order: {}, hidden: 1, folded: null }).shown).toHaveLength(5);
  });
});

describe('shortcuts', () => {
  const press = (code: string, more = {}) => ({ code, altKey: false, ctrlKey: false, metaKey: false, shiftKey: false, ...more });
  it('knows G then a key, and Alt with a key', () => {
    expect(comboOf(press('KeyS'), true)).toBe('g KeyS');
    expect(comboOf(press('KeyS'), false)).toBeNull();
    expect(comboOf(press('Digit1', { altKey: true }), false)).toBe('alt+Digit1');
    expect(comboParts('alt+Digit1')).toEqual(['Alt', '1']);
  });
  it("leaves the browser's own keys alone", () => {
    expect(comboOf(press('KeyT', { ctrlKey: true }), true)).toBeNull();
    expect(goodCombo('alt+KeyF')).toBe(false);
    expect(goodCombo('KeyA')).toBe(false);
  });
  it('gives a page one shortcut and a shortcut one page', () => {
    expect(withKey({ 'g KeyS': '/students', 'g KeyC': '/calendar' }, 'g KeyC', '/students')).toEqual({ 'g KeyC': '/students' });
    expect(withKey({ 'g KeyS': '/students' }, null, '/students')).toEqual({});
  });
  it('drops anything that is not a page', () => {
    expect(cleanKeys({ 'g KeyS': '/students', 'g KeyX': 'https://x.y', bad: '/files', 'g KeyY': 5 })).toEqual({ 'g KeyS': '/students' });
    expect(cleanKeys(['x'])).toEqual({});
  });
});

describe('places', () => {
  const items = [{ to: '/' }, { to: '/students' }, { to: '/finance' }];
  it('opens only pages in the sidebar', () => {
    expect(allowedPlace('/finance/reports', items)).toBe(true);
    expect(allowedPlace('/students', items)).toBe(true);
    expect(allowedPlace('/kt', items)).toBe(false);
    expect(allowedPlace('/financex', items)).toBe(false);
  });
  it('never a student, a search or another website', () => {
    for (const p of ['/r/2/101', '/search?q=bat', '/students?r=2/101', '//evil.example', 'https://evil.example', '/\\evil.example', '', undefined]) expect(safePlace(p)).toBe(false);
  });
  it('leaves the open card out of the address', () => {
    expect(placeOf({ pathname: '/sheet', search: '?view=3&r=2/101' })).toBe('/sheet?view=3');
    expect([pinKind('/r/2/1'), pinKind('/sheet?view=3'), pinKind('/finance/reports'), pinKind('/files')]).toEqual(['student', 'view', 'report', 'page']);
  });
});

describe('quiet hours', () => {
  const at = (day: number, h: number, m = 0) => new Date(2026, 1, 1 + day, h, m); // 1 Feb 2026 is a Sunday
  const night = [{ from: '22:00', to: '08:00', days: [5] }];
  it('Friday night lasts until Saturday morning', () => {
    expect(isQuiet(night, at(5, 21, 59))).toBe(false);
    expect(isQuiet(night, at(5, 22))).toBe(true);
    expect(isQuiet(night, at(6, 7, 59))).toBe(true);
    expect(isQuiet(night, at(6, 8))).toBe(false);
    expect(isQuiet(night, at(5, 7))).toBe(false);
  });
  it('daytime, all day, and nothing', () => {
    expect(isQuiet([{ from: '12:00', to: '13:00', days: [1] }], at(1, 12, 30))).toBe(true);
    expect(isQuiet([{ from: '12:00', to: '13:00', days: [1] }], at(2, 12, 30))).toBe(false);
    expect(isQuiet([{ from: '00:00', to: '00:00', days: [0] }], at(0, 15))).toBe(true);
    expect(isQuiet(undefined, at(0, 15))).toBe(false);
  });
  it('ignores broken ranges', () => expect(cleanRanges([null, { from: '25:00', to: '08:00' }, { from: '9', to: '10' }, 'x'])).toEqual([]));
});

describe('chat', () => {
  it('puts the name in a reply, or closes the gap', () => {
    expect(fillReply('Hi {name}! {name}?', 'Bat')).toBe('Hi Bat! Bat?');
    expect(fillReply('Hello, {name}!', undefined)).toBe('Hello!');
    expect(cleanReplies([{ id: 'a', text: 'x' }, { id: 1, text: 'y' }, null])).toEqual([{ id: 'a', text: 'x' }]);
  });
  it('Enter sends, or the other way round', () => {
    const k = (shiftKey = false, ctrlKey = false) => ({ shiftKey, ctrlKey, metaKey: false });
    expect([sendsNow(k(), true), sendsNow(k(true), true)]).toEqual([true, false]);
    expect([sendsNow(k(), false), sendsNow(k(true), false), sendsNow(k(false, true), false)]).toEqual([false, true, true]);
  });
});

describe('status and picture', () => {
  it('a status ends on time', () => {
    const now = new Date(2026, 1, 2, 12);
    const m = { emoji: '🍜', text: 'Lunch', until: untilTime('m30', now) };
    expect(liveMood(m, now.getTime() + 29 * 6e4)).toBe(m);
    expect(liveMood(m, now.getTime() + 31 * 6e4)).toBeNull();
    expect(untilTime('keep', now)).toBeUndefined();
    expect(new Date(untilTime('today', now)!).getDate()).toBe(2);
    expect(liveMood({ emoji: '', text: '' })).toBeNull();
  });
  it('shows only pictures it knows', () => {
    expect(goodAvatar({ kind: 'face', value: 'fox' })).toBeTruthy();
    for (const a of [null, 5, { kind: 'face', value: 'constructor' }, { kind: 'photo', value: 'https://x.y/z.png' }, { kind: 'emoji', value: 'abc' }]) expect(goodAvatar(a)).toBeNull();
    expect(oneEmoji('🦊🐼')).toBe('🐼'); // the one just typed replaces the one before
  });
  it("a name two colleagues share shows nobody's face", () => {
    const f = (accountId: string, name: string, bitrixUserId?: number) => ({ accountId, name, bitrixUserId }) as never;
    const all = [f('a', 'Bat Bold', 7), f('b', 'Bat Bold'), f('c', 'Saraa')];
    expect(faceOf(all, true, 'Bat Bold')).toBeUndefined();
    expect(faceOf(all, true, 'Saraa')).toBe(all[2]);
    expect(faceOf(all, 7, 'x')).toBe(all[0]);
  });
});

describe('garden', () => {
  const total = (n: number) => growth(n).reduce((a, b) => a + b, 0);
  it('one step for each finished task, up to a full garden', () => {
    expect([total(0), total(1), total(37), total(GARDEN_FULL), total(9999), total(-4), total(NaN)]).toEqual([0, 1, 37, GARDEN_FULL, GARDEN_FULL, 0, 0]);
  });
  it('grows on finished work only', () => {
    expect(['/api/todos/12/done', '/api/record/2/101/stage', '/api/flow/deal/5/fee-paid'].every(isDone)).toBe(true);
    expect(['/api/todos', '/api/record/2/101', '/api/app/conversations/1/messages'].some(isDone)).toBe(false);
  });
});
