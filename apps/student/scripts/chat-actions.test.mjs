import assert from 'node:assert/strict';
import test from 'node:test';

import { studentAction } from '../src/features/chat/studentAction.ts';
import { formPages, profileAnswers } from '../src/features/chat/advisorFields.ts';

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
