// The warm top of every home screen: a greeting on the team's own clock (Seoul or Ulaanbaatar) over a soft
// time-of-day gradient, a rotating line of thanks, a gentle "you helped N students" count, a seasonal city scene,
// and this week's wins. Nothing here ranks people.
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { useQuery } from '@tanstack/react-query';
import { ChevronDown, ChevronUp, Sun } from 'lucide-react';
import { api, qs } from '../api';
import { useT } from '../i18n';
import { useUX } from '../uxText';
import { firstName, longDate, type Me } from '../lib';
import { timeZoneFor, type Milestone } from '../../shared/milestones';
import type { Team } from '../../shared/teams';
import { FlagKR, SproutArt, seasonOf } from './Art';
import { SeoulScene } from './SeoulScene';

export interface Win { key: string; first: string; school: string | null; milestone: Milestone; at: string; mine: boolean; dest: 'KR' | 'MN' }
interface CheerData { wins: Win[]; helped: { count: number; scope: 'me' | 'team' | 'all' } }

type DayPart = 'morning' | 'afternoon' | 'sunset' | 'night';
const PART_EMOJI: Record<DayPart, string> = { morning: '☀️', afternoon: '🌤️', sunset: '🌇', night: '🌙' };

export const prefersReducedMotion = () => typeof window !== 'undefined' && !!window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;

/** Wall-clock time in a time zone, ticking once a minute. */
function useZonedNow(timeZone: string) {
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const id = setInterval(() => setNow(new Date()), 60_000);
    return () => clearInterval(id);
  }, []);
  return useMemo(() => {
    const parts = Object.fromEntries(new Intl.DateTimeFormat('en-US', { timeZone, year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', hourCycle: 'h23' })
      .formatToParts(now).map((p) => [p.type, p.value]));
    const local = new Date(Number(parts.year), Number(parts.month) - 1, Number(parts.day), Number(parts.hour), Number(parts.minute));
    return { local, hour: Number(parts.hour), time: `${String(parts.hour).padStart(2, '0')}:${parts.minute}` };
  }, [now, timeZone]);
}

/** The scene's four looks. Greetings: morning until 11, afternoon until 17, evening after. */
const partOf = (h: number): DayPart => (h >= 5 && h < 11 ? 'morning' : h >= 11 && h < 17 ? 'afternoon' : h >= 17 && h < 20 ? 'sunset' : 'night');

/** Counts up from 0 to the target once, gently. Instant for reduced motion. */
export function useCountUp(target: number, ms = 900) {
  const [v, setV] = useState(() => (prefersReducedMotion() ? target : 0));
  useEffect(() => {
    if (prefersReducedMotion() || target <= 0) { setV(target); return; }
    let raf = 0;
    const start = performance.now();
    const tick = (t: number) => {
      const k = Math.min(1, (t - start) / ms);
      setV(Math.round(target * (1 - Math.pow(1 - k, 3))));
      if (k < 1) raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [target, ms]);
  return v;
}

/** One line of thanks or motivation, now and then a student's words. Changes every half minute; pauses on hover. */
function CheerLine() {
  const { t } = useT();
  const lines = useMemo(() => {
    // Every third line is a student's quote
    const out: { text: string; who?: string }[] = [];
    const q = t.cheerQuotes as { text: string; who: string }[];
    (t.cheerLines as string[]).forEach((text, i) => { out.push({ text }); if (i % 2 === 1 && q[(i >> 1) % q.length]) out.push(q[(i >> 1) % q.length]); });
    return out;
  }, [t]);
  const day = Math.floor(Date.now() / 864e5);
  const [i, setI] = useState(() => (day * 7 + Math.floor(Math.random() * 3)) % lines.length);
  const paused = useRef(false);
  useEffect(() => {
    if (prefersReducedMotion()) return;
    const id = setInterval(() => { if (!paused.current && document.visibilityState === 'visible') setI((x) => (x + 1) % lines.length); }, 30_000);
    return () => clearInterval(id);
  }, [lines.length]);
  const line = lines[i % lines.length];
  return (
    <p className="cheer-line" onMouseEnter={() => { paused.current = true; }} onMouseLeave={() => { paused.current = false; }}>
      <span key={i} className="cheer-line-text">
        {line.who ? <>“{line.text}” <span className="cheer-who">— {line.who}</span></> : line.text}
      </span>
    </p>
  );
}

function Helped({ data }: { data?: CheerData['helped'] }) {
  const { t } = useT();
  const n = useCountUp(data?.count ?? 0);
  if (!data) return <div className="helped helped-loading" aria-hidden />;
  if (!data.count) return <div className="helped"><span className="helped-emoji" aria-hidden>🌱</span>{t.helpedNone}</div>;
  const text = data.scope === 'team' ? t.helpedTeam : data.scope === 'all' ? t.helpedAll : t.helpedMe;
  return (
    <div className="helped" aria-label={text(data.count)}>
      <span className="helped-emoji" aria-hidden>🤝</span>
      <span aria-hidden>{text(n)}</span>
    </div>
  );
}

export function useCheer(me: Me, team?: Team) {
  return useQuery({
    queryKey: ['cheer', team?.id, me.persona.bitrixUserId, me.persona.viewAs?.label],
    queryFn: () => api.get<CheerData>(`/api/cheer?${qs({ team: team?.id })}`),
    staleTime: 120_000, refetchInterval: 300_000, retry: false,
  });
}

/** Pauses the scene's animations while it is scrolled out of view, so it costs nothing while people work below. */
function usePauseOffscreen() {
  const ref = useRef<HTMLElement>(null);
  useEffect(() => {
    const el = ref.current;
    if (!el || typeof IntersectionObserver === 'undefined') return;
    const io = new IntersectionObserver(([e]) => { if (e.isIntersecting) el.removeAttribute('data-paused'); else el.setAttribute('data-paused', ''); });
    io.observe(el);
    return () => io.disconnect();
  }, []);
  return ref;
}

/** The top of a home screen: the Seoul scene across the full width, with the greeting written over the sky. */
/** The full Seoul scene greets each person once a day (the first home visit); after that a slim band keeps the
 *  greeting and the clock, and the scene is one click away. */
const SCENE_KEY = 'et_scene_day';
function useSceneOnceADay(): [boolean, (v: boolean) => void] {
  const today = new Date().toDateString();
  const [full, setFull] = useState(() => { try { return localStorage.getItem(SCENE_KEY) !== today; } catch { return true; } });
  // Remember the visit once the scene has shown (an effect, so React's double render in development doesn't eat it)
  useEffect(() => { if (full) try { localStorage.setItem(SCENE_KEY, today); } catch { /* ignore */ } }, [full, today]);
  return [full, setFull];
}

export function HomeHero({ me, team, children }: { me: Me; team?: Team; children?: ReactNode }) {
  const { t, lang } = useT();
  const ux = useUX();
  const tz = timeZoneFor(team?.id);
  const now = useZonedNow(tz);
  const part = partOf(now.hour);
  const who = firstName(me.persona.viewAs ? me.persona.viewAs.label.split('·').pop()!.trim() : me.actual.name);
  const greet = part === 'morning' ? t.morning(who) : part === 'afternoon' ? t.afternoon(who) : part === 'sunset' ? t.evening(who) : t.night(who);
  const cheer = useCheer(me, team);
  const season = seasonOf(now.local.getMonth() + 1);
  const sceneRef = usePauseOffscreen();
  const [full, setFull] = useSceneOnceADay();
  const when = <div className="scene-when">{longDate(lang, now.local)} · <span title={tz}>{tz === 'Asia/Seoul' ? t.citySeoul : t.cityUb} {now.time}</span></div>;
  if (!full) {
    return (
      <section className={`scene-slim scene-slim-${part}`} aria-label={greet}>
        <div className="scene-slim-text">
          <h1 className="scene-slim-greet">{greet} <span className="scene-emoji" aria-hidden>{PART_EMOJI[part]}</span></h1>
          {when}
        </div>
        {children}
        <button type="button" className="btn btn-ghost btn-sm scene-toggle" onClick={() => setFull(true)}><Sun size={15} /> {ux.sceneOpen}</button>
      </section>
    );
  }
  return (
    <section ref={sceneRef} className={`scene scene-${part}`} aria-label={greet}>
      <SeoulScene part={part} season={season} />
      <div className="scene-scrim" aria-hidden />
      <button type="button" className="btn btn-sm scene-close" onClick={() => setFull(false)}><ChevronUp size={15} /> {ux.sceneClose}</button>
      <div className="scene-inner">
        {when}
        <h1 className="scene-greet">{greet} <span className="scene-emoji" aria-hidden>{PART_EMOJI[part]}</span></h1>
        <CheerLine />
        <Helped data={cheer.data?.helped} />
        {children}
      </div>
    </section>
  );
}

/** "This week's wins": one folded line; opened, first name → university, flag, milestone. */
export function WinsStrip({ me, team }: { me: Me; team?: Team }) {
  const { t } = useT();
  const ux = useUX();
  const q = useCheer(me, team);
  const [open, setOpen] = useState(false);
  const wins = q.data?.wins || [];
  if (q.isLoading || q.error || !wins.length) return null;
  return (
    <section className={`wins wins-fold ${open ? 'wins-open' : ''}`}>
      <button type="button" className="wins-head" aria-expanded={open} onClick={() => setOpen(!open)}>
        {open ? <ChevronUp size={15} /> : <ChevronDown size={15} />}
        <span aria-hidden>🎉</span> <b>{ux.winsFold(wins.length)}</b>
        {!open && <span className="wins-peek">{wins.slice(0, 3).map((w) => w.first).join(', ')}{wins.length > 3 ? '…' : ''}</span>}
      </button>
      {open && (
        <ul className="wins-list">
          {wins.map((w) => (
            <li key={w.key} className={`win win-${w.milestone}`}>
              <b>{w.first}</b>
              {w.school && <><span className="win-arrow" aria-hidden>→</span><span>{w.school}</span></>}
              {w.dest === 'KR' && <FlagKR size={11} />}
              <span className="win-what">{t.winText[w.milestone]}</span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

/** A polished "nothing to do" state: a little sprout instead of a blank list. */
export function CaughtUp({ title, children, action }: { title?: ReactNode; children?: ReactNode; action?: ReactNode }) {
  const { t } = useT();
  return (
    <div className="caught-up">
      <SproutArt />
      <div className="caught-up-title">{title || t.caughtUp}</div>
      {children && <div className="caught-up-text">{children}</div>}
      {action}
    </div>
  );
}
