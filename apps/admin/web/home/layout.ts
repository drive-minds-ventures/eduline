// Which blocks are on a home page and in what order. Pure functions: a saved page can come from a colleague or an older
// version, so blocks this page doesn't know are dropped, new standard blocks appear where they normally are, and a
// block that must stay (today's list, approvals, the queue) comes back if it is missing.
import type { BlockWidth, HomeTab, Placed } from '../prefs/home';

export interface BlockRule { id: string; /** can be moved, never taken off */ must?: boolean; /** may be there more than once */ many?: boolean }

const WIDTHS: BlockWidth[] = ['s', 'h', 'f'];
export const MAX_TABS = 6;
const isObj = (v: unknown): v is Record<string, any> => !!v && typeof v === 'object' && !Array.isArray(v);

function placed(x: unknown): Placed | null {
  if (!isObj(x) || typeof x.b !== 'string') return null;
  return {
    k: typeof x.k === 'string' && x.k ? x.k : x.b, b: x.b,
    ...(WIDTHS.includes(x.w) && x.w !== 'f' ? { w: x.w } : {}), ...(x.tall === true && x.w && x.w !== 'f' ? { tall: true } : {}),
    ...(Number.isInteger(x.view) ? { view: x.view } : {}),
    ...([3, 5, 10].includes(x.count) ? { count: x.count } : {}),
    ...(Array.isArray(x.numbers) ? { numbers: x.numbers.filter((n: unknown): n is string => typeof n === 'string') } : {}),
    ...(['number', 'bar', 'ring'].includes(x.shape) ? { shape: x.shape } : {}),
  };
}

export const standardBlocks = (standard: BlockRule[]): Placed[] => standard.map((r) => ({ k: r.id, b: r.id }));

/** The blocks to show, in order. `extra` are the blocks a person can add. */
export function blocksOf(tab: HomeTab | undefined, standard: BlockRule[], extra: BlockRule[]): Placed[] {
  if (!Array.isArray(tab?.blocks)) return standardBlocks(standard);
  const known = new Map([...standard, ...extra].map((r) => [r.id, r]));
  const keys = new Set<string>(), kinds = new Set<string>();
  const out: Placed[] = [];
  for (const raw of tab.blocks) {
    const p = placed(raw);
    const rule = p && known.get(p.b);
    if (!p || !rule || keys.has(p.k) || (kinds.has(p.b) && !rule.many)) continue;
    keys.add(p.k); kinds.add(p.b); out.push(p);
  }
  const off = new Set(Array.isArray(tab.off) ? tab.off : []);
  standard.forEach((r, i) => {
    if (kinds.has(r.id) || (off.has(r.id) && !r.must)) return;
    // After the nearest standard block that normally stands before it
    const before = standard.slice(0, i).reverse().find((x) => out.some((p) => p.b === x.id));
    const at = before ? out.findIndex((p) => p.b === before.id) + 1 : 0;
    out.splice(at, 0, { k: r.id, b: r.id });
    kinds.add(r.id);
  });
  return out;
}

/** What to save for a page: nothing at all when it is the standard one. */
export function tabWith(tab: HomeTab, blocks: Placed[], standard: BlockRule[]): HomeTab {
  const { blocks: _b, off: _o, ...rest } = tab;
  if (JSON.stringify(blocks) === JSON.stringify(standardBlocks(standard))) return rest;
  const off = standard.filter((r) => !blocks.some((p) => p.b === r.id)).map((r) => r.id);
  return { ...rest, blocks, ...(off.length ? { off } : {}) };
}

export function tabsOf(saved: unknown): HomeTab[] {
  const ids = new Set<string>();
  const list = (Array.isArray(saved) ? saved : []).filter((t): t is HomeTab => isObj(t) && typeof t.id === 'string' && !ids.has(t.id) && !!ids.add(t.id)).slice(0, MAX_TABS)
    .map((t) => ({ id: t.id, ...(typeof t.name === 'string' ? { name: t.name.slice(0, 30) } : {}), ...(Array.isArray(t.blocks) ? { blocks: t.blocks } : {}), ...(Array.isArray(t.off) ? { off: t.off } : {}) }));
  return list.length ? list : [{ id: 'main' }];
}

/** The list with item `from` standing where item `to` is. */
export function moved<T>(list: T[], from: number, to: number): T[] {
  if (from === to || from < 0 || to < 0 || from >= list.length || to >= list.length) return list;
  const out = [...list];
  out.splice(to, 0, ...out.splice(from, 1));
  return out;
}

export type Run = { kind: 'plain' | 'folds' | 'grid'; items: Placed[] };
/** Neighbours that are drawn together: folded lines sit close, small and half blocks share a grid, the rest stand alone. */
export function runsOf(blocks: Placed[], isFold: (b: string) => boolean): Run[] {
  const out: Run[] = [];
  for (const p of blocks) {
    const kind = p.w ? 'grid' : isFold(p.b) ? 'folds' : 'plain';
    const last = out[out.length - 1];
    if (last && last.kind === kind && kind !== 'plain') last.items.push(p); else out.push({ kind, items: [p] });
  }
  return out;
}
