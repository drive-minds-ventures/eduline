import { describe, it, expect, beforeEach } from 'vitest';
import { app } from '../worker/index';
import { FakeBitrix } from '../worker/bitrix/fake';
import { useTestPortal } from '../worker/bitrix/client';
import { makeEnv, H } from './helpers';
import type { Env } from '../worker/env';
import { SNAPSHOT } from '../shared/snapshot';
import { requiredAt } from '../shared/portal';

let env: Env;
let portal: FakeBitrix;
const req = (path: string, init: RequestInit = {}, e: Env = env) => app.request(`http://localhost${path}`, init, e);
const json = async (r: Response) => ({ status: r.status, body: await r.json() as any });

beforeEach(() => {
  env = makeEnv();
  portal = new FakeBitrix();
  useTestPortal(portal);
});

const firstDeal = (cat: number) => [...portal.items.get(2)!.values()].find((d) => d.categoryId === cat)!;

describe('sign-in', () => {
  it('refuses everyone when Access is not set up (outside localhost)', async () => {
    const r = await app.request('https://edulineteam.example/api/me', {}, env);
    expect(r.status).toBe(401);
    expect((await r.json() as any).error).toBe('access_not_configured');
  });
  it('refuses people who are not on the staff list', async () => {
    const r = await json(await req('/api/me', {}, makeEnv({ DEV_EMAIL: 'stranger@example.com' })));
    expect(r.status).toBe(403);
    expect(r.body.error).toBe('not_staff');
  });
  it('owners are admins without a staff row', async () => {
    const r = await json(await req('/api/me'));
    expect(r.body.persona.role).toBe('admin');
  });
  it('writes need the dashboard header', async () => {
    const r = await req('/api/record/2/1/stage', { method: 'POST', body: '{}' });
    expect(r.status).toBe(403);
  });
});

describe('stage moves', () => {
  it('asks for the required fields, then moves and logs who did it', async () => {
    const d = firstDeal(9);
    d.stageId = 'C9:UC_2V8BP4';
    let r = await json(await req(`/api/record/2/${d.id}/stage`, { method: 'POST', headers: H, body: JSON.stringify({ stageId: 'C9:EXECUTING' }) }));
    expect(r.status).toBe(422);
    expect(r.body.missing).toHaveLength(5);
    const fields = { UF_CRM_1785406192: '3701', UF_CRM_1785654583: '4701', UF_CRM_1785654620: '4901', UF_CRM_1785657202: '6101', UF_CRM_1790518341559: '2009' };
    r = await json(await req(`/api/record/2/${d.id}/stage`, { method: 'POST', headers: H, body: JSON.stringify({ stageId: 'C9:EXECUTING', fields }) }));
    expect(r.status).toBe(200);
    expect(d.stageId).toBe('C9:EXECUTING');
    expect(r.body.via).toBe('webhook');
    // via webhook → a timeline comment names the person
    expect(portal.comments.at(-1)?.text).toMatch(/^owner via dashboard: /);
    const rec = await json(await req(`/api/record/2/${d.id}`));
    expect(rec.body.log[0].action).toBe('stage');
    expect(rec.body.log[0].actor_email).toBe('owner@example.com');
  });
  it('a school set to "Бусад" needs its name before the deal can move on', async () => {
    const d = firstDeal(9);
    d.stageId = 'C9:UC_2V8BP4';
    const base = { UF_CRM_1785654583: '4701', UF_CRM_1785654620: '4901', UF_CRM_1785657202: '6101', UF_CRM_1790518341559: '2009' };
    // 3707 = "Бусад / Сургуулийн нэр бичих/" in the demo school list
    let r = await json(await req(`/api/record/2/${d.id}/stage`, { method: 'POST', headers: H, body: JSON.stringify({ stageId: 'C9:EXECUTING', fields: { ...base, UF_CRM_1785406192: '3707' } }) }));
    expect(r.status).toBe(422);
    expect(r.body.missing).toEqual(['UF_CRM_1795444427']);
    r = await json(await req(`/api/record/2/${d.id}/stage`, { method: 'POST', headers: H, body: JSON.stringify({ stageId: 'C9:EXECUTING', fields: { ...base, UF_CRM_1785406192: '3707', UF_CRM_1795444427: 'Sogang University' } }) }));
    expect(r.status).toBe(200);
    expect(d.UF_CRM_1795444427).toBe('Sogang University');
  });
  it('rejects a stage from another pipeline', async () => {
    const d = firstDeal(9);
    const r = await json(await req(`/api/record/2/${d.id}/stage`, { method: 'POST', headers: H, body: JSON.stringify({ stageId: 'C7:NEW' }) }));
    expect(r.status).toBe(400);
  });
});

describe('teams and view-as', () => {
  async function viewAs(body: object) {
    const r = await req('/api/admin/view-as', { method: 'POST', headers: H, body: JSON.stringify(body) });
    return (r.headers.get('set-cookie') || '').split(';')[0];
  }
  it('an admin can look at the dashboard as a Korea consultant: own students only', async () => {
    const cookie = await viewAs({ teams: ['d2kr'], role: 'staff', bitrixUserId: 31, label: 'KR' });
    const me = await json(await req('/api/me', { headers: { cookie } }));
    expect(me.body.persona).toMatchObject({ teams: ['d2kr'], role: 'staff', bitrixUserId: 31 });
    const list = await json(await req('/api/records?team=d2kr&entityTypeId=2', { headers: { cookie } }));
    expect(list.body.rows.length).toBeGreaterThan(0);
    expect(list.body.rows.every((r: any) => r.assignedById === 31)).toBe(true);
    const other = [...portal.items.get(2)!.values()].find((d) => d.categoryId === 9 && d.assignedById !== 31)!;
    expect((await req(`/api/record/2/${other.id}`, { headers: { cookie } })).status).toBe(403);
    expect((await req(`/api/record/2/${firstDeal(7).id}`, { headers: { cookie } })).status).toBe(403);
    const ro = await json(await req('/api/records?team=d2kr&entityTypeId=2&readonly=1&categoryIds=7', { headers: { cookie } }));
    expect(ro.body.rows).toEqual([]);
  });
  it('a Korea manager sees the whole team and the Mongolian forms read-only', async () => {
    const cookie = await viewAs({ teams: ['d2kr'], role: 'manager', bitrixUserId: 31, label: 'KR mgr' });
    const list = await json(await req('/api/records?team=d2kr&entityTypeId=2', { headers: { cookie } }));
    expect(list.body.rows.some((r: any) => r.assignedById !== 31)).toBe(true);
    const mn = firstDeal(7);
    const rec = await json(await req(`/api/record/2/${mn.id}`, { headers: { cookie } }));
    expect(rec.body.canEdit).toBe(false);
    const w = await req(`/api/record/2/${mn.id}`, { method: 'PATCH', headers: { ...H, cookie }, body: JSON.stringify({ fields: { COMMENTS: 'x' } }) });
    expect(w.status).toBe(403);
  });
  it('a deal record brings its open-channel chat link', async () => {
    const d = [...portal.items.get(2)!.values()].find((x) => x.id % 2 === 0)!;
    const rec = await json(await req(`/api/record/2/${d.id}`));
    expect(rec.body.chat.url).toMatch(/\/online\/\?IM_DIALOG=chat\d+$/);
  });
  it('staff cannot use view-as even with a forged cookie', async () => {
    const e = makeEnv({ DEV_EMAIL: 'kr@example.com' });
    await e.DB.prepare(`INSERT INTO staff (email, name, teams, role) VALUES ('kr@example.com', 'KR', 'd2kr', 'staff')`).run();
    const cookie = `et_view_as=${encodeURIComponent(JSON.stringify({ teams: ['d4mn'], role: 'admin', label: 'x' }))}`;
    const me = await json(await req('/api/me', { headers: { cookie } }, e));
    expect(me.body.persona).toMatchObject({ teams: ['d2kr'], role: 'staff' });
    expect((await req('/api/admin/staff', { headers: { cookie } }, e)).status).toBe(403);
  });
  it('accountants do not receive immigration fields', async () => {
    const cookie = await viewAs({ teams: ['acc_kr'], role: 'accountant', label: 'acc' });
    const d = firstDeal(9);
    d.stageId = 'C9:PREPAYMENT_INVOICE';
    d.UF_CRM_1792212830688 = '1';
    d.UF_CRM_1782113268 = '5000123';
    const rec = await json(await req(`/api/record/2/${d.id}`, { headers: { cookie } }));
    expect(rec.body.values).not.toHaveProperty('UF_CRM_1792212830688');
    expect(rec.body.values.UF_CRM_1782113268).toBe('5000123');
    expect(rec.body.canEdit).toBe(true);
  });
  it('a consultant cannot move a student where the Bitrix24 trigger never would; a manager can', async () => {
    const d = [...portal.items.get(2)!.values()].find((x) => x.categoryId === 7)!;
    // Everything stage 3 requires is filled in; only the eligibility answer rules the student out
    for (const code of requiredAt(SNAPSHOT, 2, 7, 'C7:UC_5TDJ46')) {
      const f = SNAPSHOT.fields['2'][code];
      d[code] = f?.items?.[0]?.id ?? (f?.type === 'date' ? '2026-01-01' : f?.type === 'boolean' ? 'Y' : '1');
    }
    Object.assign(d, { stageId: 'C7:PREPARATION', assignedById: 31, UF_CRM_1779949846: 161 });
    const body = JSON.stringify({ stageId: 'C7:UC_5TDJ46' });
    const staff = await viewAs({ teams: ['d2mn'], role: 'staff', bitrixUserId: 31, label: 'MN' });
    const r = await json(await req(`/api/record/2/${d.id}/stage`, { method: 'POST', headers: { ...H, cookie: staff }, body }));
    expect(r.status).toBe(403);
    expect(r.body.error).toBe('not_eligible');
    expect(d.stageId).toBe('C7:PREPARATION');
    const mgr = await viewAs({ teams: ['d2mn'], role: 'manager', bitrixUserId: 31, label: 'MN mgr' });
    const ok = await req(`/api/record/2/${d.id}/stage`, { method: 'POST', headers: { ...H, cookie: mgr }, body });
    expect(ok.status).toBe(200);
  });
  it('leaves the contract confirmation to eduline-forms outside demo mode', async () => {
    const d = firstDeal(9);
    d.title = 'Real student';
    const r = await json(await req(`/api/record/2/${d.id}`, { method: 'PATCH', headers: H, body: JSON.stringify({ fields: { UF_CRM_1795160621745: '1' } }) }));
    expect(r.status).toBe(400);
    expect(r.body.error).toBe('bad_fields');
  });
  it('lists only the queue stages for queue teams', async () => {
    const cookie = await viewAs({ teams: ['acc_kr'], role: 'accountant', label: 'acc' });
    firstDeal(9).stageId = 'C9:PREPAYMENT_INVOICE';
    const r = await json(await req('/api/records?team=acc_kr', { headers: { cookie } }));
    expect(new Set(r.body.rows.map((x: any) => x.stageId))).toEqual(new Set(['C9:PREPAYMENT_INVOICE', 'DT1080_71:UC_ACCOUNT']));
  });
  it('splits refunds between the accountants: Seoul service fees to Korea, the rest to Mongolia', async () => {
    const refunds = [...portal.items.get(1080)!.values()].filter((x) => x.categoryId === 71).slice(0, 3);
    expect(refunds.length).toBe(3);
    const [seoul, d2, none] = refunds;
    for (const x of refunds) x.stageId = 'DT1080_71:UC_ACCOUNT';
    seoul.UF_CRM_23_REFUND_TYPE = '2913';
    d2.UF_CRM_23_REFUND_TYPE = '2915';
    none.UF_CRM_23_REFUND_TYPE = '';
    const ids = async (team: string) => {
      const cookie = await viewAs({ teams: [team], role: 'accountant', label: team });
      const r = await json(await req(`/api/records?team=${team}&entityTypeId=1080`, { headers: { cookie } }));
      return { cookie, ids: new Set(r.body.rows.filter((x: any) => x.entityTypeId === 1080).map((x: any) => x.id)) };
    };
    const kr = await ids('acc_kr');
    expect(kr.ids.has(seoul.id)).toBe(true);
    expect(kr.ids.has(d2.id) || kr.ids.has(none.id)).toBe(false);
    const mn = await ids('acc_mn');
    expect(mn.ids.has(seoul.id)).toBe(false);
    expect(mn.ids.has(d2.id) && mn.ids.has(none.id)).toBe(true);
    // Nor can the Korean accountant open or move a Mongolian refund by its id
    expect((await req(`/api/record/1080/${d2.id}`, { headers: { cookie: kr.cookie } })).status).toBe(403);
    expect((await req(`/api/record/1080/${seoul.id}`, { headers: { cookie: kr.cookie } })).status).toBe(200);
  });
});

describe('test students', () => {
  it('creates, auto-fills, moves and cleans up (including robot-made items)', async () => {
    const c = await json(await req('/api/test/records', { method: 'POST', headers: H, body: JSON.stringify({ categoryId: 9 }) }));
    expect(c.status).toBe(200);
    const id = c.body.id;
    expect(String(portal.items.get(2)!.get(id)!.title)).toMatch(/^\[ТЕСТ\]/);
    portal.items.get(2)!.get(id)!.stageId = 'C9:UC_2V8BP4';
    const f = await json(await req(`/api/test/fill/2/${id}`, { method: 'POST', headers: H, body: JSON.stringify({}) }));
    expect(f.body.stageId).toBe('C9:EXECUTING');
    expect(f.body.skipped).toEqual([]);
    const m = await req(`/api/record/2/${id}/stage`, { method: 'POST', headers: H, body: JSON.stringify({ stageId: f.body.stageId, fields: f.body.values }) });
    expect(m.status).toBe(200);
    // a robot made a smart-process item for it
    const child = portal.add(1050, { title: 'robot', categoryId: 27, parentId2: id });
    const list = await json(await req('/api/test/records'));
    expect(list.body[0].children.map((x: any) => x.id)).toContain(child.id);
    const del = await json(await req('/api/test/records', { method: 'DELETE', headers: H }));
    expect(del.body.problems).toEqual([]);
    expect(portal.items.get(2)!.has(id)).toBe(false);
    expect(portal.items.get(1050)!.has(child.id)).toBe(false);
  });
  it('refuses to auto-fill real records', async () => {
    const d = firstDeal(9);
    const r = await req(`/api/test/fill/2/${d.id}`, { method: 'POST', headers: H, body: '{}' });
    expect(r.status).toBe(400);
  });
});

describe('Bitrix24 events', () => {
  it('needs the application token', async () => {
    const body = 'event=ONCRMDEALUPDATE&data%5BFIELDS%5D%5BID%5D=5&auth%5Bapplication_token%5D=';
    expect((await app.request('http://localhost/events', { method: 'POST', body }, makeEnv({ EVENTS_TOKEN: 'abc' }))).status).toBe(403);
    const e = makeEnv({ EVENTS_TOKEN: 'abc' });
    const ok = await app.request('http://localhost/events', { method: 'POST', body: body + 'abc' }, e);
    expect(ok.status).toBe(200);
    expect(await e.DB.prepare('SELECT * FROM record_changes').first()).toMatchObject({ entity_type_id: 2, item_id: 5 });
  });
});

describe('spreadsheet support', () => {
  it('brings parent deal fields onto smart-process rows', async () => {
    // A confirmed Seoul student (only those have university items)
    const deal = [...portal.items.get(2)!.values()].find((d) => d.categoryId === 9 && [...portal.items.get(1050)!.values()].some((x) => x.categoryId === 27 && Number(x.parentId2) === d.id))!;
    deal.UF_CRM_1795152318460 = '2751';
    const r = await json(await req('/api/records?team=d2kr&entityTypeId=1050&categoryIds=27&parentColumns=UF_CRM_1795152318460&columns=UF_CRM_13_1786430297'));
    const row = r.body.rows.find((x: any) => x.parentId2 === deal.id);
    expect(row.parent).toMatchObject({ id: deal.id, values: { UF_CRM_1795152318460: '2751' } });
    expect(row.values).toHaveProperty('UF_CRM_13_1786430297');
    expect(new Set(r.body.rows.map((x: any) => x.categoryId))).toEqual(new Set([27]));
  });

  it('saves personal views; only managers share them with the team', async () => {
    const e = makeEnv({ DEV_EMAIL: 'kr@example.com' });
    await e.DB.prepare(`INSERT INTO staff (email, name, teams, role) VALUES ('kr@example.com', 'KR', 'd2kr', 'staff')`).run();
    const cfg = { dataset: '1050', filters: [{ field: 'STAGE', op: 'is', value: ['DT1050_27:NEW'] }], columns: ['STAGE'] };
    const made = await json(await req('/api/views', { method: 'POST', headers: H, body: JSON.stringify({ team: 'd2kr', name: 'Gachon', config: cfg, shared: true }) }, e));
    expect(made.status).toBe(200);
    const list = await json(await req('/api/views?team=d2kr', {}, e));
    expect(list.body).toHaveLength(1);
    expect(list.body[0]).toMatchObject({ name: 'Gachon', shared: 0, mine: true, config: cfg });
    // someone else can't change it
    const other = makeEnv({ DEV_EMAIL: 'x@example.com' });
    await other.DB.prepare(`INSERT INTO staff (email, name, teams, role) VALUES ('x@example.com', 'X', 'd2kr', 'staff')`).run();
    expect((await req(`/api/views/${made.body.id}`, { method: 'DELETE', headers: H }, other)).status).toBe(403);
    expect((await req(`/api/views/${made.body.id}`, { method: 'DELETE', headers: H }, e)).status).toBe(200);
  });

  it('a manager shares a list with another team: D4 arrivals for the Seoul pick-up service', async () => {
    const e = makeEnv({ DEV_EMAIL: 'd4m@example.com' });
    await e.DB.prepare(`INSERT INTO staff (email, name, teams, role) VALUES ('d4m@example.com', 'D4 mgr', 'd4mn', 'manager'), ('kr@example.com', 'KR', 'd2kr', 'staff')`).run();
    const cfg = { dataset: '1042', filters: [], columns: ['STAGE'] };
    const made = await json(await req('/api/views', { method: 'POST', headers: H, body: JSON.stringify({ team: 'd4mn', name: 'Arrivals', config: cfg, shared: true, audience: ['d2kr', 'nope', 'd4mn'] }) }, e));
    expect(made.status).toBe(200);
    const list = await json(await req('/api/views?team=d2kr', {}, { ...e, DEV_EMAIL: 'kr@example.com' }));
    expect(list.body).toEqual([expect.objectContaining({ name: 'Arrivals', fromTeam: 'd4mn', audience: ['d2kr'], canEdit: false })]);
    // Not shared with the other teams
    const mn = await json(await req('/api/views?team=d2mn', {}, e));
    expect(mn.body.some((v: any) => v.name === 'Arrivals')).toBe(false);
  });

  it("changes the student's own fields (passport name) from a record, nothing else", async () => {
    const d = firstDeal(9);
    const r = await json(await req(`/api/record/2/${d.id}/contact`, { method: 'PATCH', headers: H, body: JSON.stringify({ fields: { LAST_NAME: 'BATBOLD' } }) }));
    expect(r.status).toBe(200);
    expect(portal.contacts.get(Number(d.contactId))!.LAST_NAME).toBe('BATBOLD');
    const bad = await req(`/api/record/2/${d.id}/contact`, { method: 'PATCH', headers: H, body: JSON.stringify({ fields: { PHONE: 'x' } }) });
    expect(bad.status).toBe(400);
  });

  it('lists bring the student\'s own fields, but passport numbers only to teams allowed identity data', async () => {
    const all = await json(await req('/api/records?team=d4mn&entityTypeId=1042&categoryIds=19&contactColumns=LAST_NAME,UF_CRM_1779882735'));
    expect(all.body.rows[0].contact.values).toMatchObject({ LAST_NAME: expect.any(String), UF_CRM_1779882735: expect.stringMatching(/^E\d+/) });
    const e = makeEnv({ DEV_EMAIL: 'acc@example.com' });
    await e.DB.prepare(`INSERT INTO staff (email, name, teams, role) VALUES ('acc@example.com', 'Acc', 'acc_mn', 'accountant')`).run();
    const acc = await json(await req('/api/records?team=acc_mn&entityTypeId=1042&contactColumns=LAST_NAME,UF_CRM_1779882735', {}, e));
    for (const row of acc.body.rows) expect(row.contact?.values || {}).not.toHaveProperty('UF_CRM_1779882735');
  });

  it('adds a note to the timeline and the log', async () => {
    const d = firstDeal(9);
    const r = await json(await req(`/api/record/2/${d.id}/note`, { method: 'POST', headers: H, body: JSON.stringify({ text: 'Called, will send passport tomorrow' }) }));
    expect(r.status).toBe(200);
    expect(portal.comments.at(-1)).toMatchObject({ entityType: 'deal', id: d.id, text: 'owner (dashboard): Called, will send passport tomorrow' });
    const rec = await json(await req(`/api/record/2/${d.id}`));
    expect(rec.body.comments[0].text).toMatch(/passport/);
    expect(rec.body.log[0].action).toBe('note');
  });
});

describe('plain errors', () => {
  it('a record that does not exist answers 404, one that is not yours 403', async () => {
    expect((await req('/api/record/2/999999')).status).toBe(404);
  });
});
