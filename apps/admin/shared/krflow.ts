// The D2 Korea (Seoul branch) student card: which stages, fields and steps the deal and its university items use.
//
//   Deal (C9)   1.1 / 1.2 new ─► 2 Зөвлөгөө ─► 3 Бүртгэх боломжтой ─► 4.1 Гэрээ ─► 4.2 Хураамж ─► Баталгаажсан
//                                   └─► Эргэн холбогдох (with a reason and a date; Revive brings it back to 3)
//               When plans change the same deal goes back to 3 (spec: kr-student-journey.md §4): a school swap, applying
//               again after every school said no, or turning down every offer.
//   SPA 1050    one item per chosen university, in two pipelines:
//               27 "2. СОЛОНГОС" — the Seoul consultant prepares and files the application
//               33 "1. МОНГОЛ"   — the Mongolian office prepares the documents sent from Mongolia
//
// Stage IDs come from shared/portal.generated.json. Robots (Bitrix24) still do the e-mails, documents and item creation.
import type { Portal } from './portal';

export const KR = {
  CAT: 9,
  NEW: 'C9:NEW',
  LANG_SCHOOL: 'C9:UC_GUHVWY',
  CONSULT: 'C9:PREPARATION',
  POSSIBLE: 'C9:UC_2V8BP4',
  CONTRACT: 'C9:EXECUTING',
  FEE: 'C9:PREPAYMENT_INVOICE',
  WON: 'C9:WON',
  LATER: 'C9:LOSE',          // ЭРГЭН ХОЛБОГДОХ
  FAILED: 'C9:UC_3PNRTD',    // АМЖИЛТГҮЙ
} as const;

export const KR_SPA = { ET: 1050, KR: 27, MN: 33, CHOSEN: 35 } as const;

export const isKrDeal = (r: { entityTypeId: number; categoryId: number }) => r.entityTypeId === 2 && r.categoryId === KR.CAT;
export const isKrItem = (r: { entityTypeId: number; categoryId: number }) =>
  r.entityTypeId === KR_SPA.ET && (r.categoryId === KR_SPA.KR || r.categoryId === KR_SPA.MN);

/** Which of the two deal cards is current. */
export type DealPhase = 'start' | 'consult' | 'contract' | 'waitStudent' | 'waitFee' | 'done' | 'later' | 'failed';
export function dealPhase(stageId: string): DealPhase {
  switch (stageId) {
    case KR.NEW: case KR.LANG_SCHOOL: return 'start';
    case KR.CONSULT: return 'consult';
    case KR.POSSIBLE: return 'contract';
    case KR.CONTRACT: return 'waitStudent';
    case KR.FEE: return 'waitFee';
    case KR.WON: return 'done';
    case KR.LATER: return 'later';
    default: return 'failed';
  }
}

// ---------- deal fields
export const F = {
  COMMENT: 'COMMENTS',
  AMOUNT: 'OPPORTUNITY',
  CONTRACT_TYPE: 'UF_CRM_1790518341559',     // Онлайн / Оффис
  PROGRAM: 'UF_CRM_1785657202',
  FEE_DATE: 'UF_CRM_1789181770267',          // Бүртгэлийн хураамж төлсөн өдөр
  DISCOUNT: 'UF_CRM_1795152770637',          // Хөнгөлөлт %
  CONFIRM_STATUS: 'UF_CRM_1795160621745',    // Тийм / Цуцалсан
  CONFIRM_LINK: 'UF_CRM_1795160647816',
  CONFIRMED_AT: 'UF_CRM_1795160668496',
  CONTRACT_FILE: 'UF_CRM_1795160679776',
  NO_REASON: 'UF_CRM_1788509955192',         // Бүртгэх боломжгүй шалтгаан
  RECONTACT_DATE: 'UF_CRM_RECONTACT_DATE',   // Эргэн холбогдох огноо: Bitrix24 notifies the owner at 09:00 that day
  RECONTACT_REASON: 'UF_CRM_RECONTACT_REASON', // Эргэн холбогдох шалтгаан
  CONSULTANT: 'UF_CRM_1785660288',
} as const;

/** The deal's five school choices. A БАТАЛГААЖСАН robot creates the two university items for a slot only while the
 *  slot's "item created" flag is empty, then sets it; clearing a slot clears its flag too, so a new school gets items. */
export interface DealSlot { n: number; school: string; major: string; lang: string; other: string; flag: string }
export const DEAL_SLOTS: DealSlot[] = [
  ['UF_CRM_1785406192', 'UF_CRM_1789722943', 'UF_CRM_1795352324', 'UF_CRM_1795444427'],
  ['UF_CRM_1785639619', 'UF_CRM_1789722957', 'UF_CRM_1795352351', 'UF_CRM_1795444442'],
  ['UF_CRM_1785639651', 'UF_CRM_1789722976', 'UF_CRM_1795352374', 'UF_CRM_1795444453'],
  ['UF_CRM_1785639689', 'UF_CRM_1789723007', 'UF_CRM_1795352400', 'UF_CRM_1795444464'],
  ['UF_CRM_1785639714', 'UF_CRM_1789723054', 'UF_CRM_1795352431', 'UF_CRM_1795444477'],
].map(([school, major, lang, other], i) => ({ n: i + 1, school, major, lang, other, flag: `UF_CRM_AUTO_SLOT${i + 1}_ITEMS` }));

/** How many universities one contract covers: three from Mongolia (C7, clause 2.1 of template 61), five in Korea (C9). */
export const SCHOOL_LIMIT: Record<number, number> = { 7: 3, 9: 5 };

/** Card sections that make up the consultation card (what the registration forms collect). */
export const CONSULT_SECTION = /дэлгэрэнгүй бүртгэл/i;
/** Deal fields the contract e-mail and stage 4.1 need, besides the school choices and intake. */
export const CONTRACT_FIELDS = [F.CONTRACT_TYPE, F.AMOUNT, F.DISCOUNT];
export const CONTRACT_STATUS_FIELDS = [F.CONFIRM_STATUS, F.CONFIRM_LINK, F.CONFIRMED_AT, F.CONTRACT_FILE, F.FEE_DATE];

/** The item id of an enumeration option, found by its label. */
export function enumId(portal: Portal | undefined, et: number, code: string, label: RegExp): string | undefined {
  return portal?.fields[String(et)]?.[code]?.items?.find((i) => label.test(i.value))?.id;
}

// ---------- university items (SPA 1050, pipeline 27)
/** One step on an item's flow. `stage` is the Bitrix24 stage; the exam step has none (the dashboard keeps it). */
export interface Step { key: string; stage: string | null }
export const EXAM = 'exam';
const S = (code: string) => `DT1050_${KR_SPA.KR}:${code}`;
/** Pipeline 27 stages. 2.3.2 Шалгалт (exam) became a real Bitrix24 stage on 24 Nov 2026. */
export const ITEM = {
  MATERIALS: S('NEW'), INFO: S('UC_LCDFHV'), ONLINE: S('PREPARATION'), INTERVIEW: S('CLIENT'), EXAM: S('UC_O5ALGL'),
  RESULT: S('UC_658QFR'), PASSED: S('UC_ME3XE2'), CHOSEN: S('SUCCESS'),
  REJECTED: S('FAIL'), NOT_CHOSEN: S('UC_OW1CBD'), SWAPPED: S('UC_OLUV5K'), CANCELLED: S('UC_9RTVKX'),
} as const;
/** Pipeline 33 (documents from Mongolia): "Явуулахаа больсон", where an item goes when its school is dropped. */
export const MN_DROPPED = `DT1050_${KR_SPA.MN}:FAIL`;
export const MN_DONE = `DT1050_${KR_SPA.MN}:SUCCESS`;

export const KR_STEPS: Step[] = [
  { key: 'materials', stage: ITEM.MATERIALS },
  { key: 'info', stage: ITEM.INFO },
  { key: 'online', stage: ITEM.ONLINE },
  { key: 'interview', stage: ITEM.INTERVIEW },
  { key: EXAM, stage: ITEM.EXAM },
  { key: 'result', stage: ITEM.RESULT },
  { key: 'passed', stage: ITEM.PASSED },
  { key: 'chosen', stage: ITEM.CHOSEN },
];

// ---------- the point of no return: the school's online application is submitted (2.2.2 done)
export const ONLINE_DONE = 'UF_CRM_13_1791991270094';     // ⭐ Онлайн бүртгэл хийгдсэн эсэх (Тийм / Үгүй)
/** Mongolia → Seoul documents: the date pipeline 33's "Материал илгээсэн" robot writes on the matching 27 item. */
export const MN_DOCS_SENT = 'UF_CRM_13_MN_DOCS_SENT';
const BEFORE_SUBMIT: string[] = [ITEM.MATERIALS, ITEM.INFO, ITEM.ONLINE];
const CLOSED_27: string[] = [ITEM.CHOSEN, ITEM.REJECTED, ITEM.NOT_CHOSEN, ITEM.SWAPPED, ITEM.CANCELLED];

/** Can this school still be dropped (cancelled or swapped)? Only before its online application was submitted.
 *  `onlineDoneYes` is the id of "Тийм" in the online-done list; the old dashboard-only exam step counts as submitted. */
export function beforeSubmit(item: { stageId: string; values?: Record<string, unknown> }, onlineDoneYes?: string, exam?: unknown): boolean {
  if (!BEFORE_SUBMIT.includes(item.stageId) || exam) return false;
  const v = item.values?.[ONLINE_DONE];
  return !(onlineDoneYes && v !== undefined && v !== null && String(v) === String(onlineDoneYes));
}
export const isOpen27 = (stageId: string) => !CLOSED_27.includes(stageId);

/** A confirmed deal whose every school application has ended with no school chosen: all rejected ("rejected"), or
 *  rejected / offers turned down ("declined"). Swapped and cancelled schools don't count. The consultant decides next. */
export function needsDecision(items: { categoryId: number; stageId: string }[]): 'rejected' | 'declined' | null {
  const kr = items.filter((i) => i.categoryId === KR_SPA.KR && i.stageId !== ITEM.SWAPPED && i.stageId !== ITEM.CANCELLED);
  if (!kr.length || kr.some((i) => isOpen27(i.stageId) || i.stageId === ITEM.CHOSEN)) return null;
  return kr.every((i) => i.stageId === ITEM.REJECTED) ? 'rejected' : 'declined';
}

/** Matching a university item to the deal slot it came from: by school name (lists differ per slot), or by the
 *  typed name when the school is "Бусад". */
export const schoolMatchKey = (name: string, other?: unknown) => {
  const n = String(name || '').trim().toLowerCase().replace(/\s+/g, ' ');
  const o = String(other || '').trim().toLowerCase().replace(/\s+/g, ' ');
  return /(^|[\s/(])бусад/i.test(n) ? `other:${o}` : o && !n ? `other:${o}` : n;
};
/** Steps whose order differs by university, and that a university may not have at all. */
export const MOVABLE = ['online', 'interview', EXAM];
export const SKIPPABLE = ['interview', EXAM];

export interface StepPrefs { order: string[]; skip: string[] }
export const DEFAULT_PREFS: StepPrefs = { order: ['online', 'interview', EXAM], skip: [] };

export function cleanPrefs(p: Partial<StepPrefs> | null | undefined): StepPrefs {
  const order = (p?.order || []).filter((k, i, a) => MOVABLE.includes(k) && a.indexOf(k) === i);
  for (const k of DEFAULT_PREFS.order) if (!order.includes(k)) order.push(k);
  return { order, skip: (p?.skip || []).filter((k, i, a) => SKIPPABLE.includes(k) && a.indexOf(k) === i) };
}

/** The item's steps in this university's order, skipped steps left out. */
export function stepsFor(prefs: StepPrefs): Step[] {
  const fixed = KR_STEPS.filter((s) => !MOVABLE.includes(s.key));
  const movable = prefs.order.filter((k) => !prefs.skip.includes(k)).map((k) => KR_STEPS.find((s) => s.key === k)!);
  return [fixed[0], fixed[1], ...movable, ...fixed.slice(2)];
}

/** Where the item is. Items put in the exam step before Bitrix24 had a stage for it carry a dashboard note
 *  ({ fromStage }): that counts only while the Bitrix24 stage is still the one it was entered from. */
export function currentStep(steps: Step[], stageId: string, exam?: { fromStage?: string } | null): string | null {
  if (exam?.fromStage && exam.fromStage === stageId && steps.some((s) => s.key === EXAM)) return EXAM;
  const s = steps.find((x) => x.stage === stageId) || KR_STEPS.find((x) => x.stage === stageId);
  return s?.key || null;
}

/** University key for saved preferences: the school list value, or the typed "Бусад" name. */
export const SCHOOL_FIELD = 'UF_CRM_13_1786430297';
export const OTHER_NAME = 'UF_CRM_13_1795444548';
export function schoolKey(values: Record<string, unknown>): string | null {
  const v = values[SCHOOL_FIELD];
  const id = Array.isArray(v) ? v[0] : v;
  if (id === null || id === undefined || id === '') return null;
  const other = String(values[OTHER_NAME] || '').trim().toLowerCase();
  return other ? `${id}:${other.slice(0, 80)}` : String(id);
}

// ---------- materials
export const MATERIAL_SECTIONS = { standard: /солонгосоос бүрдүүлэх/i, extra: /нэмэлт материал/i, mn: /заавал бүрдүүлэх|монгол/i };
export const MATERIALS_DONE = 'UF_CRM_13_1791989696842';   // ⭐ Солонгосоос бүрдүүлэх материал бүрэн болсон
export const MN_ARRIVED = 'UF_CRM_13_1791989650478';       // ⭐ Монголоос бүрдүүлэх материал ирсэн
export const FILES_FIELD = 'UF_CRM_13_1785669262';
/** The app's early document lines (before Bitrix24 has a checklist: backend/internal/modules/documents/applist.go)
 *  that are the same paper as a line of the Seoul card, so the student's upload shows on that line. Only exact
 *  equivalents: the diploma and bank statement lines on the card come in several kinds. */
export const APP_DOC_LINES: Record<string, string> = {
  'app:passport': 'UF_CRM_13_1786433616', // Гадаад пасспорт /Өөрийн/
  'app:photo': 'UF_CRM_13_1786433633', // Цээж зураг
  'app:topik': 'UF_CRM_13_1786433569', // Хэлний оноо /TOPIK эсвэл IELTS/
  'app:sponsorWork': 'UF_CRM_13_1786931992', // Батлан даагчийн Ажлын газрын тодорхойлолт
};
/** The card line (yes/no field) an upload from the app belongs to on this university item, or '' when none. Lines of
 *  the item's own checklist are "<et>:<item>:<field>" (documents/checklist.go). */
export function appDocLine(requirement: string, et: number, itemId: number): string {
  const own = `${et}:${itemId}:`;
  if (requirement.startsWith(own)) return requirement.slice(own.length);
  return APP_DOC_LINES[requirement] || '';
}
export interface CustomMaterial { id: string; label: string }
