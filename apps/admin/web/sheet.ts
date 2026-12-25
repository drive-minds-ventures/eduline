// Spreadsheet logic: datasets, the built-in views, reading values, filtering, sorting, grouping, CSV.
import { usualDays } from './stageDays';
import { useQueries } from '@tanstack/react-query';
import { api } from './api';
import { daysSince, money, stageInfo, stageColor, type Row, type User, type Me } from './lib';
import { SHEET_TABS, DERIVED, DERIVED_FROM, MONEY_KEYS, hasContract, moneyOn, signedOn, type DealFacts, type SheetTab } from '../shared/sheetTabs';
import { CANCEL, CORRECTS, ENTRY, OWN_FIELDS, PARENT_PHONE, PER_LINE, PER_SCHOOL, SLOTS, isOwn, lineCode, ownDef, ownField } from '../shared/ownFields';
import { allMoney, lineMoney } from '../shared/sheetMoney';
import { D } from '../shared/sheetTabs';
import { LINE_FIELDS, ownValue } from './sheetLines';
import { itemSlot, schoolFields, MAJOR_FIELDS, type University } from './university';
import { PRESETS, LISTS, QUEUE_TEAMS, type Cond, type Preset, type SheetConfig, type L } from '../shared/presets';
import { isEmpty, pipelineOf, nextStage, requiredAt, SYSTEM_FIELDS, type FieldDef, type Portal } from '../shared/portal';
import { sensitiveGroup } from '../shared/sensitive';
import { canonScore, isScoreField } from '../shared/langScore';
import { editable, isHiddenField, topicOf, choiceSlot, otherNameFor, isOtherOption, OTHER_NAME_FIELDS, type FieldAt } from '../shared/fieldmeta';
import { sensitiveGroupsFor, teamScopes } from '../shared/perms';
import { phaseOf, type Phase } from '../shared/flows';
import { nice } from '../shared/text';
import type { Team } from '../shared/teams';

export interface Dataset { id: string; entityTypeId: number; categoryIds: number[]; readOnly: boolean; phase: Phase | null }

/** What a person can open as a table in this team: the team's pipelines (only their own students for consultants),
 *  and for managers the other teams' pipelines, read-only. */
export function datasetsFor(team: Team, me: Me): Dataset[] {
  const out = new Map<string, Dataset>();
  for (const s of teamScopes(me.persona, team)) {
    const ro = s.access === 'read' && me.persona.role !== 'admin';
    const id = `${s.entityTypeId}${ro ? ':ro' : ''}`;
    const d = out.get(id) || { id, entityTypeId: s.entityTypeId, categoryIds: [], readOnly: ro, phase: phaseOf(s.entityTypeId) };
    if (!d.categoryIds.includes(s.categoryId)) d.categoryIds.push(s.categoryId);
    out.set(id, d);
  }
  return [...out.values()];
}

/** "Deals · Үндсэн анги (kr)" for deals, "SPA · Үндсэн анги (kr)" for smart processes — the words people use in Bitrix24. */
export function datasetLabel(portal: Portal | undefined, d: Dataset, t: { datasetDeals: string }) {
  if (d.entityTypeId === 2) {
    const names = d.categoryIds.map((c) => nice((portal && pipelineOf(portal, 2, c)?.name) || String(c))).join(', ');
    return `${t.datasetDeals} · ${names}`;
  }
  if (d.entityTypeId === 31) return t.datasetDeals === 'Deals' ? 'Invoices' : 'Нэхэмжлэх';
  return `SPA · ${nice(portal?.types[String(d.entityTypeId)]?.title || String(d.entityTypeId))}`;
}

const l = (mn: string, en: string, ko: string): L => ({ mn, en, ko });

/** Built-in views. "hand" ones are written in shared/presets.ts; "stage" ones are made here, one per stage. */
export type WebPreset = Preset & { group?: string; kind?: 'hand' | 'stage' | 'list' | 'tab'; phase?: Phase | null; color?: string };

const shortPipe = (portal: Portal, et: number, cat: number) => {
  const n = nice(pipelineOf(portal, et, cat)?.name || String(cat));
  const m = n.match(/\(([^)]*)\)\s*$/);
  return m && /\d/.test(m[1]) ? m[1] : n;
};

/** One view per stage of the team's own pipelines: the students in that stage, with what the next stage needs. */
function stagePresets(datasets: Dataset[], portal: Portal): WebPreset[] {
  const out: WebPreset[] = [];
  for (const d of datasets) {
    if (d.readOnly || !d.phase) continue;
    for (const cat of d.categoryIds) {
      const pipe = pipelineOf(portal, d.entityTypeId, cat);
      if (!pipe) continue;
      for (const st of pipe.stages.filter((x) => x.semantics === 'process')) {
        const next = nextStage(pipe, st.id);
        const need = next ? requiredAt(portal, d.entityTypeId, cat, next.id).filter((c) => c.startsWith('UF_')) : [];
        const name = nice(st.name);
        out.push({
          id: `st-${st.id}`, kind: 'stage', phase: d.phase, icon: 'circle', color: stageColor(st.color),
          group: d.entityTypeId === 2 ? nice(pipe.name) : shortPipe(portal, d.entityTypeId, cat),
          name: l(name, name, name), dataset: d.id, filters: [{ field: 'STAGE', op: 'is', value: [st.id] }],
          columns: ['PHONE', 'DAYS_IN_STAGE', ...need.slice(0, 3), 'UPDATED'], sort: { key: 'DAYS_IN_STAGE', dir: -1 },
        });
      }
    }
  }
  return out;
}

/** The tabs under the table, as views (they are found by id like the panel's own). */
export const tabsFor = (team: Team, datasets: Dataset[]): (SheetTab & WebPreset)[] =>
  (SHEET_TABS[team.id] || []).filter((p) => datasets.some((d) => d.id === p.dataset)).map((p) => ({ ...p, kind: 'tab' as const, phase: null }));

export function presetsFor(team: Team, portal: Portal | undefined, datasets: Dataset[]): WebPreset[] {
  const phaseOfDs = (id: string) => datasets.find((d) => d.id === id)?.phase ?? null;
  const lists: WebPreset[] = (LISTS[team.id] || []).filter((p) => datasets.some((d) => d.id === p.dataset)).map((p) => ({ ...p, kind: 'list', phase: null }));
  if (PRESETS[team.id]) {
    const hand: WebPreset[] = PRESETS[team.id].filter((p) => datasets.some((d) => d.id === p.dataset)).map((p) => ({ ...p, kind: 'hand', phase: phaseOfDs(p.dataset) }));
    return team.workspace === 'consultant' && portal ? [...hand, ...stagePresets(datasets, portal), ...lists] : [...hand, ...lists];
  }
  if (!QUEUE_TEAMS.includes(team.id) || !portal) return [];
  const out: WebPreset[] = [];
  const cols = team.workspace === 'payments' ? ['PHONE', 'DAYS_IN_STAGE', 'OPPORTUNITY', 'ASSIGNED'] : ['PHONE', 'DAYS_IN_STAGE', 'ASSIGNED', 'UPDATED'];
  for (const s of team.scopes) {
    const pipe = pipelineOf(portal, s.entityTypeId, s.categoryId);
    if (!pipe) continue;
    const stages = s.stages || pipe.stages.filter((x) => x.semantics === 'process').map((x) => x.id);
    for (const id of stages) {
      const st = pipe.stages.find((x) => x.id === id);
      if (!st || out.some((p) => p.id === `q-${id}`)) continue;
      const name = nice(st.name);
      // A stage the team only watches (read) lives in the read-only dataset ("1042:ro"), unless the person is an admin
      const ds = datasets.filter((d) => d.entityTypeId === s.entityTypeId && d.categoryIds.includes(s.categoryId));
      const dataset = (ds.find((d) => d.readOnly === (s.access === 'read')) || ds[0])?.id || String(s.entityTypeId);
      out.push({ id: `q-${id}`, icon: 'inbox', kind: 'hand', phase: phaseOf(s.entityTypeId), group: nice(pipe.name), color: stageColor(st.color), name: l(name, name, name), dataset, filters: [{ field: 'STAGE', op: 'is', value: [id] }], columns: cols, sort: { key: 'DAYS_IN_STAGE', dir: -1 } });
    }
  }
  const first = out[0]?.dataset || '2';
  out.push({ id: 'q-long', icon: 'alarm-clock', kind: 'hand', phase: null, group: '', name: l(`${usualDays()}+ хоног хүлээсэн`, `Waiting ${usualDays()}+ days`, `${usualDays()}일 이상 대기`), dataset: first, filters: [{ field: 'DAYS_IN_STAGE', op: 'gte', value: usualDays() }], columns: ['PHONE', 'STAGE', 'DAYS_IN_STAGE', 'ASSIGNED'], sort: { key: 'DAYS_IN_STAGE', dir: -1 } });
  return out;
}

export const allView = (d: Dataset): SheetConfig => ({ dataset: d.id, filters: [], columns: ['PHONE', 'STAGE', 'DAYS_IN_STAGE', 'ASSIGNED', 'UPDATED'] });

// ---------- fields available in a dataset
export const BASIC = ['STAGE', 'ASSIGNED', 'DAYS_IN_STAGE', 'PHONE', 'EMAIL', 'UPDATED', 'CREATED', 'OPPORTUNITY', 'PIPELINE', 'TITLE'];
/** The student's own fields every team may use; their UF_ fields are added by visibleContactFields. */
export const CONTACT_BASIC = ['CONTACT.LAST_NAME', 'CONTACT.NAME', 'CONTACT.BIRTHDATE'];
const BASIC_TYPE: Record<string, string> = {
  STAGE: 'stage', ASSIGNED: 'employee', DAYS_IN_STAGE: 'integer', PHONE: 'string', EMAIL: 'string', UPDATED: 'datetime', CREATED: 'datetime',
  OPPORTUNITY: 'double', PIPELINE: 'pipeline', TITLE: 'string', 'PARENT.STAGE': 'stage', NAME: 'string',
  LINE: 'integer', CANCELLED: 'boolean', SIGNED: 'date', CONTRACT: 'boolean', OWED: 'money', CONTRACT_NO: 'string', EXAM_FEES: 'money', TOTAL_DUE: 'money', RECEIVED: 'money', SCHOOL: 'string', MAJOR: 'string',
  'CONTACT.LAST_NAME': 'string', 'CONTACT.NAME': 'string', 'CONTACT.SECOND_NAME': 'string', 'CONTACT.BIRTHDATE': 'date',
};

/** Basic columns that can be typed in, and the field each is kept in (the student's own, or the record's). */
export const WRITES_TO: Record<string, { code: string; contact?: true }> = { PHONE: { code: 'PHONE', contact: true }, EMAIL: { code: 'EMAIL', contact: true }, ASSIGNED: { code: 'ASSIGNED_BY_ID' } };

export interface Col { key: string; label: string; /** Bitrix24's name, when a tab shows a shorter one */ fullLabel?: string; type: string; def?: FieldDef; parent?: boolean; contact?: boolean }

export function visibleFields(portal: Portal | undefined, me: Me, et: number): [string, FieldDef][] {
  const allowed = sensitiveGroupsFor(me.persona);
  return Object.entries(portal?.fields[String(et)] || {}).filter(([code, f]) => {
    if (!code.startsWith('UF_') || f.type === 'file') return false;
    if (isHiddenField(f)) return false; // retired or replaced fields
    if (OTHER_NAME_FIELDS.has(code)) return false; // shown inside the school's own cell
    const g = sensitiveGroup(code, f.label, f.type);
    return !g || allowed.includes(g);
  });
}

/** The student's (contact's) own UF_ fields this person may see. */
export function visibleContactFields(portal: Portal | undefined, me: Me): [string, FieldDef][] {
  const allowed = sensitiveGroupsFor(me.persona);
  return Object.entries(portal?.fields['3'] || {}).filter(([code, f]) => {
    if (!code.startsWith('UF_') || f.type === 'file' || isHiddenField(f)) return false;
    const g = sensitiveGroup(code, f.label, f.type);
    return !g || allowed.includes(g);
  });
}

/** Which record a sheet cell writes to, for the picker's option rules: the student, the parent deal or the row itself.
 *  A deal's pipeline is read from its stage ("C7:NEW" is pipeline 7, "NEW" is pipeline 0). */
export function cellAt(r: Row, col: Col): FieldAt {
  if (col.contact) return { et: 3, code: col.key.slice(8) };
  if (col.parent) {
    const m = /^C(\d+):/.exec(r.parent?.stageId || '');
    return { et: 2, code: col.key.slice(7), category: r.parent ? (m ? Number(m[1]) : 0) : undefined };
  }
  return { et: r.entityTypeId, code: col.key, category: r.categoryId };
}

/** The same for many rows at once (fill a column): the pipeline counts only when all rows share it. */
export function cellsAt(rows: Row[], col: Col): FieldAt | undefined {
  const ats = rows.map((r) => cellAt(r, col));
  if (!ats.length) return undefined;
  const [first] = ats;
  if (ats.some((a) => a.et !== first.et)) return undefined;
  return ats.every((a) => a.category === first.category) ? first : { et: first.et, code: first.code };
}

export function colInfo(portal: Portal | undefined, et: number, key: string, cols: Record<string, string>): Col {
  if (isOwn(key)) {
    const def = ownDef(key, cols.LANG === 'en' ? 'en' : cols.LANG === 'ko' ? 'ko' : 'mn');
    return { key, label: def?.label || key, type: def?.type || 'string', def };
  }
  if (key.startsWith('CONTACT.')) {
    const code = key.slice(8);
    if (BASIC_TYPE[key]) return { key, label: cols[key] || code, type: BASIC_TYPE[key], contact: true, def: { label: cols[key] || code, type: BASIC_TYPE[key], multiple: false, mandatory: false } };
    const def = portal?.fields['3']?.[code];
    return { key, label: def?.label || code, type: def?.type || 'string', def, contact: true };
  }
  if (key === 'COMMENTS') return { key, label: cols.COMMENTS || 'Notes', type: 'text', def: SYSTEM_FIELDS.COMMENTS };
  if (key.startsWith('PARENT.')) {
    const code = key.slice(7);
    if (code === 'STAGE') return { key, label: cols['PARENT.STAGE'], type: 'stage', parent: true };
    const def = portal?.fields['2']?.[code];
    return { key, label: `${cols.DEAL || 'Deal'} · ${def?.label || code}`, type: def?.type || 'string', def, parent: true };
  }
  // The phone, e-mail and consultant are typed in like any other cell; the server puts them where Bitrix24 keeps them
  if (WRITES_TO[key]) return { key, label: cols[key] || key, type: BASIC_TYPE[key], def: { label: cols[key] || key, type: BASIC_TYPE[key], multiple: false, mandatory: false } };
  if (BASIC_TYPE[key]) return { key, label: cols[key] || key, type: BASIC_TYPE[key] };
  const def = portal?.fields[String(et)]?.[key] || SYSTEM_FIELDS[key];
  return { key, label: def?.label || key, type: def?.type || 'string', def };
}

// ---------- values
/** What the derived columns (contract date, contract made, left to pay) are worked out from; deals only. */
export const dealFacts = (r: Row): DealFacts => ({ stageId: r.stageId, createdTime: r.createdTime, opportunity: r.opportunity, values: r.values || {}, own: r.own });
/** The deal's own field a cell stands for: on a university item, the one of the item's school slot; on the tab with a row
 *  per school, the row's line. */
export const ownCode = (r: Row, key: string): string | null => {
  if (CORRECTS[key]) return r.entityTypeId === 2 ? CORRECTS[key] : null;
  if (r.entityTypeId === 2) return key === 'OWN_ROUND' ? `${key}_${r.line ?? 1}` : PER_LINE.includes(key) ? lineCode(key, r.line ?? 1) : key;
  if (!PER_SCHOOL[key]) return key;
  const n = itemSlot(r);
  return n ? `${key}_${n}` : null;
};
/** Without the emptied cells, so a worked-out value shows again. */
const typed = (own?: Record<string, string>) => Object.fromEntries(Object.entries(own || {}).filter(([, v]) => v !== ''));
export function raw(r: Row, key: string): unknown {
  switch (key) {
    case 'NAME': return r.contact?.name || r.title;
    case 'TITLE': return r.title;
    case 'STAGE': return r.stageId;
    case 'ASSIGNED': return r.assignedById;
    case 'DAYS_IN_STAGE': return daysSince(r.movedTime || r.updatedTime);
    case 'PHONE': return r.contact?.phone || '';
    case 'EMAIL': return r.contact?.email || '';
    case 'UPDATED': return r.updatedTime;
    case 'CREATED': return r.createdTime;
    case 'OPPORTUNITY': return r.opportunity;
    case 'PIPELINE': return `${r.entityTypeId}:${r.categoryId}`;
    case 'SIGNED': { if (r.entityTypeId !== 2) return null; const { date } = signedOn(dealFacts(r)); return date || null; }
    case 'CONTRACT_NO': return r.own?.[CORRECTS.CONTRACT_NO] || r.contractCode || null;
    case 'LINE': return r.line ?? null;
    case 'CANCELLED': { const v = r.entityTypeId === 2 ? ownValue(r, CANCEL) : null; return v && (!r.line || v === 'all' || v === String(r.line)) ? 'Y' : 'N'; }
    case 'CONTRACT': return r.entityTypeId === 2 && hasContract(dealFacts(r)) ? 'Y' : 'N';
    case 'OWED': case 'EXAM_FEES': case 'TOTAL_DUE': case 'RECEIVED': {
      if (r.entityTypeId !== 2) return null;
      let n: number;
      if (r.auto) {
        const vals = { ...r.auto, ...typed(r.own) };
        const m = r.line ? lineMoney(vals, undefined, r.line) : allMoney(vals, []);
        n = key === 'EXAM_FEES' ? m.exam : key === 'TOTAL_DUE' ? m.due : key === 'RECEIVED' ? m.received : m.owed;
        // A line shows its zeros, as the team's sheet does
        if (r.line) return `${n}|${r.currencyId || 'KRW'}`;
      } else n = moneyOn(dealFacts(r))[MONEY_KEYS[key]];
      return n ? `${n}|${r.currencyId || ''}` : null;
    }
    // A university item keeps its school and major in the fields of its own slot
    case 'SCHOOL': { if (r.entityTypeId === 2) return (r.line && r.values?.[D.schools[r.line - 1]]) || null; const n = itemSlot(r); return n ? r.values?.[schoolFields(r.entityTypeId)[n - 1]] ?? null : null; }
    case 'MAJOR': { const n = itemSlot(r); return n ? r.values?.[MAJOR_FIELDS[r.entityTypeId]?.[n - 1]] ?? null : null; }
    case 'PARENT.STAGE': return r.parent?.stageId ?? null;
    default:
      if (isOwn(key)) { const code = ownCode(r, key); return code ? ownValue(r, code) : null; }
      if (key.startsWith('CONTACT.')) return r.contact?.values?.[key.slice(8)] ?? null;
      if (key.startsWith('PARENT.')) return r.parent?.values?.[key.slice(7)] ?? null;
      return r.values?.[key] ?? null;
  }
}

export interface Ctx { portal?: Portal; users?: User[]; options: Record<number, Map<string, string>>; meId: number | null; universityOf?: (r: Row) => University | null; manager?: boolean }

/** Whether this column can be typed in at all (each row decides for itself too). */
export const writableCol = (c: Col, ctx: Pick<Ctx, 'manager'>) => editable(c.def) && (!c.parent || !!ctx.manager)
  && (c.parent ? c.key.startsWith('PARENT.UF_') : c.key === 'ASSIGNED' ? !!ctx.manager : !!WRITES_TO[c.key] || (isOwn(c.key) ? !ownField(c.key)?.manager || !!ctx.manager : c.key.startsWith('UF_') || !!c.contact || c.key === 'COMMENTS'));

/** What Mongolia's teams follow after the contract (Seoul's register has none of it). */
const AFTER_CONTRACT = /^OWN_(SCHOLAR_|ESSAY|EMBASSY|NOTARY|EXTRA)/;
/** The columns that aren't fields of the record: worked out here, or kept by the teams on the student's deal. */
export function teamColumns(d: Pick<Dataset, 'entityTypeId' | 'categoryIds'>): string[] {
  const d2 = d.categoryIds.some((c) => c === 7 || c === 9);
  if (d.entityTypeId === 2) {
    if (!d2 && !d.categoryIds.includes(5)) return []; // the training centre and Customer Center make no such contracts
    const kr = d.categoryIds.includes(9);
    // Seoul keeps a register of its own; Mongolia's teams write the student's rounds, exam fees and payments
    const own = OWN_FIELDS.map((f) => f.code).filter((c) => (kr ? !AFTER_CONTRACT.test(c) : /^OWN_(PARENT_PHONE|PAY_|TRANSLATE|TR_)/.test(c) || AFTER_CONTRACT.test(c) || (d2 && /^OWN_(ENTRY|ROUND|EXAM_FEE_[1-5])/.test(c))));
    if (kr) return ['LINE', 'SCHOOL', 'CANCELLED', 'SIGNED', 'CONTRACT_NO', 'CONTRACT', 'EXAM_FEES', 'TOTAL_DUE', 'RECEIVED', 'OWED', 'OWN_EXAM_FEE', 'OWN_ROUND', ...own.filter((c) => !Object.values(CORRECTS).includes(c) && !/^OWN_S\d_/.test(c))];
    return ['SIGNED', 'CONTRACT_NO', 'CONTRACT', ...(d2 ? ['EXAM_FEES'] : []), 'TOTAL_DUE', 'RECEIVED', 'OWED', ...own];
  }
  if (d.entityTypeId === 1046 || d.entityTypeId === 1050) return ['SCHOOL', 'MAJOR', 'OWN_ROUND', 'OWN_EXAM_FEE', ...(d.entityTypeId === 1046 ? ['OWN_SCHOLAR'] : []), ENTRY, PARENT_PHONE];
  return d.entityTypeId === 1042 ? [PARENT_PHONE] : [];
}

/** Loads the options of every list-type field (schools, programs…) these columns use. */
export function useOptions(cols: Col[]) {
  const ids = [...new Set(cols.filter((c) => c.type === 'iblock_element' && c.def?.iblockId).map((c) => c.def!.iblockId!))];
  const qs = useQueries({ queries: ids.map((id) => ({ queryKey: ['list-options', id], staleTime: 3600_000, queryFn: () => api.get<{ id: string; value: string }[]>(`/api/list-options/${id}`) })) });
  const out: Record<number, Map<string, string>> = {};
  ids.forEach((id, i) => { out[id] = new Map((qs[i].data || []).map((o) => [o.id, o.value])); });
  return out;
}

const asList = (v: unknown) => (Array.isArray(v) ? v : v === null || v === undefined || v === '' ? [] : [v]);

/** One value of a column as plain text; the row is only needed for a school typed in beside "Бусад". */
export function valueText(x: unknown, col: Col, ctx: Ctx, r?: Row): string {
  if (x === null || x === undefined || x === '') return '';
  switch (col.type) {
    case 'stage': return stageInfo(ctx.portal, String(x)).name;
    case 'pipeline': { const [et, c] = String(x).split(':').map(Number); return nice((ctx.portal && pipelineOf(ctx.portal, et, c)?.name) || ''); }
    case 'employee': return ctx.users?.find((u) => u.id === Number(x))?.name || `#${x}`;
    case 'enumeration': return col.def?.items?.find((i) => i.id === String(x))?.value ?? String(x);
    case 'iblock_element': {
      const label = ctx.options[col.def?.iblockId || 0]?.get(String(x)) ?? `#${x}`;
      // A school set to "Бусад …" shows the name typed beside it
      const nm = otherNameFor(col.key);
      const typed = nm ? String((r && raw(r, nm)) ?? '').trim() : '';
      return typed && isOtherOption(label) ? `${typed} (Бусад)` : label;
    }
    case 'boolean': return x === 'Y' || x === true || x === '1' ? '✓' : '';
    case 'money': return money(x);
    case 'date': case 'datetime': return String(x).slice(0, 10);
    // "topik 3" and "ТОПИК-3" group and filter as one "TOPIK 3"
    default: return isScoreField(col.key) ? canonScore(x) : String(x);
  }
}

/** The value as plain text, for sorting, grouping, searching and CSV. */
export function text(r: Row, col: Col, ctx: Ctx): string {
  if (col.key === 'SCHOOL' && r.line) return r.schools?.[r.line - 1] || '';
  if (col.key === 'SCHOOL') return ctx.universityOf?.(r)?.name ?? '';
  return asList(raw(r, col.key)).map((x) => valueText(x, col, ctx, r)).filter(Boolean).join(', ');
}

export function sortValue(r: Row, col: Col, ctx: Ctx): string | number {
  const v = raw(r, col.key);
  if (col.type === 'integer' || col.type === 'double') return Number(v) || 0;
  if (col.type === 'money') return Number(String(v ?? '').split('|')[0]) || 0;
  if (col.type === 'stage') { const i = stageInfo(ctx.portal, String(v)); return (i.pipeline?.categoryId ?? 0) * 100000 + (i.stage?.sort ?? 0); }
  return text(r, col, ctx).toLowerCase();
}

// ---------- filters
const bool = (x: unknown) => (x === 'Y' || x === true || x === '1' || x === 1 ? 'Y' : 'N');

/** "2026-12" for this month (0), "2026-11" for last month (-1), in local time. */
export function monthKey(offset: number, now = new Date()) {
  const d = new Date(now.getFullYear(), now.getMonth() + offset, 1);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
}
/** The month a date or a date-time falls in, on the viewer's own calendar ("2026-11-30T20:00:00Z" is December in Seoul). */
export function monthOf(v: unknown): string {
  const s = String(v ?? '');
  if (s.length <= 10) return s.slice(0, 7);
  const d = new Date(s);
  return Number.isNaN(d.getTime()) ? s.slice(0, 7) : monthKey(0, d);
}

export function matches(r: Row, c: Cond, col: Col, ctx: Ctx): boolean {
  const v = raw(r, c.field);
  const wanted = asList(c.value).map((x) => (x === 'me' ? String(ctx.meId) : String(x)));
  const vals = col.type === 'boolean' ? [bool(v)] : asList(v).map(String);
  switch (c.op) {
    case 'is': return vals.length ? vals.some((x) => wanted.includes(x)) : wanted.includes('');
    case 'oneOf': return wanted.includes(text(r, col, ctx));
    case 'isNot': return !vals.some((x) => wanted.includes(x));
    case 'empty': return col.type === 'boolean' ? bool(v) === 'N' : isEmpty(v);
    case 'notEmpty': return col.type === 'boolean' ? bool(v) === 'Y' : !isEmpty(v);
    case 'contains': return text(r, col, ctx).toLowerCase().includes(String(c.value ?? '').toLowerCase());
    case 'gte': return Number(String(v ?? '').split('|')[0]) >= Number(c.value);
    case 'lte': return Number(String(v ?? '').split('|')[0]) <= Number(c.value);
    case 'before': return !!v && String(v).slice(0, 10) < String(c.value);
    case 'after': return !!v && String(v).slice(0, 10) > String(c.value);
    case 'withinDays': return !!v && daysSince(String(v)) <= Number(c.value);
    case 'on': return !!v && String(v).slice(0, 10) === String(c.value);
    case 'next': { if (!v) return false; const d = (Date.parse(String(v).slice(0, 10)) - Date.parse(new Date().toISOString().slice(0, 10))) / 864e5; return d >= 0 && d <= Number(c.value); }
    case 'olderThan': return !!v && daysSince(String(v)) > Number(c.value);
    case 'inMonth': return !!v && monthOf(v) === monthKey(Number(c.value));
    case 'month': return wanted.includes(monthOf(v));
    default: return true;
  }
}

/** Which operators make sense for a field type. */
export function opsFor(type: string): Cond['op'][] {
  switch (type) {
    case 'stage': case 'pipeline': return ['is', 'isNot'];
    case 'employee': case 'enumeration': case 'iblock_element': case 'crm_status': return ['is', 'isNot', 'empty', 'notEmpty'];
    case 'boolean': return ['notEmpty', 'empty'];
    case 'date': case 'datetime': return ['on', 'next', 'withinDays', 'olderThan', 'before', 'after', 'empty', 'notEmpty'];
    case 'integer': case 'double': case 'money': return ['gte', 'lte', 'empty', 'notEmpty'];
    default: return ['contains', 'empty', 'notEmpty'];
  }
}

// ---------- a column's header filter: tick the values you want to see
/** How ticked values are kept: the record's own ids, the shown text, whole months, or only filled / blank. */
export function pickOp(col: Col): 'is' | 'oneOf' | 'month' | 'filled' {
  switch (col.type) {
    case 'stage': case 'pipeline': case 'employee': case 'enumeration': case 'crm_status': case 'boolean': return 'is';
    // "Бусад" stands for many schools, so those columns go by the name shown
    case 'iblock_element': return otherNameFor(col.key) ? 'oneOf' : 'is';
    case 'date': case 'datetime': return 'month';
    case 'text': case 'file': return 'filled';
    default: return 'oneOf';
  }
}
const FILLED = 'filled';
function pickKeys(r: Row, col: Col, ctx: Ctx): string[] {
  const v = raw(r, col.key);
  switch (pickOp(col)) {
    case 'is': { const k = col.type === 'boolean' ? [bool(v)] : asList(v).map(String); return k.length ? k : ['']; }
    case 'month': return [monthOf(v)];
    case 'filled': return [isEmpty(v) ? '' : FILLED];
    default: return [text(r, col, ctx)];
  }
}

/** A line in the header's list. Values that read the same ("Амжилттай" in two pipelines) share one. An empty label is a blank cell. */
export interface PickItem { keys: string[]; label: string; n: number; color?: string | null }
/** The values these rows have in a column, with how many rows have each, in the order people expect; blank comes last. */
export function pickList(rows: Row[], col: Col, ctx: Ctx, picked: string[] = []): PickItem[] {
  const op = pickOp(col);
  const labelOf = (k: string) => (!k || op === 'oneOf' || op === 'filled' || col.type === 'boolean' ? k : op === 'month' ? k.replace('-', '.') : valueText(k, col, ctx) || k);
  const out = new Map<string, PickItem & { rank: string | number }>();
  const add = (k: string) => {
    const label = labelOf(k);
    let p = out.get(label);
    if (!p) {
      const st = col.type === 'stage' ? stageInfo(ctx.portal, k) : null;
      const rank = st ? (st.pipeline?.categoryId ?? 0) * 100000 + (st.stage?.sort ?? 0)
        : col.type === 'enumeration' ? (col.def?.items || []).findIndex((i) => i.id === k)
        : ['integer', 'double', 'money'].includes(col.type) ? Number(label.replace(/[^\d.-]/g, '')) || 0 : label;
      p = { keys: [], label, n: 0, rank, ...(st ? { color: st.stage?.color } : {}) };
      out.set(label, p);
    }
    if (!p.keys.includes(k)) p.keys.push(k);
    return p;
  };
  for (const r of rows) for (const p of new Set(pickKeys(r, col, ctx).map(add))) p.n++;
  picked.forEach(add); // a ticked value stays in the list when no row has it any more
  const dir = op === 'month' ? -1 : 1; // the newest month first
  return [...out.values()].sort((a, b) => (!a.label ? 1 : !b.label ? -1
    : (typeof a.rank === 'number' && typeof b.rank === 'number' ? a.rank - b.rank : String(a.rank).localeCompare(String(b.rank), 'mn')) * dir))
    .map(({ rank: _, ...p }) => p);
}
/** What is ticked, given the column's filter. */
export function pickedOf(c: Cond | undefined, col: Col, ctx: Pick<Ctx, 'meId'>): string[] {
  if (!c) return [];
  const op = pickOp(col);
  if (c.op === op) return (Array.isArray(c.value) ? c.value : [c.value]).map((x) => (x === 'me' ? String(ctx.meId) : String(x ?? '')));
  if (col.type === 'boolean') return c.op === 'empty' ? ['N'] : c.op === 'notEmpty' ? ['Y'] : [];
  return c.op === 'empty' ? [''] : c.op === 'notEmpty' && op === 'filled' ? [FILLED] : [];
}
/** The filter for what is ticked; nothing ticked is no filter. */
export function pickCond(col: Col, keys: string[]): Cond | null {
  const op = pickOp(col);
  if (!keys.length || (op === 'filled' && keys.length > 1)) return null;
  if (op === 'filled') return { field: col.key, op: keys[0] ? 'notEmpty' : 'empty' };
  return { field: col.key, op, value: keys };
}

// ---------- grouping
const GROUP_TYPES = ['stage', 'employee', 'enumeration', 'iblock_element', 'boolean', 'pipeline', 'date', 'datetime', 'crm_status'];
export const isDateCol = (c: Col) => c.type === 'date' || c.type === 'datetime';
export const groupable = (c: Col) => GROUP_TYPES.includes(c.type) || c.key === 'SCHOOL' || c.key === 'MAJOR';
/** Grouping by a column; dates go month by month unless asked otherwise, a heading per day would be all headings. */
export const groupOn = (c?: Col): Pick<SheetConfig, 'groupBy' | 'groupMonth'> => ({ groupBy: c?.key, groupMonth: c && isDateCol(c) ? true : undefined });
/** The heading a row stands under; '-' when the cell is empty. */
export function groupOf(r: Row, col: Col, ctx: Ctx, byMonth?: boolean): string {
  if (isDateCol(col) && byMonth) return monthOf(raw(r, col.key)).replace('-', '.') || '-';
  return text(r, col, ctx) || '-';
}

export const needsValue = (op: Cond['op']) => !['empty', 'notEmpty'].includes(op);

// ---------- columns the server must send
export function serverColumns(cfg: SheetConfig, shown: string[] = cfg.columns) {
  const base = [...shown, ...cfg.filters.map((f) => f.field), ...(cfg.groupBy ? [cfg.groupBy] : []), ...(cfg.sort ? [cfg.sort.key] : [])];
  // School columns bring their "Бусад" name field along, so the cell can show the real name
  const keys = [...base, ...base.map((k) => otherNameFor(k)).filter((k): k is string => !!k),
    ...(base.some((k) => (DERIVED as readonly string[]).includes(k)) ? DERIVED_FROM : []),
    ...(base.includes('MAJOR') ? MAJOR_FIELDS[Number(cfg.dataset.split(':')[0])] || [] : [])];
  const own = base.some((k) => isOwn(k) || k in MONEY_KEYS || (DERIVED as readonly string[]).includes(k));
  // A Seoul deal's own columns are worked out from its schools, degree and language test
  if (own && cfg.dataset.split(':')[0] === '2') keys.push(...LINE_FIELDS);
  return {
    columns: [...new Set(keys.filter((k) => k.startsWith('UF_') || k === 'COMMENTS'))],
    parentColumns: [...new Set(keys.filter((k) => k.startsWith('PARENT.UF_')).map((k) => k.slice(7)))],
    contactColumns: [...new Set(keys.filter((k) => k.startsWith('CONTACT.')).map((k) => k.slice(8)))],
    own,
  };
}

// ---------- the full view: the columns a team's spreadsheet would have, from the journey's own fields
/** Student identity first, then university choice and intake, then every field a stage requires (in journey order),
 *  then the ⭐ fields consultants track, then notes. Capped so the table stays usable. */
export function journeyColumns(portal: Portal | undefined, d: Dataset, me: Me): string[] {
  if (!portal) return [];
  const et = d.entityTypeId;
  const visible = new Map(visibleFields(portal, me, et));
  const out: string[] = ['CONTACT.LAST_NAME', 'CONTACT.NAME', 'CONTACT.BIRTHDATE'];
  const sex = visibleContactFields(portal, me).find(([, f]) => /^хүйс$/i.test(f.label.trim()));
  if (sex) out.push(`CONTACT.${sex[0]}`);
  out.push('PHONE', 'STAGE', 'DAYS_IN_STAGE', 'ASSIGNED');
  const required: string[] = [];
  for (const cat of d.categoryIds) {
    const pipe = pipelineOf(portal, et, cat);
    for (const st of [...(pipe?.stages || [])].filter((x) => x.semantics !== 'failure').sort((a, b) => a.sort - b.sort)) {
      for (const c of requiredAt(portal, et, cat, st.id)) if (visible.has(c) && !required.includes(c)) required.push(c);
    }
  }
  const early = (c: string) => { const f = visible.get(c)!; const tp = topicOf(f.label, f.type).id; return tp === 'choice' || tp === 'intake'; };
  const tracked = [...visible.entries()].filter(([c, f]) => /[⭐❤]/u.test(f.label) && f.type !== 'file' && !required.includes(c)).map(([c]) => c);
  const choice1 = [...visible.entries()].filter(([, f]) => choiceSlot(f.label)?.n === 1).map(([c]) => c);
  const ordered = [...new Set([...choice1, ...required.filter(early), ...required.filter((c) => !early(c)), ...tracked])];
  out.push(...ordered.slice(0, 30));
  if (et === 2) out.push('COMMENTS');
  return out.filter((k, i) => out.indexOf(k) === i);
}

// ---------- colours for answers, like the green PAID / red NO cells in the teams' spreadsheets
const GOOD = /^(тийм|yes|y$|төлсөн|paid|тэнцсэн|pass|илгээсэн|бүрэн|хийгдсэн|хийсэн|гарсан|баталгаажсан|орсон|авсан|ирсэн|approved|амжилттай|байгуулсан|элсэн орсон|явна|өгсөн|✓)/i;
const BAD = /^(үгүй|no$|n$|төлөөгүй|тэнцээгүй|татгалзсан|цуцалсан|cancel|амжилтгүй|гараагүй|дутуу|ороогүй|ирээгүй|илгээгээгүй|явахаа больсон|хийгээгүй|хийгдээгүй|байгуулаагүй)/i;
export type Tone = 'good' | 'bad' | 'wait' | 'none';
export function toneOf(text: string, type: string): Tone {
  const t = text.trim();
  if (!t) return 'none';
  if (type === 'boolean') return t === '✓' ? 'good' : 'none';
  if (!['enumeration', 'iblock_element', 'crm_status'].includes(type)) return 'none';
  if (BAD.test(t)) return 'bad';
  if (GOOD.test(t)) return 'good';
  if (/хүлээ|pending|шийдэгдээгүй|хийгдэж|явагдаж/i.test(t)) return 'wait';
  return 'none';
}

/** Rows as a table of text, for copying, CSV and Excel. The student's name first; "№" before it when asked. */
export function toTable(rows: Row[], cols: Col[], ctx: Ctx, nameLabel: string, numbered = false): string[][] {
  const head = [...(numbered ? ['№'] : []), nameLabel, ...cols.map((c) => c.label)];
  const body = rows.map((r, i) => [...(numbered ? [String(i + 1)] : []), r.contact?.name || r.title, ...cols.map((c) => (c.type === 'boolean' ? (text(r, c, ctx) ? 'YES' : '') : text(r, c, ctx)))]);
  return [head, ...body];
}

export const toTsv = (table: string[][]) => table.map((r) => r.map((x) => String(x ?? '').replace(/[\t\n\r]+/g, ' ')).join('\t')).join('\n');


export function toCsv(table: string[][]) {
  const esc = (s: string) => (/[",\n]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s);
  return '\ufeff' + table.map((r) => r.map((x) => esc(String(x ?? ''))).join(',')).join('\r\n');
}

export type { Cond, SheetConfig, Preset };
