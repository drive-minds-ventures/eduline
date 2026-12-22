// A list to put in order: drag a row, or use its arrows. Used in the sidebar itself and in "Make it yours".
import { useState, type ReactNode } from 'react';
import { ArrowDown, ArrowUp, GripVertical } from 'lucide-react';
import { move } from './order';
import { useShell } from './text';

export function SortList({ ids, name, row, below, onChange, small }: {
  ids: string[]; name: (id: string) => string; row: (id: string) => ReactNode;
  /** A row's open editor. The row can't be dragged meanwhile, so text in it can be selected. */
  below?: (id: string) => ReactNode;
  onChange: (ids: string[]) => void; small?: boolean;
}) {
  const s = useShell().nav;
  const [drag, setDrag] = useState<{ id: string; ids: string[] } | null>(null);
  const [said, setSaid] = useState('');
  const list = drag?.ids || ids;
  const step = (id: string, by: number) => { const i = ids.indexOf(id); onChange(move(ids, i, i + by)); setSaid(`${name(id)}: ${i + by + 1}/${ids.length}`); };
  return (
    <>
      <ul className={`sort ${small ? 'sort-small' : ''}`} onDragOver={(e) => { if (drag) e.preventDefault(); }} onDrop={(e) => e.preventDefault()}>
        {list.map((id, i) => {
          const extra = below?.(id);
          return (
            <li key={id} className={drag?.id === id ? 'dragging' : ''} draggable={!extra}
              onDragStart={(e) => { e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', name(id)); setDrag({ id, ids }); }}
              onDragOver={(e) => {
                if (!drag) return;
                e.preventDefault();
                if (drag.id === id) return;
                // Past the middle of the other row, so rows of different heights don't jump back and forth
                const box = e.currentTarget.getBoundingClientRect(); const from = list.indexOf(drag.id);
                if (from < i ? e.clientY > box.top + box.height / 2 : e.clientY < box.top + box.height / 2) setDrag({ id: drag.id, ids: move(list, from, i) });
              }}
              onDragEnd={(e) => { if (drag && e.dataTransfer.dropEffect !== 'none') onChange(drag.ids); setDrag(null); }}>
              <div className="sort-row">
                <GripVertical size={15} className="sort-grip" aria-hidden />
                {row(id)}
                <span className="sort-steps">
                  <button type="button" className="icon-btn icon-btn-xs" disabled={i === 0} title={s.up(name(id))} aria-label={s.up(name(id))} onClick={() => step(id, -1)}><ArrowUp size={14} /></button>
                  <button type="button" className="icon-btn icon-btn-xs" disabled={i === list.length - 1} title={s.down(name(id))} aria-label={s.down(name(id))} onClick={() => step(id, 1)}><ArrowDown size={14} /></button>
                </span>
              </div>
              {extra}
            </li>
          );
        })}
      </ul>
      <span className="sr-only" role="status">{said}</span>
    </>
  );
}
