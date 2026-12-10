// /api/app/* — the mobile app's admin, served from the app backend (worker/appapi/client.ts).
//
// Every route checks the person's dashboard permissions first (shared/perms.ts appAccess, or the Bitrix24 record
// rules for a student's card), then calls the backend as the dashboard's service account, and logs changes to
// the activity log under the person's name.
import { Hono, type Context } from 'hono';
import { bodyLimit } from 'hono/body-limit';
import type { AppEnv } from '../env';
import { appAccess, canEdit, canRead } from '../../shared/perms';
import type {
  AnnouncementInput, AttendanceDay, AttendanceInput, ClassFees, TrainingCourse, TrainingDetail, TrainingEnrollment, AppAnnouncement, AppConversation, AppGroup, AppLink, AppMessage, AppPost, AppSchool, AppStudent, CoverUpload, Page, PostInput,
} from '../../shared/appapi';
import { AppApiError, appCall, appChatSocket, appGet, appStatus, appConfigured, type Actor } from '../appapi/client';
import { bx, isDemo } from '../bitrix/client';
import { refOf } from '../records';
import { logAction } from '../log';

export const appRoutes = new Hono<AppEnv>();

type C = Context<AppEnv>;
type Area = keyof ReturnType<typeof appAccess>;

const actor = (c: C): Actor => {
  const a = c.get('actual');
  const p = c.get('persona');
  return { email: a.email, name: p.viewAs ? `${a.name} (${p.viewAs.label})` : a.name };
};

function need(c: C, area: Area) {
  if (!appAccess(c.get('persona'))[area]) throw new AppApiError('forbidden', 'You can’t use this part of the app admin.', 403);
}

const log = (c: C, action: string, title: string, after: unknown, before: unknown = null) =>
  logAction(c.env, { actual: c.get('actual'), persona: c.get('persona') }, {
    action, title: title.slice(0, 200), changes: [{ code: action, label: 'App', before, after }],
  });

const clean = <T extends object>(o: T, keys: (keyof T)[]) => Object.fromEntries(keys.filter((k) => o[k] !== undefined).map((k) => [k, o[k]])) as Partial<T>;

/* ───────────── Status & access ───────────── */

appRoutes.get('/access', (c) => c.json({ ...appAccess(c.get('persona')), configured: appConfigured(c.env), demo: isDemo(c.env) }));

appRoutes.get('/status', async (c) => {
  need(c, 'menu');
  const s = await appStatus(c.env);
  return c.json({ ...s, demo: isDemo(c.env) });
});

/* ───────────── One Bitrix24 student in the app (the student card) ───────────── */

/** The Bitrix24 record, if this person may open it, and the contact behind it (a smart-process item uses its deal's). */
async function recordContact(c: C, et: number, id: number) {
  const persona = c.get('persona');
  const { item } = await bx<{ item: any }>(c.env, 'crm.item.get', { entityTypeId: et, id, useOriginalUfNames: 'Y' });
  const ref = refOf(et, item);
  if (!canRead(persona, ref)) throw new AppApiError('forbidden', 'You can’t open this record.', 403);
  const dealId = et === 2 ? id : Number(item.parentId2) || 0;
  let contactId = Number(item.contactId) || 0;
  if (!contactId && et !== 2 && dealId) {
    const deal = await bx<{ item: any }>(c.env, 'crm.item.get', { entityTypeId: 2, id: dealId }).catch(() => null);
    contactId = Number(deal?.item?.contactId) || 0;
  }
  return { contactId, dealId, canEdit: canEdit(persona, ref), title: String(item.title || '') };
}

async function linkFor(c: C, contactId: number, dealId: number): Promise<AppLink> {
  if (!contactId) return { student: null, conversation: null };
  const student = c.env.APP_API_URL
    ? (await appCall<{ student: AppLink['student'] }>(c.env, 'GET', '/admin/v1/chat/student', { query: { contactId, dealId }, actor: actor(c) })).student
    : (await appGet<Page<AppStudent>>(c.env, '/admin/v1/students', { bitrixContactId: contactId, limit: 1 })).items[0] || null;
  if (!student) return { student: null, conversation: null };
  const conv = await appCall<Page<AppConversation>>(c.env, 'GET', '/admin/v1/chat/conversations', { query: { studentId: student.id }, actor: actor(c) })
    .then((p) => p.items[0] || null)
    .catch((e) => { if (e instanceof AppApiError && e.status === 501) return null; throw e; });
  return { student, conversation: conv };
}

appRoutes.get('/record/:et/:id', async (c) => {
  if (!appConfigured(c.env)) return c.json({ student: null, conversation: null, configured: false });
  const r = await recordContact(c, Number(c.req.param('et')), Number(c.req.param('id')));
  return c.json({ ...(await linkFor(c, r.contactId, r.dealId)), configured: true, canWrite: r.canEdit });
});

function validSocketOrigin(c: C) {
  const origin = c.req.header('Origin');
  return origin === new URL(c.env.PUBLIC_BASE_URL || c.req.url).origin
    || (isDemo(c.env) && origin === new URL(c.req.url).origin);
}

appRoutes.get('/record/:et/:id/ws', async (c) => {
  if (c.req.header('Upgrade')?.toLowerCase() !== 'websocket') return c.text('WebSocket upgrade required.', 426);
  if (!validSocketOrigin(c)) return c.text('Forbidden.', 403);
  const record = await recordContact(c, Number(c.req.param('et')), Number(c.req.param('id')));
  const link = await linkFor(c, record.contactId, record.dealId);
  if (!link.conversation) return c.text('Conversation unavailable.', 404);
  return appChatSocket(c.env, link.conversation.id, actor(c));
});

appRoutes.get('/record/:et/:id/messages', async (c) => {
  const r = await recordContact(c, Number(c.req.param('et')), Number(c.req.param('id')));
  const link = await linkFor(c, r.contactId, r.dealId);
  if (!link.conversation) return c.json({ items: [] });
  return c.json(await appCall<Page<AppMessage>>(c.env, 'GET', `/admin/v1/chat/conversations/${link.conversation.id}/messages`, { query: { cursor: c.req.query('cursor') }, actor: actor(c) }));
});

appRoutes.post('/record/:et/:id/messages', async (c) => {
  const et = Number(c.req.param('et')); const id = Number(c.req.param('id'));
  const r = await recordContact(c, et, id);
  if (!r.canEdit) throw new AppApiError('forbidden', 'You can read this student but not write to them.', 403);
  const link = await linkFor(c, r.contactId, r.dealId);
  if (!link.student) throw new AppApiError('not_in_app', 'This student doesn’t use the app yet.', 404);
  const input = await c.req.json<{ body: string; clientMessageId?: string }>();
  const body = String(input.body || '').trim().slice(0, 4000);
  if (!body) return c.json({ error: 'empty', message: 'Write a message first.' }, 400);
  const conv = link.conversation
    ?? await appCall<AppConversation>(c.env, 'POST', '/admin/v1/chat/conversations', { body: { studentId: link.student.id, dealId: r.dealId }, actor: actor(c) });
  const m = await appCall<AppMessage>(c.env, 'POST', `/admin/v1/chat/conversations/${conv.id}/messages`, { body: { body, clientMessageId: input.clientMessageId }, actor: actor(c) });
  await logAction(c.env, { actual: c.get('actual'), persona: c.get('persona') }, { action: 'app.chat', entityTypeId: et, itemId: id, title: r.title, changes: [] });
  return c.json(m);
});

const attachmentLimit = bodyLimit({
  maxSize: 10 * 1024 * 1024 + 64 * 1024,
  onError: (c) => c.json({ error: 'file_too_large', message: 'Files must be 10 MB or smaller.' }, 413),
});

appRoutes.post('/record/:et/:id/attachments', attachmentLimit, async (c) => {
  const et = Number(c.req.param('et'));
  const id = Number(c.req.param('id'));
  const record = await recordContact(c, et, id);
  if (!record.canEdit) throw new AppApiError('forbidden', 'You can’t write to this student.', 403);
  const link = await linkFor(c, record.contactId, record.dealId);
  if (!link.student) throw new AppApiError('not_in_app', 'This student doesn’t use the app yet.', 404);
  const conversation = link.conversation ?? await appCall<{ id: string }>(c.env, 'POST', '/admin/v1/chat/conversations', {
    body: { studentId: link.student.id, dealId: record.dealId }, actor: actor(c),
  });
  const result = await appCall<AppMessage>(c.env, 'POST', `/admin/v1/chat/conversations/${conversation.id}/attachments`, {
    body: await c.req.formData(), actor: actor(c),
  });
  await logAction(c.env, { actual: c.get('actual'), persona: c.get('persona') }, {
    action: 'app.chat.attachment', entityTypeId: et, itemId: id, title: record.title, changes: [],
  });
  return c.json(result);
});

appRoutes.get('/record/:et/:id/attachments/:attachmentId', async (c) => {
  const record = await recordContact(c, Number(c.req.param('et')), Number(c.req.param('id')));
  const link = await linkFor(c, record.contactId, record.dealId);
  if (!link.conversation) return c.notFound();
  return attachmentRedirect(c, link.conversation.id);
});

async function attachmentRedirect(c: C, conversationId: string) {
  const attachmentId = encodeURIComponent(c.req.param('attachmentId') || '');
  const { url } = await appCall<{ url: string }>(c.env, 'GET',
    `/admin/v1/chat/conversations/${encodeURIComponent(conversationId)}/attachments/${attachmentId}`, { actor: actor(c) });
  c.header('Cache-Control', 'no-store');
  c.header('Referrer-Policy', 'no-referrer');
  return c.redirect(url);
}

/* ───────────── App users ───────────── */

appRoutes.get('/students', async (c) => {
  need(c, 'users');
  const q = c.req.query();
  return c.json(await appGet<Page<AppStudent>>(c.env, '/admin/v1/students', {
    q: q.q, group: q.group, bitrixStatus: q.status, cursor: q.cursor, limit: Math.min(Number(q.limit) || 50, 200),
  }));
});

/** One app user: the users list and the chat inbox use it to open the student's Bitrix24 card. */
appRoutes.get('/students/:id', async (c) => {
  const x = appAccess(c.get('persona'));
  if (!x.users && !x.chatInbox) throw new AppApiError('forbidden', 'You can’t use this part of the app admin.', 403);
  return c.json(await appGet<AppStudent>(c.env, `/admin/v1/students/${encodeURIComponent(c.req.param('id'))}`));
});

appRoutes.post('/students/:id/relink', async (c) => {
  need(c, 'users');
  const s = await appCall<AppStudent>(c.env, 'POST', `/admin/v1/students/${encodeURIComponent(c.req.param('id'))}/relink`, { actor: actor(c) });
  await log(c, 'app.relink', `${s.lastName} ${s.firstName}`, { bitrixStatus: s.bitrixStatus, bitrixContactId: s.bitrixContactId });
  return c.json(s);
});

/* ───────────── Chat inbox (managers) ───────────── */

appRoutes.get('/conversations', async (c) => {
  need(c, 'chatInbox');
  return c.json(await appCall<Page<AppConversation>>(c.env, 'GET', '/admin/v1/chat/conversations', { query: { cursor: c.req.query('cursor'), q: c.req.query('q'), unread: c.req.query('unread'), limit: c.req.query('limit') }, actor: actor(c) }));
});

appRoutes.get('/conversations/:id/ws', async (c) => {
  need(c, 'chatInbox');
  if (c.req.header('Upgrade')?.toLowerCase() !== 'websocket') return c.text('WebSocket upgrade required.', 426);
  if (!validSocketOrigin(c)) return c.text('Forbidden.', 403);
  return appChatSocket(c.env, c.req.param('id'), actor(c));
});

appRoutes.get('/conversations/:id/messages', async (c) => {
  need(c, 'chatInbox');
  return c.json(await appCall<Page<AppMessage>>(c.env, 'GET', `/admin/v1/chat/conversations/${encodeURIComponent(c.req.param('id'))}/messages`, { query: { cursor: c.req.query('cursor') }, actor: actor(c) }));
});

appRoutes.post('/conversations/:id/messages', async (c) => {
  need(c, 'chatInbox');
  const input = await c.req.json<{ body: string; clientMessageId?: string }>();
  const body = String(input.body || '').trim().slice(0, 4000);
  if (!body) return c.json({ error: 'empty', message: 'Write a message first.' }, 400);
  const m = await appCall<AppMessage>(c.env, 'POST', `/admin/v1/chat/conversations/${encodeURIComponent(c.req.param('id'))}/messages`, { body: { body, clientMessageId: input.clientMessageId }, actor: actor(c) });
  await log(c, 'app.chat', c.req.param('id'), null);
  return c.json(m);
});

appRoutes.post('/conversations/:id/attachments', attachmentLimit, async (c) => {
  need(c, 'chatInbox');
  const id = c.req.param('id');
  const result = await appCall<AppMessage>(c.env, 'POST', `/admin/v1/chat/conversations/${encodeURIComponent(id)}/attachments`, {
    body: await c.req.formData(), actor: actor(c),
  });
  await log(c, 'app.chat.attachment', id, null);
  return c.json(result);
});

appRoutes.get('/conversations/:id/attachments/:attachmentId', async (c) => {
  need(c, 'chatInbox');
  return attachmentRedirect(c, c.req.param('id'));
});

/* ───────────── Posts ───────────── */

const POST_KEYS: (keyof PostInput)[] = ['kind', 'title', 'summary', 'body', 'groupIds', 'requiresContract', 'coverKey'];

appRoutes.get('/posts', async (c) => {
  need(c, 'posts');
  return c.json(await appGet<Page<AppPost>>(c.env, '/admin/v1/posts', { status: c.req.query('status'), kind: c.req.query('kind') }));
});

appRoutes.post('/posts', async (c) => {
  need(c, 'posts');
  const b = clean(await c.req.json<PostInput>(), POST_KEYS);
  if (!String(b.title || '').trim()) return c.json({ error: 'empty', message: 'Give the post a title.' }, 400);
  const p = await appCall<AppPost>(c.env, 'POST', '/admin/v1/posts', { body: b, actor: actor(c) });
  await log(c, 'app.post.create', p.title, b);
  return c.json(p);
});

appRoutes.post('/posts/uploads', async (c) => {
  need(c, 'posts');
  const { filename } = await c.req.json<{ filename?: string }>();
  return c.json(await appCall<CoverUpload>(c.env, 'POST', '/admin/v1/posts/uploads', { body: { filename: String(filename || '') }, actor: actor(c) }));
});

appRoutes.patch('/posts/:id', async (c) => {
  need(c, 'posts');
  const b = clean(await c.req.json<PostInput>(), POST_KEYS);
  const p = await appCall<AppPost>(c.env, 'PATCH', `/admin/v1/posts/${encodeURIComponent(c.req.param('id'))}`, { body: b, actor: actor(c) });
  await log(c, 'app.post.update', p.title, b);
  return c.json(p);
});

appRoutes.post('/posts/:id/publish', async (c) => {
  need(c, 'posts');
  const p = await appCall<AppPost>(c.env, 'POST', `/admin/v1/posts/${encodeURIComponent(c.req.param('id'))}/publish`, { actor: actor(c) });
  await log(c, 'app.post.publish', p.title, { status: p.status });
  return c.json(p);
});

appRoutes.delete('/posts/:id', async (c) => {
  need(c, 'posts');
  await appCall(c.env, 'DELETE', `/admin/v1/posts/${encodeURIComponent(c.req.param('id'))}`, { actor: actor(c) });
  await log(c, 'app.post.archive', c.req.param('id'), { status: 'archived' });
  return c.json({ ok: true });
});

/* ───────────── Announcements ───────────── */

appRoutes.get('/announcements', async (c) => {
  need(c, 'announce');
  return c.json(await appGet<Page<AppAnnouncement>>(c.env, '/admin/v1/announcements'));
});

appRoutes.post('/announcements', async (c) => {
  need(c, 'announce');
  const b = await c.req.json<AnnouncementInput>();
  const title = String(b.title || '').trim().slice(0, 120);
  const body = String(b.body || '').trim().slice(0, 1000);
  if (!title || !body) return c.json({ error: 'empty', message: 'Write a title and a message.' }, 400);
  const groupIds = Array.isArray(b.groupIds) ? b.groupIds.map(String) : [];
  const x = await appCall<AppAnnouncement>(c.env, 'POST', '/admin/v1/announcements', {
    body: { title, body, groupIds, data: b.route ? { route: String(b.route) } : {} }, actor: actor(c),
  });
  await log(c, 'app.announce', title, { body, groupIds, recipients: x.recipients });
  return c.json(x);
});

/* ───────────── Groups & packages ───────────── */

appRoutes.get('/groups', async (c) => {
  need(c, 'menu'); // editing is admin-only
  return c.json(await appGet<AppGroup[]>(c.env, '/admin/v1/groups'));
});

appRoutes.patch('/groups/:id', async (c) => {
  need(c, 'groups');
  const b = clean(await c.req.json<Partial<AppGroup>>(), ['name', 'mascot']);
  const g = await appCall<AppGroup>(c.env, 'PATCH', `/admin/v1/groups/${encodeURIComponent(c.req.param('id'))}`, { body: b, actor: actor(c) });
  await log(c, 'app.group.update', g.name || c.req.param('id'), b);
  return c.json(g);
});

appRoutes.post('/packages', async (c) => {
  need(c, 'groups');
  const b = await c.req.json<{ groupId: string; name: string; description?: string }>();
  const p = await appCall(c.env, 'POST', '/admin/v1/packages', { body: { groupId: b.groupId, name: String(b.name || '').trim(), description: b.description || '' }, actor: actor(c) });
  await log(c, 'app.package.create', b.name, b);
  return c.json(p);
});

appRoutes.patch('/packages/:id', async (c) => {
  need(c, 'groups');
  const b = clean(await c.req.json<{ name?: string; description?: string; active?: boolean }>(), ['name', 'description', 'active']);
  const p = await appCall(c.env, 'PATCH', `/admin/v1/packages/${encodeURIComponent(c.req.param('id'))}`, { body: b, actor: actor(c) });
  await log(c, 'app.package.update', b.name || c.req.param('id'), b);
  return c.json(p);
});

/* ───────────── Schools ───────────── */

appRoutes.get('/schools', async (c) => {
  need(c, 'schools');
  const q = c.req.query('q');
  // The admin list (with unpublished schools) may not exist yet; fall back to the app's own public search.
  try {
    return c.json({ ...(await appGet<Page<AppSchool>>(c.env, '/admin/v1/schools', { q })), full: true });
  } catch (e) {
    if (!(e instanceof AppApiError) || ![404, 501].includes(e.status)) throw e;
    return c.json({ ...(await appGet<Page<AppSchool>>(c.env, '/v1/schools', { q, limit: 200 })), full: false });
  }
});

appRoutes.patch('/schools/:id', async (c) => {
  need(c, 'schools');
  const b = clean(await c.req.json<Partial<AppSchool>>(), ['name', 'city', 'kind', 'hasScholarship', 'hasDorm', 'published']);
  const s = await appCall<AppSchool>(c.env, 'PATCH', `/admin/v1/schools/${encodeURIComponent(c.req.param('id'))}`, { body: b, actor: actor(c) });
  await log(c, 'app.school.update', s.name || c.req.param('id'), b);
  return c.json(s);
});

/* ───────────── Training centre (Сургалтын төв) ───────────── */

appRoutes.get('/training', async (c) => {
  need(c, 'training');
  return c.json(await appGet<Page<TrainingCourse>>(c.env, '/v1/training/courses'));
});

appRoutes.get('/training/:id', async (c) => {
  need(c, 'training');
  return c.json(await appGet<TrainingDetail>(c.env, `/v1/training/courses/${encodeURIComponent(c.req.param('id'))}`));
});

appRoutes.get('/training/classes/:id/enrollments', async (c) => {
  need(c, 'training');
  return c.json(await appGet<Page<TrainingEnrollment>>(c.env, `/admin/v1/training/classes/${encodeURIComponent(c.req.param('id'))}/enrollments`));
});

const ymd = /^\d{4}-\d{2}-\d{2}$/;
const MARKS = ['present', 'late', 'absent', 'excused'];

appRoutes.get('/training/classes/:id/attendance', async (c) => {
  need(c, 'training');
  const date = c.req.query('date') || '';
  if (!ymd.test(date)) throw new AppApiError('bad_request', 'date must be YYYY-MM-DD', 400);
  return c.json(await appGet<AttendanceDay>(c.env, `/admin/v1/training/classes/${encodeURIComponent(c.req.param('id'))}/attendance`, { date }));
});

appRoutes.put('/training/classes/:id/attendance', async (c) => {
  need(c, 'training');
  const b = await c.req.json<AttendanceInput>();
  if (!ymd.test(String(b.date)) || !Array.isArray(b.marks)) throw new AppApiError('bad_request', 'date and marks are required', 400);
  const marks = b.marks.filter((m) => m && typeof m.accountId === 'string' && MARKS.includes(m.mark))
    .map((m) => ({ accountId: m.accountId, mark: m.mark, reason: m.reason ? String(m.reason).slice(0, 300) : null }));
  const id = c.req.param('id');
  const out = await appCall<AttendanceDay>(c.env, 'PUT', `/admin/v1/training/classes/${encodeURIComponent(id)}/attendance`, { body: { date: b.date, marks }, actor: actor(c) });
  await log(c, 'app.training.attendance', `${id} · ${b.date}`, { marked: marks.length, absent: marks.filter((m) => m.mark === 'absent').length });
  return c.json(out);
});

appRoutes.get('/training/classes/:id/fees', async (c) => {
  need(c, 'training');
  const period = c.req.query('period') || '';
  if (!/^\d{4}-\d{2}$/.test(period)) throw new AppApiError('bad_request', 'period must be YYYY-MM', 400);
  return c.json(await appGet<ClassFees>(c.env, `/admin/v1/training/classes/${encodeURIComponent(c.req.param('id'))}/fees`, { period }));
});
