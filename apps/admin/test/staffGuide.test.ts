import { describe, expect, it } from 'vitest';
import { GENERAL, GUIDE, guideLink, guidePartsFor, guideTitle, TEAM_GUIDE } from '../web/staffGuide';
import { TEAMS } from '../shared/teams';

describe('staff guide', () => {
  it('has a part for every team', () => {
    for (const t of TEAMS) expect(GUIDE[TEAM_GUIDE[t.id]], t.id).toBeTruthy();
  });

  it('starts with the general part, then the team, then the managers part for managers', () => {
    expect(guidePartsFor('d4mn', 'staff')).toEqual([GENERAL, 'consultants']);
    expect(guidePartsFor('cc', 'manager')).toEqual([GENERAL, 'customer-center', 'managers']);
    expect(guidePartsFor('mgmt', 'admin')).toEqual([GENERAL, 'managers']);
    expect(guidePartsFor(undefined, 'staff')).toEqual([GENERAL]);
  });

  it("links between parts point at parts that exist", () => {
    for (const [name, md] of Object.entries(GUIDE)) {
      for (const m of md.matchAll(/\]\(([^)]+\.md)\)/g)) expect(guideLink(m[1]), `${name}: ${m[1]}`).toBeTruthy();
    }
    expect(guideLink('https://example.com')).toBeNull();
    expect(guideLink('nowhere.md')).toBeNull();
  });

  it('titles each part by its heading, with no em dash anywhere', () => {
    expect(guideTitle('surgalt')).toBe('Сургалт');
    for (const md of Object.values(GUIDE)) expect(md).not.toContain('—');
  });
});
