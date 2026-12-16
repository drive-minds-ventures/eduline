import type { AdvisorForm } from '@eduline/api';
import { expect, it } from 'vitest';
import { formPages, profileAnswers } from '../../student/src/features/chat/advisorFields';

const field = (code: string) => ({ code, type: 'string', label: code, format: '', options: [] });
const form: AdvisorForm = {
  key: 'school_application', title: 'Application', revision: 1, status: 'requested',
  feedback: '', answers: {}, canReview: false, fields: Array.from({ length: 44 }, (_, i) => field(String(i + 1))),
};

it('keeps school sections stable and excludes the opposite branch from review', () => {
  const fields = [...form.fields];
  fields[35] = { ...field('36'), showIf: { code: '35', value: 'yes' } };
  fields[40] = { ...field('41'), showIf: { code: '35', value: 'no' } };
  for (const answer of ['Yes', 'No']) {
    const pages = formPages({ ...form, fields }, { '35': [answer] });
    expect(pages.map(p => p.fields.length)).toEqual([10, 9, 8, 7, 9]);
    expect(pages[4].fields.map(f => f.code)).not.toContain(answer === 'Yes' ? '41' : '36');
  }
});

it('prefills only matching blank fields without guessing a passport name or local phone', () => {
  const user = { firstName: 'Test', phone: '99112233', birthDate: '2000.02.29', email: 'test@example.com' };
  const fields = ['нэр', 'имэйл-хаяг', 'төрсөн-он-сар-өдөр', 'утасны-дугаар'].map(field);
  expect(profileAnswers({ ...form, fields }, { 'имэйл-хаяг': ['edited@example.com'] }, user))
    .toEqual({ 'төрсөн-он-сар-өдөр': ['2000-02-29'] });
  expect(profileAnswers({ ...form, key: 'consultation', fields }, {}, user))
    .toEqual({ 'нэр': ['Test'], 'утасны-дугаар': ['99112233'] });
});
