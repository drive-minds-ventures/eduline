import { createRemoteJWKSet, jwtVerify } from 'jose';
import type { MiddlewareHandler } from 'hono';
import { getCookie } from 'hono/cookie';
import type { AppEnv, Env, StaffRow } from './env';
import type { Persona } from '../shared/perms';
import { ROLES, TEAMS, type Role } from '../shared/teams';

const jwks = new Map<string, ReturnType<typeof createRemoteJWKSet>>();

export const owners = (env: Env) => (env.OWNER_EMAILS || '').split(',').map((s) => s.trim().toLowerCase()).filter(Boolean);
export const accessConfigured = (env: Env) => !!(env.ACCESS_TEAM_DOMAIN && env.ACCESS_AUD);

/** Who is calling: the Cloudflare Access e-mail, or DEV_EMAIL when running on your own computer. */
export async function identify(req: Request, env: Env): Promise<string | null> {
  if (accessConfigured(env)) {
    const token = req.headers.get('cf-access-jwt-assertion')
      || /(?:^|;\s*)CF_Authorization=([^;]+)/.exec(req.headers.get('cookie') || '')?.[1];
    if (!token) return null;
    const team = env.ACCESS_TEAM_DOMAIN!.replace(/^https?:\/\//, '').replace(/\/$/, '');
    let set = jwks.get(team);
    if (!set) jwks.set(team, (set = createRemoteJWKSet(new URL(`https://${team}/cdn-cgi/access/certs`))));
    try {
      const { payload } = await jwtVerify(token, set, { issuer: `https://${team}`, audience: env.ACCESS_AUD });
      return typeof payload.email === 'string' ? payload.email.toLowerCase() : null;
    } catch {
      return null;
    }
  }
  const host = new URL(req.url).hostname;
  if (env.DEV_EMAIL && (host === 'localhost' || host === '127.0.0.1')) return env.DEV_EMAIL.toLowerCase();
  return null;
}

export interface ViewAs { teams: string[]; role: Role; bitrixUserId?: number | null; label: string }

export function parseViewAs(raw: string | undefined): ViewAs | null {
  if (!raw) return null;
  try {
    const v = JSON.parse(decodeURIComponent(raw));
    if (!ROLES.includes(v.role)) return null;
    const teams = (Array.isArray(v.teams) ? v.teams : []).filter((t: string) => TEAMS.some((x) => x.id === t));
    return { teams, role: v.role, bitrixUserId: v.bitrixUserId ? Number(v.bitrixUserId) : null, label: String(v.label || '').slice(0, 80) };
  } catch {
    return null;
  }
}

export const requireUser: MiddlewareHandler<AppEnv> = async (c, next) => {
  const env = c.env;
  const email = await identify(c.req.raw, env);
  if (!email) {
    return c.json({ error: accessConfigured(env) ? 'not_signed_in' : 'access_not_configured' }, 401);
  }
  const row = await env.DB.prepare('SELECT * FROM staff WHERE email = ?').bind(email).first<StaffRow>();
  const isOwner = owners(env).includes(email);
  if (!isOwner && (!row || !row.active)) return c.json({ error: 'not_staff', email }, 403);

  const tok = await env.DB.prepare('SELECT bitrix_user_id FROM bitrix_tokens WHERE email = ?').bind(email).first<{ bitrix_user_id: number }>();
  const actual = {
    email,
    name: row?.name || email.split('@')[0],
    teams: row?.teams || '',
    role: isOwner ? 'admin' : row!.role,
    bitrix_user_id: row?.bitrix_user_id ?? tok?.bitrix_user_id ?? null,
    active: 1,
    lang: row?.lang ?? null,
    isOwner,
  };
  c.set('actual', actual);

  let persona: Persona = {
    email, name: actual.name, teams: actual.teams.split(',').filter(Boolean),
    role: (ROLES.includes(actual.role as Role) ? actual.role : 'staff') as Role,
    bitrixUserId: actual.bitrix_user_id,
  };
  // Admins can look at the dashboard as any team and role, to test what each person sees.
  const viewAs = persona.role === 'admin' ? parseViewAs(getCookie(c, 'et_view_as')) : null;
  if (viewAs) {
    persona = { ...persona, teams: viewAs.teams, role: viewAs.role, bitrixUserId: viewAs.bitrixUserId ?? null, viewAs: { label: viewAs.label } };
  }
  c.set('persona', persona);

  // Writes must come from our own pages: a custom header can't be sent cross-site without CORS, which we never allow.
  if (!['GET', 'HEAD', 'OPTIONS'].includes(c.req.method) && c.req.header('x-requested-with') !== 'edulineteam') {
    return c.json({ error: 'bad_origin' }, 403);
  }
  await next();
};
