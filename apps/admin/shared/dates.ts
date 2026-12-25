// Dates in a student's journey that someone has to act on or be ready for: interviews, payment and document
// deadlines, flights, dorm move-in, class starts, and documents that expire (bank statement, passport).
// The Хуваарь page, the "coming up" fold on the home screen and the director's overview read them from Bitrix24 date
// fields listed here. Reminders to students stay with Bitrix24 robots; this only shows staff what is coming.
// Field codes come from shared/portal.generated.json. Change this file when the date fields change.
import { SP } from './teams';
import type { FieldDef, Portal } from './portal';

export type DateKind = 'interview' | 'payment' | 'documents' | 'travel' | 'class' | 'expiry';
export const DATE_KINDS: DateKind[] = ['interview', 'payment', 'documents', 'travel', 'class', 'expiry'];

export interface DateField {
  /** Record type: 2 = deal, 3 = the student's contact, 10xx = smart process */
  et: number;
  code: string;
  kind: DateKind;
  /** A deadline (pay by, send by): it stays on the list after it passes, as late. Other dates drop off once past. */
  deadline?: boolean;
  /** Only while the record is in one of these stages ("DT1042_21:*" = any stage of that pipeline). Omit for any. */
  openAt?: string[];
  /** The field holds the day a document was issued; it is valid this many days (a bank statement: 20). */
  validDays?: number;
}

// D4 (Хэлний бэлтгэл), pipeline 19 in journey order: up to and including a stage
const D4_19 = ['DT1042_19:NEW', 'DT1042_19:UC_RSS1BZ', 'DT1042_19:PREPARATION', 'DT1042_19:CLIENT', 'DT1042_19:UC_T9JOE9',
  'DT1042_19:UC_4C7R12', 'DT1042_19:UC_SA20MK', 'DT1042_19:UC_JJ0W19', 'DT1042_19:UC_IVPHZN', 'DT1042_19:UC_0CK6X6',
  'DT1042_19:UC_0NQF10', 'DT1042_19:UC_C8L9ZE'];
const D4_BEFORE_KOREA = ['DT1042_19:*', 'DT1042_21:*', 'DT1042_41:*'];
// D2 Mongolia (Үндсэн анги mn), pipeline 25 in journey order
const MN_25 = ['DT1046_25:NEW', 'DT1046_25:UC_DGBEVJ', 'DT1046_25:PREPARATION', 'DT1046_25:UC_67QD00', 'DT1046_25:UC_D3WEKG', 'DT1046_25:CLIENT'];
const upTo = (list: string[], last: string) => list.slice(0, list.indexOf(last) + 1);

export const DATE_FIELDS: DateField[] = [
  // D4 school step
  { et: SP.D4, code: 'UF_CRM_9_1789392201838', kind: 'documents', deadline: true, openAt: upTo(D4_19, 'DT1042_19:UC_RSS1BZ') },   // Материал бүрдүүлэлтийн хугацаа
  { et: SP.D4, code: 'UF_CRM_9_1789392220019', kind: 'documents', deadline: true, openAt: upTo(D4_19, 'DT1042_19:PREPARATION') }, // Онлайн бүртгэлийн хугацаа
  { et: SP.D4, code: 'UF_CRM_9_1788164093316', kind: 'interview', openAt: upTo(D4_19, 'DT1042_19:CLIENT') },                     // Ярилцлагын шатны хуваарь
  { et: SP.D4, code: 'UF_CRM_9_1789392244584', kind: 'interview', openAt: upTo(D4_19, 'DT1042_19:CLIENT') },                     // Ярилцлага авах өдөр
  { et: SP.D4, code: 'UF_CRM_9_1789396642927', kind: 'payment', deadline: true, openAt: upTo(D4_19, 'DT1042_19:UC_SA20MK') },    // Сургалтын төлбөр төлөх хугацаа
  { et: SP.D4, code: 'UF_CRM_9_1789396658065', kind: 'payment', deadline: true, openAt: D4_19 },                                  // Дотуур байрны төлбөр төлөх хугацаа
  { et: SP.D4, code: 'UF_CRM_9_DORM_DEADLINE', kind: 'payment', deadline: true, openAt: D4_19 },                                  // Дотуур байрны төлбөр төлөх хугацаа (robot)
  { et: SP.D4, code: 'UF_CRM_9_1789396770522', kind: 'class', openAt: D4_BEFORE_KOREA },                                          // LEVEL TEST авах өдөр
  { et: SP.D4, code: 'UF_CRM_9_LEVEL_TEST_AT', kind: 'class', openAt: D4_BEFORE_KOREA },                                          // Түвшин тогтоох шалгалтын өдөр
  // D4 visa and travel
  { et: SP.D4, code: 'UF_CRM_9_1789396677148', kind: 'travel', deadline: true, openAt: D4_BEFORE_KOREA },                         // Тосох үйлчилгээ шийдэх хугацаа
  { et: SP.D4, code: 'UF_CRM_9_1788082672', kind: 'travel', openAt: D4_BEFORE_KOREA },                                            // Нислэгийн өдөр цаг
  { et: SP.D4, code: 'UF_CRM_9_1789396743932', kind: 'travel', openAt: D4_BEFORE_KOREA },                                         // Хилээр нэвтрэх өдөр
  { et: SP.D4, code: 'UF_CRM_9_1789396708088', kind: 'travel', openAt: D4_BEFORE_KOREA },                                         // Дотуур байранд орох өдөр
  { et: SP.D4, code: 'UF_CRM_9_1789396756712', kind: 'class', openAt: D4_BEFORE_KOREA },                                          // Хичээл эхлэх өдөр
  // D2 Mongolia school step
  { et: SP.D2_MN, code: 'UF_CRM_11_1786948853', kind: 'documents', deadline: true, openAt: upTo(MN_25, 'DT1046_25:UC_D3WEKG') }, // Шуудан сургууль дээр очсон байх хугацаа
  { et: SP.D2_MN, code: 'UF_CRM_11_INTERVIEW_AT', kind: 'interview', openAt: MN_25 },                                             // Ярилцлагын огноо, цаг
  // Сургалт and deals: first class
  { et: 2, code: 'UF_CRM_1791265298', kind: 'class' },                                                                             // Хичээл эхлэх өдөр
  { et: SP.SURGALT, code: 'UF_CRM_7_1788609383', kind: 'class' },                                                                  // Хичээл эхлэх хугацаа
  { et: SP.CLASSES, code: 'UF_CRM_17_1791222477', kind: 'class' },                                                                 // Анги: хичээл эхлэх өдөр
];

/** Document dates nobody has to list here: once a date field with one of these names exists in Bitrix24 (on the
 *  student's contact or on their deal or school record), it shows up by itself. "Паспортын хүчинтэй хугацаа" is the
 *  day the passport expires; "Дансны хуулгын огноо" is the day the bank statement was issued (valid as many days as Settings → Times says). */
export const EXPIRY_NAMES: { test: RegExp; bank?: boolean }[] = [
  { test: /паспорт.*(хүчинтэй|дуусах)|passport.*expir/i },
  { test: /(дансны|банкны).*(хуулг|баталгаа).*(огноо|өдөр)|bank.*statement.*date/i, bank: true },
];
/** Until the setting is read: times.bank_statement_days (backend platform/validity). */
export const BANK_STATEMENT_DAYS = 20;
/** Expiring documents warn this many days ahead (D-7, then D-3 in red). */
export const EXPIRY_WARN = 7;
export const EXPIRY_URGENT = 3;

const isDate = (f?: FieldDef) => !!f && (f.type === 'date' || f.type === 'datetime');

/** The listed fields that exist in this portal, plus any expiring-document fields found by name. */
export function dateFields(portal?: Portal, bankDays = BANK_STATEMENT_DAYS): DateField[] {
  if (!portal) return [];
  const listed = DATE_FIELDS.filter((f) => isDate(portal.fields[String(f.et)]?.[f.code]));
  const types = [2, 3, SP.D4, SP.D2_MN, SP.D2_KR];
  const found: DateField[] = [];
  for (const et of types) {
    for (const [code, def] of Object.entries(portal.fields[String(et)] || {})) {
      if (!isDate(def)) continue;
      const hit = EXPIRY_NAMES.find((x) => x.test.test(def.label));
      if (hit) found.push({ et, code, kind: 'expiry', deadline: true, ...(hit.bank ? { validDays: bankDays } : {}) });
    }
  }
  return [...listed, ...found];
}

/** What to ask /api/records for: the record's own date columns, and the contact's. */
export function dateColumns(fields: DateField[]) {
  return {
    columns: [...new Set(fields.filter((f) => f.et !== 3).map((f) => f.code))],
    contactColumns: [...new Set(fields.filter((f) => f.et === 3).map((f) => f.code))],
  };
}

export interface DatedRow {
  key: string; entityTypeId: number; categoryId: number; stageId: string;
  values?: Record<string, unknown>; contact?: { values?: Record<string, unknown> } | null;
}

export interface DateItem<R extends DatedRow = DatedRow> {
  key: string; row: R; field: DateField;
  /** YYYY-MM-DD, the day it happens (for an issued document: the day it stops being valid) */
  date: string;
  /** HH:MM when the field has a time of day */
  time?: string;
  /** Days from today: negative = past */
  days: number;
  late: boolean;
}

/** Today as YYYY-MM-DD in a time zone. */
export function todayIn(timeZone: string, now = new Date()): string {
  return new Intl.DateTimeFormat('en-CA', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' }).format(now);
}

const DAY = 864e5;
const dayNum = (iso: string) => Date.parse(`${iso}T00:00:00Z`) / DAY;
const addDays = (iso: string, n: number) => new Date(Date.parse(`${iso}T00:00:00Z`) + n * DAY).toISOString().slice(0, 10);

function parse(v: unknown): { date: string; time?: string } | null {
  const s = Array.isArray(v) ? v[0] : v;
  if (typeof s !== 'string') return null;
  const m = /^(\d{4}-\d{2}-\d{2})(?:[T ](\d{2}):(\d{2}))?/.exec(s);
  if (!m) return null;
  return { date: m[1], ...(m[2] && `${m[2]}:${m[3]}` !== '00:00' ? { time: `${m[2]}:${m[3]}` } : {}) };
}

function open(f: DateField, stageId: string) {
  if (!f.openAt) return true;
  return f.openAt.some((s) => (s.endsWith(':*') ? stageId.startsWith(s.slice(0, -1)) : s === stageId));
}

/**
 * Every date on these rows from `ahead` days ahead back to today, plus deadlines and expired documents up to `past`
 * days late, soonest first (late ones first of all).
 */
export function collectDates<R extends DatedRow>(rows: R[], fields: DateField[], today: string, opts: { ahead?: number; past?: number } = {}): DateItem<R>[] {
  const ahead = opts.ahead ?? 14;
  const past = opts.past ?? 14;
  const out: DateItem<R>[] = [];
  const byEt = new Map<number, DateField[]>();
  for (const f of fields) byEt.set(f.et, [...(byEt.get(f.et) || []), f]);
  for (const r of rows) {
    const mine = [...(byEt.get(r.entityTypeId) || []), ...(byEt.get(3) || [])];
    const seen = new Set<string>();
    for (const f of mine) {
      if (!open(f, r.stageId)) continue;
      const raw = f.et === 3 ? r.contact?.values?.[f.code] : r.values?.[f.code];
      const p = parse(raw);
      if (!p) continue;
      const date = f.validDays ? addDays(p.date, f.validDays) : p.date;
      const days = Math.round(dayNum(date) - dayNum(today));
      const keep = days >= 0 ? days <= (f.kind === 'expiry' ? Math.max(ahead, EXPIRY_WARN) : ahead) : !!f.deadline && -days <= past;
      if (!keep) continue;
      // One contact date (a passport) shows once per student, not on each of their records
      const k = f.et === 3 ? `${f.code}:${(r.contact as { id?: number } | null)?.id ?? r.key}` : `${r.key}:${f.code}`;
      if (seen.has(k)) continue;
      seen.add(k);
      out.push({ key: k, row: r, field: f, date, ...(p.time && !f.validDays ? { time: p.time } : {}), days, late: days < 0 });
    }
  }
  // Contact dates can repeat across a student's records: keep one
  const uniq = new Map(out.map((x) => [x.key, x]));
  return [...uniq.values()].sort((a, b) => a.days - b.days || (a.time || '').localeCompare(b.time || ''));
}

export type Bucket = 'late' | 'today' | 'tomorrow' | 'week' | 'later';
export const BUCKETS: Bucket[] = ['late', 'today', 'tomorrow', 'week', 'later'];
export const bucketOf = (days: number): Bucket => (days < 0 ? 'late' : days === 0 ? 'today' : days === 1 ? 'tomorrow' : days <= 7 ? 'week' : 'later');

/** An expiring document within D-3 (or already expired), or a deadline today or past: worth a red mark. */
export const isUrgent = (x: DateItem) => x.late || (x.field.kind === 'expiry' ? x.days <= EXPIRY_URGENT : !!x.field.deadline && x.days <= 1);
