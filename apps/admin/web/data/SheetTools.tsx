// The spreadsheet's own "Make it yours" bits: the menu on each saved view, and the button for colours and the grid's look.
import { useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { ArrowDown, ArrowUp, BookmarkCheck, House, MoreHorizontal, PaintRoller, Paintbrush, Pencil, Pin, PinOff, Settings2, Trash2, Check } from 'lucide-react';
import { api } from '../api';
import { Popover, useToast } from '../components/ui';
import { presetIcon } from '../components/icons';
import { Pick, Toggle } from '../prefs/kit';
import { usePins } from '../prefs/mine';
import { useCustomize } from '../prefs/Customize';
import type { SheetPrefs } from '../prefs/data';
import type { Me } from '../lib';
import type { Dataset } from '../sheet';
import { isTint, obj, step } from './clean';
import { lookOf, MAX_FREEZE, orderViews, type SheetMine } from './sheetMine';
import { ColourRulesModal } from './ColourRules';
import { Swatches, tintStyle } from './MarkButtons';
import { useDT } from './text';

const VIEW_ICONS = ['users', 'school', 'wallet', 'globe', 'mic', 'graduation-cap', 'stamp', 'plane', 'alarm-clock', 'eye', 'sparkles', 'package', 'phone-forwarded', 'calendar-range'];
interface ViewLike { id: number; name: string; canEdit: boolean }

/** A saved view's icon: mine if I chose one, else the usual. */
export function ViewFace({ v, sheet, usual }: { v: ViewLike; sheet: SheetPrefs; usual: React.ReactNode }) {
  const face = obj(obj(sheet.faces)[v.id]);
  if (!face.icon && !face.tint) return <>{usual}</>;
  const Icon = VIEW_ICONS.includes(face.icon) ? presetIcon(face.icon) : null;
  return <span className="view-face" style={isTint(face.tint) ? tintStyle(face.tint) : undefined}>{Icon ? <Icon size={16} /> : usual}</span>;
}

export function ViewMenu({ v, list, team, mine, onDelete }: { v: ViewLike; list: ViewLike[]; team: string; mine: SheetMine; onDelete: () => void }) {
  const t = useDT();
  const toast = useToast();
  const qc = useQueryClient();
  const pins = usePins();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState<string | null>(null);
  const [face, setFace] = useState(false);
  const path = `/sheet?view=${v.id}`;
  const pinned = pins.has(path);
  const top = Array.isArray(mine.sheet.top) ? mine.sheet.top : [];
  const onTop = top.includes(v.id);
  const first = mine.open === `view:${v.id}`;
  const all = orderViews(list, mine.sheet);
  const i = all.findIndex((x) => x.id === v.id);
  const my = obj(obj(mine.sheet.faces)[v.id]);
  const saveFace = (f: Record<string, unknown>) => mine.patch((s) => ({ faces: { ...obj(s.faces), [v.id]: { ...my, ...f } } }));
  const close = () => { setOpen(false); setName(null); setFace(false); };
  const move = (d: number) => {
    const ids = all.map((x) => x.id);
    mine.patch((s) => ({ order: [...step(ids, i, d), ...(Array.isArray(s.order) ? s.order : []).filter((x) => !ids.includes(x))].slice(0, 100) }));
  };
  const rename = async () => {
    const next = (name || '').trim();
    if (!next || next === v.name) return close();
    try {
      await api.patch(`/api/views/${v.id}`, { name: next });
      if (pinned) pins.save(pins.pins.map((p) => (p.path === path ? { ...p, label: next } : p)));
      await qc.invalidateQueries({ queryKey: ['views', team] });
      close();
    } catch (e) { toast((e as Error).message, 'error'); }
  };
  // Views kept on top move among themselves only
  const can = (d: number) => !!all[i + d] && top.includes(all[i + d].id) === onTop;
  return (
    <span className="view-more">
      <Popover portal align="right" width={250} open={open} setOpen={(o) => (o ? setOpen(true) : close())}
        trigger={<button type="button" className={`icon-btn icon-btn-xs view-del ${open ? 'on' : ''}`} onClick={() => (open ? close() : setOpen(true))} aria-expanded={open} title={t.viewMenu} aria-label={`${t.viewMenu}: ${v.name}`}><MoreHorizontal size={15} /></button>}>
        {name !== null ? (
          <form className="view-rename" onSubmit={(e) => { e.preventDefault(); void rename(); }}>
            <label className="form-row"><span className="form-label">{t.newName}</span><input autoFocus value={name} maxLength={80} onChange={(e) => setName(e.target.value)} /></label>
            <button type="submit" className="btn btn-primary btn-sm" disabled={!name.trim()}><Check size={14} /> {t.save}</button>
          </form>
        ) : face ? (
          <div className="view-faces">
            <div className="view-icons" role="radiogroup" aria-label={t.icon}>
              {VIEW_ICONS.map((id) => { const I = presetIcon(id); return <button key={id} type="button" role="radio" aria-checked={my.icon === id} aria-label={id} className={my.icon === id ? 'on' : ''} onClick={() => saveFace({ icon: id })}><I size={17} /></button>; })}
            </div>
            <Swatches label={t.colour} value={isTint(my.tint) ? my.tint : undefined} onChange={(x) => saveFace({ tint: x })} />
            <button type="button" className="btn btn-sm btn-ghost" onClick={() => { mine.patch((s) => { const { [v.id]: _f, ...rest } = obj(s.faces); return { faces: rest }; }); close(); }}>{t.usualIcon}</button>
          </div>
        ) : (
          <div className="menu" role="menu">
            <button type="button" role="menuitem" className="menu-item" onClick={() => { mine.setOpen(first ? undefined : `view:${v.id}`); close(); }}><House size={15} /> {first ? t.notFirst : t.openFirst}</button>
            <button type="button" role="menuitem" className="menu-item" onClick={() => { pins.toggle({ path, label: v.name.slice(0, 60), kind: 'view' }); close(); }}>{pinned ? <PinOff size={15} /> : <Pin size={15} />} {pinned ? t.unpinSide : t.pinSide}</button>
            <div className="menu-sep" />
            <button type="button" role="menuitem" className="menu-item" onClick={() => { mine.patch(() => ({ top: onTop ? top.filter((x) => x !== v.id) : [...top, v.id].slice(-30) })); close(); }}><BookmarkCheck size={15} /> {onTop ? t.offTop : t.onTop}</button>
            <button type="button" role="menuitem" className="menu-item" disabled={!can(-1)} onClick={() => move(-1)}><ArrowUp size={15} /> {t.up}</button>
            <button type="button" role="menuitem" className="menu-item" disabled={!can(1)} onClick={() => move(1)}><ArrowDown size={15} /> {t.down}</button>
            <button type="button" role="menuitem" className="menu-item" onClick={() => setFace(true)}><Paintbrush size={15} /> {t.iconColour}</button>
            {v.canEdit && <><div className="menu-sep" />
              <button type="button" role="menuitem" className="menu-item" onClick={() => setName(v.name)}><Pencil size={15} /> {t.rename}</button>
              <button type="button" role="menuitem" className="menu-item menu-danger" onClick={() => { close(); onDelete(); }}><Trash2 size={15} /> {t.del}</button></>}
          </div>
        )}
      </Popover>
    </span>
  );
}

/** Stripes, lines, pictures, numbers, columns that stay. Used here and in the "Make it yours" panel. */
export function GridLook({ sheet, patch, part = 'all' }: { /** The panel shows the first two on top and the rest further down */ part?: 'all' | 'first' | 'rest'; sheet: SheetPrefs; patch: (f: (s: SheetPrefs) => Partial<SheetPrefs>) => void }) {
  const t = useDT();
  const look = lookOf(sheet);
  const put = (p: Partial<SheetPrefs>) => patch(() => p);
  return (
    <>
      {part !== 'rest' && <><Toggle label={t.stripes} value={look.stripes} onChange={(v) => put({ stripes: v || undefined })} />
      <Pick label={t.lines} value={look.lines} onChange={(v) => put({ lines: v === 'rows' ? undefined : v })} options={(['rows', 'all', 'none'] as const).map((v) => ({ value: v, label: t.lineKinds[v] }))} /></>}
      {part !== 'first' && <><Toggle label={t.namePictures} value={look.avatars} onChange={(v) => put({ avatars: v ? undefined : false })} />
      <Toggle label={t.rowNumbers} value={look.numbers} onChange={(v) => put({ numbers: v ? undefined : false })} />
      <Pick label={t.freeze} hint={t.freezeHint} value={String(look.freeze)} onChange={(v) => put({ freeze: Number(v) || undefined })} options={Array.from({ length: MAX_FREEZE + 1 }, (_, n) => ({ value: String(n), label: String(n) }))} /></>}
    </>
  );
}

export function SheetLookButton({ me, dataset, shown, mine }: { me: Me; dataset: Dataset; shown: string[]; mine: SheetMine }) {
  const t = useDT();
  const customize = useCustomize();
  const [open, setOpen] = useState(false);
  const [rules, setRules] = useState(false);
  return (
    <>
      <Popover align="right" width={330} open={open} setOpen={setOpen}
        trigger={<button type="button" className="icon-btn icon-btn-sm" onClick={() => setOpen(!open)} title={t.sheetLook} aria-label={t.sheetLook} aria-expanded={open}><PaintRoller size={16} /></button>}>
        <div className="look-pop">
          <b>{t.sheetLook}</b>
          <button type="button" className="btn btn-sm" onClick={() => { setOpen(false); setRules(true); }}><Paintbrush size={14} /> {t.rulesOpen}</button>
          <GridLook sheet={mine.sheet} patch={mine.patch} />
          <button type="button" className="link-btn" onClick={() => { setOpen(false); customize('data'); }}><Settings2 size={14} /> {t.moreInPanel}</button>
        </div>
      </Popover>
      {rules && <ColourRulesModal me={me} dataset={dataset} shown={shown} onClose={() => setRules(false)} />}
    </>
  );
}
