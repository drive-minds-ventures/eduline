import assert from 'node:assert/strict';
import test from 'node:test';

import { mergeRefreshedUser, resolveContractScope } from '../src/features/programs.ts';

function user(overrides = {}) {
  return {
    id: 'u-1',
    firstName: 'Бат',
    phone: '',
    group: 'higher',
    programs: ['higher', 'academy'],
    applyFrom: 'mn',
    degree: 'ba',
    topik: 'Мэдэхгүй',
    journeyStep: 2,
    stepDates: { 1: '12.01' },
    unreadMessages: 0,
    unreadNotifications: false,
    ...overrides,
  };
}

test('resolveContractScope validates explicit scope and falls back cleanly', () => {
  assert.equal(resolveContractScope('training', undefined, 'higher'), 'training');
  assert.equal(resolveContractScope('deal', 'class-1', 'academy'), 'deal');
  assert.equal(resolveContractScope('', 'class-1', 'higher'), 'training');
  assert.equal(resolveContractScope('other', undefined, 'higher'), 'deal');
  assert.equal(resolveContractScope(undefined, undefined, 'academy'), 'training');
  assert.equal(resolveContractScope(undefined, undefined, 'language'), 'deal');
  assert.equal(resolveContractScope(undefined, 'class-1', undefined), 'training');
  assert.equal(resolveContractScope(undefined, undefined, undefined), 'deal');
});

test('mergeRefreshedUser preserves in-flight program switch and journey progress', () => {
  const latest = user({
    group: 'academy',
    journeyStep: 4,
    stepDates: { 1: '12.01', 2: '12.02', 3: '12.03' },
    choice: { kind: 'school', id: 's-1', label: 'Yonsei' },
  });
  const fresh = user({
    group: 'higher',
    programs: ['higher', 'academy'],
    journeyStep: 2,
    stepDates: { 1: '12.01' },
    firstName: 'Шинэ',
  });

  const merged = mergeRefreshedUser(latest, fresh);
  assert.equal(merged.group, 'academy');
  assert.equal(merged.firstName, 'Шинэ');
  assert.equal(merged.journeyStep, 4);
  assert.equal(merged.stepDates[3], '12.03');
  assert.deepEqual(merged.choice, latest.choice);
});

test('mergeRefreshedUser falls back when active program was removed by staff', () => {
  const latest = user({ group: 'academy' });
  const fresh = user({ group: 'language', programs: ['language'] });

  const merged = mergeRefreshedUser(latest, fresh);
  assert.equal(merged.group, 'language');
  assert.deepEqual(merged.programs, ['language']);
});
