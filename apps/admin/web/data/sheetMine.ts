// What a person changed on the spreadsheet for themselves, laid over the views everybody has: which view opens first,
// its sort, grouping and row size, the order and look of saved views, the look of the grid, dragging columns.
import { useEffect, useMemo, useRef, useState, type CSSProperties, type DragEvent } from 'react';
import { useSearchParams } from 'react-router';
import { usePrefs } from '../prefs/store';
import type { SheetPrefs, ViewLayer } from '../prefs/data';
import type { Row } from '../lib';
import { allView, type Col, type Ctx, type Dataset, type SheetConfig, type WebPreset } from '../sheet';
import { withTags, type Active, type Opened } from '../sheetPanel';
import { clamp, inOrder, isObj, isTint, obj, oneOf } from './clean';
import { cleanRules, tintsOf } from './rules';
import type { Marks } from './marks';

export type Layout = 'full' | 'compact' | 'summary';
export const viewKey = (a: Active) => `${a.kind}:${a.id}`;
interface ViewLike { id: number; config: SheetConfig }
export interface Known { presets: WebPreset[]; datasets: Dataset[]; views?: ViewLike[] }

/** The view a key names, or null when it isn't there (deleted, another team's, not loaded yet). */
export function openKey(key: string | undefined, k: Known): Opened | null {
  const [, kind, id] = /^(preset|view|all):(.+)$/.exec(key || '') || [];
  if (kind === 'preset') { const p = k.presets.find((x) => x.id === id); return p ? { active: { kind, id }, cfg: withTags(p) } : null; }
  if (kind === 'view') { const v = k.views?.find((x) => String(x.id) === id); return v ? { active: { kind, id }, cfg: withTags(v.config) } : null; }
  if (kind === 'all') { const d = k.datasets.find((x) => x.id === id); return d ? { active: { kind, id }, cfg: allView(d) } : null; }
  return null;
}

export function cleanLayer(v: unknown): ViewLayer {
  const x = obj(v);
  return {
    layout: ['full', 'compact', 'summary'].includes(x.layout) ? x.layout : undefined,
    sort: isObj(x.sort) && typeof x.sort.key === 'string' && (x.sort.dir === 1 || x.sort.dir === -1) ? { key: x.sort.key, dir: x.sort.dir } : undefined,
    group: typeof x.group === 'string' ? x.group : undefined,
  };
}
export const lay = (cfg: SheetConfig, l: ViewLayer): SheetConfig => ({
  ...cfg, ...(l.sort ? { sort: l.sort } : {}), ...(l.group !== undefined ? { groupBy: l.group || undefined } : {}),
});
/** What a change from the toolbar or a column's header means for the layer. Null: nothing to remember. */
export function noted(layer: ViewLayer, patch: Partial<SheetConfig>): ViewLayer | null {
  const keys = Object.keys(patch);
  // The whole view put back as it was
  if (keys.includes('dataset')) return layer.sort || layer.group !== undefined ? { ...layer, sort: undefined, group: undefined } : null;
  if (!keys.length || !keys.every((k) => k === 'sort' || k === 'groupBy')) return null;
  return { ...layer, ...('sort' in patch ? { sort: patch.sort } : {}), ...('groupBy' in patch ? { group: patch.groupBy || '' } : {}) };
}

const MAX_LAYERS = 40;
const LAST = 'last';

export function useSheetMine(team: string) {
  const [data, set] = usePrefs('data');
  const keep = data.keep !== false;
  const sheet = obj(data.sheet) as SheetPrefs;
  /** Picked something already: the start view doesn't take over any more. */
  const touched = useRef(false);
  const gone = useRef(new Set<string>());
  const patch = (f: (s: SheetPrefs) => Partial<SheetPrefs>) => set((d) => ({ sheet: { ...obj(d.sheet), ...f(obj(d.sheet) as SheetPrefs) } }));
  const at = (key: string) => `${team}/${key}`;
  const layerOf = (key: string) => (keep ? cleanLayer(obj(sheet.views)[at(key)]) : {});
  const saveLayer = (key: string, l: ViewLayer) => patch((s) => {
    const { [at(key)]: _was, ...rest } = obj(s.views);
    const out: Record<string, ViewLayer> = l.layout || l.sort || l.group !== undefined ? { ...rest, [at(key)]: JSON.parse(JSON.stringify(l)) } : rest;
    for (const k of Object.keys(out).slice(0, Math.max(0, Object.keys(out).length - MAX_LAYERS))) delete out[k];
    return { views: out };
  });
  const open = obj(sheet.open)[team] as string | undefined;
  const startKey = open === LAST ? (obj(sheet.last)[team] as string | undefined) : open;
  return {
    sheet, patch, touched, open, startKey,
    /** The view to open first, with what I changed on it. Null: the team's usual one. */
    start: (k: Known): Opened | null => (startKey && !gone.current.has(startKey) ? openKey(startKey, k) : null),
    lay: (o: Opened): Opened => ({ ...o, cfg: lay(o.cfg, layerOf(viewKey(o.active))) }),
    layout: (key: string, standard: Layout): Layout => layerOf(key).layout ?? standard,
    setLayout: (key: string, v: Layout) => { if (keep) saveLayer(key, { ...layerOf(key), layout: v }); },
    note: (key: string, change: Partial<SheetConfig>) => {
      touched.current = true;
      if (!keep) return;
      const next = noted(layerOf(key), change);
      if (next) saveLayer(key, next);
    },
    opened: (key: string) => { if (open === LAST && touched.current) patch((s) => ({ last: { ...obj(s.last), [team]: key } })); },
    setOpen: (v: string | undefined) => patch((s) => { const { [team]: _was, ...rest } = obj(s.open); return { open: v ? { ...rest, [team]: v } : rest }; }),
    /** A deleted view leaves nothing behind. */
    forget: (id: number) => {
      const key = `view:${id}`;
      gone.current.add(key);
      patch((s) => ({
        order: Array.isArray(s.order) ? s.order.filter((x) => x !== id) : undefined, top: Array.isArray(s.top) ? s.top.filter((x) => x !== id) : undefined,
        faces: Object.fromEntries(Object.entries(obj(s.faces)).filter(([k]) => k !== String(id))),
        open: Object.fromEntries(Object.entries(obj(s.open)).filter(([, v]) => v !== key)),
        views: Object.fromEntries(Object.entries(obj(s.views)).filter(([k]) => !k.endsWith(`/${key}`))),
      }));
    },
  };
}
export type SheetMine = ReturnType<typeof useSheetMine>;

/** Opens my start view once it's known, and the view a link names (/sheet?view=12, a pin in the sidebar). */
export function useSheetLinks({ mine, known, active, setState, onGone }: { mine: SheetMine; known: Known; active: Active; setState: (o: Opened) => void; onGone: () => void }) {
  const [params, setParams] = useSearchParams();
  const wanted = params.get('view');
  const key = viewKey(active);
  const ready = !!known.views;
  const seen = useRef('');
  const drop = () => { params.delete('view'); setParams(params, { replace: true }); };
  useEffect(() => {
    if (wanted || mine.touched.current) return;
    const o = mine.start(known);
    if (o && viewKey(o.active) !== key) setState(mine.lay(o));
  }, [mine.startKey, ready, known.presets.length]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    if (!wanted || !ready) return;
    mine.touched.current = true;
    const o = openKey(`view:${wanted}`, known);
    if (o) setState(mine.lay(o)); else { onGone(); drop(); }
  }, [wanted, ready]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    if (wanted && ready && key !== `view:${wanted}` && openKey(`view:${wanted}`, known) && seen.current === `view:${wanted}`) drop();
    seen.current = key;
    mine.opened(key);
  }, [key]); // eslint-disable-line react-hooks/exhaustive-deps
}

/** Saved views in my order, the ones kept on top first. */
export function orderViews<T extends { id: number }>(list: T[], s: SheetPrefs): T[] {
  const mine = inOrder(list, s.order, (v) => String(v.id));
  const top = Array.isArray(s.top) ? s.top : [];
  return [...mine.filter((v) => top.includes(v.id)), ...mine.filter((v) => !top.includes(v.id))];
}

// ---------------- the grid
export const MAX_FREEZE = 5;
export const lookOf = (s: SheetPrefs) => ({
  stripes: s.stripes === true, lines: oneOf(s.lines, ['rows', 'all', 'none'] as const, 'rows'),
  avatars: s.avatars !== false, numbers: s.numbers !== false, freeze: clamp(s.freeze, 0, MAX_FREEZE, 0),
});

export interface GridMine {
  marks: Marks;
  numW: number;
  shell: (nameW: number, widths: number[]) => Record<string, unknown>;
  rowClass: (r: Row) => string;
  cellTint: (r: Row, key: string) => string;
  head: (key: string) => Record<string, unknown>;
}

/** Everything the grid asks: colours by my rules, the look, and dragging a header to a new place. */
export function useGridMine({ sheet, rules, rows, cols, ctx, marks, onPlace }: {
  sheet: SheetPrefs; rules: unknown; rows: Row[]; cols: Col[]; ctx: Ctx; marks: Marks; onPlace: (key: string, target: string, after: boolean) => void;
}): GridMine {
  const look = lookOf(sheet);
  const [drag, setDrag] = useState<string | null>(null);
  const [over, setOver] = useState<{ key: string; after: boolean } | null>(null);
  const tints = useMemo(() => {
    const list = cleanRules(rules);
    const byKey = new Map(cols.map((c) => [c.key, c]));
    return new Map(list.length ? rows.map((r) => [r.key, tintsOf(list, r, byKey, ctx)]) : []);
  }, [rules, rows, cols, ctx.portal, ctx.users, ctx.options]); // eslint-disable-line react-hooks/exhaustive-deps
  const numW = look.numbers ? 48 : 8;
  return {
    marks, numW,
    shell: (nameW, widths) => {
      const style: Record<string, string> = { '--num-w': `${numW}px` };
      let left = 40 + numW + nameW;
      widths.slice(0, look.freeze).forEach((w, i) => { style[`--fz${i + 1}`] = `${left}px`; left += w; });
      return {
        style: style as CSSProperties, 'data-freeze': look.freeze ? Math.min(look.freeze, widths.length) : undefined, 'data-stripes': look.stripes ? '' : undefined, 'data-lines': look.lines === 'rows' ? undefined : look.lines,
        'data-plain-names': look.avatars ? undefined : '', 'data-no-numbers': look.numbers ? undefined : '',
      };
    },
    rowClass: (r) => { const x = tints.get(r.key)?.row; return x ? `tint-row tint-${x}` : ''; },
    cellTint: (r, key) => { const x = tints.get(r.key)?.cells?.[key]; return x && isTint(x) ? `tint-cell tint-${x}` : ''; },
    head: (key) => ({
      draggable: true, 'data-drag': drag === key ? '' : undefined, 'data-drop': over?.key === key && drag !== key ? (over.after ? 'after' : 'before') : undefined,
      onDragStart: (e: DragEvent) => { setDrag(key); e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', ''); },
      onDragEnd: () => { setDrag(null); setOver(null); },
      onDragOver: (e: DragEvent) => { if (!drag) return; e.preventDefault(); const b = e.currentTarget.getBoundingClientRect(); const after = e.clientX > b.left + b.width / 2; if (over?.key !== key || over.after !== after) setOver({ key, after }); },
      onDrop: (e: DragEvent) => { e.preventDefault(); if (drag && over) onPlace(drag, over.key, over.after); setDrag(null); setOver(null); },
    }),
  };
}
