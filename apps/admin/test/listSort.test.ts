import { describe, expect, it } from 'vitest';
import { readSort, sortRows } from '../web/listSort';
import type { Row } from '../web/lib';

const row = (id: number, o: Partial<Row> = {}): Row =>
  ({ key: `1050:${id}`, entityTypeId: 1050, id, title: '', stageId: '', categoryId: 27, assignedById: null, updatedTime: '', contactId: id, values: {}, canEdit: true, ...o });
const ids = (rows: Row[]) => rows.map((r) => r.id);

describe('list sorting', () => {
  const rows = [
    row(1, { movedTime: '2026-12-01T00:00:00Z', title: 'Bat' }),
    row(2, { movedTime: '2026-11-01T00:00:00Z', title: 'anu' }),
    row(3, { title: '' }),
    row(4, { movedTime: '2026-12-10T00:00:00Z', title: 'Dorj' }),
  ];
  it('sorts by date both ways, with rows that have no date last', () => {
    expect(ids(sortRows(rows, 'moved', 'asc'))).toEqual([2, 1, 4, 3]);
    expect(ids(sortRows(rows, 'moved', 'desc'))).toEqual([4, 1, 2, 3]);
  });
  it('sorts names without caring about case, empty names last', () => {
    expect(ids(sortRows(rows, 'name', 'asc'))).toEqual([2, 1, 4, 3]);
    expect(ids(sortRows(rows, 'name', 'desc'))).toEqual([4, 1, 2, 3]);
  });
  it('sorts by school through the university lookup', () => {
    const uni = (r: Row) => (r.id === 3 ? null : { key: String(r.id), name: ['', 'Yonsei', 'Hanyang', '', 'Korea'][r.id] });
    expect(ids(sortRows(rows, 'school', 'asc', uni))).toEqual([2, 4, 1, 3]);
  });
  it('treats a zero amount as no amount', () => {
    const money = [row(1, { opportunity: 0 }), row(2, { opportunity: 500 }), row(3, { opportunity: 100 })];
    expect(ids(sortRows(money, 'amount', 'desc'))).toEqual([2, 3, 1]);
  });
  it('keeps or flips the urgent order', () => {
    expect(ids(sortRows(rows, 'urgent', 'desc'))).toEqual([1, 2, 3, 4]);
    expect(ids(sortRows(rows, 'urgent', 'asc'))).toEqual([4, 3, 2, 1]);
  });
  it('reads the sort from the address, ignoring keys the page does not offer', () => {
    expect(readSort(new URLSearchParams('sort=name&dir=desc'), ['moved', 'name'], ['moved', 'asc'])).toEqual(['name', 'desc']);
    expect(readSort(new URLSearchParams('sort=amount'), ['moved', 'name'], ['moved', 'asc'])).toEqual(['moved', 'asc']);
  });
});
