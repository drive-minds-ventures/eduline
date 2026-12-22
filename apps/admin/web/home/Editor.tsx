// "Edit my home": the page's blocks in one grid with handles. Dragging, sizes, adding, taking off, home tabs; nothing
// is saved until Done. Everything the mouse does, the buttons and the arrow keys on a handle do too.
import { useLayoutEffect, useRef, useState, type PointerEvent as Pointer, type ReactNode } from 'react';
import { ArrowDown, ArrowLeft, ArrowRight, ArrowUp, Check, ChevronsDownUp, ChevronsUpDown, GripVertical, Lock, Plus, RotateCcw, SlidersHorizontal, Trash2, Undo2, X } from 'lucide-react';
import { useQuery } from '@tanstack/react-query';
import { api } from '../api';
import { useT } from '../i18n';
import { Popover } from '../components/ui';
import { useFinMe } from '../finance';
import { useAppAccess } from '../components/AppPanel';
import type { BlockWidth, HomeTab, Placed } from '../prefs/home';
import type { Team } from '../../shared/teams';
import { MAX_TABS, moved, standardBlocks } from './layout';
import { cellClass, EXTRAS, type HomePageState } from './HomePage';
import { ALL_NUMBERS, MAX_NUMBERS, numbersOf } from './numbers';
import { newId } from './marks';
import { useHomeText } from './text';
import { pageZoom } from '../prefs/zoom';

const WIDTHS: BlockWidth[] = ['s', 'h', 'f'];
const calm = () => window.matchMedia?.('(prefers-reduced-motion: reduce)').matches || document.documentElement.dataset.motion === 'off';

export default function Editor({ state, team, nodeOf }: { state: HomePageState; team?: Team; nodeOf: (p: Placed) => ReactNode }) {
  const h = useHomeText();
  const { blocks, setBlocks, standard } = state;
  const [adding, setAdding] = useState(false);
  const [said, say] = useState('');
  const access = useAppAccess().data;
  const fin = useFinMe().data;
  const name = (b: string) => h.blocks[b]?.[0] || b;

  // ---------- what can be added: standard blocks taken off, and the new ones this person can use
  const dated = !team || team.workspace === 'consultant';
  const may: Record<string, boolean> = { chats: !!access?.chatInbox, approvals: !!fin && (fin.canRequestBudget || fin.branches.length > 0), calendar: dated, flights: dated, birthdays: !!team, view: !!team };
  const canAdd = [...standard, ...EXTRAS.filter((x) => may[x.id] !== false)].filter((r) => r.many || !blocks.some((p) => p.b === r.id));
  const add = (b: string) => {
    const isStandard = standard.some((r) => r.id === b);
    const p: Placed = { k: b === 'view' ? `view-${newId()}` : b, b, ...(isStandard ? {} : { w: b === 'view' ? 'h' : 's' }) };
    setBlocks([...blocks, p]);
    say(name(b));
    setTimeout(() => document.querySelector(`[data-k="${p.k}"]`)?.scrollIntoView({ block: 'center', behavior: calm() ? 'auto' : 'smooth' }), 60);
  };

  // ---------- moving
  const grid = useRef<HTMLDivElement>(null);
  const was = useRef(new Map<string, DOMRect>());
  const [drag, setDrag] = useState<string | null>(null);
  const live = useRef(blocks);
  live.current = blocks;
  const move = (k: string, to: number, keep = true) => {
    const from = live.current.findIndex((p) => p.k === k);
    const next = moved(live.current, from, to);
    if (next === live.current) return;
    live.current = next;
    setBlocks(next, keep);
    say(h.movedTo(name(next[to].b), to + 1, next.length));
  };
  const grab = (e: Pointer<HTMLElement>, k: string) => {
    // A popover's clicks come here too, through React's tree
    if (e.button || !e.currentTarget.contains(e.target as Node) || (e.target as HTMLElement).closest('.home-tools button:not(.home-grip), select, input')) return;
    e.preventDefault();
    const pill = document.createElement('div');
    pill.className = 'home-ghost';
    pill.textContent = name(live.current.find((p) => p.k === k)!.b);
    document.body.append(pill);
    let x = e.clientX, y = e.clientY, last = '', first = true, raf = 0;
    const place = () => { pill.style.transform = `translate(${x / pageZoom() + 12}px, ${y / pageZoom() + 10}px)`; };
    const look = () => {
      // Where the blocks rest, not where they are drawn while they slide
      const over = [...was.current].find(([, r]) => x >= r.left && x <= r.right && y + window.scrollY >= r.top && y + window.scrollY <= r.bottom)?.[0] || '';
      if (!over) return;
      if (over === k) { last = ''; return; }
      if (over === last) return; // the block just swapped with is still under the pointer
      last = over;
      move(k, live.current.findIndex((p) => p.k === over), first);
      first = false; // the whole drag is one step for Undo
    };
    const scroll = () => {
      const by = y < 110 ? -(110 - y) / 7 : y > innerHeight - 90 ? (y - innerHeight + 90) / 7 : 0;
      if (by) { window.scrollBy(0, by); look(); }
      raf = requestAnimationFrame(scroll);
    };
    const onMove = (m: globalThis.PointerEvent) => { x = m.clientX; y = m.clientY; place(); look(); };
    const end = () => { cancelAnimationFrame(raf); pill.remove(); setDrag(null); window.removeEventListener('pointermove', onMove); window.removeEventListener('pointerup', end); window.removeEventListener('pointercancel', end); };
    window.addEventListener('pointermove', onMove); window.addEventListener('pointerup', end); window.addEventListener('pointercancel', end);
    place(); setDrag(k); raf = requestAnimationFrame(scroll);
  };
  // Blocks slide to their new place instead of jumping
  const order = blocks.map((p) => `${p.k}${p.w}${p.tall}`).join();
  useLayoutEffect(() => {
    const now = new Map<string, DOMRect>();
    grid.current?.querySelectorAll<HTMLElement>('[data-k]').forEach((el) => {
      el.getAnimations().forEach((a) => a.cancel());
      const r = el.getBoundingClientRect(), k = el.dataset.k!, o = was.current.get(k);
      const at = new DOMRect(r.x, r.y + window.scrollY, r.width, r.height);
      now.set(k, at);
      if (o && !calm() && (o.x !== at.x || o.y !== at.y)) el.animate([{ transform: `translate(${(o.x - at.x) / pageZoom()}px, ${(o.y - at.y) / pageZoom()}px)` }, { transform: 'none' }], { duration: 180, easing: 'cubic-bezier(.2,.8,.2,1)' });
    });
    was.current = now;
  }, [order]);

  const patch = (k: string, x: Partial<Placed>) => setBlocks(blocks.map((p) => {
    if (p.k !== k) return p;
    const next = { ...p, ...x };
    if (next.w === 'f') { delete next.w; delete next.tall; }
    if (!next.tall) delete next.tall;
    return next;
  }));
  const onKey = (e: React.KeyboardEvent, i: number, k: string) => {
    const step = e.key === 'ArrowUp' || e.key === 'ArrowLeft' ? -1 : e.key === 'ArrowDown' || e.key === 'ArrowRight' ? 1 : 0;
    if (!step) return;
    e.preventDefault();
    move(k, i + step);
    const el = e.currentTarget as HTMLElement;
    setTimeout(() => { el.focus(); el.scrollIntoView({ block: 'nearest' }); });
  };

  return (
    <>
      <div className="home-bar">
        <span className="home-bar-title"><b>{h.editTitle}</b><small>{h.editHint}</small></span>
        <button type="button" className="btn btn-sm" aria-expanded={adding} onClick={() => setAdding(!adding)}><Plus size={15} /> {h.add}</button>
        <button type="button" className="btn btn-sm btn-ghost" disabled={!state.undo} onClick={() => state.undo?.()}><Undo2 size={15} /> {h.undo}</button>
        <button type="button" className="btn btn-sm btn-ghost" onClick={() => setBlocks(standardBlocks(standard))}><RotateCcw size={15} /> {h.normal}</button>
        <button type="button" className="btn btn-sm" onClick={state.cancel}>{h.cancel}</button>
        <button type="button" className="btn btn-sm btn-primary" onClick={state.done}><Check size={15} /> {h.done}</button>
      </div>
      <HomeTabs state={state} />
      {adding && (
        <section className="card home-add" aria-label={h.addTitle}>
          <header className="card-head"><h2>{h.addTitle}</h2><button type="button" className="icon-btn" aria-label={h.closeAdd} onClick={() => setAdding(false)}><X size={17} /></button></header>
          {!canAdd.length ? <p className="muted">{h.addNone}</p> : (
            <div className="home-add-list">{canAdd.map((r) => <button key={r.id} type="button" onClick={() => add(r.id)}><Plus size={16} aria-hidden /><span><b>{name(r.id)}</b><small>{h.blocks[r.id]?.[1]}</small></span></button>)}</div>
          )}
        </section>
      )}
      <div ref={grid} className="home-grid home-editing">
        {blocks.map((p, i) => {
          const must = standard.find((r) => r.id === p.b)?.must;
          const w = p.w || 'f';
          return (
            <section key={p.k} data-k={p.k} className={`${cellClass(p)} ${drag === p.k ? 'home-dragging' : ''}`} aria-label={name(p.b)}>
              <div className="home-tools" onPointerDown={(e) => grab(e, p.k)}>
                <span className="home-tools-name">
                  <button type="button" className="home-grip" aria-label={h.drag(name(p.b))} title={h.drag(name(p.b))} onKeyDown={(e) => onKey(e, i, p.k)}><GripVertical size={16} /></button>
                  <b>{name(p.b)}</b>
                  <Settings p={p} team={team} patch={(x) => patch(p.k, x)} />
                  {must ? <span className="home-must" title={h.must} role="img" aria-label={h.must}><Lock size={14} /></span>
                    : <button type="button" className="icon-btn icon-btn-sm" title={h.remove} aria-label={`${h.remove}: ${name(p.b)}`} onClick={() => setBlocks(blocks.filter((x) => x.k !== p.k))}><X size={16} /></button>}
                </span>
                <span className="home-tools-size">
                  <span className="home-sizes" role="radiogroup" aria-label={h.size}>
                    {WIDTHS.map((x) => <button key={x} type="button" role="radio" aria-checked={w === x} className={w === x ? 'on' : ''} title={{ s: h.smallName, h: h.halfName, f: h.fullName }[x]} aria-label={{ s: h.smallName, h: h.halfName, f: h.fullName }[x]} onClick={() => patch(p.k, { w: x })}>{{ s: h.small, h: h.half, f: h.full }[x]}</button>)}
                  </span>
                  <button type="button" className={`icon-btn icon-btn-sm ${p.tall ? 'on' : ''}`} disabled={w === 'f'} aria-pressed={!!p.tall} title={p.tall ? h.shorter : h.taller} aria-label={p.tall ? h.shorter : h.taller} onClick={() => patch(p.k, { tall: !p.tall })}>{p.tall ? <ChevronsDownUp size={16} /> : <ChevronsUpDown size={16} />}</button>
                  <button type="button" className="icon-btn icon-btn-sm" disabled={!i} title={h.up} aria-label={`${h.up}: ${name(p.b)}`} onClick={() => move(p.k, i - 1)}><ArrowUp size={16} /></button>
                  <button type="button" className="icon-btn icon-btn-sm" disabled={i === blocks.length - 1} title={h.down} aria-label={`${h.down}: ${name(p.b)}`} onClick={() => move(p.k, i + 1)}><ArrowDown size={16} /></button>
                </span>
              </div>
              <div className="home-look" inert>{nodeOf(p)}</div>
              <p className="home-look-empty">{h.empty}</p>
            </section>
          );
        })}
      </div>
      <p className="sr-only" role="status" aria-live="polite">{said}</p>
    </>
  );
}

/** Several homes: shown once there are two; the first extra one is made here. */
function HomeTabs({ state }: { state: HomePageState }) {
  const h = useHomeText();
  const { tabs, tab, change, pick } = state;
  const [sure, setSure] = useState(false);
  const i = tabs.findIndex((t) => t.id === tab.id);
  const label = (t: HomeTab, n: number) => t.name || (n ? h.newTab : h.firstTab);
  const addTab = () => {
    const t = { id: newId(), name: h.tabIdeas[tabs.length - 1] || h.newTab };
    change([...tabs, t]); pick(t.id); setSure(false);
  };
  const rename = (name: string) => change(tabs.map((t) => { if (t.id !== tab.id) return t; const { name: _n, ...rest } = t; return name ? { ...rest, name: name.slice(0, 30) } : rest; }), false);
  return (
    <div className="home-tabs home-tabs-edit" role="group" aria-label={h.tabs}>
      {tabs.length > 1 && tabs.map((t, n) => <button key={t.id} type="button" className={t.id === tab.id ? 'on' : ''} aria-pressed={t.id === tab.id} onClick={() => { pick(t.id); setSure(false); }}>{label(t, n)}</button>)}
      {tabs.length < MAX_TABS && <button type="button" className="home-tab-add" onClick={addTab}><Plus size={14} /> {h.addTab}</button>}
      {tabs.length > 1 && (
        <span className="home-tab-tools">
          <label>{h.tabName}<input key={tab.id} defaultValue={tab.name || ''} placeholder={label({ id: '' }, i)} maxLength={30} onChange={(e) => rename(e.target.value.trim())} /></label>
          <button type="button" className="icon-btn icon-btn-sm" disabled={!i} title={h.tabLeft} aria-label={h.tabLeft} onClick={() => change(moved(tabs, i, i - 1))}><ArrowLeft size={16} /></button>
          <button type="button" className="icon-btn icon-btn-sm" disabled={i === tabs.length - 1} title={h.tabRight} aria-label={h.tabRight} onClick={() => change(moved(tabs, i, i + 1))}><ArrowRight size={16} /></button>
          {sure ? <span className="home-sure">{h.deleteTabSure(label(tab, i))}<button type="button" className="btn btn-sm btn-ghost" onClick={() => setSure(false)}>{h.no}</button><button type="button" className="btn btn-sm btn-primary" onClick={() => { const rest = tabs.filter((t) => t.id !== tab.id); change(rest); pick(rest[Math.max(0, i - 1)].id); setSure(false); }}>{h.yes}</button></span>
            : <button type="button" className="icon-btn icon-btn-sm" title={h.deleteTab} aria-label={h.deleteTab} onClick={() => setSure(true)}><Trash2 size={15} /></button>}
        </span>
      )}
    </div>
  );
}

/** What a block can be asked: how many to-dos, which numbers, which saved view. */
function Settings({ p, team, patch }: { p: Placed; team?: Team; patch: (x: Partial<Placed>) => void }) {
  const h = useHomeText();
  const { t } = useT();
  const [open, setOpen] = useState(false);
  const views = useQuery({ queryKey: ['views', team?.id], enabled: p.b === 'view' && !!team, queryFn: () => api.get<{ id: number; name: string }[]>(`/api/views?team=${team!.id}`) });
  if (p.b === 'today') {
    const n = p.count || 5;
    return <label className="home-set">{h.howMany}<select value={n} onChange={(e) => patch({ count: Number(e.target.value) === 5 ? undefined : (Number(e.target.value) as 3 | 10) })}>{[3, 5, 10].map((x) => <option key={x}>{x}</option>)}</select></label>;
  }
  if (p.b === 'view') {
    if (views.data && !views.data.length) return <small className="home-set muted">{h.noViews}</small>;
    return <select className="home-set home-set-view" aria-label={h.pickView} value={p.view ?? ''} onChange={(e) => patch({ view: e.target.value ? Number(e.target.value) : undefined })}><option value="">{h.pickViewHint}</option>{views.data?.map((v) => <option key={v.id} value={v.id}>{v.name}</option>)}</select>;
  }
  if (p.b !== 'stats') return null;
  const on = numbersOf(p.numbers);
  const label = (id: string) => ({ active: t.active, fresh: t.newThisWeek, moved: t.movedThisWeek, stale: t.attention } as Record<string, string>)[id] || h.numbers[id][0];
  return (
    <Popover open={open} setOpen={setOpen} portal width={290} trigger={<button type="button" className="btn btn-sm btn-ghost" aria-expanded={open} onClick={() => setOpen(!open)}><SlidersHorizontal size={14} /> {h.numbersPick}</button>}>
      <div className="home-numbers">
        <span className="home-sizes" role="radiogroup" aria-label={h.shape}>{(['number', 'bar', 'ring'] as const).map((x) => <button key={x} type="button" role="radio" aria-checked={(p.shape || 'number') === x} className={(p.shape || 'number') === x ? 'on' : ''} onClick={() => patch({ shape: x === 'number' ? undefined : x })}>{h.shapes[x]}</button>)}</span>
        {ALL_NUMBERS.map((id) => (
          <label key={id}><input type="checkbox" checked={on.includes(id)} disabled={on.includes(id) ? on.length === 1 : on.length >= MAX_NUMBERS}
            onChange={() => patch({ numbers: on.includes(id) ? on.filter((x) => x !== id) : ALL_NUMBERS.filter((x) => x === id || on.includes(x)) })} />{label(id)}</label>
        ))}
      </div>
    </Popover>
  );
}
