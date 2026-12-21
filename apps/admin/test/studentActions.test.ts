import { describe, expect, it } from 'vitest';
import { TEAMS } from '../shared/teams';
import { documentChecked, materialCards, studentWorkspace } from '../web/studentActions';

describe('student card chat', () => {
  it.each(['d2mn', 'd2kr', 'd4mn', 'surgalt'])('limits %s to its own records', id => {
    const team = TEAMS.find(t => t.id === id)!;
    for (const s of team.scopes) expect(studentWorkspace(team, s.entityTypeId, s.categoryId, s.stages?.[0] || '')).toBe(true);
    expect(studentWorkspace(team, 2, 1, '')).toBe(false);
    expect(studentWorkspace(TEAMS.find(t => t.id === 'cc'), 2, 1, '')).toBe(false);
  });
  it('offers exactly the two student destinations in every writable chat', () => {
    expect(materialCards.map(c => c.url)).toEqual(['https://student.eduline.mn/documents', 'https://student.eduline.mn/advisor-forms']);
    expect(materialCards.map(c => c.title)).toEqual(['Материал бөглөх', 'Форм бөглөх']);
  });
});

describe('workflow checklists', () => {
  it('only counts positive CRM checkmarks', () => {
    expect(['Y', 1, true, '1', 'N', false, 0, null, '0'].filter(documentChecked)).toEqual(['Y', 1, true, '1']);
  });
});
