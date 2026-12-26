// The sidebar's lines, drawn from the one list of pages (../pages.tsx).
import { NavLink, useLocation } from 'react-router';
import { ChevronDown } from 'lucide-react';
import type { PageItem } from '../pages';
import { useUX } from '../uxText';
import { countLabel } from './AppPanel';

const at = (path: string, p: PageItem) => path === p.to || (!p.end && path.startsWith(`${p.to}/`));

function Line({ p }: { p: PageItem }) {
  const count = !!p.count && <span className="nav-count" title={p.countHint} aria-label={p.countHint}>{countLabel(p.count)}</span>;
  if (p.phase) return (
    <NavLink to={p.to} className="nav-phase-link" title={p.hint || p.label} data-tour={p.tour}>
      <span className={`nav-phase phase-${p.phase}`}>{p.phase === 'deal' ? 1 : 2}</span>
      <span className="nav-two"><b>{p.label}</b><small>{p.sub}</small></span>{count}
    </NavLink>
  );
  return <NavLink to={p.to} end={p.end} title={p.hint || p.label} data-tour={p.tour}><p.icon size={18} />{p.label}{count}</NavLink>;
}

/** fold: the pages opened now and then go under one line, so a consultant's menu stays short. */
export function SidebarNav({ pages: all, fold }: { pages: PageItem[]; fold: boolean }) {
  const pages = all.filter((p) => !p.offMenu); // those are for the search
  const ux = useUX();
  const { pathname } = useLocation();
  const extra = fold ? pages.filter((p) => p.extra) : [];
  const main = pages.filter((p) => !extra.includes(p));
  const onExtra = extra.some((p) => at(pathname, p));
  const waiting = extra.reduce((n, p) => n + (p.count || 0), 0);
  return (
    <nav className="nav" aria-label="Main">
      {main.filter((p) => p.group !== 'help').map((p) => <Line key={p.id} p={p} />)}
      {extra.length > 0 && (
        <details key={String(onExtra)} className="nav-more" open={onExtra}>
          <summary title={ux.morePages}><ChevronDown size={18} />{ux.morePages}{waiting > 0 && <span className="nav-count">{waiting}</span>}</summary>
          {extra.map((p) => <Line key={p.id} p={p} />)}
        </details>
      )}
      <div className="nav-sep" />
      {main.filter((p) => p.group === 'help').map((p) => <Line key={p.id} p={p} />)}
    </nav>
  );
}
