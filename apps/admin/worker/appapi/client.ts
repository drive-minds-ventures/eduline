// Connector to the Eduline app backend (the mobile app's Go API, backend/ in this repo).
//
// The dashboard signs in to the backend as ONE staff service account (APP_API_EMAIL + the APP_API_PASSWORD
// secret, an `admin` in app.staff_members). Each person's own permissions are checked here in the Worker
// before any call (shared/perms.ts appAccess, plus the Bitrix24 record rules for student cards), and every
// change is written to the dashboard's activity log under the person's name. The person is also sent along in
// X-Eduline-Actor headers so the backend can record it once it reads them.
//
// Access tokens last 15 minutes. We sign in again shortly before they expire (never use refresh tokens: they are
// single-use, and two Worker instances refreshing at once would end the sign-in), cache the token in KV so
// every instance shares it, and sign the refresh token straight out so none pile up.
//
// DEMO=1 (and tests) swap the backend for worker/appapi/fake.ts, so the app screens work without a server.
import type { Env } from '../env';
import { isDemo } from '../bitrix/client';
import { demoApp, type FakeApp } from './fake';
import type { StaffMe } from '../../shared/appapi';

export class AppApiError extends Error {
  constructor(public code: string, message: string, public status = 502, public owner?: string) { super(message); }
}

export interface Actor { email: string; name: string }

let testApp: FakeApp | null = null;
/** Tests swap in their own fake backend. */
export const useTestApp = (a: FakeApp | null) => { testApp = a; };

// Demo mode uses the made-up backend unless APP_API_URL points at a real one (e.g. your local Go API).
const fake = (env: Env): FakeApp | null => testApp ?? (isDemo(env) && !env.APP_API_URL ? demoApp() : null);

export const appConfigured = (env: Env) => !!fake(env) || !!(env.APP_API_URL && env.APP_API_EMAIL && env.APP_API_PASSWORD);

const base = (env: Env) => (env.APP_API_URL || '').replace(/\/+$/, '');

/* ───────────── Service sign-in ───────────── */

const KV_KEY = 'appapi:token:v1';
let memo: { token: string; exp: number; who: string } | null = null;

async function serviceToken(env: Env, force = false): Promise<string> {
  const who = `${base(env)}|${env.APP_API_EMAIL}`;
  const now = Date.now();
  const fresh = (t: { exp: number; who: string } | null) => !!t && t.who === who && t.exp - now > 60_000;
  if (!force && fresh(memo)) return memo!.token;
  if (!force) {
    const cached = await env.CACHE.get<{ token: string; exp: number; who: string }>(KV_KEY, 'json').catch(() => null);
    if (cached && fresh(cached)) { memo = cached; return cached.token; }
  }
  let res: Response;
  try {
    res = await fetch(`${base(env)}/v1/auth/login`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ email: env.APP_API_EMAIL, password: env.APP_API_PASSWORD }),
    });
  } catch (e) {
    throw new AppApiError('app_unreachable', `The app server can't be reached (${(e as Error).message}).`, 502);
  }
  const data = await res.json().catch(() => ({})) as any;
  if (!res.ok) {
    const code = data?.error?.code || `http_${res.status}`;
    throw new AppApiError(code === 'invalid_credentials' ? 'app_login_failed' : code,
      code === 'invalid_credentials' ? 'The dashboard\'s app-server account (APP_API_EMAIL / APP_API_PASSWORD) was refused.' : data?.error?.message || `App server sign-in failed (HTTP ${res.status}).`,
      res.status === 429 ? 429 : 502);
  }
  const exp = Date.parse(data.accessExpiresAt) || now + 14 * 60_000;
  memo = { token: data.accessToken, exp, who };
  await env.CACHE.put(KV_KEY, JSON.stringify(memo), { expirationTtl: Math.max(60, Math.floor((exp - now) / 1000)) }).catch(() => undefined);
  // We never refresh; end the refresh token right away so the backend doesn't keep 30 days of them.
  if (data.refreshToken) {
    fetch(`${base(env)}/v1/auth/logout`, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ refreshToken: data.refreshToken }) })
      .catch(() => undefined);
  }
  return memo.token;
}

/** Forget the cached sign-in (tests, or after the password changes). */
export async function resetAppSession(env: Env) {
  memo = null;
  await env.CACHE.delete(KV_KEY).catch(() => undefined);
}

/* ───────────── Calls ───────────── */

export interface CallOpts {
  query?: Record<string, string | number | boolean | undefined | null>;
  body?: unknown;
  actor?: Actor;
}

function url(path: string, query?: CallOpts['query']) {
  const q = Object.entries(query || {}).filter(([, v]) => v !== undefined && v !== null && v !== '')
    .map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(String(v))}`).join('&');
  return q ? `${path}?${q}` : path;
}

function headers(token: string, opts: CallOpts): Record<string, string> {
  const h: Record<string, string> = { authorization: `Bearer ${token}` };
  if (opts.body !== undefined && !(opts.body instanceof FormData)) h['content-type'] = 'application/json';
  if (opts.actor) {
    h['x-eduline-actor'] = opts.actor.email;
    h['x-eduline-actor-name'] = encodeURIComponent(opts.actor.name);
  }
  return h;
}

async function toResult<T>(res: Response): Promise<T> {
  if (res.status === 204) return undefined as T;
  const text = await res.text();
  let data: any = {};
  try { data = text ? JSON.parse(text) : {}; } catch { data = { error: { code: 'bad_response', message: text.slice(0, 200) } }; }
  if (res.ok) return data as T;
  const code = String(data?.error?.code || `http_${res.status}`);
  const message = String(data?.error?.message || `App server answered HTTP ${res.status}`);
  if (res.status === 501 || res.status === 405 || code === 'not_implemented') {
    const owner = /TODO\(([^)]+)\)/.exec(message)?.[1];
    throw new AppApiError('app_not_ready', 'This part of the app server is not built yet.', 501, owner);
  }
  const status = res.status === 404 ? 404 : res.status === 400 || res.status === 409 || res.status === 413 || res.status === 415 || res.status === 422 ? res.status : res.status === 403 ? 403 : 502;
  throw new AppApiError(res.status === 403 ? 'app_forbidden' : code, message, status);
}

/** One call to the app backend, as the dashboard's service account. Throws AppApiError. */
export async function appCall<T = unknown>(env: Env, method: string, path: string, opts: CallOpts = {}): Promise<T> {
  const f = fake(env);
  const target = url(path, opts.query);
  const body = opts.body instanceof FormData ? opts.body : opts.body === undefined ? undefined : JSON.stringify(opts.body);
  if (f) return toResult<T>(await f.fetch(new Request(`http://app${target}`, { method, headers: headers('demo', opts), body })));
  if (!appConfigured(env)) {
    throw new AppApiError('app_not_configured', 'The app server is not connected yet (APP_API_URL, APP_API_EMAIL, APP_API_PASSWORD).', 503);
  }
  for (let attempt = 0; attempt < 2; attempt++) {
    const token = await serviceToken(env, attempt > 0);
    let res: Response;
    try {
      res = await fetch(`${base(env)}${target}`, { method, headers: headers(token, opts), body });
    } catch (e) {
      throw new AppApiError('app_unreachable', `The app server can't be reached (${(e as Error).message}).`, 502);
    }
    if (res.status === 401 && attempt === 0) continue; // token expired early or the secret rotated: sign in again
    return toResult<T>(res);
  }
  throw new AppApiError('app_login_failed', 'The app server keeps refusing the dashboard\'s sign-in.', 502);
}

/** Forward an authenticated, receive-only chat upgrade without exposing the service token to the browser. */
export async function appChatSocket(env: Env, conversationId: string, actor: Actor): Promise<Response> {
  if (fake(env) || !appConfigured(env)) {
    return new Response('Live chat requires the Go API.', { status: 503 });
  }
  for (let attempt = 0; attempt < 2; attempt++) {
    const token = await serviceToken(env, attempt > 0);
    const res = await fetch(base(env) + url('/admin/v1/chat/ws', { conversationId }), {
      headers: { ...headers(token, { actor }), upgrade: 'websocket' },
      redirect: 'manual',
    });
    if (res.status === 401 && attempt === 0) continue;
    if (res.status === 101 && res.webSocket) return new Response(null, { status: 101, webSocket: res.webSocket });
    return new Response('Chat connection unavailable.', { status: res.status === 403 || res.status === 404 ? res.status : 502 });
  }
  return new Response('Chat connection unavailable.', { status: 502 });
}

export const appGet = <T>(env: Env, path: string, query?: CallOpts['query']) => appCall<T>(env, 'GET', path, { query });

/** Health line for Settings → Health. */
export async function appStatus(env: Env): Promise<{ configured: boolean; ok: boolean; detail: string }> {
  if (!appConfigured(env)) return { configured: false, ok: false, detail: 'APP_API_URL, APP_API_EMAIL and the APP_API_PASSWORD secret are not set' };
  const t0 = Date.now();
  try {
    const me = await appGet<StaffMe>(env, '/admin/v1/me');
    if (me.role !== 'admin') return { configured: true, ok: false, detail: `Signed in as ${me.email}, but its role is "${me.role}". Make it an app admin: eduline grant-staff ${me.email} admin` };
    return { configured: true, ok: true, detail: `${fake(env) ? 'Demo app server' : base(env)} answered in ${Date.now() - t0} ms (as ${me.email})` };
  } catch (e) {
    const err = e as AppApiError;
    return { configured: true, ok: false, detail: err.code === 'app_forbidden' ? `${env.APP_API_EMAIL} is not staff on the app server. Run: eduline grant-staff ${env.APP_API_EMAIL} admin` : err.message };
  }
}
