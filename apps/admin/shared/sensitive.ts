import type { SensitiveGroup } from './teams';

// Fields that only some roles may see. Codes are exact; patterns catch fields added later with similar names.
export const SENSITIVE_CODES: Record<string, SensitiveGroup> = {
  UF_CRM_1779882720: 'identity',      // Contact: Регистрийн дугаар
  UF_CRM_1779882735: 'identity',      // Contact: Гадаад пасспортын дугаар
  UF_CRM_1782113268: 'financial',     // Deal: Данс
  UF_CRM_23_ACCOUNT: 'financial',     // Refund: Буцаах данс
  UF_CRM_1782113338: 'financial',     // Deal: Банк
  UF_CRM_9_1788074866: 'credentials', // Хэлний бэлтгэл: Нэвтрэх нэр, нууц үг
  UF_CRM_1779887855: 'immigration',   // Deal: БНСУ-руу виз мэдүүлж байсан эсэх
  UF_CRM_1779949846: 'immigration',   // Deal: Эцэг/эх хууль бусаар оршин сууж байсан эсэх
  UF_CRM_1792212830688: 'immigration',// Deal: G1 визний хүсэлт
  // The collateral: whose property, which one and what it is worth. Its dates and yes/no steps stay visible: the stages
  // of teams that never see the contract go by them.
  UF_CRM_9_1787832157192: 'property', // Хэлний бэлтгэл: Үл хөдлөх хөрөнгийн барьцааны гэрээ - FILE
  UF_CRM_9_1788076044: 'property',    // Барьцаалуулагч овог
  UF_CRM_9_1788076059: 'property',    // Барьцаалуулагч нэр
  UF_CRM_9_1788076107: 'property',    // Барьцаа хөрөнгийн нэр, зориулалт
  UF_CRM_9_1788076116: 'property',    // Байршил, хаяг, талбайн хэмжээ
  UF_CRM_9_1788076140: 'property',    // Улсын бүртгэлийн дугаар, гэрчилгээний дугаар
  UF_CRM_9_1788076150: 'property',    // Эд хөрөнгийн өмчлөх эрхийг бүртгэсэн байгууллагын нэр, огноо
  UF_CRM_9_1788076164: 'property',    // Эд хөрөнгийн үнэ
  UF_CRM_9_1788076178: 'property',    // Үл хөдлөхийн чанар
  UF_CRM_9_1788076212: 'property',    // Барьцааны зүйлийг өөр этгээдэд барьцаалуулсан эсэх
  UF_CRM_9_1788077013: 'property',    // Барьцаалуулагчийн оршин суугаа хаяг
  UF_CRM_9_COLL_NUMBER: 'property',   // Барьцааны гэрээний дугаар
  UF_CRM_9_COLL_PROOF: 'property',    // Барьцаа чөлөөлөх нотлох зураг
  UF_CRM_11_1792220333406: 'property',// Үндсэн анги (mn): Үл хөдлөхийн гэрээ SCAN FILE (Soongsil)
};

export const PATTERNS: [RegExp, SensitiveGroup][] = [
  [/регистрийн дугаар|пасс?портын дугаар|passport (no|number)|여권번호|주민등록번호/i, 'identity'],
  [/данс(ны дугаар)?$|bank account|계좌/i, 'financial'],
  [/нууц үг|password|비밀번호/i, 'credentials'],
  [/хууль бус|G1|яс үндэс|ethnic|виз мэдүүлж байсан/i, 'immigration'],
];

/** Text fields of these groups never go to Bitrix24: it gets a note, the value is sealed on our server (crm/kept.go). */
export const TEXT_STAYS_HERE: SensitiveGroup[] = ['identity', 'financial', 'credentials'];

/** Which sensitive group a field belongs to, or null. Checkbox fields (document checklists) are never sensitive. */
export function sensitiveGroup(code: string, label = '', type = ''): SensitiveGroup | null {
  if (SENSITIVE_CODES[code]) return SENSITIVE_CODES[code];
  if (type === 'boolean') return null;
  for (const [re, g] of PATTERNS) if (re.test(label)) return g;
  return null;
}

/**
 * The file fields whose files also go to Bitrix24: paperwork its robots, triggers and staff there use. A file added
 * to any other file field (the student's materials, visa papers, and any field added later) stays on our server:
 * passport, ARC card and bank scans must not reach Bitrix24 (contract, Annex 3, 7б). Codes are from
 * docs/bitrix-architecture/fields.csv. Not here on purpose: UF_CRM_9_COLL_PROOF, the photo that proves the collateral
 * can be released, is often of the residence card or a passport page; the schools' invitations (they print the passport
 * number) and the property pledge contracts (the owner's register number and address). No robot or trigger there uses
 * those (automation-robots.csv).
 */
export const FILES_TO_BITRIX: Record<string, string[]> = {
  1042: [
    'UF_CRM_9_1787827666520', // Сургалтын төлбөрийн нэхэмжлэл
    'UF_CRM_9_1787827741481', // Сургалтын төлбөр төлсөн баримт
    'UF_CRM_9_1787827791660', // Дотуур байрны нэхэмжлэл
    'UF_CRM_9_1787827811776', // Дотуур байрны төлбөр төлсөн баримт
    'UF_CRM_9_1788082864',    // Онгоцны тийз
    'UF_CRM_9_1789658306997', // Дотуур байрны журамтай танилцсан бичиг
    'UF_CRM_9_1789659049404', // ТОПИК онооны сертификат
    'UF_CRM_9_1790879301988', // Тэтгэлэг баталгаажуулах баримт
    'UF_CRM_9_DORM_INVOICE',  // Дотуур байрны нэхэмжлэл
    'UF_CRM_9_DORM_RECEIPT',  // Дотуур байрны төлбөр төлсөн баримт
  ],
  1046: [
    'UF_CRM_11_1792013666372', // Сургалтын төлбөр төлсөн баримт
    'UF_CRM_11_1792220886542', // Сургуулийн тэнцсэн бичиг
  ],
  1080: ['UF_CRM_23_RECEIPT'], // Буцаалтын баримт
};

/** A file added to this file field stays on our server: Bitrix24 never gets it. */
export const fileStaysHere = (et: number, code: string) => !FILES_TO_BITRIX[et]?.includes(code);
