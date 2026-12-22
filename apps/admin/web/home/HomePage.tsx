// A home page as blocks. Every home (consultant, manager, queue, director) gives its own blocks and their standard
// order; this puts them where the person wants them. Without any choice the page is the standard one, unchanged. The
// editor and the added blocks load only when they are used.
import { createContext, Fragment, lazy, Suspense, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { useSearchParams } from 'react-router';
import { LayoutDashboard } from 'lucide-react';
import { Skeleton } from '../components/ui';
import { useLocalState, type Me } from '../lib';
import { usePrefs, usePrefsStore } from '../prefs/store';
import type { HomeTab, PageKind, Placed } from '../prefs/home';
import { TEAMS, type Team } from '../../shared/teams';
import { blocksOf, runsOf, tabsOf, tabWith, type BlockRule } from './layout';
import { useHomeText } from './text';

const Editor = lazy(() => import('./Editor'));
const Extra = lazy(() => import('./extra'));

/** The blocks anyone can add. */
export const EXTRAS: BlockRule[] = ['calendar', 'flights', 'birthdays', 'chats', 'approvals', 'stars', 'pins', 'view', 'notes', 'checks', 'countdown', 'clocks', 'rate'].map((id) => ({ id, ...(id === 'view' ? { many: true } : {}) }));
/** Blocks with little in them: half as high as the others. */
const SHORT = new Set(['clocks', 'countdown', 'rate']);
export const cellClass = (p: Placed) => `home-cell home-${p.w || 'f'} ${p.tall ? 'home-tall' : ''} ${SHORT.has(p.b) ? 'home-short' : ''}`;

/** True inside a small or half block: folded lines are open there, and long lists scroll. */
const CellCtx = createContext(false);
export const useInCell = () => useContext(CellCtx);

export interface Block extends BlockRule {
  node: ReactNode;
  /** One folded line when it has the full width. */
  fold?: boolean;
  /** Things past their date in it: said on the page when the person took the block off. */
  late?: number;
}

export interface HomePageState {
  page: PageKind; blocks: Placed[]; standard: BlockRule[]; tabs: HomeTab[]; tab: HomeTab;
  pick: (id: string) => void; editing: boolean; start: () => void;
  change: (tabs: HomeTab[], keep?: boolean) => void; setBlocks: (blocks: Placed[], keep?: boolean) => void;
  undo: (() => void) | null; cancel: () => void; done: () => void; showAgain: (id: string) => void;
  placed: (b: string) => Placed | undefined;
}

export function useHomePage(page: PageKind, standard: BlockRule[]): HomePageState {
  const store = usePrefsStore();
  const [home, setHome] = usePrefs('home');
  const [params, setParams] = useSearchParams();
  const saved = useMemo(() => tabsOf(home.pages?.[page]), [home.pages, page]);
  const [current, pick] = useLocalState<string>(`et_home_tab_${page}`, 'main');
  const [draft, setDraft] = useState<{ tabs: HomeTab[]; past: HomeTab[][] } | null>(null);
  const tabs = draft?.tabs || saved;
  const tab = tabs.find((t) => t.id === current) || tabs[0];
  const blocks = useMemo(() => blocksOf(tab, standard, EXTRAS), [tab, standard]);

  const start = () => {
    // Changing one's own page from the standard look starts from one's own page
    if (store.standard) store.setStandard(false);
    setDraft({ tabs: tabsOf(store.mine.home.pages?.[page]), past: [] });
  };
  // ?edit=home: the button in "Make it yours"
  const asked = params.get('edit') === 'home';
  useEffect(() => {
    if (!asked) return;
    start();
    params.delete('edit');
    setParams(params, { replace: true });
  }, [asked]); // eslint-disable-line react-hooks/exhaustive-deps

  const change = (next: HomeTab[], keep = true) => setDraft((d) => (d ? { tabs: next, past: keep ? [...d.past, d.tabs].slice(-50) : d.past } : d));
  const withBlocks = (b: Placed[]) => tabs.map((t) => (t.id === tab.id ? tabWith(t, b, standard) : t));
  const write = (next: HomeTab[]) => setHome((now) => {
    const { [page]: _old, ...others } = now.pages || {};
    const plain = next.length === 1 && !next[0].blocks && !next[0].name;
    const pages = plain ? others : { ...others, [page]: next };
    return { pages: Object.keys(pages).length ? pages : undefined };
  });
  return {
    page, blocks, standard, tabs, tab, pick, editing: !!draft, start, change,
    setBlocks: (b, keep) => change(withBlocks(b), keep),
    undo: draft?.past.length ? () => setDraft((d) => (d?.past.length ? { tabs: d.past[d.past.length - 1], past: d.past.slice(0, -1) } : d)) : null,
    cancel: () => setDraft(null),
    done: () => { if (draft) write(draft.tabs); setDraft(null); },
    showAgain: (id) => write(withBlocks(blocksOf({ ...tab, blocks, off: (tab.off || []).filter((x) => x !== id) }, standard, EXTRAS))),
    placed: (b) => blocks.find((p) => p.b === b),
  };
}

/** The quiet button in the page's header. */
export function EditHome({ state }: { state: HomePageState }) {
  const h = useHomeText();
  if (state.editing) return null;
  return <button type="button" className="btn btn-ghost btn-sm home-edit" onClick={state.start}><LayoutDashboard size={15} /> {h.editHome}</button>;
}

export function HomePage({ state, me, team, className = 'page home-focus home-anim', hero, header, top, blocks }: {
  state: HomePageState; me: Me; team?: Team; className?: string; hero: ReactNode; header: ReactNode;
  /** Always above the blocks: what must be seen (errors, connect Bitrix24). */
  top?: ReactNode; blocks: Block[];
}) {
  const h = useHomeText();
  const by = new Map(blocks.map((b) => [b.id, b]));
  // The dates of these teams' students: the person's own team, or every consultant team for the director
  const teams = useMemo(() => (team ? [team] : TEAMS.filter((t) => t.workspace === 'consultant' && me.teams.some((x) => x.id === t.id))), [team, me.teams]);
  const nodeOf = (p: Placed) => by.get(p.b)?.node ?? (EXTRAS.some((x) => x.id === p.b)
    ? <Suspense fallback={<div className="card"><Skeleton lines={2} height={36} /></div>}><Extra p={p} me={me} team={team} teams={teams} mine={state.page === 'consultant'} /></Suspense> : null);

  if (state.editing) {
    return (
      <div className={className.replace('home-anim', '')}>
        {hero}
        {header}
        {top}
        <Suspense fallback={<Skeleton lines={4} />}><Editor state={state} team={team} nodeOf={(p) => <CellCtx.Provider value>{nodeOf(p)}</CellCtx.Provider>} /></Suspense>
      </div>
    );
  }
  // The wins line stands above the title while it is the first block, as on the standard page
  const [first] = state.blocks;
  const above = first?.b === 'wins' && !first.w ? first : undefined;
  const runs = runsOf(above ? state.blocks.slice(1) : state.blocks, (b) => !!by.get(b)?.fold);
  const hidden = blocks.filter((b) => b.late && !state.blocks.some((p) => p.b === b.id));
  return (
    <div className={className}>
      {hero}
      {above && nodeOf(above)}
      {state.tabs.length > 1 && (
        <div className="home-tabs" role="group" aria-label={h.tabs}>
          {state.tabs.map((t, i) => <button key={t.id} type="button" className={t.id === state.tab.id ? 'on' : ''} aria-pressed={t.id === state.tab.id} onClick={() => state.pick(t.id)}>{t.name || (i ? h.newTab : h.firstTab)}</button>)}
        </div>
      )}
      {header}
      {top}
      {runs.map((r) => (r.kind === 'plain' ? <Fragment key={r.items[0].k}>{nodeOf(r.items[0])}</Fragment>
        : r.kind === 'folds' ? <div key={`f${r.items[0].k}`} className="folds">{r.items.map((p) => <Fragment key={p.k}>{nodeOf(p)}</Fragment>)}</div>
          : <CellCtx.Provider key={`g${r.items[0].k}`} value><div className="home-grid">{r.items.map((p) => <div key={p.k} className={cellClass(p)}>{nodeOf(p)}</div>)}</div></CellCtx.Provider>))}
      {hidden.map((b) => (
        <p key={b.id} className="home-hidden">{h.hiddenLate(h.blocks[b.id]?.[0] || b.id, b.late!)}<button type="button" className="btn btn-sm" onClick={() => state.showAgain(b.id)}>{h.showAgain}</button></p>
      ))}
    </div>
  );
}
