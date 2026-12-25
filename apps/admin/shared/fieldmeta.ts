// What fields mean, beyond what Bitrix24 says: topics they belong to, university-choice slots, retired fields,
// and the intake most students are applying for. Used to group fields on screen and pick the easiest input.
import type { FieldDef } from './portal';

/** Fields being phased out carry "(ашиглалтаас гарах)" in their name. They are never shown. */
export const RETIRED = /ашиглалтаас\s*гарах/i;
export const isRetired = (label?: string) => RETIRED.test(label || '');

/** Fields nobody should fill in any more, recognised by their list entries:
 *  "Бүртгэлийн хураамжийн төрөл KR" (Төлбөртэй / Үнэгүй / Урамшуулал) was replaced by "Хөнгөлөлт % (Урамшуулал)". */
export const HIDDEN_ITEM_SETS: RegExp[][] = [[/^төлбөртэй$/, /^үнэгүй$/, /^урамшуулал(тай)?$/]];

/** Bookkeeping for Bitrix24 robots, never for people: "Сургууль N item үүссэн" (UF_CRM_AUTO_SLOTn_ITEMS) says the
 *  БАТАЛГААЖСАН robot already created slot N's university items. The dashboard clears it with the slot. */
export const isRobotFlag = (label?: string) => ROBOT_LABELS.some((re) => re.test(label || ''));
/** Run-once guards and helper values the robots write for themselves (3 Dec 2026 export): "Автомат: …",
 *  "Ярилцлагын сануулга тохируулсан", "Сургуулийн нэр (имэйлд)", "Зуучлалын нэхэмжлэл илгээсэн", and the 4.1 marker
 *  "Хураамж нэмэгдсэн" that lets D4 deals reach the invoice. Changing them by hand would re-send or skip e-mails. */
export const ROBOT_LABELS = [/item\s*үүссэн/i, /^\s*автомат\s*:/i, /сануулга\s+тохируулсан/i, /\(имэйлд\)/i, /^\s*зуучлалын\s+нэхэмжлэл\s+илгээсэн\s*$/i, /^\s*хураамж\s+нэмэгдсэн\s*$/i];

/** Never shown, filtered on or asked for: retired fields, fields replaced by others, and robot bookkeeping. */
export function isHiddenField(def?: Pick<FieldDef, 'label' | 'items'>): boolean {
  if (!def) return false;
  if (isRetired(def.label) || isRobotFlag(def.label)) return true;
  const vals = (def.items || []).map((i) => i.value.trim().toLowerCase());
  return HIDDEN_ITEM_SETS.some((set) => vals.length === set.length && set.every((re) => vals.some((v) => re.test(v))));
}

const clean = (label: string) => label.replace(/[⭐❤️️★:]/gu, '').replace(/\s+/g, ' ').trim().toLowerCase();

export interface Topic { id: string; name: { mn: string; en: string; ko: string }; color: string; test?: RegExp }

// Order matters: the first topic whose pattern matches wins.
export const TOPICS: Topic[] = [
  { id: 'followup', color: '#ca8a04', name: { mn: 'Эргэн холбогдох', en: 'Contact again', ko: '추후 연락' }, test: /эргэн холбогдох/ },
  { id: 'choice', color: '#2563eb', name: { mn: 'Их сургуулийн сонголт', en: 'University choices', ko: '대학 선택' },
    test: /^сонгосон сургууль$|сургууль сонгох|\d \S+ мэргэжил|сонгосон мэргэжил|үндсэн ангийн мэргэжил|сургуулийн элсэх хэл|үндсэн ангийн (сонгосон |их )?сургууль|их сургуулийн мэдээлэл|d4 сонгосон сургууль|сонгосон эсэх|оюутны сонголт/ },
  { id: 'intake', color: '#4f46e5', name: { mn: 'Элсэлт', en: 'Intake', ko: '입학 시기' },
    test: /элсэлтийн он|элсэлтийн улирал|элсэн орох хөтөлбөр|элсэн орох хэл|хэлний сонголт/ },
  { id: 'profile', color: '#64748b', name: { mn: 'Сурагчийн тухай', en: 'About the student', ko: '학생 정보' },
    test: /хэрэглэгчийн төрөл|сурагчийн төрөл|ажил эрхлэлт|төгссөн|голч|бүртгүүлж буй хот|хаанаас бүртгүүлж|сонирхож буй|эх сурвалж|гар үүсэл|эцэг|асран хамгаалагч|виз мэдүүлж байсан|g1|зуучлуулсан|бүртгэх боломжгүй|^сургууль$|оюутны дугаар|сурч буй сургууль/ },
  { id: 'request', color: '#78716c', name: { mn: 'Хандалт', en: 'Enquiry', ko: '문의' }, test: /^(лавлагааны төрөл|хэлний бэлтгэл|үндсэн анги|сөүл салбар|сургалтын төв)$|гомдол|санлын/ },
  { id: 'language', color: '#7c3aed', name: { mn: 'Хэлний түвшин, оноо', en: 'Language level and scores', ko: '어학 수준·점수' },
    test: /topik|топик|ielts|toefl|хэлний оноо|онооны|хэлний бэлтгэл|лэвэл|левел|түвшин тогтоох|хэл сурсан|хэл сурч|суралцсан|хэлний шалгалт|сургалтын төвийн нэр|хэддүгээр түвшин|түвшнээс|номны нэр|хэлний оноогүй|сурч байгаа\/байсан|сурч байсан/ },
  { id: 'application', color: '#0891b2', name: { mn: 'Сургуулийн бүртгэл, хариу', en: 'Applications and results', ko: '지원·결과' },
    test: /онлайн бүртгэл|ярилцлаг|сургуулийн хариу|тэнцсэн|урилга|элсэн орсон|элсэн ороогүй|level test|calendar|сургуулийн нэр|сургуулийн хаяг|сургуулийн дугаар|university id|элсэлтийн материал/ },
  { id: 'property', color: '#ea580c', name: { mn: 'Үл хөдлөх барьцаа', en: 'Property guarantee', ko: '부동산 담보' },
    test: /үл хөдлөх|барьцаалуулагч|барьцаа хөрөнг|барьцааны зүйл|эд хөрөнг|өмчлөх эрх|улсын бүртгэлийн дугаар|байршил, хаяг|барьцаат/ },
  { id: 'dorm', color: '#db2777', name: { mn: 'Дотуур байр', en: 'Dormitory', ko: '기숙사' }, test: /дотуур байр/ },
  { id: 'payment', color: '#059669', name: { mn: 'Төлбөр', en: 'Payments', ko: '결제' },
    test: /(?<!хө)төлбөр|хураамж|хөнгөлөлт|данс|банк|тэтгэлэг|нэхэмжл/ },
  { id: 'contract', color: '#d97706', name: { mn: 'Гэрээ', en: 'Contract', ko: '계약' }, test: /гэрээ/ },
  { id: 'visa', color: '#e11d48', name: { mn: 'Виз, нислэг', en: 'Visa and travel', ko: '비자·출국' },
    test: /виз|visa|нислэг|онгоц|хилээр|тосох|сим карт|солонгос явсан/ },
  { id: 'semester', color: '#0284c7', name: { mn: 'Суралцаж буй байдал', en: 'Studies in Korea', ko: '재학 현황' },
    test: /улирлын|улиралд тэнцсэн|оюутны статус|суралцаж буй түвшин/ },
  { id: 'class', color: '#65a30d', name: { mn: 'Сургалтын анги', en: 'Classes', ko: '수업' },
    test: /анги|хичээл|сургалтын цаг|салбар|багш|ээлж|^код|суудал|тохирсон түвшин|давтамж/ },
  { id: 'documents', color: '#0d9488', name: { mn: 'Материал бүрдүүлэлт', en: 'Documents', ko: '서류' },
    test: /материал|шуудан|баримт|лавлагаа|пасспорт|үнэмлэх|сертификат/ },
];

export const OTHER_TOPIC: Topic = { id: 'other', color: '#94a3b8', name: { mn: 'Бусад', en: 'Other', ko: '기타' } };

export function topicOf(label: string, type?: string): Topic {
  const l = clean(label);
  // Document checklists are checkboxes named after the document
  if (type === 'boolean' && !/эсэх|байх|хамрагдах|нэмэгдсэн/.test(l)) return TOPICS.find((x) => x.id === 'documents')!;
  return TOPICS.find((x) => x.test?.test(l)) || OTHER_TOPIC;
}

export const topicById = (id: string) => TOPICS.find((x) => x.id === id) || OTHER_TOPIC;

// ---------- university choices: "Сонгосон сургууль" is the 1st choice; "2 дахь сургууль сонгох" the 2nd, and so on.
export interface Slot { n: number; part: 'school' | 'major' | 'lang' }

export function choiceSlot(label: string): Slot | null {
  const l = clean(label);
  if (/^сонгосон сургууль$/.test(l)) return { n: 1, part: 'school' };
  let m = /^(\d) (?:дахь|дэх|дэхь|дах) сургууль сонгох$/.exec(l);
  if (m) return { n: Number(m[1]), part: 'school' };
  m = /^(\d) (?:дэхь|дэх|дахь|дах) мэргэжил$/.exec(l);
  if (m) return { n: Number(m[1]), part: 'major' };
  m = /^(\d) (?:дэх|дахь|дэхь|дах) сургуулийн элсэх хэл$/.exec(l);
  if (m) return { n: Number(m[1]), part: 'lang' };
  return null;
}

// ---------- intake defaults
export const isIntakeYear = (label: string) => /^элсэлтийн он$/.test(clean(label));
export const isIntakeSeason = (label: string) => /^элсэлтийн улирал$/.test(clean(label));

/** Set this to pin the intake everyone is applying for, e.g. { year: '2027', season: 'Хавар' }. */
export const INTAKE_OVERRIDE: { year: string; season: string } | null = null;

/** Korean universities start in March (Хавар) and September (Намар). From September to February people apply
 *  for the coming spring; from March to August, for the coming autumn. */
export function defaultIntake(now = new Date()): { year: string; season: string } {
  if (INTAKE_OVERRIDE) return INTAKE_OVERRIDE;
  const m = now.getMonth() + 1;
  const y = now.getFullYear();
  if (m >= 9) return { year: String(y + 1), season: 'Хавар' };
  if (m <= 2) return { year: String(y), season: 'Хавар' };
  return { year: String(y), season: 'Намар' };
}

// ---------- options nobody should pick any more
/** Where a field is being filled in: its record type, its code and, when known, the pipeline (deal category). */
export interface FieldAt { et: number; code: string; category?: number }

/** Options staff should no longer pick in one field. The option stays in Bitrix24 and still reads on records that hold
 *  it (filters too); only the picker leaves it out. Without `categories` the rule holds in every pipeline; with them,
 *  only where the pipeline is known to be one of them, so an unknown pipeline keeps every option. */
interface PickRule { et: number; codes: string[]; categories?: number[]; keep?: RegExp; drop?: RegExp; why: string }
export const PICK_RULES: PickRule[] = [
  // D2 Mongolia feedback (Dec 2026): students no longer register in Erdenet
  { et: 2, codes: ['UF_CRM_1782214312'], drop: /^эрдэнэт$/, why: 'Бүртгүүлж буй хот: Эрдэнэт is no longer used' },
  // D2 Mongolia feedback (Dec 2026): Korean universities take students in spring and autumn only. The D4 language
  // institutes (deal pipeline 5, smart process 1042) keep all four intakes.
  { et: 2, codes: ['UF_CRM_1785654620'], categories: [7, 9], keep: /хавар|намар/, why: 'D2 intake season: spring or autumn' },
  { et: 1046, codes: ['UF_CRM_11_1785659504'], keep: /хавар|намар/, why: 'D2 MN intake season: spring or autumn' },
  { et: 1050, codes: ['UF_CRM_13_1786430257'], keep: /хавар|намар/, why: 'D2 KR intake season: spring or autumn' },
];

/** The options to offer in a picker: no empty lines (ОЮУТНЫ СТАТУС has one in Bitrix24), nor options a rule leaves out.
 *  The value the record already holds is always kept, and if a rule would leave nothing (the list was renamed in
 *  Bitrix24), every option is offered. */
export function pickable<O extends { id: string; value: string }>(all: O[] | undefined, at: FieldAt | undefined, current?: unknown): O[] | undefined {
  const held = new Set((Array.isArray(current) ? current : [current]).filter((v) => v !== null && v !== undefined && v !== '').map(String));
  const options = all?.every((o) => o.value.trim()) ? all : all?.filter((o) => o.value.trim() || held.has(o.id));
  if (!options || !at) return options;
  const rules = PICK_RULES.filter((r) => r.et === at.et && r.codes.includes(at.code)
    && (!r.categories || (at.category !== undefined && r.categories.includes(at.category))));
  if (!rules.length) return options;
  const label = (o: O) => o.value.replace(/\s+/g, ' ').trim().toLowerCase();
  const out = options.filter((o) => held.has(o.id) || rules.every((r) => (!r.keep || r.keep.test(label(o))) && (!r.drop || !r.drop.test(label(o)))));
  return out.some((o) => !held.has(o.id)) ? out : options;
}

/** Bitrix24 lists with only a few entries (year, season, program, admission language): shown as buttons. */
export const SHORT_LIST_IBLOCKS = [47, 49, 61, 63];

// ---------- which input fits a field best
export type Widget = 'buttons' | 'slider' | 'percent' | 'select' | 'chips' | 'native';

/** Buttons for yes/no and short lists, a slider for score scales (IELTS 4.0–9.0), a dropdown for long lists. */
export function widgetFor(def: FieldDef, options: { id: string; value: string }[] | undefined): Widget {
  if (def.type === 'boolean') return 'buttons';
  // "Хөнгөлөлт % (Урамшуулал)": a 0–100 slider in steps of 5
  if ((def.type === 'double' || def.type === 'integer') && /%/.test(def.label)) return 'percent';
  if (!['enumeration', 'iblock_element'].includes(def.type)) return 'native';
  const opts = options || [];
  if (!opts.length) return 'select';
  if (def.multiple) return opts.length <= 8 ? 'chips' : 'select';
  const numeric = opts.length >= 5 && opts.every((o) => /^\d+([.,]\d+)?$/.test(o.value.trim()));
  if (numeric && opts.length > 7) return 'slider';
  const short = opts.every((o) => o.value.length <= 6);
  if (opts.length <= 4 || (opts.length <= 7 && short)) return 'buttons';
  return 'select';
}

// ---------- sub-groups inside a topic, so related fields sit together: "2 дахь сургууль сонгох", "2 дахь мэргэжил"
// and "2 дахь сургуулийн элсэх хэл" are one card; TOPIK fields are one block; each semester is one block.
type L = { mn: string; en: string; ko: string };
export interface Sub { id: string; name: L; n?: number }

const l = (mn: string, en: string, ko: string): L => ({ mn, en, ko });
const SUBS: Record<string, { id: string; name: L; test: RegExp }[]> = {
  language: [
    { id: 'scores', name: l('Шалгалт, оноо (TOPIK, IELTS, TOEFL)', 'Tests and scores (TOPIK, IELTS, TOEFL)', '시험·점수 (TOPIK, IELTS, TOEFL)'), test: /topik|топик|ielts|toefl|хэлний оноо|онооны|оноотой|оноогүй|хэлний шалгалт/ },
    { id: 'placement', name: l('Түвшин тогтоох', 'Placement test', '레벨 테스트'), test: /түвшин тогтоох|level test/ },
    { id: 'history', name: l('Хэл сурсан түүх', 'Language study so far', '어학 학습 이력'), test: /сургалтын төв|хэл сурс|хэл сурч|суралцсан|сурч байгаа|сурч байсан|номны нэр|хэддүгээр түвшин|түвшнээс|лэвэл|левел|хэлний бэлтгэл/ },
  ],
  application: [
    { id: 'online', name: l('Онлайн бүртгэл', 'Online application', '온라인 접수'), test: /онлайн|online/ },
    { id: 'interview', name: l('Ярилцлага', 'Interview', '면접'), test: /ярилцлаг/ },
    { id: 'result', name: l('Хариу, урилга', 'Result and invitation', '결과·초청장'), test: /хариу|тэнцсэн|элсэн ор|урилга/ },
  ],
  property: [
    { id: 'owner', name: l('Барьцаалуулагч', 'Guarantor', '담보 제공자'), test: /барьцаалуулагч|өмчлөгч|эзэмшигч/ },
    { id: 'pcontract', name: l('Барьцааны гэрээ', 'Guarantee contract', '담보 계약'), test: /гэрээ/ },
    { id: 'asset', name: l('Хөрөнгө', 'The property', '부동산'), test: /хөрөнг|байршил|бүртгэлийн дугаар|өмчлөх|барьцааны зүйл/ },
  ],
  payment: [
    { id: 'regfee', name: l('Бүртгэлийн хураамж', 'Registration fee', '등록 수수료'), test: /хураамж/ },
    { id: 'agency', name: l('Зуучлалын төлбөр', 'Agency fee', '중개 수수료'), test: /зуучлал/ },
    { id: 'tuition', name: l('Сургалтын төлбөр', 'Tuition', '등록금'), test: /сургалтын төлбөр/ },
    { id: 'discount', name: l('Хөнгөлөлт, тэтгэлэг', 'Discounts and scholarships', '할인·장학금'), test: /хөнгөлөлт|тэтгэлэг|урамшуул/ },
    { id: 'bank', name: l('Данс', 'Bank account', '계좌'), test: /данс|банк/ },
  ],
  visa: [
    { id: 'visa', name: l('Виз', 'Visa', '비자'), test: /виз|visa/ },
    { id: 'travel', name: l('Нислэг, ирэлт', 'Flight and arrival', '출국·도착'), test: /нислэг|онгоц|тийз|хилээр|тосох|сим карт|солонгос явсан/ },
  ],
  class: [
    { id: 'attendance', name: l('Ирц', 'Attendance', '출석'), test: /ирц|ирсэн тоо|тасалсан|чөлөө/ },
    { id: 'seats', name: l('Суудал', 'Seats', '좌석'), test: /суудал|сурагчийн тоо|элсэлт авч/ },
  ],
  documents: [
    { id: 'from-mn', name: l('Монголоос', 'From Mongolia', '몽골 서류'), test: /монголоос/ },
    { id: 'from-kr', name: l('Солонгосоос', 'From Korea', '한국 서류'), test: /солонгосоос/ },
  ],
  profile: [
    { id: 'family', name: l('Эцэг эх, асран хамгаалагч', 'Parents and guardians', '부모·보호자'), test: /эцэг|^эх |асран/ },
    { id: 'education', name: l('Боловсрол', 'Education', '학력'), test: /төгссөн|голч|сургууль|оюутны дугаар/ },
    { id: 'source', name: l('Хаанаас ирсэн', 'Where they came from', '유입 경로'), test: /эх сурвалж|зуучлуул|хаанаас|гар үүсэл|бүртгүүлж буй хот/ },
  ],
};

/** The sub-group of a field inside its topic, or null for the topic's general fields. */
export function subgroupOf(label: string, topicId: string): Sub | null {
  const c = clean(label);
  if (topicId === 'choice') {
    const sl = choiceSlot(label);
    return sl ? { id: `slot-${sl.n}`, n: sl.n, name: l(`${sl.n}-р сонголт`, `Choice ${sl.n}`, `${sl.n}지망`) } : null;
  }
  if (topicId === 'semester') {
    const m = /^(\d)-р улир/.exec(c);
    return m ? { id: `sem-${m[1]}`, n: Number(m[1]), name: l(`${m[1]}-р улирал`, `Semester ${m[1]}`, `${m[1]}학기`) } : null;
  }
  const hit = (SUBS[topicId] || []).find((x) => x.test.test(c));
  return hit ? { id: hit.id, name: hit.name } : null;
}

/** The order sub-groups are shown in. */
export function subOrder(topicId: string, id: string): number {
  const m = /-(\d)$/.exec(id);
  if (m) return Number(m[1]);
  const i = (SUBS[topicId] || []).findIndex((x) => x.id === id);
  return i < 0 ? 50 : 10 + i;
}

// ---------- "Бусад" (other) schools
/** When a school field is set to the list's "Бусад …" option, the school's real name goes in a text field beside it.
 *  Deals have one name field per choice slot; each school item has one. D4 deals use slot 1's name field. */
export const OTHER_SCHOOL_NAME: Record<string, Record<string, string>> = {
  '2': {
    UF_CRM_1785406192: 'UF_CRM_1795444427', UF_CRM_1785639619: 'UF_CRM_1795444442', UF_CRM_1785639651: 'UF_CRM_1795444453',
    UF_CRM_1785639689: 'UF_CRM_1795444464', UF_CRM_1785639714: 'UF_CRM_1795444477',
    UF_CRM_1787655271: 'UF_CRM_1795444427', // D4 Сонгосон сургууль
  },
  '1050': Object.fromEntries(['UF_CRM_13_1786430297', 'UF_CRM_13_1786430324', 'UF_CRM_13_1786430340', 'UF_CRM_13_1786430379', 'UF_CRM_13_1786430399'].map((c) => [c, 'UF_CRM_13_1795444548'])),
  '1046': Object.fromEntries(['UF_CRM_11_1785406270', 'UF_CRM_11_1785641792', 'UF_CRM_11_1785641824', 'UF_CRM_11_1785641852', 'UF_CRM_11_1785641877'].map((c) => [c, 'UF_CRM_11_1795444574'])),
  '1042': { UF_CRM_9_1787655637: 'UF_CRM_9_1795444592' },
};
/** Every name field, whatever the record type: shown only beside its school, never on its own. */
export const OTHER_NAME_FIELDS = new Set(Object.values(OTHER_SCHOOL_NAME).flatMap((m) => Object.values(m)));
/** The name field for a school field, by code alone (codes are unique across record types). */
export const otherNameFor = (code: string): string | undefined => {
  for (const m of Object.values(OTHER_SCHOOL_NAME)) if (m[code]) return m[code];
  return undefined;
};
/** The list option that means "a school not on the list": "Бусад / Сургуулийн нэр бичих/", "БУСАД СУРГУУЛЬ"… */
export const OTHER_OPTION = /(^|[\s/(])бусад/i;
export const isOtherOption = (label: string | undefined) => !!label && OTHER_OPTION.test(label.trim());
/** Name fields still empty while their school says "Бусад". `isOther(code, value)` answers for one school field. */
export function otherNamesMissing(entityTypeId: number, values: Record<string, unknown>, isOther: (code: string, value: unknown) => boolean): string[] {
  const out = new Set<string>();
  for (const [school, name] of Object.entries(OTHER_SCHOOL_NAME[String(entityTypeId)] || {})) {
    const v = values[school];
    if (v === undefined || v === null || v === '') continue;
    if (!isOther(school, v)) continue;
    const n = values[name];
    if (n === undefined || n === null || String(n).trim() === '') out.add(name);
  }
  return [...out];
}

/** Whether a field's type has an editor. */
export const editable = (def?: FieldDef) => !!def && !def.readonly && ['boolean', 'enumeration', 'iblock_element', 'employee', 'date', 'datetime', 'integer', 'double', 'text', 'string', 'url', 'money'].includes(def.type);
