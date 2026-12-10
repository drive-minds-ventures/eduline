// A made-up app backend for DEMO=1 and tests. It answers the same /admin/v1 and /v1 routes as the Go API
// (backend/), including the ones the Go API hasn't built yet, so every app screen can be tried before it is.
// App students are linked to the demo Bitrix24 contacts, so student cards show the app side too.
import { Hono } from 'hono';
import type {
  TrainingCourseDetail, TrainingEnrollment, AttendanceDay, AttendanceMark, ClassFees,
  AppAnnouncement, AppPackage, AppConversation, AppGroup, AppMessage, AppPost, AppSchool, AppStudent,
} from '../../shared/appapi';
import { demoPortal, type FakeBitrix } from '../bitrix/fake';

const DAY = 86_400_000;
const iso = (msAgo: number) => new Date(Date.now() - msAgo).toISOString();
const err = (code: string, message = '') => ({ error: { code, message } });

let uid = 0;
const uuid = () => `00000000-0000-4000-8000-${String(++uid).padStart(12, '0')}`;

export class FakeApp {
  students: AppStudent[] = [];
  groups: (Omit<AppGroup, 'packages'> & { packages: (AppPackage & { active: boolean })[] })[] = [];
  posts: AppPost[] = [];
  announcements: AppAnnouncement[] = [];
  schools: (AppSchool & { published: boolean })[] = [];
  conversations: (Omit<AppConversation, 'studentName' | 'bitrixContactId' | 'lastMessage' | 'unread'> & { readAt: string | null; createdAt: string })[] = [];
  messages: AppMessage[] = [];
  training: TrainingCourseDetail[] = [];
  enrollments = new Map<string, TrainingEnrollment[]>();
  /** "<classId>:<YYYY-MM-DD>" → marks by account */
  attendance = new Map<string, Map<string, { mark: AttendanceMark; reason: string | null }>>();
  /** Routes that answer 501, to test the "not built yet" screens. */
  notBuilt = new Set<string>();
  calls: string[] = [];
  private app = new Hono();

  constructor(portal: FakeBitrix | null = null, seed = true) {
    if (seed) this.seed(portal);
    this.routes();
  }

  fetch = (req: Request) => {
    const u = new URL(req.url);
    this.calls.push(`${req.method} ${u.pathname}`);
    for (const p of this.notBuilt) if (u.pathname.startsWith(p)) return Promise.resolve(Response.json(err('not_implemented', `TODO(Demo): ${req.method} ${u.pathname}`), { status: 501 }));
    return Promise.resolve(this.app.fetch(req));
  };

  private seed(portal: FakeBitrix | null) {
    this.groups = [
      { id: 'academy', name: 'Хэлний бэлтгэл академи', mascot: null, packages: [{ id: uuid(), name: 'Академи · үндсэн', description: '6 сарын хэлний бэлтгэл', active: true }] },
      { id: 'language', name: 'Хэлний сургууль', mascot: null, packages: [{ id: uuid(), name: 'Хэлний сургууль · 1 жил', description: 'Солонгос дахь хэлний сургууль', active: true }, { id: uuid(), name: 'Хэлний сургууль · 6 сар', description: '', active: true }] },
      { id: 'higher', name: 'Үндсэн хөтөлбөр', mascot: null, packages: [{ id: uuid(), name: 'Бакалавр', description: 'Их сургуулийн бакалавр', active: true }, { id: uuid(), name: 'Магистр', description: '', active: true }] },
    ];
    const schools: [string, string, string, string[], boolean][] = [
      ['Seoul National University', 'Seoul', 'university', ['ba', 'ma', 'phd'], true],
      ['Yonsei University', 'Seoul', 'university', ['ba', 'ma'], true],
      ['Korea University', 'Seoul', 'university', ['ba', 'ma'], true],
      ['Pusan National University', 'Busan', 'university', ['ba', 'ma'], false],
      ['Shinansan University', 'Ansan', 'college', ['ba'], false],
      ['Sogang Korean Language Center', 'Seoul', 'language', [], false],
    ];
    this.schools = schools.map(([name, city, kind, degrees, sch], i) => ({
      id: uuid(), slug: name.toLowerCase().replace(/[^a-z]+/g, '-'), name, city, kind, degrees, languages: ['ko', ...(i < 3 ? ['en'] : [])],
      hasScholarship: sch, hasDorm: i % 2 === 0, published: i !== 5,
    }));
    this.posts = [
      { id: uuid(), kind: 'news', title: '2027 оны хаврын элсэлт эхэллээ', summary: 'Бүртгэл 1-р сарын 15 хүртэл.', body: 'Хаврын элсэлтийн бүртгэл нээгдлээ…', coverKey: null, coverUrl: null, groupIds: [], requiresContract: false, status: 'published', publishedAt: iso(3 * DAY), updatedAt: iso(3 * DAY) },
      { id: uuid(), kind: 'blog', title: 'TOPIK-д хэрхэн бэлдэх вэ', summary: '5 зөвлөгөө', body: '1. Өдөр бүр…', coverKey: null, coverUrl: null, groupIds: ['academy', 'language'], requiresContract: false, status: 'published', publishedAt: iso(9 * DAY), updatedAt: iso(9 * DAY) },
      { id: uuid(), kind: 'kt', title: 'KT утасны дугаар авах заавар', summary: 'Гэрээ байгуулсан сурагчдад', body: 'Ирэхээсээ өмнө…', coverKey: null, coverUrl: null, groupIds: [], requiresContract: true, status: 'draft', publishedAt: null, updatedAt: iso(1 * DAY) },
    ];
    this.announcements = [
      { id: uuid(), title: 'Визний материал', body: 'Паспортын хуулбараа энэ долоо хоногт илгээнэ үү.', groupIds: ['higher'], data: { route: '/journey' }, recipients: 14, sentBy: 'demo', createdAt: iso(2 * DAY) },
    ];

    // App students linked to demo Bitrix24 contacts (about every third student uses the app), plus a few who
    // signed up but aren't matched to Bitrix24 yet.
    const p = portal ?? demoPortal();
    const deals = [...(p.items.get(2)?.values() || [])];
    const groupFor = (cat: number) => (cat === 5 ? 'academy' : cat === 3 ? 'language' : 'higher');
    deals.forEach((d: any, i) => {
      if (i % 3 !== 0 || !d.contactId) return;
      const c = p.contacts.get(Number(d.contactId)) || {};
      const email = ((c.EMAIL as { VALUE: string }[] | undefined) || [])[0]?.VALUE || null;
      const phone = ((c.PHONE as { VALUE: string }[] | undefined) || [])[0]?.VALUE?.replace(/\s/g, '') || null;
      const won = String(d.stageId || '').endsWith(':WON') || String(d.stageId || '') === 'WON';
      this.students.push({
        id: uuid(), email, phone, firstName: String(c.NAME || ''), lastName: String(c.LAST_NAME || ''), birthDate: null,
        group: groupFor(Number(d.categoryId)), packageId: null, applyFrom: Number(d.categoryId) === 9 ? 'kr' : 'mn', degree: 'ba',
        bitrixStatus: i % 2 ? 'matched' : 'created', bitrixContactId: Number(d.contactId), bitrixDealId: Number(d.id), bitrixError: null,
        bitrixLinkedAt: iso((i % 20) * DAY + 3600_000), contractSignedAt: won ? iso((i % 10) * DAY) : null, createdAt: iso((i % 20) * DAY + 7200_000),
        lastSeenAt: iso((i % 5) * 3600_000), devices: 1,
      });
    });
    const unlinked: [string, string, AppStudent['bitrixStatus'], string | null][] = [
      ['Тэмүүлэн', 'Бат', 'pending', null], ['Номин', 'Ган', 'error', 'Two Bitrix24 contacts have this phone number'], ['Анужин', 'Дорж', 'skipped', null],
    ];
    unlinked.forEach(([first, last, status, error], i) => this.students.push({
      id: uuid(), email: `app.user${i + 1}@example.com`, phone: `+9768800000${i}`, firstName: first, lastName: last, birthDate: null,
      group: (['academy', 'language', 'higher'] as const)[i], packageId: null, applyFrom: 'mn', degree: 'ba', bitrixStatus: status,
      bitrixContactId: null, bitrixDealId: null, bitrixError: error, bitrixLinkedAt: null, contractSignedAt: null, createdAt: iso(i * 3600_000), lastSeenAt: iso(i * 600_000), devices: 1,
    }));

    // Training centre: Korean levels 1–6 (pipeline C3 / SPA 1038 in Bitrix24), each with a class or two
    const teachers = ['Ким Сүжин', 'Б. Отгонбаяр', 'Пак Минхо'];
    for (let lvl = 1; lvl <= 6; lvl++) {
      const courseId = uuid();
      const classes = Array.from({ length: lvl <= 2 ? 2 : 1 }, (_, k) => {
        const seats = 12;
        const taken = Math.min(seats, (lvl * 5 + k * 4) % 14);
        const status = (taken >= seats ? 'full' : lvl >= 5 ? 'in_progress' : 'open') as 'full' | 'in_progress' | 'open';
        return {
          id: uuid(), courseId, name: `${lvl}-р түвшин · ${k ? 'орой' : 'өглөө'}`, startsOn: new Date(Date.now() + (lvl * 7 - 30) * DAY).toISOString().slice(0, 10),
          schedule: { days: k ? ['Tue', 'Thu'] : ['Mon', 'Wed', 'Fri'], time: k ? '18:30' : '09:00' }, seats, seatsTaken: taken, status,
          teacherName: teachers[(lvl + k) % 3], enrollmentStatus: null,
        };
      });
      this.training.push({
        id: courseId, levelCode: `KR${lvl}`, title: `Солонгос хэл ${lvl}-р түвшин`, level: lvl,
        description: lvl <= 2 ? 'Анхан шат: үсэг, энгийн яриа' : lvl <= 4 ? 'Дунд шат: TOPIK I–II бэлтгэл' : 'Ахисан шат: TOPIK II, их сургуульд бэлтгэх',
        mode: lvl === 6 ? 'online' : 'offline',
        steps: Array.from({ length: 4 }, (_, k) => ({ id: uuid(), stepOrder: k + 1, title: `${k + 1}-р бүлэг`, description: '', completed: false })),
        classes,
      });
      for (const cl of classes) {
        this.enrollments.set(cl.id, Array.from({ length: cl.seatsTaken }, (_, k) => {
          const st = this.students[(lvl * 3 + k) % Math.max(1, this.students.length)];
          return { accountId: st?.id || uuid(), fullName: st ? `${st.lastName} ${st.firstName}` : `Сурагч ${k + 1}`, bitrixContactId: st?.bitrixContactId ?? null,
            status: k === 0 && cl.status === 'open' ? 'pending' : 'active', enrolledAt: iso((k + 1) * DAY) };
        }));
      }
    }

    // Attendance for the last two weeks of weekdays in classes that have started: most come, a few are late or away
    const REASONS = ['Автобус саатсан', 'Өвчтэй', null];
    for (const course of this.training) for (const cl of course.classes) {
      if (!cl.startsOn || Date.parse(cl.startsOn) > Date.now()) continue;
      const people = this.enrollments.get(cl.id) || [];
      for (let d = 1; d <= 14; d++) {
        const day = new Date(Date.now() - d * DAY);
        if (day.getUTCDay() === 0 || day.getUTCDay() === 6) continue;
        const m = new Map<string, { mark: AttendanceMark; reason: string | null }>();
        people.forEach((e, k) => {
          const roll = (k * 7 + d * 3) % 17;
          const mark: AttendanceMark = k === 2 && d % 2 ? 'absent' : roll === 0 ? 'absent' : roll === 1 ? 'late' : roll === 2 ? 'excused' : 'present';
          m.set(e.accountId, { mark, reason: mark === 'present' ? null : REASONS[(k + d) % 3] });
        });
        this.attendance.set(`${cl.id}:${day.toISOString().slice(0, 10)}`, m);
      }
    }

    // Chats with some of them
    const lines = ['Сайн байна уу, визний материалд юу хэрэгтэй вэ?', 'Паспортын хуулбар, зураг 2 ширхэг, банкны тодорхойлолт.', 'Баярлалаа! Банкны тодорхойлолт хэдэн төгрөгтэй байх ёстой вэ?'];
    this.students.slice(0, 6).forEach((s, i) => {
      const conv = { id: uuid(), studentId: s.id, consultantId: null, lastMessageAt: null as string | null, createdAt: iso(5 * DAY), readAt: i % 2 ? iso(0) : null };
      this.conversations.push(conv);
      const n = 1 + (i % 3);
      for (let k = 0; k < n; k++) {
        const at = iso((6 - i) * 3600_000 - k * 600_000);
        this.messages.push({ id: this.messages.length + 1, conversationId: conv.id, senderId: k % 2 ? 'staff' : s.id, fromStudent: k % 2 === 0, senderName: k % 2 ? 'Demo consultant' : null, body: lines[k], createdAt: at });
        conv.lastMessageAt = at;
      }
    });
  }

  private convView(c: FakeApp['conversations'][number]): AppConversation {
    const s = this.students.find((x) => x.id === c.studentId);
    const msgs = this.messages.filter((m) => m.conversationId === c.id);
    const last = msgs[msgs.length - 1];
    const unread = msgs.filter((m) => m.fromStudent && (!c.readAt || m.createdAt > c.readAt)).length;
    return {
      id: c.id, studentId: c.studentId, studentName: s ? `${s.lastName} ${s.firstName}`.trim() : '', bitrixContactId: s?.bitrixContactId ?? null,
      consultantId: c.consultantId, lastMessageAt: c.lastMessageAt, lastMessage: last?.body ?? null, unread,
    };
  }

  private routes() {
    const a = this.app;
    const admin = '/admin/v1';
    const actorName = (h: string | undefined) => (h ? decodeURIComponent(h) : null);

    a.get(`${admin}/me`, (c) => c.json({ id: 'demo-service', email: 'dashboard@eduline.local', role: 'admin' }));

    // Students
    a.get(`${admin}/students`, (c) => {
      const q = (c.req.query('q') || '').toLowerCase();
      const group = c.req.query('group');
      const status = c.req.query('bitrixStatus');
      const contact = c.req.query('bitrixContactId');
      const limit = Math.min(Number(c.req.query('limit') || 50), 200);
      const offset = Number(c.req.query('cursor') || 0);
      let rows = this.students.filter((s) =>
        (!q || `${s.lastName} ${s.firstName} ${s.email || ''} ${s.phone || ''}`.toLowerCase().includes(q))
        && (!group || s.group === group) && (!status || s.bitrixStatus === status)
        && (!contact || s.bitrixContactId === Number(contact)));
      rows = [...rows].sort((x, y) => y.createdAt.localeCompare(x.createdAt));
      const page = rows.slice(offset, offset + limit);
      return c.json({ items: page, nextCursor: offset + limit < rows.length ? String(offset + limit) : null });
    });
    a.get(`${admin}/students/:id`, (c) => {
      const s = this.students.find((x) => x.id === c.req.param('id'));
      return s ? c.json(s) : c.json(err('not_found'), 404);
    });
    a.post(`${admin}/students/:id/relink`, (c) => {
      const s = this.students.find((x) => x.id === c.req.param('id'));
      if (!s) return c.json(err('not_found'), 404);
      if (!s.bitrixContactId) { s.bitrixStatus = 'pending'; s.bitrixError = null; } else { s.bitrixStatus = 'matched'; s.bitrixLinkedAt = new Date().toISOString(); }
      return c.json(s);
    });

    // Groups & packages
    a.get(`${admin}/groups`, (c) => c.json(this.groups.map((g) => ({ ...g, packages: g.packages.filter((p) => p.active).map(({ active, ...p }) => p) }))));
    a.patch(`${admin}/groups/:id`, async (c) => {
      const g = this.groups.find((x) => x.id === c.req.param('id'));
      if (!g) return c.json(err('not_found'), 404);
      const b = await c.req.json<Partial<AppGroup>>();
      if (b.name !== undefined) g.name = String(b.name).slice(0, 80);
      if (b.mascot !== undefined) g.mascot = b.mascot;
      return c.json(g);
    });
    a.post(`${admin}/packages`, async (c) => {
      const b = await c.req.json<{ groupId: string; name: string; description?: string }>();
      const g = this.groups.find((x) => x.id === b.groupId);
      if (!g || !b.name) return c.json(err('bad_request', 'groupId and name are required'), 400);
      const p = { id: uuid(), name: b.name, description: b.description || '', active: true };
      g.packages.push(p);
      return c.json(p, 201);
    });
    a.patch(`${admin}/packages/:id`, async (c) => {
      const b = await c.req.json<{ name?: string; description?: string; active?: boolean }>();
      for (const g of this.groups) {
        const p = g.packages.find((x) => x.id === c.req.param('id'));
        if (p) { Object.assign(p, Object.fromEntries(Object.entries(b).filter(([, v]) => v !== undefined))); return c.json(p); }
      }
      return c.json(err('not_found'), 404);
    });

    // Posts
    a.get(`${admin}/posts`, (c) => {
      const status = c.req.query('status');
      const kind = c.req.query('kind');
      const items = this.posts.filter((p) => (!status || p.status === status) && (!kind || p.kind === kind))
        .sort((x, y) => y.updatedAt.localeCompare(x.updatedAt));
      return c.json({ items });
    });
    a.post(`${admin}/posts`, async (c) => {
      const b = await c.req.json<Partial<AppPost>>();
      if (!b.title || !['blog', 'news', 'kt'].includes(String(b.kind))) return c.json(err('bad_request', 'kind and title are required'), 400);
      const p: AppPost = { id: uuid(), kind: b.kind!, title: b.title, summary: b.summary || '', body: b.body || '', coverKey: null, coverUrl: null, groupIds: b.groupIds || [], requiresContract: !!b.requiresContract, status: 'draft', publishedAt: null, updatedAt: new Date().toISOString() };
      this.posts.push(p);
      return c.json(p, 201);
    });
    // The demo has no file storage, like the API before S3 is set up.
    a.post(`${admin}/posts/uploads`, (c) => c.json(err('storage_unavailable', 'The demo has no file storage.'), 503));
    a.patch(`${admin}/posts/:id`, async (c) => {
      const p = this.posts.find((x) => x.id === c.req.param('id'));
      if (!p) return c.json(err('not_found'), 404);
      const b = await c.req.json<Partial<AppPost>>();
      for (const k of ['kind', 'title', 'summary', 'body', 'groupIds', 'requiresContract', 'status'] as const) if (b[k] !== undefined) (p as any)[k] = b[k];
      p.updatedAt = new Date().toISOString();
      return c.json(p);
    });
    a.post(`${admin}/posts/:id/publish`, (c) => {
      const p = this.posts.find((x) => x.id === c.req.param('id'));
      if (!p) return c.json(err('not_found'), 404);
      p.status = 'published'; p.publishedAt = new Date().toISOString(); p.updatedAt = p.publishedAt;
      return c.json(p);
    });
    a.delete(`${admin}/posts/:id`, (c) => {
      const p = this.posts.find((x) => x.id === c.req.param('id'));
      if (!p) return c.json(err('not_found'), 404);
      p.status = 'archived'; p.updatedAt = new Date().toISOString();
      return c.body(null, 204);
    });

    // Announcements (push + in-app inbox)
    a.get(`${admin}/announcements`, (c) => c.json({ items: [...this.announcements].sort((x, y) => y.createdAt.localeCompare(x.createdAt)) }));
    a.post(`${admin}/announcements`, async (c) => {
      const b = await c.req.json<{ title: string; body: string; groupIds?: string[]; data?: { route?: string } }>();
      if (!b.title || !b.body) return c.json(err('bad_request', 'title and body are required'), 400);
      const groups = b.groupIds || [];
      const recipients = this.students.filter((s) => !groups.length || (s.group && groups.includes(s.group))).length;
      const x: AppAnnouncement = { id: uuid(), title: b.title, body: b.body, groupIds: groups, data: b.data || {}, recipients, sentBy: c.req.header('x-eduline-actor') || null, createdAt: new Date().toISOString() };
      this.announcements.push(x);
      return c.json(x, 201);
    });

    // Schools: the list is the app's public search; edits are admin routes
    a.get('/v1/schools', (c) => {
      const q = (c.req.query('q') || '').toLowerCase();
      return c.json({ items: this.schools.filter((s) => s.published && (!q || s.name.toLowerCase().includes(q))) });
    });
    a.get(`${admin}/schools`, (c) => {
      const q = (c.req.query('q') || '').toLowerCase();
      return c.json({ items: this.schools.filter((s) => !q || s.name.toLowerCase().includes(q)) });
    });
    a.patch(`${admin}/schools/:id`, async (c) => {
      const s = this.schools.find((x) => x.id === c.req.param('id'));
      if (!s) return c.json(err('not_found'), 404);
      const b = await c.req.json<Partial<AppSchool>>();
      for (const k of ['name', 'city', 'kind', 'hasScholarship', 'hasDorm', 'published'] as const) if (b[k] !== undefined) (s as any)[k] = b[k];
      return c.json(s);
    });

    // Training centre: the course list and detail are the app's own routes; enrollments are an admin route
    a.get('/v1/training/courses', (c) => c.json({ items: this.training.map(({ steps, classes, ...x }) => ({
      ...x, stepCount: steps.length, openClassCount: classes.filter((k) => k.status === 'open').length,
    })) }));
    a.get('/v1/training/courses/:id', (c) => {
      const x = this.training.find((t) => t.id === c.req.param('id'));
      return x ? c.json(x) : c.json(err('not_found'), 404);
    });
    a.get(`${admin}/training/classes/:id/enrollments`, (c) => {
      const list = this.enrollments.get(c.req.param('id'));
      return list ? c.json({ items: list }) : c.json(err('not_found'), 404);
    });

    // Training class attendance and fees (not built in the Go API yet)
    const classOf = (id: string) => this.training.flatMap((t) => t.classes).find((k) => k.id === id);
    const rateOf = (classId: string, accountId: string) => {
      let days = 0, came = 0;
      for (const [k, m] of this.attendance) {
        if (!k.startsWith(`${classId}:`)) continue;
        const x = m.get(accountId);
        if (!x) continue;
        days++; if (x.mark === 'present' || x.mark === 'late') came++;
      }
      return days ? came / days : null;
    };
    const dayView = (classId: string, date: string): AttendanceDay => {
      const m = this.attendance.get(`${classId}:${date}`);
      return { classId, date, items: (this.enrollments.get(classId) || []).filter((e) => e.status === 'active' || e.status === 'pending').map((e) => ({
        accountId: e.accountId, fullName: e.fullName, mark: m?.get(e.accountId)?.mark ?? null, reason: m?.get(e.accountId)?.reason ?? null, rate: rateOf(classId, e.accountId),
      })) };
    };
    a.get(`${admin}/training/classes/:id/attendance`, (c) => {
      const id = c.req.param('id');
      if (!classOf(id)) return c.json(err('not_found'), 404);
      return c.json(dayView(id, c.req.query('date') || new Date().toISOString().slice(0, 10)));
    });
    a.put(`${admin}/training/classes/:id/attendance`, async (c) => {
      const id = c.req.param('id');
      if (!classOf(id)) return c.json(err('not_found'), 404);
      const b = await c.req.json<{ date: string; marks: { accountId: string; mark: AttendanceMark; reason?: string | null }[] }>();
      const k = `${id}:${b.date}`;
      const m = this.attendance.get(k) || new Map();
      for (const x of b.marks) m.set(x.accountId, { mark: x.mark, reason: x.reason ?? null });
      this.attendance.set(k, m);
      return c.json(dayView(id, b.date));
    });
    a.get(`${admin}/training/classes/:id/fees`, (c) => {
      const id = c.req.param('id');
      if (!classOf(id)) return c.json(err('not_found'), 404);
      const period = c.req.query('period') || new Date().toISOString().slice(0, 7);
      const past = period < new Date().toISOString().slice(0, 7);
      const out: ClassFees = { classId: id, period, items: (this.enrollments.get(id) || []).filter((e) => e.status === 'active').map((e, k) => ({
        accountId: e.accountId, fullName: e.fullName, amount: 350_000, dueOn: `${period}-05`,
        paidAt: past || k % 4 !== 1 ? `${period}-0${1 + (k % 5)}T10:00:00Z` : null,
      })) };
      return c.json(out);
    });

    // Chat
    a.get(`${admin}/chat/conversations`, (c) => {
      const student = c.req.query('studentId');
      const query = c.req.query('q')?.trim().toLowerCase();
      const unread = c.req.query('unread') === '1';
      const cursor = c.req.query('cursor');
      const limit = Math.min(100, Math.max(1, Number(c.req.query('limit')) || 20));
      const items = this.conversations.filter((x) => !student || x.studentId === student).map((x) => this.convView(x))
        .filter((x) => (!unread || x.unread > 0) && (!query || x.studentName.toLowerCase().includes(query) || x.lastMessage?.toLowerCase().includes(query)))
        .sort((x, y) => (y.lastMessageAt || '').localeCompare(x.lastMessageAt || '') || y.id.localeCompare(x.id));
      const start = cursor ? items.findIndex((item) => item.id === cursor) + 1 : 0;
      const page = items.slice(start, start + limit);
      return c.json({ items: page, nextCursor: start + page.length < items.length ? page.at(-1)?.id : null });
    });
    a.post(`${admin}/chat/conversations`, async (c) => {
      const b = await c.req.json<{ studentId: string }>();
      if (!this.students.some((s) => s.id === b.studentId)) return c.json(err('not_found'), 404);
      let conv = this.conversations.find((x) => x.studentId === b.studentId);
      if (!conv) this.conversations.push((conv = { id: uuid(), studentId: b.studentId, consultantId: null, lastMessageAt: null, createdAt: new Date().toISOString(), readAt: null }));
      return c.json(this.convView(conv!), 201);
    });
    a.get(`${admin}/chat/conversations/:id/messages`, (c) => {
      const conv = this.conversations.find((x) => x.id === c.req.param('id'));
      if (!conv) return c.json(err('not_found'), 404);
      conv.readAt = new Date().toISOString();
      return c.json({ items: this.messages.filter((m) => m.conversationId === conv.id) });
    });
    a.post(`${admin}/chat/conversations/:id/messages`, async (c) => {
      const conv = this.conversations.find((x) => x.id === c.req.param('id'));
      if (!conv) return c.json(err('not_found'), 404);
      const b = await c.req.json<{ body: string }>();
      if (!String(b.body || '').trim()) return c.json(err('bad_request', 'body is required'), 400);
      const m: AppMessage = { id: this.messages.length + 1, conversationId: conv.id, senderId: 'staff', fromStudent: false, senderName: actorName(c.req.header('x-eduline-actor-name')), body: String(b.body).slice(0, 4000), createdAt: new Date().toISOString() };
      this.messages.push(m);
      conv.lastMessageAt = m.createdAt;
      conv.readAt = m.createdAt;
      return c.json(m, 201);
    });

    a.all('*', (c) => c.json(err('not_found', `${c.req.method} ${c.req.path}`), 404));
  }
}

let shared: FakeApp | null = null;
export const demoApp = () => (shared ||= new FakeApp());
