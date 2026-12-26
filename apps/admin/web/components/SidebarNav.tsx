// The sidebar's lines, drawn from the one list of pages (../pages.tsx): the first page on top, then the two modes of
// work (with students, Eduline's own), each with its colour, then Help.
import { useEffect, useRef, useState } from 'react';
import { NavLink, useLocation } from 'react-router';
import { ChevronDown } from 'lucide-react';
import { useLocalState } from '../lib';
import { alwaysShown, isAt, navGroups, type NavGroup, type WorkMode } from '../navGroups';
import { useNavT } from '../navText';
import type { PageItem } from '../pages';
import { useUX } from '../uxText';
import { countLabel } from './AppPanel';
import { TOUR_START } from './Tour';

function Line({ p, away }: { p: PageItem; away?: boolean }) {
  const count = !!p.count && <span className="nav-count" title={p.countHint} aria-label={p.countHint}>{countLabel(p.count)}</span>;
  if (p.phase) return (
    <NavLink to={p.to} className="nav-phase-link" title={p.hint || p.label} data-tour={p.tour}>
      <span className={`nav-phase phase-${p.phase}`}>{p.phase === 'deal' ? 1 : 2}</span>
      <span className="nav-two"><b>{p.label}</b><small>{p.sub}</small></span>{count}
    </NavLink>
  );
  const cls = [p.strong && 'nav-strong', away && 'nav-away'].filter(Boolean).join(' ');
  return <NavLink to={p.to} end={p.end} className={cls} title={p.hint || p.label} data-tour={p.tour}><p.icon size={p.strong ? 21 : 18} />{p.label}{count}</NavLink>;
}

function Group({ g, closed, toggle }: { g: NavGroup; closed: boolean; toggle: () => void }) {
  const ux = useUX();
  const nt = useNavT();
  const { pathname } = useLocation();
  const name = nt[g.mode];
  const list = useRef<HTMLDivElement>(null);
  // On a low screen the heading stays at the edge of the menu while its lines are further down: it then carries their
  // count, and pressing it goes to them
  const [below, setBelow] = useState(false);
  useEffect(() => {
    const el = list.current;
    if (!el || closed) { setBelow(false); return; }
    const seen = new IntersectionObserver(([e]) => setBelow(!e.isIntersecting && el.offsetHeight > 0), { root: el.closest('.nav'), rootMargin: '0px 0px -34px 0px' });
    seen.observe(el);
    return () => seen.disconnect();
  }, [closed]);
  const n = closed ? g.hiddenCount : below ? g.count : 0;
  const onMore = g.more.some((p) => isAt(pathname, p));
  const waiting = g.more.reduce((sum, p) => sum + (p.count || 0), 0);
  // Folded lines stay in the page (hidden): the narrow icon menu has no headings to unfold them with, so it shows them
  const line = (p: PageItem) => <Line key={p.id} p={p} away={closed && !alwaysShown(p, pathname)} />;
  const journey = g.main.filter((p) => p.phase);
  const cut = journey.length ? g.main.findIndex((p) => p.phase) : g.main.length;
  return (
    <>
      <button type="button" id={`nav-head-${g.mode}`} className={`nav-head nav-${g.mode} ${g.current ? 'nav-current' : ''}`} aria-expanded={!closed} aria-controls={`nav-list-${g.mode}`}
        title={closed ? nt.unfold(name) : nt.fold(name)} onClick={() => (below ? list.current?.scrollIntoView({ block: 'end' }) : toggle())}>
        <span>{name}</span>
        {n > 0 && <span className="nav-count" title={nt.waiting(n)} aria-label={nt.waiting(n)}>{countLabel(n)}</span>}
        <ChevronDown size={15} aria-hidden />
      </button>
      <div ref={list} id={`nav-list-${g.mode}`} role="group" aria-labelledby={`nav-head-${g.mode}`} className={`nav-group nav-${g.mode} ${g.current ? 'nav-current' : ''}`} data-tour={`mode-${g.mode}`}>
        {g.main.slice(0, cut).map(line)}
        {journey.length > 0 && <div className="nav-journey" data-tour="journey">{journey.map(line)}</div>}
        {g.main.slice(cut).filter((p) => !p.phase).map(line)}
        {g.more.length > 0 && (
          <details key={String(onMore)} className={`nav-more ${closed && !onMore ? 'nav-away' : ''}`} open={onMore}>
            <summary title={ux.morePages}><ChevronDown size={18} />{ux.morePages}{waiting > 0 && <span className="nav-count">{countLabel(waiting)}</span>}</summary>
            {g.more.map(line)}
          </details>
        )}
      </div>
    </>
  );
}

/** fold: the pages opened now and then go under one line, so a consultant's menu stays short. */
export function SidebarNav({ pages: all, fold }: { pages: PageItem[]; fold: boolean }) {
  const pages = all.filter((p) => !p.offMenu); // those are for the search
  const { pathname } = useLocation();
  const [closed, setClosed] = useLocalState<WorkMode[]>('et_nav_closed', []);
  // A guide points at menu lines, so both groups open for it
  useEffect(() => {
    const open = () => setClosed([]);
    window.addEventListener(TOUR_START, open);
    return () => window.removeEventListener(TOUR_START, open);
  }, [setClosed]);
  const toggle = (m: WorkMode) => setClosed(closed.includes(m) ? closed.filter((x) => x !== m) : [...closed, m]);
  return (
    <nav className="nav" aria-label="Main">
      {pages.filter((p) => p.group === 'home').map((p) => <Line key={p.id} p={p} />)}
      {navGroups(pages, pathname, fold).map((g) => <Group key={g.mode} g={g} closed={closed.includes(g.mode)} toggle={() => toggle(g.mode)} />)}
      {pages.filter((p) => p.group === 'help').map((p) => <Line key={p.id} p={p} />)}
    </nav>
  );
}
