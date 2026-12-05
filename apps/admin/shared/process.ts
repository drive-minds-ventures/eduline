// How Bitrix24 moves a student on by itself. Most stage changes in this portal are made by automation triggers
// ("when this field says Тийм, move the card to the next stage"), read from the configuration export into
// portal.generated.json (scripts/import-schema.mjs). The dashboard follows the same rules instead of dragging the
// card past them: it asks for the answer the trigger waits for and writes it together with the move, so the
// Bitrix24 data says the same thing as the stage and the robots that read those fields (e-mails, documents) work.
//
// Bitrix24 stays in charge of the automation. Nothing here sends e-mails or creates items.
import { isEmpty, type Portal, type Trigger } from './portal';

/** Fields the eduline-forms worker owns (contract confirmation, personal form links). The dashboard never asks for
 *  them or writes them, even where a trigger watches them (C9 4.1 → 4.2 "Гэрээ баталгаажсан"). */
export const FORMS_OWNED = new Set([
  'UF_CRM_1795160621745', 'UF_CRM_1795160647816', 'UF_CRM_1795160668496', 'UF_CRM_1795160679776', 'UF_CRM_1795011715',
]);

/** A field the trigger waits for: filled in, or (with `value`) set to that list option. */
export interface Need { code: string; value?: string }
/** The trigger fires only while the field is NOT this option (e.g. stage 3 is closed to students whose parents
 *  stay in Korea illegally). */
export interface Guard { code: string; value: string }
export interface EntryRule {
  trigger: Trigger; need: Need[]; guards: Guard[];
  /** The trigger waits for an answer eduline-forms writes (the signed contract), not one the team gives. */
  byForms: boolean;
}

const FOLLOWED_OPS = new Set(['=', '!=', '!empty', 'empty']);

/** The one trigger that moves a record of type `et` into stage `to` (coming from `from`, when known), as the
 *  answers it waits for. Null when no trigger leads there, or when several do: those are different paths
 *  (e.g. "no dorm" or "dorm registered" both lead to the level test), and the person picks the path. */
export function entryRule(p: Portal | undefined, et: number, to: string, from?: string): EntryRule | null {
  const fits = (t: Trigger) => {
    const st = t.when.find((w) => w.field === 'STAGE_ID');
    if (!st || !from) return true;
    return st.op === '!=' ? st.value !== from : st.value === from;
  };
  const found = (p?.triggers || []).filter((t) => t.et === et && t.to === to && fits(t));
  if (found.length !== 1) return null;
  const t = found[0];
  const conds = t.when.filter((w) => w.field !== 'STAGE_ID');
  if (conds.some((w) => !FOLLOWED_OPS.has(w.op))) return null;
  // The export flattens "any of" groups into one list; a field that must equal two values at once is one of those.
  const eq = conds.filter((w) => w.op === '=');
  if (eq.some((a) => eq.some((b) => b.field === a.field && b.value !== a.value))) return null;
  const defs = p?.fields[String(et)] || {};
  // "seats = 0" and other number comparisons are counters Bitrix24 keeps, not an answer someone gives
  if (conds.some((w) => w.op === '=' && w.value !== undefined && !['enumeration', 'boolean'].includes(defs[w.field]?.type || ''))) return null;
  const need: Need[] = [];
  for (const w of conds) {
    if (FORMS_OWNED.has(w.field) || need.some((n) => n.code === w.field)) continue;
    if (w.op === '!empty') need.push({ code: w.field });
    else if (w.op === '=') {
      // A yes/no field exported without its value means "= Y"
      const value = w.value ?? (defs[w.field]?.type === 'boolean' ? 'Y' : undefined);
      need.push(value === undefined ? { code: w.field } : { code: w.field, value });
    }
  }
  const guards = conds.filter((w) => w.op === '!=' && w.value !== undefined && !FORMS_OWNED.has(w.field)).map((w) => ({ code: w.field, value: String(w.value) }));
  return { trigger: t, need, guards, byForms: conds.some((w) => FORMS_OWNED.has(w.field)) };
}

const truthy = (v: unknown) => v === true || v === 'Y' || v === 1 || v === '1';
const asList = (v: unknown) => (Array.isArray(v) ? v : [v]).filter((x) => x !== null && x !== undefined && x !== '').map(String);

/** Is this answer already what the trigger waits for? */
export function needMet(n: Need, value: unknown, type?: string): boolean {
  if (n.value === undefined) return !isEmpty(value, type);
  if (type === 'boolean') return truthy(value) === truthy(n.value);
  return asList(value).includes(n.value);
}

/** The guards this record breaks: Bitrix24 would never move it there by itself. */
export function guardsBroken(rule: EntryRule | null, values: Record<string, unknown>): Guard[] {
  return (rule?.guards || []).filter((g) => asList(values[g.code]).includes(g.value));
}

/** Extra answers worth asking in the same step, though the trigger doesn't wait for them: the e-mail Bitrix24 sends
 *  on arrival prints them (the Korean number e-mail names the carrier). */
export const ASK_ALSO: Record<string, string[]> = {
  'DT1042_47:SUCCESS': ['UF_CRM_9_KR_CARRIER', 'UF_CRM_9_KR_NUM_DATE'],
  'DT1046_37:SUCCESS': ['UF_CRM_11_KR_CARRIER', 'UF_CRM_11_KR_NUM_DATE'],
};

/** The value to start a step's form with: the option or "yes" the trigger waits for, and today for a date. */
export function startValue(n: Need, type?: string, today = new Date().toISOString().slice(0, 10)): unknown {
  if (n.value !== undefined) return type === 'boolean' ? (truthy(n.value) ? 'Y' : 'N') : n.value;
  if (type === 'date') return today;
  return undefined;
}
