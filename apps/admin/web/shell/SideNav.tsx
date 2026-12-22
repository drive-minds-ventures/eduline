// The sidebar's buttons: the person's order, headings, "More", pinned pages, and the arranging mode.
import { Fragment, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { NavLink, useLocation } from 'react-router';
import { BarChart3, ChevronDown, ChevronRight, Ellipsis, Eye, EyeOff, FileText, Folder, Table2, User, X, type LucideIcon } from 'lucide-react';
import { usePrefs } from '../prefs/store';
import { usePins } from '../prefs/mine';
import { useCustomize } from '../prefs/Customize';
import type { Pin } from '../prefs/data';
import type { NavPlace } from '../prefs/nav';
import { Popover } from '../components/ui';
import { ItemIcon } from './icons';
import { SortList } from './SortList';
import { canHide, isHead, sumCounts, type Arranged, type NavItem } from './items';
import { strings, toSave } from './order';
import { placeOf } from './places';
import { useShell } from './text';
import { pageZoom } from '../prefs/zoom';

const PIN_ICON: Record<Pin['kind'], LucideIcon> = { student: User, view: Table2, report: BarChart3, folder: Folder, page: FileText };

/** Buttons without words need their name on hover and focus. The list scrolls, so the label floats above everything. */
function Tips({ box, side }: { box: React.RefObject<HTMLElement | null>; side: NavPlace }) {
  const [tip, setTip] = useState<{ text: string; x: number; y: number } | null>(null);
  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const on = (e: Event) => {
      const t = (e.target as HTMLElement).closest<HTMLElement>('[data-tip]');
      if (!t) return setTip(null);
      const m = t.getBoundingClientRect(), z = pageZoom();
      const r = { left: m.left / z, right: m.right / z, top: m.top / z, bottom: m.bottom / z, width: m.width / z, height: m.height / z };
      setTip({ text: t.dataset.tip!, ...(side === 'top' ? { x: r.left + r.width / 2, y: r.bottom + 8 } : { x: side === 'left' ? r.right + 10 : r.left - 10, y: r.top + r.height / 2 }) });
    };
    const off = () => setTip(null);
    el.addEventListener('mouseover', on); el.addEventListener('focusin', on);
    el.addEventListener('mouseleave', off); el.addEventListener('focusout', off); el.addEventListener('click', off); el.addEventListener('scroll', off);
    return () => {
      el.removeEventListener('mouseover', on); el.removeEventListener('focusin', on);
      el.removeEventListener('mouseleave', off); el.removeEventListener('focusout', off); el.removeEventListener('click', off); el.removeEventListener('scroll', off);
    };
  }, [box, side]);
  return tip && createPortal(<div className={`nav-tip nav-tip-${side}`} style={{ left: tip.x, top: tip.y }} aria-hidden>{tip.text}</div>, document.body);
}

const Count = ({ x }: { x: Pick<NavItem, 'count' | 'countText' | 'countLabel'> }) => (x.count ? <span className="nav-count" aria-label={x.countLabel}>{x.countText || x.count}</span> : null);

function ItemLink({ x, words, onClick }: { x: NavItem; words: boolean; onClick?: () => void }) {
  const own = !!(x.look.icon || x.look.colour);
  const tip = x.count ? `${x.label} · ${x.countText || x.count}` : x.label;
  const name = words ? { title: x.hint } : { 'data-tip': tip, 'aria-label': tip };
  if (x.phase && !own) {
    return (
      <NavLink to={x.to} className="nav-phase-link" onClick={onClick} {...name}>
        <span className={`nav-phase phase-${x.phase.n === 1 ? 'deal' : 'spa'}`}>{x.phase.n}</span>
        <span className="nav-two"><b>{x.label}</b><small>{x.phase.small}</small></span>
      </NavLink>
    );
  }
  return <NavLink to={x.to} end={x.end} data-tour={x.tour} onClick={onClick} {...name}><ItemIcon icon={x.look.icon} colour={x.look.colour} usual={x.icon} />{words ? x.label : <span className="nav-word">{x.label}</span>}<Count x={x} /></NavLink>;
}

function PinLink({ p, words, onClick }: { p: Pin; words: boolean; onClick?: () => void }) {
  const here = placeOf(useLocation()) === p.path;
  const I = PIN_ICON[p.kind] || FileText;
  return <NavLink to={p.path} className={() => (here ? 'nav-pin active' : 'nav-pin')} aria-current={here ? 'page' : undefined} onClick={onClick} {...(words ? { title: p.label } : { 'data-tip': p.label, 'aria-label': p.label })}><I size={16} aria-hidden /><span className="nav-pin-name">{p.label}</span></NavLink>;
}

/** "More": what the person tucked away (and in a top bar what doesn't fit), with the sum of its red counts. */
function More({ items, pins, words, inline }: { items: NavItem[]; pins: Pin[]; words: boolean; inline: boolean }) {
  const s = useShell().nav;
  const [open, setOpen] = useState(false);
  const loc = useLocation();
  useEffect(() => { if (!inline) setOpen(false); }, [loc.pathname, loc.search, inline]);
  if (!items.length && !pins.length) return null;
  const n = sumCounts(items);
  const active = items.some((x) => loc.pathname === x.to || (x.to !== '/' && loc.pathname.startsWith(`${x.to}/`)));
  const tip = n ? `${s.more} · ${s.waiting(n)}` : s.more;
  const button = (
    <button type="button" className={`nav-more ${active && !open ? 'active' : ''}`} aria-expanded={open} onClick={() => setOpen(!open)} {...(words ? {} : { 'data-tip': tip, 'aria-label': tip })}>
      <Ellipsis size={18} aria-hidden /><span className="nav-word">{s.more}</span>
      {inline && <ChevronDown size={15} className={`nav-more-chev ${open ? 'open' : ''}`} aria-hidden />}
      {n > 0 && <span className="nav-count" aria-label={s.waiting(n)}>{n > 99 ? '99+' : n}</span>}
    </button>
  );
  const body = <>{items.map((x) => <ItemLink key={x.id} x={x} words onClick={() => { if (!inline) setOpen(false); }} />)}{pins.map((p) => <PinLink key={p.path} p={p} words onClick={() => setOpen(false)} />)}</>;
  if (inline) return <>{button}{open && <div className="nav-tucked">{body}</div>}</>;
  return <Popover open={open} setOpen={setOpen} width={250} portal trigger={button}><nav className="nav nav-in-pop" aria-label={s.more}>{body}</nav></Popover>;
}

export function SideNav({ nav, words, place, rail = false }: { nav: Arranged; words: boolean; place: NavPlace; rail?: boolean }) {
  const s = useShell().nav;
  const [prefs, set] = usePrefs('nav');
  const { pins } = usePins();
  const box = useRef<HTMLElement>(null);
  const top = place === 'top';
  const flat = nav.shown.filter((e): e is NavItem => !isHead(e));
  const room = useRoom(box, top, flat.length + pins.length, nav.more.length > 0, `${words}${flat.map((x) => x.label + (x.count ? 1 : 0)).join()}${pins.map((p) => p.label).join()}`);

  if (top) {
    const spill = flat.slice(room.fit);
    const pinsIn = pins.slice(0, Math.max(0, room.fit - flat.length));
    return (
      <nav className="nav nav-top" aria-label="Main" ref={box}>
        {flat.slice(0, room.fit).map((x) => <ItemLink key={x.id} x={x} words={words} />)}
        {pinsIn.length > 0 && <span className="nav-stick" aria-hidden />}
        {pinsIn.map((p) => <PinLink key={p.path} p={p} words={words} />)}
        <More items={[...spill, ...nav.more]} pins={pins.slice(pinsIn.length)} words={words} inline={false} />
        {/* Every button once, unseen, to learn how wide each one is */}
        <div className="nav nav-top nav-ruler" ref={room.ruler} aria-hidden inert>
          {flat.map((x) => <ItemLink key={x.id} x={x} words={words} />)}{pins.map((p) => <PinLink key={p.path} p={p} words={words} />)}
        </div>
        {!words && <Tips box={box} side="top" />}
      </nav>
    );
  }

  // Buttons after a folded heading are away until the next heading or line; the heading shows their red counts
  const out: ReactNode[] = [];
  let away: NavItem[] | null = null;
  const flush = () => { away = null; };
  nav.shown.forEach((e, i) => {
    if (!isHead(e)) { if (away) return; out.push(<ItemLink key={e.id} x={e} words={words} />); return; }
    flush();
    if (!e.label) { out.push(<div key={e.id} className="nav-sep" />); return; }
    const rest = nav.shown.slice(i + 1); const end = rest.findIndex(isHead);
    const mine = (end < 0 ? rest : rest.slice(0, end)) as NavItem[];
    const n = e.folded ? sumCounts(mine) : 0;
    if (e.folded && !rail) away = mine; // a tablet's rail shows no headings, so nothing can hide behind one
    const toggle = () => { const now = strings(prefs.folded); const next = e.folded ? now.filter((x) => x !== e.id) : [...now, e.id]; set({ folded: next.length ? next : undefined }); };
    out.push(words
      ? <button key={e.id} type="button" className="nav-label nav-head" aria-expanded={!e.folded} title={e.folded ? s.unfold : s.fold} onClick={toggle}><span>{e.label}</span><ChevronRight size={13} className="nav-head-chev" aria-hidden />{n > 0 && <span className="nav-count" aria-label={s.waiting(n)}>{n}</span>}</button>
      : <Fragment key={e.id}><div className="nav-sep" />{e.folded && <button type="button" className="nav-more" data-tip={e.label} aria-label={e.label} aria-expanded={false} onClick={toggle}><ChevronRight size={18} aria-hidden />{n > 0 && <span className="nav-count">{n}</span>}</button>}</Fragment>);
  });
  return (
    <nav className="nav nav-side" aria-label="Main" ref={box}>
      {out}
      <More items={nav.more} pins={[]} words={words} inline={words} />
      {pins.length > 0 && <>{words ? <div className="nav-label">{s.pinned}</div> : <div className="nav-sep" />}{pins.map((p) => <PinLink key={p.path} p={p} words={words} />)}</>}
      {!words && <Tips box={box} side={place} />}
    </nav>
  );
}

/** How many buttons fit in the top bar before "More". */
function useRoom(box: React.RefObject<HTMLElement | null>, on: boolean, total: number, hasMore: boolean, key: string) {
  const ruler = useRef<HTMLDivElement>(null);
  const [fit, setFit] = useState(total);
  useLayoutEffect(() => {
    if (!on || !box.current) return;
    const measure = () => {
      const all = [...(ruler.current?.children || [])].map((x) => (x as HTMLElement).offsetWidth + 4);
      const wide = box.current!.clientWidth;
      const more = 118;
      const sum = all.reduce((a, b) => a + b, 0) + 14;
      if (sum <= wide - (hasMore ? more : 0)) return setFit(all.length);
      let used = 14, k = 0;
      while (k < all.length && used + all[k] <= wide - more) used += all[k++];
      setFit(k);
    };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(box.current);
    void document.fonts?.ready.then(measure);
    return () => ro.disconnect();
  }, [on, box, total, hasMore, key]);
  return { fit, ruler };
}

/** The sidebar while it is being arranged: every button and heading with its handles. */
export function ArrangeNav({ nav, onDone }: { nav: Arranged; onDone: () => void }) {
  const s = useShell().nav;
  const [prefs, set] = usePrefs('nav');
  const customize = useCustomize();
  const { pins, save, toggle } = usePins();
  const by = new Map(nav.list.map((e) => [e.id, e]));
  const nameOf = (id: string) => by.get(id)?.label || s.line;
  const hidden = strings(prefs.hidden);
  const flip = (id: string) => set({ hidden: hidden.includes(id) ? hidden.filter((x) => x !== id) : [...hidden, id] });
  return (
    <div className="nav nav-side nav-arrange">
      <SortList small ids={nav.list.map((e) => e.id)} name={nameOf} onChange={(ids) => set({ order: toSave(ids, prefs.order) })}
        row={(id) => {
          const e = by.get(id)!;
          if (isHead(e)) return <span className={`sort-name ${e.label ? 'sort-head' : 'sort-line'}`}>{e.label || <hr aria-label={s.line} />}</span>;
          const off = hidden.includes(id) && canHide(id);
          return (
            <>
              <ItemIcon icon={e.look.icon} colour={e.look.colour} usual={e.icon} size={16} />
              <span className={`sort-name ${off ? 'muted' : ''}`}>{e.label}</span>
              {canHide(id) && <button type="button" className="icon-btn icon-btn-xs" aria-pressed={!off} title={off ? s.show(e.label) : s.hide(e.label)} aria-label={off ? s.show(e.label) : s.hide(e.label)} onClick={() => flip(id)}>{off ? <EyeOff size={14} /> : <Eye size={14} />}</button>}
            </>
          );
        }} />
      {pins.length > 0 && (
        <>
          <div className="nav-label">{s.pinned}</div>
          <SortList small ids={pins.map((p) => p.path)} name={(id) => pins.find((p) => p.path === id)?.label || ''} onChange={(ids) => save(ids.map((id) => pins.find((p) => p.path === id)!))}
            row={(id) => { const p = pins.find((x) => x.path === id)!; return <><span className="sort-name">{p.label}</span><button type="button" className="icon-btn icon-btn-xs" title={s.remove(p.label)} aria-label={s.remove(p.label)} onClick={() => toggle(p)}><X size={14} /></button></>; }} />
        </>
      )}
      <div className="nav-arrange-foot">
        <button type="button" className="btn btn-primary btn-sm" onClick={onDone}>{s.done}</button>
        <button type="button" className="btn btn-sm btn-ghost" onClick={() => customize('nav')}>{s.allChoices}</button>
      </div>
    </div>
  );
}
