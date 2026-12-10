import { Hono } from 'hono';
import type { AppEnv } from '../env';
import { getPortal } from '../portalLive';
import { bx, batch, isDemo } from '../bitrix/client';
import { oauthReady, disconnect } from '../bitrix/oauth';
import { listRecords, getRecord, writeRecord, writeContact, getUsers, attachContacts, refOf, scopesForQuery, addNote, type ListQuery } from '../records';
import { readLog } from '../log';
import { listOptions, otherChecker } from '../lists';
import { OTHER_SCHOOL_NAME, otherNamesMissing } from '../../shared/fieldmeta';
import { canRead, canEdit, scopesFor, isManager, WHERE_FIELDS } from '../../shared/perms';
import { TEAMS, SP } from '../../shared/teams';
import { pipelineOf, requiredAt, nextStage, isEmpty, stageOf } from '../../shared/portal';
import { ITEM, KR_SPA, SCHOOL_FIELD, OTHER_NAME, schoolKey, stepsFor, currentStep, cleanPrefs } from '../../shared/krflow';
import { accessConfigured } from '../auth';
import { afterChosen } from './flow';
import { cheer } from '../cheer';

export const api = new Hono<AppEnv>();

api.get('/me', async (c) => {
  const persona = c.get('persona');
  const actual = c.get('actual');
  const env = c.env;
  const connected = isDemo(env) ? !!actual.bitrix_user_id
    : !!(await env.DB.prepare('SELECT 1 FROM bitrix_tokens WHERE email = ?').bind(actual.email).first());
  const teams = (persona.role === 'admin' && !persona.teams.length ? TEAMS : TEAMS.filter((t) => persona.teams.includes(t.id)))
    .map((t) => ({ id: t.id, name: t.name, kind: t.kind, note: t.note }));
  return c.json({
    persona,
    actual: { email: actual.email, name: actual.name, role: actual.role, isOwner: actual.isOwner, lang: actual.lang },
    bitrix: { connected, userId: actual.bitrix_user_id, oauthReady: oauthReady(env) },
    teams,
    config: { portalUrl: env.PORTAL_URL, writeMode: env.WRITE_MODE || 'user-preferred', demo: isDemo(env), access: accessConfigured(env) },
  });
});

api.get('/portal', async (c) => {
  const p = await getPortal(c.env);
  const { warnings, ...rest } = p;
  return c.json({ ...rest, warnings: c.get('actual').role === 'admin' ? warnings : [] });
});

api.get('/users', async (c) => c.json(await getUsers(c.env)));

const num = (v: string | undefined) => (v === undefined || v === '' ? undefined : Number(v));

api.get('/records', async (c) => {
  const q: ListQuery = {
    team: c.req.query('team') || undefined,
    mine: c.req.query('mine') === '1',
    entityTypeId: num(c.req.query('entityTypeId')),
    categoryId: num(c.req.query('categoryId')),
    stage: c.req.query('stage') || undefined,
    active: c.req.query('active') !== '0',
    text: c.req.query('text') || undefined,
    columns: (c.req.query('columns') || '').split(',').filter(Boolean).slice(0, 80),
    includeReadOnly: c.req.query('readonly') === '1',
    assignedTo: num(c.req.query('assignedTo')),
    categoryIds: (c.req.query('categoryIds') || '').split(',').filter(Boolean).map(Number),
    parentColumns: (c.req.query('parentColumns') || '').split(',').filter(Boolean).slice(0, 20),
    contactColumns: (c.req.query('contactColumns') || '').split(',').filter(Boolean).slice(0, 20),
  };
  const portal = await getPortal(c.env);
  return c.json(await listRecords(c.env, portal, c.get('persona'), q));
});

api.get('/record/:et/:id', async (c) => {
  const portal = await getPortal(c.env);
  const rec = await getRecord(c.env, portal, c.get('persona'), Number(c.req.param('et')), Number(c.req.param('id')));
  const log = await readLog(c.env, { entityTypeId: rec.entityTypeId, itemId: rec.id, limit: 50 });
  return c.json({ ...rec, log });
});

api.patch('/record/:et/:id', async (c) => {
  const body = await c.req.json<{ fields: Record<string, unknown> }>();
  const portal = await getPortal(c.env);
  const r = await writeRecord(c, portal, Number(c.req.param('et')), Number(c.req.param('id')), body.fields || {});
  return c.json({ ok: true, changes: r.changes, via: r.via });
});

api.patch('/record/:et/:id/contact', async (c) => {
  const body = await c.req.json<{ fields: Record<string, unknown> }>();
  const portal = await getPortal(c.env);
  const r = await writeContact(c, portal, Number(c.req.param('et')), Number(c.req.param('id')), body.fields || {});
  return c.json({ ok: true, changes: r.changes, via: r.via });
});

api.post('/record/:et/:id/stage', async (c) => {
  const body = await c.req.json<{ stageId: string; fields?: Record<string, unknown> }>();
  const portal = await getPortal(c.env);
  const et = Number(c.req.param('et')); const id = Number(c.req.param('id'));
  const r = await writeRecord(c, portal, et, id, body.fields || {}, body.stageId);
  // A Seoul student picked this school: their other offers become "Сонгоогүй"
  if (et === KR_SPA.ET && body.stageId === ITEM.CHOSEN && r.item) await afterChosen(c, portal, r.item);
  return c.json({ ok: true, changes: r.changes, via: r.via });
});

api.post('/record/:et/:id/note', async (c) => {
  const { text } = await c.req.json<{ text: string }>();
  return c.json({ ok: true, ...(await addNote(c, Number(c.req.param('et')), Number(c.req.param('id')), String(text || ''))) });
});

// ---------- saved sheet views: personal, or shared with a team (managers and admins share)
api.get('/views', async (c) => {
  const persona = c.get('persona');
  const team = c.req.query('team') || '';
  // Shared views of this team, and views another team shared with it (audience)
  const r = await c.env.DB.prepare(`SELECT id, owner_email, team, name, config, shared, audience FROM saved_views
      WHERE (owner_email = ?1 AND (team = ?2 OR ?2 = '')) OR (shared = 1 AND team = ?2)
         OR (shared = 1 AND ?2 <> '' AND (',' || audience || ',') LIKE '%,' || ?2 || ',%') ORDER BY shared DESC, name`)
    .bind(c.get('actual').email, team).all<any>();
  return c.json(r.results.map((v) => ({
    ...v, config: JSON.parse(v.config), audience: String(v.audience || '').split(',').filter(Boolean), fromTeam: v.team !== team ? v.team : null,
    mine: v.owner_email === c.get('actual').email,
    canEdit: v.owner_email === c.get('actual').email || (!!v.shared && isManager(persona) && persona.teams.includes(v.team)) || persona.role === 'admin',
  })));
});

api.post('/views', async (c) => {
  const persona = c.get('persona');
  const b = await c.req.json<{ team: string; name: string; config: unknown; shared?: boolean; audience?: string[] }>();
  const name = String(b.name || '').trim().slice(0, 80);
  if (!name) return c.json({ error: 'name', message: 'Give the view a name.' }, 400);
  const shared = b.shared && isManager(persona) ? 1 : 0;
  const config = JSON.stringify(b.config ?? {});
  if (config.length > 20000) return c.json({ error: 'too_big' }, 400);
  const audience = shared ? cleanAudience(b.audience, b.team) : '';
  const r = await c.env.DB.prepare('INSERT INTO saved_views (owner_email, team, name, config, shared, audience) VALUES (?, ?, ?, ?, ?, ?) RETURNING id')
    .bind(c.get('actual').email, String(b.team || ''), name, config, shared, audience).first<{ id: number }>();
  return c.json({ ok: true, id: r?.id });
});

/** Known team ids other than the view's own, comma-separated. */
const cleanAudience = (a: unknown, own: string) =>
  (Array.isArray(a) ? a : []).map(String).filter((id, i, arr) => id !== own && TEAMS.some((t) => t.id === id) && arr.indexOf(id) === i).join(',');

async function ownView(c: any) {
  const persona = c.get('persona');
  const v = await c.env.DB.prepare('SELECT * FROM saved_views WHERE id = ?').bind(Number(c.req.param('id'))).first();
  if (!v) return null;
  const mine = v.owner_email === c.get('actual').email;
  const managerOfShared = !!v.shared && isManager(persona) && persona.teams.includes(v.team);
  return mine || managerOfShared || persona.role === 'admin' ? v : null;
}

api.patch('/views/:id', async (c) => {
  const v = await ownView(c);
  if (!v) return c.json({ error: 'forbidden' }, 403);
  const b = await c.req.json<{ name?: string; config?: unknown; shared?: boolean; audience?: string[] }>();
  const shared = b.shared === undefined ? v.shared : b.shared && isManager(c.get('persona')) ? 1 : 0;
  const audience = !shared ? '' : b.audience === undefined ? v.audience || '' : cleanAudience(b.audience, v.team);
  await c.env.DB.prepare('UPDATE saved_views SET name = ?, config = ?, shared = ?, audience = ? WHERE id = ?')
    .bind(String(b.name ?? v.name).slice(0, 80), b.config === undefined ? v.config : JSON.stringify(b.config), shared, audience, v.id).run();
  return c.json({ ok: true });
});

api.delete('/views/:id', async (c) => {
  const v = await ownView(c);
  if (!v) return c.json({ error: 'forbidden' }, 403);
  await c.env.DB.prepare('DELETE FROM saved_views WHERE id = ?').bind(v.id).run();
  return c.json({ ok: true });
});

/** Options for list-type fields that point at a Bitrix24 list (schools, programs, years...). */
api.get('/list-options/:iblockId', async (c) => c.json(await listOptions(c.env, Number(c.req.param('iblockId')))));

/** Search by phone, e-mail or name across everything this person may read. */
api.get('/search', async (c) => {
  const q = (c.req.query('q') || '').trim();
  if (q.length < 2) return c.json({ rows: [] });
  const env = c.env;
  const persona = c.get('persona');
  const digits = q.replace(/\D/g, '');
  const contactCmds: Record<string, [string, Record<string, unknown>]> = {};
  if (q.includes('@')) contactCmds.email = ['crm.duplicate.findbycomm', { entity_type: 'CONTACT', type: 'EMAIL', values: [q] }];
  else if (digits.length >= 6) contactCmds.phone = ['crm.duplicate.findbycomm', { entity_type: 'CONTACT', type: 'PHONE', values: [digits] }];
  else {
    contactCmds.name = ['crm.contact.list', { filter: { '%NAME': q }, select: ['ID'] }];
    contactCmds.last = ['crm.contact.list', { filter: { '%LAST_NAME': q }, select: ['ID'] }];
  }
  const found = await batch(env, contactCmds);
  const contactIds = new Set<number>();
  for (const [k, v] of Object.entries(found.results)) {
    if (k === 'email' || k === 'phone') for (const id of (v as any)?.CONTACT || []) contactIds.add(Number(id));
    else for (const x of (v as any[]) || []) contactIds.add(Number(x.ID));
  }
  const types = [...new Set(scopesFor(persona).map((s) => s.entityTypeId))]
    .flatMap((t) => (t === -1 ? [2, SP.SURGALT, SP.D4, SP.D2_MN, SP.D2_KR] : [t])).filter((t) => t !== SP.SEASONS);
  const uniq = [...new Set(types)];
  const cmds: Record<string, [string, Record<string, unknown>]> = {};
  const select = ['id', 'title', 'stageId', 'categoryId', 'assignedById', 'updatedTime', 'contactId'];
  for (const t of uniq) {
    const sel = [...select, ...(WHERE_FIELDS[t] || [])]; // fields a team's scope filters on, for canRead below
    if (!/^\d+$/.test(q) && !q.includes('@')) cmds[`t${t}`] = ['crm.item.list', { entityTypeId: t, filter: { '%title': q }, select: sel, useOriginalUfNames: 'Y' }];
    if (contactIds.size) cmds[`c${t}`] = ['crm.item.list', { entityTypeId: t, filter: { '@contactId': [...contactIds].slice(0, 50) }, select: sel, useOriginalUfNames: 'Y' }];
  }
  const { results } = Object.keys(cmds).length ? await batch(env, cmds) : { results: {} as Record<string, any> };
  const seen = new Set<string>();
  const rows: any[] = [];
  for (const [k, v] of Object.entries(results)) {
    const t = Number(k.slice(1));
    for (const it of (v as any)?.items || []) {
      const key = `${t}:${it.id}`;
      const ref = refOf(t, it);
      if (seen.has(key) || !canRead(persona, ref)) continue;
      seen.add(key);
      rows.push({ key, entityTypeId: t, id: Number(it.id), title: it.title, stageId: it.stageId, categoryId: ref.categoryId, assignedById: Number(it.assignedById) || null, updatedTime: it.updatedTime, contactId: Number(it.contactId) || null, canEdit: canEdit(persona, ref) });
    }
  }
  rows.sort((a, b) => String(b.updatedTime).localeCompare(String(a.updatedTime)));
  const top = rows.slice(0, 40);
  await attachContacts(env, top);
  return c.json({ rows: top });
});

/** My work: my open records, what each needs next, and my Bitrix24 tasks. */
api.get('/mywork', async (c) => {
  const env = c.env;
  const persona = c.get('persona');
  if (!persona.bitrixUserId) return c.json({ needsUser: true, rows: [], tasks: [] });
  const portal = await getPortal(env);
  const scopes = scopesForQuery(persona, {});
  const columns = new Set<string>();
  for (const s of scopes) {
    const pipe = pipelineOf(portal, s.entityTypeId, s.categoryId);
    for (const st of pipe?.stages || []) for (const code of requiredAt(portal, s.entityTypeId, s.categoryId, st.id)) if (code.startsWith('UF_')) columns.add(code);
  }
  // School fields and their "Бусад" name fields, so a school set to Бусад with no name counts as missing info
  const otherCols = Object.entries(OTHER_SCHOOL_NAME).filter(([et]) => scopes.some((s) => String(s.entityTypeId) === et)).flatMap(([, m]) => Object.entries(m).flat());
  const { rows } = await listRecords(env, portal, persona, { mine: true, active: true, columns: [...new Set([...[...columns].slice(0, 60), ...otherCols, SCHOOL_FIELD, OTHER_NAME])] });
  const isOther = await otherChecker(env, portal, [...new Set(scopes.map((s) => s.entityTypeId))]);
  const weekAgo = Date.now() - 7 * 864e5;
  // Seoul applications follow their university's own step order (online, interview, exam; some skipped), not the
  // pipeline's stage order
  const isKrApp = (r: { entityTypeId: number; categoryId: number }) => r.entityTypeId === KR_SPA.ET && r.categoryId === KR_SPA.KR;
  const keys = [...new Set(rows.filter(isKrApp).map((r) => schoolKey(r.values)).filter(Boolean))] as string[];
  const prefs = new Map<string, ReturnType<typeof cleanPrefs>>();
  for (let i = 0; i < keys.length; i += 90) {
    const part = keys.slice(i, i + 90);
    const r = await env.DB.prepare(`SELECT school_key, steps FROM school_prefs WHERE steps IS NOT NULL AND school_key IN (${part.map(() => '?').join(',')})`).bind(...part).all<any>().catch(() => ({ results: [] as any[] }));
    for (const x of r.results) { try { prefs.set(x.school_key, cleanPrefs(JSON.parse(x.steps))); } catch { /* skip */ } }
  }
  const krNext = (r: { values: Record<string, unknown>; stageId: string }) => {
    const steps = stepsFor(prefs.get(schoolKey(r.values) || '') || cleanPrefs(null));
    const i = steps.findIndex((s) => s.key === currentStep(steps, r.stageId));
    const s = i >= 0 ? steps[i + 1] : undefined;
    const st = s?.stage ? stageOf(portal, s.stage) : undefined;
    return st ? { id: st.id, name: st.name, sort: st.sort, color: st.color, semantics: st.semantics } : undefined;
  };
  const out = rows.map((r) => {
    const pipe = pipelineOf(portal, r.entityTypeId, r.categoryId);
    const next = isKrApp(r) ? krNext(r) : pipe ? nextStage(pipe, r.stageId) : undefined;
    const defs = portal.fields[String(r.entityTypeId)] || {};
    const missing = next ? [...requiredAt(portal, r.entityTypeId, r.categoryId, next.id)
      .filter((code) => code.startsWith('UF_') && isEmpty(r.values[code], defs[code]?.type)),
      ...otherNamesMissing(r.entityTypeId, r.values, isOther).filter((code) => code in defs)] : [];
    return { ...r, next: next ? { id: next.id, name: next.name } : null, missing, stale: Date.parse(r.updatedTime) < weekAgo };
  });
  let tasks: any[] = [];
  try {
    const t = await bx<{ tasks: any[] }>(env, 'tasks.task.list', { filter: { RESPONSIBLE_ID: persona.bitrixUserId, '!REAL_STATUS': [4, 5] }, select: ['ID', 'TITLE', 'DEADLINE', 'STATUS', 'UF_CRM_TASK'], order: { DEADLINE: 'ASC' } });
    tasks = (t.tasks || []).map((x) => ({ id: Number(x.id ?? x.ID), title: x.title ?? x.TITLE, deadline: x.deadline ?? x.DEADLINE, crm: x.ufCrmTask ?? x.UF_CRM_TASK ?? [] }));
  } catch { /* tasks scope missing: fine */ }
  return c.json({ rows: out, tasks });
});

/** The home screen's warm bits: this week's wins and how many students the person helped move forward. */
api.get('/cheer', async (c) => c.json(await cheer(c.env, await getPortal(c.env), c.get('persona'), c.req.query('team') || undefined)));

api.get('/log', async (c) => {
  const persona = c.get('persona');
  const et = num(c.req.query('entityTypeId'));
  const id = num(c.req.query('itemId'));
  if (et && id) return c.json(await readLog(c.env, { entityTypeId: et, itemId: id }));
  if (!isManager(persona)) return c.json({ error: 'forbidden' }, 403);
  const rows = await readLog(c.env, { actor: c.req.query('actor') || undefined, limit: 300 });
  if (persona.role === 'admin') return c.json(rows);
  // Managers see their teams' people
  const staff = await c.env.DB.prepare('SELECT email, teams FROM staff').all<{ email: string; teams: string }>();
  const mine = new Set(staff.results.filter((s) => s.teams.split(',').some((t) => persona.teams.includes(t))).map((s) => s.email));
  return c.json(rows.filter((r: any) => mine.has(r.actor_email)));
});

api.post('/bitrix/disconnect', async (c) => {
  await disconnect(c.env, c.get('actual').email);
  return c.json({ ok: true });
});
