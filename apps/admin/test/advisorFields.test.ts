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

it('reuses only matching values and preserves student edits', () => {
  const fields = ['highSchool', 'highSchoolYear', 'highSchoolGpa', 'portalPassword'].map(field);
  expect(profileAnswers({ ...form, key: 'admission_education', fields },
    { highSchool: ['Edited'] }, {}, { highSchool: 'Old', gradYear: '2025', gpa: '3.8', portalPassword: 'ignored' }))
    .toEqual({ highSchoolYear: ['2025'], highSchoolGpa: ['3.8'] });
});

import { admissionAdditions, visibleAdmissionFields } from '../web/admissionAnswers';
import { ADMISSIONS } from '../shared/admissions';

it('fills visible blanks only from approved answers that agree, excluding school portal fields', () => {
  const personal = ADMISSIONS.find(s => s.id === 'personal')!;
  const portal = ADMISSIONS.find(s => s.id === 'portal')!;
  const approved: AdvisorForm = { ...form, status: 'approved', canReview: true, answers: {
    'имэйл-хаяг': ['a@example.org'], 'төрсөн-он-сар-өдөр': ['2000-01-01'], 'овог-нэр-солонгосоор-бичих': ['Test'],
  } };
  const own = { ...approved, key: 'admission_personal', answers: { email: ['b@example.org'], nameKorean: ['Test'] } };
  expect(admissionAdditions(personal, [approved, own], key => key === 'birthDate' ? 'edited' : '')).toEqual({ nameKorean: 'Test' });
  expect(admissionAdditions(personal, [{ ...approved, canReview: false }, { ...own, status: 'draft' }], () => '')).toEqual({});
  expect(admissionAdditions(portal, [{ ...approved, key: 'admission_portal', answers: { portalPassword: ['ignored'] } }], () => '')).toEqual({});
});

it('shows only permitted answers and relevant fields', () => {
  const section: AdvisorForm = { ...form, canReview: true, status: 'submitted',
    fields: [field('exam'), { ...field('date'), showIf: { code: 'exam', value: 'yes' } }],
    answers: { exam: ['No'], date: ['2027-01-01'] } };
  expect(visibleAdmissionFields(section).map(row => row.value)).toEqual(['No']);
  expect(visibleAdmissionFields({ ...section, canReview: false })).toEqual([]);
  expect(visibleAdmissionFields({ ...section, status: 'draft' })[0].value).toBeUndefined();
  expect(visibleAdmissionFields({ ...section, answers: { exam: ['Yes'] } })).toHaveLength(2);
});
