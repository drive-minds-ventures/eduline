// Reading what a person saved about tables, lists and cards. A value may be from an older version or a different team,
// so nothing here trusts its shape: what isn't understood counts as "not set".
import type { StudentTag, Tint } from '../prefs/data';

export const TINTS: Tint[] = ['green', 'yellow', 'red', 'blue', 'purple', 'grey'];
export const isTint = (v: unknown): v is Tint => TINTS.includes(v as Tint);
export const isObj = (v: unknown): v is Record<string, any> => !!v && typeof v === 'object' && !Array.isArray(v);
export const obj = (v: unknown): Record<string, any> => (isObj(v) ? v : {});
export const strings = (v: unknown): string[] => (Array.isArray(v) ? [...new Set(v.filter((x): x is string => typeof x === 'string'))] : []);
export const oneOf = <T extends string>(v: unknown, all: readonly T[], standard: T): T => (all.includes(v as T) ? (v as T) : standard);
export const clamp = (v: unknown, min: number, max: number, standard: number) => {
  const n = typeof v === 'number' ? Math.round(v) : NaN;
  return Number.isFinite(n) ? Math.max(min, Math.min(max, n)) : standard;
};
export const newId = () => Math.random().toString(36).slice(2, 9);

/** Everything in `all`, in the saved order. Unknown ids are ignored; a new item comes in after the one that stands
 *  before it by default, so it appears where everybody else sees it. */
export function inOrder<T>(all: T[], saved: unknown, id: (x: T) => string): T[] {
  const byId = new Map(all.map((x) => [id(x), x]));
  const out: T[] = (Array.isArray(saved) ? [...new Set(saved.map(String))] : []).filter((k) => byId.has(k)).map((k) => byId.get(k) as T);
  if (!out.length) return all;
  all.forEach((x, i) => {
    if (out.includes(x)) return;
    const before = all.slice(0, i).reverse().find((p) => out.includes(p));
    out.splice(before ? out.indexOf(before) + 1 : 0, 0, x);
  });
  return out;
}
/** One step up (-1) or down (1). */
export function step<T>(list: T[], i: number, d: number): T[] {
  const j = i + d;
  if (i < 0 || j < 0 || j >= list.length) return list;
  const out = [...list];
  [out[i], out[j]] = [out[j], out[i]];
  return out;
}
/** Takes `key` out and puts it before `target` (or after it). */
export function place(list: string[], key: string, target: string, after = false): string[] {
  if (key === target || !list.includes(key) || !list.includes(target)) return list;
  const out = list.filter((x) => x !== key);
  out.splice(out.indexOf(target) + (after ? 1 : 0), 0, key);
  return out;
}

export const MAX_TAGS = 20;
export const cleanTags = (v: unknown): StudentTag[] => (Array.isArray(v) ? v : [])
  .filter((x) => isObj(x) && typeof x.id === 'string' && typeof x.name === 'string' && x.name.trim())
  .slice(0, MAX_TAGS).map((x) => ({ id: x.id, name: x.name.slice(0, 40), tint: isTint(x.tint) ? x.tint : 'grey' }));

/** The remembered choices under a cap: the ones not touched for longest go first. */
export function putKept(kept: unknown, key: string, value: unknown, max = 80, maxChars = 14_000): Record<string, unknown> | undefined {
  const { [key]: _old, ...rest } = obj(kept);
  const out: Record<string, unknown> = value === undefined || JSON.stringify(value).length > 2_000 ? rest : { ...rest, [key]: value };
  const keys = Object.keys(out);
  while (keys.length > max || JSON.stringify(out).length > maxChars) delete out[keys.shift()!];
  return keys.length ? out : undefined;
}
