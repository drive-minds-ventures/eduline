import { describe, expect, it } from 'vitest';
import { cellAt, cellsAt, type Col } from '../web/sheet';
import type { Row } from '../web/lib';

const row = (over: Partial<Row>): Row => ({
  key: 'k', entityTypeId: 1046, id: 1, title: 't', stageId: 'DT1046_25:NEW', categoryId: 25, assignedById: null, updatedTime: '',
  contactId: null, canEdit: true, ...over,
});

describe('which record a sheet cell writes to', () => {
  it('reads the row, the student or the parent deal', () => {
    expect(cellAt(row({}), { key: 'UF_CRM_11_1785659504', label: '', type: 'iblock_element' })).toEqual({ et: 1046, code: 'UF_CRM_11_1785659504', category: 25 });
    expect(cellAt(row({}), { key: 'CONTACT.UF_CRM_X', label: '', type: 'string', contact: true })).toEqual({ et: 3, code: 'UF_CRM_X' });
    const parent: Col = { key: 'PARENT.UF_CRM_1785654620', label: '', type: 'iblock_element', parent: true };
    expect(cellAt(row({ parent: { id: 9, title: '', stageId: 'C7:NEW', values: {} } }), parent)).toEqual({ et: 2, code: 'UF_CRM_1785654620', category: 7 });
    expect(cellAt(row({ parent: { id: 9, title: '', stageId: 'NEW', values: {} } }), parent)).toEqual({ et: 2, code: 'UF_CRM_1785654620', category: 0 });
    expect(cellAt(row({}), parent)).toEqual({ et: 2, code: 'UF_CRM_1785654620', category: undefined });
  });
  it('keeps the pipeline for many rows only when they share it', () => {
    const col: Col = { key: 'UF_CRM_1785654620', label: '', type: 'iblock_element' };
    const deal = (categoryId: number) => row({ entityTypeId: 2, categoryId, stageId: `C${categoryId}:NEW` });
    expect(cellsAt([deal(7), deal(7)], col)).toEqual({ et: 2, code: 'UF_CRM_1785654620', category: 7 });
    expect(cellsAt([deal(7), deal(5)], col)).toEqual({ et: 2, code: 'UF_CRM_1785654620' });
    expect(cellsAt([], col)).toBeUndefined();
  });
});
