// Admin → Test students: make a dummy student in any pipeline, step it through the stages with made-up
// values in the required fields, then remove it and everything robots created for it.
import { Hono } from 'hono';
import type { AppEnv } from '../env';
import { bx, batch, BitrixError } from '../bitrix/client';
import { userToken } from '../bitrix/oauth';
import { getPortal } from '../portalLive';
import { logAction } from '../log';
import { bump, refOf } from '../records';
import { pipelineOf, missingFor, nextStage, SYSTEM_FIELDS, type FieldDef } from '../../shared/portal';
import { SP } from '../../shared/teams';

export const testlab = new Hono<AppEnv>();

testlab.use('*', async (c, next) => {
  if (c.get('actual').role !== 'admin') return c.json({ error: 'forbidden' }, 403);
  await next();
});

export const TEST_PREFIX = '[ТЕСТ]';
const CHILD_TYPES = [SP.SURGALT, SP.D4, SP.D2_MN, SP.D2_KR, SP.CLASSES, SP.ALUMNI, SP.REFUND, SP.INVOICE];

testlab.get('/records', async (c) => {
  const rows = await c.env.DB.prepare('SELECT * FROM test_records WHERE removed_at IS NULL ORDER BY id DESC').all<any>();
  const cmds: Record<string, [string, Record<string, unknown>]> = {};
  for (const r of rows.results) {
    cmds[`d${r.item_id}`] = ['crm.item.get', { entityTypeId: r.entity_type_id, id: r.item_id }];
    if (r.entity_type_id === 2) for (const t of CHILD_TYPES) cmds[`c${r.item_id}_${t}`] = ['crm.item.list', { entityTypeId: t, filter: { parentId2: r.item_id }, select: ['id', 'title', 'stageId', 'categoryId'] }];
  }
  const { results } = Object.keys(cmds).length ? await batch(c.env, cmds) : { results: {} as Record<string, any> };
  return c.json(rows.results.map((r) => ({
    ...r,
    stageId: (results[`d${r.item_id}`] as any)?.item?.stageId ?? null,
    gone: !(results[`d${r.item_id}`] as any)?.item,
    children: CHILD_TYPES.flatMap((t) => ((results[`c${r.item_id}_${t}`] as any)?.items || []).map((x: any) => ({ entityTypeId: t, id: Number(x.id), title: x.title, stageId: x.stageId }))),
  })));
});

testlab.post('/records', async (c) => {
  const b = await c.req.json<{ categoryId: number; email?: string; phone?: string }>();
  const env = c.env;
  const actual = c.get('actual');
  const portal = await getPortal(env);
  const pipe = pipelineOf(portal, 2, Number(b.categoryId));
  if (!pipe) return c.json({ error: 'bad_pipeline' }, 400);
  const token = (await userToken(env, actual.email)) || undefined;
  const stamp = new Date().toISOString().slice(5, 16).replace('T', ' ');
  const email = (b.email || actual.email).trim();
  const contactId = await bx<number>(env, 'crm.contact.add', { fields: {
    NAME: TEST_PREFIX, LAST_NAME: `${pipe.name} ${stamp}`,
    EMAIL: [{ VALUE: email, VALUE_TYPE: 'WORK' }],
    ...(b.phone ? { PHONE: [{ VALUE: b.phone, VALUE_TYPE: 'MOBILE' }] } : {}),
  } }, token);
  const title = `${TEST_PREFIX} ${pipe.name} · ${stamp}`;
  const { item } = await bx<{ item: any }>(env, 'crm.item.add', { entityTypeId: 2, fields: {
    title, categoryId: pipe.categoryId, stageId: pipe.stages[0].id, contactIds: [contactId],
    ...(actual.bitrix_user_id ? { assignedById: actual.bitrix_user_id } : {}),
  }, useOriginalUfNames: 'Y' }, token);
  await env.DB.prepare('INSERT INTO test_records (created_by, entity_type_id, item_id, contact_id, title) VALUES (?, 2, ?, ?, ?)')
    .bind(actual.email, Number(item.id), contactId, title).run();
  await logAction(env, { actual, persona: c.get('persona') }, { action: 'test.create', entityTypeId: 2, itemId: Number(item.id), title, via: token ? 'person' : 'webhook' });
  await bump(env, 2);
  return c.json({ ok: true, entityTypeId: 2, id: Number(item.id) });
});

/** Made-up values for the fields a test record needs before moving to a stage (nothing is saved). */
testlab.post('/fill/:et/:id', async (c) => {
  const env = c.env;
  const et = Number(c.req.param('et'));
  const id = Number(c.req.param('id'));
  const { stageId } = await c.req.json<{ stageId?: string }>().catch(() => ({ stageId: undefined }));
  const portal = await getPortal(env);
  const { item } = await bx<{ item: any }>(env, 'crm.item.get', { entityTypeId: et, id, useOriginalUfNames: 'Y' });
  const isTest = String(item.title || '').startsWith(TEST_PREFIX) || await parentIsTest(c, item);
  if (!isTest) throw new BitrixError('not_test', 'Only test records can be auto-filled.', 400);
  const pipe = pipelineOf(portal, et, refOf(et, item).categoryId);
  const target = stageId || (pipe && nextStage(pipe, item.stageId)?.id);
  if (!target) return c.json({ stageId: null, values: {}, skipped: [] });
  const defs = portal.fields[String(et)] || {};
  const values: Record<string, unknown> = {};
  const skipped: string[] = [];
  for (const code of missingFor(portal, et, item, target)) {
    const d = (defs[code] || SYSTEM_FIELDS[code]) as FieldDef | undefined;
    const v = d ? await dummy(c, d) : undefined;
    if (v === undefined) skipped.push(code); else values[code] = v;
  }
  return c.json({ stageId: target, values, skipped });
});

async function parentIsTest(c: any, item: any) {
  if (!item.parentId2) return false;
  const row = await c.env.DB.prepare('SELECT 1 FROM test_records WHERE item_id = ? AND removed_at IS NULL').bind(Number(item.parentId2)).first();
  return !!row;
}

async function dummy(c: any, d: FieldDef): Promise<unknown> {
  const today = new Date().toISOString().slice(0, 10);
  const one = (v: unknown) => (d.multiple ? [v] : v);
  switch (d.type) {
    case 'string': case 'text': return one('ТЕСТ');
    case 'integer': case 'double': return one(1);
    case 'date': return one(today);
    case 'datetime': return one(new Date().toISOString());
    case 'boolean': return 'Y';
    case 'url': return one('https://example.com');
    case 'money': return one('1|MNT');
    case 'enumeration': return d.items?.length ? one(d.items[0].id) : undefined;
    case 'employee': return one(c.get('actual').bitrix_user_id ?? undefined);
    case 'iblock_element': {
      if (!d.iblockId) return undefined;
      const r = await bx<any[]>(c.env, 'lists.element.get', { IBLOCK_TYPE_ID: 'lists', IBLOCK_ID: d.iblockId }).catch(() => []);
      return r[0] ? one(String(r[0].ID)) : undefined;
    }
    default: return undefined; // files, CRM links: fill by hand
  }
}

/** Remove every test student, its contact, and the smart-process items robots made for it. */
testlab.delete('/records', async (c) => {
  const env = c.env;
  const rows = (await env.DB.prepare('SELECT * FROM test_records WHERE removed_at IS NULL').all<any>()).results;
  let removed = 0;
  const problems: string[] = [];
  for (const r of rows) {
    try {
      if (r.entity_type_id === 2) {
        const { results } = await batch(env, Object.fromEntries(CHILD_TYPES.map((t) => [`c${t}`, ['crm.item.list', { entityTypeId: t, filter: { parentId2: r.item_id }, select: ['id'] }]])));
        for (const t of CHILD_TYPES) for (const ch of (results[`c${t}`] as any)?.items || []) {
          await bx(env, 'crm.item.delete', { entityTypeId: t, id: Number(ch.id) });
          removed++;
        }
      }
      await bx(env, 'crm.item.delete', { entityTypeId: r.entity_type_id, id: r.item_id }).catch((e) => { if (!/not found/i.test(String(e.message))) throw e; });
      if (r.contact_id) await bx(env, 'crm.contact.delete', { id: r.contact_id }).catch(() => undefined);
      removed++;
      await env.DB.prepare(`UPDATE test_records SET removed_at = datetime('now') WHERE id = ?`).bind(r.id).run();
    } catch (e) {
      problems.push(`${r.title}: ${(e as Error).message}`);
    }
  }
  await logAction(env, { actual: c.get('actual'), persona: c.get('persona') }, { action: 'test.cleanup', title: `${removed} records removed`, ok: problems.length === 0, error: problems.join('; ') || undefined });
  for (const t of [2, ...CHILD_TYPES]) await bump(env, t);
  return c.json({ removed, problems });
});
