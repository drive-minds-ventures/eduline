import { Hono } from 'hono';
import { setCookie, deleteCookie } from 'hono/cookie';
import type { AppEnv } from '../env';
import { bx, isDemo } from '../bitrix/client';
import { oauthReady } from '../bitrix/oauth';
import { getPortal } from '../portalLive';
import { appStatus } from '../appapi/client';
import { logAction } from '../log';
import { accessConfigured, owners } from '../auth';
import { ROLES, TEAMS, type Role } from '../../shared/teams';

export const admin = new Hono<AppEnv>();

// Only real admins (not an admin who is currently viewing as someone else... they are still admins underneath).
admin.use('*', async (c, next) => {
  if (c.get('actual').role !== 'admin') return c.json({ error: 'forbidden' }, 403);
  await next();
});

admin.get('/staff', async (c) => {
  const r = await c.env.DB.prepare('SELECT email, name, teams, role, bitrix_user_id, active, lang, updated_at FROM staff ORDER BY active DESC, name').all();
  return c.json({ staff: r.results, owners: owners(c.env) });
});

admin.put('/staff', async (c) => {
  const b = await c.req.json<{ email: string; name: string; teams: string[]; role: Role; active?: boolean; lang?: string; bitrixUserId?: number | null }>();
  const email = String(b.email || '').trim().toLowerCase();
  if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(email)) return c.json({ error: 'bad_email', message: 'Enter a valid e-mail.' }, 400);
  if (!ROLES.includes(b.role)) return c.json({ error: 'bad_role' }, 400);
  const teams = (b.teams || []).filter((t) => TEAMS.some((x) => x.id === t)).join(',');
  const before = await c.env.DB.prepare('SELECT * FROM staff WHERE email = ?').bind(email).first();
  await c.env.DB.prepare(`INSERT INTO staff (email, name, teams, role, active, lang, bitrix_user_id) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7)
    ON CONFLICT(email) DO UPDATE SET name = ?2, teams = ?3, role = ?4, active = ?5, lang = ?6,
      bitrix_user_id = COALESCE(?7, staff.bitrix_user_id), updated_at = datetime('now')`)
    .bind(email, String(b.name || email).slice(0, 80), teams, b.role, b.active === false ? 0 : 1, b.lang || null, b.bitrixUserId ?? null).run();
  await logAction(c.env, { actual: c.get('actual'), persona: c.get('persona') }, {
    action: before ? 'staff.update' : 'staff.add', title: email,
    changes: [{ code: 'staff', label: 'Staff', before: before ?? null, after: { ...b, teams } }],
  });
  return c.json({ ok: true });
});

const COOKIE = 'et_view_as';

admin.post('/view-as', async (c) => {
  const b = await c.req.json<{ teams: string[]; role: Role; bitrixUserId?: number | null; label: string }>();
  if (!ROLES.includes(b.role)) return c.json({ error: 'bad_role' }, 400);
  const value = encodeURIComponent(JSON.stringify({ teams: b.teams || [], role: b.role, bitrixUserId: b.bitrixUserId ?? null, label: String(b.label || '').slice(0, 80) }));
  setCookie(c, COOKIE, value, { path: '/', httpOnly: true, secure: !isDemo(c.env), sameSite: 'Lax', maxAge: 8 * 3600 });
  return c.json({ ok: true });
});

admin.delete('/view-as', (c) => {
  deleteCookie(c, COOKIE, { path: '/' });
  return c.json({ ok: true });
});

admin.post('/refresh-portal', async (c) => {
  const p = await getPortal(c.env, true);
  await c.env.CACHE.delete('users:v1').catch(() => undefined);
  return c.json({ live: p.live, warnings: p.warnings });
});

admin.get('/health', async (c) => {
  const env = c.env;
  const checks: { id: string; ok: boolean | null; detail: string }[] = [];
  const add = (id: string, ok: boolean | null, detail: string) => checks.push({ id, ok, detail });

  add('access', isDemo(env) && !accessConfigured(env) ? null : accessConfigured(env), accessConfigured(env) ? `Team ${env.ACCESS_TEAM_DOMAIN}` : isDemo(env) ? 'Local demo: Access not needed' : 'ACCESS_TEAM_DOMAIN and ACCESS_AUD are not set');
  add('owners', owners(env).length > 0, owners(env).join(', ') || 'OWNER_EMAILS is empty');
  add('webhook', !!env.BITRIX_WEBHOOK_URL || isDemo(env), env.BITRIX_WEBHOOK_URL ? 'Set' : isDemo(env) ? 'Demo portal' : 'BITRIX_WEBHOOK_URL secret is not set');
  add('oauth', oauthReady(env), oauthReady(env) ? 'People can connect their Bitrix24 accounts' : 'Set BITRIX_CLIENT_ID, BITRIX_CLIENT_SECRET and TOKEN_KEY');
  add('events', env.EVENTS_TOKEN ? true : null, env.EVENTS_TOKEN ? 'Set' : 'EVENTS_TOKEN is not set: lists refresh every minute instead of right away');
  try {
    await env.DB.prepare('SELECT COUNT(*) AS n FROM staff').first();
    add('d1', true, 'Database reachable');
  } catch (e) { add('d1', false, `Database: ${(e as Error).message}. Did you run the migrations?`); }
  try {
    await env.CACHE.put('health', String(Date.now()), { expirationTtl: 60 });
    add('kv', true, 'Cache reachable');
  } catch (e) { add('kv', false, (e as Error).message); }
  if (env.BITRIX_WEBHOOK_URL || isDemo(env)) {
    const t0 = Date.now();
    try {
      const time = await bx<string>(env, 'server.time');
      add('bitrix', true, `Bitrix24 answered in ${Date.now() - t0} ms (server time ${time})`);
    } catch (e) { add('bitrix', false, (e as Error).message); }
  } else add('bitrix', null, 'Not checked: no webhook');
  const p = await getPortal(env);
  add('portal', p.live, `${p.live ? 'Live' : 'Snapshot only'} · ${p.pipelines.length} pipelines${p.warnings.length ? ` · ${p.warnings.join(' · ')}` : ''}`);
  const appS = await appStatus(env);
  add('app_api', appS.configured ? appS.ok : null, appS.detail);
  const last = await env.DB.prepare('SELECT event, at FROM record_changes ORDER BY at DESC LIMIT 1').first<{ event: string; at: string }>().catch(() => null);
  add('last_event', last ? true : null, last ? `${last.event} at ${last.at} UTC` : 'No events received yet');
  return c.json({ checks });
});
