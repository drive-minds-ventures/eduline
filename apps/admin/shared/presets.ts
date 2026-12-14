// Ready-made spreadsheet views per team. Each is a dataset (what rows), filters, columns and a sort.
// People can change any of them on screen and save their own copy; edit this file to change the defaults for everyone.

export type Op = 'is' | 'isNot' | 'empty' | 'notEmpty' | 'contains' | 'gte' | 'lte' | 'before' | 'after' | 'withinDays' | 'olderThan' | 'on' | 'next'
  /** In a calendar month: value 0 is this month, -1 last month (used by the sheet's quick filters) */
  | 'inMonth';

/** field: STAGE | ASSIGNED | DAYS_IN_STAGE | UPDATED | CREATED | TITLE | PHONE | OPPORTUNITY | COMMENTS | UF_… | PARENT.UF_… | PARENT.STAGE
 *  | CONTACT.LAST_NAME | CONTACT.NAME | CONTACT.BIRTHDATE | CONTACT.UF_… (the student's own fields) */
export interface Cond {
  field: string; op: Op; value?: unknown;
  /** Which panel item put it there: a preset id, "stages" for picked stages, "quick" for the quick filters. Empty for filters added by hand. */
  from?: string;
}

export interface SheetConfig {
  /** "<entityTypeId>" for the team's editable pipelines of that type, "<entityTypeId>:ro" for its read-only ones */
  dataset: string;
  filters: Cond[];
  columns: string[];
  /** Columns of the full view (many columns, like the teams' spreadsheets). Empty: made from the journey's fields. */
  wide?: string[];
  /** Saved column widths in pixels */
  widths?: Record<string, number>;
  sort?: { key: string; dir: 1 | -1 };
  groupBy?: string;
  closed?: boolean;
  /** Closed rows were switched on with the toolbar's button, so they stay when a filter that needed them comes off */
  closedByHand?: boolean;
  /** The summary (Нэгтгэл): count or sum rows by one field, optionally split by a second. OUTCOME = open / won / lost. */
  pivot?: { rows: string; cols?: string; sum?: string };
}

export type L = { mn: string; en: string; ko: string };

export interface Preset extends SheetConfig {
  /** Open in this view: the summary for reports */
  view?: 'summary';
  id: string;
  name: L;
  icon: string; // lucide icon name, see web/components/icons.ts
}

const me: Cond = { field: 'ASSIGNED', op: 'is', value: ['me'] };
const stage = (...ids: string[]): Cond => ({ field: 'STAGE', op: 'is', value: ids });
const l = (mn: string, en: string, ko: string): L => ({ mn, en, ko });

// Field codes used below
const F = {
  krDiscount: 'UF_CRM_1795152770637',     // Хөнгөлөлт % (Урамшуулал); replaces "Бүртгэлийн хураамжийн төрөл KR"
  feePaidDate: 'UF_CRM_1789181770267',    // Бүртгэлийн хураамж төлсөн өдөр
  contractOk: 'UF_CRM_1795160621745',     // Гэрээ баталгаажсан эсэх
  contractSchools: 'UF_CRM_1795359989',   // Гэрээний сургуулиуд
  d2FeeType: 'UF_CRM_1789377157591',      // Д2 - Бүртгэлийн хураамжийн төрөл
  d4FeeType: 'UF_CRM_1787840057199',      // Бүртгэлийн хураамжийн төрөл
  krSchool: 'UF_CRM_13_1786430297',       // Сонгосон сургууль (kr item)
  krProgram: 'UF_CRM_13_1788612651',      // Элсэн орох хөтөлбөр
  krOnlineLink: 'UF_CRM_13_1786430429',   // Онлайн бүртгэлийн линк
  krOnlineDone: 'UF_CRM_13_1791991270094',// ⭐ Онлайн бүртгэл хийгдсэн эсэх
  krInterview: 'UF_CRM_13_1792002447043', // ⭐ Ярилцлаганд орсон эсэх
  krResult: 'UF_CRM_13_1791991306425',    // ⭐ Сургуулийн хариу
  krTuitionPaid: 'UF_CRM_13_1792000384759', // ⭐ Сургалтын төлбөр төлсөн эсэх
  krDocsMn: 'UF_CRM_13_1791989650478',    // ⭐ Монголоос бүрдүүлэх материал ирсэн
  krDocsKr: 'UF_CRM_13_1791989696842',    // ⭐ Солонгосоос бүрдүүлэх материал бүрэн болсон
  krMnSent: 'UF_CRM_13_MN_DOCS_SENT',     // Монголоос материал илгээсэн огноо (pipeline 33's robot writes it on the 27 item)
  krRecontactDate: 'UF_CRM_RECONTACT_DATE',   // Эргэн холбогдох огноо
  krRecontactReason: 'UF_CRM_RECONTACT_REASON', // Эргэн холбогдох шалтгаан
  // Language scores and grades on the deal (the director's "TOPIK / IELTS tracking")
  topik: 'UF_CRM_1795355454',             // TOPIK түвшин
  ielts: 'UF_CRM_1795355675',             // IELTS оноо
  toefl: 'UF_CRM_1795355714',             // TOEFL оноо
  otherScore: 'UF_CRM_1795355741',        // Бусад хэлний оноо
  gpa: 'UF_CRM_1785636985',               // Хамгийн сүүлд сургууль төгссөн сургуулийн голч дүн
  // D4 terms, schools and life after arrival
  d4Season: 'UF_CRM_9_1787546688',        // Элсэлтийн улирал
  d4School: 'UF_CRM_9_1787655637',        // Сонгосон сургууль
  d4Pickup: 'UF_CRM_9_1788082718',        // Тосох үйлчилгээнд хамрагдах эсэх
  d4Flight: 'UF_CRM_9_1788082672',        // Нислэгийн өдөр цаг
  d4Border: 'UF_CRM_9_1789396743932',     // Хилээр нэвтрэх өдөр
  d4DormDate: 'UF_CRM_9_1789396708088',   // Дотуур байранд орох өдөр
  d4DormReg: 'UF_CRM_9_1790869036126',    // ⭐ Дотуур байрны бүртгэл
  d4Sim: 'UF_CRM_9_1790891565250',        // СИМ КАРТ АВАХ ЭСЭХ
  d4ClassStart: 'UF_CRM_9_1789396756712', // Хичээл эхлэх өдөр
  // Сургалт
  suScore: 'UF_CRM_7_1788427438024',      // Авсан шалгалтын оноо
};

const BASE = ['PHONE', 'STAGE', 'DAYS_IN_STAGE'];

export const PRESETS: Record<string, Preset[]> = {
  d2kr: [
    { id: 'kr-mine', icon: 'users', name: l('Миний сурагчид', 'My students', '내 학생'), dataset: '2', filters: [me], columns: [...BASE, F.krDiscount, F.contractSchools, 'UPDATED'] },
    { id: 'kr-unpaid', icon: 'wallet', name: l('Хураамж төлөөгүй', 'Fee not paid', '수수료 미납'), dataset: '2', filters: [me, stage('C9:EXECUTING', 'C9:PREPAYMENT_INVOICE'), { field: F.feePaidDate, op: 'empty' }], columns: [...BASE, F.krDiscount, F.contractOk, 'OPPORTUNITY'], sort: { key: 'DAYS_IN_STAGE', dir: -1 } },
    { id: 'kr-online', icon: 'globe', name: l('Онлайн бүртгэл дуусаагүй', 'Online application not done', '온라인 접수 미완료'), dataset: '1050', filters: [me, stage('DT1050_27:NEW', 'DT1050_27:UC_LCDFHV', 'DT1050_27:PREPARATION')], columns: [F.krSchool, F.krProgram, 'STAGE', F.krOnlineDone, F.krOnlineLink, 'DAYS_IN_STAGE'], groupBy: F.krSchool },
    { id: 'kr-interview', icon: 'mic', name: l('Ярилцлага, шалгалт', 'Interviews and exams', '면접·시험'), dataset: '1050', filters: [me, stage('DT1050_27:CLIENT', 'DT1050_27:UC_O5ALGL')], columns: [F.krSchool, F.krProgram, 'STAGE', 'PHONE', F.krInterview, 'DAYS_IN_STAGE'] },
    { id: 'kr-waiting', icon: 'hourglass', name: l('Хариу хүлээж буй', 'Waiting for results', '결과 대기'), dataset: '1050', filters: [me, stage('DT1050_27:UC_658QFR')], columns: [F.krSchool, F.krProgram, F.krResult, 'DAYS_IN_STAGE'], sort: { key: 'DAYS_IN_STAGE', dir: -1 } },
    { id: 'kr-admitted', icon: 'graduation-cap', name: l('Тэнцсэн', 'Admitted', '합격'), dataset: '1050', filters: [me, stage('DT1050_27:UC_ME3XE2', 'DT1050_27:SUCCESS')], columns: [F.krSchool, F.krProgram, 'STAGE', F.krTuitionPaid], closed: true },
    // The school items still collecting documents. (Pipeline 33's items belong to user 53 in Mongolia, so they never
    // show in a Seoul consultant's own list; "Монголоос материал илгээсэн огноо" on the 27 item stands in for them.)
    { id: 'kr-docs', icon: 'file-warning', name: l('Материал дутуу', 'Documents missing', '서류 미비'), dataset: '1050', filters: [me, stage('DT1050_27:NEW'), { field: F.krDocsKr, op: 'empty' }], columns: [F.krSchool, 'STAGE', F.krMnSent, F.krDocsMn, F.krDocsKr, 'DAYS_IN_STAGE'] },
    { id: 'kr-later', icon: 'phone-forwarded', name: l('Эргэн холбогдох', 'Contact again', '추후 연락'), dataset: '2', closed: true, filters: [me, stage('C9:LOSE')], columns: [F.krRecontactDate, F.krRecontactReason, 'PHONE', 'DAYS_IN_STAGE'], sort: { key: F.krRecontactDate, dir: 1 } },
    { id: 'kr-mnsent', icon: 'package-check', name: l('Монголоос материал ирсэн', 'Documents sent from Mongolia', '몽골 서류 발송됨'), dataset: '1050', filters: [me, { field: F.krMnSent, op: 'notEmpty' }], columns: [F.krSchool, F.krMnSent, 'STAGE', F.krDocsKr], sort: { key: F.krMnSent, dir: -1 } },
    { id: 'kr-stale', icon: 'alarm-clock', name: l('7+ хоног зогссон', 'Stuck 7+ days', '7일 이상 정체'), dataset: '2', filters: [me, { field: 'DAYS_IN_STAGE', op: 'gte', value: 7 }], columns: [...BASE, 'UPDATED'], sort: { key: 'DAYS_IN_STAGE', dir: -1 } },
    { id: 'kr-lang', icon: 'languages', name: l('Хэлний оноо, голч', 'Language scores and grades', '어학 성적·학점'), dataset: '2', filters: [me], columns: [F.topik, F.ielts, F.toefl, F.otherScore, F.gpa, 'STAGE'], sort: { key: F.topik, dir: -1 } },
    { id: 'kr-mnform', icon: 'eye', name: l('Монгол форм бөглөсөн', 'Filled the Mongolian form', '몽골 양식 작성'), dataset: '2:ro', filters: [{ field: 'PIPELINE', op: 'is', value: ['2:7', '2:5'] }], columns: ['PIPELINE', ...BASE, 'CREATED'], sort: { key: 'CREATED', dir: -1 } },
  ],
  d2mn: [
    { id: 'mn-mine', icon: 'users', name: l('Миний сурагчид', 'My students', '내 학생'), dataset: '2', filters: [me], columns: [...BASE, F.d2FeeType, 'UPDATED'] },
    { id: 'mn-unpaid', icon: 'wallet', name: l('Хураамж төлөөгүй', 'Fee not paid', '수수료 미납'), dataset: '2', filters: [me, stage('C7:PREPAYMENT_INVOICE', 'C7:EXECUTING')], columns: [...BASE, F.d2FeeType, 'OPPORTUNITY'], sort: { key: 'DAYS_IN_STAGE', dir: -1 } },
    { id: 'mn-online', icon: 'globe', name: l('Онлайн бүртгэл', 'Online applications', '온라인 접수'), dataset: '1046', filters: [me, stage('DT1046_25:UC_DGBEVJ', 'DT1046_25:PREPARATION', 'DT1046_25:UC_67QD00')], columns: ['STAGE', 'PHONE', 'DAYS_IN_STAGE'] },
    { id: 'mn-interview', icon: 'mic', name: l('Ярилцлага', 'Interviews', '면접'), dataset: '1046', filters: [me, stage('DT1046_25:CLIENT')], columns: ['STAGE', 'PHONE', 'DAYS_IN_STAGE'] },
    { id: 'mn-waiting', icon: 'hourglass', name: l('Хариу хүлээж буй', 'Waiting for results', '결과 대기'), dataset: '1046', filters: [me, stage('DT1046_25:UC_EP0QW9')], columns: ['STAGE', 'PHONE', 'DAYS_IN_STAGE'], sort: { key: 'DAYS_IN_STAGE', dir: -1 } },
    { id: 'mn-tuition', icon: 'banknote', name: l('Сургалтын төлбөр', 'Tuition', '등록금'), dataset: '1046', filters: [me, stage('DT1046_25:UC_N5RWDO', 'DT1046_25:UC_BKCXGD')], columns: ['STAGE', 'PHONE', 'DAYS_IN_STAGE'] },
    { id: 'mn-visa', icon: 'stamp', name: l('Виз', 'Visa', '비자'), dataset: '1046', filters: [me, stage('DT1046_31:NEW', 'DT1046_31:UC_N7DNTQ', 'DT1046_31:PREPARATION', 'DT1046_31:UC_1U747V')], columns: ['STAGE', 'PHONE', 'DAYS_IN_STAGE'] },
    { id: 'mn-lang', icon: 'languages', name: l('Хэлний оноо, голч', 'Language scores and grades', '어학 성적·학점'), dataset: '2', filters: [me], columns: [F.topik, F.ielts, F.toefl, F.otherScore, F.gpa, 'STAGE'], sort: { key: F.topik, dir: -1 } },
    { id: 'mn-stale', icon: 'alarm-clock', name: l('7+ хоног зогссон', 'Stuck 7+ days', '7일 이상 정체'), dataset: '2', filters: [me, { field: 'DAYS_IN_STAGE', op: 'gte', value: 7 }], columns: [...BASE, 'UPDATED'], sort: { key: 'DAYS_IN_STAGE', dir: -1 } },
  ],
  d4mn: [
    { id: 'd4-mine', icon: 'users', name: l('Миний сурагчид', 'My students', '내 학생'), dataset: '2', filters: [me], columns: [...BASE, F.d4FeeType, 'UPDATED'] },
    { id: 'd4-unpaid', icon: 'wallet', name: l('Хураамж төлөөгүй', 'Fee not paid', '수수료 미납'), dataset: '2', filters: [me, stage('C5:PREPARATION', 'C5:PREPAYMENT_INVOICE')], columns: [...BASE, F.d4FeeType, 'OPPORTUNITY'], sort: { key: 'DAYS_IN_STAGE', dir: -1 } },
    { id: 'd4-online', icon: 'globe', name: l('Сургуулийн онлайн бүртгэл', 'School online applications', '학교 온라인 접수'), dataset: '1042', filters: [me, stage('DT1042_19:UC_RSS1BZ', 'DT1042_19:PREPARATION')], columns: ['STAGE', 'PHONE', 'DAYS_IN_STAGE'] },
    { id: 'd4-interview', icon: 'mic', name: l('Ярилцлага ба хариу', 'Interviews and results', '면접·결과'), dataset: '1042', filters: [me, stage('DT1042_19:CLIENT', 'DT1042_19:UC_T9JOE9')], columns: ['STAGE', 'PHONE', 'DAYS_IN_STAGE'] },
    { id: 'd4-tuition', icon: 'banknote', name: l('Сургалт, байрны төлбөр', 'Tuition and dorm fees', '등록금·기숙사비'), dataset: '1042', filters: [me, stage('DT1042_19:UC_SA20MK', 'DT1042_19:UC_C8L9ZE')], columns: ['STAGE', 'PHONE', 'DAYS_IN_STAGE'] },
    { id: 'd4-visa', icon: 'stamp', name: l('Виз', 'Visa', '비자'), dataset: '1042', filters: [me, stage('DT1042_21:NEW', 'DT1042_21:UC_41LF8J', 'DT1042_21:CLIENT', 'DT1042_21:PREPARATION', 'DT1042_21:UC_DKSYXZ', 'DT1042_21:UC_PPYECO')], columns: ['STAGE', 'PHONE', 'DAYS_IN_STAGE'] },
    { id: 'd4-flight', icon: 'plane', name: l('Нислэг, ирэлт', 'Flights and arrival', '출국·도착'), dataset: '1042', filters: [me, stage('DT1042_41:PREPARATION', 'DT1042_41:UC_605N4R', 'DT1042_41:CLIENT', 'DT1042_41:NEW')], columns: ['STAGE', 'PHONE', 'DAYS_IN_STAGE'] },
    // After landing: pick-up, dorm, SIM card and first class, for those flying soon and in their first term
    { id: 'd4-arrival', icon: 'plane-landing', name: l('Ирсний дараах хяналт', 'After arrival', '입국 후 관리'), dataset: '1042',
      filters: [me, stage('DT1042_41:PREPARATION', 'DT1042_41:UC_605N4R', 'DT1042_41:CLIENT', 'DT1042_41:NEW', 'DT1042_43:NEW')],
      columns: ['STAGE', F.d4Flight, F.d4Pickup, F.d4DormDate, F.d4DormReg, F.d4Sim, F.d4ClassStart], sort: { key: F.d4Flight, dir: 1 } },
    // How many students each school gets per term (the director's "term allocation")
    { id: 'd4-terms', icon: 'calendar-range', name: l('Улирал, сургуулиар', 'By term and school', '학기·학교별'), dataset: '1042', view: 'summary',
      filters: [{ field: 'PIPELINE', op: 'is', value: ['1042:19', '1042:21', '1042:41'] }], columns: ['STAGE', F.d4School, F.d4Season, 'ASSIGNED'],
      groupBy: F.d4Season, pivot: { rows: F.d4School, cols: F.d4Season } },
    { id: 'd4-stale', icon: 'alarm-clock', name: l('7+ хоног зогссон', 'Stuck 7+ days', '7일 이상 정체'), dataset: '2', filters: [me, { field: 'DAYS_IN_STAGE', op: 'gte', value: 7 }], columns: [...BASE, 'UPDATED'], sort: { key: 'DAYS_IN_STAGE', dir: -1 } },
  ],
  surgalt: [
    { id: 'su-mine', icon: 'users', name: l('Миний сурагчид', 'My students', '내 학생'), dataset: '2', filters: [me], columns: [...BASE, 'UPDATED'] },
    { id: 'su-new', icon: 'sparkles', name: l('Шинэ элсэлт', 'New enrolments', '신규 등록'), dataset: '2', filters: [stage('C3:NEW')], columns: [...BASE, 'ASSIGNED', 'CREATED'], sort: { key: 'CREATED', dir: -1 } },
    { id: 'su-invoice', icon: 'wallet', name: l('Төлбөр нэхэмжлэх', 'To invoice', '청구 대상'), dataset: '2', filters: [stage('C3:UC_OQQN2T')], columns: [...BASE, 'ASSIGNED', 'OPPORTUNITY'] },
    // Learners from level 3 up with an exam score: candidates to hand over to D4 / D2 for study abroad
    { id: 'su-abroad', icon: 'graduation-cap', name: l('Гадаадад суралцах боломжтой', 'Ready for study abroad', '유학 전환 대상'), dataset: '1038',
      filters: [{ field: 'PIPELINE', op: 'is', value: ['1038:49', '1038:51', '1038:53', '1038:55'] }, { field: F.suScore, op: 'notEmpty' }],
      columns: [F.suScore, 'STAGE', 'PHONE', 'ASSIGNED'], sort: { key: F.suScore, dir: -1 } },
    { id: 'su-classes', icon: 'school', name: l('Элсэлт явагдаж буй анги', 'Classes enrolling', '모집 중인 반'), dataset: '1062', filters: [stage('DT1062_59:UC_EX0C6B', 'DT1062_59:NEW')], columns: ['STAGE', 'CREATED'] },
  ],
  cc: [
    { id: 'cc-new', icon: 'inbox', name: l('Шинэ хүсэлт', 'New requests', '새 문의'), dataset: '2', filters: [stage('C1:NEW', 'C1:PREPARATION')], columns: [...BASE, 'ASSIGNED', 'CREATED'], sort: { key: 'CREATED', dir: -1 } },
    { id: 'cc-waiting', icon: 'hourglass', name: l('Хүлээлгэ, тодруулга', 'Waiting and follow-up', '대기·확인'), dataset: '2', filters: [stage('C1:PREPAYMENT_INVOICE', 'C1:EXECUTING')], columns: [...BASE, 'ASSIGNED'] },
    { id: 'cc-mine', icon: 'users', name: l('Надад оноогдсон', 'Assigned to me', '내 담당'), dataset: '2', filters: [me], columns: [...BASE, 'CREATED'] },
  ],
};

/** Queue teams get one view per stage group plus "waiting longest", built from their scopes on screen. */
export const QUEUE_TEAMS = ['acc_mn', 'acc_kr', 'docs', 'fr', 'deposit', 'mgmt', 'kt'];

// =====================================================================================
// Lists to hand to someone else: an embassy, a university, the Seoul team, the accountant.
// Each one is a full view (many columns), usually grouped, ready to download as Excel or paste into a spreadsheet.
// =====================================================================================
const C = {
  surname: 'CONTACT.LAST_NAME', given: 'CONTACT.NAME', birth: 'CONTACT.BIRTHDATE',
  sex: 'CONTACT.UF_CRM_1788404690', passport: 'CONTACT.UF_CRM_1779882735', // passport only reaches teams allowed identity data
};
const PIPE = (...ids: string[]): Cond => ({ field: 'PIPELINE', op: 'is', value: ids });
const D4 = {
  shift: 'UF_CRM_9_1788697631068', scholarship: 'UF_CRM_9_1788694453', school: 'UF_CRM_9_1787655637', program: 'UF_CRM_9_1787546589',
  dorm: 'UF_CRM_9_1787546916', levelTest: 'UF_CRM_9_1787845538613', online: 'UF_CRM_9_1790853128642', result: 'UF_CRM_9_1788694781584',
  agencyPaid: 'UF_CRM_9_1790883872247', property: 'UF_CRM_9_1788077676', visaDocs: 'UF_CRM_9_1790878221624', visaApplied: 'UF_CRM_9_1790884563395',
  visaResult: 'UF_CRM_9_1790878470090', visaType: 'UF_CRM_9_1789662424167', flight: 'UF_CRM_9_1788082672', flightNo: 'UF_CRM_9_1788082690',
  pickup: 'UF_CRM_9_1788082718', border: 'UF_CRM_9_1789396743932', dormDate: 'UF_CRM_9_1789396708088', sim: 'UF_CRM_9_1790891565250',
  wentKorea: 'UF_CRM_9_1790891881935', classStart: 'UF_CRM_9_1789396756712',
};
const KR = {
  school: 'UF_CRM_13_1786430297', program: 'UF_CRM_13_1788612651', major: 'UF_CRM_13_1789723148', lang: 'UF_CRM_13_1795353709',
  score: 'UF_CRM_13_1786430284', year: 'UF_CRM_13_1788959711', season: 'UF_CRM_13_1786430257', online: 'UF_CRM_13_1791991270094',
  interview: 'UF_CRM_13_1792002447043', result: 'UF_CRM_13_1791991306425', sentFromMn: 'UF_CRM_13_1789177741402',
  docsMn: 'UF_CRM_13_1791989650478', docsKr: 'UF_CRM_13_1791989696842', apostille: 'UF_CRM_13_1785669213',
};
const DEAL = {
  contractType: 'UF_CRM_1790518341559', school1: 'UF_CRM_1785406192', school2: 'UF_CRM_1785639619', school3: 'UF_CRM_1785639651',
  program: 'UF_CRM_1785657202', topik: 'UF_CRM_1795355454', score: 'UF_CRM_1785636278', langSchool: 'UF_CRM_1779951046',
  langLevel: 'UF_CRM_1779951119', agency: 'UF_CRM_1779951164', contractOk: 'UF_CRM_1795160621745',
};
const MN = {
  school: 'UF_CRM_11_1785406270', program: 'UF_CRM_11_1788612375', major: 'UF_CRM_11_1789723086', docsDone: 'UF_CRM_11_1792007956428',
  online: 'UF_CRM_11_1792007986355', interview: 'UF_CRM_11_1792008011254', sent: 'UF_CRM_11_1792008430332', sentDate: 'UF_CRM_11_1792008453819',
  passed: 'UF_CRM_11_1788692381632', visaType: 'UF_CRM_11_1792015721520', visaDocs: 'UF_CRM_11_1792016893294', ticket: 'UF_CRM_11_1792016967010',
  visaOk: 'UF_CRM_11_1792017834774', visaDate: 'UF_CRM_11_1792214877851',
};
const list = (p: Omit<Preset, 'wide'> & { wide: string[] }): Preset => p;

/** A quarter of deals, closed ones included, by consultant: how many came in, signed, and what they paid. */
const quarterly = (id: string): Preset => list({
  id: `${id}-quarter`, icon: 'bar-chart-3', name: l('Улирлын тайлан (90 хоног)', 'Quarterly report (90 days)', '분기 보고서 (90일)'), dataset: '2', closed: true,
  filters: [{ field: 'CREATED', op: 'withinDays', value: 90 }], groupBy: 'ASSIGNED', sort: { key: 'CREATED', dir: 1 },
  view: 'summary', pivot: { rows: 'ASSIGNED', cols: 'OUTCOME' },
  columns: ['STAGE', 'CREATED', 'OPPORTUNITY'],
  wide: ['CREATED', 'STAGE', 'ASSIGNED', DEAL.contractType, DEAL.contractOk, F.feePaidDate, 'OPPORTUNITY', F.krDiscount, 'PHONE'],
});

export const LISTS: Record<string, Preset[]> = {
  d4mn: [
    list({ id: 'd4-l-intake', icon: 'clipboard-list', name: l('Элсэлтийн жагсаалт (ээлжээр)', 'Intake list (by term)', '입학 명단 (기수별)'), dataset: '1042',
      filters: [PIPE('1042:19', '1042:21', '1042:41')], groupBy: D4.shift, columns: ['STAGE', D4.school, D4.online, D4.result],
      wide: ['ASSIGNED', 'STAGE', C.surname, C.given, C.sex, C.birth, C.passport, D4.shift, D4.scholarship, D4.program, D4.school, D4.dorm, D4.levelTest,
        D4.online, D4.result, D4.agencyPaid, D4.property, D4.visaDocs, D4.visaResult, D4.flight, D4.pickup, D4.wentKorea] }),
    list({ id: 'd4-l-embassy', icon: 'landmark', name: l('Элчин сайдын яаманд (виз)', 'For the embassy (visa)', '대사관 제출 (비자)'), dataset: '1042',
      filters: [PIPE('1042:21')], sort: { key: C.surname, dir: 1 }, columns: [C.surname, C.given, C.passport, D4.school],
      wide: [C.surname, C.given, C.sex, C.birth, C.passport, D4.school, D4.program, D4.shift, D4.visaType, D4.visaDocs, D4.visaApplied, D4.visaResult, 'STAGE'] }),
    list({ id: 'd4-l-pickup', icon: 'plane-landing', name: l('Солонгост ирэх (тосох үйлчилгээ)', 'Arriving in Korea (pick-up)', '한국 도착 (픽업)'), dataset: '1042',
      filters: [{ field: D4.flight, op: 'next', value: 30 }], groupBy: D4.flight, sort: { key: D4.flight, dir: 1 }, columns: [D4.flight, D4.flightNo, D4.pickup, D4.school],
      wide: [C.surname, C.given, C.sex, 'PHONE', D4.school, D4.shift, D4.flight, D4.flightNo, D4.pickup, D4.border, D4.dormDate, D4.classStart, D4.sim, 'ASSIGNED'] }),
    quarterly('d4'),
  ],
  d2kr: [
    list({ id: 'kr-l-register', icon: 'clipboard-list', name: l('Гэрээний бүртгэл', 'Contract register', '계약 등록부'), dataset: '2', closed: true,
      filters: [], sort: { key: 'CREATED', dir: 1 }, columns: ['CREATED', DEAL.contractType, DEAL.school1, 'ASSIGNED'],
      wide: ['CREATED', DEAL.contractType, C.surname, C.given, DEAL.school1, DEAL.school2, DEAL.school3, DEAL.program, DEAL.topik, DEAL.score,
        DEAL.langSchool, DEAL.langLevel, 'PHONE', DEAL.agency, 'ASSIGNED', F.krDiscount, DEAL.contractOk, F.feePaidDate, 'STAGE', 'COMMENTS'] }),
    list({ id: 'kr-l-university', icon: 'school', name: l('Их сургуульд илгээх жагсаалт', 'List for universities', '대학 제출 명단'), dataset: '1050',
      filters: [PIPE('1050:27')], groupBy: KR.school, columns: [KR.school, KR.program, KR.online, KR.result],
      wide: [C.surname, C.given, C.sex, C.birth, C.passport, KR.school, KR.program, KR.major, KR.lang, KR.score, KR.year, KR.season, KR.online, KR.interview, KR.result, 'PHONE', 'ASSIGNED'] }),
    list({ id: 'kr-l-docs', icon: 'package', name: l('Материал Солонгос руу илгээх', 'Documents to send to Korea', '한국 서류 발송'), dataset: '1050',
      filters: [PIPE('1050:33')], groupBy: 'STAGE', columns: ['STAGE', KR.docsMn, KR.sentFromMn],
      wide: [C.surname, C.given, KR.school, 'STAGE', KR.docsMn, KR.apostille, KR.sentFromMn, KR.docsKr, 'ASSIGNED', 'DAYS_IN_STAGE'] }),
    quarterly('kr'),
  ],
  d2mn: [
    list({ id: 'mn-l-university', icon: 'school', name: l('Их сургуульд илгээх жагсаалт', 'List for universities', '대학 제출 명단'), dataset: '1046',
      filters: [PIPE('1046:25')], groupBy: MN.school, columns: [MN.school, MN.program, MN.online, MN.passed],
      wide: [C.surname, C.given, C.sex, C.birth, C.passport, MN.school, MN.program, MN.major, MN.docsDone, MN.online, MN.interview, MN.sent, MN.sentDate, MN.passed, 'PHONE', 'ASSIGNED'] }),
    list({ id: 'mn-l-embassy', icon: 'landmark', name: l('Элчин сайдын яаманд (виз)', 'For the embassy (visa)', '대사관 제출 (비자)'), dataset: '1046',
      filters: [PIPE('1046:31')], sort: { key: C.surname, dir: 1 }, columns: [C.surname, C.given, C.passport, MN.school],
      wide: [C.surname, C.given, C.sex, C.birth, C.passport, MN.school, MN.program, MN.visaType, MN.visaDocs, MN.visaOk, MN.visaDate, MN.ticket, 'STAGE'] }),
    quarterly('mn'),
  ],
  surgalt: [quarterly('su')],
};
