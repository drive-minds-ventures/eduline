import { describe, expect, it } from 'vitest';
import { branchDay } from '../web/finance';

describe('the day something happened, for the finance reports', () => {
  it('is the day in the branch, not in UTC', () => {
    expect(branchDay('kr', '2026-11-30T15:00:00Z')).toBe('2026-12-01'); // midnight in Seoul
    expect(branchDay('mn', '2026-11-30T15:00:00Z')).toBe('2026-11-30'); // 23:00 in Ulaanbaatar
    expect(branchDay('mn', '2026-11-30T16:00:00Z')).toBe('2026-12-01');
  });
});
