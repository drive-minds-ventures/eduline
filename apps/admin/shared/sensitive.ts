import type { SensitiveGroup } from './teams';

// Fields that only some roles may see. Codes are exact; patterns catch fields added later with similar names.
export const SENSITIVE_CODES: Record<string, SensitiveGroup> = {
  UF_CRM_1779882720: 'identity',      // Contact: Регистрийн дугаар
  UF_CRM_1779882735: 'identity',      // Contact: Гадаад пасспортын дугаар
  UF_CRM_1782113268: 'financial',     // Deal: Данс
  UF_CRM_1782113338: 'financial',     // Deal: Банк
  UF_CRM_9_1788074866: 'credentials', // Хэлний бэлтгэл: Нэвтрэх нэр, нууц үг
  UF_CRM_1779887855: 'immigration',   // Deal: БНСУ-руу виз мэдүүлж байсан эсэх
  UF_CRM_1779949846: 'immigration',   // Deal: Эцэг/эх хууль бусаар оршин сууж байсан эсэх
  UF_CRM_1792212830688: 'immigration',// Deal: G1 визний хүсэлт
};

export const PATTERNS: [RegExp, SensitiveGroup][] = [
  [/регистрийн дугаар|пасс?портын дугаар|passport (no|number)|여권번호|주민등록번호/i, 'identity'],
  [/данс(ны дугаар)?$|bank account|계좌/i, 'financial'],
  [/нууц үг|password|비밀번호/i, 'credentials'],
  [/хууль бус|G1|яс үндэс|ethnic|виз мэдүүлж байсан/i, 'immigration'],
];

/** Which sensitive group a field belongs to, or null. Checkbox fields (document checklists) are never sensitive. */
export function sensitiveGroup(code: string, label = '', type = ''): SensitiveGroup | null {
  if (SENSITIVE_CODES[code]) return SENSITIVE_CODES[code];
  if (type === 'boolean') return null;
  for (const [re, g] of PATTERNS) if (re.test(label)) return g;
  return null;
}
