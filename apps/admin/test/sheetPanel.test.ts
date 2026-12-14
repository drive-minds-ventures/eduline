import { describe, expect, it } from 'vitest';
import {
  OUTSTANDING, QUICK, RECONTACT, STAGES, STALL_CHOICES, closedAfter, countConds, needsClosed, isColumnSet, isMine, isOn, isToggle, revertTo, rowConds, setQuick, settleView,
  stageOf, stallCond, stallOf, startOf, toggle, viewChanged, withTags, type Active,
} from '../web/sheetPanel';
import { matches, monthKey, monthOf, type Dataset, type WebPreset, type Col, type Ctx } from '../web/sheet';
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
    // "only mine" switched on by hand stays while stages are picked
    let c = toggle(start, st1, all, true)!;
    c = toggle(c, st2, all, true)!;
    // mine (id 5): C9:NEW 1, C9:EXECUTING 1
    expect(count(countConds(c, st1, all, true))).toBe(1);
    expect(count(countConds(c, st2, all, true))).toBe(1);
    expect(list(c)).toBe(2);
    // with "stuck 7+ days" on too, only the old row in EXECUTING is left, and the counts follow
    c = toggle(c, stale, all, true)!;
    expect(count(countConds(c, st1, all, true))).toBe(0);
    expect(count(countConds(c, st2, all, true))).toBe(1);
    expect(list(c)).toBe(1);
    // an item that's on counts the list itself; closed deals not loaded give no count
    expect(count(countConds(c, stale, all, true))).toBe(1);
    expect(countConds(c, later, all, true)).toBeNull();
    // from the start, a stage of the whole team counts the whole team, as it opens
    expect(count(countConds(start, st2, all))).toBe(2);
    expect(count(countConds(start, unpaid, all))).toBe(2); // "Fee not paid" stays mine: rows 2 and 4
  });
});

// ---------- the review fixes
const datasets: Dataset[] = [
  { id: '2', entityTypeId: 2, categoryIds: [9], readOnly: false, phase: 'deal' },
  { id: '1050', entityTypeId: 1050, categoryIds: [27], readOnly: false, phase: 'spa' },
];
const online = P('online', { dataset: '1050', filters: [me, { field: 'STAGE', op: 'is', value: ['S:NEW', 'S:PREP'] }] });
const interview = P('interview', { dataset: '1050', filters: [me, { field: 'STAGE', op: 'is', value: ['S:CLIENT'] }] });
const docs = P('docs', { dataset: '1050', filters: [me, { field: 'STAGE', op: 'is', value: ['S:NEW'] }, { field: 'UF_DOCS', op: 'empty' }] });
const spaNew = P('st-s1', { kind: 'stage', dataset: '1050', filters: [{ field: 'STAGE', op: 'is', value: ['S:NEW'] }] });
const team = P('team', { filters: [{ field: 'STAGE', op: 'is', value: ['C9:NEW'] }], columns: ['ASSIGNED'] }); // like "New enrolments": no "only mine"
const all2 = [...all, online, interview, docs, spaNew, team];
const mineOn = (c: SheetConfig) => c.filters.some(isMine);
const strip = (c: SheetConfig) => c.filters.map(({ from: _f, ...f }) => f); // eslint-disable-line @typescript-eslint/no-unused-vars

describe('only mine follows the item, as opening it did', () => {
  it('opens a team-wide item or stage for the whole team when nothing else is on', () => {
    expect(mineOn(start)).toBe(true);
    expect(mineOn(toggle(start, st1, all2)!)).toBe(false);
    expect(mineOn(toggle(start, team, all2)!)).toBe(false);
    // an item of one's own students keeps it on, and turns it on when it was off
    expect(mineOn(toggle(start, unpaid, all2)!)).toBe(true);
    const teamWide = toggle(start, st1, all2)!;
    expect(mineOn(toggle(teamWide, stale, all2)!)).toBe(true);
  });

  it('keeps what is set once another item is on', () => {
    const own = toggle(start, unpaid, all2)!;
    expect(mineOn(toggle(own, st1, all2)!)).toBe(true);
    expect(mineOn(toggle(own, team, all2)!)).toBe(true);
    const wide = toggle(start, team, all2)!;
    expect(mineOn(toggle(wide, st1, all2)!)).toBe(false);
    // switching items off never changes it
    expect(mineOn(toggle(toggle(own, st1, all2)!, st1, all2)!)).toBe(true);
  });

  it('turning "only mine" on for an item replaces a person picked in the quick filters', () => {
    const person = setQuick({ ...start, filters: [] }, 'ASSIGNED', { op: 'is', value: ['42'] });
    const c = toggle(person, unpaid, all2)!;
    expect(mineOn(c)).toBe(true);
    expect(c.filters.some((f) => f.from === QUICK)).toBe(false);
    // a team-wide item keeps the person
    expect(toggle(person, team, all2)!.filters.some((f) => f.from === QUICK && f.field === 'ASSIGNED')).toBe(true);
  });

  it('leaves it alone where it is fixed', () => {
    expect(mineOn(toggle(start, st1, all2, true)!)).toBe(true);
    expect(mineOn(toggle(start, team, all2, true)!)).toBe(true);
  });

  it('counts each item exactly as switching it on would show it', () => {
    const states = [start, { ...start, filters: [] }, toggle(start, unpaid, all2)!, toggle(start, team, all2)!, toggle(toggle(start, team, all2)!, stale, all2)!,
      setQuick(start, 'DAYS_IN_STAGE', stallCond('gte7')), { ...withTags(online), filters: withTags(online).filters }];
    let checked = 0;
    for (const c of states) {
      const stagePicked = c.filters.some((f) => f.from === STAGES);
      for (const p of all2.filter((x) => isToggle(x) && x.dataset === c.dataset && !x.closed)) {
        if (stageOf(p) && stagePicked) continue; // picked stages count one by one, by design
        const after = isOn(c, p) ? c : toggle(c, p, all2)!;
        expect(strip({ ...c, filters: countConds(c, p, all2)! }), `${p.id}`).toEqual(strip({ ...c, filters: rowConds(after.filters) }));
        checked++;
      }
    }
    expect(checked).toBeGreaterThan(20);
  });
});

describe('items on different stages', () => {
  const rows = [
    { id: 1, stageId: 'S:NEW', assignedById: 5 }, { id: 2, stageId: 'S:PREP', assignedById: 5 },
    { id: 3, stageId: 'S:CLIENT', assignedById: 5 }, { id: 4, stageId: 'S:CLIENT', assignedById: 6 }, { id: 5, stageId: 'S:LATER', assignedById: 5 },
  ] as unknown as Row[];
  const ctx = { meId: 5 } as unknown as Ctx;
  const col = (field: string) => ({ key: field, label: field, type: 'string' }) as Col;
  const list = (c: SheetConfig) => rows.filter((r) => rowConds(c.filters).every((f) => matches(r, f, col(f.field), ctx))).map((r) => r.id);
  const spaStart: SheetConfig = { dataset: '1050', filters: [me], columns: [] };

  it('shows the students of either item, not nothing', () => {
    const c = toggle(toggle(spaStart, online, all2)!, interview, all2)!;
    expect(list(c)).toEqual([1, 2, 3]);
    expect(rowConds(c.filters).filter((f) => f.field === 'STAGE')).toEqual([{ field: 'STAGE', op: 'is', value: ['S:NEW', 'S:PREP', 'S:CLIENT'] }]);
    // and the counts beside them agree with that
    const n = (conds: ReturnType<typeof countConds>) => rows.filter((r) => conds!.every((f) => matches(r, f, col(f.field), ctx))).length;
    expect(n(countConds(toggle(spaStart, online, all2)!, interview, all2))).toBe(3);
  });

  it('still lets a picked stage narrow them', () => {
    let c = toggle(toggle(spaStart, online, all2)!, interview, all2)!;
    c = toggle(c, spaNew, all2)!;
    expect(list(c)).toEqual([1]);
    // and a stage filter added from the toolbar
    expect(list({ ...c, filters: [...c.filters.filter((f) => f.from !== STAGES), { field: 'STAGE', op: 'is', value: ['S:CLIENT'] }] })).toEqual([3]);
  });

  it('leaves a single item, and each item\'s other filters, as they were', () => {
    const one = toggle(spaStart, docs, all2)!;
    expect(rowConds(one.filters)).toBe(one.filters);
    const both = toggle(one, interview, all2)!;
    expect(rowConds(both.filters)).toContainEqual({ field: 'UF_DOCS', op: 'empty', from: 'docs' });
  });
});

describe('days in stage', () => {
  it('has choices that meet at 3 days without overlapping', () => {
    const col = { key: 'DAYS_IN_STAGE', label: '', type: 'integer' } as Col;
    const ctx = { meId: 1 } as unknown as Ctx;
    const recent = stallCond(STALL_CHOICES[1])!, stuck = stallCond(STALL_CHOICES[2])!;
    for (let d = 0; d <= 20; d++) {
      const r = { movedTime: new Date(Date.now() - (d * 24 + 1) * 3600_000).toISOString() } as unknown as Row;
      const a = matches(r, { field: 'DAYS_IN_STAGE', ...recent }, col, ctx), b = matches(r, { field: 'DAYS_IN_STAGE', ...stuck }, col, ctx);
      expect(a !== b, `${d} days`).toBe(true);
      expect(a).toBe(d < 3);
    }
  });
});

describe('the open view', () => {
  const home: Active = { kind: 'preset', id: 'mine' };
  const opts = { quick: true, mine: false };

  it('goes back to the table\'s start with "only mine" as it is', () => {
    expect(startOf('2', all2, datasets, true).active).toEqual({ kind: 'preset', id: 'mine' });
    const wide = startOf('2', all2, datasets, false);
    expect(wide.active).toEqual({ kind: 'all', id: '2' });
    expect(mineOn(wide.cfg)).toBe(false);
    // a table with no column set opens whole, carrying "only mine"
    const spa = startOf('1050', all2, datasets, true);
    expect(spa.active).toEqual({ kind: 'all', id: '1050' });
    expect(mineOn(spa.cfg)).toBe(true);
  });

  it('settles on the one item that is on, or on the start when none is', () => {
    const one = settleView(toggle(start, unpaid, all2)!, home, all2, datasets);
    expect(one.active).toEqual({ kind: 'preset', id: 'unpaid' });
    expect(viewChanged(unpaid, one.cfg, opts)).toBe(false);
    const stage = settleView(toggle(start, st1, all2)!, home, all2, datasets);
    expect(viewChanged(st1, stage.cfg, opts)).toBe(false); // team-wide, like the stage's own view
    const back = settleView(toggle(stage.cfg, st1, all2)!, stage.active, all2, datasets);
    expect(back.active).toEqual({ kind: 'all', id: '2' }); // "only mine" is off, so all rows
    // closed rows switched on by hand stay that way at the start
    const byHand = { ...stage.cfg, closed: true, closedByHand: true };
    const backByHand = settleView(toggle(byHand, st1, all2)!, stage.active, all2, datasets).cfg;
    expect(backByHand.closed && backByHand.closedByHand).toBe(true);
    // a filter added from the toolbar keeps the view
    const hand = { ...start, filters: [...start.filters, { field: 'UF_X', op: 'notEmpty' as const }] };
    expect(settleView(toggle(hand, unpaid, all2)!, home, all2, datasets).active).toEqual(home);
    // a saved view stays the saved view
    const saved: Active = { kind: 'view', id: '7' };
    expect(settleView(toggle(start, unpaid, all2)!, saved, all2, datasets).active).toBe(saved);
  });

  it('does not call quick filters or a fixed "only mine" a change, but does count the toolbar\'s changes', () => {
    const one = settleView(toggle(start, unpaid, all2)!, home, all2, datasets).cfg;
    expect(viewChanged(unpaid, setQuick(one, 'DAYS_IN_STAGE', stallCond('gte7')), opts)).toBe(false);
    expect(viewChanged(unpaid, setQuick(one, 'DAYS_IN_STAGE', stallCond('gte7')), { quick: false, mine: false })).toBe(true); // on a saved view it is
    // contact again brings closed deals in by itself
    const rc = { ...setQuick(one, RECONTACT, { op: 'olderThan', value: 0 }), closed: true };
    expect(viewChanged(unpaid, rc, opts)).toBe(false);
    // and so does "not paid yet", which reverting keeps
    const owed = { ...setQuick(one, OUTSTANDING, { op: 'is', value: ['fee'] }), closed: true };
    expect(viewChanged(unpaid, owed, opts)).toBe(false);
    expect(revertTo(unpaid, { ...owed, columns: ['PHONE'] }, opts).closed).toBe(true);
    // a person picked in the quick filters in place of "only mine"
    const person = setQuick({ ...one, filters: one.filters.filter((f) => !isMine(f)) }, 'ASSIGNED', { op: 'is', value: ['42'] });
    expect(viewChanged(unpaid, person, opts)).toBe(false);
    // "only mine" switched off is a change, unless it's fixed
    const notMine = { ...one, filters: one.filters.filter((f) => !isMine(f)) };
    expect(viewChanged(unpaid, notMine, opts)).toBe(true);
    expect(viewChanged(unpaid, notMine, { quick: true, mine: true })).toBe(false);
    expect(viewChanged(unpaid, { ...one, columns: ['PHONE'] }, opts)).toBe(true);
  });

  it('reverts the toolbar\'s changes and keeps the quick filters', () => {
    const one = settleView(toggle(start, unpaid, all2)!, home, all2, datasets).cfg;
    const changed = { ...setQuick(one, 'DAYS_IN_STAGE', stallCond('gte7')), columns: ['PHONE'] };
    const back = revertTo(unpaid, changed, opts);
    expect(viewChanged(unpaid, back, opts)).toBe(false);
    expect(back.filters.some((f) => f.from === QUICK)).toBe(true);
    expect(isOn(back, unpaid)).toBe(true);
    // a picked person stays in place of "only mine"
    const person = { ...setQuick({ ...one, filters: one.filters.filter((f) => !isMine(f)) }, 'ASSIGNED', { op: 'is', value: ['42'] }), columns: ['PHONE'] };
    const b2 = revertTo(unpaid, person, opts);
    expect(mineOn(b2)).toBe(false);
    expect(b2.filters.some((f) => f.from === QUICK && f.field === 'ASSIGNED')).toBe(true);
  });
});
