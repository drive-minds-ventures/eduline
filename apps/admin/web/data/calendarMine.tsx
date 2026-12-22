// My calendar: which view opens, the hours it shows, what stays hidden, and the colours of my own events.
import { useState } from 'react';
import { EyeOff, Eye, SlidersHorizontal } from 'lucide-react';
import type { CalendarEvent } from '@eduline/api';
import { Popover } from '../components/ui';
import { usePrefs } from '../prefs/store';
import type { CalendarPrefs, MineKind, Tint } from '../prefs/data';
import { Pick, Toggle } from '../prefs/kit';
import { DATE_KINDS, type DateKind } from '../../shared/dates';
import { useCal } from '../calendarText';
import { clamp, isTint, obj, strings, TINTS } from './clean';
import { Swatches } from './MarkButtons';
import { useDT } from './text';

export const CAL_VIEWS = ['list', 'month', 'week', 'days3'] as const;
export type CalView = (typeof CAL_VIEWS)[number];
export const MY_KINDS: MineKind[] = ['meeting', 'busy', 'note'];
export type CalKind = DateKind | MineKind;
const ALL_KINDS: CalKind[] = [...DATE_KINDS, ...MY_KINDS];

/** The saved settings made safe: at least two hours stay on screen. */
export function cleanCalendar(v: unknown) {
  const c = obj(v) as CalendarPrefs;
  const from = clamp(c.from, 0, 22, 7);
  const colours = obj(c.colours);
  return {
    view: CAL_VIEWS.includes(c.view as CalView) ? (c.view as CalView) : undefined,
    from, to: Math.max(from + 2, clamp(c.to, 2, 24, 22)), sunday: c.sunday === true,
    hide: strings(c.hide).filter((x): x is CalKind => ALL_KINDS.includes(x as CalKind)),
    colours: Object.fromEntries(MY_KINDS.filter((k) => isTint(colours[k])).map((k) => [k, colours[k]])) as Partial<Record<MineKind, Tint>>,
  };
}
export type MyCalendar = ReturnType<typeof useMyCalendar>;
export function useMyCalendar() {
  const [data, set] = usePrefs('data');
  const put = (p: Partial<CalendarPrefs>) => set((d) => ({ calendar: { ...(obj(d.calendar) as CalendarPrefs), ...p } }));
  return { ...cleanCalendar(data.calendar), put };
}

/** My own events that the chosen hours leave out: how many are earlier and how many later. */
export function outside(events: Pick<CalendarEvent, 'startsAt' | 'endsAt' | 'allDay'>[], from: number, to: number, timeZone: string) {
  const at = (iso: string) => { const [h, m] = new Date(iso).toLocaleTimeString('en-GB', { timeZone, hour: '2-digit', minute: '2-digit' }).split(':').map(Number); return h * 60 + m; };
  let before = 0, after = 0;
  for (const e of events) {
    if (e.allDay) continue;
    const start = at(e.startsAt);
    const end = start + (Date.parse(e.endsAt) - Date.parse(e.startsAt)) / 60_000;
    if (end <= from * 60) before++; else if (start >= to * 60) after++;
  }
  return { before, after };
}

const hh = (h: number) => `${String(h).padStart(2, '0')}:00`;
export function CalendarControls({ my }: { my: MyCalendar }) {
  const t = useDT();
  const c = useCal();
  const name = (k: CalKind) => (MY_KINDS as string[]).includes(k) ? c.kindsMine[k as MineKind] : c.kinds[k as DateKind];
  const flip = (k: CalKind) => { const next = my.hide.includes(k) ? my.hide.filter((x) => x !== k) : [...my.hide, k]; my.put({ hide: next.length ? next : undefined }); };
  return (
    <>
      <Pick label={t.calOpens} value={my.view || ('last' as string)} onChange={(v) => my.put({ view: v === 'last' ? undefined : (v as CalView) })}
        options={[{ value: 'last', label: t.lastUsed }, ...CAL_VIEWS.map((v) => ({ value: v as string, label: c.views[v] }))]} />
      <div className="cz-line"><span className="cz-line-text">{t.calHours}<small>{t.calHoursHint}</small></span>
        <span className="hour-pick">
          <select aria-label={t.calFrom} value={my.from} onChange={(e) => { const from = Number(e.target.value); my.put({ from, to: Math.max(my.to, from + 2) }); }}>{Array.from({ length: 23 }, (_, h) => <option key={h} value={h}>{hh(h)}</option>)}</select>
          <span aria-hidden>–</span>
          <select aria-label={t.calTo} value={my.to} onChange={(e) => my.put({ to: Number(e.target.value) })}>{Array.from({ length: 23 }, (_, i) => i + 2).filter((h) => h >= my.from + 2).map((h) => <option key={h} value={h}>{hh(h)}</option>)}</select>
        </span>
      </div>
      <div className="cz-line"><span className="cz-line-text">{t.calShow}<small>{t.calShowHint}</small></span>
        <span className="cz-pick" role="group" aria-label={t.calShow}>{ALL_KINDS.map((k) => <button key={k} type="button" aria-pressed={!my.hide.includes(k)} className={my.hide.includes(k) ? '' : 'on'} onClick={() => flip(k)}>{name(k)}</button>)}</span>
      </div>
      {MY_KINDS.map((k) => <div key={k} className="cz-line"><span className="cz-line-text">{t.calColour(c.kindsMine[k])}</span><Swatches label={t.calColour(c.kindsMine[k])} value={my.colours[k] ?? CAL_STANDARD[k]} onChange={(x) => my.put({ colours: { ...my.colours, [k]: x } })} /></div>)}
      <Toggle label={t.sunday} value={my.sunday} onChange={(v) => my.put({ sunday: v || undefined })} />
    </>
  );
}
const CAL_STANDARD: Partial<Record<MineKind, Tint>> = { busy: 'grey', note: 'green' };
export const kindColour = (my: Pick<MyCalendar, 'colours'>, k: MineKind) => (my.colours[k] && TINTS.includes(my.colours[k]!) ? `var(--hue-${my.colours[k]})` : `var(--cal-${k})`);

export function CalendarLookButton({ my }: { my: MyCalendar }) {
  const t = useDT();
  const [open, setOpen] = useState(false);
  return (
    <Popover align="right" width={360} open={open} setOpen={setOpen}
      trigger={<button type="button" className="btn btn-ghost look-btn" onClick={() => setOpen(!open)} aria-expanded={open} title={t.pageLook} aria-label={t.pageLook}><SlidersHorizontal size={17} /></button>}>
      <div className="look-pop"><b>{t.pageLook}</b><CalendarControls my={my} /></div>
    </Popover>
  );
}

/** Hidden kinds stay a visible filter: what is hidden, how many of them are urgent, one click to show them again. */
export function HiddenKinds({ my, urgent }: { my: MyCalendar; urgent: number }) {
  const t = useDT();
  const c = useCal();
  if (!my.hide.length) return null;
  const names = my.hide.map((k) => ((MY_KINDS as string[]).includes(k) ? c.kindsMine[k as MineKind] : c.kinds[k as DateKind]));
  return (
    <div className="kept-note" role="status"><EyeOff size={14} aria-hidden /><span>{t.hiddenKinds(names.join(', '))}</span>
      {urgent > 0 && <span className="count count-alert" title={t.hiddenUrgent}>{urgent}</span>}
      <button type="button" className="link-btn" onClick={() => my.put({ hide: undefined })}><Eye size={14} aria-hidden /> {t.showAgain}</button>
    </div>
  );
}

export function OutsideHours({ my, before, after }: { my: MyCalendar; before: number; after: number }) {
  const t = useDT();
  if (!before && !after) return null;
  return (
    <div className="kept-note" role="status"><span>{[before ? t.earlier(before, hh(my.from)) : '', after ? t.later(after, hh(my.to)) : ''].filter(Boolean).join(' · ')}</span>
      <button type="button" className="link-btn" onClick={() => my.put({ from: 0, to: 24 })}>{t.wholeDay}</button>
    </div>
  );
}
