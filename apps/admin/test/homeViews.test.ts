// One home page per person: what it opens on, and what else they may look at from it (components/HomeTop.tsx).
import { describe, expect, it } from 'vitest';
import { homePath, homeViews } from '../web/components/HomeTop';
import type { Me } from '../web/lib';
import { TEAMS, type Role } from '../shared/teams';

const person = (role: Role, teams: string[], overview = false) => ({ persona: { role, teams, overview }, actual: { role } }) as unknown as Me;
const team = (id: string) => TEAMS.find((t) => t.id === id)!;

describe('home page', () => {
  it('shows a consultant their day, and nothing about the company', () => {
    expect(homeViews(person('staff', ['d2mn']), team('d2mn'))).toEqual(['team']);
    expect(homeViews(person('accountant', ['acc_mn']), team('acc_mn'))).toEqual(['team']);
    expect(homeViews(person('staff', ['cc']), team('cc'))).toEqual(['team']);
  });
  it("shows a manager their team, with their own students one press away, and no company figures", () => {
    expect(homeViews(person('manager', ['d2kr']), team('d2kr'))).toEqual(['team', 'mine']);
    expect(homeViews(person('manager', ['surgalt']), team('surgalt'))).toEqual(['team']);
  });
  it('opens on the company for a director, with the team they picked beside it', () => {
    expect(homeViews(person('admin', []), team('d4mn'))).toEqual(['company', 'team']);
    expect(homeViews(person('admin', []), team('cc'))).toEqual(['company']); // Харилцагч has its own line
  });
  it('gives the company figures to whoever was given them, after their own work', () => {
    expect(homeViews(person('manager', ['mgmt'], true), team('mgmt'))).toEqual(['team', 'company']);
  });
  it('gives nothing to someone without a team', () => {
    expect(homeViews(person('staff', []))).toEqual([]);
  });
  it('names only the views that are not the first', () => {
    expect(homePath('team', ['team', 'mine'])).toBe('/');
    expect(homePath('team', ['company', 'team'])).toBe('/?view=team');
  });
});
