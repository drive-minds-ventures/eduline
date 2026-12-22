// My colour rules for the spreadsheet: "when <column> <is / contains / …> then colour the row or the cell".
import type { Row } from '../lib';
import { raw, text, type Col, type Ctx } from '../sheet';
import { isEmpty } from '../../shared/portal';
import type { ColourRule, RuleOp, Tint } from '../prefs/data';
import { isObj, isTint } from './clean';

export const MAX_RULES = 10;
const OPS: RuleOp[] = ['is', 'contains', 'empty', 'filled', 'within', 'more', 'less'];

export const cleanRules = (v: unknown): ColourRule[] => (Array.isArray(v) ? v : [])
  .filter((r) => isObj(r) && typeof r.id === 'string' && typeof r.col === 'string' && OPS.includes(r.op) && isTint(r.tint) && (!needsWord(r.op) || (typeof r.value === 'string' && r.value !== '')))
  .slice(0, MAX_RULES).map((r) => ({ id: r.id, col: r.col, op: r.op, value: typeof r.value === 'string' ? r.value : undefined, tint: r.tint, scope: r.scope === 'cell' ? 'cell' : 'row' }));

export const needsWord = (op: RuleOp) => op !== 'empty' && op !== 'filled';
export const isDateType = (type: string) => type === 'date' || type === 'datetime';
const isNumber = (type: string) => ['integer', 'double', 'money'].includes(type);
/** Which conditions make sense for a column. For a date, "more than" means more than that many days ago. */
export function ruleOps(type: string): RuleOp[] {
  if (type === 'boolean') return ['filled', 'empty'];
  if (isDateType(type)) return ['within', 'more', 'empty', 'filled'];
  if (isNumber(type)) return ['more', 'less', 'is', 'empty', 'filled'];
  if (['stage', 'pipeline', 'employee', 'enumeration', 'iblock_element', 'crm_status'].includes(type)) return ['is', 'empty', 'filled'];
  return ['contains', 'is', 'empty', 'filled'];
}
/** Columns whose value is picked from a list rather than typed. */
export const isPick = (type: string) => ['stage', 'pipeline', 'employee', 'enumeration', 'iblock_element'].includes(type);

const day = (s: string) => Date.parse(`${s.slice(0, 10)}T00:00:00Z`);
/** Days from today to a date: 0 today, 3 in three days, -2 two days ago. */
export function daysTo(v: unknown, now = new Date()): number | null {
  const s = String(v ?? '');
  // A time with a zone falls on the viewer's own day
  const d = s.length > 10 && !Number.isNaN(Date.parse(s)) ? new Date(s).toLocaleDateString('en-CA') : s;
  const at = day(d);
  return Number.isNaN(at) ? null : Math.round((at - day(now.toLocaleDateString('en-CA'))) / 864e5);
}

export function ruleHit(rule: ColourRule, r: Row, col: Col, ctx: Ctx, now = new Date()): boolean {
  const v = raw(r, col.key);
  const empty = col.type === 'boolean' ? !(v === 'Y' || v === true || v === '1' || v === 1) : isEmpty(v, col.type);
  const want = (rule.value ?? '').trim();
  const n = Number(want);
  const num = Number(String(v ?? '').split('|')[0]);
  switch (rule.op) {
    case 'empty': return empty;
    case 'filled': return !empty;
    case 'contains': return !empty && text(r, col, ctx).toLowerCase().includes(want.toLowerCase());
    case 'is':
      if (empty) return false;
      if (isPick(col.type)) return [v].flat().some((x) => String(x) === want || (want === 'me' && String(x) === String(ctx.meId)));
      if (isNumber(col.type)) return num === n;
      return text(r, col, ctx).trim().toLowerCase() === want.toLowerCase();
    case 'within': { const d = daysTo(v, now); return !empty && d !== null && d >= 0 && d <= n; }
    case 'more': if (empty || Number.isNaN(n)) return false; if (isDateType(col.type)) { const d = daysTo(v, now); return d !== null && -d > n; } return num > n;
    case 'less': return !empty && !Number.isNaN(n) && num < n;
    default: return false;
  }
}

/** The colour of a row and of its cells. The first rule that fits wins, for the row and for each cell. */
export function tintsOf(rules: ColourRule[], r: Row, cols: Map<string, Col>, ctx: Ctx): { row?: Tint; cells?: Record<string, Tint> } {
  const out: { row?: Tint; cells?: Record<string, Tint> } = {};
  for (const rule of rules) {
    const col = cols.get(rule.col);
    if (!col || !ruleHit(rule, r, col, ctx)) continue;
    if (rule.scope === 'row') out.row ??= rule.tint;
    else (out.cells ||= {})[rule.col] ??= rule.tint;
  }
  return out;
}
