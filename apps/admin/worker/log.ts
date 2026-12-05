import type { Env, Vars } from './env';

export interface Change { code: string; label: string; before: unknown; after: unknown }

export async function logAction(env: Env, who: { actual: Vars['actual']; persona: Vars['persona'] }, e: {
  action: string; entityTypeId?: number; itemId?: number; title?: string; changes?: Change[]; via?: 'person' | 'webhook'; ok?: boolean; error?: string;
}) {
  await env.DB.prepare(`INSERT INTO audit_log (actor_email, actor_name, view_as, action, entity_type_id, item_id, title, changes, via, ok, error)
    VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`).bind(
    who.actual.email, who.actual.name, who.persona.viewAs?.label ?? null, e.action,
    e.entityTypeId ?? null, e.itemId ?? null, e.title ?? null,
    e.changes ? JSON.stringify(e.changes) : null, e.via ?? null, e.ok === false ? 0 : 1, e.error ?? null,
  ).run();
}

export async function readLog(env: Env, opts: { entityTypeId?: number; itemId?: number; actor?: string; limit?: number }) {
  const where: string[] = [];
  const args: unknown[] = [];
  if (opts.entityTypeId && opts.itemId) { where.push('entity_type_id = ? AND item_id = ?'); args.push(opts.entityTypeId, opts.itemId); }
  if (opts.actor) { where.push('actor_email = ?'); args.push(opts.actor); }
  const sql = `SELECT * FROM audit_log ${where.length ? `WHERE ${where.join(' AND ')}` : ''} ORDER BY id DESC LIMIT ${Math.min(opts.limit ?? 100, 500)}`;
  const r = await env.DB.prepare(sql).bind(...args).all();
  return r.results.map((x: any) => ({ ...x, changes: x.changes ? JSON.parse(x.changes) : [] }));
}
