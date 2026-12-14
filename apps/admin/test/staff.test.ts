import { describe, expect, it } from 'vitest';
import { needsTeam, type StaffRow } from '../web/staff';

const row = (o: Partial<StaffRow>): StaffRow => ({
  id: 'a', email: 'x@example.com', name: 'X', teams: '', role: 'staff', bitrix_user_id: 7, active: 1, lang: 'mn', appRole: 'viewer', ...o,
});

// Who the Staff screen and the sidebar flag: people who can sign in but see an empty page.
describe('needsTeam', () => {
  it('flags a first Bitrix24 sign-in (viewer, staff, no team)', () => expect(needsTeam(row({}))).toBe(true));
  it('flags any non-admin role with no team', () => {
    expect(needsTeam(row({ role: 'manager', appRole: 'consultant' }))).toBe(true);
    expect(needsTeam(row({ role: 'accountant' }))).toBe(true);
  });
  it('flags someone with no e-mail too', () => expect(needsTeam(row({ email: '' }))).toBe(true));
  it('leaves out people in a team', () => expect(needsTeam(row({ teams: 'd2kr' }))).toBe(false));
  it('leaves out the director: an admin in no team sees every team', () => {
    expect(needsTeam(row({ role: 'admin' }))).toBe(false);
    expect(needsTeam(row({ appRole: 'admin' }))).toBe(false);
  });
  it('leaves out people who are switched off', () => expect(needsTeam(row({ active: 0 }))).toBe(false));
  it('ignores empty pieces of the team list', () => expect(needsTeam(row({ teams: ',' }))).toBe(true));
});
