// The home screen's warm bits: this week's wins and the gentle "you helped N students" count.
import { describe, it, expect, beforeAll } from 'vitest';
import { app } from '../worker/index';
import { FakeBitrix, DEMO_STAFF } from '../worker/bitrix/fake';
import { useTestPortal } from '../worker/bitrix/client';
import { makeEnv, H } from './helpers';
import { TEAMS, type Role } from '../shared/teams';
import { milestoneOf, shortSchool, timeZoneFor } from '../shared/milestones';
import type { Env } from '../worker/env';

let env: Env;
beforeAll(() => {
  env = makeEnv();
  useTestPortal(new FakeBitrix());
});
const req = (path: string, init: RequestInit = {}) => app.request(`http://localhost${path}`, init, env);

async function as(team: string, role: Role, bitrixUserId: number) {
  const set = await req('/api/admin/view-as', { method: 'POST', headers: H, body: JSON.stringify({ teams: [team], role, bitrixUserId, label: `${team} ${role}` }) });
  return (set.headers.get('set-cookie') || '').split(';')[0];
}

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

describe('/api/cheer', () => {
  const people = TEAMS.flatMap((t) => DEMO_STAFF.filter((u) => u.team === t.id).map((u) => ({ team: t, user: u })));

  it.each(people.map((p) => [`${p.team.id} ${p.user.role} ${p.user.name}`, p] as const))('%s sees this week\'s wins', async (_, p) => {
    const cookie = await as(p.team.id, p.user.role as Role, p.user.id);
    const r = await req(`/api/cheer?team=${p.team.id}`, { headers: { cookie } });
    expect(r.status).toBe(200);
    const body = await r.json() as any;
    expect(body.wins.length).toBeGreaterThan(0);
    for (const w of body.wins) {
      expect(w.first).toMatch(/\S/);
      expect(Date.now() - Date.parse(w.at)).toBeLessThanOrEqual(7 * 864e5);
      expect(Object.keys(w).sort()).toEqual(['at', 'dest', 'first', 'key', 'milestone', 'mine', 'school']);
    }
    // Consultants count their own students; it is never someone else's number
    if (p.team.workspace === 'consultant') {
      expect(body.helped.scope).toBe(p.user.role === 'manager' ? 'team' : 'me');
      expect(body.helped.count).toBeGreaterThan(0);
    }
  });

  it('shows a mix of milestones with university names', async () => {
    const cookie = await as('d4mn', 'staff', 11);
    const body = await (await req('/api/cheer?team=d4mn', { headers: { cookie } })).json() as any;
    const kinds = new Set(body.wins.map((w: any) => w.milestone));
    expect(kinds.has('visa')).toBe(true);
    expect(kinds.has('departed')).toBe(true);
    expect(body.wins.some((w: any) => w.school)).toBe(true);
    // The first few on screen are a mix, not all contracts
    expect(new Set(body.wins.slice(0, 6).map((w: any) => w.milestone)).size).toBeGreaterThan(1);
  });

  it('Сургалт wins carry no Korean flag', async () => {
    const cookie = await as('surgalt', 'staff', 41);
    const body = await (await req('/api/cheer?team=surgalt', { headers: { cookie } })).json() as any;
    expect(body.wins.every((w: any) => w.dest === 'MN')).toBe(true);
  });

  it('counts stage moves a person made here, for teams without students of their own', async () => {
    const e = makeEnv({ DEV_EMAIL: 'acc@example.com' });
    await e.DB.prepare(`INSERT INTO staff (email, name, teams, role, bitrix_user_id) VALUES ('acc@example.com', 'Acc', 'acc_mn', 'accountant', 51)`).run();
    await e.DB.prepare(`INSERT INTO audit_log (actor_email, actor_name, action, entity_type_id, item_id) VALUES ('acc@example.com', 'Acc', 'stage', 2, 5), ('acc@example.com', 'Acc', 'stage', 2, 5), ('acc@example.com', 'Acc', 'stage', 2, 6)`).run();
    const body = await (await app.request('http://localhost/api/cheer?team=acc_mn', {}, e)).json() as any;
    expect(body.helped).toEqual({ count: 2, scope: 'me' });
  });
});
