// The guided tour: dims the page, lights up one button and puts a card beside it, like a design tool's
// first-run guide. Each page's own guide opens the first time the page does, and again from the «Заавар» button
// in the corner. The steps are in ../tour.ts, the words in ../tourText.ts; Help lists every guide.
import { useCallback, useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react';
import { useLocation, useNavigate } from 'react-router';
import { ArrowLeft, ArrowRight, CircleHelp, MousePointerClick, X } from 'lucide-react';
import { pageTourFor, tourPath, PAGE_TOURS, placeCard, parseDone, routeOf, serializeDone, tourById, TOURS, TOURS_KEY, type Box, type TourCtx, type TourId } from '../tour';
import { useTourT } from '../tourText';
import { firstName, homeFor, type Me } from '../lib';
import { hasJourney } from '../../shared/flows';
import type { Team } from '../../shared/teams';
import { trainingPerms } from '../screens/trainingHelpers';

export const TOUR_START = 'et-tour-start';
const CHANGED = 'et-tours-changed';
/** Set once the first tour has opened by itself, so it never opens by itself again. */
const OFFERED_KEY = 'et_tour_offered';
/** The page guides that have opened by themselves (each does so once). */
const PAGES_KEY = 'et_tours_pages';
/** '0' = guides never open by themselves (the person turned them off). */
const AUTO_KEY = 'et_tours_auto';
const PAD = 6;
/** How long to look for a step's element after the page changes (a route, a click); otherwise it is there or not. */
const FIND_MS = 2500;
const QUICK_MS = 250;

export const startTour = (id: TourId) => window.dispatchEvent(new CustomEvent<TourId>(TOUR_START, { detail: id }));

const read = (key: string) => { try { return localStorage.getItem(key); } catch { return null; } };
const write = (key: string, v: string) => { try { localStorage.setItem(key, v); } catch { /* private mode: just not remembered */ } window.dispatchEvent(new Event(CHANGED)); };
const readDone = () => read(TOURS_KEY);
const readAuto = () => read(AUTO_KEY) !== '0';
const subscribe = (fn: () => void) => {
  window.addEventListener(CHANGED, fn);
  window.addEventListener('storage', fn);
  return () => { window.removeEventListener(CHANGED, fn); window.removeEventListener('storage', fn); };
};

/** The tours this person has finished. */
export function useToursDone(): Set<string> {
  const raw = useSyncExternalStore(subscribe, readDone, () => null);
  return parseDone(raw);
}

/** Whether guides open by themselves. */
export function useToursAuto(): [boolean, (on: boolean) => void] {
  const on = useSyncExternalStore(subscribe, readAuto, () => true);
  return [on, (v) => write(AUTO_KEY, v ? '1' : '0')];
}

function markDone(id: string) {
  const done = parseDone(readDone());
  done.add(id);
  write(TOURS_KEY, serializeDone(done));
}

function markOffered(id: string) {
  const seen = parseDone(read(PAGES_KEY));
  if (seen.has(id)) return;
  seen.add(id);
  write(PAGES_KEY, serializeDone(seen));
}

/** The first element matching the selector that is on the screen. */
function findVisible(selector: string): HTMLElement | null {
  for (const el of document.querySelectorAll<HTMLElement>(selector)) {
    const r = el.getBoundingClientRect();
    if (r.width > 0 && r.height > 0 && getComputedStyle(el).visibility !== 'hidden') return el;
  }
  return null;
}

const boxOf = (el: HTMLElement): Box => {
  const r = el.getBoundingClientRect();
  return { top: r.top - PAD, left: r.left - PAD, width: r.width + PAD * 2, height: r.height + PAD * 2 };
};
const same = (a: Box | null, b: Box | null) => !!a && !!b && Math.abs(a.top - b.top) < 1 && Math.abs(a.left - b.left) < 1 && Math.abs(a.width - b.width) < 1 && Math.abs(a.height - b.height) < 1;

type Status = 'finding' | 'shown' | 'waiting';

export function TourHost({ ctx, autoStart }: { ctx: TourCtx; autoStart: boolean }) {
  const tt = useTourT();
  const navigate = useNavigate();
  const loc = useLocation();
  const [tourId, setTourId] = useState<TourId | null>(null);
  /** The guide opened by itself (it then offers «don't show by themselves»). */
  const [auto, setAuto] = useState(false);
  const running = useRef(false);
  running.current = !!tourId;
  const [i, setI] = useState(0);
  const dir = useRef<1 | -1>(1);
  const [status, setStatus] = useState<Status>('finding');
  const [box, setBox] = useState<Box | null>(null);
  const el = useRef<HTMLElement | null>(null);
  /** The step before this one wasn't on the screen: the wait was done then, so a hidden menu's steps pass at once */
  const passing = useRef(false);
  const card = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState({ w: 340, h: 200 });
  const [vp, setVp] = useState({ w: window.innerWidth, h: window.innerHeight });

  const tour = tourId ? tourById(tourId) : undefined;
  const step = tour?.steps[i];

  const begin = useCallback((id: TourId, byItself = false) => {
    const t = tourById(id);
    if (!t) return;
    // A page guide opened from Help goes to its page first
    if (t.page && t.route && !t.page(window.location.pathname.replace(/^\/admin/, '') || '/', ctx)) navigate(t.route);
    if (t.page) markOffered(id);
    dir.current = 1; setI(0); setBox(null); setStatus('finding'); setAuto(byItself); setTourId(id);
  }, [ctx, navigate]);
  const close = useCallback(() => { setTourId(null); el.current = null; setBox(null); }, []);
  // Skipping the first tour, which opened by itself, means «not now»: the page guides stay behind their button too
  const skip = useCallback(() => { if (auto && tourId === 'start') write(AUTO_KEY, '0'); close(); }, [auto, tourId, close]);
  const go = useCallback((d: 1 | -1) => { dir.current = d; setBox(null); setStatus('finding'); setI((n) => n + d); }, []);
  const finish = useCallback(() => { if (tourId) markDone(tourId); close(); }, [tourId, close]);

  // Started from Help (or the end of another tour)
  useEffect(() => {
    const on = (e: Event) => begin((e as CustomEvent<TourId>).detail);
    window.addEventListener(TOUR_START, on);
    return () => window.removeEventListener(TOUR_START, on);
  }, [begin]);

  // The first visit: the «get to know» tour opens by itself, once
  useEffect(() => {
    if (!autoStart) return;
    let offered = true;
    try { offered = localStorage.getItem(OFFERED_KEY) === '1' || parseDone(readDone()).has('start'); } catch { /* ignore */ }
    if (offered || !readAuto()) return;
    const t = setTimeout(() => {
      try { localStorage.setItem(OFFERED_KEY, '1'); } catch { /* ignore */ }
      begin('start', true);
    }, 700);
    return () => clearTimeout(t);
  }, [autoStart, begin]);

  // Every other page: its own guide opens the first time the page does (after the first tour has had its turn)
  const pageTour = pageTourFor(tourPath(loc), ctx);
  useEffect(() => {
    if (!pageTour || !readAuto() || read(OFFERED_KEY) !== '1') return;
    if (parseDone(read(PAGES_KEY)).has(pageTour.id) || parseDone(readDone()).has(pageTour.id)) return;
    const t = setTimeout(() => { if (!running.current) begin(pageTour.id, true); }, 900);
    return () => clearTimeout(t);
  }, [pageTour?.id]); // eslint-disable-line react-hooks/exhaustive-deps

  // Past the last step (or before the first, going back): end, or turn around
  useEffect(() => {
    if (!tour) return;
    if (i >= tour.steps.length) finish();
    else if (i < 0) { dir.current = 1; setI(0); }
  }, [tour, i, finish]);

  // Find the step's element: go to its page, wait for it, skip it if it never comes
  useEffect(() => {
    if (!step) return;
    el.current = null;
    const route = routeOf(step, ctx);
    if (route && loc.pathname !== route) navigate(route);
    if (!step.target) { passing.current = false; setStatus(step.until ? 'waiting' : 'shown'); return; }
    const started = Date.now();
    const before = tour?.steps[i - dir.current];
    const patience = step.route || step.until || before?.click || before?.until || before?.route ? FIND_MS : passing.current ? 0 : QUICK_MS;
    let timer = 0;
    const look = () => {
      const found = findVisible(step.target!);
      if (found) {
        el.current = found;
        passing.current = false;
        found.scrollIntoView({ block: 'nearest', inline: 'nearest' });
        setBox(boxOf(found));
        setStatus('shown');
        return;
      }
      if (Date.now() - started > patience) {
        if (step.until) setStatus('waiting');
        else if (step.orCenter) { setBox(null); setStatus('shown'); }
        else { passing.current = true; go(dir.current); }
        return;
      }
      timer = window.setTimeout(look, 100);
    };
    timer = window.setTimeout(look, 60);
    return () => clearTimeout(timer);
  }, [tourId, i]); // eslint-disable-line react-hooks/exhaustive-deps

  // A step that waits for something (the student card to open) goes on once it is there
  useEffect(() => {
    if (!step?.until) return;
    const sel = step.until;
    const t = window.setInterval(() => { if (findVisible(sel)) go(1); }, 200);
    return () => clearInterval(t);
  }, [step, go]);

  // A click step: clicking the lit element goes on (the click itself still happens)
  useEffect(() => {
    if (!step?.click || status !== 'shown' || step.until) return;
    const on = (e: MouseEvent) => { if (el.current && e.target instanceof Node && el.current.contains(e.target)) window.setTimeout(() => go(1), 60); };
    document.addEventListener('click', on, true);
    return () => document.removeEventListener('click', on, true);
  }, [step, status, go]);

  // Follow the element while the page scrolls, resizes or a drawer slides in
  useEffect(() => {
    if (status !== 'shown' || !el.current) return;
    let raf = 0;
    const tick = () => {
      if (el.current?.isConnected) {
        const b = boxOf(el.current);
        setBox((old) => (same(old, b) ? old : b));
      }
      raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [status, i]);

  useEffect(() => {
    if (!tour) return;
    const resize = () => setVp({ w: window.innerWidth, h: window.innerHeight });
    window.addEventListener('resize', resize);
    return () => window.removeEventListener('resize', resize);
  }, [tour]);

  useLayoutEffect(() => {
    if (!card.current) return;
    const w = card.current.offsetWidth, h = card.current.offsetHeight;
    if (w !== size.w || h !== size.h) setSize({ w, h });
  });

  const last = !!tour && i === tour.steps.length - 1;
  const waitsForClick = !!step?.click || !!step?.until;
  // Going back to a step that waits for something already there (the open card) would only bounce forward again
  const canBack = !!tour && i > 0 && !tour.steps[i - 1]?.until;

  useEffect(() => {
    if (!tour) return;
    const key = (e: KeyboardEvent) => {
      if (e.key === 'Escape') { e.stopPropagation(); e.preventDefault(); skip(); }
      else if ((e.key === 'ArrowRight' || e.key === 'Enter') && status === 'shown' && !waitsForClick && !(e.target instanceof HTMLInputElement || e.target instanceof HTMLTextAreaElement)) {
        e.preventDefault();
        if (last) finish(); else go(1);
      } else if (e.key === 'ArrowLeft' && canBack) { e.preventDefault(); go(-1); }
    };
    window.addEventListener('keydown', key, true);
    return () => window.removeEventListener('keydown', key, true);
  }, [tour, status, waitsForClick, last, i, go, skip, canBack, finish]);

  if (!tour) {
    // The corner button: this page's guide again
    return pageTour ? (
      <button className="tour-fab" onClick={() => begin(pageTour.id)} title={tt.ui.guideBtnHint} aria-label={tt.ui.guideBtnHint}>
        <CircleHelp size={16} aria-hidden /> {tt.ui.guideBtn}
      </button>
    ) : null;
  }
  if (!step || status === 'finding') return null;

  const words = tt.steps[`${tour.id}.${step.id}`] || { title: '', body: '' };
  const body = typeof words.body === 'function' ? words.body(ctx) : words.body;
  const target = status === 'shown' && el.current ? box : null;
  const waiting = status === 'waiting';
  const place = placeCard(target, size, vp);
  // Count the steps that will show: those whose element is on the screen, and any past a page change still ahead
  const counts = tour.steps.map((s, k) => !s.target || !!s.route || !!s.click || !!s.until || k === i
    || tour.steps.slice(i, k).some((p) => p.click || p.until || p.route) || !!findVisible(s.target));
  const shown = counts.filter(Boolean).length;
  const at = counts.slice(0, i + 1).filter(Boolean).length;
  const next = tour.next && tourById(tour.next);
  const offerNext = last && next && (!next.when || next.when(ctx));

  return (
    <div className="tour-layer" role="dialog" aria-modal={!waiting} aria-labelledby="tour-title">
      {!waiting && (target ? (
        <>
          {/* Four panes around the lit element catch clicks outside it; a click step lets clicks through the hole */}
          <div className="tour-block" style={{ top: 0, left: 0, right: 0, height: Math.max(0, target.top) }} />
          <div className="tour-block" style={{ top: target.top + target.height, left: 0, right: 0, bottom: 0 }} />
          <div className="tour-block" style={{ top: target.top, left: 0, width: Math.max(0, target.left), height: target.height }} />
          <div className="tour-block" style={{ top: target.top, left: target.left + target.width, right: 0, height: target.height }} />
          {!step.click && <div className="tour-block" style={{ top: target.top, left: target.left, width: target.width, height: target.height }} />}
          <div className={`tour-spot ${step.click ? 'tour-spot-click' : ''}`} style={{ top: target.top, left: target.left, width: target.width, height: target.height }} />
        </>
      ) : <div className="tour-dim" />)}
      <div ref={card} className={`tour-card tour-side-${waiting ? 'dock' : place.side}`}
        style={waiting ? undefined : { top: place.top, left: place.left }}>
        <div className="tour-card-head">
          <span className="tour-count">{tt.ui.step(Math.max(1, at), Math.max(at, shown))}</span>
          <button className="icon-btn icon-btn-xs" onClick={skip} title={tt.ui.close} aria-label={tt.ui.close}><X size={15} /></button>
        </div>
        <h3 id="tour-title">{words.title}</h3>
        <p>{body}</p>
        {waitsForClick && (
          <p className="tour-hint"><MousePointerClick size={15} aria-hidden /> {waiting ? tt.ui.waitHint : tt.ui.clickHint}</p>
        )}
        <div className="tour-progress" aria-hidden><span style={{ width: `${(at / Math.max(at, shown)) * 100}%` }} /></div>
        <div className="tour-actions">
          {!last && <button className="btn btn-ghost btn-sm" onClick={skip}>{tt.ui.skip}</button>}
          <span className="tour-gap" />
          {canBack && <button className="btn btn-ghost btn-sm" onClick={() => go(-1)} aria-label={tt.ui.back} title={tt.ui.back}><ArrowLeft size={14} />{last && ` ${tt.ui.back}`}</button>}
          {offerNext && next && <button className="btn btn-sm" onClick={() => { markDone(tour.id); begin(next.id); }}>{tt.ui.nextTour(tt.tours[next.id].title)}</button>}
          {!waitsForClick && (last
            ? <button className="btn btn-primary btn-sm" autoFocus onClick={finish}>{tt.ui.done}</button>
            : <button className="btn btn-primary btn-sm" autoFocus onClick={() => go(1)}>{tt.ui.next} <ArrowRight size={14} /></button>)}
        </div>
        {auto && <button className="link-btn tour-off" onClick={() => { write(AUTO_KEY, '0'); close(); }}>{tt.ui.noAuto}</button>}
      </div>
    </div>
  );
}

/** What the tours need to know about the person: their first name, home page, and whether their team has a journey. */
export function tourCtx(me: Me, team?: Team): TourCtx {
  const training = team?.id === 'surgalt';
  return {
    name: firstName(me.actual.name.trim()),
    home: me.persona.role === 'admin' && !me.persona.teams.length ? 'director' : homeFor(me, team),
    journey: hasJourney(team) || (training && trainingPerms(me).canViewAll),
    training,
  };
}

/** The tours Help offers this person. */
export const toursFor = (ctx: TourCtx) => TOURS.filter((t) => !t.when || t.when(ctx));

/** The page guides Help offers: one per page in this person's menu (and the pages everyone has). */
export function pageToursFor(ctx: TourCtx) {
  const links = new Set([...document.querySelectorAll<HTMLAnchorElement>('.sidebar .nav a')].map((a) => a.pathname.replace(/^\/admin/, '') || '/'));
  links.add('/search'); links.add('/help'); links.add('/messages');
  const seen = new Set<string>();
  return PAGE_TOURS.filter((t) => {
    const path = [...links].find((p) => t.page!(p, ctx));
    if (!path || !t.route) return false;
    if (seen.has(t.id)) return false;
    seen.add(t.id);
    return true;
  });
}
