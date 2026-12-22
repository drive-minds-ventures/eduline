// Finance reports kept as buttons: "Seoul, last month, cash" in one click, in my order, in the sidebar if I like.
import { useEffect, useState } from 'react';
import { useSearchParams } from 'react-router';
import { ArrowLeft, ArrowRight, BookmarkPlus, Check, MoreHorizontal, Pencil, Pin, PinOff, Trash2 } from 'lucide-react';
import { Popover } from '../components/ui';
import { usePrefs } from '../prefs/store';
import { usePins } from '../prefs/mine';
import type { ReportChoice, SavedReport } from '../prefs/data';
import { isObj, newId, step } from './clean';
import { useDT } from './text';

export const KINDS = ['ie', 'cash', 'pl', 'payroll', 'budget', 'bonus'] as const;
export const PERIODS = ['this', 'last', 'quarter', 'year', 'custom'] as const;
export const MAX_REPORTS = 20;
const DAY = /^\d{4}-\d{2}-\d{2}$/;
const word = (v: unknown) => (typeof v === 'string' ? v : '');

export function cleanChoice(v: unknown, branches: string[]): ReportChoice {
  const x = isObj(v) ? v : {};
  const from = DAY.test(x.from) ? x.from : undefined; const to = DAY.test(x.to) ? x.to : undefined;
  const period = PERIODS.includes(x.period) && (x.period !== 'custom' || (from && to)) ? x.period : 'last';
  return {
    kind: KINDS.includes(x.kind) ? x.kind : 'ie', period, ...(period === 'custom' ? { from, to } : {}),
    // A branch this person no longer works with
    branch: branches.length === 1 ? branches[0] : branches.includes(x.branch) ? x.branch : '', team: word(x.team), source: word(x.source),
  };
}
/** What "last time" keeps: never the dates someone looked at payroll for. */
export const forNextTime = (c: ReportChoice): ReportChoice => (c.kind === 'payroll' && c.period === 'custom' ? { ...c, period: 'last', from: undefined, to: undefined } : c);
export const cleanReports = (v: unknown): SavedReport[] => (Array.isArray(v) ? v : [])
  .filter((x) => isObj(x) && typeof x.id === 'string' && typeof x.name === 'string' && isObj(x.at)).slice(0, MAX_REPORTS) as SavedReport[];
const same = (a: ReportChoice, b: ReportChoice) => ['kind', 'period', 'from', 'to', 'branch', 'team', 'source'].every((k) => (a as any)[k] === (b as any)[k] || (!(a as any)[k] && !(b as any)[k]));

export function SavedReports({ now, branches, suggest, onPick }: { now: ReportChoice; branches: string[]; suggest: string; onPick: (c: ReportChoice) => void }) {
  const t = useDT();
  const [data, set] = usePrefs('data');
  const pins = usePins();
  const list = cleanReports(data.reports);
  const [params, setParams] = useSearchParams();
  const [menu, setMenu] = useState<string | null>(null);
  const [name, setName] = useState<string | null>(null);
  const save = (next: SavedReport[]) => set({ reports: next.length ? next : undefined });
  const wanted = params.get('saved');
  const found = list.find((x) => x.id === wanted);
  // A pin in the sidebar opens the report it names
  useEffect(() => { if (found) { onPick(cleanChoice(found.at, branches)); params.delete('saved'); setParams(params, { replace: true }); } }, [found?.id]); // eslint-disable-line react-hooks/exhaustive-deps
  const path = (id: string) => `/finance/reports?saved=${id}`;
  const close = () => { setMenu(null); setName(null); };
  const naming = (submit: (n: string) => void, label: string) => (
    <form className="view-rename" onSubmit={(e) => { e.preventDefault(); const n = (name || '').trim().slice(0, 60); if (n) { submit(n); close(); } }}>
      <label className="form-row"><span className="form-label">{t.reportName}</span><input autoFocus value={name ?? ''} maxLength={60} onChange={(e) => setName(e.target.value)} onFocus={(e) => e.target.select()} /></label>
      <button type="submit" className="btn btn-primary btn-sm" disabled={!(name || '').trim()}><Check size={14} /> {label}</button>
    </form>
  );
  const known = list.some((x) => same(cleanChoice(x.at, branches), now));
  return (
    <div className="my-reports" role="group" aria-label={t.myReports}>
      {list.map((x, i) => {
        const on = same(cleanChoice(x.at, branches), now);
        const pinned = pins.has(path(x.id));
        return (
          <span key={x.id} className={`my-report ${on ? 'on' : ''}`}>
            <button type="button" className="my-report-main" aria-pressed={on} onClick={() => onPick(cleanChoice(x.at, branches))}>{x.name}</button>
            <Popover align="left" width={240} open={menu === x.id} setOpen={(o) => (o ? setMenu(x.id) : close())}
              trigger={<button type="button" className="my-report-more" aria-expanded={menu === x.id} aria-label={`${t.options}: ${x.name}`} title={t.options} onClick={() => (menu === x.id ? close() : setMenu(x.id))}><MoreHorizontal size={15} /></button>}>
              {name !== null ? naming((n) => { save(list.map((y) => (y.id === x.id ? { ...y, name: n } : y))); if (pinned) pins.save(pins.pins.map((p) => (p.path === path(x.id) ? { ...p, label: n } : p))); }, t.save) : (
                <div className="menu" role="menu">
                  <button type="button" role="menuitem" className="menu-item" onClick={() => { pins.toggle({ path: path(x.id), label: x.name, kind: 'report' }); close(); }}>{pinned ? <PinOff size={15} /> : <Pin size={15} />} {pinned ? t.unpinSide : t.pinSide}</button>
                  <button type="button" role="menuitem" className="menu-item" onClick={() => setName(x.name)}><Pencil size={15} /> {t.rename}</button>
                  <button type="button" role="menuitem" className="menu-item" disabled={i === 0} onClick={() => save(step(list, i, -1))}><ArrowLeft size={15} /> {t.left}</button>
                  <button type="button" role="menuitem" className="menu-item" disabled={i === list.length - 1} onClick={() => save(step(list, i, 1))}><ArrowRight size={15} /> {t.right}</button>
                  <button type="button" role="menuitem" className="menu-item menu-danger" onClick={() => { save(list.filter((y) => y.id !== x.id)); if (pinned) pins.save(pins.pins.filter((p) => p.path !== path(x.id))); close(); }}><Trash2 size={15} /> {t.del}</button>
                </div>
              )}
            </Popover>
          </span>
        );
      })}
      {!known && list.length < MAX_REPORTS && (
        <Popover align="left" width={260} open={menu === 'new'} setOpen={(o) => (o ? setMenu('new') : close())}
          trigger={<button type="button" className="btn btn-ghost btn-sm" aria-expanded={menu === 'new'} onClick={() => { if (menu === 'new') close(); else { setMenu('new'); setName(suggest); } }}><BookmarkPlus size={15} /> {t.reportSave}</button>}>
          {naming((n) => save([...list, { id: newId(), name: n, at: JSON.parse(JSON.stringify(now)) }]), t.save)}
        </Popover>
      )}
    </div>
  );
}
