// One sentence for "what happens next" with a student, used by the home list, the Students page and the card,
// so a student never shows two different next steps. Work that sits with another team (the accountant confirming
// a fee, the translator preparing documents) is "waiting", never a consultant's to-do.
import { TEAMS } from '../shared/teams';
import { nice } from '../shared/text';
import { daysSince, fieldDef, type Row } from './lib';
import { isEmpty, NEEDS_ATTENTION, type Portal } from '../shared/portal';
import { isLate, isVeryLate } from './stageDays';
import type { UXText } from './uxText';

export type Waiting = 'fee' | 'docs';

/** The other team whose queue a stage is in, if any: accounting (fee) or translation (documents). */
export function waitingOn(r: { entityTypeId: number; categoryId: number; stageId: string }): Waiting | null {
  for (const team of TEAMS) {
    if (team.workspace !== 'payments' && team.workspace !== 'documents') continue;
    const hit = team.scopes.some((s) => s.access === 'edit' && s.entityTypeId === r.entityTypeId && s.categoryId === r.categoryId && (!s.stages || s.stages.includes(r.stageId)));
    if (hit) return team.workspace === 'payments' ? 'fee' : 'docs';
  }
  return null;
}

export type Kind = 'reach' | 'fill' | 'move' | 'waiting' | 'quiet';
export const NEW_DAYS = 3;
const isDeal = (r: Row) => r.entityTypeId === 2;
export const isNew = (r: Row) => isDeal(r) && daysSince(r.createdTime) <= NEW_DAYS;
const idle = (r: Row) => daysSince(r.movedTime || r.updatedTime);

/** Someone has to contact this student and decide; no stage is suggested, so the line opens the card. */
const needsAttention = (r: Row) => r.canEdit && r.stageId === NEEDS_ATTENTION;

export function kindOf(r: Row): Kind {
  if (waitingOn(r)) return 'waiting';
  if (isDeal(r) && (isNew(r) || isLate(r.stageId, idle(r)))) return 'reach';
  if (r.next && r.missing?.length) return 'fill';
  if (r.next || needsAttention(r)) return 'move';
  return 'quiet';
}

export interface Step { kind: Kind; text: string; when?: string; late?: boolean }

/** The sentence and the small "when" note for one row. */
export function describe(r: Row, portal: Portal | undefined, ux: UXText): Step {
  const kind = kindOf(r);
  const w = waitingOn(r);
  if (kind === 'waiting') return { kind, text: w === 'fee' ? ux.waitFee : ux.waitDocs };
  if (kind === 'reach') {
    if (isNew(r)) return { kind, text: ux.doNew, when: ux.whenNew };
    const d = idle(r);
    return { kind, text: ux.doStale(d), when: ux.whenIdle(d), late: isVeryLate(r.stageId, d) };
  }
  if (kind === 'fill') {
    const labels = (r.missing || []).map((c) => fieldDef(portal, r.entityTypeId, c)?.label || c).map((l) => nice(l));
    const shown = labels.slice(0, 2).join(', ');
    return { kind, text: ux.doFill(shown, Math.max(0, labels.length - 2)), when: isDeal(r) ? ux.whenIdle(idle(r)) : undefined };
  }
  if (kind === 'move' && !r.next) return { kind, text: ux.doAttention, when: ux.whenIdle(idle(r)) };
  if (kind === 'move') return { kind, text: ux.doMove(nice(r.next!.name)), when: isDeal(r) ? ux.whenIdle(idle(r)) : undefined };
  return { kind, text: ux.doQuiet };
}

/** Rank inside the to-do list: reach before fill before move; within a kind, new students and the longest waits first. */
const ORDER: Kind[] = ['reach', 'fill', 'move', 'waiting', 'quiet'];
export const rankOf = (k: Kind) => ORDER.indexOf(k);
export const urgency = (r: Row) => (isNew(r) ? 1e6 : 0) + (isDeal(r) ? 1e4 + idle(r) : 0);

// ---------------------------------------------------------------------------------------------------------------
// What a stage move sets off in Bitrix24, in plain words, from the journey specs. Shown before the move is made.
// ---------------------------------------------------------------------------------------------------------------
/** The answers a move to `stageId` still lacks, by the same rule the API refuses it with (crm/writes.go): what the
 *  record holds, with what goes along with the move on top. `asked` are the fields the person is being asked right now. */
export function moveGaps(portal: Portal | undefined, rec: { entityTypeId: number; values: Record<string, unknown>; required: Record<string, string[]> },
  stageId: string, sent: Record<string, unknown>, asked: string[] = []): string[] {
  const typeOf = (c: string) => fieldDef(portal, rec.entityTypeId, c)?.type;
  return (rec.required[stageId] || []).filter((c) => !asked.includes(c) && isEmpty(sent[c], typeOf(c)) && isEmpty(rec.values[c], typeOf(c)));
}

/** Fields by name, for people. A code the portal has no field for is one of the contract's details (crm/contract_info.go). */
export function fieldNames(portal: Portal | undefined, et: number, codes: string[], contractDetails: string): string {
  return [...new Set(codes.map((c) => nice(fieldDef(portal, et, c)?.label || contractDetails)))].join(', ');
}

export function effectsOf(stageId: string, semantics: string | undefined, ux: UXText): string[] {
  const e = ux.effects;
  const known: Record<string, string[]> = {
    'C9:EXECUTING': [e.contractKr],
    'C9:WON': [e.wonKr],
    'C7:PREPARATION': [e.consult],
    'C7:PREPAYMENT_INVOICE': [e.contract, e.invoice],
    'C7:WON': [e.wonMn],
    'C5:UC_8O3XVR': [e.consult],
    'C5:PREPARATION': [e.contract, e.invoice],
    'C5:WON': [e.wonD4],
    'DT1042_47:SUCCESS': [e.number],
    'DT1046_37:SUCCESS': [e.number],
  };
  if (known[stageId]) return known[stageId];
  if (semantics === 'failure') return [ux.effClose];
  return [ux.effGeneric];
}
