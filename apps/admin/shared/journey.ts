// One journey for every team, for the director's overview: where each student is, from first talk to life in Korea.
// The steps match the director's own words (consultation → documents and applications → admitted → visa → departure →
// in Korea); each team's pipelines map onto them below. Сургалт (the Mongolian training centre) has its own last step.
import { SP } from './teams';

export type Step = 'consult' | 'school' | 'visa' | 'going' | 'korea' | 'training';
export const STEPS: Step[] = ['consult', 'school', 'visa', 'going', 'korea', 'training'];

/** "<entityTypeId>:<categoryId>" → step. Deals are always "consult" (before the contract is confirmed). */
const BY_PIPELINE: Record<string, Step> = {
  // D4
  [`${SP.D4}:19`]: 'school', [`${SP.D4}:21`]: 'visa', [`${SP.D4}:41`]: 'going', [`${SP.D4}:43`]: 'korea',
  // D2 Mongolia
  [`${SP.D2_MN}:25`]: 'school', [`${SP.D2_MN}:31`]: 'visa',
  // D2 Korea (already in Korea: the school step, then the visa change)
  [`${SP.D2_KR}:33`]: 'school', [`${SP.D2_KR}:27`]: 'school', [`${SP.D2_KR}:35`]: 'visa',
  // Сургалт: learners in a level
  ...Object.fromEntries([15, 29, 49, 51, 53, 55].map((c) => [`${SP.SURGALT}:${c}`, 'training' as Step])),
};

/** The journey step of a record, or null for records that are not a step of their own: classes, invoices, and the
 *  Korean phone number (D4 47, D2 Mongolia 37), which runs beside the visa and the flight. */
export function stepOf(r: { entityTypeId: number; categoryId: number }): Step | null {
  if (r.entityTypeId === 2) return 'consult';
  return BY_PIPELINE[`${r.entityTypeId}:${r.categoryId}`] ?? null;
}

/**
 * Students per step. A student counts once, at the furthest step they have reached (a D2 Mongolia student with
 * three school applications is one student at "school"; a student with a visa item and an open school item is at "visa").
 */
export function countBySteps<R extends { entityTypeId: number; categoryId: number }>(rows: R[], keyOf: (r: R) => string): Record<Step, number> {
  const at = new Map<string, number>();
  for (const r of rows) {
    const s = stepOf(r);
    if (!s) continue;
    const i = STEPS.indexOf(s);
    const k = keyOf(r);
    if ((at.get(k) ?? -1) < i) at.set(k, i);
  }
  const out = Object.fromEntries(STEPS.map((s) => [s, 0])) as Record<Step, number>;
  for (const i of at.values()) out[STEPS[i]]++;
  return out;
}
