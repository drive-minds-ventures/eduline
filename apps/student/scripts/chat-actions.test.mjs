import assert from 'node:assert/strict';
import test from 'node:test';
import { registerHooks } from 'node:module';

import { studentAction } from '../src/features/chat/studentAction.ts';
// Node's test runner doesn't read Expo's @/ path alias.
const hooks = registerHooks({
  resolve(specifier, context, next) {
    if (specifier === '@/lib/known') return { url: new URL('../src/lib/known.ts', import.meta.url).href, shortCircuit: true };
    return next(specifier, context);
  },
});
const { advisorState, formPages, profileAnswers } = await import('../src/features/chat/advisorFields.ts');
hooks.deregister();

test('future advisor statuses remain visible and read-only on older builds', () => {
  for (const status of ['future', 'constructor', '__proto__', null, undefined]) {
    const state = advisorState(status);
    assert.equal(state.label, 'Бусад');
    assert.equal(state.editable, false);
    assert.equal(state.unknown, true);
  }
  assert.equal(advisorState('draft').editable, true);
  assert.equal(advisorState('submitted').editable, false);
  assert.equal(advisorState('approved').unknown, false);
  assert.equal(formPages({ key: 'constructor', fields: [{ code: 'test' }] }, {})[0].fields.length, 1);
});

for (const [team, group] of [['D2 MN', 'higher'], ['D2 KR', 'higher'], ['D4 MN', 'language'], ['Surgalt', 'academy']]) {
  test(team + ' opens advisor requests inside the student app', () => {
    for (const [label, path] of [['Материал бөглөх', '/documents'], ['Форм бөглөх', '/advisor-forms']]) {
      const message = label + '\nhttps://student.eduline.mn' + path;
      assert.equal(studentAction(message, true, group)?.href, path);
      assert.equal(studentAction(message, false, group), undefined);
      assert.equal(studentAction(message + '?redirect=other', true, group), undefined);
    }
  });
}

test('school registration links keep the individual school choice', () => {
  const key = 'admission_portal_338238a4-11d9-4f10-89a3-09201ee58400';
  const action = studentAction('https://student.eduline.mn/advisor-form?key=' + key, true, 'higher');
  assert.deepEqual(action.href, { pathname: '/advisor-form', params: { key } });
});

test('prefill respects edits and hidden questions stay out of the form', () => {
  const form = { key: 'admission_personal', fields: [
    { code: 'email' }, { code: 'birthDate' }, { code: 'examDate', showIf: { code: 'exam', value: 'yes' } },
  ] };
  const answers = { email: ['edited@example.com'], exam: ['No'] };
  assert.deepEqual(profileAnswers(form, answers, { email: 'old@example.com', birthDate: '2000.01.01' }),
    { birthDate: ['2000-01-01'] });
  assert.deepEqual(formPages(form, answers)[0].fields.map(field => field.code), ['email', 'birthDate']);
});

test('advisor form links reject extra parameters, other hosts and student messages', () => {
  const body = 'Боловсрол\nhttps://student.eduline.mn/advisor-form?key=admission_education';
  assert.deepEqual(studentAction(body, true)?.href, { pathname: '/advisor-form', params: { key: 'admission_education' } });
  assert.equal(studentAction(body, false), undefined);
  assert.equal(studentAction(body + '&student=other', true), undefined);
  assert.equal(studentAction(body.replace('eduline.mn', 'example.com'), true), undefined);
});

for (const [path, href] of [
  ['step3/documents', '/documents'],
  ['step3/form', '/advisor-forms'],
  ['advisor-form?key=topik', '/advisor-forms'],
  ['advisor-form?key=school_application', '/advisor-forms'],
  ['choose', '/choose'],
]) {
  test('routes historical D2 link ' + path, () => {
    const link = 'https://student.eduline.mn/' + path;
    assert.equal(studentAction(link, true, 'higher')?.href, href);
    assert.equal(studentAction(link, false, 'higher'), undefined);
    assert.equal(studentAction(link + '#other', true, 'higher'), undefined);
  });
}

test('school page boundaries stay fixed when a conditional answer changes', () => {
  const fields = Array.from({ length: 44 }, (_, i) => ({ code: String(i + 1) }));
  fields[35].showIf = { code: '35', value: 'yes' };
  fields[40].showIf = { code: '35', value: 'no' };
  for (const answer of ['Yes', 'No']) {
    const pages = formPages({ key: 'school_application', fields }, { '35': [answer] });
    assert.deepEqual(pages.map(p => p.fields.length), [10, 9, 8, 7, 9]);
    assert(!pages[4].fields.some(f => f.code === (answer === 'Yes' ? '41' : '36')));
  }
});

test('prefill only uses matching fields and preserves student edits', () => {
  const user = { firstName: 'Test', phone: '99112233', birthDate: '2000.02.29', email: 'test@example.com' };
  const fields = ['нэр', 'имэйл-хаяг', 'төрсөн-он-сар-өдөр', 'утасны-дугаар'].map(code => ({ code }));
  assert.deepEqual(profileAnswers({ key: 'school_application', fields }, { 'имэйл-хаяг': ['edited@example.com'] }, user),
    { 'төрсөн-он-сар-өдөр': ['2000-02-29'] });
  assert.deepEqual(profileAnswers({ key: 'consultation', fields }, {}, user),
    { 'нэр': ['Test'], 'утасны-дугаар': ['99112233'] });
  const admission = { key: 'admission_education', fields: ['highSchool', 'highSchoolYear', 'highSchoolGpa', 'portalPassword'].map(code => ({ code })) };
  assert.deepEqual(profileAnswers(admission, { highSchool: ['Edited'] }, {}, { highSchool: 'Old', gradYear: '2025', gpa: '3.8', portalPassword: 'ignored' }),
    { highSchoolYear: ['2025'], highSchoolGpa: ['3.8'] });
});
