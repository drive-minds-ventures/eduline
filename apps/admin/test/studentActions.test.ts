import { describe, expect, it } from 'vitest';
import { TEAMS } from '../shared/teams';
import { documentChecked, materialCards, studentWorkspace } from '../web/studentActions';
import { studentAction } from '../../student/src/features/chat/studentAction';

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
    for (const c of materialCards) {
      const body = c.title + '\n' + c.url;
      expect(studentAction(body, true, 'higher')?.href).toBe(new URL(c.url).pathname);
      expect(studentAction(body, false)).toBeUndefined();
      expect(studentAction(body + '&extra=1', true)).toBeUndefined();
      expect(studentAction(body.replace('eduline.mn', 'example.com'), true)).toBeUndefined();
    }
  });

});

it('only opens a single advisor form link from staff', () => {
  const body = 'Боловсрол\nhttps://student.eduline.mn/advisor-form?key=admission_education';
  expect(studentAction(body, true)?.href).toEqual({ pathname: '/advisor-form', params: { key: 'admission_education' } });
  expect(studentAction(body, false)).toBeUndefined();
  expect(studentAction(body + '&student=other', true)).toBeUndefined();
});

it('routes registration reminders by school choice and retires the worksheet link', () => {
  const key = 'admission_portal_11111111-0000-4444-8888-111111111111';
  const card = 'Бүртгэл\nhttps://student.eduline.mn/advisor-form?key=';
  expect(studentAction(card + key, true)?.href).toEqual({ pathname: '/advisor-form', params: { key } });
  expect(studentAction(card + 'school_application', true)?.href).toBe('/advisor-forms');
  expect(studentAction(card + key + '&extra=1', true)).toBeUndefined();
});

describe('workflow checklists', () => {
  it('only counts positive CRM checkmarks', () => {
    expect(['Y', 1, true, '1', 'N', false, 0, null, '0'].filter(documentChecked)).toEqual(['Y', 1, true, '1']);
  });
});

it.each([
  ['step3/documents', '/documents'],
  ['step3/form', '/advisor-forms'],
  ['advisor-form?key=topik', '/advisor-forms'],
  ['choose', '/choose'],
])('renders historical D2 advisor links as cards: %s', (path, href) => {
  const link = 'https://student.eduline.mn/' + path;
  expect(studentAction(link, true, 'higher')?.href).toBe(href);
  expect(studentAction(link, false, 'higher')).toBeUndefined();
  expect(studentAction(link + '#other', true, 'higher')).toBeUndefined();
});
