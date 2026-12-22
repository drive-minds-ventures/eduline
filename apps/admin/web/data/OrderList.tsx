// A short list a person puts in order: drag a line, or use its arrows.
import { useState, type ReactNode } from 'react';
import { ArrowDown, ArrowUp, GripVertical } from 'lucide-react';
import { place, step } from './clean';
import { useDT } from './text';

export function OrderList({ items, onChange, extra, label }: { items: { id: string; label: ReactNode; name?: string }[]; onChange: (ids: string[]) => void; extra?: (id: string) => ReactNode; label: string }) {
  const t = useDT();
  const [drag, setDrag] = useState<string | null>(null);
  const [over, setOver] = useState<{ id: string; after: boolean } | null>(null);
  const ids = items.map((x) => x.id);
  const end = () => { setDrag(null); setOver(null); };
  return (
    <ul className="order-list" aria-label={label}>
      {items.map((x, i) => {
        const name = x.name ?? (typeof x.label === 'string' ? x.label : x.id);
        return (
          <li key={x.id} draggable className={`${drag === x.id ? 'dragging' : ''} ${over?.id === x.id && drag !== x.id ? (over.after ? 'drop-after' : 'drop-before') : ''}`}
            onDragStart={(e) => { setDrag(x.id); e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', ''); }} onDragEnd={end}
            onDragOver={(e) => { if (!drag) return; e.preventDefault(); const b = e.currentTarget.getBoundingClientRect(); setOver({ id: x.id, after: e.clientY > b.top + b.height / 2 }); }}
            onDrop={(e) => { e.preventDefault(); if (drag && over) onChange(place(ids, drag, over.id, over.after)); end(); }}>
            <GripVertical size={15} className="order-grip" aria-hidden /><span className="order-label">{x.label}</span>
            {extra?.(x.id)}
            <button type="button" className="icon-btn icon-btn-xs" disabled={i === 0} onClick={() => onChange(step(ids, i, -1))} aria-label={`${t.up}: ${name}`} title={t.up}><ArrowUp size={13} /></button>
            <button type="button" className="icon-btn icon-btn-xs" disabled={i === items.length - 1} onClick={() => onChange(step(ids, i, 1))} aria-label={`${t.down}: ${name}`} title={t.down}><ArrowDown size={13} /></button>
          </li>
        );
      })}
    </ul>
  );
}
