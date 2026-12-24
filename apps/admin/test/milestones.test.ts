// Milestones on the home screen's wins (the API's /admin/v1/crm/cheer uses the same rules from shared/).
import { describe, it, expect } from 'vitest';
import { milestoneOf, shortSchool, timeZoneFor, todayForRecord, todayForTeam } from '../shared/milestones';

describe('milestones', () => {
  it('knows the big stages', () => {
    expect(milestoneOf('C9:WON')).toBe('contract');
    expect(milestoneOf('DT1046_31:SUCCESS')).toBe('visa');
    expect(milestoneOf('DT1042_41:SUCCESS')).toBe('departed');
    expect(milestoneOf('C9:EXECUTING')).toBeNull();
  });
  it('shortens school names but keeps the ones that would read as a place', () => {
    expect(shortSchool('Gachon University')).toBe('Gachon');
    expect(shortSchool('Korea University')).toBe('Korea University');
  });
  it('Seoul teams live on Seoul time', () => {
    expect(timeZoneFor('d2kr')).toBe('Asia/Seoul');
    expect(timeZoneFor('d4mn')).toBe('Asia/Ulaanbaatar');
  });
  it('today is the local day, not the UTC one', () => {
    const at = new Date('2026-12-31T15:30:00Z'); // 00:30 on 1 January in Seoul, 23:30 on 31 December in Ulaanbaatar
    expect(todayForTeam('d2kr', at)).toBe('2027-01-01');
    expect(todayForTeam('d4mn', at)).toBe('2026-12-31');
    expect(todayForTeam('d4mn', new Date('2026-12-31T16:30:00Z'))).toBe('2027-01-01'); // 00:30 in Ulaanbaatar
    expect(todayForRecord({ entityTypeId: 2, categoryId: 9 }, at)).toBe('2027-01-01');
    expect(todayForRecord({ entityTypeId: 1050, categoryId: 27 }, at)).toBe('2027-01-01');
    expect(todayForRecord({ entityTypeId: 2, categoryId: 7 }, at)).toBe('2026-12-31');
  });
});
