// The spreadsheet itself. Works the way people used to Google Sheets expect:
//   click a cell to edit it · arrows / Tab / Enter move · start typing to replace a value · Delete clears
//   Ctrl+C copies · Ctrl+V pastes a value or a whole block from another spreadsheet · Ctrl+Z undoes
//   click a header: sort, filter, group, hide, move · drag a header's edge to resize · tick rows for bulk changes
// Every change is saved straight away and shown at once; if it is refused, the old value comes back.
import { useExport } from '../exports';
import { lateClass } from '../stageDays';
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import {
  ChevronDown, ChevronRight, ArrowUp, ArrowDown, ListFilter, Check, Link2, Phone, ListFilter as FilterIcon,
} from 'lucide-react';
import { api } from '../api';
import { useT } from '../i18n';
import { stageInfo, pipelineShort, moneyOf, sumByCurrency, type Row } from '../lib';
import { Avatar, StageBadge, Popover, EmptyState, useToast } from './ui';
import { FieldInput, useWidget, EssentialMark } from './Field';
import { useOpenRecord } from './RecordView';
import { NextAction } from './WorkList';
import { signedOn } from '../../shared/sheetTabs';
import { CANCEL, CODE, LINES, PAY_OK, isOwn, lineCode, ownOption } from '../../shared/ownFields';
import { isAuto, recordKey } from '../sheetLines';
import { dealFacts, raw, text, toneOf, toTable, toTsv, cellAt, ownCode, writableCol, WRITES_TO, groupOf, groupOn, groupable, isDateCol, sortValue, type Col, type Ctx, type PickItem } from '../sheet';
import { essentialOf, fieldColor } from '../fields';
import { hue } from '../../shared/text';
import { ColumnFilter, ColumnMenu } from './ColumnMenu';
import type { Cond, SheetConfig } from '../../shared/presets';

// ---------------------------------------------------------------- writing, with undo
export interface Change { r: Row; col: Col; before: unknown; after: unknown }

/** Writes cells (to the record, or for the teams' own columns to our own table) with the new value shown at once, and keeps an undo list (one entry per action). */
export function useSheetWriter(queryKey: unknown[]) {
  const qc = useQueryClient();
  const toast = useToast();
  const { t } = useT();
  const stack = useRef<Change[][]>([]);
  const [undoCount, setUndoCount] = useState(0);

  const patchCache = (at: Row, col: Col, v: unknown) => qc.setQueryData(queryKey, (old: { rows: Row[] } | undefined) => old && {
    ...old,
    rows: old.rows.map((x) => {
      if (isOwn(col.key)) {
        // Kept on the deal, so every row of the same student shows it
        const code = ownCode(at, col.key);
        return code && x.dealId === at.dealId ? { ...x, own: { ...x.own, [code]: v === null || v === undefined ? '' : String(v) } } : x;
      }
      const to = WRITES_TO[col.key];
      if (col.parent) return x.dealId === at.dealId && x.parent ? { ...x, parent: { ...x.parent, values: { ...x.parent.values, [col.key.slice(7)]: v } } } : x;
      // The student's phone shows on every record of theirs
      if (to?.contact) return x.contact && x.contactId === at.contactId ? { ...x, contact: { ...x.contact, [col.key.toLowerCase()]: String(v ?? '') } } : x;
      if (x.key !== recordKey(at)) return x;
      if (to) return { ...x, assignedById: Number(v) || null };
      if (col.contact) return { ...x, contact: x.contact && { ...x.contact, values: { ...x.contact.values, [col.key.slice(8)]: v } } };
      return { ...x, values: { ...x.values, [col.key]: v } };
    }),
  });

  const send = async (r: Row, col: Col, v: unknown) => {
    if (isOwn(col.key)) {
      const { own } = await api.patch<{ own: Record<string, string> }>(`/api/own/${r.dealId}`, { fields: { [ownCode(r, col.key)!]: v } });
      // A changed payment figure takes the manager's check off, and a new code is only known now
      const off = Object.fromEntries(LINES.map((n) => lineCode(PAY_OK, n)).filter((c) => !own[c]).map((c) => [c, '']));
      qc.setQueryData(queryKey, (old: { rows: Row[] } | undefined) => old && { ...old, rows: old.rows.map((x) => (x.dealId === r.dealId ? { ...x, own: { ...x.own, ...own, ...off } } : x)) });
      return;
    }
    if (col.parent) { await api.patch(`/api/record/2/${r.dealId}`, { fields: { [col.key.slice(7)]: v } }); return; }
    // Changing the consultant hands the student over: the to-dos, the app's chat and the bonus follow the same rules
    if (col.key === 'ASSIGNED' && r.entityTypeId === 2 && v) { await api.post('/api/handovers', { kind: 'direct', dealId: r.id, toUser: Number(v), note: '' }); return; }
    const to = WRITES_TO[col.key];
    const code = to ? to.code : col.contact ? col.key.slice(8) : col.key;
    const path = col.contact || to?.contact ? `/api/record/${r.entityTypeId}/${r.id}/contact` : `/api/record/${r.entityTypeId}/${r.id}`;
    await api.patch(path, { fields: { [code]: v } });
  };

  /** Write several cells (one undo step). Returns how many succeeded; failures are put back and reported. */
  const writeMany = async (changes: { r: Row; col: Col; value: unknown }[], opts: { undo?: boolean; quiet?: boolean; onProgress?: (done: number) => void } = {}) => {
    const done: Change[] = [];
    const failed: string[] = [];
    // What was typed before, not what the sheet worked out: undoing brings the worked-out value back
    const was = (r: Row, col: Col) => { const code = isOwn(col.key) ? ownCode(r, col.key) : null; return code ? r.own?.[code] ?? '' : raw(r, col.key); };
    for (const c of changes) patchCache(c.r, c.col, c.value);
    let i = 0;
    for (const c of changes) {
      const before = was(c.r, c.col);
      try {
        await send(c.r, c.col, c.value);
        done.push({ r: c.r, col: c.col, before, after: c.value });
      } catch (e) {
        patchCache(c.r, c.col, before);
        failed.push(`${c.r.contact?.name || c.r.title}: ${(e as Error).message}`);
      }
      opts.onProgress?.(++i);
    }
    if (done.length && opts.undo !== false) { stack.current.push(done); setUndoCount(stack.current.length); }
    if (failed.length) toast(failed.slice(0, 3).join(' · ') + (failed.length > 3 ? ` +${failed.length - 3}` : ''), 'error');
    else if (!opts.quiet && changes.length > 1) toast(t.cellsSaved(done.length));
    qc.invalidateQueries({ queryKey: ['mywork'] });
    for (const c of done) qc.invalidateQueries({ queryKey: ['record', c.r.entityTypeId, c.r.id] });
    return done.length;
  };

  const write = (r: Row, col: Col, value: unknown) => writeMany([{ r, col, value }], { quiet: true });

  const undo = async () => {
    const last = stack.current.pop();
    setUndoCount(stack.current.length);
    if (!last) return;
    await writeMany(last.map((c) => ({ r: c.r, col: c.col, value: c.before })), { undo: false, quiet: true });
    toast(t.undone(last.length));
  };

  return { write, writeMany, undo, undoCount };
}
export type SheetWriter = ReturnType<typeof useSheetWriter>;

// ---------------------------------------------------------------- reading pasted text into a field's value
export function parseValue(col: Col, input: string, ctx: Ctx): { ok: boolean; value?: unknown } {
  const s = input.trim();
  const type = col.type;
  if (s === '') return { ok: true, value: type === 'boolean' ? 'N' : '' };
  switch (type) {
    case 'boolean': return { ok: true, value: /^(y|yes|тийм|✓|1|true|v|x|o|ok)$/i.test(s) ? 'Y' : 'N' };
    case 'integer': case 'double': { const n = Number(s.replace(/[,\s%₮₩]/g, '')); return Number.isNaN(n) ? { ok: false } : { ok: true, value: n }; }
    case 'money': { const n = Number(s.replace(/[,\s₮₩]/g, '')); return Number.isNaN(n) ? { ok: false } : { ok: true, value: n }; }
    case 'date': case 'datetime': {
      const m = /^(\d{4})[.\-/](\d{1,2})[.\-/](\d{1,2})(?:[ T](\d{1,2}):(\d{2}))?/.exec(s);
      if (!m) return { ok: false };
      const d = `${m[1]}-${m[2].padStart(2, '0')}-${m[3].padStart(2, '0')}`;
      return { ok: true, value: type === 'datetime' && m[4] ? `${d}T${m[4].padStart(2, '0')}:${m[5]}:00` : d };
    }
    case 'enumeration': {
      if (isOwn(col.key)) { const id = ownOption(col.key, s); return id ? { ok: true, value: id } : { ok: false }; }
      const hit = col.def?.items?.find((i) => i.value.trim().toLowerCase() === s.toLowerCase()) || col.def?.items?.find((i) => i.value.toLowerCase().startsWith(s.toLowerCase()));
      return hit ? { ok: true, value: col.def?.multiple ? [hit.id] : hit.id } : { ok: false };
    }
    case 'iblock_element': {
      const opts = [...(ctx.options[col.def?.iblockId || 0] || new Map()).entries()];
      const hit = opts.find(([, v]) => v.trim().toLowerCase() === s.toLowerCase()) || opts.find(([, v]) => v.toLowerCase().startsWith(s.toLowerCase()));
      return hit ? { ok: true, value: col.def?.multiple ? [hit[0]] : hit[0] } : { ok: false };
    }
    case 'employee': {
      const u = ctx.users?.find((x) => x.name.toLowerCase() === s.toLowerCase()) || ctx.users?.find((x) => x.name.toLowerCase().includes(s.toLowerCase()));
      return u ? { ok: true, value: u.id } : { ok: false };
    }
    default: return { ok: true, value: s };
  }
}

// ---------------------------------------------------------------- the grid
const DEFAULT_W: Record<string, number> = { boolean: 92, enumeration: 150, iblock_element: 170, crm_status: 150, date: 112, datetime: 140, integer: 96, double: 96, money: 120, employee: 150, stage: 210, pipeline: 170, text: 240, url: 150, string: 160 };
/** The full view packs columns like a spreadsheet; the compact one gives each column more air. */
const FULL_W: Record<string, number> = { boolean: 74, enumeration: 124, iblock_element: 140, crm_status: 124, date: 106, datetime: 132, integer: 76, double: 80, money: 120, employee: 118, stage: 190, pipeline: 150, text: 200, url: 130, string: 120 };
const widthOf = (col: Col, widths?: Record<string, number>, full = false) => widths?.[col.key]
  ?? (col.key === PAY_OK ? 130 : col.key === 'DAYS_IN_STAGE' ? (full ? 76 : 88) : col.key === 'OPPORTUNITY' ? 120 : col.key === 'PHONE' ? (full ? 124 : 140) : (full ? FULL_W : DEFAULT_W)[col.type] ?? (full ? 120 : 150));
const isNum = (c: Col) => ['integer', 'double', 'money'].includes(c.type) || c.key === 'OPPORTUNITY';
const fmtDate = (v: unknown, withTime: boolean) => {
  const s = String(v ?? '');
  if (!s) return '';
  const d = s.slice(0, 10).replace(/-/g, '.');
  return withTime && s.length > 10 && s.slice(11, 16) !== '00:00' ? `${d} ${s.slice(11, 16)}` : d;
};

export interface GridProps {
  rows: Row[]; cols: Col[]; ctx: Ctx; cfg: SheetConfig; setCfg: (c: Partial<SheetConfig>) => void; groupCol?: Col;
  empty: string; showNext: boolean; et: number; full: boolean; writer: SheetWriter; canCopy: boolean; name?: string;
  selected: Set<string>; setSelected: (s: Set<string>) => void;
  /** The filter a column has of its own, the values it can be narrowed to, and picking them from its header */
  filterOf: (key: string) => Cond | undefined; picksFor: (col: Col, picked: string[]) => PickItem[]; onPick: (col: Col, c: Cond | null) => void;
  /** Folded groups, by heading; the toolbar folds and opens all of them */
  closed: Set<string>; setClosed: (f: (s: Set<string>) => Set<string>) => void;
  onFilter: (col: Col) => void; onHide: (key: string) => void; onMove: (key: string, dir: -1 | 1) => void;
  /** The coloured heading a column stands under (a tab's), and folding its extra columns */
  bandOf?: (key: string) => { id: string; name: string; color: string; more: number; open: boolean } | undefined;
  onBand?: (id: string) => void;
  /** Stages whose rows are crossed out (cancelled students); given, other closed-as-lost rows are only marked */
  strike?: string[];
  /** Takes the filters off (the screen decides which stay); without it, only the person filters stay */
  onClear?: () => void;
}

export function SheetGrid(p: GridProps) {
  const { rows, cols, ctx, cfg, setCfg, groupCol, writer, selected, setSelected, closed, setClosed } = p;
  const { t } = useT();
  const toast = useToast();
  const open = useOpenRecord();
  const wrap = useRef<HTMLDivElement>(null);
  const [active, setActive] = useState<{ r: number; c: number } | null>(null);
  const [editing, setEditing] = useState<{ seed?: string } | null>(null);
  const [menu, setMenu] = useState<string | null>(null);
  const [liveW, setLiveW] = useState<Record<string, number>>({});
  const lastPick = useRef<number | null>(null);
  const widths = { ...cfg.widths, ...liveW };

  // Groups in order; rows of closed groups are not navigable
  const groups: [string, Row[]][] = useMemo(() => {
    if (!groupCol) return [['', rows]];
    const m = new Map<string, Row[]>();
    for (const r of rows) { const k = groupOf(r, groupCol, ctx, cfg.groupMonth); m.set(k, [...(m.get(k) || []), r]); }
    const out = [...m.entries()];
    // Stages in the order of the journey, everything else by name or date
    const rank = (x: [string, Row[]]) => (groupCol.type === 'stage' ? Number(sortValue(x[1][0], groupCol, ctx)) : 0);
    out.sort((a, b) => (a[0] === '-' ? 1 : b[0] === '-' ? -1 : rank(a) - rank(b) || (isDateCol(groupCol) ? a[0].localeCompare(b[0]) : a[0].localeCompare(b[0], 'mn'))));
    return out;
  }, [rows, groupCol, ctx, cfg.groupMonth]);
  const flat = useMemo(() => groups.flatMap(([g, list]) => (closed.has(g) ? [] : list)), [groups, closed]);
  const at = (r: number) => flat[r];

  useEffect(() => { setActive(null); setEditing(null); }, [cfg.dataset]);
  useEffect(() => {
    if (!active) return;
    wrap.current?.querySelector(`[data-cell="${active.r}:${active.c}"]`)?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  }, [active]);

  const canEditCell = (r: Row, col: Col) => r.canEdit && writableCol(col, ctx) && !((col.contact || WRITES_TO[col.key]?.contact) && !r.contact) && !(col.parent && !r.dealId) && (!isOwn(col.key) || (!!r.dealId && !!ownCode(r, col.key)));
  const move = (dr: number, dc: number) => setActive((a) => {
    if (!a) return { r: 0, c: 0 };
    return { r: Math.max(0, Math.min(flat.length - 1, a.r + dr)), c: Math.max(-1, Math.min(cols.length - 1, a.c + dc)) };
  });

  const file = useExport();
  const copy = async (s: string, msg: string) => { try { await navigator.clipboard.writeText(s); toast(msg); } catch { toast(t.copyFailed, 'error'); } };

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (editing) return; // the editor handles its own keys
    if (!active && ['ArrowDown', 'ArrowUp', 'ArrowLeft', 'ArrowRight', 'Enter'].includes(e.key)) { e.preventDefault(); setActive({ r: 0, c: 0 }); return; }
    const mod = e.ctrlKey || e.metaKey;
    if (mod && e.key.toLowerCase() === 'z') { e.preventDefault(); writer.undo(); return; }
    if (!active) return;
    const r = at(active.r); const col = cols[active.c];
    if (mod && e.key.toLowerCase() === 'c') {
      e.preventDefault();
      if (selected.size > 1 && p.canCopy) {
        const list = flat.filter((x) => selected.has(x.key));
        void file.run(p.name || 'Eduline', 'copy', list.length, () => copy(toTsv(toTable(list, cols, ctx, t.cols.NAME)), t.rowsCopied(list.length)));
      } else if (r) copy(active.c < 0 ? r.contact?.name || r.title : text(r, col, ctx), t.copied);
      return;
    }
    switch (e.key) {
      case 'ArrowDown': e.preventDefault(); move(1, 0); return;
      case 'ArrowUp': e.preventDefault(); move(-1, 0); return;
      case 'ArrowRight': e.preventDefault(); move(0, 1); return;
      case 'ArrowLeft': e.preventDefault(); move(0, -1); return;
      case 'Tab': e.preventDefault(); move(0, e.shiftKey ? -1 : 1); return;
      case 'Home': e.preventDefault(); setActive({ r: mod ? 0 : active.r, c: -1 }); return;
      case 'End': e.preventDefault(); setActive({ r: mod ? flat.length - 1 : active.r, c: cols.length - 1 }); return;
      case 'Escape': setActive(null); return;
      case ' ':
        if (e.shiftKey && r) { e.preventDefault(); const n = new Set(selected); if (n.has(r.key)) n.delete(r.key); else n.add(r.key); setSelected(n); }
        return;
      case 'Enter': case 'F2':
        e.preventDefault();
        if (!r) return;
        if (active.c < 0) open(r);
        else if (canEditCell(r, col)) setEditing({});
        return;
      case 'Delete': case 'Backspace':
        if (r && col && canEditCell(r, col) && !WRITES_TO[col.key] && !isEmpty(raw(r, col.key))) { e.preventDefault(); writer.write(r, col, col.type === 'boolean' ? 'N' : col.def?.multiple ? [] : ''); }
        return;
      default:
        // Typing replaces the value, like in a spreadsheet
        if (e.key.length === 1 && !mod && !e.altKey && r && col && canEditCell(r, col) && ['string', 'text', 'integer', 'double', 'money', 'url'].includes(col.type)) {
          e.preventDefault(); setEditing({ seed: e.key });
        }
    }
  };

  // Paste a value, a column of values, or a block copied from another spreadsheet, starting at the active cell
  const onPaste = async (e: React.ClipboardEvent) => {
    if (editing || !active || active.c < 0) return;
    const data = e.clipboardData.getData('text/plain');
    if (!data) return;
    e.preventDefault();
    const lines = data.replace(/\r/g, '').replace(/\n$/, '').split('\n').map((l) => l.split('\t'));
    const changes: { r: Row; col: Col; value: unknown }[] = [];
    let skipped = 0;
    lines.forEach((cells, i) => cells.forEach((v, j) => {
      const r = at(active.r + i); const col = cols[active.c + j];
      if (!r || !col) return;
      if (!canEditCell(r, col)) { skipped++; return; }
      const parsed = parseValue(col, v, ctx);
      if (!parsed.ok) { skipped++; return; }
      changes.push({ r, col, value: parsed.value });
    }));
    if (changes.length) await writer.writeMany(changes);
    if (skipped) toast(t.pasteSkipped(skipped), 'error');
  };

  const toggleRow = (r: Row, idx: number, shift: boolean) => {
    const n = new Set(selected);
    if (shift && lastPick.current !== null) {
      const [a, b] = [Math.min(lastPick.current, idx), Math.max(lastPick.current, idx)];
      const on = !selected.has(r.key);
      for (let i = a; i <= b; i++) { const x = flat[i]; if (x) { if (on) n.add(x.key); else n.delete(x.key); } }
    } else if (n.has(r.key)) n.delete(r.key); else n.add(r.key);
    lastPick.current = idx;
    setSelected(n);
  };
  // Columns next to each other under the same heading share it; the extras' button sits on the heading's last run
  const bandRuns = useMemo(() => {
    if (!p.bandOf) return null;
    const out: { band: ReturnType<NonNullable<GridProps['bandOf']>>; n: number; key: string; last: boolean }[] = [];
    for (const c of cols) {
      const band = p.bandOf(c.key);
      const prev = out[out.length - 1];
      if (prev && prev.band?.id === band?.id) prev.n++; else out.push({ band, n: 1, key: c.key, last: false });
    }
    out.forEach((x, i) => { x.last = !!x.band && !out.slice(i + 1).some((y) => y.band?.id === x.band!.id); });
    return out;
  }, [cols, p.bandOf]);
  const allOn = flat.length > 0 && flat.every((r) => selected.has(r.key));

  // Column resize by dragging the header's right edge
  const startResize = (e: React.MouseEvent, col: Col) => {
    e.preventDefault(); e.stopPropagation();
    const x0 = e.clientX; const w0 = widthOf(col, widths, p.full);
    let w = w0;
    const mv = (ev: MouseEvent) => { w = Math.max(56, Math.min(600, w0 + ev.clientX - x0)); setLiveW((s) => ({ ...s, [col.key]: w })); };
    const up = () => { window.removeEventListener('mousemove', mv); window.removeEventListener('mouseup', up); setCfg({ widths: { ...cfg.widths, [col.key]: Math.round(w) } }); setLiveW({}); };
    window.addEventListener('mousemove', mv); window.addEventListener('mouseup', up);
  };

  // The whole header is the button: it opens sorting, the column's filter and grouping
  const nameCol: Col = { key: 'NAME', label: t.cols.NAME, type: 'string' };
  const head = (c: Col, label: string, inner: ReactNode, o: { align?: 'right'; onHide?: () => void; onMove?: { left?: () => void; right?: () => void } } = {}) => {
    const on = menu === c.key; const close = () => setMenu(null); const cond = p.filterOf(c.key);
    const then = (f?: () => void) => f && (() => { f(); close(); });
    return (
      <Popover portal open={on} setOpen={(x) => setMenu(x ? c.key : null)} width={272} align={o.align}
        trigger={
          <button className={`th-label ${on ? 'on' : ''}`} onClick={() => setMenu(on ? null : c.key)} aria-haspopup="true" aria-expanded={on}
            title={c.fullLabel && c.fullLabel !== label ? `${label} · ${c.fullLabel}` : label}>
            {inner}
            {cfg.sort?.key === c.key && (cfg.sort.dir === 1 ? <ArrowUp size={12} className="th-sort" /> : <ArrowDown size={12} className="th-sort" />)}
            {cond ? <FilterIcon size={13} className="th-filtered" aria-label={t.filteredBy} /> : <ChevronDown size={13} className="th-caret" aria-hidden />}
          </button>}>
        <ColumnMenu col={c} sort={cfg.sort?.key === c.key ? cfg.sort.dir : undefined} onSort={(dir) => { setCfg({ sort: { key: c.key, dir } }); close(); }}
          filter={<ColumnFilter col={c} ctx={ctx} cond={cond} list={(picked) => p.picksFor(c, picked)} onChange={(f) => p.onPick(c, f)} onMore={() => { p.onFilter(c); close(); }} />}
          grouped={cfg.groupBy === c.key} onGroup={groupable(c) ? then(() => setCfg(groupOn(cfg.groupBy === c.key ? undefined : c))) : undefined}
          onHide={then(o.onHide)} onMove={o.onMove && { left: then(o.onMove.left), right: then(o.onMove.right) }} />
      </Popover>
    );
  };

  // A soft fade at the right edge while more columns are off-screen (Mac scrollbars stay hidden until you scroll)
  const [moreRight, setMoreRight] = useState(false);
  const checkMore = () => { const el = wrap.current; if (el) setMoreRight(el.scrollLeft + el.clientWidth < el.scrollWidth - 4); };
  useEffect(() => {
    checkMore();
    const el = wrap.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(checkMore);
    ro.observe(el);
    return () => ro.disconnect();
  }, [cols.length, rows.length, p.full]); // eslint-disable-line react-hooks/exhaustive-deps

  if (!rows.length) return <EmptyState icon={<ListFilter size={22} />} title={p.empty}
    action={cfg.filters.length > 0 && <button className="btn" onClick={() => (p.onClear ? p.onClear() : setCfg({ filters: cfg.filters.filter((f) => f.field === 'ASSIGNED') }))}>{t.clearFilters}</button>} />;

  const nameW = widths.NAME ?? (p.full ? 196 : 230);
  const totalW = 40 + 48 + nameW + cols.reduce((s, c) => s + widthOf(c, widths, p.full), 0) + (p.showNext ? 220 : 0);
  let rowIdx = -1;
  // Cancelled contracts are crossed out and not counted, as in the team's own sheet
  const struck = (r: Row) => !!p.strike?.includes(r.stageId) || (!!p.strike && raw(r, 'CANCELLED') === 'Y' && (!!r.line || (r.own?.[CANCEL] || r.auto?.[CANCEL]) === 'all'));
  let count = 0;

  return (
    <div className={`grid-shell ${moreRight ? 'more-right' : ''} ${p.showNext ? 'with-next' : ''}`}>
    <div onScroll={checkMore} className={`grid-wrap ${p.full ? 'grid-full' : 'grid-compact'}`} ref={wrap} tabIndex={0} onKeyDown={onKeyDown} onPaste={onPaste} aria-label={t.sheet} role="region">
      <table className="grid" style={{ width: totalW }} role="grid" aria-label={t.sheet} aria-rowcount={rows.length + 1}>
        <colgroup>
          <col style={{ width: 40 }} /><col style={{ width: 48 }} /><col style={{ width: nameW }} />
          {cols.map((c) => <col key={c.key} style={{ width: widthOf(c, widths, p.full) }} />)}
          {p.showNext && <col style={{ width: 220 }} />}
        </colgroup>
        <thead className={bandRuns ? 'has-bands' : ''}>
          {bandRuns && (
            <tr className="band-row">
              <th className="col-check band-first" colSpan={3} aria-hidden />
              {bandRuns.map(({ band, n, key, last }) => (
                <th key={key} colSpan={n} className="band" style={{ '--bc': band?.color || 'transparent' } as React.CSSProperties}>
                  {band && <span className="band-in"><span className="band-name">{band.name}</span>
                    {last && band.more > 0 && (
                      <button className="band-more" onClick={() => p.onBand?.(band.id)} aria-expanded={band.open} title={band.open ? t.showLess : t.showMore(band.more)} aria-label={band.open ? t.showLess : t.showMore(band.more)}>
                        {band.open ? '−' : `+${band.more}`}
                      </button>
                    )}</span>}
                </th>
              ))}
              {p.showNext && <th className="col-next" aria-hidden />}
            </tr>
          )}
          <tr>
            <th className="col-check"><input type="checkbox" aria-label={t.selectAll} checked={allOn} onChange={() => setSelected(allOn ? new Set() : new Set(flat.map((r) => r.key)))} /></th>
            <th className="col-num">№</th>
            <th className="col-name" aria-sort={cfg.sort?.key === 'NAME' ? (cfg.sort.dir === 1 ? 'ascending' : 'descending') : undefined}>{head(nameCol, t.cols.NAME, <span>{t.cols.NAME}</span>)}</th>
            {cols.map((c, ci) => {
              const ess = essentialOf(ctx.portal, p.et, c.key);
              return (
                <th key={c.key} className={`${isNum(c) ? 'num' : ''} ${active?.c === ci ? 'th-active' : ''}`} style={{ '--fc': fieldColor(ctx.portal, p.et, c.key) } as React.CSSProperties}
                  aria-sort={cfg.sort?.key === c.key ? (cfg.sort.dir === 1 ? 'ascending' : 'descending') : undefined}>
                  {head(c, c.label, <>
                    {ess && <EssentialMark info={ess} />}<span>{c.label}</span></>, {
                    align: ci > cols.length - 3 ? 'right' : undefined, onHide: () => p.onHide(c.key),
                    onMove: { left: ci > 0 ? () => p.onMove(c.key, -1) : undefined, right: ci < cols.length - 1 ? () => p.onMove(c.key, 1) : undefined },
                  })}
                  <span className="th-resize" onMouseDown={(e) => startResize(e, c)} onClick={(e) => e.stopPropagation()} aria-hidden />
                </th>
              );
            })}
            {p.showNext && <th className="col-next">{t.nextStep}</th>}
          </tr>
        </thead>
        {groups.map(([g, list]) => (
          <tbody key={g || 'all'}>
            {groupCol && (
              <tr className="group-row" onClick={() => setClosed((s) => { const n = new Set(s); if (n.has(g)) n.delete(g); else n.add(g); return n; })}>
                <td colSpan={cols.length + 3 + (p.showNext ? 1 : 0)}>
                  <span className="group-sticky">{closed.has(g) ? <ChevronRight size={15} /> : <ChevronDown size={15} />}<span className="group-label">{groupCol.label}:</span><b>{g}</b><span className="count">{list.length}</span></span>
                </td>
              </tr>
            )}
            {!closed.has(g) && list.map((r) => {
              rowIdx++;
              const idx = rowIdx;
              const sem = stageInfo(ctx.portal, r.stageId).stage?.semantics;
              const sel = selected.has(r.key);
              const out = struck(r);
              const no = p.strike ? (out ? '' : ++count) : idx + 1;
              return (
                <tr key={r.key} className={`${sel ? 'row-selected' : ''} ${out ? 'row-struck' : ''} ${sem === 'failure' ? (p.strike ? 'row-ended' : 'row-lost') : sem === 'success' ? 'row-won' : ''}`}>
                  <td className="col-check" onClick={(e) => { e.stopPropagation(); toggleRow(r, idx, e.shiftKey); }}>
                    <input type="checkbox" checked={sel} readOnly tabIndex={-1} aria-label={t.selectRow} />
                  </td>
                  <td className="col-num tnum">{no}</td>
                  <td className={`col-name ${active?.r === idx && active.c === -1 ? 'cell-active' : ''}`} data-cell={`${idx}:-1`} onClick={() => { setActive({ r: idx, c: -1 }); open(r); }}>
                    <span className="cell-name"><Avatar name={r.contact?.name || r.title} size={22} /><span><b>{r.contact?.name || r.title}</b>{r.entityTypeId !== 2 && !p.full && <small>{pipelineShort(ctx.portal, r.entityTypeId, r.categoryId)}</small>}</span></span>
                  </td>
                  {cols.map((c, ci) => (
                    <Cell key={c.key} pos={`${idx}:${ci}`} r={r} col={c} ctx={ctx} full={p.full}
                      active={active?.r === idx && active.c === ci}
                      editing={!!editing && active?.r === idx && active.c === ci} seed={editing?.seed}
                      canEdit={canEditCell(r, c)}
                      onActivate={(edit) => { setActive({ r: idx, c: ci }); setEditing(edit ? {} : null); wrap.current?.focus({ preventScroll: true }); }}
                      onOpen={() => open(r)}
                      onDone={(typed, next) => {
                        setEditing(null);
                        // "120,000" is kept as a number; what can't be read is sent as typed, so the server says so
                        const n = isOwn(c.key) && c.type === 'money' && typed ? parseValue(c, String(typed), ctx) : null;
                        const v = n?.ok ? String(n.value) : typed;
                        if (v !== undefined && JSON.stringify(v ?? null) !== JSON.stringify(raw(r, c.key) ?? null)) writer.write(r, c, v);
                        if (next) move(next === 'down' ? 1 : 0, next === 'right' ? 1 : 0);
                        wrap.current?.focus({ preventScroll: true });
                      }} />
                  ))}
                  {p.showNext && <td className="col-next" onClick={(e) => e.stopPropagation()}><NextAction r={r} compact /></td>}
                </tr>
              );
            })}
          </tbody>
        ))}
        <Totals rows={rows} cols={cols} ctx={ctx} showNext={p.showNext} />
      </table>
    </div>
    </div>
  );
}

const isEmpty = (v: unknown) => v === null || v === undefined || v === '' || (Array.isArray(v) && !v.length);

/** The bottom row: how many said yes, sums of amounts — what people used COUNTIF and SUM for. */
function Totals({ rows, cols, ctx, showNext }: { rows: Row[]; cols: Col[]; ctx: Ctx; showNext: boolean }) {
  const { t } = useT();
  const cell = (c: Col) => {
    if (c.key === 'DAYS_IN_STAGE' || /%/.test(c.label)) return ''; // days and percentages don't add up
    if (c.type === 'money' || c.key === 'OPPORTUNITY') return sumByCurrency(rows.map((r) => moneyOf(r, c.key, raw(r, c.key)))).join(' · ');
    if (c.key !== 'LINE' && ['double', 'integer'].includes(c.type)) {
      const sum = rows.reduce((s, r) => s + (Number(String(raw(r, c.key) ?? '').split('|')[0]) || 0), 0);
      return sum ? sum.toLocaleString('en-US') : '';
    }
    if (['boolean', 'enumeration', 'iblock_element'].includes(c.type)) {
      const good = rows.filter((r) => toneOf(text(r, c, ctx), c.type) === 'good').length;
      if (good) return <span className="total-good" title={t.totalYes}><Check size={12} strokeWidth={3} /> {good}</span>;
      const filled = rows.filter((r) => text(r, c, ctx)).length;
      return filled ? <span className="muted" title={t.totalFilled}>{filled}/{rows.length}</span> : '';
    }
    return '';
  };
  return (
    <tfoot>
      <tr>
        <td className="col-check" /><td className="col-num" />
        <td className="col-name">{t.rows(rows.length)}</td>
        {cols.map((c) => <td key={c.key} className={`tnum ${isNum(c) ? 'num' : ''}`}>{cell(c)}</td>)}
        {showNext && <td className="col-next" />}
      </tr>
    </tfoot>
  );
}

// ---------------------------------------------------------------- one cell
function Cell({ pos, r, col, ctx, full, active, editing, seed, canEdit, onActivate, onOpen, onDone }: {
  pos: string; r: Row; col: Col; ctx: Ctx; full: boolean; active: boolean; editing: boolean; seed?: string; canEdit: boolean;
  onActivate: (edit: boolean) => void; onOpen: () => void; onDone: (v: unknown, next?: 'down' | 'right') => void;
}) {
  const { t } = useT();
  const widget = useWidget(col.def);
  const value = raw(r, col.key);
  const [draft, setDraft] = useState<unknown>(value);
  useEffect(() => { closed.current = false; if (editing) setDraft(seed !== undefined ? seed : value); }, [editing]); // eslint-disable-line react-hooks/exhaustive-deps
  // Opening a cell selects its text, so typing replaces it as in a spreadsheet (click again to place the cursor)
  const tdRef = useRef<HTMLTableCellElement>(null);
  // Enter closes the cell, which also blurs its input: save once
  const closed = useRef(false);
  const done = (v: unknown, next?: 'down' | 'right') => { if (!closed.current) { closed.current = true; onDone(v, next); } };
  useEffect(() => {
    if (!editing || seed !== undefined) return;
    const id = requestAnimationFrame(() => { const el = tdRef.current?.querySelector<HTMLInputElement | HTMLTextAreaElement>('input[type=text], input[type=number], input:not([type]), textarea'); el?.select(); });
    return () => cancelAnimationFrame(id);
  }, [editing, seed]);

  if (editing && col.def) {
    // Lists, buttons, dates and people save on the first pick
    const instant = widget === 'buttons' || widget === 'select' || ['date', 'employee'].includes(col.type);
    return (
      <td className="cell-edit" data-cell={pos} ref={tdRef}
        onKeyDown={(e) => {
          e.stopPropagation();
          if (e.key === 'Escape') { e.preventDefault(); done(undefined); }
          if (e.key === 'Enter' && !instant && !(col.type === 'text' && e.shiftKey)) { e.preventDefault(); done(draft, 'down'); }
          if (e.key === 'Tab') { e.preventDefault(); done(instant ? undefined : draft, 'right'); }
        }}
        onBlur={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node)) done(instant ? undefined : draft); }}>
        <FieldInput def={col.def} at={cellAt(r, col)} autoFocus size="sm" value={draft} onChange={(v) => { setDraft(v); if (instant) done(v); }} />
      </td>
    );
  }

  const txt = text(r, col, ctx);
  let content: ReactNode;
  if (col.type === 'stage') content = value ? <StageBadge info={stageInfo(ctx.portal, String(value))} /> : null;
  else if (col.key === 'DAYS_IN_STAGE') content = <span className={`tnum ${lateClass(r.stageId, Number(value))}`}>{t.days(Number(value))}</span>;
  else if (col.key === 'PHONE') content = value ? <>{canEdit && <span className="tnum">{String(value)} </span>}<a href={`tel:${String(value).replace(/\s/g, '')}`} aria-label={`tel ${String(value)}`} onClick={(e) => e.stopPropagation()}>{canEdit ? <Phone size={13} /> : String(value)}</a></> : null;
  else if (col.type === 'employee') content = txt ? <span className="person-chip" style={{ '--h': hue(txt) } as React.CSSProperties}>{txt}</span> : null;
  else if (col.key === 'SIGNED') {
    const s = signedOn(dealFacts(r));
    content = <span className={`tnum ${s.exact ? '' : 'muted'}`} title={s.exact ? undefined : t.signedGuess}>{fmtDate(value, false)}</span>;
  } else if (col.type === 'date' || col.type === 'datetime') content = <span className="tnum">{fmtDate(value, col.type === 'datetime')}</span>;
  else if (col.type === 'url') content = value ? <a href={String(value)} target="_blank" rel="noreferrer noopener" onClick={(e) => e.stopPropagation()} className="cell-link"><Link2 size={13} /> {String(value).replace(/^https?:\/\/(www\.)?/, '').slice(0, 28)}</a> : null;
  else if (col.key === 'OPPORTUNITY' || col.type === 'money') content = <span className="tnum">{value ? Number(String(value).split('|')[0]).toLocaleString('en-US') : ''}</span>;
  else if (['boolean', 'enumeration', 'iblock_element', 'crm_status'].includes(col.type)) {
    const tone = toneOf(txt, col.type);
    content = txt ? <span className={`tone tone-${tone}`}>{col.type === 'boolean' ? (full ? t.yes : <Check size={13} strokeWidth={3} />) : txt}</span> : null;
  } else if (/%/.test(col.label) && value !== null && value !== '') content = <span className="tnum">{String(value)}%</span>;
  else if (col.key === CODE && !txt && canEdit) content = <button className="link-btn code-new" onClick={(e) => { e.stopPropagation(); onDone('new'); }}>{t.codeNew}</button>;
  else if (col.key === 'CONTRACT_NO') content = <span className="tnum" title={r.contractDocNo ? t.contractDocNo(r.contractDocNo) : undefined}>{txt}</span>;
  else content = txt;

  // Worked out here, not typed: shown lighter, and typing over it corrects it
  const auto = isAuto(r, col.key, ownCode(r, col.key));
  return (
    <td data-cell={pos} className={`${auto ? 'cell-auto' : ''} ${isNum(col) ? 'num' : ''} ${canEdit ? 'cell-editable' : ''} ${active ? 'cell-active' : ''} ${col.type === 'text' ? 'cell-text' : ''}`}
      title={auto ? t.autoValue : txt.length > 18 ? txt : canEdit ? t.editHint : undefined}
      onClick={() => onActivate(canEdit)} onDoubleClick={() => { if (!canEdit) onOpen(); }}>
      {content}
    </td>
  );
}
