// One search over everything: what the dashboard knows itself (searchCatalog.ts) and what the server finds (students,
// the academy's students, app accounts, tasks, files), in groups, the best first.
import { useEffect, useMemo, useState } from 'react';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import type { SearchResults } from '@eduline/api';
import { api, qs } from './api';
import { useT, type Lang } from './i18n';
import { shortDate, type Me } from './lib';
import { GROUP_ORDER, useSearchT, type GroupId, type SearchText } from './searchText';
import { WEAK, digitMarks, field, keep, parse, rank, score } from './searchMatch';
import { useCatalog, useMenu, type CatalogItem, type Hit } from './searchCatalog';

const SERVER = ['students', 'academy', 'accounts', 'tasks', 'files'] as const;
type ServerKind = typeof SERVER[number];
const isServer = (g: GroupId): g is ServerKind => (SERVER as readonly string[]).includes(g);
export const isGroup = (x: string): x is GroupId => (GROUP_ORDER as readonly string[]).includes(x);

export type Found = Hit & { score: number };
export interface Group { id: GroupId; items: Found[]; more: boolean }

/** What the server found, as lines of the search. */
export function serverHits(r: SearchResults, s: SearchText, lang: Lang, has: (page: string) => boolean): Found[] {
  const line = (...x: (string | null | undefined)[]) => x.filter(Boolean).join(' · ');
  const out: Found[] = [];
  for (const x of r.students.items) {
    const first = x.records[0];
    if (first) out.push({ id: `student:${x.key}`, group: 'students', title: x.name || first.title, sub: line(x.phone || x.email, x.matched), stageId: first.stageId, go: { record: [first.entityTypeId, first.id] }, score: x.score });
  }
  for (const x of r.academy.items) out.push({ id: `academy:${x.accountId}`, group: 'academy', title: x.name, sub: line(x.level, x.className, x.phone), go: { academyStudent: x.accountId, classId: x.classId ?? undefined }, score: x.score });
  for (const x of r.accounts.items) {
    const page = has('app') ? '/app/users' : has('kt') ? '/kt/queue' : '';
    if (page) out.push({ id: `account:${x.id}`, group: 'accounts', title: x.name || x.email || x.phone || '', sub: line(x.phone, x.email), go: { to: `${page}?q=${encodeURIComponent(page === '/app/users' ? x.email || x.phone || x.name : x.name)}` }, score: x.score });
  }
  for (const x of r.tasks.items) out.push({ id: `task:${x.id}`, group: 'tasks', title: x.title, sub: line(x.student, x.assigneeName, x.dueOn && x.status !== 'done' ? s.due(shortDate(x.dueOn, lang)) : ''), go: { to: `/tasks?t=${encodeURIComponent(x.id)}` }, score: x.score });
  for (const x of r.files.items) {
    out.push({
      id: `file:${x.source}:${x.id}`, group: 'files', title: x.name, score: x.score,
      sub: line(x.kind === 'folder' ? s.folder : x.source === 'contract' ? s.contract : x.source === 'student_doc' ? s.from : '', x.owner),
      go: x.kind === 'folder' ? { to: `/files?folder=${encodeURIComponent(x.id)}` }
        : { file: { id: x.id, name: x.name, contentType: x.contentType, sizeBytes: x.sizeBytes, previewKind: x.previewKind as never, contentUrl: x.contentUrl, updatedAt: x.updatedAt, createdByName: x.owner } },
    });
  }
  return out;
}

/** A sure hit, a fair one, a guess: groups go by this first, so students stay on top of a page that fits a hair better. */
const tier = (s: number) => (s >= 0.84 ? 3 : s >= WEAK ? 2 : 1);

/** Puts hits into groups: the group with the best hit first, a clear hit pushing out the guesses. */
export function grouped(hits: Found[], limit: number, more: (g: GroupId) => boolean, waiting = false): Group[] {
  const best = Math.max(waiting ? 1 : 0, ...hits.map((x) => x.score)); // while the rest is on its way, no guesses yet
  const out: (Group & { best: number })[] = [];
  for (const id of GROUP_ORDER) {
    // Between equal ones the shorter name is nearer to what was typed
    const items = hits.filter((x) => x.group === id && keep(x.score, best)).sort((a, b) => b.score - a.score || (isServer(id) ? 0 : a.title.length - b.title.length));
    if (items.length) out.push({ id, items: items.slice(0, limit), more: items.length > limit || more(id), best: tier(items[0].score) });
  }
  return out.sort((a, b) => b.best - a.best).map(({ best: _, ...g }) => g);
}

export interface Search {
  groups: Group[];
  /** The server hasn't answered for these words yet */
  loading: boolean;
  /** Groups the server couldn't search; 'all' when it didn't answer */
  failed: GroupId[] | 'all';
  retry: () => void;
  catalog: CatalogItem[];
}

const NOTHING: Group[] = [];

/** Searches as someone types. kind: only one group. */
export function useSearch(text: string, { kind = '', limit, on }: { kind?: GroupId | ''; limit: number; on: boolean }): Search {
  const menu = useMenu();
  const { lang } = useT();
  const s = useSearchT();
  const q = text.trim().slice(0, 100);
  const [asked, setAsked] = useState(q);
  useEffect(() => { const h = setTimeout(() => setAsked(q), 180); return () => clearTimeout(h); }, [q]);
  const enabled = on && asked.length >= 2 && (!kind || isServer(kind));
  const res = useQuery({
    queryKey: ['find', asked, kind, limit], enabled, placeholderData: keepPreviousData, staleTime: 15_000, retry: 1,
    queryFn: () => api.get<SearchResults>(`/admin/v1/search?${qs({ q: asked, kind, limit })}`),
  });
  const catalog = useCatalog(menu, on);
  const loading = on && q.length >= 2 && (!kind || isServer(kind)) && !res.error && (asked !== q || res.isFetching && (res.isPlaceholderData || !res.data));
  const groups = useMemo(() => {
    if (q.length < 2 || !menu) return NOTHING;
    const query = parse(q);
    const local = rank(catalog.filter((x) => !kind || x.group === kind), query, (x) => x.fields);
    const has = (page: string) => menu.pages.some((p) => p.id === page);
    let remote = res.data && (!kind || isServer(kind)) ? serverHits(res.data, s, lang, has).filter((x) => (!kind || x.group === kind) && (x.group !== 'academy' || menu.training)) : [];
    // The answer to the words before these: only what still fits stays until the new one comes
    if (loading) remote = remote.filter((x) => score(query, field(x.title), field(x.sub ?? '')) > 0 || digitMarks(q, x.sub ?? '').length > 0);
    return grouped([...local, ...remote], limit, (g) => isServer(g) && !loading && !!res.data?.[g].more, loading);
  }, [q, kind, limit, menu, catalog, res.data, loading, lang]); // eslint-disable-line react-hooks/exhaustive-deps
  const failed = enabled && res.error ? 'all' as const : ((!loading && res.data?.failed) || []).filter(isGroup);
  return { groups, loading, failed, retry: () => void res.refetch(), catalog };
}

/* ───────────── Opened recently ───────────── */

// Kept for this browser tab only and for this person only: the lines have students' names in them.
const KEY = 'et_search_recent';
const whose = (me: Me) => `${me.actual.email}|${me.persona.viewAs?.label ?? ''}`;

export function readRecent(me: Me): Hit[] {
  try {
    const x = JSON.parse(sessionStorage.getItem(KEY) ?? 'null') as { who: string; items: Hit[] } | null;
    return x?.who === whose(me) && Array.isArray(x.items) ? x.items : [];
  } catch { return []; }
}
export function addRecent(me: Me, hit: Hit) {
  const { id, group, title, sub, stageId, go } = hit;
  if ('run' in go) return; // always among the suggestions
  try { sessionStorage.setItem(KEY, JSON.stringify({ who: whose(me), items: [{ id, group, title, sub, stageId, go }, ...readRecent(me).filter((x) => x.id !== id)].slice(0, 8) })); } catch { /* private mode: nothing is remembered */ }
}
/** Opened recently, without the pages and settings this person no longer has. */
export const recentHits = (me: Me, catalog: CatalogItem[]): Hit[] =>
  readRecent(me).map((x) => (isServer(x.group) ? x : catalog.find((y) => y.id === x.id))).filter((x): x is Hit => !!x).slice(0, 5);

/** For an empty search: what can be started, then the pages where something waits, then the menu's own order. */
export function suggestions(catalog: CatalogItem[], waiting: Set<string>, skip: Set<string>): CatalogItem[] {
  const pages = catalog.filter((x) => x.id.startsWith('page:') && !['page:home', 'page:search', 'page:help'].includes(x.id) && !skip.has(x.id));
  return [...catalog.filter((x) => x.group === 'actions'), ...pages.filter((x) => waiting.has(x.id)), ...pages.filter((x) => !waiting.has(x.id))].slice(0, 7);
}
