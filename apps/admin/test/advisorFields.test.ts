import type { AdvisorForm } from '@eduline/api';
import { expect, it } from 'vitest';

const field = (code: string) => ({ code, type: 'string', label: code, format: '', options: [] });
const form: AdvisorForm = {
  key: 'school_application', title: 'Application', revision: 1, status: 'requested',
  feedback: '', answers: {}, canReview: false, fields: Array.from({ length: 44 }, (_, i) => field(String(i + 1))),
};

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
