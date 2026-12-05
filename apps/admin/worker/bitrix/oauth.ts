// Each person connects their own Bitrix24 account, so changes show their name in Bitrix24's history.
// Bitrix24 local application (server-side): Developer resources → Other → Local application.
import type { Env } from '../env';
import { seal, open, randomId } from '../crypto';
import { isDemo } from './client';

const TOKEN_URL = 'https://oauth.bitrix.info/oauth/token/';

export const oauthReady = (env: Env) => !!(env.BITRIX_CLIENT_ID && env.BITRIX_CLIENT_SECRET && env.TOKEN_KEY) || isDemo(env);

export async function startUrl(env: Env, email: string): Promise<string> {
  const state = randomId();
  await env.CACHE.put(`oauth:${state}`, email, { expirationTtl: 600 });
  if (isDemo(env)) return `/auth/bitrix/callback?code=demo&state=${state}`;
  const u = new URL('/oauth/authorize/', env.PORTAL_URL);
  u.searchParams.set('client_id', env.BITRIX_CLIENT_ID!);
  u.searchParams.set('state', state);
  return u.toString();
}

interface TokenResponse { access_token: string; refresh_token: string; expires_in?: number; expires?: number; user_id?: number | string; error?: string; error_description?: string }

async function tokenCall(env: Env, params: Record<string, string>): Promise<TokenResponse> {
  const u = new URL(TOKEN_URL);
  for (const [k, v] of Object.entries({ client_id: env.BITRIX_CLIENT_ID!, client_secret: env.BITRIX_CLIENT_SECRET!, ...params })) u.searchParams.set(k, v);
  const res = await fetch(u.toString());
  const json = (await res.json().catch(() => ({ error: 'bad_response' }))) as TokenResponse;
  if (json.error || !json.access_token) throw new Error(json.error_description || json.error || 'token exchange failed');
  return json;
}

async function store(env: Env, email: string, t: TokenResponse, userId: number) {
  const expires = t.expires ? Number(t.expires) : Math.floor(Date.now() / 1000) + Number(t.expires_in || 3600);
  await env.DB.prepare(`INSERT INTO bitrix_tokens (email, bitrix_user_id, access_sealed, refresh_sealed, expires_at, refreshed_at)
      VALUES (?1, ?2, ?3, ?4, ?5, datetime('now'))
      ON CONFLICT(email) DO UPDATE SET bitrix_user_id = ?2, access_sealed = ?3, refresh_sealed = ?4, expires_at = ?5, refreshed_at = datetime('now')`)
    .bind(email, userId, await seal(env.TOKEN_KEY!, t.access_token), await seal(env.TOKEN_KEY!, t.refresh_token), expires).run();
}

/** Finish the sign-in. Returns the Bitrix24 user ID. */
export async function finish(env: Env, email: string, code: string, state: string): Promise<number> {
  const expected = await env.CACHE.get(`oauth:${state}`);
  await env.CACHE.delete(`oauth:${state}`);
  if (!expected || expected !== email) throw new Error('This sign-in link expired or belongs to someone else. Try again.');
  let userId: number;
  if (isDemo(env)) {
    userId = 1;
    await env.DB.prepare(`INSERT INTO bitrix_tokens (email, bitrix_user_id, access_sealed, refresh_sealed, expires_at) VALUES (?1, 1, 'demo', 'demo', 0)
      ON CONFLICT(email) DO UPDATE SET bitrix_user_id = 1`).bind(email).run();
  } else {
    const t = await tokenCall(env, { grant_type: 'authorization_code', code });
    userId = Number(t.user_id);
    if (!userId) throw new Error('Bitrix24 did not say which user signed in.');
    await store(env, email, t, userId);
  }
  await env.DB.prepare(`UPDATE staff SET bitrix_user_id = ?1, updated_at = datetime('now') WHERE email = ?2`).bind(userId, email).run();
  return userId;
}

/** A valid access token for this person, refreshed if needed; null if they haven't connected. */
export async function userToken(env: Env, email: string): Promise<string | null> {
  if (isDemo(env) || !env.TOKEN_KEY) return null;
  const row = await env.DB.prepare('SELECT * FROM bitrix_tokens WHERE email = ?').bind(email)
    .first<{ bitrix_user_id: number; access_sealed: string; refresh_sealed: string; expires_at: number }>();
  if (!row) return null;
  if (row.expires_at - 120 > Date.now() / 1000) return open(env.TOKEN_KEY, row.access_sealed);
  return refresh(env, email, row);
}

async function refresh(env: Env, email: string, row: { bitrix_user_id: number; refresh_sealed: string }) {
  try {
    const t = await tokenCall(env, { grant_type: 'refresh_token', refresh_token: await open(env.TOKEN_KEY!, row.refresh_sealed) });
    await store(env, email, t, Number(t.user_id) || row.bitrix_user_id);
    return t.access_token;
  } catch {
    // Refresh token expired (unused for weeks) or the app was removed: the person must connect again.
    await env.DB.prepare('DELETE FROM bitrix_tokens WHERE email = ?').bind(email).run();
    return null;
  }
}

/** Nightly: refresh tokens not used for 3 weeks, so they don't expire while someone is on holiday. */
export async function keepAlive(env: Env) {
  if (isDemo(env) || !oauthReady(env)) return 0;
  const rows = await env.DB.prepare(`SELECT email, bitrix_user_id, refresh_sealed FROM bitrix_tokens WHERE refreshed_at < datetime('now', '-21 days')`).all<{ email: string; bitrix_user_id: number; refresh_sealed: string }>();
  for (const r of rows.results) await refresh(env, r.email, r);
  return rows.results.length;
}

export async function disconnect(env: Env, email: string) {
  await env.DB.prepare('DELETE FROM bitrix_tokens WHERE email = ?').bind(email).run();
}
