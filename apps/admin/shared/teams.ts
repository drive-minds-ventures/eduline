// Who works on what. Change this file (and open a pull request) when a team's pipelines or stages change.
// Stage and category IDs come from Bitrix24 (see shared/portal.generated.json); names are shown from the live portal.

export type Role = 'staff' | 'accountant' | 'manager' | 'admin';
export const ROLES: Role[] = ['staff', 'accountant', 'manager', 'admin'];

/** What part of the CRM a team works in. */
export interface Scope {
  entityTypeId: number;          // 2 = deals, 10xx = smart processes, 31 = smart invoices
  categoryId: number;
  access: 'edit' | 'read';
  /** Only these stages (a queue). Omit for the whole pipeline. */
  stages?: string[];
  /** Only records assigned to the person (Bitrix24 "SELF"). Set by shared/perms.ts, not here. */
  own?: boolean;
  /**
   * Only records whose list field holds (in) or doesn't hold (notIn) one of these option ids, e.g. the Seoul
   * accountant sees only Seoul service-fee refunds. A record with the field empty counts for notIn, not for in.
   */
  where?: ScopeWhere;
}

export interface ScopeWhere { field: string; in?: string[]; notIn?: string[] }

/** Groups of sensitive fields (see shared/sensitive.ts). */
export type SensitiveGroup = 'identity' | 'financial' | 'credentials' | 'immigration' | 'property';

/** What a team's home screen is built around. */
export type Workspace = 'consultant' | 'intake' | 'payments' | 'documents' | 'phones' | 'schools' | 'collateral' | 'approvals';

export interface Team {
  id: string;
  name: { mn: string; en: string; ko: string };
  kind: 'consultant' | 'queue';
  workspace: Workspace;
  scopes: Scope[];
  /** What the team needs for its job. Admins change it in Settings → Rules (access.sensitive); this is the default. */
  sensitive: SensitiveGroup[];
  /** Roles a member of this team usually has (used for the "view as" grid). */
  roles: Role[];
  note?: string;
}

const deal = (categoryId: number, access: Scope['access'] = 'edit', stages?: string[]): Scope =>
  ({ entityTypeId: 2, categoryId, access, ...(stages ? { stages } : {}) });
const sp = (entityTypeId: number, categoryIds: number[], access: Scope['access'] = 'edit', stages?: string[], where?: ScopeWhere): Scope[] =>
  categoryIds.map((categoryId) => ({ entityTypeId, categoryId, access, ...(stages ? { stages } : {}), ...(where ? { where } : {}) }));

/** Буцаалт, цуцлалт (1080): the refund type list, and its "Сөүл - үйлчилгээний хураамж" option. */
export const REFUND_TYPE = 'UF_CRM_23_REFUND_TYPE';
export const REFUND_SEOUL_FEE = '2913';

// Smart processes and their pipelines (categories)
export const SP = {
  SURGALT: 1038,          // Сургалт, levels 1–6
  D4: 1042,               // Хэлний бэлтгэл
  D2_MN: 1046,            // Үндсэн анги (mn)
  D2_KR: 1050,            // Үндсэн анги (kr)
  SEASONS: 1056,          // ИХ СУРГУУЛИЙН МЭДЭЭЛЭЛ (season records)
  CLASSES: 1062,          // СУРГАЛТЫН АНГИ
  ALUMNI: 1068,           // ЭДҮЛАЙН ОЮУТНУУД
  REFUND: 1080,           // Буцаалт, цуцлалт (refund and cancellation requests, parent: deal)
  INVOICE: 31,            // Smart invoices
} as const;

export const TEAMS: Team[] = [
  {
    id: 'cc',
    name: { mn: 'Customer Center', en: 'Customer Center', ko: '고객 센터' },
    kind: 'consultant',
    workspace: 'intake',
    scopes: [deal(1)],
    sensitive: [],
    roles: ['staff', 'manager'],
    note: 'Two lists: Mongolia (LLC and Language Center pages, calls, walk-ins) and Seoul (its manager).',
  },
  {
    id: 'd2mn',
    name: { mn: 'D2 Монгол', en: 'D2 Mongolia', ko: 'D2 몽골' },
    kind: 'consultant',
    workspace: 'consultant',
    scopes: [deal(7), ...sp(SP.D2_MN, [25, 31, 37]), ...sp(SP.REFUND, [71])],
    sensitive: ['identity', 'financial', 'credentials', 'immigration', 'property'],
    roles: ['staff', 'manager'],
  },
  {
    id: 'd2kr',
    name: { mn: 'D2 Солонгос', en: 'D2 Korea', ko: 'D2 한국' },
    kind: 'consultant',
    workspace: 'consultant',
    // Managers also see the other teams read-only (shared/perms.ts), e.g. to spot a student who filled in the Mongolian form.
    scopes: [deal(9), ...sp(SP.D2_KR, [33, 27, 35]), ...sp(SP.REFUND, [71])],
    sensitive: ['identity', 'financial', 'credentials', 'immigration'],
    roles: ['staff', 'manager'],
  },
  {
    id: 'd4mn',
    name: { mn: 'D4 Монгол', en: 'D4 Mongolia', ko: 'D4 몽골' },
    kind: 'consultant',
    workspace: 'consultant',
    scopes: [deal(5), ...sp(SP.D4, [19, 21, 41, 43, 47]), ...sp(SP.REFUND, [71])],
    sensitive: ['identity', 'financial', 'credentials', 'immigration', 'property'],
    roles: ['staff', 'manager'],
  },
  {
    id: 'surgalt',
    name: { mn: 'Сургалт', en: 'Training', ko: '교육' },
    kind: 'consultant',
    workspace: 'consultant',
    scopes: [deal(3), ...sp(SP.SURGALT, [15, 29, 49, 51, 53, 55]), ...sp(SP.CLASSES, [59]), ...sp(SP.REFUND, [71])],
    sensitive: ['identity', 'financial'],
    roles: ['staff', 'manager'],
  },
  {
    id: 'acc_mn',
    name: { mn: 'Нягтлан (Монгол)', en: 'Accounting (Mongolia)', ko: '회계 (몽골)' },
    kind: 'queue',
    workspace: 'payments',
    scopes: [
      deal(3, 'edit', ['C3:UC_OQQN2T']),                       // ТӨЛБӨР НЭХЭМЖЛЭХ
      deal(5, 'edit', ['C5:PREPAYMENT_INVOICE']),               // 4.2 ҮЙЛЧИЛГЭЭНИЙ ХУРААМЖ НЭХЭМЖЛЭХ
      deal(7, 'edit', ['C7:EXECUTING']),                        // 4.2 ХУРААМЖ ТӨЛӨХ
      ...sp(SP.D4, [21], 'edit', ['DT1042_21:PREPARATION']),   // 2.3 зуучлалын хөлс → "Зуучлалын төлбөр төлсөн" (trigger 57)
      ...sp(SP.D2_MN, [31], 'edit', ['DT1046_31:PREPARATION']),// 2.3 виз гарсан: зуучлалын төлбөр → fee type + paid date (trigger 133)
      // 4. Нягтлан буцаах: pay the approved refund → Буцаасан. Seoul service-fee refunds go to acc_kr instead.
      ...sp(SP.REFUND, [71], 'edit', ['DT1080_71:UC_ACCOUNT'], { field: REFUND_TYPE, notIn: [REFUND_SEOUL_FEE] }),
      ...sp(SP.INVOICE, [11]),                                  // smart invoices
      // Not here: university tuition and dorm fees (D4 1.5 / 1.9, D2 1.6). The student pays the university, and the
      // consultant moves the item on with the receipt file (triggers 43, 159, 131).
    ],
    sensitive: ['financial'],
    roles: ['accountant', 'manager'],
  },
  {
    id: 'acc_kr',
    name: { mn: 'Нягтлан (Солонгос)', en: 'Accounting (Korea)', ko: '회계 (한국)' },
    kind: 'queue',
    workspace: 'payments',
    scopes: [
      deal(9, 'edit', ['C9:PREPAYMENT_INVOICE']),               // 4.2 ХУРААМЖ ТӨЛӨХ → fee date (trigger 91)
      // 4. Нягтлан буцаах: Seoul service-fee refunds. The Seoul accountant isn't on Bitrix24, so this queue is the only
      // place she sees them (no Bitrix24 to-do is made for the Seoul type).
      ...sp(SP.REFUND, [71], 'edit', ['DT1080_71:UC_ACCOUNT'], { field: REFUND_TYPE, in: [REFUND_SEOUL_FEE] }),
      // Not here: 1050/35 3.1 ТӨЛБӨР ТӨЛӨХ is the university's tuition, which the Seoul consultant follows up.
    ],
    sensitive: ['financial'],
    roles: ['accountant', 'manager'],
  },
  {
    id: 'docs',
    name: { mn: 'Бичиг баримт, орчуулга', en: 'Documents and translation', ko: '서류·번역' },
    kind: 'queue',
    workspace: 'documents',
    scopes: [
      // D2 Korea 1. МОНГОЛ: documents collected in Mongolia and sent to Seoul. Bitrix24 makes user 53 the owner on
      // entry; the SUCCESS robot gives Seoul (user 1233) a task and dates the 27 item.
      ...sp(SP.D2_KR, [33]),
      ...sp(SP.D2_MN, [25], 'edit', ['DT1046_25:UC_DGBEVJ', 'DT1046_25:UC_67QD00']), // 1.1 материал → "Материал бүрэн" (111); 1.2.2 → "шууданд илгээсэн" + date (115)
      ...sp(SP.D2_MN, [31], 'edit', ['DT1046_31:NEW']),                         // 2.1 визийн материал → "Материал бүрэн" (135)
      ...sp(SP.D4, [19], 'edit', ['DT1042_19:UC_RSS1BZ']),                      // 1.1 материал → "Материал бүрэн" (35)
      ...sp(SP.D4, [21], 'edit', ['DT1042_21:NEW']),                            // 2.1 визийн материал → "бүрэн" (51)
    ],
    sensitive: ['identity', 'immigration'],
    roles: ['staff', 'manager'],
    // 1046/25 1.3 ШУУДАНД ИЛГЭЭСЭН is not a queue: a robot moves the item straight on to 1.4 (and tasks user 1233).
    note: 'Stages follow the 3 Dec 2026 Bitrix24 export and its triggers.',
  },
  {
    // CP-011..016 (to-be process maps, 10 Dec 2026): the D4 foreign-relations specialist orders invitations, sends each
    // school's documents, enters interview dates and results, tuition and dorm invoices, the pick-up list, and the
    // students' grades, attendance and news once they are in Korea.
    id: 'fr',
    name: { mn: 'Гадаад харилцаа', en: 'Foreign relations', ko: '대외협력' },
    kind: 'queue',
    workspace: 'schools',
    scopes: [
      ...sp(SP.D4, [19], 'edit', [
        'DT1042_19:PREPARATION', // 1.2 online registration / invitation order: send the school's documents (CP-011)
        'DT1042_19:CLIENT',      // 1.3 interview: date, translate, notes (CP-012)
        'DT1042_19:UC_T9JOE9',   // 1.4 school result (CP-012)
        'DT1042_19:UC_SA20MK',   // 1.5 tuition: the school's invoice and login (triggers 23, 47; CP-013)
        'DT1042_19:UC_0CK6X6',   // 1.7 dorm list to the school (CP-012-01)
        'DT1042_19:UC_C8L9ZE',   // 1.9 dorm invoice (CP-013)
      ]),
      ...sp(SP.D4, [41], 'edit', ['DT1042_41:NEW']), // 3.3 pick-up list and "picked up" (CP-015)
      ...sp(SP.D4, [43]),                              // in Korea: grades, attendance, status (CP-016)
    ],
    sensitive: ['identity', 'credentials', 'immigration'],
    roles: ['staff', 'manager'],
    note: 'D4 foreign-relations specialist (process maps CP-011..016).',
  },
  {
    // CP-014-02/04/05: reception releases the property collateral once the student is back in Mongolia (or has a
    // residence card), and keeps the originals. Bitrix24 has no collateral stages besides 4. СОЛОНГОСТ БАЙГАА's
    // "МОНГОЛД ИРСЭН" (status field, trigger 167) and "ҮЛ ХӨДЛӨХ ХӨРӨНГӨ СУЛЛАСАН".
    id: 'deposit',
    name: { mn: 'Барьцаа (ресепшн)', en: 'Collateral (reception)', ko: '담보 (리셉션)' },
    kind: 'queue',
    workspace: 'collateral',
    scopes: [...sp(SP.D4, [43], 'edit', ['DT1042_43:FAIL'])],
    sensitive: ['identity', 'property'],
    roles: ['staff', 'manager'],
    note: 'Receptionist: collateral release (process map CP-014-02).',
  },
  {
    // The directors' own steps in the process maps: the general director pays application fees (CP-002) and arranges
    // the pick-up drivers (CP-015); the executive director handles students at risk of overstaying (CP-016).
    // Refund and cancellation approvals (CP-014-01, CP-017, CP-023, CP-006-01): Буцаалт, цуцлалт 3. Менежер батлах
    // (Индра for Seoul service fees, Нурсауле for the rest; Bitrix24 gives each a to-do).
    id: 'mgmt',
    name: { mn: 'Удирдлага', en: 'Directors', ko: '경영진' },
    kind: 'queue',
    workspace: 'approvals',
    scopes: [
      ...sp(SP.D2_MN, [25], 'read', ['DT1046_25:UC_67QD00']),          // 1.2.2 online registration: application fee to pay
      ...sp(SP.D4, [41], 'edit', ['DT1042_41:NEW']),                   // 3.3 pick-up: driver arranged → "Солонгос явсан"
      ...sp(SP.D4, [43], 'edit', ['DT1042_43:UC_95DQXS']),             // "Анхаарах шаардлагатай": contact the family
      ...sp(SP.D4, [43], 'read', ['DT1042_43:UC_11GMBR']),             // ХАРЛАСАН: overstayed (legal follow-up)
      ...sp(SP.REFUND, [71], 'edit', ['DT1080_71:CLIENT']),            // 3. Менежер батлах: approve or refuse a refund
    ],
    sensitive: ['identity', 'financial', 'credentials', 'immigration', 'property'],
    roles: ['manager'],
    note: 'General, executive and Seoul branch directors (process maps CP-002, CP-015, CP-016, refunds CP-014-01).',
  },
  {
    id: 'kt',
    name: { mn: 'KT утас', en: 'KT phones', ko: 'KT 휴대폰' },
    kind: 'queue',
    workspace: 'phones',
    scopes: [
      // A number request: Korean number + connection fee move it to ТӨЛСӨН (triggers 163, 151) and Bitrix24 e-mails
      // the number. D4 3.2.2 СИМ КАРТ ХОЛБОХ is not here: its robot copies the item into 47, which is.
      ...sp(SP.D4, [47]),                                         // 5. СОЛОНГОС ДУГААР
      ...sp(SP.D2_MN, [37]),                                      // 3. СОЛОНГОС ДУГААР
    ],
    sensitive: ['identity'],
    roles: ['staff', 'manager'],
  },
];

/** Season records: everyone reads, managers and admins edit. */
export const SEASON_SCOPE: Scope[] = [
  { entityTypeId: SP.SEASONS, categoryId: 57, access: 'read' },
];

export const teamById = (id: string) => TEAMS.find((t) => t.id === id);
