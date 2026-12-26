import { useQuery, useQueries } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { api } from './api';
import type { Persona } from '../shared/perms';
import type { Portal, Stage, FieldDef, Pipeline } from '../shared/portal';
import { SYSTEM_FIELDS } from '../shared/portal';
import { TEAMS, type Team, type Workspace } from '../shared/teams';
import { nice } from '../shared/text';
import { OTHER_SCHOOL_NAME, isOtherOption } from '../shared/fieldmeta';

export interface Me {
  persona: Persona;
  actual: { email: string; name: string; role: string; appRole?: string; isOwner: boolean; lang: string | null };
  bitrix: { connected: boolean; userId: number | null; oauthReady: boolean };
  teams: { id: string; name: { mn: string; en: string; ko: string }; kind: string; note?: string }[];
  /** The customer centre lists this person works, the first by default (backend crm/customers.go) */
  customerSides: ('mn' | 'kr')[];
  /** Per workspace: the pages of the setting access.pages on its menu (backend crm/team_pages.go) */
  menu?: Record<string, string[]>;
  config: { portalUrl: string; writeMode: string; demo: boolean; access: boolean; social: boolean };
}

export interface Row {
  reviewCount?: number;
  /** The student's app account, in lists asked for with accounts=1; missing when they have none */
  accountId?: string;
  key: string; entityTypeId: number; id: number; title: string; stageId: string; categoryId: number;
  assignedById: number | null; updatedTime: string; createdTime?: string; movedTime?: string;
  contactId: number | null; parentId2?: number | null; opportunity?: number | null; currencyId?: string;
  contact?: { id: number; name: string; phone: string; email: string; values?: Record<string, unknown> };
  parent?: { id: number; title: string; stageId: string; values: Record<string, unknown> };
  /** Deals: the number on the newest contract our app made */
  contractCode?: string;
  /** Bitrix24's running number of that contract, when Bitrix24 made it */
  contractDocNo?: string;
  /** The student's deal and the teams' own columns kept on it (shared/ownFields.ts); in lists that ask for them */
  dealId?: number; own?: Record<string, string>;
  /** Seoul deals (sheetLines.ts): what the own columns say while nobody typed them, the chosen schools' names, and which
   *  school's line this row is on the tab with a row per school */
  auto?: Record<string, string>; schools?: string[]; line?: number;
  /** Deals that wait for their fee: the student says they paid, or went ahead unpaid */
  fee?: { saidAt?: string; saidBy?: string; deferred?: boolean; due?: string; note?: string; credit?: number };
  values?: Record<string, unknown>; canEdit: boolean;
  next?: { id: string; name: string } | null; missing?: string[]; stale?: boolean;
}

export type LivePortal = Portal & { live: boolean; warnings: string[] };
export interface User { id: number; name: string; email: string }

export const useMe = () => useQuery({ queryKey: ['me'], queryFn: () => api.get<Me>('/api/me'), retry: false, staleTime: 60_000 });
export const usePortal = () => useQuery({ queryKey: ['portal'], queryFn: () => api.get<LivePortal>('/api/portal'), staleTime: 10 * 60_000 });
export const useUsers = () => useQuery({ queryKey: ['users'], queryFn: () => api.get<User[]>('/api/users'), staleTime: 30 * 60_000 });

export function useListOptions(iblockId?: number) {
  return useQuery({
    queryKey: ['list-options', iblockId], enabled: !!iblockId, staleTime: 60 * 60_000,
    queryFn: () => api.get<{ id: string; value: string }[]>(`/api/list-options/${iblockId}`),
  });
}

/** "Is this school value the list's Бусад option?" for one record type's school fields (see OTHER_SCHOOL_NAME). */
export function useOtherCheck(entityTypeId: number, portal?: Portal) {
  const schools = Object.keys(OTHER_SCHOOL_NAME[String(entityTypeId)] || {});
  const ids = [...new Set(schools.map((c) => portal?.fields[String(entityTypeId)]?.[c]?.iblockId).filter((x): x is number => !!x))];
  const qs = useQueries({ queries: ids.map((id) => ({ queryKey: ['list-options', id], staleTime: 60 * 60_000, queryFn: () => api.get<{ id: string; value: string }[]>(`/api/list-options/${id}`) })) });
  const other = new Map(ids.map((id, i) => [id, new Set((qs[i].data || []).filter((o) => isOtherOption(o.value)).map((o) => o.id))]));
  return (code: string, value: unknown) => {
    const id = portal?.fields[String(entityTypeId)]?.[code]?.iblockId;
    return !!id && value !== undefined && value !== null && value !== '' && !!other.get(id)?.has(String(value));
  };
}

// ---------- stages and fields
export interface StageInfo { stage?: Stage; pipeline?: Pipeline; index: number; total: number; name: string }

export function stageInfo(portal: Portal | undefined, stageId: string): StageInfo {
  for (const p of portal?.pipelines || []) {
    const i = p.stages.findIndex((s) => s.id === stageId);
    if (i >= 0) {
      const steps = p.stages.filter((s) => s.semantics !== 'failure');
      return { stage: p.stages[i], pipeline: p, index: steps.findIndex((s) => s.id === stageId), total: steps.length, name: nice(p.stages[i].name) };
    }
  }
  return { index: -1, total: 0, name: stageId };
}

export function fieldDef(portal: Portal | undefined, et: number, code: string): FieldDef | undefined {
  return SYSTEM_FIELDS[code] || portal?.fields[String(et)]?.[code];
}

export const pipelineName = (portal: Portal | undefined, et: number, categoryId: number) =>
  nice(portal?.pipelines.find((x) => x.entityTypeId === et && x.categoryId === categoryId)?.name || `${et}/${categoryId}`);

/** The part that tells pipelines of one smart process apart: "Үндсэн анги (kr) (2. Солонгос)" → "2. Солонгос". */
export const pipelineShort = (portal: Portal | undefined, et: number, categoryId: number) => {
  const n = pipelineName(portal, et, categoryId);
  const m = n.match(/\(([^)]*)\)\s*$/);
  return m && /\d/.test(m[1]) ? m[1] : n;
};

/** A stage colour that is visible on white: near-white Bitrix24 colours fall back to grey. */
export function stageColor(c?: string | null) {
  const m = /^#?([0-9a-f]{6})$/i.exec(c || '');
  if (!m) return '#98a2b3';
  const n = parseInt(m[1], 16);
  const lum = (0.2126 * ((n >> 16) & 255) + 0.7152 * ((n >> 8) & 255) + 0.0722 * (n & 255)) / 255;
  return lum > 0.93 ? '#98a2b3' : `#${m[1]}`;
}

const MN_DAYS = ['Ням', 'Даваа', 'Мягмар', 'Лхагва', 'Пүрэв', 'Баасан', 'Бямба'];
export function longDate(lang: string, d = new Date()) {
  if (lang === 'mn') return `${d.getMonth() + 1}-р сарын ${d.getDate()}, ${MN_DAYS[d.getDay()]} гараг`;
  return d.toLocaleDateString(lang === 'ko' ? 'ko-KR' : 'en-GB', { weekday: 'long', month: 'long', day: 'numeric' });
}

/** The name to greet: the given name, not an initial ("Минжи Ж." → "Минжи"). */
export function firstName(full: string) {
  const parts = full.split(/\s+/).filter((p) => p && !/\.$/.test(p) && p.length > 1);
  return parts[0] || full;
}

// ---------- time
export function daysSince(iso?: string | null) {
  if (!iso) return 0;
  const t = Date.parse(iso);
  return Number.isNaN(t) ? 0 : Math.max(0, Math.floor((Date.now() - t) / 864e5));
}

export function shortDate(iso?: string | null, lang = 'mn') {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return String(iso).slice(0, 10);
  if (lang === 'mn') return `${d.getMonth() + 1}/${d.getDate()}${d.getFullYear() !== new Date().getFullYear() ? `/${d.getFullYear()}` : ''}`;
  return d.toLocaleDateString(lang === 'ko' ? 'ko-KR' : 'en-GB', { month: 'short', day: 'numeric' });
}

/** "12/24 19:55": shortDate with the time. Not Intl's Mongolian, which many browsers write as "M12 24". */
export function shortDateTime(iso?: string | null, lang = 'mn') {
  const d = new Date(iso || '');
  if (Number.isNaN(d.getTime())) return shortDate(iso, lang);
  return `${shortDate(iso, lang)} ${d.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })}`;
}

/** "12/24, Лхагва": shortDate with the weekday. */
export function shortDay(iso: string, lang = 'mn') {
  const d = new Date(iso);
  if (lang === 'mn') return `${shortDate(iso, lang)}, ${MN_DAYS[d.getDay()]}`;
  return d.toLocaleDateString(lang === 'ko' ? 'ko-KR' : 'en-GB', { month: 'short', day: 'numeric', weekday: 'short' });
}

/** Formats an ISO timestamp for an HTML datetime-local input in the browser's local timezone. */
export function toLocalInput(iso?: string | null) {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function money(v: unknown): string {
  if (v === null || v === undefined || v === '') return '';
  const [amount, cur] = String(v).split('|');
  const n = Number(amount);
  if (Number.isNaN(n)) return String(v);
  return `${n.toLocaleString('en-US')}${cur ? ` ${cur === 'MNT' ? '₮' : cur === 'KRW' ? '₩' : cur}` : ''}`;
}

/** A money cell as [amount, currency]: Bitrix24 money fields hold "amount|CUR"; a deal's opportunity comes with currencyId. */
export function moneyOf(r: Row, key: string, v: unknown): [number, string] {
  const [n, cur] = String(v ?? '').split('|');
  return [Number(n) || 0, cur || (key === 'OPPORTUNITY' || key === 'opportunity' ? r.currencyId || '' : '')];
}

/** Sums money per currency, never adding different currencies, and formats each ("1,500,000 ₩"). */
export function sumByCurrency(items: [number, string][]): string[] {
  const by = new Map<string, number>();
  for (const [n, cur] of items) if (n) by.set(cur, (by.get(cur) || 0) + n);
  return [...by.entries()].map(([cur, n]) => money(cur ? `${n}|${cur}` : n));
}

/** True while the window is at most this wide (tablet and phone layouts). */
export function useNarrow(px = 980) {
  const q = `(max-width: ${px}px)`;
  const [n, setN] = useState(() => typeof window !== 'undefined' && !!window.matchMedia?.(q).matches);
  useEffect(() => {
    const m = window.matchMedia(q);
    const f = () => setN(m.matches);
    m.addEventListener('change', f);
    return () => m.removeEventListener('change', f);
  }, [q]);
  return n;
}

// ---------- workspace: which team the person is working in right now
export function useLocalState<T>(key: string, initial: T): [T, (v: T) => void] {
  const [v, set] = useState<T>(() => {
    try { const raw = localStorage.getItem(key); return raw ? (JSON.parse(raw) as T) : initial; } catch { return initial; }
  });
  useEffect(() => { try { localStorage.setItem(key, JSON.stringify(v)); } catch { /* private mode */ } }, [key, v]);
  return [v, set];
}

export function useTeam(me: Me): [Team | undefined, (id: string) => void] {
  const [id, setId] = useLocalState<string>(`et_team_${me.actual.email}`, me.teams[0]?.id || '');
  const valid = me.teams.some((t) => t.id === id) ? id : me.teams[0]?.id;
  return [TEAMS.find((t) => t.id === valid), setId];
}

export type Home = Workspace | 'manager';

/** Managers of a consultant team get the team overview first; everyone else gets their team's workspace. */
export function homeFor(me: Me, team?: Team): Home {
  if (!team) return 'consultant';
  if (team.workspace === 'consultant' && (me.persona.role === 'manager' || me.persona.role === 'admin')) return 'manager';
  return team.workspace;
}
