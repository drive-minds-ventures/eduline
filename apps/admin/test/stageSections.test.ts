import { describe, expect, it } from 'vitest';
import { stageSections } from '../web/stageSections';
import { SNAPSHOT } from '../shared/snapshot';
import type { Row } from '../web/lib';

const row = (id: number, et: number, categoryId: number, stageId: string): Row =>
  ({ key: `${et}:${id}`, entityTypeId: et, id, title: '', stageId, categoryId, assignedById: null, updatedTime: '', contactId: id, canEdit: true });

describe('students in sections by stage', () => {
  const journey = ['deal', '1046:25', '1046:31'];
  const pipe = SNAPSHOT.pipelines.find((p) => p.entityTypeId === 1046 && p.categoryId === 25)!;
  const [s1, s2] = [...pipe.stages].sort((a, b) => a.sort - b.sort).map((s) => s.id);

  it('orders sections by the team journey, then stage order, and keeps the rows in the order given', () => {
    const rows = [row(1, 1046, 25, s2), row(2, 2, 7, 'C7:NEW'), row(3, 1046, 25, s1), row(4, 1046, 25, s2)];
    const out = stageSections(rows, SNAPSHOT, journey);
    expect(out.map((x) => x.id)).toEqual(['C7:NEW', s1, s2]);
    expect(out.map((x) => x.rows.map((r) => r.id))).toEqual([[2], [3], [1, 4]]);
    expect(out[1].name).toBeTruthy();
    expect(out[1].pipeline).not.toBe(out[0].pipeline);
  });

  it('counts every student once and puts unknown pipelines last', () => {
    const rows = [row(5, 9999, 1, 'DT9999_1:NEW'), row(6, 1046, 25, s1)];
    const out = stageSections(rows, SNAPSHOT, journey);
    expect(out.map((x) => x.id)).toEqual([s1, 'DT9999_1:NEW']);
    expect(out.reduce((n, x) => n + x.rows.length, 0)).toBe(2);
    expect(stageSections([], SNAPSHOT, journey)).toEqual([]);
  });
});
