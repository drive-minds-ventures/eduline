// Stages and fields that only one university asks for. D2 Mongolia applications (smart process 1046, pipeline 25)
// all pass "1.6.1. SOONGSIL ҮЛ ХӨДЛӨХ", but only Soongsil students sign the property contract there: for everyone
// else a Bitrix24 robot (template 677) moves the item straight on to 1.7. The dashboard showed that stage and its
// "⭐ SOONGSIL - Үл хөдлөхийн гэрээ…" question to every student (D2 Mongolia feedback, Dec 2026).
//
// When the item's university is known and isn't the one named, the stage is left out of the stage list and the
// next step, and the fields are left out while empty. When it isn't known yet, everything shows as before.
// The Go API reads the same table (data/rules.json, npm run export-rules).
import { isOtherOption } from './fieldmeta';

export interface SchoolOnly {
  et: number; categoryId: number;
  /** Lower-case letters and digits, any of which the university's name contains once spaces and punctuation are
   *  dropped (the English and the Korean name) */
  match: string[];
  stages: string[];
  fields: string[];
}

export const SCHOOL_ONLY: SchoolOnly[] = [
  {
    et: 1046, categoryId: 25, match: ['soongsil', '숭실'],
    stages: ['DT1046_25:UC_BKCXGD'],                 // 1.6.1. SOONGSIL ҮЛ ХӨДЛӨХ
    // "⭐ SOONGSIL - Үл хөдлөхийн гэрээ байгуулсан эсэх" (trigger 143 → 1.7) and "⭐ Үл хөдлөхийн гэрээ SCAN FILE",
    // made together with it for the same contract
    fields: ['UF_CRM_11_1792220306710', 'UF_CRM_11_1792220333406'],
  },
];

/** "ҮНДСЭН АНГИЙН ИХ СУРГУУЛЬ": the university as a plain list, filled in by the 1.6 robot (template 449). */
export const MAIN_SCHOOL_FIELD: Record<string, string> = { '1046': 'UF_CRM_11_1792010235851' };

/** "Soongsil University", "SOONGSIL UNIV." → "soongsiluniversity", "soongsiluniv". */
export const schoolText = (name: string) => name.normalize('NFKC').toLowerCase().replace(/[^\p{L}\p{N}]+/gu, '');

export interface Skips { stages: Set<string>; fields: Set<string> }
export const NO_SKIPS: Skips = { stages: new Set(), fields: new Set() };

/** What doesn't apply to an item, given the names its university goes by (none known yet: nothing is skipped).
 *  "Бусад" says nothing about which university it is. */
export function skipsFor(et: number, categoryId: number, names: string[]): Skips {
  const known = names.filter((n) => !isOtherOption(n)).map(schoolText).filter(Boolean);
  if (!known.length) return NO_SKIPS;
  const out: Skips = { stages: new Set(), fields: new Set() };
  for (const s of SCHOOL_ONLY) {
    if (s.et !== et || s.categoryId !== categoryId) continue;
    if (known.some((n) => s.match.some((m) => n.includes(m)))) continue;
    s.stages.forEach((x) => out.stages.add(x));
    s.fields.forEach((x) => out.fields.add(x));
  }
  return out.stages.size || out.fields.size ? out : NO_SKIPS;
}

/** Whether an item type and pipeline has any school-only stage or field (so callers can skip looking names up). */
export const hasSchoolOnly = (et: number, categoryId: number) => SCHOOL_ONLY.some((s) => s.et === et && s.categoryId === categoryId);
