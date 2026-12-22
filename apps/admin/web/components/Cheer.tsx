// The warm top of every home screen: a greeting on the team's own clock (Seoul or Ulaanbaatar) over a soft
// time-of-day gradient, a rotating line of thanks, a gentle "you helped N students" count, a seasonal city scene,
// and this week's wins. Nothing here ranks people.
import { lazy, Suspense, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { useQuery } from '@tanstack/react-query';
import { ChevronDown, ChevronUp, Sun } from 'lucide-react';
import { api, qs } from '../api';
import { useT } from '../i18n';
import { useUX } from '../uxText';
import { firstName, longDate, type Me } from '../lib';
import { timeZoneFor, type Milestone } from '../../shared/milestones';
import type { Team } from '../../shared/teams';
import { FlagKR, SproutArt, seasonOf } from './Art';
import { moversOf, Scene } from '../home/scenes';
import { previewHoliday, useHero, useHolidayPreview, useWeather } from '../home/hero';
import { holidayOn } from '../home/holidays';
import { useHomeText } from '../home/text';
import { photoUrl } from '../prefs/photos';
import type { ScenePart, Weather } from '../prefs/home';

export interface Win { key: string; first: string; school: string | null; milestone: Milestone; at: string; mine: boolean; dest: 'KR' | 'MN' }
interface CheerData { wins: Win[]; helped: { count: number; scope: 'me' | 'team' | 'all' } }

// Only for people who turned them on
const WeatherLayer = lazy(() => import('../home/Weather').then((m) => ({ default: m.WeatherLayer })));
const Dress = lazy(() => import('../home/Dress').then((m) => ({ default: m.Dress })));

type DayPart = ScenePart;
const PART_EMOJI: Record<DayPart, string> = { morning: '☀️', afternoon: '🌤️', sunset: '🌇', night: '🌙' };

export const prefersReducedMotion = () => typeof window !== 'undefined' && !!window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;

/** Wall-clock time in a time zone, ticking once a minute. */
export function useZonedNow(timeZone: string) {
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
export const partOf = (h: number): DayPart => (h >= 5 && h < 11 ? 'morning' : h >= 11 && h < 17 ? 'afternoon' : h >= 17 && h < 20 ? 'sunset' : 'night');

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
function CheerLine({ own, others }: { own: string; others: boolean }) {
  const { t } = useT();
  const lines = useMemo(() => {
    // Every third line is a student's quote
    const out: { text: string; who?: string }[] = [];
    if (own && !others) return [{ text: own }];
    const q = t.cheerQuotes as { text: string; who: string }[];
    (t.cheerLines as string[]).forEach((text, i) => { out.push({ text }); if (i % 2 === 1 && q[(i >> 1) % q.length]) out.push(q[(i >> 1) % q.length]); if (own && i % 2 === 0) out.push({ text: own }); });
    return out;
  }, [t, own, others]);
  const day = Math.floor(Date.now() / 864e5);
  const [i, setI] = useState(() => (own ? 1 : day * 7 + Math.floor(Math.random() * 3)) % lines.length);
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
        {line.who ? <>“{line.text}” <span className="cheer-who">· {line.who}</span></> : line.text}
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

/** The full picture greets each person once a day (the first home visit), or on every visit when they chose so; after
 *  that a slim band keeps the greeting and the clock, and the picture is one click away. */
const SCENE_KEY = 'et_scene_day';
function useSceneOnceADay(everyVisit: boolean): [boolean, (v: boolean) => void] {
  const today = new Date().toDateString();
  const [full, setFull] = useState(() => { if (everyVisit) return true; try { return localStorage.getItem(SCENE_KEY) !== today; } catch { return true; } });
  // Remember the visit once the scene has shown (an effect, so React's double render in development doesn't eat it)
  useEffect(() => { if (full) try { localStorage.setItem(SCENE_KEY, today); } catch { /* ignore */ } }, [full, today]);
  return [full, setFull];
}

/** A person's own photos instead of a drawn place: one after another when there are several, each slowly growing. */
function Photos({ ids, zoom, onFail }: { ids: string[]; zoom: boolean; onFail: (id: string) => void }) {
  const [i, setI] = useState(0);
  useEffect(() => {
    if (ids.length < 2) return;
    const id = setInterval(() => { if (document.visibilityState === 'visible') setI((x) => x + 1); }, 14_000);
    return () => clearInterval(id);
  }, [ids.length]);
  const at = i % ids.length;
  return (
    <div className={`scene-photos ${zoom ? 'scene-photos-zoom' : ''}`} aria-hidden>
      {ids.map((id, k) => (k === at || k === (at + 1) % ids.length || k === (at - 1 + ids.length) % ids.length)
        && <img key={id} src={photoUrl(id)} alt="" className={k === at ? 'on' : ''} onError={() => onFail(id)} />)}
    </div>
  );
}

const WEATHER_SIGN = { clear: '☀️', cloudy: '☁️', rain: '🌧️', snow: '🌨️', fog: '🌫️' } as const;

/** The top of a home screen: the picture across the full width, with the greeting written over the sky. Which place,
 *  its weather, what moves and how big it is are each person's choice (Make it yours, Home). */
export function HomeHero({ me, team, quiet, children }: { me: Me; team?: Team; /** a page without a picture unless the person asks for one */ quiet?: boolean; children?: ReactNode }) {
  const hero = useHero();
  if (hero.size === 'off' || (quiet && !hero.sizeSet)) return null;
  return <Hero me={me} team={team}>{children}</Hero>;
}

function Hero({ me, team, children }: { me: Me; team?: Team; children?: ReactNode }) {
  const { t, lang } = useT();
  const ux = useUX();
  const h = useHomeText();
  const hero = useHero();
  const tz = timeZoneFor(team?.id);
  const now = useZonedNow(tz);
  const other = useZonedNow(tz === 'Asia/Seoul' ? 'Asia/Ulaanbaatar' : 'Asia/Seoul');
  const real = partOf(now.hour);
  const part = hero.time === 'auto' ? real : hero.time;
  const who = me.persona.viewAs ? firstName(me.persona.viewAs.label.split('·').pop()!.trim()) : hero.nickname || firstName(me.actual.name);
  const greet = real === 'morning' ? t.morning(who) : real === 'afternoon' ? t.afternoon(who) : real === 'sunset' ? t.evening(who) : t.night(who);
  const cheer = useCheer(me, team);
  const season = hero.season === 'auto' ? seasonOf(now.local.getMonth() + 1) : hero.season;
  const sceneRef = usePauseOffscreen();
  const [full, setFull] = useSceneOnceADay(hero.every === 'visit' && hero.size !== 'slim');
  const [failed, setFailed] = useState<string[]>([]);
  const preview = useHolidayPreview();

  // Something about the picture was changed in the panel: show it, also when it was folded for today
  const look = JSON.stringify([hero.place, hero.photos, hero.time, hero.season, hero.weather, hero.size, hero.moving, hero.speed, preview]);
  const before = useRef(look);
  useEffect(() => { if (before.current !== look) { before.current = look; setFull(hero.size !== 'slim'); } }, [look, hero.size, setFull]);

  const wantsWeather = hero.weather === 'real';
  const sky = useWeather(hero.city, wantsWeather).data;
  const weather: Weather = wantsWeather ? (sky?.kind === 'rain' || sky?.kind === 'snow' || sky?.kind === 'fog' ? sky.kind : 'none') : (hero.weather as Weather);
  const holiday = preview || (hero.holidays ? holidayOn(now.local, hero.birthday, tz === 'Asia/Seoul') : null);
  const moving = useMemo(() => {
    const m = moversOf(hero.place, hero.moving);
    if (wantsWeather && sky?.kind === 'cloudy') m.clouds = true;
    if (holiday === 'newYear') m.fireworks = true;
    return m;
  }, [hero.place, hero.moving, wantsWeather, sky?.kind, holiday]); // eslint-disable-line react-hooks/exhaustive-deps
  const photos = hero.photos.filter((id) => !failed.includes(id));

  const cityOf = (zone: string) => (zone === 'Asia/Seoul' ? t.citySeoul : t.cityUb);
  const when = (
    <div className="scene-when">{longDate(lang, now.local)} · <span title={tz}>{cityOf(tz)} {now.time}</span>
      {hero.clocks && <> · <span>{cityOf(tz === 'Asia/Seoul' ? 'Asia/Ulaanbaatar' : 'Asia/Seoul')} {other.time}</span></>}
      {wantsWeather && sky && sky.tempC !== null && <> · <span title={h.weatherCredit}>{sky.kind && <span aria-hidden>{WEATHER_SIGN[sky.kind]} </span>}{hero.city === 'seoul' ? t.citySeoul : t.cityUb} {Math.round(sky.tempC)}°</span></>}
    </div>
  );
  const previewBar = preview && <span className="scene-preview">{h.preview(h.holidayNames[preview])}<button type="button" onClick={() => previewHoliday(null)}>{h.stopPreview}</button></span>;
  if (!full || hero.size === 'slim' && !preview) {
    return (
      <section className={`scene-slim scene-slim-${part}`} aria-label={greet}>
        <div className="scene-slim-text">
          <h1 className="scene-slim-greet">{greet} <span className="scene-emoji" aria-hidden>{PART_EMOJI[real]}</span></h1>
          {when}
        </div>
        {children}
        {hero.size !== 'slim' && <button type="button" className="btn btn-ghost btn-sm scene-toggle" onClick={() => setFull(true)}><Sun size={15} /> {ux.sceneOpen}</button>}
      </section>
    );
  }
  const half = hero.size === 'half';
  return (
    <section ref={sceneRef} className={`scene scene-${photos.length ? 'night scene-photo' : part} ${half ? 'scene-half' : ''}`} data-speed={hero.speed === 'normal' ? undefined : hero.speed} aria-label={greet}>
      {photos.length ? <Photos ids={photos} zoom={hero.zoom && hero.speed !== 'still'} onFail={(id) => setFailed((x) => [...x, id])} />
        : <Scene place={hero.place} part={part} season={season} on={moving} half={half} />}
      {(weather !== 'none' || (wantsWeather && sky?.kind === 'cloudy') || holiday) && (
        <Suspense fallback={null}>
          <WeatherLayer kind={weather} grey={wantsWeather && sky?.kind === 'cloudy'} />
          {holiday && <Dress holiday={holiday} part={photos.length ? 'night' : part} half={half} year={now.local.getMonth() === 11 ? now.local.getFullYear() + 1 : now.local.getFullYear()} />}
        </Suspense>
      )}
      <div className="scene-scrim" aria-hidden />
      <button type="button" className="btn btn-sm scene-close" onClick={() => setFull(false)}><ChevronUp size={15} /> {ux.sceneClose}</button>
      <div className="scene-inner">
        {when}
        <h1 className="scene-greet">{greet} <span className="scene-emoji" aria-hidden>{PART_EMOJI[real]}</span></h1>
        {holiday && <p className="scene-wish">{h.wishes[holiday]}</p>}
        {(hero.quotes || hero.quote) && <CheerLine key={`${hero.quotes}${hero.quote}`} own={hero.quote} others={hero.quotes} />}
        <Helped data={cheer.data?.helped} />
        {children}
        {previewBar}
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
