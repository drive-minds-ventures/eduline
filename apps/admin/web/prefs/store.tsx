// Each person's settings: read from the server once, kept in this browser for a quick first paint, and saved a moment
// after each change, one area at a time (two open tabs don't undo each other).
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { api, ApiError, fetchAuthed } from '../api';
import { applyLook, forgetLastLook } from './applyLook';
import { AREAS, type Area, type Prefs } from './types';

type Saved = Partial<Prefs>;
export type SaveState = 'saved' | 'saving' | 'local' | 'failed';
interface Store {
  prefs: Prefs;
  /** The person's settings also while the standard look is on (the panel shows these). */
  mine: Prefs;
  update: <A extends Area>(area: A, patch: Partial<Prefs[A]> | ((now: Prefs[A]) => Partial<Prefs[A]>)) => void;
  replace: (next: Saved) => void;
  reset: (area: Area) => void;
  /** "Show the standard look": everything as on day one, without losing anything, until turned off. */
  standard: boolean;
  setStandard: (on: boolean) => void;
  state: SaveState;
  /** The server's copy has arrived (or can't be had). */
  loaded: boolean;
}

const empty = (): Prefs => Object.fromEntries(AREAS.map((a) => [a, {}])) as unknown as Prefs;
const isObj = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v);
/** Whatever was saved, as a full Prefs: unknown areas dropped, anything that isn't an object ignored. */
export function clean(raw: unknown): Prefs {
  const out = empty();
  if (isObj(raw)) for (const a of AREAS) if (isObj(raw[a])) (out as any)[a] = raw[a];
  return out;
}

const Ctx = createContext<Store | null>(null);
/** Areas the standard look puts aside. Stars, notes, chat and alert settings are work, not looks: they stay. */
const LOOKS: Area[] = ['look', 'home', 'nav', 'fun'];
const PLAIN_KEY = 'et_standard_look';

export function PrefsProvider({ email, children }: { email: string; children: ReactNode }) {
  const key = `et_prefs_${email}`;
  const [mine, setMine] = useState<Prefs>(() => { try { return clean(JSON.parse(localStorage.getItem(key) || '{}')); } catch { return empty(); } });
  const [standard, setPlain] = useState(() => { try { return sessionStorage.getItem(PLAIN_KEY) === '1'; } catch { return false; } });
  const [state, setState] = useState<SaveState>('saved');
  const [loaded, setLoaded] = useState(false);
  const dirty = useRef(new Set<Area>());
  const now = useRef(mine);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const readOnly = useRef(false);

  const keep = useCallback((next: Prefs) => {
    now.current = next;
    setMine(next);
    try { localStorage.setItem(key, JSON.stringify(next)); } catch { /* private mode */ }
  }, [key]);

  const body = () => Object.fromEntries([...dirty.current].map((a) => [a, Object.keys(now.current[a]).length ? now.current[a] : null]));
  const save = useCallback(async () => {
    if (!dirty.current.size || readOnly.current) return;
    const sent = [...dirty.current];
    const payload = body();
    dirty.current.clear();
    setState('saving');
    try {
      await api.patch('/api/prefs', payload);
      setState(dirty.current.size ? 'saving' : 'saved');
    } catch (e) {
      for (const a of sent) dirty.current.add(a);
      // A read-only account keeps its settings in this browser.
      if (e instanceof ApiError && e.status === 403) { readOnly.current = true; setState('local'); return; }
      setState('failed');
      if (!(e instanceof ApiError && e.status === 400)) timer.current = setTimeout(() => void save(), 15_000);
    }
  }, []);

  useEffect(() => {
    let live = true;
    api.get<{ prefs: unknown }>('/api/prefs').then((r) => {
      if (!live) return;
      const next = clean(r.prefs);
      for (const a of dirty.current) (next as any)[a] = now.current[a]; // changed while it was loading
      // Settings kept only in this browser (a read-only account, or the first save never arrived) are not thrown away.
      if (!Object.keys((r.prefs as object) || {}).length) return;
      keep(next);
    }).catch(() => { /* the copy in this browser is used */ }).finally(() => { if (live) setLoaded(true); });
    // Leaving the page before the save went out
    const flush = () => {
      if (!dirty.current.size || readOnly.current) return;
      const payload = body();
      dirty.current.clear();
      void fetchAuthed('/api/prefs', { method: 'PATCH', keepalive: true, headers: { 'content-type': 'application/json' }, body: JSON.stringify(payload) }).catch(() => undefined);
    };
    window.addEventListener('pagehide', flush);
    return () => { live = false; window.removeEventListener('pagehide', flush); clearTimeout(timer.current); flush(); };
  }, [keep]);

  const touch = useCallback((areas: Area[], next: Prefs) => {
    for (const a of areas) dirty.current.add(a);
    keep(next);
    clearTimeout(timer.current);
    if (!readOnly.current) { setState('saving'); timer.current = setTimeout(() => void save(), 700); }
  }, [keep, save]);

  const store = useMemo<Store>(() => {
    const plain = { ...mine, ...Object.fromEntries(LOOKS.map((a) => [a, {}])) } as Prefs;
    return {
      mine, prefs: standard ? plain : mine, standard, state, loaded,
      setStandard: (on) => { setPlain(on); try { if (on) sessionStorage.setItem(PLAIN_KEY, '1'); else sessionStorage.removeItem(PLAIN_KEY); } catch { /* ignore */ } },
      update: (area, patch) => {
        const cur = now.current[area];
        const merged: any = { ...cur, ...(typeof patch === 'function' ? patch(cur) : patch) };
        for (const k of Object.keys(merged)) if (merged[k] === undefined) delete merged[k];
        touch([area], { ...now.current, [area]: merged });
      },
      replace: (next) => touch(Object.keys(next) as Area[], { ...now.current, ...next }),
      reset: (area) => touch([area], { ...now.current, [area]: {} }),
    };
  }, [mine, standard, state, loaded, touch]);

  useEffect(() => { applyLook(store.prefs.look, store.prefs.me.photos); }, [store.prefs.look, store.prefs.me.photos]);
  // The evening theme and the seasons change by themselves
  useEffect(() => {
    const id = setInterval(() => applyLook(store.prefs.look, store.prefs.me.photos), 5 * 60_000);
    return () => clearInterval(id);
  }, [store.prefs.look, store.prefs.me.photos]);

  return <Ctx.Provider value={store}>{children}</Ctx.Provider>;
}

const none: Store = { prefs: empty(), mine: empty(), update: () => {}, replace: () => {}, reset: () => {}, standard: false, setStandard: () => {}, state: 'saved', loaded: false };
/** The whole store. Outside the provider (the sign-in page) everything is standard. */
export const usePrefsStore = () => useContext(Ctx) || none;

/** One area: `const [home, setHome] = usePrefs('home')`; setHome({ scene: 'steppe' }) changes only that key, and
 *  undefined puts a key back to standard. */
export function usePrefs<A extends Area>(area: A): [Prefs[A], (patch: Partial<Prefs[A]> | ((now: Prefs[A]) => Partial<Prefs[A]>)) => void] {
  const s = usePrefsStore();
  const { update } = s;
  const set = useCallback((patch: Partial<Prefs[A]> | ((now: Prefs[A]) => Partial<Prefs[A]>)) => update(area, patch), [update, area]);
  return [s.prefs[area], set];
}

export { forgetLastLook };
