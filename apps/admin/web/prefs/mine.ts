// A person's private marks: starred students and places pinned in the sidebar. Used by the sidebar, the home page and
// the student card, so all of them agree.
import { usePrefs } from './store';
import type { Pin, Star } from './data';

const list = <T,>(v: unknown, ok: (x: any) => boolean): T[] => (Array.isArray(v) ? v.filter((x) => x && typeof x === 'object' && ok(x)) : []);
const MAX = 40;

export function useStars() {
  const [data, set] = usePrefs('data');
  const stars = list<Star>(data.stars, (x) => Number.isFinite(x.et) && Number.isFinite(x.id) && typeof x.name === 'string');
  const has = (et: number, id: number) => stars.some((s) => s.et === et && s.id === id);
  const toggle = (s: Star) => set({ stars: has(s.et, s.id) ? stars.filter((x) => x.et !== s.et || x.id !== s.id) : [s, ...stars].slice(0, MAX) });
  return { stars, has, toggle };
}

export function usePins() {
  const [data, set] = usePrefs('data');
  // Only places inside the dashboard: never a link that leaves it
  const pins = list<Pin>(data.pins, (x) => typeof x.path === 'string' && /^\/(?!\/)/.test(x.path) && typeof x.label === 'string');
  const has = (path: string) => pins.some((p) => p.path === path);
  const toggle = (p: Pin) => set({ pins: has(p.path) ? pins.filter((x) => x.path !== p.path) : [...pins, p].slice(-MAX) });
  const save = (next: Pin[]) => set({ pins: next.slice(0, MAX) });
  return { pins, has, toggle, save };
}
