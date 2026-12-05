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
}

/** Groups of sensitive fields (see shared/sensitive.ts). */
export type SensitiveGroup = 'identity' | 'financial' | 'credentials' | 'immigration';

/** What a team's home screen is built around. */
export type Workspace = 'consultant' | 'intake' | 'payments' | 'documents' | 'phones';

export interface Team {
  id: string;
  name: { mn: string; en: string; ko: string };
  kind: 'consultant' | 'queue';
  workspace: Workspace;
  scopes: Scope[];
  sensitive: SensitiveGroup[];
  /** Roles a member of this team usually has (used for the "view as" grid). */
  roles: Role[];
  note?: string;
}

const deal = (categoryId: number, access: Scope['access'] = 'edit', stages?: string[]): Scope =>
  ({ entityTypeId: 2, categoryId, access, ...(stages ? { stages } : {}) });
const sp = (entityTypeId: number, categoryIds: number[], access: Scope['access'] = 'edit', stages?: string[]): Scope[] =>
  categoryIds.map((categoryId) => ({ entityTypeId, categoryId, access, ...(stages ? { stages } : {}) }));

// Smart processes and their pipelines (categories)
export const SP = {
  SURGALT: 1038,          // Сургалт, levels 1–6
  D4: 1042,               // Хэлний бэлтгэл
  D2_MN: 1046,            // Үндсэн анги (mn)
  D2_KR: 1050,            // Үндсэн анги (kr)
  SEASONS: 1056,          // ИХ СУРГУУЛИЙН МЭДЭЭЛЭЛ (season records)
  CLASSES: 1062,          // СУРГАЛТЫН АНГИ
  ALUMNI: 1068,           // ЭДҮЛАЙН ОЮУТНУУД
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
    note: 'Mongolian open channels: the receptionist. Seoul open channels: the Seoul team manager.',
  },
  {
    id: 'd2mn',
    name: { mn: 'D2 Монгол', en: 'D2 Mongolia', ko: 'D2 몽골' },
    kind: 'consultant',
    workspace: 'consultant',
    scopes: [deal(7), ...sp(SP.D2_MN, [25, 31, 37])],
    sensitive: ['identity', 'financial', 'credentials', 'immigration'],
    roles: ['staff', 'manager'],
  },
  {
    id: 'd2kr',
    name: { mn: 'D2 Солонгос', en: 'D2 Korea', ko: 'D2 한국' },
    kind: 'consultant',
    workspace: 'consultant',
    // Managers also see the other teams read-only (shared/perms.ts), e.g. to spot a student who filled in the Mongolian form.
    scopes: [deal(9), ...sp(SP.D2_KR, [33, 27, 35])],
    sensitive: ['identity', 'financial', 'credentials', 'immigration'],
    roles: ['staff', 'manager'],
  },
  {
    id: 'd4mn',
    name: { mn: 'D4 Монгол', en: 'D4 Mongolia', ko: 'D4 몽골' },
    kind: 'consultant',
    workspace: 'consultant',
    scopes: [deal(5), ...sp(SP.D4, [19, 21, 41, 43, 47])],
    sensitive: ['identity', 'financial', 'credentials', 'immigration'],
    roles: ['staff', 'manager'],
  },
  {
    id: 'surgalt',
    name: { mn: 'Сургалт', en: 'Training', ko: '교육' },
    kind: 'consultant',
    workspace: 'consultant',
    scopes: [deal(3), ...sp(SP.SURGALT, [15, 29, 49, 51, 53, 55]), ...sp(SP.CLASSES, [59])],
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
      ...sp(SP.D2_MN, [31], 'edit', ['DT1046_31:PREPARATION']),// 2.1 зуучлалын төлбөр → fee type + paid date (trigger 133)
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
      ...sp(SP.D2_MN, [31], 'edit', ['DT1046_31:NEW']),                         // 2.2 визийн материал → "Материал бүрэн" (135)
      ...sp(SP.D4, [19], 'edit', ['DT1042_19:UC_RSS1BZ']),                      // 1.1 материал → "Материал бүрэн" (35)
      ...sp(SP.D4, [21], 'edit', ['DT1042_21:NEW']),                            // 2.1 визийн материал → "бүрэн" (51)
    ],
    sensitive: ['identity', 'immigration'],
    roles: ['staff', 'manager'],
    // 1046/25 1.3 ШУУДАНД ИЛГЭЭСЭН is not a queue: a robot moves the item straight on to 1.4 (and tasks user 1233).
    note: 'Stages follow the 3 Dec 2026 Bitrix24 export and its triggers.',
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
