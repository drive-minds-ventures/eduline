// The tabs under the sheet, one set per consultant team. They follow the spreadsheet the Seoul team keeps by hand:
// one page with every contract, one row per student and school, one for the documents, one for the fees and one for
// the cancelled contracts, with the columns in the order that spreadsheet has them. D2 Mongolia and D4 get the same
// idea on their own pipelines (visa, flights). A tab is an ordinary view, so people can change it and save their own.
import type { Cond, L, Preset } from './presets';
import {
  ACCOUNT, AGENCY, CANCEL, CANCEL_ON, CANCEL_WHY, CODE, ENTRY, HIDE, HOW_SIGNED, LANG, LINK, NUMBER, OWN_FIELDS, PARENT_PHONE, PAYMENTS, PAY_OK, SIGNED_ON, SLOTS, TRANSLATE, TR_NOTE, TR_STATUS,
  examFees, received,
} from './ownFields';

/** Columns that stand together under one coloured heading. `more` ones stay folded until someone opens them. */
export interface Band { id: string; name: L; color: string; keys: string[]; more?: string[] }

export interface SheetTab extends Preset {
  wide: string[];
  bands: Band[];
  /** Short column names, as the team writes them (Bitrix24's own name stays in the tooltip) */
  labels: Record<string, L>;
  /** The date the "Сар" choice goes by; none hides it */
  month?: string;
  /** Rows in these stages are crossed out, like the cancelled students in the team's spreadsheet */
  strike?: string[];
  /** One row per student and school instead of one per student (the Seoul team's pages with the money) */
  perSchool?: true;
}

/** Seoul stages that mean the contract is cancelled. */
export const isCancelledStage = (stageId: string) => stageId === 'C9:UC_3PNRTD' || stageId === 'C9:LOSE';

/** Columns worked out here from a deal's own fields (web/sheet.ts reads them; Bitrix24 has no such field). */
export const DERIVED = ['SIGNED', 'CONTRACT', 'OWED', 'RECEIVED', 'TOTAL_DUE', 'CANCELLED'] as const;

const C_OK = 'UF_CRM_1795160668496';    // Гэрээ баталгаажуулсан огноо
const C_FEE = 'UF_CRM_1789181770267';   // Бүртгэлийн хураамж төлсөн өдөр
const C_WON = 'UF_CRM_AUTO_WON_RAN';    // Автомат: WON ажилласан
/** What the derived columns read, so the server sends it. */
export const DERIVED_FROM = [C_OK, C_FEE, C_WON];

/** Fee stages: the contract is made and the registration fee is asked for. */
const FEE_STAGE = new Set(['C9:PREPAYMENT_INVOICE', 'C7:EXECUTING', 'C5:PREPAYMENT_INVOICE']);

export interface DealFacts { stageId: string; createdTime: string | null | undefined; opportunity: unknown; currency?: string | null; values: Record<string, unknown>; /** The teams' own columns (ownFields.ts) */ own?: Record<string, string> }
const has = (v: unknown) => v !== null && v !== undefined && v !== '' && v !== false;
const won = (stageId: string) => /^C(5|7|9):WON$/.test(stageId);

/** The contract's date: the one someone typed, else when the student confirmed it, else when the fee was paid, else when the deal was made. */
export function signedOn(d: DealFacts): { date: string; exact: boolean } {
  if (d.own?.[SIGNED_ON]) return { date: d.own[SIGNED_ON], exact: true };
  for (const c of [C_OK, C_FEE]) if (has(d.values[c])) return { date: String(d.values[c]).slice(0, 10), exact: c === C_OK };
  return { date: String(d.createdTime || ''), exact: false };
}

/** Whether a contract was made: the deal is at the fee or confirmed, its fields show it had got that far, or someone
 *  typed the contract's date or number. */
export const hasContract = (d: DealFacts) => FEE_STAGE.has(d.stageId) || won(d.stageId) || DERIVED_FROM.some((c) => has(d.values[c])) || !!d.own?.[SIGNED_ON] || !!d.own?.[NUMBER];

export interface Money { exams: number; due: number; received: number; owed: number }
/** Derived money columns → what they show. */
export const MONEY_KEYS: Record<string, keyof Money> = { EXAM_FEES: 'exams', TOTAL_DUE: 'due', RECEIVED: 'received', OWED: 'owed' };

/** What the student is to pay (our fee, which is the deal's amount, and the universities' exam fees), what came in and
 *  what is left. The payments written in the table count; while none is written, our fee counts as received once it's
 *  confirmed: by its payment date in Seoul, which confirms some students before they pay, and by the deal's success
 *  stage in Mongolia, where the accountant confirms it once the money is in. Below zero: paid too much. */
export function moneyOn(d: DealFacts): Money {
  const fee = Math.max(0, Number(d.opportunity) || 0);
  const exams = examFees(d.own);
  const paid = has(d.values[C_FEE]) || (won(d.stageId) && d.stageId !== 'C9:WON');
  const got = received(d.own) ?? (paid ? fee : 0);
  const open = FEE_STAGE.has(d.stageId) || won(d.stageId);
  return { exams, due: fee + exams, received: got, owed: open ? fee + exams - got : 0 };
}

const l = (mn: string, en: string, ko: string): L => ({ mn, en, ko });
const N = {
  contract: l('Гэрээ', 'Contract', '계약'), schools: l('Сургууль', 'Universities', '지원 학교'), study: l('Хөтөлбөр, хэл', 'Degree and language', '과정·어학'),
  contact: l('Холбоо барих', 'Contact', '연락처'), staff: l('Явц', 'Progress', '진행'), apply: l('Бүртгэл', 'Application', '접수'),
  result: l('Хариу', 'Result', '결과'), docs: l('Материал', 'Documents', '서류'), money: l('Төлбөр', 'Payments', '결제'),
  visa: l('Виз', 'Visa', '비자'), flight: l('Нислэг', 'Flight', '항공'), arrive: l('Ирсний дараа', 'After arrival', '입국 후'), why: l('Шалтгаан', 'Reason', '사유'), why2: l('Цуцлалт', 'Cancellation', '계약 취소'),
};
/** Band colours, from the theme (web/styles.css) */
const K = { contract: '#7c8a5a', schools: '#3f7d6b', study: '#5b7fa6', contact: '#a07c4f', staff: '#8a6fa8', money: '#b8862f', visa: '#a65f6b' };

const PIPE = (...ids: string[]): Cond => ({ field: 'PIPELINE', op: 'is', value: ids });
const STAGE = (...ids: string[]): Cond => ({ field: 'STAGE', op: 'is', value: ids });
const CONTRACT: Cond = { field: 'CONTRACT', op: 'notEmpty' };
const SHOWN: Cond = { field: HIDE, op: 'empty' };

const L_SIGNED = l('Огноо', 'Date', '날짜');
const L_STAFF = l('Зөвлөх', 'Consultant', '담당자');
const nth = (n: number) => l(`${n}-р сургууль`, `University ${n}`, `${n}지망`);
/** Deal fields D2's two teams share */
export const D = {
  schools: ['UF_CRM_1785406192', 'UF_CRM_1785639619', 'UF_CRM_1785639651', 'UF_CRM_1785639689', 'UF_CRM_1785639714'],
  program: 'UF_CRM_1785657202', topik: 'UF_CRM_1795355454', ielts: 'UF_CRM_1795355675', gpa: 'UF_CRM_1785636985',
  year: 'UF_CRM_1785654583', season: 'UF_CRM_1785654620', krType: 'UF_CRM_1790518341559', krLangSchool: 'UF_CRM_1779951046',
  krLevel: 'UF_CRM_1779951119', krAgency: 'UF_CRM_1779951164', krDiscount: 'UF_CRM_1795152770637',
  again: 'UF_CRM_RECONTACT_DATE', reason: 'UF_CRM_RECONTACT_REASON', mnFee: 'UF_CRM_1789377157591', mnCentre: 'UF_CRM_1779950008',
  source: 'UF_CRM_1779886499', d4School: 'UF_CRM_1787655271', d4Fee: 'UF_CRM_1787840057199', d4Scholar: 'UF_CRM_1788694430',
  d4Grad: 'UF_CRM_1779949908', d4Work: 'UF_CRM_1785636873',
};
/** The teams' own columns: short names under a heading that says the rest */
const OWN: Record<string, L> = {
  ...Object.fromEntries(OWN_FIELDS.map((f) => [f.code, f.name])), [ENTRY]: l('Шинэ / шилжих', 'New / transfer', '신입/편입'),
  ...Object.fromEntries(SLOTS.map((n) => [`OWN_ROUND_${n}`, l('Ээлж', 'Round', '차수')])),
  EXAM_FEES: l('Шалгалтын хураамж', 'Exam fees', '전형료'), TOTAL_DUE: l('Нийт', 'Total', '비용 합계'), RECEIVED: l('Нийт төлсөн', 'Received', '수령 합계'), OWED: l('Үлдэгдэл', 'Left to pay', '미수령액'),
  OWN_ROUND: l('Ээлж', 'Round', '차수'), OWN_EXAM_FEE: l('Шалгалтын хураамж', 'Exam fee', '전형료'), OWN_SCHOLAR: l('Тэтгэлэг %', 'Scholarship %', '장학금 %'),
  LINE: l('Хэддэх', 'Line', '접수 차수'), CANCELLED: l('Цуцалсан', 'Cancelled', '취소'),
};
const L_SCHOOL = l('Сургууль', 'University', '지원학교'), L_MAJOR = l('Мэргэжил', 'Major', '전공');
const BIRTH = 'CONTACT.BIRTHDATE', GENDER = 'CONTACT.UF_CRM_1788404690';
const DL: Record<string, L> = {
  ...OWN, SCHOOL: L_SCHOOL, MAJOR: L_MAJOR,
  OPPORTUNITY: l('Манай хураамж', 'Our fee', '서비스비용'), SIGNED: L_SIGNED, CONTRACT_NO: l('Гэрээний №', 'Contract no.', '계약번호'), ASSIGNED: L_STAFF,
  ...Object.fromEntries(D.schools.map((c, i) => [c, nth(i + 1)])),
  [BIRTH]: l('Төрсөн өдөр', 'Born', '생년월일'), [GENDER]: l('Хүйс', 'Gender', '성별'),
  [D.program]: l('Хөтөлбөр', 'Degree', '전/학/석/박'), [D.topik]: l('TOPIK', 'TOPIK', 'TOPIK'), [D.ielts]: l('IELTS', 'IELTS', 'IELTS'),
  [D.gpa]: l('Голч дүн', 'GPA', '학점'), [D.year]: l('Элсэх он', 'Intake year', '입학 연도'), [D.season]: l('Улирал', 'Season', '학기'),
  [D.krType]: l('Гэрээний төрөл', 'Contract type', '계약 타입'), [D.krLangSchool]: l('Сурч буй сургууль', 'Studying at', '재학'),
  [D.krLevel]: l('Түвшин', 'Level', '급수'), [D.krAgency]: l('Анх зуучилсан', 'First agency', '어학업체'), [D.krDiscount]: l('Хөнгөлөлт %', 'Discount %', '할인 %'),
  [C_FEE]: l('Төлсөн өдөр', 'Paid on', '수령일'), [D.again]: l('Эргэн холбогдох', 'Contact again', '재연락일'), [D.reason]: l('Шалтгаан', 'Reason', '사유'),
  [D.mnFee]: l('Хураамжийн төрөл', 'Fee type', '수수료 유형'), [D.mnCentre]: l('Сургалтын төв', 'Language centre', '학원'), [D.source]: l('Хаанаас мэдсэн', 'Heard from', '유입 경로'),
  [D.d4School]: l('Сургууль', 'School', '학교'), [D.d4Fee]: l('Хураамжийн төрөл', 'Fee type', '수수료 유형'), [D.d4Scholar]: l('Тэтгэлэг', 'Scholarship', '장학금'),
  [D.d4Grad]: l('Төгссөн он', 'Graduated', '졸업 연도'), [D.d4Work]: l('Ажил эрхлэлт', 'Employment', '직업'),
};

type Draft = Omit<SheetTab, 'wide' | 'dataset' | 'labels'> & { dataset: string; labels?: Record<string, L> };
/** The full table's columns are the bands' own, in order. */
const tab = (p: Draft): SheetTab => ({ labels: DL, ...p, wide: p.bands.flatMap((b) => [...b.keys, ...(b.more || [])]) });

/** Each chosen school with its admission round beside it */
const schoolCols = (...ns: number[]) => ns.flatMap((n) => [D.schools[n - 1], `OWN_ROUND_${n}`]);
const bandSchools: Band = { id: 'schools', name: N.schools, color: K.schools, keys: schoolCols(1, 2), more: schoolCols(3, 4, 5) };
/** The totals come before the payments, as in the team's sheet; the second and third payment are folded */
const payCols = (n: number) => [`OWN_PAY_${n}_DATE`, `OWN_PAY_${n}_SUM`, `OWN_PAY_${n}_HOW`];
const bandPaid: Band = { id: 'paid', name: l('Орсон төлбөр', 'Payments received', '수령내용'), color: K.contact, keys: payCols(1), more: PAYMENTS.slice(1).flatMap(payCols) };
const bandLeft: Band = { id: 'left', name: l('Үлдэгдэл', 'Left to pay', '미수령액'), color: K.visa, keys: ['RECEIVED', 'OWED', PAY_OK] };
const examCols = SLOTS.map((n) => `OWN_EXAM_FEE_${n}`);
const NAME_ALL = l('Бүх бүртгэл', 'All contracts', '전체 등록');
const NAME_FEES = l('Төлбөр', 'Payments', '입금');
const NAME_LOST = l('Цуцалсан', 'Cancelled', '계약 취소');
/** Everyone handed over for translation: the same rows and the same five statuses as the documents team's own page. */
const translateTab = (id: string, about: Band[], also: Cond[] = []): SheetTab => tab({ id, icon: 'languages', name: l('Орчуулга', 'Translation', '너밍'), dataset: '2', closed: true, month: 'SIGNED',
  filters: [...also, { field: TRANSLATE, op: 'notEmpty' }], sort: newest, columns: [about[0].keys[0], 'ASSIGNED', TR_STATUS, TR_NOTE],
  bands: [
    { id: 'contract', name: N.contract, color: K.contract, keys: ['SIGNED'] }, ...about,
    { id: 'staff', name: N.staff, color: K.staff, keys: [TR_STATUS, TR_NOTE] },
  ] });
const NAME_SCHOOLS = l('Сургууль бүрээр', 'By university', '학교별 접수');
const newest = { key: 'SIGNED', dir: -1 as const };

// ---------- D2 Korea
const KR = {
  school: 'UF_CRM_13_1786430297', program: 'UF_CRM_13_1788612651', major: 'UF_CRM_13_1789723148', lang: 'UF_CRM_13_1795353709', score: 'UF_CRM_13_1786430284',
  online: 'UF_CRM_13_1791991270094', interview: 'UF_CRM_13_1792002447043', result: 'UF_CRM_13_1791991306425', tuition: 'UF_CRM_13_1792000384759',
  docsMn: 'UF_CRM_13_1791989650478', docsKr: 'UF_CRM_13_1791989696842', apostille: 'UF_CRM_13_1785669213', sent: 'UF_CRM_13_1789177741402',
};
const krLabels: Record<string, L> = {
  ...OWN, SCHOOL: L_SCHOOL, MAJOR: L_MAJOR,
  ASSIGNED: L_STAFF, CREATED: L_SIGNED, [KR.school]: L_SCHOOL, [KR.program]: DL[D.program], [KR.major]: L_MAJOR,
  [KR.lang]: l('Элсэх хэл', 'Taught in', '수업 언어'), [KR.score]: l('Хэлний оноо', 'Language score', '어학 성적'), [KR.online]: l('Онлайн бүртгэл', 'Applied online', '온라인 접수'),
  [KR.interview]: l('Ярилцлага', 'Interview', '면접'), [KR.result]: l('Хариу', 'Result', '결과'), [KR.tuition]: l('Сургалтын төлбөр', 'Tuition', '등록금'),
  [KR.docsMn]: l('Монголоос ирсэн', 'From Mongolia', '몽골 서류'), [KR.docsKr]: l('Солонгост бүрэн', 'Complete in Korea', '한국 서류'),
  [KR.apostille]: l('Апостиль', 'Apostille', '아포스티유'), [KR.sent]: l('Илгээсэн', 'Sent', '발송'),
  [`PARENT.${C_FEE}`]: l('Хураамж төлсөн', 'Fee paid on', '수수료 입금일'),
};

const d2kr: SheetTab[] = [
  // 전체 등록
  tab({ id: 'kr-t-all', icon: 'clipboard-list', name: NAME_ALL, dataset: '2', closed: true, month: 'SIGNED',
    filters: [CONTRACT, SHOWN], sort: newest, columns: ['SIGNED', D.schools[0], D.program, 'PHONE', 'ASSIGNED', 'STAGE'],
    bands: [
      { id: 'contract', name: N.contract, color: K.contract, keys: [CODE, 'SIGNED', HOW_SIGNED, 'CONTRACT_NO'] },
      { id: 'who', name: l('Сурагч', 'Student', '학생'), color: K.staff, keys: [BIRTH, GENDER] }, bandSchools,
      { id: 'study', name: N.study, color: K.study, keys: [D.program, ENTRY, LANG, D.krLangSchool], more: [D.krLevel, D.year, D.season] },
      { id: 'contact', name: N.contact, color: K.contact, keys: ['PHONE', PARENT_PHONE, AGENCY] },
      { id: 'staff', name: N.staff, color: K.staff, keys: ['ASSIGNED', TRANSLATE, 'STAGE', 'COMMENTS'] },
      { id: 'why', name: N.why2, color: K.visa, keys: [CANCEL, CANCEL_ON], more: [HIDE] },
    ] }),
  tab({ id: 'kr-t-schools', icon: 'school', name: NAME_SCHOOLS, dataset: '1050', closed: true, month: 'CREATED', strike: ['DT1050_27:UC_9RTVKX', 'DT1050_27:UC_OLUV5K'],
    filters: [PIPE('1050:27')], sort: { key: 'NAME', dir: 1 }, labels: krLabels, columns: ['SCHOOL', KR.program, 'STAGE', KR.result],
    bands: [
      { id: 'schools', name: N.schools, color: K.schools, keys: ['SCHOOL', 'OWN_ROUND', KR.program, 'MAJOR'], more: [KR.lang, KR.score] },
      { id: 'apply', name: N.apply, color: K.study, keys: [KR.online, KR.interview, KR.result] },
      { id: 'money', name: N.money, color: K.money, keys: ['OWN_EXAM_FEE', `PARENT.${C_FEE}`, KR.tuition] },
      { id: 'staff', name: N.staff, color: K.staff, keys: ['STAGE', 'ASSIGNED', 'PHONE'] },
    ] }),
  tab({ id: 'kr-t-docs', icon: 'package', name: N.docs, dataset: '1050', closed: true, month: 'CREATED', strike: ['DT1050_33:FAIL'],
    filters: [PIPE('1050:33')], sort: { key: 'STAGE', dir: 1 }, labels: krLabels, columns: ['SCHOOL', 'STAGE', KR.docsMn, KR.sent],
    bands: [
      { id: 'schools', name: N.schools, color: K.schools, keys: ['SCHOOL', KR.program] },
      { id: 'docs', name: N.docs, color: K.contact, keys: ['STAGE', KR.apostille, KR.docsMn, KR.sent, KR.docsKr] },
      { id: 'staff', name: N.staff, color: K.staff, keys: ['DAYS_IN_STAGE', 'ASSIGNED', 'PHONE'] },
    ] }),
  // The consultants' pages: one row per student and school
  tab({ id: 'kr-t-fees', icon: 'wallet', name: NAME_FEES, dataset: '2', closed: true, month: 'SIGNED', perSchool: true,
    filters: [CONTRACT, SHOWN], sort: newest, columns: ['LINE', 'SCHOOL', 'TOTAL_DUE', 'RECEIVED', 'OWED'],
    labels: { ...DL, OWN_EXAM_FEE: l('Шалгалтын хураамж', 'Exam fee', '전형료') },
    bands: [
      { id: 'contract', name: N.contract, color: K.contract, keys: [CODE, 'LINE', 'SCHOOL', D.program], more: ['CONTRACT_NO', 'SIGNED', HOW_SIGNED, BIRTH, GENDER] },
      { id: 'staff', name: N.staff, color: K.staff, keys: ['ASSIGNED'] },
      { id: 'sum', name: l('Дүн', 'Totals', '비용 요약'), color: K.money, keys: ['TOTAL_DUE', 'RECEIVED', PAY_OK, 'OWED'] },
      bandPaid,
      { id: 'due', name: l('Төлөх дүн', 'Fees', '비용'), color: K.schools, keys: ['OWN_MEMO', 'OWN_SERVICE', 'OWN_EXAM_FEE'], more: ['OWN_OUT_DATE', 'OWN_OUT_HOW'] },
      { id: 'why', name: N.why2, color: K.visa, keys: ['OWN_CANCEL_FEE'], more: ['OWN_CANCEL_OUT_DATE', 'OWN_CANCEL_OUT_HOW'] },
    ] }),
  // 계약 취소
  tab({ id: 'kr-t-lost', icon: 'file-warning', name: NAME_LOST, dataset: '2', closed: true, month: 'SIGNED',
    filters: [CONTRACT, SHOWN, { field: 'CANCELLED', op: 'notEmpty' }], sort: { key: CANCEL_ON, dir: -1 }, columns: ['SIGNED', D.schools[0], CANCEL_WHY, 'ASSIGNED'],
    bands: [
      { id: 'contract', name: N.contract, color: K.contract, keys: [CODE, 'SIGNED', CANCEL_ON, 'CONTRACT_NO', CANCEL] },
      { ...bandSchools, keys: D.schools, more: [] },
      { id: 'staff', name: N.staff, color: K.staff, keys: [D.program, 'ASSIGNED', 'PHONE'] },
      { id: 'why', name: N.why, color: K.visa, keys: [CANCEL_WHY], more: [D.reason, D.again, 'COMMENTS'] },
    ] }),
  // 너밍
  translateTab('kr-t-translate', [
    { ...bandSchools, keys: D.schools, more: [] },
    { id: 'contact', name: N.contact, color: K.contact, keys: [D.program, 'ASSIGNED', PARENT_PHONE, AGENCY] },
  ], [SHOWN]),
  // 상담
  tab({ id: 'kr-t-talks', icon: 'message-circle', name: l('Зөвлөгөө', 'Consultations', '상담'), dataset: '2', closed: true, month: 'CREATED',
    filters: [SHOWN], sort: { key: 'CREATED', dir: -1 }, columns: ['CREATED', 'CONTRACT', 'PHONE', 'ASSIGNED'], labels: { ...DL, CREATED: L_SIGNED, CONTRACT: N.contract },
    bands: [
      { id: 'contract', name: N.contract, color: K.contract, keys: ['CONTRACT', CODE, 'CREATED', HOW_SIGNED] },
      { id: 'from', name: l('Хаанаас', 'From', '유입'), color: K.money, keys: [D.source, ACCOUNT, LINK] },
      { id: 'contact', name: N.contact, color: K.contact, keys: [D.krLangSchool, D.krLevel, 'PHONE'] },
      { id: 'study', name: N.study, color: K.study, keys: [D.schools[0], D.program, ENTRY, LANG, D.season], more: [AGENCY] },
      { id: 'staff', name: N.staff, color: K.staff, keys: ['ASSIGNED', 'COMMENTS'] },
    ] }),
];

// ---------- D2 Mongolia: applies from Mongolia, so the documents are posted to Korea and a visa follows
const MN = {
  school: 'UF_CRM_11_1785406270', program: 'UF_CRM_11_1788612375', major: 'UF_CRM_11_1789723086', docs: 'UF_CRM_11_1792007956428', online: 'UF_CRM_11_1792007986355',
  interview: 'UF_CRM_11_1792008011254', sent: 'UF_CRM_11_1792008430332', sentOn: 'UF_CRM_11_1792008453819', passed: 'UF_CRM_11_1788692381632', tuition: 'UF_CRM_11_1792013597956',
  feeType: 'UF_CRM_11_1792015589588', feeOn: 'UF_CRM_11_1792015603677', visaType: 'UF_CRM_11_1792015721520', visaDocs: 'UF_CRM_11_1792016893294',
  visaOk: 'UF_CRM_11_1792017834774', visaOn: 'UF_CRM_11_1792214877851', ticket: 'UF_CRM_11_1792016967010',
};
const mnLabels: Record<string, L> = {
  ...OWN, SCHOOL: L_SCHOOL, MAJOR: L_MAJOR,
  ASSIGNED: L_STAFF, CREATED: L_SIGNED, [MN.school]: krLabels[KR.school], [MN.program]: DL[D.program], [MN.major]: krLabels[KR.major],
  [MN.docs]: l('Материал бүрэн', 'Documents ready', '서류 완료'), [MN.online]: krLabels[KR.online], [MN.interview]: krLabels[KR.interview],
  [MN.sent]: l('Шуудангаар явсан', 'Posted', '발송'), [MN.sentOn]: l('Явсан өдөр', 'Posted on', '발송일'), [MN.passed]: l('Тэнцсэн', 'Admitted', '합격'),
  [MN.tuition]: krLabels[KR.tuition], [MN.feeType]: l('Зуучлалын төлбөр', 'Agency fee', '유학 수수료'), [MN.feeOn]: l('Төлсөн өдөр', 'Paid on', '수령일'),
  [MN.visaType]: l('Визний ангилал', 'Visa type', '비자 종류'), [MN.visaDocs]: l('Визний материал', 'Visa documents', '비자 서류'), [MN.visaOk]: l('Виз гарсан', 'Visa issued', '비자 발급'),
  [MN.visaOn]: l('Гарсан өдөр', 'Issued on', '발급일'), [MN.ticket]: l('Тийз захиалах', 'Book a ticket', '항공권'),
};
const d2mn: SheetTab[] = [
  tab({ id: 'mn-t-all', icon: 'clipboard-list', name: NAME_ALL, dataset: '2', closed: true, month: 'SIGNED', strike: ['C7:UC_V03C74', 'C7:UC_1AJE9D', 'C7:LOSE'],
    filters: [CONTRACT], sort: newest, columns: ['SIGNED', D.schools[0], D.program, 'PHONE', 'ASSIGNED', 'STAGE'],
    bands: [
      { id: 'contract', name: N.contract, color: K.contract, keys: ['SIGNED', 'CONTRACT_NO', D.mnFee] }, { ...bandSchools, more: schoolCols(3) },
      { id: 'study', name: N.study, color: K.study, keys: [D.program, ENTRY, D.topik, D.gpa, D.mnCentre], more: [D.ielts, D.year, D.season] },
      { id: 'contact', name: N.contact, color: K.contact, keys: ['PHONE', PARENT_PHONE, D.source] },
      { id: 'staff', name: N.staff, color: K.staff, keys: ['ASSIGNED', 'STAGE', 'COMMENTS'] },
    ] }),
  tab({ id: 'mn-t-schools', icon: 'school', name: NAME_SCHOOLS, dataset: '1046', closed: true, month: 'CREATED',
    filters: [PIPE('1046:25')], sort: { key: 'NAME', dir: 1 }, labels: mnLabels, columns: ['SCHOOL', MN.program, 'STAGE', MN.passed],
    bands: [
      { id: 'schools', name: N.schools, color: K.schools, keys: ['SCHOOL', 'OWN_ROUND', MN.program, 'MAJOR'] },
      { id: 'docs', name: N.docs, color: K.contact, keys: [MN.docs, MN.sent, MN.sentOn] },
      { id: 'apply', name: N.apply, color: K.study, keys: ['OWN_EXAM_FEE', MN.online, MN.interview, MN.passed, 'OWN_SCHOLAR', MN.tuition] },
      { id: 'staff', name: N.staff, color: K.staff, keys: ['STAGE', 'ASSIGNED', 'PHONE'] },
    ] }),
  translateTab('mn-t-translate', [
    { ...bandSchools, keys: D.schools.slice(0, 2), more: D.schools.slice(2) }, { id: 'contact', name: N.contact, color: K.contact, keys: [D.program, 'ASSIGNED', 'PHONE'] },
  ]),
  tab({ id: 'mn-t-visa', icon: 'stamp', name: N.visa, dataset: '1046', closed: true, strike: ['DT1046_31:FAIL'],
    filters: [PIPE('1046:31')], sort: { key: 'STAGE', dir: 1 }, labels: mnLabels, columns: ['SCHOOL', 'STAGE', MN.visaDocs, MN.visaOk],
    bands: [
      { id: 'schools', name: N.schools, color: K.schools, keys: ['SCHOOL', MN.program] },
      { id: 'visa', name: N.visa, color: K.visa, keys: [MN.visaType, MN.visaDocs, MN.visaOk, MN.visaOn] },
      { id: 'money', name: N.money, color: K.money, keys: [MN.feeType, MN.feeOn] },
      { id: 'staff', name: N.staff, color: K.staff, keys: [MN.ticket, 'STAGE', 'ASSIGNED', 'PHONE'] },
    ] }),
  tab({ id: 'mn-t-fees', icon: 'wallet', name: NAME_FEES, dataset: '2', closed: true, month: 'SIGNED',
    filters: [CONTRACT, STAGE('C7:EXECUTING', 'C7:WON')], sort: { key: 'OWED', dir: -1 }, columns: ['OPPORTUNITY', 'OWED', D.mnFee, 'ASSIGNED'],
    bands: [
      { id: 'contract', name: N.contract, color: K.contract, keys: ['SIGNED', 'CONTRACT_NO'], more: [D.schools[0], D.program] },
      { id: 'money', name: N.money, color: K.money, keys: ['OPPORTUNITY', 'EXAM_FEES', 'TOTAL_DUE'], more: [D.mnFee, ...examCols] },
      bandLeft, bandPaid,
      { id: 'staff', name: N.staff, color: K.staff, keys: ['ASSIGNED', 'PHONE', 'STAGE', 'COMMENTS'] },
    ] }),
  // Mongolia's deals keep no contract date, so this shows everyone who stopped, contract or not
  tab({ id: 'mn-t-lost', icon: 'file-warning', name: l('Больсон, хойшилсон', 'Stopped or postponed', '중단·보류'), dataset: '2', closed: true, month: 'CREATED',
    filters: [STAGE('C7:UC_V03C74', 'C7:UC_1AJE9D')], sort: { key: 'UPDATED', dir: -1 }, columns: ['CREATED', 'STAGE', D.reason, 'ASSIGNED'],
    labels: { ...DL, CREATED: L_SIGNED },
    bands: [
      { id: 'contract', name: N.contract, color: K.contract, keys: ['CREATED', 'STAGE', D.schools[0], D.program] },
      { id: 'why', name: N.why, color: K.visa, keys: [D.reason, D.again, 'COMMENTS'] },
      { id: 'staff', name: N.staff, color: K.staff, keys: ['ASSIGNED', 'PHONE'] },
    ] }),
];

// ---------- D4: one language school per student, by intake (ээлж), then visa and the flight
const D4 = {
  shift: 'UF_CRM_9_1788697631068', school: 'UF_CRM_9_1787655637', program: 'UF_CRM_9_1787546589', scholarship: 'UF_CRM_9_1788694453', dorm: 'UF_CRM_9_1787546916',
  online: 'UF_CRM_9_1790853128642', interview: 'UF_CRM_9_1790853995437', result: 'UF_CRM_9_1788694781584', levelTest: 'UF_CRM_9_1787845538613', property: 'UF_CRM_9_1788077676',
  agencyPaid: 'UF_CRM_9_1790883872247', visaType: 'UF_CRM_9_1789662424167', visaDocs: 'UF_CRM_9_1790878221624', visaApplied: 'UF_CRM_9_1790884563395', visaResult: 'UF_CRM_9_1790878470090',
  flight: 'UF_CRM_9_1788082672', flightNo: 'UF_CRM_9_1788082690', pickup: 'UF_CRM_9_1788082718', border: 'UF_CRM_9_1789396743932', dormDate: 'UF_CRM_9_1789396708088',
  sim: 'UF_CRM_9_1790891565250', classStart: 'UF_CRM_9_1789396756712',
};
const d4Labels: Record<string, L> = {
  ASSIGNED: L_STAFF, CREATED: L_SIGNED, [D4.shift]: l('Ээлж', 'Intake', '기수'), [D4.school]: DL[D.d4School], [D4.program]: DL[D.program], [D4.scholarship]: DL[D.d4Scholar],
  [D4.dorm]: l('Дотуур байр', 'Dorm', '기숙사'), [D4.online]: krLabels[KR.online], [D4.interview]: krLabels[KR.interview], [D4.result]: krLabels[KR.result],
  [D4.levelTest]: l('Түвшний шалгалт', 'Level test', '레벨 테스트'), [D4.property]: l('Үл хөдлөхийн гэрээ', 'Property contract', '담보 계약'),
  [D4.agencyPaid]: l('Зуучлал төлсөн', 'Agency fee paid', '수수료 입금'), [D4.visaType]: mnLabels[MN.visaType], [D4.visaDocs]: mnLabels[MN.visaDocs],
  [D4.visaApplied]: l('Мэдүүлсэн өдөр', 'Applied on', '신청일'), [D4.visaResult]: l('Визний хариу', 'Visa result', '비자 결과'), [D4.flight]: l('Нислэгийн өдөр', 'Flight date', '출국일'),
  [D4.flightNo]: l('Нислэгийн дугаар', 'Flight no.', '항공편'), [D4.pickup]: l('Тосох', 'Pick-up', '픽업'), [D4.border]: l('Хилээр нэвтрэх', 'Enters Korea', '입국일'),
  [D4.dormDate]: l('Байранд орох', 'Moves in', '입사일'), [D4.sim]: l('СИМ карт', 'SIM card', '유심'), [D4.classStart]: l('Хичээл эхлэх', 'Classes start', '개강일'),
};
const d4mn: SheetTab[] = [
  tab({ id: 'd4-t-all', icon: 'clipboard-list', name: NAME_ALL, dataset: '2', closed: true, month: 'SIGNED', strike: ['C5:UC_LE4YAI', 'C5:UC_41CK1S', 'C5:LOSE', 'C5:UC_EZBU1X'],
    filters: [CONTRACT], sort: newest, columns: ['SIGNED', D.d4School, 'PHONE', 'ASSIGNED', 'STAGE'],
    bands: [
      { id: 'contract', name: N.contract, color: K.contract, keys: ['SIGNED', 'CONTRACT_NO', D.d4Fee] },
      { id: 'schools', name: N.schools, color: K.schools, keys: [D.d4School, D.year, D.season, D.d4Scholar] },
      { id: 'contact', name: N.contact, color: K.contact, keys: ['PHONE', PARENT_PHONE], more: [D.d4Grad, D.d4Work, D.source] },
      { id: 'staff', name: N.staff, color: K.staff, keys: ['ASSIGNED', 'STAGE', 'COMMENTS'] },
    ] }),
  tab({ id: 'd4-t-schools', icon: 'school', name: N.schools, dataset: '1042', closed: true, month: 'CREATED', strike: ['DT1042_19:FAIL'],
    filters: [PIPE('1042:19')], groupBy: D4.shift, sort: { key: 'NAME', dir: 1 }, labels: d4Labels, columns: [D4.school, 'STAGE', D4.online, D4.result],
    bands: [
      { id: 'schools', name: N.schools, color: K.schools, keys: [D4.school, D4.program], more: [D4.scholarship] },
      { id: 'apply', name: N.apply, color: K.study, keys: [D4.online, D4.interview, D4.result, D4.levelTest] },
      { id: 'docs', name: N.contract, color: K.contract, keys: [D4.property, D4.dorm] },
      { id: 'staff', name: N.staff, color: K.staff, keys: ['STAGE', 'ASSIGNED', 'PHONE'] },
    ] }),
  translateTab('d4-t-translate', [
    { id: 'schools', name: N.schools, color: K.schools, keys: [D.d4School] }, { id: 'contact', name: N.contact, color: K.contact, keys: ['ASSIGNED', 'PHONE'] },
  ]),
  tab({ id: 'd4-t-visa', icon: 'stamp', name: N.visa, dataset: '1042', closed: true, strike: ['DT1042_21:UC_8LXOR3', 'DT1042_21:FAIL'],
    filters: [PIPE('1042:21')], sort: { key: 'STAGE', dir: 1 }, labels: d4Labels, columns: [D4.school, 'STAGE', D4.visaDocs, D4.visaResult],
    bands: [
      { id: 'schools', name: N.schools, color: K.schools, keys: [D4.school, D4.shift] },
      { id: 'visa', name: N.visa, color: K.visa, keys: [D4.visaType, D4.visaDocs, D4.visaApplied, D4.visaResult] },
      { id: 'money', name: N.money, color: K.money, keys: [D4.agencyPaid, D4.property] },
      { id: 'staff', name: N.staff, color: K.staff, keys: ['STAGE', 'ASSIGNED', 'PHONE'] },
    ] }),
  tab({ id: 'd4-t-flight', icon: 'plane-landing', name: l('Нислэг, ирэлт', 'Flights and arrival', '출국·도착'), dataset: '1042', closed: true, month: D4.flight, strike: ['DT1042_41:FAIL'],
    filters: [PIPE('1042:41')], sort: { key: D4.flight, dir: 1 }, labels: d4Labels, columns: [D4.flight, D4.school, D4.pickup, 'PHONE'],
    bands: [
      { id: 'flight', name: N.flight, color: K.study, keys: [D4.flight, D4.flightNo, D4.pickup, D4.school] },
      { id: 'arrive', name: N.arrive, color: K.schools, keys: [D4.border, D4.dormDate, D4.sim, D4.classStart] },
      { id: 'staff', name: N.staff, color: K.staff, keys: ['STAGE', 'ASSIGNED', 'PHONE'] },
    ] }),
  tab({ id: 'd4-t-fees', icon: 'wallet', name: NAME_FEES, dataset: '2', closed: true, month: 'SIGNED',
    filters: [CONTRACT, STAGE('C5:PREPAYMENT_INVOICE', 'C5:WON')], sort: { key: 'OWED', dir: -1 }, columns: ['OPPORTUNITY', 'OWED', D.d4Fee, 'ASSIGNED'],
    bands: [
      { id: 'contract', name: N.contract, color: K.contract, keys: ['SIGNED', 'CONTRACT_NO', D.d4School] },
      { id: 'money', name: N.money, color: K.money, keys: [D.d4Fee, 'OPPORTUNITY'] },
      bandLeft, bandPaid,
      { id: 'staff', name: N.staff, color: K.staff, keys: ['ASSIGNED', 'PHONE', 'STAGE', 'COMMENTS'] },
    ] }),
  tab({ id: 'd4-t-lost', icon: 'file-warning', name: l('Больсон, хойшилсон', 'Stopped or postponed', '중단·보류'), dataset: '2', closed: true, month: 'CREATED',
    filters: [STAGE('C5:UC_LE4YAI', 'C5:LOSE', 'C5:UC_41CK1S')], sort: { key: 'UPDATED', dir: -1 }, columns: ['CREATED', 'STAGE', D.reason, 'ASSIGNED'],
    labels: { ...DL, CREATED: L_SIGNED },
    bands: [
      { id: 'contract', name: N.contract, color: K.contract, keys: ['CREATED', 'STAGE', D.d4School] },
      { id: 'why', name: N.why, color: K.visa, keys: [D.reason, D.again, 'COMMENTS'] },
      { id: 'staff', name: N.staff, color: K.staff, keys: ['ASSIGNED', 'PHONE'] },
    ] }),
];

export const SHEET_TABS: Record<string, SheetTab[]> = { d2kr, d2mn, d4mn };
