import { describe, expect, it } from 'vitest';
import { lineChanges, movedBy, schoolLines, sectionTitle } from '../web/schoolInfo';
import { schoolInfoEn as w } from '../web/schoolInfoText';
import { whichApplication } from '../web/uni';
import type { UniRow } from '@eduline/api';

describe('a school’s information', () => {
  it('reads as lines, with levels of the same answer together', () => {
    expect(schoolLines(w, 'd2mn', 'visa', { types: { bachelor: 'paper', master: 'evisa', doctor: 'evisa' } })).toEqual([
      { label: 'Visa type · Bachelor', text: 'Paper visa', link: undefined }, { label: 'Visa type · Master, Doctorate', text: 'E-visa', link: undefined },
    ]);
    expect(schoolLines(w, 'd4mn', 'visa', { types: { '*': 'group' } }).map((l) => l.label)).toEqual(['Visa type']);
    expect(schoolLines(w, 'd2', 'steps', { order: ['exam', 'online', 'interview'], interview: { '*': 'no' } }).map((l) => l.text)).toEqual(['Exam → Online application → Interview', 'No']);
    expect(schoolLines(w, 'd2', 'rounds', { pages: [{ id: 'u-x', level: 'grad', intake: '2027', rounds: [{ n: 1, start: '2027-03-02', end: null, closed: true, otherIntake: false }] }] }))
      .toEqual([{ label: 'Master and doctorate · Round 1', text: '2027-03-02 · Closed' }]);
    expect(schoolLines(w, 'd4mn', 'rounds', { rounds: [{ intake: '2027-03', n: 2, dates: { classes: '2027-03-05', documents: '2027-01-05' } }] })[0].text).toBe('Last day for papers: 2027-01-05 · Classes begin: 2027-03-05');
  });
  it('is empty when nobody filled it in', () => {
    for (const s of ['address', 'programs', 'notes', 'steps', 'online', 'visa', 'payment', 'rounds']) {
      expect(schoolLines(w, 'd4mn', s, null)).toEqual([]);
      expect(sectionTitle(w, 'd4mn', s)).toBeTruthy();
    }
  });
  it('shows only what a suggestion changes', () => {
    const was = schoolLines(w, 'all', 'address', { address: 'Seoul', phone: '02-1' });
    const now = schoolLines(w, 'all', 'address', { address: 'Busan', phone: '02-1', office: '국제팀' });
    expect(lineChanges(was, now)).toEqual([{ label: 'Address', was: 'Seoul', now: 'Busan' }, { label: 'Recipient', was: undefined, now: '국제팀' }]);
  });
  it('moves a step by one place', () => {
    expect(movedBy(['online', 'interview', 'exam'], 'exam', -1)).toEqual(['online', 'exam', 'interview']);
    expect(movedBy(['online', 'interview', 'exam'], 'online', -1)).toEqual(['online', 'interview', 'exam']);
  });
});

describe('two applications of a student to one university', () => {
  const row = (key: string, name: string, values: Record<string, string>, school = 'Inha') => ({ key, name, birthDate: '2004-01-01', school, studentId: 0, values } as unknown as UniRow);
  it('are told apart by round and major; a single one needs nothing', () => {
    const rows = [row('1050-1', 'BAT', { round: '1' }), row('1050-2', 'BAT', { round: '2', major: 'Law' }), row('1050-3', 'BAT', { round: '1' }, 'Gachon'), row('1050-4', 'DORJ', { round: '1' })];
    const say = (i: number) => whichApplication(rows, rows[i], { 1: 'Round 1', 2: 'Round 2' });
    expect([say(0), say(1), say(2), say(3)]).toEqual(['Round 1', 'Round 2 · Law', '', '']);
  });
});
