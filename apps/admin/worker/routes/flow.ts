// The D2 Korea student card (shared/krflow.ts): what the dashboard keeps beside Bitrix24, and the moves that need
// more than a plain stage change: going ahead before the fee is paid, confirming the fee, "contact later" and Revive,
// and the "plans changed" actions that move a student's university items together (cancel the contract, swap
// schools, apply again, turn down every offer). Spec: /mnt/project-files/kr-student-journey.md §4 and §6.
import { Hono } from 'hono';
import type { Context } from 'hono';
import type { AppEnv } from '../env';
import { getPortal } from '../portalLive';
import { bx, BitrixError, isDemo, listItems } from '../bitrix/client';
import { userToken } from '../bitrix/oauth';
import { refOf, writeRecord, timelineComment, bump, attachContacts, BASE_SELECT } from '../records';
import { listOptions } from '../lists';
import { logAction } from '../log';
import { canEdit, canRead, scopesFor, sensitiveGroupsFor, isManager, type Persona } from '../../shared/perms';
import { stageOf, type Portal } from '../../shared/portal';
import {
  KR, KR_SPA, F, ITEM, MN_DROPPED, MN_DONE, DEAL_SLOTS, ONLINE_DONE, SCHOOL_FIELD, OTHER_NAME, cleanPrefs, isKrDeal, beforeSubmit, isOpen27,
  needsDecision, schoolMatchKey, enumId, type CustomMaterial, type DealSlot,
} from '../../shared/krflow';
import { cleanAdmissions, ADMISSIONS_FIELDS } from '../../shared/admissions';

export const flow = new Hono<AppEnv>();

type Extras = Record<string, any>;
const ITEM_KEYS = ['exam', 'materials', 'admissions'];
const DEAL_KEYS = ['later'];
const isDate = (v: unknown) => /^\d{4}-\d{2}-\d{2}$/.test(String(v || ''));

async function loadItem(c: Context<AppEnv>, et: number, id: number) {
  const { item } = await bx<{ item: any }>(c.env, 'crm.item.get', { entityTypeId: et, id, useOriginalUfNames: 'Y' });
  return { item, ref: refOf(et, item) };
}

export async function readExtras(c: Context<AppEnv>, et: number, id: number): Promise<Extras> {
  const r = await c.env.DB.prepare('SELECT key, value, updated_by, updated_at FROM record_extras WHERE entity_type_id = ? AND item_id = ?').bind(et, id).all<any>();
  const out: Extras = {};
  for (const x of r.results) { try { out[x.key] = { ...JSON.parse(x.value), _by: x.updated_by, _at: x.updated_at }; } catch { /* skip a broken row */ } }
  return out;
}

async function putExtra(c: Context<AppEnv>, et: number, id: number, key: string, value: unknown) {
  const by = c.get('actual').name || c.get('actual').email;
  if (value === null) {
    await c.env.DB.prepare('DELETE FROM record_extras WHERE entity_type_id = ? AND item_id = ? AND key = ?').bind(et, id, key).run();
    return;
  }
  await c.env.DB.prepare(`INSERT INTO record_extras (entity_type_id, item_id, key, value, updated_by) VALUES (?1, ?2, ?3, ?4, ?5)
    ON CONFLICT(entity_type_id, item_id, key) DO UPDATE SET value = ?4, updated_by = ?5, updated_at = datetime('now')`)
    .bind(et, id, key, JSON.stringify(value), by).run();
}

const strip = (x: any) => { if (!x || typeof x !== 'object') return x; const { _by, _at, ...rest } = x; return rest; };

/** What a person may see of the extras: admissions without the sensitive fields their team can't see. */
function forPersona(p: Persona, ex: Extras) {
  const allowed = sensitiveGroupsFor(p);
  const out: Extras = { ...ex };
  if (ex.admissions) out.admissions = { ...cleanAdmissions(strip(ex.admissions), allowed), _by: ex.admissions._by, _at: ex.admissions._at };
  return out;
}

flow.get('/extras/:et/:id', async (c) => {
  const et = Number(c.req.param('et')); const id = Number(c.req.param('id'));
  const { ref } = await loadItem(c, et, id);
  if (!canRead(c.get('persona'), ref)) throw new BitrixError('forbidden', 'You can’t open this record.', 403);
  return c.json(forPersona(c.get('persona'), await readExtras(c, et, id)));
});

flow.put('/extras/:et/:id/:key', async (c) => {
  const et = Number(c.req.param('et')); const id = Number(c.req.param('id')); const key = c.req.param('key');
  const allowedKeys = et === KR_SPA.ET ? ITEM_KEYS : et === 2 ? DEAL_KEYS : [];
  if (!allowedKeys.includes(key)) throw new BitrixError('bad_key', 'This can’t be saved here.', 400);
  const persona = c.get('persona');
  const { item, ref } = await loadItem(c, et, id);
  if (!canEdit(persona, ref)) throw new BitrixError('forbidden', 'You can view this record but not change it.', 403);
  const body = await c.req.json<{ value: unknown }>();
  let value: unknown = body.value ?? null;
  const before = await readExtras(c, et, id);
  if (key === 'admissions' && value !== null) {
    // Merge: fields the person can't see stay as they were
    value = { ...strip(before.admissions || {}), ...cleanAdmissions(value, sensitiveGroupsFor(persona)) };
  } else if (key === 'exam' && value !== null) {
    value = { fromStage: String((value as any)?.fromStage || item.stageId) };
  } else if (key === 'materials' && value !== null) {
    value = Object.fromEntries(Object.entries(value as object).filter(([k]) => /^[a-z0-9_-]{1,40}$/i.test(k)).map(([k, v]) => [k, !!v]));
  } else if (key === 'later' && value !== null) {
    value = { reason: String((value as any)?.reason || '').slice(0, 1000) };
  }
  if (JSON.stringify(value ?? null).length > 20000) throw new BitrixError('too_big', 'That is too much text to save.', 400);
  await putExtra(c, et, id, key, value);
  const label = { exam: 'Шалгалтын шат', materials: 'Нэмэлт материал', admissions: 'Элсэлтийн мэдээлэл', later: 'Эргэн холбогдох шалтгаан' }[key] || key;
  const changes = key === 'admissions'
    ? Object.keys(value as object).filter((k) => (before.admissions || {})[k] !== (value as any)[k]).map((k) => ({ code: `ADM.${k}`, label: ADMISSIONS_FIELDS.find((x) => x.key === k)?.label.mn || k, before: ADMISSIONS_FIELDS.find((x) => x.key === k)?.sensitive ? '•••' : (before.admissions || {})[k] ?? null, after: ADMISSIONS_FIELDS.find((x) => x.key === k)?.sensitive ? '•••' : (value as any)[k] }))
    : [{ code: `EXTRA.${key}`, label, before: strip(before[key]) ?? null, after: value }];
  await logAction(c.env, { actual: c.get('actual'), persona }, { action: 'extra', entityTypeId: et, itemId: id, title: item.title, changes, via: 'person' });
  return c.json({ ok: true });
});

/** Copy the admissions details to the student's other university items (not the per-university fields). */
flow.post('/admissions/:id/copy', async (c) => {
  const id = Number(c.req.param('id'));
  const persona = c.get('persona');
  const { item, ref } = await loadItem(c, KR_SPA.ET, id);
  if (!canRead(persona, ref)) throw new BitrixError('forbidden', 'You can’t open this record.', 403);
  const { to } = await c.req.json<{ to: number[] }>();
  const src = strip((await readExtras(c, KR_SPA.ET, id)).admissions || {});
  const shared = Object.fromEntries(Object.entries(src).filter(([k]) => !ADMISSIONS_FIELDS.find((x) => x.key === k)?.perItem));
  const done: number[] = [];
  for (const target of [...new Set((to || []).map(Number))].filter((x) => x && x !== id).slice(0, 10)) {
    const t = await loadItem(c, KR_SPA.ET, target);
    // Only the same student's items
    if (Number(t.item.parentId2) !== Number(item.parentId2) || !canEdit(persona, t.ref)) continue;
    const cur = strip((await readExtras(c, KR_SPA.ET, target)).admissions || {});
    await putExtra(c, KR_SPA.ET, target, 'admissions', { ...cur, ...shared });
    await logAction(c.env, { actual: c.get('actual'), persona }, { action: 'extra', entityTypeId: KR_SPA.ET, itemId: target, title: t.item.title, changes: [{ code: 'ADM.copy', label: 'Элсэлтийн мэдээлэл хуулсан', before: null, after: `#${id}` }], via: 'person' });
    done.push(target);
  }
  return c.json({ ok: true, copied: done });
});

// ---------- per university: step order and extra materials
const canWorkOnItems = (p: Persona) => scopesFor(p).some((s) => s.access === 'edit' && (s.entityTypeId === -1 || (s.entityTypeId === KR_SPA.ET && (s.categoryId === KR_SPA.KR || s.categoryId === KR_SPA.MN))));
const cleanKey = (k: string) => String(k || '').slice(0, 120);

flow.get('/school/:key', async (c) => {
  const r = await c.env.DB.prepare('SELECT steps, materials, updated_by, updated_at FROM school_prefs WHERE school_key = ?').bind(cleanKey(c.req.param('key'))).first<any>();
  return c.json({
    steps: cleanPrefs(r?.steps ? JSON.parse(r.steps) : null), custom: !!r?.steps,
    materials: (r?.materials ? JSON.parse(r.materials) : []) as CustomMaterial[], by: r?.updated_by || null, at: r?.updated_at || null,
  });
});

flow.put('/school/:key', async (c) => {
  const persona = c.get('persona');
  if (!canWorkOnItems(persona)) throw new BitrixError('forbidden', 'You can’t change university settings.', 403);
  const key = cleanKey(c.req.param('key'));
  if (!key) throw new BitrixError('bad_key', 'No university.', 400);
  const b = await c.req.json<{ steps?: unknown; materials?: unknown }>();
  const cur = await c.env.DB.prepare('SELECT steps, materials FROM school_prefs WHERE school_key = ?').bind(key).first<any>();
  const steps = b.steps !== undefined ? JSON.stringify(cleanPrefs(b.steps as any)) : cur?.steps ?? null;
  const materials = b.materials !== undefined
    ? JSON.stringify((Array.isArray(b.materials) ? b.materials : []).slice(0, 30).map((m: any) => ({ id: String(m.id || '').replace(/[^a-z0-9_-]/gi, '').slice(0, 40), label: String(m.label || '').trim().slice(0, 200) })).filter((m: CustomMaterial) => m.id && m.label))
    : cur?.materials ?? null;
  const by = c.get('actual').name || c.get('actual').email;
  await c.env.DB.prepare(`INSERT INTO school_prefs (school_key, steps, materials, updated_by) VALUES (?1, ?2, ?3, ?4)
    ON CONFLICT(school_key) DO UPDATE SET steps = ?2, materials = ?3, updated_by = ?4, updated_at = datetime('now')`).bind(key, steps, materials, by).run();
  await logAction(c.env, { actual: c.get('actual'), persona }, { action: 'school.prefs', title: key, changes: [{ code: 'SCHOOL', label: 'Сургуулийн тохиргоо', before: cur ? { steps: cur.steps, materials: cur.materials } : null, after: { steps, materials } }], via: 'person' });
  return c.json({ ok: true });
});

// ---------- the fee
async function krDeal(c: Context<AppEnv>, id: number) {
  const d = await loadItem(c, 2, id);
  if (!isKrDeal(d.ref)) throw new BitrixError('bad_deal', 'This is not a D2 Korea deal.', 400);
  return d;
}

/** Go ahead with the applications before the student pays: the deal is confirmed, and a reminder stays on it. */
flow.post('/deal/:id/defer-fee', async (c) => {
  const id = Number(c.req.param('id'));
  const persona = c.get('persona');
  const { item, ref } = await krDeal(c, id);
  if (!canEdit(persona, ref)) throw new BitrixError('forbidden', 'You can view this record but not change it.', 403);
  if (item.stageId !== KR.FEE) throw new BitrixError('bad_stage', 'Only a deal waiting for the fee can go ahead unpaid.', 400);
  const b = await c.req.json<{ note?: string; due?: string }>();
  const note = String(b.note || '').trim().slice(0, 1000);
  if (!note) throw new BitrixError('note_needed', 'Write why the student goes ahead before paying.', 400);
  const due = /^\d{4}-\d{2}-\d{2}$/.test(String(b.due || '')) ? String(b.due) : null;
  const portal = await getPortal(c.env);
  await putExtra(c, 2, id, 'fee', { deferred: true, note, due, amount: Number(item.opportunity) || 0, since: new Date().toISOString().slice(0, 10) });
  await writeRecord(c, portal, 2, id, {}, KR.WON, { allowUnpaid: true });
  await timelineComment(c.env, 2, id, `${c.get('actual').name}: хураамж төлөгдөөгүй байхад үргэлжлүүлэв. ${note}${due ? ` (төлөх: ${due})` : ''}`);
  return c.json({ ok: true });
});

/** The Bitrix24 business process that sends the "payment confirmed" e-mail. The stage robot sends it only when a deal
 *  enters БАТАЛГААЖСАН with the fee date filled; a deal that went ahead unpaid is already there, so the dashboard
 *  starts it when the fee comes in. Found by name, or by KR_PAID_EMAIL_BP_ID when set. */
export const PAID_EMAIL_BP = /хураамж\s+баталгаажсан/i;
async function startPaidEmail(c: Context<AppEnv>, dealId: number): Promise<boolean> {
  try {
    let id = Number(c.env.KR_PAID_EMAIL_BP_ID) || 0;
    if (!id) {
      const list = await bx<any[]>(c.env, 'bizproc.workflow.template.list', { select: ['ID', 'NAME', 'DOCUMENT_TYPE'], filter: { DOCUMENT_TYPE: ['crm', 'CCrmDocumentDeal', 'DEAL'] } });
      id = Number((list || []).find((t) => PAID_EMAIL_BP.test(String(t.NAME || '')))?.ID) || 0;
    }
    if (!id) return false;
    await bx(c.env, 'bizproc.workflow.start', { TEMPLATE_ID: id, DOCUMENT_ID: ['crm', 'CCrmDocumentDeal', `DEAL_${dealId}`] });
    return true;
  } catch { return false; }
}

/** Accounting or a manager confirms the fee: a deal waiting at 4.2 is confirmed (the stage robot sends the e-mail);
 *  a deal that went ahead unpaid gets the fee date and the "payment confirmed" e-mail, and loses its reminder. */
flow.post('/deal/:id/fee-paid', async (c) => {
  const id = Number(c.req.param('id'));
  const persona = c.get('persona');
  if (!(isManager(persona) || persona.role === 'accountant')) throw new BitrixError('forbidden', 'Only accounting or a manager can confirm a payment.', 403);
  const { item, ref } = await krDeal(c, id);
  if (!canRead(persona, ref)) throw new BitrixError('forbidden', 'You can’t open this record.', 403);
  const b = await c.req.json<{ date?: string }>().catch(() => ({} as { date?: string }));
  const date = isDate(b.date) ? String(b.date) : new Date().toISOString().slice(0, 10);
  const portal = await getPortal(c.env);
  const ex = await readExtras(c, 2, id);
  let emailSent: boolean | null = null;
  if (item.stageId === KR.FEE) {
    await writeRecord(c, portal, 2, id, { [F.FEE_DATE]: date }, KR.WON);
  } else if (item.stageId === KR.WON && ex.fee?.deferred) {
    // Accounting may not edit Seoul deals; confirming a payment is theirs to do, so the date goes in either way
    if (canEdit(persona, ref)) await writeRecord(c, portal, 2, id, { [F.FEE_DATE]: date });
    else await systemUpdate(c, portal, 2, item, { [F.FEE_DATE]: date }, 'Хураамж төлсөн өдөр');
    emailSent = await startPaidEmail(c, id);
    if (!emailSent) await timelineComment(c.env, 2, id, `${c.get('actual').name}: хураамж төлөгдсөн (${date}). «Төлбөр баталгаажлаа» и-мэйл автоматаар явсангүй — гараар илгээнэ үү.`);
  } else throw new BitrixError('bad_stage', 'This deal is not waiting for a payment.', 400);
  if (ex.fee) await putExtra(c, 2, id, 'fee', { ...strip(ex.fee), deferred: false, paidAt: date, paidBy: c.get('actual').name });
  await logAction(c.env, { actual: c.get('actual'), persona }, { action: 'fee.paid', entityTypeId: 2, itemId: id, title: item.title, changes: [{ code: 'FEE', label: 'Хураамж', before: 'хүлээгдэж буй', after: `төлсөн ${date}${emailSent === false ? ' (и-мэйл явсангүй)' : ''}` }], via: 'person' });
  await bump(c.env, 2);
  return c.json({ ok: true, emailSent });
});

/** "Not now": move to ЭРГЭН ХОЛБОГДОХ with the reason and the date to get back in touch. Bitrix24 notifies the owner
 *  at 09:00 on that date (it reads the two deal fields). A deal already there gets the new date and is moved out and
 *  back in, because the robot sets its wait when the deal enters the stage. */
flow.post('/deal/:id/later', async (c) => {
  const id = Number(c.req.param('id'));
  const persona = c.get('persona');
  const { item, ref } = await krDeal(c, id);
  if (!canEdit(persona, ref)) throw new BitrixError('forbidden', 'You can view this record but not change it.', 403);
  const b = await c.req.json<{ reason?: string; date?: string; fields?: Record<string, unknown> }>();
  const reason = String(b.reason || '').trim().slice(0, 1000);
  if (!reason) throw new BitrixError('reason_needed', 'Write why the student can’t go ahead now.', 400);
  const date = isDate(b.date) ? String(b.date) : null;
  const portal = await getPortal(c.env);
  const fields = { ...(b.fields || {}), ...recontactFields(portal, reason, date) };
  await toLater(c, portal, item, fields);
  await putExtra(c, 2, id, 'later', { reason, date });
  await timelineComment(c.env, 2, id, `${c.get('actual').name}: эргэн холбогдох${date ? ` (${date})` : ''} — ${reason}`);
  return c.json({ ok: true });
});

/** The two ЭРГЭН ХОЛБОГДОХ fields, when the portal has them. */
function recontactFields(portal: Portal, reason: string, date: string | null): Record<string, unknown> {
  const defs = portal.fields['2'] || {};
  const out: Record<string, unknown> = {};
  if (defs[F.RECONTACT_REASON]) out[F.RECONTACT_REASON] = reason;
  if (defs[F.RECONTACT_DATE]) out[F.RECONTACT_DATE] = date || '';
  return out;
}

async function toLater(c: Context<AppEnv>, portal: Portal, deal: any, fields: Record<string, unknown>) {
  if (deal.stageId === KR.LATER) {
    await writeRecord(c, portal, 2, Number(deal.id), fields, KR.FAILED);
    await writeRecord(c, portal, 2, Number(deal.id), {}, KR.LATER);
  } else await writeRecord(c, portal, 2, Number(deal.id), fields, KR.LATER);
}

/** Revive: the student is ready again. Back to 3 Бүртгэх боломжтой (or to the consultation), the date cleared. */
flow.post('/deal/:id/revive', async (c) => {
  const id = Number(c.req.param('id'));
  const persona = c.get('persona');
  const { item, ref } = await krDeal(c, id);
  if (!canEdit(persona, ref)) throw new BitrixError('forbidden', 'You can view this record but not change it.', 403);
  if (item.stageId !== KR.LATER && item.stageId !== KR.FAILED) throw new BitrixError('bad_stage', 'Only a student on the contact-later list can be revived.', 400);
  const b = await c.req.json<{ to?: string }>().catch(() => ({} as { to?: string }));
  const to = b.to === 'consult' ? KR.CONSULT : KR.POSSIBLE;
  const portal = await getPortal(c.env);
  const defs = portal.fields['2'] || {};
  await writeRecord(c, portal, 2, id, defs[F.RECONTACT_DATE] ? { [F.RECONTACT_DATE]: '' } : {}, to);
  const ex = await readExtras(c, 2, id);
  if (ex.later) await putExtra(c, 2, id, 'later', { ...strip(ex.later), revivedAt: new Date().toISOString().slice(0, 10) });
  await timelineComment(c.env, 2, id, `${c.get('actual').name}: эргэн холбогдсон, ${to === KR.POSSIBLE ? '«Бүртгэх боломжтой»' : '«Зөвлөгөө»'} руу буцаав.`);
  return c.json({ ok: true, stageId: to });
});

// =====================================================================================================
// When plans change. Every case keeps the one deal and, unless the student stops, moves it back to 3 Бүртгэх
// боломжтой, so 4.1 makes a new contract with the new schools' prices. Before the online application of a school
// is submitted it can be dropped; after it, it can't.
// =====================================================================================================
interface Kid { id: number; categoryId: number; stageId: string; title: string; assignedById: number; values: Record<string, unknown> }

async function studentItems(c: Context<AppEnv>, dealId: number): Promise<Kid[]> {
  const { items } = await listItems(c.env, KR_SPA.ET, { parentId2: dealId }, [...BASE_SELECT, SCHOOL_FIELD, OTHER_NAME, ONLINE_DONE], { max: 100 });
  return items.map((x: any) => ({ id: Number(x.id), categoryId: Number(x.categoryId), stageId: String(x.stageId), title: x.title, assignedById: Number(x.assignedById), values: x }))
    .filter((x) => x.categoryId === KR_SPA.KR || x.categoryId === KR_SPA.MN);
}

/** University items that are past the point of no return (and still open, or chosen). */
async function submitted(c: Context<AppEnv>, portal: Portal, kids: Kid[]) {
  const yes = enumId(portal, KR_SPA.ET, ONLINE_DONE, /^тийм/i);
  const ids = kids.map((k) => k.id);
  const exam = new Map<number, string>();
  if (ids.length) {
    const r = await c.env.DB.prepare(`SELECT item_id, value FROM record_extras WHERE entity_type_id = ? AND key = 'exam' AND item_id IN (${ids.map(() => '?').join(',')})`).bind(KR_SPA.ET, ...ids).all<any>();
    for (const x of r.results) { try { exam.set(Number(x.item_id), JSON.parse(x.value).fromStage); } catch { /* skip */ } }
  }
  return kids.filter((k) => k.categoryId === KR_SPA.KR && (isOpen27(k.stageId) || k.stageId === ITEM.CHOSEN)
    && !beforeSubmit(k, yes, exam.get(k.id) === k.stageId ? true : undefined));
}

/** A school's name for matching, from the list the field uses (each deal slot has its own list). */
async function schoolName(c: Context<AppEnv>, portal: Portal, et: number, code: string, value: unknown) {
  const iblock = portal.fields[String(et)]?.[code]?.iblockId;
  if (!iblock) return String(value ?? '');
  const opts = await listOptions(c.env, iblock).catch(() => [] as { id: string; value: string }[]);
  return opts.find((o) => o.id === String(value))?.value ?? `#${value}`;
}

async function itemKey(c: Context<AppEnv>, portal: Portal, k: Kid) {
  const v = k.values[SCHOOL_FIELD];
  return schoolMatchKey(v ? await schoolName(c, portal, KR_SPA.ET, SCHOOL_FIELD, Array.isArray(v) ? v[0] : v) : '', k.values[OTHER_NAME]);
}

/** The deal slot each university item came from. */
async function slotsOf(c: Context<AppEnv>, portal: Portal, deal: any, kids: Kid[]) {
  const slots: { slot: DealSlot; key: string }[] = [];
  for (const slot of DEAL_SLOTS) {
    const v = deal[slot.school];
    if (v === null || v === undefined || v === '') continue;
    slots.push({ slot, key: schoolMatchKey(await schoolName(c, portal, 2, slot.school, Array.isArray(v) ? v[0] : v), deal[slot.other]) });
  }
  const used = new Set<number>();
  const out = new Map<number, DealSlot>();
  for (const k of kids) {
    const key = await itemKey(c, portal, k);
    const hit = slots.find((s) => s.key === key && !used.has(s.slot.n));
    if (hit) { used.add(hit.slot.n); out.set(k.id, hit.slot); }
  }
  return out;
}

/** Deal fields that empty these slots, their "item created" flags included. */
function clearSlots(portal: Portal, slots: DealSlot[]) {
  const defs = portal.fields['2'] || {};
  const out: Record<string, unknown> = {};
  for (const s of slots) {
    for (const code of [s.school, s.major, s.lang, s.other]) if (defs[code]) out[code] = '';
    if (defs[s.flag]) out[s.flag] = defs[s.flag].type === 'boolean' ? 'N' : '';
  }
  return out;
}

/** A change the dashboard makes as part of an action the person may take on the deal (closing their student's items,
 *  writing the fee date for accounting). Made as the person when they can edit the record, otherwise through the
 *  webhook (pipeline 33 belongs to the documents team); logged in the person's name either way. */
async function systemUpdate(c: Context<AppEnv>, portal: Portal, et: number, item: any, fields: Record<string, unknown>, why: string) {
  const persona = c.get('persona');
  const actual = c.get('actual');
  const mine = canEdit(persona, refOf(et, item));
  const token = mine ? await userToken(c.env, actual.email) : null;
  const via: 'person' | 'webhook' = token || (mine && isDemo(c.env)) ? 'person' : 'webhook';
  const changes = Object.entries(fields).map(([code, after]) => code === 'stageId'
    ? { code: 'STAGE', label: 'Үе шат', before: stageOf(portal, item.stageId)?.name || item.stageId, after: stageOf(portal, String(after))?.name || after }
    : { code, label: portal.fields[String(et)]?.[code]?.label || code, before: item[code] ?? null, after });
  try {
    await bx(c.env, 'crm.item.update', { entityTypeId: et, id: Number(item.id), fields, useOriginalUfNames: 'Y' }, token || undefined);
    await logAction(c.env, { actual, persona }, { action: fields.stageId ? 'stage' : 'update', entityTypeId: et, itemId: Number(item.id), title: item.title, changes, via });
    if (via === 'webhook') await timelineComment(c.env, et, Number(item.id), `${actual.name} via dashboard: ${why}`);
    return true;
  } catch (e) {
    await logAction(c.env, { actual, persona }, { action: 'stage', entityTypeId: et, itemId: Number(item.id), title: item.title, changes, via, ok: false, error: (e as Error).message });
    return false;
  }
}

async function moveKids(c: Context<AppEnv>, portal: Portal, kids: Kid[], stageId: (k: Kid) => string | null, why: string) {
  const moved: number[] = []; const failed: number[] = [];
  for (const k of kids) {
    const to = stageId(k);
    if (!to || to === k.stageId) continue;
    (await systemUpdate(c, portal, KR_SPA.ET, { ...k.values, id: k.id, stageId: k.stageId, categoryId: k.categoryId, title: k.title }, { stageId: to }, why) ? moved : failed).push(k.id);
  }
  if (moved.length) await bump(c.env, KR_SPA.ET);
  return { moved, failed };
}

/** The Mongolia-side twins (pipeline 33) of these Seoul items: the same student, the same school. Only open ones. */
async function twinsOf(c: Context<AppEnv>, portal: Portal, kids: Kid[], of: Kid[]) {
  const keys = new Set(await Promise.all(of.map((k) => itemKey(c, portal, k))));
  const out: Kid[] = [];
  for (const k of kids) if (k.categoryId === KR_SPA.MN && k.stageId !== MN_DONE && k.stageId !== MN_DROPPED && keys.has(await itemKey(c, portal, k))) out.push(k);
  return out;
}

async function editableDeal(c: Context<AppEnv>) {
  const id = Number(c.req.param('id'));
  const d = await krDeal(c, id);
  if (!canEdit(c.get('persona'), d.ref)) throw new BitrixError('forbidden', 'You can view this record but not change it.', 403);
  return { id, deal: d.item };
}

function tooLate(names: string[]) {
  const err = new BitrixError('too_late', 'The online application was already submitted for some schools, so they can’t be dropped.', 409);
  (err as any).items = names;
  return err;
}

/** Гэрээ цуцлах: the student stops before any application is submitted. Every open Seoul item → Гэрээ цуцлалт,
 *  every open Mongolia item → Явуулахаа больсон, the deal → АМЖИЛТГҮЙ (or ЭРГЭН ХОЛБОГДОХ if they may come back). */
flow.post('/deal/:id/cancel', async (c) => {
  const { id, deal } = await editableDeal(c);
  if (![KR.CONTRACT, KR.FEE, KR.WON].includes(deal.stageId)) throw new BitrixError('bad_stage', 'Only a student with a contract can cancel it.', 400);
  const b = await c.req.json<{ reason?: string; outcome?: string; date?: string; fields?: Record<string, unknown> }>();
  const reason = String(b.reason || '').trim().slice(0, 1000);
  if (!reason) throw new BitrixError('reason_needed', 'Write why the student cancels.', 400);
  const later = b.outcome === 'later';
  const date = isDate(b.date) ? String(b.date) : null;
  const portal = await getPortal(c.env);
  const kids = await studentItems(c, id);
  const late = await submitted(c, portal, kids);
  if (late.length) throw tooLate(late.map((k) => k.title));
  if (later) {
    await toLater(c, portal, deal, { ...(b.fields || {}), ...recontactFields(portal, reason, date) });
    await putExtra(c, 2, id, 'later', { reason, date });
  } else await writeRecord(c, portal, 2, id, b.fields || {}, KR.FAILED);
  const why = `гэрээ цуцалсан — ${reason}`;
  const r = await moveKids(c, portal, kids, (k) => k.categoryId === KR_SPA.KR ? (isOpen27(k.stageId) ? ITEM.CANCELLED : null) : (k.stageId !== MN_DONE ? MN_DROPPED : null), why);
  await putExtra(c, 2, id, 'replan', { kind: 'cancel', reason, at: new Date().toISOString().slice(0, 10), items: r.moved.length });
  await timelineComment(c.env, 2, id, `${c.get('actual').name}: гэрээ цуцлав (${later ? 'эргэн холбогдох' : 'амжилтгүй'}). ${reason}`);
  return c.json({ ok: true, ...r });
});

/** Сургууль солих: drop the ticked schools (none submitted yet). Their Seoul items → Сургууль солих, their Mongolia
 *  twins close, their deal slots and "item created" flags are cleared, and the deal goes back to 3 for a new
 *  contract. The schools the student keeps are not touched. */
flow.post('/deal/:id/swap', async (c) => {
  const { id, deal } = await editableDeal(c);
  if (deal.stageId !== KR.WON) throw new BitrixError('bad_stage', 'Schools can be swapped once the contract is confirmed.', 400);
  const b = await c.req.json<{ items?: number[]; reason?: string }>();
  const reason = String(b.reason || '').trim().slice(0, 1000);
  if (!reason) throw new BitrixError('reason_needed', 'Write why the schools change.', 400);
  const portal = await getPortal(c.env);
  const kids = await studentItems(c, id);
  const want = new Set((b.items || []).map(Number));
  const drop = kids.filter((k) => want.has(k.id) && k.categoryId === KR_SPA.KR && isOpen27(k.stageId));
  if (!drop.length) throw new BitrixError('nothing_picked', 'Tick the schools the student drops.', 400);
  const late = await submitted(c, portal, drop);
  if (late.length) throw tooLate(late.map((k) => k.title));
  const slots = await slotsOf(c, portal, deal, drop);
  const twins = await twinsOf(c, portal, kids, drop);
  await writeRecord(c, portal, 2, id, clearSlots(portal, [...slots.values()]), KR.POSSIBLE);
  const why = `сургууль солих — ${reason}`;
  const a = await moveKids(c, portal, drop, () => ITEM.SWAPPED, why);
  const t = await moveKids(c, portal, twins, () => MN_DROPPED, why);
  const unmatched = await Promise.all(drop.filter((k) => !slots.has(k.id)).map(async (k) => {
    const v = k.values[SCHOOL_FIELD];
    const name = v ? await schoolName(c, portal, KR_SPA.ET, SCHOOL_FIELD, Array.isArray(v) ? v[0] : v) : k.title;
    return k.values[OTHER_NAME] ? `${name} (${k.values[OTHER_NAME]})` : name;
  }));
  await putExtra(c, 2, id, 'replan', { kind: 'swap', reason, at: new Date().toISOString().slice(0, 10), items: drop.length, slots: [...slots.values()].map((s) => s.n) });
  await timelineComment(c.env, 2, id, `${c.get('actual').name}: сургууль солих (${drop.length}). ${reason}${unmatched.length ? ` · Гэрээнээс гараар хасах: ${unmatched.join(', ')}` : ''}`);
  return c.json({ ok: true, moved: [...a.moved, ...t.moved], failed: [...a.failed, ...t.failed], slots: [...slots.values()].map((s) => s.n), unmatched });
});

/** "Apply again" for a student every school turned down (or who turned down every offer): their slots are cleared
 *  and the deal goes back to 3, the same as a swap. The results stay on the items. */
flow.post('/deal/:id/reapply', async (c) => {
  const { id, deal } = await editableDeal(c);
  if (deal.stageId !== KR.WON) throw new BitrixError('bad_stage', 'This deal is not confirmed.', 400);
  const b = await c.req.json<{ reason?: string }>().catch(() => ({} as { reason?: string }));
  const reason = String(b.reason || '').trim().slice(0, 1000);
  const portal = await getPortal(c.env);
  const kids = await studentItems(c, id);
  if (!needsDecision(kids)) throw new BitrixError('not_finished', 'Some applications are still going.', 409);
  const done = kids.filter((k) => k.categoryId === KR_SPA.KR && (k.stageId === ITEM.REJECTED || k.stageId === ITEM.NOT_CHOSEN));
  const slots = await slotsOf(c, portal, deal, done);
  const twins = await twinsOf(c, portal, kids, done);
  await writeRecord(c, portal, 2, id, clearSlots(portal, [...slots.values()]), KR.POSSIBLE);
  const t = await moveKids(c, portal, twins, () => MN_DROPPED, `дахин бүртгүүлэх${reason ? ` — ${reason}` : ''}`);
  await putExtra(c, 2, id, 'replan', { kind: 'reapply', reason, at: new Date().toISOString().slice(0, 10), items: done.length, slots: [...slots.values()].map((s) => s.n) });
  await timelineComment(c.env, 2, id, `${c.get('actual').name}: энэ улиралд дахин бүртгүүлнэ.${reason ? ` ${reason}` : ''}`);
  return c.json({ ok: true, slots: [...slots.values()].map((s) => s.n), ...t });
});

/** The student was accepted but goes to none of these schools: every offer → Сонгоогүй. Once nothing is still
 *  going, the student shows in "Needs a decision". */
flow.post('/deal/:id/decline-offers', async (c) => {
  const { id } = await editableDeal(c);
  const b = await c.req.json<{ reason?: string }>().catch(() => ({} as { reason?: string }));
  const reason = String(b.reason || '').trim().slice(0, 1000);
  if (!reason) throw new BitrixError('reason_needed', 'Write why the student turns the offers down.', 400);
  const portal = await getPortal(c.env);
  const kids = await studentItems(c, id);
  if (kids.some((k) => k.categoryId === KR_SPA.KR && k.stageId === ITEM.CHOSEN)) throw new BitrixError('chosen', 'The student already chose a school.', 409);
  const offers = kids.filter((k) => k.categoryId === KR_SPA.KR && k.stageId === ITEM.PASSED);
  if (!offers.length) throw new BitrixError('no_offers', 'There are no offers to turn down.', 400);
  const r = await moveKids(c, portal, offers, () => ITEM.NOT_CHOSEN, `санал болгосон сургуулиудаас татгалзсан — ${reason}`);
  await timelineComment(c.env, 2, id, `${c.get('actual').name}: тэнцсэн сургуулиудад явахгүй. ${reason}`);
  return c.json({ ok: true, ...r, decision: needsDecision(await studentItems(c, id)) });
});

/** The student picks this school: it becomes Сонгосон сургууль and their other offers move to Сонгоогүй. */
flow.post('/item/:id/choose', async (c) => {
  const id = Number(c.req.param('id'));
  const persona = c.get('persona');
  const { item, ref } = await loadItem(c, KR_SPA.ET, id);
  if (Number(item.categoryId) !== KR_SPA.KR) throw new BitrixError('bad_item', 'Only a Seoul application can be chosen.', 400);
  if (!canEdit(persona, ref)) throw new BitrixError('forbidden', 'You can view this record but not change it.', 403);
  const portal = await getPortal(c.env);
  await writeRecord(c, portal, KR_SPA.ET, id, {}, ITEM.CHOSEN);
  await putExtra(c, KR_SPA.ET, id, 'exam', null);
  return c.json({ ok: true, notChosen: await afterChosen(c, portal, item) });
});

/** After a Seoul application became "Сонгосон сургууль" (here or by a plain stage move): the student's other
 *  accepted schools move to "Сонгоогүй". */
export async function afterChosen(c: Context<AppEnv>, portal: Portal, item: any) {
  if (Number(item.categoryId) !== KR_SPA.KR || !item.parentId2) return [];
  const kids = await studentItems(c, Number(item.parentId2));
  const r = await moveKids(c, portal, kids.filter((k) => k.id !== Number(item.id) && k.categoryId === KR_SPA.KR && k.stageId === ITEM.PASSED), () => ITEM.NOT_CHOSEN, `өөр сургууль сонгосон (#${item.id})`);
  return r.moved;
}

// =====================================================================================================
// Seoul follow-ups for the home screen: students who need a decision, and the contact-later list with dates.
// =====================================================================================================
flow.get('/kr/followups', async (c) => {
  const persona = c.get('persona');
  const scope = scopesFor(persona).find((s) => (s.entityTypeId === -1 || (s.entityTypeId === 2 && s.categoryId === KR.CAT)));
  if (!scope) return c.json({ decisions: [], later: [] });
  const own = scope.own ? (persona.bitrixUserId ? { assignedById: persona.bitrixUserId } : null) : {};
  if (!own) return c.json({ decisions: [], later: [] });
  const portal = await getPortal(c.env);
  const defs = portal.fields['2'] || {};
  const extra = [F.RECONTACT_DATE, F.RECONTACT_REASON].filter((x) => defs[x]);
  const row = (d: any, more: Record<string, unknown> = {}) => ({
    key: `2:${d.id}`, entityTypeId: 2, id: Number(d.id), title: d.title, stageId: d.stageId, categoryId: Number(d.categoryId), assignedById: Number(d.assignedById) || null,
    updatedTime: d.updatedTime, movedTime: d.movedTime, createdTime: d.createdTime, contactId: Number(d.contactId) || null, canEdit: canEdit(persona, refOf(2, d)),
    values: Object.fromEntries(extra.map((x) => [x, d[x] ?? null])), ...more,
  });

  // ЭРГЭН ХОЛБОГДОХ: the date and reason from the deal, or the dashboard's note for students moved there before the fields existed
  const lat = await listItems(c.env, 2, { categoryId: KR.CAT, stageId: KR.LATER, ...own }, [...BASE_SELECT, ...extra], { max: 300, order: { movedTime: 'DESC' } });
  const notes = new Map<number, any>();
  const ids = lat.items.map((x: any) => Number(x.id));
  for (let i = 0; i < ids.length; i += 90) {
    const part = ids.slice(i, i + 90);
    const r = await c.env.DB.prepare(`SELECT item_id, value FROM record_extras WHERE entity_type_id = 2 AND key = 'later' AND item_id IN (${part.map(() => '?').join(',')})`).bind(...part).all<any>();
    for (const x of r.results) { try { notes.set(Number(x.item_id), JSON.parse(x.value)); } catch { /* skip */ } }
  }
  const later = lat.items.filter((d: any) => canRead(persona, refOf(2, d))).map((d: any) => {
    const n = notes.get(Number(d.id));
    return row(d, { date: String(d[F.RECONTACT_DATE] || n?.date || '').slice(0, 10) || null, reason: d[F.RECONTACT_REASON] || n?.reason || null });
  }).sort((a: any, b: any) => (a.date || '9999').localeCompare(b.date || '9999'));

  // Needs a decision: confirmed deals whose Seoul applications all ended with no school chosen
  const ended = await listItems(c.env, KR_SPA.ET, { categoryId: KR_SPA.KR, '@stageId': [ITEM.REJECTED, ITEM.NOT_CHOSEN] }, ['id', 'parentId2'], { max: 2000 });
  const dealIds = [...new Set(ended.items.map((x: any) => Number(x.parentId2)).filter(Boolean))];
  const decisions: any[] = [];
  for (let i = 0; i < dealIds.length; i += 50) {
    const part = dealIds.slice(i, i + 50);
    const [ds, ks] = await Promise.all([
      listItems(c.env, 2, { '@id': part, stageId: KR.WON, ...own }, BASE_SELECT, { max: 50 }),
      listItems(c.env, KR_SPA.ET, { categoryId: KR_SPA.KR, '@parentId2': part }, ['id', 'parentId2', 'categoryId', 'stageId'], { max: 500 }),
    ]);
    for (const d of ds.items) {
      if (!canRead(persona, refOf(2, d))) continue;
      const mine = ks.items.filter((k: any) => Number(k.parentId2) === Number(d.id)).map((k: any) => ({ categoryId: Number(k.categoryId), stageId: String(k.stageId) }));
      const kind = needsDecision(mine);
      if (kind) decisions.push(row(d, { kind, schools: mine.filter((k) => k.stageId !== ITEM.SWAPPED && k.stageId !== ITEM.CANCELLED).length }));
    }
  }
  await attachContacts(c.env, [...later, ...decisions]);
  return c.json({ decisions, later });
});
