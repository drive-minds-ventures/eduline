import { describe, expect, it } from 'vitest';
import { weekStats } from '../web/screens/Homes';
import type { Row } from '../web/lib';

const ago = (days: number) => new Date(Date.now() - days * 864e5).toISOString();
const row = (id: number, et: number, contactId: number, over: Partial<Row> = {}): Row =>
  ({ key: `${et}:${id}`, entityTypeId: et, id, title: '', stageId: et === 2 ? 'C7:NEW' : 'DT1046_25:NEW', categoryId: et === 2 ? 7 : 25, assignedById: 10,
    updatedTime: ago(1), createdTime: ago(30), movedTime: ago(30), contactId, canEdit: true, ...over });

describe("the overview's four numbers", () => {
  it('counts students, not records, and waiting only in the deal phase', () => {
    const rows = [
      row(1, 2, 501, { createdTime: ago(2), movedTime: ago(2) }), // new and moved this week
      row(2, 1046, 501, { movedTime: ago(3) }),                    // same student, moved this week
      row(3, 2, 502, { movedTime: ago(10), updatedTime: ago(10) }), // a deal with no move for 10 days
      row(4, 1046, 503, { movedTime: ago(20), updatedTime: ago(20) }), // SPA: not counted as waiting
    ];
    expect(weekStats(rows)).toEqual({ active: 3, fresh: 1, moved: 1, stale: 1 });
    expect(weekStats([])).toEqual({ active: 0, fresh: 0, moved: 0, stale: 0 });
  });
});
