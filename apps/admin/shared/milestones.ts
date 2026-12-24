// The big moments in a student's journey, celebrated on the home screen ("This week's wins") and with a short
// confetti burst when someone moves a student there. Change the stage lists here when the pipelines change.
// Stage IDs come from shared/portal.generated.json.
import { todayIn } from './dates';
import { SP } from './teams';

export type Milestone = 'contract' | 'admitted' | 'visa' | 'departed' | 'level';

export const MILESTONES: Record<Milestone, string[]> = {
  /** The deal is confirmed: contract signed (and our fee paid or agreed). */
  contract: ['C3:WON', 'C5:WON', 'C7:WON', 'C9:WON'],
  /** A university or language school said yes. */
  admitted: ['DT1042_19:UC_4C7R12', 'DT1046_25:UC_1NFBPZ', 'DT1050_27:UC_ME3XE2'],
  /** Visa issued (Seoul students: visa status changed to D-2). */
  visa: ['DT1042_21:SUCCESS', 'DT1046_31:SUCCESS', 'DT1050_35:SUCCESS'],
  /** The student flew to Korea. */
  departed: ['DT1042_41:SUCCESS'],
  /** Сургалт: a language level finished. */
  level: [15, 29, 49, 51, 53, 55].map((c) => `DT${SP.SURGALT}_${c}:SUCCESS`),
};

const BY_STAGE = new Map<string, Milestone>(Object.entries(MILESTONES).flatMap(([m, list]) => list.map((s) => [s, m as Milestone] as const)));

export const milestoneOf = (stageId: string | undefined | null): Milestone | null => (stageId && BY_STAGE.get(stageId)) || null;

/** Where the student is headed, as an ISO country code for the flag. Сургалт (its deals and levels) is in Mongolia. */
export const destinationOf = (entityTypeId: number, categoryId: number): 'KR' | 'MN' =>
  entityTypeId === SP.SURGALT || entityTypeId === SP.CLASSES || (entityTypeId === 2 && categoryId === 3) ? 'MN' : 'KR';

/** University fields, by record type, most specific first. Deals carry the first choice slot and D4's chosen school. */
export const SCHOOL_FIELDS: Record<string, string[]> = {
  '2': ['UF_CRM_1787655271', 'UF_CRM_1785406192'],
  [String(SP.D2_KR)]: ['UF_CRM_13_1786430297'],
  [String(SP.D2_MN)]: ['UF_CRM_11_1785406270'],
  [String(SP.D4)]: ['UF_CRM_9_1787655637'],
};

/** "Gachon University" → "Gachon", "Ханян их сургууль" → "Ханян": short enough for a one-line win. */
export function shortSchool(name: string): string {
  const s = name.replace(/\s*\((.*)\)\s*$/, '').replace(/\b(University|College|Institute)( of)?\b/gi, '').replace(/их сургууль|сургууль|대학교/gi, '').replace(/\s+/g, ' ').trim();
  // "Korea University" stays whole: "Korea" alone reads as the country
  return s && !/^(korea|seoul|busan)$/i.test(s) ? s : name.trim();
}

/** The clock a team lives by: the Seoul branch and its accountant in Seoul, everyone else in Ulaanbaatar. */
export const SEOUL_TEAMS = ['d2kr', 'acc_kr'];
export const timeZoneFor = (teamId?: string) => (teamId && SEOUL_TEAMS.includes(teamId) ? 'Asia/Seoul' : 'Asia/Ulaanbaatar');

/** Today for the people of a team, as YYYY-MM-DD: never the UTC day, which is still yesterday in their morning. */
export const todayForTeam = (teamId?: string, now?: Date) => todayIn(timeZoneFor(teamId), now);

/** Today for a record: Seoul's day for D2 Korea (deal pipeline 9 and its university items), else Ulaanbaatar's. */
export const todayForRecord = (r: { entityTypeId: number; categoryId: number }, now?: Date) =>
  todayForTeam(r.entityTypeId === SP.D2_KR || (r.entityTypeId === 2 && r.categoryId === 9) ? 'd2kr' : undefined, now);
