// The school editor's logic without the screen: what a save sends, and what a save in the history changed.
import type { SchoolPageContent, SchoolPageProgram, SchoolRequirement } from '@eduline/api';

export type FullContent = Required<SchoolPageContent>;

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

/** The sections to send: only the changed ones, and only the changed programmes. Undefined when nothing changed. */
export function changedSections(was: FullContent, now: FullContent): SchoolPageContent | undefined {
  const out: Record<string, unknown> = {};
  for (const k of Object.keys(now) as (keyof FullContent)[]) {
    if (same(was[k], now[k])) continue;
    out[k] = k === 'programs' ? now.programs.filter((p, i) => !same(p, was.programs[i])) : now[k];
  }
  return Object.keys(out).length ? (out as SchoolPageContent) : undefined;
}

/** Tuition amounts that changed in place, with the programmes that still have the old amount. */
export function staleProgrammes(was: FullContent, now: FullContent): { was: number; now: number; count: number }[] {
  const kept = new Set(now.tuition.map((t) => t.perSemester));
  const out: { was: number; now: number; count: number }[] = [];
  if (was.tuition.length !== now.tuition.length) return out;
  was.tuition.forEach((t, i) => {
    const to = now.tuition[i].perSemester;
    // Another row still has the old amount: whose programmes these are isn't clear.
    if (!t.perSemester || !to || t.perSemester === to || t.group !== now.tuition[i].group || kept.has(t.perSemester) || out.some((x) => x.was === t.perSemester)) return;
    if (was.tuition.filter((x) => x.perSemester === t.perSemester).length > 1) return;
    const count = now.programs.filter((p) => !p.removed && p.tuition === t.perSemester).length;
    if (count) out.push({ was: t.perSemester, now: to, count });
  });
  return out;
}

export const withTuition = (programs: SchoolPageProgram[], was: number, now: number) =>
  programs.map((p) => (!p.removed && p.tuition === was ? { ...p, tuition: now } : p));

/** Another school's papers that this list doesn't have, keeping their codes: a student uploads a shared paper once. */
export function papersToCopy(mine: SchoolRequirement[], theirs: SchoolRequirement[]): SchoolRequirement[] {
  const have = new Set(mine.map((d) => d.code).filter(Boolean));
  return theirs.filter((d) => !have.has(d.code));
}

export type ChangeLine = { row?: string; field?: string; was?: string; now?: string; kind: 'added' | 'removed' | 'changed' };

type Row = Record<string, unknown>;
const isObj = (v: unknown): v is Row => !!v && typeof v === 'object' && !Array.isArray(v);
export const rowName = (r: Row) => String(r.nameMn || r.title || r.group || r.type || r.name || (r.n ? `#${r.n}` : '')).split('\n')[0];
const show = (v: unknown): string => {
  if (v === null || v === undefined || v === '') return '';
  if (typeof v === 'number') return v.toLocaleString('en-US');
  if (Array.isArray(v)) return v.map((x) => (isObj(x) ? Object.values(x).map(show).filter(Boolean).join(', ') : show(x))).join('; ');
  return isObj(v) ? Object.values(v).map(show).filter(Boolean).join(', ') : String(v);
};
const HIDDEN = new Set(['id', 'code']);

function fields(was: Row, now: Row, row?: string): ChangeLine[] {
  return [...new Set([...Object.keys(was), ...Object.keys(now)])].filter((k) => !HIDDEN.has(k) && !same(was[k], now[k]) && show(was[k]) !== show(now[k]))
    .map((k) => ({ row, field: k, was: show(was[k]), now: show(now[k]), kind: 'changed' as const }));
}

/** What one section's save changed, as lines to read. */
export function changeLines(was: unknown, now: unknown): ChangeLine[] {
  if (!Array.isArray(was) || !Array.isArray(now)) return fields(isObj(was) ? was : {}, isObj(now) ? now : {});
  const rest = [...(was as Row[])];
  const out: ChangeLine[] = [];
  const take = (find: (r: Row) => boolean) => { const i = rest.findIndex(find); return i < 0 ? undefined : rest.splice(i, 1)[0]; };
  const unmatched: Row[] = [];
  for (const r of now as Row[]) if (!take((x) => same(x, r))) unmatched.push(r);
  for (const r of unmatched) {
    const key = r.id || r.code;
    const old = take((x) => (key ? (x.id || x.code) === key : rowName(x) === rowName(r)));
    if (!old) out.push({ row: rowName(r), kind: 'added' });
    else if (!!old.removed !== !!r.removed) out.push({ row: rowName(r), kind: r.removed ? 'removed' : 'added' });
    else out.push(...fields(old, r, rowName(r)));
  }
  for (const r of rest) out.push({ row: rowName(r), kind: 'removed' });
  return out;
}
