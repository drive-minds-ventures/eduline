// What opens from a column's header, the way it does in Google Sheets and Excel: sort, tick the values to see, group.
// Ticks apply at once and nothing ticked means everything, so there is no "select all" to undo first.
import { useMemo, useState, type ReactNode } from 'react';
import { ArrowDownAZ, ArrowUpZA, Check, EyeOff, ListFilter, MoveLeft, MoveRight, Rows3, Search, SlidersHorizontal, X } from 'lucide-react';
import { useT } from '../i18n';
import { isDateCol, pickCond, pickOp, pickedOf, type Col, type Ctx, type PickItem } from '../sheet';
import type { Cond } from '../../shared/presets';

/** The most values listed at once; the search finds the rest. */
const MOST = 100;

export function ColumnFilter({ col, ctx, cond, list, onChange, onMore }: {
  col: Col; ctx: Ctx;
  /** The column's own filter, if it has one */
  cond?: Cond;
  /** The values to choose from, given what is ticked */
  list: (picked: string[]) => PickItem[];
  onChange: (c: Cond | null) => void;
  /** Opens the filter's other conditions (from, until, at least…) */
  onMore: () => void;
}) {
  const { t } = useT();
  const [q, setQ] = useState('');
  const picked = pickedOf(cond, col, ctx);
  const items = useMemo(() => list(picked), [list, cond]); // eslint-disable-line react-hooks/exhaustive-deps
  const op = pickOp(col);
  const name = (p: PickItem) => (!p.label ? t.blankValue : op === 'filled' ? t.filledValue : col.type === 'boolean' ? (p.label === 'Y' ? t.yes : t.no) : p.label);
  const needle = q.trim().toLowerCase();
  const found = needle ? items.filter((p) => name(p).toLowerCase().includes(needle)) : items;
  const on = (p: PickItem) => p.keys.some((k) => picked.includes(k));
  const toggle = (p: PickItem) => onChange(pickCond(col, on(p) ? picked.filter((k) => !p.keys.includes(k)) : [...picked, ...p.keys]));
  const searchable = items.length > 8 || op === 'filled';
  // Names, numbers and notes can also be searched as text; a list's choices can only be ticked
  const contains = needle && (op === 'oneOf' || col.type === 'text') ? { field: col.key, op: 'contains' as const, value: q.trim() } : null;
  return (
    <div className="colf">
      <div className="colf-head"><ListFilter size={13} /> {t.filter}
        {cond && <button className="link-btn" onClick={() => { setQ(''); onChange(null); }}><X size={12} /> {t.clearColFilter}</button>}
      </div>
      {searchable && (
        <div className="picker-search"><Search size={14} />
          <input data-autofocus value={q} onChange={(e) => setQ(e.target.value)} placeholder={t.search} aria-label={`${t.search}: ${col.label}`}
            onKeyDown={(e) => { if (e.key !== 'Enter') return; if (found.length === 1) toggle(found[0]); else if (contains) onChange(contains); }} />
        </div>
      )}
      {contains && <button className="menu-item menu-add" onClick={() => onChange(contains)}><Search size={14} /> {t.containsText(q.trim())}</button>}
      <div className="colf-list" role="group" aria-label={col.label}>
        {found.slice(0, MOST).map((p) => (
          <label key={p.label} className="cond-choice">
            <input type="checkbox" checked={on(p)} onChange={() => toggle(p)} />
            {p.color !== undefined && p.label && <span className="stage-dot" style={{ background: p.color || undefined }} />}
            <span className={`colf-name ${p.label ? '' : 'muted'}`} title={name(p)}>{name(p)}</span>
            <span className="colf-n tnum">{p.n}</span>
          </label>
        ))}
        {!found.length && !contains && <p className="muted small colf-note">{t.noResults}</p>}
        {found.length > MOST && <p className="muted small colf-note">{t.moreValues(found.length - MOST)}</p>}
      </div>
      <button className="menu-item colf-more" onClick={onMore}><SlidersHorizontal size={14} /> {t.moreConditions}</button>
    </div>
  );
}

export function ColumnMenu({ col, filter, sort, onSort, grouped, onGroup, onMove, onHide }: {
  col: Col; filter: ReactNode; sort?: 1 | -1; onSort: (dir: 1 | -1) => void;
  /** Left out on a column that rows can't be grouped by */
  grouped?: boolean; onGroup?: () => void;
  /** Left out on the student's name, which always stays first */
  onMove?: { left?: () => void; right?: () => void }; onHide?: () => void;
}) {
  const { t } = useT();
  const [up, down] = isDateCol(col) ? [t.sortOld, t.sortNew] : ['integer', 'double', 'money'].includes(col.type) ? [t.sortLow, t.sortHigh] : [t.sortAsc, t.sortDesc];
  return (
    // The menu sits outside the table on screen but inside it for React: its keys and pastes are not the table's
    <div className="menu colmenu" onKeyDown={(e) => { if (e.key !== 'Escape') e.stopPropagation(); }} onPaste={(e) => e.stopPropagation()} onClick={(e) => e.stopPropagation()}>
      <button className="menu-item" aria-pressed={sort === 1} onClick={() => onSort(1)}><ArrowDownAZ size={15} /> {up}{sort === 1 && <Check size={14} className="menu-check" />}</button>
      <button className="menu-item" aria-pressed={sort === -1} onClick={() => onSort(-1)}><ArrowUpZA size={15} /> {down}{sort === -1 && <Check size={14} className="menu-check" />}</button>
      <div className="menu-sep" />
      {filter}
      {(onGroup || onHide) && <div className="menu-sep" />}
      {onGroup && <button className="menu-item" onClick={onGroup}><Rows3 size={15} /> {grouped ? t.noGroup : t.groupThis}</button>}
      {onHide && <button className="menu-item" onClick={onHide}><EyeOff size={15} /> {t.hideColumn}</button>}
      {onMove && (
        <div className="colmenu-move">
          <button className="menu-item" disabled={!onMove.left} onClick={onMove.left}><MoveLeft size={15} /> {t.moveLeft}</button>
          <button className="menu-item" disabled={!onMove.right} onClick={onMove.right}>{t.moveRight} <MoveRight size={15} /></button>
        </div>
      )}
    </div>
  );
}
