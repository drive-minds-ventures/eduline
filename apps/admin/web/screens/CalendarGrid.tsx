// The Хуваарь page's month and week grid: my meetings, busy times and notes (ours, editable) beside my students'
// Bitrix24 dates (read-only; a click opens the student's card). Students book meetings in the app inside my hours.
import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import FullCalendar, { type DateSelectInfo, type DayHeaderInfo, type EventChangeInfo, type EventClickInfo, type EventInput } from '@fullcalendar/react';
import breezyTheme from '@fullcalendar/react/themes/breezy';
import dayGrid from '@fullcalendar/react/daygrid';
import timeGrid from '@fullcalendar/react/timegrid';
import list from '@fullcalendar/react/list';
import interaction from '@fullcalendar/react/interaction';
import '@fullcalendar/react/skeleton.css';
import '@fullcalendar/react/themes/breezy/theme.css';
import '@fullcalendar/react/themes/breezy/palettes/indigo.css';
import type { CalendarEvent, CalendarEventInput, StaffDay, StaffHours } from '@eduline/api';
import { api, qs } from '../api';
import { useT } from '../i18n';
import { useCal } from '../calendarText';
import { toLocalInput, usePortal, type Row } from '../lib';
import { useShell } from '../shell/text';
import { Callout, ErrorBox, Modal, Segmented, useToast } from '../components/ui';
import { useOpenRecord } from '../components/RecordView';
import { fieldLabel, type CalItem } from './Calendar';
import { kindColour, outside, OutsideHours, type MyCalendar } from '../data/calendarMine';

const EV = '/admin/v1/calendar/events';
const HOURS = '/admin/v1/calendar/hours';
// The breezy theme tints each event's colour itself (a soft fill, dark text), so these are full-strength hues
// (from data.css, where dark mode has its own)
const crmColour = (kind: string) => `var(--cal-${kind})`;

const EN_DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
const MN_DAYS = ['Ня', 'Да', 'Мя', 'Лх', 'Пү', 'Ба', 'Бя'];
const nameOf = (r: Row) => r.contact?.name || (r.title || `#${r.id}`).split(' — ')[0];

export default function CalendarGrid({ my, items, view, timeZone, readOnly }: { my: MyCalendar; items: CalItem[]; view: 'list' | 'month' | 'week' | 'days3'; timeZone: string; readOnly: boolean }) {
  const c = useCal();
  const { lang } = useT();
  const portal = usePortal().data;
  const open = useOpenRecord();
  const toast = useToast();
  const qc = useQueryClient();
  const [range, setRange] = useState<{ from: string; to: string; firstDay: string; days: number } | null>(null);
  const [editing, setEditing] = useState<{ event?: CalendarEvent; start?: Date; end?: Date; allDay?: boolean } | null>(null);
  const [hoursOpen, setHoursOpen] = useState(false);

  const events = useQuery({
    queryKey: ['calendar-events', range?.from, range?.to],
    enabled: !!range,
    queryFn: () => api.get<{ events: CalendarEvent[] }>(`${EV}?${qs(range!)}`),
  });
  const hours = useQuery({
    queryKey: ['calendar-hours', range?.firstDay, range?.days],
    enabled: !!range,
    queryFn: () => api.get<StaffHours>(`${HOURS}?${qs({ from: range!.firstDay, days: range!.days })}`),
  });
  // The hours button edits one week: the one with today in it if it's on screen, else the first one shown
  const today = new Date().toLocaleDateString('en-CA', { timeZone });
  const base = range ? (range.firstDay <= today && today < addDays(range.firstDay, range.days) ? today : range.firstDay) : '';
  // With Sunday first, that Sunday is on screen with the Monday after it
  const week = base && mondayOf(my.sunday && view !== 'days3' && new Date(`${base}T00:00:00Z`).getUTCDay() === 0 ? addDays(base, 1) : base);
  const patch = useMutation({
    mutationFn: ({ id, body }: { id: string; body: CalendarEventInput }) => api.patch<CalendarEvent>(`${EV}/${id}`, body),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['calendar-events'] }),
  });

  const mine = useMemo(() => events.data?.events.filter((e) => !my.hide.includes(e.kind)), [events.data, my.hide.join()]); // eslint-disable-line react-hooks/exhaustive-deps
  const off = view === 'week' || view === 'days3' ? outside(mine || [], my.from, my.to, timeZone) : { before: 0, after: 0 };
  const all: EventInput[] = useMemo(() => [
    ...items.map((x) => ({
      // On the grids deadlines sit in the all-day row, so the hours stay clear for meetings, and the time goes in the
      // title; the list shows the time in its own column
      ...(view === 'list' && x.time
        ? { start: `${x.date}T${x.time}`, allDay: false, title: `${nameOf(x.row)} · ${fieldLabel(portal, x.field)}` }
        : { start: x.date, allDay: true, title: `${x.time ? `${x.time} ` : ''}${nameOf(x.row)} · ${fieldLabel(portal, x.field)}` }),
      id: `crm:${x.key}`, editable: false,
      color: crmColour(x.field.kind), extendedProps: { row: x.row },
    })),
    // Grey outside the hours, date by date (a day off is grey all day); the server gives students the same slots
    ...(hours.data?.days || []).filter((d) => d.endMin > 0).map((d) => ({
      groupId: 'hours', display: 'inverse-background', backgroundColor: 'var(--cal-off)',
      start: `${d.date}T${hhmm(d.startMin)}${UB}`, end: d.endMin === 1440 ? `${addDays(d.date, 1)}T00:00${UB}` : `${d.date}T${hhmm(d.endMin)}${UB}`,
    })),
    ...(mine || []).map((e) => ({
      id: e.id, start: e.startsAt, end: e.endsAt, allDay: e.allDay, color: kindColour(my, e.kind),
      title: e.kind === 'meeting' ? c.meetingWith(e.student?.name || '') : e.title || c.kindsMine[e.kind],
      editable: !readOnly, extendedProps: { mine: e },
    })),
  ], [items, mine, portal, c, readOnly, hours.data, view, JSON.stringify(my.colours)]); // eslint-disable-line react-hooks/exhaustive-deps

  const move = ({ event, revert }: EventChangeInfo) => {
    if (!event.extendedProps.mine) return revert();
    patch.mutate({ id: event.id, body: { startsAt: event.start!.toISOString(), endsAt: (event.end || event.start!).toISOString(), allDay: event.allDay } },
      { onError: (e) => { revert(); toast((e as Error).message, 'error'); } });
  };

  return (
    <div className="cal-grid">
      {(events.error || hours.error) && <ErrorBox error={events.error || hours.error} onRetry={() => { events.refetch(); hours.refetch(); }} />}
      <OutsideHours my={my} {...off} />
      <FullCalendar
        key={view}
        plugins={[breezyTheme, dayGrid, timeGrid, list, interaction]}
        scopeClass="cal-fc"
        initialView={{ list: 'list14', month: 'dayGridMonth', week: 'timeGridWeek', days3: 'timeGrid3' }[view]}
        // The list starts today, two weeks at a time; ‹ shows the two weeks before (overdue deadlines)
        views={{ timeGrid3: { type: 'timeGrid', duration: { days: 3 } }, list14: { type: 'list', duration: { days: 14 }, dateAlignment: 'day' } }}
        noEventsText={c.empty}
        timeZone={timeZone}
        locale={lang === 'ko' ? 'ko' : 'en-gb'}
        // FullCalendar has no Mongolian locale (a bare one crashes it): name the weekdays ourselves
        dayHeaderContent={lang === 'mn' ? (a: DayHeaderInfo) => {
          const i = EN_DAYS.indexOf(a.weekdayText.slice(0, 3));
          const wd = a.view.type === 'dayGridMonth' ? c.weekdays[i] : MN_DAYS[i];
          return <span className="cal-dh">{wd ?? a.weekdayText}{a.view.type !== 'dayGridMonth' && <b>{a.dayNumberText}</b>}</span>;
        } : undefined}
        firstDay={my.sunday ? 0 : 1}
        headerToolbar={{ start: 'title', end: readOnly ? 'today prev,next' : 'hours today prev,next' }}
        buttons={{ today: { text: c.todayBtn }, hours: { text: week ? `${c.hours} · ${weekLabel(week)}` : c.hours, click: () => setHoursOpen(true) } }}
        allDayText={c.allDay}
        height="auto"
        nowIndicator
        dayMaxEvents={4}
        moreLinkClass="cal-more-link"
        moreLinkText={(n: number) => `+${n}`}
        slotMinTime={`${String(my.from).padStart(2, '0')}:00:00`}
        slotMaxTime={`${String(my.to).padStart(2, '0')}:00:00`}
        events={all}
        selectable={!readOnly}
        selectMirror
        datesSet={(d) => {
          const firstDay = d.startStr.slice(0, 10);
          setRange({ from: d.start.toISOString(), to: d.end.toISOString(), firstDay, days: dayDiff(firstDay, d.endStr.slice(0, 10)) });
        }}
        select={(s: DateSelectInfo) => { setEditing({ start: s.start, end: s.end, allDay: s.allDay }); s.view.calendar.unselect(); }}
        eventClick={(info: EventClickInfo) => {
          const { row, mine: e } = info.event.extendedProps as { row?: Row; mine?: CalendarEvent };
          if (row) open(row);
          else if (e && !readOnly) setEditing({ event: e });
        }}
        eventDrop={move}
        eventResize={move}
      />
      {editing && <EventForm {...editing} onClose={() => setEditing(null)} />}
      {hoursOpen && week && <HoursForm week={week} onClose={() => setHoursOpen(false)} />}
    </div>
  );
}

// Dates as YYYY-MM-DD strings: UTC arithmetic, so no time zone shifts a day
const addDays = (date: string, n: number) => new Date(Date.parse(`${date}T00:00:00Z`) + n * 864e5).toISOString().slice(0, 10);
const dayDiff = (a: string, b: string) => Math.round((Date.parse(`${b}T00:00:00Z`) - Date.parse(`${a}T00:00:00Z`)) / 864e5);
const mondayOf = (date: string) => addDays(date, -((new Date(`${date}T00:00:00Z`).getUTCDay() + 6) % 7));
const mmdd = (date: string) => `${date.slice(5, 7)}/${date.slice(8, 10)}`;
const weekLabel = (monday: string) => `${mmdd(monday)}–${mmdd(addDays(monday, 6))}`;
const UB = '+08:00'; // hours are in Mongolian time (no daylight saving), whatever zone the grid shows
// The default the server applies to any date nobody changed (calendar.defaultDay): Mon–Fri 09:00–17:00
const isWeekend = (date: string) => [0, 6].includes(new Date(`${date}T00:00:00Z`).getUTCDay());
const hhmm = (min: number) => `${String(Math.floor(min / 60)).padStart(2, '0')}:${String(min % 60).padStart(2, '0')}`;
const toMin = (s: string) => { const [h, m] = s.split(':').map(Number); return h * 60 + (m || 0); };

function PickWhen({ start, end, onChange }: { start?: Date; end?: Date; onChange: (a?: Date, b?: Date) => void }) {
  const s = useShell().alerts;
  const read = (v: string) => { const d = new Date(v); return Number.isNaN(d.getTime()) ? undefined : d; };
  // Moving the start keeps the length
  const from = (v: string) => { const a = read(v); onChange(a, a && start && end ? new Date(a.getTime() + (end.getTime() - start.getTime())) : end); };
  return (
    <div className="when-row">
      <label className="form-row"><span className="form-label">{s.from}</span><input type="datetime-local" value={toLocalInput(start?.toISOString())} onChange={(e) => from(e.target.value)} /></label>
      <label className="form-row"><span className="form-label">{s.to}</span><input type="datetime-local" value={toLocalInput(end?.toISOString())} onChange={(e) => onChange(start, read(e.target.value))} /></label>
    </div>
  );
}

/** Add a busy time or a note (from a selection), or change or cancel one of mine. */
export function EventForm({ event, start: from, end: to, allDay, pick, onClose }: { event?: CalendarEvent; start?: Date; end?: Date; allDay?: boolean; pick?: boolean; onClose: () => void }) {
  // Opened from the quick button (shell/NewEvent.tsx) there is no selection on the grid, so the form asks when
  const [[start, end], setWhen] = useState([from, to]);
  const okWhen = !pick || (!!start && !!end && start < end);
  const c = useCal();
  const qc = useQueryClient();
  const [kind, setKind] = useState<'busy' | 'note'>(allDay ? 'note' : 'busy');
  const [title, setTitle] = useState(event?.title || '');
  const [note, setNote] = useState(event?.kind === 'meeting' ? '' : event?.note || '');
  const [location, setLocation] = useState(event?.location || '');
  const done = () => { qc.invalidateQueries({ queryKey: ['calendar-events'] }); onClose(); };
  const save = useMutation({
    mutationFn: () => event
      ? api.patch(`${EV}/${event.id}`, event.kind === 'meeting' ? { title, location } : { title, note, location })
      : api.post(EV, { kind, title, note, location, startsAt: start!.toISOString(), endsAt: end!.toISOString(), allDay: !!allDay }),
    onSuccess: done,
  });
  const remove = useMutation({ mutationFn: () => api.del(`${EV}/${event!.id}`), onSuccess: done });
  const busy = save.isPending || remove.isPending;
  return (
    <Modal size="sm" title={event ? (event.kind === 'meeting' ? c.meetingWith(event.student?.name || '') : c.editTitle) : c.addTitle} onClose={onClose}
      footer={<>
        {event && <button className="btn btn-danger" disabled={busy} onClick={() => remove.mutate()}>{c.remove}</button>}
        <button className="btn" onClick={onClose}>{c.cancel}</button>
        <button className="btn btn-primary" disabled={busy || !okWhen} onClick={() => save.mutate()}>{c.save}</button>
      </>}>
      <div className="stack">
        {pick && <PickWhen start={start} end={end} onChange={(a, b) => setWhen([a, b])} />}
        {!event && <Segmented value={kind} onChange={setKind} options={[{ value: 'busy', label: c.kindsMine.busy }, { value: 'note', label: c.kindsMine.note }]} />}
        {event?.kind === 'meeting' && event.note && <Callout tone="info" title={c.fStudentNote}>{event.note}</Callout>}
        <label className="form-row"><span className="form-label">{c.fTitle}</span><input value={title} maxLength={200} onChange={(e) => setTitle(e.target.value)} autoFocus /></label>
        {(event?.kind === 'meeting' || kind === 'busy') && (
          <label className="form-row"><span className="form-label">{c.fLocation}</span><input value={location} maxLength={200} onChange={(e) => setLocation(e.target.value)} /></label>
        )}
        {event?.kind !== 'meeting' && (
          <label className="form-row"><span className="form-label">{c.fNote}</span><textarea rows={3} value={note} maxLength={2000} onChange={(e) => setNote(e.target.value)} /></label>
        )}
        {event?.kind === 'meeting' && <p className="muted">{c.removeMeetingHint}</p>}
        {!!(save.error || remove.error) && <ErrorBox error={save.error || remove.error} />}
      </div>
    </Modal>
  );
}

/** One week's hours, date by date. One window a day: shortcut: split days (a lunch break) need a second row per day; add it when consultants ask. */
function HoursForm({ week, onClose }: { week: string; onClose: () => void }) {
  const c = useCal();
  const qc = useQueryClient();
  const current = useQuery({ queryKey: ['calendar-hours', week, 7], queryFn: () => api.get<StaffHours>(`${HOURS}?${qs({ from: week, days: 7 })}`) });
  const [days, setDays] = useState<{ date: string; on: boolean; from: string; to: string }[] | null>(null);
  const rows = days ?? current.data?.days.map((d) => ({ date: d.date, on: d.endMin > 0, from: hhmm(d.endMin ? d.startMin : 540), to: hhmm(d.endMin || 1020) }));
  const isDefault = (d: NonNullable<typeof rows>[number]) => isWeekend(d.date) ? !d.on : d.on && d.from === '09:00' && d.to === '17:00';
  const [place, setPlace] = useState<string | null>(null);
  const location = place ?? current.data?.meetingLocation ?? '';
  const valid = !!rows && rows.every((d) => !d.on || toMin(d.to) > toMin(d.from));
  const save = useMutation({
    mutationFn: () => api.put(HOURS, {
      days: rows!.map((d): StaffDay => d.on ? { date: d.date, startMin: toMin(d.from), endMin: toMin(d.to) } : { date: d.date, startMin: 0, endMin: 0 }),
      meetingLocation: location,
    }),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['calendar-hours'] }); onClose(); },
  });
  const set = (i: number, p: Partial<NonNullable<typeof rows>[number]>) => setDays(rows!.map((d, j) => (j === i ? { ...d, ...p } : d)));
  const reset = () => setDays(rows!.map((d) => ({ ...d, on: !isWeekend(d.date), from: '09:00', to: '17:00' })));
  return (
    <Modal size="sm" title={c.hoursTitle(weekLabel(week))} onClose={onClose}
      footer={<><button className="btn" onClick={reset} disabled={!rows || rows.every(isDefault)} style={{ marginRight: 'auto' }}>{c.resetWeek}</button>
        <button className="btn" onClick={onClose}>{c.cancel}</button>
        <button className="btn btn-primary" disabled={!valid || save.isPending} onClick={() => save.mutate()}>{c.save}</button></>}>
      <div className="stack">
        <p className="cal-hours-note">{c.hoursHint}</p>
        {current.error && <ErrorBox error={current.error} onRetry={() => current.refetch()} />}
        {rows?.map((d, i) => {
          const wd = c.weekdays[new Date(`${d.date}T00:00:00Z`).getUTCDay()];
          return (
            <div key={d.date} className="cal-hours-row">
              <label><input type="checkbox" checked={d.on} onChange={(e) => set(i, { on: e.target.checked })} /> {wd} <span className="muted">{mmdd(d.date)}</span></label>
              {d.on ? <>
                <input type="time" step={1800} value={d.from} aria-label={`${wd} from`} onChange={(e) => set(i, { from: e.target.value })} />
                <span>–</span>
                <input type="time" step={1800} value={d.to} aria-label={`${wd} to`} onChange={(e) => set(i, { to: e.target.value })} />
              </> : <span className="muted">{c.closed}</span>}
              {!isDefault(d) && <span className="cal-hours-changed">{c.changed}</span>}
            </div>
          );
        })}
        <p className="muted">{c.hoursDefault}</p>
        <label className="form-row"><span className="form-label">{c.meetingLocation}</span><input value={location} maxLength={200} placeholder={c.meetingLocationHint} onChange={(e) => setPlace(e.target.value)} /></label>
        {!!save.error && <ErrorBox error={save.error} />}
      </div>
    </Modal>
  );
}
