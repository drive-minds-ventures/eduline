// Stars, my labels and my note on a student, wherever a student shows: list rows, the spreadsheet's name cell, the card.
import { useEffect, useRef, useState, type CSSProperties, type MouseEvent } from 'react';
import { Check, Lock, NotebookPen, Pencil, Pin, PinOff, Plus, Star, Tag, Trash2 } from 'lucide-react';
import { Popover, useToast } from '../components/ui';
import { usePins } from '../prefs/mine';
import type { StudentTag, Tint } from '../prefs/data';
import type { Row } from '../lib';
import { MAX_TAGS, TINTS } from './clean';
import { markName, MAX_NOTE, useMarks, type Marks } from './marks';
import { useDT } from './text';

const stop = (e: { stopPropagation: () => void }) => e.stopPropagation();
/** Enter and Space press the button here, not the row or the spreadsheet cell around it. */
const keyStop = (e: { key: string; stopPropagation: () => void }) => { if (e.key === 'Enter' || e.key === ' ') e.stopPropagation(); };
export type Marked = Parameters<Marks['toggleStar']>[0] & Pick<Row, 'title'>;

export const tintStyle = (tint: Tint) => ({ '--tint': `var(--hue-${tint})` }) as CSSProperties;

export function Swatches({ value, onChange, label }: { value?: Tint; onChange: (t: Tint) => void; label: string }) {
  const t = useDT();
  return (
    <span className="swatches" role="radiogroup" aria-label={label}>
      {TINTS.map((x) => <button key={x} type="button" role="radio" aria-checked={x === value} aria-label={t.tints[x]} title={t.tints[x]} className={`swatch ${x === value ? 'on' : ''}`} style={tintStyle(x)} onClick={() => onChange(x)}>{x === value && <Check size={12} strokeWidth={3} aria-hidden />}</button>)}
    </span>
  );
}

export function TagLabels({ tags, dots }: { tags: StudentTag[]; dots?: boolean }) {
  if (!tags.length) return null;
  return <span className={dots ? 'tag-dots' : 'tag-labels'}>{tags.map((x) => dots
    ? <i key={x.id} style={tintStyle(x.tint)} title={x.name} role="img" aria-label={x.name} />
    : <span key={x.id} className="tag-label" style={tintStyle(x.tint)}>{x.name}</span>)}</span>;
}

/** Make, rename, recolour and delete my labels. */
export function TagManager({ marks, pick }: { marks: Marks; pick?: { on: string[]; toggle: (id: string) => void } }) {
  const t = useDT();
  const [name, setName] = useState('');
  const [tint, setTint] = useState<Tint>('blue');
  const [editing, setEditing] = useState<string | null>(null);
  const [sure, setSure] = useState(false);
  const add = () => { const id = marks.addTag(name, tint); if (!id) return; setName(''); if (pick) pick.toggle(id); };
  return (
    <div className="tag-manager">
      {marks.tags.length > 0 && (
        <ul>
          {marks.tags.map((x) => (
            <li key={x.id}>
              {editing === x.id ? (
                <div className="tag-edit">
                  <input autoFocus value={x.name} maxLength={40} aria-label={t.tagName} onChange={(e) => marks.saveTag(x.id, { name: e.target.value })} onKeyDown={(e) => { if (e.key === 'Enter') setEditing(null); }}
                    onBlur={() => { if (!x.name.trim()) marks.saveTag(x.id, { name: t.tagNew }); }} />
                  <Swatches label={t.colour} value={x.tint} onChange={(v) => marks.saveTag(x.id, { tint: v })} />
                  <span className="tag-edit-foot">
                    {sure ? <><small>{t.tagDeleteSure}</small><button type="button" className="btn btn-sm btn-danger-soft" onClick={() => { marks.removeTag(x.id); setEditing(null); setSure(false); }}>{t.del}</button></>
                      : <button type="button" className="btn btn-sm btn-ghost" onClick={() => setSure(true)}><Trash2 size={13} /> {t.del}</button>}
                    <button type="button" className="btn btn-sm" onClick={() => { setEditing(null); setSure(false); }}><Check size={13} /> {t.done}</button>
                  </span>
                </div>
              ) : (
                <div className="tag-line">
                  {pick ? <label><input type="checkbox" checked={pick.on.includes(x.id)} onChange={() => pick.toggle(x.id)} /><TagLabels tags={[x]} /></label> : <TagLabels tags={[x]} />}
                  <button type="button" className="icon-btn icon-btn-xs" onClick={() => { setEditing(x.id); setSure(false); }} title={t.edit} aria-label={`${t.edit}: ${x.name}`}><Pencil size={13} /></button>
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
      {marks.tags.length < MAX_TAGS && (
        <div className="tag-add">
          <input value={name} maxLength={40} placeholder={t.tagNewPh} aria-label={t.tagName} onChange={(e) => setName(e.target.value)} onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); add(); } }} />
          <Swatches label={t.colour} value={tint} onChange={setTint} />
          <button type="button" className="btn btn-sm" disabled={!name.trim()} onClick={add}><Plus size={14} /> {t.tagAdd}</button>
        </div>
      )}
      <p className="only-me"><Lock size={12} aria-hidden /> {t.onlyYou}</p>
    </div>
  );
}

export function TagButton({ marks, r, size = 14, className = '', skipTab }: { marks: Marks; r: Marked; size?: number; className?: string; skipTab?: boolean }) {
  const t = useDT();
  const [open, setOpen] = useState(false);
  const button = <button type="button" tabIndex={skipTab ? -1 : undefined} onKeyDown={keyStop} className={`mark-btn ${open ? 'on' : ''} ${className}`} aria-expanded={open} aria-label={`${t.tagsFor}: ${markName(r)}`} title={t.tagsFor} onClick={(e) => { stop(e); setOpen(!open); }}><Tag size={size} /></button>;
  // The popover is mounted only while open: a spreadsheet has thousands of these buttons
  if (!open) return button;
  return (
    <span className="mark-pop" onClick={stop} onDoubleClick={stop} onKeyDown={stop} onPaste={stop}>
      <Popover portal width={270} open={open} setOpen={setOpen} trigger={button}>
        <TagManager marks={marks} pick={{ on: marks.tagsOf(r).map((x) => x.id), toggle: (id) => marks.toggleTag(r, id) }} />
      </Popover>
    </span>
  );
}

export function StarButton({ marks, r, size = 15, className = '', skipTab }: { marks: Marks; r: Marked; size?: number; className?: string; skipTab?: boolean }) {
  const t = useDT();
  const on = marks.starred(r);
  return <button type="button" tabIndex={skipTab ? -1 : undefined} onKeyDown={keyStop} className={`mark-btn mark-star ${on ? 'starred' : ''} ${className}`} aria-pressed={on} title={on ? t.unstar : t.star} aria-label={`${on ? t.unstar : t.star}: ${markName(r)}`} onClick={(e: MouseEvent) => { stop(e); marks.toggleStar(r); }}><Star size={size} fill={on ? 'currentColor' : 'none'} /></button>;
}

/** Beside a student's name in a list: my labels, and the two buttons that show when the row is pointed at. */
export function RowMarks({ marks, r, dots }: { marks: Marks; r: Marked; dots?: boolean }) {
  return <span className="row-marks"><TagLabels tags={marks.tagsOf(r)} dots={dots} /><StarButton marks={marks} r={r} skipTab={dots} /><TagButton marks={marks} r={r} skipTab={dots} /></span>;
}

/** Narrow a list to starred students or to a label. Not there at all until someone has a star or a label. */
export function MarkFilter({ marks, value, onChange }: { marks: Marks; value: string[]; onChange: (v: string[]) => void }) {
  const t = useDT();
  if (!marks.any && !value.length) return null;
  const flip = (id: string) => onChange(value.includes(id) ? value.filter((x) => x !== id) : [...value, id]);
  return (
    <span className="mark-filter" role="group" aria-label={t.markFilter}>
      {(marks.stars.length > 0 || value.includes('star')) && <button type="button" className={`chip ${value.includes('star') ? 'chip-on' : ''}`} aria-pressed={value.includes('star')} onClick={() => flip('star')}><Star size={13} aria-hidden /> {t.starred}</button>}
      {marks.tags.map((x) => <button key={x.id} type="button" className={`chip chip-tag ${value.includes(x.id) ? 'chip-on' : ''}`} style={tintStyle(x.tint)} aria-pressed={value.includes(x.id)} onClick={() => flip(x.id)}><i aria-hidden /> {x.name}</button>)}
    </span>
  );
}

// ---------------- on the student card
type CardRec = Marked & { title: string };

/** The buttons in the card's head. */
export function CardMarkButtons({ r, path, note, setNote }: { r: CardRec; path: string; note: boolean; setNote: (v: boolean) => void }) {
  const t = useDT();
  const marks = useMarks();
  const pins = usePins();
  const pinned = pins.has(path);
  return (
    <span className="card-marks">
      <StarButton marks={marks} r={r} size={18} className="icon-btn" />
      <TagButton marks={marks} r={r} size={17} className="icon-btn" />
      <button type="button" className={`icon-btn mark-btn ${marks.noteOf(r) ? 'noted' : ''}`} aria-expanded={note} title={t.myNote} aria-label={t.myNote} onClick={() => setNote(!note)}><NotebookPen size={17} /></button>
      <button type="button" className={`icon-btn mark-btn ${pinned ? 'noted' : ''}`} aria-pressed={pinned} title={pinned ? t.unpinSide : t.pinSide} aria-label={pinned ? t.unpinSide : t.pinSide}
        onClick={() => pins.toggle({ path, label: markName(r).slice(0, 60), kind: 'student' })}>{pinned ? <PinOff size={17} /> : <Pin size={17} />}</button>
    </span>
  );
}

/** Under the head: my labels and my note, plainly marked as mine alone. Nothing there, nothing shown. */
export function CardMarks({ r, note, setNote }: { r: CardRec; note: boolean; setNote: (v: boolean) => void }) {
  const t = useDT();
  const toast = useToast();
  const marks = useMarks();
  const saved = marks.noteOf(r);
  const tags = marks.tagsOf(r);
  const [text, setText] = useState<string | null>(null);
  const last = useRef({ text, marks, r });
  last.current = { text, marks, r };
  const keep = () => {
    const l = last.current;
    if (l.text === null || l.text === l.marks.noteOf(l.r)) return;
    if (l.marks.saveNote(l.r, l.text)) l.text = null; else toast(t.noteFull, 'error');
  };
  useEffect(() => { if (text === null) return; const h = setTimeout(keep, 600); return () => clearTimeout(h); }, [text]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => () => keep(), []); // eslint-disable-line react-hooks/exhaustive-deps
  const open = note || !!saved;
  if (!open && !tags.length) return null;
  return (
    <div className="card-mine">
      <TagLabels tags={tags} />
      {open && (
        <label className="my-note">
          <span className="my-note-head"><NotebookPen size={14} aria-hidden /> <b>{t.myNote}</b> <small><Lock size={11} aria-hidden /> {t.onlyYou}</small></span>
          <textarea rows={note && !saved ? 2 : Math.min(5, Math.max(1, (text ?? saved).split('\n').length))} maxLength={MAX_NOTE} value={text ?? saved} autoFocus={note && !saved} placeholder={t.notePh}
            onChange={(e) => setText(e.target.value)} onBlur={() => { keep(); if (!(text ?? saved).trim()) setNote(false); }} />
        </label>
      )}
    </div>
  );
}
