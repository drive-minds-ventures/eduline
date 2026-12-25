import { describe, expect, it } from 'vitest';
import { appAccess, ktOutsider } from '../shared/perms';
import { turnOf } from '../shared/turns';
import { minor } from '../web/components/ParentConsent';
import { messageWords } from '../web/messageText';
import { findSteps, officeText, withStep } from '../web/rules/messages';

const step = (stageId: string, label: string, waitingOn: 'us' | 'you') => ({ stageId, label, waitingOn, staffName: `B ${stageId}`, alert: false, ended: false });
const groups = [
  { process: 1042, title: 'Элсэлт', milestone: 'Бүртгэл', steps: [step('A', 'Хураамж төлөх', 'you'), step('B', 'Илгээсэн', 'us')] },
  { process: 1046, title: 'Нисэх', milestone: 'Тийз', steps: [step('C', 'Тийз авах', 'you')] },
] as never;

describe('what the student reads at each step', () => {
  it('keeps only what differs from the default', () => {
    const s = step('A', 'Хураамж төлөх', 'you');
    const one = withStep({}, s, ' Төлбөрөө төлөөрэй ', 'you');
    expect(one).toEqual({ A: { label: 'Төлбөрөө төлөөрэй', waitingOn: '' } });
    expect(withStep(one, s, 'Хураамж төлөх', 'us')).toEqual({ A: { label: '', waitingOn: 'us' } });
    expect(withStep(one, s, 'Хураамж төлөх', 'you')).toEqual({});
  });
  it('finds a step by the default words, the changed words and the part', () => {
    const ids = (q: string, all = {}, changed = false) => findSteps(groups, q, all, changed).flatMap((g) => g.steps.map((s) => s.stageId));
    expect(ids('хураамж')).toEqual(['A']);
    expect(ids('ТИЙЗ')).toEqual(['C']);
    expect(ids('хүлээнэ', { B: { label: 'Хариу хүлээнэ', waitingOn: '' } })).toEqual(['B']);
    expect(ids('', { B: { label: 'x', waitingOn: '' } }, true)).toEqual(['B']);
    expect(ids('байхгүй')).toEqual([]);
  });
  it('staff read the same turn as the student', () => {
    expect(turnOf('DT1042_21:NEW')).toBe('student');
    expect(turnOf('DT1042_21:NEW', { 'DT1042_21:NEW': { label: '', waitingOn: 'us' } })).toBeNull();
    expect(turnOf('X', { X: { label: '', waitingOn: 'them' } })).toBe('answer');
    expect(turnOf('DT1042_21:NEW', { 'DT1042_21:NEW': { label: 'Шинэ үг', waitingOn: '' } })).toBe('student');
  });
});

it('reads working hours in one line', () => {
  const days = messageWords.mn.hours.days;
  expect(officeText({ days: [1, 2, 3, 4, 5], from: '09:00', to: '18:00' }, days)).toBe('Да–Ба · 09:00–18:00');
  expect(officeText({ days: [6, 1], from: '10:00', to: '14:00' }, days)).toBe('Да, Бя · 10:00–14:00');
});

it('is a minor until the 18th birthday', () => {
  const now = new Date(2026, 11, 25, 10);
  expect(minor('2008-12-26', now)).toBe(true);
  expect(minor('2008-12-25', now)).toBe(false);
  expect(minor(null, now)).toBe(false);
});

it("KT's agent is an outsider: no students list in the app section", () => {
  const p = (teams: string[], role: string) => ({ email: 'x@example.com', name: 'x', teams, role, bitrixUserId: null }) as never;
  expect(ktOutsider(p(['kt'], 'staff'))).toBe(true);
  expect(ktOutsider(p(['kt'], 'manager'))).toBe(true);
  expect(ktOutsider(p(['kt'], 'admin'))).toBe(false);
  expect(ktOutsider(p(['kt', 'd2mn'], 'staff'))).toBe(false);
  expect(appAccess(p(['kt'], 'manager')).users).toBe(false);
});

it('says everything in the three languages', () => {
  const keys = (o: object, at = ''): string[] => Object.entries(o).flatMap(([k, v]) => (v && typeof v === 'object' && !Array.isArray(v) ? keys(v, `${at}${k}.`) : [`${at}${k}`])).sort();
  expect(keys(messageWords.en)).toEqual(keys(messageWords.mn));
  expect(keys(messageWords.ko)).toEqual(keys(messageWords.mn));
});
