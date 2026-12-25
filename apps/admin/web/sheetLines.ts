// The Seoul team's sheet from its deals: what the team would have written in each cell when nobody typed it (fees from
// the price lists, the contract type, the language test), and one row per student and school for the payments tab.
import { useMemo } from 'react';
import { useQueries, useQuery } from '@tanstack/react-query';
import { api } from './api';
import type { Row } from './lib';
import { universityKey } from './university';
import { OTHER_SCHOOL_NAME, isOtherOption } from '../shared/fieldmeta';
import { AGENCY, CANCEL, CANCEL_ON, HOW_SIGNED, LANG, LINES, SLOTS, isOwn, lineCode } from '../shared/ownFields';
import { FEE_RULES, autoFees, linesOf, seoulFees, toContract, type ContractPrice, type FeeRules, type SheetPrice } from '../shared/sheetMoney';
import { D, hasContract, isCancelledStage } from '../shared/sheetTabs';
import type { Portal } from '../shared/portal';

export interface PriceList { prices: SheetPrice[]; fees: ContractPrice[]; rules: FeeRules }
export const usePriceList = (on: boolean) => useQuery({ queryKey: ['sheet-prices'], enabled: on, staleTime: 5 * 60_000, queryFn: () => api.get<PriceList>('/api/sheet-prices') });

const FEE_PAID = 'UF_CRM_1789181770267'; // Бүртгэлийн хураамж төлсөн өдөр
const GRAD = /магистр|доктор|master|doctor|phd|석사|박사/i;
const one = (v: unknown) => String((Array.isArray(v) ? v[0] : v) ?? '');
const blank = (v: string) => !v || v === '0';

/** Everything the worked-out columns read, so the server sends it. */
export const LINE_FIELDS = [...D.schools, ...D.schools.map((c) => OTHER_SCHOOL_NAME['2']?.[c]).filter((c): c is string => !!c), D.program, D.krDiscount, D.krType, D.topik, D.ielts, D.krAgency, FEE_PAID];

export interface LineCtx { portal?: Portal; names: Map<number, Map<string, string>>; prices: Map<string, SheetPrice>; fees: ContractPrice[]; rules: FeeRules }

/** A deal's five schools by name, "" where none is chosen. */
export function schoolsOf(r: Row, x: Pick<LineCtx, 'portal' | 'names'>): string[] {
  return SLOTS.map((n) => {
    const code = D.schools[n - 1];
    const id = one(r.values?.[code]);
    if (blank(id)) return '';
    const label = x.names.get(x.portal?.fields['2']?.[code]?.iblockId ?? 0)?.get(id) || '';
    const other = OTHER_SCHOOL_NAME['2']?.[code];
    const typed = other ? one(r.values?.[other]).trim() : '';
    return label && isOtherOption(label) ? typed || label : label || typed;
  });
}

/** What a Seoul deal's own columns say while nobody typed them. */
export function autoValues(r: Row, x: LineCtx): { auto: Record<string, string>; schools: string[] } {
  const auto: Record<string, string> = {};
  const label = (code: string) => { const id = one(r.values?.[code]); return blank(id) ? '' : x.portal?.fields['2']?.[code]?.items?.find((o) => o.id === id)?.value || ''; };
  const type = one(r.values?.[D.krType]);
  if (type === '2009') auto[HOW_SIGNED] = 'online'; else if (type === '2011') auto[HOW_SIGNED] = 'visit';
  const topik = label(D.topik), ielts = label(D.ielts);
  if (topik) auto[LANG] = `t${topik.replace(/\D/g, '')}`; else if (ielts) auto[LANG] = `i${ielts}`;
  if (label(D.krAgency)) auto[AGENCY] = label(D.krAgency);
  if (isCancelledStage(r.stageId)) { auto[CANCEL] = 'all'; if (r.movedTime) auto[CANCEL_ON] = r.movedTime.slice(0, 10); }
  const schools = schoolsOf(r, x);
  const programId = x.portal?.fields['2']?.[D.program]?.iblockId ?? 0;
  const grad = GRAD.test(x.names.get(programId)?.get(one(r.values?.[D.program])) || '');
  const cancelled = (r.own?.[CANCEL] || auto[CANCEL]) === 'all';
  const amount = Number(r.opportunity) || 0;
  let service = seoulFees(D.schools.map((c) => one(r.values?.[c])), one(r.values?.[D.program]), D.schools.map((c) => one(r.values?.[OTHER_SCHOOL_NAME['2']?.[c] ?? ''])), x.fees, x.rules, Number(one(r.values?.[D.krDiscount])) || 0);
  // At 4.1 the contract is out for signing; from there on its amount is what the student agreed to
  if (hasContract({ ...r, createdTime: r.createdTime, opportunity: amount, values: r.values || {} }) || (r.stageId === 'C9:EXECUTING' && amount > 0)) service = toContract(service, amount);
  const fees = autoFees(schools.map(universityKey), service, grad, cancelled, x.prices, x.rules);
  LINES.forEach((n, i) => {
    const f = fees[i];
    if (f.service !== null) auto[lineCode('OWN_SERVICE', n)] = String(f.service);
    if (f.exam !== null) auto[lineCode('OWN_EXAM_FEE', n)] = String(f.exam);
    if (f.cancel !== null) auto[lineCode('OWN_CANCEL_FEE', n)] = String(f.cancel);
  });
  // The fee accounting confirmed is the first payment, unless someone writes that one down (0: it is on another line)
  const paid = one(r.values?.[FEE_PAID]).slice(0, 10);
  if (paid && amount > 0) {
    auto.OWN_PAY_1_SUM = String(amount);
    if (!r.own?.OWN_PAY_1_SUM || Number(r.own.OWN_PAY_1_SUM)) auto.OWN_PAY_1_DATE = paid;
  }
  return { auto, schools };
}

/** Rows with their worked-out values; `perSchool` makes a row for each school. Other pipelines' rows stay as they are. */
export function withLines(rows: Row[], x: LineCtx, perSchool: boolean): Row[] {
  return rows.flatMap((r) => {
    if (r.entityTypeId !== 2 || r.categoryId !== 9) return [r];
    const { auto, schools } = autoValues(r, x);
    const full: Row = { ...r, auto, schools };
    return perSchool ? linesOf({ ...auto, ...r.own }, schools).map((n) => ({ ...full, key: `${r.key}#${n}`, line: n })) : [full];
  });
}
/** The record's own key, for a row that is one of its lines. */
export const recordKey = (r: Pick<Row, 'key'>) => r.key.split('#')[0];

/** The lists and prices withLines needs; `ready` when they are here. */
export function useLines(portal: Portal | undefined, on: boolean) {
  const list = usePriceList(on);
  const ids = useMemo(() => (on ? [...new Set([...D.schools, D.program].map((c) => portal?.fields['2']?.[c]?.iblockId).filter((i): i is number => !!i))] : []), [portal, on]);
  const lists = useQueries({ queries: ids.map((id) => ({ queryKey: ['list-options', id], staleTime: 3600_000, queryFn: () => api.get<{ id: string; value: string }[]>(`/api/list-options/${id}`) })) });
  const stamp = lists.map((q) => q.dataUpdatedAt).join();
  return useMemo((): LineCtx | null => (!on ? null : {
    portal, names: new Map(ids.map((id, i) => [id, new Map((lists[i].data || []).map((o) => [String(o.id), o.value.trim()]))])),
    prices: new Map((list.data?.prices || []).map((p) => [p.key, p])), fees: list.data?.fees || [], rules: list.data?.rules || FEE_RULES,
  }), [on, portal, ids, stamp, list.data]); // eslint-disable-line react-hooks/exhaustive-deps
}

/** What a cell holds: the typed value, else the worked-out one. */
export const ownValue = (r: Row, code: string): string | null => r.own?.[code] || r.auto?.[code] || null;
export const isAuto = (r: Row, key: string, code: string | null) => !!code && isOwn(key) && !r.own?.[code] && !!r.auto?.[code];
