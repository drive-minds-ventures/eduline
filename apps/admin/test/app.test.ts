// The mobile-app admin: /api/app/* checks dashboard permissions, then talks to the app backend
// (the fake one here, and the real HTTP client against a stubbed fetch).
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { app } from '../worker/index';
import { FakeBitrix } from '../worker/bitrix/fake';
import { useTestPortal } from '../worker/bitrix/client';
import { FakeApp } from '../worker/appapi/fake';
import { useTestApp, appCall, resetAppSession, AppApiError } from '../worker/appapi/client';
import { makeEnv, H } from './helpers';
import type { Env } from '../worker/env';

let env: Env;
let portal: FakeBitrix;
let backend: FakeApp;
const req = (path: string, init: RequestInit = {}, e: Env = env) => app.request(`http://localhost${path}`, init, e);
const json = async (r: Response) => ({ status: r.status, body: await r.json() as any });

async function person(email: string, teams: string, role: string, bitrixUserId: number | null = null) {
  const e = makeEnv({ DEV_EMAIL: email });
  await e.DB.prepare('INSERT INTO staff (email, name, teams, role, bitrix_user_id) VALUES (?, ?, ?, ?, ?)').bind(email, email.split('@')[0], teams, role, bitrixUserId).run();
  return e;
}

beforeEach(() => {
  env = makeEnv();
  portal = new FakeBitrix();
  useTestPortal(portal);
  backend = new FakeApp(portal);
  useTestApp(backend);
});
afterEach(() => { useTestApp(null); });

/** A deal of this consultant whose student uses the app. */
function linkedDeal(assignedById: number) {
  const linked = new Set(backend.students.map((s) => s.bitrixContactId));
  return [...portal.items.get(2)!.values()].find((d: any) => Number(d.assignedById) === assignedById && linked.has(Number(d.contactId))) as any;
}

describe('who may use the app admin', () => {
  it('managers get the menu, consultants do not', async () => {
    const mgr = await person('m@example.com', 'd2kr', 'manager', 33);
    const staff = await person('s@example.com', 'd2kr', 'staff', 31);
    expect((await json(await req('/api/app/access', {}, mgr))).body).toMatchObject({ menu: true, posts: true, schools: false, configured: true });
    expect((await json(await req('/api/app/access', {}, staff))).body).toMatchObject({ menu: false, users: false });
    expect((await req('/api/app/students', {}, staff)).status).toBe(403);
    expect((await req('/api/app/posts', {}, staff)).status).toBe(403);
    expect((await req('/api/app/students', {}, mgr)).status).toBe(200);
    expect((await req('/api/app/schools', {}, mgr)).status).toBe(403); // catalogue is admin-only
  });

  it('owners (admins) see everything, including schools and groups', async () => {
    const r = await json(await req('/api/app/access'));
    expect(r.body).toMatchObject({ menu: true, schools: true, groups: true });
    expect((await json(await req('/api/app/schools'))).body.items.length).toBeGreaterThan(0);
  });
});

describe('a student card shows the app side', () => {
  it('a consultant sees their own student’s app account and can chat', async () => {
    const deal = linkedDeal(31);
    expect(deal).toBeTruthy();
    const e = await person('s@example.com', 'd2kr', 'staff', 31);
    const link = await json(await req(`/api/app/record/2/${deal.id}`, {}, e));
    expect(link.status).toBe(200);
    expect(link.body.student.bitrixContactId).toBe(Number(deal.contactId));
    expect(link.body.canWrite).toBe(true);

    const sent = await json(await req(`/api/app/record/2/${deal.id}/messages`, { method: 'POST', headers: H, body: JSON.stringify({ body: 'Сайн байна уу!' }) }, e));
    expect(sent.status).toBe(200);
    expect(sent.body).toMatchObject({ fromStudent: false, senderName: 's' });
    const msgs = await json(await req(`/api/app/record/2/${deal.id}/messages`, {}, e));
    expect(msgs.body.items.at(-1).body).toBe('Сайн байна уу!');
    const log = await e.DB.prepare(`SELECT * FROM audit_log WHERE action = 'app.chat'`).all<any>();
    expect(log.results[0]).toMatchObject({ actor_email: 's@example.com', item_id: Number(deal.id) });
  });

  it('another consultant’s student stays closed', async () => {
    const deal = linkedDeal(31);
    const other = await person('o@example.com', 'd2kr', 'staff', 32);
    expect((await req(`/api/app/record/2/${deal.id}`, {}, other)).status).toBe(403);
    expect((await req(`/api/app/record/2/${deal.id}/messages`, { method: 'POST', headers: H, body: '{"body":"hi"}' }, other)).status).toBe(403);
  });

  it('a student who isn’t in the app gets an empty answer, not an error', async () => {
    const linked = new Set(backend.students.map((s) => s.bitrixContactId));
    const deal = [...portal.items.get(2)!.values()].find((d: any) => d.contactId && !linked.has(Number(d.contactId))) as any;
    const r = await json(await req(`/api/app/record/2/${deal.id}`));
    expect(r.body).toMatchObject({ student: null, configured: true });
  });
});

describe('content and notifications', () => {
  it('a manager writes, publishes and archives a post; each step is logged under their name', async () => {
    const e = await person('m@example.com', 'd4mn', 'manager', 13);
    const created = await json(await req('/api/app/posts', { method: 'POST', headers: H, body: JSON.stringify({ kind: 'news', title: 'Шинэ элсэлт', summary: '', body: 'x', groupIds: ['higher'], requiresContract: false }) }, e));
    expect(created.body).toMatchObject({ status: 'draft', title: 'Шинэ элсэлт' });
    const pub = await json(await req(`/api/app/posts/${created.body.id}/publish`, { method: 'POST', headers: H, body: '{}' }, e));
    expect(pub.body.status).toBe('published');
    expect((await req(`/api/app/posts/${created.body.id}`, { method: 'DELETE', headers: H }, e)).status).toBe(200);
    const actions = (await e.DB.prepare(`SELECT action, actor_email FROM audit_log ORDER BY id`).all<any>()).results;
    expect(actions.map((x) => x.action)).toEqual(['app.post.create', 'app.post.publish', 'app.post.archive']);
    expect(actions.every((x) => x.actor_email === 'm@example.com')).toBe(true);
  });

  it('an announcement needs a title and message, and reports how many it reached', async () => {
    expect((await req('/api/app/announcements', { method: 'POST', headers: H, body: JSON.stringify({ title: '', body: '' }) })).status).toBe(400);
    const r = await json(await req('/api/app/announcements', { method: 'POST', headers: H, body: JSON.stringify({ title: 'Сануулга', body: 'Маргааш хурал', groupIds: ['higher'], route: '/journey' }) }));
    expect(r.body.recipients).toBe(backend.students.filter((s) => s.group === 'higher').length);
    expect(backend.announcements.at(-1)!.data).toEqual({ route: '/journey' });
  });

  it('writes need the dashboard’s own header (no cross-site posts)', async () => {
    expect((await req('/api/app/announcements', { method: 'POST', headers: { 'content-type': 'application/json' }, body: '{"title":"a","body":"b"}' })).status).toBe(403);
  });
});

describe('training centre', () => {
  it('admins and Сургалт managers see courses, classes and rosters; other managers do not', async () => {
    const surgalt = await person('t@example.com', 'surgalt', 'manager', 43);
    const d4 = await person('d@example.com', 'd4mn', 'manager', 13);
    expect((await json(await req('/api/app/access', {}, surgalt))).body.training).toBe(true);
    expect((await req('/api/app/training', {}, d4)).status).toBe(403);
    const list = await json(await req('/api/app/training', {}, surgalt));
    expect(list.body.items).toHaveLength(6);
    expect(list.body.items[0]).toMatchObject({ level: 1, stepCount: 4 });
    const detail = await json(await req(`/api/app/training/${list.body.items[0].id}`, {}, surgalt));
    const cls = detail.body.classes[0];
    const roster = await json(await req(`/api/app/training/classes/${cls.id}/enrollments`, {}, surgalt));
    expect(roster.body.items).toHaveLength(cls.seatsTaken);
  });

  it('class rosters say "not built yet" while the API route is a placeholder', async () => {
    backend.notBuilt.add('/admin/v1/training');
    const list = await json(await req('/api/app/training'));
    const detail = await json(await req(`/api/app/training/${list.body.items[0].id}`));
    const r = await json(await req(`/api/app/training/classes/${detail.body.classes[0].id}/enrollments`));
    expect(r).toMatchObject({ status: 501, body: { error: 'app_not_ready' } });
  });
});

describe('training class attendance and fees', () => {
  it('marks a day, keeps the reason for an absence, logs who did it, and refuses bad input', async () => {
    const surgalt = await person('t@example.com', 'surgalt', 'manager', 43);
    const list = await json(await req('/api/app/training', {}, surgalt));
    const detail = await json(await req(`/api/app/training/${list.body.items[1].id}`, {}, surgalt));
    const cls = detail.body.classes.find((k: any) => k.seatsTaken > 1) || detail.body.classes[0];
    const day = '2026-12-04';
    const before = await json(await req(`/api/app/training/classes/${cls.id}/attendance?date=${day}`, {}, surgalt));
    expect(before.status).toBe(200);
    const [x, y] = before.body.items;
    const put = await json(await req(`/api/app/training/classes/${cls.id}/attendance`, {
      method: 'PUT', headers: H, body: JSON.stringify({ date: day, marks: [{ accountId: x.accountId, mark: 'absent', reason: 'Өвчтэй' }, { accountId: y.accountId, mark: 'nonsense' }] }),
    }, surgalt));
    expect(put.status).toBe(200);
    expect(put.body.items.find((i: any) => i.accountId === x.accountId)).toMatchObject({ mark: 'absent', reason: 'Өвчтэй' });
    expect(backend.calls.some((c) => c.includes('PUT') && c.includes('/attendance'))).toBe(true);
    expect((await req(`/api/app/training/classes/${cls.id}/attendance?date=yesterday`, {}, surgalt)).status).toBe(400);
    const d4 = await person('d@example.com', 'd4mn', 'manager', 13);
    expect((await req(`/api/app/training/classes/${cls.id}/attendance?date=${day}`, {}, d4)).status).toBe(403);
  });

  it('lists the month\'s fees, paid and not', async () => {
    const list = await json(await req('/api/app/training'));
    const detail = await json(await req(`/api/app/training/${list.body.items[0].id}`));
    const cls = detail.body.classes[0];
    const fees = await json(await req(`/api/app/training/classes/${cls.id}/fees?period=2026-12`));
    expect(fees.status).toBe(200);
    expect(fees.body.items.length).toBeGreaterThan(0);
    expect(fees.body.items[0]).toMatchObject({ amount: 350000, dueOn: '2026-12-05' });
    expect((await req(`/api/app/training/classes/${cls.id}/fees?period=12`)).status).toBe(400);
  });

  it('says "not built yet" until the API has the routes', async () => {
    backend.notBuilt.add('/admin/v1/training');
    const list = await json(await req('/api/app/training'));
    const detail = await json(await req(`/api/app/training/${list.body.items[0].id}`));
    const r = await json(await req(`/api/app/training/classes/${detail.body.classes[0].id}/attendance?date=2026-12-04`));
    expect(r).toMatchObject({ status: 501, body: { error: 'app_not_ready' } });
  });
});

describe('when the app server is not ready', () => {
  it('a route the backend hasn’t built answers app_not_ready with its owner', async () => {
    backend.notBuilt.add('/admin/v1/posts');
    const r = await json(await req('/api/app/posts'));
    expect(r.status).toBe(501);
    expect(r.body).toMatchObject({ error: 'app_not_ready', owner: 'Demo' });
  });

  it('schools fall back to the public list when the admin list is missing', async () => {
    backend.notBuilt.add('/admin/v1/schools');
    const r = await json(await req('/api/app/schools'));
    expect(r.body.full).toBe(false);
    expect(r.body.items.every((s: any) => s.published)).toBe(true);
  });

  it('without APP_API_* the screens say "not connected" and cards stay quiet', async () => {
    useTestApp(null);
    expect((await json(await req('/api/app/access'))).body.configured).toBe(false);
    const deal = [...portal.items.get(2)!.values()][0] as any;
    expect((await json(await req(`/api/app/record/2/${deal.id}`))).body).toMatchObject({ configured: false, student: null });
    const r = await json(await req('/api/app/posts'));
    expect(r).toMatchObject({ status: 503, body: { error: 'app_not_configured' } });
  });
});

describe('the HTTP client (real backend)', () => {
  const realEnv = () => makeEnv({ APP_API_URL: 'https://api.test/', APP_API_EMAIL: 'dashboard@eduline.mn', APP_API_PASSWORD: 'secret-pass' });
  let calls: { url: string; init: RequestInit }[];
  let tokens: number;
  let reject: Set<string>;

  beforeEach(async () => {
    useTestApp(null);
    calls = []; tokens = 0; reject = new Set();
    vi.stubGlobal('fetch', async (url: string, init: RequestInit = {}) => {
      calls.push({ url, init });
      if (url.endsWith('/v1/auth/login')) {
        tokens++;
        return Response.json({ accessToken: `tok${tokens}`, accessExpiresAt: new Date(Date.now() + 15 * 60_000).toISOString(), refreshToken: `r${tokens}`, refreshExpiresAt: '', accountId: 'a' });
      }
      if (url.endsWith('/v1/auth/logout')) return new Response(null, { status: 204 });
      const auth = new Headers(init.headers).get('authorization') || '';
      if (reject.has(auth)) return Response.json({ error: { code: 'unauthorized', message: '' } }, { status: 401 });
      if (url.includes('/admin/v1/posts')) return Response.json({ error: { code: 'not_implemented', message: 'TODO(Murun): GET /admin/v1/posts' } }, { status: 501 });
      return Response.json({ items: [], seen: auth });
    });
  });
  afterEach(async () => { vi.unstubAllGlobals(); });

  it('signs in once, reuses the token, ends the refresh token, and sends who is acting', async () => {
    const e = realEnv();
    await resetAppSession(e);
    const a = await appCall<any>(e, 'GET', '/admin/v1/students', { query: { q: 'Бат' }, actor: { email: 'm@example.com', name: 'Мөнх' } });
    const b = await appCall<any>(e, 'GET', '/admin/v1/students');
    expect(a.seen).toBe('Bearer tok1');
    expect(b.seen).toBe('Bearer tok1');
    expect(tokens).toBe(1);
    expect(calls.some((c) => c.url === 'https://api.test/v1/auth/logout' && String(c.init.body).includes('r1'))).toBe(true);
    const call = calls.find((c) => c.url.startsWith('https://api.test/admin/v1/students?q='))!;
    expect(call.url).toBe(`https://api.test/admin/v1/students?q=${encodeURIComponent('Бат')}`);
    const h = new Headers(call.init.headers);
    expect(h.get('x-eduline-actor')).toBe('m@example.com');
    expect(decodeURIComponent(h.get('x-eduline-actor-name')!)).toBe('Мөнх');
  });

  it('signs in again when the backend answers 401', async () => {
    const e = realEnv();
    await resetAppSession(e);
    await appCall(e, 'GET', '/admin/v1/me');
    reject.add('Bearer tok1');
    const r = await appCall<any>(e, 'GET', '/admin/v1/me');
    expect(r.seen).toBe('Bearer tok2');
  });

  it('turns 501 into app_not_ready with the owner', async () => {
    const e = realEnv();
    await resetAppSession(e);
    const err = await appCall(e, 'GET', '/admin/v1/posts').catch((x) => x);
    expect(err).toBeInstanceOf(AppApiError);
    expect(err).toMatchObject({ code: 'app_not_ready', status: 501, owner: 'Murun' });
  });
});
