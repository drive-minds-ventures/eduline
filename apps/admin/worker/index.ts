import { Hono } from 'hono';
import { secureHeaders } from 'hono/secure-headers';
import type { AppEnv, Env } from './env';
import { requireUser } from './auth';
import { api } from './routes/api';
import { admin } from './routes/admin';
import { testlab } from './routes/test';
import { flow } from './routes/flow';
import { appRoutes } from './routes/app';
import { AppApiError } from './appapi/client';
import { BitrixError } from './bitrix/client';
import { startUrl, finish, oauthReady, keepAlive } from './bitrix/oauth';
import { bump } from './records';
import { decode } from './bitrix/qs';

export { BitrixGateway } from './bitrix/gateway';

const app = new Hono<AppEnv>();

app.use('*', secureHeaders({
  contentSecurityPolicy: {
    defaultSrc: ["'self'"], scriptSrc: ["'self'"], styleSrc: ["'self'", "'unsafe-inline'"],
    imgSrc: ["'self'", 'data:', 'https:'], connectSrc: ["'self'"], frameAncestors: ["'none'"], formAction: ["'self'"],
  },
  referrerPolicy: 'same-origin',
}));

app.onError((err, c) => {
  if (err instanceof BitrixError) {
    return c.json({ error: err.code, message: err.message, ...((err as any).missing ? { missing: (err as any).missing } : {}) }, err.status as any);
  }
  if (err instanceof AppApiError) {
    return c.json({ error: err.code, message: err.message, ...(err.owner ? { owner: err.owner } : {}) }, err.status as any);
  }
  console.error(err);
  return c.json({ error: 'server', message: 'Something went wrong. Try again, and tell the admin if it keeps happening.' }, 500);
});

app.get('/api/health', (c) => c.json({ ok: true }));

// Bitrix24 outbound webhook → "this record changed". Must be reachable without Cloudflare Access (see README).
app.post('/events', async (c) => {
  const body = decode(await c.req.text()) as any;
  if (!c.env.EVENTS_TOKEN || body?.auth?.application_token !== c.env.EVENTS_TOKEN) return c.json({ error: 'forbidden' }, 403);
  const event = String(body.event || '').toUpperCase();
  const f = body.data?.FIELDS || {};
  const id = Number(f.ID);
  const et = event.includes('DEAL') ? 2 : event.includes('CONTACT') ? 3 : Number(f.ENTITY_TYPE_ID) || 0;
  if (et && id) {
    await c.env.DB.prepare(`INSERT INTO record_changes (entity_type_id, item_id, event) VALUES (?1, ?2, ?3)
      ON CONFLICT(entity_type_id, item_id) DO UPDATE SET event = ?3, at = datetime('now')`).bind(et, id, event).run();
    await bump(c.env, et);
  }
  return c.json({ ok: true });
});

app.use('/api/*', requireUser);
app.use('/auth/*', requireUser);
app.route('/api', api);
app.route('/api/admin', admin);
app.route('/api/test', testlab);
app.route('/api/flow', flow);
app.route('/api/app', appRoutes);

app.get('/auth/bitrix/start', async (c) => {
  if (!oauthReady(c.env)) return c.text('Bitrix24 sign-in is not set up yet (BITRIX_CLIENT_ID, BITRIX_CLIENT_SECRET, TOKEN_KEY).', 503);
  return c.redirect(await startUrl(c.env, c.get('actual').email));
});

app.get('/auth/bitrix/callback', async (c) => {
  const code = c.req.query('code');
  const state = c.req.query('state');
  if (!code || !state) return c.redirect('/?bitrix=failed');
  try {
    await finish(c.env, c.get('actual').email, code, state);
    return c.redirect('/?bitrix=connected');
  } catch (e) {
    return c.redirect(`/?bitrix=failed&why=${encodeURIComponent((e as Error).message)}`);
  }
});

app.all('/api/*', (c) => c.json({ error: 'not_found' }, 404));
app.all('*', (c) => c.env.ASSETS.fetch(c.req.raw));

export default {
  fetch: app.fetch,
  async scheduled(_event: ScheduledController, env: Env, ctx: ExecutionContext) {
    ctx.waitUntil(keepAlive(env).then((n) => console.log(`Refreshed ${n} Bitrix24 sign-ins`)));
  },
} satisfies ExportedHandler<Env>;

export { app };
