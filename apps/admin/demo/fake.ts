// The demo portal's made-up students: a small in-memory Bitrix24 with the real pipelines, stages and fields from
// shared/portal.generated.json. `npm run export-rules` (test/demo-export.test.ts) writes its starting data to
// backend/internal/bitrix/demo/portal.json.gz, which the Go API serves when BITRIX_DEMO=1. It still answers the
// REST methods the dashboard's old Worker used, which keeps the seeding code (robots, journeys) honest.
import { SNAPSHOT } from '../shared/snapshot';
import { decode } from './qs';
import { LISTS, PRESETS, type Cond } from '../shared/presets';
import { SHEET_TABS } from '../shared/sheetTabs';
import { SP, TEAMS, type Team } from '../shared/teams';
import { requiredAt } from '../shared/portal';
import { MILESTONES } from '../shared/milestones';
import { DATE_FIELDS } from '../shared/dates';

/** One Bitrix24 REST call, as the dashboard's server made it. */
export interface BxRequest {
  method: string;
  params?: Record<string, unknown>;
  /** A person's OAuth access token. Without it the inbound webhook is used. */
  token?: string;
}

export interface BxResponse {
  result?: unknown;
  total?: number;
  next?: number;
  error?: string;
  error_description?: string;
  status: number;
}

type Item = Record<string, unknown> & { id: number; entityTypeId: number };

const FIRST = ['Батболд', 'Сарангэрэл', 'Тэмүүлэн', 'Анужин', 'Билгүүн', 'Номин', 'Хулан', 'Мөнхжин', 'Энхжин', 'Түвшин', 'Солонго', 'Ганзориг',
  'Мишээл', 'Тэмүүжин', 'Ариунзаяа', 'Эрдэнэ', 'Уянга', 'Хонгорзул', 'Пүрэвдорж', 'Нандин-Эрдэнэ', 'Төгөлдөр', 'Марал', 'Ганбаатар', 'Индра',
  'Сүндэр', 'Амарбаясгалан', 'Отгонбаяр', 'Гэрэлмаа', 'Бямбасүрэн', 'Цогтбаяр', 'Наранчимэг'];
const SEX = ['1759', '1761'];
const LAST = ['Б.', 'Г.', 'Д.', 'Э.', 'Ж.', 'М.', 'Н.', 'О.', 'С.', 'Т.', 'Ц.', 'Х.', 'Л.', 'П.', 'Р.', 'Ч.', 'Я.', 'А.', 'У.'];

/** Demo staff: Bitrix24 user id, name and the team and role they stand for, so "View as" can pick a real person
 *  and every team member has their own students. IDs 1, 11, 21, 31, 41 and 51 are used by the tests. */
export const DEMO_STAFF: { id: number; name: string; last: string; email: string; team: string | null; role: string }[] = [
  { id: 1, name: 'Админ', last: 'Эдулайн', email: 'admin@example.com', team: null, role: 'admin' },
  { id: 2, name: 'Эрдэнэбат', last: 'Г.', email: 'director@example.com', team: null, role: 'admin' },
  { id: 11, name: 'Сарнай', last: 'Д.', email: 'd4@example.com', team: 'd4mn', role: 'staff' },
  { id: 12, name: 'Тэмүүжин', last: 'Б.', email: 'd4.2@example.com', team: 'd4mn', role: 'staff' },
  { id: 13, name: 'Оюунчимэг', last: 'Г.', email: 'd4.manager@example.com', team: 'd4mn', role: 'manager' },
  { id: 21, name: 'Оюука', last: 'Б.', email: 'd2mn@example.com', team: 'd2mn', role: 'staff' },
  { id: 22, name: 'Мөнх-Эрдэнэ', last: 'С.', email: 'd2mn.2@example.com', team: 'd2mn', role: 'staff' },
  { id: 23, name: 'Цэцэгмаа', last: 'Л.', email: 'd2mn.manager@example.com', team: 'd2mn', role: 'manager' },
  { id: 31, name: 'Минжи', last: 'Ж.', email: 'd2kr@example.com', team: 'd2kr', role: 'staff' },
  { id: 32, name: 'Хонгор', last: 'Э.', email: 'd2kr.2@example.com', team: 'd2kr', role: 'staff' },
  { id: 33, name: 'Ган-Очир', last: 'Ц.', email: 'seoul.manager@example.com', team: 'd2kr', role: 'manager' },
  { id: 41, name: 'Ану', last: 'Т.', email: 'surgalt@example.com', team: 'surgalt', role: 'staff' },
  { id: 42, name: 'Батзаяа', last: 'О.', email: 'surgalt.2@example.com', team: 'surgalt', role: 'staff' },
  { id: 43, name: 'Нарантуяа', last: 'П.', email: 'surgalt.manager@example.com', team: 'surgalt', role: 'manager' },
  { id: 51, name: 'Болор', last: 'Н.', email: 'acc@example.com', team: 'acc_mn', role: 'accountant' },
  { id: 52, name: 'Сэлэнгэ', last: 'Д.', email: 'acc.kr@example.com', team: 'acc_kr', role: 'accountant' },
  { id: 53, name: 'Энхтуяа', last: 'Р.', email: 'cfo@example.com', team: 'acc_mn', role: 'manager' },
  { id: 54, name: 'Жихён', last: 'К.', email: 'cfo.kr@example.com', team: 'acc_kr', role: 'manager' },
  { id: 61, name: 'Уянга', last: 'М.', email: 'cc@example.com', team: 'cc', role: 'staff' },
  { id: 62, name: 'Дөлгөөн', last: 'А.', email: 'cc.manager@example.com', team: 'cc', role: 'manager' },
  { id: 71, name: 'Мишээл', last: 'Х.', email: 'docs@example.com', team: 'docs', role: 'staff' },
  { id: 72, name: 'Хулан', last: 'Я.', email: 'docs.manager@example.com', team: 'docs', role: 'manager' },
  { id: 75, name: 'Номин', last: 'Ш.', email: 'fr@example.com', team: 'fr', role: 'staff' },
  { id: 76, name: 'Эрдэнэбат', last: 'Ж.', email: 'fr.manager@example.com', team: 'fr', role: 'manager' },
  { id: 63, name: 'Солонго', last: 'Б.', email: 'reception@example.com', team: 'deposit', role: 'staff' },
  { id: 64, name: 'Ариунаа', last: 'Г.', email: 'reception.manager@example.com', team: 'deposit', role: 'manager' },
  { id: 91, name: 'Батбаяр', last: 'Д.', email: 'exec.director@example.com', team: 'mgmt', role: 'manager' },
  { id: 81, name: 'Баясгалан', last: 'Ч.', email: 'kt@example.com', team: 'kt', role: 'staff' },
  { id: 82, name: 'Төгс', last: 'У.', email: 'kt.manager@example.com', team: 'kt', role: 'manager' },
];

/** Students each person sees at least: in every ready-made view and hand-off list, and in each single-stage view. */
export const DEMO_MIN_PER_VIEW = 2;
export const DEMO_MIN_PER_STAGE = 2;

const DAY = 86_400_000;

/** The demo's Bitrix24 lists (schools, years, programs…): element ids are <list id>·100 + position. */
export const SCHOOL_LISTS = [37, 39, 41, 43, 45, 55];
export function demoList(iblock: number): string[] {
  const demo: Record<string, string[]> = {
    37: ['Gachon University', 'Hanyang University', 'Hongik University', 'Inha University', 'Korea University', 'Sunmoon University'],
    47: ['2026', '2027', '2028'], 49: ['Хавар', 'Намар'], 61: ['Бакалавр', 'Магистр', 'Коллеж'], 63: ['Англи хэл', 'Солонгос хэл'],
    39: ['Gachon University', 'Hanyang University', 'Inha University'], 41: ['Gachon University', 'Inha University'],
  };
  // School lists (one per choice slot, plus D4's) end with the "write the name yourself" option
  const base = demo[String(iblock)] || (SCHOOL_LISTS.includes(iblock) ? ['Gachon University', 'Inha University'] : ['Сонголт 1', 'Сонголт 2']);
  return SCHOOL_LISTS.includes(iblock) ? [...base, 'Бусад / Сургуулийн нэр бичих/'] : base;
}
const SLOT_SCHOOLS = ['UF_CRM_1785406192', 'UF_CRM_1785639619', 'UF_CRM_1785639651', 'UF_CRM_1785639689', 'UF_CRM_1785639714'];

/** The same school in another slot's list (each choice slot has its own Bitrix24 list). */
function sameSchool(id: unknown, to: number): string | null {
  const n = Number(id); const from = Math.floor(n / 100);
  const name = demoList(from)[n - from * 100 - 1];
  const i = demoList(to).indexOf(name);
  return i >= 0 ? String(to * 100 + i + 1) : null;
}

/** Journey building blocks (kr-student-journey.md, mn-d2-journey.md, d4-journey.md). */
interface StudentOpts {
  bare?: boolean;          // a confirmed deal without its school items (the caller adds them)
  contactId?: number;      // the same person in a second pipeline (hand-offs between teams)
  movedMs?: number;        // how long ago they reached the stage, to the millisecond (this week's wins)
  swapPending?: boolean;   // Seoul swap: the deal is back at 3 and the new school isn't chosen yet
}
const iso = (ms: number) => new Date(ms).toISOString();
const at = (daysAgo: number) => iso(Date.now() - daysAgo * DAY);
const D4_CHAIN = [19, 21, 41, 43];
const P25 = ['NEW', 'UC_DGBEVJ', 'PREPARATION', 'UC_67QD00', 'UC_D3WEKG', 'CLIENT', 'UC_EP0QW9', 'UC_1NFBPZ', 'UC_N5RWDO', 'UC_BKCXGD', 'UC_3V444Z', 'SUCCESS'].map((s) => `DT1046_25:${s}`);
const P27 = ['NEW', 'UC_LCDFHV', 'PREPARATION', 'CLIENT', 'UC_O5ALGL', 'UC_658QFR', 'UC_ME3XE2', 'SUCCESS'].map((s) => `DT1050_27:${s}`);
const MN33 = ['NEW', 'UC_0E6F5U', 'UC_T0Q802', 'UC_XU3GY2', 'SUCCESS'].map((s) => `DT1050_33:${s}`);
/** School items made in Sep–Oct that were never moved past 1.0. */
const BACKLOG = ['DT1046_25:NEW', 'DT1042_19:NEW'];
/** Refund types (Буцаалт, цуцлалт UF_CRM_23_REFUND_TYPE option ids) that fit each deal pipeline. */
const REFUND_TYPES: Record<number, string[]> = { 7: ['2915', '2919'], 9: ['2913', '2919'], 5: ['2917', '2919'], 3: ['2921'], 0: ['2923'] };
/** Where the school items of a just-confirmed contract are. */
const FIRST_STEP: Record<string, string[]> = {
  'C5:WON': ['DT1042_19:UC_RSS1BZ', 'DT1042_19:PREPARATION'],
  'C7:WON': ['DT1046_25:UC_DGBEVJ', 'DT1046_25:PREPARATION'],
  'C9:WON': ['DT1050_27:NEW', 'DT1050_27:UC_LCDFHV'],
};
/** Each D2 Mongolia school item carries only its own slot's school field. */
const ITEM_SLOTS_1046 = ['UF_CRM_11_1785406270', 'UF_CRM_11_1785641792', 'UF_CRM_11_1785641824', 'UF_CRM_11_1785641852', 'UF_CRM_11_1785641877'];
const ONLINE = 'UF_CRM_13_1791991270094';     // ⭐ Онлайн бүртгэл хийгдсэн эсэх: 2329 Тийм / 2331 Үгүй
const MN_DOCS = 'UF_CRM_13_MN_DOCS_SENT';     // written on the 27 item when its 33 twin reaches Материал илгээсэн
const MN_CHECKLIST = ['UF_CRM_13_1786433581', 'UF_CRM_13_1786433590', 'UF_CRM_13_1786433600', 'UF_CRM_13_1786433608', 'UF_CRM_13_1786433616'];
/** The Mongolia documents item next to a Seoul application: documents are ready before the online application. */
function twin33(st: string, m: number) {
  const i = P27.indexOf(st);
  if (i === 0) return MN33[m % 3];
  if (i === 1) return MN33[2 + (m % 3)];
  return 'DT1050_33:SUCCESS';
}

export class FakeBitrix {
  items = new Map<number, Map<number, Item>>();
  contacts = new Map<number, Record<string, unknown>>();
  comments: { entityType: string; id: number; text: string; at?: string }[] = [];
  users = DEMO_STAFF.map((u) => ({ ID: String(u.id), NAME: u.name, LAST_NAME: u.last, EMAIL: u.email, ACTIVE: true }));
  seq = 1000;
  calls: string[] = [];

  constructor(seed = true) {
    if (seed) this.seed();
  }

  private table(et: number) {
    let t = this.items.get(et);
    if (!t) this.items.set(et, (t = new Map()));
    return t;
  }

  private seed() {
    let n = 0;
    const owners: Record<number, string> = { 1: '1', 3: '41', 5: '11', 7: '21', 9: '31' };
    for (const cat of [1, 3, 5, 7, 9]) {
      const pipe = SNAPSHOT.pipelines.find((p) => p.entityTypeId === 2 && p.categoryId === cat)!;
      const stages = pipe.stages.filter((s) => s.semantics === 'process');
      for (let i = 0; i < 8; i++, n++) {
        const name = `${LAST[n % LAST.length]} ${FIRST[n % FIRST.length]}`;
        const contactId = this.addContact({ NAME: name.split(' ')[1], LAST_NAME: name.split(' ')[0],
          BIRTHDATE: `${2000 + (n % 8)}-0${1 + (n % 9)}-1${n % 9}T00:00:00+09:00`, UF_CRM_1788404690: SEX[n % 2], UF_CRM_1779882735: `E${3100000 + n * 7717}`,
          UF_CRM_1788076480: name.split(' ')[0], UF_CRM_1788076462: name.split(' ')[1], PHONE: [{ VALUE: `+976 99${String(100000 + n * 7919).slice(-6)}`, VALUE_TYPE: 'MOBILE' }], EMAIL: [{ VALUE: `student${n}@example.com`, VALUE_TYPE: 'HOME' }] });
        const days = (n * 3) % 15;
        this.add(2, {
          title: `${name} — ${pipe.name}`, categoryId: cat, stageId: stages[i % stages.length].id,
          contactId, contactIds: [contactId], assignedById: Number(i % 3 === 2 ? '1' : owners[cat]),
          updatedTime: new Date(Date.UTC(2026, 10, 20 - days, 9)).toISOString(),
          movedTime: new Date(Date.UTC(2026, 10, 20 - days - (n % 4), 9)).toISOString(),
          createdTime: i === 0 ? new Date(Date.now() - 864e5).toISOString() : new Date(Date.UTC(2026, 9, 1 + n)).toISOString(),
          opportunity: this.fee(stages[i % stages.length].id, n),
          ...(cat === 9 && i === 1 ? { UF_CRM_1785406192: '3702', UF_CRM_1789722943: 'Бизнесийн удирдлага', UF_CRM_1795352324: '6301', UF_CRM_1785639619: '3901', UF_CRM_1789722957: 'Маркетинг', UF_CRM_1795355454: '2777', UF_CRM_1785657202: '6101' } : {}),
          ...(cat === 9 ? { UF_CRM_1795152770637: [0, 50, 100][n % 3], ...(n % 3 === 0 ? { UF_CRM_1789181770267: '2026-11-0' + (1 + (n % 8)) } : {}) } : {}),
        });
      }
    }
    this.seedTeams();
    this.seedDecisions();
    this.seedSpecialCases();
    this.seedWins();
    this.fillContracts();
    this.fillListFields();
    this.fillDates();
    for (const [id, codes] of this.keepEmpty) for (const t of this.items.values()) { const it = t.get(id); if (it) for (const c of codes) delete it[c]; }
    this.fillInquiries();
    // Like the 24 Nov 2026 backfill on the portal: confirmed deals that already have their items carry the flags
    for (const d of this.table(2).values()) {
      if (d.categoryId !== 9 || d.stageId !== 'C9:WON') continue;
      if (![...this.table(1050).values()].some((x) => Number(x.parentId2) === d.id)) continue;
      for (let n = 1; n <= 5; n++) if (d[SLOT_SCHOOLS[n - 1]]) d[`UF_CRM_AUTO_SLOT${n}_ITEMS`] = 'Y';
    }
    // An application can't be marked submitted before its online-application step
    for (const it of this.table(1050).values()) {
      if (it.categoryId === 27 && ['DT1050_27:NEW', 'DT1050_27:UC_LCDFHV'].includes(String(it.stageId))) it.UF_CRM_13_1791991270094 = '2331';
    }
    // "Contact later" students have a date (some already due) and a reason
    const REASONS = ['Дараагийн элсэлтэд бүртгүүлнэ', 'Хэлний шаардлага хангахгүй', 'Эцэг эхийн визний асуудалтай', 'Төлбөрөө бэлдэж байна'];
    for (const d of this.table(2).values()) {
      if (d.categoryId !== 9 || d.stageId !== 'C9:LOSE' || d.UF_CRM_RECONTACT_DATE) continue;
      d.UF_CRM_RECONTACT_DATE = new Date(Date.now() + ((d.id % 9) - 3) * DAY).toISOString().slice(0, 10);
      d.UF_CRM_RECONTACT_REASON = REASONS[d.id % REASONS.length];
    }
  }

  // ---------------------------------------------------------------------------------------------------------
  // More students, so there is something to look at everywhere: each team has at least DEMO_MIN_PER_VIEW students in
  // every ready-made view and hand-off list (PRESETS, LISTS) and DEMO_MIN_PER_STAGE in every stage, shared out over
  // its people. Students in a smart-process stage have a signed (won) deal behind them.
  // ---------------------------------------------------------------------------------------------------------
  private keepEmpty = new Map<number, string[]>();
  private made = 0;

  private seedTeams() {
    const people = (team: string) => DEMO_STAFF.filter((u) => u.team === team || (team === 'cc' && u.id === 33)).map((u) => u.id);
    const consultants = TEAMS.filter((t) => t.kind === 'consultant');
    // 1. The ready-made views and lists
    for (const team of consultants) {
      for (const p of [...(PRESETS[team.id] || []), ...(LISTS[team.id] || [])]) {
        const b = this.bucketOf(team, p.dataset, p.filters);
        if (b) this.ensure(team, people(team.id), b, DEMO_MIN_PER_VIEW);
      }
    }
    // 2. Every stage of the team's own pipelines
    for (const team of consultants) {
      for (const s of team.scopes) {
        for (const st of this.processStages(s.entityTypeId, s.categoryId)) {
          this.ensure(team, people(team.id), { et: s.entityTypeId, stages: [st], conds: [] }, DEMO_MIN_PER_STAGE);
        }
      }
    }
    // 3. Queue teams: every stage they work on, whoever the consultant is
    for (const q of TEAMS.filter((t) => t.kind === 'queue')) {
      for (const s of q.scopes) {
        const team = consultants.find((t) => t.scopes.some((x) => x.entityTypeId === s.entityTypeId && x.categoryId === s.categoryId));
        if (!team) continue;
        const owners = people(team.id);
        for (const st of s.stages || this.processStages(s.entityTypeId, s.categoryId)) {
          this.ensure(team, owners, { et: s.entityTypeId, stages: [st], conds: [] }, DEMO_MIN_PER_STAGE);
        }
      }
    }
  }

  /** Seoul students who need a decision: one every school turned down, one who turned down the offers. */
  private seedDecisions() {
    const kr = TEAMS.find((t) => t.id === 'd2kr')!;
    for (const owner of [31, 32, 33]) {
      const { deal } = this.student(kr, owner, 2, 'C9:WON', [], 0, { bare: true });
      Object.assign(deal, { UF_CRM_1785406192: '3701', UF_CRM_1785639619: '3903', UF_CRM_1785657202: '6101' });
      const name = String(deal.title).split(' — ')[0];
      const last = owner === 32 ? 'DT1050_27:UC_OW1CBD' : 'DT1050_27:FAIL';
      for (const [i, stageId] of ['DT1050_27:FAIL', last].entries()) {
        for (const cat of [33, 27]) {
          this.add(1050, { title: `${name} — ${cat === 27 ? '2. СОЛОНГОС' : '1. МОНГОЛ'}`, categoryId: cat, stageId: cat === 27 ? stageId : 'DT1050_33:SUCCESS',
            parentId2: deal.id, contactId: deal.contactId, assignedById: owner, UF_CRM_13_1786430297: ['3701', '3704'][i], UF_CRM_13_1788612651: '6101',
            ...(cat === 27 ? { UF_CRM_13_1791991270094: '2329', UF_CRM_13_MN_DOCS_SENT: at(50) } : {}),
            createdTime: deal.movedTime, updatedTime: deal.updatedTime, movedTime: deal.updatedTime });
        }
      }
    }
  }

  /** This week's wins on the home screen: in each consultant team, a few students who reached a big milestone
   *  (contract, admission, visa, departure, a finished level) in the last few days, spread over the team's people. */
  private seedWins() {
    let n = 0;
    for (const team of TEAMS.filter((t) => t.workspace === 'consultant')) {
      const owners = DEMO_STAFF.filter((u) => u.team === team.id).map((u) => u.id);
      const stages = Object.values(MILESTONES).flat().filter((id) => team.scopes.some((s) => this.pipe(s.entityTypeId, s.categoryId)?.stages.some((x) => x.id === id)));
      for (const stageId of stages) {
        const et = Number(stageId.match(/^DT(\d+)_/)?.[1] || 2);
        for (let j = 0; j < (et === 2 ? 1 : 2); j++, n++) {
          const ago = ((n * 5) % 6) * DAY + ((n * 7) % 10) * 3_600_000;
          this.student(team, owners[n % owners.length], et, stageId, [], j, { movedMs: ago });
        }
      }
    }
  }

  /** The rarer paths in the journey specs (kr-student-journey.md §4, mn-d2-journey.md, d4-journey.md), a few each. */
  private seedSpecialCases() {
    const team = (id: string) => TEAMS.find((t) => t.id === id)!;
    const kr = team('d2kr'), mn = team('d2mn'), d4 = team('d4mn');
    // Seoul: contract cancelled before anything was submitted (every application → Гэрээ цуцлалт, documents stopped)
    this.student(kr, 31, 1050, 'DT1050_27:UC_9RTVKX', [], 0);
    this.student(kr, 32, 1050, 'DT1050_27:UC_9RTVKX', [], 1);
    // Seoul: swapping a school right now — the dropped one is at Сургууль солих, the kept one carries on, the deal is
    // back at 3 (its slot and "item created" flag cleared) waiting for the new school's contract
    for (const owner of [31, 32, 33]) {
      const { deal } = this.student(kr, owner, 1050, 'DT1050_27:UC_OLUV5K', [], owner, { swapPending: true });
      deal.stageId = owner === 33 ? 'C9:EXECUTING' : 'C9:UC_2V8BP4';
      deal.movedTime = at(1 + (owner % 3));
    }
    // Seoul: students from our D4 language course (1.2). Their D4 record is done: in Korea, 2nd semester.
    for (const [owner, d4owner] of [[31, 11], [32, 12]] as const) {
      const { deal } = this.student(d4, d4owner, 1042, 'DT1042_43:UC_B2PLD6', [], 0);
      this.student(kr, owner, 2, 'C9:UC_GUHVWY', [], 0, { contactId: Number(deal.contactId) });
    }
    // D2 Mongolia → D4: "ХЭЛНИЙ БЭЛТГЭЛД ШИЛЖҮҮЛЭХ" copies the deal into D4 1.1
    for (const [owner, d4owner] of [[21, 11], [22, 12]] as const) {
      const { deal } = this.student(mn, owner, 2, 'C7:LOSE', [], 0);
      this.student(d4, d4owner, 2, 'C5:NEW', [], 0, { contactId: Number(deal.contactId) });
    }
    // D4 → D2 Mongolia: "ҮНДСЭН АНГИД ШИЛЖҮҮЛЭХ" copies the deal into D2 1.1
    for (const [owner, mnowner] of [[11, 21], [12, 22]] as const) {
      const { deal } = this.student(d4, owner, 2, 'C5:UC_EZBU1X', [], 0);
      this.student(mn, mnowner, 2, 'C7:NEW', [], 0, { contactId: Number(deal.contactId) });
    }
    // Endings: school said no, visa refused, gave up before flying, came back to Mongolia
    for (const [t, owner, et, stageId] of [
      [d4, 11, 1042, 'DT1042_19:UC_NNSZ2P'], [d4, 12, 1042, 'DT1042_21:FAIL'], [d4, 13, 1042, 'DT1042_41:FAIL'], [d4, 11, 1042, 'DT1042_43:FAIL'],
      [d4, 12, 2, 'C5:LOSE'], [d4, 11, 2, 'C5:UC_41CK1S'],
      [mn, 21, 1046, 'DT1046_25:FAIL'], [mn, 22, 1046, 'DT1046_25:UC_4RXEOX'], [mn, 23, 1046, 'DT1046_31:FAIL'], [mn, 21, 2, 'C7:UC_1AJE9D'], [mn, 22, 2, 'C7:UC_V03C74'],
      [kr, 31, 1050, 'DT1050_27:FAIL'], [kr, 32, 1050, 'DT1050_35:FAIL'], [kr, 33, 2, 'C9:UC_3PNRTD'],
    ] as const) this.student(t, owner, et, stageId, [], owner);
    // Back in Mongolia a while ago, collateral still held: reception's release queue (process map CP-014-02)
    for (const [i, owner] of [11, 12, 13, 11, 12].entries()) this.student(d4, owner, 1042, 'DT1042_43:FAIL', [], 10 + i, { movedMs: (4 + i * 3) * DAY });
  }

  private pipe(et: number, cat: number) { return SNAPSHOT.pipelines.find((p) => p.entityTypeId === et && p.categoryId === cat); }
  private processStages(et: number, cat: number) { return (this.pipe(et, cat)?.stages || []).filter((s) => s.semantics === 'process').map((s) => s.id); }
  private catOf(et: number, stageId: string) {
    return SNAPSHOT.pipelines.find((p) => p.entityTypeId === et && p.stages.some((s) => s.id === stageId))!.categoryId;
  }

  /** Which records a view shows, as stages of one record type plus the conditions on other fields. */
  private bucketOf(team: Team, dataset: string, filters: Cond[]): { et: number; stages: string[]; conds: Cond[] } | null {
    if (dataset.includes(':')) return null; // other teams' pipelines (read-only), not this team's students
    const et = Number(dataset);
    let cats = team.scopes.filter((s) => s.entityTypeId === et).map((s) => s.categoryId);
    const pipeCond = filters.find((f) => f.field === 'PIPELINE');
    if (pipeCond) cats = cats.filter((c) => (pipeCond.value as string[]).includes(`${et}:${c}`));
    const stageCond = filters.find((f) => f.field === 'STAGE' && f.op === 'is');
    const stages = stageCond ? (stageCond.value as string[]).filter((id) => cats.includes(this.catOf(et, id)))
      : cats.flatMap((c) => this.processStages(et, c));
    if (!stages.length) return null;
    return { et, stages, conds: filters.filter((f) => !['ASSIGNED', 'STAGE', 'PIPELINE'].includes(f.field)) };
  }

  /** Whether an existing record already counts for a view. Conditions on fields that are filled in later
   *  (fillListFields) don't count yet, so those views get their own students. */
  private fits(it: Item, conds: Cond[]) {
    return conds.every((c) => {
      if (c.field === 'DAYS_IN_STAGE' && c.op === 'gte') return Date.now() - Date.parse(String(it.movedTime)) >= Number(c.value) * DAY;
      if (c.field === 'CREATED' && c.op === 'withinDays') return Date.now() - Date.parse(String(it.createdTime)) <= Number(c.value) * DAY;
      if (c.op === 'notEmpty') return it[c.field] !== undefined && it[c.field] !== null && it[c.field] !== '';
      return false;
    });
  }

  private ensure(team: Team, owners: number[], b: { et: number; stages: string[]; conds: Cond[] }, min: number) {
    let have = [...this.table(b.et).values()].filter((it) => b.stages.includes(String(it.stageId)) && this.fits(it, b.conds)).length;
    for (let j = 0; have < min; have++, j++) this.student(team, owners[this.made % owners.length], b.et, b.stages[(this.made + j) % b.stages.length], b.conds, j);
  }

  /** One student: a contact and a deal, plus the smart-process items their journey has reached when the stage is a
   *  smart-process one (see journey()). Classes (СУРГАЛТЫН АНГИ) are not students: they get a class record only. */
  private student(team: Team, owner: number, et: number, stageId: string, conds: Cond[], j: number, opts: StudentOpts = {}): { deal: Item; item: Item } {
    const n = this.made++;
    const cat = this.catOf(et, stageId);
    let moved = (n * 3) % 7; // most move along within a week; the "stuck" views get their own
    let created = 3 + ((n * 7) % 75);
    const fields: Record<string, unknown> = {};
    const empty: string[] = [];
    for (const c of conds) {
      if (c.field === 'DAYS_IN_STAGE' && c.op === 'gte') moved = Number(c.value) + 1 + (j % 9);
      else if (c.field === 'CREATED' && c.op === 'withinDays') created = Math.min(created, Number(c.value) - 5);
      else if (c.op === 'empty') empty.push(c.field);
      else if (c.op === 'notEmpty') {
        const t = SNAPSHOT.fields[String(et)]?.[c.field]?.type;
        fields[c.field] = t === 'date' ? new Date(Date.now() - (1 + (n % 12)) * DAY).toISOString().slice(0, 10) : t === 'boolean' ? 'Y' : `demo ${n}`;
      }
      else if (c.op === 'next') fields[c.field] = new Date(Date.now() + (2 + ((n * 4) % (Number(c.value) - 3))) * DAY).toISOString().slice(0, 10);
    }
    // The 1.0 backlog: school items made in Sep–Oct that never moved on (mn-d2-journey S-1, d4-journey S-14)
    if (BACKLOG.includes(stageId) && !conds.some((c) => c.field === 'DAYS_IN_STAGE' || c.field === 'CREATED')) moved = 48 + (n % 20);
    created = Math.max(created, moved + 1);
    const movedAt = Date.now() - (opts.movedMs ?? moved * DAY);
    const times = {
      assignedById: owner,
      createdTime: new Date(Date.now() - created * DAY).toISOString(),
      movedTime: new Date(movedAt).toISOString(),
      updatedTime: new Date(opts.movedMs !== undefined ? movedAt : Date.now() - Math.min(moved, n % 4) * DAY).toISOString(),
    };
    if (et === SP.REFUND) {
      // A refund request hangs off a confirmed student's deal (CP-014-01): the student first, then the request.
      const dealCat = team.scopes.find((s) => s.entityTypeId === 2)!.categoryId;
      const { deal } = this.student(team, owner, 2, `C${dealCat}:WON`, [], j);
      const types = REFUND_TYPES[dealCat] || REFUND_TYPES[0];
      const item = this.add(et, {
        title: `${String(deal.title).split(' — ')[0]} — Буцаалт`, categoryId: cat, stageId, parentId2: deal.id, contactId: deal.contactId,
        UF_CRM_23_REFUND_TYPE: types[n % types.length], UF_CRM_23_PAID_AMOUNT: [330000, 770000, 100000][n % 3], UF_CRM_23_REASON: 'Явахаа больсон',
        ...times, ...fields,
      });
      return { deal, item };
    }
    if (et === 1062) {
      const level = 1 + (n % 6);
      const cls = this.add(et, { title: `Солонгос хэл ${level}-р түвшин — ${10 + n % 30}-р анги`, categoryId: cat, stageId, ...times, ...fields });
      return { deal: cls, item: cls };
    }
    const k = n + 200; // after the first students
    let contactId = opts.contactId;
    let first = FIRST[k % FIRST.length], last = LAST[(k * 7) % LAST.length];
    if (contactId) { const c = this.contacts.get(contactId)!; first = String(c.NAME); last = String(c.LAST_NAME); }
    else contactId = this.addContact({ NAME: first, LAST_NAME: last,
      BIRTHDATE: `${1998 + (k % 10)}-${String(1 + (k % 12)).padStart(2, '0')}-${String(1 + (k % 28)).padStart(2, '0')}T00:00:00+09:00`,
      UF_CRM_1788404690: SEX[k % 2], UF_CRM_1779882735: `E${3100000 + k * 7717}`, UF_CRM_1788076480: last, UF_CRM_1788076462: first,
      PHONE: [{ VALUE: `+976 ${[88, 89, 95, 99][k % 4]}${String(100000 + k * 7919).slice(-6)}`, VALUE_TYPE: 'MOBILE' }],
      EMAIL: [{ VALUE: `student${k}@example.com`, VALUE_TYPE: 'HOME' }] });
    const dealCat = team.scopes.find((s) => s.entityTypeId === 2)!.categoryId;
    const dealPipe = this.pipe(2, dealCat)!;
    const name = `${last} ${first}`;
    const dealStage = et === 2 ? stageId : `C${dealCat}:WON`;
    const deal = this.add(2, {
      title: `${name} — ${dealPipe.name}`, categoryId: dealCat, stageId: dealStage,
      contactId, contactIds: [contactId], ...times, opportunity: this.fee(dealStage, k),
      ...(dealCat === 9 ? { UF_CRM_1795152770637: [0, 50, 100][k % 3] } : {}),
      ...(et === 2 ? fields : {}),
    });
    if (et === 2) {
      if (empty.length) this.keepEmpty.set(deal.id, empty);
      // A confirmed contract has its school items straight away (the БАТАЛГААЖСАН robots), still at the start
      const start = FIRST_STEP[dealStage];
      if (start && !opts.bare) {
        const keep = { createdTime: deal.createdTime, movedTime: deal.movedTime, updatedTime: deal.updatedTime };
        this.journey(deal, start[n % start.length], n, times, {}, opts);
        Object.assign(deal, keep);
      }
      return { deal, item: deal };
    }
    const item = this.journey(deal, stageId, n, times, fields, opts);
    if (empty.length) this.keepEmpty.set(item.id, empty);
    return { deal, item };
  }

  /** The fee on a deal. D2's 4.2 moves a 0 ₮ fee on to БАТАЛГААЖСАН by itself, so nobody waits there with 0 ₮;
   *  D4 has no such robot yet, so a few free deals still wait at its 4.2. */
  private fee(stageId: string, k: number) {
    const amounts = [0, 330000, 385000, 770000];
    return ['C7:EXECUTING', 'C9:PREPAYMENT_INVOICE'].includes(stageId) ? amounts[1 + (k % 3)] : amounts[k % 4];
  }

  /** The smart-process items a confirmed student has, following the journey specs, so that the item in `stageId`
   *  is where they are now. Returns that item. Earlier steps sit at their done stage and the deal stays at
   *  БАТАЛГААЖСАН; nothing runs in two places at once except where the spec says so:
   *  - D4 (C5 → 1042): one school item (19) → visa (21) → going to Korea (41) → in Korea (43), each made when the
   *    previous one succeeds. The Korean number (47) runs beside 41/43 once the SIM is asked for at 3.2.2.
   *  - D2 Mongolia (C7 → 1046): one school item (25) per chosen school, side by side. When one school is chosen
   *    (1.6 on) the others are Сонгоогүй or Амжилтгүй. Chosen → visa (31); the Korean number (37) runs beside the visa.
   *  - D2 Korea (C9 → 1050): two items per school, the documents from Mongolia (33) and the application (27), side
   *    by side. Chosen (27 СОНГОСОН) → 35; the other schools are Сонгоогүй or Тэнцээгүй. Cancel closes everything and
   *    the deal; a swap drops one school (Сургууль солих) and keeps the rest. */
  private journey(deal: Item, stageId: string, n: number, times: { createdTime: string; movedTime: string }, fields: Record<string, unknown>, opts: StudentOpts): Item {
    const et = Number(stageId.match(/^DT(\d+)_/)![1]);
    const cat = this.catOf(et, stageId);
    const name = String(deal.title).split(' — ')[0];
    const tC = Date.parse(times.createdTime), tM = Date.parse(times.movedTime);
    const STEP = 14 * DAY;
    const label = (c: number) => this.pipe(et, c)!.name.replace(/^.*\((.*)\)$/, '$1');
    const mk = (c: number, st: string, created: number, moved: number, extra: Record<string, unknown> = {}) => {
      // An item still in its pipeline's first stage hasn't moved since it was made
      const t = iso(Math.min(this.processStages(et, c)[0] === st ? created : moved, Date.now()));
      return this.add(et, {
        title: `${name} — ${label(c)}`, categoryId: c, stageId: st, parentId2: deal.id, contactId: deal.contactId, assignedById: deal.assignedById,
        createdTime: iso(created), movedTime: t, updatedTime: t, ...extra,
      });
    };
    const between = (from: number, frac: number) => from + Math.max(0, tM - from) * frac;
    /** The deal was confirmed when the first item was made. */
    const confirmed = (first: number) => {
      deal.movedTime = iso(first);
      deal.createdTime = iso(Math.min(Date.parse(String(deal.createdTime)), first - (10 + (n % 20)) * DAY));
      deal.updatedTime = iso(tM);
    };
    // Сургалт (1038) has no journey spec yet: just the one item
    if (![1042, 1046, 1050].includes(et)) return mk(cat, stageId, tC, tM, fields);
    let target: Item | null = null;
    const pick =(c: number, st: string, created: number, extra: Record<string, unknown> = {}) => (target = mk(c, st, created, tM, { ...extra, ...fields }));

    if (et === 1042) {
      // ---- D4: one pipeline at a time; 47 beside 41/43
      const school = String(5501 + (n % 2));
      deal.UF_CRM_1787655271 = school;
      const steps: [number, string][] = [];
      let after: [number, string] | null = null;
      if (cat === 47) {
        steps.push([19, 'DT1042_19:SUCCESS'], [21, 'DT1042_21:SUCCESS']);
        if (stageId === 'DT1042_47:NEW') steps.push([41, n % 2 ? 'DT1042_41:CLIENT' : 'DT1042_41:NEW']);
        else steps.push([41, 'DT1042_41:SUCCESS'], [43, n % 2 ? 'DT1042_43:NEW' : 'DT1042_43:UC_B2PLD6']);
      } else {
        for (const c of D4_CHAIN.slice(0, D4_CHAIN.indexOf(cat))) steps.push([c, `DT1042_${c}:SUCCESS`]);
        if (['DT1042_41:CLIENT', 'DT1042_41:NEW'].includes(stageId) && n % 2 === 0) after = [47, 'DT1042_47:NEW'];
        if (cat === 43 && n % 3 === 0) after = [47, 'DT1042_47:SUCCESS'];
      }
      const start = tC - steps.length * STEP;
      confirmed(start);
      steps.forEach(([c, st], i) => mk(c, st, start + i * STEP, start + (i + 1) * STEP, c === 19 ? { UF_CRM_9_1787655637: school } : {}));
      if (cat === 47) pick(47, stageId, tC);
      else pick(cat, stageId, tC, cat === 19 ? { UF_CRM_9_1787655637: school } : {});
      if (after) mk(after[0], after[1], tM, tM);
      return target!;
    }

    // ---- D2: one item (Mongolia) or two (Korea) per chosen school
    const kr = et === 1050;
    const P = kr ? P27 : P25;
    const S = kr ? 'DT1050_27:' : 'DT1046_25:';
    // Where the first school's application is, and what comes after the school step
    let s0 = stageId;
    let next: [number, string] | null = null;   // visa (31) / chosen school (35)
    let phone: string | null = null;              // Korean number (37), beside the visa
    let mn33: string | null = null;               // the first school's documents item, when that is the target
    if (cat === 31) { s0 = `${S}SUCCESS`; next = [31, stageId]; if (n % 2 && ['DT1046_31:UC_N7DNTQ', 'DT1046_31:UC_1U747V', 'DT1046_31:SUCCESS'].includes(stageId)) phone = stageId === 'DT1046_31:SUCCESS' ? 'DT1046_37:SUCCESS' : 'DT1046_37:NEW'; }
    if (cat === 37) { s0 = `${S}SUCCESS`; next = [31, stageId === 'DT1046_37:NEW' ? (n % 2 ? 'DT1046_31:UC_N7DNTQ' : 'DT1046_31:UC_1U747V') : 'DT1046_31:SUCCESS']; phone = stageId; }
    if (cat === 35) { s0 = `${S}SUCCESS`; next = [35, stageId]; }
    if (cat === 33) {
      mn33 = stageId;
      s0 = { 'DT1050_33:NEW': P27[0], 'DT1050_33:UC_0E6F5U': P27[0], 'DT1050_33:UC_T0Q802': P27[0], 'DT1050_33:UC_XU3GY2': P27[n % 2], 'DT1050_33:SUCCESS': P27[1 + (n % 5)], 'DT1050_33:FAIL': 'DT1050_27:UC_OLUV5K' }[stageId]!;
    }
    const swap = s0 === 'DT1050_27:UC_OLUV5K';
    const declined = s0 === 'DT1046_25:UC_4RXEOX' || s0 === 'DT1050_27:UC_OW1CBD';
    const count = swap ? (opts.swapPending ? 2 : 3) : Math.max([2, 3, 1, 2][n % 4], declined || s0.endsWith(':FAIL') ? 2 : 1);
    const slot0 = ['3703', '3705', '3706', '3702'][n % 4], slot1 = ['3901', '3903'][n % 2];
    const schools = [slot0, slot1, slot1 === '3901' ? '4102' : '4101'].slice(0, count);
    if (s0 === `${S}SUCCESS` && !next) next = kr ? [35, 'DT1050_35:NEW'] : [31, 'DT1046_31:NEW'];
    const idx = P.indexOf(s0);
    const chosenPhase = s0 === `${S}SUCCESS` || (!kr && idx >= P25.indexOf('DT1046_25:UC_N5RWDO'));
    const open = (i: number) => P[Math.min(Math.max(i, kr ? 0 : 1), kr ? 6 : 7)];
    const stages = schools.map((_, j) => {
      if (j === 0) return s0;
      if (s0 === 'DT1050_27:UC_9RTVKX') return s0;
      if (swap) return j === 1 ? P27[3 + (n % 3)] : P27[0];             // kept school carries on; the new one starts
      if (chosenPhase) return (n + j) % 2 ? `${S}${kr ? 'UC_OW1CBD' : 'UC_4RXEOX'}` : `${S}FAIL`;
      if (declined) return j === 1 ? (kr ? 'DT1050_27:SUCCESS' : P25[8 + (n % 4)]) : `${S}FAIL`;
      if (s0.endsWith(':FAIL')) return open((kr ? 5 : 6) + (j % 2));       // turned down here, still waiting elsewhere
      if (BACKLOG.includes(s0)) return s0;
      if (idx >= (kr ? 5 : 6) && (n + j) % 3 === 0) return `${S}FAIL`;
      return open(idx + ((n + j) % 3) - 1);
    });
    if (!next && stages.includes(`${S}SUCCESS`)) next = kr ? [35, n % 2 ? 'DT1050_35:CLIENT' : 'DT1050_35:NEW'] : [31, 'DT1046_31:NEW'];
    const schoolStep = cat === 25 || cat === 27 || cat === 33;
    const W = next && !schoolStep ? tC - STEP : tC;   // when the school items were made (the deal was confirmed)
    const nextAt = schoolStep ? tM : tC;              // when the chosen school was copied on
    confirmed(W);
    // The deal's school slots: a swap in progress has cleared the dropped school's slot; a finished swap reused it
    const slots = swap ? (opts.swapPending ? [null, schools[1]] : [sameSchool(schools[2], 37), schools[1]]) : schools;
    slots.forEach((v, i) => { deal[SLOT_SCHOOLS[i]] = v; });
    deal.UF_CRM_1785657202 = '6101';
    if (swap && opts.swapPending) deal.UF_CRM_AUTO_SLOT2_ITEMS = 'Y';
    if (s0 === 'DT1050_27:UC_9RTVKX') { deal.stageId = n % 2 ? 'C9:LOSE' : 'C9:UC_3PNRTD'; deal.movedTime = iso(tM); }
    schools.forEach((school, j) => {
      const st = stages[j];
      const isTarget = j === 0 && (cat === 25 || cat === 27);
      const created = swap && j === 2 ? between(W, 0.8) : W;
      const moved = isTarget ? tM : st === `${S}SUCCESS` ? nextAt : between(created, ((n + j) % 5 + 1) / 6);
      if (!kr) {
        // Each Mongolia school item carries only its own slot's school
        const extra = { [ITEM_SLOTS_1046[j]]: school, UF_CRM_11_1788612375: '6101' };
        if (isTarget) pick(25, st, created, extra); else mk(25, st, created, moved, extra);
        return;
      }
      const school37 = sameSchool(school, 37) || school;
      const twin = j === 0 && mn33 ? mn33
        : ['DT1050_27:UC_OLUV5K', 'DT1050_27:UC_9RTVKX'].includes(st) ? 'DT1050_33:FAIL'   // dropped: documents stop
        : j === 0 && fields[MN_DOCS] !== undefined ? 'DT1050_33:SUCCESS'                  // the date comes from 33's "sent"
        : twin33(st, n + j);
      const docsAt = between(created, 0.4);
      const sent = twin === 'DT1050_33:SUCCESS';
      const checklist = Object.fromEntries(MN_CHECKLIST.map((code, m) => [code, sent || twin === 'DT1050_33:UC_XU3GY2' || twin === 'DT1050_33:UC_T0Q802' || m <= (n + j) % 4 ? 'Y' : 'N']));
      const mnItem = { UF_CRM_13_1786430297: school37, UF_CRM_13_1788612651: '6101', ...checklist };
      if (j === 0 && mn33) target = mk(33, twin, created, tM, { ...mnItem, ...fields }); else mk(33, twin, created, sent ? docsAt : between(created, 0.5), mnItem);
      const submitted = P27.indexOf(st) >= 3 || ['DT1050_27:SUCCESS', 'DT1050_27:FAIL', 'DT1050_27:UC_OW1CBD'].includes(st);
      const extra = { UF_CRM_13_1786430297: school37, UF_CRM_13_1788612651: '6101', [ONLINE]: submitted ? '2329' : '2331', ...(sent ? { [MN_DOCS]: iso(docsAt).slice(0, 10) } : {}) };
      if (isTarget) pick(27, st, created, extra); else mk(27, st, created, moved, extra);
    });
    if (next) {
      const [c, st] = next;
      const it = mk(c, st, nextAt, tM);
      if (next[1] === stageId) target = Object.assign(it, fields);
    }
    if (phone) {
      const it = mk(37, phone, between(nextAt, 0.5), tM);
      if (phone === stageId) target = Object.assign(it, fields);
    }
    return target!;
  }

  /** Customer Center calls: what each caller asked about (inquiry type, its topic, a note), so the reception
   *  queue shows the question rather than the pipeline name. */
  private fillInquiries() {
    const defs = SNAPSHOT.fields['2'] || {};
    const TYPE = 'UF_CRM_1779951654';
    const TOPIC: Record<string, string> = { 'Хэлний бэлтгэл': 'UF_CRM_1779951697', 'Үндсэн анги': 'UF_CRM_1779951728', 'Сургалтын төв': 'UF_CRM_1779951784', 'Сөүл салбар': 'UF_CRM_1779951760' };
    const NOTES = ['2027 оны хаврын элсэлтийн талаар асуусан', 'ТОПИК оноо 3, ямар сургууль боломжтой вэ гэсэн', 'Эцэг эх нь залгасан, төлбөрийн талаар', 'Чатаар бичсэн, дахин залгахыг хүссэн', ''];
    const types = defs[TYPE]?.items || [];
    if (!types.length) return;
    // Which inbox each came from (customers.sources), and when: most are fresh, a few have been quiet for weeks.
    const SOURCES = ['REPEAT_SALE', '1|FACEBOOKCOMMENTS', '1|FACEBOOK', 'REPEAT_SALE', '1|FACEBOOK', 'WEB'];
    const HOUR = 3600_000;
    const AGO = [0.4, 1.2, 3, 20, 28, 50, 20 * 24, 33 * 24];
    let n = 0;
    for (const it of this.table(2).values()) {
      if (it.categoryId !== 1) continue;
      it.sourceId = it.stageId === 'C1:NEW' ? 'CALL' : SOURCES[n % SOURCES.length];
      it.createdTime = it.movedTime = it.updatedTime = new Date(Date.now() - AGO[n % AGO.length] * HOUR).toISOString();
      n++;
    }
    for (const it of this.table(2).values()) {
      if (it.categoryId !== 1 || it[TYPE]) continue;
      const type = types[it.id % types.length];
      it[TYPE] = type.id;
      const topic = TOPIC[type.value];
      const items = topic ? defs[topic]?.items || [] : [];
      if (topic && items.length) it[topic] = items[(it.id * 5) % items.length].id;
      if (!it.comments) it.comments = NOTES[it.id % NOTES.length];
    }
  }

  /** Demo values for every field the hand-off lists show (shared/presets.ts LISTS), so they look like the teams' sheets:
   *  list entries from the real export, yes/no, dates in the coming weeks (flights), a few left blank. */
  /** The Хуваарь page and the director's views: dates around today (a few already late, some today), language scores
   *  on D2 deals, the intake term on school items, and a level-test score for Сургалт learners. Only empty fields. */
  private fillDates() {
    const empty = (v: unknown) => v === undefined || v === null || v === '';
    const set = (it: Item, code: string, v: unknown) => { if (empty(it[code])) it[code] = v; };
    const day = (offset: number) => new Date(Date.now() + offset * DAY).toISOString().slice(0, 10);
    for (const f of DATE_FIELDS) {
      const def = SNAPSHOT.fields[String(f.et)]?.[f.code];
      if (!def) continue;
      let n = 0;
      for (const it of this.table(f.et).values()) {
        n++;
        if ((it.id + n + f.code.length) % 3 === 0) continue; // not every record has every date
        // Deadlines: some a few days late, most in the next three weeks; events from today on
        const offset = f.deadline ? ((it.id * 7 + n) % 24) - 3 : (it.id * 5 + n) % 21;
        const d = day(offset);
        set(it, f.code, def.type === 'datetime' ? `${d}T${String(9 + ((it.id + n) % 8)).padStart(2, '0')}:${n % 2 ? '30' : '00'}:00+08:00` : d);
      }
    }
    const opt = (et: number, code: string, k: number) => { const items = SNAPSHOT.fields[String(et)]?.[code]?.items || []; return items.length ? items[k % items.length].id : undefined; };
    for (const d of this.table(2).values()) {
      if (d.categoryId !== 7 && d.categoryId !== 9) continue;
      if (d.id % 4 === 0) continue;
      set(d, 'UF_CRM_1795355454', opt(2, 'UF_CRM_1795355454', d.id * 3));      // TOPIK түвшин
      if (d.id % 3 === 0) set(d, 'UF_CRM_1795355675', opt(2, 'UF_CRM_1795355675', d.id)); // IELTS
      set(d, 'UF_CRM_1785636985', (2.6 + ((d.id * 7) % 14) / 10).toFixed(1));        // GPA
    }
    // What the "contract confirmed" robots make the next step from, so a demo deal confirmed from the dashboard goes on
    // into its smart process: D2 Mongolia's first school (asked for from 4.1 on) and Сургалт's level.
    for (const d of this.table(2).values()) {
      if (d.categoryId === 7 && ['C7:PREPAYMENT_INVOICE', 'C7:EXECUTING'].includes(String(d.stageId))) set(d, 'UF_CRM_1785406192', String(3701 + (d.id % 6)));
      if (d.categoryId === 3 && d.id % 5) set(d, 'UF_CRM_1781515601', opt(2, 'UF_CRM_1781515601', d.id));
    }
    for (const it of this.table(1042).values()) {
      if (![19, 21, 41].includes(Number(it.categoryId))) continue;
      set(it, 'UF_CRM_9_1787546688', String(49 * 100 + 1 + (it.id % 2)));           // Элсэлтийн улирал (list 49)
      set(it, 'UF_CRM_9_1787655637', String(55 * 100 + 1 + (it.id % 2)));           // Сонгосон сургууль (list 55)
    }
    for (const it of this.table(1038).values()) {
      if (String(it.UF_CRM_7_1788427438024 || '').startsWith('demo')) it.UF_CRM_7_1788427438024 = String(110 + ((it.id * 13) % 90));
      else if (it.id % 3 === 0) set(it, 'UF_CRM_7_1788427438024', String(110 + ((it.id * 13) % 90)));
    }
  }

  /** The sheet's contract tabs: when each Seoul contract was confirmed and paid (one in five confirmed students still
   *  owes the fee), and which of the failed ones had a contract. */
  private fillContracts() {
    for (const d of this.table(2).values()) {
      if (d.categoryId !== 9) continue;
      const stage = String(d.stageId);
      const cancelled = ['C9:UC_3PNRTD', 'C9:LOSE'].includes(stage) && d.id % 3 !== 0;
      if (!cancelled && !['C9:PREPAYMENT_INVOICE', 'C9:WON'].includes(stage)) continue;
      const made = Date.parse(String(d.createdTime)), moved = Date.parse(String(d.movedTime));
      const day = (part: number) => new Date(made + (moved - made) * part).toISOString().slice(0, 10);
      if (!d.UF_CRM_1795160668496) d.UF_CRM_1795160668496 = day(0.5);
      if (stage !== 'C9:PREPAYMENT_INVOICE' && d.id % 5 && !d.UF_CRM_1789181770267) d.UF_CRM_1789181770267 = day(0.8);
    }
  }

  private fillListFields() {
    const codes = new Map<number, Set<string>>();
    for (const list of [...Object.values(LISTS).flat(), ...Object.values(SHEET_TABS).flat()]) {
      const et = Number(list.dataset.split(':')[0]);
      for (const c of [...(list.wide || []), ...list.columns, ...(list.groupBy ? [list.groupBy] : [])]) {
        if (c.startsWith('UF_')) { if (!codes.has(et)) codes.set(et, new Set()); codes.get(et)!.add(c); }
      }
    }
    // Set by fillContracts, only where there is a contract; the contact-again date by the seeds above
    for (const c of ['UF_CRM_1795160668496', 'UF_CRM_1789181770267', 'UF_CRM_RECONTACT_DATE', 'UF_CRM_RECONTACT_REASON']) codes.get(2)?.delete(c);
    // Each team's deals get the fields its own tabs show
    const dealCodes = new Map<number, Set<string>>([[9, codes.get(2) || new Set()]]);
    for (const [team, cat] of [['d2mn', 7], ['d4mn', 5]] as const) {
      dealCodes.set(cat, new Set(SHEET_TABS[team].filter((x) => x.dataset === '2').flatMap((x) => x.wide).filter((c) => c.startsWith('UF_') && codes.get(2)?.has(c))));
    }
    // Fields a stage asks for stay empty, so the demo still shows "fill in to move on"
    const required = new Set<string>();
    for (const pipe of SNAPSHOT.pipelines) for (const st of pipe.stages) for (const c of requiredAt(SNAPSHOT, pipe.entityTypeId, pipe.categoryId, st.id)) required.add(`${pipe.entityTypeId}:${c}`);
    const day = 86_400_000;
    let n = 0;
    for (const [et, set] of codes) {
      for (const it of this.table(et).values()) {
        const fill = et === 2 ? dealCodes.get(Number(it.categoryId)) : set;
        if (!fill) continue;
        for (const code of fill) {
          // A 4th or 5th school is rare; D2 Mongolia's open deals keep the one the "contract confirmed" robot starts from
          if (et === 2 && (['UF_CRM_1785639689', 'UF_CRM_1785639714'].includes(code) || (it.stageId !== 'C7:WON' && it.categoryId === 7 && ['UF_CRM_1785639619', 'UF_CRM_1785639651'].includes(code)))) continue;
          if ((it[code] !== undefined && it[code] !== null && it[code] !== '') || (et === 2 && required.has(`${et}:${code}`))) continue;
          const def = SNAPSHOT.fields[String(et)]?.[code];
          if (!def) continue;
          n++;
          if ((n + it.id) % 6 === 0) continue; // some cells stay empty, as in real life
          const pick = (k: number) => k % 7;
          let v: unknown;
          if (def.type === 'boolean') v = (it.id + n) % 3 ? 'Y' : 'N';
          else if (def.type === 'enumeration' && def.items?.length) v = def.items[pick(it.id * 3 + n) % def.items.length].id;
          else if (def.type === 'iblock_element' && def.iblockId) v = String(def.iblockId * 100 + 1 + (it.id % (def.iblockId === 37 ? 6 : 2)));
          else if (def.type === 'date' || def.type === 'datetime') {
            const d = new Date(Date.now() + (((it.id * 5 + n) % 24) + 2) * day);
            v = def.type === 'date' ? d.toISOString().slice(0, 10) : `${d.toISOString().slice(0, 10)}T${10 + (it.id % 8)}:30:00+09:00`;
          } else if (def.type === 'double' || def.type === 'integer') v = /%/.test(def.label) ? [0, 30, 50][it.id % 3] : 1 + (it.id % 5);
          else if (def.type === 'string') v = /нислэгийн дугаар|рейс|flight/i.test(def.label) ? `OZ${310 + (it.id % 9)}` : /хаяг|байршил/i.test(def.label) ? 'Seoul' : `${def.label.slice(0, 12)} ${it.id}`;
          if (v !== undefined) it[code] = def.multiple && !Array.isArray(v) ? [v] : v;
        }
      }
    }
  }

  addContact(fields: Record<string, unknown>) {
    const id = ++this.seq;
    this.contacts.set(id, { ID: String(id), ...fields });
    return id;
  }

  /** Business processes started by the dashboard: [template id, deal id]. */
  workflows: [number, number][] = [];

  /** The few Bitrix24 robots the D2 Korea card depends on, so the demo behaves like the portal:
   *  4.1 makes a confirmation link, 4.2 with a 0 fee confirms itself, and БАТАЛГААЖСАН creates one item per chosen
   *  university in "1. МОНГОЛ" and "2. СОЛОНГОС", only for slots whose "item created" flag is empty, then sets it. */
  private robots(et: number, it: Item) {
    if (et === 2 && ['C3:WON', 'C5:WON', 'C7:WON'].includes(String(it.stageId))) this.wonRobots(it);
    if (et !== 2 || Number(it.categoryId) !== 9) return;
    if (it.stageId === 'C9:EXECUTING') {
      it.UF_CRM_1795160647816 = `https://eduline-forms.example/contract/${it.id}`;
      it.UF_CRM_1795160621745 = null;
    }
    if (it.stageId === 'C9:PREPAYMENT_INVOICE' && !Number(it.opportunity)) { it.stageId = 'C9:WON'; it.movedTime = new Date().toISOString(); }
    if (it.stageId === 'C9:WON') {
      const slots: [string, string, string][] = [
        ['UF_CRM_1785406192', 'UF_CRM_1789722943', 'UF_CRM_1795444427'], ['UF_CRM_1785639619', 'UF_CRM_1789722957', 'UF_CRM_1795444442'],
        ['UF_CRM_1785639651', 'UF_CRM_1789722976', 'UF_CRM_1795444453'], ['UF_CRM_1785639689', '', 'UF_CRM_1795444464'], ['UF_CRM_1785639714', '', 'UF_CRM_1795444477'],
      ];
      const name = String(it.title).split(' — ')[0];
      for (const [n, [school, major, other]] of slots.entries()) {
        const flag = `UF_CRM_AUTO_SLOT${n + 1}_ITEMS`;
        if (!it[school] || it[flag]) continue;
        it[flag] = 'Y';
        for (const cat of [33, 27]) {
          this.add(1050, {
            title: `${name} — ${cat === 27 ? '2. СОЛОНГОС' : '1. МОНГОЛ'}`, categoryId: cat, stageId: `DT1050_${cat}:NEW`, parentId2: it.id,
            contactId: it.contactId, assignedById: it.assignedById, UF_CRM_13_1786430297: sameSchool(it[school], 37), UF_CRM_13_1788612651: it.UF_CRM_1785657202,
            UF_CRM_13_1789723148: major ? it[major] : null, UF_CRM_13_1795444548: it[other] || null,
            createdTime: new Date().toISOString(), updatedTime: new Date().toISOString(), movedTime: new Date().toISOString(),
          });
        }
      }
    }
  }

  /** The other teams' "contract confirmed" robots (automation-robots.csv, deal stage WON), so a deal confirmed in the
   *  demo goes on into its smart process as it does on the portal:
   *  - D2 Mongolia (C7): one 1046 "1. Сургууль" item per chosen school slot whose "item created" flag is empty.
   *  - D4 (C5): one 1042 "1. Сургууль" item when a school is chosen, once (UF_CRM_AUTO_WON_RAN).
   *  - Сургалт (C3): one 1038 item in the class of the student's level (1-A → 15 NEW, 1-B → 15 CLIENT, …), once. */
  private wonRobots(it: Item) {
    const now = new Date().toISOString();
    const name = String(it.title).split(' — ')[0];
    const make = (et: number, categoryId: number, stageId: string, extra: Record<string, unknown> = {}) => this.add(et, {
      title: `${name} — ${this.pipe(et, categoryId)?.name.replace(/^.*\((.*)\)$/, '$1') ?? ''}`, categoryId, stageId, parentId2: it.id,
      contactId: it.contactId, assignedById: it.assignedById, createdTime: now, updatedTime: now, movedTime: now, ...extra,
    });
    const cat = Number(it.categoryId);
    if (cat === 7) {
      const slots = ['UF_CRM_1785406192', 'UF_CRM_1785639619', 'UF_CRM_1785639651', 'UF_CRM_1785639689', 'UF_CRM_1785639714'];
      slots.forEach((school, n) => {
        const flag = `UF_CRM_AUTO_SLOT${n + 1}_ITEMS`;
        if (!it[school] || it[flag] || (n === 1 && String(it[school]) === '987')) return;
        it[flag] = 'Y';
        make(1046, 25, 'DT1046_25:NEW', { [ITEM_SLOTS_1046[n]]: it[school] });
      });
      return;
    }
    if (it.UF_CRM_AUTO_WON_RAN === it.stageId) return;
    if (cat === 5 && it.UF_CRM_1787655271) {
      make(1042, 19, 'DT1042_19:NEW');
      it.UF_CRM_AUTO_WON_RAN = it.stageId;
    }
    if (cat === 3) {
      const items = (SNAPSHOT.fields['2']?.UF_CRM_1781515601 as { items?: { id: string; value: string }[] } | undefined)?.items || [];
      const level = items.find((x) => x.id === String(it.UF_CRM_1781515601))?.value || '';
      const c = ({ 1: 15, 2: 29, 3: 49, 4: 51, 5: 53 } as Record<string, number>)[level[0]];
      if (!c) return;
      make(1038, c, `DT1038_${c}:${level[2] === 'B' ? 'CLIENT' : 'NEW'}`);
      it.UF_CRM_AUTO_WON_RAN = it.stageId;
    }
  }

  add(et: number, fields: Record<string, unknown>): Item {
    const id = ++this.seq;
    const now = new Date().toISOString();
    const item: Item = { id, entityTypeId: et, createdTime: now, updatedTime: now, assignedById: 1, ...fields };
    this.table(et).set(id, item);
    return item;
  }

  async call(req: BxRequest): Promise<BxResponse> {
    this.calls.push(req.method);
    try {
      return { status: 200, ...this.dispatch(req.method, (req.params || {}) as Record<string, any>) };
    } catch (e) {
      return { status: 400, error: 'FAKE_ERROR', error_description: String((e as Error).message) };
    }
  }

  private match(item: Record<string, unknown>, filter: Record<string, unknown> = {}) {
    for (const [rawKey, want] of Object.entries(filter)) {
      const m = rawKey.match(/^(!@|[@%!>]=?|<=?)?(.+)$/)!;
      const op = m[1] || '';
      const key = m[2];
      const v = item[key];
      if (op === '@') { if (!(want as unknown[]).map(String).includes(String(v))) return false; }
      else if (op === '!@') { if ((want as unknown[]).map(String).includes(String(v))) return false; }
      else if (op === '%') { if (!String(v ?? '').toLowerCase().includes(String(want).toLowerCase())) return false; }
      else if (op === '!') { if (String(v) === String(want)) return false; }
      else if (op === '>=') { if (!(String(v) >= String(want))) return false; }
      else if (op === '<=') { if (!(String(v) <= String(want))) return false; }
      else if (Array.isArray(v)) { if (!v.map(String).includes(String(want))) return false; }
      else if (String(v ?? '') !== String(want)) return false;
    }
    return true;
  }

  private dispatch(method: string, p: Record<string, any>): Omit<BxResponse, 'status'> {
    switch (method) {
      case 'server.time': return { result: new Date().toISOString() };
      case 'profile':
      case 'user.current': return { result: this.users[0] };
      case 'user.get': {
        const ids = p.filter?.ID ?? p.ID;
        const list = ids ? this.users.filter((u) => [ids].flat().map(String).includes(u.ID)) : this.users;
        return { result: list, total: list.length };
      }
      case 'crm.item.fields': {
        const defs = SNAPSHOT.fields[String(p.entityTypeId)] || {};
        const fields: Record<string, unknown> = {};
        for (const [code, f] of Object.entries(defs)) {
          fields[code] = { title: code, formLabel: f.label, type: f.type, isMultiple: f.multiple, isRequired: f.mandatory, upperName: code, items: f.items?.map((x) => ({ ID: x.id, VALUE: x.value })), settings: f.iblockId ? { IBLOCK_ID: f.iblockId } : {} };
        }
        return { result: { fields } };
      }
      case 'crm.status.list': {
        const id = String(p.filter?.ENTITY_ID || '');
        const m = id.match(/^DEAL_STAGE(?:_(\d+))?$/) || id.match(/^DYNAMIC_(\d+)_STAGE_(\d+)$/);
        if (!m) return { result: [] };
        const [et, cat] = id.startsWith('DEAL') ? [2, Number(m[1] || 0)] : [Number(m[1]), Number(m[2])];
        const pipe = SNAPSHOT.pipelines.find((x) => x.entityTypeId === et && x.categoryId === cat);
        return { result: (pipe?.stages || []).map((s) => ({ STATUS_ID: s.id, NAME: s.name, SORT: String(s.sort), COLOR: s.color, SEMANTICS: s.semantics === 'success' ? 'S' : s.semantics === 'failure' ? 'F' : null })) };
      }
      case 'crm.item.list': {
        const all = [...this.table(Number(p.entityTypeId)).values()].filter((it) => this.match(it, p.filter));
        const order = Object.entries(p.order || { id: 'ASC' })[0] as [string, string];
        all.sort((a, b) => (String(a[order[0]]) < String(b[order[0]]) ? -1 : 1) * (String(order[1]).toUpperCase() === 'DESC' ? -1 : 1));
        const start = Number(p.start || 0);
        const page = all.slice(start, start + 50);
        return { result: { items: page }, total: all.length, ...(start + 50 < all.length ? { next: start + 50 } : {}) };
      }
      case 'crm.item.get': {
        const it = this.table(Number(p.entityTypeId)).get(Number(p.id));
        if (!it) throw new Error('Not found');
        return { result: { item: it } };
      }
      case 'crm.item.add': {
        const et = Number(p.entityTypeId);
        const f = { ...p.fields };
        if (!f.stageId) {
          const pipe = SNAPSHOT.pipelines.find((x) => x.entityTypeId === et && x.categoryId === Number(f.categoryId ?? 0));
          f.stageId = pipe?.stages[0]?.id;
        }
        if (f.contactIds && !f.contactId) f.contactId = f.contactIds[0];
        return { result: { item: this.add(et, f) } };
      }
      case 'crm.item.update': {
        const it = this.table(Number(p.entityTypeId)).get(Number(p.id));
        if (!it) throw new Error('Not found');
        const now = new Date().toISOString();
        const prev = it.stageId;
        if (p.fields?.stageId && p.fields.stageId !== it.stageId) it.movedTime = now;
        Object.assign(it, p.fields, { updatedTime: now });
        if (it.stageId !== prev) this.robots(Number(p.entityTypeId), it);
        return { result: { item: it } };
      }
      case 'crm.item.delete': {
        this.table(Number(p.entityTypeId)).delete(Number(p.id));
        return { result: [] };
      }
      case 'imopenlines.crm.chat.getLastId': {
        // Every other deal came in through an open channel
        if (Number(p.CRM_ENTITY) % 2) throw new Error('Chat not found');
        return { result: 7000 + Number(p.CRM_ENTITY) };
      }
      case 'crm.contact.get': {
        const c = this.contacts.get(Number(p.id ?? p.ID));
        if (!c) throw new Error('Not found');
        return { result: c };
      }
      case 'crm.contact.list': {
        const all = [...this.contacts.values()].filter((c) => this.match(c, p.filter));
        return { result: all.slice(0, 50), total: all.length };
      }
      case 'crm.contact.add': return { result: this.addContact(p.fields || {}) };
      case 'crm.contact.update': {
        const c = this.contacts.get(Number(p.id));
        if (!c) throw new Error('Not found');
        Object.assign(c, p.fields);
        return { result: true };
      }
      case 'crm.contact.delete': this.contacts.delete(Number(p.id)); return { result: true };
      case 'crm.duplicate.findbycomm': {
        const values = (p.values as string[]).map((v) => v.replace(/\D/g, '') || v.toLowerCase());
        const ids = [...this.contacts.values()].filter((c) => {
          const list = ((p.type === 'PHONE' ? c.PHONE : c.EMAIL) as { VALUE: string }[] | undefined) || [];
          return list.some((x) => values.some((v) => (p.type === 'PHONE' ? x.VALUE.replace(/\D/g, '').endsWith(v.slice(-8)) : x.VALUE.toLowerCase() === v)));
        }).map((c) => Number(c.ID));
        return { result: ids.length ? { CONTACT: ids } : [] };
      }
      case 'crm.timeline.comment.add': {
        this.comments.push({ entityType: p.fields.ENTITY_TYPE, id: Number(p.fields.ENTITY_ID), text: p.fields.COMMENT, at: new Date().toISOString() });
        return { result: this.comments.length };
      }
      case 'crm.timeline.comment.list': {
        const list = this.comments.map((c, i) => ({ ...c, n: i + 1 })).filter((c) => c.id === Number(p.filter?.ENTITY_ID) && c.entityType === p.filter?.ENTITY_TYPE).reverse();
        return { result: list.map((c) => ({ ID: String(c.n), CREATED: c.at, AUTHOR_ID: '1', COMMENT: c.text })) };
      }
      case 'tasks.task.list': return { result: { tasks: [] }, total: 0 };
      case 'bizproc.workflow.template.list':
        return { result: [{ ID: '77', NAME: 'Хураамж баталгаажсан и-мэйл', DOCUMENT_TYPE: ['crm', 'CCrmDocumentDeal', 'DEAL'] }] };
      case 'bizproc.workflow.start': {
        const doc = String((p.DOCUMENT_ID || [])[2] || '');
        this.workflows.push([Number(p.TEMPLATE_ID), Number(doc.replace(/^DEAL_/, ''))]);
        return { result: `wf${this.workflows.length}` };
      }
      case 'lists.element.get': {
        const names = demoList(Number(p.IBLOCK_ID));
        return { result: names.map((NAME, i) => ({ ID: String(Number(p.IBLOCK_ID) * 100 + i + 1), NAME })), total: names.length };
      }
      case 'batch': {
        const result: Record<string, unknown> = {}, result_error: Record<string, unknown> = {}, result_total: Record<string, unknown> = {}, result_next: Record<string, unknown> = {};
        for (const [k, cmd] of Object.entries(p.cmd as Record<string, string>)) {
          const q = cmd.indexOf('?');
          const m = q < 0 ? cmd : cmd.slice(0, q);
          const params = q < 0 ? {} : decode(cmd.slice(q + 1));
          try {
            const r = this.dispatch(m, params as Record<string, any>);
            result[k] = r.result;
            if (r.total !== undefined) result_total[k] = r.total;
            if (r.next !== undefined) result_next[k] = r.next;
          } catch (e) { result_error[k] = { error: 'FAKE_ERROR', error_description: (e as Error).message }; }
        }
        return { result: { result, result_error, result_total, result_next } };
      }
      default:
        throw new Error(`Fake portal has no ${method}`);
    }
  }
}

let shared: FakeBitrix | null = null;
export const demoPortal = () => (shared ||= new FakeBitrix());
