import { describe, expect, it } from 'vitest';
import {
  buildAttendanceMarksPayload, localeFor, mergeClassSchedule, parseOptionalInt, validateGenerateSessions,
} from '../web/screens/trainingHelpers';
import { toLocalInput } from '../web/lib';

describe('trainingHelpers', () => {
  it('parseOptionalInt allows empty and valid integers in range, rejects decimals and out-of-range', () => {
    expect(parseOptionalInt('', 1, 6)).toEqual({ ok: true, value: null });
    expect(parseOptionalInt('   ', 1, 6)).toEqual({ ok: true, value: null });
    expect(parseOptionalInt('1', 1, 6)).toEqual({ ok: true, value: 1 });
    expect(parseOptionalInt('6', 1, 6)).toEqual({ ok: true, value: 6 });
    expect(parseOptionalInt('0', 1, 6)).toEqual({ ok: false });
    expect(parseOptionalInt('7', 1, 6)).toEqual({ ok: false });
    expect(parseOptionalInt('2.5', 1, 6)).toEqual({ ok: false });
    expect(parseOptionalInt('abc', 1, 6)).toEqual({ ok: false });
  });

  it('buildAttendanceMarksPayload strips reason for present and preserves non-empty reasons otherwise', () => {
    const out = buildAttendanceMarksPayload({
      s1: { mark: 'present', reason: 'stale note' },
      s2: { mark: 'late', reason: 'Bus delayed' },
      s3: { mark: 'absent', reason: '' },
    });
    expect(out).toEqual([
      { accountId: 's1', mark: 'present', reason: null },
      { accountId: 's2', mark: 'late', reason: 'Bus delayed' },
      { accountId: 's3', mark: 'absent', reason: null },
    ]);
  });

  it('mergeClassSchedule preserves unknown keys while updating or deleting days/time/location', () => {
    expect(mergeClassSchedule(
      { roomCode: 'A3', days: 'Mon', time: '10:00' },
      { days: 'Mon, Wed', time: '  ', location: 'Room 302' },
    )).toEqual({ roomCode: 'A3', days: 'Mon, Wed', location: 'Room 302' });
  });

  it('validateGenerateSessions enforces count bounds, weekdays, and time order', () => {
    const base = { startDate: '2027-01-04', weekdays: [1, 3, 5], startTime: '10:00', endTime: '12:00', count: '12' };
    expect(validateGenerateSessions(base)).toBe(true);
    expect(validateGenerateSessions({ ...base, weekdays: [] })).toBe(false);
    expect(validateGenerateSessions({ ...base, endTime: '10:00' })).toBe(false);
    expect(validateGenerateSessions({ ...base, count: '0' })).toBe(false);
    expect(validateGenerateSessions({ ...base, count: '61' })).toBe(false);
    expect(validateGenerateSessions({ ...base, count: '1.5' })).toBe(false);
  });

  it('localeFor maps dashboard language codes to BCP-47 tags', () => {
    expect(localeFor('mn')).toBe('mn-MN');
    expect(localeFor('en')).toBe('en-GB');
    expect(localeFor('ko')).toBe('ko-KR');
  });

  it('toLocalInput handles null, invalid ISO, and formats valid timestamps', () => {
    expect(toLocalInput(null)).toBe('');
    expect(toLocalInput(undefined)).toBe('');
    expect(toLocalInput('not-a-date')).toBe('');
    expect(toLocalInput('2027-01-05T03:04:00.000Z')).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/);
  });
});
