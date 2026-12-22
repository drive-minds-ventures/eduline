import { describe, expect, it } from 'vitest';
import { SNAPSHOT } from '../shared/snapshot';
import { pipelineOf } from '../shared/portal';
import { colInfo, groupOf, groupOn, groupable, matches, pickCond, pickList, pickOp, pickedOf, type Col, type Ctx } from '../web/sheet';
import type { Row } from '../web/lib';

const cols = { LANG: 'en', STAGE: 'Stage', ASSIGNED: 'Responsible', CREATED: 'Created' };
const ctx: Ctx = { portal: SNAPSHOT, users: [{ id: 5, name: 'Bat' }, { id: 6, name: 'Saraa' }] as Ctx['users'], options: {}, meId: 5, universityOf: (r) => (r.id === 1 ? { key: 'a', name: 'Alpha' } : null) as ReturnType<NonNullable<Ctx['universityOf']>> };
const stages = pipelineOf(SNAPSHOT, 2, 9)!.stages;
const row = (id: number, x: Partial<Row>) => ({ key: `2:${id}`, id, entityTypeId: 2, categoryId: 9, stageId: stages[0].id, createdTime: '2026-12-01T10:00:00Z', values: {}, contact: { name: `Student ${id}` }, ...x }) as unknown as Row;
const rows = [
  row(1, { assignedById: 6, stageId: stages[2].id, createdTime: '2026-11-10T03:00:00Z' }),
  row(2, { assignedById: 5, stageId: stages[1].id }),
  row(3, { assignedById: 5 }),
  row(4, {}),
];
const col = (k: string) => colInfo(SNAPSHOT, 2, k, cols);
/** Ticks lines by their label and says which rows are left. */
const tick = (c: Col, ...labels: string[]) => {
  const keys = pickList(rows, c, ctx).filter((p) => labels.includes(p.label)).flatMap((p) => p.keys);
  const cond = pickCond(c, keys)!;
  expect(pickedOf(cond, c, ctx)).toEqual(cond.op === 'empty' ? [''] : cond.op === 'notEmpty' ? ['filled'] : keys);
  return rows.filter((r) => matches(r, cond, c, ctx)).map((r) => r.id);
};

describe('filtering from a column header', () => {
  it('lists the values the rows have, counted, blanks last', () => {
    expect(pickList(rows, col('ASSIGNED'), ctx).map((p) => [p.label, p.n])).toEqual([['Bat', 2], ['Saraa', 1], ['', 1]]);
    expect(pickList(rows, col('STAGE'), ctx).map((p) => p.keys[0])).toEqual([stages[0].id, stages[1].id, stages[2].id]);
    expect(pickList(rows, col('CREATED'), ctx).map((p) => [p.label, p.n])).toEqual([['2026.12', 3], ['2026.11', 1]]);
  });

  it('keeps the ticked rows, blank included', () => {
    expect(tick(col('ASSIGNED'), 'Bat')).toEqual([2, 3]);
    expect(tick(col('ASSIGNED'), 'Saraa', '')).toEqual([1, 4]);
    expect(tick(col('CREATED'), '2026.11')).toEqual([1]);
    expect(tick(col('SCHOOL'), 'Alpha')).toEqual([1]);
    expect(tick(col('SCHOOL'), '')).toEqual([2, 3, 4]);
    expect(tick(col('NAME'), 'Student 2')).toEqual([2]);
    expect(tick(col('COMMENTS'), '')).toEqual([1, 2, 3, 4]);
  });

  it('is no filter with nothing ticked, and keeps a ticked value no row has any more', () => {
    expect(pickCond(col('ASSIGNED'), [])).toBeNull();
    expect(pickCond(col('COMMENTS'), ['', 'filled'])).toBeNull();
    expect(pickList(rows.slice(0, 1), col('ASSIGNED'), ctx, ['5']).map((p) => [p.label, p.n])).toEqual([['Bat', 0], ['Saraa', 1]]);
  });

  it('shows "only mine" as the person\'s own name ticked', () => {
    expect(pickedOf({ field: 'ASSIGNED', op: 'is', value: ['me'] }, col('ASSIGNED'), ctx)).toEqual(['5']);
  });

  it('has one line for list values that read the same', () => {
    const c: Col = { key: 'UF_X', label: 'X', type: 'enumeration', def: { label: 'X', type: 'enumeration', multiple: true, mandatory: false, items: [{ id: '1', value: 'Yes' }, { id: '2', value: 'Yes' }, { id: '3', value: 'No' }] } as Col['def'] };
    const list = pickList([row(1, { values: { UF_X: ['1', '2'] } }), row(2, { values: { UF_X: ['3'] } })], c, ctx);
    expect(list.map((p) => [p.label, p.n, p.keys])).toEqual([['Yes', 1, ['1', '2']], ['No', 1, ['3']]]);
    expect(pickOp(c)).toBe('is');
  });
});

describe('grouping', () => {
  it('puts dates under their month unless asked for days', () => {
    expect(groupOn(col('CREATED'))).toEqual({ groupBy: 'CREATED', groupMonth: true });
    expect(groupOf(rows[0], col('CREATED'), ctx, true)).toBe('2026.11');
    expect(groupOf(rows[0], col('CREATED'), ctx)).toBe('2026-11-10');
    expect(groupOn(col('ASSIGNED'))).toEqual({ groupBy: 'ASSIGNED', groupMonth: undefined });
    expect(groupOn()).toEqual({ groupBy: undefined, groupMonth: undefined });
    expect(groupOf(rows[3], col('ASSIGNED'), ctx)).toBe('-');
  });
  it('offers people, stages and schools, not names or phone numbers', () => {
    expect(['ASSIGNED', 'STAGE', 'SCHOOL', 'CREATED', 'NAME', 'PHONE', 'COMMENTS'].filter((k) => groupable(col(k)))).toEqual(['ASSIGNED', 'STAGE', 'SCHOOL', 'CREATED']);
  });
});
