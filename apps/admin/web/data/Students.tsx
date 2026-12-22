// The Students page as each person likes it: a list, picture cards or a board by stage, and extra lines per student.
import { useState, type ReactNode } from 'react';
import { ChevronDown, ChevronRight, Columns3, LayoutGrid, List, SlidersHorizontal } from 'lucide-react';
import { Avatar, Popover } from '../components/ui';
import { usePrefs } from '../prefs/store';
import type { ExtraLine } from '../prefs/data';
import { Tiles } from '../prefs/kit';
import { daysSince, stageColor, stageInfo, type Row, type User } from '../lib';
import type { Portal } from '../../shared/portal';
import type { StageSection } from '../stageSections';
import { obj, oneOf, strings } from './clean';
import type { Marks } from './marks';
import { RowMarks } from './MarkButtons';
import { useDT } from './text';

const EXTRA: ExtraLine[] = ['phone', 'school', 'days', 'owner'];
export const SHOW_AS = ['list', 'cards', 'board'] as const;

export function useStudentsLook() {
  const [data, set] = usePrefs('data');
  const s = obj(data.students);
  const as = oneOf(s.as, SHOW_AS, 'list');
  const extra = strings(s.extra).filter((x): x is ExtraLine => EXTRA.includes(x as ExtraLine));
  const put = (p: Partial<NonNullable<typeof data.students>>) => set((d) => ({ students: { ...obj(d.students), ...p } }));
  return {
    as, extra,
    setAs: (v: (typeof SHOW_AS)[number]) => put({ as: v === 'list' ? undefined : v }),
    flip: (x: ExtraLine) => { const n = extra.includes(x) ? extra.filter((y) => y !== x) : EXTRA.filter((y) => y === x || extra.includes(y)); put({ extra: n.length ? n : undefined }); },
  };
}
type Look = ReturnType<typeof useStudentsLook>;

const art = {
  list: <span className="as-art as-list"><i /><i /><i /></span>, cards: <span className="as-art as-cards"><i /><i /><i /><i /></span>, board: <span className="as-art as-board"><i /><i /><i /></span>,
};
export function StudentsLookControls({ look }: { look: Look }) {
  const t = useDT();
  return (
    <>
      <Tiles label={t.showAs} value={look.as} min={88} onChange={look.setAs} options={SHOW_AS.map((v) => ({ value: v, label: t.asKinds[v], art: art[v] }))} />
      <div className="cz-line"><span className="cz-line-text">{t.extraLines}<small>{t.extraHint}</small></span>
        <span className="cz-pick" role="group" aria-label={t.extraLines}>{EXTRA.map((x) => <button key={x} type="button" aria-pressed={look.extra.includes(x)} className={look.extra.includes(x) ? 'on' : ''} onClick={() => look.flip(x)}>{t.extra[x]}</button>)}</span>
      </div>
    </>
  );
}
export function StudentsLookButton({ look }: { look: Look }) {
  const t = useDT();
  const [open, setOpen] = useState(false);
  const Icon = look.as === 'cards' ? LayoutGrid : look.as === 'board' ? Columns3 : look.extra.length ? List : SlidersHorizontal;
  return (
    <Popover align="right" width={340} open={open} setOpen={setOpen}
      trigger={<button type="button" className="btn btn-ghost look-btn" onClick={() => setOpen(!open)} aria-expanded={open} title={t.pageLook} aria-label={t.pageLook}><Icon size={17} /></button>}>
      <div className="look-pop"><b>{t.pageLook}</b><StudentsLookControls look={look} /></div>
    </Popover>
  );
}

export interface Shown { row: Row; name: string; text: string; when?: string; late?: boolean }
interface Facts { look: Look; portal?: Portal; users?: User[]; schoolOf: (r: Row) => string }

/** The lines this person asked for; only what this row really has. */
function Extra({ r, look, portal, users, schoolOf }: Facts & { r: Row }) {
  const t = useDT();
  if (!look.extra.length) return null;
  const open = (stageInfo(portal, r.stageId).stage?.semantics ?? 'process') === 'process';
  const get: Record<ExtraLine, string | undefined> = {
    phone: r.contact?.phone, school: schoolOf(r) || undefined,
    days: open ? t.waiting(daysSince(r.movedTime || r.updatedTime)) : undefined, owner: users?.find((u) => u.id === r.assignedById)?.name,
  };
  const out = look.extra.map((x) => get[x]).filter(Boolean);
  return out.length ? <span className="stu-extra">{out.map((x, i) => <span key={i}>{x}</span>)}</span> : null;
}

export function StudentLine({ s, marks, onOpen, ...f }: Facts & { s: Shown; marks: Marks; onOpen: () => void }) {
  return (
    <li className="stu-line">
      <button type="button" className="today-row" onClick={onOpen}>
        <Avatar name={s.name} size={32} />
        <span className="today-who"><b className="today-name">{s.name}</b><span className="today-do">{s.text}</span><Extra r={s.row} {...f} /></span>
        {s.when && <span className={`today-when ${s.late ? 'today-late' : ''}`}>{s.when}</span>}
        <ChevronRight size={18} className="muted" aria-hidden />
      </button>
      <RowMarks marks={marks} r={s.row} />
    </li>
  );
}

function Tile({ s, marks, onOpen, small, ...f }: Facts & { s: Shown; marks: Marks; onOpen: () => void; small?: boolean }) {
  const stage = stageInfo(f.portal, s.row.stageId);
  return (
    <li className={`stu-tile ${small ? 'stu-tile-small' : ''}`} style={{ '--sc': stageColor(stage.stage?.color) } as React.CSSProperties}>
      <button type="button" className="stu-tile-main" onClick={onOpen}>
        <Avatar name={s.name} size={small ? 28 : 58} />
        <span className="stu-tile-text"><b>{s.name}</b>{!small && <span className="stu-tile-stage">{stage.name}</span>}<span className="stu-tile-do">{s.text}</span><Extra r={s.row} {...f} />
          {s.when && <span className={`today-when ${s.late ? 'today-late' : ''}`}>{s.when}</span>}</span>
      </button>
      <RowMarks marks={marks} r={s.row} />
    </li>
  );
}

/** Picture cards, side by side. */
export function StudentTiles({ list, onOpen, marks, ...f }: Facts & { list: Shown[]; marks: Marks; onOpen: (r: Row) => void }) {
  return <ul className="stu-tiles">{list.map((s) => <Tile key={s.row.key} s={s} marks={marks} onOpen={() => onOpen(s.row)} {...f} />)}</ul>;
}

const COLUMN = 40;
/** A column per stage. For looking only: a student moves on from their card, never by dragging here. */
export function StudentBoard({ sections, titleOf, shown, onOpen, marks, ...f }: Facts & { sections: StageSection[]; titleOf: (x: StageSection) => string; shown: (r: Row) => Shown; marks: Marks; onOpen: (r: Row) => void }) {
  const t = useDT();
  const [all, setAll] = useState<string[]>([]);
  return (
    <div className="stu-board" role="group" aria-label={t.asKinds.board} tabIndex={0}>
      {sections.map((x) => {
        const rows = all.includes(x.id) ? x.rows : x.rows.slice(0, COLUMN);
        return (
          <section key={x.id} className="stu-col" style={{ '--sc': stageColor(stageInfo(f.portal, x.id).stage?.color) } as React.CSSProperties}>
            <h3>{titleOf(x)} <span className="count">{x.rows.length}</span></h3>
            <ul>{rows.map((r) => <Tile key={r.key} small s={shown(r)} marks={marks} onOpen={() => onOpen(r)} {...f} />)}</ul>
            {rows.length < x.rows.length && <button type="button" className="link-btn" onClick={() => setAll([...all, x.id])}>{t.showAllN(x.rows.length)}</button>}
          </section>
        );
      })}
    </div>
  );
}

/** A folding section whose state is remembered by the page. */
export function KeptFold({ title, hint, open, onToggle, children }: { title: ReactNode; hint?: ReactNode; open: boolean; onToggle: () => void; children: ReactNode }) {
  return (
    <section className={`fold ${open ? 'fold-open' : ''}`}>
      <button type="button" className="fold-head" aria-expanded={open} onClick={onToggle}>{open ? <ChevronDown size={16} /> : <ChevronRight size={16} />} <b>{title}</b>{hint && <span className="fold-hint">{hint}</span>}</button>
      {open && <div className="fold-body">{children}</div>}
    </section>
  );
}
