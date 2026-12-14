import { describe, expect, it } from 'vitest';
import { OTHER_KEY, allUniversityColumns, resolveUniversity, teamRowsQuery, universityColumns, universityKey, universityOptions, type SchoolField } from '../web/university';
import type { Row } from '../web/lib';

const row = (id: number, et: number, values: Record<string, unknown>, contactId = id): Row =>
  ({ key: `${et}:${id}`, entityTypeId: et, id, title: '', stageId: '', categoryId: 27, assignedById: null, updatedTime: '', contactId, values, canEdit: true });

// Two slots of 1050, each with its own list: Korea University is option 5 in one and 12 in the other.
const fields: SchoolField[] = [
  { et: 1050, code: 'UF_CRM_13_1786430297', other: 'UF_CRM_13_1795444548', iblockId: 37 },
  { et: 1050, code: 'UF_CRM_13_1786430324', other: 'UF_CRM_13_1795444548', iblockId: 39 },
];
const names = new Map([
  [37, new Map([['5', 'KOREA UNIVERSITY'], ['9', 'Бусад / Сургуулийн нэр бичих/']])],
  [39, new Map([['12', 'Korea University'], ['3', 'HANYANG UNIVERSITY /ERICA/']])],
]);

describe('university filter', () => {
  it('matches the same school across slot lists by name', () => {
    const a = resolveUniversity(row(1, 1050, { UF_CRM_13_1786430297: '5' }), fields, names);
    const b = resolveUniversity(row(2, 1050, { UF_CRM_13_1786430324: ['12'] }), fields, names);
    expect(a?.key).toBe(b?.key);
    expect(universityKey('Hanyang University (ERICA)')).toBe(universityKey('HANYANG UNIVERSITY /ERICA/'));
  });

  it('uses the typed name for "Бусад", and nothing for deals or empty items', () => {
    expect(resolveUniversity(row(3, 1050, { UF_CRM_13_1786430297: '9', UF_CRM_13_1795444548: 'Sejong University' }), fields, names)?.name).toBe('Sejong University');
    expect(resolveUniversity(row(6, 1050, { UF_CRM_13_1786430297: '9' }), fields, names)?.key).toBe(OTHER_KEY);
    expect(resolveUniversity(row(4, 1050, { UF_CRM_13_1786430297: '' }), fields, names)).toBeNull();
    expect(resolveUniversity(row(5, 2, { UF_CRM_13_1786430297: '5' }), fields, names)).toBeNull();
  });

  it('counts students, not applications', () => {
    const of = (r: Row) => resolveUniversity(r, fields, names);
    const rows = [row(1, 1050, { UF_CRM_13_1786430297: '5' }, 7), row(2, 1050, { UF_CRM_13_1786430297: '5' }, 7), row(3, 1050, { UF_CRM_13_1786430324: '3' }, 8)];
    expect(universityOptions(rows, of, (r) => String(r.contactId)).map((o) => o.n)).toEqual([1, 1]);
  });

  it('asks for every slot field of a university type and none for training', () => {
    expect(universityColumns(1050)).toHaveLength(6);
    expect(universityColumns(1046)).toHaveLength(6);
    expect(universityColumns(1042)).toEqual(['UF_CRM_9_1787655637', 'UF_CRM_9_1795444592']);
    expect(universityColumns(1038)).toEqual([]);
  });
  it('gives the home, the overview and the Students page one shared list query per team', () => {
    expect(teamRowsQuery('c1')).toBe(teamRowsQuery('c1', undefined));
    expect(teamRowsQuery('c1')).toBe(`team=c1&columns=${encodeURIComponent(allUniversityColumns().join(','))}`);
    expect(teamRowsQuery('c1', 7)).toBe(`team=c1&assignedTo=7&columns=${encodeURIComponent(allUniversityColumns().join(','))}`);
  });
});
