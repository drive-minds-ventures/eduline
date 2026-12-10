import type { Context } from 'hono';
import type { AppEnv, Env } from './env';
import { otherChecker } from './lists';
import { otherNamesMissing, OTHER_SCHOOL_NAME } from '../shared/fieldmeta';
import { bx, batch, BitrixError, isDemo } from './bitrix/client';
import { userToken } from './bitrix/oauth';
import { canConfirmFee, canEdit, canRead, scopesFor, sensitiveGroupsFor, teamScopes, WHERE_FIELDS, whereOk, type Persona, type RecordRef } from '../shared/perms';
import { TEAMS, SP, type Scope } from '../shared/teams';
import { sensitiveGroup } from '../shared/sensitive';
import {
  SYSTEM_FIELDS, fieldValue, missingFor, pipelineOf, requiredAt, entityTitle, stageOf, type Portal, type FieldDef,
} from '../shared/portal';
import { logAction, type Change } from './log';
import { KR } from '../shared/krflow';
import { entryRule, guardsBroken, FORMS_OWNED } from '../shared/process';

export const BASE_SELECT = ['id', 'title', 'stageId', 'categoryId', 'assignedById', 'updatedTime', 'createdTime', 'movedTime', 'contactId', 'parentId2', 'opportunity'];

/** crm.item's camelCase name of a custom field (UF_CRM_23_REFUND_TYPE → ufCrm23RefundType), for reads made without useOriginalUfNames. */
const camelUf = (code: string) => code.toLowerCase().replace(/_([a-z0-9])/g, (_, c: string) => c.toUpperCase());

export const refOf = (et: number, item: any): RecordRef => {
  const ref: RecordRef = { entityTypeId: et, categoryId: Number(item.categoryId ?? 0), stageId: item.stageId, assignedById: item.assignedById === undefined ? undefined : Number(item.assignedById) || null };
  const fields = WHERE_FIELDS[et];
  if (fields) ref.values = Object.fromEntries(fields.map((f) => [f, item[f] ?? item[camelUf(f)] ?? null]));
  return ref;
};

// ---------- cache versions: bumped by writes and by Bitrix24 events, so lists refetch
export async function bump(env: Env, entityTypeId: number) {
  await env.CACHE.put(`ver:${entityTypeId}`, String(Date.now())).catch(() => undefined);
}
async function versions(env: Env, types: number[]) {
  const vals = await Promise.all(types.map((t) => env.CACHE.get(`ver:${t}`).catch(() => null)));
  return vals.map((v) => v || '0').join('.');
}

// ---------- sensitive fields
export function hiddenCodes(portal: Portal, persona: Persona, entityTypeId: number): Set<string> {
  const allowed = sensitiveGroupsFor(persona);
  const out = new Set<string>();
  for (const [code, f] of Object.entries(portal.fields[String(entityTypeId)] || {})) {
    const g = sensitiveGroup(code, f.label, f.type);
    if (g && !allowed.includes(g)) out.add(code);
  }
  return out;
}

function strip(obj: Record<string, unknown>, hidden: Set<string>) {
  const out: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(obj)) if (!hidden.has(k)) out[k] = v;
  return out;
}

// ---------- users
export async function getUsers(env: Env): Promise<{ id: number; name: string; email: string; active: boolean }[]> {
  const cached = await env.CACHE.get('users:v1', 'json').catch(() => null);
  if (cached) return cached as any;
  const all: any[] = [];
  for (let start = 0; start < 1000; start += 50) {
    const r = await bx<any[]>(env, 'user.get', { FILTER: { ACTIVE: true, USER_TYPE: 'employee' }, start });
    all.push(...r);
    if (r.length < 50) break;
  }
  const users = all.map((u) => ({ id: Number(u.ID), name: [u.NAME, u.LAST_NAME].filter(Boolean).join(' ') || u.EMAIL, email: String(u.EMAIL || '').toLowerCase(), active: u.ACTIVE !== false }));
  await env.CACHE.put('users:v1', JSON.stringify(users), { expirationTtl: 3600 }).catch(() => undefined);
  return users;
}

// ---------- lists
export interface ListQuery {
  team?: string; mine?: boolean; entityTypeId?: number; categoryId?: number; stage?: string;
  active?: boolean; text?: string; columns?: string[]; includeReadOnly?: boolean; assignedTo?: number;
  categoryIds?: number[];
  /** For smart-process rows: fields of the parent deal to bring along. */
  parentColumns?: string[];
  /** Fields of the student (contact) to bring along: LAST_NAME, NAME, BIRTHDATE, UF_… */
  contactColumns?: string[];
}

/** Contact fields that a list may ask for, besides the contact's own UF_ fields. */
export const CONTACT_BASIC = ['LAST_NAME', 'NAME', 'SECOND_NAME', 'BIRTHDATE'];
/** System fields a list may ask for, by entity type: the deal's "Тайлбар" (notes) column. */
const LIST_SYSTEM: Record<string, { item: string; types: number[] }> = { COMMENTS: { item: 'comments', types: [2] } };

export function scopesForQuery(persona: Persona, q: ListQuery): Scope[] {
  let scopes: Scope[];
  if (q.team) {
    const t = TEAMS.find((x) => x.id === q.team);
    if (!t) return [];
    if (persona.role !== 'admin' && !persona.teams.includes(t.id)) return [];
    scopes = teamScopes(persona, t);
  } else if (persona.role === 'admin') {
    // Admins: every team's pipelines, whole pipelines (no queue stage limits)
    scopes = TEAMS.flatMap((t) => t.scopes).map((s) => ({ entityTypeId: s.entityTypeId, categoryId: s.categoryId, access: 'edit' as const }));
  } else {
    scopes = scopesFor(persona).filter((s) => s.entityTypeId !== -1 && s.entityTypeId !== SP.SEASONS);
  }
  if (q.entityTypeId !== undefined) scopes = scopes.filter((s) => s.entityTypeId === q.entityTypeId);
  if (q.categoryId !== undefined) scopes = scopes.filter((s) => s.categoryId === q.categoryId);
  if (q.categoryIds?.length) scopes = scopes.filter((s) => q.categoryIds!.includes(s.categoryId));
  if (!q.includeReadOnly && q.categoryId === undefined) scopes = scopes.filter((s) => s.access === 'edit');
  // One query per pipeline: merge queue stages of the same pipeline (own-records scopes and field conditions stay separate)
  const merged = new Map<string, Scope>();
  for (const s of scopes) {
    const k = `${s.entityTypeId}:${s.categoryId}:${s.own ? 'own' : 'all'}:${s.where ? JSON.stringify(s.where) : ''}`;
    const prev = merged.get(k);
    if (!prev) merged.set(k, { ...s, stages: s.stages ? [...s.stages] : undefined });
    else if (prev.stages && s.stages) prev.stages.push(...s.stages);
    else prev.stages = undefined;
  }
  return [...merged.values()];
}

export async function listRecords(env: Env, portal: Portal, persona: Persona, q: ListQuery) {
  const scopes = scopesForQuery(persona, q);
  const queries = scopes.map((s) => {
    const pipe = pipelineOf(portal, s.entityTypeId, s.categoryId);
    const filter: Record<string, unknown> = { categoryId: s.categoryId };
    let stages: string[] | undefined = s.stages;
    if (q.stage) stages = (stages || [q.stage]).filter((x) => x === q.stage);
    else if (q.active !== false && !stages && pipe) stages = pipe.stages.filter((x) => x.semantics === 'process').map((x) => x.id);
    if (stages) filter['@stageId'] = stages.length ? stages : ['__none__'];
    if (q.mine && persona.bitrixUserId) filter.assignedById = persona.bitrixUserId;
    // Consultants see only their own students, as in Bitrix24 (role permission "SELF")
    if (s.own) filter.assignedById = persona.bitrixUserId ?? -1;
    if (q.assignedTo) filter.assignedById = q.assignedTo;
    if (q.text) filter['%title'] = q.text;
    // A team that sees only some types of record (the Seoul accountant: Seoul service-fee refunds)
    if (s.where?.in) filter[`@${s.where.field}`] = s.where.in;
    if (s.where?.notIn) filter[`!@${s.where.field}`] = s.where.notIn;
    const hidden = hiddenCodes(portal, persona, s.entityTypeId);
    const defs = portal.fields[String(s.entityTypeId)] || {};
    const extra = (q.columns || []).filter((c) => c.startsWith('UF_') && defs[c] && !hidden.has(c));
    const sys = (q.columns || []).filter((c) => LIST_SYSTEM[c]?.types.includes(s.entityTypeId));
    return { scope: s, params: { entityTypeId: s.entityTypeId, filter, select: [...BASE_SELECT, ...(WHERE_FIELDS[s.entityTypeId] || []), ...extra, ...sys.map((c) => LIST_SYSTEM[c].item)], order: { updatedTime: 'DESC' }, useOriginalUfNames: 'Y' }, extra, sys };
  });
  if (!queries.length) return { rows: [], truncated: false };

  const cacheKey = `list:${await versions(env, [...new Set(scopes.map((s) => s.entityTypeId)), 3])}:${persona.role}:${persona.teams.join(',')}:${persona.bitrixUserId}:${JSON.stringify(q)}`;
  const hit = await env.CACHE.get(await sha(cacheKey), 'json').catch(() => null);
  if (hit) return hit as { rows: any[]; truncated: boolean };

  const MAX_PER_PIPE = 1000;
  const first = await batch(env, Object.fromEntries(queries.map((x, i) => [`q${i}`, ['crm.item.list', { ...x.params, start: 0 }]])));
  const more: Record<string, [string, Record<string, unknown>]> = {};
  queries.forEach((x, i) => {
    const total = Math.min(first.totals[`q${i}`] ?? 0, MAX_PER_PIPE);
    for (let start = 50; start < total; start += 50) more[`q${i}_${start}`] = ['crm.item.list', { ...x.params, start }];
  });
  const rest = Object.keys(more).length ? await batch(env, more) : { results: {} as Record<string, any> };
  let truncated = false;
  const rows: any[] = [];
  const seen = new Set<string>();
  queries.forEach((x, i) => {
    if ((first.totals[`q${i}`] ?? 0) > MAX_PER_PIPE) truncated = true;
    const items = [...((first.results[`q${i}`] as any)?.items || [])];
    for (let start = 50; start < MAX_PER_PIPE; start += 50) items.push(...((rest.results[`q${i}_${start}`] as any)?.items || []));
    for (const it of items) {
      const ref = refOf(x.scope.entityTypeId, it);
      if (!whereOk(x.scope, ref)) continue; // the filter above already did this; checked again here in case Bitrix24 ignored it
      if (seen.has(`${x.scope.entityTypeId}:${it.id}`)) continue;
      seen.add(`${x.scope.entityTypeId}:${it.id}`);
      rows.push({
        key: `${x.scope.entityTypeId}:${it.id}`, entityTypeId: x.scope.entityTypeId, id: Number(it.id), title: it.title,
        stageId: it.stageId, categoryId: Number(it.categoryId ?? 0), assignedById: Number(it.assignedById) || null,
        updatedTime: it.updatedTime, createdTime: it.createdTime, movedTime: it.movedTime || it.updatedTime, contactId: Number(it.contactId) || null,
        parentId2: Number(it.parentId2) || null, opportunity: it.opportunity ?? null,
        values: { ...Object.fromEntries(x.extra.map((c) => [c, it[c] ?? null])), ...Object.fromEntries(x.sys.map((c) => [c, it[LIST_SYSTEM[c].item] ?? null])) },
        canEdit: canEdit(persona, ref),
      });
    }
  });
  const contactHidden = hiddenCodes(portal, persona, 3);
  const contactDefs = portal.fields['3'] || {};
  await attachContacts(env, rows, (q.contactColumns || []).filter((c) => CONTACT_BASIC.includes(c) || (c.startsWith('UF_') && contactDefs[c] && !contactHidden.has(c))));
  if (q.parentColumns?.length) await attachParents(env, portal, persona, rows, q.parentColumns);
  rows.sort((a, b) => String(b.updatedTime).localeCompare(String(a.updatedTime)));
  const value = { rows, truncated };
  await env.CACHE.put(await sha(cacheKey), JSON.stringify(value), { expirationTtl: 60 }).catch(() => undefined);
  return value;
}

async function sha(s: string) {
  const d = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(s));
  return 'c:' + [...new Uint8Array(d)].slice(0, 16).map((b) => b.toString(16).padStart(2, '0')).join('');
}

/** Bring the parent deal's title, stage and chosen fields onto smart-process rows. */
async function attachParents(env: Env, portal: Portal, persona: Persona, rows: any[], cols: string[]) {
  const hidden = hiddenCodes(portal, persona, 2);
  const defs = portal.fields['2'] || {};
  const select = ['id', 'title', 'stageId', 'categoryId', 'assignedById', ...cols.filter((c) => c.startsWith('UF_') && defs[c] && !hidden.has(c))];
  const ids = [...new Set(rows.filter((r) => r.entityTypeId !== 2 && r.parentId2).map((r) => r.parentId2))] as number[];
  if (!ids.length) return;
  const cmds: Record<string, [string, Record<string, unknown>]> = {};
  for (let i = 0; i < ids.length; i += 50) cmds[`p${i}`] = ['crm.item.list', { entityTypeId: 2, filter: { '@id': ids.slice(i, i + 50) }, select, useOriginalUfNames: 'Y' }];
  const { results } = await batch(env, cmds);
  const byId = new Map<number, any>();
  for (const v of Object.values(results)) for (const d of (v as any)?.items || []) byId.set(Number(d.id), d);
  for (const r of rows) {
    const d = r.parentId2 ? byId.get(r.parentId2) : null;
    if (d && canRead(persona, refOf(2, d))) r.parent = { id: Number(d.id), title: d.title, stageId: d.stageId, values: Object.fromEntries(select.slice(5).map((c) => [c, d[c] ?? null])) };
  }
}

export async function attachContacts(env: Env, rows: { contactId: number | null; contact?: unknown }[], extra: string[] = []) {
  const ids = [...new Set(rows.map((r) => r.contactId).filter(Boolean))] as number[];
  if (!ids.length) return;
  const cmds: Record<string, [string, Record<string, unknown>]> = {};
  const select = [...new Set(['ID', 'NAME', 'LAST_NAME', 'PHONE', 'EMAIL', ...extra])];
  for (let i = 0; i < ids.length; i += 50) cmds[`c${i}`] = ['crm.contact.list', { filter: { '@ID': ids.slice(i, i + 50) }, select }];
  const { results } = await batch(env, cmds);
  const byId = new Map<number, any>();
  for (const list of Object.values(results)) for (const c of (list as any[]) || []) byId.set(Number(c.ID), c);
  for (const r of rows) {
    const c = r.contactId ? byId.get(r.contactId) : null;
    if (c) r.contact = {
      id: Number(c.ID), name: [c.LAST_NAME, c.NAME].filter(Boolean).join(' '), phone: c.PHONE?.[0]?.VALUE || '', email: c.EMAIL?.[0]?.VALUE || '',
      ...(extra.length ? { values: Object.fromEntries(extra.map((k) => [k, c[k] ?? null])) } : {}),
    };
  }
}

// ---------- one record
const CHILD_TYPES = [SP.SURGALT, SP.D4, SP.D2_MN, SP.D2_KR, SP.CLASSES, SP.ALUMNI, SP.REFUND];

export async function getRecord(env: Env, portal: Portal, persona: Persona, et: number, id: number) {
  const { item } = await bx<{ item: any }>(env, 'crm.item.get', { entityTypeId: et, id, useOriginalUfNames: 'Y' });
  const ref = refOf(et, item);
  if (!canRead(persona, ref)) throw new BitrixError('forbidden', 'You can’t open this record.', 403);
  const hidden = hiddenCodes(portal, persona, et);
  const contactHidden = hiddenCodes(portal, persona, 3);

  const cmds: Record<string, [string, Record<string, unknown>]> = {};
  if (item.contactId) cmds.contact = ['crm.contact.get', { id: item.contactId }];
  if (item.parentId2) cmds.parent = ['crm.item.get', { entityTypeId: 2, id: item.parentId2 }];
  const childSelect = ['id', 'title', 'stageId', 'categoryId', 'assignedById', 'updatedTime', 'movedTime'];
  if (et === 2) for (const t of CHILD_TYPES) cmds[`ch${t}`] = ['crm.item.list', { entityTypeId: t, filter: { parentId2: id }, select: [...childSelect, ...(WHERE_FIELDS[t] || [])], useOriginalUfNames: 'Y' }];
  // The same student's other items in this smart process (1. Сургууль, 2. Виз…), for the journey strip
  if (et !== 2 && item.parentId2) cmds.siblings = ['crm.item.list', { entityTypeId: et, filter: { parentId2: item.parentId2 }, select: [...childSelect, ...(WHERE_FIELDS[et] || [])], useOriginalUfNames: 'Y' }];
  // The open-channel chat with the student lives on the deal
  const dealId = et === 2 ? id : Number(item.parentId2) || 0;
  if (dealId) cmds.chat = ['imopenlines.crm.chat.getLastId', { CRM_ENTITY_TYPE: 'DEAL', CRM_ENTITY: dealId }];
  cmds.comments = ['crm.timeline.comment.list', { filter: { ENTITY_ID: id, ENTITY_TYPE: timelineType(et) }, select: ['ID', 'CREATED', 'AUTHOR_ID', 'COMMENT'], order: { CREATED: 'DESC' } }];
  const { results } = Object.keys(cmds).length ? await batch(env, cmds) : { results: {} as Record<string, any> };

  const children: any[] = [];
  if (et === 2) for (const t of CHILD_TYPES) for (const ch of (results[`ch${t}`] as any)?.items || []) {
    const r = refOf(t, ch);
    if (canRead(persona, r)) children.push({ entityTypeId: t, id: Number(ch.id), title: ch.title, stageId: ch.stageId, categoryId: r.categoryId, assignedById: Number(ch.assignedById) || null, updatedTime: ch.updatedTime, movedTime: ch.movedTime || ch.updatedTime, typeTitle: entityTitle(portal, t), canEdit: canEdit(persona, r) });
  }
  const siblings = ((results.siblings as any)?.items || []).filter((x: any) => Number(x.id) !== id).map((x: any) => {
    const r = refOf(et, x);
    return { entityTypeId: et, id: Number(x.id), title: x.title, stageId: x.stageId, categoryId: r.categoryId, canRead: canRead(persona, r) };
  });
  const parentItem = (results.parent as any)?.item;
  const parent = parentItem ? { entityTypeId: 2, id: Number(parentItem.id), title: parentItem.title, stageId: parentItem.stageId, canRead: canRead(persona, refOf(2, parentItem)) } : null;
  const c = results.contact as any;
  const base = String(env.PORTAL_URL || '').replace(/\/$/, '');
  const chatId = Number(results.chat) || 0;
  const imol = ((c?.IM || []) as any[]).map((x) => String(x.VALUE || '')).filter((v) => v.startsWith('imol|'));
  const chat = chatId ? { url: `${base}/online/?IM_DIALOG=chat${chatId}` }
    : imol.length ? { url: `${base}/online/?IM_DIALOG=${encodeURIComponent(imol[imol.length - 1])}` } : null;
  const contact = c ? {
    id: Number(c.ID), name: [c.LAST_NAME, c.NAME, c.SECOND_NAME].filter(Boolean).join(' '),
    phones: (c.PHONE || []).map((p: any) => p.VALUE), emails: (c.EMAIL || []).map((p: any) => p.VALUE),
    values: strip(Object.fromEntries(Object.entries(c).filter(([k]) => k.startsWith('UF_'))), contactHidden),
  } : null;

  const pipe = pipelineOf(portal, et, ref.categoryId);
  const required: Record<string, string[]> = {};
  for (const s of pipe?.stages || []) required[s.id] = requiredAt(portal, et, ref.categoryId, s.id).filter((code) => !hidden.has(code));

  const values: Record<string, unknown> = {};
  for (const code of Object.keys(portal.fields[String(et)] || {})) if (!hidden.has(code)) values[code] = item[code] ?? null;
  for (const code of Object.keys(SYSTEM_FIELDS)) values[code] = fieldValue(item, code) ?? null;

  const comments = ((results.comments as any[]) || []).slice(0, 30).map((x) => ({ id: Number(x.ID), at: x.CREATED, authorId: Number(x.AUTHOR_ID) || null, text: String(x.COMMENT || '') }));

  return {
    entityTypeId: et, id, title: item.title, stageId: item.stageId, categoryId: ref.categoryId,
    assignedById: Number(item.assignedById) || null, createdTime: item.createdTime, updatedTime: item.updatedTime,
    movedTime: item.movedTime || item.updatedTime, comments,
    typeTitle: entityTitle(portal, et), values, hidden: [...hidden], contact, parent, children, siblings, chat, required,
    card: portal.cards[`${et}:${ref.categoryId}`] || [],
    canEdit: canEdit(persona, ref), isTest: [item.title, parentItem?.title].some((t) => String(t || '').startsWith('[ТЕСТ]')),
  };
}

// ---------- writes
const SYSTEM_WRITABLE = ['TITLE', 'ASSIGNED_BY_ID', 'COMMENTS', 'OPPORTUNITY'];

export function toItemFields(portal: Portal, persona: Persona, et: number, input: Record<string, unknown>) {
  const defs = portal.fields[String(et)] || {};
  const hidden = hiddenCodes(portal, persona, et);
  const out: Record<string, unknown> = {};
  const bad: string[] = [];
  for (const [code, v] of Object.entries(input)) {
    if (SYSTEM_WRITABLE.includes(code)) { out[SYSTEM_FIELDS[code].item] = v; continue; }
    const d: FieldDef | undefined = defs[code];
    if (!d || d.readonly || hidden.has(code) || d.type === 'file') { bad.push(code); continue; }
    out[code] = v;
  }
  return { fields: out, bad };
}

export async function writeRecord(c: Context<AppEnv>, portal: Portal, et: number, id: number, input: Record<string, unknown>, stageId?: string, opts: { allowUnpaid?: boolean } = {}) {
  const env = c.env;
  const persona = c.get('persona');
  const actual = c.get('actual');
  const { item } = await bx<{ item: any }>(env, 'crm.item.get', { entityTypeId: et, id, useOriginalUfNames: 'Y' });
  const ref = refOf(et, item);
  if (!canEdit(persona, ref)) throw new BitrixError('forbidden', 'You can view this record but not change it.', 403);
  // D2 Korea: accounting, a manager or a Seoul consultant confirms the fee (4.2 → БАТАЛГААЖСАН); anyone else who goes
  // ahead before the student pays uses /api/flow/deal/:id/defer-fee, which leaves a reminder on the deal.
  if (et === 2 && item.stageId === KR.FEE && stageId === KR.WON && !canConfirmFee(persona) && !opts.allowUnpaid) {
    throw new BitrixError('fee_confirm', 'Only accounting, a manager or the Seoul team can confirm the fee. To go ahead before the student pays, use “Continue unpaid”.', 403);
  }

  const { fields, bad } = toItemFields(portal, persona, et, input);
  // The contract confirmation belongs to eduline-forms; only demo mode and [ТЕСТ] students may fake it here
  const isTest = String(item.title || '').startsWith('[ТЕСТ]');
  if (!isDemo(env) && !isTest) bad.push(...Object.keys(input).filter((code) => FORMS_OWNED.has(code) && !bad.includes(code)));
  if (bad.length) throw new BitrixError('bad_fields', `These fields can't be changed here: ${bad.join(', ')}`, 400);

  if (stageId) {
    const pipe = pipelineOf(portal, et, ref.categoryId);
    if (!pipe?.stages.some((s) => s.id === stageId)) throw new BitrixError('bad_stage', 'That stage is not in this pipeline.', 400);
    const after = { ...item, ...fields };
    const isOther = await otherChecker(env, portal, [et]);
    const defs = portal.fields[String(et)] || {};
    const missing = [...new Set([...missingFor(portal, et, after, stageId),
      ...otherNamesMissing(et, Object.fromEntries(Object.entries(OTHER_SCHOOL_NAME[String(et)] || {}).flat().map((code) => [code, fieldValue(after, code)])), isOther)
        .filter((code) => code in defs)])];
    if (missing.length) {
      const err = new BitrixError('missing_fields', 'Fill the required fields first.', 422);
      (err as any).missing = missing;
      throw err;
    }
    // Bitrix24's own trigger would never move this student there (e.g. stage 3 is closed while the parents stay in
    // Korea illegally). A manager can still decide to.
    if (persona.role === 'staff' && guardsBroken(entryRule(portal, et, stageId, item.stageId), after).length) {
      throw new BitrixError('not_eligible', 'Bitrix24 would not move this student to that stage. Ask your manager.', 403);
    }
    fields.stageId = stageId;
  }
  if (!Object.keys(fields).length) return { item, changes: [] as Change[], via: 'person' as const };

  const token = await userToken(env, actual.email);
  const mustBePerson = (env.WRITE_MODE || 'user-preferred') === 'user-required' && !isDemo(env);
  if (!token && mustBePerson) throw new BitrixError('connect_bitrix', 'Connect your Bitrix24 account to make changes.', 409);
  const via: 'person' | 'webhook' = token || isDemo(env) && actual.bitrix_user_id ? 'person' : 'webhook';

  const defs = portal.fields[String(et)] || {};
  const changes: Change[] = Object.keys(input).map((code) => ({ code, label: defs[code]?.label || SYSTEM_FIELDS[code]?.label || code, before: fieldValue(item, code) ?? null, after: input[code] }));
  if (stageId) changes.push({ code: 'STAGE', label: 'Үе шат', before: stageOf(portal, item.stageId)?.name || item.stageId, after: stageOf(portal, stageId)?.name || stageId });

  try {
    const r = await bx<{ item: any }>(env, 'crm.item.update', { entityTypeId: et, id, fields, useOriginalUfNames: 'Y' }, token || undefined);
    await logAction(env, { actual, persona }, { action: stageId ? 'stage' : 'update', entityTypeId: et, itemId: id, title: item.title, changes, via });
    if (via === 'webhook' && stageId) await timelineComment(env, et, id, `${actual.name} via dashboard: ${changes.map((x) => `${x.label} → ${fmt(x.after)}`).join('; ')}`);
    await bump(env, et);
    return { item: r.item, changes, via };
  } catch (e) {
    await logAction(env, { actual, persona }, { action: stageId ? 'stage' : 'update', entityTypeId: et, itemId: id, title: item.title, changes, via, ok: false, error: (e as Error).message });
    throw e;
  }
}

const fmt = (v: unknown) => (Array.isArray(v) ? v.join(', ') : v === null || v === undefined ? '—' : String(v));

export const timelineType = (et: number) => (et === 2 ? 'deal' : et === 3 ? 'contact' : `dynamic_${et}`);

export async function timelineComment(env: Env, et: number, id: number, text: string, token?: string) {
  try {
    await bx(env, 'crm.timeline.comment.add', { fields: { ENTITY_ID: id, ENTITY_TYPE: timelineType(et), COMMENT: text } }, token);
    return true;
  } catch { return false; /* a missing comment must never block the change itself */ }
}

/** A note on the record's Bitrix24 timeline, in the person's name when they connected Bitrix24. */
export async function addNote(c: Context<AppEnv>, et: number, id: number, text: string) {
  const env = c.env;
  const persona = c.get('persona');
  const actual = c.get('actual');
  const { item } = await bx<{ item: any }>(env, 'crm.item.get', { entityTypeId: et, id });
  if (!canRead(persona, refOf(et, item))) throw new BitrixError('forbidden', 'You can’t open this record.', 403);
  const clean = text.trim().slice(0, 4000);
  if (!clean) throw new BitrixError('empty', 'Write something first.', 400);
  const token = (await userToken(env, actual.email)) || undefined;
  const via: 'person' | 'webhook' = token ? 'person' : 'webhook';
  const ok = await timelineComment(env, et, id, token ? clean : `${actual.name} (dashboard): ${clean}`, token);
  await logAction(env, { actual, persona }, { action: 'note', entityTypeId: et, itemId: id, title: item.title, changes: [{ code: 'NOTE', label: 'Тэмдэглэл', before: null, after: clean }], via, ok, error: ok ? undefined : 'Bitrix24 did not accept the comment' });
  if (!ok) throw new BitrixError('note_failed', 'Bitrix24 did not accept the note. Try again.', 502);
  return { via };
}

// ---------- the student's own (contact) fields, changed from a record they belong to
const CONTACT_WRITABLE = ['LAST_NAME', 'NAME', 'SECOND_NAME', 'BIRTHDATE'];

export async function writeContact(c: Context<AppEnv>, portal: Portal, et: number, id: number, input: Record<string, unknown>) {
  const env = c.env;
  const persona = c.get('persona');
  const actual = c.get('actual');
  const { item } = await bx<{ item: any }>(env, 'crm.item.get', { entityTypeId: et, id, useOriginalUfNames: 'Y' });
  if (!canEdit(persona, refOf(et, item))) throw new BitrixError('forbidden', 'You can view this record but not change it.', 403);
  const contactId = Number(item.contactId) || 0;
  if (!contactId) throw new BitrixError('no_contact', 'This record has no student contact.', 400);
  const defs = portal.fields['3'] || {};
  const hidden = hiddenCodes(portal, persona, 3);
  const fields: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(input)) {
    if (CONTACT_WRITABLE.includes(k) || (k.startsWith('UF_') && defs[k] && !defs[k].readonly && !hidden.has(k))) fields[k] = v;
    else throw new BitrixError('bad_fields', `This field can't be changed here: ${k}`, 400);
  }
  const before = await bx<any>(env, 'crm.contact.get', { id: contactId });
  const token = await userToken(env, actual.email);
  const via: 'person' | 'webhook' = token || (isDemo(env) && actual.bitrix_user_id) ? 'person' : 'webhook';
  const changes: Change[] = Object.keys(fields).map((k) => ({ code: `CONTACT.${k}`, label: defs[k]?.label || k, before: before?.[k] ?? null, after: fields[k] }));
  await bx(env, 'crm.contact.update', { id: contactId, fields }, token || undefined);
  await logAction(env, { actual, persona }, { action: 'update', entityTypeId: et, itemId: id, title: item.title, changes, via });
  await bump(env, et);
  return { changes, via };
}
