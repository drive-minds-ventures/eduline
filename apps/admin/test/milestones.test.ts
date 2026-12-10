// Milestones on the home screen's wins (the API's /admin/v1/crm/cheer uses the same rules from shared/).
import { describe, it, expect } from 'vitest';
import { milestoneOf, shortSchool, timeZoneFor } from '../shared/milestones';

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
});
